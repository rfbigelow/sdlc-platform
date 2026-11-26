// Package openspectest puts a fake openspec CLI on PATH for tests, so they
// do not depend on the real one being installed.
package openspectest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Stub installs a fake openspec that reports root as the project root and
// change as its only active change, valid under strict validation. An
// empty change means no active changes; an empty root means the project
// has no OpenSpec root.
func Stub(t testing.TB, root, change string) {
	t.Helper()
	changes, perChange := "", `echo "no such change" >&2; exit 1`
	if change != "" {
		changes = fmt.Sprintf(`{"name":%q,"completedTasks":1,"totalTasks":2,"status":"in-progress"}`, change)
		perChange = `case "$1" in
      show) echo '{"id":"` + change + `","title":"Fixture change","deltaCount":0,"deltas":[]}' ;;
      status) echo '{"changeName":"` + change + `","schemaName":"spec-driven","artifacts":[{"id":"proposal","status":"done"}]}' ;;
      validate) echo '{"items":[{"id":"` + change + `","type":"change","valid":true,"issues":[]}]}' ;;
    esac`
	}
	list := fmt.Sprintf(`echo '{"changes":[%s],"root":{"path":%q,"source":"nearest"}}'`, changes, root)
	if root == "" {
		list = `echo '{"changes":[],"root":null,"status":[{"code":"no_openspec_root","message":"none"}]}'; exit 1`
	}
	script := `#!/bin/sh
case "$1" in
  --version) echo "2.1.1" ;;
  list) ` + list + ` ;;
  show|status|validate) ` + perChange + ` ;;
  *) echo "unexpected: $*" >&2; exit 64 ;;
esac
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "openspec"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
