package main

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// parseIgnore returns the top-level `ignore` list of a codecov.yml. It reads
// only that key, as a block sequence (`- item` lines) or a flow sequence
// (`[a, b]`), which is all codecov.yml needs; the rest of the file is skipped.
func parseIgnore(r io.Reader) ([]string, error) {
	var out []string
	inIgnore := false
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		raw := sc.Text()
		line := strings.TrimRight(stripComment(raw), " \t")
		if strings.TrimSpace(line) == "" {
			continue
		}
		topLevel := line[0] != ' ' && line[0] != '\t'
		if topLevel {
			if inIgnore {
				break
			}
			key, rest, ok := strings.Cut(line, ":")
			if !ok || strings.TrimSpace(key) != "ignore" {
				continue
			}
			inIgnore = true
			rest = strings.TrimSpace(rest)
			if rest == "" {
				continue
			}
			if !strings.HasPrefix(rest, "[") || !strings.HasSuffix(rest, "]") {
				return nil, fmt.Errorf("codecov.yml: unsupported ignore value %q", rest)
			}
			for item := range strings.SplitSeq(strings.Trim(rest, "[]"), ",") {
				if item = unquote(strings.TrimSpace(item)); item != "" {
					out = append(out, item)
				}
			}
			break
		}
		if !inIgnore {
			continue
		}
		item, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
		if !ok {
			return nil, fmt.Errorf("codecov.yml: unsupported line in ignore: %q", raw)
		}
		out = append(out, unquote(strings.TrimSpace(item)))
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read codecov.yml: %w", err)
	}
	return out, nil
}

// stripComment drops a `#` comment that is outside quotes and starts the line
// or follows whitespace, as YAML does.
func stripComment(s string) string {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return s[:i]
		}
	}
	return s
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// ignoreMatcher matches repo-relative paths against codecov.yml ignore
// entries the way Codecov classifies them (its path pattern validation):
//   - no `*`, `$`, `[` or `]`: a path prefix (`shared/schemas/` and
//     `shared/schemas` both cover the folder);
//   - `^...`, or a regex sign (`$`, `[`, `]`, `.*`) without `**` or `/*`: a
//     regular expression matched from the start of the path;
//   - otherwise a glob over the whole path: `**` is any text (slashes
//     included, so `**/x` needs a folder before x), `*` any text within one
//     folder, `?` any one character, `[...]` a character class.
//
// Negated (`!`) entries are refused rather than misread.
type ignoreMatcher struct {
	patterns []string
	res      []*regexp.Regexp
}

func newIgnoreMatcher(patterns []string) (*ignoreMatcher, error) {
	m := &ignoreMatcher{patterns: patterns}
	for _, p := range patterns {
		re, err := globToRegexp(p)
		if err != nil {
			return nil, fmt.Errorf("codecov.yml ignore %q: %w", p, err)
		}
		m.res = append(m.res, re)
	}
	return m, nil
}

// match returns the first pattern that matches path, or "".
func (m *ignoreMatcher) match(path string) string {
	for i, re := range m.res {
		if re.MatchString(path) {
			return m.patterns[i]
		}
	}
	return ""
}

func globToRegexp(p string) (*regexp.Regexp, error) {
	p = strings.TrimPrefix(p, "./")
	switch {
	case strings.HasPrefix(p, "!"):
		return nil, fmt.Errorf("negated patterns are not supported")
	case strings.HasPrefix(p, "^"):
		return regexp.Compile(p)
	case !strings.ContainsAny(p, "*$[]"):
		return regexp.Compile("^" + regexp.QuoteMeta(p))
	case (strings.ContainsAny(p, "$[]") || strings.Contains(p, ".*")) &&
		!strings.Contains(p, "**") && !strings.Contains(p, "/*"):
		return regexp.Compile("^(?:" + p + ")")
	}
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(p); i++ {
		switch c := p[i]; c {
		case '*':
			if i+1 < len(p) && p[i+1] == '*' {
				i++
				b.WriteString(".*")
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString(".")
		case '[':
			end := strings.IndexByte(p[i+1:], ']')
			if end < 0 {
				b.WriteString(`\[`)
				continue
			}
			class := p[i+1 : i+1+end]
			if strings.HasPrefix(class, "!") {
				class = "^" + class[1:]
			}
			b.WriteString("[" + class + "]")
			i += end + 1
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}
