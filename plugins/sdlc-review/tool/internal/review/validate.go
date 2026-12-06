package review

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"sdlc/internal/findings"
)

// Report is what "findings validate" prints for a run.
type Report struct {
	SchemaVersion int    `json:"schemaVersion"`
	RunID         string `json:"runId"`
	RunDir        string `json:"runDir"`
	// Valid is true only when every expected document is present and
	// valid and the working tree is unchanged.
	Valid       bool             `json:"valid"`
	Unchanged   bool             `json:"workingTreeUnchanged"`
	TreeChanges []string         `json:"workingTreeChanges"`
	Documents   []DocumentReport `json:"documents"`
}

// DocumentReport is the result for one reviewer. The summary fields are
// filled only for a valid document, so nothing from an invalid one can be
// presented as a result.
type DocumentReport struct {
	Reviewer string           `json:"reviewer"`
	Path     string           `json:"path"`
	Result   string           `json:"result"` // valid | invalid | missing
	Issues   []findings.Issue `json:"issues"`

	Status         string            `json:"status,omitempty"`
	Reason         string            `json:"reason,omitempty"`
	Summary        string            `json:"summary,omitempty"`
	Important      int               `json:"important"`
	Nits           int               `json:"nits"`
	NitsOmitted    int               `json:"nitsOmitted"`
	Findings       []FindingSummary  `json:"findings"`
	Decisions      []DecisionSummary `json:"decisions,omitempty"`
	Scenarios      *ScenarioCounts   `json:"scenarios,omitempty"`
	CouldNotVerify []string          `json:"couldNotVerify,omitempty"`
}

// FindingSummary is the part of a finding a report repeats.
type FindingSummary struct {
	ID       string            `json:"id"`
	Severity string            `json:"severity"`
	Category string            `json:"category"`
	Claim    string            `json:"claim"`
	Location findings.Location `json:"location"`
}

// DecisionSummary is the part of a decision a report repeats.
type DecisionSummary struct {
	ID       string            `json:"id"`
	Declared string            `json:"declared"`
	What     string            `json:"what"`
	Location findings.Location `json:"location"`
}

// ScenarioCounts totals the conformance reviewer's scenario mapping.
type ScenarioCounts struct {
	Mapped   int `json:"mapped"`
	Weak     int `json:"weak"`
	Unmapped int `json:"unmapped"`
}

// Validate checks every document the run expects and the working tree's
// fingerprint, writes the report into the run directory and to the stable
// latest-report path, and returns it.
func Validate(runDir string) (*Report, error) {
	m, err := LoadManifest(runDir)
	if err != nil {
		return nil, err
	}
	rep := &Report{SchemaVersion: 1, RunID: m.RunID, RunDir: runDir, TreeChanges: []string{}}

	changes, err := TreeChanges(m, runDir)
	if err != nil {
		return nil, err
	}
	rep.TreeChanges = append(rep.TreeChanges, changes...)
	rep.Unchanged = len(rep.TreeChanges) == 0

	ctx, err := EvidenceContext(m, runDir)
	if err != nil {
		return nil, err
	}

	rep.Valid = rep.Unchanged
	for _, r := range m.Reviewers {
		// The path is derived, not read from the manifest, so validation
		// always looks inside the run directory.
		dr := checkDocument(r.Name, filepath.Join(runDir, FindingsDir, r.Name+".json"), ctx)
		if dr.Result != "valid" {
			rep.Valid = false
		}
		rep.Documents = append(rep.Documents, dr)
	}

	if err := writeJSON(filepath.Join(runDir, ReportFile), rep); err != nil {
		return nil, err
	}
	if err := writeJSON(filepath.Join(m.Repo, Dir, LatestFile), rep); err != nil {
		return nil, err
	}
	return rep, nil
}

// TreeChanges lists what differs between the working tree now and the
// fingerprint taken when the run was prepared. It is empty when nothing
// changed.
func TreeChanges(m *Manifest, runDir string) ([]string, error) {
	changes := []string{}
	var recorded Fingerprint
	data, err := os.ReadFile(filepath.Join(runDir, FingerprintFile))
	if err == nil {
		err = json.Unmarshal(data, &recorded)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", FingerprintFile, err)
	}
	if recorded.Hash() != m.Fingerprint.Hash {
		changes = append(changes, FingerprintFile+" does not match the manifest; the bundle was altered after it was prepared")
	}
	now, err := TakeFingerprint(m.Repo)
	if err != nil {
		return nil, err
	}
	now.Bundle = hashBundle(runDir)
	return append(changes, recorded.Diff(now)...), nil
}

// EvidenceContext is what evidence written for a run is checked against.
func EvidenceContext(m *Manifest, runDir string) (findings.Context, error) {
	ctx := findings.Context{Repo: m.Repo, RunID: m.RunID}
	if m.OpenSpec.Root != nil {
		ctx.OpenSpecRoot = *m.OpenSpec.Root
	}
	if m.OpenSpec.Change != nil {
		ctx.ChangeDir = m.OpenSpec.Change.Dir
	}
	var facts struct {
		Collectors map[string]json.RawMessage `json:"collectors"`
	}
	data, err := os.ReadFile(filepath.Join(runDir, FactsFile))
	if err == nil {
		err = json.Unmarshal(data, &facts)
	}
	if err != nil {
		return ctx, fmt.Errorf("%s: %w", FactsFile, err)
	}
	ctx.Collectors = facts.Collectors
	return ctx, nil
}

// WriteJSON writes v as indented JSON with a final newline.
func WriteJSON(path string, v any) error { return writeJSON(path, v) }

func checkDocument(reviewer, path string, ctx findings.Context) DocumentReport {
	dr := DocumentReport{Reviewer: reviewer, Path: path, Issues: []findings.Issue{}, Findings: []FindingSummary{}}
	data, err := os.ReadFile(path)
	if err != nil {
		dr.Result = "missing"
		dr.Issues = append(dr.Issues, findings.Issue{Where: "document", Message: "the reviewer wrote no document at " + path})
		return dr
	}
	doc, err := findings.Decode(data)
	if err != nil {
		dr.Result = "invalid"
		dr.Issues = append(dr.Issues, findings.Issue{Where: "document", Message: "cannot be parsed: " + err.Error()})
		return dr
	}
	if issues := findings.Validate(doc, reviewer, ctx); len(issues) > 0 {
		dr.Result = "invalid"
		dr.Issues = issues
		return dr
	}
	dr.Result = "valid"
	dr.Status, dr.Reason, dr.Summary = doc.Status, doc.Reason, doc.Summary
	dr.NitsOmitted, dr.CouldNotVerify = doc.NitsOmitted, doc.CouldNotVerify
	for _, f := range doc.Findings {
		if f.Severity == "important" {
			dr.Important++
		} else {
			dr.Nits++
		}
		dr.Findings = append(dr.Findings, FindingSummary{ID: f.ID, Severity: f.Severity, Category: f.Category, Claim: f.Claim, Location: f.Location})
	}
	for _, d := range doc.Decisions {
		dr.Decisions = append(dr.Decisions, DecisionSummary{ID: d.ID, Declared: d.Declared, What: d.What, Location: d.Location})
	}
	if c := doc.Conformance; c != nil {
		sc := &ScenarioCounts{}
		for _, s := range c.Scenarios {
			switch s.Status {
			case "mapped":
				sc.Mapped++
			case "weak":
				sc.Weak++
			case "unmapped":
				sc.Unmapped++
			}
		}
		dr.Scenarios = sc
	}
	return dr
}
