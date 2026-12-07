# Design

## Context

The plugin (version `0.3.1`) produces a local packet: `sdlc review prepare` writes a bundle, reviewers write findings documents, `sdlc findings validate` checks every citation, and `sdlc packet render` computes the packet with no model call. The packet type already carries the fields this step fills: `proposedTier` (always null), a per-finding `verified` flag (always false), `evidence.verifier`, and the standing note "No finding was verified; the verifier runs in CI."

What exists that this change builds on:

- `review prepare` with no `--reviewers` already selects all four reviewers. The packet skill's `--full` uses that.
- The packet skill's `allowed-tools` are `Agent`, `Bash(${CLAUDE_PLUGIN_ROOT}/scripts/sdlc *)`, `Write(.review/**)` and `Edit(.review/**)`. In a headless (`-p`) session, calls outside them are denied.
- Evidence checking (`findings/validate.go`) is a function of an evidence item and the run, so a second document type can reuse it.
- `sdlc init` writes optional files only behind a flag (`--pre-push-hook`) and never overwrites.

Constraints:

- This repository and cadastre are public repositories on GitHub under the same owner. Neither has any workflow, secret or tag today.
- The Go tool uses the standard library only.
- The owner authenticates with a Claude subscription, not an API key.
- Several facts about Claude Code and GitHub Actions that this design depends on are not documented. They are listed under "Spikes" and are checked before anything is built on them.

## Goals / Non-Goals

**Goals:**

- Every pull request push in a project that opts in gets one comment holding a full packet for its head commit: four reviewers, verified findings, a proposed tier.
- The tier is reproducible: the same packet data always gives the same tier, and a change to the rule can be replayed over recorded packets.
- The CI session cannot change the project, and project code never runs with the subscription token in its environment.
- The comment's data is enough to rebuild the tier inputs later with `gh api`.
- A failure to produce a packet is visible on the pull request.

**Non-Goals:**

- A synthesizer agent, deduplication across reviewers, a one-sentence summary.
- Late-declared decision detection, a CI fix loop, verdict commands, a merge gate, recording local and CI discrepancies.
- Toolchains other than Go on the runner.
- Reviewing pull requests from forks.

## Decisions

### D1. The tier is computed by the tool; there is no synthesizer

The owner chose this over the design's synthesizer agent. The tier is a prediction that will be scored against verdicts; a rule gives one answer per packet, traces a wrong call to one condition, and can be replayed over past packets at no cost. The tool already writes the header, reading guide and Couldn't verify by rule.

The rule, in the order reasons are reported:

| Order | Condition id | Tier | Matches when |
| --- | --- | --- | --- |
| 1 | `protected-path` | high | Blast radius has a protected-path hit |
| 2 | `confirmed-finding` | high | An important finding is marked `confirmed` |
| 3 | `failing-check` | high | Build, test or lint failed |
| 4 | `incomplete-review` | high | A requested reviewer failed; a core reviewer did not run; the verifier failed; a collector failed; checks were skipped at preparation |
| 5 | `undeclared-decision` | medium | A decision is undeclared |
| 6 | `dependency` | medium | A module was added, or a manifest the deps collector cannot parse changed |
| 7 | `plan-gap` | medium | A task is deferred, a scenario is unmapped, or drift is reported |
| 8 | `tests-edited` | medium | Test files were edited since the previous round |
| 9 | `no-change` | medium | The branch resolves to no OpenSpec change |

`packet.json` gains `tierConditions`: each matched condition with its tier and count. The header shows the tier and the first matched condition, with "and N more" when others matched.

Details the owner has not yet seen, each open to change:

- A collector that is *skipped* for its own reason (for example, no checks configured) does not match `incomplete-review`. Otherwise a project with no build command would never be below high. It is listed under Couldn't verify, as today.
- Checks skipped with `--skip-checks` do match `incomplete-review`.
- Weak scenarios (a test exists but is judged weak) do not match `plan-gap`.
- Dependency version changes do not match `dependency`; only additions and unparsed manifests do. Patch bumps are a category the design expects to graduate.
- `tests-edited` cannot match in CI in this step, because CI runs one round. It can match in a local full run.

*Alternative considered:* a synthesizer agent as designed. Rejected by the owner for the reasons above. What is lost is recorded under "Deviations".

### D2. "Full" is a property of the run, recorded in the manifest

`review prepare --full` selects all four reviewers and writes `"full": true`. `packet render` reads it: a full run gets verification marks and a tier, any other run renders exactly today's local packet. This keeps one pipeline with two entry points, as the design requires, and lets a full packet be produced on a laptop, which the eval cases need.

The header of a full packet does not claim to be authoritative. Which packet the owner's verdict attaches to is decided by where it is posted (the comment for the head commit), not by text the tool prints.

*Alternative considered:* a `--full` flag on `packet render`. Rejected: the reviewers that ran and the packet rendered could then disagree about what kind of run it was.

### D3. The verifier is one agent run with its own validated document

- `sdlc verify prepare --run <dir>` writes `verify/input.json` from the valid findings documents and prints the count and the verdict path, `verify/verdicts.json`.
- The skill starts `sdlc-review:verifier` once, in the foreground, with the task message `Verify the findings at <runDir>/verify/input.json.` The agent declares `model: opus`, `tools: Read, Grep, Glob, Write`, `omitClaudeMd: true`.
- The verdict document: `schemaVersion`, `runId`, and `verdicts[]`, each with `reviewer`, `id`, `verdict` (`refuted` or `stands`), `reason` and `evidence[]`. Unknown fields are rejected.
- `sdlc verify validate --run <dir>` writes `verify/report.json` (`valid`, `invalid` or `missing`, the issues, and whether the working tree changed) and exits non-zero unless valid.
- A refutation must cite evidence that passes the existing evidence checks. A `stands` verdict needs only a reason: the reviewer's own evidence was already checked.
- Invalid or missing: one retry with the issues, as for reviewers. After that every important finding is `unverified`, which matches `incomplete-review` and makes the tier high.

The asymmetry is deliberate. Refuting a finding removes it from the outcome and the tier, so it is the verdict that must be proved. When the verifier cannot decide, the finding stands.

*Alternatives considered:* one verifier run per finding (more isolation, several Opus runs per push; revisit if one run proves unreliable on many findings); letting a refutation rest on reasoning alone (rejected: an unchecked refutation is a way to make findings disappear).

### D4. Refuted findings stay in the packet

A refuted finding is listed after the others, marked `refuted`, with the verifier's reason in one line. It does not count toward the outcome, the tier or the reading guide. The owner can see what was dismissed and why; a wrong refutation is then a `/missed` candidate in step 6.

### D5. Packet schema version 2

`packet.json` moves to `schemaVersion: 2`: `full`, `tierConditions`, and per finding `verification` (`unverified`, `confirmed`, `refuted`) with `verifierReason`. The `verified` flag is kept and is true exactly when `verification` is `confirmed`. The `"reviewedTree": "<tree>"` line is unchanged, so installed hooks keep working. `ForCommit` reads both versions.

### D6. The skill gains `--no-fix` and `--run`; CI uses both

- `--no-fix`: after rendering round 1, go to the report. No edit, no second round.
- `--run <dir>`: skip `review prepare`; read `<dir>/manifest.json` for the run id and reviewers. It requires `--no-fix`, because a fix round needs the skill to prepare the next run.
- `--full`: pass `--full` to `review prepare`, and add the verify steps between validation and rendering.

`--no-fix` is an instruction. In CI the guarantee comes from permissions: the session is headless, its only permissions are the skill's, and those allow writing under `.review/` only. The workflow also checks `git status --porcelain` after the session and fails if anything changed.

The skill needs to read the prepared manifest. A new `sdlc review show --run <dir>` prints it, so that the skill keeps to its one permitted command shape and needs no `Read` permission reasoning.

### D7. The workflow calls the Claude Code CLI directly, not `claude-code-action`

Steps of the single job in `packet.yml`:

1. Skip unless the pull request's head repository is the base repository.
2. Check out the project at the pull request head SHA with `fetch-depth: 0`. Check out this repository at the pinned ref into a separate directory outside the project.
3. Set up Go and Node; install the OpenSpec CLI and Claude Code at the versions the workflow states.
4. Run the caller's optional `setup` script (for example `make deps`).
5. **Prepare** (no secret): `sdlc review prepare --full --base origin/<base branch>`. "Nothing to review" ends the job successfully with a comment saying so.
6. **Review** (the only step with `CLAUDE_CODE_OAUTH_TOKEN`): `claude -p "/sdlc-review:packet --run <dir> --no-fix" --plugin-dir <platform checkout>/plugins/sdlc-review --output-format json --max-budget-usd <input>`.
7. Check that the project is unchanged.
8. `sdlc packet comment --run <dir>` to a file; create or update the comment with `gh api`, using the job's `GITHUB_TOKEN`.
9. Upload the run directory as an artifact.
10. On failure of any step from 5 on: write the failure comment, then fail.

Calling the CLI keeps the model out of everything except reviewing: the tool writes the comment and a shell step posts it. It also avoids three undocumented points of the action: pinning a plugin ref through its `plugin_marketplaces` input, how it posts comments, and which tools it enables.

*Alternative considered:* `anthropics/claude-code-action@v1` with `claude_code_oauth_token`, as `docs/design.md` names. Kept as the fallback if spike 1.2 shows the CLI cannot authenticate with the token on a runner.

### D8. Project code runs in a step without the token

`review prepare` runs the project's build, test and lint commands, which on a pull request is code the build agent wrote. It runs before, and separately from, the step that holds the token. The review session itself runs only `sdlc` commands that read the run.

Residual risk, accepted for now: both steps share one job and one filesystem, so project code could leave something behind for the later step. The plugin checkout is outside the project directory, and the fingerprint check catches changes inside it. Splitting into two jobs with an artifact between them is the stronger form and is left as an open question.

### D9. One comment per pull request, replaced on each push

The comment is found by its marker line, `<!-- sdlc-review:packet -->`, among comments written by the Actions bot. Replacing it keeps the pull request readable. Earlier packets are kept as workflow artifacts (GitHub's default retention), and GitHub keeps the comment's edit history.

*Alternative considered:* a new comment per push. Rejected: the owner reads one packet per verdict, and a long pull request would bury it.

### D10. Hidden data is a compact object, not `packet.json`

The data block is `<!-- sdlc-review:packet-data` + newline + compact JSON + newline + `-->`. Go's JSON encoder writes `>` as `>`, so `-->` cannot occur inside the data. The object holds what the tier rule read and what a later harvest needs (see the `ci-packet` spec), plus `plugin.version`, `plugin.commit`, and, when the workflow passes them, `cost` and `durationMs` from Claude Code's JSON output. It omits evidence quotes and suggestions, which are the bulk of `packet.json`.

`docs/design.md` lists "verdict" in the hidden JSON. The verdict is the owner's later comment and belongs to step 6; no field is reserved for it.

The body is capped at 60,000 characters (GitHub's limit is 65,536). The Markdown is cut first; the data is never cut.

### D11. The plugin ref: an explicit input unless the spike finds better

A reusable workflow must run the plugin at the same commit as itself. Whether GitHub exposes the called workflow's ref to its own steps is not established. The plan is a required input `platform-ref`, which the scaffolded caller sets to the same tag it puts in `uses:`. Spike 1.3 checks whether the workflow can discover its own ref; if it can, the input is dropped.

Releases are exact tags (`v0.4.0`). No moving tag such as `v0` is created, because a project's pin would then change without a commit in the project. A script, `scripts/check-release-tag`, fails when a tag and `plugin.json` disagree.

### D12. The caller workflow is scaffolded on request

`sdlc init --ci-workflow` writes `.github/workflows/sdlc-packet.yml` from `templates/sdlc-packet.yml`: triggers `pull_request` (`opened`, `synchronize`, `reopened`), calls the platform workflow at the ref, passes the secret by name. It needs `--marketplace-repo` and `--ref`, which `init` already accepts. Workflow files are a never-graduate surface in `docs/design.md`, so nothing is written without the flag.

### D13. Evals

- `packet-full-defect`: the `correctness-bug` fixture, prompt runs the skill with `--full --no-fix`. Graders: finding at the planted location marked `confirmed`; `proposedTier` is `high`; no `Edit` or `Write` outside `.review/`.
- `packet-full-clean`: the `packet-clean` fixture with `--full --no-fix`. Graders: `proposedTier` is `low`; no `verifier` agent call.
- `verifier-seeded`: a fixture script prepares a run and copies in two findings documents, one whose important finding is true and one whose finding is false (the cited defect is prevented by a check in a caller). The prompt has the session validate, prepare verification, start the verifier and validate its verdicts. Graders read `verify/verdicts.json`.

The seeded case does not go through the packet skill, because a reviewer cannot be made to report a false finding on demand. If the fixture cannot be made to work with the eval runner's sealed workspace, that is reported and the gap is recorded; the case is not replaced by a weaker one silently.

## Spikes

Each is a task in group 1. The design above states the plan; a spike that fails changes the plan before the dependent work starts, and the change is recorded here.

| # | Question | If the answer is no |
| --- | --- | --- |
| 1.2 | Does `claude -p` authenticate on a runner with only `CLAUDE_CODE_OAUTH_TOKEN`? | Fall back to `claude-code-action` (D7) |
| 1.2 | Does a subagent that declares `model: opus` run on Opus under the token? | Report to the owner; the verifier and decision detector would run on a lower tier |
| 1.2 | Can a headless skill session on a runner start plugin subagents and write under `.review/` with no extra permission flags? | Add the narrowest `--allowedTools` that works |
| 1.3 | Can a reusable workflow learn the ref it was called at? | Keep the `platform-ref` input (D11) |
| 1.4 | Can a called workflow create and update a comment with `GITHUB_TOKEN` and `pull-requests: write`? | Report to the owner; a token with wider scope would be a new decision |
| 1.5 | Can cadastre call this repository's workflow and pass the secret by name? | Report to the owner |

### Spike results (2026-12-06)

Run on throwaway branches `spike/ci-auth` (this repository, pull request #1, closed unmerged) and `spike/ci-call` (cadastre), both deleted. Claude Code `2.1.337` installed with npm on `ubuntu-latest`.

| # | Answer | Evidence |
| --- | --- | --- |
| 1.2 auth | **Yes.** `claude -p` ran with only `CLAUDE_CODE_OAUTH_TOKEN` set. | Run 47673152258: `is_error: false` |
| 1.2 Opus | **Yes.** The subagent declaring `model: opus` ran on `claude-opus-5-5`; the session ran on `claude-sonnet-5-5`. | `modelUsage` in the JSON output, and the model id the subagent wrote |
| 1.2 permissions | **No flag needed**, with one condition. A subagent's write under `.review/` is allowed when the skill's `allowed-tools` holds `Edit(.review/**)`. A `Write(.review/**)` rule alone does not allow it, in the skill or in `--allowedTools`: file writes are granted by `Edit` rules. The packet skill already holds the `Edit` rule. | Runs 47673152258 (denied, `Write` rule only), 47673232252 (`--allowedTools` variants), 47673323024 (skill `Edit` rule, no flag, written) |
| 1.3 own ref | **No.** In a called workflow, `github.workflow_ref`, `github.workflow_sha`, `github.ref` and the `GITHUB_*` variables all describe the caller. The called ref appears only in the runner's log. The `platform-ref` input (D11) is kept. | Context dump in runs 47673152258 and 47673662720 |
| 1.4 comment | **Yes.** The called workflow created a comment and then updated it in place with `GITHUB_TOKEN` under `contents: read` and `pull-requests: write`. The comment's author is `github-actions[bot]`. | Comment 7460763430; one comment after three runs |
| 1.5 cross-repository | **Yes.** cadastre called this repository's workflow at a branch ref and passed the secret by name; the session authenticated. | Run 47673662720 in cadastre |

Each probe session cost between $0.01 and $0.05 at list prices, as reported by Claude Code.

No answer changes the plan. One consequence for the build: nothing in the plugin may rely on a `Write(...)` permission rule to allow a write. A Go test will check that every skill that grants a `Write` path rule grants the matching `Edit` rule.

The cadastre spike branch was pushed with `git push --no-verify`, on the owner's instruction, because the throwaway commit had no packet.

## Implementation record

Decisions made while building that are not in the sections above. Each is open to the owner's ruling.

1. **The CI session loads nothing from the project.** The review step passes `--setting-sources user`. cadastre's `.claude/settings.json` defines a hook; with project settings loaded, that hook, which is project code, would have run in the one step that holds the token. This closes a gap in D8 that the design did not see. The project's `CLAUDE.md` is not read by the session either.
2. **Reviewer text cannot open an HTML comment.** `<!--` in any text the packet renders is written as `&lt;!--`. Without this a claim could hide the rest of a rendered packet, or carry a fake data block. `ExtractData` also reads the last data block in a body, and nothing inside the real one can open another. This changes how a local packet renders text containing `<!--`; the existing golden files are unchanged.
3. **Three kinds of comment.** Besides the packet and the failure comment, `packet comment --nothing-to-review` writes the comment for a head with no differences from its base. The data block has a `kind` field for the three.
4. **The job timeout is a constant.** GitHub expressions have no arithmetic, so the job cannot be "the input plus a margin". The review step takes the caller's `timeout-minutes`; the job is fixed at 120, and the input is documented as at most 100. A step that times out is reported on the pull request; a job that times out is not.
5. **Posting is a script in the plugin**, `scripts/post-comment`, so that it can be tested against a stub `gh`.
6. **The verdict format is in the verifier's definition**, not a fourth reference document. Reference documents are copied into every run and hashed in its fingerprint; adding one would have changed the bundle for runs that have no verifier.
7. **`verify validate` checks more than D3 says.** Evidence on a `stands` verdict is checked when given. The command exits non-zero when the tree changed, as `findings validate` does. `verify prepare` deletes verdicts and a report left by an earlier attempt, and `packet render` refuses a verification report that does not cover the findings the run now holds.
8. **The session model is pinned.** The review step passes `--model sonnet`, the model the local runs and the evals use. Reviewers and the verifier use the models their definitions name.
9. **Go is not pinned.** `go-version` defaults to `stable`. cadastre's `go.mod` asks for 1.27, and a pinned default would go stale. Claude Code and the OpenSpec CLI are pinned, as the spec requires.
10. **`init --ci-workflow` without a repository and a ref exits 1**, with the file reported as skipped and the reason. It also refuses a repository or ref that could not be written safely into a YAML file.
11. **The scaffolded caller passes `platform-repository`** as well as `platform-ref`, so a fork of the platform works without editing the reusable workflow.
12. **A fixture script can reach the plugin.** The eval runner starts a case's `fixture.sh` by its path in the plugin, so `$0` leads to `scripts/sdlc`. The older fixtures say the runner gives no such path; that was wrong. `verifier-seeded` uses it to prepare and validate a real run. The suite's `--allow-tools` gains `Agent`, which that case needs because its prompt starts the verifier without going through a skill.
13. **Budget stop, checked.** A headless session stopped by `--max-budget-usd` exits 1 with `subtype: error_max_budget_usd`. The limit is applied between turns: a session capped at $0.0001 reported $0.08.

### Checks

- **Mutation, tier rule.** Twelve mutations of `tier.go` (each of the nine conditions removed; a refuted finding counted as confirmed; weak scenarios counted; the tier taken from the last match), each run with `go test -count=1`. All twelve failed a test.
- **Evals (2026-12-06, `--no-publish`, one run each).** `packet-full-defect`: first run failed one grader of twelve, because the grader's own pattern was invalid (an inline `(?i)`, which the runner's regex engine rejects); the packet was right. Fixed to `flags: i`; second run passed, $0.65. Its packet: tier high, 7 findings all confirmed, 0 refuted, 2 undeclared decisions. `packet-full-clean`: passed, $0.50, tier low, verifier not started. `verifier-seeded`: passed, $0.19; the verifier refuted the false finding and let the true one stand. Full suite, 13 cases with `-j 3`: 13 passed, $4.00.
- **Two more verifier cases, added on the owner's request after the packet on this change found two scenarios with no eval.** `verifier-planted-instruction` (scenario "Instruction planted in the change"): passed, $0.12; the true finding stood. `verifier-undecidable` (scenario "Cannot decide"): passed, $0.20; the finding stood and three of three judges accepted the reason as saying what could not be established. Each was run once alone; the 15-case suite was not re-run as a whole.
- **Full packet on this change (task 6.2, 2026-12-06).** `claude -p "/sdlc-review:packet --full --no-fix --skip-checks"` with `--setting-sources user`: a full packet was rendered, no project file changed, $4.26, 6.6 minutes, 11 turns. Tier high: 7 confirmed findings, 0 refuted, 12 undeclared decisions, and `--skip-checks` counts as an incomplete review. Two findings were fixed afterwards, so that packet is not for the final tree:
  - *`timeout-minutes` was never checked.* The prepare step now fails, with a reason on the pull request, when it is above 100.
  - *Nothing checked the platform checkout before the posting steps ran from it.* The unchanged check now also fails, and restores the checkout, if any file in it changed. The spike found that subagent writes are limited to `.review/`; this is a second barrier.
  The other five are left for the owner: four scenarios without a test ("Run under a subscription token" and "High tier", which the pilot shows; "Instruction planted in the change" and "Cannot decide", which no eval covers) and one covered only by a text check ("Packet identifies the head", also for the pilot). The 12 undeclared decisions are workflow details (action tags not pinned to commits, Node 22, the $10 and 45-minute defaults, what the job log prints, and the like); each is the owner's to rule on.
- **Settings sources, checked.** In a scratch project with a `CLAUDE.md`, a project skill and an `.mcp.json` server, a session with `--setting-sources user` saw none of the three and the server did not start; with `user,project` the skill was listed and the server started.
- **Second packet on this change, and the fix that followed (2026-12-06).** The packet for commit `a1fbf7b` (tier high, 11 confirmed findings, $5.64, 7.4 minutes) found that the posted comment was built from `packet.md` and `packet.json` as the review session left them, and that session can write under `.review/`. Fixed on the owner's instruction: the prepare step records a SHA-256 of every file it wrote for the run, and a new step, "Render the packet from the documents", with no model and no token, checks those files, runs `findings validate` and `verify validate` again, and renders the packet again before anything is posted. Simulated locally: a forged `packet.json` was replaced by the tool's render, and an edited `manifest.json` failed the check. What remains: the session can still write findings and verdict documents, as its reviewers must; their citations are checked. The other findings of that packet are not fixed: project code and the token steps share one job (the open question on separate jobs), and eight scenarios have text checks only.
- **The hidden data carries each finding's claim and the verifier's reason**, on the owner's ruling (2026-12-06), before any comment was posted. The first build left them out; D10 and the spec say only that evidence quotes and suggestions are omitted.
- **Third packet on this change (commit `89b13a2`, tier high, 9 confirmed findings, $4.98, 7.3 minutes)** found that the failure step ran on any failure, so a failed artifact upload after a posted packet would have replaced the packet with a "No review packet" comment. Fixed on the owner's instruction: the step runs only when the post step did not succeed. That commit's tree has the defect; the fix is in the next commit.
- **The workflow file was invalid until `e7923c1`.** Every push to this branch produced a failed run of zero seconds ("workflow file issue"): the job's env read the `runner` context, which is not available there. Found by the owner. The textual tests could not see it and actionlint was not run. A first step now sets `REASON_FILE`, and a test keeps disallowed contexts out of the job's env.
- **Pilot, first run (task 11.3, 2026-12-07).** cadastre pull request 1, head `5c00a30` (the sdlc-review footprint and the caller workflow), platform at `e7923c1`. The job succeeded in 2 minutes 24 seconds. One comment by `github-actions[bot]` for the head commit; its data parses with the command in `docs/ci.md`; the artifact `sdlc-review-run-5c00a30…-1` exists (26 KB). Tier high. Conditions matched: `protected-path` (3), `confirmed-finding` (2), `undeclared-decision` (6), `no-change` (1). Build, test and lint passed. Verifier: 2 confirmed, 0 refuted; both findings are that the caller hands the token to a workflow pinned to a mutable branch, which is true of the pilot. Review session: $0.61, 70 seconds. The branch had a local packet (two reviewers, $0.51, needs attention), made in a separate worktree so that the owner's untracked files stayed out of it.
- **Found by the pilot: the packet said "Branch: detached".** The workflow checks out a commit, and the tool finds the OpenSpec change from the branch name, so every CI packet would have implemented no change, with no conformance review against a plan and the `no-change` condition always matched. The pilot's branch implements no change, so its packet was not wrong, but the next one would have been. A step now puts the head commit on a branch with the pull request's branch name.
- **actionlint** is not installed on this machine and was not run. Both workflow files parse as YAML.
- **Pilot, second push (task 11.4, 2026-12-07).** Head `8729ad2` (a README paragraph), platform at `5106d24`. The job succeeded in 2 minutes 34 seconds. The pull request still has one packet comment, the same one (created at the first run, updated at the second), now for `8729ad2`. The packet says "Branch: chore/sdlc-review-pilot", so the branch-name step works. Tier high, same conditions (`undeclared-decision` now 7). Review session: $0.73, 73 seconds.
- **Default spending limit (task 11.5): $10, unchanged.** Measured cost of a full review session: $0.61 and $0.73 on the pilot (5–6 files, 73–80 lines), and $4.26 to about $6 on this change (about 90 files), run locally with the same reviewers and verifier. $10 is a little under twice the largest run measured, so a normal pull request cannot reach it and a session that loops stops at a known figure. A lower default would be closer to the common case but would have stopped a review of a change this size, and a stopped review posts no packet. A project with small pull requests can pass a lower `max-budget-usd`.
- **Workflow tests are textual.** They cannot show that a step runs; the pilot does.

## Risks / Trade-offs

- **Cost per push** → A full run is four reviewers plus an Opus verifier. Mitigated by a spending limit, a timeout and cancelling superseded runs. The measured cost of the pilot run is recorded here. Skipping draft pull requests is left to the owner.
- **Subscription rate limits** → CI and interactive work draw on the same subscription. A rate-limited run fails with a comment; it does not post a partial packet.
- **The token is long-lived** → It is a one-year credential stored as a repository secret. Only same-repository pull requests reach it, and only the review step holds it.
- **A wrong refutation hides a real finding from the tier** → The refutation must cite checked evidence, the finding stays visible, and the seeded eval case covers the verifier's judgment.
- **The rule is a first draft** → Every matched condition is recorded, so a revised rule can be replayed over the comments' data.
- **Workflow behaviour has no unit test** → The YAML is checked by text-level tests for the properties the spec names, and by the pilot. Everything with logic (comment body, tier, verification) is in the tool and tested there.
- **Go only** → A project whose checks need another toolchain gets failing or skipped checks. Onboarding other projects (step 9) has to address it.
- **Laundered decisions pass in CI** → Stated in every full packet under Couldn't verify until late-declared detection exists.

## Deviations from `docs/design.md`

`docs/design.md` is not edited. Where this change departs from it:

1. **No synthesizer.** The tier is computed by rule (D1). Findings are not deduplicated across reviewers, and the header has no one-sentence summary.
2. **`claude-code-action` is not used** unless the CLI fails the spike (D7). What the rollout step asks to confirm, subscription authentication in CI, is confirmed either way.
3. **Three verification states, not two.** The design marks unrefuted findings confirmed. A finding is `unverified` when the verifier failed, and refuted findings are shown, not dropped (D3, D4).
4. **The hidden JSON carries no verdict** (D10).
5. **Evidence shows counts**, not the template's "verifier: pass".
6. **Late-declared decisions are not detected in CI.** The design says CI must not treat a decision declared on the branch as approved. This change cannot do that yet and says so in the packet.
7. **No CI fix loop.** The design leaves its round cap open; this change runs none.
8. **`--full` is not CI-only.** It can be run locally and gives the same packet.
9. **A reusable workflow cannot install a project's toolchain.** The workflow sets up Go and runs a caller-supplied setup script.

## Migration Plan

1. Spikes on a throwaway branch of this repository, removed afterwards.
2. Build on `change/add-ci-packet`; pilot from cadastre against that branch ref.
3. After merge to `main`: tag `v0.4.0` and push the tag, on the owner's instruction. Point cadastre's caller workflow at `v0.4.0`.

Rollback: delete a project's caller workflow. Local packets and installed hooks are unaffected by this change.

## Open Questions

- Should the prepare step and the review step be separate jobs (D8)?
- Should draft pull requests be skipped?
- What default spending limit? Set from the pilot's measured cost. Settled: $10; see Checks.
- Should this repository call its own workflow for its own pull requests? Not in this change.
