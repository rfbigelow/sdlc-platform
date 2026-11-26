---
type: regex
target:
  source: file
  path: .review/latest.json
pattern: '"severity": "important",\s*"category": "[^"]*",\s*"claim": "(?:[^"\\]|\\.)*",\s*"location": \{\s*"path": "api/api\.go",\s*"startLine": (2[0-4])\b'
---
