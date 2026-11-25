# fact-collectors Specification

## Purpose

Defines the scripted collectors that compute facts about a change (files, protected paths, dependencies, check results, OpenSpec state) so that review packets report them from tool output and never from generation.

## Requirements

### Requirement: Collectors share one output envelope
Every `sdlc collect <name>` command SHALL print exactly one JSON document to standard output with the fields `collector`, `schemaVersion`, `status`, `facts` and `findings`, where `status` is one of `ok`, `skipped` or `error`.

#### Scenario: Successful collector
- **WHEN** a collector runs to completion
- **THEN** standard output is a single JSON document with `status` set to `ok` and the collector's facts under `facts`

#### Scenario: Unknown collector name
- **WHEN** `sdlc collect` is given a name that is not a collector
- **THEN** it exits with code 2 and prints a usage error to standard error

### Requirement: Collectors never report an empty success
A collector that cannot compute its facts SHALL report `skipped` or `error` with a `reason`, and SHALL NOT report `ok` with empty facts in that case.

#### Scenario: Missing prerequisite
- **WHEN** a collector's input is absent, such as no project config for `checks`
- **THEN** its status is `skipped` and `reason` names what is missing

#### Scenario: External tool fails
- **WHEN** a tool the collector calls cannot be run or returns unparseable output
- **THEN** its status is `error` and `reason` includes the tool name and its error

### Requirement: Exit code reflects collector health only
A collector SHALL exit 0 when its status is `ok` or `skipped` and 1 when its status is `error`; what the facts say about the change SHALL NOT affect the exit code.

#### Scenario: Facts describe a failing test run
- **WHEN** the `checks` collector runs a test command that fails
- **THEN** the failure is recorded in `facts` and the collector exits 0

### Requirement: Comparison range is explicit and recorded
Collectors that compare revisions SHALL accept `--repo`, `--base` and `--head`, SHALL compare `head` against its merge base with `base`, and SHALL record the resolved commit IDs in their facts.

#### Scenario: Defaults
- **WHEN** no range flags are given
- **THEN** `head` is the working tree including uncommitted changes, and `base` is the repository's default branch

#### Scenario: Local default branch is behind the remote
- **WHEN** no base is given, the remote's default branch is not recorded locally, and local `main` is behind `origin/main`
- **THEN** `base` is `origin/main`, so commits already merged upstream are not reported as part of the change

#### Scenario: Base cannot be resolved
- **WHEN** the base ref does not exist in the repository
- **THEN** the collector's status is `error` and `reason` names the ref

### Requirement: Range flags apply only to comparing collectors
The `checks` and `openspec` collectors always inspect the working tree and the checked-out branch. They SHALL reject `--base` and `--head` as usage errors, their envelopes SHALL say that the working tree was inspected, and `collect all` given `--head` SHALL note that those two collectors did not use it.

#### Scenario: Head given to checks
- **WHEN** `sdlc collect checks --head HEAD` is run
- **THEN** it exits with code 2 and runs no command

#### Scenario: Collect all with a committed head
- **WHEN** `sdlc collect all --head HEAD` is run
- **THEN** the `checks` and `openspec` envelopes record `inspected` as `worktree`, and the document's `notes` say `--head` applied only to the comparing collectors

### Requirement: Comparing collectors read config from the inspected revision
The `diff` and `protected-paths` collectors SHALL read the project config from the revision being inspected: the working tree for a working-tree head, otherwise the head commit.

#### Scenario: Uncommitted config edit with a committed head
- **WHEN** the working tree's config removes the test patterns and `sdlc collect diff --head HEAD` is run
- **THEN** test files in the commit are still marked using the committed config

### Requirement: Diff collector reports changed files
The `diff` collector SHALL list every changed file with its change type, lines added and deleted, a binary flag, and the previous path for renames, together with totals.

#### Scenario: Mixed change
- **WHEN** the range adds one file, modifies one, renames one and deletes one
- **THEN** `facts.files` has four entries with the matching change types, and the renamed entry carries its previous path

#### Scenario: No changes
- **WHEN** the range contains no differences
- **THEN** status is `ok`, `facts.files` is empty and `facts.totals.files` is 0

#### Scenario: File removed from the index but kept on disk
- **WHEN** a tracked file is removed from the index with its working copy left in place
- **THEN** it appears once in `facts.files`, marked both deleted and untracked, and is counted once in the totals

### Requirement: Diff collector marks test files
The `diff` collector SHALL mark each changed file that matches the project's configured test-file patterns and SHALL report how many test files changed.

#### Scenario: Go test file changed
- **WHEN** a file matching a configured test pattern such as `**/*_test.go` is modified
- **THEN** that file is marked as a test file and counted in the test-file total

### Requirement: Protected-paths collector reports hits with their rule
The `protected-paths` collector SHALL report every changed file that matches a protected pattern in the project config, including for renames the previous path, and SHALL name the pattern that matched.

#### Scenario: Workflow file changed
- **WHEN** `.github/workflows/ci.yml` is modified and the config protects `.github/workflows/**`
- **THEN** `facts.hits` contains that file with that pattern

#### Scenario: Protected file renamed away
- **WHEN** a file under a protected pattern is renamed to an unprotected path
- **THEN** it is reported as a hit by its previous path

#### Scenario: No protected patterns configured
- **WHEN** the project config has no protected-paths list
- **THEN** status is `skipped` with a reason, not `ok` with zero hits

### Requirement: A change cannot switch off its own protected-path reporting
The `protected-paths` collector SHALL also apply the patterns in force at the merge base, and SHALL always treat `.sdlc/**` and `REVIEW.md` as protected once the project has any protected patterns. Each hit SHALL say whether its pattern came from the inspected config, the merge-base config, or the built-in list.

#### Scenario: Pattern removed on the branch
- **WHEN** a branch deletes `.github/workflows/**` from the config and modifies a workflow file
- **THEN** the workflow file is a hit with source `base-config`, the pattern is listed in `facts.removedPatterns`, and the config file is a hit with source `built-in`

#### Scenario: Config deleted on the branch
- **WHEN** a branch deletes `.sdlc/config.json` and modifies a file the merge-base config protected
- **THEN** status is `ok`, not `skipped`, and both the file and the deleted config are hits

### Requirement: Protected patterns use documented glob semantics
Protected and test-file patterns SHALL be matched against repository-relative paths with `*` matching within one path segment, `**` matching any number of segments, and `?` matching one character. Every other character SHALL match itself, and a config containing an empty pattern SHALL be rejected.

#### Scenario: Brackets are literal
- **WHEN** the pattern is `app/[id]/**` and the changed files are `app/[id]/page.tsx` and `app/i/page.tsx`
- **THEN** only `app/[id]/page.tsx` matches

#### Scenario: Empty pattern
- **WHEN** the config's protected-paths list contains an empty string
- **THEN** collectors that read the config report `error` naming the entry

#### Scenario: Double star spans directories
- **WHEN** the pattern is `**/secrets/**` and the changed file is `deploy/prod/secrets/db.env`
- **THEN** the file matches

#### Scenario: Single star stays in one segment
- **WHEN** the pattern is `config/*.yaml` and the changed file is `config/env/prod.yaml`
- **THEN** the file does not match

### Requirement: Deps collector reports Go module changes
For each `go.mod` changed in the range, the `deps` collector SHALL report modules added, removed and changed in version, each marked direct or indirect, and any change to the Go or toolchain version.

#### Scenario: Dependency added
- **WHEN** a `require` line for a new module is added to `go.mod`
- **THEN** `facts.added` lists the module path, its version and whether it is direct

#### Scenario: Version bumped
- **WHEN** an existing module's version changes
- **THEN** `facts.changed` lists the module with its old and new versions

### Requirement: Deps collector reports directives that change what is built
For each changed `go.mod`, the `deps` collector SHALL report `replace` directives added, removed or retargeted, and `exclude` and `tool` directives added or removed, because these change the code that is built without changing any required version.

#### Scenario: Dependency replaced by a fork
- **WHEN** a branch adds `replace example.com/a => example.com/fork v1.0.1` and changes no `require` line
- **THEN** `facts.replaced` lists the module with change `added` and its new target and version, while the added, removed and changed lists are empty

#### Scenario: Replace retargeted
- **WHEN** an existing `replace` directive is pointed at a different target
- **THEN** `facts.replaced` lists it with change `changed` and both the old and new targets

### Requirement: Deps collector does not hide unsupported manifests
When a dependency manifest or lockfile of an ecosystem the collector cannot parse is changed, the `deps` collector SHALL list it under `facts.unparsed` instead of omitting it.

#### Scenario: package.json changed
- **WHEN** a `package.json` is modified in the range
- **THEN** it appears in `facts.unparsed` with its path

#### Scenario: No manifests changed
- **WHEN** no dependency manifest is changed in the range
- **THEN** status is `ok` and the added, removed, changed and unparsed lists are empty

### Requirement: Checks collector runs the configured commands
The `checks` collector SHALL run each build, test and lint command from the project config in the project directory and SHALL record for each its command line, exit code, duration and the tail of its output.

#### Scenario: All checks pass
- **WHEN** every configured command exits 0
- **THEN** each check is recorded with `passed` true and its exit code and duration

#### Scenario: A check is not configured
- **WHEN** the config has test and build commands but no lint command
- **THEN** lint is recorded as not configured, and the other checks still run

#### Scenario: Check leaves a background process running
- **WHEN** a check command exits 0 but leaves a background process holding its output open
- **THEN** the check is recorded as passed with exit code 0, without waiting for the background process

### Requirement: Checks collector bounds each command
Each check command SHALL be subject to a timeout, and a command that exceeds it SHALL be stopped and recorded as timed out.

#### Scenario: Command hangs
- **WHEN** a check command runs longer than the timeout
- **THEN** it is terminated and recorded with `timedOut` true and `passed` false

### Requirement: OpenSpec collector resolves the change
The `openspec` collector SHALL resolve the change ID from the `--change` flag, or else from a branch name that equals or ends with `/<id>` for an active change, and SHALL report a null change when neither yields one.

#### Scenario: Branch names the change
- **WHEN** the current branch is `change/first-reconciliation` and an active change has that ID
- **THEN** `facts.change.id` is `first-reconciliation` and `facts.change.resolvedFrom` is `branch`

#### Scenario: No matching change
- **WHEN** no flag is given and the branch matches no active change
- **THEN** status is `ok` and `facts.change` is null

#### Scenario: Flag names an unknown change
- **WHEN** `--change` names an ID that is not an active change
- **THEN** status is `error` and `reason` names the ID

### Requirement: OpenSpec collector reports change state from the CLI
For a resolved change, the `openspec` collector SHALL report the OpenSpec CLI version, the change's artifact completion, its task counts and a per-spec summary of its deltas, all taken from OpenSpec CLI output.

#### Scenario: Change with all artifacts
- **WHEN** the resolved change has a proposal, specs, design and tasks
- **THEN** `facts` records each artifact as present, the completed and total task counts, and the delta count per spec

### Requirement: Strict validation issues become findings
The `openspec` collector SHALL validate the resolved change in strict mode and SHALL report each validation issue as an entry in `findings` with its level, path and message.

#### Scenario: Change fails strict validation
- **WHEN** strict validation reports issues for the change
- **THEN** `facts.validation.valid` is false, each issue appears in `findings`, and the collector still exits 0

#### Scenario: Change is valid
- **WHEN** strict validation reports no issues
- **THEN** `facts.validation.valid` is true and `findings` is empty

### Requirement: OpenSpec collector distinguishes absence from failure
The `openspec` collector SHALL report `skipped` when the project has no OpenSpec root and `error` when the OpenSpec CLI is not installed or its output cannot be parsed.

#### Scenario: Project without OpenSpec
- **WHEN** the collector runs in a repository with no OpenSpec root
- **THEN** status is `skipped` and `reason` says no OpenSpec root was found

#### Scenario: CLI not installed
- **WHEN** the `openspec` command is not on PATH
- **THEN** status is `error` and `reason` says the OpenSpec CLI is missing

### Requirement: Collect all combines every collector
`sdlc collect all` SHALL run every collector over the same range and print one JSON document containing each collector's envelope keyed by collector name, and one collector's failure SHALL NOT prevent the others from running.

#### Scenario: One collector errors
- **WHEN** `collect all` is run and the `openspec` collector errors
- **THEN** the combined document contains all five envelopes, the others are unaffected, and the command exits 1

#### Scenario: Checks excluded
- **WHEN** `collect all --skip checks` is run
- **THEN** the `checks` envelope has status `skipped` with the reason that it was excluded
