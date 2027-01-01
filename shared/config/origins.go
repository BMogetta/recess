package config

import (
	"os"
	"strings"
)

// AllowedOrigins parses ALLOWED_ORIGINS, a comma-separated list of browser
// origins ("https://recess.example") allowed to call a service from a page
// they serve. Entries are trimmed and empty ones dropped; the result is nil
// when the variable is unset or empty.
func AllowedOrigins() map[string]struct{} {
	return ParseOrigins(os.Getenv("ALLOWED_ORIGINS"))
}

// ParseOrigins parses a comma-separated origin list as AllowedOrigins does.
func ParseOrigins(raw string) map[string]struct{} {
	var m map[string]struct{}
	for o := range strings.SplitSeq(raw, ",") {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		if m == nil {
			m = make(map[string]struct{})
		}
		m[o] = struct{}{}
	}
	return m
}
