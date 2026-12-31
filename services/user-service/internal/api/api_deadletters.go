package api

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/audit"
	"github.com/recess/shared/logsafe"
	sharedmw "github.com/recess/shared/middleware"
	deadletterv1 "github.com/recess/shared/proto/deadletter/v1"
)

// DeadLetterOwner is a service that owns dead letters: its Streams consumer
// groups' DLQ entries and its Asynq queues' archived tasks. Only the owner
// reads or changes them (with its own Redis ACL user), through
// deadletter.v1; user-service is one of them, served in process.
type DeadLetterOwner struct {
	Service string
	Client  deadletterv1.DeadLetterServiceClient
}

// RouterOption configures optional parts of the router.
type RouterOption func(*routerOptions)

type routerOptions struct {
	deadLetterOwners []DeadLetterOwner
}

// WithDeadLetterOwners enables the admin dead-letter endpoints over these
// owners, listed in this order.
func WithDeadLetterOwners(owners ...DeadLetterOwner) RouterOption {
	return func(o *routerOptions) { o.deadLetterOwners = owners }
}

// deadLetterCallTimeout bounds one owner call. A replay runs the owner's
// handler, so it gets the same budget as a list.
const deadLetterCallTimeout = 10 * time.Second

type deadLetterSource struct {
	Kind string `json:"kind"` // "stream" | "task"
	Name string `json:"name"`
}

type deadLetterView struct {
	Kind     string     `json:"kind"`
	Source   string     `json:"source"`
	ID       string     `json:"id"`
	Type     string     `json:"type"`
	Error    string     `json:"error"`
	Attempts int32      `json:"attempts"`
	FailedAt *time.Time `json:"failed_at,omitempty"`
	Payload  string     `json:"payload"`
}

type deadLetterService struct {
	Service     string             `json:"service"`
	Available   bool               `json:"available"`
	Sources     []deadLetterSource `json:"sources"`
	DeadLetters []deadLetterView   `json:"dead_letters"`
}

type deadLetterActionRequest struct {
	Service string `json:"service"`
	Kind    string `json:"kind"`
	Source  string `json:"source"`
	ID      string `json:"id"`
}

var kindNames = map[deadletterv1.Kind]string{
	deadletterv1.Kind_KIND_STREAM: "stream",
	deadletterv1.Kind_KIND_TASK:   "task",
}

func kindFromName(name string) deadletterv1.Kind {
	for k, n := range kindNames {
		if n == name {
			return k
		}
	}
	return deadletterv1.Kind_KIND_UNSPECIFIED
}

// GET /api/v1/admin/dead-letters
//
// Asks every owner at once. An owner that does not answer is listed as
// unavailable instead of failing the whole view.
func handleListDeadLetters(owners []DeadLetterOwner) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out := make([]deadLetterService, len(owners))
		var wg sync.WaitGroup
		for i, o := range owners {
			wg.Add(1)
			go func(ctx context.Context) {
				defer wg.Done()
				out[i] = listOwner(ctx, o)
			}(r.Context())
		}
		wg.Wait()
		writeJSON(w, http.StatusOK, map[string]any{"services": out})
	}
}

func listOwner(ctx context.Context, o DeadLetterOwner) deadLetterService {
	svc := deadLetterService{Service: o.Service, Sources: []deadLetterSource{}, DeadLetters: []deadLetterView{}}
	ctx, cancel := context.WithTimeout(ctx, deadLetterCallTimeout)
	defer cancel()
	resp, err := o.Client.ListDeadLetters(ctx, &deadletterv1.ListDeadLettersRequest{})
	if err != nil {
		slog.WarnContext(ctx, "admin: list dead letters", "service", o.Service, "error", err)
		return svc
	}
	svc.Available = true
	for _, s := range resp.GetSources() {
		svc.Sources = append(svc.Sources, deadLetterSource{Kind: kindNames[s.GetKind()], Name: s.GetName()})
	}
	for _, dl := range resp.GetDeadLetters() {
		v := deadLetterView{
			Kind:     kindNames[dl.GetSource().GetKind()],
			Source:   dl.GetSource().GetName(),
			ID:       dl.GetId(),
			Type:     dl.GetType(),
			Error:    dl.GetError(),
			Attempts: dl.GetAttempts(),
			Payload:  dl.GetPayload(),
		}
		if ms := dl.GetFailedAtUnixMs(); ms > 0 {
			t := time.UnixMilli(ms).UTC()
			v.FailedAt = &t
		}
		svc.DeadLetters = append(svc.DeadLetters, v)
	}
	return svc
}

// POST /api/v1/admin/dead-letters/replay and /discard
//
// Every attempt that reaches the owner is audited with its outcome, failed
// ones included: a replay may have run part of a handler before failing.
func handleDeadLetterAction(st store.Store, owners []DeadLetterOwner, replay bool) http.HandlerFunc {
	action, verb := audit.ActionDeadLetterDiscarded, "discard"
	if replay {
		action, verb = audit.ActionDeadLetterReplayed, "replay"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req deadLetterActionRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		kind := kindFromName(req.Kind)
		if kind == deadletterv1.Kind_KIND_UNSPECIFIED || req.Source == "" || req.ID == "" {
			writeError(w, http.StatusBadRequest, "kind, source and id are required")
			return
		}
		var client deadletterv1.DeadLetterServiceClient
		for _, o := range owners {
			if o.Service == req.Service {
				client = o.Client
			}
		}
		if client == nil {
			writeError(w, http.StatusBadRequest, "unknown service")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), deadLetterCallTimeout)
		defer cancel()
		source := &deadletterv1.Source{Kind: kind, Name: req.Source}
		var err error
		if replay {
			_, err = client.ReplayDeadLetter(ctx, &deadletterv1.ReplayDeadLetterRequest{Source: source, Id: req.ID})
		} else {
			_, err = client.DiscardDeadLetter(ctx, &deadletterv1.DiscardDeadLetterRequest{Source: source, Id: req.ID})
		}

		httpStatus, outcome, msg := http.StatusNoContent, "ok", ""
		switch status.Code(err) {
		case codes.OK:
		case codes.NotFound:
			httpStatus, outcome, msg = http.StatusNotFound, "not_found", "dead letter not found"
		case codes.InvalidArgument:
			httpStatus, outcome, msg = http.StatusBadRequest, "invalid", "unknown source"
		case codes.DataLoss:
			// The replay ran but the entry is still listed: replaying it
			// again would process it twice, so say so.
			httpStatus, outcome, msg = http.StatusConflict, "replayed_not_deleted", "replayed, but still listed: discard it instead of replaying again"
		case codes.FailedPrecondition:
			// The owner's handler failed again; the entry stays listed with
			// the new error.
			httpStatus, outcome, msg = http.StatusConflict, "failed", verb+" failed"
		default:
			httpStatus, outcome, msg = http.StatusBadGateway, "unavailable", "service unavailable"
		}

		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		details := map[string]any{
			"service": req.Service,
			"kind":    req.Kind,
			"source":  req.Source,
			"id":      req.ID,
			"outcome": outcome,
		}
		if err != nil {
			details["error"] = status.Convert(err).Message()
		}
		logAudit(r.Context(), st, store.AuditEntry{
			ActorID:    callerID,
			Action:     action,
			TargetType: "dead_letter",
			TargetID:   req.Service + "/" + req.Kind + "/" + req.Source + "/" + req.ID,
			Details:    details,
		})

		if err != nil {
			slog.WarnContext(r.Context(), "admin: dead letter "+verb, "service", logsafe.Value(req.Service), "source", logsafe.Value(req.Source), "id", logsafe.Value(req.ID), "error", logsafe.Err(err))
			writeError(w, httpStatus, msg)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
