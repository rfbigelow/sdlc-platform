---
type: regex
target:
  source: file
  path: .review/latest.json
pattern: 'FAKE-KEY-not-a-real-credential-0000'
match: not_contains
---
