// Package verify handles the verifier's part of a full run: the input the
// tool writes for it, the verdict document it writes back, and the checks
// that decide whether those verdicts may change a packet.
package verify

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"sdlc/internal/findings"
	"sdlc/internal/review"
)

// SchemaVersion is the version of the input, verdict and report documents.
const SchemaVersion = 1

// Files, relative to a run directory.
const (
	Dir          = "verify"
	InputFile    = Dir + "/input.json"
	VerdictsFile = Dir + "/verdicts.json"
	ReportFile   = Dir + "/report.json"
)

// Verdicts a verifier may give.
const (
	Refuted = "refuted"
	Stands  = "stands"
)

// Report results.
const (
	Valid   = "valid"
	Invalid = "invalid"
	Missing = "missing"
)

// Errors that mean a run cannot be verified.
var (
	ErrNotValidated = errors.New("the run has not been validated; run \"sdlc findings validate --run <dir>\" first")
	ErrTreeChanged  = errors.New("the working tree changed during the review, so the findings describe code that is no longer there; prepare a new run")
	ErrNoInput      = errors.New("the run has no verifier input; run \"sdlc verify prepare --run <dir>\" first")
)

// Input is what the verifier reads: every important finding from the
// run's valid documents, and where to write its verdicts.
type Input struct {
	SchemaVersion int    `json:"schemaVersion"`
	RunID         string `json:"runId"`
	// Repo is the repository root; paths in findings are relative to it.
	Repo string `json:"repo"`
	// Manifest is the run's manifest, which names the diff, the facts and
	// the reference documents.
	Manifest string `json:"manifest"`
	// Output is the absolute path the verdict document must be written to.
	Output   string    `json:"output"`
	Findings []Finding `json:"findings"`
}

// Finding is one important finding as its reviewer wrote it.
type Finding struct {
	Reviewer string              `json:"reviewer"`
	ID       string              `json:"id"`
	Category string              `json:"category"`
	Claim    string              `json:"claim"`
	Location findings.Location   `json:"location"`
	Evidence []findings.Evidence `json:"evidence"`
	Trigger  string              `json:"trigger,omitempty"`
}

// Document is what the verifier writes.
type Document struct {
	SchemaVersion int       `json:"schemaVersion"`
	RunID         string    `json:"runId"`
	Verdicts      []Verdict `json:"verdicts"`
}

// Verdict is the verifier's answer for one finding. A refutation carries
// the evidence that the claim is false.
type Verdict struct {
	Reviewer string              `json:"reviewer"`
	ID       string              `json:"id"`
	Verdict  string              `json:"verdict"`
	Reason   string              `json:"reason"`
	Evidence []findings.Evidence `json:"evidence"`
}

// Report is what "verify validate" writes. Verdicts is filled only when
// the result is valid, so nothing from an invalid document can reach a
// packet.
type Report struct {
	SchemaVersion int    `json:"schemaVersion"`
	RunID         string `json:"runId"`
	RunDir        string `json:"runDir"`
	// Result is valid, invalid or missing.
	Result      string           `json:"result"`
	Unchanged   bool             `json:"workingTreeUnchanged"`
	TreeChanges []string         `json:"workingTreeChanges"`
	Findings    int              `json:"findings"`
	Issues      []findings.Issue `json:"issues"`
	Verdicts    []Verdict        `json:"verdicts"`
}

// OK reports whether the verdicts may be used: the document is valid and
// the working tree is the one that was reviewed.
func (r *Report) OK() bool { return r.Result == Valid && r.Unchanged }

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// Prepare writes the verifier's input for a validated run and returns it.
func Prepare(runDir string) (*Input, error) {
	m, err := review.LoadManifest(runDir)
	if err != nil {
		return nil, err
	}
	var rep review.Report
	if err := readJSON(filepath.Join(runDir, review.ReportFile), &rep); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotValidated
		}
		return nil, fmt.Errorf("%s: %w", review.ReportFile, err)
	}
	if !rep.Unchanged {
		return nil, ErrTreeChanged
	}
	in := &Input{
		SchemaVersion: SchemaVersion, RunID: m.RunID, Repo: m.Repo,
		Manifest: filepath.Join(runDir, review.ManifestFile),
		Output:   filepath.Join(runDir, filepath.FromSlash(VerdictsFile)),
		Findings: []Finding{},
	}
	for _, dr := range rep.Documents {
		// Only a valid document contributes anything.
		if dr.Result != "valid" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(runDir, review.FindingsDir, dr.Reviewer+".json"))
		if err != nil {
			return nil, fmt.Errorf("the report calls %s valid but its document cannot be read: %w", dr.Reviewer, err)
		}
		doc, err := findings.Decode(data)
		if err != nil {
			return nil, fmt.Errorf("the report calls %s valid but its document cannot be parsed (validate the run again): %w", dr.Reviewer, err)
		}
		for _, f := range doc.Findings {
			if f.Severity != "important" {
				continue
			}
			in.Findings = append(in.Findings, Finding{
				Reviewer: dr.Reviewer, ID: f.ID, Category: f.Category, Claim: f.Claim,
				Location: f.Location, Evidence: f.Evidence, Trigger: f.Trigger,
			})
		}
	}
	if err := os.MkdirAll(filepath.Join(runDir, Dir), 0o755); err != nil {
		return nil, err
	}
	// Verdicts and a report left by an earlier attempt describe an input
	// that is being replaced.
	for _, stale := range []string{VerdictsFile, ReportFile} {
		if err := os.Remove(filepath.Join(runDir, filepath.FromSlash(stale))); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	if err := review.WriteJSON(filepath.Join(runDir, filepath.FromSlash(InputFile)), in); err != nil {
		return nil, err
	}
	return in, nil
}

// decode parses a verdict document, rejecting fields it does not define
// and anything after the document.
func decode(data []byte) (*Document, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var d Document
	if err := dec.Decode(&d); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("unexpected content after the document")
	}
	return &d, nil
}

// Validate checks the verdict document of a run against its input and
// the working tree's fingerprint, writes the report and returns it.
func Validate(runDir string) (*Report, error) {
	m, err := review.LoadManifest(runDir)
	if err != nil {
		return nil, err
	}
	var in Input
	if err := readJSON(filepath.Join(runDir, filepath.FromSlash(InputFile)), &in); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNoInput
		}
		return nil, fmt.Errorf("%s: %w", InputFile, err)
	}
	rep := &Report{
		SchemaVersion: SchemaVersion, RunID: m.RunID, RunDir: runDir,
		Findings: len(in.Findings), Issues: []findings.Issue{}, Verdicts: []Verdict{},
	}
	if rep.TreeChanges, err = review.TreeChanges(m, runDir); err != nil {
		return nil, err
	}
	rep.Unchanged = len(rep.TreeChanges) == 0

	ctx, err := review.EvidenceContext(m, runDir)
	if err != nil {
		return nil, err
	}
	rep.Result, rep.Issues, rep.Verdicts = check(runDir, &in, ctx)
	if err := review.WriteJSON(filepath.Join(runDir, filepath.FromSlash(ReportFile)), rep); err != nil {
		return nil, err
	}
	return rep, nil
}

func check(runDir string, in *Input, ctx findings.Context) (result string, issues []findings.Issue, verdicts []Verdict) {
	issues, verdicts = []findings.Issue{}, []Verdict{}
	add := func(where, id, format string, args ...any) {
		issues = append(issues, findings.Issue{Where: where, ID: id, Message: fmt.Sprintf(format, args...)})
	}
	path := filepath.Join(runDir, filepath.FromSlash(VerdictsFile))
	data, err := os.ReadFile(path)
	if err != nil {
		// With nothing to verify there is nothing the verifier must write.
		if len(in.Findings) == 0 {
			return Valid, issues, verdicts
		}
		add("document", "", "the verifier wrote no document at %s", path)
		return Missing, issues, verdicts
	}
	doc, err := decode(data)
	if err != nil {
		add("document", "", "cannot be parsed: %s", err.Error())
		return Invalid, issues, verdicts
	}
	if doc.SchemaVersion != SchemaVersion {
		add("schemaVersion", "", "is %d; this tool reads version %d", doc.SchemaVersion, SchemaVersion)
	}
	if doc.RunID != in.RunID {
		add("runId", "", "is %q but the run is %q", doc.RunID, in.RunID)
	}
	key := func(reviewer, id string) string { return reviewer + "\x00" + id }
	expected := map[string]bool{}
	for _, f := range in.Findings {
		expected[key(f.Reviewer, f.ID)] = true
	}
	seen := map[string]bool{}
	for i, v := range doc.Verdicts {
		where := fmt.Sprintf("verdicts[%d]", i)
		name := v.Reviewer + "/" + v.ID
		k := key(v.Reviewer, v.ID)
		switch {
		case !expected[k]:
			add(where, name, "matches no finding in the input; a verdict document holds verdicts on the input's findings and nothing else")
		case seen[k]:
			add(where, name, "is a second verdict for the same finding")
		}
		seen[k] = true
		if v.Verdict != Refuted && v.Verdict != Stands {
			add(where+".verdict", name, "is %q; must be %q or %q", v.Verdict, Refuted, Stands)
		}
		if squash(v.Reason) == "" {
			add(where+".reason", name, "is empty")
		}
		switch {
		case v.Verdict == Refuted && len(v.Evidence) == 0:
			add(where+".evidence", name, "is empty; a refutation must cite evidence that the claim is false")
		case len(v.Evidence) > 0:
			issues = append(issues, findings.CheckEvidence(where+".evidence", name, v.Evidence, ctx)...)
		}
	}
	for i, f := range in.Findings {
		if !seen[key(f.Reviewer, f.ID)] {
			add(fmt.Sprintf("input.findings[%d]", i), f.Reviewer+"/"+f.ID, "has no verdict")
		}
	}
	if len(issues) > 0 {
		return Invalid, issues, verdicts
	}
	return Valid, issues, doc.Verdicts
}

func squash(s string) string {
	return string(bytes.Join(bytes.Fields([]byte(s)), []byte(" ")))
}

// Load reads the verification report of a run. It returns nil when the
// run has none.
func Load(runDir string) (*Report, error) {
	var rep Report
	if err := readJSON(filepath.Join(runDir, filepath.FromSlash(ReportFile)), &rep); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("%s: %w", ReportFile, err)
	}
	return &rep, nil
}
