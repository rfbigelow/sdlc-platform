package collect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sdlc/internal/envelope"
	"sdlc/internal/gittest"
	"sdlc/internal/gitx"
)

const goConfig = `{"schemaVersion":1,"protectedPaths":[".github/workflows/**","**/secrets/**"],"testPatterns":["**/*_test.go"],"checks":{}}`

// seeded returns a repository with one commit on main and a feature branch
// checked out.
func seeded(t *testing.T, files map[string]string) *gittest.Repo {
	t.Helper()
	r := gittest.New(t)
	for p, c := range files {
		r.Write(p, c)
	}
	r.Commit("init")
	r.Git("checkout", "-q", "-b", "feature")
	return r
}

func run(t *testing.T, r *gittest.Repo, name string) envelope.Envelope {
	t.Helper()
	return Run(name, Options{Repo: r.Dir})
}

func file(t *testing.T, facts DiffFacts, path string) gitx.FileChange {
	t.Helper()
	for _, f := range facts.Files {
		if f.Path == path {
			return f
		}
	}
	t.Fatalf("no file %q in %+v", path, facts.Files)
	return gitx.FileChange{}
}

func TestDiffMixedChange(t *testing.T) {
	long := strings.Repeat("line of text that makes rename detection reliable\n", 20)
	r := seeded(t, map[string]string{
		".sdlc/config.json": goConfig,
		"keep.go":           "package a\n",
		"old_name.go":       long,
		"gone.go":           "package a\n",
	})
	r.Write("new.go", "package a\n\nfunc New() {}\n")
	r.Write("keep.go", "package a\n\nvar X = 1\n")
	r.Git("mv", "old_name.go", "new_name.go")
	r.Git("rm", "-q", "gone.go")
	r.Commit("mixed")

	e := run(t, r, "diff")
	if e.Status != envelope.OK {
		t.Fatalf("status %s: %s", e.Status, e.Reason)
	}
	facts := e.Facts.(DiffFacts)
	if len(facts.Files) != 4 {
		t.Fatalf("got %d files, want 4: %+v", len(facts.Files), facts.Files)
	}
	want := map[string]string{"new.go": "added", "keep.go": "modified", "new_name.go": "renamed", "gone.go": "deleted"}
	for p, change := range want {
		if got := file(t, facts, p).Change; got != change {
			t.Errorf("%s: change %q, want %q", p, got, change)
		}
	}
	if prev := file(t, facts, "new_name.go").PreviousPath; prev != "old_name.go" {
		t.Errorf("rename previousPath = %q", prev)
	}
	if f := file(t, facts, "new.go"); f.Added != 3 || f.Deleted != 0 {
		t.Errorf("new.go lines = +%d -%d, want +3 -0", f.Added, f.Deleted)
	}
	if facts.Totals.Files != 4 || facts.Totals.Deleted < 1 {
		t.Errorf("totals = %+v", facts.Totals)
	}
	if e.Range == nil || e.Range.Head != gitx.Worktree || len(e.Range.MergeBase) != 40 {
		t.Errorf("range not recorded: %+v", e.Range)
	}
}

func TestDiffNoChanges(t *testing.T) {
	r := seeded(t, map[string]string{"a.go": "package a\n"})
	e := run(t, r, "diff")
	facts := e.Facts.(DiffFacts)
	if e.Status != envelope.OK || len(facts.Files) != 0 || facts.Totals.Files != 0 {
		t.Fatalf("status %s, facts %+v", e.Status, facts)
	}
	// An empty list must serialise as [], not null.
	b, _ := json.Marshal(facts)
	if !strings.Contains(string(b), `"files":[]`) {
		t.Errorf("files not an empty array: %s", b)
	}
}

func TestDiffWorktreeIncludesUncommittedUntrackedAndBinary(t *testing.T) {
	r := seeded(t, map[string]string{"a.go": "package a\n"})
	r.Write("a.go", "package a\n\nvar Y = 2\n")
	r.Write("untracked.txt", "one\ntwo\n")
	r.Write("blob.bin", "\x00\x01\x02")
	facts := run(t, r, "diff").Facts.(DiffFacts)
	if len(facts.Files) != 3 {
		t.Fatalf("files = %+v", facts.Files)
	}
	if u := file(t, facts, "untracked.txt"); u.Change != "added" || !u.Untracked || u.Added != 2 {
		t.Errorf("untracked.txt = %+v", u)
	}
	if b := file(t, facts, "blob.bin"); !b.Binary {
		t.Errorf("blob.bin not marked binary: %+v", b)
	}
	if facts.Totals.Binary != 1 {
		t.Errorf("binary total = %d", facts.Totals.Binary)
	}
}

func TestDiffMarksTestFiles(t *testing.T) {
	r := seeded(t, map[string]string{".sdlc/config.json": goConfig, "core/x.go": "package core\n", "core/x_test.go": "package core\n"})
	r.Write("core/x.go", "package core\n\nvar A = 1\n")
	r.Write("core/x_test.go", "package core\n\nvar B = 1\n")
	facts := run(t, r, "diff").Facts.(DiffFacts)
	if !file(t, facts, "core/x_test.go").Test || file(t, facts, "core/x.go").Test {
		t.Errorf("test marking wrong: %+v", facts.Files)
	}
	if facts.Totals.TestFiles != 1 || !facts.TestPatternsConfigured {
		t.Errorf("totals = %+v configured = %v", facts.Totals, facts.TestPatternsConfigured)
	}
}

func TestDiffMissingBaseIsError(t *testing.T) {
	r := seeded(t, map[string]string{"a.go": "package a\n"})
	e := Run("diff", Options{Repo: r.Dir, Base: "nope"})
	if e.Status != envelope.Error || !strings.Contains(e.Reason, "nope") || e.ExitCode() != 1 {
		t.Fatalf("status %s reason %q", e.Status, e.Reason)
	}
}

func TestProtectedPathsHit(t *testing.T) {
	r := seeded(t, map[string]string{".sdlc/config.json": goConfig, ".github/workflows/ci.yml": "on: push\n", "a.go": "package a\n"})
	r.Write(".github/workflows/ci.yml", "on: pull_request\n")
	r.Write("a.go", "package a\n\nvar A = 1\n")
	e := run(t, r, "protected-paths")
	facts := e.Facts.(ProtectedFacts)
	if e.Status != envelope.OK || len(facts.Hits) != 1 {
		t.Fatalf("status %s hits %+v", e.Status, facts.Hits)
	}
	if h := facts.Hits[0]; h.Path != ".github/workflows/ci.yml" || h.Pattern != ".github/workflows/**" {
		t.Errorf("hit = %+v", h)
	}
}

func TestProtectedPathsRenamedAway(t *testing.T) {
	body := strings.Repeat("secret material line\n", 20)
	r := seeded(t, map[string]string{".sdlc/config.json": goConfig, "deploy/secrets/db.env": body})
	r.Git("mv", "deploy/secrets/db.env", "db.env")
	e := run(t, r, "protected-paths")
	facts := e.Facts.(ProtectedFacts)
	if len(facts.Hits) != 1 || facts.Hits[0].Path != "deploy/secrets/db.env" || facts.Hits[0].RenamedTo != "db.env" {
		t.Fatalf("hits = %+v", facts.Hits)
	}
}

func TestProtectedPathsSkippedWithoutPatterns(t *testing.T) {
	r := seeded(t, map[string]string{".sdlc/config.json": `{"schemaVersion":1}`})
	if e := run(t, r, "protected-paths"); e.Status != envelope.Skipped || e.Reason == "" || e.Facts != nil {
		t.Fatalf("no patterns: %+v", e)
	}
	bare := seeded(t, map[string]string{"a.go": "package a\n"})
	if e := run(t, bare, "protected-paths"); e.Status != envelope.Skipped || e.Reason == "" {
		t.Fatalf("no config: %+v", e)
	}
}

func TestInvalidConfigIsError(t *testing.T) {
	r := seeded(t, map[string]string{".sdlc/config.json": "{oops"})
	for _, name := range []string{"diff", "protected-paths", "checks"} {
		if e := run(t, r, name); e.Status != envelope.Error {
			t.Errorf("%s: status %s, want error", name, e.Status)
		}
	}
}

const goModBase = "module example.com/m\n\ngo 1.22\n\nrequire (\n\texample.com/a v1.0.0\n\texample.com/gone v0.3.0 // indirect\n)\n"

func TestDepsGoModule(t *testing.T) {
	r := seeded(t, map[string]string{"go.mod": goModBase})
	r.Write("go.mod", "module example.com/m\n\ngo 1.24\n\ntoolchain go1.24.1\n\nrequire (\n\texample.com/a v1.2.0\n\texample.com/new v0.1.0\n)\n")
	e := run(t, r, "deps")
	if e.Status != envelope.OK {
		t.Fatalf("status %s: %s", e.Status, e.Reason)
	}
	f := e.Facts.(DepsFacts)
	if len(f.Added) != 1 || f.Added[0].Module != "example.com/new" || f.Added[0].Version != "v0.1.0" || !f.Added[0].Direct {
		t.Errorf("added = %+v", f.Added)
	}
	if len(f.Changed) != 1 || f.Changed[0].Module != "example.com/a" || f.Changed[0].OldVersion != "v1.0.0" || f.Changed[0].NewVersion != "v1.2.0" {
		t.Errorf("changed = %+v", f.Changed)
	}
	if len(f.Removed) != 1 || f.Removed[0].Module != "example.com/gone" || f.Removed[0].Direct {
		t.Errorf("removed = %+v", f.Removed)
	}
	if len(f.Toolchain) != 2 || f.Toolchain[0].Old != "1.22" || f.Toolchain[0].New != "1.24" || f.Toolchain[1].New != "go1.24.1" {
		t.Errorf("toolchain = %+v", f.Toolchain)
	}
}

func TestDepsNewGoModCommitted(t *testing.T) {
	r := seeded(t, map[string]string{"a.txt": "x\n"})
	r.Write("svc/go.mod", goModBase)
	r.Commit("add module")
	e := Run("deps", Options{Repo: r.Dir, Base: "main", Head: "HEAD"})
	f := e.Facts.(DepsFacts)
	if e.Status != envelope.OK || len(f.Added) != 2 || f.Added[0].Manifest != "svc/go.mod" {
		t.Fatalf("status %s facts %+v", e.Status, f)
	}
}

func TestDepsUnparsedAndNone(t *testing.T) {
	r := seeded(t, map[string]string{"web/package.json": `{"name":"w"}` + "\n", "a.go": "package a\n"})
	r.Write("a.go", "package a\n\nvar A = 1\n")
	f := run(t, r, "deps").Facts.(DepsFacts)
	if len(f.Added)+len(f.Removed)+len(f.Changed)+len(f.Unparsed) != 0 {
		t.Fatalf("expected empty lists: %+v", f)
	}
	b, _ := json.Marshal(f)
	if strings.Contains(string(b), "null") {
		t.Errorf("empty lists must be [], got %s", b)
	}

	r.Write("web/package.json", `{"name":"w","dependencies":{"x":"1"}}`+"\n")
	f = run(t, r, "deps").Facts.(DepsFacts)
	if len(f.Unparsed) != 1 || f.Unparsed[0].Path != "web/package.json" {
		t.Fatalf("unparsed = %+v", f.Unparsed)
	}
}

func checksRepo(t *testing.T, checks string) *gittest.Repo {
	return seeded(t, map[string]string{".sdlc/config.json": `{"schemaVersion":1,"checks":` + checks + `}`})
}

func TestChecksPassFailAndNotConfigured(t *testing.T) {
	r := checksRepo(t, `{"build":"echo building","test":"echo boom >&2; exit 3"}`)
	e := run(t, r, "checks")
	if e.Status != envelope.OK || e.ExitCode() != 0 {
		t.Fatalf("a failing check must not fail the collector: %s %s", e.Status, e.Reason)
	}
	f := e.Facts.(ChecksFacts)
	build, test, lint := f.Checks[0], f.Checks[1], f.Checks[2]
	if !build.Passed || *build.ExitCode != 0 || !strings.Contains(build.OutputTail, "building") || build.Command != "echo building" {
		t.Errorf("build = %+v", build)
	}
	if test.Passed || *test.ExitCode != 3 || !strings.Contains(test.OutputTail, "boom") {
		t.Errorf("test = %+v", test)
	}
	if lint.Configured || lint.Passed || lint.Name != "lint" {
		t.Errorf("lint = %+v", lint)
	}
	if f.AllPassed {
		t.Error("allPassed should be false")
	}
}

func TestChecksRunInProjectDirectory(t *testing.T) {
	r := checksRepo(t, `{"test":"pwd"}`)
	f := run(t, r, "checks").Facts.(ChecksFacts)
	if got := strings.TrimSpace(f.Checks[1].OutputTail); got != r.Dir {
		t.Errorf("ran in %q, want %q", got, r.Dir)
	}
}

func TestChecksTimeout(t *testing.T) {
	r := checksRepo(t, `{"test":"sleep 30 & sleep 30"}`)
	start := time.Now()
	e := Checks(Options{Repo: r.Dir, CheckTimeout: 300 * time.Millisecond})
	if time.Since(start) > 10*time.Second {
		t.Fatal("timeout did not stop the command")
	}
	c := e.Facts.(ChecksFacts).Checks[1]
	if !c.TimedOut || c.Passed || c.ExitCode != nil {
		t.Errorf("check = %+v", c)
	}
}

func TestChecksSkipped(t *testing.T) {
	if e := run(t, seeded(t, map[string]string{"a": "b"}), "checks"); e.Status != envelope.Skipped || !strings.Contains(e.Reason, ".sdlc/config.json") {
		t.Errorf("no config: %+v", e)
	}
	if e := run(t, checksRepo(t, `{}`), "checks"); e.Status != envelope.Skipped {
		t.Errorf("no commands: %+v", e)
	}
}

func TestChecksOutputTailIsBounded(t *testing.T) {
	r := checksRepo(t, `{"test":"yes abcdefghij | head -c 50000; echo END"}`)
	c := run(t, r, "checks").Facts.(ChecksFacts).Checks[1]
	if len(c.OutputTail) > outputTailBytes || !c.OutputTruncated || !strings.HasSuffix(strings.TrimSpace(c.OutputTail), "END") {
		t.Errorf("tail len %d truncated %v", len(c.OutputTail), c.OutputTruncated)
	}
}

// --- openspec ---

// stubOpenSpec puts a fake openspec on PATH that replays recorded 2.1.1
// output. mode selects the scenario.
func stubOpenSpec(t *testing.T, mode string) {
	t.Helper()
	fixtures, err := filepath.Abs("../openspec/testdata")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := `#!/bin/sh
F="$STUB_FIXTURES"
case "$1" in
  --version) cat "$F/version.txt" ;;
  list)
    case "$STUB_MODE" in
      noroot) cat "$F/list_no_root.json"; exit 1 ;;
      garbage) echo "not json at all" ;;
      *) cat "$F/list.json" ;;
    esac ;;
  show) cat "$F/show.json" ;;
  status) cat "$F/status.json" ;;
  validate)
    case "$STUB_MODE" in
      valid) sed 's/add-plugin-skeleton-and-collectors/first-reconciliation/' "$F/validate_valid.json" ;;
      *) cat "$F/validate_invalid.json"; exit 1 ;;
    esac ;;
  *) echo "unexpected: $*" >&2; exit 64 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "openspec"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("STUB_FIXTURES", fixtures)
	t.Setenv("STUB_MODE", mode)
}

func TestOpenSpecBranchNamesChange(t *testing.T) {
	stubOpenSpec(t, "invalid")
	r := seeded(t, map[string]string{"a": "b"})
	r.Git("checkout", "-q", "-b", "change/first-reconciliation")
	e := run(t, r, "openspec")
	if e.Status != envelope.OK || e.ExitCode() != 0 {
		t.Fatalf("status %s: %s", e.Status, e.Reason)
	}
	f := e.Facts.(OpenSpecFacts)
	if f.Change == nil || f.Change.ID != "first-reconciliation" || f.Change.ResolvedFrom != "branch" {
		t.Fatalf("change = %+v", f.Change)
	}
	if f.CLIVersion != "2.1.1" || f.Change.Schema != "spec-driven" {
		t.Errorf("version %q schema %q", f.CLIVersion, f.Change.Schema)
	}
	if len(f.Artifacts) != 4 || f.Artifacts[0].ID != "proposal" || f.Artifacts[0].Status != "done" {
		t.Errorf("artifacts = %+v", f.Artifacts)
	}
	if f.Tasks.Total != 19 || f.Tasks.Completed != 0 {
		t.Errorf("tasks = %+v", f.Tasks)
	}
	total := 0
	for _, d := range f.Deltas {
		total += d.Added + d.Modified + d.Removed + d.Renamed
	}
	if *f.DeltaCount != 3 || total != 3 {
		t.Errorf("deltaCount %d, summed %d, deltas %+v", *f.DeltaCount, total, f.Deltas)
	}
	// Strict validation failed: recorded as facts and findings, exit 0.
	if f.Validation.Valid || f.Validation.IssueCount != 1 || len(e.Findings) != 1 {
		t.Fatalf("validation %+v findings %+v", f.Validation, e.Findings)
	}
	if fd := e.Findings[0]; fd.Level != "warning" || fd.Path != "adjudication/spec.md" || fd.Message == "" || fd.Source == "" {
		t.Errorf("finding = %+v", fd)
	}
}

func TestOpenSpecValidChange(t *testing.T) {
	stubOpenSpec(t, "valid")
	r := seeded(t, map[string]string{"a": "b"})
	e := Run("openspec", Options{Repo: r.Dir, Change: "first-reconciliation"})
	f := e.Facts.(OpenSpecFacts)
	if e.Status != envelope.OK || !f.Validation.Valid || len(e.Findings) != 0 || f.Change.ResolvedFrom != "flag" {
		t.Fatalf("status %s facts %+v findings %+v", e.Status, f, e.Findings)
	}
}

func TestOpenSpecNoMatchingChange(t *testing.T) {
	stubOpenSpec(t, "invalid")
	r := seeded(t, map[string]string{"a": "b"}) // branch "feature"
	e := run(t, r, "openspec")
	f := e.Facts.(OpenSpecFacts)
	if e.Status != envelope.OK || f.Change != nil || len(f.ActiveChanges) != 1 {
		t.Fatalf("status %s facts %+v", e.Status, f)
	}
	b, _ := json.Marshal(f)
	if !strings.Contains(string(b), `"change":null`) {
		t.Errorf("change should be null: %s", b)
	}
}

func TestOpenSpecUnknownFlagChange(t *testing.T) {
	stubOpenSpec(t, "invalid")
	r := seeded(t, map[string]string{"a": "b"})
	e := Run("openspec", Options{Repo: r.Dir, Change: "no-such-change"})
	if e.Status != envelope.Error || !strings.Contains(e.Reason, "no-such-change") {
		t.Fatalf("%+v", e)
	}
}

func TestOpenSpecNoRootIsSkipped(t *testing.T) {
	stubOpenSpec(t, "noroot")
	e := run(t, seeded(t, map[string]string{"a": "b"}), "openspec")
	if e.Status != envelope.Skipped || !strings.Contains(e.Reason, "no OpenSpec root") {
		t.Fatalf("%+v", e)
	}
}

func TestOpenSpecUnparseableOutputIsError(t *testing.T) {
	stubOpenSpec(t, "garbage")
	e := run(t, seeded(t, map[string]string{"a": "b"}), "openspec")
	if e.Status != envelope.Error || !strings.Contains(e.Reason, "unparseable") {
		t.Fatalf("%+v", e)
	}
}

func TestOpenSpecCLIMissingIsError(t *testing.T) {
	r := seeded(t, map[string]string{"a": "b"})
	t.Setenv("PATH", t.TempDir())
	e := OpenSpec(Options{Repo: r.Dir})
	if e.Status != envelope.Error || !strings.Contains(e.Reason, "OpenSpec CLI is missing") {
		t.Fatalf("%+v", e)
	}
}

// --- collect all ---

func TestAllIsolatesFailures(t *testing.T) {
	stubOpenSpec(t, "garbage")
	r := seeded(t, map[string]string{".sdlc/config.json": `{"schemaVersion":1,"protectedPaths":["x/**"],"checks":{"test":"true"}}`})
	all := RunAll(Options{Repo: r.Dir}, nil)
	if len(all.Collectors) != 5 {
		t.Fatalf("got %d envelopes", len(all.Collectors))
	}
	if all.Collectors["openspec"].Status != envelope.Error || all.ExitCode() != 1 {
		t.Errorf("openspec %s, exit %d", all.Collectors["openspec"].Status, all.ExitCode())
	}
	for _, n := range []string{"diff", "protected-paths", "deps", "checks"} {
		if s := all.Collectors[n].Status; s != envelope.OK {
			t.Errorf("%s: status %s (%s)", n, s, all.Collectors[n].Reason)
		}
	}
	if a, b := all.Collectors["diff"].Range, all.Collectors["deps"].Range; a == nil || b == nil || *a != *b {
		t.Errorf("collectors did not share one range: %+v %+v", a, b)
	}
}

func TestAllSkip(t *testing.T) {
	stubOpenSpec(t, "noroot")
	r := checksRepo(t, `{"test":"exit 1"}`)
	all := RunAll(Options{Repo: r.Dir}, map[string]bool{"checks": true})
	c := all.Collectors["checks"]
	if c.Status != envelope.Skipped || !strings.Contains(c.Reason, "--skip") {
		t.Fatalf("checks = %+v", c)
	}
	if all.ExitCode() != 0 {
		t.Errorf("exit %d, want 0 (skipped collectors are healthy)", all.ExitCode())
	}
}

func TestAllBadBaseStillRunsUnrangedCollectors(t *testing.T) {
	stubOpenSpec(t, "noroot")
	r := checksRepo(t, `{"test":"true"}`)
	all := RunAll(Options{Repo: r.Dir, Base: "nope"}, nil)
	if all.Collectors["diff"].Status != envelope.Error || all.Collectors["checks"].Status != envelope.OK {
		t.Fatalf("diff %s checks %s", all.Collectors["diff"].Status, all.Collectors["checks"].Status)
	}
}
