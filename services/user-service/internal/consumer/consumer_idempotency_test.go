package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/recess/services/user-service/internal/store"
	_ "github.com/recess/shared/achievements/global"
	"github.com/recess/shared/events"
)

// fakeStore keeps achievements in memory and records applied
// (session, player) pairs the way the Postgres implementation does.
// Embedding store.Store satisfies the rest of the interface; any other call
// panics, which is fine because the consumer must not make one.
type fakeStore struct {
	store.Store
	mu       sync.Mutex
	rows     map[uuid.UUID]map[string]store.PlayerAchievement
	applied  map[[2]uuid.UUID]bool
	tasks    []store.OutboxTask // outbox rows committed with the progress
	applyErr error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		rows:    map[uuid.UUID]map[string]store.PlayerAchievement{},
		applied: map[[2]uuid.UUID]bool{},
	}
}

func (f *fakeStore) ListAchievements(_ context.Context, playerID uuid.UUID) ([]store.PlayerAchievement, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.PlayerAchievement
	for _, a := range f.rows[playerID] {
		out = append(out, a)
	}
	return out, nil
}

func (f *fakeStore) UpsertAchievement(_ context.Context, playerID uuid.UUID, key string, tier, progress int) (store.PlayerAchievement, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.applyErr != nil {
		return store.PlayerAchievement{}, f.applyErr
	}
	f.upsertLocked(playerID, store.AchievementUpdate{Key: key, Tier: tier, Progress: progress})
	return f.rows[playerID][key], nil
}

func (f *fakeStore) upsertLocked(playerID uuid.UUID, u store.AchievementUpdate) {
	if f.rows[playerID] == nil {
		f.rows[playerID] = map[string]store.PlayerAchievement{}
	}
	cur := f.rows[playerID][u.Key]
	cur.PlayerID, cur.AchievementKey, cur.Progress = playerID, u.Key, u.Progress
	if u.Tier > cur.Tier {
		cur.Tier = u.Tier
	}
	f.rows[playerID][u.Key] = cur
}

func (f *fakeStore) ApplySessionAchievements(_ context.Context, sessionID, playerID uuid.UUID, compute func([]store.PlayerAchievement) (store.SessionAchievementWrites, error)) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.applyErr != nil {
		return false, f.applyErr
	}
	key := [2]uuid.UUID{sessionID, playerID}
	if f.applied[key] {
		return false, nil
	}
	var current []store.PlayerAchievement
	for _, a := range f.rows[playerID] {
		current = append(current, a)
	}
	writes, err := compute(current)
	if err != nil {
		return false, err
	}
	for _, u := range writes.Updates {
		f.upsertLocked(playerID, u)
	}
	f.tasks = append(f.tasks, writes.Tasks...)
	f.applied[key] = true
	return true, nil
}

// unlocked lists the committed unlock tasks as "playerID:key".
func (f *fakeStore) unlocked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.tasks))
	for _, t := range f.tasks {
		out = append(out, string(t.Payload))
	}
	return out
}

// taskBuilder builds unlock tasks whose payload is "playerID:key".
type taskBuilder struct{}

func (taskBuilder) AchievementUnlockedTask(playerID, key string, _ int, _ string) (store.OutboxTask, error) {
	return store.OutboxTask{EventID: uuid.New(), TaskType: "unlock", Payload: []byte(playerID + ":" + key)}, nil
}

type recordingRelay struct {
	mu  sync.Mutex
	ids []uuid.UUID
}

func (r *recordingRelay) Relay(_ context.Context, ids []uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ids = append(r.ids, ids...)
}

func sessionPayload(t *testing.T, playerID uuid.UUID) []byte {
	t.Helper()
	b, err := json.Marshal(events.GameSessionFinished{
		Meta:      events.Meta{EventID: uuid.NewString()},
		SessionID: uuid.NewString(),
		GameID:    "tictactoe",
		EndedBy:   "win",
		WinnerID:  playerID.String(),
		Players:   []events.SessionPlayer{{PlayerID: playerID.String(), Outcome: "win"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A redelivered game.session.finished must not count the session twice or
// announce the same unlock twice.
func TestHandle_RedeliveryIsIdempotent(t *testing.T) {
	st := newFakeStore()
	relay := &recordingRelay{}
	c := &Consumer{store: st, pub: taskBuilder{}, relay: relay, log: slog.Default()}

	playerID := uuid.New()
	payload := sessionPayload(t, playerID)

	for i := 0; i < 2; i++ {
		if err := c.handle(context.Background(), payload); err != nil {
			t.Fatalf("delivery %d: %v", i+1, err)
		}
	}

	if got := st.rows[playerID]["games_played"].Progress; got != 1 {
		t.Errorf("games_played progress = %d, want 1", got)
	}
	n := 0
	for _, u := range st.unlocked() {
		if u == playerID.String()+":games_played" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("games_played unlock recorded %d times, want 1", n)
	}
	if len(relay.ids) != len(st.tasks) {
		t.Errorf("relayed %d tasks, want the %d committed ones", len(relay.ids), len(st.tasks))
	}
}

// A store failure must surface so the Streams worker retries or dead-letters
// the event instead of acking it.
func TestHandle_StoreErrorIsReturned(t *testing.T) {
	st := newFakeStore()
	st.applyErr = errors.New("db down")
	relay := &recordingRelay{}
	c := &Consumer{store: st, pub: taskBuilder{}, relay: relay, log: slog.Default()}

	if err := c.handle(context.Background(), sessionPayload(t, uuid.New())); err == nil {
		t.Fatal("expected handle to return the store error")
	}
	if len(st.unlocked()) != 0 || len(relay.ids) != 0 {
		t.Errorf("unlocks recorded (%d) or relayed (%d) despite the store failure", len(st.unlocked()), len(relay.ids))
	}
}

// The unlock notification must be written in the progress transaction, not
// sent after it, so a failed or lost enqueue cannot drop it.
func TestHandle_UnlockGoesThroughOutbox(t *testing.T) {
	st := newFakeStore()
	c := &Consumer{store: st, pub: taskBuilder{}, log: slog.Default()} // no fast-path relay

	playerID := uuid.New()
	if err := c.handle(context.Background(), sessionPayload(t, playerID)); err != nil {
		t.Fatalf("handle: %v", err)
	}

	found := false
	for _, u := range st.unlocked() {
		if u == playerID.String()+":games_played" {
			found = true
		}
	}
	if !found {
		t.Errorf("games_played unlock not committed to the outbox, got %v", st.unlocked())
	}
}
