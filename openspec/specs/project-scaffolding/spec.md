# project-scaffolding Specification

## Purpose

Defines the footprint that `init-project` writes into a project so the review platform can run there, and how scaffolding behaves when some of those files already exist.

## Requirements

### Requirement: Scaffolding writes the project footprint
`sdlc init` SHALL create, in the target project, a `.sdlc/config.json`, a `REVIEW.md` stub, a `.gitignore` entry for `.review/`, and plugin enablement settings.

#### Scenario: Fresh project
- **WHEN** `sdlc init` is run in a git repository that has none of the footprint files
- **THEN** all four parts of the footprint exist afterwards and the command exits 0

#### Scenario: Not a git repository
- **WHEN** `sdlc init` is run in a directory that is not inside a git repository
- **THEN** it writes nothing and exits non-zero with a message saying so

### Requirement: Scaffolding reports what it did
`sdlc init` SHALL print a JSON report listing each footprint file with one of the actions `created`, `updated`, `unchanged` or `skipped`, and a reason for any `skipped` entry.

#### Scenario: Report on a fresh project
- **WHEN** `sdlc init` completes in a fresh project
- **THEN** the report lists every footprint file with action `created`

#### Scenario: Dry run
- **WHEN** `sdlc init --dry-run` is run
- **THEN** the report shows the actions that would be taken and no file in the project is changed

### Requirement: Scaffolding is idempotent
Running `sdlc init` a second time with the same arguments SHALL change no files.

#### Scenario: Second run
- **WHEN** `sdlc init` is run twice in a row
- **THEN** the second report lists every footprint file as `unchanged` and `git status` shows no new modifications

### Requirement: Existing settings are preserved
When a settings file already exists, `sdlc init` SHALL add only the marketplace and plugin enablement entries and SHALL leave every other key and value as it was.

#### Scenario: Settings file with hooks
- **WHEN** `sdlc init` is run in a project whose `.claude/settings.json` defines hooks
- **THEN** the hooks are still present and unchanged, and the plugin enablement entries are added

#### Scenario: Settings file is not valid JSON
- **WHEN** the existing settings file cannot be parsed
- **THEN** `sdlc init` leaves it untouched, marks it `skipped` with the parse error, and exits non-zero

### Requirement: Existing project files are never overwritten
`sdlc init` SHALL NOT replace the contents of an existing `.sdlc/config.json` or `REVIEW.md`.

#### Scenario: Config already present
- **WHEN** `sdlc init` is run in a project that already has `.sdlc/config.json`
- **THEN** the file is byte-for-byte unchanged and is reported as `unchanged`

### Requirement: Marketplace source and settings scope are selectable
`sdlc init` SHALL accept the marketplace source to record (a local directory, or a GitHub repository with an optional ref) and the settings scope to write it to (`project` or `local`). The scope SHALL default to `local` for a directory source and `project` for a repository source.

#### Scenario: Local directory at local scope
- **WHEN** `sdlc init --marketplace-dir <path>` is run with or without `--scope local`
- **THEN** the enablement entries are written to `.claude/settings.local.json` and `.claude/settings.json` is not modified

#### Scenario: GitHub repository pinned to a ref
- **WHEN** `sdlc init --marketplace-repo <owner/repo> --ref <tag> --scope project` is run
- **THEN** `.claude/settings.json` records a GitHub marketplace source with that ref and enables `sdlc-review@sdlc-platform`

### Requirement: Machine-specific paths are never committed
`sdlc init` SHALL refuse to write a local directory source at project scope, and when it writes local settings it SHALL make sure git ignores that file.

#### Scenario: Directory source at project scope
- **WHEN** `sdlc init --marketplace-dir <path> --scope project` is run
- **THEN** it exits with code 2 and writes nothing

#### Scenario: Local settings not yet ignored
- **WHEN** `sdlc init` runs at local scope in a project where nothing ignores `.claude/settings.local.json`
- **THEN** an ignore entry for that file is added to `.gitignore`

#### Scenario: Local settings already ignored
- **WHEN** `sdlc init` runs at local scope and git already ignores the local settings file
- **THEN** no ignore entry for it is added

### Requirement: Scaffolding says where installation is still needed
Because enabling a plugin in settings does not install it, the report SHALL include the exact `claude plugin install` command for the chosen scope and SHALL say where it is still needed. The `init-project` skill, which only runs where the plugin is already installed, SHALL NOT tell the user to install it on the current machine.

#### Scenario: Install command in the report
- **WHEN** `sdlc init` completes
- **THEN** the report contains the install command for `sdlc-review@sdlc-platform` at the chosen scope

#### Scenario: Local scope
- **WHEN** `sdlc init` completes at local scope
- **THEN** the report says the settings apply to this machine only and that nothing more is needed where the plugin is already installed, and the skill says nothing about installing

#### Scenario: Project scope
- **WHEN** `sdlc init` completes at project scope
- **THEN** the report says each other machine or clone needs the install commands once, and the skill passes that on without asking the user to install on the current machine

### Requirement: Missing OpenSpec is reported, not created
`sdlc init` SHALL report whether the project has an OpenSpec root and SHALL NOT initialise OpenSpec itself.

#### Scenario: Project without OpenSpec
- **WHEN** `sdlc init` is run in a project with no `openspec/` directory
- **THEN** the report notes that OpenSpec is missing and no `openspec/` directory is created

### Requirement: Config template carries starting values
The generated `.sdlc/config.json` SHALL contain a protected-paths list pre-filled with the review configuration itself (`.sdlc/**`, `REVIEW.md`), secrets and CI workflow patterns, and check commands inferred from the project when a known convention is present.

#### Scenario: Project with a Makefile
- **WHEN** `sdlc init` is run in a project whose Makefile defines `build`, `test` and `lint` targets
- **THEN** the generated config sets the check commands to `make build`, `make test` and `make lint`

#### Scenario: No known convention
- **WHEN** no build, test or lint convention is detected
- **THEN** the generated config leaves the check commands empty and the report says they need filling in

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

### Requirement: The pre-push hook refuses when it cannot decide
When the installed hook cannot find the repository's top level or cannot read a pushed commit, it SHALL refuse the push, say what it could not do, and say how to bypass the check. For each `packet.json` it cannot read, it SHALL print a warning naming the file and continue with the others.

#### Scenario: Repository top level not found
- **WHEN** the hook runs where git cannot report a working tree's top level
- **THEN** the hook exits non-zero, says it could not find the repository, and prints `git push --no-verify`

#### Scenario: Pushed commit cannot be read
- **WHEN** the hook is given a local commit that git cannot resolve
- **THEN** the hook exits non-zero and names the commit

#### Scenario: Packet file unreadable
- **WHEN** one run's `packet.json` cannot be read and another run's packet was rendered for the pushed tip's tree
- **THEN** the hook exits 0 and prints a warning naming the file it could not read

### Requirement: The caller workflow is written only on request
`sdlc init --ci-workflow` SHALL write `.github/workflows/sdlc-packet.yml`, which calls this platform's packet workflow at the given ref on pull request events and passes the subscription token secret. It SHALL require a GitHub marketplace repository and a ref. Without the flag no workflow SHALL be written, and an existing file at that path SHALL never be overwritten. The report SHALL name the secret the project must hold.

#### Scenario: Workflow requested
- **WHEN** `sdlc init --ci-workflow --marketplace-repo <owner/repo> --ref <tag>` runs in a project with no such file
- **THEN** the file exists, calls `<owner/repo>/.github/workflows/packet.yml@<tag>`, and the report names `CLAUDE_CODE_OAUTH_TOKEN`

#### Scenario: File already present
- **WHEN** `.github/workflows/sdlc-packet.yml` already exists
- **THEN** it is left unchanged and the report says so

#### Scenario: No ref given
- **WHEN** `sdlc init --ci-workflow` runs with a directory marketplace source or without a ref
- **THEN** no workflow is written and the report says a repository and a ref are needed

#### Scenario: Flag absent
- **WHEN** `sdlc init` runs without `--ci-workflow`
- **THEN** no file is written under `.github/`
