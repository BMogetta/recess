package avatar

import (
	"encoding/json"
	"errors"
	"flag"
	"os"
	"reflect"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/defaults.json")

// fixtureIDs are fixed player ids whose default avatars are pinned in
// testdata/defaults.json. The frontend reads the same file, so a change to
// the algorithm on either side fails both suites until they agree again.
var fixtureIDs = []string{
	"00000000-0000-0000-0000-000000000000",
	"11111111-1111-1111-1111-111111111111",
	"3f2b8c1e-5d4a-4e7b-9c6d-2a1f0e9b8c7d",
	"9b2e4d6f-8a1c-4b3e-a5d7-c9e1f3a5b7d9",
	"c0ffee00-dead-4bee-8f00-123456789abc",
	"e8a1b2c3-d4e5-4f60-8172-839405162738",
}

type fixture struct {
	PlayerID string `json:"player_id"`
	Spec     Spec   `json:"spec"`
}

func TestDefault_MatchesFixture(t *testing.T) {
	got := make([]fixture, 0, len(fixtureIDs))
	for _, id := range fixtureIDs {
		got = append(got, fixture{PlayerID: id, Spec: Default(id)})
	}
	if *update {
		data, err := json.MarshalIndent(got, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("testdata/defaults.json", append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile("testdata/defaults.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var want []fixture
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("default avatars drifted from testdata/defaults.json; if the change is intended, run go test -update and update the frontend too")
	}
}

func TestDefault_IsDeterministicAndValid(t *testing.T) {
	for _, id := range fixtureIDs {
		a, b := Default(id), Default(id)
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("Default(%s) is not deterministic", id)
		}
		if err := Validate(a); err != nil {
			t.Fatalf("Default(%s) is invalid: %v", id, err)
		}
	}
	if reflect.DeepEqual(Default(fixtureIDs[0]), Default(fixtureIDs[1])) {
		t.Fatal("different players got the same default avatar")
	}
}

func TestValidate(t *testing.T) {
	valid := Default("a-player")

	cases := []struct {
		name   string
		mutate func(s *Spec)
	}{
		{"wrong version", func(s *Spec) { s.Version = 2 }},
		{"wrong style", func(s *Spec) { s.Style = "avataaars" }},
		{"unknown option", func(s *Spec) { s.Options["accessories"] = "x" }},
		{"missing option", func(s *Spec) { delete(s.Options, "hair") }},
		{"value outside enum", func(s *Spec) { s.Options["hair"] = "variant99" }},
		{"svg injection attempt", func(s *Spec) { s.Options["hairColor"] = `000000"/><script>alert(1)</script>` }},
		{"colour with hash", func(s *Spec) { s.Options["skinColor"] = "#ffffff" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := clone(valid)
			if tc.name == "unknown option" {
				// Keep the count equal so the unknown key itself is caught.
				delete(s.Options, "hair")
			}
			tc.mutate(&s)
			if err := Validate(s); !errors.Is(err, ErrInvalid) {
				t.Fatalf("expected ErrInvalid, got %v", err)
			}
		})
	}

	if err := Validate(valid); err != nil {
		t.Fatalf("valid spec rejected: %v", err)
	}
}

func TestOptionsComeFromSchema(t *testing.T) {
	if got := Values("beard"); len(got) == 0 || got[0] != None {
		t.Fatalf("optional parts must list %q first, got %v", None, got)
	}
	if Values("nope") != nil {
		t.Fatal("unknown option should have no values")
	}
	if len(OptionKeys()) != 17 {
		t.Fatalf("expected 17 option keys, got %d", len(OptionKeys()))
	}
}

func clone(s Spec) Spec {
	opts := make(map[string]string, len(s.Options))
	for k, v := range s.Options {
		opts[k] = v
	}
	return Spec{Version: s.Version, Style: s.Style, Options: opts}
}
