package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"sdlc/internal/gittest"
)

// reviewed prepares a run of one reviewer in r, after the run named by
// after when that is not "", writes a valid document and validates it. It
// returns the run's ID and directory.
func reviewed(t *testing.T, r *gittest.Repo, after string) (id, dir string) {
	t.Helper()
	args := []string{"review", "prepare", "--repo", r.Dir, "--skip-checks", "--reviewers", "correctness"}
	if after != "" {
		args = append(args, "--after", after)
	}
	code, out, errOut := run(t, args...)
	if code != 0 {
		t.Fatalf("prepare: exit %d: %s", code, errOut)
	}
	var m struct {
		RunID  string `json:"runId"`
		RunDir string `json:"runDir"`
	}
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	r.Write(".review/runs/"+m.RunID+"/findings/correctness.json",
		`{"schemaVersion":1,"reviewer":"correctness","runId":"`+m.RunID+`","status":"complete","summary":"Nothing.","findings":[],"couldNotVerify":[]}`)
	if code, out, _ := run(t, "findings", "validate", "--run", m.RunDir); code != 0 {
		t.Fatalf("validate: exit %d: %s", code, out)
	}
	return m.RunID, m.RunDir
}

func manifestField(t *testing.T, dir, field string) any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m[field]
}

func countRuns(t *testing.T, r *gittest.Repo) int {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(r.Dir, ".review", "runs"))
	return len(entries)
}

func TestPacketUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"packet"},
		{"packet", "show"},
		{"packet", "render"},
		{"packet", "render", "--run", "x", "extra"},
		{"packet", "check", "HEAD", "main"},
		{"packet", "check", "--run", "x"},
		{"packet", "check", "--bogus"},
	} {
		if code, _, _ := run(t, args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}

func TestReviewPrepareAfterLinksRoundsAndStopsAtTheCap(t *testing.T) {
	r := reviewProject(t)
	r.Write("a.go", "package a\n\nfunc A() {}\n")
	id1, dir1 := reviewed(t, r, "")
	if manifestField(t, dir1, "round") != 1.0 || manifestField(t, dir1, "previousRun") != nil {
		t.Errorf("round 1 manifest: round %v, previous %v", manifestField(t, dir1, "round"), manifestField(t, dir1, "previousRun"))
	}
	// By run ID, then by directory.
	id2, dir2 := reviewed(t, r, id1)
	if manifestField(t, dir2, "round") != 2.0 || manifestField(t, dir2, "previousRun") != id1 {
		t.Errorf("round 2 manifest: round %v, previous %v", manifestField(t, dir2, "round"), manifestField(t, dir2, "previousRun"))
	}
	id3, dir3 := reviewed(t, r, dir2)
	if manifestField(t, dir3, "round") != 3.0 || manifestField(t, dir3, "previousRun") != id2 {
		t.Errorf("round 3 manifest: round %v, previous %v", manifestField(t, dir3, "round"), manifestField(t, dir3, "previousRun"))
	}

	n := countRuns(t, r)
	code, out, errOut := run(t, "review", "prepare", "--repo", r.Dir, "--skip-checks", "--after", id3)
	if code != 1 || out != "" || !strings.Contains(errOut, "fix-round cap reached (2 fix rounds); hand the change to the owner") {
		t.Errorf("fourth round: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if countRuns(t, r) != n {
		t.Error("the refused round left a run directory")
	}
}

func TestReviewPrepareAfterRejections(t *testing.T) {
	r := reviewProject(t)
	r.Write("a.go", "package a\n\nfunc A() {}\n")
	code, out, errOut := run(t, "review", "prepare", "--repo", r.Dir, "--skip-checks")
	if code != 0 {
		t.Fatalf("prepare: exit %d: %s", code, errOut)
	}
	var unvalidated struct {
		RunID string `json:"runId"`
	}
	json.Unmarshal([]byte(out), &unvalidated)

	other := reviewProject(t)
	other.Write("a.go", "package a\n\nfunc B() {}\n")
	_, foreignDir := reviewed(t, other, "")

	n := countRuns(t, r)
	for name, tc := range map[string]struct{ after, want string }{
		"not validated":      {unvalidated.RunID, "has not been validated"},
		"another repository": {foreignDir, "another repository"},
		"no such run":        {"20260101T000000Z-abcdef0", "not a review run directory"},
	} {
		code, out, errOut := run(t, "review", "prepare", "--repo", r.Dir, "--skip-checks", "--after", tc.after)
		if code != 1 || out != "" || !strings.Contains(errOut, tc.want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out, errOut)
		}
	}
	if countRuns(t, r) != n {
		t.Error("a rejected --after left a run directory")
	}
}

func packetFiles(r *gittest.Repo, id string) []string {
	return []string{
		".review/runs/" + id + "/packet.md", ".review/runs/" + id + "/packet.json",
		".review/packet.md", ".review/packet.json",
	}
}

func TestPacketRender(t *testing.T) {
	r := reviewProject(t)
	r.Write("a.go", "package a\n\nfunc A() {}\n")
	id, dir := reviewed(t, r, "")
	code, out, errOut := run(t, "packet", "render", "--run", dir)
	if code != 0 {
		t.Fatalf("render: exit %d: %s", code, errOut)
	}
	first := map[string]string{}
	for _, p := range packetFiles(r, id) {
		if !r.Exists(p) {
			t.Fatalf("%s was not written", p)
		}
		first[p] = r.Read(p)
	}
	md := first[".review/packet.md"]
	if out != md || md != first[".review/runs/"+id+"/packet.md"] || first[".review/packet.json"] != first[".review/runs/"+id+"/packet.json"] {
		t.Error("the printed packet, the run's copy and the top-level copy differ")
	}
	for _, want := range []string{"(local, advisory)", "**Outcome:** clean", "**Round:** 1 of 3", "**Reviewers:** correctness", "Not reviewed: decision-detector, conformance, security.", "Files: 1 (+2 −0"} {
		if !strings.Contains(md, want) {
			t.Errorf("packet lacks %q:\n%s", want, md)
		}
	}
	tree := manifestField(t, dir, "reviewedTree").(string)
	if len(tree) != 40 || !strings.Contains(first[".review/packet.json"], `"reviewedTree": "`+tree+`"`) {
		t.Errorf("packet.json does not carry the reviewed tree %q", tree)
	}

	// Rendered twice, byte for byte the same.
	if code, _, _ := run(t, "packet", "render", "--run", dir); code != 0 {
		t.Fatal("second render failed")
	}
	for p, want := range first {
		if r.Read(p) != want {
			t.Errorf("%s changed between two renders", p)
		}
	}
	// Rendering writes nothing git can see and does not move the tree.
	if out := r.Git("status", "--porcelain", "--", ".review"); out != "" {
		t.Errorf("packet output is visible to git: %q", out)
	}
}

func TestPacketRenderRefusesAnUnvalidatedRun(t *testing.T) {
	r := reviewProject(t)
	r.Write("a.go", "package a\n\nfunc A() {}\n")
	_, out, _ := run(t, "review", "prepare", "--repo", r.Dir, "--skip-checks", "--reviewers", "correctness")
	var m struct{ RunID, RunDir string }
	json.Unmarshal([]byte(out), &m)
	code, out, errOut := run(t, "packet", "render", "--run", m.RunDir)
	if code != 1 || out != "" || !strings.Contains(errOut, "has not been validated") || !strings.Contains(errOut, "findings validate") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	for _, p := range packetFiles(r, m.RunID) {
		if r.Exists(p) {
			t.Errorf("%s was written for an unvalidated run", p)
		}
	}
}

func TestPacketRenderRefusesWhenTheTreeChangedDuringReview(t *testing.T) {
	r := reviewProject(t)
	r.Write("a.go", "package a\n\nfunc A() {}\n")
	_, out, _ := run(t, "review", "prepare", "--repo", r.Dir, "--skip-checks", "--reviewers", "correctness")
	var m struct{ RunID, RunDir string }
	json.Unmarshal([]byte(out), &m)
	r.Write(".review/runs/"+m.RunID+"/findings/correctness.json",
		`{"schemaVersion":1,"reviewer":"correctness","runId":"`+m.RunID+`","status":"complete","summary":"Nothing.","findings":[],"couldNotVerify":[]}`)
	r.Write("a.go", "package a\n\nfunc A() {}\n\n// edited while the reviewers ran\n")
	if code, _, _ := run(t, "findings", "validate", "--run", m.RunDir); code != 1 {
		t.Fatalf("validate: exit %d, want 1", code)
	}
	code, out, errOut := run(t, "packet", "render", "--run", m.RunDir)
	if code != 1 || out != "" || !strings.Contains(errOut, "working tree changed during the review") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	for _, p := range packetFiles(r, m.RunID) {
		if r.Exists(p) {
			t.Errorf("%s was written for a run whose tree changed", p)
		}
	}
}

// push runs the pre-push hook template in r as git would, with one line
// of standard input per ref being pushed.
func push(t *testing.T, r *gittest.Repo, lines ...string) (code int, output string) {
	t.Helper()
	return pushIn(t, r.Dir, nil, lines...)
}

// pushIn runs the hook in dir, with env added to the environment.
func pushIn(t *testing.T, dir string, env []string, lines ...string) (code int, output string) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(sh, filepath.Join(pluginRoot, "templates", "pre-push"), "origin", "git@example.com:o/r.git")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), out.String()
	} else if err != nil {
		t.Fatal(err)
	}
	return 0, out.String()
}

const zeroSHA = "0000000000000000000000000000000000000000"

func branchPush(sha string) string {
	return "refs/heads/work " + sha + " refs/heads/work " + zeroSHA
}

// The hook and "packet check" answer the same question in two places, so
// they are run side by side on every case.
func TestPacketCheckAndThePrePushHookAgree(t *testing.T) {
	r := reviewProject(t)
	base := r.Git("rev-parse", "HEAD")
	agree := func(name, commit string, want int) (checkOut, hookOut string) {
		t.Helper()
		code, out, errOut := run(t, "packet", "check", "--repo", r.Dir, commit)
		hook, hookOut := push(t, r, branchPush(r.Git("rev-parse", commit)))
		if code != want || hook != want {
			t.Errorf("%s: packet check exit %d, hook exit %d, want %d\n%s%s%s", name, code, hook, want, out, errOut, hookOut)
		}
		return out + errOut, hookOut
	}

	// No packets at all.
	out, hookOut := agree("no packets", "HEAD", 1)
	if !strings.Contains(out, "has no packet") || !strings.Contains(out, base[:7]) {
		t.Errorf("packet check: %s", out)
	}
	for _, want := range []string{base[:7], "/sdlc-review:packet", "git push --no-verify"} {
		if !strings.Contains(hookOut, want) {
			t.Errorf("the hook's message lacks %q:\n%s", want, hookOut)
		}
	}
	// With no runs there is no packet file to complain about.
	if strings.Contains(hookOut, "packet.json") || strings.Contains(hookOut, "warning") {
		t.Errorf("the hook reports a file where there are no runs:\n%s", hookOut)
	}

	// Reviewed, then committed unchanged.
	r.Write("a.go", "package a\n\nfunc A() {}\n")
	r.Write("new.go", "package a\n")
	_, dir := reviewed(t, r, "")
	if code, _, errOut := run(t, "packet", "render", "--run", dir); code != 0 {
		t.Fatalf("render: %s", errOut)
	}
	first := r.Commit("reviewed state")
	out, hookOut = agree("reviewed then committed", "HEAD", 0)
	if !strings.Contains(out, "has a packet") || !strings.Contains(out, "packet.md") || !strings.Contains(out, "round 1, clean") || hookOut != "" {
		t.Errorf("packet check: %q, hook: %q", out, hookOut)
	}
	// The default commit is HEAD.
	if code, out, _ := run(t, "packet", "check", "--repo", r.Dir); code != 0 || !strings.Contains(out, first[:7]) {
		t.Errorf("default commit: exit %d: %s", code, out)
	}
	// Rewording the commit keeps the packet: the tree is the same.
	r.Git("commit", "-q", "--amend", "-m", "reviewed state, reworded")
	agree("amended message", "HEAD", 0)

	// Changed after the review.
	r.Write("a.go", "package a\n\nfunc A() {}\n\nfunc Late() {}\n")
	r.Commit("changed after review")
	out, _ = agree("changed after review", "HEAD", 1)
	if !strings.Contains(out, "has no packet") {
		t.Errorf("packet check: %s", out)
	}
	// The older packet still counts for the commit it reviewed.
	agree("older commit", "HEAD~1", 0)
	agree("base commit", base, 1)

	// What the hook lets through without looking.
	late := r.Git("rev-parse", "HEAD")
	for name, line := range map[string]string{
		"branch deletion": "(delete) " + zeroSHA + " refs/heads/work " + late,
		"tag push":        "refs/tags/v1 " + late + " refs/tags/v1 " + zeroSHA,
	} {
		if code, out := push(t, r, line); code != 0 || out != "" {
			t.Errorf("%s: hook exit %d: %s", name, code, out)
		}
	}
	// One unreviewed tip among several refuses the push; HEAD:branch is
	// still a branch push.
	if code, _ := push(t, r, branchPush(r.Git("rev-parse", "HEAD~1")), "HEAD "+late+" refs/heads/other "+zeroSHA); code != 1 {
		t.Errorf("mixed push: hook exit %d, want 1", code)
	}
	if code, _ := push(t, r); code != 0 {
		t.Errorf("nothing to push: hook exit %d", code)
	}

	if code, _, errOut := run(t, "packet", "check", "--repo", r.Dir, "no-such-ref"); code != 1 || !strings.Contains(errOut, "does not resolve") {
		t.Errorf("bad commit: exit %d: %s", code, errOut)
	}
}

// A packet.json that cannot be read is reported and does not hide a
// packet that can.
func TestUnreadablePacketsAreWarnedAboutAndSkipped(t *testing.T) {
	const bad = ".review/runs/00000000T000000Z-0000000/packet.json"
	warned := func(s string) bool { return strings.Contains(s, "cannot read "+bad) }

	// The only packet is damaged: no packet, and the file is named.
	r := reviewProject(t)
	r.Write(bad, "{")
	code, out, errOut := run(t, "packet", "check", "--repo", r.Dir)
	if code != 1 || !strings.Contains(errOut, "has no packet") || !warned(errOut) || !strings.Contains(errOut, "warning: ") {
		t.Errorf("only packet unreadable: exit %d\n%s%s", code, out, errOut)
	}

	// Another run's packet matches: the check passes and still warns.
	r.Write("a.go", "package a\n\nfunc A() {}\n")
	_, dir := reviewed(t, r, "")
	if code, _, errOut := run(t, "packet", "render", "--run", dir); code != 0 {
		t.Fatalf("render: %s", errOut)
	}
	r.Commit("reviewed state")
	code, out, errOut = run(t, "packet", "check", "--repo", r.Dir)
	if code != 0 || !strings.Contains(out, "has a packet") || !warned(errOut) {
		t.Errorf("one unreadable, another matches: exit %d\n%s%s", code, out, errOut)
	}

	// The hook cannot parse JSON; for it, unreadable means it may not
	// read the file. A file it can read and that does not match is quiet.
	tip := branchPush(r.Git("rev-parse", "HEAD"))
	if code, out := push(t, r, tip); code != 0 || out != "" {
		t.Errorf("hook with a damaged, readable packet: exit %d: %s", code, out)
	}
	path := filepath.Join(r.Dir, bad)
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(path, 0o644)
	if _, err := os.ReadFile(path); err == nil {
		t.Skip("this user can read a file with no permissions")
	}
	if code, out := push(t, r, tip); code != 0 || !warned(out) || !strings.Contains(out, "warning") {
		t.Errorf("hook, one unreadable and another matches: exit %d: %s", code, out)
	}
	if code, _, errOut := run(t, "packet", "check", "--repo", r.Dir); code != 0 || !warned(errOut) {
		t.Errorf("packet check, file without permissions: exit %d: %s", code, errOut)
	}
	// Unreadable and nothing else matching: refused, and still named.
	r.Write("a.go", "package a\n\nfunc A() {}\n\nfunc Late() {}\n")
	r.Commit("changed after review")
	if code, out := push(t, r, branchPush(r.Git("rev-parse", "HEAD"))); code != 1 || !warned(out) || !strings.Contains(out, "has no review packet") {
		t.Errorf("hook, unreadable and no match: exit %d: %s", code, out)
	}
}

// When the hook cannot tell whether a commit has a packet, it refuses.
func TestHookRefusesWhenItCannotDecide(t *testing.T) {
	// Outside any repository there is no top level to look under.
	outside := t.TempDir()
	code, out := pushIn(t, outside, []string{"GIT_CEILING_DIRECTORIES=" + filepath.Dir(outside)}, branchPush(strings.Repeat("1", 40)))
	if code != 1 {
		t.Errorf("no repository: hook exit %d, want 1", code)
	}
	for _, want := range []string{"cannot find the repository", "the push was refused", "git push --no-verify"} {
		if !strings.Contains(out, want) {
			t.Errorf("no repository: the message lacks %q:\n%s", want, out)
		}
	}

	// A commit git cannot resolve.
	r := reviewProject(t)
	missing := strings.Repeat("1", 40)
	code, out = push(t, r, branchPush(missing))
	if code != 1 || !strings.Contains(out, "cannot read commit "+missing) || !strings.Contains(out, "git push --no-verify") {
		t.Errorf("unreadable commit: hook exit %d: %s", code, out)
	}
}

// The hook is copied into projects that may have neither the plugin nor
// Go, so it may use nothing beyond sh, git and grep.
func TestHookNeedsOnlyShGitAndGrep(t *testing.T) {
	bin := t.TempDir()
	for _, tool := range []string{"git", "grep"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	r := reviewProject(t)
	r.Write("a.go", "package a\n\nfunc A() {}\n")
	_, dir := reviewed(t, r, "")
	if code, _, errOut := run(t, "packet", "render", "--run", dir); code != 0 {
		t.Fatalf("render: %s", errOut)
	}
	reviewedTip := r.Commit("reviewed state")
	r.Write("a.go", "package a\n")
	late := r.Commit("changed after review")

	env := []string{"PATH=" + bin}
	if code, out := pushIn(t, r.Dir, env, branchPush(reviewedTip)); code != 0 || out != "" {
		t.Errorf("tip with a packet: exit %d: %s", code, out)
	}
	code, out := pushIn(t, r.Dir, env, branchPush(late))
	if code != 1 || strings.Contains(out, "not found") || !strings.Contains(out, "git push --no-verify") {
		t.Errorf("tip without a packet: exit %d: %s", code, out)
	}
}

func TestInitInstallsTheHookOnlyWithTheFlag(t *testing.T) {
	r := gittest.New(t)
	if code, out, _ := run(t, "init", "--repo", r.Dir, "--marketplace-repo", "o/sdlc-platform"); code != 0 || r.Exists(".git/hooks/pre-push") || !strings.Contains(out, `"path": "CLAUDE.md"`) {
		t.Fatalf("without the flag: exit %d, hook present %v: %s", code, r.Exists(".git/hooks/pre-push"), out)
	}
	code, out, _ := run(t, "init", "--repo", r.Dir, "--marketplace-repo", "o/sdlc-platform", "--pre-push-hook", "--dry-run")
	if code != 0 || r.Exists(".git/hooks/pre-push") || !strings.Contains(out, ".git/hooks/pre-push") {
		t.Fatalf("dry run: exit %d: %s", code, out)
	}
	if code, _, _ := run(t, "init", "--repo", r.Dir, "--marketplace-repo", "o/sdlc-platform", "--pre-push-hook"); code != 0 || !r.Exists(".git/hooks/pre-push") {
		t.Fatalf("with the flag: exit %d", code)
	}
	// The installed hook is the one git runs: a push of an unreviewed
	// commit to a real remote is refused, and --no-verify gets through.
	r.Write("a.go", "package a\n")
	r.Commit("unreviewed")
	remote := t.TempDir()
	gitIn := func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir = r.Dir
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := gitIn("init", "-q", "--bare", remote); err != nil {
		t.Fatal(out)
	}
	if out, err := gitIn("push", "-q", remote, "main"); err == nil || !strings.Contains(out, "has no review packet") {
		t.Errorf("push was not refused: %v\n%s", err, out)
	}
	if out, err := gitIn("push", "-q", "--no-verify", remote, "main"); err != nil {
		t.Errorf("--no-verify did not push: %s", out)
	}
}
