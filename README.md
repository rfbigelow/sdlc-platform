# sdlc-platform

A personal AI SDLC platform: a Claude Code marketplace whose plugins move human attention from reading diffs to approving decisions. The design is in [`docs/design.md`](docs/design.md), and the work is planned change by change under [`openspec/`](openspec/).

## Layout

```
.claude-plugin/marketplace.json   the marketplace "sdlc-platform"
plugins/sdlc-review/              the review plugin (see its README)
docs/design.md                    the system design
openspec/                         specs and changes
```

## Prerequisites

- [Claude Code](https://code.claude.com)
- Go 1.24 or later
- git
- The [OpenSpec](https://github.com/Fission-AI/OpenSpec) CLI

## Install into a project from a local checkout

Run these in the project that should get the plugin, replacing the path with this repository's location:

```sh
claude plugin marketplace add /path/to/sdlc-platform --scope local
claude plugin install sdlc-review@sdlc-platform --scope local
```

Then, in a Claude Code session in that project, run `/sdlc-review:init-project --marketplace-dir /path/to/sdlc-platform` to scaffold its footprint. A directory source is always written to the project's git-ignored local settings.

With a change in the working tree, `/sdlc-review:packet` produces its review packet, and `/sdlc-review:review` runs the reviewers alone. `init-project` also adds a section to the project's `CLAUDE.md` telling sessions to produce a packet before they report a change complete. See the [plugin README](plugins/sdlc-review/README.md#getting-a-packet).

## Validate and test

```sh
claude plugin validate --strict .
claude plugin validate --strict plugins/sdlc-review
(cd plugins/sdlc-review/tool && go vet ./... && go test ./...)
```

The reviewers' eval cases make model calls and are run on demand; see [`plugins/sdlc-review/docs/review-runs.md`](plugins/sdlc-review/docs/review-runs.md#evals).
