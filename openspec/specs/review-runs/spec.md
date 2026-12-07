# review-runs Specification

## Purpose

Defines how a review run is prepared, executed and recorded: the bundle reviewers read, the layout of the `.review/` folder, the runner skill, and the guarantee that reviewing a change does not alter it.

## Requirements

### Requirement: A run is prepared as a bundle
`sdlc review prepare` SHALL create a new run directory under `.review/runs/` containing a manifest, the collector facts for the change, the diff, and copies of the plugin's reference documents, and SHALL print the manifest as JSON.

#### Scenario: Bundle for a working tree
- **WHEN** `sdlc review prepare` is run in a project with changes against its base
- **THEN** a run directory exists with `manifest.json`, `facts.json` and `diff.patch`, and the manifest records a run ID and the resolved comparison range

#### Scenario: Nothing to review
- **WHEN** the working tree has no differences from the base
- **THEN** no run directory is created and the command exits non-zero saying there is nothing to review

### Requirement: The manifest names everything a reviewer needs
The manifest SHALL list the reviewers to run, the path each must write its findings to, the paths of the reference documents, the files changed, and, when the change resolves to an OpenSpec change, that change's ID and the paths of its artifacts and of the living specs.

#### Scenario: Change resolved
- **WHEN** the branch names an active OpenSpec change
- **THEN** the manifest lists that change's proposal, design, tasks and delta spec paths

#### Scenario: No OpenSpec change
- **WHEN** no OpenSpec change is resolved
- **THEN** the manifest records the change as null and still lists the reviewers and reference documents

### Requirement: Runs review the working tree
A review run SHALL inspect the working tree, including uncommitted and untracked files, against a base that defaults as the collectors' does and can be set with `--base`.

#### Scenario: Untracked file
- **WHEN** the change includes a new file not yet added to git
- **THEN** the manifest lists it among the changed files so reviewers read it

### Requirement: Reviewing does not change the project
`sdlc review prepare` SHALL record a fingerprint of the working tree, and `sdlc findings validate` SHALL fail when anything outside `.review/` differs from that fingerprint.

#### Scenario: Reviewer edited a source file
- **WHEN** a tracked file is modified after the bundle was prepared
- **THEN** validation fails and names the file

#### Scenario: Only findings were written
- **WHEN** the only new files since preparation are under the run directory
- **THEN** the fingerprint check passes

### Requirement: The review skill runs the reviewers in fresh contexts
The `/sdlc-review:review` skill SHALL prepare a bundle, start each listed reviewer as a separate subagent given only the path of the bundle manifest, wait for all of them, and then validate the run.

#### Scenario: All reviewers succeed
- **WHEN** the skill runs and every reviewer writes a valid document
- **THEN** the skill reports the run directory, the count of findings per reviewer by severity, and each undeclared decision

#### Scenario: Reviewers are not given the session's context
- **WHEN** the skill starts a reviewer
- **THEN** the reviewer's task message contains the manifest path and no summary of the work under review

### Requirement: The validation report is recorded
`sdlc findings validate` SHALL write its report into the run directory and to `.review/latest.json`, repeating each valid document's counts, finding claims, locations and decisions, and nothing from an invalid document except its issues.

#### Scenario: Report for a run with one invalid document
- **WHEN** a run with one valid and one invalid document is validated
- **THEN** `.review/latest.json` holds the valid document's findings and counts, and only the issues of the invalid one

### Requirement: A failed reviewer is retried once and then reported
When a reviewer's document is missing or invalid, the skill SHALL start that reviewer once more with the validation issues, and if it fails again SHALL report the reviewer as failed without altering or completing its document.

#### Scenario: Invalid on the first attempt
- **WHEN** a reviewer's document cites a quote that validation cannot find, and its second attempt is valid
- **THEN** the run is reported as complete and the retry is noted

#### Scenario: Invalid twice
- **WHEN** a reviewer's document is invalid on both attempts
- **THEN** the skill reports that reviewer as failed with the issues, and does not present its findings as results

### Requirement: The review skill is user-invoked and selects reviewers
The skill SHALL be invocable only by the user, and SHALL run all four reviewers unless the user names a subset.

#### Scenario: Subset requested
- **WHEN** the user runs the skill naming only `decision-detector` and `conformance`
- **THEN** only those two reviewers run, and validation expects only their documents

### Requirement: Run output stays out of version control
Everything a review run writes SHALL be under the project's `.review/` directory.

#### Scenario: Project scaffolded by init-project
- **WHEN** a run completes in a project where `.review/` is ignored
- **THEN** `git status` shows no changes caused by the run

### Requirement: Reviewer behaviour is covered by seeded eval cases
The plugin SHALL ship eval cases runnable with `claude plugin eval`, each building a small fixture project with one planted problem and grading whether the responsible reviewer reported it, plus at least one case with nothing planted that grades for no important findings.

#### Scenario: Planted problem is found
- **WHEN** the case that plants an undeclared decision is run
- **THEN** its graders pass only if the decision detector's document lists that decision as `undeclared` at the planted location

#### Scenario: Clean change
- **WHEN** the case with nothing planted is run
- **THEN** its graders pass only if no reviewer reports an `important` finding

### Requirement: A re-review is linked to the run before it
`sdlc review prepare --after <run>` SHALL record the new run as the next round after the named run, which SHALL be a validated run of the same project that records its own round. A run prepared without `--after` SHALL be round 1.

#### Scenario: Second round
- **WHEN** a run is prepared with `--after` naming a round 1 run
- **THEN** the manifest records round 2 and the earlier run's ID

#### Scenario: Earlier run not validated
- **WHEN** `--after` names a run that has no validation report
- **THEN** the command exits non-zero and creates no run directory

#### Scenario: Earlier run records no round
- **WHEN** `--after` names a run whose manifest has no round, as written by plugin version 0.2.0
- **THEN** the command exits non-zero, creates no run directory, and says to start a new review without `--after`

### Requirement: Rounds are capped by the tool
`sdlc review prepare --after <run>` SHALL refuse to create a round beyond the third, exiting non-zero with a message that the fix-round cap is reached and the change goes to the owner.

#### Scenario: Fourth round refused
- **WHEN** a run is prepared with `--after` naming a round 3 run
- **THEN** no run directory is created and the command exits non-zero naming the cap

### Requirement: Test edits between rounds are recorded
A run prepared with `--after` SHALL record which test files differ from their state in the earlier run, where test files are those the project's test patterns match. When the list cannot be computed, the manifest SHALL record no list and a note giving the actual reason; a project configuration that exists and cannot be loaded SHALL be reported as that, with the error, and not as an absence of test patterns.

#### Scenario: Test edited during a fix
- **WHEN** a test file is modified between round 1 and round 2
- **THEN** the round 2 manifest lists that file as edited since the previous round

#### Scenario: Only code edited
- **WHEN** only non-test files change between rounds
- **THEN** the manifest's list of edited test files is empty

#### Scenario: No test patterns configured
- **WHEN** the project has no configuration file, or one with no test patterns
- **THEN** the manifest records no list, and its note says the project configures no test patterns

#### Scenario: Configuration cannot be loaded
- **WHEN** the project's configuration file exists and is not valid
- **THEN** the manifest records no list, and its note says the configuration could not be loaded and gives the error

### Requirement: The reviewed tree is recorded
`sdlc review prepare` SHALL record in the manifest the git tree of the working tree it reviews, including untracked files and leaving out ignored ones, without changing the index, the working tree or any ref.

#### Scenario: Tree matches a later commit
- **WHEN** a bundle is prepared and every change is then committed as it stood
- **THEN** the manifest's reviewed tree equals the tree of that commit

#### Scenario: Index untouched
- **WHEN** a bundle is prepared in a project with some changes staged and others not
- **THEN** `git status` reports the same staged and unstaged changes as before

### Requirement: A run can be prepared as full
`sdlc review prepare --full` SHALL select all four core reviewers and record in the manifest that the run is full. `--full` SHALL be refused together with `--reviewers`. A run prepared without `--full` SHALL be recorded as not full, and a manifest that does not say SHALL be read as not full.

#### Scenario: Full run
- **WHEN** `review prepare --full` is run
- **THEN** the manifest names the decision detector, conformance, correctness and security reviewers, and records the run as full

#### Scenario: Full with a reviewer list
- **WHEN** `review prepare --full --reviewers correctness` is run
- **THEN** no run directory is created and the command exits non-zero

#### Scenario: All four reviewers without the flag
- **WHEN** `review prepare` is run with no `--reviewers` and no `--full`
- **THEN** all four reviewers are named and the run is recorded as not full

### Requirement: A prepared run's manifest can be printed
`sdlc review show --run <dir>` SHALL print the manifest of the run in that directory as JSON and change nothing. It SHALL exit non-zero when the directory holds no manifest.

#### Scenario: Prepared run
- **WHEN** `review show --run <dir>` is run on a prepared run
- **THEN** it prints the same manifest `review prepare` printed, and exits 0

#### Scenario: Not a run directory
- **WHEN** `review show --run <dir>` is run on a directory with no manifest
- **THEN** it prints nothing on standard output and exits non-zero
