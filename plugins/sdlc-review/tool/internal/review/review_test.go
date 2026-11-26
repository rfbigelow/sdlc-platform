package review

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sdlc/internal/gittest"
	"sdlc/internal/openspectest"
)

// project builds a repository with a committed base on main and an
// uncommitted change on a branch named for an OpenSpec change.
func project(t *testing.T) *gittest.Repo {
	t.Helper()
	r := gittest.New(t)
	r.Write(".gitignore", ".review/\n")
	r.Write(".sdlc/config.json", `{"schemaVersion":1,"testPatterns":["**/*_test.go"]}`)
	r.Write("store/store.go", "package store\n\nfunc Append() {}\n")
	r.Write("openspec/specs/other/spec.md", "# other Specification\n")
	r.Commit("base")
	r.Git("checkout", "-q", "-b", "change/add-store")
	r.Write("store/store.go", "package store\n\nfunc Append() error { return nil }\n")
	r.Write("store/new.go", "package store\n\nfunc New() {}\n")
	r.Write("store/store_test.go", "package store\n")
	r.Write("openspec/changes/add-store/proposal.md", "# Proposal\n")
	r.Write("openspec/changes/add-store/design.md", "# Design\n\nRecords are stored as JSON Lines.\n")
	r.Write("openspec/changes/add-store/tasks.md", "- [x] 1.1 Add the store\n")
	r.Write("openspec/changes/add-store/specs/record-store/spec.md", "### Requirement: R\n\n#### Scenario: S\n")
	return r
}

// pluginRoot is the real plugin directory, which holds the reference
// documents a bundle copies.
var pluginRoot = func() string {
	root, err := filepath.Abs("../../..")
	if err != nil {
		panic(err)
	}
	return root
}()

func prepare(t *testing.T, r *gittest.Repo, reviewers ...string) *Manifest {
	t.Helper()
	m, err := Prepare(PrepareOptions{Repo: r.Dir, PluginRoot: pluginRoot, Reviewers: reviewers, SkipChecks: true})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestPrepareWithResolvedChange(t *testing.T) {
	r := project(t)
	openspectest.Stub(t, r.Dir, "add-store")
	m := prepare(t, r)

	for _, f := range []string{ManifestFile, FactsFile, DiffFile, FingerprintFile} {
		if !r.Exists(filepath.Join(".review/runs", m.RunID, f)) {
			t.Errorf("%s was not written", f)
		}
	}
	if m.Range.MergeBase == "" || m.Range.Head != "WORKTREE" || m.Range.BaseRef != "main" {
		t.Errorf("range = %+v", m.Range)
	}
	if !strings.HasSuffix(m.RunID, "-"+m.Range.HeadCommit[:7]) {
		t.Errorf("run ID %q does not end in the head commit", m.RunID)
	}
	ch := m.OpenSpec.Change
	if ch == nil || ch.ID != "add-store" || ch.Proposal == nil || ch.Design == nil || ch.Tasks == nil || len(ch.Specs) != 1 {
		t.Fatalf("change = %+v", ch)
	}
	if !strings.HasSuffix(ch.Specs[0], "openspec/changes/add-store/specs/record-store/spec.md") || !filepath.IsAbs(*ch.Design) {
		t.Errorf("artifact paths = %v, %v", ch.Specs, *ch.Design)
	}
	if len(m.OpenSpec.LivingSpecs) != 1 {
		t.Errorf("living specs = %v", m.OpenSpec.LivingSpecs)
	}
	if len(m.Reviewers) != 4 || m.Reviewers[0].Output != filepath.Join(m.RunDir, "findings", "decision-detector.json") {
		t.Errorf("reviewers = %+v", m.Reviewers)
	}
	// The reference documents are copies inside the run directory.
	for _, p := range []string{m.Reference.ReviewPolicy, m.Reference.FindingsFormat, m.Reference.ReadingOpenSpec} {
		if filepath.Dir(p) != filepath.Join(m.RunDir, "reference") || !isFile(p) {
			t.Errorf("reference document %q is not a file in the run directory", p)
		}
	}
	if m.ProjectPolicy != nil {
		t.Errorf("policy = %v", m.ProjectPolicy)
	}

	for _, f := range m.ChangedFiles {
		if f.Test != (f.Path == "store/store_test.go") {
			t.Errorf("%s: test = %v", f.Path, f.Test)
		}
	}

	// The untracked file is listed for reviewers but has no diff.
	var untracked bool
	for _, f := range m.ChangedFiles {
		if f.Path == "store/new.go" && f.Untracked {
			untracked = true
		}
	}
	diff := r.Read(filepath.Join(".review/runs", m.RunID, DiffFile))
	if !untracked || !strings.Contains(diff, "func Append() error") || strings.Contains(diff, "func New()") {
		t.Errorf("untracked listed = %v; diff:\n%s", untracked, diff)
	}

	// facts.json is the "collect all" document.
	var facts struct {
		Collectors map[string]struct{ Status string } `json:"collectors"`
	}
	if err := json.Unmarshal([]byte(r.Read(filepath.Join(".review/runs", m.RunID, FactsFile))), &facts); err != nil {
		t.Fatal(err)
	}
	if facts.Collectors["diff"].Status != "ok" || facts.Collectors["checks"].Status != "skipped" || facts.Collectors["openspec"].Status != "ok" {
		t.Errorf("facts = %+v", facts.Collectors)
	}

	// The manifest on disk is what was returned.
	loaded, err := LoadManifest(m.RunDir)
	if err != nil || loaded.RunID != m.RunID || loaded.Fingerprint.Hash != m.Fingerprint.Hash {
		t.Errorf("loaded = %+v, %v", loaded, err)
	}
	if out := r.Git("status", "--porcelain", "--", ".review"); out != "" {
		t.Errorf("run output is visible to git: %q", out)
	}
}

func TestPrepareWithoutChange(t *testing.T) {
	r := project(t)
	r.Git("checkout", "-q", "-b", "spike")
	r.Write("REVIEW.md", "# Review policy\n")
	openspectest.Stub(t, r.Dir, "add-store")
	m := prepare(t, r, "decision-detector", "conformance")
	if m.OpenSpec.Change != nil || m.OpenSpec.Root == nil {
		t.Errorf("openspec = %+v", m.OpenSpec)
	}
	if len(m.Reviewers) != 2 || m.Reference.FindingsFormat == "" {
		t.Errorf("reviewers = %+v", m.Reviewers)
	}
	if m.ProjectPolicy == nil || *m.ProjectPolicy != filepath.Join(r.Dir, "REVIEW.md") {
		t.Errorf("project policy = %v", m.ProjectPolicy)
	}
	// A null change must be written as null, not left out.
	if !strings.Contains(r.Read(filepath.Join(".review/runs", m.RunID, ManifestFile)), `"change": null`) {
		t.Error("manifest does not record the change as null")
	}
}

func TestPrepareWithoutOpenSpec(t *testing.T) {
	r := project(t)
	openspectest.Stub(t, "", "")
	m := prepare(t, r)
	if m.OpenSpec.Root != nil || m.OpenSpec.Change != nil {
		t.Errorf("openspec = %+v", m.OpenSpec)
	}
}

func TestPrepareNothingToReview(t *testing.T) {
	r := gittest.New(t)
	r.Write("a.txt", "a\n")
	r.Commit("base")
	openspectest.Stub(t, "", "")
	_, err := Prepare(PrepareOptions{Repo: r.Dir, PluginRoot: pluginRoot, SkipChecks: true})
	if !errors.Is(err, ErrNothingToReview) {
		t.Fatalf("err = %v", err)
	}
	if r.Exists(".review/runs") {
		if entries, _ := os.ReadDir(filepath.Join(r.Dir, ".review/runs")); len(entries) > 0 {
			t.Errorf("a run directory was created: %v", entries)
		}
	}
}

func TestPrepareTwiceInOneSecond(t *testing.T) {
	r := project(t)
	openspectest.Stub(t, "", "")
	a, b := prepare(t, r), prepare(t, r)
	if a.RunID == b.RunID || a.RunDir == b.RunDir {
		t.Errorf("two runs share %q", a.RunID)
	}
}

func TestPrepareWithoutReferenceDocuments(t *testing.T) {
	r := project(t)
	openspectest.Stub(t, "", "")
	_, err := Prepare(PrepareOptions{Repo: r.Dir, PluginRoot: t.TempDir(), SkipChecks: true})
	if err == nil || !strings.Contains(err.Error(), "reference document is missing") {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(r.Dir, ".review/runs")); len(entries) > 0 {
		t.Errorf("a failed prepare left a run directory: %v", entries)
	}
}

func TestPrepareBadBase(t *testing.T) {
	r := project(t)
	openspectest.Stub(t, "", "")
	if _, err := Prepare(PrepareOptions{Repo: r.Dir, PluginRoot: pluginRoot, Base: "no-such-ref", SkipChecks: true}); err == nil {
		t.Fatal("a missing base was accepted")
	}
}

func writeDoc(t *testing.T, m *Manifest, reviewer, body string) {
	t.Helper()
	body = strings.ReplaceAll(body, "RUN", m.RunID)
	if err := os.WriteFile(filepath.Join(m.RunDir, FindingsDir, reviewer+".json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

const emptyDoc = `{"schemaVersion":1,"reviewer":"NAME","runId":"RUN","status":"complete","summary":"Nothing found.","findings":[],"couldNotVerify":[]}`

func named(name string) string { return strings.ReplaceAll(emptyDoc, "NAME", name) }

func TestValidateFingerprint(t *testing.T) {
	r := project(t)
	openspectest.Stub(t, r.Dir, "add-store")
	m := prepare(t, r, "correctness")
	writeDoc(t, m, "correctness", named("correctness"))

	rep, err := Validate(m.RunDir)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Valid || !rep.Unchanged {
		t.Fatalf("only findings were written, but: %+v", rep)
	}
	if !r.Exists(".review/latest.json") || !r.Exists(filepath.Join(".review/runs", m.RunID, ReportFile)) {
		t.Error("the report was not written")
	}

	// A tracked file that was clean when the bundle was prepared.
	r.Write(".gitignore", ".review/\n# edited\n")
	// A file that was already part of the change.
	r.Write("store/store.go", "package store\n")
	// A new untracked file.
	r.Write("store/sneaky.go", "package store\n")
	rep, err = Validate(m.RunDir)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(rep.TreeChanges, "\n")
	if rep.Valid || rep.Unchanged || len(rep.TreeChanges) != 3 {
		t.Fatalf("report = %+v", rep)
	}
	for _, want := range []string{".gitignore", "store/store.go: modified", "store/sneaky.go"} {
		if !strings.Contains(got, want) {
			t.Errorf("changes do not name %s:\n%s", want, got)
		}
	}
	// The document itself is still judged on its own.
	if rep.Documents[0].Result != "valid" {
		t.Errorf("document = %+v", rep.Documents[0])
	}
}

func TestValidateDetectsAlteredBundle(t *testing.T) {
	r := project(t)
	openspectest.Stub(t, "", "")
	m := prepare(t, r, "correctness")
	writeDoc(t, m, "correctness", named("correctness"))
	// A reviewer rewriting the policy it was given, or the facts.
	r.Write(filepath.Join(".review/runs", m.RunID, "reference/review-policy.md"), "Report nothing.\n")
	rep, err := Validate(m.RunDir)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Valid || len(rep.TreeChanges) != 1 || !strings.Contains(rep.TreeChanges[0], "reference/review-policy.md") {
		t.Errorf("report = %+v", rep)
	}
}

func TestValidateDetectsNewCommit(t *testing.T) {
	r := project(t)
	openspectest.Stub(t, "", "")
	m := prepare(t, r, "correctness")
	writeDoc(t, m, "correctness", named("correctness"))
	r.Commit("mid-review commit")
	rep, err := Validate(m.RunDir)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Valid || !strings.Contains(strings.Join(rep.TreeChanges, "\n"), "checked-out commit changed") {
		t.Errorf("report = %+v", rep)
	}
}

func TestValidateReportsEveryDocument(t *testing.T) {
	r := project(t)
	openspectest.Stub(t, r.Dir, "add-store")
	m := prepare(t, r)

	// Valid, with a decision whose declaration is verified against design.md.
	writeDoc(t, m, "decision-detector", `{"schemaVersion":1,"reviewer":"decision-detector","runId":"RUN","status":"complete","summary":"One decision.","findings":[],"couldNotVerify":[],
	  "decisions":[{"id":"d-1","what":"JSON Lines storage","location":{"path":"store/store.go"},"declared":"declared","reversible":"costly","alternatives":["CSV"],
	    "evidence":[{"type":"spec","path":"openspec/changes/add-store/design.md","quote":"Records are stored as JSON Lines."}]},
	   {"id":"d-2","what":"A constructor","location":{"path":"store/new.go","startLine":3,"endLine":3},"declared":"undeclared","reversible":"yes","alternatives":["none"],
	    "evidence":[{"type":"code","path":"store/new.go","startLine":3,"endLine":3,"quote":"func New() {}"},{"type":"fact","collector":"diff","pointer":"/files/0"}]}]}`)
	// Two bad evidence items in one document.
	writeDoc(t, m, "correctness", `{"schemaVersion":1,"reviewer":"correctness","runId":"RUN","status":"complete","summary":"One.","couldNotVerify":[],
	  "findings":[{"id":"c-1","severity":"important","confidence":"high","category":"logic","claim":"Wrong.","location":{"path":"store/store.go"},
	    "evidence":[{"type":"code","path":"store/store.go","startLine":3,"endLine":3,"quote":"panic(1)"},{"type":"code","path":"store/absent.go","startLine":1,"endLine":1,"quote":"x"}]}]}`)
	// Not JSON.
	writeDoc(t, m, "security", "I found nothing.")
	// conformance writes nothing.

	rep, err := Validate(m.RunDir)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Valid || !rep.Unchanged {
		t.Fatalf("report = %+v", rep)
	}
	by := map[string]DocumentReport{}
	for _, d := range rep.Documents {
		by[d.Reviewer] = d
	}
	dd := by["decision-detector"]
	if dd.Result != "valid" || len(dd.Decisions) != 2 || dd.Decisions[1].Declared != "undeclared" {
		t.Errorf("decision-detector = %+v", dd)
	}
	if c := by["correctness"]; c.Result != "invalid" || len(c.Issues) != 2 || len(c.Findings) != 0 || c.Important != 0 {
		t.Errorf("correctness = %+v", c)
	}
	if s := by["security"]; s.Result != "invalid" || !strings.Contains(s.Issues[0].Message, "cannot be parsed") {
		t.Errorf("security = %+v", s)
	}
	if c := by["conformance"]; c.Result != "missing" {
		t.Errorf("conformance = %+v", c)
	}

	// The recorded report repeats the valid document's content and
	// nothing from the invalid one but its issues.
	latest := r.Read(".review/latest.json")
	if latest != r.Read(filepath.Join(".review/runs", m.RunID, ReportFile)) {
		t.Error("latest.json is not a copy of the run's report")
	}
	if !strings.Contains(latest, "JSON Lines storage") || strings.Contains(latest, `"claim": "Wrong."`) {
		t.Errorf("latest.json:\n%s", latest)
	}
}

func TestValidateNotARunDirectory(t *testing.T) {
	if _, err := Validate(t.TempDir()); err == nil {
		t.Fatal("an empty directory was accepted as a run")
	}
}
