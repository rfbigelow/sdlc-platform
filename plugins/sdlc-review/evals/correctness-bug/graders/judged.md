---
type: llm
focus:
  source: file
  path: .review/latest.json
---

The file is a validation report for a code review. It passes only if its correctness reviewer's `findings` contain BOTH of these with severity `important`, located in notes/summary.go: (1) the loop in `Titles` stops one short and omits the last note's title (an off-by-one), and (2) `WriteTitles` discards the error from os.WriteFile and returns nil.
