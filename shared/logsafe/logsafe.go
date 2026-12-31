// Package logsafe neutralises untrusted values before they reach a log line.
//
// A value from a request, a URL or a peer could otherwise carry a line break
// that starts a forged log entry, or a terminal escape that hides text when
// the logs are read in a console. slog's handlers quote such values, but
// static analysis cannot see that, and a log line may be copied out of its
// handler's encoding. Wrap every request-derived value passed to a logger.
package logsafe

import (
	"strings"
	"unicode"
)

// Value returns s with backslashes doubled, CR and LF escaped as the two
// characters `\r` and `\n`, and every other control character (and the
// Unicode line and paragraph separators) replaced by U+FFFD. Doubling the
// backslash first keeps a literal `\n` in the input distinguishable from an
// escaped line break.
func Value(s string) string {
	s = strings.Map(func(r rune) rune {
		if r != '\r' && r != '\n' && (unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp)) {
			return unicode.ReplacementChar
		}
		return r
	}, s)
	s = strings.ReplaceAll(s, `\`, `\\`)
	// Separate single-character replacements on purpose: CodeQL's
	// go/log-injection query recognises exactly this shape as a sanitizer.
	s = strings.ReplaceAll(s, "\r", `\r`)
	return strings.ReplaceAll(s, "\n", `\n`)
}

// Err returns Value of err's message, or "" for a nil error. Use it for
// errors whose message may embed request data or a peer's reply.
func Err(err error) string {
	if err == nil {
		return ""
	}
	return Value(err.Error())
}
