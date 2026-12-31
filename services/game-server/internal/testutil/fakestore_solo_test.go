package testutil

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/platform/store"
)

// The fake's idle solo methods follow the Postgres store: solo, unfinished
// and idle since before the cutoff, oldest first, finished once.
func TestFakeStore_IdleSoloSessions(t *testing.T) {
	f := NewFakeStore()
	ctx := context.Background()
	now := time.Now()
	add := func(solo bool, age time.Duration) uuid.UUID {
		id := uuid.New()
		f.Sessions[id] = store.GameSession{ID: id, Solo: solo, LastMoveAt: now.Add(-age)}
		return id
	}
	idle := add(true, 2*time.Hour)
	older := add(true, 3*time.Hour)
	add(true, time.Minute)
	table := add(false, 3*time.Hour)
	cutoff := now.Add(-time.Hour)

	got, _ := f.ListIdleSoloSessions(ctx, cutoff, 10)
	if len(got) != 2 || got[0].ID != older || got[1].ID != idle {
		t.Fatalf("listed %+v, want older then idle", got)
	}
	if got, _ := f.ListIdleSoloSessions(ctx, cutoff, 1); len(got) != 1 || got[0].ID != older {
		t.Errorf("limit 1 listed %+v, want older", got)
	}
	if ok, _ := f.FinishIdleSoloSession(ctx, table, cutoff); ok {
		t.Error("finished a table session")
	}
	if ok, _ := f.FinishIdleSoloSession(ctx, older, cutoff); !ok {
		t.Fatal("did not finish an idle solo session")
	}
	if ok, _ := f.FinishIdleSoloSession(ctx, older, cutoff); ok {
		t.Error("finished the same session twice")
	}
	if ok, _ := f.FinishIdleSoloSession(ctx, uuid.New(), cutoff); ok {
		t.Error("finished an unknown session")
	}
}
