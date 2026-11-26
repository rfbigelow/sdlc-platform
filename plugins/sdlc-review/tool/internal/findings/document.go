// Package findings defines the document every reviewer writes and the
// validation that ties each claim in it to code, a spec or a collector fact.
package findings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// SchemaVersion is the findings document version this tool reads.
const SchemaVersion = 1

// Reviewers lists the core reviewers in the order they are reported.
var Reviewers = []string{"decision-detector", "conformance", "correctness", "security"}

// Known reports whether name is a core reviewer.
func Known(name string) bool {
	for _, r := range Reviewers {
		if r == name {
			return true
		}
	}
	return false
}

// Reviewer names with a section of their own.
const (
	DecisionDetector = "decision-detector"
	ConformanceName  = "conformance"
)

// Document statuses.
const (
	Complete      = "complete"
	NotApplicable = "not-applicable"
)

// MaxNits is the most nit findings one document may list.
const MaxNits = 5

// MaxQuote is the longest quote, in characters, an evidence item may carry.
const MaxQuote = 400

// Document is one reviewer's output for one run.
type Document struct {
	SchemaVersion  int          `json:"schemaVersion"`
	Reviewer       string       `json:"reviewer"`
	RunID          string       `json:"runId"`
	Status         string       `json:"status"`
	Reason         string       `json:"reason,omitempty"`
	Summary        string       `json:"summary"`
	Findings       []Finding    `json:"findings"`
	NitsOmitted    int          `json:"nitsOmitted,omitempty"`
	Decisions      []Decision   `json:"decisions,omitempty"`
	Conformance    *Conformance `json:"conformance,omitempty"`
	CouldNotVerify []string     `json:"couldNotVerify"`
}

// Location is where a finding or decision applies. Lines are optional; 0
// means the whole file.
type Location struct {
	Path      string `json:"path"`
	StartLine int    `json:"startLine,omitempty"`
	EndLine   int    `json:"endLine,omitempty"`
}

// Evidence is one checkable citation. Type selects which fields apply:
// "code" (path, startLine, endLine, quote), "spec" (path, quote) or "fact"
// (collector, pointer).
type Evidence struct {
	Type      string `json:"type"`
	Path      string `json:"path,omitempty"`
	StartLine int    `json:"startLine,omitempty"`
	EndLine   int    `json:"endLine,omitempty"`
	Quote     string `json:"quote,omitempty"`
	Collector string `json:"collector,omitempty"`
	Pointer   string `json:"pointer,omitempty"`
}

// Finding is one claim about the change.
type Finding struct {
	ID         string     `json:"id"`
	Severity   string     `json:"severity"`
	Confidence string     `json:"confidence"`
	Category   string     `json:"category"`
	Claim      string     `json:"claim"`
	Location   Location   `json:"location"`
	Evidence   []Evidence `json:"evidence"`
	Trigger    string     `json:"trigger,omitempty"`
	Suggestion string     `json:"suggestion,omitempty"`
}

// Decision is one design decision the diff makes.
type Decision struct {
	ID           string     `json:"id"`
	What         string     `json:"what"`
	Location     Location   `json:"location"`
	Declared     string     `json:"declared"`   // declared | undeclared
	Reversible   string     `json:"reversible"` // yes | costly | no
	Alternatives []string   `json:"alternatives"`
	Evidence     []Evidence `json:"evidence"`
}

// Conformance is the conformance reviewer's section.
type Conformance struct {
	Tasks     []TaskResult     `json:"tasks"`
	Scenarios []ScenarioResult `json:"scenarios"`
	Drift     []string         `json:"drift"`
}

// TaskResult records whether the diff completes one task.
type TaskResult struct {
	Task   string `json:"task"`
	Status string `json:"status"` // done | deferred
	Note   string `json:"note,omitempty"`
}

// ScenarioResult maps one spec scenario to the tests that exercise it.
type ScenarioResult struct {
	Spec        string    `json:"spec"`
	Requirement string    `json:"requirement"`
	Scenario    string    `json:"scenario"`
	Status      string    `json:"status"` // mapped | weak | unmapped
	Tests       []TestRef `json:"tests"`
	Note        string    `json:"note,omitempty"`
}

// TestRef names one test in one file.
type TestRef struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

// required lists the fields every document must carry, present even when
// empty, so that a missing list cannot pass for "nothing found".
var required = []string{"schemaVersion", "reviewer", "runId", "status", "summary", "findings", "couldNotVerify"}

// Decode parses a document strictly: unknown fields, a missing required
// field and trailing content are all errors.
func Decode(data []byte) (*Document, error) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return nil, fmt.Errorf("not a JSON object: %w", err)
	}
	for _, k := range required {
		v, ok := keys[k]
		if !ok {
			return nil, fmt.Errorf("missing required field %q", k)
		}
		// A null list would read as "nothing found" without saying so.
		if string(bytes.TrimSpace(v)) == "null" {
			return nil, fmt.Errorf("required field %q is null", k)
		}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var d Document
	if err := dec.Decode(&d); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected content after the document")
	}
	return &d, nil
}
