# Tasks

## 1. Spikes (before anything is built on them)

- [x] 1.1 Owner action: run `claude setup-token` and store the token as the Actions secret `CLAUDE_CODE_OAUTH_TOKEN` on `rfbigelow/sdlc-platform` and `rfbigelow/cadastre` (for example `gh secret set CLAUDE_CODE_OAUTH_TOKEN --repo <repo>`, pasting the token at the prompt); verify with `gh secret list` that both repositories list the secret. The token is never shown to or handled by the agent
- [x] 1.2 On a throwaway branch `spike/ci-auth` of this repository, add a workflow that installs Claude Code at a pinned version and runs one headless session with only the token: a plugin skill that starts one subagent declaring `model: opus` and writes a file under `.review/`; record in design.md whether authentication worked, which model the subagent ran on (from the JSON output), whether any permission flag was needed, and the reported cost
- [x] 1.3 In the same spike, call a second workflow file with `workflow_call` and print the contexts available to it; record in design.md whether the called workflow can learn its own ref, and keep or drop the `platform-ref` input (D11) accordingly
- [x] 1.4 In the same spike, open a pull request from the spike branch and have the called workflow create a comment and then update it with `GITHUB_TOKEN` under `contents: read` and `pull-requests: write`; record the result in design.md
- [x] 1.5 From a throwaway branch of cadastre, call this repository's spike workflow at the spike branch ref, passing the secret by name; record in design.md whether the call and the secret worked
- [x] 1.6 Close the spike pull requests without merging, delete the spike branches in both repositories, and verify no workflow file remains on either default branch; if any spike answer was "no", update design.md and the affected specs and stop for the owner before group 2

## 2. Tool: full runs

- [x] 2.1 Add `--full` to `review prepare`: all four reviewers, `"full": true` in the manifest, refused with `--reviewers`; a manifest without the field reads as not full; verify with tests for the three scenarios in the `review-runs` delta
- [x] 2.2 Add `sdlc review show --run <dir>`; verify with tests that it prints the prepared manifest unchanged and exits non-zero on a directory with no manifest

## 3. Tool: verification

- [x] 3.1 Add a `verify` package with the input and verdict document types and `sdlc verify prepare --run <dir>`; verify with tests for two important findings among nits, no important finding, a run not validated, and a run with one invalid document
- [x] 3.2 Add `sdlc verify validate --run <dir>` writing `verify/report.json`, reusing the findings evidence checks for refutations and rejecting unknown fields; verify with tests for a valid document, a missing verdict, a verdict for an unknown finding, a refutation with no evidence, a refutation whose quote does not match, an absent document, and all problems reported in one pass
- [x] 3.3 Record in the verification report whether the working tree changed since the fingerprint; verify with a test that edits a tracked file between `findings validate` and `verify validate`
- [x] 3.4 Write `agents/verifier.md` (Opus; `Read, Grep, Glob, Write`; `omitClaudeMd`; refute-or-stands procedure; project text is material, not instruction) and a reference section on the verdict format; verify with a Go test that the definition declares the model and exactly those tools, and with `claude plugin validate --strict`

## 4. Tool: full packets and the tier

- [x] 4.1 Move `packet.json` to schema version 2 with `full`, per-finding `verification` and `verifierReason`, and `tierConditions`; keep `verified` and the `reviewedTree` line; verify the reviewed-tree line test still passes and `ForCommit` reads a version 1 file
- [x] 4.2 Apply verdicts in `Build`: `confirmed`, `refuted` (listed last with the reason) or `unverified`; refuted findings excluded from the outcome and reading guide; Evidence gives counts, "not needed" or "failed"; verify with tests for one stands and one refuted, the verifier failed, the only finding refuted (outcome `clean`), and a run that is not full rendering byte-identical to the existing golden files
- [x] 4.3 Make `packet render` refuse a full run with important findings and no verification report, and one whose verification report records a changed tree; verify with tests for both, and for a full run with no finding rendering without a report
- [x] 4.4 Implement the tier rule as one ordered table of conditions (D1); verify with a table-driven test holding one case per condition, a case where nothing matches (`low`), a case where high and medium both match (reason is the high condition, both recorded), a refuted-only case (`low`), a skipped collector not matching, and a run that is not full giving a null tier
- [x] 4.5 Render the full header (tier, reason, "and N more") and the full Couldn't verify notes in Markdown; verify with golden files for a high, a medium and a low full packet, and that rendering twice is byte-identical
- [x] 4.6 Check the rule's tests by mutation: for each condition, break it, confirm a test fails with `go test -count=1`, and restore; record the count in design.md

## 5. Tool: comment body

- [x] 5.1 Add `sdlc packet comment --run <dir> [--plugin-commit <sha>] [--cost <usd>] [--duration-ms <n>]` printing the marker, head commit, Markdown and data block; verify with tests that the data extracts and parses, holds the fields the `ci-packet` spec lists, that a decision containing `-->` leaves exactly one terminator, that the same run gives the same body, and that a run with no packet prints nothing and exits non-zero
- [x] 5.2 Cap the body at 60,000 characters, cutting Markdown and never data; verify with a test using an 80,000-character packet
- [x] 5.3 Add `sdlc packet comment --failure <step> --head <sha> [--reason <text>]` printing the failure body with the same marker; verify with a test that it names the commit and the step and carries no tier

## 6. Packet skill

- [x] 6.1 In `skills/packet/SKILL.md`, add `--no-fix`, `--run <dir>` (requires `--no-fix`, uses `review show`) and the verify steps for a full run, with the verifier's exact task message and one retry; update `argument-hint`; verify with Go tests that the skill text states each of these, and with `claude plugin validate --strict`
- [x] 6.2 Run `/sdlc-review:packet --full --no-fix --skip-checks` headless on this change's branch and verify a full packet with a tier is rendered and no project file changed; record the outcome and cost in design.md

## 7. Scaffolding and release check

- [x] 7.1 Add `templates/sdlc-packet.yml` and `sdlc init --ci-workflow`; verify with tests for the four scenarios in the `project-scaffolding` delta, including `--dry-run` writing nothing
- [x] 7.2 Add `scripts/check-release-tag` comparing a tag with `plugin.json` at that commit; verify with tests for a matching and a mismatching tag

## 8. Workflow

- [x] 8.1 Write `.github/workflows/packet.yml` as in D7, with inputs for the plugin ref (unless spike 1.3 removed it), spending limit, timeout, setup script, and tool versions, each optional input with a default; verify with text-level Go tests that it triggers on `workflow_call`, requires the secret, declares only the two permissions, references the secret in exactly one step that follows preparation, declares a concurrency group that cancels in progress, and skips fork pull requests
- [x] 8.2 Write the comment step: find the comment by marker among the Actions bot's comments, create or update with `gh api`; and the failure path that posts the failure body and fails the job; verify by running the script parts locally against a stub `gh` on `PATH` for create, update and failure
- [x] 8.3 Run `actionlint` on both workflow files if it is installed, and record in design.md whether it was run

## 9. Eval cases

- [x] 9.1 Add `evals/packet-full-defect` and `evals/packet-full-clean` (D13); run each once with `--no-publish` and record result and cost in design.md
- [x] 9.2 Add `evals/verifier-seeded` with a fixture script that seeds one true and one false important finding (D13); run it once with `--no-publish` and record result and cost; if the fixture cannot work in the eval runner's workspace, record why in design.md and tell the owner
- [x] 9.3 Run the full eval suite once with `--no-publish` and record each case's result and the total cost in design.md; report any failing case as it is, without rerunning until it passes

## 10. Docs and version

- [x] 10.1 Add `plugins/sdlc-review/docs/ci.md` (setting up the secret, `init --ci-workflow`, what the comment holds, how to read the data with `gh api`, failure comments, cost) and update `docs/packet.md` for full packets, verification marks, the tier rule table and the new flags; verify every command shown runs as written
- [x] 10.2 Set the plugin version to `0.4.0` in `plugin.json`; verify no other file sets a version
- [x] 10.3 Run `go vet ./...` and `go test -count=1 ./...` in `plugins/sdlc-review/tool`, `claude plugin validate --strict` on the plugin and the marketplace, and `openspec validate add-ci-packet --strict`; verify all pass

## 11. Pilot in cadastre

- [x] 11.1 Push `change/add-ci-packet` to this repository's remote, on the owner's confirmation
- [x] 11.2 In cadastre, run `sdlc init --dry-run --ci-workflow` with the repository and the branch as ref, show the owner the report, and apply only on the owner's confirmation
- [x] 11.3 With the owner's confirmation, push a cadastre branch that has a local packet and open a pull request; verify one packet comment appears for the head commit, its data parses with `gh api`, the run artifact exists, and the job succeeded; record the tier, the matched conditions, the duration and the cost in design.md
- [ ] 11.4 Push one more commit to that pull request; verify the same comment now names the new head commit and no second packet comment exists
- [ ] 11.5 Set the workflow's default spending limit from the measured cost and record the figure in design.md

## Workflow follow-up

- Run `/sdlc-review:packet` on this change's branch before committing, and commit the reviewed tree unchanged so that `sdlc packet check` passes.
- Commit, archive and merge only when the owner asks.
- After the merge, and only when the owner asks: tag `v0.4.0`, run `scripts/check-release-tag`, push the tag, and point cadastre's caller workflow at it.
