# Collectors

Collectors compute facts about a change. Review packets report these facts from tool output; agents never generate them.

```sh
scripts/sdlc collect <name> [--repo <dir>] [--base <ref>] [--head <ref>] [--change <id>]
scripts/sdlc collect all [--skip <name>,<name>]
```

## The envelope

Every collector prints exactly one JSON document:

| Field | Meaning |
|---|---|
| `collector` | The collector's name |
| `schemaVersion` | Version of this collector's `facts`; increments on a breaking change |
| `status` | `ok`, `skipped` or `error` |
| `reason` | Why, when the status is `skipped` or `error` |
| `range` | The commits compared (`diff`, `protected-paths` and `deps` only) |
| `inspected` | `worktree` on `checks` and `openspec`, which always look at the working tree and checked-out branch |
| `facts` | Collector-specific facts; `null` unless the status is `ok` |
| `findings` | Issues a tool reported, each with `level`, `path`, `message` and `source` |

`status` describes the collector, not the change. A failing test run or an invalid OpenSpec change is recorded in `facts` with status `ok`. `skipped` means an input is absent (no config, no OpenSpec root). `error` means a tool could not be run or its output could not be read.

Exit codes: 0 for `ok` and `skipped`, 1 for `error`, 2 for a usage error.

## The comparison range

`--base` defaults to the remote's default branch (`origin/HEAD`), then `origin/main`, `origin/master`, and only then local `main` or `master`, because a local default branch is often behind. `--head` defaults to the working tree, including uncommitted and untracked files; pass `--head HEAD` to look at committed work only. The comparison is always between the head and its merge base with the base, which is what a pull request shows. `range.head` is `WORKTREE` for a working-tree head.

The range applies to `diff`, `protected-paths` and `deps`. Those collectors read `.sdlc/config.json` from the revision being inspected. `checks` and `openspec` can only inspect the working tree and the checked-out branch: they reject `--base` and `--head`, and `collect all --head <ref>` adds a note saying they did not use it.

## Project config

Collectors read `.sdlc/config.json`, which `/sdlc-review:init-project` creates:

| Field | Used by | Meaning |
|---|---|---|
| `protectedPaths` | `protected-paths` | Patterns for the project's never-graduate surfaces |
| `testPatterns` | `diff` | Patterns that identify test files |
| `checks.build`, `checks.test`, `checks.lint` | `checks` | Shell commands; an empty string means not configured |
| `checkTimeoutSeconds` | `checks` | Per-command timeout (default 600) |

Patterns match repository-relative paths. `*` matches within one path segment, `?` matches one character, and a `**` segment matches any number of segments, including none. A pattern ending in `/` matches everything beneath it. A pattern with no `/` matches only at the repository root, so write `**/*.pem`, not `*.pem`, to match at any depth. Every other character matches itself, including `[`, `]` and `\`, so `app/[id]/**` matches the directory literally named `[id]`. An empty pattern is a config error.

The examples below are real output from a small demo repository, except the `openspec` example, which is from the pilot project with its delta list shortened.

## diff

Every changed file in the range.

| Fact | Meaning |
|---|---|
| `files[].path` | Repository-relative path |
| `files[].change` | `added`, `modified`, `deleted`, `renamed`, `copied` or `typeChanged` |
| `files[].previousPath` | The old path, for renames and copies |
| `files[].added`, `files[].deleted` | Line counts; 0 for binary files |
| `files[].binary` | Whether git treats the file as binary |
| `files[].test` | Whether the path matches a `testPatterns` entry |
| `files[].untracked` | Present and true for files not in git's index. With `change: "deleted"` it means the file was removed from the index but is still on disk |
| `testPatternsConfigured` | False when no test patterns exist, in which case no file is marked as a test |
| `totals` | `files`, `added`, `deleted`, `binary`, `testFiles` |

```json
{
  "collector": "diff",
  "schemaVersion": 1,
  "status": "ok",
  "range": {
    "base": "94db97e65a8e32d12c5494ddb38fbadbe86f0396",
    "mergeBase": "94db97e65a8e32d12c5494ddb38fbadbe86f0396",
    "head": "WORKTREE"
  },
  "facts": {
    "files": [
      {
        "path": ".github/workflows/ci.yml",
        "change": "modified",
        "added": 1,
        "deleted": 1,
        "binary": false,
        "test": false
      },
      {
        "path": ".sdlc/config.json",
        "change": "modified",
        "added": 1,
        "deleted": 1,
        "binary": false,
        "test": false
      },
      {
        "path": "core/add_test.go",
        "change": "modified",
        "added": 6,
        "deleted": 0,
        "binary": false,
        "test": true
      },
      {
        "path": "go.mod",
        "change": "modified",
        "added": 6,
        "deleted": 1,
        "binary": false,
        "test": false
      },
      {
        "path": "package.json",
        "change": "added",
        "added": 1,
        "deleted": 0,
        "binary": false,
        "test": false,
        "untracked": true
      }
    ],
    "testPatternsConfigured": true,
    "totals": {
      "files": 5,
      "added": 15,
      "deleted": 3,
      "binary": 0,
      "testFiles": 1
    }
  },
  "findings": []
}
```

## protected-paths

Changed files that match a protected pattern. Skipped, not empty, when the project has no patterns.

A change cannot switch this off for itself. Patterns in the merge base's config still apply after a branch removes them, and `.sdlc/**` and `REVIEW.md` are always protected, so editing the review configuration is itself reported. That also covers `checks`: its commands come from the working tree, and weakening them shows up here as a hit on `.sdlc/config.json`.

| Fact | Meaning |
|---|---|
| `patterns` | The configured patterns that were applied: the inspected revision's, then any the change removed |
| `removedPatterns` | Patterns in the merge base's config that the inspected revision no longer has; still applied |
| `builtIn` | Patterns that are always applied |
| `hits[].path` | The path that matched |
| `hits[].pattern` | The first pattern it matched |
| `hits[].source` | `config`, `base-config` (the change removed this pattern) or `built-in` |
| `hits[].change` | The file's change type |
| `hits[].renamedTo` | Set when the match is on a rename's previous path: a protected file was moved away |

```json
{
  "collector": "protected-paths",
  "schemaVersion": 1,
  "status": "ok",
  "range": {
    "base": "94db97e65a8e32d12c5494ddb38fbadbe86f0396",
    "mergeBase": "94db97e65a8e32d12c5494ddb38fbadbe86f0396",
    "head": "WORKTREE"
  },
  "facts": {
    "patterns": [
      "**/.env",
      ".github/workflows/**"
    ],
    "removedPatterns": [
      ".github/workflows/**"
    ],
    "builtIn": [
      ".sdlc/**",
      "REVIEW.md"
    ],
    "hits": [
      {
        "path": ".github/workflows/ci.yml",
        "pattern": ".github/workflows/**",
        "source": "base-config",
        "change": "modified"
      },
      {
        "path": ".sdlc/config.json",
        "pattern": ".sdlc/**",
        "source": "built-in",
        "change": "modified"
      }
    ]
  },
  "findings": []
}
```

## deps

Dependency changes. Go modules are parsed with `go mod edit -json`; changed manifests of other ecosystems are listed under `unparsed` so they are never silently dropped.

| Fact | Meaning |
|---|---|
| `manifests` | The `go.mod` files that changed |
| `added[]`, `removed[]` | `manifest`, `module`, `version`, `direct` |
| `changed[]` | `manifest`, `module`, `oldVersion`, `newVersion`, `direct`, and `wasDirect` when a module moved between direct and indirect |
| `replaced[]` | `replace` directives: `change` (`added`, `removed`, `changed`), `module`, `moduleVersion`, `target`, `targetVersion`, and `oldTarget`, `oldTargetVersion` for the previous target. A replace swaps the code a module resolves to without moving any required version |
| `directives[]` | `exclude` and `tool` directives added or removed: `directive`, `change`, `module`, `version` |
| `toolchain[]` | Changes to a `go` or `toolchain` directive: `manifest`, `directive`, `old`, `new` |
| `unparsed[]` | `path` and `change` of manifests and lockfiles for npm, Cargo, Python, Ruby, Unity and .NET, plus `go.work` and `vendor/modules.txt` |

```json
{
  "collector": "deps",
  "schemaVersion": 1,
  "status": "ok",
  "range": {
    "base": "94db97e65a8e32d12c5494ddb38fbadbe86f0396",
    "mergeBase": "94db97e65a8e32d12c5494ddb38fbadbe86f0396",
    "head": "WORKTREE"
  },
  "facts": {
    "manifests": [
      "go.mod"
    ],
    "added": [
      {
        "manifest": "go.mod",
        "module": "example.com/b",
        "version": "v0.2.0",
        "direct": true
      }
    ],
    "removed": [],
    "changed": [
      {
        "manifest": "go.mod",
        "module": "example.com/a",
        "oldVersion": "v1.0.0",
        "newVersion": "v1.1.0",
        "direct": true
      }
    ],
    "replaced": [
      {
        "manifest": "go.mod",
        "change": "added",
        "module": "example.com/b",
        "target": "example.com/b-fork",
        "targetVersion": "v0.2.1"
      }
    ],
    "directives": [],
    "toolchain": [],
    "unparsed": [
      {
        "path": "package.json",
        "change": "added"
      }
    ]
  },
  "findings": []
}
```

## checks

Runs the configured build, test and lint commands with `sh -c` in the project directory, in that order. A command that exceeds the timeout is stopped along with its child processes. A command that exits but leaves a background process running is judged by its own exit code.

| Fact | Meaning |
|---|---|
| `timeoutSeconds` | The per-command timeout applied |
| `allPassed` | True only when every configured check passed |
| `checks[].name` | `build`, `test` or `lint` |
| `checks[].configured` | False when the project sets no command; the other fields are then empty |
| `checks[].command` | The command line that ran |
| `checks[].passed` | Whether it exited 0 |
| `checks[].exitCode` | The exit code; `null` if not configured, timed out or not started |
| `checks[].timedOut` | Whether the timeout stopped it |
| `checks[].durationMs` | Wall-clock time |
| `checks[].outputTail` | The last 4,000 bytes of combined output |
| `checks[].outputTruncated` | Whether earlier output was cut |
| `checks[].startError` | Set when the command could not be started |

```json
{
  "collector": "checks",
  "schemaVersion": 1,
  "status": "ok",
  "inspected": "worktree",
  "facts": {
    "timeoutSeconds": 120,
    "checks": [
      {
        "name": "build",
        "configured": true,
        "command": "go vet ./core",
        "passed": true,
        "exitCode": 0,
        "timedOut": false,
        "durationMs": 58,
        "outputTail": "",
        "outputTruncated": false
      },
      {
        "name": "test",
        "configured": true,
        "command": "go test ./core",
        "passed": true,
        "exitCode": 0,
        "timedOut": false,
        "durationMs": 61,
        "outputTail": "ok  \texample.com/demo/core\t(cached)\n",
        "outputTruncated": false
      },
      {
        "name": "lint",
        "configured": false,
        "passed": false,
        "exitCode": null,
        "timedOut": false,
        "durationMs": 0,
        "outputTail": "",
        "outputTruncated": false
      }
    ],
    "allPassed": true
  },
  "findings": []
}
```

## openspec

The state of the OpenSpec change the branch implements, taken from the OpenSpec CLI. Skipped when the project has no OpenSpec root.

The change is resolved from `--change`, or else from a branch name that equals a change ID or ends with `/<id>`. When neither gives one, `change` is `null` and the change-specific facts are omitted: that is the "pull request without a change" case.

| Fact | Meaning |
|---|---|
| `cliVersion` | The installed OpenSpec version |
| `root` | The OpenSpec root that was used |
| `branch` | The current branch |
| `activeChanges` | IDs of all active changes |
| `change` | `id`, `resolvedFrom` (`flag` or `branch`), `title`, `schema`; or `null` |
| `artifacts[]` | Each planning artifact's `id` and `status` |
| `tasks` | `completed` and `total` |
| `deltaCount` | Number of requirement deltas |
| `deltas[]` | Per spec: counts of `added`, `modified`, `removed`, `renamed` requirements |
| `validation` | `valid` and `issueCount` from strict validation |

Each strict-validation issue is also a finding. Strict mode treats warnings as failures, so one warning makes `validation.valid` false.

```json
{
  "collector": "openspec",
  "schemaVersion": 1,
  "status": "ok",
  "inspected": "worktree",
  "facts": {
    "cliVersion": "2.1.1",
    "root": "/Users/rfbigelow/repos/cadastre",
    "branch": "main",
    "activeChanges": [
      "first-reconciliation"
    ],
    "change": {
      "id": "first-reconciliation",
      "resolvedFrom": "flag",
      "title": "Proposal: first-reconciliation",
      "schema": "spec-driven"
    },
    "artifacts": [
      {
        "id": "proposal",
        "status": "done"
      },
      {
        "id": "specs",
        "status": "done"
      },
      {
        "id": "design",
        "status": "done"
      },
      {
        "id": "tasks",
        "status": "done"
      }
    ],
    "tasks": {
      "completed": 0,
      "total": 19
    },
    "deltaCount": 30,
    "deltas": [
      {
        "spec": "adjudication",
        "added": 5,
        "modified": 0,
        "removed": 0,
        "renamed": 0
      },
      {
        "spec": "conformance-rules",
        "added": 5,
        "modified": 0,
        "removed": 0,
        "renamed": 0
      }
    ],
    "validation": {
      "valid": false,
      "issueCount": 1
    }
  },
  "findings": [
    {
      "level": "warning",
      "path": "adjudication/spec.md",
      "message": "ADDED \"A finding is adjudicated with one of three outcomes\": Requirement text is very long (>500 characters). Move examp…",
      "source": "openspec validate --strict"
    }
  ]
}
```

## collect all

Runs every collector over one range and prints one document with each envelope under `collectors`, keyed by name. One collector's failure does not stop the others; the command exits 1 if any collector's status is `error`. `--skip checks` leaves out the slow one and records it as skipped. `notes` is empty unless `--head` was given.

```json
{
  "schemaVersion": 1,
  "notes": [],
  "collectors": {
    "diff": { "collector": "diff", "status": "ok", "…": "…" },
    "protected-paths": { "…": "…" },
    "deps": { "…": "…" },
    "checks": { "…": "…" },
    "openspec": { "…": "…" }
  }
}
```
