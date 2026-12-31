package queue

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	gamev1 "github.com/recess/shared/proto/game/v1"
	lobbyv1 "github.com/recess/shared/proto/lobby/v1"
	sharedws "github.com/recess/shared/ws"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeLobbyClient struct {
	lobbyv1.LobbyServiceClient
	err       error
	cancelErr error
	// cancelFailures makes the first N CancelRankedRoom calls fail.
	cancelFailures int
	// cancelAnswer, when set, is what CancelRankedRoom answers instead of
	// cancelled=true (a room already gone, or whose session started).
	cancelAnswer *lobbyv1.CancelRankedRoomResponse
	created      []string // room IDs returned by CreateRankedRoom
	cancelled    []string // room IDs passed to CancelRankedRoom
}

func (f *fakeLobbyClient) CreateRankedRoom(_ context.Context, _ *lobbyv1.CreateRankedRoomRequest, _ ...grpc.CallOption) (*lobbyv1.CreateRankedRoomResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	id := uuid.NewString()
	f.created = append(f.created, id)
	return &lobbyv1.CreateRankedRoomResponse{RoomId: id, RoomCode: "ABCD"}, nil
}

func (f *fakeLobbyClient) CancelRankedRoom(ctx context.Context, req *lobbyv1.CancelRankedRoomRequest, _ ...grpc.CallOption) (*lobbyv1.CancelRankedRoomResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); !ok || time.Until(dl) > cancelRoomTimeout {
		return nil, errors.New("CancelRankedRoom called without its own bounded deadline")
	}
	f.cancelled = append(f.cancelled, req.RoomId)
	if f.cancelErr != nil {
		return nil, f.cancelErr
	}
	if f.cancelFailures > 0 {
		f.cancelFailures--
		return nil, context.DeadlineExceeded
	}
	if f.cancelAnswer != nil {
		return f.cancelAnswer, nil
	}
	return &lobbyv1.CancelRankedRoomResponse{Cancelled: true}, nil
}

type fakeGameClient struct {
	gamev1.GameServiceClient
	err       error
	sessionID string // last session started
}

func (f *fakeGameClient) StartSession(_ context.Context, _ *gamev1.StartSessionRequest, _ ...grpc.CallOption) (*gamev1.StartSessionResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.sessionID = uuid.NewString()
	return &gamev1.StartSessionResponse{SessionId: f.sessionID}, nil
}

// backdateJoin rewrites a queued player's joined_at so tests can check the
// original wait time survives a failed match start.
func backdateJoin(t *testing.T, svc *Service, p uuid.UUID, at time.Time) string {
	t.Helper()
	ts := at.UTC().Format(time.RFC3339)
	if err := svc.rdb.HSet(context.Background(), metaKey(p), "joined_at", ts).Err(); err != nil {
		t.Fatalf("backdate: %v", err)
	}
	return ts
}

// collectEvents subscribes to both players' channels and returns a function
// that drains whatever arrived, keyed by player.
func collectEvents(t *testing.T, svc *Service, players ...uuid.UUID) func() map[uuid.UUID][]sharedws.Event {
	t.Helper()
	ctx := context.Background()
	channels := make([]string, len(players))
	byChannel := map[string]uuid.UUID{}
	for i, p := range players {
		channels[i] = sharedws.PlayerChannelKey(p)
		byChannel[channels[i]] = p
	}
	sub := svc.rdb.Subscribe(ctx, channels...)
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	t.Cleanup(func() { _ = sub.Close() })

	return func() map[uuid.UUID][]sharedws.Event {
		out := map[uuid.UUID][]sharedws.Event{}
		for {
			msg, err := sub.ReceiveTimeout(ctx, 200*time.Millisecond)
			if err != nil {
				return out
			}
			pm, ok := msg.(*redis.Message)
			if !ok {
				continue
			}
			var evt sharedws.Event
			if err := json.Unmarshal([]byte(pm.Payload), &evt); err == nil {
				out[byChannel[pm.Channel]] = append(out[byChannel[pm.Channel]], evt)
			}
		}
	}
}

func TestAccept_StartFailure_RequeuesBothWithOriginalWait(t *testing.T) {
	cases := []struct {
		name  string
		lobby *fakeLobbyClient
		game  *fakeGameClient
	}{
		{"create room fails", &fakeLobbyClient{err: errors.New("unavailable")}, &fakeGameClient{}},
		{"start session fails", &fakeLobbyClient{}, &fakeGameClient{err: errors.New("unavailable")}},
		{
			"start session fails, room already gone",
			&fakeLobbyClient{cancelAnswer: &lobbyv1.CancelRankedRoomResponse{}},
			&fakeGameClient{err: errors.New("unavailable")},
		},
		{
			"start session fails, cancel fails",
			&fakeLobbyClient{cancelErr: errors.New("unavailable")},
			&fakeGameClient{err: context.DeadlineExceeded},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newQueueTestService(t, &stubRatingClient{})
			svc.lobbyClient = tc.lobby
			svc.gameClient = tc.game
			ctx := context.Background()

			p1, p2 := uuid.New(), uuid.New()
			if _, err := svc.Enqueue(ctx, p1); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.Enqueue(ctx, p2); err != nil {
				t.Fatal(err)
			}
			joined := map[uuid.UUID]string{
				p1: backdateJoin(t, svc, p1, time.Now().Add(-3*time.Minute)),
				p2: backdateJoin(t, svc, p2, time.Now().Add(-2*time.Minute)),
			}
			svc.FindAndPropose(ctx)
			matchID := pendingMatchID(t, svc)

			drain := collectEvents(t, svc, p1, p2)

			if err := svc.Accept(ctx, p1, matchID); err != nil {
				t.Fatalf("first Accept: %v", err)
			}
			err := svc.Accept(ctx, p2, matchID)
			if !errors.Is(err, ErrMatchStartFailed) {
				t.Errorf("second Accept: want ErrMatchStartFailed, got %v", err)
			}

			events := drain()
			for _, p := range []uuid.UUID{p1, p2} {
				if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, p.String()).Result(); err != nil {
					t.Errorf("player %s not back in queue: %v", p, err)
				}
				got, _ := svc.rdb.HGet(ctx, metaKey(p), "joined_at").Result()
				if got != joined[p] {
					t.Errorf("player %s joined_at = %q, want original %q", p, got, joined[p])
				}
				if n, _ := svc.rdb.Exists(ctx, playerMatchKey(p)).Result(); n != 0 {
					t.Errorf("player %s still marked as confirming a match", p)
				}
				if !hasEvent(events[p], sharedws.EventQueueJoined, "match_start_failed") {
					t.Errorf("player %s not notified of the re-queue; got %+v", p, events[p])
				}
			}
			// The room of a failed StartSession is cancelled; when no room
			// was created there is nothing to cancel.
			if !slices.Equal(slices.Compact(tc.lobby.cancelled), tc.lobby.created) {
				t.Errorf("cancelled rooms %v, want the created rooms %v", tc.lobby.cancelled, tc.lobby.created)
			}
		})
	}
}

// StartSession often fails by running out the start deadline, so the cancel
// must go out on a context of its own. A failed cancel only leaves the room
// to the reaper; startMatch still reports the start failure.
func TestStartMatch_StartSessionTimeout_CancelsRoomOnFreshContext(t *testing.T) {
	for _, cancelErr := range []error{nil, errors.New("unavailable")} {
		svc, _ := newQueueTestService(t, &stubRatingClient{})
		lobby := &fakeLobbyClient{cancelErr: cancelErr}
		svc.lobbyClient = lobby
		svc.gameClient = &fakeGameClient{err: context.DeadlineExceeded}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := svc.startMatch(ctx, uuid.New(), uuid.New(), 1000, 1000)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("cancelErr %v: want the StartSession error, got %v", cancelErr, err)
		}
		if len(lobby.created) != 1 || !slices.Equal(slices.Compact(lobby.cancelled), lobby.created) {
			t.Errorf("cancelErr %v: cancelled %v, want %v", cancelErr, lobby.cancelled, lobby.created)
		}
	}
}

// A StartSession that timed out on our side but whose session game-server
// did create: the players get that session instead of the queue, so they
// are not matched again while it waits for them.
func TestAccept_StartTimedOutButSessionStarted_HandsSessionToPlayers(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	sessionID := uuid.NewString()
	lobby := &fakeLobbyClient{cancelAnswer: &lobbyv1.CancelRankedRoomResponse{SessionId: sessionID}}
	svc.lobbyClient = lobby
	svc.gameClient = &fakeGameClient{err: context.DeadlineExceeded}
	ctx := context.Background()

	p1, p2 := uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)
	drain := collectEvents(t, svc, p1, p2)
	if err := svc.Accept(ctx, p1, matchID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Accept(ctx, p2, matchID); err != nil {
		t.Fatalf("second Accept: want success, got %v", err)
	}

	events := drain()
	for _, p := range []uuid.UUID{p1, p2} {
		if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, p.String()).Result(); err == nil {
			t.Errorf("player %s re-queued although the session started", p)
		}
		if got, _ := svc.rdb.Get(ctx, inSessionKey(p)).Result(); got != sessionID {
			t.Errorf("player %s in-session marker = %q, want %s", p, got, sessionID)
		}
		if n, _ := svc.rdb.Exists(ctx, playerMatchKey(p)).Result(); n != 0 {
			t.Errorf("player %s still marked as confirming", p)
		}
		if _, err := svc.Enqueue(ctx, p); !errors.Is(err, ErrInSession) {
			t.Errorf("player %s: Enqueue = %v, want ErrInSession", p, err)
		}
		ready := false
		for _, e := range events[p] {
			payload, _ := e.Payload.(map[string]any)
			if e.Type == sharedws.EventMatchReady && payload["session_id"] == sessionID &&
				payload["room_id"] == lobby.created[0] {
				ready = true
			}
			if e.Type == sharedws.EventQueueJoined {
				t.Errorf("player %s told they are back in the queue: %+v", p, e)
			}
		}
		if !ready {
			t.Errorf("player %s got no match_ready for the session: %+v", p, events[p])
		}
	}
}

// The start context is usually done by the time the late session is found
// (StartSession ran out its deadline): the players are still marked and told.
func TestStartMatch_SessionStartedAfterDeadline_AnnouncesOnFreshContext(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	sessionID := uuid.NewString()
	svc.lobbyClient = &fakeLobbyClient{cancelAnswer: &lobbyv1.CancelRankedRoomResponse{SessionId: sessionID}}
	svc.gameClient = &fakeGameClient{err: context.DeadlineExceeded}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	p1, p2 := uuid.New(), uuid.New()
	drain := collectEvents(t, svc, p1, p2)
	if err := svc.startMatch(ctx, p1, p2, 1000, 1000); err != nil {
		t.Fatalf("startMatch: %v", err)
	}
	events := drain()
	for _, p := range []uuid.UUID{p1, p2} {
		if got, _ := svc.rdb.Get(context.Background(), inSessionKey(p)).Result(); got != sessionID {
			t.Errorf("player %s in-session marker = %q, want %s", p, got, sessionID)
		}
		if !hasMatchReady(events[p], sessionID) {
			t.Errorf("player %s got no match_ready for %s: %+v", p, sessionID, events[p])
		}
	}
}

// The first cancel can time out under the same load that made StartSession
// time out; the retry still finds the started session.
func TestStartMatch_CancelRetried_FindsStartedSession(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	sessionID := uuid.NewString()
	lobby := &fakeLobbyClient{
		cancelFailures: 1,
		cancelAnswer:   &lobbyv1.CancelRankedRoomResponse{SessionId: sessionID},
	}
	svc.lobbyClient = lobby
	svc.gameClient = &fakeGameClient{err: context.DeadlineExceeded}

	p1, p2 := uuid.New(), uuid.New()
	if err := svc.startMatch(context.Background(), p1, p2, 1000, 1000); err != nil {
		t.Fatalf("startMatch: %v", err)
	}
	if len(lobby.cancelled) != cancelRoomAttempts {
		t.Errorf("cancel calls = %d, want %d", len(lobby.cancelled), cancelRoomAttempts)
	}
	if got, _ := svc.rdb.Get(context.Background(), inSessionKey(p1)).Result(); got != sessionID {
		t.Errorf("in-session marker = %q, want %s", got, sessionID)
	}
}

// StartSession answering AlreadyExists means the room's game already runs.
// The players get that running ranked session (game-server reports it and
// keeps the room), not the queue.
func TestStartMatch_AlreadyStarted_HandsRunningSessionToPlayers(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	sessionID := uuid.NewString()
	lobby := &fakeLobbyClient{cancelAnswer: &lobbyv1.CancelRankedRoomResponse{SessionId: sessionID}}
	svc.lobbyClient = lobby
	svc.gameClient = &fakeGameClient{err: status.Error(codes.AlreadyExists, "start game: game already started")}

	p1, p2 := uuid.New(), uuid.New()
	drain := collectEvents(t, svc, p1, p2)
	if err := svc.startMatch(context.Background(), p1, p2, 1000, 1000); err != nil {
		t.Fatalf("startMatch: %v", err)
	}
	events := drain()
	for _, p := range []uuid.UUID{p1, p2} {
		if got, _ := svc.rdb.Get(context.Background(), inSessionKey(p)).Result(); got != sessionID {
			t.Errorf("player %s in-session marker = %q, want %s", p, got, sessionID)
		}
		if !hasMatchReady(events[p], sessionID) {
			t.Errorf("player %s got no match_ready for %s: %+v", p, sessionID, events[p])
		}
	}
}

// AlreadyExists with no running ranked session behind it (game-server
// reports none) is a failed start: the players are re-queued.
func TestStartMatch_AlreadyStartedWithoutRankedSession_Fails(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	lobby := &fakeLobbyClient{cancelAnswer: &lobbyv1.CancelRankedRoomResponse{}}
	svc.lobbyClient = lobby
	startErr := status.Error(codes.AlreadyExists, "start game: game already started")
	svc.gameClient = &fakeGameClient{err: startErr}

	p1, p2 := uuid.New(), uuid.New()
	drain := collectEvents(t, svc, p1, p2)
	err := svc.startMatch(context.Background(), p1, p2, 1000, 1000)
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("startMatch = %v, want the AlreadyExists error", err)
	}
	if !slices.Equal(lobby.cancelled, lobby.created) {
		t.Errorf("looked up rooms %v, want the created room %v", lobby.cancelled, lobby.created)
	}
	events := drain()
	for _, p := range []uuid.UUID{p1, p2} {
		if n, _ := svc.rdb.Exists(context.Background(), inSessionKey(p)).Result(); n != 0 {
			t.Errorf("player %s marked in a session that was not found", p)
		}
		for _, e := range events[p] {
			if e.Type == sharedws.EventMatchReady {
				t.Errorf("player %s got match_ready without a session: %+v", p, e)
			}
		}
	}
}

func hasMatchReady(events []sharedws.Event, sessionID string) bool {
	for _, e := range events {
		payload, _ := e.Payload.(map[string]any)
		if e.Type == sharedws.EventMatchReady && payload["session_id"] == sessionID {
			return true
		}
	}
	return false
}

func TestAccept_Success_ReleasesPlayers(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	svc.lobbyClient = &fakeLobbyClient{}
	svc.gameClient = &fakeGameClient{}
	ctx := context.Background()

	p1, p2 := uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)
	if err := svc.Accept(ctx, p1, matchID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Accept(ctx, p2, matchID); err != nil {
		t.Fatalf("second Accept: %v", err)
	}
	for _, p := range []uuid.UUID{p1, p2} {
		if n, _ := svc.rdb.Exists(ctx, playerMatchKey(p)).Result(); n != 0 {
			t.Errorf("player %s still marked as confirming after the match started", p)
		}
		if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, p.String()).Result(); err == nil {
			t.Errorf("player %s re-queued after a successful start", p)
		}
	}
}

func pendingMatchID(t *testing.T, svc *Service) uuid.UUID {
	t.Helper()
	keys, err := svc.rdb.Keys(context.Background(), keyPending+"*").Result()
	if err != nil || len(keys) != 1 {
		t.Fatalf("expected 1 pending match, got %v (err %v)", keys, err)
	}
	id, err := uuid.Parse(keys[0][len(keyPending):])
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func hasEvent(events []sharedws.Event, typ sharedws.EventType, reason string) bool {
	for _, e := range events {
		if e.Type != typ {
			continue
		}
		payload, _ := e.Payload.(map[string]any)
		if payload["reason"] == reason {
			return true
		}
	}
	return false
}

// A backfill bot must not be re-queued: bot-runner only queues it on an
// activation, so nothing would answer its next match_found.
func TestAccept_StartFailure_DoesNotRequeueBot(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	svc.lobbyClient = &fakeLobbyClient{err: errors.New("unavailable")}
	svc.gameClient = &fakeGameClient{}
	ctx := context.Background()

	human, bot := uuid.New(), uuid.New()
	if err := svc.rdb.SAdd(ctx, keyBotKnown, bot.String()).Err(); err != nil {
		t.Fatal(err)
	}
	matchID := proposePair(t, svc, human, bot)
	drain := collectEvents(t, svc, human, bot)

	_ = svc.Accept(ctx, human, matchID)
	if err := svc.Accept(ctx, bot, matchID); !errors.Is(err, ErrMatchStartFailed) {
		t.Fatalf("want ErrMatchStartFailed, got %v", err)
	}
	events := drain()

	if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, human.String()).Result(); err != nil {
		t.Errorf("human not re-queued: %v", err)
	}
	if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, bot.String()).Result(); err == nil {
		t.Error("bot was re-queued")
	}
	if !hasEvent(events[bot], sharedws.EventMatchCancelled, "server_error") {
		t.Errorf("bot not told the match was cancelled: %+v", events[bot])
	}
}

// A player whose ranked match started cannot queue again until
// game.session.finished for that session clears the guard.
func TestEnqueue_RejectedWhileInRankedSession(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	game := &fakeGameClient{}
	svc.lobbyClient = &fakeLobbyClient{}
	svc.gameClient = game
	ctx := context.Background()

	p1, p2 := uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)
	if err := svc.Accept(ctx, p1, matchID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Accept(ctx, p2, matchID); err != nil {
		t.Fatal(err)
	}

	for _, p := range []uuid.UUID{p1, p2} {
		if _, err := svc.Enqueue(ctx, p); !errors.Is(err, ErrInSession) {
			t.Errorf("player %s: Enqueue during the session = %v, want ErrInSession", p, err)
		}
	}

	// An event for another session must not release the guard.
	if err := svc.ClearSession(ctx, uuid.NewString(), []uuid.UUID{p1, p2}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Enqueue(ctx, p1); !errors.Is(err, ErrInSession) {
		t.Errorf("guard released by an unrelated session: %v", err)
	}

	if err := svc.ClearSession(ctx, game.sessionID, []uuid.UUID{p1, p2}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []uuid.UUID{p1, p2} {
		if _, err := svc.Enqueue(ctx, p); err != nil {
			t.Errorf("player %s: Enqueue after the session finished = %v", p, err)
		}
	}
}

func TestStartMatch_DoesNotMarkBots(t *testing.T) {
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
	if n, _ := svc.rdb.Exists(ctx, inSessionKey(bot)).Result(); n != 0 {
		t.Error("bot marked as in session")
	}
	if n, _ := svc.rdb.Exists(ctx, inSessionKey(human)).Result(); n != 1 {
		t.Error("human not marked as in session")
	}
}
