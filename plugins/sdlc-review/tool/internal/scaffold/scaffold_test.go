package scaffold

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sdlc/internal/config"
	"sdlc/internal/gittest"
)

func templates(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../../../templates")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func opts(t *testing.T, r *gittest.Repo) Options {
	return Options{Repo: r.Dir, TemplateDir: templates(t), Scope: "project", MarketplaceRepo: "owner/sdlc-platform", Ref: "v0.1.0"}
}

func actions(r Report) map[string]Action {
	m := map[string]Action{}
	for _, f := range r.Files {
		m[f.Path] = f.Action
	}
	return m
}

func mustInit(t *testing.T, o Options) Report {
	t.Helper()
	r, err := Init(o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTemplatesAreUsable(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(templates(t), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cfg.ProtectedPaths, " ")
	if !strings.Contains(joined, ".github/workflows/**") || !strings.Contains(joined, ".env") {
		t.Errorf("template protectedPaths lack workflow or secrets patterns: %v", cfg.ProtectedPaths)
	}
	review, err := os.ReadFile(filepath.Join(templates(t), "REVIEW.md"))
	if err != nil || !strings.HasPrefix(string(review), "# Review policy") {
		t.Errorf("REVIEW.md template: %v", err)
	}
}

func TestFreshProject(t *testing.T) {
	r := gittest.New(t)
	rep := mustInit(t, opts(t, r))
	want := []string{".claude/settings.json", ".sdlc/config.json", "REVIEW.md", ".gitignore", "CLAUDE.md"}
	got := actions(rep)
	for _, p := range want {
		if got[p] != Created {
			t.Errorf("%s: %s, want created", p, got[p])
		}
		if !r.Exists(p) {
			t.Errorf("%s was not written", p)
		}
	}
	if rep.Failed() || len(rep.Files) != 5 {
		t.Errorf("report = %+v", rep)
	}
	if !strings.Contains(r.Read(".gitignore"), ".review/") {
		t.Error(".gitignore lacks .review/")
	}
	if _, err := config.Load(r.Dir); err != nil {
		t.Errorf("generated config does not load: %v", err)
	}
}

func TestNotAGitRepository(t *testing.T) {
	dir := t.TempDir()
	_, err := Init(Options{Repo: dir, TemplateDir: templates(t), Scope: "project", MarketplaceRepo: "o/r"})
	if err == nil || !strings.Contains(err.Error(), "not inside a git repository") {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("wrote %d entries outside a repository", len(entries))
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	r := gittest.New(t)
	o := opts(t, r)
	o.DryRun = true
	rep := mustInit(t, o)
	for p, a := range actions(rep) {
		if a != Created {
			t.Errorf("%s: %s, want created", p, a)
		}
		if r.Exists(p) {
			t.Errorf("dry run wrote %s", p)
		}
	}
	if !rep.DryRun || r.Git("status", "--porcelain") != "" {
		t.Error("dry run changed the project")
	}
}

func TestIdempotent(t *testing.T) {
	r := gittest.New(t)
	mustInit(t, opts(t, r))
	r.Commit("scaffold")
	rep := mustInit(t, opts(t, r))
	for p, a := range actions(rep) {
		if a != Unchanged {
			t.Errorf("%s: %s on second run, want unchanged", p, a)
		}
	}
	if st := r.Git("status", "--porcelain"); st != "" {
		t.Errorf("second run modified files:\n%s", st)
	}
}

const existingSettings = `{
  "permissions": {"allow": ["Bash(make *)"]},
  "hooks": {
    "PreToolUse": [
      {"matcher": "Edit|Write", "hooks": [{"type": "command", "command": "${CLAUDE_PROJECT_DIR}/.claude/hooks/protect-tests.sh"}]}
    ]
  },
  "enabledPlugins": {"other@market": true}
}
`

func TestExistingSettingsPreserved(t *testing.T) {
	r := gittest.New(t)
	r.Write(".claude/settings.json", existingSettings)
	rep := mustInit(t, opts(t, r))
	if actions(rep)[".claude/settings.json"] != Updated {
		t.Fatalf("settings action = %s", actions(rep)[".claude/settings.json"])
	}
	var before, after map[string]any
	json.Unmarshal([]byte(existingSettings), &before)
	raw := r.Read(".claude/settings.json")
	if err := json.Unmarshal([]byte(raw), &after); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"permissions", "hooks"} {
		a, _ := json.Marshal(before[k])
		b, _ := json.Marshal(after[k])
		if string(a) != string(b) {
			t.Errorf("%s changed:\n%s\n%s", k, a, b)
		}
	}
	plugins := after["enabledPlugins"].(map[string]any)
	if plugins["other@market"] != true || plugins[PluginID] != true {
		t.Errorf("enabledPlugins = %v", plugins)
	}
	src := after["extraKnownMarketplaces"].(map[string]any)[Marketplace].(map[string]any)["source"].(map[string]any)
	if src["source"] != "github" || src["repo"] != "owner/sdlc-platform" || src["ref"] != "v0.1.0" {
		t.Errorf("source = %v", src)
	}
	// Existing keys keep their order; new keys are appended.
	if p, h, e := strings.Index(raw, `"permissions"`), strings.Index(raw, `"hooks"`), strings.Index(raw, `"extraKnownMarketplaces"`); !(p < h && h < e) {
		t.Errorf("key order not preserved:\n%s", raw)
	}
	if strings.Contains(raw, `&`) || !strings.Contains(raw, "${CLAUDE_PROJECT_DIR}") {
		t.Errorf("hook command was re-escaped:\n%s", raw)
	}
}

func TestInvalidSettingsLeftUntouched(t *testing.T) {
	r := gittest.New(t)
	r.Write(".claude/settings.json", "{ not json")
	rep := mustInit(t, opts(t, r))
	var s FileReport
	for _, f := range rep.Files {
		if f.Path == ".claude/settings.json" {
			s = f
		}
	}
	if s.Action != Skipped || s.Reason == "" || !rep.Failed() {
		t.Fatalf("settings = %+v failed = %v", s, rep.Failed())
	}
	if r.Read(".claude/settings.json") != "{ not json" {
		t.Error("invalid settings file was modified")
	}
}

func TestLocalScopeWithDirectory(t *testing.T) {
	r := gittest.New(t)
	r.Write(".claude/settings.json", existingSettings)
	o := Options{Repo: r.Dir, TemplateDir: templates(t), Scope: "local", MarketplaceDir: "/abs/sdlc-platform"}
	rep := mustInit(t, o)
	if r.Read(".claude/settings.json") != existingSettings {
		t.Error("project settings were modified at local scope")
	}
	var local map[string]any
	if err := json.Unmarshal([]byte(r.Read(".claude/settings.local.json")), &local); err != nil {
		t.Fatal(err)
	}
	src := local["extraKnownMarketplaces"].(map[string]any)[Marketplace].(map[string]any)["source"].(map[string]any)
	if src["source"] != "directory" || src["path"] != "/abs/sdlc-platform" {
		t.Errorf("source = %v", src)
	}
	if actions(rep)[".claude/settings.local.json"] != Created {
		t.Errorf("actions = %v", actions(rep))
	}
	want := "claude plugin install " + PluginID + " --scope local"
	if !contains(rep.InstallCommands, want) {
		t.Errorf("install commands = %v, want %q", rep.InstallCommands, want)
	}
	// Local settings are not shared, so the report must not tell the
	// owner to install on other machines.
	if !strings.Contains(rep.InstallNote, "this machine only") || !strings.Contains(rep.InstallNote, "nothing more is needed") || strings.Contains(rep.InstallNote, "Each other machine") {
		t.Errorf("install note = %q", rep.InstallNote)
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// At local scope the settings file holds a machine path, so it must be
// ignored before anyone runs "git add".
func TestLocalSettingsAreIgnored(t *testing.T) {
	// Isolate from the machine's global ignore file, which often
	// already lists Claude Code's local settings.
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	local := func(r *gittest.Repo) Options {
		return Options{Repo: r.Dir, TemplateDir: templates(t), Scope: "local", MarketplaceDir: "/abs/sdlc-platform"}
	}
	r := gittest.New(t)
	mustInit(t, local(r))
	if !strings.Contains(r.Read(".gitignore"), ".claude/settings.local.json") {
		t.Errorf(".gitignore = %q", r.Read(".gitignore"))
	}
	if st := r.Git("status", "--porcelain", "--untracked-files=all"); strings.Contains(st, "settings.local.json") {
		t.Errorf("local settings would be committed:\n%s", st)
	}
	for p, a := range actions(mustInit(t, local(r))) {
		if a != Unchanged {
			t.Errorf("%s: %s on second run", p, a)
		}
	}

	// Already ignored: nothing is added.
	pre := gittest.New(t)
	pre.Write(".gitignore", ".review/\n.claude/*.local.json\n")
	rep := mustInit(t, local(pre))
	if actions(rep)[".gitignore"] != Unchanged {
		t.Errorf(".gitignore action = %s", actions(rep)[".gitignore"])
	}

	// Project scope never touches it.
	proj := gittest.New(t)
	mustInit(t, opts(t, proj))
	if strings.Contains(proj.Read(".gitignore"), "settings.local.json") {
		t.Error("project scope added a local-settings ignore entry")
	}
}

func TestTemplateProtectsReviewConfiguration(t *testing.T) {
	r := gittest.New(t)
	mustInit(t, opts(t, r))
	cfg, _ := config.Load(r.Dir)
	joined := " " + strings.Join(cfg.ProtectedPaths, " ") + " "
	if !strings.Contains(joined, " .sdlc/** ") || !strings.Contains(joined, " REVIEW.md ") {
		t.Errorf("protectedPaths = %v", cfg.ProtectedPaths)
	}
}

func TestInstallCommandProjectScope(t *testing.T) {
	rep := mustInit(t, opts(t, gittest.New(t)))
	if !contains(rep.InstallCommands, "claude plugin install "+PluginID+" --scope project") {
		t.Errorf("install commands = %v", rep.InstallCommands)
	}
	if !strings.Contains(rep.InstallNote, "Each other machine or clone") || !strings.Contains(rep.InstallNote, "already installed") {
		t.Errorf("install note = %q", rep.InstallNote)
	}
}

func TestExistingFilesNeverOverwritten(t *testing.T) {
	r := gittest.New(t)
	const cfg = `{"schemaVersion":1,"protectedPaths":["mine/**"]}`
	r.Write(".sdlc/config.json", cfg)
	r.Write("REVIEW.md", "my rules\n")
	r.Write(".gitignore", "bin/\n.review/\n")
	rep := mustInit(t, opts(t, r))
	a := actions(rep)
	if a[".sdlc/config.json"] != Unchanged || a["REVIEW.md"] != Unchanged || a[".gitignore"] != Unchanged {
		t.Errorf("actions = %v", a)
	}
	if r.Read(".sdlc/config.json") != cfg || r.Read("REVIEW.md") != "my rules\n" || r.Read(".gitignore") != "bin/\n.review/\n" {
		t.Error("an existing file was modified")
	}
}

func TestGitignoreAppended(t *testing.T) {
	r := gittest.New(t)
	r.Write(".gitignore", "bin/")
	rep := mustInit(t, opts(t, r))
	if actions(rep)[".gitignore"] != Updated || !strings.HasPrefix(r.Read(".gitignore"), "bin/\n") || !strings.HasSuffix(r.Read(".gitignore"), ".review/\n") {
		t.Errorf("gitignore = %q", r.Read(".gitignore"))
	}
}

func TestInferFromMakefile(t *testing.T) {
	r := gittest.New(t)
	r.Write("Makefile", ".PHONY: verify\nverify: build test lint\n\nbuild:\n\tgo build ./...\ntest:\n\tgo test ./...\nlint:\n\tgolangci-lint run\nLINT_FLAGS := -v\n")
	r.Write("go.mod", "module x\n")
	mustInit(t, opts(t, r))
	cfg, err := config.Load(r.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Checks.Build != "make build" || cfg.Checks.Test != "make test" || cfg.Checks.Lint != "make lint" {
		t.Errorf("checks = %+v", cfg.Checks)
	}
	if len(cfg.TestPatterns) != 1 || cfg.TestPatterns[0] != "**/*_test.go" {
		t.Errorf("testPatterns = %v", cfg.TestPatterns)
	}
}

func TestNoConventionLeavesChecksEmptyAndSaysSo(t *testing.T) {
	r := gittest.New(t)
	rep := mustInit(t, opts(t, r))
	cfg, _ := config.Load(r.Dir)
	if cfg.Checks != (config.Checks{}) {
		t.Errorf("checks = %+v, want empty", cfg.Checks)
	}
	if !strings.Contains(strings.Join(rep.Notes, "\n"), "No build, lint, test command was detected") {
		t.Errorf("notes = %v", rep.Notes)
	}
}

func TestOpenSpecReportedNotCreated(t *testing.T) {
	r := gittest.New(t)
	rep := mustInit(t, opts(t, r))
	if rep.OpenSpec.Present || rep.OpenSpec.Note == "" || r.Exists("openspec") {
		t.Errorf("openspec = %+v, exists = %v", rep.OpenSpec, r.Exists("openspec"))
	}
	with := gittest.New(t)
	with.Write("openspec/config.yaml", "schema: spec-driven\n")
	if rep := mustInit(t, opts(t, with)); !rep.OpenSpec.Present {
		t.Error("openspec/ not detected")
	}
}
