# Review policy

Project overrides on the `sdlc-review` plugin's base review policy. Reviewers read this file alongside the base policy; anything here wins where the two disagree.

## Never-graduate surfaces

Changes here always need the owner's approval, whatever the evidence. The machine-readable list is `protectedPaths` in `.sdlc/config.json`; describe the reasons here.

- CI workflow files
- Secrets and credentials

## Project-specific review rules

None yet. Add a rule only when a review verdict shows the base policy missed something.

## Out of scope for review

None yet. List generated or vendored paths that reviewers should not comment on.
