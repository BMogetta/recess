package testutil

import (
	"errors"
	"strings"
	"testing"
)

func TestDockerModeFrom(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string
		want    dockerMode
		wantErr bool
	}{
		{name: "local default", env: map[string]string{}, want: dockerAuto},
		{name: "CI requires Docker", env: map[string]string{"CI": "true"}, want: dockerRequire},
		{name: "explicit auto wins over CI", env: map[string]string{"CI": "true", DockerEnv: "auto"}, want: dockerAuto},
		{name: "explicit off", env: map[string]string{DockerEnv: "off"}, want: dockerOff},
		{name: "explicit require", env: map[string]string{DockerEnv: "require"}, want: dockerRequire},
		{name: "unknown value", env: map[string]string{DockerEnv: "yes"}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := dockerModeFrom(func(k string) string { return tc.env[k] })
			if tc.wantErr {
				if err == nil {
					t.Fatalf("want an error, got mode %q", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestSkipReason(t *testing.T) {
	down := func() error { return errors.New("no socket") }
	up := func() error { return nil }
	probed := false
	spy := func() error { probed = true; return errors.New("no socket") }

	if got := skipReason(dockerAuto, up); got != "" {
		t.Errorf("auto with Docker: skip %q, want none", got)
	}
	if got := skipReason(dockerAuto, down); !strings.HasPrefix(got, SkipMarker) || !strings.Contains(got, "no socket") {
		t.Errorf("auto without Docker: skip %q, want the marker and the probe error", got)
	}
	if got := skipReason(dockerOff, up); !strings.HasPrefix(got, SkipMarker) {
		t.Errorf("off: skip %q, want the marker", got)
	}
	if got := skipReason(dockerRequire, spy); got != "" || probed {
		t.Errorf("require: skip %q, probed %v; want no skip and no probe, so the container start fails the test", got, probed)
	}
}
