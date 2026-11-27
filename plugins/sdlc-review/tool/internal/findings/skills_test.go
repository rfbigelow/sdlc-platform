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
