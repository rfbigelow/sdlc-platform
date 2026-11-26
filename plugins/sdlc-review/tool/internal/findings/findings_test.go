package findings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"sdlc/internal/gittest"
)

const runID = "20261125T221500Z-1f12716"

const designText = `# Design

## Decisions

Records are stored as JSON Lines, one object per line.
`

const specText = `# Spec Delta

## ADDED Requirements

### Requirement: Records are appended
The store SHALL append one record per call.

#### Scenario: Append one record
- **WHEN** a record is appended
- **THEN** the file grows by one line

#### Scenario: Reject empty record
- **WHEN** an empty record is appended
- **THEN** an error is returned
`

const storeGo = `package store

import "os"

// Append writes one record.
func Append(path string, rec []byte) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	f.Write(rec)
	return nil
}
`

const storeTest = `package store

import "testing"

func TestAppendOneRecord(t *testing.T) {}
`

// fixture builds a repository with a change, and the context to check
// documents against it.
func fixture(t *testing.T) Context {
	t.Helper()
	r := gittest.New(t)
	r.Write("store/store.go", storeGo)
	r.Write("store/store_test.go", storeTest)
	r.Write("store/config.go", "package store\n\n// apiToken authenticates uploads.\nconst apiToken = \"tok_FAKE_0000000000000000\"\n")
	r.Write("openspec/changes/add-store/design.md", designText)
	r.Write("openspec/changes/add-store/specs/record-store/spec.md", specText)
	r.Write("openspec/specs/other/spec.md", "# other Specification\n\nLiving text here.\n")
	r.Write("README.md", "outside openspec\n")
	return Context{
		Repo: r.Dir, RunID: runID,
		OpenSpecRoot: filepath.Join(r.Dir, "openspec"),
		ChangeDir:    filepath.Join(r.Dir, "openspec", "changes", "add-store"),
		Collectors: map[string]json.RawMessage{
			"checks": json.RawMessage(`{"status":"ok","facts":{"checks":[{"name":"test","exitCode":1}],"allPassed":false}}`),
			"deps":   json.RawMessage(`{"status":"ok","facts":{"manifests":["go.mod"],"added":[{"manifest":"go.mod","module":"example.com/a/b"}]}}`),
			"diff":   json.RawMessage(`{"status":"skipped","reason":"x","facts":null}`),
		},
	}
}

func codeEv() Evidence {
	return Evidence{Type: "code", Path: "store/store.go", StartLine: 11, EndLine: 11, Quote: "f.Write(rec)"}
}

func finding(id string) Finding {
	return Finding{
		ID: id, Severity: "important", Confidence: "high", Category: "error-handling",
		Claim:    "The write error is dropped.",
		Location: Location{Path: "store/store.go", StartLine: 11, EndLine: 11},
		Evidence: []Evidence{codeEv()},
	}
}

func doc(reviewer string, fs ...Finding) *Document {
	if fs == nil {
		fs = []Finding{}
	}
	return &Document{
		SchemaVersion: 1, Reviewer: reviewer, RunID: runID, Status: Complete,
		Summary: "Reviewed.", Findings: fs, CouldNotVerify: []string{},
	}
}

// wantIssue fails unless exactly the expected issues came back: none when
// want is empty, otherwise at least one whose text contains each fragment.
func wantIssue(t *testing.T, issues []Issue, want ...string) {
	t.Helper()
	if len(want) == 0 {
		if len(issues) > 0 {
			t.Fatalf("expected a valid document, got %+v", issues)
		}
		return
	}
	for _, w := range want {
		found := false
		for _, is := range issues {
			if strings.Contains(is.Where+" "+is.ID+" "+is.Message, w) {
				found = true
			}
		}
		if !found {
			t.Errorf("no issue mentions %q in %+v", w, issues)
		}
	}
}

func TestDecodeStrict(t *testing.T) {
	valid := `{"schemaVersion":1,"reviewer":"correctness","runId":"r","status":"complete","summary":"s","findings":[],"couldNotVerify":[]}`
	if _, err := Decode([]byte(valid)); err != nil {
		t.Fatalf("valid document rejected: %v", err)
	}
	for name, in := range map[string]string{
		"unknown field":  strings.Replace(valid, `"summary"`, `"extra":1,"summary"`, 1),
		"missing field":  strings.Replace(valid, `,"couldNotVerify":[]`, ``, 1),
		"trailing":       valid + ` {}`,
		"null findings":  strings.Replace(valid, `"findings":[]`, `"findings":null`, 1),
		"null list":      strings.Replace(valid, `"couldNotVerify":[]`, `"couldNotVerify":null`, 1),
		"not json":       `findings: none`,
		"nested unknown": strings.Replace(valid, `"findings":[]`, `"findings":[{"id":"a","line":3}]`, 1),
	} {
		if _, err := Decode([]byte(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCompleteWithNothingToReport(t *testing.T) {
	ctx := fixture(t)
	wantIssue(t, Validate(doc("correctness"), "correctness", ctx))
}

func TestNotApplicable(t *testing.T) {
	ctx := fixture(t)
	d := doc("conformance")
	d.Status, d.Reason = NotApplicable, "No OpenSpec change."
	wantIssue(t, Validate(d, "conformance", ctx))
	d.Reason = ""
	wantIssue(t, Validate(d, "conformance", ctx), "must say why")
}

func TestDocumentFields(t *testing.T) {
	ctx := fixture(t)
	d := doc("correctness")
	d.SchemaVersion, d.RunID, d.Status, d.Summary = 2, "other", "done", " "
	wantIssue(t, Validate(d, "security", ctx), "schemaVersion", "document for \"security\"", "runId", "status", "summary")
}

func TestFindingShape(t *testing.T) {
	ctx := fixture(t)
	wantIssue(t, Validate(doc("correctness", finding("c-1")), "correctness", ctx))

	noEvidence := finding("c-1")
	noEvidence.Evidence = nil
	wantIssue(t, Validate(doc("correctness", noEvidence), "correctness", ctx), "c-1", "at least one evidence item")

	sev := finding("c-2")
	sev.Severity = "critical"
	wantIssue(t, Validate(doc("correctness", sev), "correctness", ctx), "c-2", `"critical"`)

	bad := finding("c-3")
	bad.Confidence, bad.Category, bad.Claim, bad.Location = "certain", "", "", Location{}
	wantIssue(t, Validate(doc("correctness", bad), "correctness", ctx), "confidence", "category", "claim", "location.path")

	wantIssue(t, Validate(doc("correctness", finding("dup"), finding("dup")), "correctness", ctx), "more than one finding")
}

func TestCodeEvidence(t *testing.T) {
	ctx := fixture(t)
	check := func(e Evidence, want ...string) {
		t.Helper()
		f := finding("c-1")
		f.Evidence = []Evidence{e}
		wantIssue(t, Validate(doc("correctness", f), "correctness", ctx), want...)
	}
	check(codeEv())
	// Whitespace differences are ignored, and a quote may span lines.
	check(Evidence{Type: "code", Path: "store/store.go", StartLine: 7, EndLine: 10, Quote: "f, err := os.OpenFile(path,   os.O_APPEND|os.O_WRONLY, 0o644)\n if err != nil {"})
	// An absolute path inside the repository is accepted.
	check(Evidence{Type: "code", Path: filepath.Join(ctx.Repo, "store/store.go"), StartLine: 11, EndLine: 11, Quote: "f.Write(rec)"})

	wrong := codeEv()
	wrong.Quote = "f.Sync()"
	check(wrong, "c-1", "store/store.go lines 11-11")
	// The right text on the wrong lines is still wrong.
	moved := codeEv()
	moved.StartLine, moved.EndLine = 5, 6
	check(moved, "does not appear")
	out := codeEv()
	out.EndLine = 400
	check(out, "not a valid range")
	zero := codeEv()
	zero.StartLine = 0
	check(zero, "not a valid range")
	missing := codeEv()
	missing.Path = "store/gone.go"
	check(missing, "store/gone.go does not exist")
	escape := codeEv()
	escape.Path = "../outside.go"
	check(escape, "outside the repository")
	long := codeEv()
	long.Quote = strings.Repeat("x", MaxQuote+1)
	check(long, "the cap is 400")
	check(Evidence{Type: "hunch"}, `"hunch"`)
}

func TestSpecEvidence(t *testing.T) {
	ctx := fixture(t)
	check := func(e Evidence, want ...string) {
		t.Helper()
		f := finding("c-1")
		f.Evidence = []Evidence{e}
		wantIssue(t, Validate(doc("correctness", f), "correctness", ctx), want...)
	}
	check(Evidence{Type: "spec", Path: "openspec/changes/add-store/design.md", Quote: "stored as JSON Lines"})
	check(Evidence{Type: "spec", Path: "openspec/specs/other/spec.md", Quote: "Living text"})
	check(Evidence{Type: "spec", Path: "README.md", Quote: "outside openspec"}, "README.md is outside the OpenSpec root")
	check(Evidence{Type: "spec", Path: "openspec/changes/add-store/design.md", Quote: "stored as CSV"}, "does not appear")
	check(Evidence{Type: "spec", Path: "openspec/changes/add-store/nope.md", Quote: "x"}, "does not exist")

	ctx.OpenSpecRoot = ""
	check(Evidence{Type: "spec", Path: "openspec/changes/add-store/design.md", Quote: "stored as JSON Lines"}, "no OpenSpec root")
}

func TestFactEvidence(t *testing.T) {
	ctx := fixture(t)
	check := func(e Evidence, want ...string) {
		t.Helper()
		f := finding("c-1")
		f.Evidence = []Evidence{e}
		wantIssue(t, Validate(doc("correctness", f), "correctness", ctx), want...)
	}
	check(Evidence{Type: "fact", Collector: "checks", Pointer: "/checks/0"})
	check(Evidence{Type: "fact", Collector: "checks", Pointer: "/checks/0/exitCode"})
	check(Evidence{Type: "fact", Collector: "checks", Pointer: "/checks/1"}, "does not resolve")
	check(Evidence{Type: "fact", Collector: "checks", Pointer: "/checks/00"}, "does not resolve")
	check(Evidence{Type: "fact", Collector: "checks", Pointer: "checks"}, "not a JSON pointer")
	check(Evidence{Type: "fact", Collector: "diff", Pointer: "/files"}, `collector "diff" has status "skipped"`)
	check(Evidence{Type: "fact", Collector: "lint", Pointer: "/x"}, "not a collector")
}

func TestPointerEscapes(t *testing.T) {
	var v any
	json.Unmarshal([]byte(`{"a/b":{"m~n":[1]}}`), &v)
	if !resolvePointer(v, "/a~1b/m~0n/0") {
		t.Error("escaped pointer did not resolve")
	}
}

func TestNitCap(t *testing.T) {
	ctx := fixture(t)
	nits := func(n int) *Document {
		d := doc("correctness")
		for i := 0; i < n; i++ {
			f := finding("n-" + string(rune('a'+i)))
			f.Severity = "nit"
			d.Findings = append(d.Findings, f)
		}
		return d
	}
	five := nits(5)
	five.NitsOmitted = 3
	wantIssue(t, Validate(five, "correctness", ctx))
	wantIssue(t, Validate(nits(6), "correctness", ctx), "the cap is 5")
}

func decision(declared string, ev ...Evidence) Decision {
	return Decision{
		ID: "d-1", What: "Records are stored as JSON Lines.",
		Location: Location{Path: "store/store.go", StartLine: 6, EndLine: 13},
		Declared: declared, Reversible: "costly", Alternatives: []string{"CSV"}, Evidence: ev,
	}
}

func TestDecisions(t *testing.T) {
	ctx := fixture(t)
	check := func(dec Decision, want ...string) {
		t.Helper()
		d := doc(DecisionDetector)
		d.Decisions = []Decision{dec}
		wantIssue(t, Validate(d, DecisionDetector, ctx), want...)
	}
	declares := Evidence{Type: "spec", Path: "openspec/changes/add-store/design.md", Quote: "stored as JSON Lines"}
	check(decision("undeclared", codeEv()))
	check(decision("declared", codeEv(), declares))
	check(decision("declared", codeEv()), "d-1", "must cite the text that declares it")
	// A quote that is not in the artifact does not count as a citation.
	bad := declares
	bad.Quote = "stored as Parquet"
	check(decision("declared", bad), "does not appear", "must cite the text that declares it")
	// Living specs are not the change's own artifacts.
	check(decision("declared", Evidence{Type: "spec", Path: "openspec/specs/other/spec.md", Quote: "Living text"}), "must cite the text that declares it")
	check(decision("late-declared", codeEv()), `"late-declared"`)

	rev := decision("undeclared", codeEv())
	rev.Reversible = "maybe"
	check(rev, "reversible")
	alt := decision("undeclared", codeEv())
	alt.Alternatives = []string{}
	check(alt, "at least one alternative")
	check(decision("undeclared"), "at least one evidence item")

	// With no change, nothing can be declared.
	ctx.ChangeDir = ""
	check(decision("declared", codeEv(), declares), "no OpenSpec change")
	check(decision("undeclared", codeEv()))
}

func TestDecisionsSectionBelongsToTheDetector(t *testing.T) {
	ctx := fixture(t)
	wantIssue(t, Validate(doc(DecisionDetector), DecisionDetector, ctx), "decisions", "is missing")
	empty := doc(DecisionDetector)
	empty.Decisions = []Decision{}
	wantIssue(t, Validate(empty, DecisionDetector, ctx))

	d := doc("security")
	d.Decisions = []Decision{decision("undeclared", codeEv())}
	wantIssue(t, Validate(d, "security", ctx), "only the decision detector")
	c := doc("security")
	c.Conformance = &Conformance{}
	wantIssue(t, Validate(c, "security", ctx), "only the conformance reviewer")
}

func scenario(name, status string, tests ...TestRef) ScenarioResult {
	return ScenarioResult{Spec: "record-store", Requirement: "Records are appended", Scenario: name, Status: status, Tests: tests}
}

func TestConformance(t *testing.T) {
	ctx := fixture(t)
	check := func(c *Conformance, want ...string) {
		t.Helper()
		d := doc(ConformanceName)
		d.Conformance = c
		wantIssue(t, Validate(d, ConformanceName, ctx), want...)
	}
	test := TestRef{Path: "store/store_test.go", Name: "TestAppendOneRecord"}
	check(&Conformance{
		Tasks: []TaskResult{{Task: "1.1 Add the store", Status: "done"}, {Task: "1.2 Reject empty", Status: "deferred"}},
		Scenarios: []ScenarioResult{
			scenario("Append one record", "mapped", test),
			scenario("Reject empty record", "unmapped"),
		},
		Drift: []string{},
	})
	check(&Conformance{Scenarios: []ScenarioResult{scenario("Append one record", "weak", test)}})
	check(&Conformance{Scenarios: []ScenarioResult{scenario("Rotate the file", "unmapped")}}, `no scenario "Rotate the file"`)
	check(&Conformance{Scenarios: []ScenarioResult{scenario("Append one record", "mapped", TestRef{Path: "store/store_test.go", Name: "TestRejectEmpty"})}}, `"TestRejectEmpty" does not appear`)
	check(&Conformance{Scenarios: []ScenarioResult{scenario("Append one record", "mapped", TestRef{Path: "store/none_test.go", Name: "TestX"})}}, "does not exist")
	check(&Conformance{Scenarios: []ScenarioResult{scenario("Append one record", "mapped")}}, "must name at least one test")
	check(&Conformance{Scenarios: []ScenarioResult{scenario("Append one record", "unmapped", test)}}, "must not name tests")
	check(&Conformance{Scenarios: []ScenarioResult{scenario("Append one record", "covered", test)}}, `"covered"`)
	check(&Conformance{Tasks: []TaskResult{{Task: "1.1", Status: "skipped"}}}, `"skipped"`)
	check(nil, "conformance", "is missing")

	// Without a change the reviewer must say it does not apply.
	ctx.ChangeDir = ""
	check(&Conformance{}, "must be not-applicable")
}

func TestScenariosReadsDeltaSpecs(t *testing.T) {
	ctx := fixture(t)
	got, err := Scenarios(ctx.ChangeDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !got[scenarioKey("record-store", "Records are appended", "Reject empty record")] {
		t.Errorf("scenarios = %v", got)
	}
	none, err := Scenarios(filepath.Join(ctx.Repo, "openspec", "changes", "absent"))
	if err != nil || len(none) != 0 {
		t.Errorf("missing specs directory: %v, %v", none, err)
	}
}

// The examples in the reviewers' format reference must themselves pass
// validation, or the reference teaches a shape the tool rejects.
func TestReferenceExamplesAreValid(t *testing.T) {
	data, err := os.ReadFile("../../../reference/findings-format.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?s)```json\n(\\{.*?)\n```").FindAllStringSubmatch(string(data), -1)
	ctx := fixture(t)
	seen := map[string]int{}
	for _, b := range blocks {
		d, err := Decode([]byte(b[1]))
		if err != nil {
			t.Errorf("example does not decode: %v\n%s", err, b[1])
			continue
		}
		c := ctx
		if d.Status == NotApplicable {
			c.ChangeDir = ""
		}
		if issues := Validate(d, d.Reviewer, c); len(issues) > 0 {
			t.Errorf("%s example is invalid: %+v", d.Reviewer, issues)
		}
		if !Known(d.Reviewer) {
			t.Errorf("example for unknown reviewer %q", d.Reviewer)
		}
		seen[d.Reviewer]++
	}
	for _, r := range Reviewers {
		if seen[r] == 0 {
			t.Errorf("no example for %s", r)
		}
	}
	if len(blocks) != 6 {
		t.Errorf("found %d examples, want 6", len(blocks))
	}
}
