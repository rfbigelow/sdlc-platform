# Proposal

## Why

`docs/design.md` describes a review system in which agents produce a one-screen review packet, but nothing of it exists yet. Rollout steps 1 and 2 are the foundation every later step stands on: a plugin that can be installed into a project, and the scripted fact collectors that feed the packet's Blast radius and Evidence sections (design principle 4: facts from scripts, judgment from agents).

## What Changes

- Add a Claude Code marketplace (`sdlc-platform`) at the repo root that lists one plugin (`sdlc-review`) kept in `plugins/sdlc-review/`.
- Add an `sdlc` command-line tool inside the plugin, run through a launcher script, with two command groups: `sdlc init` and `sdlc collect`.
- Add a user-invoked `init-project` skill that scaffolds a project's footprint by calling `sdlc init`: plugin enablement in `.claude/settings.json`, a `.sdlc/config.json` holding protected paths and check commands, a `REVIEW.md` stub, and a `.review/` gitignore entry.
- Add five collectors that each print a JSON fact document: `diff`, `protected-paths`, `deps`, `checks` and `openspec`, plus `collect all`.
- Install the plugin in the pilot project (`cadastre`) from a local-path marketplace and run the collectors against it.

Not in this change: reviewers, `/packet`, CI workflows, hooks, evals, public-API and schema/config change detection, test-count deltas, and late-declared decision detection.

This change departs from `docs/design.md` in several places where the design was checked against current Claude Code docs and found wrong or outdated. They are listed in `design.md` under "Corrections to docs/design.md".

## Capabilities

### New Capabilities

- `plugin-distribution`: How the platform is packaged as a marketplace and plugin, how it is versioned, and how a project gets it installed.
- `project-scaffolding`: What `init-project` writes into a project, and how it behaves on a project that already has some of those files.
- `fact-collectors`: The collector command contract and the facts each collector reports about a change.

### Modified Capabilities

None. There are no existing specs.

## Impact

- **New code:** `.claude-plugin/marketplace.json`, everything under `plugins/sdlc-review/` (manifest, skill, launcher, Go tool, templates).
- **New prerequisite:** a Go toolchain (1.24 or later) on any machine that runs the plugin. The tool uses only the Go standard library, so there are no module downloads.
- **External tools called:** `git`, `go` (for `go mod edit`), the OpenSpec CLI (verified against 2.1.1), and whatever build/test/lint commands the project configures.
- **Pilot project (`cadastre`):** gains `.sdlc/config.json`, `REVIEW.md`, a `.gitignore` entry, and local-scope plugin settings. Its existing `.claude/settings.json` hooks are preserved.
