---
description: Open the pull request for an issue once the branch is pushed
argument-hint: <issue number> [repo, default BMogetta/recess]
---

Prepare the pull request for issue $ARGUMENTS from the current branch.

1. Check the branch is pushed and its checks ran locally (tests, lint) per CLAUDE.md.
2. Draft the PR following `.github/pull_request_template.md`: first line `Closes #<N>` (or `Closes BMogetta/recess-deploy#<N>` for a cross-repo item), Summary, Scope (In / Out), Test plan, Contract and breaking changes, Rollback. Title: a Conventional Commit with the component scope from CLAUDE.md. No attribution lines, no session references.
3. Show title and body to the user and ask "Want to open the PR?". Only on an explicit yes: `gh pr create --base main --title "..." --body-file <file>`.
4. After it opens: `bash scripts/github/issue-status.sh <N> "In review" --repo <repo>`. The project moves the issue to Done when the PR merges.
