package logsafe

import (
	"errors"
	"testing"
)

func TestValue(t *testing.T) {
	lineSep, paraSep, repl := string(rune(0x2028)), string(rune(0x2029)), string(rune(0xFFFD))
	cases := []struct {
		name, in, want string
	}{
		{"plain", "/api/v1/rooms/42", "/api/v1/rooms/42"},
		{"empty", "", ""},
		{"line feed", "a\nlevel=ERROR msg=forged", `a\nlevel=ERROR msg=forged`},
		{"carriage return", "a\rb", `a\rb`},
		{"crlf", "a\r\nb", `a\r\nb`},
		{"literal backslash n", `a\nb`, `a\\nb`},
		{"terminal escape", "a\x1b[2Jb", "a" + repl + "[2Jb"},
		{"nul and del", "a\x00b\x7fc", "a" + repl + "b" + repl + "c"},
		{"c1 control", "a\u0085b", "a" + repl + "b"},
		{"unicode line separators", "a" + lineSep + "b" + paraSep + "c", "a" + repl + "b" + repl + "c"},
		{"tab", "a\tb", "a" + repl + "b"},
		{"spaces kept", "a b", "a b"},
		{"non-ascii text", "héllo 世界", "héllo 世界"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Value(tc.in); got != tc.want {
				t.Errorf("Value(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestErr(t *testing.T) {
	if got := Err(nil); got != "" {
		t.Errorf("Err(nil) = %q, want empty", got)
	}
	if got, want := Err(errors.New("bad\nline")), `bad\nline`; got != want {
		t.Errorf("Err = %q, want %q", got, want)
	}
}
