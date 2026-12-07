# The packet in CI

A project can have a [full packet](packet.md#full-packets) posted on every pull request: all four reviewers, verified findings and a proposed tier, as one comment that is replaced on each push. The work is done by a workflow in the platform repository, which the project calls from a workflow of its own.

- [Setting it up](#setting-it-up)
- [What runs](#what-runs)
- [The comment](#the-comment)
- [Reading the data](#reading-the-data)
- [When no packet is produced](#when-no-packet-is-produced)
- [Inputs](#inputs)
- [What the session can and cannot do](#what-the-session-can-and-cannot-do)
- [Releases](#releases)
- [Limits](#limits)

## Setting it up

Three things, once per project.

**1. Store a Claude subscription token as a secret.** On a machine where you are logged in to Claude Code:

```sh
claude setup-token
gh secret set CLAUDE_CODE_OAUTH_TOKEN --repo <owner>/<project>
```

The first command prints a token that is valid for a year. The second prompts for it. GitHub does not show a secret again, so keep your own copy if you will add it to other projects.

**2. Write the caller workflow.** In the project:

```
/sdlc-review:init-project --marketplace-repo <owner>/sdlc-platform --ref v0.4.0 --ci-workflow
```

or with the tool directly, `sdlc init --marketplace-repo <owner>/sdlc-platform --ref v0.4.0 --ci-workflow`. This writes `.github/workflows/sdlc-packet.yml`:

```yaml
name: Review packet

on:
  pull_request:
    types: [opened, synchronize, reopened]

jobs:
  packet:
    permissions:
      contents: read
      pull-requests: write
    uses: <owner>/sdlc-platform/.github/workflows/packet.yml@v0.4.0
    with:
      platform-repository: <owner>/sdlc-platform
      platform-ref: v0.4.0
    secrets:
      CLAUDE_CODE_OAUTH_TOKEN: ${{ secrets.CLAUDE_CODE_OAUTH_TOKEN }}
```

The flag needs both a repository and a ref, because the workflow calls the platform at a fixed version. Without the flag nothing is written under `.github/`, and a file already at that path is never replaced.

The ref appears twice, and the two must be the same. A called workflow cannot see which ref it was called at, so the caller tells it which version of the plugin to run.

**3. Commit the file and open a pull request.** Read it first: a workflow runs with the repository's secrets.

To stop, delete the file.

## What runs

One job, in this order:

| Step | What it does | Holds the Claude token |
|---|---|---|
| Check out | The pull request's head commit with its history, into `project/`. The platform at the given ref, into `platform/` beside it | No |
| Install | Go, Node, and Claude Code and the OpenSpec CLI at the versions the workflow names | No |
| Project setup | The caller's `setup` script, if it gave one | No |
| Prepare the review | `sdlc review prepare --full --base origin/<base branch>`. This runs the project's build, test and lint commands | No |
| Review | `claude -p "/sdlc-review:packet --run <dir> --no-fix"`: four reviewers, then the verifier if there is an important finding, then `sdlc packet render` | **Yes** |
| Check the project | Fails if any project file differs from the commit that was checked out, or any file in the platform checkout changed | No |
| Render again | Fails if a file the tool prepared for the run changed. Then the tool validates the reviewers' and the verifier's documents again and renders the packet again, replacing whatever the session left | No |
| Post | `sdlc packet comment` writes the body; `scripts/post-comment` creates the comment or replaces it | No |
| Keep the run | Uploads the run directory as a workflow artifact | No |

A newer push to the same pull request cancels a run still in progress. Pull requests from forks are skipped.

The job succeeds when a packet was posted, whatever the packet says. A high tier, a failing test or a confirmed finding does not fail the job. Nothing gates a merge yet.

## The comment

```markdown
<!-- sdlc-review:packet -->
Review packet for commit `3f2a91c` · sdlc-review 0.4.0 (9d41e07)

## Review packet — add-count (full)

**Proposed tier:** medium — 1 undeclared decision

**Outcome:** needs attention — 1 undeclared decision

...the rest of the packet, as packet.md has it...

<!-- sdlc-review:packet-data
{"schemaVersion":1,"kind":"packet","plugin":{"version":"0.4.0","commit":"9d41e07..."},"headCommit":"3f2a91c...", ...}
-->
```

The first line marks the comment as this tool's. The workflow finds the comment to replace by it, among comments written by `github-actions[bot]`. The second line names the commit the packet is for and the plugin that produced it.

A pull request has one packet comment. After a push it is for the new head commit; the packet for the earlier commit is in that workflow run's artifacts (`sdlc-review-run-<sha>-<attempt>`), and in the comment's edit history.

The body is at most 60,000 bytes. A longer packet is cut at the end of a line, with a note saying so. The data block is never cut.

## Reading the data

The block at the end is one JSON object on one line, inside an HTML comment, so it does not render. Nothing a reviewer wrote can end the comment early or pass for a second block: `<`, `>` and `&` are written as `\u` escapes in the data, and `<!--` in the packet's text is written as `&lt;!--`.

| Field | Meaning |
|---|---|
| `schemaVersion` | `1` |
| `kind` | `packet`, `failure` or `nothing-to-review` |
| `plugin` | `version`, and `commit`: the platform commit the plugin was run from |
| `headCommit`, `reviewedTree`, `base`, `change` | What was reviewed, against what, and the OpenSpec change (absent when there is none) |
| `full`, `proposedTier`, `tierConditions` | The tier and every condition of [the rule](packet.md#the-tier-rule) that matched |
| `outcome`, `reasons`, `reviewers` | As in `packet.json` |
| `decisions` | Each decision: `id`, `what`, `location`, `declared`, `reversible` |
| `findings` | Each important finding: `reviewer`, `id`, `category`, `claim`, `location`, `verification`, and `verifierReason` when the verifier gave a verdict |
| `nits`, `conformance`, `blastRadius`, `checks`, `verifier` | Counts and check results |
| `costUsd`, `durationMs` | What Claude Code reported for the review session, at list prices |
| `step`, `reason` | For `failure`: what failed |

It leaves out evidence quotes and suggestions; those are in the artifact.

To read the packet data of a pull request:

```sh
gh api repos/<owner>/<project>/issues/<number>/comments --paginate \
  --jq '.[] | select(.body | startswith("<!-- sdlc-review:packet -->")) | .body' \
  | sed -n '/^<!-- sdlc-review:packet-data$/{n;p;}' | jq '{proposedTier, tierConditions, outcome}'
```

## When no packet is produced

The comment is replaced with one that says so, names the step that failed and links to the workflow run, and the job fails:

```markdown
<!-- sdlc-review:packet -->
**No review packet for commit `3f2a91c`.** · sdlc-review 0.4.0 (9d41e07)

The step that failed: the review session. The review session reached its spending limit of $10. See https://github.com/<owner>/<project>/actions/runs/<id>

A packet shown here earlier was for an older commit and does not describe this one.
```

A packet for an older commit is never left in place as if it were current. The steps that can be named are setting up the runner, preparing the review, the review session, checking that the project is unchanged, rendering the packet, and posting the packet.

A run cancelled by a newer push posts nothing; the newer run writes the comment.

If the packet was posted and a later step fails, such as keeping the run as an artifact, the job fails and the packet stays: it describes the commit.

If the head commit has no differences from the base, the comment says there is nothing to review and the job succeeds.

## Inputs

| Input | Default | Meaning |
|---|---|---|
| `platform-ref` | required | The platform ref to run the plugin from. The same as in `uses:` |
| `platform-repository` | `rfbigelow/sdlc-platform` | The platform repository |
| `max-budget-usd` | `10` | The most the review session may spend, at list prices |
| `timeout-minutes` | `45` | The longest the review session may run. At most 100 |
| `setup` | none | A shell script run in the project before the review, for what its checks need |
| `go-version` | `stable` | The Go version to install |
| `claude-code-version` | `2.1.337` | The Claude Code version to install |
| `openspec-version` | `2.1.1` | The OpenSpec CLI version to install |

The workflow installs Go only. A project whose build, test or lint commands need another toolchain can install it in `setup` if that is a matter of a few commands; otherwise its checks fail and the packet says so.

## What the session can and cannot do

The Claude token is in the environment of one step. That step runs a session whose only permissions are the packet skill's: run the `sdlc` tool, start the reviewers and the verifier, and write under `.review/`. A headless session refuses anything else instead of asking.

- **It cannot edit the project.** `--no-fix` tells it not to, the permissions prevent it, and the next step fails the job if any project file changed.
- **It loads nothing from the project.** The session is started with `--setting-sources user`, so the project's `.claude/settings.json`, its hooks and its `CLAUDE.md` are not read. The reviewers and the verifier do not read `CLAUDE.md` either.
- **It does not write the packet that is posted.** The session can write under `.review/`, because that is where reviewers put their documents. So after it ends, a step with no model and no token checks that the files the tool prepared are byte for byte as they were, validates the documents again and renders the packet again. What is posted is that render. A session misled by text in a pull request could still write a findings or verdict document, which is what a misled reviewer could do anyway; every citation in one is checked against the files.
- **Project code does not run in that step.** The project's build, test and lint commands run earlier, in a step that has no secret. The checkout keeps no credentials.

What this does not cover: both steps are in one job and share its filesystem. The plugin is checked out beside the project, not inside it, and the fingerprint check notices changes inside the project, but code run by the project's checks could in principle leave something elsewhere on the runner for the later step.

## Releases

A release of the platform is a git tag `v<version>`, where the version is the one in the plugin's `plugin.json` at that commit. Tags are not moved, and there is no `v0` that follows the latest release: a project's pin changes only when the project changes it.

`scripts/check-release-tag <tag>`, at the top of the platform repository, fails when a tag and the plugin version at its commit differ.

## Limits

- **Cost.** Every pull request push starts four model sessions on your subscription, one on Opus, and a fifth on Opus when there is an important finding. CI and your own sessions draw on the same subscription.
- **Decisions declared late are not detected.** See [packet.md](packet.md#full-packets).
- **No fix loop.** The CI session reviews; it does not fix.
- **Same-repository pull requests only.**
- **The token lasts a year.** When it expires the review step fails and the comment says so. Run `claude setup-token` again and replace the secret.
- **The workflow file is tested as text.** Tests check the properties above by reading `packet.yml`; only a real pull request exercises it.
