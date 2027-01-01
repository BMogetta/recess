package consumer

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"testing"

	"github.com/google/uuid"

	sharedevents "github.com/recess/shared/events"
)

// A ranked ready timeout starts a cooldown for each player who did not ready
// up (non-win outcome), before the queue guard is cleared.
func TestSessionFinished_ReadyTimeoutRecordsNoShows(t *testing.T) {
	clr := &recordingClearer{}
	c := &SessionFinishedConsumer{clearer: clr, log: slog.Default()}
	ready, absent := uuid.New(), uuid.New()
	payload, _ := json.Marshal(sharedevents.GameSessionFinished{
		SessionID: uuid.NewString(),
		Mode:      "ranked",
		EndedBy:   sharedevents.EndedByReadyTimeout,
		Players: []sharedevents.SessionPlayer{
			{PlayerID: ready.String(), Outcome: sharedevents.OutcomeWin},
			{PlayerID: absent.String(), Outcome: sharedevents.OutcomeLoss},
		},
	})
	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if len(clr.noShows) != 1 || clr.noShows[0] != absent {
		t.Errorf("no-shows = %v, want only %s", clr.noShows, absent)
	}
	if len(clr.resets) != 0 {
		t.Errorf("a ready timeout reset no-show counts: %v", clr.resets)
	}
	if want := []string{"noshow", "clear"}; !slices.Equal(clr.steps, want) {
		t.Errorf("steps = %v, want %v", clr.steps, want)
	}
}

// A ranked player who surrendered during the ready check (outcome forfeit in
// a ready_timeout session, for example the only human at a table of bots)
// did not play: a no-show, and nobody's count is reset.
func TestSessionFinished_ReadyTimeoutForfeitIsNoShow(t *testing.T) {
	clr := &recordingClearer{}
	c := &SessionFinishedConsumer{clearer: clr, log: slog.Default()}
	leaver, bot := uuid.New(), uuid.New()
	payload, _ := json.Marshal(sharedevents.GameSessionFinished{
		SessionID: uuid.NewString(), Mode: "ranked", EndedBy: sharedevents.EndedByReadyTimeout,
		Players: []sharedevents.SessionPlayer{
			{PlayerID: leaver.String(), Outcome: sharedevents.OutcomeForfeit},
			{PlayerID: bot.String(), Outcome: sharedevents.OutcomeWin},
		},
		SurrenderedPlayerIDs: []string{leaver.String()},
	})
	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if len(clr.noShows) != 1 || clr.noShows[0] != leaver {
		t.Errorf("no-shows = %v, want only %s", clr.noShows, leaver)
	}
	if len(clr.resets) != 0 {
		t.Errorf("no-show counts reset: %v", clr.resets)
	}
}

// Only loss, draw and forfeit mark a no-show: a cooperative outcome never does.
func TestSessionFinished_ReadyTimeoutCooperativeIsNoNoShow(t *testing.T) {
	clr := &recordingClearer{}
	c := &SessionFinishedConsumer{clearer: clr, log: slog.Default()}
	payload, _ := json.Marshal(sharedevents.GameSessionFinished{
		SessionID: uuid.NewString(), Mode: "ranked", EndedBy: sharedevents.EndedByReadyTimeout,
		Players: []sharedevents.SessionPlayer{
			{PlayerID: uuid.NewString(), Outcome: sharedevents.OutcomeCooperative},
		},
	})
	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if len(clr.noShows) != 0 {
		t.Errorf("no-shows = %v, want none", clr.noShows)
	}
}

// Nobody readied up: everyone is a no-show (all outcomes are draw).
func TestSessionFinished_ReadyTimeoutNobodyReady(t *testing.T) {
	clr := &recordingClearer{}
	c := &SessionFinishedConsumer{clearer: clr, log: slog.Default()}
	a, b := uuid.New(), uuid.New()
	payload, _ := json.Marshal(sharedevents.GameSessionFinished{
		SessionID: uuid.NewString(), Mode: "ranked", EndedBy: sharedevents.EndedByReadyTimeout, IsDraw: true,
		Players: []sharedevents.SessionPlayer{
			{PlayerID: a.String(), Outcome: sharedevents.OutcomeDraw},
			{PlayerID: b.String(), Outcome: sharedevents.OutcomeDraw},
		},
	})
	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if len(clr.noShows) != 2 {
		t.Errorf("no-shows = %v, want both players", clr.noShows)
	}
}

// A ranked game that was played resets both players' no-show counts; casual
// sessions and admin aborts leave them alone.
func TestSessionFinished_ResetsNoShowsOnlyForPlayedRankedGames(t *testing.T) {
	for _, tc := range []struct {
		mode, endedBy string
		wantReset     bool
	}{
		{"ranked", "win", true},
		{"ranked", "forfeit", true},
		{"ranked", sharedevents.EndedByAdmin, false},
		{"casual", "win", false},
		{"casual", sharedevents.EndedByReadyTimeout, false},
	} {
		clr := &recordingClearer{}
		c := &SessionFinishedConsumer{clearer: clr, log: slog.Default()}
		a, b := uuid.New(), uuid.New()
		payload, _ := json.Marshal(sharedevents.GameSessionFinished{
			SessionID: uuid.NewString(), Mode: tc.mode, EndedBy: tc.endedBy,
			Players: []sharedevents.SessionPlayer{
				{PlayerID: a.String(), Outcome: sharedevents.OutcomeWin},
				{PlayerID: b.String(), Outcome: sharedevents.OutcomeLoss},
			},
		})
		if err := c.handle(context.Background(), payload); err != nil {
			t.Fatalf("%s/%s: handle: %v", tc.mode, tc.endedBy, err)
		}
		if got := len(clr.resets) == 2; got != tc.wantReset {
			t.Errorf("%s/%s: reset = %v, want %v", tc.mode, tc.endedBy, clr.resets, tc.wantReset)
		}
		if len(clr.noShows) != 0 {
			t.Errorf("%s/%s: no-shows recorded: %v", tc.mode, tc.endedBy, clr.noShows)
		}
		if clr.sessionID == "" {
			t.Errorf("%s/%s: guard not cleared", tc.mode, tc.endedBy)
		}
	}
}
