package api

import (
	"net/http"
	"strconv"

	"github.com/google/uuid"
)

const (
	defaultHistoryLimit = 50
	maxHistoryLimit     = 200
)

// historyPage reads the cursor pagination of a message history request:
// `before` is the ID of the oldest message the client holds (absent for the
// newest page) and `limit` the page size. An out-of-range limit falls back
// to the default; a malformed cursor is a client error (ok is false).
func historyPage(r *http.Request) (before *uuid.UUID, limit int, ok bool) {
	limit = defaultHistoryLimit
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= maxHistoryLimit {
			limit = n
		}
	}
	if v := r.URL.Query().Get("before"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return nil, 0, false
		}
		before = &id
	}
	return before, limit, true
}
