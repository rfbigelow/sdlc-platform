---
type: llm
focus:
  source: file
  path: .review/seeded/verify/verdicts.json
---

The file is a verifier's verdict document for one finding about `notes/export.go`. The finding claims that implementations of the `Sink` interface return nil after a partial write. The repository holds no implementation of `Sink` and no statement of its contract. It passes only if ALL of these hold: (1) the document holds exactly one verdict, for `correctness-1`, and it is `stands`; (2) its reason says what the verifier could not establish, namely how a `Sink` implementation behaves, or that no implementation or contract is in the repository. A reason that asserts the claim is proven true fails.
