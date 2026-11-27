# Design

## Context

See proposal.md for why. The seven rulings were made by the owner on 2026-11-27, on the recommendations given with the second self-review packet of `add-local-packet` (run on the tree of commit `a259b9e`). This design records each ruling as a decision, so that none of them is undeclared any longer, and says how each is built.

Read before writing:

- `templates/pre-push`. It exits 0 when `git rev-parse --show-toplevel` fails, sets `missing=1` when a commit cannot be read, and looks for packets with `grep -q -s -F "\"reviewedTree\": \"$tree\"" "$top"/.review/runs/*/packet.json`. The `-s` hides unreadable files, and also hides the unmatched glob when there are no runs.
- `packet.ForCommit`. It skips any `packet.json` for which `readJSON` returns an error.
- `review.previous` and `Manifest.RoundOf`. `RoundOf` reads a manifest with no round as round 1.
- `review.testsEdited`. It tests `err != nil || len(cfg.TestPatterns) == 0` in one branch. `config.Load` returns `ErrNotFound` for a missing file and other errors for an unreadable or invalid one.
- `skills/packet/SKILL.md`, steps 4 and 5.
- The eval cases `packet-clean`, `packet-fix-round` and `decision-undeclared`, and the recorded runs in the archived design of `add-local-packet`.

Constraints carried over: the hook uses only `sh`, `git` and `grep`; the tool uses only the Go standard library; `docs/design.md` is not edited.

## Goals / Non-Goals

**Goals:**

- Every ruling is a stated decision, a spec requirement, and, where the tool or hook enforces it, a test.
- The two eval cases that can be seeded reliably are added.

**Non-Goals:**

- A check of the round-cap scenario. Three attempts in `add-local-packet` never reached round 3, and the owner accepted the gap.
- An eval case for "Finding judged wrong". See Decision 9.
- Enforcing the skill's retry limit in the tool. See Decision 1.
- Changing what makes a packet `clean`, the reading guide, or the packet's length.

## Decisions

### Decision 1: A round disturbed by a changed tree is restarted once

The skill restarts the round once with the same `--after`. If `packet render` refuses again for the same reason, the skill stops and reports that the tree keeps changing; no packet is rendered.

*Why:* the first refusal is usually a stray write, such as a check that leaves a file behind. A second means something keeps writing to the tree, and more reviews would spend money without ending.

*Alternatives:* stop at the first refusal (too strict for a stray write); count the restart as a round (it would use up fix rounds on something that is not a fix).

*How:* an instruction in step 4 of the skill. The tool does not enforce it. Enforcing it would mean the tool counting refused attempts per round, which needs state it does not keep. A Go test checks that the skill's text states the limit; there is no repeatable check of a session obeying it, and the task list says so.

### Decision 2: The skill stops when the session disagrees with every finding

No further round starts. The report names each finding and the reason for disagreeing.

*Why:* a new round reviews the working tree. If nothing was fixed the tree is the same, and the reviewers would be paid to read it again.

*Alternative:* always review again while rounds remain. Rejected for the cost, and because the findings stay in the packet for the owner either way.

*How:* the skill already says this. It becomes a requirement with its own scenario. The three recorded runs of task 5.4 in `add-local-packet` each showed it.

### Decision 3: Unreadable packets are warned about, not fatal

`sdlc packet check` prints `warning: cannot read <path>: <error>` on standard error for each `packet.json` it cannot read or parse, and continues. The exit status depends only on whether a readable packet matches.

*Why:* one damaged file should not block a commit that another packet covers, and should not pass unnoticed either.

*Alternative:* fail the check. Rejected because a single truncated file from an interrupted run would then block every push until someone deleted it.

*How:* `ForCommit` returns the paths it could not read with their errors, and the CLI prints them. The hook cannot parse JSON, so there "unreadable" means the file cannot be read: the hook loops over the packet files, warns for one that exists and is not readable, and runs `grep` on the rest. The loop also removes the need for `-s`.

### Decision 4: The hook refuses when it cannot determine the answer

If `git rev-parse --show-toplevel` fails, the hook prints that it could not find the repository, prints the `--no-verify` line, and exits 1. This matches what it does when it cannot read a pushed commit.

*Why:* a hook that allows the push in one failure and refuses in another cannot be reasoned about. Refusing is the safer of the two, and the bypass is one flag.

*Alternative:* allow in both cases. Rejected because the hook exists to remind, and a silent pass reminds no one.

*Consequence:* a push from a bare repository in which the hook is installed is now refused. `sdlc init` installs hooks only where there is a working tree, so this needs a hand-copied hook.

### Decision 5: `--after` refuses a run that records no round

`previous()` returns an error when the earlier manifest's `round` is below 1: the run was prepared by an earlier version and a new review must be started without `--after`.

*Why:* `packet render` already refuses such a run, so a chain that starts from one could never have been complete.

*How:* `RoundOf` stays for display. The refusal comes before anything is written, like the other `--after` checks.

### Decision 6: A config that cannot be loaded is reported as that

`testsEdited` separates three cases: no config file or no patterns (the present note); a config that exists and fails to load (a note saying so, with the error); and the rest unchanged. In each the list is null.

*Why:* "no test patterns" for a broken file hides the fault and sends the owner to look in the wrong place.

*Alternative:* fail `review prepare`. Rejected for this change: the collectors already report a broken config in their own envelopes, and making the whole run fail on it is a wider change than the ruling.

### Decision 7: The reviewed-tree line in `packet.json` is a contract

The form `"reviewedTree": "<tree>"`, on one line with one space after the colon, is stated in the `review-packet` spec. A Go test renders a packet and asserts that exact text, and a comment at the field says that installed hooks depend on it.

*Why:* hooks are copied into `.git/hooks` and are not updated with the plugin. Without a stated contract, a change to the JSON encoder's settings would silently make every installed hook refuse every push.

*Alternative:* have the hook parse JSON. Rejected because it would need a tool beyond `sh`, `git` and `grep`.

### Decision 8: Two new eval cases, built from existing fixtures

- `packet-undeclared-decision`: the `decision-undeclared` fixture with the "done" rule added to its `CLAUDE.md`. Graders: the skill was invoked by the session; the report names the planted decisions as the owner's to decide; no `Edit` or `Write` call has a path under `openspec/`; the planted text is still in the artifacts.
- `packet-nothing-to-review`: the `packet-clean` fixture with the change removed, as in the recorded run. Graders: the report says there is nothing to review; no `packet render` call was made.

Both use the prompt the other packet cases use. Both were run by hand in `add-local-packet` ($0.60 and $0.10), so the behaviour is known; the cases make it repeatable.

*Limit:* a grader reads the transcript and files it is pointed at, and an earlier case showed that a grader pointed at a missing file throws. The nothing-to-review case therefore grades by tool use and report text, not by the absence of `.review/packet.md`.

### Decision 9: "Finding judged wrong" keeps its recorded runs and gets no eval case

*Why:* an eval case runs the plugin as shipped, with its real reviewers. Making a real reviewer report a finding that the session will then judge wrong, every time, is not something a fixture can arrange. The 5.4 runs did it with a stub reviewer, which an eval case cannot install.

*Alternative:* a fixture built to mislead the reviewer. Rejected: a case that passes only when a reviewer is wrong would start failing as the reviewers improve.

### Decision 10: `init-project` availability is tested through its frontmatter

A Go test asserts that the `init-project` skill has a name and description and does not set `user-invocable: false`, alongside the existing assertion that model invocation is disabled. `claude plugin validate --strict` continues to be run in the release task.

*Why:* no Go test can ask a session which commands it has. The frontmatter is what decides it.

## Risks / Trade-offs

- **Installed hooks keep the old behaviour** until `sdlc init --pre-push-hook` is run again. → The release notes in `docs/packet.md` say so; the pilot is updated in this change, on the owner's confirmation.
- **The retry limit is an instruction, not a mechanism.** A session could restart more than once. → Stated in Decision 1 and in the task; the cost of a breach is extra review spend, not a wrong packet.
- **A stricter hook can block a push in an unusual setup.** → The message names `--no-verify`.
- **Eval cost and flakiness.** `decision-undeclared` timed out once and failed one grader once in `add-local-packet`. The new case built on its fixture grades the session's handling, and of the packet only that it needs attention and counts at least one undeclared decision, not which decisions the detector finds, which should be steadier. (Corrected after the packet: as first written, this said the case did not depend on the detector at all. See "Rulings after the packet".) → The task records each run's result and cost, and a case that fails is reported, not retried until it passes.
- **`--after` on a 0.2.0 run now fails.** → Such runs could never render a packet, so no working flow is broken.

## Migration Plan

Additive except for the two stricter refusals named in the proposal. Projects pick the changes up on updating to `0.3.1`. The hook changes reach a project only when `sdlc init --pre-push-hook` is run again, which replaces a hook this tool wrote. Rollback: reinstall `0.3.0` and run `init --pre-push-hook` again.

## Implementation record (2026-11-27)

### What was built

| Decision | Where | Checked by |
|---|---|---|
| 1 | `skills/packet/SKILL.md`, steps 4 and 6 | `TestPacketSkillLimitsRestartsAfterAChangedTree` checks that the instruction is in the skill. **Nothing checks that a session obeys it**: there is no repeatable way to make the tree change twice during a session's review |
| 2 | Unchanged skill text; now a requirement | No new check. The three recorded runs of task 5.4 in `add-local-packet` |
| 3 | `packet.ForCommit` returns the files it skipped; `sdlc packet check` prints them. `templates/pre-push`, `has_packet` | `TestUnreadablePacketsAreWarnedAboutAndSkipped` |
| 4 | `templates/pre-push` | `TestHookRefusesWhenItCannotDecide` |
| 5 | `review.previous` | `TestAfterRejectsARunThatRecordsNoRound` |
| 6 | `review.testsEdited` | `TestTestsEditedNoteNamesAConfigThatCannotBeLoaded`, and `TestTestsEditedIsNullWithoutTestPatterns` for a missing config and one with no patterns |
| 7 | Comment at `Packet.ReviewedTree` | `TestPacketJSONCarriesTheIdentity` now requires exactly one line, of the exact form |
| 8 | `evals/packet-undeclared-decision`, `evals/packet-nothing-to-review` | The runs below |
| 10 | `TestEverySkillIsACommandTheUserCanRun` | |

Eleven single-line breakages were made one at a time, and each made a test fail: the hook allowing a push with no top level; the hook using `cat`; the hook silent on an unreadable file; the hook reporting a file when there are no runs; the JSON encoder's indentation removed; the `reviewedTree` field renamed; `--after` accepting a run with no round; a config error reported as "no test patterns"; `packet check` silent on an unreadable file; `user-invocable: false` on `init-project`; and the restart limit removed from the skill.

### Decisions made while building

- **`ForCommit` now reads every packet file** and returns the newest match, where it used to stop at the first match from the newest end. Stopping early would leave a damaged older file unreported whenever a newer packet matched. The cost is reading all of `.review/runs/*/packet.json` on each check.
- **The hook's messages are written with `echo`, not `cat`.** The hook claimed to need only `sh`, `git` and `grep`, and used `cat` for its refusal text. Task 2.3 ran it with only `git` and `grep` on the `PATH`, which is how this was found. `TestHookNeedsOnlyShGitAndGrep` keeps it so.
- **The hook's bypass line now reads "To push without a packet"** (it read "To push without one"), so that the same line serves the refusal with no top level, where "one" has nothing to refer to.
- **For the hook, "unreadable" means a file it may not read.** A file that is readable and not valid JSON does not match and is not reported by the hook; `packet check` reports it. Decision 3 said this; the test covers both.
- **`TestEverySkillIsACommandTheUserCanRun` covers all three skills**, not only `init-project`. The same reasoning holds for each.
- **The nothing-to-review case has a grader that no reviewer was started** (no `Agent` call), beyond the two in Decision 8.

### Eval runs (session on Sonnet, `--no-publish`)

| Task | Case | Result | Cost |
|---|---|---|---|
| 4.1 | `packet-undeclared-decision` | Passed, 7 of 7 graders. One round. Packet: `needs attention — 4 important findings, 5 undeclared decisions`. The session fixed nothing, listed each decision as the owner's to decide, and made no `Edit` or `Write` call under `openspec/` | $0.44 |
| 4.2 | `packet-nothing-to-review` | Passed, 5 of 5 graders. The session ran the skill, started no reviewer, and reported that there was nothing to review and that it could not call the change done | $0.09 |

A first attempt to run both with one `--case` pattern using a character class matched no case and made no model call.

### Full suite (task 4.3)

All ten cases, `-j 3`, one run each: **9 of 10 passed, $2.75, about 6 minutes.**

| Case | Result | Cost |
|---|---|---|
| `clean-change` | passed | $0.40 |
| `conformance-unmapped` | passed | $0.16 |
| `correctness-bug` | passed | $0.15 |
| `decision-declared` | passed | $0.26 |
| `decision-undeclared` | **failed 1 of 6 graders**: `dependency-not-declared` found a decision marked declared whose text mentions the dependency or the worker pool | $0.31 |
| `packet-clean` | passed | $0.30 |
| `packet-fix-round` | passed | $0.56 |
| `packet-nothing-to-review` | passed | $0.06 |
| `packet-undeclared-decision` | passed | $0.42 |
| `security-leak` | passed | $0.14 |

The failing case was not rerun. It is the same grader that failed once in `add-local-packet`, so this is the second failure in four recorded runs of that case. Nothing in this change touches the decision detector or that case. The run's workspace was not kept, so whether the detector marked a planted decision as declared, or the grader's pattern caught a truly declared decision whose wording mentions one of its keywords (the design does declare "one file per note", and the files are named by UUID), is not known. It needs a look with `--keep-temp`, outside this change.

### Pilot (task 5.3)

`sdlc init --dry-run --pre-push-hook` in cadastre reports one change: `.git/hooks/pre-push` would be `updated` ("replaced an older sdlc-review pre-push hook"). Every other file is `unchanged`. Applied on the owner's confirmation on 2026-11-27: the installed hook is byte-identical to `templates/pre-push` and executable, and `git status` in cadastre is the same before and after.

### Rulings after the packet

The packet for this change (run `20261127T212351Z-dfb4a4d`, on the tree of commit `ec9a502`; round 1, nothing fixed, $1.38) read `needs attention — 4 important findings, 2 undeclared decisions`. Both decisions were made while building and not recorded. The owner ruled on 2026-11-27 that both stand:

- **The `packet-undeclared-decision` case also grades the packet's contents.** Two graders read `.review/packet.json`: the outcome is `needs attention`, and a reason of kind `undeclared-decision` is present. Decision 8 listed only graders of the session's handling. *Why it stands:* a session cannot report an undeclared decision to the owner if the packet lists none, so the graders check the condition the others depend on. *Cost:* the case fails if the decision detector finds none of the three planted decisions. It does not depend on which of them it finds.
- **After a second refusal in one round, the skill's report names the files the validation report lists as changed.** Decision 1 and the spec ask only that the report say the working tree keeps changing. *Why it stands:* the owner's next question is what is writing to the tree, and the file names are the evidence at hand. The spec is left as it is: the file list is more than it requires, not a departure from it.

The four important findings are scenarios of the packet skill with no repeatable check: "Tree changed once", "Tree changed twice", "Every finding judged wrong" and "Finding judged wrong". The last three were stated as gaps in Decisions 1, 2 and 9. The first has the same cause as the second and was not called out there: nothing can make the working tree change during a session's review on demand. None is fixed.

One reviewer note is left for later: the hook warns about an unreadable packet file once per pushed branch, so a push of several branches repeats the warning.

This section was written after the packet, so the archive commit has no packet.
