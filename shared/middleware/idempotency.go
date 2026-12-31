package middleware

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Idempotency-Key handling for write endpoints (shared/redis-keymap.md,
// "idem:{service}:{caller}:{key_hash}").
//
// A client that retries a write after a timeout sends the same
// Idempotency-Key header. The first request runs and its successful (2xx)
// response is stored for IdempotencyTTL; a retry with the same key, caller
// and request is answered from the store with Idempotent-Replayed: true and
// never reaches the handler. The same key with a different method, path or
// body is refused with 422, and a retry while the first request still runs
// with 409. Keys are scoped to the caller from the JWT context, so two
// players can never see each other's responses. Requests without the
// header, without a caller, or arriving while Redis is down run normally.
const (
	IdempotencyHeader         = "Idempotency-Key"
	IdempotencyReplayedHeader = "Idempotent-Replayed"

	// IdempotencyTTL is how long a stored response is replayed.
	IdempotencyTTL = 24 * time.Hour

	// idempotencyLockTTL bounds the in-progress marker: a replica that dies
	// mid-request frees the key after it. Handlers on these routes finish
	// well within it.
	idempotencyLockTTL = 60 * time.Second

	// maxIdempotencyKeyLen bounds the header; the key is hashed before it
	// reaches Redis, so this only rejects garbage.
	maxIdempotencyKeyLen = 255

	// maxIdempotentResponse is the largest response body stored; a bigger
	// one is served but not stored, so a retry runs the handler again.
	maxIdempotentResponse = 64 << 10

	idempotencyPrefix    = "idem:"
	idempotencyOpTimeout = 2 * time.Second
)

// Error codes of the responses the middleware writes itself.
const (
	ErrIdempotencyKeyInvalid    = "invalid_idempotency_key"
	ErrIdempotencyKeyReused     = "idempotency_key_reused"
	ErrIdempotencyKeyInProgress = "idempotency_key_in_progress"
)

// IdempotencyRecordKey is the Redis key of one caller's Idempotency-Key in
// service. The client's key is hashed so raw header text never becomes part
// of a Redis key.
func IdempotencyRecordKey(service string, caller uuid.UUID, key string) string {
	sum := sha256.Sum256([]byte(key))
	return idempotencyPrefix + service + ":" + caller.String() + ":" + hex.EncodeToString(sum[:])
}

// Idempotency stores and replays responses of the write routes it wraps.
type Idempotency struct {
	rdb     *redis.Client
	service string
	ttl     time.Duration
	lockTTL time.Duration
}

// NewIdempotency returns the middleware factory for service. A nil rdb
// returns nil, whose Middleware passes requests through (tests without
// Redis).
func NewIdempotency(rdb *redis.Client, service string) *Idempotency {
	if rdb == nil {
		return nil
	}
	return &Idempotency{rdb: rdb, service: service, ttl: IdempotencyTTL, lockTTL: idempotencyLockTTL}
}

// idempotencyRecord is the stored value: a pending marker while the first
// request runs, then its response.
type idempotencyRecord struct {
	State string `json:"state"` // "pending" | "done"
	Hash  string `json:"hash"`
	// Token identifies the request that holds a pending marker, so a request
	// whose marker expired cannot store over or delete the record of the
	// retry that claimed the key after it.
	Token       string `json:"token,omitempty"`
	Status      int    `json:"status,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Body        []byte `json:"body,omitempty"`
}

const (
	idemPending = "pending"
	idemDone    = "done"
)

// Middleware honors Idempotency-Key on next. Put it last in the route's
// chain, after rate limiting and schema validation, so refused requests
// never take a key.
func (i *Idempotency) Middleware(next http.Handler) http.Handler {
	if i == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get(IdempotencyHeader)
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}
		if !validIdempotencyKey(key) {
			writeIdempotencyError(w, http.StatusBadRequest, ErrIdempotencyKeyInvalid)
			return
		}
		caller, ok := PlayerIDFromContext(r.Context())
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if err != nil {
			writeIdempotencyError(w, http.StatusBadRequest, "failed to read request body")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		hash := requestHash(r, body)
		rk := IdempotencyRecordKey(i.service, caller, key)

		token := rand.Text()
		claimed, prev, err := i.claim(r.Context(), rk, hash, token)
		if err != nil {
			// Without Redis the write runs unprotected rather than failing.
			slog.WarnContext(r.Context(), "idempotency: store unavailable, running without it", "service", i.service, "error", err)
			next.ServeHTTP(w, r)
			return
		}
		if !claimed {
			i.answerExisting(w, r, prev, hash)
			return
		}
		i.runAndStore(w, r, next, rk, hash, token)
	})
}

// claim takes the key with a pending marker. When the key is taken it
// returns the existing record instead; a record that expires between the
// two reads is claimed again.
func (i *Idempotency) claim(ctx context.Context, rk, hash, token string) (bool, idempotencyRecord, error) {
	ctx, cancel := context.WithTimeout(ctx, idempotencyOpTimeout)
	defer cancel()
	pending, err := json.Marshal(idempotencyRecord{State: idemPending, Hash: hash, Token: token})
	if err != nil {
		return false, idempotencyRecord{}, err
	}
	for range 2 {
		ok, err := i.rdb.SetNX(ctx, rk, pending, i.lockTTL).Result()
		if err != nil {
			return false, idempotencyRecord{}, err
		}
		if ok {
			return true, idempotencyRecord{}, nil
		}
		raw, err := i.rdb.Get(ctx, rk).Bytes()
		if errors.Is(err, redis.Nil) {
			continue
		}
		if err != nil {
			return false, idempotencyRecord{}, err
		}
		var rec idempotencyRecord
		if err := json.Unmarshal(raw, &rec); err != nil {
			return false, idempotencyRecord{}, err
		}
		return false, rec, nil
	}
	return false, idempotencyRecord{}, errors.New("idempotency key kept expiring")
}

func (i *Idempotency) answerExisting(w http.ResponseWriter, r *http.Request, rec idempotencyRecord, hash string) {
	switch {
	case rec.Hash != hash:
		writeIdempotencyError(w, http.StatusUnprocessableEntity, ErrIdempotencyKeyReused)
	case rec.State != idemDone:
		w.Header().Set("Retry-After", "1")
		writeIdempotencyError(w, http.StatusConflict, ErrIdempotencyKeyInProgress)
	default:
		slog.DebugContext(r.Context(), "idempotency: replayed stored response", "service", i.service, "status", rec.Status)
		if rec.ContentType != "" {
			w.Header().Set("Content-Type", rec.ContentType)
		}
		w.Header().Set(IdempotencyReplayedHeader, "true")
		w.WriteHeader(rec.Status)
		_, _ = w.Write(rec.Body)
	}
}

// runAndStore runs the handler and stores a 2xx response. Anything else
// (an error, a panic, a body too large to keep) frees the key so a retry
// runs the handler again.
func (i *Idempotency) runAndStore(w http.ResponseWriter, r *http.Request, next http.Handler, rk, hash, token string) {
	cw := &capturingWriter{ResponseWriter: w, status: http.StatusOK}
	stored := false
	// The record is written even when the client went away mid-request.
	bg := context.WithoutCancel(r.Context())
	defer i.freeUnlessStored(bg, &stored, rk, token)

	next.ServeHTTP(cw, r)

	if cw.status < 200 || cw.status >= 300 || cw.overflow {
		return
	}
	rec, err := json.Marshal(idempotencyRecord{
		State:       idemDone,
		Hash:        hash,
		Status:      cw.status,
		ContentType: w.Header().Get("Content-Type"),
		Body:        cw.buf.Bytes(),
	})
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(bg, idempotencyOpTimeout)
	defer cancel()
	// When the marker expired and a retry holds the key now, the script
	// leaves the retry's record alone and this response is not stored.
	if err := idempotencyFinishScript.Run(ctx, i.rdb, []string{rk}, token, rec, i.ttl.Milliseconds()).Err(); err != nil {
		slog.WarnContext(ctx, "idempotency: store response", "service", i.service, "error", err)
		return
	}
	stored = true
}

// freeUnlessStored deletes this request's pending marker unless its response
// was stored (an error, a panic or an oversized body).
func (i *Idempotency) freeUnlessStored(ctx context.Context, stored *bool, rk, token string) {
	if *stored {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, idempotencyOpTimeout)
	defer cancel()
	if err := idempotencyFinishScript.Run(ctx, i.rdb, []string{rk}, token, "", 0).Err(); err != nil {
		slog.WarnContext(ctx, "idempotency: free key", "service", i.service, "error", err)
	}
}

// idempotencyFinishScript replaces (ARGV[2] set, TTL ARGV[3] ms) or deletes
// (ARGV[2] empty) the record at KEYS[1], only while it is still the pending
// marker of token ARGV[1]. Returns 1 when it changed the record, 0 when
// another request owns the key.
var idempotencyFinishScript = redis.NewScript(`
local cur = redis.call('GET', KEYS[1])
if not cur then return 0 end
local ok, rec = pcall(cjson.decode, cur)
if not ok or rec['state'] ~= 'pending' or rec['token'] ~= ARGV[1] then return 0 end
if ARGV[2] == '' then
  redis.call('DEL', KEYS[1])
else
  redis.call('SET', KEYS[1], ARGV[2], 'PX', ARGV[3])
end
return 1
`)

// requestHash identifies the request a key was first used for: method, path
// and body.
func requestHash(r *http.Request, body []byte) string {
	h := sha256.New()
	h.Write([]byte(r.Method))
	h.Write([]byte{0})
	h.Write([]byte(r.URL.Path))
	h.Write([]byte{0})
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// validIdempotencyKey accepts 1 to maxIdempotencyKeyLen visible ASCII
// characters (a UUID, as the frontend sends, fits).
func validIdempotencyKey(k string) bool {
	if len(k) == 0 || len(k) > maxIdempotencyKeyLen {
		return false
	}
	for i := 0; i < len(k); i++ {
		if k[i] < 0x21 || k[i] > 0x7e {
			return false
		}
	}
	return true
}

func writeIdempotencyError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

// capturingWriter passes the response through and keeps a copy of up to
// maxIdempotentResponse bytes of the body.
type capturingWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	buf         bytes.Buffer
	overflow    bool
}

func (c *capturingWriter) WriteHeader(code int) {
	if !c.wroteHeader {
		c.status = code
		c.wroteHeader = true
	}
	c.ResponseWriter.WriteHeader(code)
}

func (c *capturingWriter) Write(b []byte) (int, error) {
	c.wroteHeader = true
	if !c.overflow {
		if c.buf.Len()+len(b) > maxIdempotentResponse {
			c.overflow = true
			c.buf.Reset()
		} else {
			c.buf.Write(b)
		}
	}
	return c.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (c *capturingWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }
