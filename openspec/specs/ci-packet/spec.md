# ci-packet Specification

## Purpose

Defines the packet produced in CI for a pull request: the reusable workflow a project calls, how it authenticates and what it is allowed to do, the comment it posts with the packet and its machine-readable data, and how it reports that no packet could be produced.

## Requirements

### Requirement: The workflow is reusable and takes its secret explicitly
This repository SHALL provide `.github/workflows/packet.yml`, callable from another repository's workflow. It SHALL require one secret, `CLAUDE_CODE_OAUTH_TOKEN`, and SHALL request no permission beyond reading repository contents and writing pull request comments.

#### Scenario: Workflow file read
- **WHEN** `packet.yml` is read
- **THEN** it triggers on `workflow_call`, declares `CLAUDE_CODE_OAUTH_TOKEN` as a required secret, and its permissions are `contents: read` and `pull-requests: write`

### Requirement: Authentication uses the owner's subscription
The workflow SHALL authenticate Claude Code with the subscription token in `CLAUDE_CODE_OAUTH_TOKEN` and SHALL not set an API key.

#### Scenario: Run under a subscription token
- **WHEN** the workflow runs in a repository whose only Claude credential is the subscription token secret
- **THEN** the reviewers run and a packet is posted

### Requirement: The pull request head is reviewed against its base
The workflow SHALL check out the pull request's head commit with its history and prepare a full run whose base is the pull request's base branch.

#### Scenario: Packet identifies the head
- **WHEN** the workflow runs for a pull request
- **THEN** the packet's head commit is the pull request's head commit and its reviewed tree is that commit's tree

### Requirement: Project code runs without the secret
The step that prepares the run, which executes the project's build, test and lint commands, SHALL not have the subscription token in its environment. Only the step that runs Claude Code SHALL receive it.

#### Scenario: Workflow file read
- **WHEN** `packet.yml` is read
- **THEN** the secret is referenced only in the step that runs Claude Code, and that step comes after the run is prepared

### Requirement: The review session cannot change the project
The workflow SHALL run the packet skill on the prepared run with `--no-fix`, granting no permission beyond the skill's own. After the session it SHALL check that no tracked or untracked project file differs from the checked-out commit, and treat a difference as a failure to produce a packet.

#### Scenario: Session leaves the project alone
- **WHEN** the workflow produces a packet
- **THEN** `git status` on the runner reports no change outside ignored paths

### Requirement: The plugin and tools are pinned
The workflow SHALL run the plugin from one commit of this repository and SHALL install Claude Code and the OpenSpec CLI at stated versions, never an unpinned latest. The comment's data SHALL record the plugin version and that commit.

#### Scenario: Data names the plugin
- **WHEN** a packet comment is posted
- **THEN** its hidden data gives the plugin version and the commit of this repository the plugin was run from

### Requirement: The comment body is produced by the tool
`sdlc packet comment --run <dir>` SHALL print the comment body: a marker line that identifies it as this tool's packet, the head commit, the packet's Markdown, and a hidden data block. It SHALL make no model call, and the same run SHALL give the same body.

#### Scenario: Full packet
- **WHEN** `packet comment` is run on a run with a rendered full packet
- **THEN** the output starts with the marker, contains the packet's sections, and ends with the hidden data block

#### Scenario: No packet rendered
- **WHEN** `packet comment` is run on a run with no packet
- **THEN** nothing is printed on standard output and the command exits non-zero

### Requirement: The hidden data is parseable
The hidden data block SHALL be one JSON object inside an HTML comment, written so that no text in it can end the comment early. It SHALL hold a schema version, the head commit, reviewed tree, base, OpenSpec change, proposed tier, every tier condition that matched, the outcome and its reasons, each decision, each important finding with its verification, the conformance and blast-radius counts, and the check results.

#### Scenario: Extracted and parsed
- **WHEN** the text between the data block's opening and closing markers is extracted from a comment body
- **THEN** it parses as JSON and gives the proposed tier and the matched conditions

#### Scenario: Claim contains a comment terminator
- **WHEN** a decision's text contains `-->`
- **THEN** the comment body contains exactly one `-->` after the data block's opening marker, and the data still parses

### Requirement: The comment fits GitHub's limit
The comment body SHALL be at most 60,000 characters. When the packet would make it longer, the Markdown SHALL be cut, with a line saying that it was cut and where the whole packet is kept, and the hidden data SHALL be kept whole.

#### Scenario: Very long packet
- **WHEN** the packet's Markdown is 80,000 characters
- **THEN** the body is at most 60,000 characters, says the packet was cut, and its data block parses

### Requirement: Each pull request has one packet comment
The workflow SHALL post the body as a comment on the pull request when none carries the marker, and otherwise SHALL replace the body of the existing one.

#### Scenario: First push
- **WHEN** the workflow completes for a pull request with no packet comment
- **THEN** the pull request has one comment carrying the marker

#### Scenario: Second push
- **WHEN** the workflow completes after a further push to the same pull request
- **THEN** the pull request still has one packet comment, and it names the new head commit

### Requirement: Each run is kept
The workflow SHALL upload the run directory as a workflow artifact, so that a packet replaced by a later push can still be read.

#### Scenario: Artifact present
- **WHEN** the workflow completes
- **THEN** the workflow run has an artifact holding `packet.json` and the findings documents

### Requirement: Failure to produce a packet is reported on the pull request
When the workflow cannot produce a packet, it SHALL post or update the packet comment to say that there is no packet for the head commit and which step failed, and the job SHALL fail. It SHALL never leave a packet for an earlier commit in place as if it were current.

#### Scenario: Claude step fails
- **WHEN** the step that runs Claude Code exits non-zero or leaves no packet
- **THEN** the comment says no packet was produced for the head commit and names the step, and the job fails

#### Scenario: Budget exceeded
- **WHEN** the session stops because it reached the spending limit
- **THEN** the comment says so and the job fails

### Requirement: The job result reflects production, not content
The job SHALL succeed when a packet was posted, whatever its tier or outcome.

#### Scenario: High tier
- **WHEN** a packet with a proposed tier of `high` and an outcome of `needs attention` is posted
- **THEN** the job succeeds

### Requirement: Spend and time are bounded
The workflow SHALL pass a spending limit to Claude Code and set a job timeout, both adjustable by the caller with stated defaults.

#### Scenario: Workflow file read
- **WHEN** `packet.yml` is read
- **THEN** it declares inputs for the spending limit and the timeout, each with a default

### Requirement: A newer push supersedes a running review
The workflow SHALL cancel a run still in progress for the same pull request when a newer one starts.

#### Scenario: Two pushes in quick succession
- **WHEN** a second push arrives while the first push's run is in progress
- **THEN** the first run is cancelled and the comment is written by the second

### Requirement: Pull requests from forks are not reviewed
The workflow SHALL skip a pull request whose head is in another repository.

#### Scenario: Fork pull request
- **WHEN** the workflow is triggered by a pull request from a fork
- **THEN** no review runs and no secret is used
