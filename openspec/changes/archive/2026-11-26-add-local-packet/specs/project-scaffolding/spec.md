# Spec Delta

## ADDED Requirements

### Requirement: Scaffolding adds the "done" rule to CLAUDE.md
`sdlc init` SHALL add a marked section to the project's `CLAUDE.md` telling the agent to run `/sdlc-review:packet` before reporting a change complete and to report the packet's outcome, creating the file when it does not exist. It SHALL leave every other part of the file unchanged, and SHALL replace only its own marked section when that section is out of date.

#### Scenario: CLAUDE.md exists
- **WHEN** `sdlc init` runs in a project whose `CLAUDE.md` has no marked section
- **THEN** the section is appended and the rest of the file is byte-for-byte unchanged

#### Scenario: Section already present
- **WHEN** `sdlc init` runs again
- **THEN** `CLAUDE.md` is unchanged and the report says so

#### Scenario: Dry run
- **WHEN** `sdlc init --dry-run` runs
- **THEN** the report says the section would be added and `CLAUDE.md` is not written

### Requirement: The pre-push hook is installed only on request
`sdlc init --pre-push-hook` SHALL install a git pre-push hook that refuses a push when a commit being pushed has no packet, and names how to produce one and how to bypass the check. Without the flag no hook SHALL be installed. An existing pre-push hook that this tool did not write SHALL never be overwritten.

#### Scenario: Hook requested
- **WHEN** `sdlc init --pre-push-hook` runs in a project with no pre-push hook
- **THEN** an executable hook exists in the directory git reads hooks from, and the report lists it

#### Scenario: Foreign hook present
- **WHEN** a pre-push hook that this tool did not write already exists
- **THEN** it is left unchanged and the report says the hook was not installed and why

#### Scenario: Flag absent
- **WHEN** `sdlc init` runs without `--pre-push-hook`
- **THEN** no hook is written

### Requirement: The pre-push hook checks pushed commits against packets
The installed hook SHALL allow a push when every branch tip being pushed has a tree that a packet under `.review/` was rendered for, SHALL allow deletions, and SHALL otherwise refuse the push. It SHALL work without the plugin or the Go toolchain being present.

#### Scenario: Tip has a packet
- **WHEN** a branch is pushed whose tip was committed unchanged from a reviewed working tree
- **THEN** the hook exits 0

#### Scenario: Tip has no packet
- **WHEN** a branch is pushed whose tip differs from every reviewed tree
- **THEN** the hook exits non-zero and prints the commit, `/sdlc-review:packet`, and `git push --no-verify`

#### Scenario: Branch deletion
- **WHEN** a push only deletes a remote branch
- **THEN** the hook exits 0
