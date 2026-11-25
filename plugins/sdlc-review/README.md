# sdlc-review

A Claude Code plugin for agent-driven code review. Agents review each change and produce a one-screen review packet; the owner approves decisions and blast radius instead of reading diffs. The design is in [`docs/design.md`](../../docs/design.md).

This version provides the foundation: project scaffolding and the scripted fact collectors that later feed the packet. Reviewers and the packet itself come in later versions.

## Requirements

- Go 1.24 or later. The tool is compiled from source on first use and uses only the standard library.
- git
- The [OpenSpec](https://github.com/Fission-AI/OpenSpec) CLI, for the `openspec` collector (checked against 2.1.1)

## Install

From a local checkout of the marketplace repository:

```sh
claude plugin marketplace add /path/to/sdlc-platform --scope local
claude plugin install sdlc-review@sdlc-platform --scope local
```

## What it adds

| Component | Use |
|---|---|
| `/sdlc-review:init-project` | Scaffolds a project: plugin settings, `.sdlc/config.json`, `REVIEW.md`, a `.review/` gitignore entry |
| `scripts/sdlc` | Launcher for the `sdlc` tool that skills call |
| `sdlc collect <name>` | Prints one collector's facts as JSON: `diff`, `protected-paths`, `deps`, `checks`, `openspec`, or `all` |

Collector output is documented in [`docs/collectors.md`](docs/collectors.md).

## Running the tool directly

```sh
plugins/sdlc-review/scripts/sdlc --help
plugins/sdlc-review/scripts/sdlc collect all --repo /path/to/project
```

Exit codes: 0 success (including skipped collectors), 1 error, 2 usage error. A failing test run is a fact in the output, not an error.

## Development

```sh
cd plugins/sdlc-review/tool
go vet ./... && go test ./...
```
