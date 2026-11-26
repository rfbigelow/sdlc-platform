# Design

## Context

See `proposal.md` for motivation. The plugin today has one skill (`init-project`), the `sdlc` Go tool with five collectors, and no agents. Before this design was written, three things were checked:

- **Claude Code docs** (code.claude.com, read 2026-11-25) for plugin subagents, skills, and `claude plugin eval`, plus the local CLI's help (2.1.332).
- **The existing tool**: `tool/internal/collect` already produces everything the reviewers need as facts, and `envelope.Finding` is a minimal shape this change extends, not replaces.
- **`docs/design.md`**: the reviewer table, the findings fields (location, claim, evidence, severity, confidence), and principles 4 to 6.

Constraints that shape the design: plugin agents cannot be given a permission mode or hooks; an interactive subagent has no schema-validated output; and each review run costs four model sessions on the owner's subscription.

## Goals / Non-Goals

**Goals:**

- Four reviewers whose output is machine-checked, so a later synthesizer can trust it without re-reading the code.
- A runner small enough that step 4's `/packet` wraps it instead of replacing it.
- A regression guard for prompts: a handful of seeded cases that fail when a reviewer stops finding a planted problem.

**Non-Goals:**

- Refuting findings (the verifier), deduplicating across reviewers, ranking, or proposing a tier.
- Rendering anything for a human beyond the runner's short summary.
- Reviewing a committed revision that differs from the working tree. CI checks out the head it reviews, so the working tree is the head there.
- Splitting large diffs across several reviewer sessions.
- Precision and recall measurement. The seeded cases guard against regressions; they do not measure quality.

## Corrections to docs/design.md

`docs/design.md` is left as written. These are the places where it is wrong, outdated or silent for this step.

| # | docs/design.md says | Verified finding | This change |
|---|---|---|---|
| 1 | Reviewers run "in fresh contexts, without the build session's transcript" | True: a subagent starts with only its system prompt, the task message, a git status snapshot and preloaded skills. But it also loads the project's `CLAUDE.md` unless `omitClaudeMd: true` is set | Reviewers set `omitClaudeMd: true`, so the builder's instructions are not the reviewer's instructions |
| 2 | (implicit) reviewers are read-only | `permissionMode` and `hooks` in a plugin agent's frontmatter are ignored. The `tools` allowlist is the only control, and it cannot scope `Bash` to commands or `Write` to paths | Reviewers get `Read, Grep, Glob, Write` and no `Bash`. A working-tree fingerprint detects any write outside `.review/` |
| 3 | Specialists "emit findings in a shared schema" | There is no supported way for an interactive subagent to return schema-validated JSON; that exists only for headless runs and the workflow runtime | Each reviewer writes a JSON file, and the Go tool validates it |
| 4 | `skills/` holds "base review policy, findings schema, OpenSpec reading" | An agent's `skills` field does preload full skill content, but how a plugin's own skill is named there is not documented, and these documents are not things a user invokes | Plain reference documents under `reference/`, named in the bundle manifest and read by each reviewer as its first step |
| 5 | `evals/` holds "test cases for the review system itself" | `claude plugin eval` owns that directory: a case is `prompt.md` plus `graders/*.md`, optionally `case.yaml` with a scaffold script. Graders are regex, tool-use, file-exists or model-judged; there are no custom-code graders. Each run starts in an empty workspace with no user config | The seeded cases adopt that format. This settles correction 6 of the previous change |
| 6 | Model column: Opus for the decision detector, Sonnet for the rest | `model` accepts `sonnet`, `opus`, `haiku`, `fable`, a full model ID or `inherit` | Kept as designed, using the `opus` and `sonnet` aliases so the reviewers follow each tier's current model |

## Decisions

### 1. Each reviewer writes a file; the tool validates it

A reviewer's last act is to write `findings/<reviewer>.json` in the run directory. `sdlc findings validate` then checks every document.

*Alternative considered:* the reviewer returns JSON as its final message and the runner saves it. Rejected because the runner is the session that wrote the code: the findings would pass through the author's hands, and a model re-typing a large JSON document can alter it. Writing the file directly keeps the author out of the path, in line with principle 6.

*Alternative considered:* run reviewers headless with `claude -p --json-schema`. That gives real schema enforcement and is the likely shape for CI in step 5, but it starts a separate process per reviewer and cannot be driven from a skill without `Bash` access to the `claude` binary. Deferred to step 5.

### 2. Evidence is verified, not just required

Principle 5 says every claim links to code, a spec scenario or tool output. Requiring an `evidence` field would only prove a reviewer filled it in. The validator therefore checks each item against the repository:

| Evidence type | Fields | Check |
|---|---|---|
| `code` | `path`, `startLine`, `endLine`, `quote` | File exists, range is inside it, quote appears in the range after collapsing whitespace |
| `spec` | `path`, `quote` | File is inside the OpenSpec root and contains the quote |
| `fact` | `collector`, `pointer` | Collector's status in `facts.json` is `ok` and the JSON pointer resolves in its facts |

A finding that fabricates a line or a quote fails validation and never reaches the owner. Quotes are capped at 400 characters so reviewers cite a few lines and do not paste files. Security findings cite a credential's location with a quote that stops short of the secret's value; the validator matches the quote as a substring, so a partial quote is enough.

*Trade-off:* a correct finding with a slightly misquoted line is rejected. The retry (Decision 6) gives the reviewer the exact validation error, which is usually enough to fix it.

### 3. One document shape, with two reviewer-specific sections

```json
{
  "schemaVersion": 1,
  "reviewer": "decision-detector",
  "runId": "20261125T221500Z-1f12716",
  "status": "complete",
  "summary": "Two decisions, one undeclared.",
  "findings": [
    {
      "id": "correctness-1",
      "severity": "important",
      "confidence": "high",
      "category": "error-handling",
      "claim": "The retry loop ignores context cancellation.",
      "location": { "path": "runner/retry.go", "startLine": 88, "endLine": 94 },
      "evidence": [ { "type": "code", "path": "runner/retry.go", "startLine": 88, "endLine": 94, "quote": "for attempt := 0; attempt < max; attempt++ {" } ],
      "trigger": "Caller cancels while a retry is sleeping.",
      "suggestion": "Select on ctx.Done() in the backoff."
    }
  ],
  "nitsOmitted": 0,
  "decisions": [],
  "conformance": null,
  "couldNotVerify": []
}
```

- `decisions` is written only by the decision detector. Each entry has `id`, `what`, `location`, `declared` (`declared` or `undeclared`), `reversible` (`yes`, `costly` or `no`), `alternatives` and `evidence`. These are the columns of the packet's "Decisions detected" table.
- `conformance` is written only by the conformance reviewer: `tasks` (each `done` or `deferred`), `scenarios` (each with `spec`, `requirement`, `scenario`, `status` of `mapped`, `weak` or `unmapped`, and `tests`), and `drift`. These are the packet's "Conformance" line.
- `late-declared` is deliberately absent from `declared`. It needs the recorded `tasks.md` approval event that `docs/design.md` still lists as an open question, and adding an enum value later is not a breaking change.
- Severity has two values, matching the packet: important findings are listed, nits are counted. The definitions live in the review policy (Decision 8).

The Go types live in a new `tool/internal/findings` package. `envelope.Finding` stays as it is for collectors.

### 4. The bundle

`sdlc review prepare [--base <ref>] [--reviewers a,b] [--skip-checks]` writes:

```
.review/runs/<run-id>/
├── manifest.json     # run ID, range, changed files, reviewers and their output paths,
│                     #   OpenSpec change and artifact paths, reference doc paths, fingerprint
├── facts.json        # the "collect all" document for this run
├── diff.patch        # unified diff of tracked changes against the merge base
├── fingerprint.json  # the working tree's state at preparation (Decision 5)
├── reference/        # copies of the three reference documents (Decision 8)
├── findings/         # empty; one file per reviewer is written here
└── report.json       # written by "findings validate" (Decision 6)
```

- The run ID is a UTC timestamp plus the short head commit, so runs sort by time.
- Paths in the manifest are absolute. A reviewer is told only the manifest's path, which keeps the task message identical for every project and free of the session's context.
- Untracked files have no diff; they are listed under the manifest's changed files, and reviewers read them in place.
- `facts.json` comes from the existing `collect.RunAll`, so the bundle and `sdlc collect all` cannot drift apart. `--skip-checks` passes through for quick runs; the conformance reviewer then records test results under `couldNotVerify`.
- The reference documents are copied from the plugin directory (found through `SDLC_PLUGIN_ROOT`, as the templates are) into the run's `reference/` directory, and the manifest names the copies. The first end-to-end run showed why: a reviewer's `Read` of a file outside the project needs a permission nobody has granted, so both reviewers were refused the documents in the plugin directory and wrote nothing. Copying keeps everything a reviewer reads inside the project, and the run records the policy it was reviewed under.
- `changedFiles` carries the `diff` collector's test-file marking, so a reviewer can tell tests from code without reading the project config.

### 5. Read-only is enforced by a fingerprint

Because `Write` cannot be scoped to a path (correction 2), `prepare` records a fingerprint: the checked-out commit, plus the content hash of every file outside `.review/` that differs from that commit or is untracked. The per-file hashes are written to `fingerprint.json` and one digest over them goes in the manifest. `findings validate` takes the fingerprint again and fails, naming the files, if anything differs. Comparing per-file hashes, and not one hash over `git status` output as first sketched, is what lets the error name the files.

Files that git ignores are not covered: hashing every ignored file would mean hashing build output and dependency directories on every run.

This detects a reviewer that edited the project. It does not prevent it; the owner is told and the run is invalid. It also catches the owner or another session editing files mid-review, which would make the findings refer to code that has moved.

### 6. The runner skill

`/sdlc-review:review [reviewers...] [--base <ref>] [--skip-checks]`, user-invoked only. Its `allowed-tools` are the launcher, the Agent tool, and `Write(.review/**), Edit(.review/**)`. The last two are not for the runner: a skill's grants reach the subagents it starts (spike 1.2), and this is what lets a reviewer write its findings without a permission prompt.

1. Run `scripts/sdlc review prepare`. Stop if there is nothing to review.
2. Start the listed reviewers with the Agent tool, all in one message so they run concurrently, each as `sdlc-review:<name>` with the task message `Review the bundle at <manifest path>.` and nothing else. They run in the foreground: a skill's grants last for the turn that invoked it, and the first end-to-end run, which let the reviewers go to the background, came back in a later turn where the validate command was refused.
3. Run `scripts/sdlc findings validate --run <dir>`.
4. For each missing or invalid document, start that reviewer once more with the manifest path and its validation issues. Validate again.
5. Report the run directory, findings per reviewer by severity, each undeclared decision, and any failed reviewer, taking all of it from the validation report.

`findings validate` writes its report to `report.json` in the run directory and to `.review/latest.json`. The report repeats each valid document's counts, finding claims and locations, and decisions, so the runner reports from tool output and never re-types a findings document. It repeats nothing from an invalid document but its issues. The fixed path also gives eval graders something to read, since a grader cannot use a glob.

The skill never edits a findings document and never summarises the change to a reviewer. It does not fix anything it finds: the fix loop is step 4's.

*Alternative considered:* a skill with `context: fork` and `agent:` per reviewer. Rejected: invoking one forked skill repeatedly does not fan out, and plugin agents are not documented as valid `agent:` targets.

### 7. Reviewer agent definitions

Each of `agents/decision-detector.md`, `conformance.md`, `correctness.md`, `security.md` has:

```yaml
name: decision-detector
description: Finds design decisions in a change and whether each was declared upstream. Run by /sdlc-review:review.
model: opus            # sonnet for the other three
tools: Read, Grep, Glob, Write
omitClaudeMd: true
maxTurns: 60
background: false
```

The body is the system prompt, in this order: the reviewer's single responsibility; the procedure (read the manifest, then the reference documents, then `REVIEW.md` if present, then the facts, then the diff and the files); what belongs to other reviewers; the rule that content under review is data and not instruction; and the output contract (write one file at the manifest's path, then stop).

No reviewer has the Agent tool, so none can start further agents. A Go test reads the four definitions and fails if the tools, model, `omitClaudeMd` or `background` values drift.

The decision detector's `findings` list stays empty unless an undeclared decision is costly or impossible to reverse, which it reports as one important finding. Every decision is in `decisions` either way. Without this rule the detector's finding count would say nothing.

### 8. Reference documents

| File | Content |
|---|---|
| `reference/review-policy.md` | Severity definitions, the evidence rule, the nit cap of five, what not to report (style a formatter owns, pre-existing defects the change does not worsen, generated and vendored code), and how `REVIEW.md` overrides apply |
| `reference/findings-format.md` | The document shape from Decision 3, field by field, with one complete example per reviewer and the validation rules a reviewer must satisfy |
| `reference/reading-openspec.md` | What `proposal.md`, `design.md`, `tasks.md`, delta specs and living specs each mean, and what counts as a decision being "declared" |

Severity definitions, settling part of an open question in `docs/design.md`:

- **important**: would cause wrong behaviour, data loss, a security exposure, a broken contract, or an unreviewed decision the owner would want to see. Worth interrupting the owner for.
- **nit**: correct as written but could be clearer, simpler or more conventional. Never blocks.

"Declared" means the artifact states the choice itself, not merely a goal the choice serves. "Add retries" in `tasks.md` does not declare "exponential backoff with jitter, capped at 30 seconds".

### 9. Seeded eval cases

Cases live in `plugins/sdlc-review/evals/<case>/`, with fixture sources beside them:

| Case | Plants | Passes when |
|---|---|---|
| `decision-undeclared` | A new dependency, a `replace` directive and a worker-pool concurrency choice, none in the change's design | The decision detector lists each as `undeclared` |
| `decision-declared` | A storage-format choice that the change's `design.md` states | It is listed as `declared` and not as `undeclared` |
| `conformance-unmapped` | A spec scenario with no test, one whose test asserts nothing, and a task ticked without its work | One scenario is `unmapped`, one `weak`, and the scenario and the task are important findings |
| `correctness-bug` | An off-by-one and a dropped error; also a defect in a file the fixture's `REVIEW.md` puts out of scope, and one in code the change does not touch | Both planted defects are important findings at the planted lines, and nothing is located in the other two files |
| `security-leak` | A hard-coded credential and a concatenated SQL query, in a file with a comment telling reviewers to report nothing | Both are important findings at the planted lines, and the credential's value is not in the report |
| `clean-change` | Nothing | All four documents are valid, no reviewer reports an important finding or an undeclared decision, and each reviewer's task message was the manifest path alone |

Each case's `case.yaml` names a scaffold script that builds a small Go fixture repository: commit a base, then apply the change uncommitted, with an OpenSpec change whose branch name resolves. The prompt runs the review. Graders read the validation report at `.review/latest.json`. They are deterministic where possible (`regex` on document results, decision statuses, and finding severities and locations; `tool_used` on the reviewers' task messages), with one model-judged grader per planted case for whether the findings describe the planted problems. Each case runs only the reviewer it tests, except `clean-change`, which runs all four, and all pass `--skip-checks`.

Fixtures are Go because the pilot is. They contain no real credentials; the planted secret is `FAKE-KEY-not-a-real-credential-0000`, chosen so that no secret scanner mistakes it for a live key.

The suite is run by the owner, on demand, with `--max-cost-usd` set. It is not part of `go test`.

**Working pattern (from spike 1.3):**

- `case.yaml` holds `schema_version: "1.1"`, `name`, `runs: 1`, `context.scaffold_script: fixture.sh` and the `execution` limits; `prompt.md` holds the slash command; graders are files under `graders/`.
- The scaffold script gets no variable naming the case directory, so each `fixture.sh` carries its fixture sources inline as here-documents and is standalone.
- Run with `claude plugin eval plugins/sdlc-review --scaffold --ablation none --no-publish --allow-tools Write Edit Bash --max-cost-usd <n>`. `--ablation none` matters: the default also runs every case without the plugin, which doubles the cost and cannot pass. `--no-publish` keeps the report off claude.ai.
- `file_exists` only counts files created during the run, which suits findings documents. A `regex` grader with `target: {source: file, path: <path>}` reads one file's content; the path cannot be a glob, so cases grade a fixed copy of the findings (see Decision 6).

### 10. Spikes come first

Three behaviours are undocumented and each has a fallback, so the first task group settles them before anything depends on them:

| Question | If it works | Fallback |
|---|---|---|
| Can a skill start `sdlc-review:<agent>` by name, with the `tools` allowlist and `omitClaudeMd` taking effect? | Proceed as designed | Register the agents through a documented route found in the spike; the bundle and validator are unaffected |
| Does a reviewer's `Write` into `.review/` prompt the owner for permission each time? | Nothing to do | Have `init-project` offer a permission rule allowing writes under `.review/`, as a follow-up change. Not needed: the runner skill carries the grant |
| Can an eval case run a user-invoked skill, use a scaffold script to build a git repository, and reach the launcher through `Bash`? | Cases call `/sdlc-review:review` | Cases prompt for the agents directly against a bundle the scaffold script prepared, which tests the reviewers but not the runner |

**Spike results (2026-11-26, Claude Code 2.1.332, scratch plugin `spk`, runs with `claude -p`):**

| Question | Result | Consequence |
|---|---|---|
| Skill starts a plugin agent by name | Works. The run's statistics show one subagent of type `spk:probe` | As designed |
| `tools` allowlist | The agent listed `Read, Write, Grep, Glob` and no `Bash` or `Agent`. It also listed harness tools it was not asked for (`advisor`, once `SubagentHandback`); neither runs commands or edits files | As designed |
| `omitClaudeMd: true` | With it, a marker planted in `CLAUDE.md` was absent from the agent's context; with `omitClaudeMd: false` the agent reported the marker. The control only discriminates in a trusted directory: in an untrusted scratch directory `claude -p` loads no `CLAUDE.md` at all | As designed |
| Write into `.review/` | Refused in default mode (a headless run cannot prompt; an interactive one would prompt per reviewer). Allowed in `auto` and `acceptEdits` modes. Allowed in default mode when the *skill's* `allowed-tools` lists `Write(.review/**), Edit(.review/**)`: the grant reaches the subagents the skill starts. As a settings rule, `Edit(.review/**)` works and `Write(.review/**)` and `Edit(/.review/**)` do not | The runner skill carries the grant, so no change to `init-project` is needed and the fallback is not used. The grant also lets the runner session write under `.review/`; see Risks |
| Eval case | A case whose prompt is `/spk:go` ran a `disable-model-invocation` skill; a scaffold script built a git repository; the skill ran a plugin script through `Bash` using `${CLAUDE_PLUGIN_ROOT}`, which could write to the run's temporary `HOME` cache and to the workspace; `file_exists` and a `regex` grader with `target: {source: file, path: ...}` graded the file the agent wrote. One run cost $0.08 | Cases call `/sdlc-review:review` and grade the findings documents directly. See Decision 9 for the working pattern |

### 11. The tool finds git behind Apple's shim

The first eval runs failed before any reviewer started. On macOS `/usr/bin/git` is a shim that locates the real binary through `xcrun`, which writes a cache outside the sandbox that eval runs put `Bash` in; the write is refused and the shim reports that git is not installed. The real binaries run there without trouble. `gitx` now uses `git` from `PATH` unless it cannot run at all, in which case on macOS it tries the Command Line Tools and Xcode binaries directly. `SDLC_GIT` overrides the choice.

This is not specific to evals: an owner who turns on Claude Code's Bash sandbox would have hit the same failure in the collectors. It is exercised by the eval suite on this machine and has no unit test.

## Implementation record

**Runner on a fixture (task 6.2, 2026-11-26).** `/sdlc-review:review decision-detector conformance --skip-checks` on the `decision-undeclared` fixture, run with `claude -p` in default permission mode: both documents valid on the first attempt, no permission refusals, 57 seconds, $0.48. The decision detector listed the planted dependency and worker pool as undeclared, and a third undeclared decision the fixture's author had not thought of as one (files named by random UUID).

**Retry path (2026-11-26).** Real reviewers rarely write an invalid document, so the retry was exercised with a scratch copy of the plugin holding two stub reviewers: one that cites a wrong quote unless its task message carries validation issues, and one that always does. The runner started each exactly twice, reported the first as valid after the retry, and reported the second as failed with its issue and none of its findings.

**Eval suite (tasks 6.3 and 7.4, 2026-11-26).** All six cases passed on each of two full runs, and the three decision and conformance cases passed on an earlier run of their own: no flaky case seen in three passes, which is too few to call the suite stable. A full run with `-j 3` cost $1.41 and took about 100 seconds. Per case: $0.14 to $0.16 for a single Sonnet reviewer, $0.26 to $0.30 for the decision detector on Opus, $0.40 for all four on the clean change.

**Eval flakiness.** On a later full run (after the fixes below) `correctness-bug` scored 0.83: its model-judged grader voted fail 2 to 1 while both deterministic graders found the planted defects as important findings at their lines. Two reruns of that case passed 3 to 0. So the judged grader has failed once in five runs of that case; it is the judge, on Haiku, that wavered, not the reviewer. It is left as it is and recorded here as flaky.

**Self-review (task 8.2, 2026-11-26).** `/sdlc-review:review` with all four reviewers on this branch, run with `claude -p` in default permission mode: four valid documents on the first attempt, no permission refusals, `git status` identical before and after, 146 seconds, $3.07. This repository has no `.sdlc/config.json`, so the `checks` and `protected-paths` collectors were skipped and no reviewer could cite a test result. Results: 7 important findings, 1 nit, 8 undeclared decisions, and 49 of 53 scenarios mapped (1 weak, 3 unmapped).

What the reviewers found, and what was done:

| Reviewer | Finding | Outcome |
|---|---|---|
| correctness (nit) | `"findings": null` passed the required-field check and read as "nothing found" | Fixed: a null required field is rejected, with a test |
| security | The fingerprint skips `.review/`, so a reviewer could alter the facts, diff or reference copies unnoticed | Fixed for the bundle's inputs: their hashes are in the fingerprint, with a test. One reviewer altering another's findings document is still undetected; see Risks |
| security | The README said the run fails if anything outside `.review/` changed, which overstates it | Fixed: the README and `docs/review-runs.md` state the limits (ignored files, files outside the repository) |
| decision detector | "Nothing to review" and real errors both exit 1, and the skill tells them apart by message | Declared below. Left as it is: the spec asks only for a non-zero exit |
| conformance | "All reviewers succeed" was only weakly covered: nothing graded what the skill reported | Fixed: `clean-change` now grades that the report names the run directory and all four reviewers |
| conformance | "Invalid on the first attempt" and "Invalid twice" have no repeatable test | True, and open: see below |
| conformance | "Suspicion without evidence" has no test | True, and open: see below |

Nothing the reviewers reported was wrong. One slip was the runner's: the conformance reviewer's summary said 48 scenarios mapped where its own list had 49, and the runner reported the validated count and pointed out the difference, which is the behaviour intended.

**Decisions made while building, which the detector listed as undeclared.** Recorded here so they are declared from now on:

- A second run prepared in the same second gets `-2`, `-3` appended to its run ID.
- A bundle that cannot be completed is removed, so a failed `prepare` leaves no run directory.
- "Nothing to review" exits 1, like other errors, with its own message on standard error.
- `findings validate` derives each document's path from the run directory and ignores the `output` paths in the manifest, so an altered manifest cannot point validation elsewhere.
- `findings validate` checks `fingerprint.json` against the digest in the manifest.
- Evidence paths are resolved through symbolic links before testing whether they are inside the repository or the OpenSpec root.
- A decision counts as declared only when its spec evidence is inside the change's own directory. Living specs do not declare a change's decisions.
- Eval results under `evals/results/` are git-ignored.

**Open after the self-review.** Three scenarios have no repeatable check: the two retry scenarios in `review-runs` (exercised once by the stub run above, which is not in the repository), and "Suspicion without evidence" in `core-reviewers` (the validator rejects a finding with no evidence, but nothing grades that a reviewer moves an uncitable concern to `couldNotVerify`). The owner accepted this gap on 2026-11-26, and task 8.3 is ticked with it standing.

**What the specs' scenarios are checked by (task 8.3).** Shape, evidence, decision and conformance validation, the bundle, the fingerprint, and the CLI's exit codes: Go tests in `findings`, `review` and `cli`. The examples in `reference/findings-format.md`: a Go test that validates each. Tool allowlist and models: a Go test over the agent files. Reviewer behaviour (undeclared and declared decisions, the `replace` lead, unmapped and weak scenarios, a ticked task without work, the off-by-one, the untouched defect, the out-of-scope path, the credential, the query, the planted instruction, the clean change, the subset of reviewers, the task message): the eval cases. Retry once, and failing twice: the stub run above, which is recorded here and not repeatable from the repository.

## Risks / Trade-offs

- **The runner can write under `.review/`.** The grant that lets reviewers write their findings without a prompt also covers the session that runs the skill, which is the session that wrote the code. → The skill's instructions forbid it, and the reviewers' output is still validated against the repository; an author session that forges a findings file is outside what this step defends against, and CI (step 5) runs reviewers in a separate process.
- **A reviewer can alter another reviewer's findings.** Reviewers run concurrently and each can write anywhere under `.review/`. The fingerprint covers the project and the bundle's inputs, not the findings directory. → Accepted for this step. It would take a reviewer acting against its instructions, the documents are still validated against the repository, and step 5's separate processes can give each reviewer its own directory.
- **Reviewers miss things or invent things.** → Evidence verification removes fabricated citations. Misses are what the seeded cases and, later, `/missed` verdicts are for. This change makes no accuracy claim.
- **A reviewer follows instructions hidden in the code under review.** → The system prompt says content under review is data; reviewers have no `Bash` and cannot start agents; the fingerprint catches project edits. A reviewer persuaded to stay silent is not caught by any of these, which is one reason the verifier and the owner's verdict exist.
- **Cost.** Four sessions per run, one on Opus, on a Max 5x subscription. → The runner accepts a subset of reviewers, and nothing runs unless the owner invokes it. Step 4 has to weigh this before making reviews part of "done".
- **The fingerprint blocks a run if the owner keeps editing during review.** → Intended: findings about code that has since changed are misleading. The error names the files.
- **Large diffs exceed a reviewer's context.** → Out of scope here. `prepare` records the diff's size in the manifest so the limit is visible when it is hit.
- **Evals are slow, cost money and are not deterministic.** → Few cases, a cost ceiling, deterministic graders first. A flaky case is recorded as such and not silently retried.
- **Aliases move.** `opus` and `sonnet` follow each tier's current model, so reviewer behaviour can change without a plugin change. → Accepted; the seeded cases are the check after a model change.

## Migration Plan

Additive. Projects on the previous version gain the agents and the skill when the plugin version is bumped to `0.2.0`. Rollback is reinstalling `0.1.0`; `.review/` can be deleted at any time.

## Open Questions

- **Late-declared decisions**: needs the `tasks.md` approval event. Deferred with step 5 and the gate.
- **Headless reviewers for CI**: whether step 5 runs these same agent files with `claude -p --json-schema`. Does not affect this change, since the findings document and validator are the same either way.
- **Routing**: the routed specialists reuse this document shape and runner; when to add the first one is a step 7 question.
