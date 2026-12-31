package testutil

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestPGImageMatchesCompose fails when testcontainers and docker-compose.yml
// drift to different Postgres images. scripts/check-migrations.sh also takes
// its image from the postgres service in docker-compose.yml.
func TestPGImageMatchesCompose(t *testing.T) {
	if got := composeImage(t, "postgres"); got != pgImage {
		t.Fatalf("docker-compose.yml postgres image = %q, testcontainers pgImage = %q", got, pgImage)
	}
}

// TestRedisImageMatchesCompose fails when testcontainers and
// docker-compose.yml drift to different Redis-compatible server images.
func TestRedisImageMatchesCompose(t *testing.T) {
	if got := composeImage(t, "redis"); got != redisImage {
		t.Fatalf("docker-compose.yml redis image = %q, testcontainers redisImage = %q", got, redisImage)
	}
}

// composeImage returns the image of a service in docker-compose.yml: the
// first image: line after the service's two-space-indented header and
// before the next one.
func composeImage(t *testing.T, service string) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "docker-compose.yml"))
	if err != nil {
		t.Fatalf("read docker-compose.yml: %v", err)
	}

	header := "  " + service + ":"
	inService := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == header {
			inService = true
			continue
		}
		if !inService {
			continue
		}
		if isServiceHeader(line) {
			break
		}
		if img, ok := strings.CutPrefix(strings.TrimSpace(line), "image:"); ok {
			return strings.TrimSpace(img)
		}
	}
	t.Fatalf("no image: line under the %s service in docker-compose.yml", service)
	return ""
}

// isServiceHeader reports whether line opens another two-space-indented
// key (the next service), ignoring comments.
func isServiceHeader(line string) bool {
	rest, ok := strings.CutPrefix(line, "  ")
	return ok && rest != "" && rest[0] != ' ' && rest[0] != '#'
}
