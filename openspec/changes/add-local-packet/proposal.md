# Proposal

## Why

The reviewers work, but their output is four JSON documents and a chat summary, and nothing makes a build session run them. Rollout step 4 of `docs/design.md` turns a review run into the one-screen packet the owner reads, and makes producing it part of what "done" means for the agent that wrote the change, with a bounded loop for fixing what the reviewers find.

## What Changes

- Add an `sdlc packet render` command that builds a review packet from a validated run: `packet.md` for reading and `packet.json` for tools. It is rendered by the tool from collector facts and validated findings, with no model call.
- Add a `/sdlc-review:packet` skill that the build session runs itself: prepare, run the decision detector and conformance reviewer in fresh contexts, validate, render, then fix important findings and re-review, for at most two fix rounds before handing over to the owner.
- Record review rounds in the tool: `sdlc review prepare --after <run>` links a re-review to the run before it, refuses to start a round past the cap, and reports which test files were edited between rounds.
- Record what was reviewed as a git tree, and add `sdlc packet check`, which says whether a commit has a packet.
- Have `init-project` add a "done" rule to the project's `CLAUDE.md` and, when asked, install a git pre-push hook that blocks a push whose commit has no packet.
- **BREAKING (spec rule):** relax the rule that every file-writing skill is user-invoked only. A skill that writes only under `.review/` may be invoked by the model; `init-project` and `review` stay user-invoked.
- Add two eval cases for the packet skill: a clean change, and a change with a fixable finding.

Not in this change: the verifier and synthesizer, a proposed tier, the CI workflow, verdict commands, the hidden-JSON PR comment, public-API and schema collectors, a hook that blocks test edits during fixes, and late-declared detection. The packet names each of these as absent where it would have appeared.

Decided with the owner before writing: the agent runs the packet itself; the tool renders the packet; the pre-push check is a git hook.

## Capabilities

### New Capabilities

- `review-packet`: The local review packet: what it contains, how it is rendered, the fix loop that produces it, and the check that a commit has one.

### Modified Capabilities

- `review-runs`: Runs gain rounds (a re-review linked to the run before it, with a cap) and a record of the git tree that was reviewed.
- `plugin-distribution`: The rule on which skills the model may invoke changes from "none that write files" to "none that write outside `.review/`".
- `project-scaffolding`: `init-project` adds the "done" rule to `CLAUDE.md` and can install the pre-push hook.

## Impact

- **New code:** `skills/packet/`, `packet render` and `packet check` commands and a `packet` package in the Go tool, a `--after` option on `review prepare`, `templates/done-rule.md` and `templates/pre-push`, two eval cases, and `docs/packet.md`.
- **Model usage:** a build session that follows the "done" rule starts two reviewer sessions (one on Opus) per round, and up to three rounds. On the fixtures a two-reviewer round cost about $0.50. This now happens without the owner typing a command.
- **Project footprint:** a marked section in `CLAUDE.md`, and optionally `.git/hooks/pre-push`. Both are written by `init-project` after its dry run and confirmation.
- **Pilot:** cadastre gets the "done" rule and the hook when the owner re-runs `init-project` there. Its own test-lock hook is untouched.
- **Plugin version:** `0.3.0`.
