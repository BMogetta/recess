package handler

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	authjwt "github.com/recess/auth-service/internal/jwt"
	"github.com/recess/shared/clientip"
	"github.com/recess/shared/featureflags"
	"github.com/recess/shared/middleware"
)

// Store is the minimal DB interface auth-service needs.
// Implemented by the real store (pgx) and a mock in tests.
type Store interface {
	IsEmailAllowed(ctx context.Context, email string) (bool, error)
	UpsertOAuthIdentity(ctx context.Context, params UpsertOAuthParams) (OAuthIdentity, error)
	// GetPlayer returns ErrPlayerNotFound when no live player has that ID.
	GetPlayer(ctx context.Context, id uuid.UUID) (Player, error)
	// CreateFamily starts a refresh token family (a player_sessions row)
	// with its first refresh token and returns the family ID (sid).
	CreateFamily(ctx context.Context, params CreateSessionParams) (uuid.UUID, error)
	// FindRefreshFamily returns the family a refresh token belongs to,
	// without changing anything. It returns ErrRefreshTokenUnknown or
	// ErrFamilyInactive like RotateRefreshToken.
	FindRefreshFamily(ctx context.Context, tokenHash []byte) (RefreshFamily, error)
	// RotateRefreshToken exchanges a refresh token within its family. It
	// returns ErrRefreshTokenUnknown or ErrFamilyInactive when the token
	// cannot be exchanged, and revokes the family on reuse.
	RotateRefreshToken(ctx context.Context, params RotateParams) (RotateResult, error)
	// RevokeFamily revokes one family, scoped to the player that owns it.
	// It reports whether an active family was revoked.
	RevokeFamily(ctx context.Context, sessionID, playerID uuid.UUID, reason string) (bool, error)
	// RevokeAllFamilies revokes every active family of the player and
	// returns their IDs, plus families revoked within the denylist TTL.
	RevokeAllFamilies(ctx context.Context, playerID uuid.UUID, reason string) ([]uuid.UUID, error)
	CheckActiveBan(ctx context.Context, playerID uuid.UUID) (bool, error)
}

// CreateSessionParams holds data for a new refresh token family.
type CreateSessionParams struct {
	PlayerID       uuid.UUID
	UserAgent      string
	AcceptLanguage string
	IPAddress      string
	ExpiresAt      time.Time
	// TokenHash is the hash of the family's first refresh token.
	TokenHash []byte
}

// UpsertOAuthParams mirrors store.UpsertOAuthParams without importing the monolith store.
type UpsertOAuthParams struct {
	Provider   string
	ProviderID string
	Email      string
	AvatarURL  *string
	Username   string
}

// OAuthIdentity is the minimal shape auth-service cares about.
type OAuthIdentity struct {
	PlayerID uuid.UUID
}

// Player is the minimal shape auth-service cares about.
type Player struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
	Role     string    `json:"role"`
	IsBot    bool      `json:"is_bot"`
}

// ErrPlayerNotFound means no live (not soft-deleted) player has the ID.
// Any other GetPlayer error is a failure to read, not an answer.
var ErrPlayerNotFound = errors.New("player not found")

// Handler holds dependencies for all auth routes.
type Handler struct {
	store        Store
	revoker      SessionRevoker
	clientID     string
	clientSecret string
	keys         Keys
	secure       bool
	flags        featureflags.Checker
	// trusted are the proxy networks whose X-Forwarded-For entries are
	// skipped when finding the visitor's address (TRUSTED_PROXY_CIDRS).
	trusted []netip.Prefix
}

// Keys is the key material the handler works with. Each field has one
// purpose; none is reused for another.
type Keys struct {
	// Signer signs access tokens: JWT_SIGNING_KEY in memory, or a key in
	// OpenBao transit (JWT_SIGNER).
	Signer authjwt.Signer
	// Verifier checks access tokens on logout and behind authMW
	// (JWT_PUBLIC_KEYS, which must include the signer's public key).
	Verifier *middleware.TokenVerifier
	// Refresh keys the refresh token successor HMAC (derived from
	// AUTH_KEY_SEED).
	Refresh []byte
	// OAuthState keys the oauth_state cookie MAC (derived from
	// AUTH_KEY_SEED).
	OAuthState []byte
}

// remoteSigner is a Signer that signs through another service and can tell
// whether that service is usable now (authjwt.TransitSigner).
type remoteSigner interface {
	Available(ctx context.Context) error
}

// ErrCodeSigningUnavailable is the error code sign-in and refresh answer
// (503, or the callback's ?error= redirect) while access tokens cannot be
// signed, typically because OpenBao is down. Clients may retry it.
const ErrCodeSigningUnavailable = "signing_unavailable"

// errSigningUnavailable marks a sign-in or refresh that failed because the
// access token could not be signed.
var errSigningUnavailable = errors.New("token signing unavailable")

// Results of recess_auth_token_signings_total.
const (
	signResultSigned      = "signed"
	signResultFailed      = "failed"
	signResultUnavailable = "unavailable"
)

// tokenSignings counts access token signatures by outcome. OpenBao is not a
// readiness dependency, so this counter (and the AuthTokenSigningFailing
// alert on it) is where a signer outage shows up.
var tokenSignings = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "recess_auth_token_signings_total",
	Help: "Access token signatures on sign-in and refresh, by result: signed, failed (the signer returned an error) or unavailable (the pre-flight check refused before any state changed).",
}, []string{"result"})

// signerAvailable asks a remote signer whether it can sign now. A local
// signer always can. The error wraps errSigningUnavailable.
func (h *Handler) signerAvailable(ctx context.Context) error {
	remote, ok := h.keys.Signer.(remoteSigner)
	if !ok {
		return nil
	}
	if err := remote.Available(ctx); err != nil {
		tokenSignings.WithLabelValues(signResultUnavailable).Inc()
		return fmt.Errorf("%w: %w", errSigningUnavailable, err)
	}
	return nil
}

// signToken signs an access token and counts the outcome. The error wraps
// errSigningUnavailable.
func (h *Handler) signToken(ctx context.Context, player Player, sessionID uuid.UUID) (string, error) {
	token, err := h.keys.Signer.Sign(ctx, player.ID, player.Username, player.Role, sessionID)
	if err != nil {
		tokenSignings.WithLabelValues(signResultFailed).Inc()
		return "", fmt.Errorf("%w: %w", errSigningUnavailable, err)
	}
	tokenSignings.WithLabelValues(signResultSigned).Inc()
	return token, nil
}

// writeSigningUnavailable answers a JSON route that could not sign.
func writeSigningUnavailable(w http.ResponseWriter) {
	writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": ErrCodeSigningUnavailable})
}

// New constructs a Handler. flags may be nil — capability lookups fall back
// to a conservative zero state where every capability is false.
func New(st Store, revoker SessionRevoker, clientID, clientSecret string, keys Keys, secure bool, flags featureflags.Checker) *Handler {
	return &Handler{
		store:        st,
		revoker:      revoker,
		clientID:     clientID,
		clientSecret: clientSecret,
		keys:         keys,
		secure:       secure,
		flags:        flags,
		trusted:      defaultTrusted,
	}
}

// defaultTrusted is clientip.DefaultTrustedProxies parsed; the constant is
// valid, so the error is impossible.
var defaultTrusted, _ = clientip.ParseTrustedProxies(clientip.DefaultTrustedProxies)

// SetTrustedProxies replaces the proxy networks skipped when finding the
// visitor's address (clientip.FromRequest). New starts with
// clientip.DefaultTrustedProxies.
func (h *Handler) SetTrustedProxies(trusted []netip.Prefix) {
	h.trusted = trusted
}

// HandleGitHubLogin redirects the user to GitHub's OAuth consent screen.
// The request carries a PKCE S256 code challenge (RFC 7636); the verifier
// stays server-side in the signed oauth_state cookie, so a stolen
// authorization code cannot be exchanged without it.
func (h *Handler) HandleGitHubLogin(w http.ResponseWriter, r *http.Request) {
	// No OAuth app is configured only in TEST_MODE; GitHub would answer a
	// redirect without client_id with its own error page.
	if h.clientID == "" {
		http.Error(w, "github login is not configured", http.StatusServiceUnavailable)
		return
	}
	state, err := randomToken()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	verifier, err := newPKCEVerifier()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookie,
		Value:    encodeOAuthState(h.keys.OAuthState, state, verifier, time.Now()),
		Path:     "/auth",
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(oauthStateTTL.Seconds()),
	})

	q := url.Values{}
	q.Set("client_id", h.clientID)
	q.Set("scope", "read:user,user:email")
	q.Set("state", state)
	q.Set("code_challenge", pkceChallenge(verifier))
	q.Set("code_challenge_method", "S256")
	http.Redirect(w, r, githubAuthURL+"?"+q.Encode(), http.StatusTemporaryRedirect)
}

// Sign-in error codes the GitHub callback redirects with (/?error=<code>).
// The login page explains each one (frontend LOGIN_ERROR_CODES), so a new
// code needs its message there too. shared/testdata/auth/login_error_codes.json
// lists them for both test suites, which fail until all three agree.
const (
	// ErrCodeInvalidState: the state cookie is missing, expired, forged or
	// does not match (a stale consent page, another browser).
	ErrCodeInvalidState = "invalid_state"
	// ErrCodeAccessDenied: the player cancelled GitHub's consent screen.
	ErrCodeAccessDenied = "access_denied"
	// ErrCodeGitHubUnavailable: GitHub refused the code or did not answer.
	ErrCodeGitHubUnavailable = "github_unavailable"
	// ErrCodeEmailUnverified: the GitHub account has no verified primary
	// email, which the allow list needs.
	ErrCodeEmailUnverified = "email_unverified"
	// ErrCodeEmailNotAllowed: the email is not on the allow list.
	ErrCodeEmailNotAllowed = "email_not_allowed"
	// ErrCodeAccountBanned: the player has an active ban.
	ErrCodeAccountBanned = "account_banned"
	// ErrCodeInternal: a database or other internal failure.
	ErrCodeInternal = "internal_error"
)

// redirectLoginError ends the browser sign-in flow on the login page with an
// error code it explains.
func redirectLoginError(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, "/?error="+code, http.StatusTemporaryRedirect)
}

// HandleGitHubCallback handles the OAuth callback from GitHub. Every failure
// redirects to the login page with an error code (redirectLoginError), never
// a bare error page: the player lands here in the browser.
func (h *Handler) HandleGitHubCallback(w http.ResponseWriter, r *http.Request) {
	stateCookie, err := r.Cookie(oauthStateCookie)
	if err != nil {
		redirectLoginError(w, r, ErrCodeInvalidState)
		return
	}
	state, verifier, err := decodeOAuthState(h.keys.OAuthState, stateCookie.Value, time.Now())
	if err != nil || subtle.ConstantTimeCompare([]byte(state), []byte(r.URL.Query().Get("state"))) != 1 {
		redirectLoginError(w, r, ErrCodeInvalidState)
		return
	}
	// Clear the state cookie with the same attributes it was set with.
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookie,
		Path:     "/auth",
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})

	ctx := r.Context()
	code := r.URL.Query().Get("code")
	if code == "" {
		// GitHub redirects with error=access_denied, and no code, when the
		// player cancels the consent screen.
		if r.URL.Query().Get("error") == ErrCodeAccessDenied {
			redirectLoginError(w, r, ErrCodeAccessDenied)
			return
		}
		slog.WarnContext(ctx, "auth: callback without code", "github_error", r.URL.Query().Get("error"))
		redirectLoginError(w, r, ErrCodeGitHubUnavailable)
		return
	}

	accessToken, err := exchangeCode(ctx, h.clientID, h.clientSecret, code, verifier)
	if err != nil {
		slog.ErrorContext(ctx, "auth: exchange code", "error", err)
		redirectLoginError(w, r, ErrCodeGitHubUnavailable)
		return
	}

	ghUser, err := fetchGitHubUser(ctx, accessToken)
	if err != nil {
		slog.ErrorContext(ctx, "auth: fetch github user", "error", err)
		redirectLoginError(w, r, ErrCodeGitHubUnavailable)
		return
	}

	email, err := fetchPrimaryEmail(ctx, accessToken)
	if errors.Is(err, errNoVerifiedEmail) {
		redirectLoginError(w, r, ErrCodeEmailUnverified)
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "auth: fetch email", "error", err)
		redirectLoginError(w, r, ErrCodeGitHubUnavailable)
		return
	}

	allowed, err := h.store.IsEmailAllowed(ctx, email)
	if err != nil {
		slog.ErrorContext(ctx, "auth: check email", "error", err)
		redirectLoginError(w, r, ErrCodeInternal)
		return
	}
	if !allowed {
		slog.WarnContext(ctx, "auth: email not allowed", "email", maskEmail(email))
		redirectLoginError(w, r, ErrCodeEmailNotAllowed)
		return
	}

	avatarURL := ghUser.AvatarURL
	if !strings.HasPrefix(avatarURL, "https://avatars.githubusercontent.com/") {
		avatarURL = ""
	}
	identity, err := h.store.UpsertOAuthIdentity(ctx, UpsertOAuthParams{
		Provider:   "github",
		ProviderID: fmt.Sprintf("%d", ghUser.ID),
		Email:      email,
		AvatarURL:  &avatarURL,
		Username:   sanitizeUsername(ghUser.Login),
	})
	if err != nil {
		slog.ErrorContext(ctx, "auth: upsert identity", "error", err)
		redirectLoginError(w, r, ErrCodeInternal)
		return
	}

	player, err := h.store.GetPlayer(ctx, identity.PlayerID)
	if err != nil {
		slog.ErrorContext(ctx, "auth: get player", "player_id", identity.PlayerID, "error", err)
		redirectLoginError(w, r, ErrCodeInternal)
		return
	}

	// A ban revokes every refresh session, but the player could otherwise
	// sign in again and get fresh tokens.
	banned, err := h.store.CheckActiveBan(ctx, player.ID)
	if err != nil {
		slog.ErrorContext(ctx, "auth: check ban on login", "player_id", player.ID, "error", err)
		redirectLoginError(w, r, ErrCodeInternal)
		return
	}
	if banned {
		slog.WarnContext(ctx, "auth: login refused for banned player", "player_id", player.ID)
		redirectLoginError(w, r, ErrCodeAccountBanned)
		return
	}

	if err := h.startFamily(w, r, player); err != nil {
		slog.ErrorContext(ctx, "auth: start session", "player_id", player.ID, "error", err)
		code := ErrCodeInternal
		if errors.Is(err, errSigningUnavailable) {
			code = ErrCodeSigningUnavailable
		}
		redirectLoginError(w, r, code)
		return
	}
	http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
}

// startFamily starts a refresh token family for player and sets the access
// and refresh cookies. Every sign-in path (GitHub, bot, test) goes through
// it, so every access token carries a revocable sid. A remote signer is
// asked first, so a known outage creates no family; the error then wraps
// errSigningUnavailable.
func (h *Handler) startFamily(w http.ResponseWriter, r *http.Request, player Player) error {
	if err := h.signerAvailable(r.Context()); err != nil {
		return err
	}
	refresh, err := newRefreshToken()
	if err != nil {
		return err
	}
	sessionID, err := h.store.CreateFamily(r.Context(), CreateSessionParams{
		PlayerID:       player.ID,
		UserAgent:      r.UserAgent(),
		AcceptLanguage: r.Header.Get("Accept-Language"),
		IPAddress:      clientip.FromRequest(r, h.trusted),
		ExpiresAt:      time.Now().Add(middleware.RefreshTTL),
		TokenHash:      hashRefreshToken(refresh),
	})
	if err != nil {
		return fmt.Errorf("create family: %w", err)
	}
	token, err := h.signToken(r.Context(), player, sessionID)
	if err != nil {
		return err
	}
	authjwt.SetSessionCookie(w, token, h.secure)
	authjwt.SetRefreshCookie(w, refresh, h.secure)
	return nil
}

// HandleMe returns the currently authenticated player.
func (h *Handler) HandleMe(w http.ResponseWriter, r *http.Request) {
	playerID, ok := middleware.PlayerIDFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	player, err := h.store.GetPlayer(r.Context(), playerID)
	if errors.Is(err, ErrPlayerNotFound) {
		http.Error(w, "player not found", http.StatusNotFound)
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "auth: get player for /me", "player_id", playerID, "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(player)
}

// HandleCapabilities returns the server-computed capability map for the
// authenticated user. Pairs role (from JWT) with live feature-flag state so
// the frontend doesn't have to re-implement any gating logic. Must be kept
// small: only surface things the client genuinely needs to know about.
func (h *Handler) HandleCapabilities(w http.ResponseWriter, r *http.Request) {
	role, ok := middleware.RoleFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	caps := featureflags.Compute(h.flags, role)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(caps)
}

// HandleLogout revokes the browser's refresh token families and clears both
// cookies.
//
// POST /auth/logout and POST /auth/refresh/logout: mounted without the auth
// middleware. The families to revoke are the one named by the access
// token's sid claim and the one the refresh cookie belongs to; they are
// normally the same. The token only needs a valid signature, not to be
// unexpired, so a player idle past the access TTL can still log out.
//
// The refresh cookie covers an access token that cannot be verified (its key
// was rotated out of JWT_PUBLIC_KEYS, or it is missing) and one whose sid
// names no live family. It is path-scoped to /auth/refresh, so the browser
// sends it only to /auth/refresh/logout, which is the path the app calls. A
// request with neither gets 401 and leaves the cookies alone, so a
// cross-site form post cannot log anyone out: it carries no SameSite=Lax
// access cookie on a POST and never the SameSite=Strict refresh cookie.
//
// A failure to find or revoke a family answers 500 and keeps the cookies,
// so the client does not believe it signed out while a family stays usable.
//
// The families' access tokens go on the session denylist and their sockets
// are closed (player.session.revoked), so other tabs of the same browser,
// which share the cookies, are signed out too; other devices are not.
func (h *Handler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	fams, err := h.logoutFamilies(r)
	if errors.Is(err, errNoSession) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "auth: find family on logout", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	for _, fam := range fams {
		revoked, err := h.store.RevokeFamily(ctx, fam.SessionID, fam.PlayerID, RevokeReasonLogout)
		if err != nil {
			slog.ErrorContext(ctx, "auth: revoke family on logout", "session_id", fam.SessionID, "error", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if revoked {
			h.announceRevoked(ctx, fam.PlayerID, []uuid.UUID{fam.SessionID}, RevokeReasonLogout)
		}
	}
	authjwt.ClearAllCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

// errNoSession means a logout request names no session of this browser.
var errNoSession = errors.New("no session to log out")

// logoutFamilies lists the families a logout revokes: the access token's
// sid (when the token verifies and carries one) and the refresh cookie's
// family (when the cookie names a live one). It returns errNoSession when
// the request has neither a verifiable token nor a refresh cookie. An empty
// list with no error means the browser proved a session but nothing active
// is left to revoke; the cookies are still cleared then.
func (h *Handler) logoutFamilies(r *http.Request) ([]RefreshFamily, error) {
	var (
		fams   []RefreshFamily
		proven bool
	)
	if c, err := r.Cookie(middleware.CookieName); err == nil {
		if claims, err := h.keys.Verifier.VerifyIgnoringExpiry(c.Value); err == nil {
			proven = true
			if sessionID, err := uuid.Parse(claims.SessionID); err == nil {
				fams = append(fams, RefreshFamily{SessionID: sessionID, PlayerID: claims.PlayerID})
			}
		}
	}
	c, err := r.Cookie(middleware.RefreshCookieName)
	if err != nil || c.Value == "" {
		if !proven {
			return nil, errNoSession
		}
		return fams, nil
	}
	fam, err := h.store.FindRefreshFamily(r.Context(), hashRefreshToken(c.Value))
	if errors.Is(err, ErrRefreshTokenUnknown) || errors.Is(err, ErrFamilyInactive) {
		return fams, nil
	}
	if err != nil {
		return nil, err
	}
	if len(fams) == 0 || fams[0].SessionID != fam.SessionID {
		fams = append(fams, fam)
	}
	return fams, nil
}

// HandleRefresh exchanges the refresh token for a new access + refresh pair
// within the same family, so the access token's sid stays the same.
// POST /auth/refresh: no auth middleware (the access token may be expired).
//
// A token that was already exchanged means it leaked or was replayed: the
// whole family is revoked (RFC 9700 section 4.14.2) and the request gets 401.
// The one exception is the family's immediately previous token presented
// within RefreshGraceWindow of its rotation, which gets the same new refresh
// token again (a request that was in flight when another one rotated it).
//
// The access token is signed before the rotation: once rotated, the client
// only holds the old token, and presenting it again after the grace window
// revokes the family. Every failure before the rotation (signing, a
// database error) leaves the refresh token unexchanged and the cookies in
// place, so the client can retry later with the same token. Only an
// unknown, inactive, reused or banned session answers 401/403 and clears
// the cookies.
func (h *Handler) HandleRefresh(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(middleware.RefreshCookieName)
	if err != nil || cookie.Value == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing refresh token"})
		return
	}

	ctx := r.Context()
	// A signer that depends on another service (OpenBao transit) is asked
	// first, so a known outage costs no database work.
	if err := h.signerAvailable(ctx); err != nil {
		slog.ErrorContext(ctx, "auth: token signer unavailable on refresh", "error", err)
		writeSigningUnavailable(w)
		return
	}
	oldHash := hashRefreshToken(cookie.Value)
	fam, err := h.store.FindRefreshFamily(ctx, oldHash)
	if errors.Is(err, ErrRefreshTokenUnknown) || errors.Is(err, ErrFamilyInactive) {
		writeSessionExpired(w)
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "auth: find refresh family", "error", err)
		writeInternalError(w)
		return
	}

	// A ban revokes every family through player.banned, but that is
	// asynchronous: refuse here too.
	banned, err := h.store.CheckActiveBan(ctx, fam.PlayerID)
	if err != nil {
		slog.ErrorContext(ctx, "auth: check ban on refresh", "player_id", fam.PlayerID, "error", err)
		writeInternalError(w)
		return
	}
	if banned {
		if revoked, err := h.store.RevokeFamily(ctx, fam.SessionID, fam.PlayerID, RevokeReasonBanned); err != nil {
			slog.ErrorContext(ctx, "auth: revoke family of banned player", "session_id", fam.SessionID, "error", err)
		} else if revoked {
			h.announceRevoked(ctx, fam.PlayerID, []uuid.UUID{fam.SessionID}, RevokeReasonBanned)
		}
		authjwt.ClearAllCookies(w)
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "account banned"})
		return
	}

	// The role and username are re-read so a refresh picks up changes.
	player, err := h.store.GetPlayer(ctx, fam.PlayerID)
	if errors.Is(err, ErrPlayerNotFound) {
		authjwt.ClearAllCookies(w)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "player not found"})
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "auth: get player on refresh", "player_id", fam.PlayerID, "error", err)
		writeInternalError(w)
		return
	}

	token, err := h.signToken(ctx, player, fam.SessionID)
	if err != nil {
		slog.ErrorContext(ctx, "auth: sign token on refresh", "error", err)
		writeSigningUnavailable(w)
		return
	}

	successor := successorToken(h.keys.Refresh, cookie.Value)
	res, err := h.store.RotateRefreshToken(ctx, RotateParams{
		OldHash:   oldHash,
		NewHash:   hashRefreshToken(successor),
		Grace:     RefreshGraceWindow,
		ExpiresAt: time.Now().Add(middleware.RefreshTTL),
	})
	if errors.Is(err, ErrRefreshTokenUnknown) || errors.Is(err, ErrFamilyInactive) {
		writeSessionExpired(w)
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "auth: rotate refresh token", "error", err)
		writeInternalError(w)
		return
	}
	if res.Outcome == RotateReused {
		slog.WarnContext(ctx, "auth: refresh token reuse, family revoked",
			"player_id", res.PlayerID, "session_id", res.SessionID)
		h.announceRevoked(ctx, res.PlayerID, []uuid.UUID{res.SessionID}, RevokeReasonRefreshReuse)
		authjwt.ClearAllCookies(w)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "refresh token reused"})
		return
	}
	// A token hash belongs to one family for good (refresh_tokens rows never
	// change session_id), so res names the family the token was signed for.
	authjwt.SetSessionCookie(w, token, h.secure)
	authjwt.SetRefreshCookie(w, successor, h.secure)
	w.WriteHeader(http.StatusNoContent)
}

// writeSessionExpired answers a refresh whose family is gone and clears the
// cookies: signing in again is the only way back.
func writeSessionExpired(w http.ResponseWriter) {
	authjwt.ClearAllCookies(w)
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "session expired or revoked"})
}

// writeInternalError answers a refresh that failed for a transient reason.
// The cookies stay: the refresh token is still valid for a retry.
func writeInternalError(w http.ResponseWriter) {
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
}

// announceRevoked tells the rest of the system that families are revoked.
// The families are already revoked in the database, so a failure here only
// delays the effect until the access tokens expire; it is logged, not
// returned to the client.
func (h *Handler) announceRevoked(ctx context.Context, playerID uuid.UUID, sessionIDs []uuid.UUID, reason string) {
	if h.revoker == nil {
		return
	}
	if err := h.revoker.SessionsRevoked(ctx, playerID, sessionIDs, reason); err != nil {
		slog.ErrorContext(ctx, "auth: announce revoked sessions", "player_id", playerID, "reason", reason, "error", err)
	}
}

// --- helpers -----------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// randomToken returns 32 random bytes as base64url without padding (43
// characters, no dots), used for the OAuth state and the PKCE verifier.
func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// maskEmail masks the local part of an email address for safe logging.
// "alice@example.com" -> "al***@example.com"
func maskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at <= 0 {
		return "***"
	}
	local := email[:at]
	domain := email[at:]
	if len(local) <= 2 {
		return "***" + domain
	}
	return local[:2] + "***" + domain
}

// sanitizeUsername lowercases and strips characters that aren't alphanumeric
// or underscores, so GitHub logins map cleanly to our username format.
func sanitizeUsername(login string) string {
	login = strings.ToLower(login)
	var b strings.Builder
	for _, r := range login {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else if r == '-' {
			b.WriteRune('_')
		}
	}
	return b.String()
}
