# Spec Delta

## ADDED Requirements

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
