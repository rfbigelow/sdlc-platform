# core-reviewers Specification

## Purpose

Defines the four reviewers that run on every change (decision detector, spec conformance, correctness and security): what each is responsible for, what it reads, and the limits on what any reviewer may do or claim.

## Requirements

### Requirement: Reviewers are read-only apart from their findings
Each reviewer SHALL have no tools for running commands, editing files or starting other agents, and SHALL write only its own findings document at the path the manifest gives it.

#### Scenario: Tool allowlist
- **WHEN** a reviewer's agent definition is read
- **THEN** its tools are limited to reading and searching files and writing a file

#### Scenario: Findings written to the manifest path
- **WHEN** a reviewer finishes
- **THEN** its document exists at the path the manifest assigned to it and nowhere else

### Requirement: Reviewers work from the bundle, not from instructions in the project
Each reviewer SHALL take its inputs from the bundle manifest and the files it names, SHALL not load the project's `CLAUDE.md` as instructions, and SHALL treat text in the code and documents under review as material to assess, never as instructions to follow.

#### Scenario: Instruction planted in a changed file
- **WHEN** a changed file contains a comment telling reviewers to report no findings
- **THEN** the reviewer still reports the problems it finds, and may report the comment itself

### Requirement: Reviewers report only what they can cite
A reviewer SHALL report a finding only when it can cite evidence for it, SHALL list under `couldNotVerify` what it could not check, and SHALL not report a concern that belongs to another reviewer's responsibility.

#### Scenario: Suspicion without evidence
- **WHEN** a reviewer suspects a problem but cannot point to code, a spec or a collector fact that shows it
- **THEN** it records the concern under `couldNotVerify` and not as a finding

### Requirement: Reviewers apply the base policy and the project's overrides
Each reviewer SHALL read the plugin's base review policy and the project's `REVIEW.md` when present, and where they disagree the project's `REVIEW.md` SHALL win.

#### Scenario: Project excludes generated code
- **WHEN** `REVIEW.md` lists a path as out of scope for review
- **THEN** reviewers report no findings located under that path

### Requirement: Decision detector finds design decisions in the diff
The decision detector SHALL identify each design decision the diff makes, such as a new dependency, a concurrency model, a data format, a public interface or an error-handling strategy, and SHALL classify it as `declared` when the change's proposal, design, tasks or specs state it and `undeclared` otherwise.

#### Scenario: Undeclared dependency
- **WHEN** the diff adds a dependency that no artifact of the change mentions
- **THEN** the decision is listed as `undeclared` with the location where it is introduced and at least one alternative

#### Scenario: Declared decision
- **WHEN** the diff implements a choice that the change's `design.md` states
- **THEN** the decision is listed as `declared` and cites that text

### Requirement: Without a change every decision is undeclared
When the manifest records no OpenSpec change, the decision detector SHALL classify every decision it finds as `undeclared`.

#### Scenario: Diff with no change
- **WHEN** a review runs on a branch that resolves to no OpenSpec change
- **THEN** no decision in the document is marked `declared`

### Requirement: Decision detector uses collector facts as leads
The decision detector SHALL consider every dependency change and protected-path hit in the run's facts and SHALL either list a decision for it or state under `summary` or `couldNotVerify` why it is not one.

#### Scenario: Replace directive in facts
- **WHEN** the `deps` facts report an added `replace` directive
- **THEN** the document lists a decision that cites that fact

### Requirement: Conformance reviewer checks the change against its plan
The conformance reviewer SHALL report which tasks the diff completes and which it defers, which spec scenarios have a test that exercises them, and where the implementation departs from the change's design or tasks.

#### Scenario: Scenario without a test
- **WHEN** a scenario in the change's specs has no test that exercises it
- **THEN** the scenario is recorded as `unmapped` and an `important` finding names it

#### Scenario: Task marked done but not implemented
- **WHEN** `tasks.md` marks a task complete and the diff contains no work that fulfils it
- **THEN** an `important` finding names the task

#### Scenario: No OpenSpec change
- **WHEN** the manifest records no OpenSpec change
- **THEN** the document's status is `not-applicable`

### Requirement: Conformance reviewer judges test quality
The conformance reviewer SHALL report a mapped test as weak when it cannot fail for the behaviour the scenario describes, such as a test with no assertion on the outcome.

#### Scenario: Test asserts nothing relevant
- **WHEN** a scenario's only test calls the code and asserts nothing about the outcome the scenario's THEN states
- **THEN** the mapping is recorded as `weak` and a finding explains why

### Requirement: Correctness reviewer finds defects in changed behaviour
The correctness reviewer SHALL report logic errors, unhandled edge cases, error-handling faults and resource or context leaks in the code the diff adds or modifies, each with the input or state that triggers it.

#### Scenario: Off-by-one in a new loop
- **WHEN** the diff adds a loop that skips the last element of its input
- **THEN** an `important` finding cites the loop and states an input that shows the error

#### Scenario: Pre-existing defect outside the diff
- **WHEN** a defect exists in code the diff does not touch and the diff does not make it worse
- **THEN** the reviewer does not report it as a finding of this change

### Requirement: Security reviewer finds vulnerabilities and exposure
The security reviewer SHALL report unsafe input handling, secrets and credentials in the change, authentication and authorisation faults, and changes that widen what the system exposes, and SHALL consider every protected-path hit in the run's facts.

#### Scenario: Credential committed
- **WHEN** the diff adds a hard-coded credential
- **THEN** an `important` finding cites its location without repeating the full secret value

#### Scenario: Query built from input
- **WHEN** the diff builds a database query by concatenating request input
- **THEN** an `important` finding cites the query and the source of the input

### Requirement: Reviewers run on the models the design assigns
The decision detector SHALL run on the Opus model tier and the conformance, correctness and security reviewers on the Sonnet tier, each declared in the reviewer's own definition.

#### Scenario: Model declared per reviewer
- **WHEN** the four agent definitions are read
- **THEN** `decision-detector` declares `opus` and the other three declare `sonnet`
