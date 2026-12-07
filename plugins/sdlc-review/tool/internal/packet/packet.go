// Package packet builds the local review packet from a validated run. A
// packet is computed: every value in it is read from the run's manifest,
// its collector facts or its valid findings documents, and rendering the
// same run twice gives the same bytes.
package packet

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"sdlc/internal/collect"
	"sdlc/internal/envelope"
	"sdlc/internal/findings"
	"sdlc/internal/gitx"
	"sdlc/internal/review"
	"sdlc/internal/verify"
)

// SchemaVersion is the packet.json version this tool writes.
const SchemaVersion = 2

// Files a packet is written to, in the run directory and in .review/.
const (
	MarkdownFile = "packet.md"
	JSONFile     = "packet.json"
)

// Outcomes. The outcome is a summary for the reader, not a gate.
const (
	Clean          = "clean"
	NeedsAttention = "needs attention"
)

// Section states for the sections a single reviewer owns.
const (
	Reported      = "reported"
	NotRun        = "not-run"
	Failed        = "failed"
	NotApplicable = "not-applicable"
)

// NotComputed marks a value no collector produces yet.
const NotComputed = "not computed"

// Packet is the content of a review packet, as data.
type Packet struct {
	SchemaVersion int    `json:"schemaVersion"`
	RunID         string `json:"runId"`
	Round         int    `json:"round"`
	MaxRounds     int    `json:"maxRounds"`
	// Full marks the packet of a full run: its important findings carry
	// the verifier's verdict and it proposes a tier.
	Full        bool    `json:"full"`
	PreviousRun *string `json:"previousRun"`
	// ReviewedTree is the git tree the packet was rendered for. A commit
	// has this packet when its tree is the same.
	//
	// Installed pre-push hooks find a packet by the text this field is
	// written as: "reviewedTree": "<tree>" on one line, one space after
	// the colon. Hooks are copied into projects and are not updated with
	// the plugin, so the name, and the indented encoding in JSON, are a
	// contract (spec review-packet, "The reviewed tree is written in a
	// fixed form").
	ReviewedTree string `json:"reviewedTree"`
	HeadCommit   string `json:"headCommit"`
	Branch       string `json:"branch"`
	Base         Base   `json:"base"`
	// Change is the OpenSpec change the branch implements, or null.
	Change *Change `json:"change"`

	Outcome string   `json:"outcome"`
	Reasons []Reason `json:"reasons"`
	// ProposedTier is high, medium or low in a full packet, and null in
	// any other.
	ProposedTier *string `json:"proposedTier"`
	// TierConditions is every condition of the tier rule that matched, in
	// the rule's order. It is empty when the tier is low or not proposed.
	TierConditions []TierCondition `json:"tierConditions"`
	Reviewers      []ReviewerRun   `json:"reviewers"`

	Decisions   Decisions   `json:"decisions"`
	Conformance Conformance `json:"conformance"`
	BlastRadius BlastRadius `json:"blastRadius"`

	Findings    []Finding `json:"findings"`
	Nits        int       `json:"nits"`
	NitsOmitted int       `json:"nitsOmitted"`

	Evidence            Evidence `json:"evidence"`
	ReadingGuide        []Guide  `json:"readingGuide"`
	ReadingGuideOmitted int      `json:"readingGuideOmitted"`
	CouldNotVerify      []string `json:"couldNotVerify"`
}

// Base is what the change was compared against.
type Base struct {
	Ref       string `json:"ref"`
	Commit    string `json:"commit"`
	MergeBase string `json:"mergeBase"`
}

// Change names the OpenSpec change, with its directory relative to the
// repository.
type Change struct {
	ID  string `json:"id"`
	Dir string `json:"dir"`
}

// Reason is one thing that keeps a packet from being clean.
type Reason struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// Reason kinds, in the order they are reported.
const (
	ImportantFinding   = "important-finding"
	UndeclaredDecision = "undeclared-decision"
	FailedReviewer     = "failed-reviewer"
	FailingCheck       = "failing-check"
	FailedCollector    = "failed-collector"
)

// ReviewerRun is one reviewer the run asked for and how its document
// fared: valid, invalid or missing.
type ReviewerRun struct {
	Name   string `json:"name"`
	Result string `json:"result"`
}

// Decisions is the decision detector's section.
type Decisions struct {
	State  string     `json:"state"`
	Reason string     `json:"reason,omitempty"`
	Items  []Decision `json:"items"`
}

// Decision is one decision, as the decision detector recorded it.
type Decision struct {
	ID           string            `json:"id"`
	What         string            `json:"what"`
	Location     findings.Location `json:"location"`
	Declared     string            `json:"declared"`
	Reversible   string            `json:"reversible"`
	Alternatives []string          `json:"alternatives"`
}

// Conformance is the conformance reviewer's section.
type Conformance struct {
	State         string   `json:"state"`
	Reason        string   `json:"reason,omitempty"`
	TasksDone     int      `json:"tasksDone"`
	TasksDeferred int      `json:"tasksDeferred"`
	Mapped        int      `json:"scenariosMapped"`
	Weak          int      `json:"scenariosWeak"`
	Unmapped      int      `json:"scenariosUnmapped"`
	Drift         []string `json:"drift"`
}

// BlastRadius is what the collectors measured about the change's reach.
// Each part carries the reason it is unavailable when its collector did
// not run.
type BlastRadius struct {
	Diff      DiffSummary      `json:"diff"`
	Protected ProtectedSummary `json:"protectedPaths"`
	Deps      DepsSummary      `json:"dependencies"`
	// Neither is computed by any collector yet.
	PublicAPI    string `json:"publicApi"`
	SchemaConfig string `json:"schemaConfig"`
}

// DiffSummary totals the changed files.
type DiffSummary struct {
	Unavailable string `json:"unavailable,omitempty"`
	Files       int    `json:"files"`
	Added       int    `json:"added"`
	Deleted     int    `json:"deleted"`
	// TestFiles is null when the project configures no test patterns.
	TestFiles *int `json:"testFiles"`
}

// ProtectedSummary lists the protected paths the change touches.
type ProtectedSummary struct {
	Unavailable string         `json:"unavailable,omitempty"`
	Hits        []ProtectedHit `json:"hits"`
}

// ProtectedHit is one changed file and the pattern that protects it.
type ProtectedHit struct {
	Path    string `json:"path"`
	Pattern string `json:"pattern"`
}

// DepsSummary counts dependency changes and names the modules added.
type DepsSummary struct {
	Unavailable string   `json:"unavailable,omitempty"`
	Added       []string `json:"added"`
	Removed     int      `json:"removed"`
	Changed     int      `json:"changed"`
	Replaced    int      `json:"replaced"`
	Directives  int      `json:"directives"`
	Toolchain   int      `json:"toolchain"`
	Unparsed    []string `json:"unparsedManifests"`
}

// Finding is one important finding, as its reviewer wrote it.
type Finding struct {
	Reviewer string            `json:"reviewer"`
	ID       string            `json:"id"`
	Category string            `json:"category"`
	Claim    string            `json:"claim"`
	Location findings.Location `json:"location"`
	// Verified is true exactly when Verification is "confirmed".
	Verified bool `json:"verified"`
	// Verification is unverified, confirmed or refuted. It is always
	// unverified in a packet that is not full.
	Verification string `json:"verification"`
	// VerifierReason is the verifier's reason, when it gave a verdict.
	VerifierReason string `json:"verifierReason,omitempty"`
}

// Verification marks.
const (
	Unverified = "unverified"
	Confirmed  = "confirmed"
	Refuted    = "refuted"
)

// Evidence is what was run, as opposed to what was read.
type Evidence struct {
	Checks      []Check     `json:"checks"`
	TestsEdited TestsEdited `json:"testsEditedSincePreviousRound"`
	TestCount   string      `json:"testCountChange"`
	Verifier    string      `json:"verifier"`
}

// Check is one of build, test and lint.
type Check struct {
	Name   string `json:"name"`
	State  string `json:"state"` // passed | failed | not-run
	Detail string `json:"detail,omitempty"`
}

// Check states.
const (
	Passed      = "passed"
	CheckFailed = "failed"
	CheckNotRun = "not-run"
)

// TestsEdited reports the test files changed since the previous round.
type TestsEdited struct {
	// State is "first-round", "computed" or "not-computed".
	State string   `json:"state"`
	Files []string `json:"files"`
}

// Guide is one entry of the reading guide.
type Guide struct {
	Location findings.Location `json:"location"`
	Reason   string            `json:"reason"`
}

// MaxGuide is the most entries a reading guide lists.
const MaxGuide = 3

// Errors that mean a run cannot have a packet.
var (
	ErrNotValidated = errors.New("the run has not been validated; run \"sdlc findings validate --run <dir>\" first")
	ErrTreeChanged  = errors.New("the working tree changed during the review, so the findings describe code that is no longer there; prepare a new run")
	ErrNotVerified  = errors.New("the run is full and its important findings have not been verified; run \"sdlc verify prepare --run <dir>\", the verifier, and \"sdlc verify validate --run <dir>\" first")
	ErrNoTree       = errors.New("the run records no reviewed tree (it was prepared by an older version); prepare a new run")
)

// factsFile is facts.json with each collector's facts left undecoded.
type factsFile struct {
	Collectors map[string]struct {
		Status envelope.Status `json:"status"`
		Reason string          `json:"reason"`
		Facts  json.RawMessage `json:"facts"`
	} `json:"collectors"`
}

// facts decodes one collector's facts. unavailable is why there are none
// when the collector did not run.
func factsOf[T any](f factsFile, name string) (facts T, unavailable string) {
	c, ok := f.Collectors[name]
	switch {
	case !ok:
		return facts, "the " + name + " collector is missing from the facts"
	case c.Status != envelope.OK:
		return facts, fmt.Sprintf("the %s collector %s", name, statusWord(c.Status, c.Reason))
	}
	if err := json.Unmarshal(c.Facts, &facts); err != nil {
		return facts, fmt.Sprintf("the %s collector's facts cannot be read: %v", name, err)
	}
	return facts, ""
}

func statusWord(s envelope.Status, reason string) string {
	word := "failed"
	if s == envelope.Skipped {
		word = "was skipped"
	}
	if reason != "" {
		word += ": " + reason
	}
	return word
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// Build reads a run directory and computes its packet. It reads nothing
// outside the run directory and writes nothing.
func Build(runDir string) (*Packet, error) {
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
	if m.ReviewedTree == "" {
		return nil, ErrNoTree
	}
	var facts factsFile
	if err := readJSON(filepath.Join(runDir, review.FactsFile), &facts); err != nil {
		return nil, fmt.Errorf("%s: %w", review.FactsFile, err)
	}

	p := &Packet{
		SchemaVersion: SchemaVersion, RunID: m.RunID, Round: m.RoundOf(), MaxRounds: review.MaxRounds,
		PreviousRun: m.PreviousRun, ReviewedTree: m.ReviewedTree, HeadCommit: m.Range.HeadCommit, Branch: m.Branch,
		Base:    Base{Ref: m.Range.BaseRef, Commit: m.Range.Base, MergeBase: m.Range.MergeBase},
		Reasons: []Reason{}, TierConditions: []TierCondition{},
		Findings: []Finding{}, ReadingGuide: []Guide{},
		CouldNotVerify: []string{"No finding was verified; the verifier runs in CI."},
		Full:           m.Full,
	}
	if p.Full {
		p.CouldNotVerify = []string{"Decisions declared after the plan was approved are not detected: a decision written into the change's documents on this branch is reported as declared."}
	}
	if ch := m.OpenSpec.Change; ch != nil {
		dir := ch.Dir
		if rel, err := filepath.Rel(m.Repo, ch.Dir); err == nil {
			dir = filepath.ToSlash(rel)
		}
		p.Change = &Change{ID: ch.ID, Dir: dir}
	}

	// Documents: only a valid one contributes anything.
	docs := map[string]*findings.Document{}
	failed := 0
	for _, dr := range rep.Documents {
		p.Reviewers = append(p.Reviewers, ReviewerRun{Name: dr.Reviewer, Result: dr.Result})
		if dr.Result != "valid" {
			failed++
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
		docs[dr.Reviewer] = doc
	}
	ran := map[string]string{}
	for _, r := range p.Reviewers {
		ran[r.Name] = r.Result
	}
	var notRun []string
	for _, name := range findings.Reviewers {
		if _, ok := ran[name]; !ok {
			notRun = append(notRun, name)
		}
	}
	if len(notRun) > 0 {
		p.CouldNotVerify = append(p.CouldNotVerify, "Not reviewed: "+join(notRun, ", ")+".")
	}
	for _, r := range p.Reviewers {
		if r.Result != "valid" {
			p.CouldNotVerify = append(p.CouldNotVerify, fmt.Sprintf("%s failed (its document is %s); none of its findings are shown.", r.Name, r.Result))
		}
	}

	// Findings, in reviewer order then document order.
	for _, r := range p.Reviewers {
		doc := docs[r.Name]
		if doc == nil {
			continue
		}
		p.NitsOmitted += doc.NitsOmitted
		for _, f := range doc.Findings {
			if f.Severity != "important" {
				p.Nits++
				continue
			}
			p.Findings = append(p.Findings, Finding{Reviewer: r.Name, ID: f.ID, Category: f.Category, Claim: f.Claim, Location: f.Location, Verification: Unverified})
		}
	}
	verifierFailed := false
	if p.Full {
		if verifierFailed, err = applyVerdicts(p, runDir); err != nil {
			return nil, err
		}
	}
	standing := 0
	for _, f := range p.Findings {
		if f.Verification != Refuted {
			standing++
		}
	}

	p.Decisions = decisions(ran, docs[findings.DecisionDetector])
	p.Conformance = conformance(ran, docs[findings.ConformanceName])
	undeclared := 0
	for _, d := range p.Decisions.Items {
		if d.Declared == "undeclared" {
			undeclared++
		}
	}

	p.BlastRadius = blastRadius(facts)
	failingChecks := 0
	p.Evidence, failingChecks = evidence(m, facts)
	if p.Full {
		p.Evidence.Verifier = verifierText(p, verifierFailed)
	}

	failedCollectors := 0
	for _, name := range collect.Names {
		c, ok := facts.Collectors[name]
		switch {
		case !ok:
			failedCollectors++
			p.CouldNotVerify = append(p.CouldNotVerify, fmt.Sprintf("Collector %s is missing from the facts.", name))
		case c.Status == envelope.Error:
			failedCollectors++
			p.CouldNotVerify = append(p.CouldNotVerify, fmt.Sprintf("Collector %s %s", name, sentence(statusWord(c.Status, c.Reason))))
		case c.Status != envelope.OK:
			p.CouldNotVerify = append(p.CouldNotVerify, fmt.Sprintf("Collector %s %s", name, sentence(statusWord(c.Status, c.Reason))))
		}
	}
	for _, r := range p.Reviewers {
		if doc := docs[r.Name]; doc != nil {
			for _, c := range doc.CouldNotVerify {
				p.CouldNotVerify = append(p.CouldNotVerify, r.Name+": "+c)
			}
		}
	}

	for _, r := range []Reason{
		{ImportantFinding, standing}, {UndeclaredDecision, undeclared}, {FailedReviewer, failed},
		{FailingCheck, failingChecks}, {FailedCollector, failedCollectors},
	} {
		if r.Count > 0 {
			p.Reasons = append(p.Reasons, r)
		}
	}
	p.Outcome = Clean
	if len(p.Reasons) > 0 {
		p.Outcome = NeedsAttention
	}
	p.ReadingGuide, p.ReadingGuideOmitted = guide(p)
	if p.Full {
		incomplete := failed + len(notRun) + failedCollectors
		if verifierFailed {
			incomplete++
		}
		if m.ChecksSkipped {
			incomplete++
		}
		tier, matched := proposeTier(p, incomplete)
		p.ProposedTier, p.TierConditions = &tier, matched
	}
	return p, nil
}

// applyVerdicts marks each finding of a full packet with the verifier's
// verdict and moves refuted findings after the others. It reports whether
// the verifier failed, in which case every finding stays unverified.
func applyVerdicts(p *Packet, runDir string) (failed bool, err error) {
	rep, err := verify.Load(runDir)
	if err != nil {
		return false, err
	}
	if rep == nil {
		// With no important finding there was nothing to verify.
		if len(p.Findings) == 0 {
			return false, nil
		}
		return false, ErrNotVerified
	}
	if !rep.Unchanged {
		return false, ErrTreeChanged
	}
	if rep.Result != verify.Valid {
		p.CouldNotVerify = append(p.CouldNotVerify, fmt.Sprintf("The verifier failed (its verdict document is %s); no finding was verified.", rep.Result))
		return true, nil
	}
	by := map[[2]string]verify.Verdict{}
	for _, v := range rep.Verdicts {
		by[[2]string{v.Reviewer, v.ID}] = v
	}
	var standing, refuted []Finding
	for _, f := range p.Findings {
		v, ok := by[[2]string{f.Reviewer, f.ID}]
		if !ok {
			// The report is for other findings than the run now holds.
			return false, ErrNotVerified
		}
		f.VerifierReason = v.Reason
		if v.Verdict == verify.Refuted {
			f.Verification = Refuted
			refuted = append(refuted, f)
			continue
		}
		f.Verification, f.Verified = Confirmed, true
		standing = append(standing, f)
	}
	p.Findings = append(append([]Finding{}, standing...), refuted...)
	return false, nil
}

func verifierText(p *Packet, failed bool) string {
	if failed {
		return "failed"
	}
	if len(p.Findings) == 0 {
		return "not needed"
	}
	confirmed, refuted := 0, 0
	for _, f := range p.Findings {
		switch f.Verification {
		case Confirmed:
			confirmed++
		case Refuted:
			refuted++
		}
	}
	return fmt.Sprintf("%d confirmed, %d refuted", confirmed, refuted)
}

func sentence(s string) string {
	if s == "" || s[len(s)-1] == '.' {
		return s
	}
	return s + "."
}

func join(items []string, sep string) string {
	var b bytes.Buffer
	for i, s := range items {
		if i > 0 {
			b.WriteString(sep)
		}
		b.WriteString(s)
	}
	return b.String()
}

// section works out the state of a section owned by one reviewer.
func section(ran map[string]string, reviewer string, doc *findings.Document) (state, reason string) {
	result, asked := ran[reviewer]
	switch {
	case !asked:
		return NotRun, "the " + reviewer + " reviewer did not run"
	case doc == nil:
		return Failed, fmt.Sprintf("the %s reviewer failed (its document is %s)", reviewer, result)
	case doc.Status == findings.NotApplicable:
		return NotApplicable, doc.Reason
	}
	return Reported, ""
}

func decisions(ran map[string]string, doc *findings.Document) Decisions {
	d := Decisions{Items: []Decision{}}
	d.State, d.Reason = section(ran, findings.DecisionDetector, doc)
	if d.State != Reported {
		return d
	}
	for _, x := range doc.Decisions {
		alts := x.Alternatives
		if alts == nil {
			alts = []string{}
		}
		d.Items = append(d.Items, Decision{ID: x.ID, What: x.What, Location: x.Location, Declared: x.Declared, Reversible: x.Reversible, Alternatives: alts})
	}
	// Undeclared first; otherwise the reviewer's order.
	sort.SliceStable(d.Items, func(i, j int) bool {
		return d.Items[i].Declared == "undeclared" && d.Items[j].Declared != "undeclared"
	})
	return d
}

func conformance(ran map[string]string, doc *findings.Document) Conformance {
	c := Conformance{Drift: []string{}}
	c.State, c.Reason = section(ran, findings.ConformanceName, doc)
	if c.State != Reported || doc.Conformance == nil {
		return c
	}
	for _, t := range doc.Conformance.Tasks {
		if t.Status == "deferred" {
			c.TasksDeferred++
		} else {
			c.TasksDone++
		}
	}
	for _, s := range doc.Conformance.Scenarios {
		switch s.Status {
		case "mapped":
			c.Mapped++
		case "weak":
			c.Weak++
		default:
			c.Unmapped++
		}
	}
	c.Drift = append(c.Drift, doc.Conformance.Drift...)
	return c
}

func blastRadius(f factsFile) BlastRadius {
	b := BlastRadius{PublicAPI: NotComputed, SchemaConfig: NotComputed}
	b.Protected.Hits, b.Deps.Added, b.Deps.Unparsed = []ProtectedHit{}, []string{}, []string{}

	diff, why := factsOf[collect.DiffFacts](f, "diff")
	if b.Diff.Unavailable = why; why == "" {
		b.Diff.Files, b.Diff.Added, b.Diff.Deleted = diff.Totals.Files, diff.Totals.Added, diff.Totals.Deleted
		if diff.TestPatternsConfigured {
			n := diff.Totals.TestFiles
			b.Diff.TestFiles = &n
		}
	}
	prot, why := factsOf[collect.ProtectedFacts](f, "protected-paths")
	if b.Protected.Unavailable = why; why == "" {
		for _, h := range prot.Hits {
			b.Protected.Hits = append(b.Protected.Hits, ProtectedHit{Path: h.Path, Pattern: h.Pattern})
		}
	}
	deps, why := factsOf[collect.DepsFacts](f, "deps")
	if b.Deps.Unavailable = why; why == "" {
		for _, a := range deps.Added {
			b.Deps.Added = append(b.Deps.Added, a.Module)
		}
		b.Deps.Removed, b.Deps.Changed = len(deps.Removed), len(deps.Changed)
		b.Deps.Replaced, b.Deps.Directives, b.Deps.Toolchain = len(deps.Replaced), len(deps.Directives), len(deps.Toolchain)
		for _, u := range deps.Unparsed {
			b.Deps.Unparsed = append(b.Deps.Unparsed, u.Path)
		}
	}
	return b
}

var checkNames = []string{"build", "test", "lint"}

func evidence(m *review.Manifest, f factsFile) (Evidence, int) {
	e := Evidence{TestCount: NotComputed, Verifier: "not run locally"}
	failing := 0
	checks, why := factsOf[collect.ChecksFacts](f, "checks")
	if m.ChecksSkipped {
		why = "skipped with --skip-checks"
	}
	byName := map[string]collect.CheckResult{}
	for _, c := range checks.Checks {
		byName[c.Name] = c
	}
	for _, name := range checkNames {
		c, ok := byName[name]
		ch := Check{Name: name}
		switch {
		case why != "":
			ch.State, ch.Detail = CheckNotRun, why
		case !ok || !c.Configured:
			ch.State, ch.Detail = CheckNotRun, "not configured"
		case c.Passed:
			ch.State = Passed
		default:
			ch.State = CheckFailed
			failing++
			switch {
			case c.TimedOut:
				ch.Detail = "timed out"
			case c.StartError != "":
				ch.Detail = "could not start"
			case c.ExitCode != nil:
				ch.Detail = fmt.Sprintf("exit %d", *c.ExitCode)
			}
		}
		e.Checks = append(e.Checks, ch)
	}
	e.TestsEdited.Files = []string{}
	switch {
	case m.PreviousRun == nil:
		e.TestsEdited.State = "first-round"
	case m.TestsEditedSincePrevious == nil:
		e.TestsEdited.State = "not-computed"
	default:
		e.TestsEdited.State = "computed"
		e.TestsEdited.Files = append(e.TestsEdited.Files, m.TestsEditedSincePrevious...)
	}
	return e, failing
}

// guide derives the reading guide by a fixed rule: undeclared decisions
// that are costly or impossible to reverse, then the other undeclared
// decisions, then important findings that are not refuted, three at most. It ranks nothing by
// judgment; omitted is how many candidates did not fit.
func guide(p *Packet) (entries []Guide, omitted int) {
	all := []Guide{}
	for _, d := range p.Decisions.Items {
		if d.Declared != "undeclared" {
			continue
		}
		switch d.Reversible {
		case "costly":
			all = append(all, Guide{d.Location, "undeclared decision, costly to reverse"})
		case "no":
			all = append(all, Guide{d.Location, "undeclared decision, cannot be reversed"})
		}
	}
	for _, d := range p.Decisions.Items {
		if d.Declared == "undeclared" && d.Reversible != "costly" && d.Reversible != "no" {
			all = append(all, Guide{d.Location, "undeclared decision"})
		}
	}
	for _, f := range p.Findings {
		if f.Verification == Refuted {
			continue
		}
		all = append(all, Guide{f.Location, "important finding (" + f.Reviewer + ")"})
	}
	if len(all) > MaxGuide {
		return all[:MaxGuide], len(all) - MaxGuide
	}
	return all, 0
}

// JSON encodes the packet as packet.json holds it.
func (p *Packet) JSON() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(p); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Write builds the packet for a run, writes packet.json and packet.md into
// the run directory and copies both to the project's review directory. It
// returns the packet and the Markdown it wrote.
func Write(runDir string) (*Packet, string, error) {
	p, err := Build(runDir)
	if err != nil {
		return nil, "", err
	}
	m, err := review.LoadManifest(runDir)
	if err != nil {
		return nil, "", err
	}
	data, err := p.JSON()
	if err != nil {
		return nil, "", err
	}
	md := p.Markdown()
	for _, dir := range []string{runDir, filepath.Join(m.Repo, review.Dir)} {
		if err := os.WriteFile(filepath.Join(dir, JSONFile), data, 0o644); err != nil {
			return nil, "", err
		}
		if err := os.WriteFile(filepath.Join(dir, MarkdownFile), []byte(md), 0o644); err != nil {
			return nil, "", err
		}
	}
	return p, md, nil
}

// Match is a packet found for a commit.
type Match struct {
	RunID   string
	Path    string // packet.md, relative to the repository
	Round   int
	Outcome string
}

// Skipped is a packet.json that could not be read or parsed.
type Skipped struct {
	Path string // relative to the repository
	Err  error
}

// ForCommit looks for a packet rendered for the tree of a commit. It
// returns the newest one, or nil when there is none, with the commit's
// tree. Every packet.json is read, and the ones that could not be are
// returned in path order: one damaged file neither hides a packet nor
// goes unreported.
func ForCommit(repo, commit string) (match *Match, tree string, skipped []Skipped, err error) {
	tree, err = gitx.TreeOf(repo, commit)
	if err != nil {
		return nil, "", nil, err
	}
	paths, err := filepath.Glob(filepath.Join(repo, review.Dir, "runs", "*", JSONFile))
	if err != nil {
		return nil, tree, nil, err
	}
	sort.Strings(paths)
	for _, path := range paths {
		run := filepath.Join(review.Dir, "runs", filepath.Base(filepath.Dir(path)))
		var p Packet
		if err := readJSON(path, &p); err != nil {
			skipped = append(skipped, Skipped{Path: filepath.ToSlash(filepath.Join(run, JSONFile)), Err: err})
			continue
		}
		if p.ReviewedTree == tree {
			// Run IDs sort by time, so the last match is the newest.
			match = &Match{RunID: p.RunID, Path: filepath.ToSlash(filepath.Join(run, MarkdownFile)), Round: p.Round, Outcome: p.Outcome}
		}
	}
	return match, tree, skipped, nil
}
