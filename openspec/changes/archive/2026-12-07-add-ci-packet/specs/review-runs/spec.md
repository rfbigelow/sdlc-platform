# Spec Delta

## ADDED Requirements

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
