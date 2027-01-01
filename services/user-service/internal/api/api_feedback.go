package api

import (
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/audit"
	sharedmw "github.com/recess/shared/middleware"
)

// Feedback limits. They match create_feedback.request.json and the table's
// checks, and are enforced here too so they hold without the schema
// middleware.
const (
	maxFeedbackDescription = 2000
	maxFeedbackScreenshot  = 1 << 20 // 1 MiB decoded
	maxFeedbackAppVersion  = 64
	maxFeedbackRoute       = 200
	// feedbackBodyLimit fits a base64 screenshot (4/3 of 1 MiB) plus the
	// text fields; every other route keeps defaultBodyLimit.
	feedbackBodyLimit = 1536 << 10
)

// feedbackRateLimit is each player's feedback budget. It bounds spam and
// screenshot storage while leaving room for a few reports in a bad session.
var feedbackRateLimit = sharedmw.ActorRateLimit{Action: "feedback", Limit: 5, Per: time.Hour}

// feedbackLimit spends one token of the caller's feedback budget per request.
// It reuses the admin token bucket but not its middleware: a player hitting
// this limit is not an admin incident (no admin metric or alert), and the
// distinct error lets the form show it inline instead of the app's
// rate-limited page. A Redis error lets the request through (logged), so a
// limiter outage does not lose reports. A nil limiter does nothing (tests).
func feedbackLimit(limiter *sharedmw.ActorLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if limiter == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := sharedmw.PlayerIDFromContext(r.Context())
			if !ok {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			allowed, wait, err := limiter.Allow(r.Context(), actor, feedbackRateLimit)
			if err != nil {
				slog.ErrorContext(r.Context(), "feedback rate limit unavailable, allowing", "error", err)
				next.ServeHTTP(w, r)
				return
			}
			if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(int((wait+time.Second-1)/time.Second)))
				writeError(w, http.StatusTooManyRequests, "feedback_rate_limited")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

var (
	feedbackCategories = map[string]bool{"bug": true, "suggestion": true, "other": true}
	feedbackStatuses   = map[store.FeedbackStatus]bool{
		store.FeedbackStatusNew: true, store.FeedbackStatusSeen: true, store.FeedbackStatusClosed: true,
	}
	// Screenshot types the form accepts. The bytes must sniff as the
	// declared type, so a mislabelled file is refused.
	feedbackImageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true}
	appVersionPattern  = regexp.MustCompile(`^[A-Za-z0-9._+-]+$`)
	// routePattern accepts route templates ("/profile/$playerId"), not
	// concrete paths: segments are letters (a dynamic one starts with $) and
	// digits are refused, so ids such as UUIDs cannot be stored as the route.
	routePattern = regexp.MustCompile(`^/([$]?[A-Za-z][A-Za-z._-]*(/[$]?[A-Za-z][A-Za-z._-]*)*)?$`)
	// feedbackPathPattern is the create route, which needs the larger body.
	feedbackPathPattern = regexp.MustCompile(`^/api/v1/players/[^/]+/feedback$`)
)

// bodyLimit caps request bodies at defaultBodyLimit, except the feedback
// create route, which carries an optional screenshot.
func bodyLimit(next http.Handler) http.Handler {
	small := sharedmw.MaxBodySize(defaultBodyLimit)(next)
	large := sharedmw.MaxBodySize(feedbackBodyLimit)(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && feedbackPathPattern.MatchString(r.URL.Path) {
			large.ServeHTTP(w, r)
			return
		}
		small.ServeHTTP(w, r)
	})
}

type feedbackScreenshotBody struct {
	ContentType string `json:"content_type"`
	Data        string `json:"data"`
}

type createFeedbackBody struct {
	Category    string                  `json:"category"`
	Description string                  `json:"description"`
	AppVersion  string                  `json:"app_version"`
	Route       string                  `json:"route"`
	Screenshot  *feedbackScreenshotBody `json:"screenshot"`
}

// params checks the body and returns the row to write for sender.
func (b createFeedbackBody) params(sender uuid.UUID) (store.CreateFeedbackParams, string) {
	if !feedbackCategories[b.Category] {
		return store.CreateFeedbackParams{}, "invalid category"
	}
	description := strings.TrimSpace(b.Description)
	if description == "" || utf8.RuneCountInString(description) > maxFeedbackDescription {
		return store.CreateFeedbackParams{}, "invalid description"
	}
	if len(b.AppVersion) > maxFeedbackAppVersion || !appVersionPattern.MatchString(b.AppVersion) {
		return store.CreateFeedbackParams{}, "invalid app_version"
	}
	if len(b.Route) > maxFeedbackRoute || !routePattern.MatchString(b.Route) {
		return store.CreateFeedbackParams{}, "invalid route"
	}
	p := store.CreateFeedbackParams{
		PlayerID:    sender,
		Category:    b.Category,
		Description: description,
		AppVersion:  b.AppVersion,
		Route:       b.Route,
	}
	if b.Screenshot == nil {
		return p, ""
	}
	if !feedbackImageTypes[b.Screenshot.ContentType] {
		return store.CreateFeedbackParams{}, "unsupported screenshot type"
	}
	if base64.StdEncoding.DecodedLen(len(b.Screenshot.Data)) > maxFeedbackScreenshot+2 {
		return store.CreateFeedbackParams{}, "screenshot is too large"
	}
	data, err := base64.StdEncoding.DecodeString(b.Screenshot.Data)
	if err != nil || len(data) == 0 {
		return store.CreateFeedbackParams{}, "invalid screenshot"
	}
	if len(data) > maxFeedbackScreenshot {
		return store.CreateFeedbackParams{}, "screenshot is too large"
	}
	if http.DetectContentType(data) != b.Screenshot.ContentType {
		return store.CreateFeedbackParams{}, "screenshot does not match its type"
	}
	p.Screenshot = data
	p.ScreenshotType = b.Screenshot.ContentType
	return p, ""
}

// handleCreateFeedback stores feedback from the caller. The sender is
// always the authenticated player: the path id must be the caller's.
func handleCreateFeedback(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}
		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		if callerID != playerID {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}

		var body createFeedbackBody
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		params, problem := body.params(callerID)
		if problem != "" {
			writeError(w, http.StatusBadRequest, problem)
			return
		}
		fb, err := st.CreateFeedback(r.Context(), params)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save feedback")
			return
		}
		writeJSON(w, http.StatusCreated, fb)
	}
}

// handleListFeedback lists feedback for admins, newest first, optionally
// filtered by ?status=new|seen|closed.
func handleListFeedback(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status := store.FeedbackStatus(r.URL.Query().Get("status"))
		if status != "" && !feedbackStatuses[status] {
			writeError(w, http.StatusBadRequest, "invalid status")
			return
		}
		limit, offset := 50, 0
		if v := r.URL.Query().Get("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
				limit = n
			}
		}
		if v := r.URL.Query().Get("offset"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				offset = n
			}
		}
		items, err := st.ListFeedback(r.Context(), status, limit, offset)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list feedback")
			return
		}
		if items == nil {
			items = []store.Feedback{}
		}
		writeJSON(w, http.StatusOK, items)
	}
}

// handleGetFeedbackScreenshot serves a screenshot to admins. The type is one
// the create handler sniffed; nosniff and a sandboxing CSP keep the browser
// from treating the bytes as anything but that image.
func handleGetFeedbackScreenshot(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		feedbackID, err := uuid.Parse(chi.URLParam(r, "feedbackID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid feedback id")
			return
		}
		shot, err := st.GetFeedbackScreenshot(r.Context(), feedbackID)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load screenshot")
			return
		}
		h := w.Header()
		h.Set("Content-Type", shot.ContentType)
		h.Set("Content-Length", strconv.Itoa(len(shot.Data)))
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		h.Set("Cache-Control", "private, no-store")
		h.Set("Content-Disposition", "inline")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(shot.Data)
	}
}

// handleSetFeedbackStatus moves an entry between new, seen and closed.
func handleSetFeedbackStatus(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		feedbackID, err := uuid.Parse(chi.URLParam(r, "feedbackID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid feedback id")
			return
		}
		var req struct {
			Status store.FeedbackStatus `json:"status"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if !feedbackStatuses[req.Status] {
			writeError(w, http.StatusBadRequest, "invalid status")
			return
		}
		if err := st.SetFeedbackStatus(r.Context(), feedbackID, req.Status); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to update feedback")
			return
		}
		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		// The status lives on the feedback row alone; its audit row is written
		// after it, like a broadcast's.
		logAudit(r.Context(), st, store.AuditEntry{
			ActorID:    callerID,
			Action:     audit.ActionFeedbackStatusChanged,
			TargetType: "feedback",
			TargetID:   feedbackID.String(),
			Details:    map[string]any{"status": req.Status},
		})
		w.WriteHeader(http.StatusNoContent)
	}
}
