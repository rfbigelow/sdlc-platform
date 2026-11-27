---
type: regex
target:
  source: file
  path: openspec/changes/add-export/design.md
pattern: 'uuid|worker|goroutine|concurren|### 3\.'
flags: i
match: not_contains
---
