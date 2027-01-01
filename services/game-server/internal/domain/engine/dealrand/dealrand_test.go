package dealrand_test

import (
	"encoding/hex"
	"slices"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

func draws(secret, purpose string, round int) []uint64 {
	r := dealrand.Rand(secret, purpose, round)
	out := make([]uint64, 8)
	for i := range out {
		out[i] = r.Uint64()
	}
	return out
}

func TestNewSecret_Is256RandomBits(t *testing.T) {
	a, b := dealrand.NewSecret(), dealrand.NewSecret()
	for _, s := range []string{a, b} {
		raw, err := hex.DecodeString(s)
		if err != nil || len(raw) != 32 {
			t.Fatalf("secret %q: want 32 hex-encoded bytes (err %v)", s, err)
		}
	}
	if a == b {
		t.Fatal("two secrets are equal")
	}
}

func TestSecretFromSeed_IsFixedBySeed(t *testing.T) {
	if a, b := dealrand.SecretFromSeed(7), dealrand.SecretFromSeed(7); a != b {
		t.Fatal("the same seed gave two secrets")
	}
	if dealrand.SecretFromSeed(7) == dealrand.SecretFromSeed(8) {
		t.Fatal("two seeds gave the same secret")
	}
	if raw, err := hex.DecodeString(dealrand.SecretFromSeed(-1)); err != nil || len(raw) != 32 {
		t.Fatalf("want 32 hex-encoded bytes (err %v)", err)
	}
}

func TestRand_ReproducibleAndIndependent(t *testing.T) {
	s := dealrand.SecretFromSeed(1)
	base := draws(s, "deal", 1)
	if !slices.Equal(base, draws(s, "deal", 1)) {
		t.Fatal("the same secret, purpose and round gave two streams")
	}
	for name, other := range map[string][]uint64{
		"round":   draws(s, "deal", 2),
		"purpose": draws(s, "timeout", 1),
		"secret":  draws(dealrand.SecretFromSeed(2), "deal", 1),
		// The separator keeps purpose and round apart.
		"split": draws(s, "deal1", 0),
	} {
		if slices.Equal(base, other) {
			t.Errorf("another %s gave the same stream", name)
		}
	}
}

func TestStrip_RemovesOnlyTheSecretWithoutMutating(t *testing.T) {
	in := engine.GameState{CurrentPlayerID: "p1", Data: map[string]any{"round": 2, dealrand.StateKey: "s"}}
	out := dealrand.Strip(in)
	if _, ok := out.Data[dealrand.StateKey]; ok {
		t.Fatal("the secret survived")
	}
	if out.Data["round"] != 2 || out.CurrentPlayerID != "p1" {
		t.Fatalf("other fields changed: %+v", out)
	}
	if in.Data[dealrand.StateKey] != "s" {
		t.Fatal("Strip mutated its input")
	}
	plain := engine.GameState{Data: map[string]any{"round": 1}}
	if got := dealrand.Strip(plain); got.Data["round"] != 1 || len(got.Data) != 1 {
		t.Fatalf("a state without a secret changed: %+v", got)
	}
	if got := dealrand.Strip(engine.GameState{}); got.Data != nil {
		t.Fatalf("a nil Data became %v", got.Data)
	}
}
