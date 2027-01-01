# Contributing

Workflow conventions for people and agent sessions. Code and design rules live
in [CLAUDE.md](CLAUDE.md); GitHub setup is in
[docs/github-setup.md](docs/github-setup.md).

## Issues and branches

Every change is tracked by an issue. The flow (Project status, labels, what
not to start) is in the [Work tracking](CLAUDE.md#work-tracking) section of
CLAUDE.md. Start from a freshly fetched `origin/main` and name the branch
`<type>/<N>-<slug>` (for example `fix/123-session-history-filter`).

Out-of-scope findings become new issues, not extra commits on the branch.

## Commits

- Conventional Commits with a component scope (see the release flow in
  CLAUDE.md). One logical change per commit.
- Every commit has a body of 1 to 3 lines saying what changed, including
  `wip:` commits. Squash-merge pastes the bodies into the final commit.
- Stage explicit paths. Never `git add -A` or `git add .`.
- No merge commits. Squash, or rebase when every commit already conforms.
- No AI attribution anywhere: see
  [Authorship attribution](CLAUDE.md#authorship-attribution-mandatory).

## Pull requests

- One logical change per PR. The title is a Conventional Commit, and the body
  follows `.github/pull_request_template.md`: `Closes #N`, summary, scope,
  test plan, contract changes, rollback.
- The test plan names the checks that ran and the ones skipped, with the
  reason.
- Labels: one `type:*`, one or more `area:*`, plus `breaking-change` when a
  contract breaks. Automation adds most of them; check with
  `gh pr view <N> --json labels` and fix the rest.
- A visual change shows before and after screenshots at each breakpoint
  (1280, 1024, 768 and 390px) in the PR.
- Write PR and scratch files under names that include the issue number (for
  example `pr-1028-body.md`), never a shared name such as `pr.md`.

## Rebases and force pushes

- Rebase a PR once, when GitHub shows it as conflicting and the PRs ahead of
  it that share files have merged. Do not rebase pre-emptively. Prefer
  `gh pr update-branch <N> --rebase` over the default merge update.
- Before any rebase or force push, create a backup branch
  (`<branch>-backup-YYYY-MM-DD`) and push with `--force-with-lease`. Comment on
  the PR when it is under review.

## Merging

- Keep the queue short: merge steadily instead of opening many PRs that then
  conflict. Do not start new work on files that an unmerged PR already
  changes.
- The repo has about 20 concurrent CI jobs and no merge queue. When one PR
  must land first, pause auto-merge on the others, let it merge, then resume.

## Local environment

- Tests that need the whole stack (Playwright E2E, `make smoke-test`,
  `make test-routing`) run in CI. Do not start the compose stack for them
  from parallel agent sessions.
- Parallel Go worktrees grow the Go build cache quickly (hundreds of GB) and
  can fill the disk. Check free space before launching several, and run
  `go clean -cache` when it is low. It is safe, it only deletes cache.

## Flaky tests

An intermittent `go test -race` failure in a testcontainers-based test often
shows testcontainers frames, but the racing memory is usually unsynchronized
state in the test's own mock. Run locally with `TESTCONTAINERS_RYUK_DISABLED=true`
and `-race`, read both stacks of the report, and synchronize the mock instead
of pinning or upgrading testcontainers.
