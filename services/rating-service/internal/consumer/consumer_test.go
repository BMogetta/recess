package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/recess/shared/events"
	"github.com/recess/shared/streams"
	"github.com/recess/shared/testutil"
)

type mockProcessor struct {
	calls atomic.Int64
	mu    sync.Mutex
	last  events.GameSessionFinished
	err   error
}

func (m *mockProcessor) ProcessGameFinished(_ context.Context, evt events.GameSessionFinished) error {
	// Write `last` under the mutex before bumping the atomic counter, so a
	// test that observes calls==1 is guaranteed a fully-written `last` when
	// it reads via lastEvent(). Without this the consumer goroutine's write
	// races the test goroutine's read (surfaced under `go test -race`).
	m.mu.Lock()
	m.last = evt
	m.mu.Unlock()
	m.calls.Add(1)
	return m.err
}

func (m *mockProcessor) lastEvent() events.GameSessionFinished {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.last
}

func newHandlerOnly(p *mockProcessor) *Consumer {
	return &Consumer{svc: p, log: slog.Default()}
}

func sessionFinished(sessionID, gameID, mode string) events.GameSessionFinished {
	return events.GameSessionFinished{
		SessionID: sessionID,
		GameID:    gameID,
		Mode:      mode,
		EndedBy:   "win",
		WinnerID:  uuid.NewString(),
		Players: []events.SessionPlayer{
			{PlayerID: uuid.NewString(), Seat: 0, Outcome: "win"},
			{PlayerID: uuid.NewString(), Seat: 1, Outcome: "loss"},
		},
	}
}

// Unit: handle() decodes JSON and forwards to the Processor.
func TestHandle_ValidGameSessionFinished(t *testing.T) {
	mock := &mockProcessor{}
	c := newHandlerOnly(mock)

	sessionID := uuid.NewString()
	payload, _ := json.Marshal(sessionFinished(sessionID, "tictactoe", "ranked"))

	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if mock.calls.Load() != 1 {
		t.Fatalf("expected 1 call, got %d", mock.calls.Load())
	}
	last := mock.lastEvent()
	if last.SessionID != sessionID {
		t.Errorf("expected session_id %s, got %s", sessionID, last.SessionID)
	}
	if last.GameID != "tictactoe" {
		t.Errorf("expected game_id tictactoe, got %s", last.GameID)
	}
	if last.Mode != "ranked" {
		t.Errorf("expected mode ranked, got %s", last.Mode)
	}
}

// Unit: malformed JSON returns an error (worker will retry/DLQ as configured).
func TestHandle_InvalidJSON(t *testing.T) {
	c := newHandlerOnly(&mockProcessor{})
	if err := c.handle(context.Background(), []byte("not json")); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

// Unit: processor errors propagate so the worker can retry.
func TestHandle_ProcessError(t *testing.T) {
	mock := &mockProcessor{err: errors.New("db error")}
	c := newHandlerOnly(mock)

	payload, _ := json.Marshal(sessionFinished(uuid.NewString(), "tictactoe", "ranked"))
	err := c.handle(context.Background(), payload)
	if err == nil {
		t.Fatal("expected error to propagate")
	}
	if !errors.Is(err, mock.err) {
		t.Errorf("expected wrapped db error, got %v", err)
	}
}

// Integration: end-to-end through the streams.Worker — Producer publishes,
// Consumer's worker reads via XREADGROUP, and the Processor receives the event.
func TestConsumer_StreamsIntegration(t *testing.T) {
	rdb := testutil.NewTestRedisContainer(t)
	prod := streams.NewProducer(rdb)

	mock := &mockProcessor{}
	c := New(rdb, mock, slog.Default(), "test-consumer")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = c.Run(ctx) }()
	<-c.worker.Started()

	sessionID := uuid.NewString()
	if _, err := prod.Publish(ctx, streamGameSessionFinished, sessionFinished(sessionID, "tictactoe", "ranked")); err != nil {
		t.Fatalf("publish: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if mock.calls.Load() == 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if mock.calls.Load() != 1 {
		t.Fatalf("expected exactly 1 delivery, got %d", mock.calls.Load())
	}
	if last := mock.lastEvent(); last.SessionID != sessionID {
		t.Errorf("session_id mismatch: got %s want %s", last.SessionID, sessionID)
	}
}

// Integration: two replicas in the same group split the load — each event is
// delivered to exactly one consumer in the group.
func TestConsumer_GroupDistributesAcrossReplicas(t *testing.T) {
	rdb := testutil.NewTestRedisContainer(t)
	prod := streams.NewProducer(rdb)

	m1 := &mockProcessor{}
	m2 := &mockProcessor{}
	c1 := New(rdb, m1, slog.Default(), "replica-1")
	c2 := New(rdb, m2, slog.Default(), "replica-2")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = c1.Run(ctx) }()
	go func() { _ = c2.Run(ctx) }()
	<-c1.worker.Started()
	<-c2.worker.Started()

	const total = 20
	for i := 0; i < total; i++ {
		if _, err := prod.Publish(ctx, streamGameSessionFinished, sessionFinished(uuid.NewString(), "tictactoe", "ranked")); err != nil {
			t.Fatalf("publish %d: %v", i, err)
		}
	}

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if m1.calls.Load()+m2.calls.Load() >= total {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	got1, got2 := m1.calls.Load(), m2.calls.Load()
	if got1+got2 != total {
		t.Fatalf("expected %d total calls, got c1=%d c2=%d (sum=%d)", total, got1, got2, got1+got2)
	}
	if got1 == 0 || got2 == 0 {
		t.Fatalf("expected both replicas to receive messages, got c1=%d c2=%d", got1, got2)
	}
}

// Cooperative sessions have no opponent to rate against and never reach the
// rating engine, even if they claim to be ranked.
func TestHandle_CooperativeIsNotRated(t *testing.T) {
	mock := &mockProcessor{}
	c := newHandlerOnly(mock)
	payload := []byte(`{"session_id":"s1","mode":"ranked","ended_by":"win","cooperative":true,"team":{"outcome":"completed","score":18,"max_score":25},"players":[{"player_id":"p1","outcome":"cooperative"},{"player_id":"p2","outcome":"cooperative"}]}`)

	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if n := mock.calls.Load(); n != 0 {
		t.Fatalf("cooperative session reached the rating processor %d time(s)", n)
	}
}

// A solo session (one player against the game) is never rated: it is
// casual, cooperative and has a single player. Even an event that claims
// ranked mode and carries only the solo marker is skipped.
func TestHandle_SoloIsNotRated(t *testing.T) {
	mock := &mockProcessor{}
	c := newHandlerOnly(mock)
	payloads := map[string]string{
		"as published": `{"session_id":"s1","mode":"casual","ended_by":"win","solo":true,"cooperative":true,"team":{"outcome":"completed","score":18,"max_score":30},"players":[{"player_id":"p1","outcome":"cooperative"}]}`,
		"solo only":    `{"session_id":"s2","mode":"ranked","ended_by":"win","solo":true,"players":[{"player_id":"p1","outcome":"win"},{"player_id":"p2","outcome":"loss"}]}`,
	}
	for name, payload := range payloads {
		if err := c.handle(context.Background(), []byte(payload)); err != nil {
			t.Fatalf("%s: handle: %v", name, err)
		}
	}
	if n := mock.calls.Load(); n != 0 {
		t.Fatalf("solo session reached the rating processor %d time(s)", n)
	}
}

// Aborted sessions (nobody, or not everybody, readied up) must never reach
// the rating engine, so a no-show cannot move anyone's MMR.
func TestHandle_ReadyTimeoutIsNotRated(t *testing.T) {
	mock := &mockProcessor{}
	c := newHandlerOnly(mock)
	payload := []byte(`{"session_id":"s1","mode":"ranked","ended_by":"ready_timeout","players":[{"player_id":"p1","outcome":"win"},{"player_id":"p2","outcome":"loss"}]}`)

	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if n := mock.calls.Load(); n != 0 {
		t.Fatalf("ready_timeout session reached the rating processor %d time(s)", n)
	}
}

// An admin force-close is an administrative abort: nobody's MMR moves, even
// in ranked mode.
func TestHandle_AdminAbortIsNotRated(t *testing.T) {
	mock := &mockProcessor{}
	c := newHandlerOnly(mock)
	payload := []byte(`{"session_id":"s1","mode":"ranked","ended_by":"admin","players":[{"player_id":"p1","outcome":"aborted"},{"player_id":"p2","outcome":"aborted"}]}`)

	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if n := mock.calls.Load(); n != 0 {
		t.Fatalf("admin-aborted session reached the rating processor %d time(s)", n)
	}
}
