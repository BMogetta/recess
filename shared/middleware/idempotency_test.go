package middleware

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type idemFixture struct {
	mr    *miniredis.Miniredis
	calls atomic.Int32
	h     http.Handler
}

// newIdemFixture wraps a handler that counts its runs and answers 201 with a
// body naming the run, so a replay is told apart from a second run.
func newIdemFixture(t *testing.T, status int) *idemFixture {
	t.Helper()
	f := &idemFixture{mr: miniredis.RunT(t)}
	rdb := redis.NewClient(&redis.Options{Addr: f.mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	f.h = NewIdempotency(rdb, "test-svc").Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := f.calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `{"run":%d}`, n)
	}))
	return f
}

func (f *idemFixture) do(t *testing.T, caller uuid.UUID, key, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if key != "" {
		req.Header.Set(IdempotencyHeader, key)
	}
	if caller != uuid.Nil {
		req = req.WithContext(ContextWithPlayer(req.Context(), caller, "u", RolePlayer))
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func TestIdempotency_ReplaysSameRequest(t *testing.T) {
	f := newIdemFixture(t, http.StatusCreated)
	caller := uuid.New()

	first := f.do(t, caller, "k1", "/rooms", `{"game_id":"tictactoe"}`)
	second := f.do(t, caller, "k1", "/rooms", `{"game_id":"tictactoe"}`)

	if f.calls.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", f.calls.Load())
	}
	if second.Code != http.StatusCreated || second.Body.String() != first.Body.String() {
		t.Fatalf("replay = %d %q, want %d %q", second.Code, second.Body.String(), first.Code, first.Body.String())
	}
	if second.Header().Get(IdempotencyReplayedHeader) != "true" || first.Header().Get(IdempotencyReplayedHeader) != "" {
		t.Fatal("only the replay must carry Idempotent-Replayed")
	}
	if second.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("replay content type = %q", second.Header().Get("Content-Type"))
	}
}

func TestIdempotency_ConflictOnDifferentRequest(t *testing.T) {
	f := newIdemFixture(t, http.StatusCreated)
	caller := uuid.New()
	f.do(t, caller, "k1", "/rooms", `{"game_id":"tictactoe"}`)

	for name, tc := range map[string][2]string{
		"different body": {"/rooms", `{"game_id":"rootaccess"}`},
		"different path": {"/rooms/join", `{"game_id":"tictactoe"}`},
	} {
		rec := f.do(t, caller, "k1", tc[0], tc[1])
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), ErrIdempotencyKeyReused) {
			t.Errorf("%s: got %d %s, want 422 %s", name, rec.Code, rec.Body.String(), ErrIdempotencyKeyReused)
		}
	}
	if f.calls.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", f.calls.Load())
	}
}

func TestIdempotency_InProgress(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	release := make(chan struct{})
	started := make(chan struct{})
	h := NewIdempotency(rdb, "test-svc").Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusNoContent)
	}))
	caller := uuid.New()
	send := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/move", strings.NewReader(`{}`))
		req.Header.Set(IdempotencyHeader, "k1")
		req = req.WithContext(ContextWithPlayer(req.Context(), caller, "u", RolePlayer))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	done := make(chan *httptest.ResponseRecorder)
	go func() { done <- send() }()
	<-started
	rec := send()
	if rec.Code != http.StatusConflict || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("concurrent retry: got %d, want 409 with Retry-After", rec.Code)
	}
	close(release)
	if first := <-done; first.Code != http.StatusNoContent {
		t.Fatalf("first request: got %d", first.Code)
	}
	if rec := send(); rec.Code != http.StatusNoContent || rec.Header().Get(IdempotencyReplayedHeader) != "true" {
		t.Fatalf("retry after completion: got %d replayed=%q", rec.Code, rec.Header().Get(IdempotencyReplayedHeader))
	}
}

func TestIdempotency_KeysExpire(t *testing.T) {
	f := newIdemFixture(t, http.StatusCreated)
	caller := uuid.New()
	f.do(t, caller, "k1", "/rooms", `{}`)

	rk := IdempotencyRecordKey("test-svc", caller, "k1")
	if ttl := f.mr.TTL(rk); ttl <= 0 || ttl > IdempotencyTTL {
		t.Fatalf("stored record TTL = %v, want (0, %v]", ttl, IdempotencyTTL)
	}
	f.mr.FastForward(IdempotencyTTL + time.Second)

	rec := f.do(t, caller, "k1", "/rooms", `{}`)
	if f.calls.Load() != 2 || rec.Header().Get(IdempotencyReplayedHeader) != "" {
		t.Fatalf("after expiry the request must run again (runs=%d)", f.calls.Load())
	}
}

func TestIdempotency_ScopedToCaller(t *testing.T) {
	f := newIdemFixture(t, http.StatusCreated)
	alice, bob := uuid.New(), uuid.New()

	a := f.do(t, alice, "shared-key", "/rooms", `{}`)
	b := f.do(t, bob, "shared-key", "/rooms", `{}`)
	if f.calls.Load() != 2 || a.Body.String() == b.Body.String() {
		t.Fatalf("another caller's key must not replay: runs=%d a=%s b=%s", f.calls.Load(), a.Body.String(), b.Body.String())
	}
	if IdempotencyRecordKey("test-svc", alice, "shared-key") == IdempotencyRecordKey("test-svc", bob, "shared-key") {
		t.Fatal("record keys must differ per caller")
	}
}

func TestIdempotency_ErrorsAreNotStored(t *testing.T) {
	f := newIdemFixture(t, http.StatusBadRequest)
	caller := uuid.New()
	f.do(t, caller, "k1", "/rooms", `{}`)
	f.do(t, caller, "k1", "/rooms", `{}`)
	if f.calls.Load() != 2 {
		t.Fatalf("a failed request must free its key: runs=%d", f.calls.Load())
	}
	if f.mr.Exists(IdempotencyRecordKey("test-svc", caller, "k1")) {
		t.Fatal("no record may stay behind for a failed request")
	}
}

func TestIdempotency_PassThrough(t *testing.T) {
	f := newIdemFixture(t, http.StatusCreated)
	f.do(t, uuid.New(), "", "/rooms", `{}`)
	f.do(t, uuid.Nil, "k1", "/rooms", `{}`) // no caller identity
	f.do(t, uuid.Nil, "k1", "/rooms", `{}`)
	if f.calls.Load() != 3 {
		t.Fatalf("requests without a key or caller run every time: runs=%d", f.calls.Load())
	}
	if keys := f.mr.Keys(); len(keys) != 0 {
		t.Fatalf("nothing should be stored, got %v", keys)
	}

	var nilIdem *Idempotency
	called := false
	nilIdem.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })).
		ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil))
	if !called || NewIdempotency(nil, "svc") != nil {
		t.Fatal("a nil Idempotency must pass requests through")
	}
}

func TestIdempotency_InvalidKey(t *testing.T) {
	f := newIdemFixture(t, http.StatusCreated)
	for _, k := range []string{strings.Repeat("a", maxIdempotencyKeyLen+1), "has space", "tab\tkey"} {
		rec := f.do(t, uuid.New(), k, "/rooms", `{}`)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("key %q: got %d, want 400", k, rec.Code)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("an invalid key must not reach the handler")
	}
}

func TestIdempotency_RedisDownRunsUnprotected(t *testing.T) {
	f := newIdemFixture(t, http.StatusCreated)
	f.mr.Close()
	rec := f.do(t, uuid.New(), "k1", "/rooms", `{}`)
	if rec.Code != http.StatusCreated || f.calls.Load() != 1 {
		t.Fatalf("got %d runs=%d, want the write to run", rec.Code, f.calls.Load())
	}
}

func TestIdempotency_PanicFreesKey(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	h := NewIdempotency(rdb, "test-svc").Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))
	caller := uuid.New()
	req := httptest.NewRequest(http.MethodPost, "/rooms", nil)
	req.Header.Set(IdempotencyHeader, "k1")
	req = req.WithContext(ContextWithPlayer(req.Context(), caller, "u", RolePlayer))
	func() {
		defer func() { _ = recover() }()
		h.ServeHTTP(httptest.NewRecorder(), req)
	}()
	if mr.Exists(IdempotencyRecordKey("test-svc", caller, "k1")) {
		t.Fatal("a panicking request must free its key")
	}
}

func TestIdempotency_LargeResponseNotStored(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	big := bytes.Repeat([]byte("x"), maxIdempotentResponse+1)
	h := NewIdempotency(rdb, "test-svc").Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(big)
	}))
	caller := uuid.New()
	req := httptest.NewRequest(http.MethodPost, "/rooms", nil)
	req.Header.Set(IdempotencyHeader, "k1")
	req = req.WithContext(ContextWithPlayer(req.Context(), caller, "u", RolePlayer))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Body.Len() != len(big) {
		t.Fatalf("client got %d bytes, want %d", rec.Body.Len(), len(big))
	}
	if mr.Exists(IdempotencyRecordKey("test-svc", caller, "k1")) {
		t.Fatal("a response over the limit must not be stored")
	}
}

// A request that outlives its pending marker must not delete or overwrite
// the record of the retry that claimed the key after the marker expired.
func TestIdempotency_ExpiredMarkerCannotClobberRetry(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	started := make(chan struct{})
	release := make(chan struct{})
	var runs atomic.Int32
	h := NewIdempotency(rdb, "test-svc").Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if runs.Add(1) == 1 {
			close(started)
			<-release
			w.WriteHeader(http.StatusInternalServerError) // the slow first attempt fails
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"run":2}`))
	}))
	caller := uuid.New()
	send := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/rooms", strings.NewReader(`{}`))
		req.Header.Set(IdempotencyHeader, "k1")
		req = req.WithContext(ContextWithPlayer(req.Context(), caller, "u", RolePlayer))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	done := make(chan struct{})
	go func() { send(); close(done) }()
	<-started
	mr.FastForward(idempotencyLockTTL + time.Second) // the first marker expires
	if rec := send(); rec.Code != http.StatusCreated {
		t.Fatalf("retry: got %d, want 201", rec.Code)
	}
	close(release)
	<-done

	rec := send()
	if rec.Header().Get(IdempotencyReplayedHeader) != "true" || rec.Body.String() != `{"run":2}` {
		t.Fatalf("the retry's record must survive the late failure: got %d %q", rec.Code, rec.Body.String())
	}
	if runs.Load() != 2 {
		t.Fatalf("handler ran %d times, want 2", runs.Load())
	}
}
