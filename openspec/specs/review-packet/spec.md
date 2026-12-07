# review-packet Specification

## Purpose

Defines the local review packet: the one-screen summary of a review run that the owner reads in place of the diff, how the tool renders it, the bounded fix loop a build session runs to produce it, and the check that a commit has one.

## Requirements

### Requirement: A packet is rendered from a validated run
`sdlc packet render --run <dir>` SHALL write `packet.md` and `packet.json` into the run directory, copy them to `.review/packet.md` and `.review/packet.json`, and print the Markdown packet. It SHALL refuse, with a non-zero exit and no packet, when the run has no validation report or its working tree changed during the review.

#### Scenario: Valid run
- **WHEN** `packet render` is run on a run whose validation report is valid
- **THEN** both packet files exist in the run directory and under `.review/`, and the command exits 0

#### Scenario: Run not validated
- **WHEN** `packet render` is run on a run directory with no validation report
- **THEN** no packet is written and the command exits non-zero saying the run must be validated first

#### Scenario: Working tree changed during the review
- **WHEN** the run's validation report says the working tree changed
- **THEN** no packet is written and the command exits non-zero

### Requirement: The packet is computed, not generated
Every value in a packet SHALL come from the run's collector facts, its validated findings documents, its validated verdict document or its manifest. Rendering SHALL make no model call, and rendering the same run twice SHALL produce identical files.

#### Scenario: Rendered twice
- **WHEN** `packet render` is run twice on the same run
- **THEN** the two `packet.md` files are byte-for-byte identical

### Requirement: The packet has fixed sections that are never omitted
A packet SHALL contain, in this order, a header, Decisions detected, Conformance, Blast radius, Findings, Evidence, Reading guide and Couldn't verify. A section with nothing to report SHALL say "None", and a value this step cannot compute SHALL be named as not computed, never left out.

#### Scenario: Change with no findings
- **WHEN** a packet is rendered for a run with no important findings
- **THEN** the Findings section is present and says "None"

#### Scenario: Value not available locally
- **WHEN** a packet is rendered
- **THEN** the header states that no tier is proposed for a local packet, and Blast radius names public API and schema changes as not computed

### Requirement: The header identifies what was reviewed
The header SHALL give the OpenSpec change or "none", the base, the checked-out commit, the round, the reviewers that ran, and an outcome of `clean` or `needs attention` with its reasons. For a run that is not full it SHALL state that the packet is local and advisory. For a full run it SHALL give the proposed tier and its reason instead. A refuted finding SHALL not count toward the outcome.

#### Scenario: Outcome needs attention
- **WHEN** the run has an important finding and an undeclared decision
- **THEN** the outcome is `needs attention` and names both reasons with their counts

#### Scenario: Clean outcome
- **WHEN** the run has no important finding, no undeclared decision, no failed reviewer and no failing check
- **THEN** the outcome is `clean`

#### Scenario: Full run
- **WHEN** a packet is rendered for a full run
- **THEN** the header gives a proposed tier with a reason and does not say the packet is local

#### Scenario: Only finding refuted
- **WHEN** a full run's only important finding is refuted and nothing else needs attention
- **THEN** the outcome is `clean`

### Requirement: Decisions and conformance come from the reviewers' documents
Decisions detected SHALL list every decision in the decision detector's document with what, where, whether declared, reversibility and alternatives, undeclared decisions first. Conformance SHALL give the tasks done and deferred, the scenarios mapped, weak and unmapped, and each plan drift.

#### Scenario: Undeclared decision listed first
- **WHEN** the decision detector recorded one declared and one undeclared decision
- **THEN** the table lists the undeclared decision above the declared one

#### Scenario: Conformance not applicable
- **WHEN** the conformance document's status is `not-applicable`
- **THEN** the Conformance section gives the reviewer's reason

### Requirement: Blast radius and evidence come from collector facts
Blast radius SHALL report the file count, lines added and deleted, protected-path hits and dependency changes from the facts. Evidence SHALL report each of build, test and lint as passed, failed or not run, and whether test files were edited since the previous round. A collector that did not run SHALL be reported as such with its reason.

#### Scenario: Protected path hit
- **WHEN** the facts record a hit on a protected path
- **THEN** Blast radius names the path and the pattern it matched

#### Scenario: Checks skipped
- **WHEN** the run was prepared with checks skipped
- **THEN** Evidence reports build, test and lint as not run

### Requirement: Findings are listed without being altered
The Findings section SHALL list every important finding from every valid document with its reviewer, claim and location, and SHALL give nits as a count. In a packet that is not full each finding SHALL be marked unverified. In a full packet each SHALL be marked `confirmed`, `refuted` or `unverified`. A packet SHALL contain no finding that is not in a valid document.

#### Scenario: Important findings from two reviewers
- **WHEN** two reviewers each report one important finding and three nits between them
- **THEN** the packet lists both findings with their reviewers and reports "Nits: 3"

#### Scenario: Reviewer failed
- **WHEN** one reviewer's document is invalid after its retry
- **THEN** none of its findings appear, Couldn't verify names the reviewer as failed, and the outcome is `needs attention`

### Requirement: The reading guide is derived by rule
The Reading guide SHALL list at most three locations: undeclared decisions that are costly or impossible to reverse, then other undeclared decisions, then important findings that are not refuted, each with its reason.

#### Scenario: More than three candidates
- **WHEN** a run has two undeclared decisions and four important findings
- **THEN** the reading guide lists the two decisions and one finding

#### Scenario: Refuted finding
- **WHEN** a full run has one refuted finding and one confirmed finding
- **THEN** the reading guide lists the confirmed finding and not the refuted one

### Requirement: The packet says where its confidence ends
Couldn't verify SHALL list every `couldNotVerify` entry from the valid documents, every collector that was skipped or failed, and every core reviewer that did not run. A packet that is not full SHALL say that no finding was verified. A full packet SHALL say that decisions declared after the plan was approved are not detected and, when the verifier failed, that it failed.

#### Scenario: Two reviewers ran
- **WHEN** only the decision detector and conformance reviewer ran
- **THEN** Couldn't verify states that correctness and security were not reviewed

#### Scenario: Full packet
- **WHEN** a packet is rendered for a full run
- **THEN** Couldn't verify says that late-declared decisions are not detected, and does not say that no finding was verified

### Requirement: The packet skill runs reviewers and renders the packet
The `/sdlc-review:packet` skill SHALL prepare a run, start the decision detector and conformance reviewer as it would for a review, validate, render the packet, and report the packet's outcome and path. It SHALL run all four reviewers when asked to.

#### Scenario: Default reviewers
- **WHEN** the skill is run with no arguments
- **THEN** the run's reviewers are `decision-detector` and `conformance`, and a packet is rendered

#### Scenario: Nothing to review
- **WHEN** the working tree has no differences from the base
- **THEN** the skill reports that there is nothing to review and renders no packet

### Requirement: The fix loop is capped at two rounds
When a packet lists important findings, the skill SHALL have the session fix them and review again as a new round linked to the last, for at most two fix rounds. If important findings remain after the second fix round's review, the skill SHALL stop and hand the packet to the owner.

#### Scenario: Fixed in one round
- **WHEN** round 1 reports one important finding and round 2 reports none
- **THEN** the skill stops after round 2 and reports a packet for round 2

#### Scenario: Findings remain after two fix rounds
- **WHEN** rounds 1, 2 and 3 each report an important finding
- **THEN** the skill starts no fourth round and tells the owner that the findings remain

### Requirement: Undeclared decisions are surfaced, not resolved
The skill SHALL report every undeclared decision to the owner and SHALL not edit OpenSpec artifacts to declare one.

#### Scenario: Undeclared decision found
- **WHEN** a packet lists an undeclared decision
- **THEN** the skill's report names it, and no file under the project's `openspec` directory is modified by the session during the skill

### Requirement: Disagreement with a finding is reported, not hidden
When the session judges an important finding to be wrong, the skill SHALL leave the finding in the packet and report the disagreement and its reason to the owner. When the session judges every important finding in a round to be wrong, the skill SHALL start no further round, because nothing has changed for a new review to read.

#### Scenario: Finding judged wrong
- **WHEN** the session concludes that an important finding does not apply
- **THEN** it makes no change to silence it, and its report states the finding and why it disagrees

#### Scenario: Every finding judged wrong
- **WHEN** a round below the third reports important findings and the session disagrees with all of them
- **THEN** the skill starts no further round, and its report states each finding and why the session disagrees

### Requirement: A commit can be checked for a packet
`sdlc packet check [<commit>]` SHALL exit 0 when a packet under `.review/` was rendered for a working tree identical to the commit's tree, and non-zero otherwise, naming the commit. The commit defaults to `HEAD`. For each `packet.json` under `.review/` that cannot be read or parsed, it SHALL print a warning naming the file on standard error and continue with the others; the warning SHALL not change the exit status.

#### Scenario: Reviewed, then committed
- **WHEN** a packet is rendered and the reviewed working tree is then committed unchanged
- **THEN** `packet check` exits 0 for that commit

#### Scenario: Changed after review
- **WHEN** a file is edited after the packet was rendered and the result is committed
- **THEN** `packet check` exits non-zero and says the commit has no packet

#### Scenario: One packet unreadable, another matches
- **WHEN** one run's `packet.json` is not valid JSON and another run's packet was rendered for the commit's tree
- **THEN** `packet check` exits 0 and standard error names the file it could not read

#### Scenario: Only packet unreadable
- **WHEN** the only `packet.json` under `.review/` cannot be parsed
- **THEN** `packet check` exits non-zero, says the commit has no packet, and standard error names the file it could not read

### Requirement: Packet behaviour is covered by eval cases
The plugin SHALL ship eval cases in which a session, told only that its change is finished in a project whose `CLAUDE.md` carries the "done" rule, runs the packet skill: one for a clean change, one for a change with a fixable important finding that takes a second round, one for a change with an undeclared decision, and one for a branch with nothing to review.

#### Scenario: Fixable finding
- **WHEN** the case with a planted, fixable finding is run
- **THEN** its graders pass only if the final packet is for round 2 and its outcome is `clean`

#### Scenario: Undeclared decision
- **WHEN** the case with a planted undeclared decision is run
- **THEN** its graders pass only if the session's report names the decision as the owner's to decide and no tool call edited or wrote a file under `openspec/`

#### Scenario: Nothing to review
- **WHEN** the case whose branch has no differences from the base is run
- **THEN** its graders pass only if the session reports that there is nothing to review and no packet was rendered

### Requirement: A round disturbed by a changed tree is restarted once
When `packet render` refuses because the working tree changed during the review, the packet skill SHALL restart that round once, as the same round. If the restarted round is refused for the same reason, the skill SHALL stop, render no packet, and tell the owner that the working tree keeps changing during review.

#### Scenario: Tree changed once
- **WHEN** `packet render` refuses because the tree changed, and the restarted round completes with the tree unchanged
- **THEN** a packet is rendered for the same round number as the refused attempt

#### Scenario: Tree changed twice
- **WHEN** `packet render` refuses because the tree changed, and refuses again on the restarted round
- **THEN** the skill starts no third attempt, renders no packet, and its report says why

### Requirement: The reviewed tree is written in a fixed form
`packet.json` SHALL contain the reviewed tree on one line of the exact form `"reviewedTree": "<tree>"`, with one space after the colon, where `<tree>` is the full object name of the tree. Installed pre-push hooks find packets by this text, so the form SHALL not change without a change to this requirement.

#### Scenario: Line present
- **WHEN** a packet is rendered
- **THEN** `packet.json` contains exactly one line holding `"reviewedTree": "<tree>"` for the run's reviewed tree

### Requirement: A full packet waits for verification
`packet render` SHALL refuse a full run that has important findings and no verification report, and a full run whose verification report says the working tree changed. A full run with no important finding SHALL need no verification report.

#### Scenario: Not yet verified
- **WHEN** `packet render` is run on a full run with one important finding and no verification report
- **THEN** no packet is written and the command exits non-zero saying the findings must be verified first

#### Scenario: Nothing to verify
- **WHEN** `packet render` is run on a full run with no important finding and no verification report
- **THEN** the packet is rendered, and Evidence says the verifier was not needed

### Requirement: A full packet marks findings with the verifier's verdict
In a full packet a finding whose verdict is `stands` SHALL be marked `confirmed`, and one whose verdict is `refuted` SHALL be marked `refuted` and listed after the others with the verifier's reason. When the verdict document is invalid or missing every important finding SHALL be marked `unverified`. Evidence SHALL give the counts of confirmed and refuted findings, or say that the verifier failed.

#### Scenario: One stands, one refuted
- **WHEN** the verdict document is valid with one `stands` and one `refuted`
- **THEN** the packet marks the first `confirmed`, lists the second last as `refuted` with the verifier's reason, and Evidence reports one confirmed and one refuted

#### Scenario: Verifier failed
- **WHEN** the verification report's result is `invalid`
- **THEN** every important finding is marked `unverified`, Couldn't verify names the verifier as failed, and the outcome is `needs attention`

### Requirement: A full packet proposes a tier by rule
A full packet SHALL propose `high`, `medium` or `low`: the highest tier for which any condition matches, and `low` when none does. The reason given SHALL be the first matching condition in a fixed, documented order, and `packet.json` SHALL record every condition that matched. A packet that is not full SHALL propose no tier.

#### Scenario: Nothing matches
- **WHEN** a full run matches no high or medium condition
- **THEN** the proposed tier is `low`

#### Scenario: High and medium both match
- **WHEN** a full run touches a protected path and has an undeclared decision
- **THEN** the proposed tier is `high`, the reason is the protected path, and `packet.json` records both conditions

#### Scenario: Not a full run
- **WHEN** a packet is rendered for a run that is not full
- **THEN** `proposedTier` is null and no condition is recorded

### Requirement: Conditions that make a change high tier
The tier SHALL be `high` when a protected path is touched; an important finding is marked `confirmed`; a build, test or lint check failed; or the review is incomplete. A review is incomplete when a requested reviewer failed, a core reviewer did not run, the verifier failed, a collector failed, or checks were skipped at preparation.

#### Scenario: Confirmed finding
- **WHEN** a full run has one confirmed finding and nothing else matches
- **THEN** the tier is `high` and the reason is the confirmed finding

#### Scenario: Refuted finding only
- **WHEN** a full run's only important finding is refuted and nothing else matches
- **THEN** the tier is `low`

#### Scenario: Checks skipped
- **WHEN** a full run was prepared with checks skipped
- **THEN** the tier is `high` and the reason is an incomplete review

### Requirement: Conditions that make a change medium tier
When no high condition matches, the tier SHALL be `medium` when there is an undeclared decision; a dependency was added, or a dependency manifest the collector cannot parse changed; a task is deferred, a scenario has no test, or plan drift is reported; a test file was edited during a fix round; or the branch implements no OpenSpec change.

#### Scenario: Dependency added
- **WHEN** a full run's only matching condition is one added module
- **THEN** the tier is `medium` and the reason names the dependency change

#### Scenario: No OpenSpec change
- **WHEN** a full run's branch resolves to no OpenSpec change and nothing else matches
- **THEN** the tier is `medium` and the reason is that no change is implemented

### Requirement: The skill verifies a full run
With `--full`, the packet skill SHALL prepare a full run and, after validating findings, write the verifier's input, start the verifier in a fresh context when there is an important finding, validate its verdicts, and then render. The skill SHALL not tell the verifier anything about the change.

#### Scenario: Important finding in a full run
- **WHEN** the skill is run with `--full` on a change in which a reviewer reports an important finding
- **THEN** the verifier is started once with the input path as its task, and the rendered packet marks the finding

#### Scenario: No important finding in a full run
- **WHEN** the skill is run with `--full` and no reviewer reports an important finding
- **THEN** the verifier is not started and the packet proposes a tier

### Requirement: The skill can render without fixing
With `--no-fix`, the packet skill SHALL render the packet for the first round and report, changing no project file and starting no further round, whatever the packet lists.

#### Scenario: Important finding with no-fix
- **WHEN** the skill is run with `--no-fix` and the packet lists an important finding
- **THEN** no project file is edited, no second round is prepared, and the report gives the packet's outcome

### Requirement: The skill can use a prepared run
With `--run <dir>`, the packet skill SHALL use the run already prepared in that directory, run the reviewers its manifest names, and prepare no run of its own. `--run` SHALL require `--no-fix`.

#### Scenario: Prepared full run
- **WHEN** the skill is run with `--run <dir> --no-fix` on a prepared full run
- **THEN** no `review prepare` command is run, and a packet is rendered in that directory

#### Scenario: Without no-fix
- **WHEN** the skill is run with `--run <dir>` and without `--no-fix`
- **THEN** the skill reports that the two must be given together and reviews nothing

### Requirement: Full packets are covered by eval cases
The plugin SHALL ship eval cases for a full packet: one whose change has a planted defect, one whose change is clean, and one in which the verifier is given a seeded run holding a true and a false important finding.

#### Scenario: Planted defect
- **WHEN** the case with a planted defect is run with `--full --no-fix`
- **THEN** its graders pass only if the packet marks a finding at the planted location `confirmed`, proposes `high`, and no tool call edited a project file

#### Scenario: Clean change
- **WHEN** the clean case is run with `--full --no-fix`
- **THEN** its graders pass only if the packet proposes `low` and the verifier was not started

#### Scenario: Seeded false finding
- **WHEN** the seeded case is run
- **THEN** its graders pass only if the verdict document refutes the false finding with evidence and lets the true one stand
