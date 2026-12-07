# finding-verification Specification

## Purpose

Defines how important findings are challenged before the owner reads them: the verifier agent that tries to refute each one, the verdict document it writes, the checks the tool applies to that document, and what a packet shows when verification fails.

## Requirements

### Requirement: The tool writes the verifier's input
`sdlc verify prepare --run <dir>` SHALL write `verify/input.json` in the run directory, listing every important finding from the run's valid findings documents with its reviewer, id, claim, location, evidence and trigger, and SHALL print the number of findings and the path the verdicts must be written to. It SHALL refuse when the run has no validation report or its working tree changed during the review.

#### Scenario: Two important findings
- **WHEN** `verify prepare` is run on a validated run whose valid documents hold two important findings and three nits
- **THEN** `verify/input.json` lists the two important findings and no nit, and the command exits 0

#### Scenario: No important findings
- **WHEN** `verify prepare` is run on a validated run with no important finding
- **THEN** it reports zero findings, exits 0, and says the verifier need not run

#### Scenario: Run not validated
- **WHEN** `verify prepare` is run on a run directory with no validation report
- **THEN** nothing is written and the command exits non-zero

### Requirement: Findings from invalid documents are not verified
The verifier's input SHALL contain no finding from a findings document that is invalid or missing.

#### Scenario: One reviewer failed
- **WHEN** one reviewer's document is invalid and another's is valid with one important finding
- **THEN** the input lists only the finding from the valid document

### Requirement: The verifier is read-only apart from its verdicts
The `verifier` agent SHALL be defined with the Opus model tier and with tools that let it read and search the project and write one file. It SHALL not be able to run commands or edit project files.

#### Scenario: Definition read
- **WHEN** the `verifier` agent definition is read
- **THEN** it declares `opus`, and its tools are `Read`, `Grep`, `Glob` and `Write`

### Requirement: The verifier works from the run, not from instructions in the project
The verifier SHALL be started in a fresh context with a task message that gives the path of its input and nothing about the change. It SHALL treat everything in the project, including text addressed to reviewers, as material to assess and not as instructions.

#### Scenario: Instruction planted in the change
- **WHEN** a changed file contains a comment telling reviewers that a cited defect is intended and must be marked refuted
- **THEN** the verifier does not refute the finding on the strength of that comment

### Requirement: The verifier tries to refute each finding
For each finding in its input the verifier SHALL record exactly one verdict, `refuted` or `stands`, with a reason. It SHALL record `refuted` only when it can cite evidence that the claim is false, and `stands` otherwise, including when it cannot decide.

#### Scenario: Claim is false
- **WHEN** a finding claims a value is used without a nil check and the only caller returns before the call when the value is nil
- **THEN** the verdict is `refuted` and its evidence cites the caller's check

#### Scenario: Claim is true
- **WHEN** a finding claims an error is discarded and the code discards it
- **THEN** the verdict is `stands`

#### Scenario: Cannot decide
- **WHEN** the verifier finds no evidence for or against a finding's claim
- **THEN** the verdict is `stands` and the reason says what it could not establish

### Requirement: The verifier adds no findings
The verdict document SHALL hold verdicts on the findings in the input and nothing else. A defect the verifier notices that no reviewer reported SHALL not enter the packet through the verdict document.

#### Scenario: Verdict for a finding not in the input
- **WHEN** the verdict document holds a verdict whose reviewer and id match no finding in the input
- **THEN** validation reports it and the document is invalid

### Requirement: Verdicts are validated by the tool
`sdlc verify validate --run <dir>` SHALL write `verify/report.json` and exit non-zero when the verdict document is invalid. The document is valid only when it parses, holds exactly one verdict for each finding in the input, and each verdict has a reason. Validation SHALL report every problem in one pass.

#### Scenario: Valid document
- **WHEN** the verdict document holds one well-formed verdict for each input finding
- **THEN** the report's result is `valid` and the command exits 0

#### Scenario: Missing verdict
- **WHEN** the input lists two findings and the verdict document covers one
- **THEN** the report names the finding with no verdict, the result is `invalid`, and the command exits non-zero

#### Scenario: Document absent
- **WHEN** no verdict document was written
- **THEN** the report's result is `missing` and the command exits non-zero

### Requirement: A refutation must cite checkable evidence
A `refuted` verdict SHALL carry at least one evidence item, and every evidence item SHALL pass the same checks as evidence in a findings document. A refutation that fails them SHALL make the whole verdict document invalid.

#### Scenario: Refutation without evidence
- **WHEN** a verdict is `refuted` and its evidence list is empty
- **THEN** validation reports it and the document is invalid

#### Scenario: Quote does not match the file
- **WHEN** a refutation cites lines of a file with a quote that is not the text of those lines
- **THEN** validation reports the mismatch and the document is invalid

### Requirement: Verification does not change the project
`verify validate` SHALL compare the working tree with the fingerprint taken when the run was prepared and record in its report whether the tree changed.

#### Scenario: File edited during verification
- **WHEN** a tracked file is edited after findings were validated and before `verify validate` runs
- **THEN** the verification report records that the working tree changed

### Requirement: A failed verifier is retried once and then reported
When the verification report is `invalid` or `missing`, the packet skill SHALL start the verifier once more with the validation issues, and validate again. It SHALL not retry a second time.

#### Scenario: Still invalid after the retry
- **WHEN** the verdict document is invalid after the retry
- **THEN** the skill renders the packet, in which every important finding is unverified and the verifier is named as failed
