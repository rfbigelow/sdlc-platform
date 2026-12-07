# plugin-distribution Specification

## Purpose

Defines how the review platform is packaged as a Claude Code marketplace and plugin, how it is versioned, and how a project gets it installed.

## Requirements

### Requirement: Repository is a valid marketplace
The repository SHALL contain a marketplace manifest named `sdlc-platform` that lists the `sdlc-review` plugin by a relative path inside the repository, and that manifest SHALL pass Claude Code's strict plugin validation.

#### Scenario: Marketplace validates
- **WHEN** `claude plugin validate --strict` is run on the repository root
- **THEN** it reports that validation passed and exits 0

#### Scenario: Marketplace added from a local path
- **WHEN** a user adds the repository directory as a marketplace
- **THEN** the `sdlc-review` plugin is offered for installation from it

### Requirement: Plugin is self-contained
The `sdlc-review` plugin SHALL be a single directory that passes strict validation and holds everything it needs at runtime, because installation copies only that directory.

#### Scenario: Plugin validates
- **WHEN** `claude plugin validate --strict` is run on the plugin directory
- **THEN** it reports that validation passed and exits 0

#### Scenario: Installed copy works without the repository
- **WHEN** the plugin directory is copied to another location and `scripts/sdlc --help` is run from the copy
- **THEN** the command prints its usage and exits 0

### Requirement: Version has one source
The plugin version SHALL be declared only in the plugin manifest, and the marketplace entry SHALL NOT declare a version.

#### Scenario: Version reported by the tool
- **WHEN** `sdlc version` is run
- **THEN** it prints the version from the plugin manifest

#### Scenario: Marketplace entry has no version
- **WHEN** the marketplace manifest is read
- **THEN** the `sdlc-review` entry has no `version` field

### Requirement: Tool is invoked through one launcher
The plugin SHALL expose its command-line tool through a single launcher script, and every skill SHALL call the tool through that launcher using the plugin root path.

#### Scenario: Launcher run from a project directory
- **WHEN** the launcher is run with the working directory set to a project that has its own Go module
- **THEN** the tool runs and treats that working directory as the project unless `--repo` says otherwise

#### Scenario: Go toolchain missing
- **WHEN** the launcher is run on a machine with no `go` command on PATH
- **THEN** it exits non-zero with a message naming the missing prerequisite and the minimum Go version

### Requirement: Skills are user-invocable under the plugin namespace
Each skill the plugin ships SHALL be invocable as `/sdlc-review:<skill-name>`. A skill that writes files outside the project's `.review/` directory SHALL be invocable only by the user, not by the model on its own initiative. A skill that writes only under `.review/` MAY be invoked by the model.

#### Scenario: init-project is listed
- **WHEN** the plugin is enabled in a session
- **THEN** `/sdlc-review:init-project` is available as a command

#### Scenario: init-project is not model-invoked
- **WHEN** the `init-project` skill definition is read
- **THEN** it disables model invocation

#### Scenario: packet is model-invocable
- **WHEN** the `packet` skill definition is read
- **THEN** it does not disable model invocation, and the only file writes it is granted are under `.review/`

### Requirement: A release is a tag that matches the plugin version
A release of this platform SHALL be a git tag named `v` followed by the version in `plugin.json` at the tagged commit. The repository SHALL provide a check that fails when a `v` tag and the plugin version at that commit differ. Release tags SHALL not be moved.

#### Scenario: Tag matches
- **WHEN** the check is run for tag `v0.4.0` on a commit whose `plugin.json` version is `0.4.0`
- **THEN** it passes

#### Scenario: Tag does not match
- **WHEN** the check is run for tag `v0.4.0` on a commit whose `plugin.json` version is `0.3.1`
- **THEN** it fails and names both versions
