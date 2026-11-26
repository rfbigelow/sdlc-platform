---
name: review
description: Run the sdlc-review core reviewers (decision detector, conformance, correctness, security) on the current change and report their validated findings.
argument-hint: "[reviewers...] [--base <ref>] [--skip-checks]"
disable-model-invocation: true
allowed-tools: Agent, Bash(${CLAUDE_PLUGIN_ROOT}/scripts/sdlc *), Write(.review/**), Edit(.review/**)
---

# Review the current change

Run independent reviewers over the working tree and report what they found. You are the runner, not a reviewer: you start the reviewers, check their output with the tool, and report it. You wrote or helped write the code under review, so your opinion of it is not part of this.

Arguments: `$ARGUMENTS`

## Rules

- Never write, edit or complete a findings document, and never write anything under `.review/` yourself. The write permission this skill carries is for the reviewers.
- Never tell a reviewer anything about the change. Its task message is the manifest path and nothing else (plus validation issues on a retry).
- Take every count, path and decision in your report from the `findings validate` output, not from a reviewer's reply or your own reading.
- Do not fix anything the reviewers find, and do not edit project files while the review is running.

## Steps

1. **Prepare the bundle.** Sort the arguments: reviewer names (`decision-detector`, `conformance`, `correctness`, `security`) go into `--reviewers` as a comma-separated list; `--base <ref>` and `--skip-checks` pass through. With no reviewer names, omit `--reviewers` so all four run. Run:

   ```
   ${CLAUDE_PLUGIN_ROOT}/scripts/sdlc review prepare [--reviewers <a,b>] [--base <ref>] [--skip-checks]
   ```

   It prints the manifest as JSON. Note `runDir` and the `reviewers` list. If it exits non-zero, report its message and stop: exit 1 with "nothing to review" means the working tree matches the base, and exit 2 means an argument was wrong.

2. **Start the reviewers.** For each entry in the manifest's `reviewers`, start a subagent with the Agent tool, all in a single message so they run concurrently:

   - agent type: `sdlc-review:<name>`
   - task message, exactly: `Review the bundle at <runDir>/manifest.json.`
   - run in the foreground: set `run_in_background` to `false` on every call. This skill's permissions last only for the current turn, so a reviewer left in the background finishes after they are gone.

   Stay in this turn until every reviewer has returned. Ignore what they reply; their documents are what counts.

3. **Validate.** Run:

   ```
   ${CLAUDE_PLUGIN_ROOT}/scripts/sdlc findings validate --run <runDir>
   ```

   It prints a report with one entry per reviewer under `documents`, each with `result` (`valid`, `invalid` or `missing`) and `issues`, plus `workingTreeUnchanged` and `workingTreeChanges`.

4. **Retry once.** For each document that is `invalid` or `missing`, start that reviewer one more time, in the foreground as before, with the task message:

   ```
   Review the bundle at <runDir>/manifest.json. Your previous document was rejected. Validation issues:
   <the issues for that reviewer, copied from the report as JSON>
   ```

   Then run the validate command again. Do not retry a second time.

5. **Report.** From the final validation report, tell the user:

   - the run directory;
   - one line per reviewer: its result, and for a valid document its `important` and `nits` counts (and `nitsOmitted` when not zero), or its `status` and `reason` when it is `not-applicable`. Note which reviewers needed the retry;
   - every decision with `declared: "undeclared"`: what it is and its location;
   - the conformance reviewer's scenario counts, when present;
   - each `important` finding: reviewer, claim and location;
   - for a reviewer still `invalid` or `missing` after the retry: say it **failed**, list its issues, and present none of its findings as results;
   - if `workingTreeUnchanged` is false: say the run is **invalid** because the project changed during the review, and list `workingTreeChanges`.

   Keep it short. The findings documents under `<runDir>/findings/` hold the detail, and `.review/latest.json` is a copy of this report.
