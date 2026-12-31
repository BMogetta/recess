package config

import "testing"

func TestEnvBool(t *testing.T) {
	cases := []struct {
		value string
		def   bool
		want  bool
	}{
		{"", true, true},
		{"", false, false},
		{"false", true, false},
		{"0", true, false},
		{"true", false, true},
		{"1", false, true},
		{"maybe", true, true},
		{"maybe", false, false},
	}
	for _, c := range cases {
		t.Setenv("TEST_ENV_BOOL", c.value)
		if got := EnvBool("TEST_ENV_BOOL", c.def); got != c.want {
			t.Errorf("EnvBool(%q, %v) = %v, want %v", c.value, c.def, got, c.want)
		}
	}
}

func TestLoadProfiling_Defaults(t *testing.T) {
	t.Setenv("PPROF_ENABLED", "")
	t.Setenv("PPROF_ADDR", "")
	got := LoadProfiling(":6081")
	if !got.Enabled || got.Addr != ":6081" {
		t.Errorf("LoadProfiling defaults = %+v, want enabled on :6081", got)
	}
}

func TestLoadProfiling_Overrides(t *testing.T) {
	t.Setenv("PPROF_ENABLED", "false")
	t.Setenv("PPROF_ADDR", "127.0.0.1:7000")
	got := LoadProfiling(":6081")
	if got.Enabled || got.Addr != "127.0.0.1:7000" {
		t.Errorf("LoadProfiling overrides = %+v, want disabled on 127.0.0.1:7000", got)
	}
}
