package handler

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	authjwt "github.com/recess/auth-service/internal/jwt"
	"github.com/recess/auth-service/internal/keys"
	"github.com/recess/shared/middleware"
	"github.com/recess/shared/middleware/tokentest"
)

// --- mock store --------------------------------------------------------------

type mockStore struct {
	players         map[uuid.UUID]Player
	allowedEmails   map[string]bool
	identities      map[string]OAuthIdentity // key: providerID
	families        map[uuid.UUID]*mockFamily
	tokens          map[string]*mockToken // key: string(token hash)
	now             func() time.Time
	bannedPlayers   map[uuid.UUID]bool
	upsertCallCount int
	// sessionIPs holds the IPAddress of every family created, in order.
	sessionIPs []string
	// Injected failures (a database that does not answer).
	findErr, banErr, getPlayerErr, rotateErr  error
	allowErr, upsertErr, createErr, revokeErr error
}

func newMockStore() *mockStore {
	return &mockStore{
		players:       make(map[uuid.UUID]Player),
		allowedEmails: make(map[string]bool),
		identities:    make(map[string]OAuthIdentity),
		families:      make(map[uuid.UUID]*mockFamily),
		tokens:        make(map[string]*mockToken),
		now:           time.Now,
		bannedPlayers: make(map[uuid.UUID]bool),
	}
}

func (m *mockStore) IsEmailAllowed(_ context.Context, email string) (bool, error) {
	if m.allowErr != nil {
		return false, m.allowErr
	}
	return m.allowedEmails[email], nil
}

func (m *mockStore) UpsertOAuthIdentity(_ context.Context, params UpsertOAuthParams) (OAuthIdentity, error) {
	m.upsertCallCount++
	if m.upsertErr != nil {
		return OAuthIdentity{}, m.upsertErr
	}
	if id, ok := m.identities[params.ProviderID]; ok {
		return id, nil
	}
	playerID := uuid.New()
	identity := OAuthIdentity{PlayerID: playerID}
	m.identities[params.ProviderID] = identity
	m.players[playerID] = Player{
		ID:       playerID,
		Username: params.Username,
		Role:     "player",
	}
	return identity, nil
}

type mockFamily struct {
	playerID  uuid.UUID
	expiresAt time.Time
	revoked   string // revoke reason; empty while active
}

type mockToken struct {
	sessionID  uuid.UUID
	rotatedAt  time.Time // zero while current
	replacedBy string
}

// The family methods mirror store.Store; store_test.go checks the SQL.
func (m *mockStore) CreateFamily(_ context.Context, params CreateSessionParams) (uuid.UUID, error) {
	if m.createErr != nil {
		return uuid.Nil, m.createErr
	}
	id := uuid.New()
	m.sessionIPs = append(m.sessionIPs, params.IPAddress)
	m.families[id] = &mockFamily{playerID: params.PlayerID, expiresAt: params.ExpiresAt}
	m.tokens[string(params.TokenHash)] = &mockToken{sessionID: id}
	return id, nil
}

func (m *mockStore) FindRefreshFamily(_ context.Context, hash []byte) (RefreshFamily, error) {
	if m.findErr != nil {
		return RefreshFamily{}, m.findErr
	}
	tok, ok := m.tokens[string(hash)]
	if !ok {
		return RefreshFamily{}, ErrRefreshTokenUnknown
	}
	fam := m.families[tok.sessionID]
	if fam.revoked != "" || !fam.expiresAt.After(m.now()) {
		return RefreshFamily{}, ErrFamilyInactive
	}
	return RefreshFamily{SessionID: tok.sessionID, PlayerID: fam.playerID}, nil
}

func (m *mockStore) RotateRefreshToken(_ context.Context, p RotateParams) (RotateResult, error) {
	if m.rotateErr != nil {
		return RotateResult{}, m.rotateErr
	}
	tok, ok := m.tokens[string(p.OldHash)]
	if !ok {
		return RotateResult{}, ErrRefreshTokenUnknown
	}
	fam := m.families[tok.sessionID]
	if fam.revoked != "" || !fam.expiresAt.After(m.now()) {
		return RotateResult{}, ErrFamilyInactive
	}
	res := RotateResult{SessionID: tok.sessionID, PlayerID: fam.playerID}
	if tok.rotatedAt.IsZero() {
		m.tokens[string(p.NewHash)] = &mockToken{sessionID: tok.sessionID}
		tok.rotatedAt = m.now()
		tok.replacedBy = string(p.NewHash)
		fam.expiresAt = p.ExpiresAt
		res.Outcome = RotateRotated
		return res, nil
	}
	if succ, ok := m.tokens[tok.replacedBy]; ok && succ.rotatedAt.IsZero() &&
		tok.replacedBy == string(p.NewHash) && m.now().Sub(tok.rotatedAt) < p.Grace {
		res.Outcome = RotateGrace
		return res, nil
	}
	fam.revoked = RevokeReasonRefreshReuse
	res.Outcome = RotateReused
	return res, nil
}

func (m *mockStore) RevokeFamily(_ context.Context, id, playerID uuid.UUID, reason string) (bool, error) {
	if m.revokeErr != nil {
		return false, m.revokeErr
	}
	fam, ok := m.families[id]
	if !ok || fam.playerID != playerID || fam.revoked != "" {
		return false, nil
	}
	fam.revoked = reason
	return true, nil
}

func (m *mockStore) RevokeAllFamilies(_ context.Context, playerID uuid.UUID, reason string) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	for id, fam := range m.families {
		if fam.playerID == playerID && fam.revoked == "" {
			fam.revoked = reason
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// newFamily starts a family for playerID and returns its ID and refresh token.
func (m *mockStore) newFamily(t *testing.T, playerID uuid.UUID) (uuid.UUID, string) {
	t.Helper()
	tok, err := newRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	id, _ := m.CreateFamily(context.Background(), CreateSessionParams{
		PlayerID: playerID, ExpiresAt: time.Now().Add(time.Hour), TokenHash: hashRefreshToken(tok),
	})
	return id, tok
}

func (m *mockStore) familyActive(id uuid.UUID) bool {
	fam, ok := m.families[id]
	return ok && fam.revoked == ""
}

// recordingRevoker records SessionsRevoked calls.
type recordingRevoker struct {
	calls []revokeCall
}

type revokeCall struct {
	playerID   uuid.UUID
	sessionIDs []uuid.UUID
	reason     string
}

func (r *recordingRevoker) SessionsRevoked(_ context.Context, playerID uuid.UUID, ids []uuid.UUID, reason string) error {
	r.calls = append(r.calls, revokeCall{playerID: playerID, sessionIDs: ids, reason: reason})
	return nil
}

func (m *mockStore) CheckActiveBan(_ context.Context, playerID uuid.UUID) (bool, error) {
	if m.banErr != nil {
		return false, m.banErr
	}
	return m.bannedPlayers[playerID], nil
}

func (m *mockStore) GetPlayer(_ context.Context, id uuid.UUID) (Player, error) {
	if m.getPlayerErr != nil {
		return Player{}, m.getPlayerErr
	}
	p, ok := m.players[id]
	if !ok {
		return Player{}, ErrPlayerNotFound
	}
	return p, nil
}

// --- helpers -----------------------------------------------------------------

// testIssuer holds the test signing key, generated per run (no committed
// key material). testKeys wires it the way main does.
var testIssuer, testKeys = mustTestKeys()

func mustTestKeys() (*tokentest.Issuer, Keys) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	verifier, err := middleware.NewTokenVerifier([]ed25519.PublicKey{pub})
	if err != nil {
		panic(err)
	}
	iss := &tokentest.Issuer{Key: priv, KID: middleware.KeyID(pub), Verifier: verifier}
	signer, err := authjwt.NewLocalSigner(priv)
	if err != nil {
		panic(err)
	}
	derived, err := keys.Derive([]byte(strings.Repeat("k", 64)))
	if err != nil {
		panic(err)
	}
	return iss, Keys{Signer: signer, Verifier: iss.Verifier, Refresh: derived.Refresh, OAuthState: derived.OAuthState}
}

func newHandler(st Store) *Handler {
	return New(st, nil, "test-client-id", "test-client-secret", testKeys, true, nil)
}

var compiledSchemas = sync.OnceValues(middleware.NewSchemaRegistry)

// testSchemas returns the real schema registry, compiled once per test run.
func testSchemas(t *testing.T) *middleware.SchemaRegistry {
	t.Helper()
	reg, err := compiledSchemas()
	if err != nil {
		t.Fatalf("compile schemas: %v", err)
	}
	return reg
}

// stubFlags implements featureflags.Checker for capability tests.
type stubFlags struct{ enabled map[string]bool }

func (s stubFlags) IsEnabled(name string, def bool) bool {
	if v, ok := s.enabled[name]; ok {
		return v
	}
	return def
}

func newHandlerWithFlags(st Store, flags stubFlags) *Handler {
	return New(st, nil, "test-client-id", "test-client-secret", testKeys, true, flags)
}

func withAuth(r *http.Request, playerID uuid.UUID, role string) *http.Request {
	ctx := middleware.ContextWithPlayer(r.Context(), playerID, "testuser", role)
	return r.WithContext(ctx)
}

// --- tests -------------------------------------------------------------------

func TestHandleMe(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{
		ID:       playerID,
		Username: "alice",
		Role:     "player",
	}

	h := newHandler(st)
	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	req = withAuth(req, playerID, "player")
	rec := httptest.NewRecorder()

	h.HandleMe(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var p Player
	if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if p.Username != "alice" {
		t.Errorf("expected username 'alice', got %q", p.Username)
	}
	if p.ID != playerID {
		t.Errorf("expected player ID %s, got %s", playerID, p.ID)
	}
}

func TestHandleMe_Unauthorized(t *testing.T) {
	h := newHandler(newMockStore())
	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	rec := httptest.NewRecorder()

	h.HandleMe(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestHandleMe_PlayerNotFound(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)

	playerID := uuid.New() // not in store
	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	req = withAuth(req, playerID, "player")
	rec := httptest.NewRecorder()

	h.HandleMe(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rec.Code)
	}
}

// A database that does not answer is not a missing player: /auth/me
// answers 500, which the client does not read as signed out.
func TestHandleMe_StoreErrorIsNotNotFound(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	st.getPlayerErr = errors.New("conn refused")
	h := newHandler(st)

	req := withAuth(httptest.NewRequest(http.MethodGet, "/auth/me", nil), playerID, "player")
	rec := httptest.NewRecorder()
	h.HandleMe(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rec.Code)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Errorf("a read failure must not touch cookies: %v", rec.Result().Cookies())
	}
}

// ── Capabilities ────────────────────────────────────────────────────────────

func TestHandleCapabilities_OwnerFlagOn_CanSeeDevtools(t *testing.T) {
	h := newHandlerWithFlags(newMockStore(), stubFlags{enabled: map[string]bool{
		"devtools-for-admins": true,
	}})
	req := httptest.NewRequest(http.MethodGet, "/auth/me/capabilities", nil)
	req = withAuth(req, uuid.New(), middleware.RoleOwner)
	rec := httptest.NewRecorder()

	h.HandleCapabilities(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var caps struct {
		CanSeeDevtools bool `json:"canSeeDevtools"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&caps)
	if !caps.CanSeeDevtools {
		t.Error("owner + flag ON → expected canSeeDevtools=true")
	}
}

func TestHandleCapabilities_OwnerFlagOff_CannotSeeDevtools(t *testing.T) {
	h := newHandlerWithFlags(newMockStore(), stubFlags{enabled: map[string]bool{
		"devtools-for-admins": false,
	}})
	req := httptest.NewRequest(http.MethodGet, "/auth/me/capabilities", nil)
	req = withAuth(req, uuid.New(), middleware.RoleOwner)
	rec := httptest.NewRecorder()

	h.HandleCapabilities(rec, req)

	var caps struct {
		CanSeeDevtools bool `json:"canSeeDevtools"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&caps)
	if caps.CanSeeDevtools {
		t.Error("owner + flag OFF → expected canSeeDevtools=false")
	}
}

func TestHandleCapabilities_PlayerFlagOn_CannotSeeDevtools(t *testing.T) {
	h := newHandlerWithFlags(newMockStore(), stubFlags{enabled: map[string]bool{
		"devtools-for-admins": true,
	}})
	req := httptest.NewRequest(http.MethodGet, "/auth/me/capabilities", nil)
	req = withAuth(req, uuid.New(), middleware.RolePlayer)
	rec := httptest.NewRecorder()

	h.HandleCapabilities(rec, req)

	var caps struct {
		CanSeeDevtools bool `json:"canSeeDevtools"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&caps)
	if caps.CanSeeDevtools {
		t.Error("non-owner must not see devtools even with flag ON")
	}
}

func TestHandleCapabilities_Unauthorized(t *testing.T) {
	h := newHandler(newMockStore())
	req := httptest.NewRequest(http.MethodGet, "/auth/me/capabilities", nil)
	rec := httptest.NewRecorder()

	h.HandleCapabilities(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("no role in context → expected 401, got %d", rec.Code)
	}
}

func TestHandleLogout(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)

	// Create a session so we can verify it gets revoked.
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	sessID, _ := st.newFamily(t, playerID)
	rev := &recordingRevoker{}
	h.revoker = rev
	token, err := h.keys.Signer.Sign(context.Background(), playerID, "alice", "player", sessID)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: token})
	rec := httptest.NewRecorder()

	h.HandleLogout(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("expected 204, got %d", rec.Code)
	}

	// Verify both cookies are cleared.
	cookies := rec.Result().Cookies()
	foundSession, foundRefresh := false, false
	for _, c := range cookies {
		if c.Name == "recess_session" {
			foundSession = true
			if c.MaxAge >= 0 {
				t.Error("expected session cookie MaxAge < 0 (cleared)")
			}
		}
		if c.Name == "recess_refresh" {
			foundRefresh = true
			if c.MaxAge >= 0 {
				t.Error("expected refresh cookie MaxAge < 0 (cleared)")
			}
		}
	}
	if !foundSession {
		t.Error("expected recess_session cookie to be set (cleared)")
	}
	if !foundRefresh {
		t.Error("expected recess_refresh cookie to be set (cleared)")
	}

	if st.familyActive(sessID) {
		t.Error("expected family to be revoked")
	}
	// The family's access tokens are denylisted and its sockets closed.
	if len(rev.calls) != 1 || rev.calls[0].reason != RevokeReasonLogout ||
		len(rev.calls[0].sessionIDs) != 1 || rev.calls[0].sessionIDs[0] != sessID {
		t.Errorf("revoker calls = %+v, want one logout call for %s", rev.calls, sessID)
	}
}

func refreshWith(h *Handler, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/auth/refresh", nil)
	req.AddCookie(&http.Cookie{Name: middleware.RefreshCookieName, Value: token})
	rec := httptest.NewRecorder()
	h.HandleRefresh(rec, req)
	return rec
}

func responseCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestHandleRefresh_RotatesWithinTheFamily(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	sessID, tok := st.newFamily(t, playerID)

	rec := refreshWith(h, tok)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	access := responseCookie(rec, middleware.CookieName)
	refresh := responseCookie(rec, middleware.RefreshCookieName)
	if access == nil || refresh == nil || refresh.Value == "" || refresh.Value == tok {
		t.Fatalf("expected a new access and refresh cookie, got %v / %v", access, refresh)
	}
	claims, err := h.keys.Verifier.Verify(access.Value)
	if err != nil {
		t.Fatal(err)
	}
	if claims.SessionID != sessID.String() {
		t.Errorf("sid = %q, want the family id %s (stable across rotation)", claims.SessionID, sessID)
	}
	if !st.familyActive(sessID) {
		t.Error("rotation must keep the family active")
	}

	// The new token rotates again, still in the same family.
	rec = refreshWith(h, refresh.Value)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("second refresh: %d", rec.Code)
	}
	claims, _ = h.keys.Verifier.Verify(responseCookie(rec, middleware.CookieName).Value)
	if claims.SessionID != sessID.String() {
		t.Errorf("sid after second rotation = %q, want %s", claims.SessionID, sessID)
	}
}

// A request that left with the old cookie while another one rotated it gets
// the same new refresh token instead of revoking the family.
func TestHandleRefresh_PreviousTokenWithinGraceGetsSamePair(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)
	rev := &recordingRevoker{}
	h.revoker = rev
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	sessID, tok := st.newFamily(t, playerID)

	first := refreshWith(h, tok)
	second := refreshWith(h, tok)
	if second.Code != http.StatusNoContent {
		t.Fatalf("in-flight refresh within grace: got %d, want 204", second.Code)
	}
	a, b := responseCookie(first, middleware.RefreshCookieName), responseCookie(second, middleware.RefreshCookieName)
	if a.Value != b.Value {
		t.Errorf("grace refresh returned a different refresh token")
	}
	claims, _ := h.keys.Verifier.Verify(responseCookie(second, middleware.CookieName).Value)
	if claims.SessionID != sessID.String() {
		t.Errorf("grace access token sid = %q, want %s", claims.SessionID, sessID)
	}
	if !st.familyActive(sessID) || len(rev.calls) != 0 {
		t.Errorf("grace refresh must not revoke: active=%v calls=%+v", st.familyActive(sessID), rev.calls)
	}
}

func TestHandleRefresh_ReuseAfterGraceRevokesFamily(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)
	rev := &recordingRevoker{}
	h.revoker = rev
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	sessID, tok := st.newFamily(t, playerID)

	rotated := responseCookie(refreshWith(h, tok), middleware.RefreshCookieName).Value
	clock := time.Now().Add(RefreshGraceWindow + time.Second)
	st.now = func() time.Time { return clock }

	rec := refreshWith(h, tok)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("replayed token: got %d, want 401", rec.Code)
	}
	if c := responseCookie(rec, middleware.RefreshCookieName); c == nil || c.MaxAge >= 0 {
		t.Error("reuse must clear the refresh cookie")
	}
	if st.familyActive(sessID) {
		t.Fatal("reuse must revoke the family")
	}
	if len(rev.calls) != 1 || rev.calls[0].reason != RevokeReasonRefreshReuse || rev.calls[0].sessionIDs[0] != sessID {
		t.Errorf("revoker calls = %+v, want one refresh_reuse call for %s", rev.calls, sessID)
	}
	// The legitimate holder's current token is dead too.
	if rec := refreshWith(h, rotated); rec.Code != http.StatusUnauthorized {
		t.Errorf("current token after reuse: got %d, want 401", rec.Code)
	}
}

// Within the grace window, only the immediately previous token is forgiven:
// a token two rotations old is reuse.
func TestHandleRefresh_OlderTokenWithinGraceIsReuse(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	sessID, tok := st.newFamily(t, playerID)

	next := responseCookie(refreshWith(h, tok), middleware.RefreshCookieName).Value
	if rec := refreshWith(h, next); rec.Code != http.StatusNoContent {
		t.Fatalf("second rotation: %d", rec.Code)
	}
	if rec := refreshWith(h, tok); rec.Code != http.StatusUnauthorized {
		t.Fatalf("token two rotations old: got %d, want 401", rec.Code)
	}
	if st.familyActive(sessID) {
		t.Error("an older token must revoke the family")
	}
}

func TestHandleRefresh_MissingCookie(t *testing.T) {
	h := newHandler(newMockStore())
	req := httptest.NewRequest(http.MethodPost, "/auth/refresh", nil)
	rec := httptest.NewRecorder()

	h.HandleRefresh(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestHandleRefresh_UnknownToken(t *testing.T) {
	h := newHandler(newMockStore())
	if rec := refreshWith(h, "not-a-token"); rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestHandleRefresh_RevokedFamily(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	sessID, tok := st.newFamily(t, playerID)
	_, _ = st.RevokeFamily(context.Background(), sessID, playerID, RevokeReasonLogout)

	if rec := refreshWith(h, tok); rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestHandleRefresh_BannedPlayer(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)

	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "banned_user", Role: "player"}
	sessID, tok := st.newFamily(t, playerID)
	st.bannedPlayers[playerID] = true
	rev := &recordingRevoker{}
	h.revoker = rev

	rec := refreshWith(h, tok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
	if st.familyActive(sessID) || len(rev.calls) != 1 || rev.calls[0].reason != RevokeReasonBanned {
		t.Errorf("banned refresh must revoke and announce the family: active=%v calls=%+v", st.familyActive(sessID), rev.calls)
	}
}

// A player whose row is gone (deleted account) cannot refresh.
func TestHandleRefresh_DeletedPlayer(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)
	_, tok := st.newFamily(t, uuid.New())

	rec := refreshWith(h, tok)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	if c := responseCookie(rec, middleware.RefreshCookieName); c == nil || c.MaxAge >= 0 {
		t.Error("a deleted player's refresh must clear the cookies")
	}
}

// A family revoked between the lookup and the rotation (a logout racing the
// refresh) is a lost session, not a transient failure.
func TestHandleRefresh_FamilyRevokedBeforeRotation(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	_, tok := st.newFamily(t, playerID)
	st.rotateErr = ErrFamilyInactive

	rec := refreshWith(h, tok)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	if c := responseCookie(rec, middleware.CookieName); c == nil || c.MaxAge >= 0 {
		t.Error("a revoked family must clear the cookies")
	}
}

// A database error anywhere in a refresh answers 500, keeps the cookies and
// leaves the refresh token valid: the retry succeeds once the database is
// back, long after the grace window.
func TestHandleRefresh_StoreErrorKeepsSession(t *testing.T) {
	dbDown := errors.New("conn refused")
	cases := map[string]func(*mockStore){
		"find family":  func(m *mockStore) { m.findErr = dbDown },
		"check ban":    func(m *mockStore) { m.banErr = dbDown },
		"get player":   func(m *mockStore) { m.getPlayerErr = dbDown },
		"rotate token": func(m *mockStore) { m.rotateErr = dbDown },
	}
	for name, fail := range cases {
		t.Run(name, func(t *testing.T) {
			st := newMockStore()
			h := newHandler(st)
			rev := &recordingRevoker{}
			h.revoker = rev
			playerID := uuid.New()
			st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
			sessID, tok := st.newFamily(t, playerID)

			fail(st)
			rec := refreshWith(h, tok)
			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("expected 500, got %d: %s", rec.Code, rec.Body.String())
			}
			if cookies := rec.Result().Cookies(); len(cookies) != 0 {
				t.Fatalf("a transient failure must leave the cookies alone: %v", cookies)
			}

			st.findErr, st.banErr, st.getPlayerErr, st.rotateErr = nil, nil, nil, nil
			st.now = func() time.Time { return time.Now().Add(RefreshGraceWindow + time.Minute) }
			if rec := refreshWith(h, tok); rec.Code != http.StatusNoContent {
				t.Fatalf("retry after the failure: %d %s", rec.Code, rec.Body.String())
			}
			if !st.familyActive(sessID) || len(rev.calls) != 0 {
				t.Fatalf("the failure revoked the family: active=%v calls=%+v", st.familyActive(sessID), rev.calls)
			}
		})
	}
}

func TestHandleGitHubLogin_RedirectsToGitHub(t *testing.T) {
	h := newHandler(newMockStore())
	req := httptest.NewRequest(http.MethodGet, "/auth/github", nil)
	rec := httptest.NewRecorder()

	h.HandleGitHubLogin(rec, req)

	if rec.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", rec.Code)
	}

	location := rec.Header().Get("Location")
	if location == "" {
		t.Fatal("expected Location header")
	}

	// Should contain GitHub auth URL and client_id
	if !contains(location, "github.com") {
		t.Errorf("expected redirect to github.com, got %s", location)
	}
	if !contains(location, "client_id=test-client-id") {
		t.Errorf("expected client_id in redirect, got %s", location)
	}

	u, err := url.Parse(location)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" {
		t.Errorf("code_challenge_method = %q, want S256", q.Get("code_challenge_method"))
	}
	if len(q.Get("code_challenge")) != 43 {
		t.Errorf("code_challenge = %q, want a 43 character S256 challenge", q.Get("code_challenge"))
	}

	// The signed oauth_state cookie holds the state and the verifier whose
	// challenge went to GitHub.
	var stateCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == oauthStateCookie {
			stateCookie = c
		}
	}
	if stateCookie == nil || !stateCookie.HttpOnly {
		t.Fatalf("expected an HttpOnly oauth_state cookie, got %v", stateCookie)
	}
	state, verifier, err := decodeOAuthState(h.keys.OAuthState, stateCookie.Value, time.Now())
	if err != nil {
		t.Fatalf("decode state cookie: %v", err)
	}
	if state != q.Get("state") {
		t.Errorf("cookie state %q != redirect state %q", state, q.Get("state"))
	}
	if pkceChallenge(verifier) != q.Get("code_challenge") {
		t.Error("code_challenge is not the S256 of the cookie verifier")
	}
	if len(verifier) < 43 || len(verifier) > 128 {
		t.Errorf("verifier length %d outside RFC 7636 bounds", len(verifier))
	}
}

func TestHandleGitHubLogin_NotConfigured(t *testing.T) {
	h := New(newMockStore(), nil, "", "", testKeys, true, nil)
	rec := httptest.NewRecorder()

	h.HandleGitHubLogin(rec, httptest.NewRequest(http.MethodGet, "/auth/github", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 without an OAuth app", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Errorf("unexpected redirect to %s", loc)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Error("no oauth_state cookie should be set without an OAuth app")
	}
}

func TestHandleTestLogin_Disabled(t *testing.T) {
	// TEST_MODE is not set — should return 404.
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}

	h := newHandler(st)
	req := httptest.NewRequest(http.MethodGet, "/auth/test-login?player_id="+playerID.String(), nil)
	w := httptest.NewRecorder()
	h.HandleTestLogin(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404 when TEST_MODE is off", w.Code)
	}
}

func TestHandleTestLogin_Enabled(t *testing.T) {
	t.Setenv("TEST_MODE", "true")

	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}

	h := newHandler(st)
	req := httptest.NewRequest(http.MethodGet, "/auth/test-login?player_id="+playerID.String(), nil)
	w := httptest.NewRecorder()
	h.HandleTestLogin(w, req)

	if w.Code != http.StatusNoContent {
		t.Errorf("status = %d, want 204", w.Code)
	}

	cookies := w.Result().Cookies()
	found := false
	for _, c := range cookies {
		if c.Name == middleware.CookieName {
			found = true
			if c.Value == "" {
				t.Error("expected non-empty session cookie")
			}
		}
	}
	if !found {
		t.Error("expected session cookie to be set")
	}
}

func TestHandleTestLogin_InvalidPlayerID(t *testing.T) {
	t.Setenv("TEST_MODE", "true")

	h := newHandler(newMockStore())
	req := httptest.NewRequest(http.MethodGet, "/auth/test-login?player_id=not-a-uuid", nil)
	w := httptest.NewRecorder()
	h.HandleTestLogin(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestHandleTestLogin_PlayerNotFound(t *testing.T) {
	t.Setenv("TEST_MODE", "true")

	h := newHandler(newMockStore())
	req := httptest.NewRequest(http.MethodGet, "/auth/test-login?player_id="+uuid.New().String(), nil)
	w := httptest.NewRecorder()
	h.HandleTestLogin(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
}

func TestSanitizeUsername(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Alice", "alice"},
		{"user-name", "user_name"},
		{"user.name!", "username"},
		{"test_123", "test_123"},
		{"UPPER", "upper"},
	}
	for _, tt := range tests {
		got := sanitizeUsername(tt.input)
		if got != tt.want {
			t.Errorf("sanitizeUsername(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// unavailableSigner is a remote signer whose service is down.
type unavailableSigner struct{ authjwt.Signer }

func (unavailableSigner) Available(context.Context) error { return errors.New("openbao: status 503") }

// With the signing service down, refresh answers 503 before rotating, so
// the same refresh token still works once the service is back.
func TestHandleRefresh_SignerDownLeavesTokenValid(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	sessID, tok := st.newFamily(t, playerID)

	local := h.keys.Signer
	h.keys.Signer = unavailableSigner{local}
	st.now = func() time.Time { return time.Now().Add(-time.Hour) }
	if rec := refreshWith(h, tok); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", rec.Code, rec.Body.String())
	}

	h.keys.Signer = local
	st.now = time.Now
	if rec := refreshWith(h, tok); rec.Code != http.StatusNoContent {
		t.Fatalf("retry after the outage: %d %s", rec.Code, rec.Body.String())
	}
	if !st.familyActive(sessID) {
		t.Fatal("family revoked by the failed refresh")
	}
}
