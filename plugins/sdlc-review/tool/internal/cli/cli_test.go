package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sdlc/internal/gittest"
	"sdlc/internal/openspectest"
)

// pluginRoot is resolved once, before any test changes directory.
var pluginRoot = func() string {
	root, err := filepath.Abs("../../..")
	if err != nil {
		panic(err)
	}
	return root
}()

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	t.Setenv("SDLC_PLUGIN_ROOT", pluginRoot)
	// Run from an empty directory outside any repository, so a command
	// that wrongly gets as far as writing cannot touch this repository.
	t.Chdir(t.TempDir())
	var out, errb bytes.Buffer
	code = Run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestUsageErrorsExitTwo(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"frobnicate"},
		{"collect"},
		{"collect", "nonsense"},
		{"collect", "diff", "--bogus"},
		{"collect", "diff", "--skip", "checks"},
		{"collect", "all", "--skip", "nonsense"},
		{"init"},
		{"init", "--marketplace-dir", "x", "--marketplace-repo", "o/r"},
		{"init", "--marketplace-dir", "x", "--ref", "v1"},
		{"init", "--marketplace-repo", "o/r", "--scope", "user"},
		// A machine path must never be written to the committed settings.
		{"init", "--marketplace-dir", "x", "--scope", "project"},
		// These collectors always inspect the working tree.
		{"collect", "checks", "--head", "HEAD"},
		{"collect", "openspec", "--base", "main"},
		{"review"},
		{"review", "start"},
		{"review", "prepare", "--reviewers", "correctness,style"},
		{"review", "prepare", "extra"},
		{"findings"},
		{"findings", "validate"},
		{"findings", "validate", "--bogus"},
	} {
		code, out, errOut := run(t, args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "Usage:") {
			t.Errorf("%v: exit %d, stdout %q", args, code, out)
		}
	}
}

func TestHelp(t *testing.T) {
	code, out, _ := run(t, "--help")
	if code != 0 || !strings.Contains(out, "Usage: sdlc") {
		t.Errorf("exit %d, out %q", code, out)
	}
}

func TestVersionComesFromManifest(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(pluginRoot, ".claude-plugin", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct{ Version string }
	if err := json.Unmarshal(data, &manifest); err != nil || manifest.Version == "" {
		t.Fatalf("plugin manifest has no version: %v", err)
	}
	code, out, errOut := run(t, "version")
	if code != 0 || strings.TrimSpace(out) != manifest.Version {
		t.Errorf("exit %d, out %q, err %q", code, out, errOut)
	}
}

func TestCollectPrintsOneDocument(t *testing.T) {
	r := gittest.New(t)
	r.Write("a.txt", "x\n")
	r.Commit("init")
	r.Write("sub/b.txt", "y\n")
	// --repo may point anywhere inside the repository, and a later --repo
	// overrides the launcher's.
	code, out, _ := run(t, "--repo", "/nonexistent", "collect", "diff", "--repo", filepath.Join(r.Dir, "sub"))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	var env struct {
		Collector string
		Status    string
		Facts     struct{ Files []struct{ Path string } }
	}
	dec := json.NewDecoder(strings.NewReader(out))
	if err := dec.Decode(&env); err != nil {
		t.Fatal(err)
	}
	if dec.More() {
		t.Error("more than one JSON document on stdout")
	}
	if env.Collector != "diff" || env.Status != "ok" || len(env.Facts.Files) != 1 || env.Facts.Files[0].Path != "sub/b.txt" {
		t.Errorf("env = %+v", env)
	}
}

func TestCollectOutsideRepositoryIsAnErrorEnvelope(t *testing.T) {
	code, out, _ := run(t, "collect", "all", "--repo", t.TempDir())
	var all struct {
		Collectors map[string]struct{ Status, Reason string }
	}
	if err := json.Unmarshal([]byte(out), &all); err != nil {
		t.Fatal(err)
	}
	if code != 1 || len(all.Collectors) != 5 || all.Collectors["diff"].Status != "error" {
		t.Errorf("exit %d, %+v", code, all)
	}
}

func TestInitWithDirectoryDefaultsToLocalScope(t *testing.T) {
	r := gittest.New(t)
	code, out, errOut := run(t, "init", "--repo", r.Dir, "--marketplace-dir", "/abs/sdlc-platform")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if r.Exists(".claude/settings.json") || !r.Exists(".claude/settings.local.json") {
		t.Error("a directory source must be written to local settings only")
	}
	if !strings.Contains(out, `"scope": "local"`) || !strings.Contains(out, "--scope local") {
		t.Errorf("report does not say local scope: %s", out)
	}
}

func TestInitEndToEnd(t *testing.T) {
	r := gittest.New(t)
	code, out, errOut := run(t, "init", "--repo", r.Dir, "--marketplace-repo", "o/sdlc-platform", "--dry-run")
	if code != 0 || !strings.Contains(out, `"dryRun": true`) || r.Exists("REVIEW.md") {
		t.Fatalf("dry run: exit %d out %s err %s", code, out, errOut)
	}
	code, out, _ = run(t, "init", "--repo", r.Dir, "--marketplace-repo", "o/sdlc-platform")
	if code != 0 || !r.Exists("REVIEW.md") || !strings.Contains(out, "claude plugin install sdlc-review@sdlc-platform --scope project") {
		t.Fatalf("init: exit %d out %s", code, out)
	}
	r.Write(".claude/settings.json", "{broken")
	if code, _, _ = run(t, "init", "--repo", r.Dir, "--marketplace-repo", "o/sdlc-platform"); code != 1 {
		t.Errorf("invalid settings: exit %d, want 1", code)
	}
	if code, _, errOut = run(t, "init", "--repo", t.TempDir(), "--marketplace-repo", "o/r"); code != 1 || !strings.Contains(errOut, "not inside a git repository") {
		t.Errorf("outside repo: exit %d err %q", code, errOut)
	}
}

func reviewProject(t *testing.T) *gittest.Repo {
	t.Helper()
	r := gittest.New(t)
	r.Write(".gitignore", ".review/\n")
	r.Write("a.go", "package a\n")
	r.Commit("base")
	openspectest.Stub(t, "", "")
	return r
}

func TestReviewPrepareNothingToReview(t *testing.T) {
	r := reviewProject(t)
	code, out, errOut := run(t, "review", "prepare", "--repo", r.Dir, "--skip-checks")
	if code != 1 || out != "" || !strings.Contains(errOut, "nothing to review") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestReviewPrepareAndValidate(t *testing.T) {
	r := reviewProject(t)
	r.Write("a.go", "package a\n\nfunc A() {}\n")
	code, out, errOut := run(t, "review", "prepare", "--repo", r.Dir, "--skip-checks", "--base", "main", "--reviewers", "security, correctness")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	var m struct {
		RunDir    string `json:"runDir"`
		RunID     string `json:"runId"`
		Reviewers []struct{ Name, Output string }
		Reference struct{ ReviewPolicy string }
	}
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	// Reviewers keep the fixed order, and reference documents are copied
	// from the plugin directory into the run.
	if len(m.Reviewers) != 2 || m.Reviewers[0].Name != "correctness" || m.Reviewers[1].Name != "security" {
		t.Errorf("reviewers = %+v", m.Reviewers)
	}
	if m.Reference.ReviewPolicy != filepath.Join(m.RunDir, "reference", "review-policy.md") {
		t.Errorf("review policy = %q", m.Reference.ReviewPolicy)
	}

	// One document valid, one missing.
	doc := `{"schemaVersion":1,"reviewer":"correctness","runId":"` + m.RunID + `","status":"complete","summary":"Nothing.","findings":[],"couldNotVerify":[]}`
	r.Write(".review/runs/"+m.RunID+"/findings/correctness.json", doc)
	code, out, _ = run(t, "findings", "validate", "--run", m.RunDir)
	if code != 1 || !strings.Contains(out, `"result": "missing"`) || !strings.Contains(out, `"result": "valid"`) {
		t.Errorf("exit %d: %s", code, out)
	}

	// Unparseable: reported, and the other document is still checked.
	r.Write(".review/runs/"+m.RunID+"/findings/security.json", "{not json")
	code, out, _ = run(t, "findings", "validate", "--run", m.RunDir)
	if code != 1 || !strings.Contains(out, "cannot be parsed") || !strings.Contains(out, `"result": "valid"`) {
		t.Errorf("exit %d: %s", code, out)
	}

	r.Write(".review/runs/"+m.RunID+"/findings/security.json", strings.Replace(doc, "correctness", "security", 1))
	code, out, _ = run(t, "findings", "validate", "--run", m.RunDir)
	if code != 0 || !strings.Contains(out, `"valid": true`) {
		t.Errorf("exit %d: %s", code, out)
	}
}

func TestFindingsValidateNotARun(t *testing.T) {
	code, out, errOut := run(t, "findings", "validate", "--run", t.TempDir())
	if code != 1 || out != "" || !strings.Contains(errOut, "not a review run directory") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}
