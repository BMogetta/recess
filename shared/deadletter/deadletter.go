// Package deadletter serves deadletter.v1.DeadLetterService for one
// service's own dead letters: the entries its Redis Streams consumer groups
// moved to {stream}.dlq (shared/streams) and the archived tasks of its Asynq
// queues. Every service runs it with its own Redis client, so it only ever
// touches keys its ACL user owns; user-service calls each service over gRPC
// to build the admin view.
package deadletter

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"time"
	"unicode/utf8"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	deadletterv1 "github.com/recess/shared/proto/deadletter/v1"
	"github.com/recess/shared/streams"
)

// PerSource caps how many dead letters ListDeadLetters returns per source.
const PerSource = 100

// maxPayload caps the payload preview, in bytes.
const maxPayload = 4 << 10

// StreamSource is a consumer group's DLQ (*streams.Worker).
type StreamSource interface {
	Stream() string
	DeadLetters(ctx context.Context, limit int) ([]streams.DeadLetter, error)
	ReplayDeadLetter(ctx context.Context, id string) error
	DiscardDeadLetter(ctx context.Context, id string) error
}

// ErrTaskNotFound means the queue holds no archived task with that ID (it
// never existed, is not archived, or was already replayed or discarded).
var ErrTaskNotFound = errors.New("deadletter: archived task not found")

// ArchivedTask is a task that used up its retries.
type ArchivedTask struct {
	ID       string
	Type     string
	Error    string
	Retried  int
	FailedAt time.Time
	Payload  []byte
}

// TaskQueue is the archive of one Asynq queue (deadletter/asynqarchive).
type TaskQueue interface {
	Queue() string
	// Archived returns up to limit archived tasks, newest first.
	Archived(limit int) ([]ArchivedTask, error)
	// Run moves an archived task back to pending; ErrTaskNotFound when the
	// task is not archived.
	Run(id string) error
	// Delete removes an archived task; ErrTaskNotFound when the task is not
	// archived.
	Delete(id string) error
}

// Server implements deadletterv1.DeadLetterServiceServer.
type Server struct {
	deadletterv1.UnimplementedDeadLetterServiceServer
	streams []StreamSource
	queues  []TaskQueue
}

// NewServer serves the DLQs of the given stream workers and the archives of
// the given Asynq queues.
func NewServer(sources []StreamSource, queues []TaskQueue) *Server {
	return &Server{streams: sources, queues: queues}
}

// ListDeadLetters implements deadletterv1.DeadLetterServiceServer.
func (s *Server) ListDeadLetters(ctx context.Context, _ *deadletterv1.ListDeadLettersRequest) (*deadletterv1.ListDeadLettersResponse, error) {
	resp := &deadletterv1.ListDeadLettersResponse{}
	for _, src := range s.streams {
		source := &deadletterv1.Source{Kind: deadletterv1.Kind_KIND_STREAM, Name: src.Stream()}
		resp.Sources = append(resp.Sources, source)
		dls, err := src.DeadLetters(ctx, PerSource)
		if err != nil {
			return nil, status.Errorf(codes.Unavailable, "list %s: %v", src.Stream(), err)
		}
		for _, dl := range dls {
			resp.DeadLetters = append(resp.DeadLetters, &deadletterv1.DeadLetter{
				Source:         source,
				Id:             dl.ID,
				Type:           src.Stream(),
				Error:          dl.Error,
				Attempts:       clampInt32(dl.Attempts),
				FailedAtUnixMs: unixMs(dl.FailedAt),
				Payload:        preview(dl.Payload),
			})
		}
	}
	for _, q := range s.queues {
		source := &deadletterv1.Source{Kind: deadletterv1.Kind_KIND_TASK, Name: q.Queue()}
		resp.Sources = append(resp.Sources, source)
		tasks, err := q.Archived(PerSource)
		if err != nil {
			return nil, status.Errorf(codes.Unavailable, "list archived %s: %v", q.Queue(), err)
		}
		for _, t := range tasks {
			resp.DeadLetters = append(resp.DeadLetters, &deadletterv1.DeadLetter{
				Source:         source,
				Id:             t.ID,
				Type:           t.Type,
				Error:          t.Error,
				Attempts:       clampInt32(t.Retried),
				FailedAtUnixMs: unixMs(t.FailedAt),
				Payload:        preview(t.Payload),
			})
		}
	}
	return resp, nil
}

// ReplayDeadLetter implements deadletterv1.DeadLetterServiceServer.
func (s *Server) ReplayDeadLetter(ctx context.Context, req *deadletterv1.ReplayDeadLetterRequest) (*deadletterv1.ReplayDeadLetterResponse, error) {
	err := s.act(ctx, req.GetSource(), req.GetId(),
		func(src StreamSource) error { return src.ReplayDeadLetter(ctx, req.GetId()) },
		func(q TaskQueue) error { return q.Run(req.GetId()) },
	)
	if err != nil {
		return nil, err
	}
	return &deadletterv1.ReplayDeadLetterResponse{}, nil
}

// DiscardDeadLetter implements deadletterv1.DeadLetterServiceServer.
func (s *Server) DiscardDeadLetter(ctx context.Context, req *deadletterv1.DiscardDeadLetterRequest) (*deadletterv1.DiscardDeadLetterResponse, error) {
	err := s.act(ctx, req.GetSource(), req.GetId(),
		func(src StreamSource) error { return src.DiscardDeadLetter(ctx, req.GetId()) },
		func(q TaskQueue) error { return q.Delete(req.GetId()) },
	)
	if err != nil {
		return nil, err
	}
	return &deadletterv1.DiscardDeadLetterResponse{}, nil
}

// act resolves a source this server owns and runs the stream or task
// action on it, mapping errors to gRPC codes.
func (s *Server) act(ctx context.Context, source *deadletterv1.Source, id string, onStream func(StreamSource) error, onTask func(TaskQueue) error) error {
	if id == "" {
		return status.Error(codes.InvalidArgument, "id is required")
	}
	switch source.GetKind() {
	case deadletterv1.Kind_KIND_STREAM:
		for _, src := range s.streams {
			if src.Stream() != source.GetName() {
				continue
			}
			err := onStream(src)
			switch {
			case err == nil:
				return nil
			case errors.Is(err, streams.ErrDeadLetterNotFound):
				return status.Error(codes.NotFound, "dead letter not found")
			case errors.Is(err, streams.ErrReplayHandler):
				// The handler failed again: the entry stays.
				return status.Error(codes.FailedPrecondition, err.Error())
			case errors.Is(err, streams.ErrReplayedNotDeleted):
				// Processed, but still listed: replaying it again would run
				// the handler twice.
				return status.Error(codes.DataLoss, err.Error())
			case ctx.Err() != nil:
				return status.FromContextError(ctx.Err()).Err()
			default:
				return status.Error(codes.Unavailable, err.Error())
			}
		}
	case deadletterv1.Kind_KIND_TASK:
		for _, q := range s.queues {
			if q.Queue() != source.GetName() {
				continue
			}
			err := onTask(q)
			switch {
			case err == nil:
				return nil
			case errors.Is(err, ErrTaskNotFound):
				return status.Error(codes.NotFound, "dead letter not found")
			default:
				return status.Errorf(codes.Unavailable, "task %s: %v", id, err)
			}
		}
	}
	return status.Errorf(codes.InvalidArgument, "unknown source %s %q", source.GetKind(), source.GetName())
}

func preview(b []byte) string {
	if len(b) <= maxPayload {
		return string(b)
	}
	cut := maxPayload
	for cut > 0 && !utf8.RuneStart(b[cut]) {
		cut--
	}
	return string(b[:cut]) + "…"
}

func unixMs(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func clampInt32(n int) int32 {
	if n > 1<<31-1 {
		return 1<<31 - 1
	}
	if n < 0 {
		return 0
	}
	return int32(n)
}

// Serve starts a gRPC server on addr serving only DeadLetterService, for
// services that run no other gRPC server. It stops gracefully when ctx is
// done.
func Serve(ctx context.Context, addr string, srv *Server, opts ...grpc.ServerOption) error {
	lis, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	gs := grpc.NewServer(opts...)
	deadletterv1.RegisterDeadLetterServiceServer(gs, srv)
	go func() {
		<-ctx.Done()
		gs.GracefulStop()
	}()
	go func() {
		slog.InfoContext(ctx, "dead-letter gRPC listening", "addr", addr)
		if err := gs.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			slog.ErrorContext(ctx, "dead-letter gRPC serve", "error", err)
		}
	}()
	return nil
}

// LocalClient adapts a Server to the client interface, for the service
// that hosts the admin view (user-service) to treat its own dead letters
// like every other service's.
func LocalClient(s *Server) deadletterv1.DeadLetterServiceClient { return localClient{s} }

type localClient struct{ s *Server }

func (c localClient) ListDeadLetters(ctx context.Context, in *deadletterv1.ListDeadLettersRequest, _ ...grpc.CallOption) (*deadletterv1.ListDeadLettersResponse, error) {
	return c.s.ListDeadLetters(ctx, in)
}

func (c localClient) ReplayDeadLetter(ctx context.Context, in *deadletterv1.ReplayDeadLetterRequest, _ ...grpc.CallOption) (*deadletterv1.ReplayDeadLetterResponse, error) {
	return c.s.ReplayDeadLetter(ctx, in)
}

func (c localClient) DiscardDeadLetter(ctx context.Context, in *deadletterv1.DiscardDeadLetterRequest, _ ...grpc.CallOption) (*deadletterv1.DiscardDeadLetterResponse, error) {
	return c.s.DiscardDeadLetter(ctx, in)
}
