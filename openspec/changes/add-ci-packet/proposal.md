# Proposal

## Why

The local packet is advisory: it runs two reviewers, verifies nothing and proposes no tier. Rollout step 5 of `docs/design.md` adds the packet the owner's verdict attaches to: produced in CI on every pull request push, with all four reviewers, a verifier that tries to refute each important finding, and a proposed risk tier. Tier predictions cannot be compared with verdicts (step 7) until every pull request carries one.

## What Changes

- **Full runs.** `sdlc review prepare --full` selects all four reviewers and records the run as full. A full run's packet verifies its important findings and proposes a tier; a run that is not full renders the same local packet as today.
- **Verifier.** A new `verifier` agent (Opus, read-only apart from its own document) tries to refute each important finding. `sdlc verify prepare` writes its input from the valid findings documents, and `sdlc verify validate` checks its verdicts: a refutation must cite evidence that passes the same checks as a reviewer's. A finding is marked `confirmed`, `refuted` or `unverified`. Refuted findings stay visible in the packet and do not count toward the outcome, the tier or the reading guide.
- **Tier by rule.** The tool computes `high`, `medium` or `low` from the packet's own data by a fixed list of conditions, and records every condition that matched. There is no synthesizer agent. This departs from `docs/design.md`; deduplication across reviewers and a one-sentence summary are not built.
- **Packet skill.** `/sdlc-review:packet` gains `--no-fix` (render one packet and report, no fix loop) and `--run <dir>` (use a bundle that is already prepared). `--full` now also runs the verifier.
- **PR comment.** `sdlc packet comment --run <dir>` prints the comment body: a marker, the packet, and a hidden JSON block with the tier, the matched conditions, decisions and findings.
- **Reusable workflow.** `.github/workflows/packet.yml` in this repository, called from a project's own workflow on pull request events. It prepares the bundle in a step that holds no secret, runs the packet skill headless under a Claude subscription token, and posts or updates one comment per pull request. If no packet can be produced it posts a comment saying why and fails.
- **Scaffolding.** `sdlc init --ci-workflow` writes the caller workflow into a project, only on request and never over an existing file.
- **Releases.** A release is a git tag `v<version>` that matches `plugin.json`; projects call the workflow at a tag. This change releases `0.4.0`.
- **Eval cases** for a full packet with a confirmed finding, a full packet with a low tier, and the verifier refuting a seeded false finding.
- **Pilot.** A pull request in cadastre receives a CI packet.

Out of scope:

- Late-declared decision detection. It needs the tasks.md approval event, which does not exist yet. Until it does, a decision written into `design.md` on the branch is reported as declared, and a full packet says so under Couldn't verify.
- A fix loop in CI. The CI session cannot edit project files.
- Verdict commands and a gate (step 6). The workflow's job does not fail because of a tier or an outcome.
- Recording local and CI discrepancies, routed specialists, and toolchains other than Go in the workflow.
- Pull requests from forks.

## Capabilities

### New Capabilities
- `finding-verification`: the verifier agent, the document it writes, how its verdicts are validated, and what happens when it fails.
- `ci-packet`: the reusable workflow, its authentication, the pull request comment and its hidden data, and how failure is reported.

### Modified Capabilities
- `review-packet`: full packets carry verification marks and a proposed tier; the header, findings, reading guide and Couldn't verify requirements change for full runs; the skill gains `--no-fix` and `--run`; new eval cases.
- `review-runs`: a run can be prepared as full, and the manifest records it.
- `project-scaffolding`: the caller workflow is written on request.
- `plugin-distribution`: a release is a tag that matches the plugin version.

## Impact

- **Tool** (`plugins/sdlc-review/tool`): new `verify` package and commands; `packet` gains tier computation, verification marks, the comment body and schema version 2; `review prepare` gains `--full`; `scaffold` gains the caller workflow.
- **Plugin**: new `agents/verifier.md`; `skills/packet/SKILL.md`; new `templates/sdlc-packet.yml`; three eval cases; docs; version `0.4.0`.
- **Repository**: first files under `.github/workflows/`; first release tag.
- **Outside this repository**: the owner creates a subscription token with `claude setup-token` and stores it as the Actions secret `CLAUDE_CODE_OAUTH_TOKEN` on this repository and on cadastre. Applying this change pushes branches to the public repositories, runs GitHub Actions on them, and opens a pull request in cadastre.
- **Cost**: every pull request push runs four reviewers and, when there are important findings, an Opus verifier, against the owner's subscription.
- **Dependencies**: none added to the Go tool. The workflow installs Claude Code and the OpenSpec CLI at pinned versions on the runner.
