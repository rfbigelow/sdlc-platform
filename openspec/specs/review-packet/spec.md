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
Every value in a packet SHALL come from the run's collector facts, its validated findings documents or its manifest. Rendering SHALL make no model call, and rendering the same run twice SHALL produce identical files.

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
The header SHALL state that the packet is local and advisory, and give the OpenSpec change or "none", the base, the checked-out commit, the round, the reviewers that ran, and an outcome of `clean` or `needs attention` with its reasons.

#### Scenario: Outcome needs attention
- **WHEN** the run has an important finding and an undeclared decision
- **THEN** the outcome is `needs attention` and names both reasons with their counts

#### Scenario: Clean outcome
- **WHEN** the run has no important finding, no undeclared decision, no failed reviewer and no failing check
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
The Findings section SHALL list every important finding from every valid document with its reviewer, claim and location, marked unverified, and SHALL give nits as a count. A packet SHALL contain no finding that is not in a valid document.

#### Scenario: Important findings from two reviewers
- **WHEN** two reviewers each report one important finding and three nits between them
- **THEN** the packet lists both findings with their reviewers and reports "Nits: 3"

#### Scenario: Reviewer failed
- **WHEN** one reviewer's document is invalid after its retry
- **THEN** none of its findings appear, Couldn't verify names the reviewer as failed, and the outcome is `needs attention`

### Requirement: The reading guide is derived by rule
The Reading guide SHALL list at most three locations: undeclared decisions that are costly or impossible to reverse, then other undeclared decisions, then important findings, each with its reason.

#### Scenario: More than three candidates
- **WHEN** a run has two undeclared decisions and four important findings
- **THEN** the reading guide lists the two decisions and one finding

### Requirement: The packet says where its confidence ends
Couldn't verify SHALL list every `couldNotVerify` entry from the valid documents, every collector that was skipped or failed, every core reviewer that did not run, and that no finding was verified.

#### Scenario: Two reviewers ran
- **WHEN** only the decision detector and conformance reviewer ran
- **THEN** Couldn't verify states that correctness and security were not reviewed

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
