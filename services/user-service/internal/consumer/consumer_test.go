package consumer

import (
	"context"
	"log/slog"
	"testing"
)

// stubFlags implements featureflags.Checker without a real Unleash client.
type stubFlags struct{ enabled bool }

func (s stubFlags) IsEnabled(_ string, def bool) bool {
	if !s.enabled {
		return false
	}
	return def
}

// TestHandle_FlagOff_ShortCircuits verifies that when achievements-enabled is
// OFF, the consumer skips evaluation entirely — if it didn't, the nil store +
// publisher would panic on the first access. A successful no-panic return is
// the whole proof.
func TestHandle_FlagOff_ShortCircuits(t *testing.T) {
	c := New(nil, nil, nil, nil, slog.Default(), stubFlags{enabled: false}, "test")

	payload := []byte(`{"session_id":"00000000-0000-0000-0000-000000000001","players":[{"player_id":"00000000-0000-0000-0000-000000000002"}]}`)

	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle with flag OFF returned err: %v", err)
	}
}

// TestHandle_MalformedPayload_FlagOff_StillErrors confirms parse errors escape
// before the gate — we want broken events to surface regardless of flag state.
func TestHandle_MalformedPayload_FlagOff_StillErrors(t *testing.T) {
	c := New(nil, nil, nil, nil, slog.Default(), stubFlags{enabled: false}, "test")

	if err := c.handle(context.Background(), []byte("not-json")); err == nil {
		t.Fatal("expected parse error for malformed payload even with flag OFF")
	}
}

// Aborted sessions earn no achievements. With the flag ON and a nil store,
// reaching evaluation would panic, so a clean return proves the skip.
func TestHandle_ReadyTimeoutSkipsAchievements(t *testing.T) {
	c := New(nil, nil, nil, nil, slog.Default(), stubFlags{enabled: true}, "test")
	payload := []byte(`{"session_id":"00000000-0000-0000-0000-000000000001","ended_by":"ready_timeout","players":[{"player_id":"00000000-0000-0000-0000-000000000002","outcome":"win"}]}`)

	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
}

// An admin force-close counts as neither a win nor a loss: like a ready
// timeout it must not reach achievement evaluation (a nil store would panic).
func TestHandle_AdminAbortSkipsAchievements(t *testing.T) {
	c := New(nil, nil, nil, nil, slog.Default(), stubFlags{enabled: true}, "test")
	payload := []byte(`{"session_id":"00000000-0000-0000-0000-000000000001","ended_by":"admin","players":[{"player_id":"00000000-0000-0000-0000-000000000002","outcome":"aborted"}]}`)

	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
}
