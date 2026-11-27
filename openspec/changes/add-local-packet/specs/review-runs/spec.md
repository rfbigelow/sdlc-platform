# Spec Delta

## ADDED Requirements

### Requirement: A re-review is linked to the run before it
`sdlc review prepare --after <run>` SHALL record the new run as the next round after the named run, which SHALL be a validated run of the same project. A run prepared without `--after` SHALL be round 1.

#### Scenario: Second round
- **WHEN** a run is prepared with `--after` naming a round 1 run
- **THEN** the manifest records round 2 and the earlier run's ID

#### Scenario: Earlier run not validated
- **WHEN** `--after` names a run that has no validation report
- **THEN** the command exits non-zero and creates no run directory

### Requirement: Rounds are capped by the tool
`sdlc review prepare --after <run>` SHALL refuse to create a round beyond the third, exiting non-zero with a message that the fix-round cap is reached and the change goes to the owner.

#### Scenario: Fourth round refused
- **WHEN** a run is prepared with `--after` naming a round 3 run
- **THEN** no run directory is created and the command exits non-zero naming the cap

### Requirement: Test edits between rounds are recorded
A run prepared with `--after` SHALL record which test files differ from their state in the earlier run, where test files are those the project's test patterns match.

#### Scenario: Test edited during a fix
- **WHEN** a test file is modified between round 1 and round 2
- **THEN** the round 2 manifest lists that file as edited since the previous round

#### Scenario: Only code edited
- **WHEN** only non-test files change between rounds
- **THEN** the manifest's list of edited test files is empty

### Requirement: The reviewed tree is recorded
`sdlc review prepare` SHALL record in the manifest the git tree of the working tree it reviews, including untracked files and leaving out ignored ones, without changing the index, the working tree or any ref.

#### Scenario: Tree matches a later commit
- **WHEN** a bundle is prepared and every change is then committed as it stood
- **THEN** the manifest's reviewed tree equals the tree of that commit

#### Scenario: Index untouched
- **WHEN** a bundle is prepared in a project with some changes staged and others not
- **THEN** `git status` reports the same staged and unstaged changes as before
