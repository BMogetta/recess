package runner

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/hibiken/asynq"
	"github.com/recess/shared/testutil"
)

type nopLogger struct{}

func (nopLogger) Debug(...any) {}
func (nopLogger) Info(...any)  {}
func (nopLogger) Warn(...any)  {}
func (nopLogger) Error(...any) {}
func (nopLogger) Fatal(...any) {}

// TestActivationRouting_OnlyTargetBotConsumes runs two bots' activation
// servers on one Redis and enqueues activations for bot A the way
// match-service does. Every task must reach bot A; bot B must never dequeue
// one (it would fail with "handler not found" and archive it, since
// match-service enqueues with MaxRetry(0)).
func TestActivationRouting_OnlyTargetBotConsumes(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	rdb := testutil.NewTestRedisContainer(t)
	opts := asynq.RedisClientOpt{Addr: rdb.Options().Addr, DB: rdb.Options().DB}

	botA, botB := uuid.NewString(), uuid.NewString()
	var mu sync.Mutex
	handled := map[string]int{}
	record := func(botID string) asynq.HandlerFunc {
		return func(_ context.Context, _ *asynq.Task) error {
			// A real activation plays a whole match. Staying busy gives the
			// other bot's server time to poll, which is when misrouting shows.
			time.Sleep(150 * time.Millisecond)
			mu.Lock()
			handled[botID]++
			mu.Unlock()
			return nil
		}
	}

	for _, id := range []string{botA, botB} {
		srv, mux := newActivationServer(opts, id, nopLogger{}, record(id))
		if err := srv.Start(mux); err != nil {
			t.Fatalf("start server for %s: %v", id, err)
		}
		t.Cleanup(srv.Shutdown)
	}

	client := asynq.NewClient(opts)
	t.Cleanup(func() { _ = client.Close() })
	const n = 6
	for i := 0; i < n; i++ {
		payload, _ := json.Marshal(activateMessage{PlayerID: botA})
		if _, err := client.Enqueue(asynq.NewTask(botActivateTaskType(botA), payload),
			asynq.Queue(activateQueue(botA)),
			asynq.MaxRetry(0),
			asynq.Retention(2*time.Minute),
		); err != nil {
			t.Fatalf("enqueue: %v", err)
		}
	}

	insp := asynq.NewInspector(opts)
	t.Cleanup(func() { _ = insp.Close() })

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		done := handled[botA] == n
		mu.Unlock()
		if done || archivedActivations(t, insp) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if handled[botA] != n {
		t.Errorf("bot A handled %d of %d activations", handled[botA], n)
	}
	if handled[botB] != 0 {
		t.Errorf("bot B handled %d activations meant for bot A", handled[botB])
	}
	if a := archivedActivations(t, insp); a != 0 {
		t.Errorf("%d activations were archived", a)
	}
}

// archivedActivations counts archived tasks across every activation queue.
func archivedActivations(t *testing.T, insp *asynq.Inspector) int {
	t.Helper()
	queues, err := insp.Queues()
	if err != nil {
		t.Fatalf("queues: %v", err)
	}
	total := 0
	for _, q := range queues {
		if !strings.HasPrefix(q, "bot-activate") {
			continue
		}
		info, err := insp.GetQueueInfo(q)
		if err != nil {
			if errors.Is(err, asynq.ErrQueueNotFound) {
				continue
			}
			t.Fatalf("queue info %s: %v", q, err)
		}
		total += info.Archived
	}
	return total
}

// match-service enqueues on queue.BotActivateQueue(botID); the two must
// agree on the exact name.
func TestActivateQueue_MatchesMatchServiceName(t *testing.T) {
	id := "11111111-1111-1111-1111-111111111111"
	if got, want := activateQueue(id), "bot-activate:"+id; got != want {
		t.Errorf("activateQueue = %q, want %q", got, want)
	}
	if got, want := botActivateTaskType(id), "bot:activate:"+id; got != want {
		t.Errorf("botActivateTaskType = %q, want %q", got, want)
	}
}

// While waiting for match_ready, match_cancelled must end the wait instead
// of blocking forever (match-service does not re-queue bots).
func TestReadEventPayloadUnless_AbortsOnCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		_ = c.WriteJSON(map[string]any{"type": "queue_joined", "payload": map[string]any{}})
		_ = c.WriteJSON(map[string]any{"type": evtMatchCancel, "payload": map[string]any{"reason": "server_error"}})
		time.Sleep(time.Second)
	}))
	defer srv.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()

	var mr matchReadyPayload
	err = readEventPayloadUnless(conn, evtMatchReady, evtMatchCancel, &mr)
	if !errors.Is(err, errEventAborted) {
		t.Fatalf("want errEventAborted, got %v", err)
	}
}
