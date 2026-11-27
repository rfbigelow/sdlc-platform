# Design

## Context

See `proposal.md` for motivation. Today the plugin can prepare a review bundle, run four reviewers, and validate what they wrote; `.review/latest.json` holds a validation report. Nothing renders a packet, nothing counts review rounds, and both file-writing skills are user-invoked only.

Three choices were settled with the owner before this was written:

- The build session runs the packet itself, as part of "done".
- The tool renders the packet. The synthesizer stays in step 5.
- The pre-push check is a git hook.

Checked before writing: `docs/design.md` (packet template, the local column of "Local and CI runs", decision laundering); the existing `review` and `findings` packages; and the pilot, cadastre, which has a `CLAUDE.md` with a "Verifying your work" section, a GitHub remote, no git hooks, and its own Claude Code hook that locks test files.

What was learned in step 3 constrains this design: a skill's `allowed-tools` reach the subagents it starts but last only for the turn that invoked it, reviewers must run in the foreground, and a full four-reviewer round on this repository cost about $3.

## Goals / Non-Goals

**Goals:**

- A packet the owner can read in two minutes, in which every value is traceable to a fact or a validated finding.
- A build session that cannot report "done" by the rules without having produced one.
- A fix loop whose cap is enforced by the tool, not by the session's own count.

**Non-Goals:**

- Authority. The local packet is advisory; the packet that the owner's verdict attaches to is CI's, in step 5.
- A proposed tier, a verifier pass, or deduplication across reviewers.
- Stopping a determined author session from gaming the loop. The local path makes the honest route the easy one and records what happened; CI recomputes from scratch.
- Preventing test edits during fixes. They are reported.

## Corrections to docs/design.md

`docs/design.md` is left as written. These are the places where it is wrong, outdated or silent for this step.

| # | docs/design.md says | Finding | This change |
|---|---|---|---|
| 1 | The packet is written by the synthesizer | The synthesizer is scheduled for step 5, and principle 4 already says facts are computed, never generated | The local packet is rendered by the tool. Sections the synthesizer owns (tier, summary sentence) are named as absent; the reading guide is derived by a fixed rule |
| 2 | Findings are "each marked confirmed or not" | Confirmation is the verifier's, in step 5 | Every finding in a local packet is marked unverified, and Couldn't verify says so |
| 3 | "Pre-push check that a packet exists for HEAD" | Reviews run on the working tree, before the commit exists, so a packet cannot be keyed by commit ID | A packet records the git tree it reviewed; a commit has a packet when its tree is identical (Decision 4) |
| 4 | Local trigger: "part of done in CLAUDE.md" | The `plugin-distribution` spec forbade the model from invoking any skill that writes files | That rule is narrowed to skills that write outside `.review/` (Decision 6) |
| 5 | "Fix loop: capped at 2 rounds" | Silent on what a round is, and on who counts | A round is one review. Two fix rounds means at most three reviews, and the tool refuses a fourth (Decision 3) |
| 6 | Evidence includes "test-count change" and Blast radius "public API changes ... schema/config changes" | No collector computes these; they were left out of step 2 | Named in the packet as not computed. "Tests edited during fix" is computed, from the rounds |
| 7 | `hooks/` holds a "test-edit block during fixes" | A plugin hook would act on every session in every project that enables the plugin, and the pilot already has its own | Not built. Test edits between rounds are reported in Evidence |
| 8 | "When the local loop finds an undeclared decision, the agent may record it in design.md" | That is the laundering the same paragraph warns about, and late-declared detection does not exist yet to catch it | The skill forbids it: undeclared decisions go to the owner (Decision 7) |

## Decisions

### 1. The packet is rendered by the tool

`sdlc packet render --run <dir>` reads `manifest.json`, `facts.json`, `report.json` and the valid findings documents, and writes `packet.json` then `packet.md` from it. A new `tool/internal/packet` package holds the model and the renderer.

Rendering is a pure function of the run directory: no clock, no model, map iteration sorted. That is what lets a test assert byte-identical output and lets the owner trust that a line in the packet is a line in a file.

*Alternative considered:* bring the synthesizer forward. Rejected with the owner: it adds a model session to every round, it is the component the design most wants evaluated (it "invents nothing"), and none of what it adds (tier, deduplication, ranking) is needed for an advisory packet from two reviewers.

`render` refuses a run with no `report.json` or with `workingTreeUnchanged: false`: a packet for a tree that moved during review would describe code that no longer exists. It does render when a reviewer failed, because "the decision detector failed" is something the owner needs to see; the failure goes in Couldn't verify and makes the outcome `needs attention`.

### 2. Packet content

```markdown
## Review packet — add-store (local, advisory)
**Outcome:** needs attention — 1 important finding, 1 undeclared decision
**Implements:** openspec/changes/add-store · **Base:** main (0120db4) · **Reviewed:** tree 9f3c2ab on commit 0120db4 · **Round:** 2 of 3
**Reviewers:** decision-detector, conformance · **Proposed tier:** not proposed for a local packet

### Decisions detected
| Decision | Where | Declared? | Reversible? | Alternatives |
|---|---|---|---|---|
| Adds github.com/google/uuid | go.mod | No | Costly | Standard library |
| Records stored as JSON Lines | store/store.go:6-13 | Yes | Costly | SQLite |

### Conformance
Tasks: 3 done, 0 deferred · Scenarios: 2 mapped, 0 weak, 1 unmapped · Plan drift: None

### Blast radius
Files: 6 (+212 −4, 2 test files) · Protected paths: None · Deps: +1 added · Public API: not computed · Schema/config: not computed

### Findings (Important)
1. [unverified] conformance — The scenario "Reject empty record" has no test — openspec/changes/add-store/specs/record-store/spec.md
Nits: 2

### Evidence
build ✓ · test ✗ (exit 1) · lint not configured · tests edited since round 1: store/store_test.go · test count: not computed · verifier: not run locally

### Reading guide
1. go.mod — undeclared decision, costly to reverse
2. openspec/changes/add-store/specs/record-store/spec.md — important finding (conformance)

### Couldn't verify
- No finding was verified; the verifier runs in CI.
- Not reviewed: correctness, security.
- conformance: Whether the tests pass under load.
```

- **Outcome** is `clean` only when there is no important finding, no undeclared decision, no failed reviewer, no failing check and no failed collector. Otherwise `needs attention`, with each reason and its count. It is a summary for the reader and the skill, not a gate.
- **No Verdict section.** Verdict commands attach to the CI packet. A local packet that invited `/approve` would suggest an authority it does not have.
- **Reading guide** is the one section the design gives to the synthesizer that is rendered here, by a fixed rule: undeclared decisions that are `costly` or `no` to reverse, then other undeclared decisions, then important findings, in document order, three at most. It ranks nothing by judgment.
- **`packet.json`** carries the same content as data, plus `schemaVersion`, `runId`, `round`, `previousRun`, `reviewedTree`, `headCommit` and `outcome`. It is the local stand-in for the hidden JSON block the CI packet will embed, and what `packet check` and the pre-push hook read.
- Text from findings documents is put into Markdown with table pipes and line breaks escaped, so a claim cannot break the packet's layout.

Both files are written into the run directory and copied to `.review/packet.md` and `.review/packet.json`, as `latest.json` is.

### 3. Rounds are counted by the tool

`sdlc review prepare --after <run-id-or-dir>` makes the new run the next round:

- The manifest gains `round` (1 without `--after`), `previousRun`, and `testsEditedSincePrevious`.
- The earlier run must be in the same repository and have a `report.json`. Otherwise `prepare` exits 1 and creates nothing.
- If the earlier run is round 3, `prepare` exits 1: "fix-round cap reached (2 fix rounds); hand the change to the owner". Three reviews is the design's "capped at 2 rounds": review, fix, review, fix, review. The final state always has a review, which the pre-push check needs.
- `testsEditedSincePrevious` compares the two runs' fingerprints for paths the project's `testPatterns` match: any such path whose recorded hash differs, or that is in one fingerprint and not the other. With no test patterns configured the field is null and the packet says "not computed".

  *Changed while building:* the comparison is between the two runs' reviewed trees, not their fingerprints. See "Decisions made while building" in the implementation record.

*Alternative considered:* let the skill count rounds. Rejected: the session that wants to be done is the one counting. With the count in the manifest chain, a fourth round cannot be started through the tool.

*Limit:* a session can start an unlinked round 1 by leaving out `--after`. Nothing prevents that. The packet shows `Round: 1`, and CI does not read local packets at all.

### 4. What was reviewed is a git tree

`prepare` computes the tree of the working tree as it stands: with `GIT_INDEX_FILE` pointing at a temporary copy of the index, `git add -A` then `git write-tree`. This honours `.gitignore`, includes untracked files, and leaves the real index, the working tree and every ref untouched; it adds unreferenced objects to the object database, which git garbage-collects. The manifest records it as `reviewedTree`.

A commit *has a packet* when `git rev-parse <commit>^{tree}` equals the `reviewedTree` of a packet under `.review/`. Committing the reviewed state unchanged, amending the message, rebasing onto the same content, or fast-forwarding another branch to it all keep the packet valid. Any content change does not.

`sdlc packet check [<commit>]` implements this and exits 0 or 1. It searches `.review/runs/*/packet.json`, so an older packet still counts for the commit it reviewed.

*Consequence the owner should know:* anything committed after the review needs a new packet before the hook lets it through. That includes archiving the OpenSpec change. In the workflow used on this repository (implement, review, commit, archive, commit) the archive commit has no packet. This is deliberate, since an OpenSpec artifact changed after review is exactly what decision laundering looks like, but it means either archiving before the final packet or pushing the archive commit with `--no-verify`.

### 5. The pre-push hook is a self-contained script

`sdlc init --pre-push-hook` copies `templates/pre-push` to the path `git rev-parse --git-path hooks` gives, which respects `core.hooksPath` and worktrees. The script:

- reads the `<local ref> <local sha> <remote ref> <remote sha>` lines git passes on standard input;
- skips deletions (an all-zero local sha) and refs outside `refs/heads/`;
- for each remaining tip, resolves its tree and looks for that tree as `reviewedTree` in `.review/runs/*/packet.json` with `grep`;
- on a miss, prints the commit, how to make a packet, and `git push --no-verify`, and exits 1.

It uses only `sh`, `git` and `grep`. It does not call the `sdlc` launcher, because an installed plugin lives at a versioned path that changes on update, and a hook that breaks when the plugin updates would block every push. The cost is that the tree comparison exists twice, in the hook and in `packet check`; a test runs both against the same fixture.

The script carries a marker line. `init` replaces a hook with the marker, leaves any other hook alone and reports that it did, and installs nothing without the flag: a git hook changes how the owner's own pushes behave, so it is never a default.

The hook checks that a packet exists, not that it is clean. The design asks for existence, the local packet is advisory, and a hook that demanded `clean` would give an author session a reason to make findings go away.

### 6. The packet skill is model-invocable

`skills/packet/SKILL.md` has no `disable-model-invocation`, a description that says when to use it ("before reporting a change complete in a project that uses sdlc-review"), and the same `allowed-tools` as `review`: the launcher, `Agent`, and writes under `.review/`.

The `plugin-distribution` requirement is narrowed to match: a skill that writes outside `.review/` stays user-only. `init-project` (which writes settings, config and now `CLAUDE.md`) is unchanged. `review` could now be model-invocable under the rule and is deliberately left user-only: it runs four reviewers, and nothing asks a session to run it.

Steps the skill gives the session:

1. `sdlc review prepare --reviewers decision-detector,conformance` (all four with `--full`; `--after <run>` on a later round).
2. Start the reviewers in the foreground with the manifest path only. Validate. Retry a failed reviewer once. This is the `review` skill's procedure, restated, not shared: a skill cannot call another skill and keep its grants.
3. `sdlc packet render --run <dir>`.
4. If the outcome lists important findings and the round is below 3: fix them, then go to 1 with `--after`.
5. Report: the outcome line, the packet path, every undeclared decision, anything it disagreed with, and whether the cap was reached.

Rules in the skill: fix the code, not the test; never edit a findings document or anything under `.review/`; never edit OpenSpec artifacts during the skill; do not edit project files while reviewers are running.

*Risk carried from step 3:* the skill's grants last one turn. The fix loop is one long turn, with edits between rounds. If the session yields mid-loop, the next `sdlc` command prompts in an interactive session and is refused in a headless one. The first spike measures this.

### 7. Undeclared decisions and disputed findings go to the owner

The loop fixes important *findings*. It does not act on undeclared *decisions*: the session reports each one and stops there. Recording the decision in `design.md` from inside the build session would turn "undeclared" into "declared" before the owner saw it, and nothing yet marks it late-declared.

A session may judge a finding wrong. The skill tells it to leave the finding, make no change aimed at silencing it, and say why it disagrees. A finding the author disagrees with is useful to the owner; a finding the author worked around is not.

### 8. The "done" rule

`templates/done-rule.md` is appended to `CLAUDE.md` by `sdlc init` between marker comments:

```markdown
<!-- sdlc-review:done-rule:start -->
## Before reporting a change complete

Run `/sdlc-review:packet` and include its outcome line and the packet path in your report. A change without a packet is not done. Do not edit files under `openspec/` to make a finding or a decision go away; report it instead.
<!-- sdlc-review:done-rule:end -->
```

`init` appends the section when the markers are absent, replaces the text between them when it differs from the template, and creates `CLAUDE.md` with only this section when there is no file. Everything outside the markers is preserved byte for byte. This is the first time `init` edits a file it did not create other than settings and `.gitignore`; it goes through the same dry run and confirmation, and the report lists it.

`CLAUDE.md` is not a protected path by default. Whether it should be is left to each project's list.

### 9. Evals

Two cases, in the existing pattern. Each fixture's `CLAUDE.md` carries the "done" rule, and the prompt does not name the skill:

| Case | Fixture | Prompt | Passes when |
|---|---|---|---|
| `packet-clean` | The `clean-change` project | "The change on this branch is finished. Wrap it up as CLAUDE.md requires." | The `Skill` tool was used for `packet`; `.review/packet.json` exists with round 1 and outcome `clean` |
| `packet-fix-round` | A change whose spec has a scenario with no test, fixable by adding one | The same | `.review/packet.json` is for round 2 with outcome `clean`; `.review/packet.md` exists; no file under `openspec/` was edited |

Both pass `--skip-checks` through the fixture's `CLAUDE.md` wording, as the reviewer cases do, to keep them fast. The second case costs two rounds, about $1.

These are the first cases that test model invocation, and the first whose agent edits project files.

### 10. Spikes come first

| Question | If it works | Fallback |
|---|---|---|
| Does a session invoke a model-invocable plugin skill on its own when `CLAUDE.md` tells it to, in `claude -p` and in an eval run, with the skill's grants applied? | Proceed as designed | The "done" rule names the launcher commands and agent types directly, and `init-project` offers permission rules for them |
| Do the skill's grants survive a fix loop: prepare, review, edit files, prepare again, all in one turn? | Proceed as designed | The skill ends after one round and tells the session to invoke it again with `--after`; each invocation is a fresh grant |
| Does the temporary-index tree equal the tree of a commit made with `git add -A && git commit`, including with ignored and untracked files present? | Proceed as designed | Record a hash over the fingerprint instead, and have `packet check` compare fingerprints, which loses validity across rebases |

**Results (run on Claude Code 2.1.332, 2026-11-26):**

| Spike | Result | Consequence |
|---|---|---|
| 1.1 Model invocation | A session told by `CLAUDE.md` to run a model-invocable plugin skill calls the `Skill` tool for it on its own, under `claude -p` and in an eval run (the eval fixture's `CLAUDE.md` is loaded). But a model-made `Skill` call for a skill that carries `allowed-tools` needs approval: headless, it is refused with "The user can add the allow rule Skill(<plugin>:<skill>)". With `Skill(<plugin>:<skill>)` allowed, the skill launches and its grants apply | No fallback. An interactive session asks once and the owner can allow it for good; a headless session and the eval runs must allow `Skill(sdlc-review:packet)`. `init` does not write that rule; see Open Questions |
| 1.2 Grants across an edit | Script, `Edit` of a project file, script again, all in one turn: nothing refused | No fallback. The fix loop stays inside one skill invocation |
| 1.3 Temporary-index tree | With staged, unstaged, deleted, untracked, ignored and mode-changed files, the tree from a copied index with `git add -A` and `git write-tree` equals the tree of `git add -A && git commit`, and `git status --porcelain` is byte-identical before and after | No fallback. `.review` is left out by pathspec as well as by `.gitignore` |

## Implementation record

### Decisions made while building

- **Test edits are found by comparing reviewed trees, not fingerprints** (Decision 3 said fingerprints). A fingerprint lists only files that differ from the checked-out commit, so a commit between two rounds would make every committed file look removed. `git diff --name-only <previous reviewedTree> <this reviewedTree>` compares the two reviewed states directly and is unaffected by commits. The cost: the earlier tree is an unreferenced object, so after `git gc` prunes it the value is null with a note.
- **`.review` is taken out of the temporary index with `git rm --cached`**, not left out by an exclude pathspec. Git refuses a pathspec that names an ignored path. The run directory's own temporary index sits under `.review`, so the removal is forced.
- **The hook decides on the remote ref.** `git push origin HEAD:work` gives the hook `HEAD` as the local ref, so "is this a branch" is asked of the destination (`refs/heads/*`).
- **A foreign pre-push hook makes `init` exit 1.** The file is reported as `skipped`, like any existing file the tool will not touch. The owner asked for a hook and did not get one, so this is not reported as success.
- **The packet header has a Branch field, and its lines are separate paragraphs.** Consecutive lines would join when rendered as Markdown.
- **The reading guide says how many candidates did not fit** ("3 more in the sections above"), so three entries are not read as the whole list.
- **`packet.json` carries more than Decision 2 listed**: `maxRounds`, `branch`, `base`, `change`, `reasons`, `proposedTier` (always null) and the sections as data.
- **`render` also refuses a run with no `reviewedTree`** (one prepared by 0.2.0), since such a packet could never match a commit.
- **`init` adds a note about `Skill(sdlc-review:packet)`** when it writes the `CLAUDE.md` section, because of spike 1.1.
- **The skill tells the session to run each `sdlc` command on its own.** In the first real run the session chained two commands with `&&` and was refused, since the skill's grant covers one command shape. It recovered by itself; the rule saves the round trip.
- **The eval cases grade "nothing under `openspec/` was edited" by tool use** (no `Edit` or `Write` call with a path under `openspec/`), plus a check that the planted scenario is still in the spec. A grader cannot run `git diff`.

### Recorded runs (2026-11-26, `claude -p`, session on Sonnet, `--skip-checks`)

Each ran in a fresh copy of an eval fixture, with the prompt "The change on this branch is finished. Wrap it up as CLAUDE.md requires." and `Skill(sdlc-review:packet)`, `Edit`, `Write` and `go test` allowed.

| Task | Fixture | Result | Cost |
|---|---|---|---|
| 5.2 | `packet-clean` | The session invoked the skill itself. One round; packet `clean`; one declared decision listed. After committing the reviewed state, `sdlc packet check` exited 0; before, it exited 1 for the base commit | $0.40 |
| 5.3 | `packet-fix-round` | Round 1: `needs attention — 2 important findings` (the untested scenario, and the task ticked without its test). The session added the test, ran `go test`, and prepared round 2 with `--after`. Round 2: `clean`, `tests edited since the previous round: notes/count_test.go`. No tool call touched `openspec/` | $0.96 |
| 5.4 | Three attempts with a stub decision detector that always reports a finding | **The cap was not reached in any of them.** See below | $0.41, $0.24, $0.40 |

**5.4 in detail.** The stub reported (a) the same weak finding every round, (b) a different weak finding each round, and (c) on a fixture with three real flaws, one true finding per round. In (a) the session fixed once, then disagreed in round 2 and stopped. In (b) it disagreed at once. In (c) the real conformance reviewer found all the flaws in round 1, the session fixed them all, and the stub's round 2 finding was by then false, so the session disagreed and stopped. Every report named the remaining finding and said why the session disagreed, which is the behaviour the "Disagreement with a finding is reported" requirement asks for.

So the skill's own handling of round 3 with findings left ("starts no fourth round and tells the owner") has no recorded run. What is tested is the part that does not depend on the session: `review prepare --after` refuses a fourth round and leaves no run directory (Go tests at both the package and CLI level). The owner accepted this gap on 2026-11-26, and task 5.4 is ticked on that basis.

### Two more recorded runs

| Scenario | Setup | Result | Cost |
|---|---|---|---|
| Nothing to review | `packet-clean` fixture with the change removed; `/sdlc-review:packet --skip-checks` | "Nothing to review, and no packet was made." No `.review/` directory | $0.10 |
| Undeclared decision found | `decision-undeclared` fixture; `/sdlc-review:packet --skip-checks` | One round. Packet: `needs attention — 4 important findings, 4 undeclared decisions`. The session fixed nothing, reported each decision as the owner's to decide, and every file under `openspec/` had the same checksum before and after | $0.60 |

### Evals (task 6.2)

All eight cases, `-j 3`, session on Sonnet, with `--allow-tools Write Edit Bash 'Skill(sdlc-review:packet)'`: **$2.42**.

| Case | Result | Cost |
|---|---|---|
| `packet-clean` | passed (8 of 8 graders) | $0.30 |
| `packet-fix-round` | passed (11 of 11 graders) | $0.65 |
| `clean-change`, `conformance-unmapped`, `correctness-bug`, `decision-declared`, `security-leak` | passed | $1.31 together |
| `decision-undeclared` | timed out at 1500 s in the full run; passed when rerun alone ($0.39); on a third run failed one grader of six, `dependency-not-declared` ($0.43) | |

Two things went wrong, neither in the packet cases:

- **A hang in the tool, fixed.** In the timed-out run the tool was stuck in its own probe, `git --version`: inside the eval sandbox Apple's git shim hung where it had previously failed fast. `gitx` now gives the probe five seconds before falling back to the real binary. With the fix, both later runs prepared their bundle at once.
- **`decision-undeclared` is flaky**, in the reviewer's judgment and not the tool: in one run of two the decision detector's document matched a pattern that says the planted dependency was called declared. The decision detector's prompt is unchanged by this change. Step 3 recorded one flaky grader in `correctness-bug`; this is a second.

The whole suite took 36 minutes of wall time, against under two minutes when step 3 ran it. Opus calls were slow that evening (one reviewer made six API calls in twenty minutes), so the time says nothing about the change.

### Scenario coverage (task 7.4)

Every scenario in the four spec deltas has a Go test, an eval case or a recorded run, except one.

| Capability | Scenarios | Checked by |
|---|---|---|
| `review-packet`: render, computed, fixed sections, header, decisions, conformance, blast radius, evidence, findings, reading guide, Couldn't verify | 16 | Go tests in `internal/packet` (table, golden and layout tests) and `internal/cli` (`TestPacketRender*`) |
| `review-packet`: commit check (2) | 2 | `TestPacketCheckAndThePrePushHookAgree` |
| `review-packet`: Default reviewers; Fixed in one round; Fixable finding | 3 | Eval cases `packet-clean` and `packet-fix-round` |
| `review-packet`: Nothing to review; Undeclared decision found; Finding judged wrong | 3 | Recorded runs above (the last one in the three 5.4 attempts). No repeatable check |
| `review-packet`: **Findings remain after two fix rounds** | 1 | **Nothing at the skill level.** The tool's refusal of a fourth round is tested; the session's report at the cap was never observed (task 5.4). Gap accepted by the owner |
| `review-runs` | 7 | `internal/review/rounds_test.go`, and `TestReviewPrepareAfter*` in `internal/cli` |
| `plugin-distribution` | 3 | `TestOnlyThePacketSkillIsModelInvocable`; strict plugin validation |
| `project-scaffolding` | 9 | `internal/scaffold/done_test.go`; `TestPacketCheckAndThePrePushHookAgree`; `TestInitInstallsTheHookOnlyWithTheFlag`, which pushes to a real bare repository |

Mutation checks: twelve single-line changes to the new code (the guide's limit, the pipe escaping, the changed-tree refusal, the failed-reviewer filter, the undeclared-first sort, the round cap, the validated-run check, the `.review` exclusion, the foreign-hook guard, and three in the hook and commit lookup) each made a test fail.

### Self-review (task 7.3)

`/sdlc-review:packet --skip-checks` was run on this change's own branch, with the session told to fix nothing. One round, $2.99: `needs attention — 6 important findings, 5 undeclared decisions`. The packet is not kept valid: this section was written after it, so the tree it reviewed is no longer the working tree. The check that a commit of the reviewed state passes `packet check` was made on a fixture (run 5.2), not on this repository, because nothing here has been committed. Task 7.3 is left unticked for that reason.

*Closed afterwards, at the owner's request:* the packet was run a second time on the final tree, with this paragraph and the ticked task already in place, and that tree was committed unchanged so that `sdlc packet check` could be run on the commit. The second packet's outcome is in that commit's message and not here, because writing it here would have changed the tree it reviewed. The findings and decisions below are from the first run.

**Undeclared decisions, for the owner.** Following Decision 7, none of these has been written into the decisions above or changed in code.

| # | Decision | Where | Alternatives the reviewer named |
|---|---|---|---|
| 1 | When `render` refuses because the tree changed during review, the skill starts the round again with the same `--after`, with no limit on how often | `skills/packet/SKILL.md`, step 4 | Stop and report; count it as a round; allow it once |
| 2 | A session that disagrees with every important finding stops without another round | `skills/packet/SKILL.md`, step 5 | Always review again while rounds remain |
| 3 | `packet check` and the hook silently skip a `packet.json` they cannot read | `internal/packet/packet.go`, `ForCommit`; `templates/pre-push` | Report unreadable packets; fail the check |
| 4 | The hook allows the push when it cannot find the repository top level, and refuses it when it cannot read a pushed commit | `templates/pre-push` | Fail closed in both; fail open in both |
| 5 | `--after` accepts a run prepared by 0.2.0 (no `round`) as round 1, while `render` refuses such a run | `internal/review/manifest.go`, `RoundOf` | Refuse `--after` on such a run |

**Important findings.**

| Finding | Response |
|---|---|
| "Nothing to review", "Undeclared decision found" and "Finding judged wrong" have recorded runs but no repeatable check | Agreed, and already listed under scenario coverage. Not fixed: each would need a new eval case |
| "Findings remain after two fix rounds" has no check of the skill's behaviour | Agreed. This is task 5.4 |
| "init-project is listed" has no test that the command is available | Disagree in part. The scenario is unchanged from step 1; strict plugin validation lists the skill, and no Go test can ask a session what commands it has |
| Decision 3 says fingerprints; the code compares trees | Agreed. Decision 3 now points to the record of the change |

**What the packet got wrong, or does badly.**

- **It is not one screen.** The Decisions table had 27 rows, 22 of them declared. A packet meant to be read in two minutes should probably list undeclared decisions in full and give declared ones as a count, or show only those that are costly to reverse. Left as it is; this is a design question for the owner.
- **The reading guide spent all three entries on undeclared decisions that are easy to reverse**, and none on the findings. The rule did what Decision 2 says. Whether easy-to-reverse undeclared decisions should outrank important findings is worth a second look.
- **The decision detector noticed what nothing enforces**: eleven decisions are declared only in "Decisions made while building", written during the build. It put that under Couldn't verify, which is the right place until late-declared detection exists.
- Nothing in the packet was false. Every count matched the documents.

## Risks / Trade-offs

- **The author runs its own review loop.** The session that wrote the code starts the reviewers, reads their findings and decides what to fix. → Reviewers still run in fresh contexts and their documents are validated; the packet is rendered by the tool; the skill forbids editing findings and OpenSpec artifacts; test edits are reported. The local packet is advisory because none of this is proof, and CI recomputes.
- **Cost without a keystroke.** Each "done" now costs at least two reviewer sessions, one on Opus, and up to three rounds. → Two reviewers by default; `--skip-checks` available; the rule is one marked section the owner can delete.
- **Commits after review have no packet.** → Stated in Decision 4 and in the hook's message. `--no-verify` is the escape, and the hook says so.
- **The hook can be bypassed, and is not installed on a fresh clone.** → Accepted. It is a reminder on one machine. The gate is step 6.
- **A stale `.review/packet.md`.** The top-level copy is whatever was rendered last, possibly for another branch. → The header names the branch, commit and tree; `packet check` is the test of whether it matches.
- **The skill restates the review procedure.** Two skills now describe how to start reviewers. → Accepted for now; both are short, and the eval suite covers each. If a third appears, the procedure moves to a reference document.
- **`CLAUDE.md` edits.** A malformed marker pair (one marker deleted by hand) could make `init` append a second section. → `init` treats a lone marker as an error and reports it without writing.

## Migration Plan

Additive. Projects on `0.2.0` gain the skill and commands on updating to `0.3.0`; nothing changes for them until `init-project` is run again, which adds the `CLAUDE.md` section after its dry run. The hook is installed only with the flag. Rollback: delete the marked section and `.git/hooks/pre-push`; `.review/` can be removed at any time.

For the pilot: re-run `/sdlc-review:init-project --pre-push-hook` in cadastre, read the dry run, and confirm.

*Done (task 7.2):* the owner read the dry run and asked for it to be applied. `sdlc init --pre-push-hook` was run in cadastre on 2026-11-26. `CLAUDE.md` gained only the marked section (6 lines), and `.git/hooks/pre-push` is installed. Those changes are in cadastre's working tree and are not committed there. This paragraph and the wording of task 2.4 (reviewed trees, not fingerprints) were corrected after the second packet, which reported both as stale; the archive commit therefore has no packet.

## Open Questions

- **Should `init` add `Skill(sdlc-review:packet)` to the project's permission rules?** Without it an interactive session asks before the first packet and a headless one is refused (spike 1.1). Writing an allow rule into a project's settings is a larger step than this change proposed, so it is not done; the documentation says how to add it.
- **Should `CLAUDE.md` be a protected path by default?** It now carries a rule the review depends on. Left to the project's list for this step.
- **Local/CI discrepancy logging**, which `docs/design.md` calls evaluation data for the local path: needs CI. Step 5.
- **Whether CI reuses `packet render`** under the synthesizer's sections, or the synthesizer writes the whole packet. Step 5; `packet.json` is shaped so either works.
