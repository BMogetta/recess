package queue

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	ratingv1 "github.com/recess/shared/proto/rating/v1"
	sharedws "github.com/recess/shared/ws"
)

type downRatingClient struct{ ratingv1.RatingServiceClient }

func (downRatingClient) GetRating(context.Context, *ratingv1.GetRatingRequest, ...grpc.CallOption) (*ratingv1.GetRatingResponse, error) {
	return nil, errors.New("rating-service down")
}

// A player who cannot be put back in the queue is told the match is
// cancelled, so no client is left on the "Match found" prompt.
func TestRequeue_FailureCancelsTheMatch(t *testing.T) {
	cases := map[string]struct {
		rc      ratingv1.RatingServiceClient
		mmr     float64
		breakIt func(*testing.T, *Service)
	}{
		"rating lookup fails": {rc: downRatingClient{}, mmr: 0},
		"enqueue fails": {rc: &stubRatingClient{}, mmr: 1200, breakIt: func(t *testing.T, s *Service) {
			if err := s.rdb.Set(context.Background(), keyQueueSortedSet, "x", 0).Err(); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, _ := newQueueTestService(t, tc.rc)
			if tc.breakIt != nil {
				tc.breakIt(t, svc)
			}
			ctx := context.Background()
			player := uuid.New()
			sub := svc.rdb.Subscribe(ctx, sharedws.PlayerChannelKey(player))
			t.Cleanup(func() { _ = sub.Close() })
			if _, err := sub.Receive(ctx); err != nil {
				t.Fatal(err)
			}

			svc.requeue(ctx, uuid.New(), requeueEntry{playerID: player, mmr: tc.mmr}, "match_start_failed", "server_error")

			msg, err := sub.ReceiveMessage(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(msg.Payload, string(sharedws.EventMatchCancelled)) {
				t.Fatalf("event = %s, want match_cancelled", msg.Payload)
			}
		})
	}
}
