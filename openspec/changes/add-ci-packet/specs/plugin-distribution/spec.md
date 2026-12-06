# Spec Delta

## ADDED Requirements

### Requirement: A release is a tag that matches the plugin version
A release of this platform SHALL be a git tag named `v` followed by the version in `plugin.json` at the tagged commit. The repository SHALL provide a check that fails when a `v` tag and the plugin version at that commit differ. Release tags SHALL not be moved.

#### Scenario: Tag matches
- **WHEN** the check is run for tag `v0.4.0` on a commit whose `plugin.json` version is `0.4.0`
- **THEN** it passes

#### Scenario: Tag does not match
- **WHEN** the check is run for tag `v0.4.0` on a commit whose `plugin.json` version is `0.3.1`
- **THEN** it fails and names both versions
