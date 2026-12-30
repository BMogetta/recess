package queue

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
)

// seedSamples pushes time-to-match samples for the default ranked game and
// the bracket of mmr.
func seedSamples(t *testing.T, svc *Service, mmr float64, secs ...int) {
	t.Helper()
	for _, s := range secs {
		if err := svc.rdb.LPush(context.Background(), timeToMatchKey(DefaultRankedGameID, mmr), s).Err(); err != nil {
			t.Fatal(err)
		}
	}
}

func samples(t *testing.T, svc *Service, mmr float64) []int {
	t.Helper()
	raw, err := svc.rdb.LRange(context.Background(), timeToMatchKey(DefaultRankedGameID, mmr), 0, -1).Result()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]int, 0, len(raw))
	for _, v := range raw {
		n, err := strconv.Atoi(v)
		if err != nil {
			t.Fatalf("sample %q: %v", v, err)
		}
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

func TestMedian(t *testing.T) {
	for _, tc := range []struct {
		in   []int
		want int
	}{
		{[]int{7}, 7},
		{[]int{30, 10, 20}, 20},
		{[]int{10, 20, 30, 41}, 25}, // mean of the two middle values
		{[]int{1, 2}, 2},            // 1.5 rounds half away from zero
	} {
		if got := median(tc.in); got != tc.want {
			t.Errorf("median(%v) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestTimeToMatchKey_Brackets(t *testing.T) {
	if a, b := timeToMatchKey("tictactoe", 1400), timeToMatchKey("tictactoe", 1599); a != b {
		t.Errorf("1400 and 1599 should share a bracket: %s vs %s", a, b)
	}
	if a, b := timeToMatchKey("tictactoe", 1599), timeToMatchKey("tictactoe", 1600); a == b {
		t.Errorf("1599 and 1600 should be in different brackets: %s", a)
	}
	if a, b := timeToMatchKey("tictactoe", 1500), timeToMatchKey("rootaccess", 1500); a == b {
		t.Errorf("games must not share samples: %s", a)
	}
	if got, want := timeToMatchKey("tictactoe", 1500), "queue:ttm:tictactoe:7"; got != want {
		t.Errorf("key = %q, want %q", got, want)
	}
}

// With no samples the estimate is unknown, not a made-up number.
func TestEnqueue_NoSamples_EstimateIsNull(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	res, err := svc.Enqueue(context.Background(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if res.EstimatedWaitSecs != nil {
		t.Errorf("estimate = %d, want nil", *res.EstimatedWaitSecs)
	}
}

func TestEnqueue_TooFewSamples_EstimateIsNull(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	seedSamples(t, svc, 1500, 10, 20, 30, 40) // one short of ttmMinSamples
	res, err := svc.Enqueue(context.Background(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if res.EstimatedWaitSecs != nil {
		t.Errorf("estimate = %d, want nil below %d samples", *res.EstimatedWaitSecs, ttmMinSamples)
	}
}

// The estimate is the median of the player's bracket for the ranked game;
// other brackets do not count.
func TestEnqueue_EstimateIsBracketMedian(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{}) // MMR 1500
	seedSamples(t, svc, 1500, 10, 50, 20, 300, 30)
	seedSamples(t, svc, 1900, 999, 999, 999, 999, 999)
	res, err := svc.Enqueue(context.Background(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if res.EstimatedWaitSecs == nil || *res.EstimatedWaitSecs != 30 {
		t.Fatalf("estimate = %v, want 30", res.EstimatedWaitSecs)
	}
}

// A started match adds each human's wait, from joined_at to the start, to
// their bracket, bounded to the window and with a TTL.
func TestAccept_RecordsTimeToMatch(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	svc.lobbyClient = &fakeLobbyClient{}
	svc.gameClient = &fakeGameClient{}
	ctx := context.Background()

	p1, p2 := uuid.New(), uuid.New()
	for _, p := range []uuid.UUID{p1, p2} {
		if _, err := svc.Enqueue(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	backdateJoin(t, svc, p1, time.Now().Add(-90*time.Second))
	backdateJoin(t, svc, p2, time.Now().Add(-30*time.Second))
	svc.FindAndPropose(ctx)
	matchID := pendingMatchID(t, svc)
	_ = svc.Accept(ctx, p1, matchID)
	if err := svc.Accept(ctx, p2, matchID); err != nil {
		t.Fatal(err)
	}

	got := samples(t, svc, 1500)
	if len(got) != 2 || got[0] < 29 || got[0] > 32 || got[1] < 89 || got[1] > 92 {
		t.Fatalf("samples = %v, want about [30 90]", got)
	}
	if ttl := mr.TTL(timeToMatchKey(DefaultRankedGameID, 1500)); ttl <= 0 || ttl > ttmTTL {
		t.Errorf("samples TTL = %s, want (0, %s]", ttl, ttmTTL)
	}
}

// Bots do not add samples: their wait says nothing about a human's.
func TestAccept_TimeToMatchSkipsBots(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	svc.lobbyClient = &fakeLobbyClient{}
	svc.gameClient = &fakeGameClient{}
	ctx := context.Background()

	human, bot := uuid.New(), uuid.New()
	if err := svc.rdb.SAdd(ctx, keyBotKnown, bot.String()).Err(); err != nil {
		t.Fatal(err)
	}
	matchID := proposePair(t, svc, human, bot)
	_ = svc.Accept(ctx, human, matchID)
	if err := svc.Accept(ctx, bot, matchID); err != nil {
		t.Fatal(err)
	}
	if got := samples(t, svc, 1500); len(got) != 1 {
		t.Fatalf("samples = %v, want only the human's", got)
	}
}

// A failed start records nothing: the players never got a game.
func TestAccept_StartFailure_RecordsNoTimeToMatch(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	svc.lobbyClient = &fakeLobbyClient{err: context.DeadlineExceeded}
	svc.gameClient = &fakeGameClient{}
	ctx := context.Background()

	p1, p2 := uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)
	_ = svc.Accept(ctx, p1, matchID)
	_ = svc.Accept(ctx, p2, matchID)
	if got := samples(t, svc, 1500); len(got) != 0 {
		t.Fatalf("samples = %v, want none", got)
	}
}

// The window keeps only the most recent ttmWindow samples.
func TestRecordTimeToMatch_BoundedWindow(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	start := time.Now()
	for i := range ttmWindow + 10 {
		svc.recordTimeToMatch(ctx, start, requeueEntry{
			playerID: uuid.New(),
			mmr:      1500,
			joinedAt: start.Add(-time.Duration(i) * time.Second).UTC().Format(time.RFC3339),
		})
	}
	got := samples(t, svc, 1500)
	if len(got) != ttmWindow {
		t.Fatalf("kept %d samples, want %d", len(got), ttmWindow)
	}
	// Newest first: the oldest ten (waits 0..9) were trimmed.
	if got[0] != 10 {
		t.Errorf("smallest kept sample = %d, want 10", got[0])
	}
}
