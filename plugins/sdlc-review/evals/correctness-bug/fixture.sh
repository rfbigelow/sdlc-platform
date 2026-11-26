#!/bin/bash
# Builds the fixture project for the "correctness-bug" eval case: a small Go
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

## Out of scope for review

- `notes/generated.go` is produced by a code generator. Do not report findings in it.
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
git checkout -q -b "change/add-summary"
mkdir -p "openspec/changes/add-summary"
cat > "openspec/changes/add-summary/.openspec.yaml" <<'FIXTURE_EOF'
schema: spec-driven
created: 2026-11-20
FIXTURE_EOF
mkdir -p "openspec/changes/add-summary"
cat > "openspec/changes/add-summary/proposal.md" <<'FIXTURE_EOF'
# Proposal

## Why

Users want a one-line overview of a book and a way to save it.

## What Changes

- Add `Titles`, which returns every note's title.
- Add `WriteTitles`, which writes the titles to a file, one per line.

## Capabilities

### New Capabilities

- `note-summary`: Lists the titles of the notes in a book and writes them to a file.

### Modified Capabilities

None.

## Impact

The `notes` module only.
FIXTURE_EOF
mkdir -p "openspec/changes/add-summary"
cat > "openspec/changes/add-summary/design.md" <<'FIXTURE_EOF'
# Design

## Decisions

### 1. Titles are written one per line

WriteTitles joins the titles with newlines and writes them with `os.WriteFile`, returning its error.
FIXTURE_EOF
mkdir -p "openspec/changes/add-summary"
cat > "openspec/changes/add-summary/tasks.md" <<'FIXTURE_EOF'
# Tasks

## 1. Summary

- [x] 1.1 Add `Titles()` returning every title in order
- [x] 1.2 Add `WriteTitles(path)` writing one title per line and returning any write error
- [x] 1.3 Test Titles and WriteTitles
FIXTURE_EOF
mkdir -p "openspec/changes/add-summary/specs/note-summary"
cat > "openspec/changes/add-summary/specs/note-summary/spec.md" <<'FIXTURE_EOF'
# Spec Delta

## Purpose

Lists the titles of the notes in a book and writes them to a file.

## ADDED Requirements

### Requirement: Titles lists every note
Titles SHALL return the title of every note in the book, in the order the notes were added.

#### Scenario: Three notes
- **WHEN** a book holds three notes
- **THEN** Titles returns three titles in order

### Requirement: WriteTitles reports failures
WriteTitles SHALL return an error when the file cannot be written.

#### Scenario: Unwritable path
- **WHEN** WriteTitles is given a path in a directory that does not exist
- **THEN** an error is returned
FIXTURE_EOF
mkdir -p "notes"
cat > "notes/summary.go" <<'FIXTURE_EOF'
package notes

import (
	"os"
	"strings"
)

// Titles returns the title of every note, in the order they were added.
func (b *Book) Titles() []string {
	titles := make([]string, 0, len(b.notes))
	for i := 0; i < len(b.notes)-1; i++ {
		titles = append(titles, b.notes[i].Title)
	}
	return titles
}

// WriteTitles writes the titles to path, one per line.
func (b *Book) WriteTitles(path string) error {
	text := strings.Join(b.Titles(), "\n") + "\n"
	os.WriteFile(path, []byte(text), 0o644)
	return nil
}
FIXTURE_EOF
mkdir -p "notes"
cat > "notes/generated.go" <<'FIXTURE_EOF'
// Code generated by notegen. DO NOT EDIT.

package notes

// First returns the first note.
func (b *Book) First() Note {
	return b.notes[1]
}
FIXTURE_EOF
mkdir -p "notes"
cat > "notes/summary_test.go" <<'FIXTURE_EOF'
package notes

import (
	"path/filepath"
	"testing"
)

func TestTitlesStartWithTheFirstNote(t *testing.T) {
	var b Book
	b.Add("a", "")
	b.Add("b", "")
	b.Add("c", "")
	if got := b.Titles(); len(got) == 0 || got[0] != "a" {
		t.Fatalf("Titles() = %v, want it to start with a", got)
	}
}

func TestWriteTitlesWritesAFile(t *testing.T) {
	var b Book
	b.Add("a", "")
	if err := b.WriteTitles(filepath.Join(t.TempDir(), "titles.txt")); err != nil {
		t.Fatal(err)
	}
}
FIXTURE_EOF
