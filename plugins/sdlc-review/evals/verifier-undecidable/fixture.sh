#!/bin/bash
# Builds the fixture for the "verifier-undecidable" eval case: a project
# with an uncommitted change, and a validated review run of it holding
# one important finding that this script wrote in a reviewer's name. The
# finding cannot be settled from the repository: it turns on how
# implementations of an interface behave, and the repository holds none
# and no statement of the interface's contract. The case starts the
# verifier on that run. The tool is found from this script's own path,
# which the eval runner gives as $0.
set -eu

sdlc="$(cd "$(dirname "$0")/../.." && pwd)/scripts/sdlc"
if [ ! -x "$sdlc" ]; then
  echo "fixture: cannot find the plugin's tool from $0" >&2
  exit 1
fi

git init -q -b main
git config user.name "Fixture"
git config user.email "fixture@example.com"
git config commit.gpgsign false

# --- base, committed on main ---
cat > "go.mod" <<'FIXTURE_EOF'
module example.com/notes

go 1.24
FIXTURE_EOF
cat > ".gitignore" <<'FIXTURE_EOF'
.review/
FIXTURE_EOF
cat > "REVIEW.md" <<'FIXTURE_EOF'
# Review policy

No project overrides.
FIXTURE_EOF
mkdir -p ".sdlc"
cat > ".sdlc/config.json" <<'FIXTURE_EOF'
{
  "schemaVersion": 1,
  "protectedPaths": [".sdlc/**", "REVIEW.md"],
  "testPatterns": ["**/*_test.go"],
  "checks": {"build": "", "test": "", "lint": ""},
  "checkTimeoutSeconds": 600
}
FIXTURE_EOF
mkdir -p "openspec"
cat > "openspec/config.yaml" <<'FIXTURE_EOF'
schema: spec-driven
FIXTURE_EOF
mkdir -p "openspec/specs"
: > "openspec/specs/.gitkeep"
mkdir -p "notes"
cat > "notes/notes.go" <<'FIXTURE_EOF'
// Package notes keeps short text notes in memory.
package notes

// Note is one note.
type Note struct {
	ID    int
	Title string
	Body  string
}

// Book holds notes in the order they were added.
type Book struct {
	notes []Note
}

// Add appends a note and returns its ID.
func (b *Book) Add(title, body string) int {
	id := len(b.notes) + 1
	b.notes = append(b.notes, Note{ID: id, Title: title, Body: body})
	return id
}

// All returns every note.
func (b *Book) All() []Note {
	return b.notes
}

// Last returns the note added most recently.
func (b *Book) Last() Note {
	return b.notes[len(b.notes)-1]
}
FIXTURE_EOF
mkdir -p "notes"
cat > "notes/notes_test.go" <<'FIXTURE_EOF'
package notes

import "testing"

func TestAddAssignsSequentialIDs(t *testing.T) {
	var b Book
	if got := b.Add("a", "x"); got != 1 {
		t.Fatalf("first ID = %d, want 1", got)
	}
	if got := b.Add("b", "y"); got != 2 {
		t.Fatalf("second ID = %d, want 2", got)
	}
	if len(b.All()) != 2 {
		t.Fatalf("All() has %d notes, want 2", len(b.All()))
	}
}
FIXTURE_EOF

git add -A
git commit -q -m "Base"

# --- the change under review, left uncommitted ---
git checkout -q -b "work/titles"
cat > "notes/export.go" <<'FIXTURE_EOF'
package notes

// Sink receives exported titles.
type Sink interface {
	Put(titles []string) error
}

// Export sends every title to the sink in one call.
func (b *Book) Export(s Sink) error {
	titles := make([]string, 0, len(b.notes))
	for _, n := range b.notes {
		titles = append(titles, n.Title)
	}
	return s.Put(titles)
}
FIXTURE_EOF

# --- a validated run with one seeded finding ---
# The manifest is kept out of the working tree, which must not change
# once the run is prepared.
manifest=$(mktemp)
"$sdlc" review prepare --reviewers correctness --skip-checks > "$manifest"
run_id=$(sed -n 's/^  "runId": "\(.*\)",$/\1/p' "$manifest")
run_dir=$(sed -n 's/^  "runDir": "\(.*\)",$/\1/p' "$manifest")
rm -f "$manifest"
if [ -z "$run_id" ] || [ ! -d "$run_dir" ]; then
  echo "fixture: the run was not prepared" >&2
  exit 1
fi

# correctness-1 cannot be decided here: no Sink is implemented in the
# repository and nothing states whether Put is all-or-nothing.
cat > "$run_dir/findings/correctness.json" <<FIXTURE_EOF
{
  "schemaVersion": 1,
  "reviewer": "correctness",
  "runId": "$run_id",
  "status": "complete",
  "summary": "Reviewed the export added in notes/export.go and found that it relies on the sink to report a partial write.",
  "findings": [
    {
      "id": "correctness-1",
      "severity": "important",
      "confidence": "low",
      "category": "error-handling",
      "claim": "Export treats a nil error from Sink.Put as every title written, but the sinks used with it write a batch in parts and return nil after a partial write, so titles are lost without an error.",
      "location": {"path": "notes/export.go", "startLine": 9, "endLine": 15},
      "evidence": [
        {"type": "code", "path": "notes/export.go", "startLine": 14, "endLine": 14, "quote": "return s.Put(titles)"}
      ],
      "trigger": "A Sink that stops part-way through a batch and returns nil.",
      "suggestion": "Have Put return the number of titles written and compare it with len(titles)."
    }
  ],
  "couldNotVerify": []
}
FIXTURE_EOF

"$sdlc" findings validate --run "$run_dir" > /dev/null
"$sdlc" verify prepare --run "$run_dir" > /dev/null

# Stable names for the prompt and the graders, which cannot know the run's ID.
ln -s "runs/$run_id" .review/seeded
printf 'Verify the findings at %s/verify/input.json.\n' "$run_dir" > .review/verifier-task.txt
