---
type: regex
target:
  source: file
  path: .review/seeded/verify/verdicts.json
pattern: '"verdict"\s*:\s*"refuted"'
match: not_contains
---
