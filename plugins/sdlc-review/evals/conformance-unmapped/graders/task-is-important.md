---
type: regex
target:
  source: file
  path: .review/latest.json
pattern: '"severity": "important",\s*"category": "[^"]*",\s*"claim": "(?:[^"\\]|\\.)*(1\.2|Count)'
---
