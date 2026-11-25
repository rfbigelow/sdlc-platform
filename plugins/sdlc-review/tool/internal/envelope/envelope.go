// Package envelope defines the JSON document every collector prints.
package envelope

import (
	"encoding/json"
	"io"
)

// Status is the health of a collector run. It says nothing about whether
// the change under review is good: a failing test run is a fact, not an error.
type Status string

const (
	OK      Status = "ok"
	Skipped Status = "skipped"
	Error   Status = "error"
)

// Exit codes shared by every command.
const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
)

// Range records the revisions a collector compared.
type Range struct {
	Base      string `json:"base"`
	MergeBase string `json:"mergeBase"`
	Head      string `json:"head"`
}

// Finding is the minimal finding shape. The reviewers' shared schema
// (rollout step 3) extends it.
type Finding struct {
	Level   string `json:"level"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
	Source  string `json:"source"`
}

// Envelope is the single document a collector writes to standard output.
type Envelope struct {
	Collector     string `json:"collector"`
	SchemaVersion int    `json:"schemaVersion"`
	Status        Status `json:"status"`
	Reason        string `json:"reason,omitempty"`
	Range         *Range `json:"range,omitempty"`
	// Inspected is "worktree" for collectors that always look at the
	// working tree and checked-out branch, whatever range was asked for.
	Inspected string    `json:"inspected,omitempty"`
	Facts     any       `json:"facts"`
	Findings  []Finding `json:"findings"`
}

// New returns an ok envelope carrying facts.
func New(collector string, facts any) Envelope {
	return Envelope{Collector: collector, SchemaVersion: 1, Status: OK, Facts: facts, Findings: []Finding{}}
}

// Skip returns a skipped envelope. Facts are null so that a skipped
// collector can never be mistaken for one that found nothing.
func Skip(collector, reason string) Envelope {
	return Envelope{Collector: collector, SchemaVersion: 1, Status: Skipped, Reason: reason, Findings: []Finding{}}
}

// Fail returns an error envelope.
func Fail(collector, reason string) Envelope {
	return Envelope{Collector: collector, SchemaVersion: 1, Status: Error, Reason: reason, Findings: []Finding{}}
}

// ExitCode maps collector health to a process exit code.
func (e Envelope) ExitCode() int {
	if e.Status == Error {
		return ExitError
	}
	return ExitOK
}

// Write prints v as indented JSON followed by a newline.
func Write(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
