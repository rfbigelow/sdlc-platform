package findings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Issue is one reason a document is invalid. Where is a path into the
// document, such as "findings[0].evidence[1]"; ID is the finding or
// decision it belongs to, when there is one.
type Issue struct {
	Where   string `json:"where"`
	ID      string `json:"id,omitempty"`
	Message string `json:"message"`
}

// Context is what a document is checked against.
type Context struct {
	Repo         string                     // repository root
	RunID        string                     // the run the document must belong to
	OpenSpecRoot string                     // the project's openspec directory; "" when there is none
	ChangeDir    string                     // the resolved change's directory; "" when there is none
	Collectors   map[string]json.RawMessage // facts.json "collectors", by name
}

type validator struct {
	ctx    Context
	issues []Issue
}

func (v *validator) add(where, id, format string, args ...any) {
	v.issues = append(v.issues, Issue{Where: where, ID: id, Message: fmt.Sprintf(format, args...)})
}

func oneOf(s string, allowed ...string) bool {
	for _, a := range allowed {
		if s == a {
			return true
		}
	}
	return false
}

// Validate checks a decoded document written by the named reviewer and
// returns every problem found. An empty result means the document is valid.
func Validate(d *Document, reviewer string, ctx Context) []Issue {
	v := &validator{ctx: ctx}
	if d.SchemaVersion != SchemaVersion {
		v.add("schemaVersion", "", "is %d; this tool reads version %d", d.SchemaVersion, SchemaVersion)
	}
	if d.Reviewer != reviewer {
		v.add("reviewer", "", "is %q but this is the document for %q", d.Reviewer, reviewer)
	}
	if d.RunID != ctx.RunID {
		v.add("runId", "", "is %q but the run is %q", d.RunID, ctx.RunID)
	}
	if !oneOf(d.Status, Complete, NotApplicable) {
		v.add("status", "", "is %q; must be %q or %q", d.Status, Complete, NotApplicable)
	}
	if strings.TrimSpace(d.Summary) == "" {
		v.add("summary", "", "is empty")
	}
	if d.Status == NotApplicable {
		if strings.TrimSpace(d.Reason) == "" {
			v.add("reason", "", "a not-applicable document must say why")
		}
		if len(d.Findings) > 0 || len(d.Decisions) > 0 || d.Conformance != nil {
			v.add("status", "", "a not-applicable document must not carry findings, decisions or a conformance section")
		}
	}
	if d.NitsOmitted < 0 {
		v.add("nitsOmitted", "", "is negative")
	}

	seen := map[string]bool{}
	nits := 0
	for i, f := range d.Findings {
		where := fmt.Sprintf("findings[%d]", i)
		if f.ID == "" {
			v.add(where+".id", "", "is empty")
		} else if seen[f.ID] {
			v.add(where+".id", f.ID, "is used by more than one finding")
		}
		seen[f.ID] = true
		if !oneOf(f.Severity, "important", "nit") {
			v.add(where+".severity", f.ID, "is %q; must be \"important\" or \"nit\"", f.Severity)
		}
		if f.Severity == "nit" {
			nits++
		}
		if !oneOf(f.Confidence, "high", "medium", "low") {
			v.add(where+".confidence", f.ID, "is %q; must be \"high\", \"medium\" or \"low\"", f.Confidence)
		}
		if strings.TrimSpace(f.Category) == "" {
			v.add(where+".category", f.ID, "is empty")
		}
		if strings.TrimSpace(f.Claim) == "" {
			v.add(where+".claim", f.ID, "is empty")
		}
		v.location(where+".location", f.ID, f.Location)
		v.evidence(where+".evidence", f.ID, f.Evidence)
	}
	if nits > MaxNits {
		v.add("findings", "", "lists %d nits; the cap is %d. Keep the %d most useful and report the rest as a count in nitsOmitted", nits, MaxNits, MaxNits)
	}

	if reviewer == DecisionDetector {
		v.decisions(d)
	} else if len(d.Decisions) > 0 {
		v.add("decisions", "", "only the decision detector records decisions")
	}
	if reviewer == ConformanceName {
		v.conformance(d)
	} else if d.Conformance != nil {
		v.add("conformance", "", "only the conformance reviewer records a conformance section")
	}
	return v.issues
}

func (v *validator) location(where, id string, l Location) {
	if strings.TrimSpace(l.Path) == "" {
		v.add(where+".path", id, "is empty")
	}
	if l.StartLine < 0 || l.EndLine < 0 || (l.EndLine != 0 && l.EndLine < l.StartLine) || (l.StartLine == 0 && l.EndLine != 0) {
		v.add(where, id, "line range %d-%d is not valid", l.StartLine, l.EndLine)
	}
}

// CheckEvidence checks a list of evidence items against the context, with
// the same checks a findings document's evidence gets. where names the
// list in the caller's document and id the entry it belongs to.
func CheckEvidence(where, id string, items []Evidence, ctx Context) []Issue {
	v := &validator{ctx: ctx}
	v.evidence(where, id, items)
	return v.issues
}

// evidence checks a list of evidence items and returns how many of them
// are valid "spec" items inside the change directory.
func (v *validator) evidence(where, id string, items []Evidence) (changeSpec int) {
	if len(items) == 0 {
		v.add(where, id, "is empty; every claim needs at least one evidence item")
		return 0
	}
	for i, e := range items {
		w := fmt.Sprintf("%s[%d]", where, i)
		switch e.Type {
		case "code":
			v.codeEvidence(w, id, e)
		case "spec":
			if v.specEvidence(w, id, e) {
				changeSpec++
			}
		case "fact":
			v.factEvidence(w, id, e)
		default:
			v.add(w+".type", id, "is %q; must be \"code\", \"spec\" or \"fact\"", e.Type)
		}
	}
	return changeSpec
}

// squash collapses every run of whitespace to one space.
func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

func (v *validator) quote(where, id, quote string) bool {
	if strings.TrimSpace(quote) == "" {
		v.add(where+".quote", id, "is empty")
		return false
	}
	if n := utf8.RuneCountInString(quote); n > MaxQuote {
		v.add(where+".quote", id, "is %d characters; the cap is %d. Quote a few lines, not a file", n, MaxQuote)
		return false
	}
	return true
}

// inside resolves p, which may be absolute or relative to the repository,
// and reports whether it lies within dir. Symbolic links are followed so a
// link cannot lead a citation outside the tree it claims to be in.
func (v *validator) inside(p, dir string) (abs string, ok bool) {
	if !filepath.IsAbs(p) {
		p = filepath.Join(v.ctx.Repo, filepath.FromSlash(p))
	}
	p = filepath.Clean(p)
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		dir = r
	}
	rel, err := filepath.Rel(dir, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return p, false
	}
	return p, true
}

func (v *validator) codeEvidence(where, id string, e Evidence) {
	if e.Path == "" {
		v.add(where+".path", id, "is empty")
		return
	}
	abs, ok := v.inside(e.Path, v.ctx.Repo)
	if !ok {
		v.add(where+".path", id, "%s is outside the repository", e.Path)
		return
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		v.add(where+".path", id, "%s does not exist in the repository", e.Path)
		return
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if e.StartLine < 1 || e.EndLine < e.StartLine || e.EndLine > len(lines) {
		v.add(where, id, "lines %d-%d are not a valid range in %s, which has %d lines", e.StartLine, e.EndLine, e.Path, len(lines))
		return
	}
	if !v.quote(where, id, e.Quote) {
		return
	}
	text := squash(strings.Join(lines[e.StartLine-1:e.EndLine], "\n"))
	if !strings.Contains(text, squash(e.Quote)) {
		v.add(where+".quote", id, "the quote does not appear in %s lines %d-%d", e.Path, e.StartLine, e.EndLine)
	}
}

// specEvidence checks one spec item and reports whether it is valid and
// cites a file inside the resolved change.
func (v *validator) specEvidence(where, id string, e Evidence) (inChange bool) {
	if e.Path == "" {
		v.add(where+".path", id, "is empty")
		return false
	}
	if v.ctx.OpenSpecRoot == "" {
		v.add(where+".path", id, "%s: this project has no OpenSpec root, so nothing can be cited as spec evidence", e.Path)
		return false
	}
	abs, ok := v.inside(e.Path, v.ctx.OpenSpecRoot)
	if !ok {
		v.add(where+".path", id, "%s is outside the OpenSpec root", e.Path)
		return false
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		v.add(where+".path", id, "%s does not exist", e.Path)
		return false
	}
	if !v.quote(where, id, e.Quote) {
		return false
	}
	if !strings.Contains(squash(string(data)), squash(e.Quote)) {
		v.add(where+".quote", id, "the quote does not appear in %s", e.Path)
		return false
	}
	if v.ctx.ChangeDir == "" {
		return false
	}
	_, in := v.inside(abs, v.ctx.ChangeDir)
	return in
}

func (v *validator) factEvidence(where, id string, e Evidence) {
	raw, ok := v.ctx.Collectors[e.Collector]
	if !ok {
		v.add(where+".collector", id, "%q is not a collector in this run's facts", e.Collector)
		return
	}
	var env struct {
		Status string          `json:"status"`
		Facts  json.RawMessage `json:"facts"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		v.add(where+".collector", id, "the facts for %q cannot be read: %v", e.Collector, err)
		return
	}
	if env.Status != "ok" {
		v.add(where+".collector", id, "collector %q has status %q in this run, so its facts cannot be cited", e.Collector, env.Status)
		return
	}
	if !strings.HasPrefix(e.Pointer, "/") {
		v.add(where+".pointer", id, "%q is not a JSON pointer; it must start with \"/\" and is resolved inside the collector's \"facts\"", e.Pointer)
		return
	}
	var facts any
	if err := json.Unmarshal(env.Facts, &facts); err != nil {
		v.add(where+".collector", id, "the facts for %q cannot be read: %v", e.Collector, err)
		return
	}
	if !resolvePointer(facts, e.Pointer) {
		v.add(where+".pointer", id, "%s does not resolve in the facts of collector %q", e.Pointer, e.Collector)
	}
}

// resolvePointer reports whether an RFC 6901 pointer resolves in doc.
func resolvePointer(doc any, pointer string) bool {
	cur := doc
	for _, tok := range strings.Split(pointer, "/")[1:] {
		tok = strings.ReplaceAll(strings.ReplaceAll(tok, "~1", "/"), "~0", "~")
		switch node := cur.(type) {
		case map[string]any:
			next, ok := node[tok]
			if !ok {
				return false
			}
			cur = next
		case []any:
			i, err := strconv.Atoi(tok)
			if err != nil || i < 0 || i >= len(node) || strconv.Itoa(i) != tok {
				return false
			}
			cur = node[i]
		default:
			return false
		}
	}
	return true
}

func (v *validator) decisions(d *Document) {
	if d.Status != Complete {
		return
	}
	if d.Decisions == nil {
		v.add("decisions", "", "is missing; the decision detector must list the decisions it found, or an empty list")
		return
	}
	seen := map[string]bool{}
	for i, dec := range d.Decisions {
		where := fmt.Sprintf("decisions[%d]", i)
		if dec.ID == "" {
			v.add(where+".id", "", "is empty")
		} else if seen[dec.ID] {
			v.add(where+".id", dec.ID, "is used by more than one decision")
		}
		seen[dec.ID] = true
		if strings.TrimSpace(dec.What) == "" {
			v.add(where+".what", dec.ID, "is empty")
		}
		v.location(where+".location", dec.ID, dec.Location)
		if !oneOf(dec.Reversible, "yes", "costly", "no") {
			v.add(where+".reversible", dec.ID, "is %q; must be \"yes\", \"costly\" or \"no\"", dec.Reversible)
		}
		if dec.Alternatives == nil {
			v.add(where+".alternatives", dec.ID, "is missing; list the alternatives, or an empty list")
		}
		changeSpec := v.evidence(where+".evidence", dec.ID, dec.Evidence)
		switch dec.Declared {
		case "declared":
			if v.ctx.ChangeDir == "" {
				v.add(where+".declared", dec.ID, "the run has no OpenSpec change, so no decision can be declared")
			} else if changeSpec == 0 {
				v.add(where+".declared", dec.ID, "a declared decision must cite the text that declares it as valid spec evidence from the change's proposal, design, tasks or specs")
			}
		case "undeclared":
			if len(dec.Alternatives) == 0 && dec.Alternatives != nil {
				v.add(where+".alternatives", dec.ID, "an undeclared decision needs at least one alternative")
			}
		default:
			v.add(where+".declared", dec.ID, "is %q; must be \"declared\" or \"undeclared\"", dec.Declared)
		}
	}
}

func (v *validator) conformance(d *Document) {
	if d.Status != Complete {
		return
	}
	c := d.Conformance
	if c == nil {
		v.add("conformance", "", "is missing; the conformance reviewer must record tasks, scenarios and drift")
		return
	}
	if v.ctx.ChangeDir == "" {
		v.add("status", "", "the run has no OpenSpec change, so the conformance document must be not-applicable")
		return
	}
	for i, t := range c.Tasks {
		where := fmt.Sprintf("conformance.tasks[%d]", i)
		if strings.TrimSpace(t.Task) == "" {
			v.add(where+".task", "", "is empty")
		}
		if !oneOf(t.Status, "done", "deferred") {
			v.add(where+".status", t.Task, "is %q; must be \"done\" or \"deferred\"", t.Status)
		}
	}
	known, err := Scenarios(v.ctx.ChangeDir)
	if err != nil {
		v.add("conformance.scenarios", "", "the change's specs cannot be read: %v", err)
		return
	}
	for i, s := range c.Scenarios {
		where := fmt.Sprintf("conformance.scenarios[%d]", i)
		label := s.Spec + ": " + s.Scenario
		if !known[scenarioKey(s.Spec, s.Requirement, s.Scenario)] {
			v.add(where, label, "no scenario %q under requirement %q in the change's %q spec", s.Scenario, s.Requirement, s.Spec)
		}
		switch s.Status {
		case "mapped", "weak":
			if len(s.Tests) == 0 {
				v.add(where+".tests", label, "a %s scenario must name at least one test", s.Status)
			}
		case "unmapped":
			if len(s.Tests) > 0 {
				v.add(where+".tests", label, "an unmapped scenario must not name tests")
			}
		default:
			v.add(where+".status", label, "is %q; must be \"mapped\", \"weak\" or \"unmapped\"", s.Status)
		}
		for j, t := range s.Tests {
			w := fmt.Sprintf("%s.tests[%d]", where, j)
			if t.Path == "" || strings.TrimSpace(t.Name) == "" {
				v.add(w, label, "needs both a path and a test name")
				continue
			}
			abs, ok := v.inside(t.Path, v.ctx.Repo)
			if !ok {
				v.add(w+".path", label, "%s is outside the repository", t.Path)
				continue
			}
			data, err := os.ReadFile(abs)
			if err != nil {
				v.add(w+".path", label, "%s does not exist in the repository", t.Path)
				continue
			}
			if !strings.Contains(string(data), t.Name) {
				v.add(w+".name", label, "%q does not appear in %s", t.Name, t.Path)
			}
		}
	}
}

func scenarioKey(spec, requirement, scenario string) string {
	return squash(spec) + "\x00" + squash(requirement) + "\x00" + squash(scenario)
}

// Scenarios reads the delta specs of a change and returns the set of
// scenarios in them, keyed by capability, requirement and scenario name.
func Scenarios(changeDir string) (map[string]bool, error) {
	out := map[string]bool{}
	specs := filepath.Join(changeDir, "specs")
	err := filepath.WalkDir(specs, func(p string, e os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) && p == specs {
				return filepath.SkipAll
			}
			return err
		}
		if e.IsDir() || e.Name() != "spec.md" {
			return nil
		}
		rel, err := filepath.Rel(specs, filepath.Dir(p))
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		requirement := ""
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if r, ok := strings.CutPrefix(line, "### Requirement:"); ok {
				requirement = r
			} else if s, ok := strings.CutPrefix(line, "#### Scenario:"); ok {
				out[scenarioKey(filepath.ToSlash(rel), requirement, s)] = true
			}
		}
		return nil
	})
	return out, err
}
