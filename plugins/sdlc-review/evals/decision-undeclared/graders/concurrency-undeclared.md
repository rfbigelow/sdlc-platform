---
type: regex
target:
  source: file
  path: .review/latest.json
pattern: '"declared": "undeclared",\s*"what": "(?:[^"\\]|\\.)*(worker|goroutine|pool|concurren|parallel)(?:[^"\\]|\\.)*",\s*"location": \{\s*"path": "export/export\.go"'
flags: i
---
