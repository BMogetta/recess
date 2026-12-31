package queue

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNoShowCooldown_Steps(t *testing.T) {
	for count, want := range map[int]time.Duration{
		1: 2 * time.Minute,
		2: 10 * time.Minute,
		3: 30 * time.Minute,
		4: 2 * time.Hour,
		9: 2 * time.Hour,
	} {
		if got := NoShowCooldown(count); got != want {
			t.Errorf("NoShowCooldown(%d) = %s, want %s", count, got, want)
		}
	}
}

// Each no-show lengthens the cooldown by the agreed steps, and the count
// lives 24h after the latest no-show.
func TestRecordNoShow_EscalatesAndExpires(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p := uuid.New()

	for i, want := range NoShowCooldownSteps {
		got, err := svc.RecordNoShow(ctx, uuid.NewString(), p)
		if err != nil {
			t.Fatalf("RecordNoShow %d: %v", i+1, err)
		}
		if got != want {
			t.Errorf("no-show %d: cooldown %s, want %s", i+1, got, want)
		}
		if ttl := mr.TTL(cooldownKey(p)); ttl != want {
			t.Errorf("no-show %d: cooldown key TTL %s, want %s", i+1, ttl, want)
		}
		if ttl := mr.TTL(noShowsKey(p)); ttl != NoShowResetWindow {
			t.Errorf("no-show %d: count TTL %s, want %s", i+1, ttl, NoShowResetWindow)
		}
	}
	if got, _ := svc.RecordNoShow(ctx, uuid.NewString(), p); got != 2*time.Hour {
		t.Errorf("5th no-show: cooldown %s, want 2h", got)
	}

	// 24h without another no-show: the count is gone and the next no-show
	// starts again at the first step.
	mr.FastForward(NoShowResetWindow)
	if got, _ := svc.RecordNoShow(ctx, uuid.NewString(), p); got != 2*time.Minute {
		t.Errorf("no-show after 24h: cooldown %s, want 2m", got)
	}
}

// A redelivered event counts its no-show once.
func TestRecordNoShow_SameSessionCountsOnce(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p, session := uuid.New(), uuid.NewString()

	if _, err := svc.RecordNoShow(ctx, session, p); err != nil {
		t.Fatalf("RecordNoShow: %v", err)
	}
	got, err := svc.RecordNoShow(ctx, session, p)
	if err != nil {
		t.Fatalf("redelivered RecordNoShow: %v", err)
	}
	if got != 0 {
		t.Errorf("redelivery started a cooldown of %s", got)
	}
	if n, _ := svc.noShowCount(ctx, p); n != 1 {
		t.Errorf("count = %d, want 1", n)
	}
}

// Completing a ranked game resets the count; a running cooldown is kept.
func TestResetNoShows(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p := uuid.New()
	for range 3 {
		if _, err := svc.RecordNoShow(ctx, uuid.NewString(), p); err != nil {
			t.Fatalf("RecordNoShow: %v", err)
		}
	}
	if err := svc.ResetNoShows(ctx, []uuid.UUID{p}); err != nil {
		t.Fatalf("ResetNoShows: %v", err)
	}
	if n, _ := svc.noShowCount(ctx, p); n != 0 {
		t.Errorf("count after reset = %d, want 0", n)
	}
	if got, _ := svc.RecordNoShow(ctx, uuid.NewString(), p); got != 2*time.Minute {
		t.Errorf("first no-show after a completed game: cooldown %s, want 2m", got)
	}
}

// A player in a no-show cooldown cannot queue until it ends.
func TestEnqueue_RefusedDuringNoShowCooldown(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p := uuid.New()
	if _, err := svc.RecordNoShow(ctx, uuid.NewString(), p); err != nil {
		t.Fatalf("RecordNoShow: %v", err)
	}

	_, err := svc.Enqueue(ctx, p)
	var cd *ErrNoShowCooldown
	if !errors.As(err, &cd) {
		t.Fatalf("Enqueue err = %v, want ErrNoShowCooldown", err)
	}
	if cd.RetryAfterSecs <= 0 || cd.RetryAfterSecs > 120 {
		t.Errorf("RetryAfterSecs = %d, want within the 2 minute cooldown", cd.RetryAfterSecs)
	}

	mr.FastForward(2 * time.Minute)
	if _, err := svc.Enqueue(ctx, p); err != nil {
		t.Errorf("Enqueue after the cooldown: %v", err)
	}
}

// The status reports the longer of a no-show cooldown and a decline ban.
func TestCooldownStatus(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p := uuid.New()

	if got, _ := svc.CooldownStatus(ctx, p); got != (CooldownInfo{}) {
		t.Errorf("no cooldown: got %+v", got)
	}
	if _, err := svc.RecordNoShow(ctx, uuid.NewString(), p); err != nil {
		t.Fatalf("RecordNoShow: %v", err)
	}
	if got, _ := svc.CooldownStatus(ctx, p); got.Reason != CooldownReasonNoShow || got.RetryAfterSecs != 120 {
		t.Errorf("no-show cooldown: got %+v", got)
	}
	_ = mr.Set(banKey(p), "1")
	mr.SetTTL(banKey(p), 5*time.Minute)
	if got, _ := svc.CooldownStatus(ctx, p); got.Reason != CooldownReasonDeclines || got.RetryAfterSecs != 300 {
		t.Errorf("longer decline ban: got %+v", got)
	}
}

// The test-mode reset clears the no-show state too.
func TestResetPlayer_ClearsNoShows(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p := uuid.New()
	if _, err := svc.RecordNoShow(ctx, uuid.NewString(), p); err != nil {
		t.Fatalf("RecordNoShow: %v", err)
	}
	if err := svc.ResetPlayer(ctx, p); err != nil {
		t.Fatalf("ResetPlayer: %v", err)
	}
	if mr.Exists(cooldownKey(p)) || mr.Exists(noShowsKey(p)) {
		t.Error("no-show keys survived ResetPlayer")
	}
}
