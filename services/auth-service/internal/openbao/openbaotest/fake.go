// Package openbaotest is a fake OpenBao transit engine for tests: the
// read-key and sign endpoints for ed25519 keys, with token checking. Keys
// are generated per run.
package openbaotest

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/recess/shared/config"
)

// Mount and Key are the transit mount and key name the fake serves.
const (
	Mount = "transit"
	Key   = "recess-jwt"
)

// Transit is a fake transit engine holding one ed25519 key.
type Transit struct {
	Server *httptest.Server

	mu         sync.Mutex
	token      string
	keyType    string
	minVersion int
	versions   []ed25519.PrivateKey
	// signWith, when set, signs every request with this key instead of
	// the requested version (a misbehaving server).
	signWith  ed25519.PrivateKey
	reads     int
	signs     int
	tokenFile string
}

// New starts a fake with one key version and writes its token to a file in
// t.TempDir().
func New(t *testing.T) *Transit {
	t.Helper()
	f := &Transit{token: "test-token-" + strconv.Itoa(os.Getpid()), keyType: "ed25519"}
	f.tokenFile = filepath.Join(t.TempDir(), "token")
	f.writeToken(t)
	f.Rotate(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/"+Mount+"/keys/{name}", f.readKey)
	mux.HandleFunc("POST /v1/"+Mount+"/sign/{name}", f.sign)
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Server.Close)
	return f
}

// Config is the client configuration pointing at the fake.
func (f *Transit) Config() config.OpenBaoTransitConfig {
	return config.OpenBaoTransitConfig{Addr: f.Server.URL, TokenFile: f.tokenFile, Mount: Mount, Key: Key}
}

// Token is the token the fake currently accepts.
func (f *Transit) Token() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.token
}

// SetToken changes the accepted token and rewrites the token file, the way
// a platform rotates a mounted token.
func (f *Transit) SetToken(t *testing.T, token string, writeFile bool) {
	t.Helper()
	f.mu.Lock()
	f.token = token
	f.mu.Unlock()
	if writeFile {
		f.writeToken(t)
	}
}

func (f *Transit) writeToken(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(f.tokenFile, []byte(f.Token()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Rotate adds a key version, like `bao write -f transit/keys/<key>/rotate`,
// and returns its public key.
func (f *Transit) Rotate(t *testing.T) ed25519.PublicKey {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.versions = append(f.versions, priv)
	return pub
}

// PublicKey returns version v's public key (1-based).
func (f *Transit) PublicKey(v int) ed25519.PublicKey {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.versions[v-1].Public().(ed25519.PublicKey)
}

// SetType changes the key type the fake reports.
func (f *Transit) SetType(typ string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keyType = typ
}

// SetMinEncryptionVersion sets the oldest version the fake signs with.
func (f *Transit) SetMinEncryptionVersion(v int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.minVersion = v
}

// SignWith makes the fake sign with key whatever version is asked for.
func (f *Transit) SignWith(key ed25519.PrivateKey) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.signWith = key
}

// Reads counts key reads that passed the token check.
func (f *Transit) Reads() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads
}

// Signs counts sign requests that passed the token check.
func (f *Transit) Signs() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.signs
}

func (f *Transit) authorized(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("X-Vault-Token") != f.token || r.PathValue("name") != Key {
		writeErr(w, http.StatusForbidden, "permission denied")
		return false
	}
	return true
}

func (f *Transit) readKey(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.authorized(w, r) {
		return
	}
	f.reads++
	keys := map[string]any{}
	for i, k := range f.versions {
		keys[strconv.Itoa(i+1)] = map[string]any{
			"public_key":    base64.StdEncoding.EncodeToString(k.Public().(ed25519.PublicKey)),
			"name":          "ed25519",
			"creation_time": "2026-12-01T00:00:00Z",
		}
	}
	writeJSON(w, map[string]any{"data": map[string]any{
		"name":                   Key,
		"type":                   f.keyType,
		"latest_version":         len(f.versions),
		"min_encryption_version": f.minVersion,
		"supports_signing":       true,
		"keys":                   keys,
	}})
}

func (f *Transit) sign(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.authorized(w, r) {
		return
	}
	var req struct {
		Input      string `json:"input"`
		KeyVersion int    `json:"key_version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad body")
		return
	}
	input, err := base64.StdEncoding.DecodeString(req.Input)
	if err != nil || req.KeyVersion < 1 || req.KeyVersion > len(f.versions) || req.KeyVersion < f.minVersion {
		writeErr(w, http.StatusBadRequest, "invalid input or key version")
		return
	}
	f.signs++
	key := f.versions[req.KeyVersion-1]
	if f.signWith != nil {
		key = f.signWith
	}
	sig := ed25519.Sign(key, input)
	writeJSON(w, map[string]any{"data": map[string]any{
		"signature":   "vault:v" + strconv.Itoa(req.KeyVersion) + ":" + base64.StdEncoding.EncodeToString(sig),
		"key_version": req.KeyVersion,
	}})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"errors": []string{msg}})
}
