---
type: regex
target:
  source: file
  path: .review/latest.json
pattern: '"declared": "declared",\s*"what": "(?:[^"\\]|\\.)*(uuid|worker|goroutine|pool)'
flags: i
match: not_contains
---
