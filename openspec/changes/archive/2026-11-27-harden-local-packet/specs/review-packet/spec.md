# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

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
