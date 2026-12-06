# Spec Delta

## ADDED Requirements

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
