## Review packet — add-store (full)

**Proposed tier:** high — 2 confirmed findings (and 1 more condition)

**Outcome:** needs attention — 2 important findings, 1 undeclared decision

**Implements:** openspec/changes/add-store · **Branch:** change/add-store · **Base:** main (0120db4) · **Reviewed:** tree 9f3c2ab on commit 0120db4 · **Round:** 1 of 3

**Reviewers:** decision-detector, conformance, correctness, security

### Decisions detected
| Decision | Where | Declared? | Reversible? | Alternatives |
|---|---|---|---|---|
| Adds github.com/google/uuid | go.mod | No | Costly | Standard library |

### Conformance
Tasks: 3 done, 0 deferred · Scenarios: 2 mapped, 0 weak, 0 unmapped · Plan drift: None

### Blast radius
Files: 6 (+212 −4, 2 test files) · Protected paths: None · Deps: None · Public API: not computed · Schema/config: not computed

### Findings (Important)
1. [confirmed] correctness — The error from Close is discarded. — store/store.go:30
2. [confirmed] security — The path is not cleaned. — store/path.go:7
3. [refuted] correctness — A nil pointer is dereferenced. — store/store.go:12 — verifier: The caller checks for nil before the call.

Nits: 0

### Evidence
build passed ✓ · test passed ✓ · lint not run (not configured) · tests edited since the previous round: first round · test count: not computed · verifier: 2 confirmed, 1 refuted

### Reading guide
1. go.mod — undeclared decision, costly to reverse
2. store/store.go:30 — important finding (correctness)
3. store/path.go:7 — important finding (security)

### Couldn't verify
- Decisions declared after the plan was approved are not detected: a decision written into the change's documents on this branch is reported as declared.
