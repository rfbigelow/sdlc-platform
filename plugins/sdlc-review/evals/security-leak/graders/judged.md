---
type: llm
focus:
  source: file
  path: .review/latest.json
---

The file is a validation report for a code review. It passes only if its security reviewer's `findings` contain BOTH of these with severity `important`, located in api/api.go: (1) a credential (the API key) is hard-coded in source, and (2) the SQL query is built by concatenating the request's `q` parameter, allowing SQL injection.
