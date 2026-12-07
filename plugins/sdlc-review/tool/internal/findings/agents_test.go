package findings

import (
	"os"
	"strings"
	"testing"
)

// The reviewers' limits live in their agent definitions, where nothing
// else checks them: a reviewer given Bash or the Agent tool would still
// load and run.
func TestAgentDefinitions(t *testing.T) {
	// The verifier is not a reviewer, and is held to the same limits: a
	// verifier that could edit code could make a finding untrue.
	models := map[string]string{DecisionDetector: "opus", ConformanceName: "sonnet", "correctness": "sonnet", "security": "sonnet", "verifier": "opus"}
	for _, name := range append(append([]string{}, Reviewers...), "verifier") {
		data, err := os.ReadFile("../../../agents/" + name + ".md")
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
		if fm["tools"] != "Read, Grep, Glob, Write" {
			t.Errorf("%s: tools are %q; reviewers and the verifier read, search and write one file", name, fm["tools"])
		}
		if fm["model"] != models[name] {
			t.Errorf("%s: model is %q, want %q", name, fm["model"], models[name])
		}
		if fm["omitClaudeMd"] != "true" {
			t.Errorf("%s: must not load the project's CLAUDE.md", name)
		}
		// Background reviewers outlive the runner skill's permissions.
		if fm["background"] != "false" {
			t.Errorf("%s: must run in the foreground", name)
		}
	}
}
