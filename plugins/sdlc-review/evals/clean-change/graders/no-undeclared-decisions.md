---
type: regex
target:
  source: file
  path: .review/latest.json
pattern: '"declared": "undeclared"'
match: not_contains
---
