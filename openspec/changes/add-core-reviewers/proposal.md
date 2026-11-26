# Proposal

## Why

The platform can now compute facts about a change, but nothing yet exercises judgment on it. Rollout step 3 of `docs/design.md` adds the four reviewers that run on every change, and the shared findings schema that the later verifier and synthesizer consume. The decision detector comes first because undeclared decisions are the design's primary escalation trigger.

## What Changes

- Add four reviewer agents to the `sdlc-review` plugin, built in this order: `decision-detector`, `conformance`, `correctness`, `security`.
- Add a shared findings document that every reviewer writes, and an `sdlc findings validate` command that checks each document's shape and verifies its evidence against the repository, so a finding that cites code or a spec that does not exist is rejected.
- Add an `sdlc review prepare` command that assembles a review bundle for the working tree: collector facts, the diff, the OpenSpec change's artifact paths, and the reference documents reviewers must read.
- Add a user-invoked `/sdlc-review:review` skill that prepares a bundle, runs the reviewers in fresh contexts, and validates what they wrote into the git-ignored `.review/` folder.
- Add three reference documents the reviewers read: the base review policy (severity definitions, the evidence rule, the nit cap), the findings format, and how to read OpenSpec artifacts.
- Add seeded eval cases under the plugin's `evals/` directory, run with `claude plugin eval`: small fixture repositories that each plant one known problem.

Not in this change: the verifier and synthesizer, the review packet itself, tier proposals, routed specialists, the fix loop and "done" rule (`/packet`, step 4), CI, and late-declared decision detection, which still waits on a recorded `tasks.md` approval event.

Departures from `docs/design.md`, found by checking current Claude Code docs, are listed in `design.md` under "Corrections to docs/design.md".

## Capabilities

### New Capabilities

- `review-findings`: The document every reviewer writes, and the validation that makes each finding trace to evidence.
- `review-runs`: How a review run is prepared, run and recorded: the bundle, the `.review/` layout, the runner, and the guarantee that reviewing does not change the project.
- `core-reviewers`: What each of the four always-on reviewers is responsible for, what it reads, and what it must and must not report.

### Modified Capabilities

None. The collectors, scaffolding and distribution requirements are unchanged; the new `review` skill is user-invoked, which the existing `plugin-distribution` rule for file-writing skills already requires.

## Impact

- **New code:** `plugins/sdlc-review/agents/` (four agents), `skills/review/`, `reference/` (three documents), `evals/` (seeded cases and fixtures), and new `findings` and `review` command groups in the Go tool.
- **Model usage:** every review run starts four model sessions on the owner's subscription, one of them on Opus. Running the eval suite starts more. Neither happens unless the owner invokes it.
- **Project footprint:** review runs write only under `.review/`, which `init-project` already ignores. No change to `.sdlc/config.json`.
- **Pilot:** nothing changes in cadastre until the owner runs `/sdlc-review:review` there.
