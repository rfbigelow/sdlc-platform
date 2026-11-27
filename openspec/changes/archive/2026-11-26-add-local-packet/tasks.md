# Tasks

## 1. Spikes

- [x] 1.1 In a scratch plugin with a model-invocable skill, confirm that a session told by `CLAUDE.md` to run it does so on its own under `claude -p` and in a `claude plugin eval` case, and that the skill's `allowed-tools` apply; record the result in design.md Decision 10
- [x] 1.2 In the same setup, have the skill run a script, edit a project file, and run the script again in one turn; record whether the second run is refused, and whether the fallback is needed
- [x] 1.3 In a fixture repository with staged, unstaged, untracked and ignored files, compute the tree through a temporary index and compare it with the tree of `git add -A && git commit`; confirm `git status` is unchanged by the computation, and record the result

## 2. Rounds and the reviewed tree

- [x] 2.1 Record `reviewedTree` in the manifest using the method from 1.3; verify fixture tests that it equals the tree of a later unchanged commit, differs after an edit, and leaves staged and unstaged changes as they were
- [x] 2.2 Implement `review prepare --after <run>` recording `round` and `previousRun`, accepting a run ID or directory and rejecting a run from another repository or without a report; verify CLI tests for rounds 1, 2 and 3 and for each rejection, with no run directory left behind
- [x] 2.3 Refuse a round after the third with exit 1 and the cap message; verify a test
- [x] 2.4 Record `testsEditedSincePrevious` from the two runs' reviewed trees and the project's test patterns; verify tests for a test file edited, added and deleted between rounds, for only code edited, and for no test patterns configured

## 3. Packet rendering

- [x] 3.1 Add `tool/internal/packet` with the packet model built from manifest, facts, report and valid findings documents, including the outcome and its reasons; verify table tests for clean, important finding, undeclared decision, failed reviewer, failing check and failed collector
- [x] 3.2 Render `packet.md` with every section of design.md Decision 2, "None" for empty sections, named gaps for values not computed, and Markdown escaping of reviewer text; verify golden-file tests for a full packet, an empty one, a not-applicable conformance document and a run with no OpenSpec change
- [x] 3.3 Implement the reading-guide rule and the Couldn't verify list; verify tests for more than three candidates, two of four reviewers run, and a skipped collector
- [x] 3.4 Add `sdlc packet render --run <dir>` writing both files to the run directory and to `.review/`, refusing an unvalidated run and one whose working tree changed; verify CLI tests, including that two renders are byte-identical
- [x] 3.5 Add `sdlc packet check [<commit>]`; verify fixture tests for reviewed-then-committed, changed-after-review, an older packet matching an older commit, and no packets at all

## 4. Scaffolding

- [x] 4.1 Add `templates/done-rule.md` and have `sdlc init` append, replace or create the marked section in `CLAUDE.md`, reporting it in the dry run and treating a lone marker as an error; verify tests that the rest of the file is byte-identical, a second run changes nothing, and an outdated section is replaced
- [x] 4.2 Add `templates/pre-push` per design.md Decision 5; verify a test that runs the script in a fixture repository for a tip with a packet, a tip without one, a deletion and a tag push, and that it agrees with `packet check` on each
- [x] 4.3 Add `--pre-push-hook` to `sdlc init`, installing to the path git reports, replacing only a hook with the marker and reporting a foreign hook untouched; verify tests for each case and for the flag's absence
- [x] 4.4 Update the `init-project` skill to mention the `CLAUDE.md` section in its dry-run summary and to pass `--pre-push-hook` through when the user gives it; verify strict plugin validation passes

## 5. Packet skill

- [x] 5.1 Write `skills/packet/SKILL.md` per design.md Decisions 6 and 7, applying whichever fallbacks the spikes required; verify strict validation passes, the skill is listed, and a Go test confirms it does not disable model invocation and is granted writes only under `.review/`
- [x] 5.2 Run the skill with `claude -p` on the `clean-change` fixture and confirm one round and a `clean` packet; record the run and its cost in design.md
- [x] 5.3 Run it on a fixture with a fixable finding and confirm a second round linked with `--after`, a `clean` final packet, and no edit under `openspec/`; record the run
- [x] 5.4 Run it on a fixture whose finding cannot be fixed in two rounds (a stub reviewer that always reports one) and confirm no fourth round starts and the report hands over to the owner; record the run

## 6. Evals and documentation

- [x] 6.1 Add eval cases `packet-clean` and `packet-fix-round` per design.md Decision 9; verify each scaffold script builds its repository and `sdlc review prepare` succeeds in it
- [x] 6.2 Run the two new cases and the six existing ones with a cost ceiling; verify all pass, and record cost and any flakiness in design.md
- [x] 6.3 Write `plugins/sdlc-review/docs/packet.md` (packet sections, `packet.json` fields, rounds, `packet check`, the hook and its limits) with real example output, and update both READMEs; verify each documented command runs as written

## 7. Release and pilot

- [x] 7.1 Bump the plugin version to `0.3.0`; verify both manifests pass strict validation, `go vet ./... && go test ./...` passes and `openspec validate add-local-packet --strict` passes
- [x] 7.2 In cadastre, run `sdlc init --dry-run --pre-push-hook` and show the owner the report; apply only on the owner's confirmation, then verify `CLAUDE.md` gained only the marked section and the hook is installed
- [x] 7.3 Run `/sdlc-review:packet` on this change's own branch in this repository; verify a packet is rendered and `sdlc packet check` passes after the reviewed state is committed, and note in design.md anything the packet got wrong
- [x] 7.4 Check each spec scenario against a passing test, an eval case or a recorded run; list any left without one in design.md

## Workflow follow-up

- Fix real findings from 7.3 on this branch before archiving.
- Archive this change before its final packet, or push the archive commit with `--no-verify` (design.md Decision 4).
