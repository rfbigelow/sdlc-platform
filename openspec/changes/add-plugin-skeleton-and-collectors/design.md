# Design

## Context

See `proposal.md` for motivation. The repository holds only `docs/design.md` and an empty OpenSpec root. Before this design was written, three things were checked:

- **Claude Code plugin and marketplace docs** (code.claude.com, read 2026-11-24) and the local CLI (2.1.331), including an installed marketplace that uses a relative plugin source.
- **OpenSpec CLI 2.1.1**, by running the commands the collectors will call against the pilot's existing change (`cadastre`, `first-reconciliation`).
- **The pilot project** (`~/repos/cadastre`): Go 1.27, `make build|test|lint`, an OpenSpec root, and an existing `.claude/settings.json` that defines hooks.

Constraints: solo developer, macOS arm64 locally, GitHub-hosted Linux runners later, and installed plugins are copied into a cache directory whose path changes with each version.

## Goals / Non-Goals

**Goals:**

- A marketplace and plugin that validate strictly and install into the pilot.
- Collectors whose contract is "a command that prints JSON", so the implementation language stays replaceable.
- Collector outputs stable enough for the step 3 reviewers and the step 5 synthesizer to consume without change.

**Non-Goals:**

- Anything an agent does: reviewers, `/packet`, the synthesizer.
- CI workflows, hooks, evals, and a published GitHub marketplace.
- Per-project version pinning across several projects (rollout step 9).
- Dependency parsing for ecosystems other than Go modules.

## Corrections to docs/design.md

`docs/design.md` is left as written. These are the places where it is wrong or outdated, and what this change does instead.

| # | docs/design.md says | Verified finding | This change |
|---|---|---|---|
| 1 | Plugin commands live in `commands/` and are typed `/packet`, `/init-project` | `commands/` is the older format; docs say to prefer `skills/<name>/SKILL.md`. Plugin skills are namespaced; a bare name works only if nothing else claims it | Skills only. The command is `/sdlc-review:init-project` |
| 2 | `plugin.json` and `marketplace.json` sit together at the repo root, so the repo root is the plugin | Valid (`"source": "./"` is supported), but then the whole repo is copied into every install, and a second plugin later means restructuring | Marketplace at the root, plugin in `plugins/sdlc-review/` |
| 3 | `templates/`, `scripts/` at the repo root | Installation copies only the plugin directory; paths that leave it are rejected | Both live inside the plugin directory |
| 4 | "`.claude/settings.json` enables the plugin" | Incomplete. It also needs `extraKnownMarketplaces`, workspace trust, and `claude plugin install <plugin>@<marketplace> --scope project` on each machine | `sdlc init` writes both settings keys and prints the install command |
| 5 | Each project "pins a platform version" | `ref` on a marketplace source does pin a tag or SHA. But a marketplace is registered once per user by name, so two projects pinning different refs will probably conflict. This is inferred from the docs, not stated or tested | Supported for one project via `--ref`. The multi-project case is an open question for step 9 |
| 6 | `evals/` holds test cases for the review system | `evals/` is the default directory for `claude plugin eval` and has a required format | Not created here. Step 8 must adopt that format or use another name |
| 7 | (implicit) version in both manifests | If both declare a version, validation warns and `plugin.json` wins. Users only receive updates when the version changes | Version only in `plugin.json` |
| 8 | Collectors are "scripts" a command can call | Plugin scripts are not on PATH, and `${CLAUDE_PLUGIN_ROOT}` is substituted in skill text but is not set in the Bash tool's environment | Skills spell out `${CLAUDE_PLUGIN_ROOT}/scripts/sdlc` in their body and `allowed-tools` |
| 9 | "Exact commands and flags to confirm against the installed version" (OpenSpec) | Confirmed for 2.1.1; see Decision 7 | Commands fixed as listed there |
| 10 | (not covered) what strict validation requires | Found in the task 1.2 spike: a marketplace manifest without a `description` fails `--strict`. Plugin validation also prints plugin-directory submission checks (licence, icon) that do not affect the result | Marketplace has a description. The owner chose MIT: a root `LICENSE` and `license` in `plugin.json`. No icon was added |

## Decisions

### 1. One marketplace, one plugin in a subdirectory

```
sdlc-platform/
├── .claude-plugin/marketplace.json     # name "sdlc-platform"; plugins[0].source "./plugins/sdlc-review"
├── plugins/sdlc-review/
│   ├── .claude-plugin/plugin.json      # name "sdlc-review", version
│   ├── skills/init-project/SKILL.md
│   ├── scripts/sdlc                    # launcher
│   ├── tool/                           # Go module
│   └── templates/
├── docs/
└── openspec/
```

The plugin is enabled as `sdlc-review@sdlc-platform`. The name `sdlc-review` avoids confusion with the built-in review commands that a bare `review` would invite.

*Alternative considered:* plugin at the repo root, as in `docs/design.md`. Rejected because it ships `docs/`, `openspec/` and later `.github/` to every install, and answers the "one plugin or several" open question by accident.

### 2. Collectors are one Go tool, standard library only, run with `go run`

All collectors and `init` are subcommands of one program at `tool/cmd/sdlc`. The module has no dependencies, so there is no `go.sum` and nothing to download. `go.mod` declares `go 1.24`, the first version that caches `go run` executables; newer toolchains are fetched automatically where `GOTOOLCHAIN=auto`.

*Alternatives considered:*

- **Node, zero dependencies.** No build step and native JSON, but no typed schemas, and a second runtime next to a Go pilot.
- **Bash + jq.** macOS ships bash 3.2, which lacks `**` globbing and associative arrays.
- **Zig.** Pre-1.0 API churn and verbose JSON handling for string-heavy glue code.
- **Prebuilt Go binaries.** Needs a release pipeline, a place to host binaries and a checksum check. Deferred until startup time or a missing toolchain is a real problem; it would need two targets today (`darwin/arm64`, `linux/amd64`).

### 3. A launcher script hides how the tool is run

`scripts/sdlc` is a POSIX shell script that finds its own directory, checks that `go` exists, compiles the tool into a per-user cache and executes it:

```
go -C "<plugin>/tool" build -o "<user cache>/sdlc-review/<key>/sdlc" ./cmd/sdlc
exec "<user cache>/sdlc-review/<key>/sdlc" --repo "$PWD" "$@"
```

`<key>` is a checksum of the plugin's path, so two installed versions never share a binary. If the cache cannot be written, the launcher falls back to `go -C "<plugin>/tool" run ./cmd/sdlc`.

*Changed during implementation.* The approved design ran the tool with `go run` directly. `go run` reports every non-zero exit of the program as exit 1 and prints `exit status N`, which would break the exit-code contract in the `fact-collectors` spec (2 for usage errors). Building and then executing keeps "compile from source with the local toolchain, no shipped binaries" and preserves exit codes. An up-to-date build takes about 0.1 s.

`go -C` is required because the build must run inside the tool's module, not the project's. The launcher passes the caller's directory as `--repo`; an explicit `--repo` later on the command line overrides it. It also exports `SDLC_PLUGIN_ROOT` (where the manifest and templates are) and `SDLC_CALLER_DIR` (to resolve relative path arguments). Switching to prebuilt binaries later changes only this script.

### 4. Output envelope

```json
{
  "collector": "diff",
  "schemaVersion": 1,
  "status": "ok",
  "reason": "",
  "range": { "base": "<sha>", "mergeBase": "<sha>", "head": "<sha or WORKTREE>" },
  "facts": {},
  "findings": []
}
```

- `facts` is collector-specific. `findings` uses a minimal shape (`level`, `path`, `message`, `source`) and is only populated by `openspec` in this change. The shared findings schema for reviewers is step 3's to define; this shape is a subset it can extend.
- Exit codes: 0 for `ok` and `skipped`, 1 for `error`, 2 for usage errors. A failing test run is a fact, not an error.
- `schemaVersion` is per collector and increments on any breaking change to `facts`.

### 5. Comparison range

`base` defaults to the remote default branch (`origin/HEAD`), then `origin/main` and `origin/master`, and only then local `main` or `master` (see Decision 11). `head` defaults to the working tree, so local runs see uncommitted work. The comparison is always against `git merge-base base head`, matching what a PR shows. File facts come from `git diff --name-status -z -M` and `--numstat -z`; `-z` keeps unusual file names intact. Untracked files are included for a working-tree head.

### 6. Per-project config is `.sdlc/config.json`

```json
{
  "schemaVersion": 1,
  "protectedPaths": [".sdlc/**", "REVIEW.md", ".github/workflows/**", "**/*.pem", "**/.env*"],
  "testPatterns": ["**/*_test.go"],
  "checks": {
    "build": "make build",
    "test": "make test",
    "lint": "make lint"
  },
  "checkTimeoutSeconds": 600
}
```

JSON because the Go standard library has no YAML parser and the tool takes no dependencies. One file serves as the "protected-paths list" from `docs/design.md` and as the source of check commands. Check commands run through `sh -c` in the project directory; they come from a file the project owner commits, which is the same trust level as its Makefile.

Glob matching is hand-written (the standard library's `path.Match` has no `**`) with the semantics fixed in the `fact-collectors` spec, and is covered by table tests.

*Alternative considered:* a `.gitignore`-style protected-paths file plus check commands in `CLAUDE.md`. Rejected: two files and prose parsing for something a script must read exactly.

### 7. OpenSpec through its CLI only

Commands and the fields read from each, checked against 2.1.1:

| Purpose | Command | Fields used |
|---|---|---|
| Version | `openspec --version` | whole output |
| Find root, list changes | `openspec list --json` | `root`, `changes[].name`, `completedTasks`, `totalTasks`; `status[].code == "no_openspec_root"` with exit 1 when there is no root |
| Deltas | `openspec show <id> --json --type change --no-interactive` | `deltas[].spec`, `deltas[].operation`, `deltaCount` |
| Validation | `openspec validate <id> --strict --json --type change --no-interactive` | `items[].valid`, `items[].issues[].level`, `.path`, `.message` |
| Artifacts | `openspec status --change <id> --json` | `schemaName`, `artifacts[].id`, `artifacts[].status` |

Two behaviours matter. `validate` exits 1 when the change is invalid, and strict mode treats warnings as invalid, so a non-zero exit with parseable JSON is a normal result; only unparseable output is a collector error. `--type change` and `--no-interactive` are always passed so a name clash or a prompt cannot hang the collector.

The collector never reads OpenSpec's files to learn structure. It decodes only the fields above and ignores unknown ones, so additive CLI changes do not break it. The CLI version is recorded in the facts so a later shape change can be diagnosed.

### 8. Change ID resolution

`--change` wins. Otherwise the current branch name is compared with active change IDs and matches when it equals an ID or ends with `/<id>`. No match gives `change: null`, which is the "PR without a change" case from `docs/design.md`. A PR trailer convention is left to step 5, where PRs exist.

### 9. Scaffolding is done by the tool, not by the model

The `init-project` skill is a thin wrapper: it runs `sdlc init --dry-run`, shows the report, and runs `sdlc init` when the user confirms. All file writing is deterministic Go code, in line with design principle 4. Settings are merged by decoding to a generic map, setting two keys, and re-encoding with stable two-space indentation; files that fail to parse are left alone. Templates are read at run time from the plugin's `templates/` directory.

*Changed during implementation.* The approved design embedded the templates with `go:embed`. Embedding cannot reach outside the Go module, and the module lives in `tool/` while `templates/` sits beside it at the plugin root, where the design placed it. Reading them through `SDLC_PLUGIN_ROOT` keeps that layout; the plugin version is read from the manifest the same way.

### 10. Pilot install uses a local-path marketplace at local scope

The repository has no GitHub remote yet. For this change the pilot is wired with `sdlc init --marketplace-dir ~/repos/sdlc-platform --scope local`, which writes to cadastre's git-ignored `.claude/settings.local.json`. No machine-specific path is committed to cadastre. Committed, GitHub-sourced settings follow once the platform repo is published.

### 11. Fixes from the first code review

A fresh-context review of the implementation (`/code-review` at high effort over `main...HEAD`) reported ten findings. Nine were fixed, each with a regression test; the tenth was checked and needed no change. The ones that changed specified behaviour:

- **A change cannot hide from `protected-paths`.** Config is the thing being protected, so trusting only the branch's copy let a branch delete a pattern, or the whole file, and report nothing. Patterns from the merge-base config are applied as well, and `.sdlc/**` and `REVIEW.md` are built-in patterns. This is the collector-level counterpart of the "decision laundering" rule in `docs/design.md`. *Alternative considered:* read config only from the merge base. Rejected because a branch that legitimately adds a protected path would not be held to it.
- **`checks` is covered indirectly.** Its commands still come from the working tree, since a branch must be able to change how it is built. An edit that weakens them now shows up as a protected-path hit on `.sdlc/config.json`.
- **`deps` reports `replace`, `exclude` and `tool`.** A `replace` swaps the code a module path resolves to without moving any required version, which is exactly what a dependency report must not miss. `go.work` and `vendor/modules.txt` are listed as unparsed.
- **`--base` and `--head` are rejected by `checks` and `openspec`,** which can only inspect the working tree and checked-out branch. `collect all --head` records that in a note and in each envelope's `inspected` field. `diff` and `protected-paths` read config from the inspected revision.
- **Default base prefers the remote.** The order is `origin/HEAD`, `origin/main`, `origin/master`, then local `main`, `master`. This changes Decision 5.
- **`sdlc init --marketplace-dir` defaults to local scope and refuses project scope,** and adds `.claude/settings.local.json` to `.gitignore` when git does not already ignore it. This enforces Decision 10 in the tool instead of relying on the caller.
- **Glob patterns treat `[`, `]` and `\` literally.** They were passed to the standard library's matcher, where an unbalanced bracket made a pattern silently match nothing.

Also fixed: a passing check reported as failed when it left a background process running; a file removed from the index but kept on disk listed twice; every git failure reported as "not inside a git repository".

Not changed: the review questioned the `owner/repo#ref` form in the printed `claude plugin marketplace add` command. The marketplace reference documents both `owner/repo#ref` and `owner/repo@ref`.

### 12. Install guidance depends on scope

The owner ran `/sdlc-review:init-project` at local scope and was told to install the plugin "on each machine", which made no sense: the plugin was installed and running, and local settings are not shared with any other machine. The report now carries an `installNote` that says where installation is still needed. At local scope that is nowhere, unless the tool was run directly before installing. At project scope it is every other machine or clone. The skill never asks the user to install on the machine it is running on.

## Risks / Trade-offs

- **Sandboxed compilation may be blocked.** Compiling writes to the Go build cache and the launcher's binary cache, both outside the project, and a Bash sandbox may deny that. → Spike result (task 1.1): compiling and running worked from Claude Code's Bash tool in this session, including the pilot run. That session was not known to have sandboxing enforced, so a sandboxed session remains untested. If it fails there, point `GOCACHE` and the launcher's cache at a writable directory.
- **Go toolchain becomes a prerequisite for every project**, including non-Go ones. → The launcher fails with a clear message. Prebuilt binaries are the planned exit and are isolated behind the launcher.
- **First run after each plugin update compiles for a few seconds.** → Accepted for now.
- **OpenSpec JSON shapes could change in a later release.** → Fields used are listed in Decision 7, the CLI version is recorded, and collector tests run against recorded 2.1.1 output so a shape change shows up as a test diff.
- **Check commands can be slow or hang.** → Per-command timeout from config, and `collect all --skip checks` for quick runs.
- **Working-tree head includes unrelated uncommitted files.** → The range is recorded in every envelope, and `--head HEAD` restricts to committed work.
- **Settings re-encoding may reorder keys in an existing settings file.** → Key order is preserved where the encoder allows; otherwise the diff is cosmetic, and `--dry-run` shows it first.

## Migration Plan

Nothing exists to migrate. Rollback for the pilot is: delete `.sdlc/`, `REVIEW.md` and the `.gitignore` line, and remove the two keys from `.claude/settings.local.json`.

## Open Questions

- **Multi-project version pinning** (correction 5): whether two projects can pin different refs of one marketplace name. Needs an experiment before step 9; does not affect this change.
- **PR trailer for the change ID**: branch naming is enough locally; revisit in step 5.
- **Where review-system evals live** (correction 6): decide in step 8.
