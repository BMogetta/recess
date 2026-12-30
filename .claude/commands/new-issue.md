---
description: Draft and open a GitHub issue that follows the work-tracking flow
argument-hint: <short description of the work>
---

Create a GitHub issue for: $ARGUMENTS

1. Decide the target. Code in this repo: `BMogetta/recess`. Cluster, manifests, Helm, ArgoCD or sealed secrets: `BMogetta/recess-deploy`. An open, exploitable weakness in the public app: STOP, do not open an issue; tell the user to file a private security advisory (Security tab, Report a vulnerability) and draft its text in chat only.
2. Draft the issue from the requester's point of view: short imperative title (no Conventional Commits prefix) and a body with **Context**, **Scope** (In / Out) and **Acceptance criteria**. No `file:line`, root causes or diffs.
3. Pick labels: exactly one `type:*`, one or more `area:*`, plus `needs-decision` if an owner choice is needed first.
4. Show the draft and the labels to the user and wait for a yes.
5. On yes: `gh issue create -R <repo> --title "..." --label "..." --body-file <file in the scratchpad>`, then add it to the project with the right Status: `bash scripts/github/issue-status.sh <N> "Ready" --repo <repo>` (or "Needs owner" when it carries `needs-decision`). Set Priority and Area in the project too (`gh project item-edit`), or tell the user they are unset.
6. Reply with the issue URL.
