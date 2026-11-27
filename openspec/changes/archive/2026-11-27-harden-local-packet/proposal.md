# Proposal

## Why

The self-review of `add-local-packet` found seven decisions that the code makes and no artifact states, and five scenarios with no repeatable check. The owner ruled on all seven on 2026-11-27. This change writes those rulings into the specs, changes the code where a ruling differs from what was built, and closes the test gaps that can be closed, before CI (rollout step 5) starts to depend on the same code.

## What Changes

The seven rulings:

- **Tree changed during review.** The packet skill restarts a round once when `packet render` refuses because the working tree changed. On a second refusal in the same round it stops and reports, with no packet. Today it restarts without limit.
- **Disagreement with every finding.** The skill stops without another round when the session disagrees with every important finding. This is what the skill does today; it becomes a stated requirement.
- **Unreadable packets.** `sdlc packet check` and the pre-push hook print a warning for each `packet.json` they cannot read and go on to the others. Today both skip it silently.
- **Hook failure policy.** The pre-push hook refuses the push when it cannot find the repository's top level, as it already does when it cannot read a pushed commit. Today it allows the push in the first case.
- **Runs from 0.2.0.** `sdlc review prepare --after` refuses a run that records no round. Today it treats such a run as round 1, although `packet render` refuses the same run.
- **Config errors.** When `.sdlc/config.json` exists and cannot be loaded, the note on test edits says so and gives the error. Today it says the project configures no test patterns.
- **`packet.json` layout.** The line `"reviewedTree": "<tree>"` in `packet.json` becomes a stated format that installed hooks rely on, with a test that fails if it changes.

Test gaps:

- New eval cases for "Undeclared decision found" and "Nothing to review".
- A test that the `init-project` skill is one a user can invoke.

Release: plugin version `0.3.1`, updated `docs/packet.md`, and the new hook installed in the pilot (cadastre) on the owner's confirmation.

Not in this change:

- **The round-cap scenario** ("Findings remain after two fix rounds") stays a recorded gap, as the owner accepted on 2026-11-26.
- **"Finding judged wrong" gets no eval case.** An eval runs the real reviewers, and a finding a session will reliably judge wrong cannot be planted through them. It stays covered by the three recorded runs of task 5.4.
- The packet's length on large changes and the reading guide's ordering.
- Whether `init` writes the `Skill(sdlc-review:packet)` permission rule.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `review-packet`: the skill's retry limit when the tree changes; stopping on disagreement with every finding; the warning for unreadable packets in `packet check`; the fixed form of the reviewed-tree line in `packet.json`; two more eval cases.
- `review-runs`: `--after` refuses a run with no recorded round; a config that cannot be loaded is reported as such in the test-edits note.
- `project-scaffolding`: the pre-push hook refuses when it cannot find the repository, and warns about packets it cannot read.

## Impact

- Code: `tool/internal/packet` (`ForCommit`), `tool/internal/review` (`previous`, `testsEdited`), `tool/internal/cli` (warnings on stderr), `templates/pre-push`, `skills/packet/SKILL.md`.
- Tests: Go tests for each ruling that the tool or hook enforces; two eval cases (about $1 per full run of both).
- Installed hooks: a hook installed by `0.3.0` keeps its old behaviour until `sdlc init --pre-push-hook` is run again, which replaces it. Cadastre has one.
- Behaviour that gets stricter: a push from a place where the hook cannot find the repository is now refused; `--after` on a `0.2.0` run is now refused. Both name the way out in their message.
- No new dependencies. No change to `docs/design.md`.
