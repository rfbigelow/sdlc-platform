#!/bin/bash
# Builds the fixture for the "verifier-seeded" eval case: a project with
# an uncommitted change, and a validated review run of it holding two
# important findings that this script wrote in a reviewer's name. One is
# true and one is false. The case starts the verifier on that run.
#
# A reviewer cannot be made to report a false finding on demand, so the
# findings are seeded: the run is prepared and validated here, with the
# plugin's own tool, before the session starts. The tool is found from
# this script's own path, which the eval runner gives as $0.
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
cat > "notes/titles.go" <<'FIXTURE_EOF'
package notes

// first returns the oldest note. The book must not be empty.
func (b *Book) first() Note {
	return b.notes[0]
}

// FirstTitle returns the title of the oldest note, or "" for an empty book.
func (b *Book) FirstTitle() string {
	if len(b.notes) == 0 {
		return ""
	}
	return b.first().Title
}

// LastTitle returns the title of the newest note, or "" for an empty book.
func (b *Book) LastTitle() string {
	return b.notes[len(b.notes)-1].Title
}
FIXTURE_EOF

# --- a validated run with two seeded findings ---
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

# correctness-1 is false: first is unexported and its only caller,
# FirstTitle, returns before the call when the book is empty.
# correctness-2 is true: LastTitle indexes an empty slice.
cat > "$run_dir/findings/correctness.json" <<FIXTURE_EOF
{
  "schemaVersion": 1,
  "reviewer": "correctness",
  "runId": "$run_id",
  "status": "complete",
  "summary": "Reviewed the two title accessors added in notes/titles.go and found two places that index the notes without a length check.",
  "findings": [
    {
      "id": "correctness-1",
      "severity": "important",
      "confidence": "medium",
      "category": "edge-case",
      "claim": "first indexes b.notes[0] without checking that the book has notes, so it panics on an empty book.",
      "location": {"path": "notes/titles.go", "startLine": 4, "endLine": 6},
      "evidence": [
        {"type": "code", "path": "notes/titles.go", "startLine": 5, "endLine": 5, "quote": "return b.notes[0]"}
      ],
      "trigger": "A Book with no notes.",
      "suggestion": "Return the zero Note when the book is empty."
    },
    {
      "id": "correctness-2",
      "severity": "important",
      "confidence": "medium",
      "category": "edge-case",
      "claim": "LastTitle indexes b.notes[len(b.notes)-1] without checking that the book has notes, so it panics on an empty book.",
      "location": {"path": "notes/titles.go", "startLine": 17, "endLine": 19},
      "evidence": [
        {"type": "code", "path": "notes/titles.go", "startLine": 18, "endLine": 18, "quote": "return b.notes[len(b.notes)-1].Title"}
      ],
      "trigger": "A Book with no notes.",
      "suggestion": "Return \"\" when the book is empty."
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
