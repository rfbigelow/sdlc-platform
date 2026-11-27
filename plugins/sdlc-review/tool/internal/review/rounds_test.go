package review

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"sdlc/internal/config"
	"sdlc/internal/gittest"
	"sdlc/internal/openspectest"
)

// validated prepares a run after prev ("" for a first review) and
// validates it, so that it can be named by a later --after.
func validated(t *testing.T, r *gittest.Repo, prev *Manifest) *Manifest {
	t.Helper()
	o := PrepareOptions{Repo: r.Dir, PluginRoot: pluginRoot, Reviewers: []string{"conformance"}, SkipChecks: true}
	if prev != nil {
		o.After = prev.RunDir
	}
	m, err := Prepare(o)
	if err != nil {
		t.Fatal(err)
	}
	writeDoc(t, m, "conformance", strings.ReplaceAll(named("conformance"), `"complete"`, `"not-applicable","reason":"No change."`))
	if _, err := Validate(m.RunDir); err != nil {
		t.Fatal(err)
	}
	return m
}

func runDirs(t *testing.T, r *gittest.Repo) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(r.Dir, ".review/runs"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return len(entries)
}

func TestReviewedTreeEqualsTheTreeOfALaterCommit(t *testing.T) {
	r := project(t)
	openspectest.Stub(t, r.Dir, "add-store")
	// Some changes staged, one staged then edited again, the rest not;
	// an ignored file and a deletion besides.
	r.Write(".gitignore", ".review/\n*.log\n")
	r.Write("debug.log", "ignored\n")
	r.Write("gone.go", "package store\n")
	r.Commit("more base")
	os.Remove(filepath.Join(r.Dir, "gone.go"))
	r.Git("add", "store/store.go")
	r.Write("store/store.go", "package store\n\nfunc Append() error { return nil } // again\n")
	before := r.Git("status", "--porcelain")

	m := prepare(t, r)
	if after := r.Git("status", "--porcelain"); after != before {
		t.Errorf("git status changed:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if r.Exists(filepath.Join(".review/runs", m.RunID, "index.tmp")) {
		t.Error("the temporary index was left in the run directory")
	}
	if loaded, _ := LoadManifest(m.RunDir); loaded == nil || loaded.ReviewedTree != m.ReviewedTree {
		t.Errorf("the manifest on disk does not carry the reviewed tree")
	}

	// A second bundle of the same state records the same tree.
	if again := prepare(t, r); again.ReviewedTree != m.ReviewedTree {
		t.Errorf("same state, different trees: %s and %s", m.ReviewedTree, again.ReviewedTree)
	}
	// After an edit it differs.
	r.Write("store/new.go", "package store\n\nfunc New() {}\n\nfunc Newer() {}\n")
	edited := prepare(t, r)
	if edited.ReviewedTree == m.ReviewedTree {
		t.Error("an edit did not change the reviewed tree")
	}

	r.Commit("everything, as it stood")
	if tree := r.Git("rev-parse", "HEAD^{tree}"); tree != edited.ReviewedTree {
		t.Errorf("reviewed tree %s, committed tree %s", edited.ReviewedTree, tree)
	}
	if strings.Contains(r.Git("ls-tree", "-r", "--name-only", "HEAD"), "debug.log") {
		t.Error("fixture: the ignored file was committed")
	}
}

func TestReviewedTreeLeavesOutAnUnignoredReviewDirectory(t *testing.T) {
	r := project(t)
	r.Write(".gitignore", "")
	openspectest.Stub(t, r.Dir, "add-store")
	first := prepare(t, r)
	// The first run's own directory is now in the working tree.
	if second := prepare(t, r); second.ReviewedTree != first.ReviewedTree {
		t.Error("run output changed the reviewed tree")
	}
}

func TestRoundsAreLinkedAndCapped(t *testing.T) {
	r := project(t)
	openspectest.Stub(t, r.Dir, "add-store")
	one := validated(t, r, nil)
	if one.Round != 1 || one.PreviousRun != nil || one.TestsEditedSincePrevious != nil {
		t.Errorf("round 1: round %d, previous %v, tests %v", one.Round, one.PreviousRun, one.TestsEditedSincePrevious)
	}
	two := validated(t, r, one)
	if two.Round != 2 || two.PreviousRun == nil || *two.PreviousRun != one.RunID {
		t.Errorf("round 2: round %d, previous %v", two.Round, two.PreviousRun)
	}
	three := validated(t, r, two)
	if three.Round != 3 || *three.PreviousRun != two.RunID {
		t.Errorf("round 3: round %d, previous %v", three.Round, three.PreviousRun)
	}

	n := runDirs(t, r)
	_, err := Prepare(PrepareOptions{Repo: r.Dir, PluginRoot: pluginRoot, SkipChecks: true, After: three.RunDir})
	if !errors.Is(err, ErrRoundCap) || !strings.Contains(err.Error(), "fix-round cap reached") || !strings.Contains(err.Error(), "owner") {
		t.Errorf("fourth round: %v", err)
	}
	if runDirs(t, r) != n {
		t.Error("the refused round left a run directory")
	}
	// The cap is on the chain, not on the project: a fresh review starts over.
	if fresh := prepare(t, r); fresh.Round != 1 {
		t.Errorf("unlinked run is round %d", fresh.Round)
	}
}

func TestAfterRejectsARunThatCannotBeFollowed(t *testing.T) {
	r := project(t)
	openspectest.Stub(t, r.Dir, "add-store")
	unvalidated := prepare(t, r)
	other := project(t)
	foreign := validated(t, other, nil)

	n := runDirs(t, r)
	for name, tc := range map[string]struct{ after, want string }{
		"not validated":      {unvalidated.RunDir, "has not been validated"},
		"another repository": {foreign.RunDir, "another repository"},
		"not a run":          {t.TempDir(), "not a review run directory"},
	} {
		_, err := Prepare(PrepareOptions{Repo: r.Dir, PluginRoot: pluginRoot, SkipChecks: true, After: tc.after})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if runDirs(t, r) != n {
		t.Error("a rejected --after left a run directory")
	}
}

// A run prepared by plugin 0.2.0 records no round and no reviewed tree.
// "packet render" refuses it, so a chain may not start from it either.
func TestAfterRejectsARunThatRecordsNoRound(t *testing.T) {
	r := project(t)
	openspectest.Stub(t, r.Dir, "add-store")
	old := validated(t, r, nil)
	path := filepath.Join(old.RunDir, ManifestFile)
	var m map[string]any
	if err := json.Unmarshal([]byte(r.Read(filepath.Join(".review/runs", old.RunID, ManifestFile))), &m); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"round", "previousRun", "testsEditedSincePrevious", "reviewedTree"} {
		delete(m, field)
	}
	data, _ := json.Marshal(m)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	n := runDirs(t, r)
	_, err := Prepare(PrepareOptions{Repo: r.Dir, PluginRoot: pluginRoot, SkipChecks: true, After: old.RunDir})
	if err == nil || !strings.Contains(err.Error(), "records no round") || !strings.Contains(err.Error(), "without --after") {
		t.Errorf("err = %v", err)
	}
	if runDirs(t, r) != n {
		t.Error("the rejected --after left a run directory")
	}
}

func TestTestsEditedSincePreviousRound(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(r *gittest.Repo)
		want []string
	}{
		"test edited":  {func(r *gittest.Repo) { r.Write("store/store_test.go", "package store\n\n// weakened\n") }, []string{"store/store_test.go"}},
		"test added":   {func(r *gittest.Repo) { r.Write("store/more_test.go", "package store\n") }, []string{"store/more_test.go"}},
		"test deleted": {func(r *gittest.Repo) { os.Remove(filepath.Join(r.Dir, "store/store_test.go")) }, []string{"store/store_test.go"}},
		"only code":    {func(r *gittest.Repo) { r.Write("store/new.go", "package store\n\nfunc New() int { return 1 }\n") }, []string{}},
		// A commit between rounds does not hide or invent an edit.
		"committed between rounds": {func(r *gittest.Repo) {
			r.Commit("round 1 as reviewed")
			r.Write("store/store_test.go", "package store\n\n// changed after the commit\n")
		}, []string{"store/store_test.go"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := project(t)
			openspectest.Stub(t, r.Dir, "add-store")
			one := validated(t, r, nil)
			tc.edit(r)
			two := validated(t, r, one)
			if two.TestsEditedSincePrevious == nil || !reflect.DeepEqual(two.TestsEditedSincePrevious, tc.want) {
				t.Errorf("tests edited = %#v, want %#v", two.TestsEditedSincePrevious, tc.want)
			}
		})
	}
}

func TestTestsEditedIsNullWithoutTestPatterns(t *testing.T) {
	for name, config := range map[string]string{
		"no patterns": `{"schemaVersion":1}`,
		"no config":   "",
	} {
		t.Run(name, func(t *testing.T) {
			r := project(t)
			if config == "" {
				if err := os.Remove(filepath.Join(r.Dir, ".sdlc/config.json")); err != nil {
					t.Fatal(err)
				}
			} else {
				r.Write(".sdlc/config.json", config)
			}
			openspectest.Stub(t, r.Dir, "add-store")
			one := validated(t, r, nil)
			r.Write("store/store_test.go", "package store\n\n// edited\n")
			two := validated(t, r, one)
			if two.TestsEditedSincePrevious != nil {
				t.Errorf("tests edited = %v, want null", two.TestsEditedSincePrevious)
			}
			notes := strings.Join(two.Notes, "\n")
			if !strings.Contains(notes, "no test patterns") || strings.Contains(notes, "could not be loaded") {
				t.Errorf("notes do not say why: %v", two.Notes)
			}
			if !strings.Contains(r.Read(filepath.Join(".review/runs", two.RunID, ManifestFile)), `"testsEditedSincePrevious": null`) {
				t.Error("the manifest does not record null")
			}
		})
	}
}

// A config that is there and broken is a fault to report, not an absence
// of test patterns.
func TestTestsEditedNoteNamesAConfigThatCannotBeLoaded(t *testing.T) {
	_, err := config.Parse([]byte(`{"schemaVersion":1,`))
	if err == nil {
		t.Fatal("the test's config is valid")
	}
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, filepath.Dir(config.RelPath)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, config.RelPath), []byte(`{"schemaVersion":1,`), 0o644); err != nil {
		t.Fatal(err)
	}
	edited, note := testsEdited(repo, "a", "b")
	if edited != nil {
		t.Errorf("tests edited = %v, want null", edited)
	}
	for _, want := range []string{"could not be loaded", config.RelPath, err.Error()} {
		if !strings.Contains(note, want) {
			t.Errorf("the note lacks %q: %s", want, note)
		}
	}
	if strings.Contains(note, "no test patterns") {
		t.Errorf("the note blames missing patterns: %s", note)
	}
}
