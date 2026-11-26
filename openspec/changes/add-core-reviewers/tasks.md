# Tasks

## 1. Spikes

- [x] 1.1 Add a throwaway agent and skill to a scratch plugin and confirm a skill can start a plugin agent by its `<plugin>:<name>` type, that the `tools` allowlist removes `Bash`, and that `omitClaudeMd: true` keeps a marker planted in the project's `CLAUDE.md` out of the agent's context; record the results in design.md Decision 10
- [x] 1.2 In the same scratch setup, have the agent write a file under `.review/` and record whether the owner is prompted for permission in default and in auto mode; record the result and whether the fallback is needed
- [x] 1.3 Build one minimal `claude plugin eval` case with a scaffold script that creates a git repository, and record whether a case can invoke a user-invoked skill, reach the launcher through `Bash`, and grade on a file the run wrote; record the working pattern and the cost of one run in design.md Decision 9

## 2. Findings document and validator

- [x] 2.1 Add `tool/internal/findings` with the document types from design.md Decision 3 and strict JSON decoding (unknown fields rejected); verify unit tests decode one valid example per reviewer
- [x] 2.2 Implement shape validation (required fields, enums, unique finding IDs, reviewer name matches the file, the nit cap, reviewer-specific sections only on their reviewer); verify table tests cover every scenario in the `review-findings` spec's shape requirements
- [x] 2.3 Implement `code` evidence verification (file exists, range in bounds, whitespace-insensitive quote match, 400-character quote cap); verify fixture-repository tests for a matching quote, a wrong quote, an out-of-range line and a missing file
- [x] 2.4 Implement `spec` and `fact` evidence verification (path inside the OpenSpec root and quote present; collector status `ok` and JSON pointer resolves in `facts.json`); verify tests for each accept and reject scenario in the spec
- [x] 2.5 Implement decision and conformance checks (a `declared` decision needs spec evidence; named scenarios exist in the change's delta specs; named tests appear in the cited file); verify tests for each scenario in the spec
- [x] 2.6 Add `sdlc findings validate --run <dir>` printing one JSON report for all expected documents, with exit 0 only when all are present and valid; verify CLI tests for one-invalid, missing and unparseable documents

## 3. Review bundle

- [x] 3.1 Implement `sdlc review prepare` (run ID, run directory, `facts.json` from `collect.RunAll`, `diff.patch`, `manifest.json` with changed files, reviewer output paths, reference paths and OpenSpec artifact paths); verify fixture-repository tests for a resolved change, no change, an untracked file, and nothing to review
- [x] 3.2 Implement `--base`, `--reviewers` and `--skip-checks`, rejecting unknown reviewer names with exit 2; verify CLI tests
- [x] 3.3 Implement the working-tree fingerprint in `prepare` and its check in `findings validate`, ignoring `.review/`; verify tests where a tracked file is edited, an untracked file is added, and only findings are written
- [x] 3.4 Document `review prepare`, the manifest fields and `findings validate` in `plugins/sdlc-review/docs/review-runs.md` with real example output; verify the examples match the commands that produced them

## 4. Reference documents

- [x] 4.1 Write `reference/review-policy.md` (severity definitions, evidence rule, nit cap, what not to report, how `REVIEW.md` overrides apply); verify every rule the validator enforces is stated there
- [x] 4.2 Write `reference/findings-format.md` with one complete example document per reviewer; verify a test runs each example through the validator against a fixture and it passes
- [x] 4.3 Write `reference/reading-openspec.md` (what each artifact means and what counts as "declared"); verify it names every artifact path the manifest can list

## 5. Decision detector and conformance reviewer

- [x] 5.1 Write `agents/decision-detector.md` per design.md Decision 7; verify `claude plugin validate --strict plugins/sdlc-review` passes and `claude plugin details` lists the agent
- [x] 5.2 Write `agents/conformance.md`; verify validation passes and the agent is listed
- [x] 5.3 Add fixture sources and eval cases `decision-undeclared`, `decision-declared` and `conformance-unmapped` using the pattern from 1.3; verify each case's scaffold script builds its repository and `sdlc review prepare` succeeds in it

## 6. Runner skill

- [x] 6.1 Write `skills/review/SKILL.md` per design.md Decision 6 (user-invoked, prepare, concurrent fan-out with the manifest path only, validate, one retry, report); verify strict validation passes and the skill is listed
- [x] 6.2 Run `/sdlc-review:review decision-detector conformance` on a seeded fixture and confirm both documents validate and the report names the planted undeclared decision; record the run in design.md
- [x] 6.3 Run the three eval cases from 5.3 with a cost ceiling; verify they pass, and record the cost and any flakiness in design.md

## 7. Correctness and security reviewers

- [x] 7.1 Write `agents/correctness.md`; verify validation passes and the agent is listed
- [x] 7.2 Write `agents/security.md`; verify validation passes and the agent is listed
- [x] 7.3 Add fixture sources and eval cases `correctness-bug`, `security-leak` and `clean-change`; verify each scaffold script builds its repository and that the `security-leak` fixture contains only an obviously fake credential
- [x] 7.4 Run the full eval suite with a cost ceiling; verify all six cases pass, and record the cost and any flakiness in design.md

## 8. Release and integration check

- [x] 8.1 Bump the plugin version to `0.2.0`, update both READMEs for the new skill, agents and eval suite, and add `.review/` output to the documented layout; verify both manifests pass strict validation and each documented command runs as written
- [x] 8.2 Run `/sdlc-review:review` with all four reviewers on this change's own branch in this repository; verify all four documents validate, `git status` shows nothing outside `.review/`, and note in design.md anything the reviewers got wrong
- [x] 8.3 Run `go vet ./... && go test ./...` and `openspec validate add-core-reviewers --strict`, and check each spec scenario against a passing test, an eval case or a task above; verify none is left without one

## Workflow follow-up

- Fix real findings from 8.2 on this branch before archiving.
- Archive this change once the owner has reviewed the reviewers' output.
