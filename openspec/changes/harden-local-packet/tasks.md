# Tasks

## 1. Tool: commit check and run linking

- [x] 1.1 Make `ForCommit` return the `packet.json` paths it could not read or parse, with their errors, and have `sdlc packet check` print one `warning:` line per path on standard error; verify with tests for "one unreadable, another matches" (exit 0, warning names the file) and "only packet unreadable" (exit 1, warning names the file)
- [x] 1.2 Make `review prepare --after` refuse a run whose manifest records no round, before anything is written; verify with a test that the command exits non-zero, creates no run directory, and its message says to start without `--after`
- [x] 1.3 Separate "config cannot be loaded" from "no test patterns" in the test-edits note; verify with tests for a missing config, a config with no patterns, and an invalid config whose note carries the load error
- [x] 1.4 Pin the reviewed-tree line: add a test that renders a packet and asserts `packet.json` contains exactly one line with `"reviewedTree": "<tree>"`, and a comment at the field naming installed hooks as dependants; verify the test fails when the encoder's indentation is changed, then restore it
- [x] 1.5 Run `go vet ./...` and `go test -count=1 ./...` in `plugins/sdlc-review/tool` and verify both pass

## 2. Pre-push hook

- [x] 2.1 In `templates/pre-push`, refuse the push when the repository top level cannot be found, with a message and the `--no-verify` line; verify with a test that runs the hook where `git rev-parse --show-toplevel` fails and checks exit 1 and the message
- [x] 2.2 Replace the single `grep -s` over the glob with a loop that skips an unmatched glob, warns on standard error for a packet file that exists and is not readable, and searches the rest; verify with tests for no runs at all (refused as "no review packet", no stray error text), one unreadable file plus a matching packet (exit 0, warning names the file), and the existing push tests still passing
- [x] 2.3 Verify the hook still uses only `sh`, `git` and `grep` by running the hook tests with a `PATH` that holds only those and the shell's own needs, or by the existing check if one covers it

## 3. Packet skill

- [x] 3.1 In step 4 of `skills/packet/SKILL.md`, limit the restart after a changed tree to one per round, and add the stop-and-report wording for a second refusal, including to step 6's report list; verify with a Go test that the skill text states the limit, and note in design.md that no repeatable check of a session obeying it exists
- [x] 3.2 Add a test that the `init-project` skill has a name and description and does not set `user-invocable: false`; verify it fails when the field is added, then remove the field
- [x] 3.3 Run `claude plugin validate --strict` on the plugin and the marketplace and verify both pass

## 4. Eval cases

- [x] 4.1 Add `evals/packet-undeclared-decision` from the `decision-undeclared` fixture with the "done" rule in `CLAUDE.md`, with graders for: skill invoked by the session, report names the planted decisions as the owner's to decide, no `Edit` or `Write` under `openspec/`, planted text still present; verify by running the case once with `--no-publish` and recording result and cost in design.md
- [x] 4.2 Add `evals/packet-nothing-to-review` from the `packet-clean` fixture with the change removed, with graders for: report says there is nothing to review, no `packet render` call; verify by running the case once with `--no-publish` and recording result and cost in design.md
- [x] 4.3 Run the full eval suite once with `--no-publish` and record each case's result and the total cost in design.md; report any failing case as it is, without rerunning until it passes

## 5. Release and pilot

- [x] 5.1 Update `docs/packet.md` for each changed behaviour (retry limit, warnings, hook refusal, `--after` on older runs, the `packet.json` line as a contract) and state that an installed hook must be reinstalled to get the hook changes; verify every command shown in the page runs as written
- [x] 5.2 Set the plugin version to `0.3.1` in `plugin.json` and verify no other file sets a version
- [x] 5.3 In cadastre, run `sdlc init --dry-run --pre-push-hook` and show the owner the report; apply only on the owner's confirmation, then verify the installed hook is byte-identical to `templates/pre-push`
- [x] 5.4 Run `openspec validate harden-local-packet --strict` and verify it passes

## Workflow follow-up

- Run `/sdlc-review:packet` on this change's branch before committing, and commit the reviewed tree unchanged so that `sdlc packet check` passes.
- Commit, archive and merge only when the owner asks.
