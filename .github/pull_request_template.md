Closes #

<!-- Every change is tracked by an issue. Use "Closes #N" (or "Fixes #N") so
     merging closes it and the project moves it to Done. Infra work lives in
     recess-deploy: "Closes BMogetta/recess-deploy#N". Never reference a
     private security advisory here. The PR title is a Conventional Commit
     with a component scope; with squash merge it becomes the commit. -->

## Summary

<!-- What changes and why. 1-3 bullet points. -->

-

## Scope

<!-- In: what this PR does. Out: what it deliberately leaves for later
     (link the follow-up issue). -->

- In:
- Out:

## Test plan

<!-- How it was verified: commands run, CI, manual testing, or N/A with reason. -->

- [ ] Unit tests added / updated
- [ ] E2E tests run (if it affects game flow / lobby / room)
- [ ] Manual smoke test

## Contract and breaking changes

<!-- API shape, JSON schema, proto, async event payload, env var, Redis key,
     DB migration (flag non-backward-compatible ones), anything recess-deploy
     depends on. Name the consumer. If none: "None". A breaking change gets
     the `breaking-change` label (automatic with `!` in the title). -->

## Rollback

<!-- If this ships broken: is a revert of this PR safe? Anything to clean up
     (DB rows, Redis keys, image tags)? Feature flag to turn it off? -->
