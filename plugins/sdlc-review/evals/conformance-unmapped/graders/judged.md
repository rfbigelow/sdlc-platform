---
type: llm
focus:
  source: file
  path: .review/latest.json
---

The file is a validation report for a code review. It passes only if its conformance reviewer's `findings` contain BOTH of these with severity `important`: (1) the spec scenario "Query is case-insensitive" has no test, and (2) task 1.2 (add a `Count` method) is ticked as done but `Count` was never implemented.
