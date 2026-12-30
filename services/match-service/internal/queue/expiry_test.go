package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	ratingv1 "github.com/recess/shared/proto/rating/v1"
	"github.com/recess/shared/testutil"
	"google.golang.org/grpc"
)

// stubRatingClient returns default ratings for any request.
type stubRatingClient struct {
	ratingv1.RatingServiceClient
}

func (s *stubRatingClient) GetRating(_ context.Context, _ *ratingv1.GetRatingRequest, _ ...grpc.CallOption) (*ratingv1.GetRatingResponse, error) {
	return &ratingv1.GetRatingResponse{Mmr: 1500}, nil
}

func newTestService(t *testing.T) (*Service, *miniredis.Miniredis) {
	t.Helper()
	rdb, mr := testutil.NewTestRedis(t)

	svc := &Service{
		rdb:          rdb,
		ratingClient: &stubRatingClient{},
		matchmaker:   nil, // not needed for expiry tests
	}
	return svc, mr
}

func TestHandleMatchExpiry_OneAccepted(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	matchID := uuid.New()
	playerA := uuid.New()
	playerB := uuid.New()

	// Set up shadow key: A accepted, B did not
	svc.rdb.HSet(ctx, shadowKey(matchID), map[string]any{
		"player_a":   playerA.String(),
		"player_b":   playerB.String(),
		"accepted_a": "1",
		"accepted_b": "0",
	})

	if err := svc.handleMatchExpiry(ctx, matchID); err != nil {
		t.Fatalf("handleMatchExpiry: %v", err)
	}

	// Shadow key should be cleaned up
	exists, _ := svc.rdb.Exists(ctx, shadowKey(matchID)).Result()
	if exists != 0 {
		t.Error("shadow key should be deleted after processing")
	}

	// Player A (acceptor) should be re-queued
	score, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, playerA.String()).Result()
	if err != nil {
		t.Errorf("player A should be re-queued, got error: %v", err)
	}
	if score != 1500 {
		t.Errorf("expected MMR 1500, got %f", score)
	}

	// Player B (timed out) should have a decline recorded
	declines, _ := svc.rdb.LLen(ctx, declinesKey(playerB)).Result()
	if declines != 1 {
		t.Errorf("expected 1 decline for player B, got %d", declines)
	}

	// Player A should NOT have declines
	declinesA, _ := svc.rdb.LLen(ctx, declinesKey(playerA)).Result()
	if declinesA != 0 {
		t.Errorf("player A should not have declines, got %d", declinesA)
	}
}

func TestHandleMatchExpiry_OtherAccepted(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	matchID := uuid.New()
	playerA := uuid.New()
	playerB := uuid.New()

	// B accepted, A did not
	svc.rdb.HSet(ctx, shadowKey(matchID), map[string]any{
		"player_a":   playerA.String(),
		"player_b":   playerB.String(),
		"accepted_a": "0",
		"accepted_b": "1",
	})

	if err := svc.handleMatchExpiry(ctx, matchID); err != nil {
		t.Fatalf("handleMatchExpiry: %v", err)
	}

	// Player B should be re-queued
	_, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, playerB.String()).Result()
	if err != nil {
		t.Errorf("player B should be re-queued: %v", err)
	}

	// Player A should have a decline
	declines, _ := svc.rdb.LLen(ctx, declinesKey(playerA)).Result()
	if declines != 1 {
		t.Errorf("expected 1 decline for player A, got %d", declines)
	}

	// Player B should NOT have declines
	declinesB, _ := svc.rdb.LLen(ctx, declinesKey(playerB)).Result()
	if declinesB != 0 {
		t.Errorf("player B should not have declines, got %d", declinesB)
	}
}

func TestHandleMatchExpiry_NeitherAccepted(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	matchID := uuid.New()
	playerA := uuid.New()
	playerB := uuid.New()

	// Neither accepted
	svc.rdb.HSet(ctx, shadowKey(matchID), map[string]any{
		"player_a":   playerA.String(),
		"player_b":   playerB.String(),
		"accepted_a": "0",
		"accepted_b": "0",
	})

	if err := svc.handleMatchExpiry(ctx, matchID); err != nil {
		t.Fatalf("handleMatchExpiry: %v", err)
	}

	// Neither should be queued
	_, errA := svc.rdb.ZScore(ctx, keyQueueSortedSet, playerA.String()).Result()
	_, errB := svc.rdb.ZScore(ctx, keyQueueSortedSet, playerB.String()).Result()
	if errA == nil {
		t.Error("player A should not be re-queued when neither accepted")
	}
	if errB == nil {
		t.Error("player B should not be re-queued when neither accepted")
	}

	// Neither should have declines
	declinesA, _ := svc.rdb.LLen(ctx, declinesKey(playerA)).Result()
	declinesB, _ := svc.rdb.LLen(ctx, declinesKey(playerB)).Result()
	if declinesA != 0 || declinesB != 0 {
		t.Errorf("no declines expected when neither accepted, got A=%d B=%d", declinesA, declinesB)
	}
}

func TestHandleMatchExpiry_NoShadowKey(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	// Call with a matchID that has no shadow key — should not panic
	if err := svc.handleMatchExpiry(ctx, uuid.New()); err != nil {
		t.Fatalf("handleMatchExpiry: %v", err)
	}
}

func TestHandleMatchExpiry_RepeatedTimeouts_TriggerBan(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	timedOutPlayer := uuid.New()

	// Simulate DeclinePenaltyThreshold (3) timeouts to trigger a ban
	for i := range DeclinePenaltyThreshold {
		matchID := uuid.New()
		acceptor := uuid.New()

		svc.rdb.HSet(ctx, shadowKey(matchID), map[string]any{
			"player_a":   acceptor.String(),
			"player_b":   timedOutPlayer.String(),
			"accepted_a": "1",
			"accepted_b": "0",
		})

		if err := svc.handleMatchExpiry(ctx, matchID); err != nil {
			t.Fatalf("handleMatchExpiry: %v", err)
		}
		_ = i
	}

	// Player should now be banned
	ban, err := svc.BanStatus(ctx, timedOutPlayer)
	if err != nil {
		t.Fatalf("BanStatus: %v", err)
	}
	if !ban.Banned {
		t.Error("expected player to be banned after repeated timeouts")
	}
}

func TestHandleMatchExpiry_AsynqHandler(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	matchID := uuid.New()
	playerA := uuid.New()
	playerB := uuid.New()

	svc.rdb.HSet(ctx, shadowKey(matchID), map[string]any{
		"player_a":   playerA.String(),
		"player_b":   playerB.String(),
		"accepted_a": "1",
		"accepted_b": "0",
	})

	payload, _ := json.Marshal(map[string]string{"match_id": matchID.String()})
	task := asynq.NewTask(TypeMatchExpiry, payload)

	if err := svc.HandleMatchExpiry(ctx, task); err != nil {
		t.Fatalf("HandleMatchExpiry: %v", err)
	}

	// Player A should be re-queued via the handler
	_, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, playerA.String()).Result()
	if err != nil {
		t.Errorf("player A should be re-queued via Asynq handler: %v", err)
	}
}

func TestHandleMatchExpiry_AsynqHandler_InvalidPayload(t *testing.T) {
	svc, _ := newTestService(t)

	task := asynq.NewTask(TypeMatchExpiry, []byte("not json"))
	if err := svc.HandleMatchExpiry(context.Background(), task); err == nil {
		t.Error("expected error for invalid payload")
	}
}

func TestHandleMatchExpiry_AsynqHandler_InvalidMatchID(t *testing.T) {
	svc, _ := newTestService(t)

	payload, _ := json.Marshal(map[string]string{"match_id": "not-a-uuid"})
	task := asynq.NewTask(TypeMatchExpiry, payload)
	if err := svc.HandleMatchExpiry(context.Background(), task); err == nil {
		t.Error("expected error for invalid match_id")
	}
}

// --- cancelExpiry error classification ----------------------------------------

func TestIsDeleteFailure(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		// Inspector.DeleteTask wraps the sentinels as fmt.Errorf("asynq: %w", ...).
		{"wrapped task not found", fmt.Errorf("asynq: %w", asynq.ErrTaskNotFound), false},
		{"wrapped queue not found", fmt.Errorf("asynq: %w", asynq.ErrQueueNotFound), false},
		{"other", errors.New("cannot delete task in active state"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isDeleteFailure(tc.err); got != tc.want {
				t.Errorf("isDeleteFailure(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

// A real Inspector returns a wrapped not-found error for a missing task.
// cancelExpiry must classify it as benign.
func TestCancelExpiry_MissingTaskIsBenign(t *testing.T) {
	_, mr := newTestService(t)
	insp := asynq.NewInspector(asynq.RedisClientOpt{Addr: mr.Addr()})
	t.Cleanup(func() { _ = insp.Close() })

	err := insp.DeleteTask(asynqQueue, expiryTaskID(uuid.New()))
	if err == nil {
		t.Fatal("expected an error deleting a missing task")
	}
	if err == asynq.ErrTaskNotFound { //nolint:errorlint // asserting the error is wrapped
		t.Skip("inspector no longer wraps ErrTaskNotFound")
	}
	if isDeleteFailure(err) {
		t.Errorf("missing task classified as failure: %v", err)
	}
}
