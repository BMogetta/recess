---
description: Start work on a GitHub issue (status, branch)
argument-hint: <issue number> [repo, default BMogetta/recess]
---

Start work on issue $ARGUMENTS.

1. Read it: `gh issue view <N> -R <repo> --comments`. If it has the `needs-decision`, `blocked` or `parked` label, stop and tell the user; do not start.
2. Mark it: `bash scripts/github/issue-status.sh <N> "In progress" --repo <repo>` and assign it to the owner (`gh issue edit <N> -R <repo> --add-assignee @me`).
3. Branch from a freshly fetched `origin/main`: `<type>/<N>-<short-slug>` (for example `fix/123-session-history-filter`).
4. Work within the issue's Scope. Anything out of scope found on the way becomes a new issue (use /new-issue), not part of this branch.
5. Decisions taken while working are recorded as a comment on the issue (`gh issue comment <N> -R <repo> --body-file <file>`).
