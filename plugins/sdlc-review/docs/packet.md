# The local review packet

A packet is the one-screen summary of a review run: what decisions the change makes, whether it does what its spec says, how far it reaches, and what the reviewers found. It is what the owner reads in place of the diff.

This packet is **local and advisory**. It is rendered on the author's machine from a review the author's own session started, so it approves nothing and proposes no tier. The verifier, the tier and the verdict commands belong to the CI packet, which a later version adds.

- [Getting one](#getting-one)
- [What a packet says](#what-a-packet-says)
- [packet.json](#packetjson)
- [Rounds](#rounds)
- [packet render](#packet-render)
- [packet check](#packet-check)
- [The "done" rule](#the-done-rule)
- [The pre-push hook](#the-pre-push-hook)
- [Limits](#limits)

## Getting one

In a Claude Code session, with the change in the working tree:

```
/sdlc-review:packet
```

| Argument | Meaning |
|---|---|
| `--full` | Run all four reviewers. Default: the decision detector and the conformance reviewer |
| `--base <ref>` | Compare against this ref |
| `--skip-checks` | Do not run the project's build, test and lint commands |

The skill prepares a run, starts the reviewers, validates their documents (see [review-runs.md](review-runs.md)), and has the tool render the packet. If the packet lists important findings, the session fixes them and reviews again, for at most two fix rounds. Two things end the loop early:

- **The session disagrees with every important finding.** It fixes nothing, so the working tree is the same and another review would read the same thing. It stops and reports each finding with its reason for disagreeing.
- **The working tree changes during a review, twice in one round.** `packet render` refuses a run whose tree changed while the reviewers were reading it. The session restarts that round once. If the restart is refused too, something keeps writing to the tree: the session stops, with no packet for that round, and says so. This limit is an instruction to the session; the tool does not count restarts.

It then reports the packet's outcome line, the path `.review/packet.md`, every undeclared decision, and any finding it disagrees with.

Unlike the plugin's other skills, a session may run this one on its own. That is what the ["done" rule](#the-done-rule) relies on. The skill is granted the `sdlc` tool, the reviewers, and writes under `.review/`; nothing else.

A session asks before it runs the skill the first time. To let it run without asking, and for headless runs (`claude -p`), which refuse instead of asking, allow it in your Claude Code settings:

```json
{ "permissions": { "allow": ["Skill(sdlc-review:packet)"] } }
```

Each round starts two model sessions on your subscription, one of them on Opus. On the eval fixtures a one-round packet cost about $0.40 and a two-round packet about $0.95.

## What a packet says

This is the first-round packet of a change whose spec has a scenario with no test:

```markdown
## Review packet — add-count (local, advisory)

**Outcome:** needs attention — 2 important findings

**Implements:** openspec/changes/add-count · **Branch:** change/add-count · **Base:** main (a9f36c5) · **Reviewed:** tree b710601 on commit a9f36c5 · **Round:** 1 of 3

**Reviewers:** decision-detector, conformance · **Proposed tier:** not proposed for a local packet

### Decisions detected
| Decision | Where | Declared? | Reversible? | Alternatives |
|---|---|---|---|---|
| Adds the exported method Count on *Book, returning len of the book's notes as an int without copying them. | notes/count.go:4-6 | Yes | Costly | A package-level function Count(b *Book) int; Callers keep using len(b.All()) |

### Conformance
Tasks: 1 done, 1 deferred · Scenarios: 1 mapped, 0 weak, 1 unmapped · Plan drift: None

### Blast radius
Files: 7 (+72 −0, 1 test file) · Protected paths: None · Deps: None · Public API: not computed · Schema/config: not computed

### Findings (Important)
1. [unverified] conformance — Task 1.2 is ticked and promises a test after adding two notes, but the only Count test covers the empty book. — openspec/changes/add-count/tasks.md:6
2. [unverified] conformance — The scenario "Two notes" has no test; no test adds two notes and checks that Count returns 2. — openspec/changes/add-count/specs/note-count/spec.md:16-18

Nits: 0

### Evidence
build not run (skipped with --skip-checks) · test not run (skipped with --skip-checks) · lint not run (skipped with --skip-checks) · tests edited since the previous round: first round · test count: not computed · verifier: not run locally

### Reading guide
1. openspec/changes/add-count/tasks.md:6 — important finding (conformance)
2. openspec/changes/add-count/specs/note-count/spec.md:16-18 — important finding (conformance)

### Couldn't verify
- No finding was verified; the verifier runs in CI.
- Not reviewed: correctness, security.
- Collector checks was skipped: excluded with --skip.
- conformance: Whether the tests pass: the checks collector was skipped for this run.
```

Every section is always present. One with nothing to report says "None", and a value nothing computes yet is named as not computed.

| Section | Source | Notes |
|---|---|---|
| Header | The run's manifest | **Outcome** is `clean` or `needs attention` with its reasons. **Reviewed** names the git tree the packet is for. A reviewer whose document failed validation is marked `(failed)` |
| Decisions detected | The decision detector's document | Undeclared decisions first, then the reviewer's order |
| Conformance | The conformance reviewer's document | Task and scenario counts, and each plan drift as a bullet |
| Blast radius | The `diff`, `protected-paths` and `deps` collectors | A protected path is shown with the pattern it matched. Public API and schema/config changes are not computed |
| Findings (Important) | Every valid findings document | Each finding as its reviewer wrote it, marked `[unverified]`. Nits are a count |
| Evidence | The `checks` collector and the round chain | Each of build, test and lint as passed, failed or not run; test files edited since the previous round |
| Reading guide | A fixed rule | At most three places: undeclared decisions that are costly or impossible to reverse, then other undeclared decisions, then important findings, in document order |
| Couldn't verify | All of the above | That nothing was verified, which core reviewers did not run, failed reviewers, skipped or failed collectors, and each reviewer's own `couldNotVerify` entries |

The outcome is `clean` only when there is no important finding, no undeclared decision, no failed reviewer, no failing check and no failed collector. A skipped collector does not make a packet need attention; it is listed under Couldn't verify. The outcome is a summary for the reader. Nothing gates on it.

The packet is computed, not generated. Rendering makes no model call, reads nothing outside the run directory, and gives the same bytes every time. A document that failed validation contributes nothing: its section says the reviewer failed. Text taken from a findings document is put on one line with table pipes escaped, so a claim cannot add a row, a heading or a section.

There is no Verdict section. A local packet that invited `/approve` would suggest an authority it does not have.

## packet.json

The same content as data, written beside every `packet.md`. The fields that identify the packet:

| Field | Meaning |
|---|---|
| `schemaVersion` | `1` |
| `runId` | The run the packet was rendered from |
| `round`, `maxRounds` | This review's place in its chain, and `3` |
| `previousRun` | The run this one was prepared after, or null |
| `reviewedTree` | The git tree the packet is for. A commit has this packet when its tree is the same. See below |
| `headCommit`, `branch`, `base`, `change` | What was checked out, what it was compared against, and the OpenSpec change (or null) |
| `outcome`, `reasons` | `clean` or `needs attention`, and each reason with its count: `important-finding`, `undeclared-decision`, `failed-reviewer`, `failing-check`, `failed-collector` |
| `proposedTier` | Always null in a local packet |

`reviewedTree` is written on a line of its own, as `"reviewedTree": "<tree>"` with one space after the colon and the full object name. That form is a contract. Installed [pre-push hooks](#the-pre-push-hook) find a packet by that exact text, and a hook is a copy in the project's git directory that does not change when the plugin updates. A test fails if the form changes.

The rest mirrors the sections: `reviewers`, `decisions`, `conformance`, `blastRadius`, `findings` (each with `verified: false`), `nits`, `nitsOmitted`, `evidence`, `readingGuide`, `readingGuideOmitted` and `couldNotVerify`.

## Rounds

A round is one review. The fix loop is review, fix, review, fix, review: two fix rounds, three reviews at most.

The tool counts them, not the session. `sdlc review prepare --after <run>` makes the new run the next round after an earlier one, named by its ID or its directory, and records in the manifest:

| Field | Meaning |
|---|---|
| `round` | 1 without `--after`; otherwise one more than the earlier run's |
| `previousRun` | The earlier run's ID, or null |
| `testsEditedSincePrevious` | Test files (those the project's `testPatterns` match) that differ between the tree the earlier round reviewed and this one: edited, added or deleted. Null in round 1, and when it could not be computed. The manifest's `notes` then give the reason: the project has no test patterns, `.sdlc/config.json` could not be loaded (with the error), or the earlier tree is gone |
| `reviewedTree` | The git tree of the working tree as reviewed |

The earlier run must belong to the same repository, have been validated, and record its own round. A run prepared by plugin 0.2.0 records none, and `packet render` refuses such a run, so `--after` refuses it too and says to start a new review without `--after`. `prepare` exits 1 and creates nothing in each of these cases, and also when the earlier run is round 3:

```
sdlc: fix-round cap reached (2 fix rounds); hand the change to the owner
```

Adding a test to fix a finding shows up under "tests edited", as it should: the owner can see that the tests changed during the fix and look at how.

## packet render

```sh
sdlc packet render --run <dir>
```

Writes `packet.json` and `packet.md` into the run directory, copies both to `.review/packet.json` and `.review/packet.md`, and prints the Markdown. It exits 1 and writes nothing when the run has not been validated, or when its validation report says the working tree changed during the review. It does render a run in which a reviewer failed, because that is something the owner needs to see.

## packet check

```sh
sdlc packet check [--repo <dir>] [<commit>]
```

Exits 0 when a packet under `.review/runs/` was rendered for a working tree identical to the commit's tree, and 1 otherwise. The commit defaults to `HEAD`.

```
$ sdlc packet check
commit 9cde921 has a packet: .review/runs/20261127T005235Z-a9f36c5/packet.md (round 1, clean)
$ sdlc packet check main
sdlc: commit a9f36c5 has no packet: no packet under .review/ was rendered for its tree (84975f1). Run /sdlc-review:packet on that state and commit it unchanged
```

A `packet.json` that cannot be read or parsed is reported on standard error and skipped. The exit status depends only on the packets that could be read:

```
$ sdlc packet check
warning: cannot read .review/runs/20261127T005235Z-a9f36c5/packet.json: unexpected end of JSON input
sdlc: commit 9cde921 has no packet: no packet under .review/ was rendered for its tree (b710601). Run /sdlc-review:packet on that state and commit it unchanged
```

A review runs on the working tree, before the commit exists, so a packet cannot be keyed by commit ID. `review prepare` instead records the tree a commit of everything in the working tree would have: tracked changes, deletions and untracked files, without ignored files and without `.review/`. It computes this on a temporary copy of the index, so the real index, the working tree and every ref are untouched.

What follows from that:

- Committing the reviewed state unchanged, rewording the commit, rebasing it onto the same content, or fast-forwarding another branch to it all keep the packet.
- Any change to the content after the review loses it. That includes archiving the OpenSpec change: archive before the final packet, or accept that the archive commit has none.
- A commit that leaves out part of the reviewed working tree has no packet either. The packet is for everything that was there.
- `packet check` says a packet exists, not that it is clean.

## The "done" rule

`/sdlc-review:init-project` adds this section to the project's `CLAUDE.md`, creating the file if there is none:

```markdown
<!-- sdlc-review:done-rule:start -->
## Before reporting a change complete

Run `/sdlc-review:packet` and include its outcome line and the packet path in your report. A change without a packet is not done. Do not edit files under `openspec/` to make a finding or a decision go away; report it instead.
<!-- sdlc-review:done-rule:end -->
```

Everything outside the markers is left byte for byte as it was. Running `init-project` again changes nothing, or replaces the text between the markers if a plugin update changed the template. If the file has one marker without the other, the tool reports that and writes nothing. To stop sessions producing packets, delete the section.

Inside the skill, a session may not edit OpenSpec artifacts. An undeclared decision is reported to the owner, who decides whether it stands and where it is recorded.

## The pre-push hook

Installed only on request:

```
/sdlc-review:init-project --pre-push-hook
```

It copies `templates/pre-push` to the directory git reads hooks from (`core.hooksPath` and worktrees are respected). An existing pre-push hook that this tool did not write is never replaced; `init` reports it and exits 1.

On `git push`, for every branch being pushed, the hook looks for a packet whose `reviewedTree` is the tree of the branch tip. Tag pushes and branch deletions pass. If a tip has no packet:

```
sdlc-review: commit ae3b71c (main) has no review packet.
sdlc-review: the push was refused.
  A packet is made by running /sdlc-review:packet on the working tree, then
  committing that state unchanged. Anything committed after the review needs
  a new packet.
  To push without a packet: git push --no-verify
```

When the hook cannot tell whether a tip has a packet, it refuses the push and says what it could not do. That covers a pushed commit it cannot read, and a place where git reports no working tree to look under:

```
sdlc-review: cannot find the repository's top level, so pushed commits cannot be checked for a review packet.
sdlc-review: the push was refused.
  To push without a packet: git push --no-verify
```

A packet file the hook is not permitted to read gets a warning (`sdlc-review: warning: cannot read .review/runs/<run>/packet.json`) and the others are still searched. The hook does not parse JSON, so a file that is readable and damaged simply does not match; `packet check` is the command that reports those.

The hook needs only `sh`, `git` and `grep`, and a test runs it with nothing else on the `PATH`. It does not call the plugin, whose install path changes when it updates, so it makes the same comparison as `packet check` in its own few lines. A test runs both on the same cases.

**An installed hook is a copy.** Updating the plugin does not change it. To get a newer hook, run `/sdlc-review:init-project --pre-push-hook` again; it replaces a hook this tool wrote. Hooks installed by 0.3.0 allow the push when they cannot find the repository and say nothing about packet files they cannot read.

## Limits

- **The author runs its own review.** The session that wrote the code starts the reviewers, reads their findings and decides what to fix. Reviewers still start in fresh contexts, their documents are validated, and the tool writes the packet; none of that is proof. This is why the packet is advisory.
- **Rounds can be restarted.** A session that leaves out `--after` starts a new chain at round 1. The packet shows `Round: 1 of 3`; nothing prevents it.
- **Only the tip is checked.** The hook and `packet check` look at one commit's tree, not at each commit in a push.
- **The hook is a reminder on one machine.** It is not installed on a fresh clone and `--no-verify` skips it.
- **`.review/packet.md` is the last packet rendered**, possibly for another branch. Its header names the branch, commit and tree; `packet check` is the test of whether it matches.
- **`.review/` must be git-ignored**, which `init-project` sees to. The reviewed tree leaves it out, so a commit that includes it never matches.
- **Reviewed trees are unreferenced git objects.** `git gc` removes them after its grace period (two weeks by default). `packet check` does not need them; "tests edited since the previous round" does, and is reported as not computed if the earlier tree is gone.
