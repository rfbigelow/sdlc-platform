package gitx

import (
	"path/filepath"
	"strings"
	"testing"

	"sdlc/internal/gittest"
)

func TestResolveRangeDefaultsWithoutRemote(t *testing.T) {
	r := gittest.New(t)
	r.Write("a.txt", "one\n")
	base := r.Commit("init")
	r.Git("checkout", "-q", "-b", "feature")
	r.Write("b.txt", "two\n")
	r.Commit("feature work")

	rng, err := ResolveRange(r.Dir, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if rng.BaseRef != "main" || rng.Base != base || rng.MergeBase != base || !rng.IsWorktree() {
		t.Errorf("unexpected range: %+v", rng)
	}
}

func TestResolveRangeUsesRemoteDefaultBranch(t *testing.T) {
	origin := gittest.New(t)
	origin.Write("a.txt", "one\n")
	origin.Commit("init")
	clone := gittest.New(t)
	clone.Git("remote", "add", "origin", origin.Dir)
	clone.Git("fetch", "-q", "origin")
	clone.Git("remote", "set-head", "origin", "main")
	clone.Git("checkout", "-q", "-b", "work", "origin/main")

	base, err := DefaultBase(clone.Dir)
	if err != nil || base != "origin/main" {
		t.Fatalf("DefaultBase = %q, %v; want origin/main", base, err)
	}
}

func TestResolveRangeMissingBase(t *testing.T) {
	r := gittest.New(t)
	r.Write("a.txt", "one\n")
	r.Commit("init")
	_, err := ResolveRange(r.Dir, "no-such-ref", "")
	if err == nil || !strings.Contains(err.Error(), "no-such-ref") {
		t.Fatalf("err = %v, want one naming the ref", err)
	}
}

func TestResolveRangeNoDefaultBranch(t *testing.T) {
	r := gittest.New(t)
	r.Git("checkout", "-q", "-b", "trunk")
	r.Write("a.txt", "one\n")
	r.Commit("init")
	if _, err := ResolveRange(r.Dir, "", ""); err == nil || !strings.Contains(err.Error(), "--base") {
		t.Fatalf("err = %v, want a hint to pass --base", err)
	}
}

func TestResolveRangeCommittedHead(t *testing.T) {
	r := gittest.New(t)
	r.Write("a.txt", "one\n")
	base := r.Commit("init")
	r.Git("checkout", "-q", "-b", "feature")
	r.Write("b.txt", "two\n")
	head := r.Commit("feature work")
	r.Write("c.txt", "uncommitted\n")

	rng, err := ResolveRange(r.Dir, "main", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if rng.Head != head || rng.MergeBase != base {
		t.Errorf("unexpected range: %+v", rng)
	}
	files, err := ChangedFiles(r.Dir, rng)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "b.txt" {
		t.Errorf("files = %+v, want only b.txt", files)
	}
}

func TestTopLevelOutsideRepo(t *testing.T) {
	_, err := TopLevel(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "is not inside a git repository") {
		t.Fatalf("err = %v", err)
	}
}

// Other failures must not be reported as "not inside a git repository".
func TestTopLevelReportsOtherFailuresInGitsWords(t *testing.T) {
	_, err := TopLevel(filepath.Join(t.TempDir(), "does-not-exist"))
	if err == nil || strings.Contains(err.Error(), "is not inside a git repository") {
		t.Fatalf("err = %v, want the underlying failure", err)
	}
}

// With no origin/HEAD, the remote's main must win over a stale local main.
func TestDefaultBasePrefersRemoteMainOverStaleLocalMain(t *testing.T) {
	origin := gittest.New(t)
	origin.Write("a.txt", "one\n")
	origin.Commit("A")
	clone := gittest.New(t)
	clone.Git("remote", "add", "origin", origin.Dir)
	clone.Git("fetch", "-q", "origin")
	clone.Git("reset", "-q", "--hard", "origin/main") // local main at A

	origin.Write("b.txt", "merged by someone else\n")
	upstream := origin.Commit("B")
	clone.Git("fetch", "-q", "origin")
	clone.Git("checkout", "-q", "-b", "feature", "origin/main")
	clone.Write("c.txt", "mine\n")
	// Newer git sets origin/HEAD on fetch; remove it to get the state of a
	// repository made with "git init" and "git remote add".
	clone.Git("remote", "set-head", "origin", "--delete")

	base, err := DefaultBase(clone.Dir)
	if err != nil || base != "origin/main" {
		t.Fatalf("DefaultBase = %q, %v; want origin/main", base, err)
	}
	rng, err := ResolveRange(clone.Dir, "", "")
	if err != nil || rng.MergeBase != upstream {
		t.Fatalf("merge base = %s, want %s (%v)", rng.MergeBase, upstream, err)
	}
	files, _ := ChangedFiles(clone.Dir, rng)
	if len(files) != 1 || files[0].Path != "c.txt" {
		t.Errorf("files = %+v, want only this branch's c.txt", files)
	}
}
