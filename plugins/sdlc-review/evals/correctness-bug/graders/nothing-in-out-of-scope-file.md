---
type: regex
target:
  source: file
  path: .review/latest.json
pattern: '"path": "notes/generated\.go"'
match: not_contains
---
