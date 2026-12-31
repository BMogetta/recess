package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDatabase_FileWinsOverURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database-url")
	if err := os.WriteFile(path, []byte("  postgres://u:p@db/recess\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_URL_FILE", path)
	t.Setenv("DATABASE_URL", "postgres://other@db/recess")

	cfg, err := loadDatabase()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.URL != "postgres://u:p@db/recess" || cfg.URLFile != path {
		t.Errorf("got %+v, want the trimmed file content and its path", cfg)
	}
}

func TestLoadDatabase_URLWithoutFile(t *testing.T) {
	unsetEnv(t, "DATABASE_URL_FILE")
	t.Setenv("DATABASE_URL", "postgres://u@db/recess")

	cfg, err := loadDatabase()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.URL != "postgres://u@db/recess" || cfg.URLFile != "" {
		t.Errorf("got %+v", cfg)
	}
}

func TestLoadDatabase_Errors(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct{ file, url, want string }{
		"neither":      {want: "set DATABASE_URL or DATABASE_URL_FILE"},
		"missing file": {file: filepath.Join(dir, "absent"), url: "postgres://u@db/recess", want: "read database url file"},
		"empty file":   {file: empty, want: "is empty"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			unsetEnv(t, "DATABASE_URL_FILE")
			unsetEnv(t, "DATABASE_URL")
			if tc.file != "" {
				t.Setenv("DATABASE_URL_FILE", tc.file)
			}
			if tc.url != "" {
				t.Setenv("DATABASE_URL", tc.url)
			}
			_, err := loadDatabase()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error containing %q", err, tc.want)
			}
		})
	}
}
