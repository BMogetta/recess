package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

// tokenServer issues a new session cookie on every bot login and accepts only
// the newest one, the way an expired access token is refused.
type tokenServer struct {
	mu     sync.Mutex
	logins int
}

func (s *tokenServer) current() string { return fmt.Sprintf("tok%d", s.logins) }

func (s *tokenServer) authorized(r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ck, err := r.Cookie("recess_session")
	return err == nil && ck.Value == s.current()
}

func (s *tokenServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/bot-login", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Bot-Secret") != "secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		s.mu.Lock()
		s.logins++
		tok := s.current()
		s.mu.Unlock()
		// Same flags auth-service sets. The jar still replays a Secure
		// cookie to the plain-http test server because it is on loopback.
		http.SetCookie(w, &http.Cookie{Name: "recess_session", Value: tok, Path: "/", HttpOnly: true, Secure: true})
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !s.authorized(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/ws/") {
			c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			if err == nil {
				_ = c.Close()
			}
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	return mux
}

// expire makes the cookie the client holds stale, like a token past its
// 15-minute lifetime.
func (s *tokenServer) expire() {
	s.mu.Lock()
	s.logins++
	s.mu.Unlock()
}

// A resident bot outlives its access token. Every call must log in again on
// 401 and succeed instead of failing until the process restarts.
func TestClient_ReloginOnExpiredToken(t *testing.T) {
	ts := &tokenServer{}
	srv := httptest.NewServer(ts.handler())
	defer srv.Close()

	c, err := New(srv.URL, uuid.New(), Options{BotSecret: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := c.Login(ctx); err != nil {
		t.Fatal(err)
	}

	calls := map[string]func() error{
		"JoinQueue":  func() error { return c.JoinQueue(ctx) },
		"LeaveQueue": func() error { return c.LeaveQueue(ctx) },
		"MarkReady":  func() error { _, err := c.MarkReady(ctx, "s1"); return err },
		"GetSession": func() error { _, err := c.GetSession(ctx, "s1"); return err },
		"Move": func() error {
			err := c.Move(ctx, "s1", map[string]any{"cell": 1})
			return err
		},
		"DialPlayerWS": func() error {
			conn, err := c.DialPlayerWS(ctx)
			if err == nil {
				_ = conn.Close()
			}
			return err
		},
	}
	for name, call := range calls {
		ts.expire()
		before := ts.logins
		if err := call(); err != nil {
			t.Errorf("%s with an expired token: %v", name, err)
			continue
		}
		if ts.logins != before+1 {
			t.Errorf("%s: %d logins, want exactly one re-login", name, ts.logins-before)
		}
	}
}

// A wrong secret must surface as an error, not loop.
func TestClient_ReloginFailureIsReported(t *testing.T) {
	ts := &tokenServer{}
	srv := httptest.NewServer(ts.handler())
	defer srv.Close()

	c, err := New(srv.URL, uuid.New(), Options{BotSecret: "wrong"})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.JoinQueue(context.Background()); err == nil || !strings.Contains(err.Error(), "re-login") {
		t.Fatalf("want a re-login error, got %v", err)
	}
}

// /auth/bot-login is not routed through Traefik: the bot signs in on
// auth-service directly and must replay those cookies to the API origin, on
// HTTP requests and on the WebSocket dial alike.
func TestClient_BotLoginOnSeparateAuthOrigin(t *testing.T) {
	ts := &tokenServer{}
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/bot-login" {
			http.NotFound(w, r)
			return
		}
		ts.handler().ServeHTTP(w, r)
	}))
	defer auth.Close()
	// The API origin must not serve bot login: Traefik no longer routes it.
	apiOnly := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/bot-login" {
			http.NotFound(w, r)
			return
		}
		ts.handler().ServeHTTP(w, r)
	}))
	defer apiOnly.Close()

	c, err := New(apiOnly.URL, uuid.New(), Options{BotSecret: "secret", AuthURL: auth.URL + "/"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := c.Login(ctx); err != nil {
		t.Fatalf("login on the auth origin: %v", err)
	}
	if err := c.JoinQueue(ctx); err != nil {
		t.Fatalf("API call with the auth origin's cookie: %v", err)
	}
	if ts.logins != 1 {
		t.Errorf("logins = %d, want 1 (the cookie must be accepted without a re-login)", ts.logins)
	}
	conn, err := c.DialPlayerWS(ctx)
	if err != nil {
		t.Fatalf("WebSocket dial with the auth origin's cookie: %v", err)
	}
	_ = conn.Close()
	// The dial logs in first so the socket starts with a full token lifetime,
	// and the fresh cookie from the auth origin is the one it presents.
	if ts.logins != 2 {
		t.Errorf("logins = %d after the dial, want 2 (one fresh login per dial)", ts.logins)
	}
}

// A 409 on a move is reported as a conflict, so a bot can tell "already
// committed in this phase" from a failure worth retrying.
func TestMove_ConflictIsReported(t *testing.T) {
	status := http.StatusConflict
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/bot-login" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.Error(w, "already committed", status)
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, uuid.New(), Options{BotSecret: "s"})
	if err != nil {
		t.Fatal(err)
	}
	err = c.Move(context.Background(), "s1", map[string]any{"pick": 1})
	if !IsConflict(err) {
		t.Fatalf("Move error %v, want a conflict", err)
	}
	status = http.StatusInternalServerError
	if err := c.Move(context.Background(), "s1", map[string]any{"pick": 1}); err == nil || IsConflict(err) {
		t.Fatalf("Move error %v, want a non-conflict failure", err)
	}
}

// Commit names its phase in the move body; Move sends no phase, as before.
func TestCommit_NamesThePhase(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/bot-login" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		_, _ = w.Write([]byte(`{"move_number":0,"is_over":false,"committed":true}`))
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, uuid.New(), Options{BotSecret: "s"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := c.Commit(ctx, "s1", 4, map[string]any{"pick": 1}); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := c.Move(ctx, "s1", map[string]any{"cell": 1}); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if len(bodies) != 2 {
		t.Fatalf("%d move requests, want 2", len(bodies))
	}
	if got, ok := bodies[0]["phase"].(float64); !ok || got != 4 {
		t.Errorf("commit phase = %v, want 4", bodies[0]["phase"])
	}
	if _, ok := bodies[1]["phase"]; ok {
		t.Errorf("a plain move sent a phase: %v", bodies[1])
	}
}

// GetRoomPlayers reads each seat's is_bot and reports a failed or garbled
// answer as an error.
func TestGetRoomPlayers(t *testing.T) {
	body := `{"players":[{"id":"h","is_bot":false},{"id":"b","is_bot":true}]}`
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/bot-login" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.URL.Path != "/api/v1/rooms/r1" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, uuid.New(), Options{BotSecret: "s"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	players, err := c.GetRoomPlayers(ctx, "r1")
	if err != nil {
		t.Fatalf("GetRoomPlayers: %v", err)
	}
	if len(players) != 2 || players[0] != (RoomPlayer{ID: "h"}) || players[1] != (RoomPlayer{ID: "b", IsBot: true}) {
		t.Fatalf("players = %+v", players)
	}
	status = http.StatusForbidden
	if _, err := c.GetRoomPlayers(ctx, "r1"); err == nil {
		t.Error("a 403 was not reported")
	}
	status, body = http.StatusOK, "not json"
	if _, err := c.GetRoomPlayers(ctx, "r1"); err == nil {
		t.Error("a garbled answer was not reported")
	}
}
