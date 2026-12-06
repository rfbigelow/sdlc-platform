# sdlc-review

A Claude Code plugin for agent-driven code review. Agents review each change and produce a one-screen review packet; the owner approves decisions and blast radius instead of reading diffs. The design is in [`docs/design.md`](../../docs/design.md).

This version provides project scaffolding, the scripted fact collectors, the four core reviewers with their validated findings, the local review packet with its bounded fix loop, and the full packet: verified findings and a proposed tier, posted on every pull request by a workflow a project calls. Verdict commands and the merge gate come in later versions.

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
| `/sdlc-review:init-project` | Scaffolds a project: plugin settings, `.sdlc/config.json`, `REVIEW.md`, a `.review/` gitignore entry, the "done" section of `CLAUDE.md`, and with `--pre-push-hook` a git hook |
| `/sdlc-review:packet` | Produces the local review packet for the current change, fixing important findings for at most two rounds. A session may run it on its own |
| `/sdlc-review:review` | Runs the reviewers on the current change and reports their validated findings |
| `agents/` | The four reviewers: `decision-detector`, `conformance`, `correctness`, `security` |
| `reference/` | What every reviewer reads: the review policy, the findings format, and how to read OpenSpec |
| `scripts/sdlc` | Launcher for the `sdlc` tool that skills call |
| `sdlc collect <name>` | Prints one collector's facts as JSON: `diff`, `protected-paths`, `deps`, `checks`, `openspec`, or `all` |
| `sdlc review prepare` | Writes the bundle for a review run under `.review/runs/<id>/` |
| `sdlc findings validate` | Checks a run's findings documents against the repository |
| `sdlc packet render` | Writes the packet of a validated run to `.review/packet.md` and prints it |
| `sdlc packet check` | Exits 0 when a commit has a packet |
| `sdlc verify prepare`, `sdlc verify validate` | Write the verifier's input for a full run, and check its verdicts |
| `sdlc packet comment` | Prints the pull request comment for a run's packet |
| `agents/verifier.md` | Tries to refute each important finding of a full run |
| `.github/workflows/packet.yml` (at the top of the platform repository) | The workflow a project calls to get a packet on every pull request push |
| `evals/` | Seeded cases for `claude plugin eval` |

Collector output is documented in [`docs/collectors.md`](docs/collectors.md), review runs in [`docs/review-runs.md`](docs/review-runs.md), the packet in [`docs/packet.md`](docs/packet.md), and the CI workflow in [`docs/ci.md`](docs/ci.md).

## Getting a packet

With your change in the working tree:

```
/sdlc-review:packet
```

The decision detector and the conformance reviewer run (all four with `--full`), the tool validates what they wrote and renders `.review/packet.md`, and the session fixes important findings and reviews again, for at most two fix rounds. The packet is local and advisory: it tells you where to look and approves nothing.

After `init-project`, the project's `CLAUDE.md` tells a session to do this before it reports a change complete, so a finished change arrives with a packet. Each round costs two model sessions, one on Opus, whether or not you typed anything. Delete the marked section of `CLAUDE.md` to turn that off.

A session asks before running the skill the first time; allow `Skill(sdlc-review:packet)` in your settings to skip the question. `init-project --pre-push-hook` adds a git hook that refuses a push whose branch tip has no packet. See [`docs/packet.md`](docs/packet.md) for what a packet contains, how a commit is matched to one, and the limits of all this.

## Reviewing a change

In a Claude Code session in the project, with your change in the working tree:

```
/sdlc-review:review
```

Name reviewers to run a subset, for example `/sdlc-review:review decision-detector conformance`. `--base <ref>` changes what the change is compared against, and `--skip-checks` leaves out the project's build, test and lint commands.

What happens:

1. The tool writes a bundle under `.review/runs/<id>/`: collector facts, the diff, and a manifest naming the change's OpenSpec artifacts.
2. Each reviewer starts in a fresh context, told only the manifest's path. It does not see the session's conversation or the project's `CLAUDE.md`, and has no tool to run commands or start agents.
3. Each reviewer writes one JSON findings document.
4. The tool checks every document. Each finding must quote the code or spec it cites, and the quote must really be at that location. A reviewer whose document fails is retried once, then reported as failed.
5. You get a short report: counts per reviewer, every undeclared decision, and each important finding. `.review/latest.json` holds the same report.

Every run starts one model session per reviewer on your subscription: Opus for the decision detector, Sonnet for the other three. This skill runs only when you invoke it.

A reviewer could still write outside `.review/`, since Claude Code cannot limit a subagent's writes to one directory. The tool therefore fingerprints the working tree before the reviewers start and fails the run, naming the files, if a tracked or untracked file outside `.review/` changed, or if the facts, diff or reference documents inside the bundle did. That also means editing the project while a review is running invalidates the run. The check has limits: it does not cover files git ignores or anything outside the repository, and it cannot tell whether one reviewer altered another's findings document.

## Running the tool directly

```sh
plugins/sdlc-review/scripts/sdlc --help
plugins/sdlc-review/scripts/sdlc collect all --repo /path/to/project
plugins/sdlc-review/scripts/sdlc review prepare --repo /path/to/project --skip-checks
plugins/sdlc-review/scripts/sdlc findings validate --run /path/to/project/.review/runs/<id>
plugins/sdlc-review/scripts/sdlc packet render --run /path/to/project/.review/runs/<id>
plugins/sdlc-review/scripts/sdlc packet check --repo /path/to/project
```

Exit codes: 0 success (including skipped collectors), 1 error (including nothing to review, a run that is not valid, a refused round, and a commit with no packet), 2 usage error. A failing test run is a fact in the output, not an error.

## Development

```sh
cd plugins/sdlc-review/tool
go vet ./... && go test ./...
```

The Go tests cover the tool. The reviewers' prompts are covered by the eval cases, which make model calls and are run on demand; see [`docs/review-runs.md`](docs/review-runs.md#evals).
