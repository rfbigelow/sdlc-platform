package packet

import (
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sdlc/internal/collect"
	"sdlc/internal/envelope"
	"sdlc/internal/findings"
	"sdlc/internal/gitx"
	"sdlc/internal/review"
	"sdlc/internal/verify"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// fixture is a run directory described in Go. Build reads nothing outside
// the run directory, so the repository it names need not exist.
type fixture struct {
	m     review.Manifest
	facts collect.All
	docs  map[string]*findings.Document
	// result overrides a reviewer's validation result (default "valid").
	result map[string]string
	// changed marks the working tree as changed during the review.
	changed bool
	// noReport leaves the run unvalidated.
	noReport bool
	// verification is the run's verification report, when it has one.
	verification *verify.Report
}

func intp(n int) *int { return &n }

func strp(s string) *string { return &s }

func doc(reviewer string) *findings.Document {
	return &findings.Document{
		SchemaVersion: 1, Reviewer: reviewer, RunID: "20261126T120000Z-0120db4", Status: findings.Complete,
		Summary: "Nothing found.", Findings: []findings.Finding{}, CouldNotVerify: []string{},
	}
}

func finding(id, severity, claim, path string, line int) findings.Finding {
	return findings.Finding{
		ID: id, Severity: severity, Confidence: "high", Category: "correctness", Claim: claim,
		Location: findings.Location{Path: path, StartLine: line},
		Evidence: []findings.Evidence{{Type: "code", Path: path, StartLine: line, EndLine: line, Quote: "x"}},
	}
}

func decision(id, what, path, declared, reversible string, alts ...string) findings.Decision {
	return findings.Decision{ID: id, What: what, Location: findings.Location{Path: path}, Declared: declared, Reversible: reversible, Alternatives: alts}
}

// clean is a first-round run of the two default reviewers on a change
// with nothing to report.
func clean() *fixture {
	const id = "20261126T120000Z-0120db4"
	f := &fixture{docs: map[string]*findings.Document{}, result: map[string]string{}}
	f.m = review.Manifest{
		SchemaVersion: 1, RunID: id, Repo: "/repo", RunDir: "/repo/.review/runs/" + id, Branch: "change/add-store",
		Range: review.Range{
			BaseRef: "main", Base: "0120db4aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", MergeBase: "0120db4aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			Head: gitx.Worktree, HeadCommit: "0120db4aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		},
		Reviewers: []review.Reviewer{{Name: "decision-detector"}, {Name: "conformance"}},
		OpenSpec:  review.OpenSpec{Root: strp("/repo/openspec"), Change: &review.Change{ID: "add-store", Dir: "/repo/openspec/changes/add-store"}},
		Round:     1, ReviewedTree: "9f3c2abbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	}
	f.facts = collect.All{SchemaVersion: 1, Notes: []string{}, Collectors: map[string]envelope.Envelope{
		"diff": envelope.New("diff", collect.DiffFacts{
			TestPatternsConfigured: true, Totals: collect.DiffTotals{Files: 6, Added: 212, Deleted: 4, TestFiles: 2},
		}),
		"protected-paths": envelope.New("protected-paths", collect.ProtectedFacts{}),
		"deps":            envelope.New("deps", collect.DepsFacts{}),
		"checks": envelope.New("checks", collect.ChecksFacts{AllPassed: true, Checks: []collect.CheckResult{
			{Name: "build", Configured: true, Passed: true, ExitCode: intp(0)},
			{Name: "test", Configured: true, Passed: true, ExitCode: intp(0)},
			{Name: "lint"},
		}}),
		"openspec": envelope.New("openspec", collect.OpenSpecFacts{Root: "/repo"}),
	}}
	f.docs["decision-detector"] = doc("decision-detector")
	c := doc("conformance")
	c.Conformance = &findings.Conformance{
		Tasks:     []findings.TaskResult{{Task: "1.1", Status: "done"}, {Task: "1.2", Status: "done"}, {Task: "1.3", Status: "done"}},
		Scenarios: []findings.ScenarioResult{{Scenario: "Append", Status: "mapped"}, {Scenario: "List", Status: "mapped"}},
		Drift:     []string{},
	}
	f.docs["conformance"] = c
	return f
}

// full is a second-round run with something in every section.
func full() *fixture {
	f := clean()
	f.m.Round, f.m.PreviousRun = 2, strp("20261126T110000Z-0120db4")
	f.m.TestsEditedSincePrevious = []string{"store/store_test.go"}
	d := f.docs["decision-detector"]
	d.Decisions = []findings.Decision{
		decision("D1", "Records stored as JSON Lines", "store/store.go", "declared", "costly", "SQLite"),
		decision("D2", "Adds github.com/google/uuid", "go.mod", "undeclared", "costly", "Standard library"),
	}
	d.Decisions[0].Location.StartLine, d.Decisions[0].Location.EndLine = 6, 13
	d.Findings = []findings.Finding{finding("F1", "nit", "A comment is out of date.", "store/store.go", 3)}
	c := f.docs["conformance"]
	c.Conformance.Scenarios = append(c.Conformance.Scenarios, findings.ScenarioResult{Scenario: "Reject empty record", Status: "unmapped"})
	c.Conformance.Drift = []string{"The plan names store/log.go; the code is in store/store.go."}
	c.Findings = []findings.Finding{
		finding("F1", "important", `The scenario "Reject empty record" has no test`, "openspec/changes/add-store/specs/record-store/spec.md", 0),
		finding("F2", "nit", "A task note is vague.", "openspec/changes/add-store/tasks.md", 2),
	}
	c.CouldNotVerify = []string{"Whether the tests pass under load."}
	f.facts.Collectors["deps"] = envelope.New("deps", collect.DepsFacts{Added: []collect.ModuleChange{{Module: "github.com/google/uuid", Version: "v1.6.0"}}})
	f.facts.Collectors["protected-paths"] = envelope.New("protected-paths", collect.ProtectedFacts{
		Hits: []collect.ProtectedHit{{Path: ".sdlc/config.json", Pattern: ".sdlc/**"}},
	})
	f.facts.Collectors["checks"] = envelope.New("checks", collect.ChecksFacts{Checks: []collect.CheckResult{
		{Name: "build", Configured: true, Passed: true, ExitCode: intp(0)},
		{Name: "test", Configured: true, ExitCode: intp(1)},
		{Name: "lint"},
	}})
	return f
}

// dir writes the fixture as a run directory.
func (f *fixture) dir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name string, v any) {
		t.Helper()
		data, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(review.ManifestFile, f.m)
	write(review.FactsFile, f.facts)
	rep := review.Report{SchemaVersion: 1, RunID: f.m.RunID, RunDir: dir, Unchanged: !f.changed, Valid: !f.changed}
	for _, r := range f.m.Reviewers {
		result := "valid"
		if o := f.result[r.Name]; o != "" {
			result, rep.Valid = o, false
		}
		rep.Documents = append(rep.Documents, review.DocumentReport{Reviewer: r.Name, Result: result})
		if d := f.docs[r.Name]; d != nil && result != "missing" {
			write(filepath.Join(review.FindingsDir, r.Name+".json"), d)
		}
	}
	if !f.noReport {
		write(review.ReportFile, rep)
	}
	if f.verification != nil {
		write(verify.ReportFile, f.verification)
	}
	return dir
}

func (f *fixture) build(t *testing.T) *Packet {
	t.Helper()
	p, err := Build(f.dir(t))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func reasons(p *Packet) string {
	var parts []string
	for _, r := range p.Reasons {
		parts = append(parts, reasonText(r))
	}
	return strings.Join(parts, ", ")
}

func TestOutcome(t *testing.T) {
	for name, tc := range map[string]struct {
		change  func(f *fixture)
		outcome string
		reasons string
	}{
		"clean": {func(f *fixture) {}, Clean, ""},
		"important finding": {func(f *fixture) {
			f.docs["conformance"].Findings = []findings.Finding{finding("F1", "important", "No test.", "a.go", 1)}
		}, NeedsAttention, "1 important finding"},
		"nits only": {func(f *fixture) {
			f.docs["conformance"].Findings = []findings.Finding{finding("F1", "nit", "Typo.", "a.go", 1)}
		}, Clean, ""},
		"undeclared decision": {func(f *fixture) {
			f.docs["decision-detector"].Decisions = []findings.Decision{decision("D1", "Adds a dependency", "go.mod", "undeclared", "yes")}
		}, NeedsAttention, "1 undeclared decision"},
		"declared decision": {func(f *fixture) {
			f.docs["decision-detector"].Decisions = []findings.Decision{decision("D1", "Uses JSON Lines", "a.go", "declared", "costly")}
		}, Clean, ""},
		"failed reviewer":  {func(f *fixture) { f.result["conformance"] = "invalid" }, NeedsAttention, "1 reviewer failed"},
		"missing document": {func(f *fixture) { f.result["decision-detector"] = "missing" }, NeedsAttention, "1 reviewer failed"},
		"failing check": {func(f *fixture) {
			f.facts.Collectors["checks"] = envelope.New("checks", collect.ChecksFacts{Checks: []collect.CheckResult{
				{Name: "build", Configured: true, Passed: true}, {Name: "test", Configured: true, ExitCode: intp(2)},
				{Name: "lint", Configured: true, TimedOut: true},
			}})
		}, NeedsAttention, "2 failing checks"},
		"failed collector": {func(f *fixture) {
			f.facts.Collectors["deps"] = envelope.Fail("deps", "go.mod cannot be parsed")
		}, NeedsAttention, "1 collector failed"},
		// A collector that was skipped is a limit on confidence, not a
		// problem with the change.
		"skipped collector": {func(f *fixture) {
			f.facts.Collectors["openspec"] = envelope.Skip("openspec", "the openspec CLI is not installed")
		}, Clean, ""},
		"several": {func(f *fixture) {
			f.docs["conformance"].Findings = []findings.Finding{finding("F1", "important", "A.", "a.go", 1), finding("F2", "important", "B.", "a.go", 2)}
			f.docs["decision-detector"].Decisions = []findings.Decision{decision("D1", "X", "go.mod", "undeclared", "yes")}
		}, NeedsAttention, "2 important findings, 1 undeclared decision"},
	} {
		t.Run(name, func(t *testing.T) {
			f := clean()
			tc.change(f)
			p := f.build(t)
			if p.Outcome != tc.outcome || reasons(p) != tc.reasons {
				t.Errorf("outcome %q (%s), want %q (%s)", p.Outcome, reasons(p), tc.outcome, tc.reasons)
			}
			md := p.Markdown()
			want := "**Outcome:** " + tc.outcome
			if tc.reasons != "" {
				want += " — " + tc.reasons
			}
			if !strings.Contains(md, want+"\n") {
				t.Errorf("header lacks %q:\n%s", want, md)
			}
		})
	}
}

func TestBuildRefusesARunThatCannotHaveAPacket(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(f *fixture)
		want   error
	}{
		"not validated": {func(f *fixture) { f.noReport = true }, ErrNotValidated},
		"tree changed":  {func(f *fixture) { f.changed = true }, ErrTreeChanged},
		"no tree":       {func(f *fixture) { f.m.ReviewedTree = "" }, ErrNoTree},
	} {
		f := clean()
		tc.change(f)
		if _, err := Build(f.dir(t)); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Build(t.TempDir()); err == nil || !strings.Contains(err.Error(), "not a review run directory") {
		t.Errorf("empty directory: %v", err)
	}
}

// sections are the headings every packet has, in order.
var sections = []string{
	"## Review packet — ", "**Outcome:** ", "**Implements:** ", "**Reviewers:** ",
	"### Decisions detected\n", "### Conformance\n", "### Blast radius\n", "### Findings (Important)\n",
	"### Evidence\n", "### Reading guide\n", "### Couldn't verify\n",
}

func TestGolden(t *testing.T) {
	for name, f := range map[string]*fixture{
		"full":  full(),
		"empty": clean(),
		"conformance-not-applicable": func() *fixture {
			f := clean()
			c := doc("conformance")
			c.Status, c.Reason = findings.NotApplicable, "The branch implements no OpenSpec change."
			f.docs["conformance"] = c
			return f
		}(),
		"no-change": func() *fixture {
			f := clean()
			f.m.Branch, f.m.OpenSpec.Change = "spike", nil
			c := doc("conformance")
			c.Status, c.Reason = findings.NotApplicable, "The branch implements no OpenSpec change."
			f.docs["conformance"] = c
			f.m.ChecksSkipped = true
			f.facts.Collectors["checks"] = envelope.Skip("checks", "excluded with --skip")
			return f
		}(),
	} {
		t.Run(name, func(t *testing.T) {
			p := f.build(t)
			got := p.Markdown()
			at := 0
			for _, s := range sections {
				i := strings.Index(got[at:], s)
				if i < 0 {
					t.Fatalf("section %q is missing or out of order:\n%s", s, got)
				}
				at += i + len(s)
			}
			golden := filepath.Join("testdata", name+".md")
			if *update {
				if err := os.MkdirAll("testdata", 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("packet differs from %s:\n%s", golden, got)
			}
			// The same run renders to the same bytes, as data too.
			a, _ := p.JSON()
			b, _ := f.build(t).JSON()
			again, _ := Build(f.dir(t))
			if again.Markdown() != got || string(a) != string(b) {
				t.Error("two builds of the same run differ")
			}
		})
	}
}

func part(t *testing.T, md, heading string) string {
	t.Helper()
	i := strings.Index(md, heading+"\n")
	if i < 0 {
		t.Fatalf("no section %q in:\n%s", heading, md)
	}
	rest := md[i+len(heading)+1:]
	if j := strings.Index(rest, "\n### "); j >= 0 {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest)
}

func TestEmptySectionsSayNone(t *testing.T) {
	md := clean().build(t).Markdown()
	for _, h := range []string{"### Decisions detected", "### Reading guide"} {
		if got := part(t, md, h); got != "None" {
			t.Errorf("%s = %q, want None", h, got)
		}
	}
	if got := part(t, md, "### Findings (Important)"); got != "None\n\nNits: 0" {
		t.Errorf("findings = %q", got)
	}
	// Values this step cannot compute are named, not left out.
	for _, want := range []string{
		"**Proposed tier:** not proposed for a local packet", "Public API: not computed", "Schema/config: not computed",
		"test count: not computed", "verifier: not run locally", "Protected paths: None", "Deps: None", "Plan drift: None",
		"(local, advisory)", "**Round:** 1 of 3", "tests edited since the previous round: first round",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("packet lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "Verdict") || strings.Contains(md, "/approve") {
		t.Error("a local packet must not invite a verdict")
	}
}

func TestDecisionsListUndeclaredFirst(t *testing.T) {
	f := clean()
	f.docs["decision-detector"].Decisions = []findings.Decision{
		decision("D1", "Declared one", "a.go", "declared", "yes"),
		decision("D2", "Undeclared one", "b.go", "undeclared", "no", "Alt A", "Alt B"),
		decision("D3", "Declared two", "c.go", "declared", "costly"),
		decision("D4", "Undeclared two", "d.go", "undeclared", "yes"),
	}
	p := f.build(t)
	var order []string
	for _, d := range p.Decisions.Items {
		order = append(order, d.ID)
	}
	if strings.Join(order, " ") != "D2 D4 D1 D3" {
		t.Errorf("order = %v", order)
	}
	table := part(t, p.Markdown(), "### Decisions detected")
	if !strings.Contains(table, "| Undeclared one | b.go | No | No | Alt A; Alt B |") || !strings.Contains(table, "| Declared two | c.go | Yes | Costly | None |") {
		t.Errorf("table:\n%s", table)
	}
}

func TestFindingsFromTwoReviewers(t *testing.T) {
	f := clean()
	f.m.Reviewers = []review.Reviewer{{Name: "correctness"}, {Name: "security"}}
	a, b := doc("correctness"), doc("security")
	a.Findings = []findings.Finding{finding("F1", "important", "Off by one.", "a.go", 4), finding("F2", "nit", "n1", "a.go", 1), finding("F3", "nit", "n2", "a.go", 2)}
	b.Findings = []findings.Finding{finding("F1", "nit", "n3", "b.go", 1), finding("F2", "important", "Query built by concatenation.", "b.go", 9)}
	b.Findings[1].Location.EndLine = 12
	b.NitsOmitted = 2
	f.docs = map[string]*findings.Document{"correctness": a, "security": b}
	got := part(t, f.build(t).Markdown(), "### Findings (Important)")
	want := "1. [unverified] correctness — Off by one. — a.go:4\n2. [unverified] security — Query built by concatenation. — b.go:9-12\n\nNits: 3 (and 2 more the reviewers left out)"
	if got != want {
		t.Errorf("findings:\n%s\nwant:\n%s", got, want)
	}
}

func TestFailedReviewerContributesNothing(t *testing.T) {
	f := clean()
	// The document is on disk and full of claims, but it did not validate.
	bad := f.docs["decision-detector"]
	bad.Findings = []findings.Finding{finding("F1", "important", "SMUGGLED CLAIM", "a.go", 1)}
	bad.Decisions = []findings.Decision{decision("D1", "SMUGGLED DECISION", "a.go", "undeclared", "no")}
	bad.CouldNotVerify = []string{"SMUGGLED NOTE"}
	f.result["decision-detector"] = "invalid"
	p := f.build(t)
	md := p.Markdown()
	if strings.Contains(md, "SMUGGLED") {
		t.Errorf("an invalid document reached the packet:\n%s", md)
	}
	if p.Outcome != NeedsAttention || !strings.Contains(md, "decision-detector (failed), conformance") {
		t.Errorf("outcome %q; header:\n%s", p.Outcome, md)
	}
	if got := part(t, md, "### Decisions detected"); got != "Not available: the decision-detector reviewer failed (its document is invalid)" {
		t.Errorf("decisions = %q", got)
	}
	if !strings.Contains(part(t, md, "### Couldn't verify"), "- decision-detector failed (its document is invalid); none of its findings are shown.") {
		t.Errorf("couldn't verify:\n%s", md)
	}
}

func TestReadingGuideTakesThreeByRule(t *testing.T) {
	f := clean()
	f.docs["decision-detector"].Decisions = []findings.Decision{
		decision("D1", "Easy to undo", "easy.go", "undeclared", "yes"),
		decision("D2", "Declared", "declared.go", "declared", "no"),
		decision("D3", "Hard to undo", "hard.go", "undeclared", "no"),
	}
	f.docs["conformance"].Findings = []findings.Finding{
		finding("F1", "important", "A.", "f1.go", 1), finding("F2", "important", "B.", "f2.go", 2),
		finding("F3", "important", "C.", "f3.go", 3), finding("F4", "important", "D.", "f4.go", 4),
	}
	p := f.build(t)
	got := part(t, p.Markdown(), "### Reading guide")
	want := "1. hard.go — undeclared decision, cannot be reversed\n2. easy.go — undeclared decision\n3. f1.go:1 — important finding (conformance)\n\n3 more in the sections above."
	if got != want || len(p.ReadingGuide) != MaxGuide {
		t.Errorf("reading guide:\n%s\nwant:\n%s", got, want)
	}
}

func TestCouldNotVerify(t *testing.T) {
	f := clean()
	f.docs["conformance"].CouldNotVerify = []string{"Whether the migration is reversible."}
	f.m.ChecksSkipped = true
	f.facts.Collectors["checks"] = envelope.Skip("checks", "excluded with --skip")
	f.facts.Collectors["openspec"] = envelope.Fail("openspec", "the CLI exited 3")
	md := f.build(t).Markdown()
	got := part(t, md, "### Couldn't verify")
	want := strings.Join([]string{
		"- No finding was verified; the verifier runs in CI.",
		"- Not reviewed: correctness, security.",
		"- Collector checks was skipped: excluded with --skip.",
		"- Collector openspec failed: the CLI exited 3.",
		"- conformance: Whether the migration is reversible.",
	}, "\n")
	if got != want {
		t.Errorf("couldn't verify:\n%s\nwant:\n%s", got, want)
	}
	if ev := part(t, md, "### Evidence"); !strings.HasPrefix(ev, "build not run (skipped with --skip-checks) · test not run (skipped with --skip-checks) · lint not run (skipped with --skip-checks) · ") {
		t.Errorf("evidence = %q", ev)
	}

	// With all four reviewers there is nothing unreviewed to report.
	all := clean()
	all.m.Reviewers = []review.Reviewer{{Name: "decision-detector"}, {Name: "conformance"}, {Name: "correctness"}, {Name: "security"}}
	all.docs["correctness"], all.docs["security"] = doc("correctness"), doc("security")
	if md := all.build(t).Markdown(); strings.Contains(md, "Not reviewed") {
		t.Errorf("four reviewers ran, but:\n%s", md)
	}
}

func TestSectionsOfReviewersThatDidNotRun(t *testing.T) {
	f := clean()
	f.m.Reviewers = []review.Reviewer{{Name: "correctness"}}
	f.docs = map[string]*findings.Document{"correctness": doc("correctness")}
	md := f.build(t).Markdown()
	if got := part(t, md, "### Decisions detected"); got != "Not reviewed: the decision-detector reviewer did not run" {
		t.Errorf("decisions = %q", got)
	}
	if got := part(t, md, "### Conformance"); got != "Not reviewed: the conformance reviewer did not run" {
		t.Errorf("conformance = %q", got)
	}
}

func TestBlastRadiusAndEvidenceComeFromFacts(t *testing.T) {
	md := full().build(t).Markdown()
	blast := part(t, md, "### Blast radius")
	want := "Files: 6 (+212 −4, 2 test files) · Protected paths: .sdlc/config.json (matches .sdlc/**) · Deps: +1 added (github.com/google/uuid) · Public API: not computed · Schema/config: not computed"
	if blast != want {
		t.Errorf("blast radius:\n%s\nwant:\n%s", blast, want)
	}
	ev := part(t, md, "### Evidence")
	want = "build passed ✓ · test failed ✗ (exit 1) · lint not run (not configured) · tests edited since the previous round: store/store_test.go · test count: not computed · verifier: not run locally"
	if ev != want {
		t.Errorf("evidence:\n%s\nwant:\n%s", ev, want)
	}

	// A collector that did not run is reported with its reason, and no
	// test patterns means no test-file count.
	f := clean()
	f.facts.Collectors["diff"] = envelope.New("diff", collect.DiffFacts{Totals: collect.DiffTotals{Files: 1, Added: 2}})
	f.facts.Collectors["deps"] = envelope.Skip("deps", "no base to compare with")
	f.m.Round, f.m.PreviousRun = 2, strp("earlier")
	blast = part(t, f.build(t).Markdown(), "### Blast radius")
	if !strings.Contains(blast, "Files: 1 (+2 −0, test files not computed)") || !strings.Contains(blast, "Deps: not available (the deps collector was skipped: no base to compare with)") {
		t.Errorf("blast radius:\n%s", blast)
	}
	if ev := part(t, f.build(t).Markdown(), "### Evidence"); !strings.Contains(ev, "tests edited since the previous round: not computed") {
		t.Errorf("evidence = %q", ev)
	}
	f.m.TestsEditedSincePrevious = []string{}
	if ev := part(t, f.build(t).Markdown(), "### Evidence"); !strings.Contains(ev, "tests edited since the previous round: None") {
		t.Errorf("evidence = %q", ev)
	}
}

func TestReviewerTextCannotBreakTheLayout(t *testing.T) {
	f := clean()
	f.docs["decision-detector"].Decisions = []findings.Decision{
		decision("D1", "Uses a | pipe\n| injected | row |", "a|b.go", "undeclared", "yes", "one\ntwo"),
	}
	f.docs["conformance"].Findings = []findings.Finding{finding("F1", "important", "Line one\n\n### Verdict\nApproved", "a.go", 1)}
	f.docs["conformance"].CouldNotVerify = []string{"first\n- second bullet"}
	md := f.build(t).Markdown()
	for _, l := range strings.Split(md, "\n") {
		if strings.HasPrefix(l, "### Verdict") || strings.HasPrefix(l, "| injected") || l == "- second bullet" || l == "Approved" {
			t.Errorf("reviewer text started a line of its own: %q", l)
		}
	}
	if !strings.Contains(md, `| Uses a \| pipe \| injected \| row \| | a\|b.go | No | Yes | one two |`) {
		t.Errorf("table row:\n%s", part(t, md, "### Decisions detected"))
	}
	if got := strings.Count(md, "\n### "); got != 7 {
		t.Errorf("%d section headings, want 7", got)
	}
}

func TestPacketJSONCarriesTheIdentity(t *testing.T) {
	p := full().build(t)
	data, err := p.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]any{
		"schemaVersion": 2.0, "full": false, "runId": "20261126T120000Z-0120db4", "round": 2.0, "previousRun": "20261126T110000Z-0120db4",
		"reviewedTree": "9f3c2abbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "headCommit": "0120db4aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"outcome": "needs attention", "proposedTier": nil,
	} {
		if got[k] != want {
			t.Errorf("%s = %v, want %v", k, got[k], want)
		}
	}
	// Installed pre-push hooks find a packet by this exact text, on a
	// line of its own. Changing it breaks hooks already copied into
	// projects.
	lines := 0
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, "reviewedTree") {
			lines++
			if strings.TrimSpace(line) != `"reviewedTree": "9f3c2abbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",` {
				t.Errorf("reviewedTree is not written the way installed hooks look for it: %q", line)
			}
		}
	}
	if lines != 1 {
		t.Errorf("%d lines mention reviewedTree, want 1", lines)
	}
	if p.Change == nil || p.Change.Dir != "openspec/changes/add-store" {
		t.Errorf("change = %+v", p.Change)
	}
}
