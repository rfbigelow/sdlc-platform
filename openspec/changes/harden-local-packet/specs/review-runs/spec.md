# Spec Delta

## MODIFIED Requirements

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
