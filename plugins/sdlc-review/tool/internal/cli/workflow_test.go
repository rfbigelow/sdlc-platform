package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The packet workflow has no test that runs it: only GitHub can. These
// tests read it as text for the properties that keep the Claude token
// away from project code, and the pilot covers the rest.
func workflowText(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs("../../../../../.github/workflows/packet.yml")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skip("not in the platform repository")
	}
	return string(data)
}

// step returns the text of the step with the given name, up to the next
// step.
func step(t *testing.T, wf, name string) string {
	t.Helper()
	i := strings.Index(wf, "      - name: "+name+"\n")
	if i < 0 {
		t.Fatalf("the workflow has no step named %q", name)
	}
	rest := wf[i+1:]
	if j := strings.Index(rest, "\n      - "); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

func TestPacketWorkflowIsCallableAndAsksForLittle(t *testing.T) {
	wf := workflowText(t)
	for _, want := range []string{
		"on:\n  workflow_call:\n",
		"    secrets:\n      CLAUDE_CODE_OAUTH_TOKEN:\n        description: A Claude subscription token from `claude setup-token`.\n        required: true\n",
		"permissions:\n  contents: read\n  pull-requests: write\n\njobs:",
		"      platform-ref:\n",
		"        required: true\n",
		"      max-budget-usd:\n",
		"      timeout-minutes:\n",
		"      setup:\n",
		"      claude-code-version:\n",
		"      openspec-version:\n",
		"      cancel-in-progress: true\n",
		"      group: sdlc-review-packet-${{ github.repository }}-${{ github.event.pull_request.number }}\n",
		// Pull requests from forks are skipped.
		"    if: github.event.pull_request.head.repo.full_name == github.repository\n",
		// The head commit, with history, and no token left in git's config.
		"          ref: ${{ github.event.pull_request.head.sha }}\n          fetch-depth: 0\n          path: project\n          persist-credentials: false\n",
	} {
		if !strings.Contains(wf, want) {
			t.Errorf("packet.yml lacks:\n%s", want)
		}
	}
	// No permission beyond the two.
	if n := strings.Count(wf, ": write"); n != 1 {
		t.Errorf("%d write permissions, want 1", n)
	}
	for _, bad := range []string{"ANTHROPIC_API_KEY", "@latest", "secrets: inherit", "pull_request_target", "bypassPermissions", "--dangerously"} {
		if strings.Contains(wf, bad) {
			t.Errorf("packet.yml contains %q", bad)
		}
	}
	// Every optional input has a default: only platform-ref is required.
	inputs := wf[strings.Index(wf, "    inputs:\n"):strings.Index(wf, "    secrets:\n")]
	if req, def := strings.Count(inputs, "required: true"), strings.Count(inputs, "        default: "); req != 1 || def != strings.Count(inputs, "        type: ")-1 {
		t.Errorf("inputs: %d required, %d defaults for %d inputs", req, def, strings.Count(inputs, "        type: "))
	}
}

func TestPacketWorkflowKeepsTheTokenAwayFromProjectCode(t *testing.T) {
	wf := workflowText(t)
	// The secret is used in one step.
	if n := strings.Count(wf, "${{ secrets."); n != 1 {
		t.Fatalf("%d uses of a secret, want 1", n)
	}
	review := step(t, wf, "Review")
	if !strings.Contains(review, "CLAUDE_CODE_OAUTH_TOKEN: ${{ secrets.CLAUDE_CODE_OAUTH_TOKEN }}") {
		t.Fatal("the review step does not hold the token")
	}
	// The project's commands run before it, in steps that do not.
	prepare, setup := strings.Index(wf, "      - name: Prepare the review\n"), strings.Index(wf, "      - name: Project setup\n")
	at := strings.Index(wf, "      - name: Review\n")
	if prepare < 0 || setup < 0 || prepare > at || setup > at {
		t.Errorf("order: setup %d, prepare %d, review %d", setup, prepare, at)
	}
	if !strings.Contains(step(t, wf, "Prepare the review"), `"$SDLC" review prepare --full --base "origin/$BASE_REF"`) {
		t.Error("the prepare step does not prepare a full run against the base branch")
	}
	// The session: the prepared run, no fixing, no project settings (so
	// no project hooks or instructions), nothing allowed beyond the skill.
	for _, want := range []string{
		`claude -p "/sdlc-review:packet --run $RUN_DIR --no-fix"`,
		"--setting-sources user",
		`--plugin-dir "$PLUGIN"`,
		`--max-budget-usd "$BUDGET"`,
		"timeout-minutes: ${{ inputs.timeout-minutes }}",
	} {
		if !strings.Contains(review, want) {
			t.Errorf("the review step lacks %q", want)
		}
	}
	for _, bad := range []string{"--allowedTools", "--allowed-tools", "--permission-mode"} {
		if strings.Contains(review, bad) {
			t.Errorf("the review step grants permissions with %q", bad)
		}
	}
	// The plugin is checked out beside the project, not inside it.
	if !strings.Contains(wf, "          path: platform\n") || !strings.Contains(wf, "PLUGIN: ${{ github.workspace }}/platform/plugins/sdlc-review\n") {
		t.Error("the plugin is not run from a checkout beside the project")
	}
	// After the session the project must be as it was checked out.
	if !strings.Contains(step(t, wf, "Check that the project is unchanged"), "git status --porcelain -- . ':(exclude).review'") {
		t.Error("nothing checks that the project is unchanged")
	}
}

func TestPacketWorkflowReportsFailureAndKeepsTheRun(t *testing.T) {
	wf := workflowText(t)
	failure := step(t, wf, "Say that no packet was produced")
	for _, want := range []string{"if: failure()", `packet comment --failure "$step" --head "$HEAD_SHA"`, `"$POST" "$RUNNER_TEMP/failure.md"`} {
		if !strings.Contains(failure, want) {
			t.Errorf("the failure step lacks %q", want)
		}
	}
	if !strings.Contains(step(t, wf, "Review"), "reached its spending limit") {
		t.Error("a session stopped by its budget is not reported as such")
	}
	keep := step(t, wf, "Keep the run")
	if !strings.Contains(keep, "actions/upload-artifact@") || !strings.Contains(keep, "include-hidden-files: true") || !strings.Contains(keep, "if: always()") {
		t.Errorf("the run is not kept as an artifact:\n%s", keep)
	}
	post := step(t, wf, "Post the packet")
	if !strings.Contains(post, `packet comment --run "$RUN_DIR"`) || !strings.Contains(post, `--plugin-commit "$(git -C platform rev-parse HEAD)"`) {
		t.Errorf("the post step:\n%s", post)
	}
}

// stubGH puts a fake gh on PATH that logs its arguments and answers the
// comment listing with the given ids, written as a printf format (one id
// and "\n" for each).
func stubGH(t *testing.T, existing string) (log string) {
	t.Helper()
	dir := t.TempDir()
	log = filepath.Join(dir, "log")
	script := `#!/bin/sh
echo "gh $*" >> "` + log + `"
case "$*" in
  *"/comments --paginate"*) printf '` + existing + `' ;;
  *PATCH*) echo "updated" ;;
  *POST*) echo "created" ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func TestPostCommentCreatesOnceThenUpdates(t *testing.T) {
	script := filepath.Join(pluginRoot, "scripts", "post-comment")
	dir := t.TempDir()
	body := filepath.Join(dir, "body.md")
	if err := os.WriteFile(body, []byte("<!-- sdlc-review:packet -->\nPacket.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	post := func(env []string, args ...string) (int, string) {
		cmd := exec.Command(script, args...)
		cmd.Env = append(os.Environ(), env...)
		out, err := cmd.CombinedOutput()
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode(), string(out)
		} else if err != nil {
			t.Fatal(err)
		}
		return 0, string(out)
	}
	env := []string{"SDLC_REPO=o/r", "SDLC_PR=7"}

	log := stubGH(t, "")
	if code, out := post(env, body); code != 0 || !strings.Contains(out, "created") {
		t.Fatalf("first post: exit %d: %s", code, out)
	}
	calls, _ := os.ReadFile(log)
	if !strings.Contains(string(calls), "-X POST repos/o/r/issues/7/comments -F body=@"+body) || strings.Contains(string(calls), "PATCH") {
		t.Errorf("first post called:\n%s", calls)
	}
	// It looks only at the Actions bot's comments that start with the marker.
	if !strings.Contains(string(calls), `select(.user.login == "github-actions[bot]") | select(.body | startswith("<!-- sdlc-review:packet -->"))`) {
		t.Errorf("the listing does not filter by author and marker:\n%s", calls)
	}

	log = stubGH(t, `41\n42\n`)
	if code, out := post(env, body); code != 0 || !strings.Contains(out, "updated") {
		t.Fatalf("second post: exit %d: %s", code, out)
	}
	calls, _ = os.ReadFile(log)
	if !strings.Contains(string(calls), "-X PATCH repos/o/r/issues/comments/41 -F body=@"+body) || strings.Contains(string(calls), "POST") {
		t.Errorf("second post called:\n%s", calls)
	}

	// Nothing is posted that is not a packet comment, and nothing
	// without a destination.
	log = stubGH(t, "")
	other := filepath.Join(dir, "other.md")
	os.WriteFile(other, []byte("Hello.\n"), 0o644)
	if code, _ := post(env, other); code != 2 {
		t.Errorf("a body without the marker: exit %d", code)
	}
	if code, _ := post(env, filepath.Join(dir, "absent.md")); code != 2 {
		t.Errorf("a missing body: exit %d", code)
	}
	if code, _ := post([]string{"SDLC_REPO=", "SDLC_PR=7"}, body); code == 0 {
		t.Error("posted with no repository")
	}
	if calls, _ := os.ReadFile(log); len(calls) != 0 {
		t.Errorf("gh was called for a refused post:\n%s", calls)
	}
}

// The marker the script looks for is the one the tool writes.
func TestPostCommentUsesTheToolsMarker(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(pluginRoot, "scripts", "post-comment"))
	if err != nil {
		t.Fatal(err)
	}
	_, out, _ := run(t, "packet", "comment", "--nothing-to-review", "--head", "abc")
	marker, _, _ := strings.Cut(out, "\n")
	if marker == "" || strings.Count(string(data), marker) != 2 {
		t.Errorf("post-comment does not use the marker %q in its check and its filter", marker)
	}
}

// A review allowed to run past the job's fixed limit would be killed
// with the job, before the failure comment is posted.
func TestPacketWorkflowRefusesATimeoutPastTheJobLimit(t *testing.T) {
	wf := workflowText(t)
	if !strings.Contains(wf, "\n    timeout-minutes: 120\n") {
		t.Error("the job's limit is no longer 120 minutes; the check in the prepare step assumes it")
	}
	prepare := step(t, wf, "Prepare the review")
	check := strings.Index(prepare, `[ "$REVIEW_TIMEOUT" -gt 100 ]`)
	run := strings.Index(prepare, "review prepare --full")
	if check < 0 || run < 0 || check > run {
		t.Error("the prepare step does not refuse a timeout above 100 before it prepares the run")
	}
}

// The steps that post run the tool from the platform checkout with a
// token that can write to the pull request.
func TestPacketWorkflowChecksThePlatformCheckoutBeforePosting(t *testing.T) {
	wf := workflowText(t)
	unchanged := step(t, wf, "Check that the project is unchanged")
	if !strings.Contains(unchanged, `git -C "$platform" status --porcelain --ignored`) ||
		!strings.Contains(unchanged, `git -C "$platform" reset -q --hard`) {
		t.Error("the step does not check and restore the platform checkout")
	}
	if strings.Index(wf, "- name: Check that the project is unchanged") > strings.Index(wf, "- name: Post the packet") {
		t.Error("the check comes after the packet is posted")
	}
}

// The review session can write under .review/, so the packet it leaves
// there must not be the one that is posted.
func TestPacketWorkflowRendersThePacketAgainBeforePosting(t *testing.T) {
	wf := workflowText(t)
	prepare := step(t, wf, "Prepare the review")
	if !strings.Contains(prepare, `sha256sum) > "$RUNNER_TEMP/bundle.sha256"`) {
		t.Error("the prepare step does not record the prepared files")
	}
	render := step(t, wf, "Render the packet from the documents")
	order := []string{
		`sha256sum --check --quiet "$RUNNER_TEMP/bundle.sha256"`,
		`"$SDLC" findings validate --run "$RUN_DIR"`,
		`"$SDLC" verify validate --run "$RUN_DIR"`,
		`"$SDLC" packet render --run "$RUN_DIR"`,
	}
	at := -1
	for _, want := range order {
		i := strings.Index(render, want)
		if i < 0 || i < at {
			t.Errorf("the render step lacks %q, or has it out of order", want)
		}
		at = i
	}
	for _, secret := range []string{"CLAUDE_CODE_OAUTH_TOKEN", "github.token", "GH_TOKEN"} {
		if strings.Contains(render, secret) {
			t.Errorf("the render step holds %s", secret)
		}
	}
	r, p := strings.Index(wf, "- name: Render the packet from the documents"), strings.Index(wf, "- name: Post the packet")
	u := strings.Index(wf, "- name: Check that the project is unchanged")
	if !(u < r && r < p) {
		t.Error("the render step is not between the unchanged check and the post")
	}
	if !strings.Contains(wf, `if [ "$RENDER" = failure ]; then step="rendering the packet"; fi`) {
		t.Error("a failed render is not named in the failure comment")
	}
}

// A failure after the packet was posted, such as the artifact upload,
// must not replace the packet with a comment saying there is none.
func TestPacketWorkflowKeepsAPostedPacketWhenALaterStepFails(t *testing.T) {
	wf := workflowText(t)
	failure := step(t, wf, "Say that no packet was produced")
	if !strings.Contains(failure, "if: failure() && steps.post.outcome != 'success'\n") {
		t.Error("the failure comment is not limited to runs whose packet was not posted")
	}
	if !strings.Contains(step(t, wf, "Post the packet"), "id: post\n") {
		t.Error("the post step has no id for the failure step to read")
	}
}

// GitHub rejects the whole file when a job's env reads a context that is
// not available there. Only these are: github, needs, strategy, matrix,
// vars, secrets, inputs.
func TestPacketWorkflowJobEnvReadsOnlyAllowedContexts(t *testing.T) {
	wf := workflowText(t)
	i := strings.Index(wf, "\n    env:\n")
	j := strings.Index(wf, "\n    steps:\n")
	if i < 0 || j < i {
		t.Fatal("cannot find the job's env")
	}
	for _, line := range strings.Split(wf[i:j], "\n") {
		for _, ctx := range []string{"runner.", "steps.", "env.", "job."} {
			if strings.Contains(line, "${{ "+ctx) {
				t.Errorf("the job's env reads the %s context, which GitHub does not allow there: %s", strings.TrimSuffix(ctx, "."), strings.TrimSpace(line))
			}
		}
	}
	if !strings.Contains(wf, `echo "REASON_FILE=$RUNNER_TEMP/sdlc-reason.txt" >> "$GITHUB_ENV"`) {
		t.Error("no step sets REASON_FILE")
	}
}

// A checkout by commit leaves HEAD detached, and the tool finds the
// OpenSpec change from the branch name.
func TestPacketWorkflowChecksOutTheBranchByName(t *testing.T) {
	wf := workflowText(t)
	name := step(t, wf, "Name the branch")
	if !strings.Contains(name, "HEAD_REF: ${{ github.head_ref }}") || !strings.Contains(name, `git checkout -q -B "$HEAD_REF" "$HEAD_SHA"`) {
		t.Error("the step does not put the head commit on a branch with the pull request's branch name")
	}
	if strings.Contains(name, "run: git checkout -q -B ${{") {
		t.Error("the branch name is written into the script instead of passed through the environment")
	}
	if strings.Index(wf, "- name: Name the branch") > strings.Index(wf, "- name: Prepare the review") {
		t.Error("the branch is named after the review is prepared")
	}
}
