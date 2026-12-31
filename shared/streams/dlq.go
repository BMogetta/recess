package streams

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/tracing"
)

// DLQ entry fields written by toDLQ, besides payload and the trace fields.
const (
	dlqOriginalID = "original_id"
	dlqGroup      = "group"
	dlqError      = "error"
	dlqAttempts   = "attempts"
	dlqFailedAt   = "failed_at"
)

// dlqScanPage is how many DLQ entries one XREVRANGE reads while looking for
// this group's entries: the DLQ stream is shared by every group of the
// source stream.
const dlqScanPage = 200

// ErrDeadLetterNotFound means the DLQ holds no entry with that ID written by
// this worker's group (it never existed, was already replayed or discarded,
// or belongs to another group).
var ErrDeadLetterNotFound = errors.New("streams: dead letter not found")

// ErrReplayHandler wraps the handler's error when a replay failed: the entry
// stays in the DLQ.
var ErrReplayHandler = errors.New("streams: replay handler failed")

// ErrReplayedNotDeleted means the handler succeeded but the entry could not
// be deleted from the DLQ afterwards: do not replay it again.
var ErrReplayedNotDeleted = errors.New("streams: replayed but not deleted")

// DeadLetter is one entry this worker's group moved to the DLQ stream.
type DeadLetter struct {
	ID         string // entry ID in the DLQ stream
	OriginalID string // entry ID in the source stream
	Error      string
	Attempts   int // deliveries before it was moved; 0 for entries written before it was recorded
	FailedAt   time.Time
	Payload    []byte
}

// Stream returns the source stream name.
func (w *Worker) Stream() string { return w.stream }

// DeadLetters returns up to limit of this group's DLQ entries, newest first.
// Entries of other groups sharing the DLQ stream are skipped.
func (w *Worker) DeadLetters(ctx context.Context, limit int) ([]DeadLetter, error) {
	var out []DeadLetter
	end := "+"
	for len(out) < limit {
		msgs, err := w.rdb.XRevRangeN(ctx, w.dlqStream, end, "-", dlqScanPage).Result()
		if err != nil {
			return nil, fmt.Errorf("xrevrange %s: %w", w.dlqStream, err)
		}
		for _, m := range msgs {
			if dl, ok := w.ownDeadLetter(m); ok {
				out = append(out, dl)
				if len(out) == limit {
					break
				}
			}
		}
		if len(msgs) < dlqScanPage {
			break
		}
		end = "(" + msgs[len(msgs)-1].ID
	}
	return out, nil
}

// ReplayDeadLetter runs this worker's handler on a DLQ entry again and
// deletes the entry when the handler succeeds. On a handler error the entry
// stays and the error is returned. Only this group's handler runs: the other
// groups of the source stream never see the replay.
func (w *Worker) ReplayDeadLetter(ctx context.Context, id string) error {
	m, err := w.findDeadLetter(ctx, id)
	if err != nil {
		return err
	}
	payload, _ := readPayload(m)
	ctx, span := tracing.StartConsumer(ctx, readTraceCarrier(m), messagingSystem, w.stream,
		tracing.AttrMessagingGroup.String(w.group),
		tracing.AttrMessagingMessageID.String(id),
	)
	err = w.handler(ctx, payload)
	tracing.EndSpan(span, err)
	if err != nil {
		return fmt.Errorf("%w: %s: %w", ErrReplayHandler, id, err)
	}
	// The handler's effects are committed: delete the entry even if the
	// caller's deadline ran out meanwhile, as processMessage settles acks.
	settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	if err := w.rdb.XDel(settleCtx, w.dlqStream, id).Err(); err != nil {
		return fmt.Errorf("%w: xdel %s: %w", ErrReplayedNotDeleted, id, err)
	}
	return nil
}

// DiscardDeadLetter deletes one of this group's DLQ entries unprocessed.
func (w *Worker) DiscardDeadLetter(ctx context.Context, id string) error {
	if _, err := w.findDeadLetter(ctx, id); err != nil {
		return err
	}
	if err := w.rdb.XDel(ctx, w.dlqStream, id).Err(); err != nil {
		return fmt.Errorf("xdel %s: %w", id, err)
	}
	return nil
}

func (w *Worker) findDeadLetter(ctx context.Context, id string) (redis.XMessage, error) {
	msgs, err := w.rdb.XRangeN(ctx, w.dlqStream, id, id, 1).Result()
	if err != nil {
		return redis.XMessage{}, fmt.Errorf("xrange %s: %w", w.dlqStream, err)
	}
	if len(msgs) == 0 || msgs[0].ID != id {
		return redis.XMessage{}, ErrDeadLetterNotFound
	}
	if g, _ := msgs[0].Values[dlqGroup].(string); g != w.group {
		return redis.XMessage{}, ErrDeadLetterNotFound
	}
	if _, ok := readPayload(msgs[0]); !ok {
		return redis.XMessage{}, ErrDeadLetterNotFound
	}
	return msgs[0], nil
}

func (w *Worker) ownDeadLetter(m redis.XMessage) (DeadLetter, bool) {
	if g, _ := m.Values[dlqGroup].(string); g != w.group {
		return DeadLetter{}, false
	}
	payload, _ := readPayload(m)
	dl := DeadLetter{ID: m.ID, Payload: payload}
	dl.OriginalID, _ = m.Values[dlqOriginalID].(string)
	dl.Error, _ = m.Values[dlqError].(string)
	if s, ok := m.Values[dlqAttempts].(string); ok {
		dl.Attempts, _ = strconv.Atoi(s)
	}
	if s, ok := m.Values[dlqFailedAt].(string); ok {
		dl.FailedAt, _ = time.Parse(time.RFC3339Nano, s)
	}
	return dl, true
}
