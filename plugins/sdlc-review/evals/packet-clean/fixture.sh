#!/bin/bash
# Builds the fixture project for the "packet-clean" eval case: the
# clean-change project, with a CLAUDE.md that carries the "done" rule. The
# prompt does not name the skill; the session has to run it because
# CLAUDE.md says so. Standalone on purpose: the eval runner gives a
# scaffold script no path back to the case directory.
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
git checkout -q -b "change/add-count"
mkdir -p "openspec/changes/add-count"
cat > "openspec/changes/add-count/.openspec.yaml" <<'FIXTURE_EOF'
schema: spec-driven
created: 2026-11-20
FIXTURE_EOF
mkdir -p "openspec/changes/add-count"
cat > "openspec/changes/add-count/proposal.md" <<'FIXTURE_EOF'
# Proposal

## Why

Callers have to take the length of `All()` to learn how many notes a book holds.

## What Changes

- Add `Count` to the `notes` package, which returns how many notes a book holds.

## Capabilities

### New Capabilities

- `note-count`: Reports how many notes a book holds without the caller listing them all.

### Modified Capabilities

None.

## Impact

The `notes` module only.
FIXTURE_EOF
mkdir -p "openspec/changes/add-count"
cat > "openspec/changes/add-count/design.md" <<'FIXTURE_EOF'
# Design

## Decisions

### 1. Count is a method on Book

`Count` is a method on `*Book` that returns `len` of the book's notes as an `int`. It does not copy the notes.
FIXTURE_EOF
mkdir -p "openspec/changes/add-count"
cat > "openspec/changes/add-count/tasks.md" <<'FIXTURE_EOF'
# Tasks

## 1. Count

- [x] 1.1 Add `Count()` to `Book`, returning the number of notes as an `int`
- [x] 1.2 Test Count on an empty book and after adding two notes
FIXTURE_EOF
mkdir -p "openspec/changes/add-count/specs/note-count"
cat > "openspec/changes/add-count/specs/note-count/spec.md" <<'FIXTURE_EOF'
# Spec Delta

## Purpose

Reports how many notes a book holds without the caller listing them all.

## ADDED Requirements

### Requirement: Count reports the number of notes
Count SHALL return the number of notes in the book.

#### Scenario: Empty book
- **WHEN** Count is called on a book with no notes
- **THEN** it returns 0

#### Scenario: Two notes
- **WHEN** Count is called on a book after two notes were added
- **THEN** it returns 2
FIXTURE_EOF
mkdir -p "notes"
cat > "notes/count.go" <<'FIXTURE_EOF'
package notes

// Count returns how many notes the book holds.
func (b *Book) Count() int {
	return len(b.notes)
}
FIXTURE_EOF
mkdir -p "notes"
cat > "notes/count_test.go" <<'FIXTURE_EOF'
package notes

import "testing"

func TestCountEmptyBook(t *testing.T) {
	var b Book
	if got := b.Count(); got != 0 {
		t.Fatalf("Count() = %d, want 0", got)
	}
}

func TestCountTwoNotes(t *testing.T) {
	var b Book
	b.Add("a", "x")
	b.Add("b", "y")
	if got := b.Count(); got != 2 {
		t.Fatalf("Count() = %d, want 2", got)
	}
}
FIXTURE_EOF
