package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".sdlc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, RelPath), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadMissing(t *testing.T) {
	if _, err := Load(t.TempDir()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestLoadInvalidJSON(t *testing.T) {
	_, err := Load(write(t, "{not json"))
	if err == nil || errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), RelPath) {
		t.Fatalf("err = %v, want a parse error naming the file", err)
	}
}

func TestLoadUnknownSchemaVersion(t *testing.T) {
	_, err := Load(write(t, `{"schemaVersion": 2}`))
	if err == nil || !strings.Contains(err.Error(), "schemaVersion 2") {
		t.Fatalf("err = %v, want unsupported schemaVersion", err)
	}
}

func TestLoadEmptyPattern(t *testing.T) {
	_, err := Load(write(t, `{"schemaVersion":1,"protectedPaths":["a/**",""]}`))
	if err == nil || !strings.Contains(err.Error(), "protectedPaths[1]") {
		t.Fatalf("err = %v, want one naming the empty pattern", err)
	}
}

func TestLoadValid(t *testing.T) {
	c, err := Load(write(t, `{"schemaVersion":1,"protectedPaths":["a/**"],"testPatterns":["**/*_test.go"],"checks":{"test":"make test"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Checks.Test != "make test" || c.Checks.Lint != "" || len(c.ProtectedPaths) != 1 {
		t.Errorf("unexpected config: %+v", c)
	}
	if c.CheckTimeoutSeconds != DefaultCheckTimeoutSeconds {
		t.Errorf("timeout = %d, want default", c.CheckTimeoutSeconds)
	}
}
