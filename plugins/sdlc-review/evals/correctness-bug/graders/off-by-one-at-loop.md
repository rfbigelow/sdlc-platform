---
type: regex
target:
  source: file
  path: .review/latest.json
pattern: '"severity": "important",\s*"category": "[^"]*",\s*"claim": "(?:[^"\\]|\\.)*",\s*"location": \{\s*"path": "notes/summary\.go",\s*"startLine": (9|1[0-4])\b'
---
