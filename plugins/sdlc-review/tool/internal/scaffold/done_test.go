package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sdlc/internal/gittest"
)

func doneSection(t *testing.T) string {
	t.Helper()
	tmpl, err := os.ReadFile(filepath.Join(templates(t), "done-rule.md"))
	if err != nil {
		t.Fatal(err)
	}
	return ruleStart + "\n" + strings.TrimSpace(string(tmpl)) + "\n" + ruleEnd
}

func fileReport(t *testing.T, r Report, path string) FileReport {
	t.Helper()
	for _, f := range r.Files {
		if f.Path == path {
			return f
		}
	}
	t.Fatalf("no report for %s in %+v", path, r.Files)
	return FileReport{}
}

func TestDoneRuleTemplateSaysWhatTheRuleNeeds(t *testing.T) {
	s := doneSection(t)
	for _, want := range []string{"/sdlc-review:packet", "outcome line", "packet path", "not done", "openspec/"} {
		if !strings.Contains(s, want) {
			t.Errorf("the done rule lacks %q:\n%s", want, s)
		}
	}
}

func TestDoneRuleCreatedWhenThereIsNoClaudeMd(t *testing.T) {
	r := gittest.New(t)
	rep := mustInit(t, opts(t, r))
	if f := fileReport(t, rep, "CLAUDE.md"); f.Action != Created {
		t.Errorf("report = %+v", f)
	}
	if got := r.Read("CLAUDE.md"); got != doneSection(t)+"\n" {
		t.Errorf("CLAUDE.md:\n%s", got)
	}
	if !strings.Contains(strings.Join(rep.Notes, "\n"), "Skill(sdlc-review:packet)") {
		t.Errorf("notes do not say how to allow the skill: %v", rep.Notes)
	}
}

func TestDoneRuleAppendedLeavingTheRestUnchanged(t *testing.T) {
	for name, original := range map[string]string{
		"ends in a newline": "# Project\n\n## Verifying your work\n\nRun `make test`.\n",
		"no final newline":  "# Project\n\nRun `make test`.",
		"windows endings":   "# Project\r\n\r\nRules.\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			r := gittest.New(t)
			r.Write("CLAUDE.md", original)

			// The dry run reports the change and writes nothing.
			dry := opts(t, r)
			dry.DryRun = true
			if f := fileReport(t, mustInit(t, dry), "CLAUDE.md"); f.Action != Updated || !strings.Contains(f.Reason, "appended") {
				t.Errorf("dry run report = %+v", f)
			}
			if r.Read("CLAUDE.md") != original {
				t.Fatal("the dry run wrote CLAUDE.md")
			}

			rep := mustInit(t, opts(t, r))
			if f := fileReport(t, rep, "CLAUDE.md"); f.Action != Updated {
				t.Errorf("report = %+v", f)
			}
			got := r.Read("CLAUDE.md")
			if !strings.HasPrefix(got, original) {
				t.Errorf("the owner's text was changed:\n%q", got)
			}
			if !strings.HasSuffix(got, "\n\n"+doneSection(t)+"\n") {
				t.Errorf("the section was not appended after a blank line:\n%q", got)
			}

			// A second run changes nothing and says so.
			again := mustInit(t, opts(t, r))
			if f := fileReport(t, again, "CLAUDE.md"); f.Action != Unchanged {
				t.Errorf("second run report = %+v", f)
			}
			if r.Read("CLAUDE.md") != got {
				t.Error("the second run changed CLAUDE.md")
			}
		})
	}
}

func TestOutdatedDoneRuleIsReplacedInPlace(t *testing.T) {
	r := gittest.New(t)
	before, after := "# Project\n\nAbove.\n\n", "\n\n## Below\n\nKept as it is.\n"
	r.Write("CLAUDE.md", before+ruleStart+"\nAn older wording of the rule.\n"+ruleEnd+after)
	rep := mustInit(t, opts(t, r))
	if f := fileReport(t, rep, "CLAUDE.md"); f.Action != Updated || !strings.Contains(f.Reason, "replaced") {
		t.Errorf("report = %+v", f)
	}
	if got := r.Read("CLAUDE.md"); got != before+doneSection(t)+after {
		t.Errorf("CLAUDE.md:\n%q", got)
	}
}

func TestBrokenMarkersAreAnErrorAndNothingIsWritten(t *testing.T) {
	for name, content := range map[string]string{
		"start only": "# P\n\n" + ruleStart + "\nrule\n",
		"end only":   "# P\n\nrule\n" + ruleEnd + "\n",
		"reversed":   ruleEnd + "\nrule\n" + ruleStart + "\n",
		"two starts": ruleStart + "\n" + ruleStart + "\nrule\n" + ruleEnd + "\n",
	} {
		r := gittest.New(t)
		r.Write("CLAUDE.md", content)
		rep := mustInit(t, opts(t, r))
		f := fileReport(t, rep, "CLAUDE.md")
		if f.Action != Skipped || !rep.Failed() || !strings.Contains(f.Reason, "markers") {
			t.Errorf("%s: report = %+v", name, f)
		}
		if r.Read("CLAUDE.md") != content {
			t.Errorf("%s: CLAUDE.md was written", name)
		}
	}
}

func hookPath(r *gittest.Repo) string { return filepath.Join(r.Dir, ".git", "hooks", "pre-push") }

func TestNoHookWithoutTheFlag(t *testing.T) {
	r := gittest.New(t)
	rep := mustInit(t, opts(t, r))
	if _, err := os.Stat(hookPath(r)); !os.IsNotExist(err) {
		t.Errorf("a hook was installed without --pre-push-hook: %v", err)
	}
	for _, f := range rep.Files {
		if strings.Contains(f.Path, "pre-push") {
			t.Errorf("the report mentions a hook: %+v", f)
		}
	}
}

func TestHookInstalledOnRequest(t *testing.T) {
	r := gittest.New(t)
	o := opts(t, r)
	o.PrePushHook = true

	dry := o
	dry.DryRun = true
	if f := fileReport(t, mustInit(t, dry), ".git/hooks/pre-push"); f.Action != Created {
		t.Errorf("dry run report = %+v", f)
	}
	if _, err := os.Stat(hookPath(r)); !os.IsNotExist(err) {
		t.Fatal("the dry run wrote the hook")
	}

	rep := mustInit(t, o)
	if f := fileReport(t, rep, ".git/hooks/pre-push"); f.Action != Created || !strings.Contains(f.Reason, "--no-verify") {
		t.Errorf("report = %+v", f)
	}
	info, err := os.Stat(hookPath(r))
	if err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("the hook is not an executable file: %v %v", info, err)
	}
	want, _ := os.ReadFile(filepath.Join(templates(t), "pre-push"))
	if got, _ := os.ReadFile(hookPath(r)); string(got) != string(want) || !strings.Contains(string(got), hookMarker) {
		t.Error("the hook is not the template")
	}
	if f := fileReport(t, mustInit(t, o), ".git/hooks/pre-push"); f.Action != Unchanged {
		t.Errorf("second run report = %+v", f)
	}

	// An older hook of ours is replaced.
	os.WriteFile(hookPath(r), []byte("#!/bin/sh\n"+hookMarker+"\nexit 0\n"), 0o755)
	if f := fileReport(t, mustInit(t, o), ".git/hooks/pre-push"); f.Action != Updated {
		t.Errorf("older hook: report = %+v", f)
	}
	if got, _ := os.ReadFile(hookPath(r)); string(got) != string(want) {
		t.Error("the older hook was not replaced")
	}
}

func TestForeignHookIsNeverOverwritten(t *testing.T) {
	r := gittest.New(t)
	const foreign = "#!/bin/sh\n# the owner's own hook\nmake lint\n"
	os.MkdirAll(filepath.Dir(hookPath(r)), 0o755)
	os.WriteFile(hookPath(r), []byte(foreign), 0o755)
	o := opts(t, r)
	o.PrePushHook = true
	rep := mustInit(t, o)
	f := fileReport(t, rep, ".git/hooks/pre-push")
	if f.Action != Skipped || !strings.Contains(f.Reason, "not installed") || !strings.Contains(f.Reason, "did not write") {
		t.Errorf("report = %+v", f)
	}
	if got, _ := os.ReadFile(hookPath(r)); string(got) != foreign {
		t.Error("the owner's hook was changed")
	}
}

func TestHookGoesWhereGitReadsHooksFrom(t *testing.T) {
	r := gittest.New(t)
	r.Git("config", "core.hooksPath", ".githooks")
	o := opts(t, r)
	o.PrePushHook = true
	rep := mustInit(t, o)
	if f := fileReport(t, rep, ".githooks/pre-push"); f.Action != Created {
		t.Errorf("report = %+v", f)
	}
	if !r.Exists(".githooks/pre-push") || r.Exists(".git/hooks/pre-push") {
		t.Error("the hook is not in core.hooksPath")
	}
}
