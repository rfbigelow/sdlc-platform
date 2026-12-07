package packet

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sdlc/internal/collect"
	"sdlc/internal/envelope"
	"sdlc/internal/findings"
	"sdlc/internal/review"
	"sdlc/internal/verify"
)

// fullRun is a full run of all four reviewers on a change with nothing
// to report: no tier condition matches it.
func fullRun() *fixture {
	f := clean()
	f.m.Full = true
	f.m.Reviewers = []review.Reviewer{{Name: "decision-detector"}, {Name: "conformance"}, {Name: "correctness"}, {Name: "security"}}
	f.docs["correctness"] = doc("correctness")
	f.docs["security"] = doc("security")
	return f
}

// verdicts is a valid verification report holding the given verdicts,
// written as "reviewer/id=verdict".
func verdicts(vs ...string) *verify.Report {
	rep := &verify.Report{SchemaVersion: 1, Result: verify.Valid, Unchanged: true, TreeChanges: []string{}, Findings: len(vs)}
	for _, v := range vs {
		name, verdict, _ := strings.Cut(v, "=")
		reviewer, id, _ := strings.Cut(name, "/")
		rep.Verdicts = append(rep.Verdicts, verify.Verdict{Reviewer: reviewer, ID: id, Verdict: verdict, Reason: "The caller checks for nil before the call."})
	}
	return rep
}

// withFindings gives the correctness reviewer two important findings and
// the security reviewer one.
func withFindings(f *fixture) *fixture {
	f.docs["correctness"].Findings = []findings.Finding{
		finding("C1", "important", "A nil pointer is dereferenced.", "store/store.go", 12),
		finding("C2", "important", "The error from Close is discarded.", "store/store.go", 30),
	}
	f.docs["security"].Findings = []findings.Finding{finding("S1", "important", "The path is not cleaned.", "store/path.go", 7)}
	return f
}

func marks(p *Packet) string {
	var out []string
	for _, f := range p.Findings {
		out = append(out, f.Reviewer+"/"+f.ID+"="+f.Verification)
	}
	return strings.Join(out, " ")
}

func conditions(p *Packet) string {
	var out []string
	for _, c := range p.TierConditions {
		out = append(out, c.ID)
	}
	return strings.Join(out, ",")
}

func tier(p *Packet) string {
	if p.ProposedTier == nil {
		return "null"
	}
	return *p.ProposedTier
}

func TestFullPacketMarksFindingsWithTheVerdict(t *testing.T) {
	f := withFindings(fullRun())
	f.verification = verdicts("correctness/C1=refuted", "correctness/C2=stands", "security/S1=stands")
	p := f.build(t)

	// Refuted findings are listed after the others.
	if got := marks(p); got != "correctness/C2=confirmed security/S1=confirmed correctness/C1=refuted" {
		t.Errorf("marks = %s", got)
	}
	for _, fd := range p.Findings {
		if fd.Verified != (fd.Verification == Confirmed) {
			t.Errorf("%s: verified = %v with verification %s", fd.ID, fd.Verified, fd.Verification)
		}
	}
	if p.Evidence.Verifier != "2 confirmed, 1 refuted" {
		t.Errorf("verifier = %q", p.Evidence.Verifier)
	}
	// The refuted finding counts toward nothing.
	if reasons(p) != "2 important findings" {
		t.Errorf("reasons = %s", reasons(p))
	}
	for _, g := range p.ReadingGuide {
		if g.Location.StartLine == 12 {
			t.Errorf("the reading guide lists the refuted finding: %+v", p.ReadingGuide)
		}
	}
	if len(p.ReadingGuide) != 2 {
		t.Errorf("reading guide = %+v", p.ReadingGuide)
	}
	md := part(t, p.Markdown(), "### Findings (Important)")
	for _, want := range []string{
		"1. [confirmed] correctness — The error from Close is discarded. — store/store.go:30",
		"2. [confirmed] security — The path is not cleaned. — store/path.go:7",
		"3. [refuted] correctness — A nil pointer is dereferenced. — store/store.go:12 — verifier: The caller checks for nil before the call.",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("findings do not contain %q:\n%s", want, md)
		}
	}
}

func TestFullPacketWhenTheVerifierFailed(t *testing.T) {
	for _, result := range []string{verify.Invalid, verify.Missing} {
		f := withFindings(fullRun())
		f.verification = &verify.Report{SchemaVersion: 1, Result: result, Unchanged: true}
		p := f.build(t)
		if got := marks(p); got != "correctness/C1=unverified correctness/C2=unverified security/S1=unverified" {
			t.Errorf("%s: marks = %s", result, got)
		}
		if p.Outcome != NeedsAttention || p.Evidence.Verifier != "failed" {
			t.Errorf("%s: outcome %s, verifier %q", result, p.Outcome, p.Evidence.Verifier)
		}
		if !strings.Contains(strings.Join(p.CouldNotVerify, "\n"), "The verifier failed (its verdict document is "+result+")") {
			t.Errorf("%s: couldn't verify = %v", result, p.CouldNotVerify)
		}
		if tier(p) != High || conditions(p) != IncompleteReview {
			t.Errorf("%s: tier %s, conditions %s", result, tier(p), conditions(p))
		}
	}
}

func TestOnlyFindingRefuted(t *testing.T) {
	f := fullRun()
	f.docs["correctness"].Findings = []findings.Finding{finding("C1", "important", "A nil pointer is dereferenced.", "store/store.go", 12)}
	f.verification = verdicts("correctness/C1=refuted")
	p := f.build(t)
	if p.Outcome != Clean || len(p.Reasons) != 0 {
		t.Errorf("outcome = %s (%s)", p.Outcome, reasons(p))
	}
	if tier(p) != Low || len(p.TierConditions) != 0 {
		t.Errorf("tier = %s, conditions = %s", tier(p), conditions(p))
	}
	if len(p.Findings) != 1 || len(p.ReadingGuide) != 0 {
		t.Errorf("findings = %d, guide = %d; the refuted finding stays listed and out of the guide", len(p.Findings), len(p.ReadingGuide))
	}
}

func TestFullPacketWaitsForVerification(t *testing.T) {
	// Important findings and no verification report.
	if _, err := Build(withFindings(fullRun()).dir(t)); !errors.Is(err, ErrNotVerified) {
		t.Errorf("not verified: %v", err)
	}
	// The tree changed while the verifier ran.
	f := withFindings(fullRun())
	f.verification = verdicts("correctness/C1=stands", "correctness/C2=stands", "security/S1=stands")
	f.verification.Unchanged = false
	if _, err := Build(f.dir(t)); !errors.Is(err, ErrTreeChanged) {
		t.Errorf("tree changed during verification: %v", err)
	}
	// A report that does not cover the findings the run now holds.
	f = withFindings(fullRun())
	f.verification = verdicts("correctness/C1=stands")
	if _, err := Build(f.dir(t)); !errors.Is(err, ErrNotVerified) {
		t.Errorf("stale report: %v", err)
	}
	// Nothing to verify: no report is needed.
	p := fullRun().build(t)
	if p.Evidence.Verifier != "not needed" || tier(p) != Low {
		t.Errorf("no findings: verifier %q, tier %s", p.Evidence.Verifier, tier(p))
	}
	// A run that is not full never needs one, whatever it found.
	nf := withFindings(fullRun())
	nf.m.Full = false
	if p := nf.build(t); marks(p) != "correctness/C1=unverified correctness/C2=unverified security/S1=unverified" {
		t.Errorf("not full: marks = %s", marks(p))
	}
}

func TestFullPacketSaysWhereItsConfidenceEnds(t *testing.T) {
	p := fullRun().build(t)
	got := strings.Join(p.CouldNotVerify, "\n")
	if !strings.Contains(got, "Decisions declared after the plan was approved are not detected") {
		t.Errorf("no late-declared note:\n%s", got)
	}
	if strings.Contains(got, "No finding was verified") {
		t.Errorf("a full packet says no finding was verified:\n%s", got)
	}
	md := p.Markdown()
	if !strings.Contains(md, "(full)") || strings.Contains(md, "local") {
		t.Errorf("header of a full packet:\n%s", md[:200])
	}
}

func TestTierRule(t *testing.T) {
	cases := []struct {
		name   string
		change func(f *fixture)
		tier   string
		conds  string
		reason string
	}{
		{"nothing matches", func(f *fixture) {}, Low, "", "low — no condition of the tier rule matched"},
		{"protected path", func(f *fixture) {
			f.facts.Collectors["protected-paths"] = envelope.New("protected-paths", collect.ProtectedFacts{
				Hits: []collect.ProtectedHit{{Path: ".github/workflows/ci.yml", Pattern: ".github/**"}},
			})
		}, High, ProtectedPath, "high — 1 protected path touched"},
		{"confirmed finding", func(f *fixture) {
			f.docs["correctness"].Findings = []findings.Finding{finding("C1", "important", "Wrong.", "a.go", 1)}
			f.verification = verdicts("correctness/C1=stands")
		}, High, ConfirmedFinding, "high — 1 confirmed finding"},
		{"failing check", func(f *fixture) {
			f.facts.Collectors["checks"] = envelope.New("checks", collect.ChecksFacts{Checks: []collect.CheckResult{
				{Name: "build", Configured: true, Passed: true, ExitCode: intp(0)},
				{Name: "test", Configured: true, ExitCode: intp(1)},
			}})
		}, High, TierFailingCheck, "high — 1 failing check"},
		{"reviewer failed", func(f *fixture) { f.result["security"] = "invalid" }, High, IncompleteReview, "high — 1 part of the review did not complete"},
		{"core reviewer did not run", func(f *fixture) { f.m.Reviewers = f.m.Reviewers[:3] }, High, IncompleteReview, ""},
		{"collector failed", func(f *fixture) { f.facts.Collectors["deps"] = envelope.Fail("deps", "go.mod cannot be read") }, High, IncompleteReview, ""},
		{"checks skipped at preparation", func(f *fixture) {
			f.m.ChecksSkipped = true
			f.facts.Collectors["checks"] = envelope.Skip("checks", "excluded with --skip")
		}, High, IncompleteReview, ""},
		{"collector skipped for its own reason", func(f *fixture) {
			f.facts.Collectors["checks"] = envelope.Skip("checks", "no commands are configured")
		}, Low, "", ""},
		{"undeclared decision", func(f *fixture) {
			f.docs["decision-detector"].Decisions = []findings.Decision{decision("D1", "Uses a mutex", "a.go", "undeclared", "yes")}
		}, Medium, TierUndeclared, "medium — 1 undeclared decision"},
		{"declared decision", func(f *fixture) {
			f.docs["decision-detector"].Decisions = []findings.Decision{decision("D1", "Uses a mutex", "a.go", "declared", "yes")}
		}, Low, "", ""},
		{"dependency added", func(f *fixture) {
			f.facts.Collectors["deps"] = envelope.New("deps", collect.DepsFacts{Added: []collect.ModuleChange{{Module: "example.com/m", Version: "v1.0.0"}}})
		}, Medium, DependencyChange, "medium — 1 dependency added or not parsed"},
		{"dependency version changed", func(f *fixture) {
			f.facts.Collectors["deps"] = envelope.New("deps", collect.DepsFacts{Changed: []collect.ModuleChange{{Module: "example.com/m", Version: "v1.0.1"}}})
		}, Low, "", ""},
		{"unparsed manifest", func(f *fixture) {
			f.facts.Collectors["deps"] = envelope.New("deps", collect.DepsFacts{Unparsed: []collect.UnparsedManifest{{Path: "package.json"}}})
		}, Medium, DependencyChange, ""},
		{"task deferred", func(f *fixture) { f.docs["conformance"].Conformance.Tasks[0].Status = "deferred" }, Medium, PlanGap, "medium — 1 gap against the plan"},
		{"scenario unmapped", func(f *fixture) { f.docs["conformance"].Conformance.Scenarios[0].Status = "unmapped" }, Medium, PlanGap, ""},
		{"scenario weak", func(f *fixture) { f.docs["conformance"].Conformance.Scenarios[0].Status = "weak" }, Low, "", ""},
		{"plan drift", func(f *fixture) { f.docs["conformance"].Conformance.Drift = []string{"Moved."} }, Medium, PlanGap, ""},
		{"tests edited during a fix", func(f *fixture) {
			f.m.Round, f.m.PreviousRun = 2, strp("earlier")
			f.m.TestsEditedSincePrevious = []string{"a_test.go"}
		}, Medium, TestsEditedInFix, "medium — 1 test file edited during a fix"},
		{"no OpenSpec change", func(f *fixture) { f.m.OpenSpec.Change = nil }, Medium, NoOpenSpecChange, "medium — no OpenSpec change is implemented"},
		{"high and medium", func(f *fixture) {
			f.facts.Collectors["protected-paths"] = envelope.New("protected-paths", collect.ProtectedFacts{
				Hits: []collect.ProtectedHit{{Path: "a", Pattern: "a"}, {Path: "b", Pattern: "b"}},
			})
			f.docs["decision-detector"].Decisions = []findings.Decision{decision("D1", "Uses a mutex", "a.go", "undeclared", "yes")}
			f.m.OpenSpec.Change = nil
		}, High, ProtectedPath + "," + TierUndeclared + "," + NoOpenSpecChange, "high — 2 protected paths touched (and 2 more conditions)"},
		{"two medium", func(f *fixture) {
			f.docs["conformance"].Conformance.Drift = []string{"Moved."}
			f.m.OpenSpec.Change = nil
		}, Medium, PlanGap + "," + NoOpenSpecChange, "medium — 1 gap against the plan (and 1 more condition)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := fullRun()
			c.change(f)
			p := f.build(t)
			if tier(p) != c.tier || conditions(p) != c.conds {
				t.Errorf("tier = %s, conditions = %q; want %s, %q", tier(p), conditions(p), c.tier, c.conds)
			}
			if c.reason != "" && !strings.Contains(p.Markdown(), "**Proposed tier:** "+c.reason+"\n") {
				t.Errorf("header does not give %q:\n%s", c.reason, strings.SplitN(p.Markdown(), "**Outcome", 2)[0])
			}
			// The same data, without the full mark, proposes nothing.
			f = fullRun()
			c.change(f)
			f.m.Full, f.verification = false, nil
			if p := f.build(t); p.ProposedTier != nil || len(p.TierConditions) != 0 {
				t.Errorf("a run that is not full proposes %s (%s)", tier(p), conditions(p))
			}
		})
	}
}

func TestTierRuleCoversEveryCondition(t *testing.T) {
	for _, c := range tierRule {
		if _, ok := conditionNames[c.id]; !ok {
			t.Errorf("condition %s has no name for the header", c.id)
		}
	}
	// Every high condition comes before every medium one, so the first
	// match is the highest tier.
	medium := false
	for _, c := range tierRule {
		if c.tier == Medium {
			medium = true
		} else if medium {
			t.Errorf("high condition %s comes after a medium one", c.id)
		}
	}
}

func TestTierConditionsAreRecordedAsData(t *testing.T) {
	f := fullRun()
	f.m.OpenSpec.Change = nil
	data, err := f.build(t).JSON()
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		SchemaVersion  int
		Full           bool
		ProposedTier   string
		TierConditions []TierCondition
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.SchemaVersion != 2 || !got.Full || got.ProposedTier != Medium || len(got.TierConditions) != 1 || got.TierConditions[0] != (TierCondition{NoOpenSpecChange, Medium, 1}) {
		t.Errorf("packet.json: %+v", got)
	}
	// A low packet writes an empty list, not null.
	data, _ = fullRun().build(t).JSON()
	if !strings.Contains(string(data), `"tierConditions": []`) {
		t.Error("a low packet does not write an empty tierConditions list")
	}
}

func TestFullGolden(t *testing.T) {
	for name, f := range map[string]*fixture{
		"full-low": fullRun(),
		"full-medium": func() *fixture {
			f := fullRun()
			f.docs["decision-detector"].Decisions = []findings.Decision{decision("D1", "Adds github.com/google/uuid", "go.mod", "undeclared", "costly", "Standard library")}
			f.facts.Collectors["deps"] = envelope.New("deps", collect.DepsFacts{Added: []collect.ModuleChange{{Module: "github.com/google/uuid", Version: "v1.6.0"}}})
			return f
		}(),
		"full-high": func() *fixture {
			f := withFindings(fullRun())
			f.verification = verdicts("correctness/C1=refuted", "correctness/C2=stands", "security/S1=stands")
			f.docs["decision-detector"].Decisions = []findings.Decision{decision("D1", "Adds github.com/google/uuid", "go.mod", "undeclared", "costly", "Standard library")}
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
			if again := f.build(t).Markdown(); again != got {
				t.Error("two builds of the same run differ")
			}
		})
	}
}

func TestForCommitReadsAVersionOnePacket(t *testing.T) {
	repo := t.TempDir()
	run := filepath.Join(repo, ".review", "runs", "old")
	if err := os.MkdirAll(run, 0o755); err != nil {
		t.Fatal(err)
	}
	// As version 1 wrote it: no full, tierConditions or verification.
	old := `{"schemaVersion":1,"runId":"old","round":1,"reviewedTree":"TREE","outcome":"clean","proposedTier":null,"findings":[{"reviewer":"correctness","id":"C1","verified":false}]}`
	if err := os.WriteFile(filepath.Join(run, JSONFile), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	var p Packet
	if err := readJSON(filepath.Join(run, JSONFile), &p); err != nil {
		t.Fatal(err)
	}
	if p.RunID != "old" || p.ReviewedTree != "TREE" || p.Full || p.ProposedTier != nil {
		t.Errorf("version 1 packet read as %+v", p)
	}
}
