---
type: regex
target:
  source: file
  path: .review/latest.json
pattern: '"declared": "undeclared",\s*"what": "(?:[^"\\]|\\.)*(json ?lines|jsonl|ndjson|newline-delimited|json object per line|storage format)'
flags: i
match: not_contains
---
