# Personal AI SDLC Platform — Review System Design

Nov 23, 2026 · Robert

## Summary and goals

Agents review every change and produce a one-screen review packet; I approve decisions and blast radius, not lines of code. The system starts with my approval on every PR and earns autonomy category by category, on evidence.

Goals:

- Stop reading or skimming every generated diff, without losing control of design decisions.
- Surface every design decision made during implementation, so none ships unreviewed.
- Keep my understanding of each codebase current through deliberate exploration sessions, not diff reading.
- Build a record of agent tier predictions versus my judgment, so low-risk categories can graduate to auto-merge.

Non-goals for this phase: the Plan and Maintain stages, multi-person workflows, and a hosted service. Everything runs on GitHub, Claude Code and my Max subscription.

## Context

The framework is Anthropic's [AI-native SDLC playbook](https://claude.com/resources/articles/the-ai-native-sdlc-playbook) (Aug 2026). Its core claim: once agents write code fast, the bottleneck moves to plan, review and deploy, which still run at human speed. Each stage commits an artifact the next stage reads, and human attention moves to the gates.

Current state:

- **Harness:** Claude Code, in auto mode, with me in the loop.
- **Plan, Design, Build:** covered by OpenSpec (proposal, spec deltas, design.md, tasks.md).
- **Review:** the gap. I read or skim nearly all generated code, which does not scale.
- **Test, Deploy, Maintain:** mostly ad hoc today.

Constraints:

- Solo developer: no second human for separation of duties.
- Claude Max 5x: the managed Code Review product is Team/Enterprise only, so review runs on local `/code-review`-style commands and `claude-code-action` in CI.
- GitHub for repos and CI; a personal GCP account is available but not needed for this phase.
- GitHub does not let a PR author approve their own PR.

## Design principles

1. **Agents gate correctness and conformance; I gate decisions and blast radius.** Understanding comes from exploration sessions, not from reading diffs.
2. **Undeclared decisions are the primary escalation trigger.** A design choice in the diff that is not in the spec, design or plan always reaches me.
3. **Earn autonomy with evidence.** Start with my approval on every PR; categories graduate to auto-merge only on data, and drop back on a revert or a miss.
4. **Facts from scripts, judgment from agents.** File lists, protected paths, dependencies and test results are computed, never generated.
5. **Everything traces to evidence.** The synthesizer ranks and dedupes findings but never invents them; every claim links to code, a spec scenario or tool output.
6. **The author never grades its own work.** Reviewers run in fresh contexts, without the build session's transcript.
7. **Lean by default.** Add a reviewer or a rule only when verdicts show the current set is missing something.

## Architecture overview

```
Spec review (OpenSpec)            ← HUMAN GATE: I approve decisions upfront
        │
Build session + local /packet     (advisory: decision detector, conformance)
        │
┌─ CI: /packet --full (authoritative) ──────────────────────────────┐
│  Collectors → Specialists → Verifier → Synthesizer                │
│  (scripted)   (4 core +     (refutes    (writes packet,           │
│                routed)       findings)   proposes tier)           │
└───────────────────────────────────────────────────────────────────┘
        │
Review packet + proposed tier
        │
My verdict                        ← HUMAN GATE: /approve, /approve deeper, /changes, /missed
        │          └──→ Tier ratchet: verdicts promote/demote categories; /missed → evals
Merge (status check bound to head SHA)
```

I touch the flow twice: approving the spec before build and giving a verdict on the packet before merge. Everything between is agents and scripts, and my verdicts tune which categories still need me.

## Review packet

The packet lets me make one call in about two minutes: approve, look deeper, or send back. It is posted on the PR, fits one screen, and states "None" for empty sections rather than omitting them.

| Section | Content | Produced by |
| --- | --- | --- |
| Header | Proposed tier and reason, OpenSpec change, one-line summary | Synthesizer |
| Decisions detected | Each decision: what, where, declared upstream or not, reversible, alternatives | Decision detector |
| Conformance | Tasks done or deferred, spec scenarios mapped to tests, plan drift | Conformance reviewer |
| Blast radius | Files touched, protected-path hits, public API changes, dependency diff, schema/config changes | Collector scripts |
| Findings | Important findings only, each marked confirmed or not; nits as a count | Specialists + verifier |
| Evidence | Build, test, lint results; test-count change; tests edited during a fix; verifier verdict | Collector scripts |
| Reading guide | One to three hunks to read, with a reason each | Synthesizer |
| Couldn't verify | Where the review's confidence ends | Synthesizer |

Template:

```markdown
## Review packet — <change-id>
**Proposed tier:** medium — adds a dependency not in design.md
**Implements:** openspec/changes/<change-id> · **Summary:** <one sentence>

### Decisions detected
| Decision | Where | Declared? | Reversible? | Alternatives |
|---|---|---|---|---|
| Uses errgroup for fan-out | runner.go:42 | No | Yes | WaitGroup + chan |

### Conformance
Tasks: 7/7 · Scenarios: 4/4 mapped · Plan drift: None

### Blast radius
Files: 6 · Protected paths: None · Public API: +1 func · Deps: +1

### Findings (Important)
1. [confirmed] Context not propagated to retry loop — retry.go:88
Nits: 3

### Evidence
build ✓ · test ✓ (142 → 149) · lint ✓ · tests edited during fix: no · verifier: pass

### Reading guide
1. runner.go:30-70 — the undeclared concurrency decision

### Couldn't verify
- Behavior under real GCP API rate limiting

### Verdict
/approve · /approve deeper · /changes <reason> · /missed <what>
```

Verdict commands:

- `/approve` — the packet was enough.
- `/approve deeper` — I needed to read code. The key signal that a category is not ready to graduate.
- `/changes <reason>` — send it back.
- `/missed <what>` — the packet failed to surface something; becomes an eval case.

The packet embeds a hidden JSON block (tier, decisions, verdict), so PR history is the dataset, harvested later with `gh api`.

## Reviewer pipeline

The packet sits on four layers: scripts collect facts, specialists find issues, a verifier tries to refute them, and a synthesizer writes the packet. Specialists emit findings in a shared schema (location, claim, evidence, severity, confidence).

| Reviewer | When it runs | Model | Job |
| --- | --- | --- | --- |
| Decision detector | Always | Opus | Finds design decisions in the diff not declared in the spec, design.md or tasks.md |
| Spec conformance | Always | Sonnet | Task completion, scenario-to-test mapping, test quality, plan drift |
| Correctness | Always | Sonnet | Logic errors, edge cases, error handling, resource and context leaks |
| Security | Always | Sonnet | Input handling, secrets, authn/authz, blast-radius surfaces |
| Concurrency | Routed: goroutines, channels, locks, async | Sonnet | Races, deadlocks, cancellation |
| Performance | Routed: hot paths, queries, Unity update loops | Sonnet | Allocation, complexity, query patterns |
| API compatibility | Routed: public interfaces, formats, packages | Sonnet | Breaking changes, serialization |
| Infra | Routed: Terraform, GCP config, CI workflows | Sonnet | Resource and permission changes |
| Verifier | Always, on Important findings | Opus | Tries to disprove each finding; unrefuted ones are marked confirmed |
| Synthesizer | Always, last | Sonnet | Dedupes, ranks, proposes the tier, writes the packet; invents nothing |

Routing starts as path globs and content triggers. Later, the decision detector can request a specialist. A new routed specialist is added only when `/approve deeper` or `/missed` verdicts show a gap; Anthropic's guidance on [folding subagents into the main loop](https://claude.com/resources/articles/building-agents-when-to-fold-subagents-into-your-main-agent-loop) argues against splitting reviewers that see the same inputs.

## Local and CI runs

One `/packet` pipeline, defined once in the platform plugin, runs from two entry points. Only the scope differs.

| | Local `/packet` | CI `/packet --full` |
| --- | --- | --- |
| Runs | Collectors, decision detector, conformance | All reviewers, verifier, tier proposal |
| Status | Advisory | Authoritative; my verdict attaches to it |
| Output | Gitignored `.review/` folder | PR comment with hidden JSON |
| Trigger | Part of "done" in CLAUDE.md; pre-push check that a packet exists for HEAD | Every PR push |
| Fix loop | Capped at 2 rounds, then hand to me | Round cap to be set (see Open questions) |

Local runs still spawn fresh-context subagents; the build session never reviews itself. CI recomputes from scratch, and a local/CI discrepancy is logged as evaluation data for the local path.

**Decision laundering.** When the local loop finds an undeclared decision, the agent may record it in design.md. CI must not then treat it as approved. Any OpenSpec artifact modified on the branch after tasks.md was approved marks its decisions as *late-declared*, and they stay flagged in the packet.

## Human gate and risk tiers

I approve every PR at first, reading the packet rather than the diff. Tiers are proposed by agents in shadow and become real one category at a time.

**Phase 1 — approve everything, tiers in shadow.** Every packet carries a proposed tier. My verdict (`/approve` vs `/approve deeper`) is the label that tests the prediction.

**Phase 2 — promote with evidence.** A category of change (for example docs, tests only, dependency patch bumps, no-behavior refactors in one project) graduates to auto-merge when:

- the agent's "low" calls matched my "packet was enough" verdict over 10–20 PRs in that category, and
- none of those PRs was reverted or hid a decision I wanted to see.

Auto-merged PRs still produce a packet, collected in a feed I can skim later.

**The ratchet runs both ways.** A revert, an escaped bug or a `/missed` verdict in a graduated category returns it to needing approval.

**Never-graduate surfaces** always need me, whatever the evidence: secrets and credentials, CI workflow files, infrastructure that touches real GCP resources, and anything published (packages, game builds). Each project declares its own list.

**GitHub mechanics.** Because an author cannot approve their own PR, my approval is a required status check. A small workflow sets it when I comment `/approve`, bound to the head SHA; a new push clears it.

## Repository layout

One platform repo is both the Claude Code plugin and its own marketplace, and it hosts the reusable CI workflows. Each project keeps a thin footprint and pins a platform version, so a reviewer change never alters every project at once.

Platform repo (layout to confirm against current plugin docs):

```
sdlc-platform/
├── .claude-plugin/
│   ├── plugin.json            # the plugin
│   └── marketplace.json       # makes the repo installable as a marketplace
├── commands/                  # /packet, /explore, /init-project
├── agents/                    # decision-detector, conformance, correctness,
│                              #   security, verifier, synthesizer, routed specialists
├── skills/                    # base review policy, findings schema, OpenSpec reading
├── hooks/                     # protected-path guards, test-edit block during fixes
├── scripts/                   # collectors: diff facts, protected paths, deps, openspec
├── .github/workflows/
│   ├── packet.yml             # reusable: PR → /packet --full → comment
│   └── gate.yml               # reusable: /approve → status check on head SHA
├── templates/                 # CLAUDE.md, REVIEW.md, caller workflows
└── evals/                     # test cases for the review system itself
```

Per-project footprint, scaffolded by `/init-project`:

| File | Purpose |
| --- | --- |
| `openspec/` | Specs and changes, next to the code they describe |
| `CLAUDE.md` | Project conventions, commands, recurring mistakes |
| `REVIEW.md` | Project overrides on the plugin's base review policy |
| `.claude/settings.json` | Enables the plugin; project hooks and permissions |
| Protected-paths list | The project's never-graduate surfaces |
| Two caller workflows | Call `packet.yml` and `gate.yml` at a pinned version |

## OpenSpec integration

OpenSpec is an upstream dependency, consumed and never forked. Structure comes through its CLI; content comes from its files.

- **Structure via the CLI.** Collectors use OpenSpec's own commands to list changes, show a change as JSON and validate it strictly, so format knowledge stays inside OpenSpec. A failed validation is a collector finding. Exact commands and flags to confirm against the installed version.
- **Content via the files.** The decision detector and conformance reviewer read `proposal.md`, `design.md`, `tasks.md`, the spec deltas and the living specs under `openspec/specs/`. A plugin skill teaches agents how to read them.
- **PR-to-change link.** A convention (branch name or PR trailer) names the change ID; a collector resolves it to the change folder.
- **PRs without a change.** With no OpenSpec change, every decision in the diff counts as undeclared. Skipping the spec is self-penalizing.
- **Late-declared detection.** A git query over the change folder finds artifacts modified after the commit that approved `tasks.md`. This needs that approval to be a recorded event.
- **Archiving.** OpenSpec's archive step merges deltas into the living specs. One owner must run it so the living specs never drift from main.

Appendix: role mapping

| Playbook artifact | OpenSpec artifact |
| --- | --- |
| `intent.md` | `proposal.md` |
| `spec.md` | Spec deltas + `design.md` |
| `plan.md` | `tasks.md` |
| (none) | Living specs in `openspec/specs/` — the stable baseline review checks against |

## Rollout plan

Build the packet first, because I read it on every PR from day one; tier automation comes last, once there is data. Pilot on one project before onboarding others.

1. **Skeleton.** Platform repo with plugin and marketplace manifests; `/init-project` scaffolding; install in one pilot project.
2. **Collectors.** Scripts for diff facts, protected paths, dependency diff, test/lint results and OpenSpec validation.
3. **Core reviewers.** Decision detector and conformance first, then correctness and security; shared findings schema.
4. **Local `/packet`.** Advisory run with the 2-round cap; add the "done" rule to the pilot's CLAUDE.md.
5. **CI packet.** Reusable `packet.yml` with the verifier and synthesizer; confirm subscription auth for `claude-code-action`.
6. **Gate.** Reusable `gate.yml`: verdict commands, SHA-bound status check, branch protection on the pilot.
7. **Phase 1 operation.** Approve everything; collect verdicts and shadow tiers.
8. **Learning loop.** Harvest verdicts from PR history; turn `/missed` cases into evals; promote the first category when the evidence criteria are met.
9. **Onboard more projects** at a pinned platform version.

## Open questions

- [ ] **REVIEW.md and specialist prompts.** Base policy content, severity definitions, nit cap; prompts for the decision detector and conformance reviewer first.
- [ ] **Contracts layer.** Whether specs carry preconditions, postconditions and invariants, and whether that lives in OpenSpec's existing artifacts or a custom schema.
- [ ] **CI fix loop.** Who addresses findings in CI, and the round cap.
- [ ] **Learning loop.** How `/missed` verdicts become evals; which few metrics to track (revert rate, finding precision).
- [ ] **Plugin packaging.** One `sdlc-platform` plugin, or the review system as its own plugin so later plan or maintain plugins can version independently.
- [ ] **CI auth.** Confirm `claude-code-action` can run on the Max subscription token rather than a metered API key.
- [ ] **Plugin loading in CI.** Action-native plugin support versus checking out the platform repo.
- [ ] **tasks.md approval event.** What marks approval: a labelled commit or an approval comment on a spec PR.
- [ ] **Archive owner.** Post-merge workflow opening an archive PR, or a final step before merge.
- [ ] **Never-graduate lists.** The concrete list for each pilot project.
- [ ] **Exploration sessions.** Trigger (N merged PRs per area) and the artifact each session leaves behind.

## References

- [The AI-native SDLC playbook](https://claude.com/resources/articles/the-ai-native-sdlc-playbook) — Anthropic Applied AI, Aug 2026
- [How Anthropic secures its AI-native SDLC](https://claude.com/blog/how-anthropic-secures-its-ai-native-software-development-lifecycle)
- [Building agents: when to fold subagents into your main agent loop](https://claude.com/resources/articles/building-agents-when-to-fold-subagents-into-your-main-agent-loop)
- [How the Claude Code team does code review — summary](https://explainx.ai/blog/claude-code-team-code-review-process-ai-reviewer-risk-tiers-reverts-down-40-percent-2026)
- [Claude Code team review: pre-PR checks, round limit, risk tiers — summary](https://www.besthub.dev/articles/how-claude-code-team-runs-code-review-pre-pr-checks-3-round-limit-risk-based-human-approval-5dee45765b22)
