package findings

import (
	"os"
	"strings"
	"testing"
)

func skillFrontmatter(t *testing.T, name string) map[string]string {
	t.Helper()
	data, err := os.ReadFile("../../../skills/" + name + "/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(string(data), "---\n", 3)
	if len(parts) != 3 || parts[0] != "" {
		t.Fatalf("%s: no frontmatter", name)
	}
	fm := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(parts[1]), "\n") {
		k, v, _ := strings.Cut(line, ":")
		fm[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	if fm["name"] != name {
		t.Errorf("%s: name is %q", name, fm["name"])
	}
	return fm
}

// A skill the model may start on its own must not be able to write
// outside .review/. Nothing else checks this: a skill granted more would
// still load and run.
func TestOnlyThePacketSkillIsModelInvocable(t *testing.T) {
	packet := skillFrontmatter(t, "packet")
	if _, set := packet["disable-model-invocation"]; set {
		t.Error("packet: must be invocable by the model; the \"done\" rule depends on it")
	}
	if !strings.Contains(packet["description"], "before reporting a change complete") {
		t.Errorf("packet: the description does not say when to use it: %q", packet["description"])
	}
	const launcher = "Bash(${CLAUDE_PLUGIN_ROOT}/scripts/sdlc *)"
	want := map[string]bool{"Agent": true, launcher: true, "Write(.review/**)": true, "Edit(.review/**)": true}
	for _, tool := range strings.Split(packet["allowed-tools"], ", ") {
		if !want[tool] {
			t.Errorf("packet: grants %q; it may run the tool, start reviewers and write under .review/ only", tool)
		}
		delete(want, tool)
	}
	for tool := range want {
		t.Errorf("packet: does not grant %q", tool)
	}

	// The skills that write elsewhere, or that nothing asks a session to
	// run, stay with the user.
	for _, name := range []string{"init-project", "review"} {
		if skillFrontmatter(t, name)["disable-model-invocation"] != "true" {
			t.Errorf("%s: must disable model invocation", name)
		}
	}
}

// Every skill is a command its user can type. No test can ask a session
// which commands it has; the frontmatter is what decides it. A skill with
// user-invocable set to false, or with no description, would still load.
func TestEverySkillIsACommandTheUserCanRun(t *testing.T) {
	for _, name := range []string{"init-project", "review", "packet"} {
		fm := skillFrontmatter(t, name)
		if fm["description"] == "" {
			t.Errorf("%s: no description", name)
		}
		if v, set := fm["user-invocable"]; set && v != "true" {
			t.Errorf("%s: user-invocable is %q; the skill would not be listed as a command", name, v)
		}
	}
}

func skillBody(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("../../../skills/" + name + "/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The limit on restarting a round whose tree changed is an instruction:
// the tool keeps no count of refused attempts. This checks that the
// instruction is there, not that a session obeys it.
func TestPacketSkillLimitsRestartsAfterAChangedTree(t *testing.T) {
	body := skillBody(t, "packet")
	for _, want := range []string{
		"Do this once per round.",
		"If it refuses a second time for the same reason",
		"no packet was rendered for that round",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the packet skill does not say %q", want)
		}
	}
}

// What --no-fix, --run and a full run ask of a session is instruction:
// the tool cannot see whether the session edited a file or which task
// message it gave the verifier. This checks that the instructions are
// there, not that a session obeys them.
func TestPacketSkillDescribesFullRunsAndRenderingWithoutFixing(t *testing.T) {
	if hint := skillFrontmatter(t, "packet")["argument-hint"]; hint != `"[--full] [--no-fix] [--run <dir>] [--base <ref>] [--skip-checks]"` {
		t.Errorf("argument-hint is %s", hint)
	}
	body := skillBody(t, "packet")
	for _, want := range []string{
		// --full prepares a full run.
		"sdlc review prepare --full [--base <ref>] [--skip-checks] [--after <runId>]",
		// --run uses the prepared run and needs --no-fix.
		"sdlc review show --run <dir>",
		"`--run` must come with `--no-fix`",
		"report that the two must be given together and stop, reviewing nothing",
		// --no-fix changes nothing and runs one round.
		"With `--no-fix`, edit no project file at all, at any point.",
		"With `--no-fix`, skip this step: go to step 6 whatever the packet lists.",
		// The verify steps, the verifier's exact task and its one retry.
		"sdlc verify prepare --run <runDir>",
		"When `verifierNeeded` is `false` there is no important finding: go to step 4 without starting the verifier.",
		"agent type: `sdlc-review:verifier`",
		"task message, exactly: `Verify the findings at <input>.`",
		"sdlc verify validate --run <runDir>",
		"start the verifier one more time",
		"Do not retry a second time; if the verifier still fails",
		"Never write or correct a verdict yourself",
		// A refuted finding is not fixed.
		"a finding marked `[refuted]` is not one to fix",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the packet skill does not say %q", want)
		}
	}
}

// A subagent's write is allowed by an Edit rule, never by a Write rule
// alone (measured on a CI runner; see the add-ci-packet design). A skill
// that grants Write(<path>) without Edit(<path>) would work for no one.
func TestEveryWritePathRuleHasItsEditRule(t *testing.T) {
	for _, name := range []string{"init-project", "review", "packet"} {
		tools := skillFrontmatter(t, name)["allowed-tools"]
		granted := map[string]bool{}
		for _, tool := range strings.Split(tools, ", ") {
			granted[tool] = true
		}
		for tool := range granted {
			if path, ok := strings.CutPrefix(tool, "Write("); ok && !granted["Edit("+path] {
				t.Errorf("%s: grants %s without Edit(%s", name, tool, path)
			}
		}
	}
}
