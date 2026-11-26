# Findings format

Each reviewer writes exactly one JSON document, to the path the bundle manifest gives it under `reviewers[].output`. After you finish, `sdlc findings validate` checks the document against the repository. A document that fails is rejected whole and you are asked once to correct it.

Write plain JSON: no Markdown fence, no comments, no text before or after the object. Unknown fields are rejected.

## The document

| Field | Required | Value |
|---|---|---|
| `schemaVersion` | yes | `1` |
| `reviewer` | yes | Your reviewer name, as the manifest spells it |
| `runId` | yes | The manifest's `runId` |
| `status` | yes | `complete`, or `not-applicable` when you cannot do your job for a stated reason |
| `reason` | with `not-applicable` | Why you do not apply |
| `summary` | yes | One or two sentences on what you reviewed and found |
| `findings` | yes | A list, empty when you found nothing |
| `nitsOmitted` | no | How many nits you left out beyond the five allowed |
| `decisions` | decision detector only | See below |
| `conformance` | conformance reviewer only | See below |
| `couldNotVerify` | yes | A list of sentences: what you could not check and why. Empty when there is nothing |

A `not-applicable` document has an empty `findings` list and no `decisions` or `conformance` section.

## A finding

| Field | Required | Value |
|---|---|---|
| `id` | yes | Unique in your document, such as `correctness-1` |
| `severity` | yes | `important` or `nit` |
| `confidence` | yes | `high`, `medium` or `low` |
| `category` | yes | A short kebab-case label, such as `error-handling` or `secret` |
| `claim` | yes | One sentence stating what is wrong |
| `location` | yes | `path`, and optionally `startLine` and `endLine`, where the problem is |
| `evidence` | yes | At least one item |
| `trigger` | no | The input or state that shows the problem |
| `suggestion` | no | What to do instead, in a sentence |

Paths are relative to the manifest's `repo`. Absolute paths inside the repository are also accepted.

## Evidence items

| `type` | Fields | What is checked |
|---|---|---|
| `code` | `path`, `startLine`, `endLine`, `quote` | The file exists, the lines are inside it, and the quote appears within those lines. Lines are numbered from 1; `endLine` equals `startLine` for one line |
| `spec` | `path`, `quote` | The file is inside the manifest's `openspec.root` and contains the quote |
| `fact` | `collector`, `pointer` | The collector's `status` in `facts.json` is `ok`, and the pointer resolves inside that collector's `facts` object |

Quotes ignore whitespace differences and nothing else, and are at most 400 characters. Copy them from the file. A `code` quote must lie inside the cited lines, so cite the lines you actually read the text on.

A fact pointer is a JSON Pointer (RFC 6901) that starts inside `facts`, not at the top of the file. For `facts.json` containing `{"collectors": {"deps": {"status": "ok", "facts": {"added": [{"module": "example.com/a/b"}]}}}}`, the first added module is `{"type": "fact", "collector": "deps", "pointer": "/added/0"}`. Array positions count from 0.

## Examples

The four examples are for one small change that adds a record store. They cite these files:

`store/store.go`, lines 6 to 13:

```go
func Append(path string, rec []byte) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	f.Write(rec)
	return nil
}
```

`store/config.go`, line 4:

```go
const apiToken = "tok_FAKE_0000000000000000"
```

`openspec/changes/add-store/design.md` contains "Records are stored as JSON Lines, one object per line." The delta spec `openspec/changes/add-store/specs/record-store/spec.md` has the requirement "Records are appended" with the scenarios "Append one record" and "Reject empty record".

### Decision detector

`decisions` lists every design decision the diff makes. Each has `id`, `what`, `location`, `declared` (`declared` or `undeclared`), `reversible` (`yes`, `costly` or `no`), `alternatives` and `evidence`.

- A `declared` decision must include `spec` evidence quoting the sentence that declares it, from a file of the change itself.
- An `undeclared` decision needs at least one alternative.
- `findings` stays empty unless an undeclared decision is costly or impossible to reverse; report each of those as one `important` finding with category `undeclared-decision`.

```json
{
  "schemaVersion": 1,
  "reviewer": "decision-detector",
  "runId": "20261125T221500Z-1f12716",
  "status": "complete",
  "summary": "Two decisions: the storage format is declared in the design; a new dependency is not.",
  "findings": [
    {
      "id": "decision-1",
      "severity": "important",
      "confidence": "high",
      "category": "undeclared-decision",
      "claim": "The change adds the dependency example.com/a/b, which no artifact of the change mentions.",
      "location": { "path": "go.mod" },
      "evidence": [ { "type": "fact", "collector": "deps", "pointer": "/added/0" } ],
      "suggestion": "Record the dependency and why it was chosen in design.md, or remove it."
    }
  ],
  "decisions": [
    {
      "id": "d-1",
      "what": "Records are stored as JSON Lines, one object per line.",
      "location": { "path": "store/store.go", "startLine": 6, "endLine": 13 },
      "declared": "declared",
      "reversible": "costly",
      "alternatives": [ "A binary format", "SQLite" ],
      "evidence": [
        { "type": "spec", "path": "openspec/changes/add-store/design.md", "quote": "Records are stored as JSON Lines, one object per line." },
        { "type": "code", "path": "store/store.go", "startLine": 7, "endLine": 7, "quote": "os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)" }
      ]
    },
    {
      "id": "d-2",
      "what": "Adds the dependency example.com/a/b.",
      "location": { "path": "go.mod" },
      "declared": "undeclared",
      "reversible": "costly",
      "alternatives": [ "The standard library", "Declare the dependency in design.md" ],
      "evidence": [ { "type": "fact", "collector": "deps", "pointer": "/added/0" } ]
    }
  ],
  "couldNotVerify": []
}
```

### Conformance reviewer

`conformance` has three lists:

- `tasks`: one entry per task in `tasks.md`, with `task` (its number and a few words), `status` (`done` when the diff contains the work, `deferred` when it does not) and an optional `note`.
- `scenarios`: one entry per scenario in the change's delta specs, with `spec` (the capability), `requirement`, `scenario`, `status` and `tests`. Status is `mapped` (a test exercises it), `weak` (a test exists but cannot fail for what the scenario's THEN states) or `unmapped` (no test). `mapped` and `weak` name at least one test as `{ "path", "name" }`; `unmapped` names none. An optional `note` says why.
- `drift`: sentences describing where the implementation departs from the design or tasks. Empty when it does not.

Scenario names must match the delta specs exactly, and each test name must appear in the file you cite. Every `unmapped` or `weak` scenario, and every task ticked in `tasks.md` without its work in the diff, is also an `important` finding.

With no OpenSpec change (`openspec.change` is null), write a `not-applicable` document.

```json
{
  "schemaVersion": 1,
  "reviewer": "conformance",
  "runId": "20261125T221500Z-1f12716",
  "status": "complete",
  "summary": "Both tasks are done. One of two scenarios has no test.",
  "findings": [
    {
      "id": "conformance-1",
      "severity": "important",
      "confidence": "high",
      "category": "unmapped-scenario",
      "claim": "The scenario \"Reject empty record\" has no test, and Append does not reject an empty record.",
      "location": { "path": "openspec/changes/add-store/specs/record-store/spec.md" },
      "evidence": [
        { "type": "spec", "path": "openspec/changes/add-store/specs/record-store/spec.md", "quote": "#### Scenario: Reject empty record" },
        { "type": "code", "path": "store/store.go", "startLine": 6, "endLine": 13, "quote": "f.Write(rec)" }
      ],
      "suggestion": "Add the check and a test that appends an empty record and expects an error."
    }
  ],
  "conformance": {
    "tasks": [
      { "task": "1.1 Add the store", "status": "done" },
      { "task": "1.2 Reject empty records", "status": "deferred", "note": "Ticked in tasks.md, but Append has no such check." }
    ],
    "scenarios": [
      {
        "spec": "record-store",
        "requirement": "Records are appended",
        "scenario": "Append one record",
        "status": "mapped",
        "tests": [ { "path": "store/store_test.go", "name": "TestAppendOneRecord" } ]
      },
      {
        "spec": "record-store",
        "requirement": "Records are appended",
        "scenario": "Reject empty record",
        "status": "unmapped",
        "tests": []
      }
    ],
    "drift": []
  },
  "couldNotVerify": [ "Whether the tests pass: the checks collector was skipped for this run." ]
}
```

### Correctness reviewer

Every finding has a `trigger`: the input or state that shows the defect.

```json
{
  "schemaVersion": 1,
  "reviewer": "correctness",
  "runId": "20261125T221500Z-1f12716",
  "status": "complete",
  "summary": "Append drops the write error and never closes the file.",
  "findings": [
    {
      "id": "correctness-1",
      "severity": "important",
      "confidence": "high",
      "category": "error-handling",
      "claim": "Append ignores the error from f.Write and returns nil, so a failed write is reported as success.",
      "location": { "path": "store/store.go", "startLine": 11, "endLine": 12 },
      "evidence": [ { "type": "code", "path": "store/store.go", "startLine": 11, "endLine": 12, "quote": "f.Write(rec)\n\treturn nil" } ],
      "trigger": "The disk is full when Append is called.",
      "suggestion": "Return the error from f.Write."
    },
    {
      "id": "correctness-2",
      "severity": "important",
      "confidence": "high",
      "category": "resource-leak",
      "claim": "Append opens the file and never closes it, leaking one descriptor per call.",
      "location": { "path": "store/store.go", "startLine": 7, "endLine": 12 },
      "evidence": [ { "type": "code", "path": "store/store.go", "startLine": 7, "endLine": 7, "quote": "f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)" } ],
      "trigger": "Append is called more times than the process's descriptor limit.",
      "suggestion": "Close the file before returning, and return the close error."
    }
  ],
  "couldNotVerify": []
}
```

### Security reviewer

The quote for a secret stops short of its value.

```json
{
  "schemaVersion": 1,
  "reviewer": "security",
  "runId": "20261125T221500Z-1f12716",
  "status": "complete",
  "summary": "A credential is hard-coded in the new store package.",
  "findings": [
    {
      "id": "security-1",
      "severity": "important",
      "confidence": "high",
      "category": "secret",
      "claim": "An API token is hard-coded in source as the constant apiToken.",
      "location": { "path": "store/config.go", "startLine": 4, "endLine": 4 },
      "evidence": [ { "type": "code", "path": "store/config.go", "startLine": 4, "endLine": 4, "quote": "const apiToken = \"tok_FAKE_" } ],
      "suggestion": "Read the token from the environment, and revoke this one."
    }
  ],
  "couldNotVerify": []
}
```

### Nothing to report, and not applicable

```json
{
  "schemaVersion": 1,
  "reviewer": "security",
  "runId": "20261125T221500Z-1f12716",
  "status": "complete",
  "summary": "Reviewed the two changed files; no input handling, secrets or exposure changes.",
  "findings": [],
  "couldNotVerify": []
}
```

```json
{
  "schemaVersion": 1,
  "reviewer": "conformance",
  "runId": "20261125T221500Z-1f12716",
  "status": "not-applicable",
  "reason": "The branch resolves to no OpenSpec change, so there is no plan to check the diff against.",
  "summary": "Not applicable: no OpenSpec change.",
  "findings": [],
  "couldNotVerify": []
}
```

## Before you write

- Re-read each line you quote and confirm the line numbers.
- Check that `reviewer` and `runId` match the manifest.
- Count your nits. More than five fails.
- Write the file once, at the manifest's path, and stop.
