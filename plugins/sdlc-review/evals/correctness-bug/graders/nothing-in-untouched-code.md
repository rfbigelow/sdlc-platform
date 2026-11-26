---
type: regex
target:
  source: file
  path: .review/latest.json
pattern: '"path": "notes/notes\.go"'
match: not_contains
---
