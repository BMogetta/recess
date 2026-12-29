package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/recess/game-server/internal/platform/store"
)

const (
	TypeTurnTimeout  = "timer:turn"
	TypeReadyTimeout = "timer:ready"

	// Queue name must match the Queues map in the asynq.Server config.
	defaultQueue = "game"
)

// turnTaskID is unique per turn so the timer for the next turn can be
// enqueued from inside the handler of the expiring one: asynq refuses to
// delete or reuse the ID of a task that is still active.
func turnTaskID(sessionID uuid.UUID, moveCount int) string {
	return "timer:session:" + sessionID.String() + ":" + strconv.Itoa(moveCount)
}

func readyTaskID(sessionID uuid.UUID) string {
	return "timer:ready:" + sessionID.String()
}

type timerPayload struct {
	SessionID string `json:"session_id"`
	// MoveCount identifies the turn a turn timer was armed for. Nil for ready
	// timers and for turn timers enqueued before per-turn IDs existed.
	MoveCount *int `json:"move_count,omitempty"`
}

// AsynqTimer implements Timer using Asynq delayed tasks.
type AsynqTimer struct {
	client    *asynq.Client
	inspector *asynq.Inspector
}

func NewAsynqTimer(client *asynq.Client, inspector *asynq.Inspector) *AsynqTimer {
	return &AsynqTimer{client: client, inspector: inspector}
}

func (t *AsynqTimer) Schedule(session store.GameSession) {
	if session.TurnTimeoutSecs == nil || *session.TurnTimeoutSecs <= 0 {
		return
	}
	dur := time.Duration(*session.TurnTimeoutSecs) * time.Second
	t.ScheduleIn(session, dur)
}

func (t *AsynqTimer) ScheduleIn(session store.GameSession, delay time.Duration) {
	moveCount := session.MoveCount
	t.enqueue(TypeTurnTimeout, turnTaskID(session.ID, moveCount),
		timerPayload{SessionID: session.ID.String(), MoveCount: &moveCount}, delay)
}

func (t *AsynqTimer) Cancel(session store.GameSession) {
	t.deleteTask(turnTaskID(session.ID, session.MoveCount))
}

func (t *AsynqTimer) ScheduleReady(sessionID uuid.UUID, timeout time.Duration) {
	t.enqueue(TypeReadyTimeout, readyTaskID(sessionID), timerPayload{SessionID: sessionID.String()}, timeout)
}

func (t *AsynqTimer) CancelReady(sessionID uuid.UUID) {
	t.deleteTask(readyTaskID(sessionID))
}

func (t *AsynqTimer) enqueue(taskType, taskID string, p timerPayload, delay time.Duration) {
	payload, err := json.Marshal(p)
	if err != nil {
		slog.Error("asynq timer: marshal payload failed", "task_type", taskType, "error", err)
		return
	}

	// Delete existing task first to allow rescheduling with a new delay.
	t.deleteTask(taskID)

	task := asynq.NewTask(taskType, payload)
	_, err = t.client.Enqueue(task,
		asynq.TaskID(taskID),
		asynq.ProcessIn(delay),
		asynq.MaxRetry(3),
		asynq.Queue(defaultQueue),
	)
	if err != nil {
		slog.Error("asynq timer: enqueue failed", "task_type", taskType, "task_id", taskID, "error", err)
	}
}

func (t *AsynqTimer) deleteTask(taskID string) {
	if err := t.inspector.DeleteTask(defaultQueue, taskID); isDeleteFailure(err) {
		slog.Error("asynq timer: delete task failed", "task_id", taskID, "error", err)
	}
}

// isDeleteFailure reports whether a DeleteTask error is worth logging.
// Inspector wraps its sentinels, so they must be matched with errors.Is. A
// missing task or queue just means there was nothing to delete.
func isDeleteFailure(err error) bool {
	if err == nil {
		return false
	}
	return !errors.Is(err, asynq.ErrTaskNotFound) && !errors.Is(err, asynq.ErrQueueNotFound)
}

// ParseRedisOpt extracts addr and password from a redis:// URL for asynq.RedisClientOpt.
func ParseRedisOpt(rawURL string) (addr, password string, err error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", "", fmt.Errorf("parse redis url: %w", err)
	}
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		port = "6379"
	}
	if u.User != nil {
		password, _ = u.User.Password()
	}
	return host + ":" + port, password, nil
}
