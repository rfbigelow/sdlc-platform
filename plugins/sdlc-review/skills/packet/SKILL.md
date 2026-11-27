---
name: packet
description: Produce the local review packet for the current change, fixing important findings for at most two rounds. Use before reporting a change complete in a project that uses sdlc-review, or when the project's CLAUDE.md asks for a packet.
argument-hint: "[--full] [--base <ref>] [--skip-checks]"
allowed-tools: Agent, Bash(${CLAUDE_PLUGIN_ROOT}/scripts/sdlc *), Write(.review/**), Edit(.review/**)
---

# Produce the review packet

Run independent reviewers over the working tree, have the tool render their validated findings as a packet, fix what they found, and hand the packet to the owner. The packet is local and advisory: it tells the owner what to look at, and it approves nothing.

You wrote or helped write this change, so your own opinion of it is not part of the packet. Reviewers start in fresh contexts, the tool checks what they write, and the tool writes the packet. Your part is to run that honestly and to fix real problems.

Arguments: `$ARGUMENTS`

## Rules

- Do the whole procedure in this one turn. This skill's permissions last only for the turn that started it; if you stop to ask or report part-way, the next command will be refused.
- Run each `sdlc` command on its own, as written in the steps: no pipes, no `&&`, no variables for the path. This skill's permission covers that one command shape, and a compound command is refused.
- Never write or edit anything under `.review/` yourself: not a findings document, not the packet. The write permission this skill carries is for the reviewers.
- Never tell a reviewer anything about the change. Its task message is the manifest path and nothing else (plus validation issues on a retry).
- Do not edit project files while reviewers are running, or between the reviewers finishing and the packet being rendered.
- Never edit anything under the project's `openspec/` directory during this skill. An undeclared decision is reported to the owner, not written into `design.md`: declaring it yourself hides exactly what the owner needs to see.
- Fix the code, not the test. Do not weaken, skip or delete a test to make a finding go away. Test files you edit between rounds are listed in the packet.
- If you judge a finding to be wrong, leave it alone. Make no change aimed at silencing it, and say in your report which finding and why you disagree.
- Take the outcome, counts and paths in your report from the packet, not from a reviewer's reply or your own reading.

## Steps

1. **Prepare the bundle.** `--base <ref>` and `--skip-checks` pass through. Without `--full` the reviewers are the decision detector and the conformance reviewer; with `--full`, leave out `--reviewers` so all four run. Run:

   ```
   ${CLAUDE_PLUGIN_ROOT}/scripts/sdlc review prepare --reviewers decision-detector,conformance [--base <ref>] [--skip-checks] [--after <runId>]
   ```

   Give `--after <runId>` on every round after the first, naming the round before it. The command prints the manifest as JSON; note `runId`, `runDir`, `round` and the `reviewers` list.

   If it exits non-zero, do not work around it:
   - "nothing to review": the working tree matches the base. Report that there is nothing to review and that no packet was made, and stop.
   - "fix-round cap reached": go to step 6.
   - anything else: report the message and stop.

2. **Start the reviewers.** For each entry in the manifest's `reviewers`, start a subagent with the Agent tool, all in a single message so they run concurrently:

   - agent type: `sdlc-review:<name>`
   - task message, exactly: `Review the bundle at <runDir>/manifest.json.`
   - run in the foreground: set `run_in_background` to `false` on every call.

   Stay in this turn until every reviewer has returned. Ignore what they reply; their documents are what counts.

3. **Validate, and retry once.** Run:

   ```
   ${CLAUDE_PLUGIN_ROOT}/scripts/sdlc findings validate --run <runDir>
   ```

   For each document whose `result` is `invalid` or `missing`, start that reviewer one more time, in the foreground, with the task message:

   ```
   Review the bundle at <runDir>/manifest.json. Your previous document was rejected. Validation issues:
   <the issues for that reviewer, copied from the report as JSON>
   ```

   Then validate again. Do not retry a second time; a reviewer that still fails is shown as failed in the packet.

4. **Render the packet.** Run:

   ```
   ${CLAUDE_PLUGIN_ROOT}/scripts/sdlc packet render --run <runDir>
   ```

   It prints the packet and writes it to `<runDir>/packet.md` and `.review/packet.md` (with `packet.json` beside each). If it refuses because the working tree changed during the review, start again at step 1 with the same `--after` as this round, without editing anything. Do this once per round. If it refuses a second time for the same reason, something keeps writing to the working tree: do not review again, and go to step 6 with no packet for this round.

5. **Fix, then review again.** Read the packet's **Outcome** line and its **Findings (Important)** section.

   - No important findings: go to step 6.
   - Important findings, and the round is below 3: read each finding's document under `<runDir>/findings/` for its evidence and suggestion, fix the ones you agree with in the project's code, and go back to step 1 with `--after <runId>` of the round you just finished. If you agree with none of them, go to step 6 instead of reviewing again.
   - Important findings in round 3: go to step 6. There is no fourth round, and the tool refuses one.

   Undeclared decisions, failed reviewers and failing checks are not findings to fix in this loop. Leave them for the report.

6. **Report.** Tell the owner, briefly:

   - the packet's **Outcome** line, copied exactly, and the path `.review/packet.md`;
   - how many rounds ran, and what you changed between them;
   - every decision the packet lists as not declared: what it is and where. Say that the owner decides whether it stands and where it is recorded;
   - each important finding still in the final packet, and for any you disagree with, why;
   - if round 3 still has important findings: that the fix-round cap is reached and the change is handed to the owner as it is;
   - if the packet was refused twice in one round because the working tree changed: that no packet was rendered for that round, that the working tree keeps changing during review, and which files the validation report names as changed;
   - anything under **Couldn't verify** that is more than the standing notes (a failed reviewer, a failed collector).

   The packet is for the working tree as it stood when it was rendered. Committing that state unchanged keeps the packet valid for the commit; any later edit needs a new packet.
