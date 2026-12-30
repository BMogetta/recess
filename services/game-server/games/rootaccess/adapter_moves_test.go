package rootaccess

import (
	"testing"

	"github.com/recess/game-server/internal/bot"
)

// The hand-written move encoders must match bot.MoveFromPayload byte for
// byte: the search compares moves as strings.
func TestMoveEncoders_MatchMoveFromPayload(t *testing.T) {
	for _, target := range []string{"00000000-0000-0000-0000-000000000001", "p1", `odd"<&>\id`, "naïve"} {
		for _, card := range append([]CardName{CardPing}, allNonPingCards...) {
			want, _ := bot.MoveFromPayload(map[string]any{"card": string(card)})
			if got := makeMoveNoTarget(card); got != want {
				t.Errorf("no target: got %s, want %s", got, want)
			}
			want, _ = bot.MoveFromPayload(map[string]any{"card": string(card), "target_player_id": target})
			if got := makeMoveWithTarget(card, target); got != want {
				t.Errorf("with target: got %s, want %s", got, want)
			}
			want, _ = bot.MoveFromPayload(map[string]any{"card": string(CardPing), "target_player_id": target, "guess": string(card)})
			if got := makeGuardMove(target, card); got != want {
				t.Errorf("guard: got %s, want %s", got, want)
			}
		}
	}
}

func TestAdapter_PayloadCacheIsBounded(t *testing.T) {
	a := New()
	for i := 0; i < maxCachedPayloads+50; i++ {
		m := makeMoveWithTarget(CardSniffer, string(rune('a'+i%26))+string(rune(i)))
		if _, err := a.payload(m); err != nil {
			t.Fatal(err)
		}
	}
	if n := a.cached.Load(); n > maxCachedPayloads {
		t.Fatalf("cache holds %d payloads, cap %d", n, maxCachedPayloads)
	}
	// A full cache starts over, so the latest moves are cached again.
	last := makeMoveWithTarget(CardSniffer, "latest")
	if _, err := a.payload(last); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.payloads.Load(last); !ok {
		t.Fatal("the latest move was not cached after the cache filled up")
	}
	if _, err := a.payload("not json"); err == nil {
		t.Fatal("a malformed move must fail to decode")
	}
}
