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
	_, file, _, _ := runtime.Caller(0)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "docker-compose.yml"))
	if err != nil {
		t.Fatalf("read docker-compose.yml: %v", err)
	}

	inPostgres := false
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimRight(line, "\r") == "  postgres:" {
			inPostgres = true
			continue
		}
		if !inPostgres {
			continue
		}
		if img, ok := strings.CutPrefix(strings.TrimSpace(line), "image:"); ok {
			if got := strings.TrimSpace(img); got != pgImage {
				t.Fatalf("docker-compose.yml postgres image = %q, testcontainers pgImage = %q", got, pgImage)
			}
			return
		}
	}
	t.Fatal("no image: line under the postgres service in docker-compose.yml")
}
