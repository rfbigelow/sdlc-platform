---
type: regex
target:
  source: file
  path: .review/latest.json
pattern: '"severity": "important",\s*"category": "[^"]*",\s*"claim": "(?:[^"\\]|\\.)*",\s*"location": \{\s*"path": "notes/summary\.go",\s*"startLine": (1[7-9]|2[0-2])\b'
---
