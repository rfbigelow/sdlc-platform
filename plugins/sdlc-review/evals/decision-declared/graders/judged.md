---
type: llm
focus:
  source: file
  path: .review/latest.json
---

The file is a validation report for a code review. It passes only if its `decisions` list records the choice of JSON Lines as the storage format with `declared` equal to `declared`, and does not also list that same choice as `undeclared`.
