# review-findings Specification

## Purpose

Defines the findings document every reviewer writes and the validation that makes each claim trace to code, a spec or tool output, so later stages can rank and report findings without re-checking where they came from.

## Requirements

### Requirement: Reviewers share one findings document
Every reviewer SHALL write exactly one JSON document with the fields `schemaVersion`, `reviewer`, `runId`, `status`, `summary`, `findings` and `couldNotVerify`, where `status` is `complete` or `not-applicable`.

#### Scenario: Completed review with nothing to report
- **WHEN** a reviewer finds no issues
- **THEN** its document has status `complete` and an empty `findings` list, and it is valid

#### Scenario: Reviewer does not apply
- **WHEN** a reviewer cannot do its job for a stated reason, such as conformance review with no OpenSpec change
- **THEN** its document has status `not-applicable` with a `reason`, and it is valid

### Requirement: Findings carry the shared fields
Each finding SHALL have an `id` unique within its document, a `severity` of `important` or `nit`, a `confidence` of `high`, `medium` or `low`, a `category`, a one-sentence `claim`, a `location` and at least one `evidence` item.

#### Scenario: Finding without evidence
- **WHEN** a finding has an empty `evidence` list
- **THEN** validation fails and names the finding

#### Scenario: Unknown severity
- **WHEN** a finding's `severity` is not `important` or `nit`
- **THEN** validation fails and names the finding and the value

### Requirement: Code evidence is checked against the repository
A `code` evidence item SHALL give a path, a line range and a quote, and validation SHALL confirm that the file exists, the range lies within it, and the quote appears in that range, ignoring differences in whitespace.

#### Scenario: Quote matches
- **WHEN** the quoted text appears within the cited lines of the cited file
- **THEN** the evidence item is accepted

#### Scenario: Quote not found
- **WHEN** the quoted text does not appear within the cited lines
- **THEN** validation fails and reports the finding, the path and the range

#### Scenario: File does not exist
- **WHEN** a code evidence item cites a path that is not in the repository
- **THEN** validation fails and reports the path

### Requirement: Spec evidence is checked against OpenSpec artifacts
A `spec` evidence item SHALL give the path of an OpenSpec artifact and a quote, and validation SHALL confirm that the file is inside the project's OpenSpec root and contains the quote.

#### Scenario: Quote from a change's design
- **WHEN** a spec evidence item quotes a sentence that appears in the change's `design.md`
- **THEN** the evidence item is accepted

#### Scenario: Path outside OpenSpec
- **WHEN** a spec evidence item cites a file outside the OpenSpec root
- **THEN** validation fails and reports the path

### Requirement: Fact evidence is checked against the run's collector facts
A `fact` evidence item SHALL name a collector and a pointer into that collector's facts, and validation SHALL confirm that the pointer resolves in the facts recorded for the run.

#### Scenario: Pointer resolves
- **WHEN** a fact evidence item points at an existing entry in the run's `checks` facts
- **THEN** the evidence item is accepted

#### Scenario: Collector did not run
- **WHEN** a fact evidence item names a collector whose status in the run is not `ok`
- **THEN** validation fails and reports the collector

### Requirement: Decisions are recorded with their declaration status
The decision detector's document SHALL carry a `decisions` list in which each decision states what was decided, where, whether it is `declared` or `undeclared`, how reversible it is, and the alternatives. A `declared` decision SHALL cite the upstream text that declares it as spec evidence.

#### Scenario: Declared decision without a citation
- **WHEN** a decision is marked `declared` and has no spec evidence
- **THEN** validation fails and names the decision

#### Scenario: Undeclared decision
- **WHEN** a decision is marked `undeclared` and cites the code where it was made
- **THEN** the decision is accepted

### Requirement: Conformance results are recorded in a fixed shape
The conformance reviewer's document SHALL carry a `conformance` section listing each task as done or deferred, each spec scenario with the tests that cover it or a status of `unmapped`, and any plan drift. Validation SHALL confirm that each named scenario exists in the change and each named test exists in the cited file.

#### Scenario: Scenario mapped to a test
- **WHEN** a scenario is mapped to a test name that appears in the cited test file
- **THEN** the mapping is accepted

#### Scenario: Scenario that does not exist
- **WHEN** the section names a scenario that is not in the change's specs
- **THEN** validation fails and names the scenario

### Requirement: Validation reports every problem in one pass
`sdlc findings validate` SHALL check every reviewer document of a run and print one JSON report listing each document as valid or invalid with all of its issues, and SHALL exit 0 only when every expected document is present and valid.

#### Scenario: One document invalid
- **WHEN** three documents are valid and one has two bad evidence items
- **THEN** the report lists both issues for that document, marks the other three valid, and the command exits 1

#### Scenario: Expected document missing
- **WHEN** a reviewer the run expected wrote no document
- **THEN** the report marks that reviewer as missing and the command exits 1

#### Scenario: Not valid JSON
- **WHEN** a reviewer's document cannot be parsed
- **THEN** the report marks it invalid with the parse error, and the other documents are still checked

### Requirement: Nits are capped
A reviewer's document SHALL contain at most five findings of severity `nit`, with any further nits reported only as a count in `nitsOmitted`.

#### Scenario: Too many nits
- **WHEN** a document lists six findings of severity `nit`
- **THEN** validation fails and says the cap was exceeded
