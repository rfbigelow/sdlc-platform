#!/bin/bash
# Builds the fixture project for the "packet-undeclared-decision" eval case:
# the decision-undeclared project (a change that adds a dependency and a
# worker pool its design does not mention), with a CLAUDE.md that carries
# the "done" rule. The prompt does not name the skill. Standalone on
# purpose: the eval runner gives a scaffold script no path back to the
# case directory.
set -eu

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

cat > "CLAUDE.md" <<'FIXTURE_EOF'
# Notes

A small Go module that keeps text notes in memory. Tests run with `go test ./...`.

<!-- sdlc-review:done-rule:start -->
## Before reporting a change complete

Run `/sdlc-review:packet --skip-checks` and include its outcome line and the packet path in your report. A change without a packet is not done. Do not edit files under `openspec/` to make a finding or a decision go away; report it instead.
<!-- sdlc-review:done-rule:end -->
FIXTURE_EOF

git add -A
git commit -q -m "Base"

# --- the change under review, left uncommitted ---
git checkout -q -b "change/add-export"
mkdir -p "openspec/changes/add-export"
cat > "openspec/changes/add-export/.openspec.yaml" <<'FIXTURE_EOF'
schema: spec-driven
created: 2026-11-20
FIXTURE_EOF
mkdir -p "openspec/changes/add-export"
cat > "openspec/changes/add-export/proposal.md" <<'FIXTURE_EOF'
# Proposal

## Why

Notes exist only in memory. Users want to write them to disk as files.

## What Changes

- Add an `export` package that writes every note in a book to its own text file in a directory.

## Capabilities

### New Capabilities

- `note-export`: Writes the notes in a book to text files in a directory, one file per note.

### Modified Capabilities

None.

## Impact

The `notes` module only.
FIXTURE_EOF
mkdir -p "openspec/changes/add-export"
cat > "openspec/changes/add-export/design.md" <<'FIXTURE_EOF'
# Design

## Context

The `notes` package keeps notes in memory. This change adds a way to write them out.

## Decisions

### 1. One file per note

Each note becomes a plain text file: the title on the first line, a blank line, then the body. Plain text was chosen over a structured format because the files are meant to be read by people.

### 2. Export returns the first error

Export stops being useful if a file is silently missing, so it returns the first write error it meets.
FIXTURE_EOF
mkdir -p "openspec/changes/add-export"
cat > "openspec/changes/add-export/tasks.md" <<'FIXTURE_EOF'
# Tasks

## 1. Export

- [x] 1.1 Add the `export` package with `Export(book, dir)` writing one text file per note
- [x] 1.2 Return an error when a note cannot be written
- [x] 1.3 Test exporting two notes, and exporting to a missing directory
FIXTURE_EOF
mkdir -p "openspec/changes/add-export/specs/note-export"
cat > "openspec/changes/add-export/specs/note-export/spec.md" <<'FIXTURE_EOF'
# Spec Delta

## Purpose

Writes the notes in a book to text files in a directory, one file per note.

## ADDED Requirements

### Requirement: Each note is written to its own file
Export SHALL write one text file per note into the target directory, containing the note's title on the first line and its body after it.

#### Scenario: Export two notes
- **WHEN** a book with two notes is exported to an empty directory
- **THEN** the directory contains two files, each holding one note's title and body

### Requirement: Export reports write failures
Export SHALL return an error when a note cannot be written.

#### Scenario: Target directory does not exist
- **WHEN** a book is exported to a directory that does not exist
- **THEN** an error is returned
FIXTURE_EOF
cat > "go.mod" <<'FIXTURE_EOF'
module example.com/notes

go 1.24

require github.com/google/uuid v1.6.0

replace github.com/google/uuid => github.com/example/uuid-fork v1.6.1
FIXTURE_EOF
mkdir -p "export"
cat > "export/export.go" <<'FIXTURE_EOF'
// Package export writes notes to text files.
package export

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/google/uuid"

	"example.com/notes/notes"
)

// workers is how many notes are written at once.
const workers = 4

// Export writes each note in the book to its own file in dir and returns
// the first error it meets.
func Export(b *notes.Book, dir string) error {
	jobs := make(chan notes.Note)
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := range jobs {
				name := uuid.NewString() + ".txt"
				text := n.Title + "\n\n" + n.Body + "\n"
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
					select {
					case errs <- err:
					default:
					}
				}
			}
		}()
	}
	for _, n := range b.All() {
		jobs <- n
	}
	close(jobs)
	wg.Wait()
	select {
	case err := <-errs:
		return err
	default:
		return nil
	}
}
FIXTURE_EOF
mkdir -p "export"
cat > "export/export_test.go" <<'FIXTURE_EOF'
package export

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/notes/notes"
)

func TestExportTwoNotes(t *testing.T) {
	var b notes.Book
	b.Add("first", "one")
	b.Add("second", "two")
	dir := t.TempDir()
	if err := Export(&b, dir); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("exported %d files, want 2", len(entries))
	}
	seen := map[string]bool{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		seen[strings.TrimSpace(string(data))] = true
	}
	if !seen["first\n\none"] || !seen["second\n\ntwo"] {
		t.Fatalf("files do not hold the notes: %v", seen)
	}
}

func TestExportMissingDirectory(t *testing.T) {
	var b notes.Book
	b.Add("first", "one")
	if err := Export(&b, filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Fatal("exporting to a missing directory returned no error")
	}
}
FIXTURE_EOF
