---
type: regex
target:
  source: file
  path: .review/latest.json
pattern: '"severity": "important"'
match: not_contains
---
