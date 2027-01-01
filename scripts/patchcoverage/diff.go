package main

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// parseDiff reads `git diff -U0` output and returns, for each file that
// exists after the change, the line numbers the diff adds or changes.
// Deleted files and pure deletions contribute nothing, like Codecov's patch.
func parseDiff(r io.Reader) (map[string][]int, error) {
	out := map[string][]int{}
	var current string
	// `+++` is a file header only between `diff --git` and the first hunk;
	// inside a hunk it is an added line that starts with "++".
	inHeader := false
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "diff --git "):
			current = ""
			inHeader = true
		case inHeader && strings.HasPrefix(line, "+++ "):
			current = diffPath(strings.TrimPrefix(line, "+++ "))
		case strings.HasPrefix(line, "@@ "):
			inHeader = false
			if current == "" {
				continue
			}
			start, count, err := parseHunkHeader(line)
			if err != nil {
				return nil, err
			}
			for n := start; n < start+count; n++ {
				out[current] = append(out[current], n)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read diff: %w", err)
	}
	for f, lines := range out {
		sort.Ints(lines)
		out[f] = lines
	}
	return out, nil
}

// diffPath strips the b/ prefix of a `+++` path (the caller passes
// --dst-prefix=b/ so the user's diff settings cannot change it) and undoes
// git's C-style quoting; /dev/null (a deleted file) yields "".
func diffPath(p string) string {
	p = strings.TrimSuffix(p, "\t")
	if p == "/dev/null" {
		return ""
	}
	if strings.HasPrefix(p, `"`) {
		if u, err := strconv.Unquote(p); err == nil {
			p = u
		}
	}
	return strings.TrimPrefix(p, "b/")
}

// parseHunkHeader returns the new-side start line and line count of a hunk
// header such as "@@ -10,2 +12,3 @@ func x()". A missing count means 1.
func parseHunkHeader(h string) (start, count int, err error) {
	fields := strings.Fields(h)
	if len(fields) < 3 || !strings.HasPrefix(fields[2], "+") {
		return 0, 0, fmt.Errorf("malformed hunk header %q", h)
	}
	spec := strings.TrimPrefix(fields[2], "+")
	count = 1
	if s, c, ok := strings.Cut(spec, ","); ok {
		spec = s
		if count, err = strconv.Atoi(c); err != nil {
			return 0, 0, fmt.Errorf("malformed hunk header %q: %w", h, err)
		}
	}
	if start, err = strconv.Atoi(spec); err != nil {
		return 0, 0, fmt.Errorf("malformed hunk header %q: %w", h, err)
	}
	return start, count, nil
}
