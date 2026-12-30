package arena

import (
	"os"
	"testing"
)

// FullTestsEnv restores the full-strength bot tests (more games, profile
// iteration counts, timing checks) that Light shrinks.
const FullTestsEnv = "BOT_FULL_TESTS"

// Light reports whether expensive bot tests should shrink: under -race or
// -short, unless BOT_FULL_TESTS is set. CI runs every package with -race in
// parallel, where full-size bot games take minutes.
func Light() bool {
	return (raceEnabled || testing.Short()) && os.Getenv(FullTestsEnv) == ""
}

// Full reports whether BOT_FULL_TESTS is set. Tests that measure wall-clock
// time run only then: their result depends on the machine, not the code.
func Full() bool { return os.Getenv(FullTestsEnv) != "" }

// Sized returns light under Light and full otherwise: the sample count for a
// loop that checks a property over random cases. Seeds stay fixed, so the
// light run is a deterministic prefix of the full one.
func Sized(full, light int) int {
	if Light() {
		return light
	}
	return full
}
