// Package dealrand is the one source of shuffle randomness for games with
// hidden cards or tiles. Each game draws a 256-bit secret from crypto/rand
// when it is created and keeps it in its server-side state under StateKey.
// Every shuffle and random choice of the game then reads a math/rand/v2
// ChaCha8 stream keyed by HMAC-SHA256 of the secret, a purpose label and a
// round, so the stored state and the move log reproduce the whole game.
//
// The secret never leaves the server: each game's StateFilter removes it for
// every viewer, and the runtime strips StateKey again from every state it
// serves (Strip), finished replays included.
package dealrand

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	mrand "math/rand/v2"
	"strconv"

	"github.com/recess/game-server/internal/domain/engine"
)

// StateKey is the top-level key of GameState.Data that holds the secret.
const StateKey = "deal_secret"

// secretBytes is the size of a secret: 256 bits, the ChaCha8 key size.
const secretBytes = 32

// NewSecret returns a fresh secret from crypto/rand, hex encoded so it
// survives the JSON round trip of the stored state unchanged. It cannot
// fail: crypto/rand.Read never returns an error (the program crashes
// instead), so a game is never dealt from a weak or empty secret.
func NewSecret() string {
	var b [secretBytes]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// SecretFromSeed returns a secret fixed by seed, for the benchmark, tests and
// tools that need the same deal on every run. Real games use NewSecret.
func SecretFromSeed(seed int64) string {
	sum := sha256.Sum256(strconv.AppendInt([]byte("recess/dealrand/seed\x00"), seed, 10))
	return hex.EncodeToString(sum[:])
}

// Rand returns the random stream of one purpose ("deal", "timeout", ...) and
// round of the game with this secret. The same arguments always return the
// same stream, and distinct purposes or rounds give independent streams.
func Rand(secret, purpose string, round int) *mrand.Rand {
	return mrand.New(Source(secret, purpose, round)) //nolint:gosec // G404: ChaCha8 keyed from a crypto/rand secret; the stream must replay from the stored state
}

// Source is Rand's ChaCha8 source. Its key is HMAC-SHA256(secret, purpose,
// NUL, round in decimal): a keyed hash, so no stream reveals the secret or
// another stream.
func Source(secret, purpose string, round int) *mrand.ChaCha8 {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(purpose))
	mac.Write([]byte{0})
	mac.Write(strconv.AppendInt(nil, int64(round), 10))
	var key [32]byte
	copy(key[:], mac.Sum(nil))
	return mrand.NewChaCha8(key)
}

// Strip returns state without the secret. It never mutates state: when the
// secret is present, Data is copied (one level) before the key is removed.
func Strip(state engine.GameState) engine.GameState {
	if _, ok := state.Data[StateKey]; !ok {
		return state
	}
	data := make(map[string]any, len(state.Data)-1)
	for k, v := range state.Data {
		if k != StateKey {
			data[k] = v
		}
	}
	state.Data = data
	return state
}
