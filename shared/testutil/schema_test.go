package testutil

import (
	"fmt"
	"net/http/httptest"
	"testing"
)

// recordingTB records failures instead of failing the test. Fatalf stops the
// check with a panic that checkFailures recovers, as the real one stops it.
type recordingTB struct {
	testing.TB
	failures []string
}

func (r *recordingTB) Helper() {}

func (r *recordingTB) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func (r *recordingTB) Fatalf(format string, args ...any) {
	r.Errorf(format, args...)
	panic(r)
}

func checkFailures(t *testing.T, schema string, code int, body string) []string {
	t.Helper()
	rec := httptest.NewRecorder()
	rec.WriteHeader(code)
	_, _ = rec.WriteString(body)
	tb := &recordingTB{TB: t}
	func() {
		defer func() {
			if p := recover(); p != nil && p != tb {
				panic(p)
			}
		}()
		CheckResponseSchema(tb, schema, rec)
	}()
	return tb.failures
}

func TestCheckResponseSchema(t *testing.T) {
	session := `"session":{"id":"6a1f6e0e-8a4a-4bd4-9d0c-7a3c3f0f2a11","room_id":"6a1f6e0e-8a4a-4bd4-9d0c-7a3c3f0f2a12",` +
		`"game_id":"tictactoe","mode":"casual","move_count":0,"suspend_count":0,"ready_players":[],"turn_timeout_secs":60,` +
		`"last_move_at":"2026-12-01T10:00:00Z","started_at":"2026-12-01T10:00:00Z"},"state":{}`
	cases := []struct {
		name   string
		schema string
		code   int
		body   string
		fails  bool
	}{
		{"matches", "get_dm_unread_count.response", 200, `{"count":2}`, false},
		{"wrong type", "get_dm_unread_count.response", 200, `{"count":"2"}`, true},
		{"missing required field", "get_dm_unread_count.response", 200, `{}`, true},
		{"null list", "list_notifications.response", 200, `{"items":null,"total":0}`, true},
		{"non 2xx", "get_dm_unread_count.response", 500, `{"count":2}`, true},
		// The generated Zod schema takes null for an optional $ref property,
		// as Go writes a nil pointer.
		{"null optional ref", "get_session.response", 200, `{` + session + `,"result":null}`, false},
		{"bad optional ref", "get_session.response", 200, `{` + session + `,"result":{}}`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			failures := checkFailures(t, c.schema, c.code, c.body)
			if got := len(failures) > 0; got != c.fails {
				t.Fatalf("failed = %v, want %v: %v", got, c.fails, failures)
			}
		})
	}
}
