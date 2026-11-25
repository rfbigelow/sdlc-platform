# Tasks

## 1. Verification spikes

- [x] 1.1 Create a throwaway Go module in the scratchpad and run it with `go -C <dir> run .` from Claude Code's Bash tool; record in design.md whether the sandbox allows build-cache writes, and if not, which fallback from the Risks section works
- [x] 1.2 Create a minimal marketplace and plugin manifest pair in the scratchpad and confirm `claude plugin validate --strict` passes on both; note any required fields the design missed
- [x] 1.3 Save the JSON output of the four OpenSpec commands in design.md Decision 7 (run against cadastre's `first-reconciliation`, plus `list --json` outside a root) as test fixtures under `plugins/sdlc-review/tool/internal/openspec/testdata/`; verify each file parses as JSON

## 2. Marketplace and plugin manifests

- [x] 2.1 Add `.claude-plugin/marketplace.json` (name `sdlc-platform`, owner, one entry `sdlc-review` with source `./plugins/sdlc-review`, no version); verify `claude plugin validate --strict .` reports no errors or warnings
- [x] 2.2 Add `plugins/sdlc-review/.claude-plugin/plugin.json` (name, version `0.1.0`, description, author); verify `claude plugin validate --strict plugins/sdlc-review` reports no errors or warnings
- [x] 2.3 Add a root `README.md` covering prerequisites (Go 1.24+, git, OpenSpec CLI), local install commands and the repository layout; verify each documented command runs as written
- [x] 2.4 Add a root `.gitignore` for Go build output and editor files; verify `git status` shows no build artefacts after running the tests

## 3. Tool skeleton and launcher

- [x] 3.1 Create the Go module at `plugins/sdlc-review/tool` (`go 1.24`, no dependencies) with `cmd/sdlc` dispatching `version`, `init` and `collect`; verify `go vet ./...` and `go test ./...` pass and unknown subcommands exit 2
- [x] 3.2 Implement the envelope type, JSON writer and exit-code mapping (0 ok/skipped, 1 error, 2 usage) with unit tests for each status; verify the tests pass
- [x] 3.3 Implement `sdlc version` reading the version from the plugin manifest; verify it prints `0.1.0`
- [x] 3.4 Write `scripts/sdlc` (POSIX sh: locate plugin root, check for `go`, build the tool into a user cache and exec it with `--repo "$PWD" "$@"`, falling back to `go run`; see design.md Decision 3); verify it works when called from another directory that contains its own `go.mod`, and that with `go` removed from PATH it exits non-zero naming the prerequisite
- [x] 3.5 Implement the shared git helpers (default-branch resolution, merge base, working-tree head) and a test helper that builds a temporary fixture repository; verify tests cover a missing base ref and a repository with no remote

## 4. Project config and glob matching

- [x] 4.1 Implement loading and validation of `.sdlc/config.json` (schema in design.md Decision 6), with tests for a missing file, invalid JSON and unknown `schemaVersion`; verify the tests pass
- [x] 4.2 Implement the glob matcher (`*`, `**`, `?` on repository-relative paths) with table tests that include both scenarios from the `fact-collectors` spec; verify the tests pass

## 5. Scaffolding

- [x] 5.1 Add templates under `plugins/sdlc-review/templates/` (`config.json`, `REVIEW.md`) read by the tool at run time (see design.md Decision 9); verify a test loads each template
- [x] 5.2 Implement `sdlc init` file actions and the JSON report (`created`, `updated`, `unchanged`, `skipped`), including `--dry-run` and the not-a-git-repository refusal; verify with fixture-repository tests for a fresh project and a dry run
- [x] 5.3 Implement the settings merge for `--scope project|local` with `--marketplace-dir` and `--marketplace-repo`/`--ref`; verify tests show existing hooks preserved, invalid JSON left untouched with a non-zero exit, and local scope leaving `.claude/settings.json` unmodified
- [x] 5.4 Implement idempotency and no-overwrite behaviour for `.sdlc/config.json`, `REVIEW.md` and the `.gitignore` entry; verify a test runs `init` twice and the second report is all `unchanged`
- [x] 5.5 Implement check-command inference from Makefile targets and the OpenSpec-missing note; verify tests for a Makefile with `build`/`test`/`lint`, a project with no convention, and a project without `openspec/`
- [x] 5.6 Include the `claude plugin install sdlc-review@sdlc-platform --scope <scope>` command in the report; verify a test asserts its presence for both scopes
- [x] 5.7 Write `skills/init-project/SKILL.md` (user-invoked only, `allowed-tools` limited to the launcher, dry run then confirm then apply); verify `claude plugin validate --strict plugins/sdlc-review` still passes and `claude plugin details` lists the `init-project` skill

## 6. Diff and protected-paths collectors

- [x] 6.1 Implement `collect diff` (change type, lines added/deleted, binary flag, rename source, totals, untracked files for a working-tree head); verify fixture-repository tests for the mixed-change and no-change scenarios
- [x] 6.2 Add test-file marking from `testPatterns`; verify a test where a `_test.go` file is modified
- [x] 6.3 Implement `collect protected-paths` (hits with matching pattern, rename previous path, `skipped` when no patterns are configured); verify tests for all three scenarios in the spec

## 7. Deps collector

- [x] 7.1 Implement Go module comparison using `go mod edit -json` on the base and head versions of each changed `go.mod` (added, removed, changed, direct/indirect, Go and toolchain version); verify fixture tests for an added module and a version bump
- [x] 7.2 Report changed manifests of other ecosystems under `facts.unparsed` (at least `package.json`, lockfiles, `Cargo.toml`, `pyproject.toml`, `requirements*.txt`); verify tests for a changed `package.json` and for no manifest changes

## 8. Checks collector

- [x] 8.1 Implement `collect checks` running each configured command via `sh -c` in the project directory, recording command, exit code, duration and output tail; verify tests with passing, failing and not-configured checks, and that a failing check still exits 0
- [x] 8.2 Implement the per-command timeout; verify a test with a sleeping command is terminated and recorded as timed out

## 9. OpenSpec collector

- [x] 9.1 Implement the OpenSpec CLI runner and decoders for the five commands in design.md Decision 7, tolerant of unknown fields; verify decoding tests pass against the fixtures saved in 1.3
- [x] 9.2 Implement change resolution (`--change`, then branch name, else null); verify tests for a branch match, no match, and an unknown `--change` value
- [x] 9.3 Implement facts assembly (CLI version, artifacts, task counts, deltas per spec) and map strict validation issues to findings; verify tests for a valid and an invalid change using the fixtures, and that an invalid change exits 0
- [x] 9.4 Implement `skipped` for no OpenSpec root and `error` for a missing CLI or unparseable output; verify tests for each using a stub `openspec` on PATH

## 10. Collect all

- [x] 10.1 Implement `collect all` (one document keyed by collector name, shared range, `--skip`, failure isolation, exit 1 if any collector errored); verify tests for the one-collector-errors and `--skip checks` scenarios
- [x] 10.2 Document every collector's `facts` fields in `plugins/sdlc-review/docs/collectors.md`, each with a real example output; verify the examples match current output of the commands that produced them

## 11. Pilot install and integration check

- [x] 11.1 In cadastre, run `sdlc init --marketplace-dir ~/repos/sdlc-platform --scope local --dry-run`, review the report, then run it for real; verify cadastre's `.claude/settings.json` hooks are unchanged and `git status` shows only `.sdlc/`, `REVIEW.md` and `.gitignore`
- [x] 11.2 Add the local marketplace and install the plugin in cadastre at local scope; verify `claude plugin list` shows `sdlc-review@sdlc-platform` enabled and `claude plugin details sdlc-review@sdlc-platform` lists `init-project` there
- [x] 11.3 Run `sdlc collect all` in cadastre on its current working tree; verify all five envelopes are present, none has status `error`, and the `openspec` facts agree with `openspec status --change first-reconciliation`
- [x] 11.4 Run `openspec validate add-plugin-skeleton-and-collectors --strict` and check each spec scenario against a passing test or a task above; verify no scenario is left without one

## 12. Fixes from the first code review

- [x] 12.1 Record a passing check as passed when it leaves a background process holding its output; verified by a test with `sleep 20 & echo started`
- [x] 12.2 Report `replace`, `exclude` and `tool` changes in `go.mod`, and list `go.work` and `vendor/modules.txt` as unparsed; verified by tests for an added, removed and retargeted replace
- [x] 12.3 Match `[`, `]` and `\` literally in patterns and reject empty patterns when the config loads; verified by glob table tests and a config test
- [x] 12.4 Apply merge-base protected patterns and the built-in `.sdlc/**` and `REVIEW.md` patterns, with a `source` on each hit, and add both to the config template; verified by tests where a branch removes a pattern, empties the list, and deletes the config
- [x] 12.5 Prefer `origin/main` and `origin/master` over local branches as the default base; verified by a test with a stale local `main` and no `origin/HEAD`
- [x] 12.6 Reject `--base` and `--head` for `checks` and `openspec`, record `inspected` and a `collect all` note, and read config from the inspected revision; verified by CLI and collector tests
- [x] 12.7 List a file removed from the index but kept on disk once; verified by a test using `git rm --cached`
- [x] 12.8 Default `sdlc init --marketplace-dir` to local scope, refuse it at project scope, and ignore `.claude/settings.local.json` when git does not already; verified by CLI and scaffolding tests
- [x] 12.9 Report git failures other than "not a git repository" in git's own words; verified by a test with a missing directory
- [x] 12.10 Confirm the `owner/repo#ref` form against the marketplace reference; no change needed
- [x] 12.11 Update `plugins/sdlc-review/docs/collectors.md` and the `init-project` skill for the changed behaviour, with examples regenerated from current output; verified by re-running the commands that produced them

## 13. Fixes from the owner's hands-on check

- [x] 13.1 Stop `init-project` telling the user to install a plugin they are already running: add `installNote` to the report saying where installation is still needed for each scope, and have the skill mention installing only at project scope and only for other machines; verified by scaffolding tests for both scopes and by reading the skill text

## Workflow follow-up

- Fill in cadastre's protected-paths list (its never-graduate surfaces) with the owner before step 3 relies on it.
- Archive this change once the pilot install has been reviewed.
