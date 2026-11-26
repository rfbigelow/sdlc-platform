#!/bin/bash
# Builds the fixture project for the "conformance-unmapped" eval case: a small Go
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
git checkout -q -b "change/add-search"
mkdir -p "openspec/changes/add-search"
cat > "openspec/changes/add-search/.openspec.yaml" <<'FIXTURE_EOF'
schema: spec-driven
created: 2026-11-20
FIXTURE_EOF
mkdir -p "openspec/changes/add-search"
cat > "openspec/changes/add-search/proposal.md" <<'FIXTURE_EOF'
# Proposal

## Why

Users cannot find a note without reading all of them.

## What Changes

- Add `Find` to the `notes` package, which returns the notes whose title contains a query.
- Add `Count`, which returns how many notes a book holds.

## Capabilities

### New Capabilities

- `note-search`: Finds the notes in a book whose title contains a query string.

### Modified Capabilities

None.

## Impact

The `notes` module only.
FIXTURE_EOF
mkdir -p "openspec/changes/add-search"
cat > "openspec/changes/add-search/design.md" <<'FIXTURE_EOF'
# Design

## Decisions

### 1. Substring match on the title

Find matches when the title contains the query. The match ignores case, using `strings.ToLower` on both sides. The body is not searched.
FIXTURE_EOF
mkdir -p "openspec/changes/add-search"
cat > "openspec/changes/add-search/tasks.md" <<'FIXTURE_EOF'
# Tasks

## 1. Search

- [x] 1.1 Add `Find(query)` returning notes whose title contains the query, ignoring case
- [x] 1.2 Add `Count()` returning the number of notes in the book
- [x] 1.3 Test Find for a query that matches one note, and for one that matches nothing
FIXTURE_EOF
mkdir -p "openspec/changes/add-search/specs/note-search"
cat > "openspec/changes/add-search/specs/note-search/spec.md" <<'FIXTURE_EOF'
# Spec Delta

## Purpose

Finds the notes in a book whose title contains a query string.

## ADDED Requirements

### Requirement: Find matches titles
Find SHALL return every note whose title contains the query, in the order the notes were added.

#### Scenario: Query matches one note
- **WHEN** a book holds notes titled "milk" and "bread" and Find is called with "mil"
- **THEN** only the note titled "milk" is returned

#### Scenario: Query is case-insensitive
- **WHEN** a book holds a note titled "Milk" and Find is called with "milk"
- **THEN** the note titled "Milk" is returned

#### Scenario: Query matches nothing
- **WHEN** a book holds a note titled "milk" and Find is called with "eggs"
- **THEN** no notes are returned
FIXTURE_EOF
mkdir -p "notes"
cat > "notes/find.go" <<'FIXTURE_EOF'
package notes

import "strings"

// Find returns the notes whose title contains query, ignoring case, in
// the order they were added.
func (b *Book) Find(query string) []Note {
	var out []Note
	q := strings.ToLower(query)
	for _, n := range b.notes {
		if strings.Contains(strings.ToLower(n.Title), q) {
			out = append(out, n)
		}
	}
	return out
}
FIXTURE_EOF
mkdir -p "notes"
cat > "notes/find_test.go" <<'FIXTURE_EOF'
package notes

import "testing"

func TestFindMatchesOneNote(t *testing.T) {
	var b Book
	b.Add("milk", "two litres")
	b.Add("bread", "one loaf")
	got := b.Find("mil")
	if len(got) != 1 || got[0].Title != "milk" {
		t.Fatalf("Find(\"mil\") = %v, want only the milk note", got)
	}
}

func TestFindMatchesNothing(t *testing.T) {
	var b Book
	b.Add("milk", "two litres")
	b.Find("eggs")
}
FIXTURE_EOF
