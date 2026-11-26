# Reading OpenSpec

OpenSpec is how this project records what a change is meant to do before it is built. The bundle manifest's `openspec` section tells you what exists for this run.

## What the manifest lists

| Manifest field | File | What it is |
|---|---|---|
| `openspec.root` | `openspec/` | The project's OpenSpec directory. Null when the project has none |
| `openspec.change.id` | | The change this branch implements. `openspec.change` is null when the branch matches no active change |
| `openspec.change.proposal` | `changes/<id>/proposal.md` | Why the change exists, what it adds, and what is out of scope |
| `openspec.change.design` | `changes/<id>/design.md` | How it is to be built: the decisions taken, the alternatives rejected, the risks accepted. Optional, so it may be null |
| `openspec.change.tasks` | `changes/<id>/tasks.md` | The implementation steps as a checklist. `- [x]` is done, `- [ ]` is not |
| `openspec.change.specs` | `changes/<id>/specs/<capability>/spec.md` | Delta specs: the requirements this change adds, modifies or removes, one file per capability |
| `openspec.livingSpecs` | `specs/<capability>/spec.md` | Living specs: the requirements already in force before this change |

Any of the change's files can be null or missing. Record what you could not read under `couldNotVerify`.

## Delta specs

A delta spec groups requirements under `## ADDED Requirements`, `## MODIFIED Requirements`, `## REMOVED Requirements` or `## RENAMED Requirements`. Each requirement and scenario looks like this:

```markdown
### Requirement: Records are appended
The store SHALL append one record per call.

#### Scenario: Append one record
- **WHEN** a record is appended
- **THEN** the file grows by one line
```

- The **capability** is the directory name under `specs/` (`record-store` for `specs/record-store/spec.md`).
- The **requirement** name is the text after `### Requirement:`.
- The **scenario** name is the text after `#### Scenario:`.

When you name a scenario in a findings document, use these three names exactly as written. They are checked against the delta specs.

A scenario is the unit of acceptance: the THEN lines are what a test must be able to fail on.

## Living specs

Living specs describe behaviour the project already promises. A change that breaks a living requirement without a delta that modifies or removes it is departing from the spec, whatever its own artifacts say.

## What "declared" means

A design decision is **declared** when one of the change's own artifacts (proposal, design, tasks or delta specs) states the choice itself. It is **undeclared** when the code makes a choice that no artifact states.

Stating a goal is not stating the choice that serves it:

| The artifact says | The code does | Status |
|---|---|---|
| "Add retries to the upload" | Exponential backoff with jitter, capped at 30 seconds | Undeclared: the backoff policy was chosen while building |
| "Retries use exponential backoff with jitter, capped at 30 seconds" | The same | Declared |
| "Store records as JSON Lines" | Writes one JSON object per line | Declared |
| "Persist records" | Adds a SQLite dependency | Undeclared: neither the store nor the dependency was stated |
| Nothing about concurrency | A pool of eight worker goroutines | Undeclared |

To mark a decision declared you must quote the sentence that declares it, from a file under `openspec.change`. Living specs and documents elsewhere in the repository do not count. If you cannot find such a sentence, the decision is undeclared.

When `openspec.change` is null there is nothing that could declare anything, so every decision is undeclared.

Undeclared is not a fault in itself. Many small choices are properly made while building. It means the owner has not seen the choice, which is what the review is for.
