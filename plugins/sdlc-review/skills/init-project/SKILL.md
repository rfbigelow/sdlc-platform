---
name: init-project
description: Scaffold the sdlc-review footprint in the current project (plugin settings, .sdlc/config.json, REVIEW.md, .gitignore entry). Run once per project.
argument-hint: "[--marketplace-dir <path> | --marketplace-repo <owner/repo> [--ref <tag>]] [--scope project|local]"
disable-model-invocation: true
allowed-tools: Bash(${CLAUDE_PLUGIN_ROOT}/scripts/sdlc *)
---

# Initialise a project for sdlc-review

Scaffold this project's review footprint with the plugin's `sdlc` tool. The tool does all the writing; do not create or edit the footprint files yourself.

Arguments from the user: `$ARGUMENTS`

## Steps

1. **Work out the marketplace source.** The tool needs exactly one of:
   - `--marketplace-repo <owner/repo>`, optionally with `--ref <tag>`, for a marketplace published on GitHub. Use `--scope project` so the settings are committed.
   - `--marketplace-dir <path>` for a local checkout of the platform repo. This always writes local settings: the tool refuses `--scope project` here, because an absolute path on one machine must not be committed.

   If the arguments do not say which, ask the user. Do not guess a repository name.

2. **Dry run.** Run:

   ```
   ${CLAUDE_PLUGIN_ROOT}/scripts/sdlc init --dry-run <source flags>
   ```

   Show the user the planned action for each file (`created`, `updated`, `unchanged`, `skipped`) and every entry in `notes`. If the command exits with a usage error, fix the flags and retry.

3. **Confirm, then apply.** Ask the user to confirm. On yes, run the same command without `--dry-run`.

4. **Report.** Tell the user:
   - what was written;
   - each entry in `notes`, since those are things they still have to fill in by hand (check commands, test patterns, protected paths, a missing OpenSpec root);
   - about installing, only what applies. You are running from the installed plugin, so never tell the user to install it on this machine.
     - At local scope, say nothing about installing: local settings are not shared, and the plugin is already installed here.
     - At project scope, the settings are committed. Say that other machines and clones of the project need the commands in `installCommands` once, because enabling a plugin in settings does not install it.

## Rules

- If any file is reported as `skipped`, the tool exits non-zero. Report the reason exactly and stop; do not repair the file yourself.
- Never overwrite `.sdlc/config.json` or `REVIEW.md`. The tool leaves existing ones alone, and so should you.
- Do not run `openspec init`. If the report says OpenSpec is missing, say so and leave the decision to the user.
