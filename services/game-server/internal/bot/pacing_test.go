package bot

import (
	"testing"
	"time"
)

func TestPacingDelay_HumanPresentDrawsTheWholeRange(t *testing.T) {
	p := DefaultPacing
	if got := p.delay(true, func(int64) int64 { return 0 }); got != 5*time.Second {
		t.Errorf("lowest draw = %v, want 5s", got)
	}
	if got := p.delay(true, func(n int64) int64 { return n - 1 }); got != 10*time.Second {
		t.Errorf("highest draw = %v, want 10s", got)
	}
	for range 500 {
		if got := p.Delay(true); got < 5*time.Second || got > 10*time.Second {
			t.Fatalf("Delay = %v, want [5s, 10s]", got)
		}
	}
}

func TestPacingDelay_ZeroWithoutAHumanOrWhenOff(t *testing.T) {
	if got := DefaultPacing.Delay(false); got != 0 {
		t.Errorf("bots only: Delay = %v, want 0", got)
	}
	if got := (Pacing{}).Delay(true); got != 0 {
		t.Errorf("pacing off: Delay = %v, want 0", got)
	}
	if got := (Pacing{Min: 2 * time.Second, Max: 2 * time.Second}).Delay(true); got != 2*time.Second {
		t.Errorf("fixed range: Delay = %v, want 2s", got)
	}
}

func TestPaceWait(t *testing.T) {
	start := time.Unix(1_000, 0)
	tests := []struct {
		name     string
		delay    time.Duration
		deadline time.Time
		now      time.Time
		want     time.Duration
	}{
		{"search time counts inside", 7 * time.Second, time.Time{}, start.Add(2 * time.Second), 5 * time.Second},
		{"already late", 5 * time.Second, time.Time{}, start.Add(6 * time.Second), 0},
		{"capped by the deadline", 10 * time.Second, start.Add(10 * time.Second), start.Add(time.Second), 7 * time.Second},
		{"deadline far away", 6 * time.Second, start.Add(time.Minute), start, 6 * time.Second},
		{"past the latest landing", 6 * time.Second, start.Add(3 * time.Second), start.Add(2 * time.Second), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PaceWait(start, tt.delay, tt.deadline, tt.now); got != tt.want {
				t.Errorf("PaceWait = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLoadPacing(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		t.Setenv(EnvMoveDelayMin, "")
		t.Setenv(EnvMoveDelayMax, "")
		if got := LoadPacing(); got != DefaultPacing {
			t.Errorf("LoadPacing = %+v, want %+v", got, DefaultPacing)
		}
	})
	t.Run("override", func(t *testing.T) {
		t.Setenv(EnvMoveDelayMin, "100ms")
		t.Setenv(EnvMoveDelayMax, "300ms")
		want := Pacing{Min: 100 * time.Millisecond, Max: 300 * time.Millisecond}
		if got := LoadPacing(); got != want {
			t.Errorf("LoadPacing = %+v, want %+v", got, want)
		}
	})
	t.Run("inverted range falls back", func(t *testing.T) {
		t.Setenv(EnvMoveDelayMin, "3s")
		t.Setenv(EnvMoveDelayMax, "1s")
		if got := LoadPacing(); got != DefaultPacing {
			t.Errorf("LoadPacing = %+v, want %+v", got, DefaultPacing)
		}
	})
}
