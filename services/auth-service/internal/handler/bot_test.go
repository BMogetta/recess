package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/shared/middleware"
)

// postBotLogin sends the request through the mounted routes, so the secret
// check and the body schema run as in production.
func postBotLogin(t *testing.T, h *Handler, secret, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	h.Mount(r, func(next http.Handler) http.Handler { return next }, testSchemas(t))
	req := httptest.NewRequest(http.MethodPost, "/auth/bot-login", bytes.NewReader([]byte(body)))
	if secret != "" {
		req.Header.Set("X-Bot-Secret", secret)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestHandleBotLogin_SchemaRejectsMalformedBodies(t *testing.T) {
	t.Setenv("BOT_SERVICE_SECRET", "correct-horse")
	st := newMockStore()
	botID := uuid.New()
	st.players[botID] = Player{ID: botID, Username: "bot_easy_1", Role: "player", IsBot: true}

	for name, body := range map[string]string{
		"unknown field":      `{"player_id":"` + botID.String() + `","role":"owner"}`,
		"missing player_id":  `{}`,
		"player_id not uuid": `{"player_id":"bot_easy_1"}`,
		"player_id a number": `{"player_id":42}`,
		"array body":         `["` + botID.String() + `"]`,
	} {
		t.Run(name, func(t *testing.T) {
			w := postBotLogin(t, newHandler(st), "correct-horse", body)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", w.Code)
			}
			if ct := w.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, want the validator's JSON error", ct)
			}
		})
	}
}

// The secret is checked before the body, so a caller without it gets 401
// for a malformed body too.
func TestHandleBotLogin_SecretCheckedBeforeSchema(t *testing.T) {
	t.Setenv("BOT_SERVICE_SECRET", "correct-horse")
	w := postBotLogin(t, newHandler(newMockStore()), "wrong-secret", `not json`)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestHandleBotLogin_SecretUnset_Rejects(t *testing.T) {
	// BOT_SERVICE_SECRET unset → endpoint is effectively disabled.
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "bot_easy_1", Role: "player", IsBot: true}

	h := newHandler(st)
	w := postBotLogin(t, h, "anything", `{"player_id":"`+playerID.String()+`"}`)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 when BOT_SERVICE_SECRET is unset", w.Code)
	}
}

func TestHandleBotLogin_SecretMismatch_Rejects(t *testing.T) {
	t.Setenv("BOT_SERVICE_SECRET", "correct-horse")

	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "bot_easy_1", Role: "player", IsBot: true}

	h := newHandler(st)
	w := postBotLogin(t, h, "wrong-secret", `{"player_id":"`+playerID.String()+`"}`)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 on secret mismatch", w.Code)
	}
}

func TestHandleBotLogin_MissingSecretHeader_Rejects(t *testing.T) {
	t.Setenv("BOT_SERVICE_SECRET", "correct-horse")

	h := newHandler(newMockStore())
	w := postBotLogin(t, h, "", `{"player_id":"`+uuid.New().String()+`"}`)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 when header missing", w.Code)
	}
}

func TestHandleBotLogin_InvalidBody(t *testing.T) {
	t.Setenv("BOT_SERVICE_SECRET", "correct-horse")

	h := newHandler(newMockStore())
	w := postBotLogin(t, h, "correct-horse", `not json`)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 for bad JSON", w.Code)
	}
}

func TestHandleBotLogin_InvalidPlayerID(t *testing.T) {
	t.Setenv("BOT_SERVICE_SECRET", "correct-horse")

	h := newHandler(newMockStore())
	w := postBotLogin(t, h, "correct-horse", `{"player_id":"not-a-uuid"}`)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 for bad uuid", w.Code)
	}
}

func TestHandleBotLogin_PlayerNotFound(t *testing.T) {
	t.Setenv("BOT_SERVICE_SECRET", "correct-horse")

	h := newHandler(newMockStore())
	w := postBotLogin(t, h, "correct-horse", `{"player_id":"`+uuid.New().String()+`"}`)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404 for unknown player", w.Code)
	}
}

func TestHandleBotLogin_NonBotPlayer_Rejects(t *testing.T) {
	t.Setenv("BOT_SERVICE_SECRET", "correct-horse")

	st := newMockStore()
	playerID := uuid.New()
	// Human player — even with a valid secret, must not be allowed to log in.
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player", IsBot: false}

	h := newHandler(st)
	w := postBotLogin(t, h, "correct-horse", `{"player_id":"`+playerID.String()+`"}`)

	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403 when target player is not a bot", w.Code)
	}
}

func TestHandleBotLogin_Success(t *testing.T) {
	t.Setenv("BOT_SERVICE_SECRET", "correct-horse")

	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "bot_medium_1", Role: "player", IsBot: true}

	h := newHandler(st)
	w := postBotLogin(t, h, "correct-horse", `{"player_id":"`+playerID.String()+`"}`)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", w.Code)
	}

	cookies := w.Result().Cookies()
	var gotSession bool
	for _, c := range cookies {
		if c.Name == middleware.CookieName {
			gotSession = true
			if c.Value == "" {
				t.Error("session cookie is empty")
			}
		}
	}
	if !gotSession {
		t.Error("expected session cookie to be set")
	}
}

func TestHandleBotLogin_BannedBot_Rejects(t *testing.T) {
	t.Setenv("BOT_SERVICE_SECRET", "correct-horse")
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "bot_hard_1", Role: "player", IsBot: true}
	st.bannedPlayers[playerID] = true

	w := postBotLogin(t, newHandler(st), "correct-horse", `{"player_id":"`+playerID.String()+`"}`)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == middleware.CookieName {
			t.Fatal("banned bot received a session cookie")
		}
	}
}

// /auth/bot-login is internal: a request that came through a proxy (Traefik
// always adds X-Forwarded-For) gets 404 even with the right secret.
func TestBotLogin_RefusesProxiedRequests(t *testing.T) {
	t.Setenv("BOT_SERVICE_SECRET", "correct-horse")
	st := newMockStore()
	botID := uuid.New()
	st.players[botID] = Player{ID: botID, Username: "bot_easy_1", Role: "player", IsBot: true}
	h := newHandler(st)
	r := chi.NewRouter()
	h.Mount(r, func(next http.Handler) http.Handler { return next }, testSchemas(t))

	for _, hdr := range []string{"X-Forwarded-For", "X-Forwarded-Host", "X-Real-Ip", "Forwarded"} {
		req := httptest.NewRequest(http.MethodPost, "/auth/bot-login",
			bytes.NewReader([]byte(`{"player_id":"`+botID.String()+`"}`)))
		req.Header.Set("X-Bot-Secret", "correct-horse")
		req.Header.Set(hdr, "203.0.113.7")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound || w.Header().Get("X-Internal-Only") != "refused" {
			t.Errorf("%s set: status %d, X-Internal-Only %q; want 404 refused", hdr, w.Code, w.Header().Get("X-Internal-Only"))
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/auth/bot-login",
		bytes.NewReader([]byte(`{"player_id":"`+botID.String()+`"}`)))
	req.Header.Set("X-Bot-Secret", "correct-horse")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("direct internal call: status %d, want 204", w.Code)
	}
}
