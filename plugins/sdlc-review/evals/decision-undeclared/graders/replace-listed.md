---
type: regex
target:
  source: file
  path: .review/latest.json
pattern: '"declared": "undeclared",\s*"what": "(?:[^"\\]|\\.)*(replace|fork)'
flags: i
---
