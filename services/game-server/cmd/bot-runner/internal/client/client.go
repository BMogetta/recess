// Package client is the HTTP + WebSocket client the bot-runner uses to
// authenticate as a bot player, join ranked matchmaking, and submit moves.
//
// It is intentionally small and sync-per-bot — each bot owns one Client.
// Cookies from /auth/test-login are kept in an http.CookieJar and replayed on
// both HTTP requests and the WebSocket dial, so the ws-gateway sees the same
// session identity as the HTTP side.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

// Client is the per-bot API client. It is not safe for concurrent use by
// multiple goroutines; each bot goroutine owns its own Client.
type Client struct {
	baseURL   string
	wsURL     string
	playerID  uuid.UUID
	botSecret string // when set, Login uses /auth/bot-login instead of test-login
	authURL   string // origin of auth-service for bot-login
	http      *http.Client
}

// Options configures optional Client behavior.
type Options struct {
	// BotSecret, when non-empty, makes Login call /auth/bot-login with an
	// X-Bot-Secret header. Empty falls back to /auth/test-login, which only
	// works when the auth-service runs with TEST_MODE=true.
	BotSecret string
	// AuthURL is auth-service's origin on the internal network (for example
	// http://auth-service:8081). /auth/bot-login is not routed through
	// Traefik, so bot login goes there directly. Empty means baseURL.
	AuthURL string
}

// New constructs a Client for a single bot player.
//
// baseURL is the HTTP origin (e.g. http://localhost). The WS URL is derived
// by swapping the scheme (http→ws, https→wss). The cookie jar is fresh per
// Client — bots do not share session state.
func New(baseURL string, playerID uuid.UUID, opts ...Options) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("bot-runner/client: cookie jar: %w", err)
	}

	baseURL = strings.TrimRight(baseURL, "/")
	wsURL := "ws" + strings.TrimPrefix(baseURL, "http") // http→ws, https→wss

	var o Options
	if len(opts) > 0 {
		o = opts[0]
	}

	authURL := strings.TrimRight(o.AuthURL, "/")
	if authURL == "" {
		authURL = baseURL
	}

	return &Client{
		baseURL:   baseURL,
		wsURL:     wsURL,
		playerID:  playerID,
		botSecret: o.BotSecret,
		authURL:   authURL,
		http: &http.Client{
			Timeout: 15 * time.Second,
			Jar:     jar,
		},
	}, nil
}

// PlayerID returns the bot's player UUID.
func (c *Client) PlayerID() uuid.UUID { return c.playerID }

// Login obtains a session cookie for the bot. Prefers /auth/bot-login when
// a BotSecret is configured; otherwise falls back to /auth/test-login (only
// works when the auth-service runs with TEST_MODE=true).
func (c *Client) Login(ctx context.Context) error {
	if c.botSecret != "" {
		return c.botLogin(ctx)
	}
	return c.testLogin(ctx)
}

// botLogin signs in on auth-service directly and stores the session cookies
// it returns for baseURL, where every other request and the WebSocket dial
// go. The cookies are copied without their Secure flag: they live only in
// this client's jar, and an internal baseURL may be plain http.
func (c *Client) botLogin(ctx context.Context) error {
	body, _ := json.Marshal(map[string]string{"player_id": c.playerID.String()})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.authURL+"/auth/bot-login", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Bot-Secret", c.botSecret)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("bot-login: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bot-login: unexpected status %d", resp.StatusCode)
	}
	if c.authURL == c.baseURL {
		return nil // the jar already holds them for baseURL
	}
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return fmt.Errorf("bot-login: parse base url: %w", err)
	}
	cookies := make([]*http.Cookie, 0, len(resp.Cookies()))
	for _, ck := range resp.Cookies() {
		cookies = append(cookies, &http.Cookie{
			Name: ck.Name, Value: ck.Value, Path: ck.Path, MaxAge: ck.MaxAge, HttpOnly: ck.HttpOnly,
		})
	}
	c.http.Jar.SetCookies(base, cookies)
	return nil
}

func (c *Client) testLogin(ctx context.Context) error {
	u := fmt.Sprintf("%s/auth/test-login?player_id=%s", c.baseURL, c.playerID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("test-login: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("test-login: unexpected status %d", resp.StatusCode)
	}
	return nil
}

// JoinQueue issues POST /api/v1/queue. The response body is discarded —
// callers wait on the player WS for match_found instead of polling.
func (c *Client) JoinQueue(ctx context.Context) error {
	return c.postNoBody(ctx, "/api/v1/queue")
}

// LeaveQueue issues DELETE /api/v1/queue. Used by backfill-mode bots to
// withdraw when no match materialized within the wait window (typically
// because a second human arrived and got paired with the first).
func (c *Client) LeaveQueue(ctx context.Context) error {
	resp, err := c.do(ctx, http.MethodDelete, "/api/v1/queue", nil)
	if err != nil {
		return fmt.Errorf("leave queue: %w", err)
	}
	defer resp.Body.Close()
	// 204 (dequeued) and 404 (already out) are both success for the caller.
	if resp.StatusCode >= 400 && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("leave queue: status %d", resp.StatusCode)
	}
	return nil
}

// AcceptMatch issues POST /api/v1/queue/accept with the given match ID.
func (c *Client) AcceptMatch(ctx context.Context, matchID string) error {
	body, _ := json.Marshal(map[string]string{"match_id": matchID})
	return c.postJSON(ctx, "/api/v1/queue/accept", body, http.StatusNoContent)
}

// StatusError is an unexpected HTTP status from the API.
type StatusError struct {
	Path   string
	Status int
	Want   int
	Body   string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: got status %d, want %d: %s", e.Path, e.Status, e.Want, e.Body)
}

// IsConflict reports whether err is a 409 answer. For a move in a
// simultaneous phase it means the bot already committed in this phase, the
// phase was revealed first, the game ended or the game is paused.
func IsConflict(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Status == http.StatusConflict
}

// Move submits a move to an active session. payload is the game-specific
// move payload that went through bot.DecideMove. In a simultaneous phase the
// move is a commit; a second commit in the same phase fails with a 409
// (IsConflict).
func (c *Client) Move(ctx context.Context, sessionID string, payload map[string]any) error {
	return c.postMove(ctx, sessionID, map[string]any{"payload": payload})
}

// Commit submits the bot's move for the simultaneous phase phaseID. The
// server refuses it with a 409 (IsConflict) when that phase is no longer
// open, so a pick made for a phase that was revealed meanwhile never lands
// in the next one.
func (c *Client) Commit(ctx context.Context, sessionID string, phaseID int, payload map[string]any) error {
	return c.postMove(ctx, sessionID, map[string]any{"payload": payload, "phase": phaseID})
}

func (c *Client) postMove(ctx context.Context, sessionID string, req map[string]any) error {
	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal move: %w", err)
	}
	return c.postJSON(ctx, "/api/v1/sessions/"+sessionID+"/move", body, http.StatusOK)
}

// ReadyResult is the answer to a ready vote.
type ReadyResult struct {
	ReadyPlayers []string `json:"ready_players"`
	Required     int      `json:"required"`
	AllReady     bool     `json:"all_ready"`
}

// Started reports whether every participant is ready, so the game is on.
// all_ready is only true for the vote that completed the set; a vote cast
// after it still sees every player in ready_players.
func (r ReadyResult) Started() bool {
	return r.AllReady || (r.Required > 0 && len(r.ReadyPlayers) >= r.Required)
}

// MarkReady votes the bot ready on the session. The game only starts once all
// participants have voted; the ready timeout aborts the session if someone
// misses it. In Phase 1 the bot votes immediately after joining the room.
func (c *Client) MarkReady(ctx context.Context, sessionID string) (ReadyResult, error) {
	var out ReadyResult
	resp, err := c.do(ctx, http.MethodPost, "/api/v1/sessions/"+sessionID+"/ready", nil)
	if err != nil {
		return out, fmt.Errorf("ready: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return out, fmt.Errorf("ready: status %d", resp.StatusCode)
	}
	// An unreadable body only loses the shortcut; the caller still waits
	// for game_ready.
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out, nil
}

// GetSession returns the current session envelope (session + state + result)
// as raw JSON. Callers decode it into their local struct.
func (c *Client) GetSession(ctx context.Context, sessionID string) ([]byte, error) {
	resp, err := c.do(ctx, http.MethodGet, "/api/v1/sessions/"+sessionID, nil)
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get session: status %d", resp.StatusCode)
	}
	buf := new(bytes.Buffer)
	if _, err := buf.ReadFrom(resp.Body); err != nil {
		return nil, fmt.Errorf("get session: read body: %w", err)
	}
	return buf.Bytes(), nil
}

// RoomPlayer is the subset of a room's player (GET /rooms/{roomID}) the bot
// reads.
type RoomPlayer struct {
	ID    string `json:"id"`
	IsBot bool   `json:"is_bot"`
}

// GetRoomPlayers returns the players seated in roomID.
func (c *Client) GetRoomPlayers(ctx context.Context, roomID string) ([]RoomPlayer, error) {
	resp, err := c.do(ctx, http.MethodGet, "/api/v1/rooms/"+roomID, nil)
	if err != nil {
		return nil, fmt.Errorf("get room: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get room: status %d", resp.StatusCode)
	}
	var view struct {
		Players []RoomPlayer `json:"players"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&view); err != nil {
		return nil, fmt.Errorf("get room: decode: %w", err)
	}
	return view.Players, nil
}

// DialPlayerWS opens a WebSocket to the player channel
// (/ws/players/{playerID}). Queue and match events arrive here.
func (c *Client) DialPlayerWS(ctx context.Context) (*websocket.Conn, error) {
	return c.dialWS(ctx, fmt.Sprintf("/ws/players/%s", c.playerID))
}

// DialRoomWS opens a WebSocket to the room channel (/ws/rooms/{roomID}).
// Game events (move_applied, game_over) arrive here.
func (c *Client) DialRoomWS(ctx context.Context, roomID string) (*websocket.Conn, error) {
	return c.dialWS(ctx, fmt.Sprintf("/ws/rooms/%s", roomID))
}

// --- internals --------------------------------------------------------------

// do sends an authenticated request. The access token lives 15 minutes and a
// bot plays for longer than that, so a 401 logs in again and retries once.
func (c *Client) do(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	resp, err := c.send(ctx, method, path, body)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	_ = resp.Body.Close()
	if err := c.Login(ctx); err != nil {
		return nil, fmt.Errorf("re-login after 401: %w", err)
	}
	return c.send(ctx, method, path, body)
}

func (c *Client) send(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rd)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.http.Do(req)
}

func (c *Client) postNoBody(ctx context.Context, path string) error {
	resp, err := c.do(ctx, http.MethodPost, path, nil)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("%s: status %d", path, resp.StatusCode)
	}
	return nil
}

func (c *Client) postJSON(ctx context.Context, path string, body []byte, wantStatus int) error {
	resp, err := c.do(ctx, http.MethodPost, path, body)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(resp.Body)
		return &StatusError{Path: path, Status: resp.StatusCode, Want: wantStatus, Body: strings.TrimSpace(buf.String())}
	}
	return nil
}

// dialWS opens a WebSocket with a freshly issued access token, logging in
// again once if the handshake is still refused with 401. ws-gateway closes a
// socket when its token expires (close code 4001), so a socket opened with a
// token that is already minutes old would be cut short mid-game.
func (c *Client) dialWS(ctx context.Context, path string) (*websocket.Conn, error) {
	if err := c.Login(ctx); err != nil {
		return nil, fmt.Errorf("login before dial: %w", err)
	}
	conn, status, err := c.dialWSOnce(ctx, path)
	if status != http.StatusUnauthorized {
		return conn, err
	}
	if err := c.Login(ctx); err != nil {
		return nil, fmt.Errorf("re-login after 401: %w", err)
	}
	conn, _, err = c.dialWSOnce(ctx, path)
	return conn, err
}

func (c *Client) dialWSOnce(ctx context.Context, path string) (*websocket.Conn, int, error) {
	u, err := url.Parse(c.wsURL + path)
	if err != nil {
		return nil, 0, fmt.Errorf("parse ws url: %w", err)
	}

	// Replay cookies from the jar on the WS dial so ws-gateway sees the same
	// session the HTTP client authenticated.
	cookies := c.http.Jar.Cookies(&url.URL{
		Scheme: strings.Replace(u.Scheme, "ws", "http", 1),
		Host:   u.Host,
		Path:   "/",
	})
	header := http.Header{}
	for _, ck := range cookies {
		header.Add("Cookie", ck.String())
	}
	// Origin must match ALLOWED_ORIGINS on ws-gateway (default http://localhost
	// in compose). Gorilla's Dialer does not populate it automatically — a
	// missing Origin against a restrictive CheckOrigin yields 403.
	header.Set("Origin", c.baseURL)

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, resp, err := dialer.DialContext(ctx, u.String(), header)
	status := 0
	if resp != nil {
		status = resp.StatusCode
		_ = resp.Body.Close()
	}
	if err != nil {
		return nil, status, fmt.Errorf("dial %s (status %d): %w", path, status, err)
	}
	return conn, http.StatusSwitchingProtocols, nil
}
