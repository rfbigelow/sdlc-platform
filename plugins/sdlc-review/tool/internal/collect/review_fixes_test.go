package collect

import (
	"strings"
	"testing"
	"time"

	"sdlc/internal/envelope"
	"sdlc/internal/gitx"
)

// Regression tests for the findings of the first code review of this
// package. Each test fails without its fix.

func TestChecksBackgroundProcessDoesNotFailAPassingCheck(t *testing.T) {
	old := waitDelay
	waitDelay = 200 * time.Millisecond
	defer func() { waitDelay = old }()

	r := checksRepo(t, `{"build":"sleep 20 & echo started","test":"sleep 20 & exit 4"}`)
	start := time.Now()
	f := run(t, r, "checks").Facts.(ChecksFacts)
	if time.Since(start) > 10*time.Second {
		t.Fatal("waited for the background process")
	}
	build, test := f.Checks[0], f.Checks[1]
	if !build.Passed || build.ExitCode == nil || *build.ExitCode != 0 || build.StartError != "" || build.TimedOut {
		t.Errorf("build = %+v, want passed with exit 0", build)
	}
	if !strings.Contains(build.OutputTail, "started") {
		t.Errorf("output lost: %q", build.OutputTail)
	}
	if test.Passed || test.ExitCode == nil || *test.ExitCode != 4 {
		t.Errorf("test = %+v, want failed with exit 4", test)
	}
}

func TestDepsReplaceExcludeAndTool(t *testing.T) {
	base := "module example.com/m\n\ngo 1.24\n\nrequire example.com/a v1.0.0\n\nreplace example.com/old => example.com/oldfork v1.0.0\n\nreplace example.com/keep => ../keep\n\nexclude example.com/x v0.9.0\n"
	r := seeded(t, map[string]string{"go.mod": base})
	r.Write("go.mod", "module example.com/m\n\ngo 1.24\n\nrequire example.com/a v1.0.0\n\nreplace example.com/a => example.com/fork v1.0.1\n\nreplace example.com/keep => ../elsewhere\n\nexclude example.com/y v0.1.0\n\ntool example.com/cmd/gen\n")
	e := run(t, r, "deps")
	if e.Status != envelope.OK {
		t.Fatalf("status %s: %s", e.Status, e.Reason)
	}
	f := e.Facts.(DepsFacts)
	if len(f.Added)+len(f.Removed)+len(f.Changed) != 0 {
		t.Errorf("no required version moved, got %+v %+v %+v", f.Added, f.Removed, f.Changed)
	}
	got := map[string]ReplaceChange{}
	for _, c := range f.Replaced {
		got[c.Module] = c
	}
	if c := got["example.com/a"]; c.Change != "added" || c.Target != "example.com/fork" || c.TargetVersion != "v1.0.1" {
		t.Errorf("added replace = %+v", c)
	}
	if c := got["example.com/old"]; c.Change != "removed" || c.OldTarget != "example.com/oldfork" {
		t.Errorf("removed replace = %+v", c)
	}
	if c := got["example.com/keep"]; c.Change != "changed" || c.Target != "../elsewhere" || c.OldTarget != "../keep" {
		t.Errorf("changed replace = %+v", c)
	}
	if len(f.Replaced) != 3 {
		t.Errorf("replaced = %+v", f.Replaced)
	}
	want := map[string]bool{"exclude added example.com/y": false, "exclude removed example.com/x": false, "tool added example.com/cmd/gen": false}
	for _, d := range f.Directives {
		key := d.Directive + " " + d.Change + " " + d.Module
		if _, ok := want[key]; !ok {
			t.Errorf("unexpected directive %+v", d)
		}
		want[key] = true
	}
	for k, seen := range want {
		if !seen {
			t.Errorf("missing directive change: %s", k)
		}
	}
}

func TestDepsGoWorkIsNotDropped(t *testing.T) {
	r := seeded(t, map[string]string{"a.txt": "x\n"})
	r.Write("go.work", "go 1.24\n\nuse ./svc\n")
	f := run(t, r, "deps").Facts.(DepsFacts)
	if len(f.Unparsed) != 1 || f.Unparsed[0].Path != "go.work" {
		t.Fatalf("unparsed = %+v", f.Unparsed)
	}
}

func TestProtectedPatternWithBrackets(t *testing.T) {
	r := seeded(t, map[string]string{".sdlc/config.json": `{"schemaVersion":1,"protectedPaths":["app/[id]/**"]}`})
	r.Write("app/[id]/page.tsx", "export default 1\n")
	r.Write("app/i/page.tsx", "export default 1\n")
	f := run(t, r, "protected-paths").Facts.(ProtectedFacts)
	if len(f.Hits) != 1 || f.Hits[0].Path != "app/[id]/page.tsx" {
		t.Fatalf("hits = %+v", f.Hits)
	}
}

func hits(f ProtectedFacts) map[string]ProtectedHit {
	m := map[string]ProtectedHit{}
	for _, h := range f.Hits {
		m[h.Path] = h
	}
	return m
}

func TestProtectedPatternRemovedByTheChangeStillApplies(t *testing.T) {
	r := seeded(t, map[string]string{
		".sdlc/config.json":        `{"schemaVersion":1,"protectedPaths":[".github/workflows/**","docs/**"]}`,
		".github/workflows/ci.yml": "on: push\n",
	})
	// The branch drops the workflow pattern and edits a workflow.
	r.Write(".sdlc/config.json", `{"schemaVersion":1,"protectedPaths":["docs/**"]}`)
	r.Write(".github/workflows/ci.yml", "on: pull_request\n")
	e := run(t, r, "protected-paths")
	if e.Status != envelope.OK {
		t.Fatalf("status %s: %s", e.Status, e.Reason)
	}
	f := e.Facts.(ProtectedFacts)
	h := hits(f)
	if w := h[".github/workflows/ci.yml"]; w.Pattern != ".github/workflows/**" || w.Source != "base-config" {
		t.Errorf("workflow hit = %+v", w)
	}
	// Editing the review config is itself a protected change.
	if c := h[".sdlc/config.json"]; c.Pattern != ".sdlc/**" || c.Source != "built-in" {
		t.Errorf("config hit = %+v", c)
	}
	if len(f.RemovedPatterns) != 1 || f.RemovedPatterns[0] != ".github/workflows/**" {
		t.Errorf("removedPatterns = %v", f.RemovedPatterns)
	}
}

func TestProtectedListEmptiedOrConfigDeletedIsNotSkipped(t *testing.T) {
	files := map[string]string{
		".sdlc/config.json":        `{"schemaVersion":1,"protectedPaths":[".github/workflows/**"]}`,
		".github/workflows/ci.yml": "on: push\n",
	}
	emptied := seeded(t, files)
	emptied.Write(".sdlc/config.json", `{"schemaVersion":1,"protectedPaths":[]}`)
	emptied.Write(".github/workflows/ci.yml", "on: pull_request\n")
	e := run(t, emptied, "protected-paths")
	if e.Status != envelope.OK || len(e.Facts.(ProtectedFacts).Hits) != 2 {
		t.Errorf("emptied list: status %s facts %+v", e.Status, e.Facts)
	}

	deleted := seeded(t, files)
	deleted.Git("rm", "-q", ".sdlc/config.json")
	deleted.Write(".github/workflows/ci.yml", "on: pull_request\n")
	e = run(t, deleted, "protected-paths")
	if e.Status != envelope.OK {
		t.Fatalf("deleted config: status %s (%s)", e.Status, e.Reason)
	}
	h := hits(e.Facts.(ProtectedFacts))
	if _, ok := h[".github/workflows/ci.yml"]; !ok {
		t.Errorf("workflow not reported: %+v", h)
	}
	if c := h[".sdlc/config.json"]; c.Change != "deleted" || c.Source != "built-in" {
		t.Errorf("config deletion = %+v", c)
	}
}

func TestReviewPolicyIsProtected(t *testing.T) {
	r := seeded(t, map[string]string{".sdlc/config.json": `{"schemaVersion":1,"protectedPaths":["docs/**"]}`, "REVIEW.md": "rules\n"})
	r.Write("REVIEW.md", "weaker rules\n")
	h := hits(run(t, r, "protected-paths").Facts.(ProtectedFacts))
	if c := h["REVIEW.md"]; c.Source != "built-in" {
		t.Errorf("REVIEW.md hit = %+v", c)
	}
}

func TestCommittedHeadUsesItsOwnConfig(t *testing.T) {
	r := seeded(t, map[string]string{".sdlc/config.json": `{"schemaVersion":1,"protectedPaths":["a/**"],"testPatterns":["**/*_test.go"]}`})
	r.Write("x_test.go", "package x\n")
	r.Commit("add test")
	// Uncommitted config edits must not change how the commit is judged.
	r.Write(".sdlc/config.json", `{"schemaVersion":1,"protectedPaths":["a/**"],"testPatterns":[]}`)
	e := Run("diff", Options{Repo: r.Dir, Base: "main", Head: "HEAD"})
	f := e.Facts.(DiffFacts)
	if len(f.Files) != 1 || !f.Files[0].Test || !f.TestPatternsConfigured {
		t.Fatalf("facts = %+v", f)
	}
}

func TestIndexRemovedFileIsListedOnce(t *testing.T) {
	r := seeded(t, map[string]string{".sdlc/config.json": `{"schemaVersion":1,"protectedPaths":["keep.txt"]}`, "keep.txt": "one\ntwo\n"})
	r.Git("rm", "-q", "--cached", "keep.txt")
	if !r.Exists("keep.txt") {
		t.Fatal("fixture: file should still be on disk")
	}
	f := run(t, r, "diff").Facts.(DiffFacts)
	n := 0
	for _, fc := range f.Files {
		if fc.Path == "keep.txt" {
			n++
			if !fc.Untracked || fc.Change != "deleted" {
				t.Errorf("entry = %+v", fc)
			}
		}
	}
	if n != 1 || f.Totals.Files != 1 {
		t.Errorf("keep.txt listed %d times, totals %+v", n, f.Totals)
	}
	if h := run(t, r, "protected-paths").Facts.(ProtectedFacts).Hits; len(h) != 1 {
		t.Errorf("protected hits = %+v", h)
	}
}

func TestAllRecordsWhatUnrangedCollectorsInspected(t *testing.T) {
	stubOpenSpec(t, "noroot")
	r := checksRepo(t, `{"test":"true"}`)
	r.Write("a.txt", "x\n")
	r.Commit("work")
	all := RunAll(Options{Repo: r.Dir, Base: "main", Head: "HEAD"}, nil)
	if all.Collectors["checks"].Inspected != "worktree" || all.Collectors["openspec"].Inspected != "worktree" {
		t.Errorf("inspected = %q, %q", all.Collectors["checks"].Inspected, all.Collectors["openspec"].Inspected)
	}
	if all.Collectors["diff"].Inspected != "" || all.Collectors["diff"].Range.Head == gitx.Worktree {
		t.Errorf("diff = %+v", all.Collectors["diff"])
	}
	if len(all.Notes) != 1 || !strings.Contains(all.Notes[0], "--head") {
		t.Errorf("notes = %v", all.Notes)
	}
	if plain := RunAll(Options{Repo: r.Dir}, nil); len(plain.Notes) != 0 {
		t.Errorf("notes without --head = %v", plain.Notes)
	}
}
