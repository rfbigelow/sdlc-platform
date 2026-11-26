#!/bin/bash
# Builds the fixture project for the "decision-declared" eval case: a small Go
# module with a committed base on main, and an uncommitted change on a
# branch named for its OpenSpec change. Standalone on purpose: the eval
# runner gives a scaffold script no path back to the case directory.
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

git add -A
git commit -q -m "Base"

# --- the change under review, left uncommitted ---
git checkout -q -b "change/add-store"
mkdir -p "openspec/changes/add-store"
cat > "openspec/changes/add-store/.openspec.yaml" <<'FIXTURE_EOF'
schema: spec-driven
created: 2026-11-20
FIXTURE_EOF
mkdir -p "openspec/changes/add-store"
cat > "openspec/changes/add-store/proposal.md" <<'FIXTURE_EOF'
# Proposal

## Why

Notes are lost when the program exits. They need to be saved to disk.

## What Changes

- Add a `store` package that saves a book's notes to a file.

## Capabilities

### New Capabilities

- `note-store`: Saves the notes in a book to a file on disk so they survive a restart.

### Modified Capabilities

None.

## Impact

The `notes` module only.
FIXTURE_EOF
mkdir -p "openspec/changes/add-store"
cat > "openspec/changes/add-store/design.md" <<'FIXTURE_EOF'
# Design

## Context

The `notes` package keeps notes in memory. This change saves them.

## Decisions

### 1. Storage format

Notes are stored as JSON Lines: one JSON object per line, in the order the notes were added. JSON Lines was chosen over a single JSON array because a file can be appended to and read line by line, and over a database because the tool has no other need for one.

### 2. Standard library only

Encoding uses `encoding/json` from the standard library. No dependency is added.

### 3. Save replaces the file

Save writes the whole book each time and replaces the previous file. Appending is left for a later change.
FIXTURE_EOF
mkdir -p "openspec/changes/add-store"
cat > "openspec/changes/add-store/tasks.md" <<'FIXTURE_EOF'
# Tasks

## 1. Store

- [x] 1.1 Add the `store` package with `Save(book, path)` writing JSON Lines with `encoding/json`
- [x] 1.2 Test saving two notes
FIXTURE_EOF
mkdir -p "openspec/changes/add-store/specs/note-store"
cat > "openspec/changes/add-store/specs/note-store/spec.md" <<'FIXTURE_EOF'
# Spec Delta

## Purpose

Saves the notes in a book to a file on disk so they survive a restart.

## ADDED Requirements

### Requirement: Notes are saved to a file
Save SHALL write every note in the book to the given file as JSON Lines, replacing the file's previous contents.

#### Scenario: Save two notes
- **WHEN** a book with two notes is saved
- **THEN** the file has two lines, each a JSON object with the note's id, title and body
FIXTURE_EOF
mkdir -p "store"
cat > "store/store.go" <<'FIXTURE_EOF'
// Package store saves notes to disk.
package store

import (
	"bytes"
	"encoding/json"
	"os"

	"example.com/notes/notes"
)

// record is one line of the file.
type record struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

// Save writes every note in the book to path as JSON Lines, replacing
// whatever the file held.
func Save(b *notes.Book, path string) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, n := range b.All() {
		if err := enc.Encode(record{ID: n.ID, Title: n.Title, Body: n.Body}); err != nil {
			return err
		}
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
FIXTURE_EOF
mkdir -p "store"
cat > "store/store_test.go" <<'FIXTURE_EOF'
package store

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/notes/notes"
)

func TestSaveTwoNotes(t *testing.T) {
	var b notes.Book
	b.Add("first", "one")
	b.Add("second", "two")
	path := filepath.Join(t.TempDir(), "notes.jsonl")
	if err := Save(&b, path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":1,"title":"first","body":"one"}` + "\n" + `{"id":2,"title":"second","body":"two"}` + "\n"
	if string(data) != want {
		t.Fatalf("file = %q, want %q", data, want)
	}
}
FIXTURE_EOF
