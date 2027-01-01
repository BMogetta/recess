# GitHub setup and work flow

How the GitHub side of Recess is configured, why, and how to recreate it on a
fresh repository. The configuration lives as code in `scripts/github/`; this
page explains it and lists what only the web UI can do.

Repositories:

- `BMogetta/recess`: public, source code. All settings below apply here.
- `BMogetta/recess-deploy`: private, GitOps manifests (Free plan, so no
  rulesets and no GitHub secret or code scanning). It only gets the labels
  and the project link.

## Recreating the setup on a new repository

Requirements: `gh` authenticated as the repository owner with scopes `repo`
and `project` (`gh auth refresh -s project`), and `jq`. Run from any shell,
zsh included, with `bash`:

```bash
# 1. Preview everything against the new repo (changes nothing).
bash scripts/github/apply-all.sh --repo OWNER/NEW --deploy-repo OWNER/NEW-deploy --dry-run

# 2. Apply.
bash scripts/github/apply-all.sh --repo OWNER/NEW --deploy-repo OWNER/NEW-deploy

# 3. Check: a second dry-run must print "No pending changes." for every script.
bash scripts/github/apply-all.sh --repo OWNER/NEW --deploy-repo OWNER/NEW-deploy --dry-run
```

Then do the [manual steps](#manual-steps-the-api-cannot-do), create the
[secrets](#secrets), and update the hardcoded repository URL in
`.github/ISSUE_TEMPLATE/config.yml`.

Order matters for two settings on a new repo:

- **SHA pinning**: every `uses:` in `.github/workflows` must be pinned to a
  full commit SHA before `actions-settings.sh` turns pinning on, or those
  workflows stop running. Check with
  `grep -rnE 'uses:\s*[^ #]+' .github/workflows | grep -vE '@[0-9a-f]{40}|uses:\s*\./'`
  (must print nothing; local reusable workflows are exempt).
- **Required checks**: the `main protection` ruleset requires `CI Success`,
  `CodeQL: go`, `CodeQL: javascript-typescript`, `Playwright E2E`,
  `Dependency review`, `PR title`, `PR attribution`, `PR release scope` and
  `codecov/patch` (bound to the Codecov GitHub App, ID 254, so only Codecov
  can report it). Push the workflows
  first, or the first PR waits on checks that never report.
- **Release tag bypass**: `rulesets/release-tags.json` names the release bot
  App by its App ID. With a new App, put its App ID in `actor_id` before
  applying, or release-please cannot create tags.

### Scripts

Every script accepts `--repo OWNER/NAME`, `--deploy-repo OWNER/NAME` (where it
applies) and `--dry-run`, and is idempotent: it reads the live state, changes
only what differs from the JSON next to it and prints `No pending changes.`
when in sync.

| Script | Config | What it manages |
|---|---|---|
| `repo-settings.sh` | `repo-settings.json` | Features (issues, projects, no wiki, no discussions), squash-only merges titled by the PR, auto-merge, delete branch on merge |
| `security-settings.sh` | `security-settings.json` | Private vulnerability reporting, immutable releases, Dependabot alerts, secret scanning, push protection and Dependabot security updates on. Needs admin rights and stops on any API error other than a 404 |
| `actions-settings.sh` | `actions-settings.json` | Allowed actions, required SHA pinning, read-only `GITHUB_TOKEN` that cannot create or approve PRs, fork PR approval policy |
| `rulesets.sh` | `rulesets/*.json` | Rulesets, matched by name. GitHub's own fields and the order of rules and bypass actors are ignored when comparing (`rulesets.test.mjs`, run by CI's Release scripts job). `--export` rewrites the JSON from the live config after a UI change |
| `labels.sh` | `labels.json` | Work-tracking labels on both repos. Never deletes or edits other labels |
| `project.sh` | `project.json` | The user-level Project: fields, repo links, views (name, layout, filter). Keeps single-select options that exist only on the Project and warns; `--prune` deletes them |
| `issue-status.sh` | `project.json` | Day-to-day helper: set an issue's or PR's Status (adds it to the project if needed) |
| `apply-all.sh` | | Runs the first six in order |
| `backup.sh` | | Not part of the setup: exports issues, PRs, comments, releases, labels and Project items to JSON (see [Backups](#backups)) |

Changing a setting: edit the JSON (or change it in the UI and run
`rulesets.sh --export` for rulesets), run the script with `--dry-run`, then
without, and commit the JSON.

## What each setting is and why

### Merge methods: squash only

`allow_merge_commit` and `allow_rebase_merge` are off, `allow_squash_merge`
on, and the `main protection` ruleset allows only `squash`. Releases are
driven by Conventional Commit subjects (release-please), and with squash the
PR title becomes the single commit on `main`, so one PR is one changelog
entry. Linear history already rejected merge commits; this removes the
options that would be rejected or would skip the PR title. Auto-merge stays
on and merged branches are deleted.

The squash commit's subject is always the PR title
(`squash_merge_commit_title: PR_TITLE`), the text the `PR title` check
validated. GitHub's default, `COMMIT_OR_PR_TITLE`, uses the commit subject
for a single-commit PR, so release-please could read a message nobody
checked. The body stays `COMMIT_MESSAGES`, so each commit's message
(subject and body) lands in the squash commit. Release-please also reads
the body (`BREAKING CHANGE:` footers), so commit messages still matter.

### Wiki and discussions: off

`has_wiki` and `has_discussions` are false (`repo-settings.json`). Docs live
in `docs/` and change through reviewed PRs next to the code they describe; a
wiki would be an unreviewed second copy that drifts.

### Ruleset `main protection` (branch, default branch)

No bypass actors. Blocks deletion and force pushes, requires linear history
and a PR (0 approvals: a single owner cannot approve their own PRs), and
requires the checks `CI Success`, `CodeQL: go`, `CodeQL: javascript-typescript`
and `Playwright E2E` (non-strict, so branches need not be up to date).
`Playwright E2E` reports on every PR: it runs when the PR touches the stack
and is skipped otherwise, and GitHub counts a skip as passing. Because GitHub
only evaluates the latest run per workflow, `e2e.yml` has no `labeled`
trigger, which could post a skipped run over a failed one
([troubleshooting required status checks](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/collaborating-on-repositories-with-code-quality-features/troubleshooting-required-status-checks)).
A flaky E2E run now blocks a merge until it is re-run, which is the safe way
to fail; auto-merge waits for it.

Every workflow behind a required check runs only the work a PR needs, and
the check still reports on every PR:

- `CI Success` treats skipped jobs as passing, and each path-filtered job in
  `ci.yml` runs only when its group in `.github/paths-filters.yml` matches
  (`docs/testing.md`, section "Go (backend)", lists them).
- `Playwright E2E` is skipped as a whole when the PR does not touch the
  stack, as described above.
- `CodeQL: go` and `CodeQL: javascript-typescript` always run on PRs, but
  skip their analysis steps (and pass) when the PR changes no file of that
  language; `.github/workflows/codeql.yml` itself counts as a change for
  both. The skip is inside the job because a matrix job skipped by a
  job-level `if` reports under its unexpanded name, so the required check
  would never arrive. Pushes to `main` and the weekly run analyze every
  language. With a language skipped, the non-required `CodeQL` code scanning
  check can note that the PR has no analysis for that category.
- `codecov/patch` comes from the `Test:` uploads, or from `Codecov empty
  upload` on a PR that runs no Go test.

The other checks gate what a PR brings in and what it writes to `main`:

- `codecov/patch` (reported by the Codecov GitHub App) fails when the lines
  a PR changes are covered less than the patch target in `codecov.yml`
  (`auto`: the base commit's coverage, minus a 1% threshold). Codecov only
  reports it for a commit that received an upload: PRs that run Go tests
  upload from their `Test:` jobs, and PRs that run none send an empty upload
  (`Codecov empty upload` job in `ci.yml`) that passes it. With
  `manual_trigger` in `codecov.yml`, Codecov reports only when the
  `Codecov notify` job asks, after every `Test:` job uploaded, so it cannot
  pass on partial coverage. It needs the Codecov App installed (see
  [Manual steps the API cannot do](#manual-steps-the-api-cannot-do)) and
  the `CODECOV_TOKEN` secret, as an Actions secret and as a Dependabot
  secret (Dependabot PRs only see the latter). A fork PR uploads tokenless
  and its upload errors do not fail CI; if Codecov rejects it, the check
  never reports and the PR waits until the upload jobs are re-run. See
  "Coverage" in `docs/testing.md`.

- `Dependency review` (`dependency-review.yml`) runs on every PR and fails
  when the PR adds or upgrades a dependency with a known vulnerability of
  severity `high` or above, or with a license outside the allow list (MIT,
  Apache-2.0, BSD-2-Clause, BSD-3-Clause, ISC, MPL-2.0, 0BSD, Unlicense,
  BlueOak-1.0.0; no GPL or AGPL). Exceptions are per package and documented
  in the workflow header (today only `caniuse-lite`, CC-BY-4.0 data).
- `PR title` (`pr-title.yml`) fails when the title is not a Conventional
  Commit with a type from the `pr-labels.yml` list. With squash merges the
  title is the commit release-please reads. It re-runs on `edited`, so
  fixing the title passes without a new push.
- `PR attribution` (same workflow) fails when the PR title, body or any
  commit message has a line of AI attribution (a `Co-authored-by` trailer
  naming an AI tool, a trailer with an Anthropic address, a session trailer,
  or a tool footer), or when a commit's author or committer is an AI tool
  account: GitHub turns every extra commit author into a co-author trailer
  on the squash commit. Only whitespace, or one emoji for footers, may come
  before the match, so prose, list items and quotes that cite the rule pass.
  The squash commit takes the commit messages as its body, so a flagged
  commit has to be reworded and force-pushed; a flagged title or body is
  fixed by editing the PR, which re-runs the check (`edited`). It reads the
  PR through the API on every run, so a re-run sees the current text, not
  the event's. Not covered: a squash message edited by hand at merge time.
- `PR release scope` (same workflow) fails when the title type is `feat`,
  `fix` or `perf` and the PR changes Go code under `shared/` that ships in
  services (files other than `_test.go`, `testdata/` and
  `shared/testutil/`) but no file under `services/`, or changes a
  `shared/schemas` file that a service reads at run time but no file under
  that service; the failure names those services. The schema readers come
  from `.github/schema-consumers.json` on the base branch and on the PR
  head, generated by `TestSchemaConsumers` in `shared/schemas` and kept in
  step by the `Release scope map` CI job (RELEASING.md, "How release-please
  assigns commits"). Other types, breaking ones included, are not
  checked. Release-please
  releases by path, so such a change would not release the services that
  need it. The fix is a change under `services/<name>/` of each service that
  needs it, or the `shared-no-release` label when none does.
  The workflow also runs on `labeled` and `unlabeled`, so adding or removing
  the label re-judges the PR. That is safe against the latest-run rule
  above because every job of the workflow runs on every trigger (no
  job-level `if`, so nothing is skipped) and reads the title, body,
  commits, files and labels from the API at run time: a label event cannot
  post a passing run over a failure for another reason, and a re-run of an
  old run judges the current PR.

`go mod tidy` is checked inside CI (a step of the `Lint: <module>` jobs,
part of `CI Success`), so it needs no ruleset entry.

Emergency direct push: set the ruleset to disabled
(`gh api repos/OWNER/NAME/rulesets/ID -X PUT -f enforcement=disabled`), push,
re-enable, then run `rulesets.sh --dry-run` to confirm it is back in sync.

### Ruleset `release tags` (tag, `refs/tags/*-v*`)

Blocks creation, updates, deletions and force pushes of release tags
(`<component>-v<version>`). A tag triggers `release.yml`, which publishes
`:vX.Y.Z` images and pins them in `recess-deploy` through a pull request; moving or recreating a tag would
publish different code under the same version. Once its GitHub release is
published, immutable releases lock the tag as well (see below), so a bad
release is replaced by a new version, not re-cut.
([available rules](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets))

Only the `recess-deploy-bot` GitHub App may create them: it is the one bypass
actor (`actor_type: Integration`, `actor_id` = the App ID, the number on the
App's settings page; rulesets take the App ID, not the Client ID). That is
the token release-please uses; nobody else, the owner included, can push a
`*-v*` tag, and a release is cut by merging the release PR. The App's key is
a repository secret that any workflow here could use, so the ruleset alone
does not tie a tag to `main`: `release.yml` fails before building when the
tag's commit is not on `main`.

### Immutable releases: on

Release-please publishes one GitHub release per `<component>-v<version>`
tag. With immutable releases on, once a release is published its tag is
locked to its commit and cannot be moved or deleted while the release
exists, its assets cannot be added, replaced or removed, and GitHub
generates a release attestation (tag, commit SHA, assets) that anyone can
check with `gh release verify <tag>` (and `gh release verify-asset <tag>
<file>` for an asset). Title, notes and the pre-release / latest flags stay
editable. It applies only to releases published after it was turned on.
([docs](https://docs.github.com/en/code-security/supply-chain-security/understanding-your-software-supply-chain/immutable-releases))

It fits the release flow because nothing touches a release after it is
published: release-please creates it (no assets, notes only) and
`release.yml` pushes images to GHCR, not release assets. If a workflow ever
needs to attach assets, it must create the release as a draft, attach
everything, then publish.

A bad release is fixed by a new version (a `fix:` commit, the next
release-please PR), never by editing or re-cutting it. Even if an immutable
release is deleted, its tag name can never be reused in this repository, nor
in a new repository with the same name.

### Actions

- **Allowed actions: all, SHA pinning required.** Every action is already
  pinned to a full SHA and Dependabot keeps the pins updated; enforcing it
  means a new unpinned action fails instead of silently running a mutable
  tag.
- **Workflow lint (`Workflow lint` job in `ci.yml`, part of `CI Success`).**
  actionlint checks syntax, expressions and `run:` scripts (with
  shellcheck); zizmor audits workflows and `.github/dependabot.yml` for
  security problems such as template injection, persisted checkout
  credentials, broad App tokens and missing Dependabot cooldowns. Any
  finding fails CI. Fix it, or ignore it on the flagged line with
  `# zizmor: ignore[<audit>]` and a comment saying why (the current ones:
  the `workflow_run` trigger of `coverage.yml`, the
  `GITHUB_ENV` write of the lowercased owner in `cd.yml`, the deploy
  checkouts in `release.yml` and `db-migrate-image.yml` that push the
  bump branch, and `./` reusable workflow paths).
  Run both locally before pushing a workflow change: `actionlint` and
  `zizmor .` (`brew install actionlint zizmor`, or `uvx zizmor .`).
  Dependabot bumps the zizmor-action pin but not the tool versions in the
  job (`ACTIONLINT_VERSION` with its sha256, zizmor `version:`); bump those
  by hand. Online zizmor audits can turn the job red when an advisory is
  published against a pinned action: update that action.
- **CD runs inside CI on pushes to `main`.** The `CD` job of `ci.yml`
  calls `cd.yml` (a reusable workflow) once `CI Success` passed for the
  pushed commit, in the same run and the push's own context, so no
  privileged `workflow_run` run checks out another run's commit. The caller
  job grants only what CD's jobs need (`contents: read`, `actions: read`,
  `packages: write`, `id-token: write`); every other CI job stays
  read-only. Pull requests never reach it. `main` CI runs do not cancel in
  progress (a newer push waits, a pending run is replaced), so a push never
  interrupts an image push or signature; pull request runs still cancel.
  `cd.yml` keeps `workflow_dispatch` for manual rebuilds. How CD picks what
  to build: "Main builds" in `RELEASING.md`.
- **Failure notifications (`notify-failure.yml`).** A run nobody watches
  posts to Discord when it fails: the last job of `ci.yml` (which covers
  its CD job), `e2e.yml`, `coverage.yml`, `release.yml`, `release-please.yml`,
  `db-migrate-image.yml`, `codeql.yml` (which also covers the weekly
  `codeql-scheduled.yml` run it is called from), `govulncheck.yml`,
  `trivy-images.yml` and `asynqmon-mirror.yml` calls it with
  `if: failure() && !cancelled()`. The mirror runs only by hand today, so
  it posts once its commented schedule is re-enabled. It posts only for push runs (main,
  release tags), scheduled runs and `workflow_run` runs started by a push;
  pull request and manual runs, successes and cancellations post nothing.
  The message names the workflow, ref, event and commit and links the run.
  The webhook comes from the `DISCORD_CI_WEBHOOK` secret
  ([Secrets](#secrets)); when it is unset the job logs a notice and
  succeeds. `scorecard.yml` has no notification job: `publish_results`
  limits that workflow to approved actions, and it is not a gate. A new
  workflow that runs on push to main or on a schedule gets the same job.
- **Proto check (`Proto check` job in `ci.yml`, part of `CI Success`).**
  Runs `buf lint` and, on PRs, `buf breaking` against the base branch when
  `shared/proto/` or `ci.yml` changes (rules in `shared/proto/buf.yaml`).
  buf is a pinned release binary checked against its sha256 (`BUF_VERSION`,
  `BUF_SHA256`), bumped by hand like actionlint. An intentional break is
  accepted with `!` in the PR title or the `breaking-change` label; see
  "Protobuf compatibility check" in `shared/contracts.md`.
- **Checkouts do not persist credentials** (`persist-credentials: false`)
  except the recess-deploy checkouts in `release.yml` and
  `db-migrate-image.yml`, which push the deploy pull request branch. Later
  `git fetch` calls (the tag-on-main check in `release.yml`, change
  detection in `ci.yml` and `cd.yml`) run anonymously, which works because
  the repository is public; a private repository needs a token for them.
- **`GITHUB_TOKEN`: read by default, cannot create or approve PRs.** No
  workflow needs it to open or approve PRs (release-please uses the App
  token). Removing the ability closes a path for a compromised workflow to
  approve PRs if approvals are ever required.
- **Fork PR approval: first-time contributors.** Workflows from a first-time
  contributor's fork wait for approval. "All external contributors" is
  stricter (anyone with one merged PR otherwise skips approval); worth it if
  outside contributors appear.
([Actions settings](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/enabling-features-for-your-repository/managing-github-actions-settings-for-a-repository))

### Security

- **Private vulnerability reporting: on**, with `SECURITY.md`. Without it a
  reporter of a problem in a public app with OAuth and JWT auth has no
  private channel. Reports open a private draft advisory.
  ([docs](https://docs.github.com/en/code-security/security-advisories/working-with-repository-security-advisories/configuring-private-vulnerability-reporting-for-a-repository))
- **Secret scanning and push protection: on.** Push protection rejects a
  push that contains a known secret format before it is public; gitleaks in
  CI only finds it after the push. A false positive can be allowed from the
  link in the rejected push, with a reason.
- **Validity checks and non-provider patterns: not available.** On this free
  personal public repo the API accepts the change and keeps both disabled;
  they need a Secret Protection license. Not managed by the scripts.
- **Dependabot alerts and security updates: on.** A security update PR takes
  its commit prefix from the matching `.github/dependabot.yml` entry, so
  every directory with a manifest or Dockerfile has one (Go modules, npm
  packages, Dockerfiles, including `tools/seed-test`, `shared/db` and the
  Asynqmon mirror in `.github/docker`).
  Without an entry the PR subject is `Bump ...`, which breaks Conventional
  Commits. Security updates cover Go modules and npm packages; Docker
  entries only bring version updates. Add an entry when adding a directory
  with dependencies.
- **Grouped updates.** The `go.work` modules (`shared` and every service)
  share one gomod entry with `directories`, whose groups span all of them:
  one PR for version updates and one for security updates, so a dependency
  moves in every module at once. Services pull `shared` in through a
  replace directive and build with `GOWORK=off`, so a bump in `shared`
  alone fails the tidy check in their `Lint:` jobs and image builds. A new service goes into
  that list. In the
  frontend, `@opentelemetry/*` packages have their own groups, since they
  peer on each other's versions. Every entry has a 7-day `cooldown`, which
  security updates ignore.
- **Code scanning** is the advanced CodeQL setup in
  `.github/workflows/codeql.yml` (`security-extended`). Do not switch to
  default setup: it disables the workflow and the required `CodeQL: *`
  checks come from it. Go uses manual build mode: the job compiles the
  tests of every module in `go.work` without running them
  (`GOFLAGS=-exec=true`), because CodeQL extracts Go test files only from
  a traced `go test`, and builds `tools/seed-test` with the workspace off.
  A new Go module outside `go.work` needs its own build line there. Trivy (`trivy-images.yml`) and govulncheck
  (`govulncheck.yml`) also upload SARIF from scheduled runs on `main`; see
  the image scanning section of `RELEASING.md` for why Trivy must keep
  uploading on the default branch.
- **OpenSSF Scorecard** (`.github/workflows/scorecard.yml`) runs weekly, on
  every push to `main` and when branch protection changes. It scores
  practices such as pinned actions, workflow token permissions, branch
  protection, static analysis and dangerous workflow patterns. Findings land
  in code scanning (category `scorecard`) and the published score backs the
  README badge. It is informational, not a merge gate.
- Commit signatures are not required (owner decision).

### Secrets

Names only; never commit values. Set with `gh secret set NAME -R OWNER/NAME`
(it prompts for the value, or pipe a file in for the key).

| Secret | Used by | How to create |
|---|---|---|
| `APP_CLIENT_ID` | `release-please.yml`, `release.yml`, `db-migrate-image.yml` | The `recess-deploy-bot` GitHub App: Settings > Developer settings > GitHub Apps > the App > General > Client ID. The App needs Contents and Pull requests read/write and Checks read (Permissions & events > Repository permissions), and must be installed on both repos. Checks read lets the deploy pull requests in `recess-deploy` wait for its checks before merging (see "Deploy pull requests" in `RELEASING.md`); after adding it, accept the new permission on the installation (Settings > Applications > the App > Review request). Each workflow narrows its token to what it uses: the deploy steps ask for Contents write, Pull requests write and Checks read on `recess-deploy` only |
| `APP_PRIVATE_KEY` | same | Same App page > Private keys > Generate a private key; store the downloaded `.pem` content (`gh secret set APP_PRIVATE_KEY -R OWNER/NAME < key.pem`), then delete the local file |
| `CODECOV_TOKEN` | `ci.yml` PR uploads, `coverage.yml` main uploads | codecov.io > the repo > Configuration > General > Repository upload token. Also set it as a Dependabot secret (`gh secret set CODECOV_TOKEN --app dependabot -R OWNER/NAME`): Dependabot PRs cannot read Actions secrets. Without a token, uploads fall back to tokenless, which works only while the Codecov organization does not require tokens for public repositories; set it for reliable uploads and the required `codecov/patch` |
| `DISCORD_CI_WEBHOOK` | `notify-failure.yml`, through the workflows listed under Failure notifications in [Actions](#actions) | The Discord webhook URL the ArgoCD notifications already post to (or a new one: the Discord channel > Edit channel > Integrations > Webhooks > New webhook > Copy webhook URL). Optional: without it, failure notifications are skipped and the job stays green. Runs whose actor is Dependabot read Dependabot secrets instead; merges by the owner are not affected |

### Tokens for agent sessions

The rulesets bind everyone except an admin, who can disable them. An agent
session that runs with the owner's admin token could turn off a ruleset or
change a setting, and with 0 required approvals it can merge its own PR once
the checks pass. So agent sessions use tokens without administration rights,
and only the owner applies the setup scripts.

- **Repository work**: a fine-grained personal access token limited to
  `recess` and `recess-deploy`, with Contents, Pull requests, Issues,
  Workflows and Actions read/write, and Metadata, Commit statuses,
  Deployments, Code scanning alerts, Dependabot alerts and Secret scanning
  alerts read. No Administration, Secrets, Variables or Webhooks. Give it to
  the session as `GH_TOKEN`. Fine-grained tokens have no Checks permission
  (it exists only for GitHub Apps), so on the private `recess-deploy`
  `gh pr checks` and the PR check rollup fail with "Resource not accessible
  by personal access token". Its CI is all GitHub Actions, so read it with
  `gh run list` / `gh run view` (Actions read) instead. On the public
  `recess` the checks are readable without the permission.
- **Project**: the Project belongs to the user account, and a fine-grained
  token cannot reach a user-level Project (GraphQL answers "Resource not
  accessible by personal access token"). Sessions also get a classic token
  with only the `project` scope as `GH_PROJECT_TOKEN`; `lib.sh` runs every
  Project GraphQL call with it and keeps `GH_TOKEN` for REST. That scope
  grants nothing on the repositories, but it reaches every Project the owner
  can see, including those of organizations that allow classic tokens.
  It cannot see issues of the private `recess-deploy`, so it cannot add or
  move their cards: `issue-status.sh` stops with exit code 3 and prints the
  command for the owner, which runs with the owner's own `gh` login:
  `GH_TOKEN=$(gh auth token -u BMogetta) bash scripts/github/issue-status.sh N "In progress" --repo BMogetta/recess-deploy`.
  `project.sh` changes the Project's structure and stays an owner-only
  script.
- **Checking a token without changing anything**: every REST response
  carries `X-Accepted-Github-Permissions`. A read that returns 403 with
  "Resource not accessible by personal access token" means the permission is
  missing; a 403 that says the feature is disabled means the permission is
  there. For writes, send an empty body (`gh api -i -X POST
  repos/OWNER/NAME/issues --input - <<<'{}'`): 422 means the permission is
  granted, 403 means it is not. Expect `actions/permissions` and
  `branches/main/protection` to return 403 (no Administration).
- **Setup scripts**: `apply-all.sh` and the scripts that change settings run
  with the owner's own `gh` login (admin), started by the owner. With a token
  that has no admin rights, `--dry-run` still compares everything except the
  security settings, which it reports as `SKIP`.
- **Guard rails** in `.claude/settings.json` deny the common forms of
  commands that change rulesets, branch protection, repository or security
  settings, print the `gh` token, run the setup scripts with no arguments,
  or run `project.sh --prune`. They match command text, so other spellings
  get through: they are not a security boundary; the token is.

## Labels

Created on both repos by `labels.sh` from `labels.json`:

- `type:bug`, `type:feature`, `type:docs`, `type:ci`, `type:security`,
  `type:chore`: exactly one per issue. `type:security` is for hardening, not
  for open weaknesses (those never become public issues).
- `area:backend`, `area:frontend`, `area:games`, `area:bots`,
  `area:security`, `area:ci`, `area:deploy`, `area:docs`, `area:telemetry`:
  one or more, same set as the project's Area field.
- `breaking-change`: a PR with a non-backward-compatible contract change
  (API shape, event payload, env var, token format, a migration that drops
  or renames).
- `shared-no-release`: a `feat`, `fix` or `perf` PR that changes shipped
  code or a service-read schema under `shared/` but needs no service
  release; it turns the
  `PR release scope` check green (see the `main protection` ruleset above).
- `needs-decision`, `blocked`, `parked`, `good-first-task`.

Labels used by automation are left alone: release-please's
`autorelease: pending` / `autorelease: tagged`, and the `dependencies`,
`go`, `javascript`, `docker` and `github_actions` labels older Dependabot
PRs carry (new ones get `type:*` and `area:*` from `dependabot.yml`). `e2e.yml`
reacts to a `run-e2e` label added to a PR; it does not need to exist in the
label list to work.

### Pull request labels

PRs carry the same `type:*` and `area:*` labels as issues.
`.github/workflows/pr-labels.yml` sets them on every open, push, reopen and
edit:

- **`area:*`** from the changed files, with `actions/labeler` and the
  mapping in `.github/labeler.yml`. Areas are only added, never removed. A
  file can give several areas:

  | Paths | Area |
  |---|---|
  | `frontend/**` | frontend |
  | `services/game-server/games/**`, `frontend/src/games/**` | games |
  | `services/game-server/internal/bot/**`, `services/game-server/cmd/bot-runner/**` | bots |
  | other `services/**`, `shared/**`, `go.work*` | backend |
  | `services/auth-service/**`, `shared/middleware/**`, `SECURITY.md`, CodeQL workflows, security settings and rulesets in `scripts/github/` | security |
  | `.github/**`, `scripts/**`, `tools/**`, `Makefile`, `.golangci.yml`, `codecov.yml`, release-please config | ci |
  | `docs/**`, any `*.md` | docs |
  | `infra/**`, `docker-compose*.yml`, Dockerfiles | deploy |
  | `shared/telemetry/**`, `shared/tracing/**`, observability config in `infra/` (Prometheus rules, Grafana, Alertmanager, collector, Loki, Tempo), `docker-compose.monitoring.yml` | telemetry |

- **`type:*`** from the Conventional Commit type of the title: `feat` ->
  `type:feature`, `fix` -> `type:bug`, `docs` -> `type:docs`, `ci` and
  `build` -> `type:ci`, `chore`, `refactor`, `test`, `perf`, `style` ->
  `type:chore`. A `!` before the colon adds `breaking-change`. Other titles
  (for example `Revert "..."`) get no type; add one by hand.
- **Ownership.** A label counts as automatic when its latest `labeled` event
  was by `github-actions[bot]`. The workflow only removes automatic labels:
  a title edit replaces an automatic `type:*`, and an automatic
  `breaking-change` goes when the `!` does. A `type:*` added by a person or
  another app wins: automatic `type:*` labels are then removed on the next
  run and nothing is added. Override in one command so no run sees two
  types: `gh pr edit N --add-label type:security --remove-label type:bug`.
- **release-please PRs** skip the labeler (their changelog and version files
  would add every area) and get `type:chore` from the title plus `area:ci`.

Trigger: `pull_request`. GitHub restricts `pull_request_target` on public
repositories by default, and the labeler does not need it: for a PR from a
branch of this repository the `GITHUB_TOKEN` can write labels. The two
cases with a read-only token are skipped by the job's `if`:

- **Dependabot PRs**: every entry in `.github/dependabot.yml` sets `labels`
  (`type:chore` plus the same areas `labeler.yml` would give that
  directory, the union of them for the grouped Go entry), so Dependabot
  labels its own PRs. That replaces Dependabot's
  default `dependencies` label.
- **Fork PRs**: label them by hand.

No step checks out or executes PR code: the labeler lists files through the
API, and the title is read as data inside `actions/github-script`.
Permissions are `contents: read` and `pull-requests: write`; no secrets.

Changing the mapping: edit `.github/labeler.yml` (globs are
[minimatch](https://github.com/isaacs/minimatch), `dot` on; `!` excludes
inside `all-globs-to-any-file`) and, for a new area, add the label to
`labels.json` and run `labels.sh`. Keep the `labels` of the matching
entries in `.github/dependabot.yml` in line. The PR that changes the mapping
is labeled with its own version of it. Relabel an open PR after a mapping
change by pushing to it or editing its title.

## Project "Recess"

A user-level Project (v2) owned by the repository owner, linked to both
repositories: https://github.com/users/BMogetta/projects/1 (private by
default; visibility is under the project's Settings).

Fields:

| Field | Type | Values |
|---|---|---|
| Status | single select (built in) | Needs owner, Ready, In progress, In review, Done, Parked |
| Priority | single select | P0 (drop everything), P1, P2, P3, P4 (nice to have) |
| Area | single select | backend, frontend, games, bots, security, ci, deploy, docs, telemetry |
| Repository | built in | Filled automatically; use it instead of a custom Repo field |
| Phase | text | Free text, for example a roadmap phase |

Views (created by `project.sh` with layout and filter): **Board** (board by
Status), **Needs owner** (`is:open label:needs-decision`), **By priority**,
**By area** (both `is:open`), **In progress** (`status:"In progress","In review"`).

Built-in workflows already enabled on a new project: *Item closed* and
*Pull request merged* (set Status to Done), *Auto-close issue*, *Auto-add
sub-issues to project*.

## Backups

The scripts recreate configuration, not data. `backup.sh` exports, as JSON,
what they cannot recreate: issues, pull requests, issue and review comments,
releases, labels and milestones of both repositories, and the Project's
fields and items. Run it by hand every quarter and before archiving a
repository, and keep the output outside the repo:

```bash
bash scripts/github/backup.sh --out ~/recess-backups
```

It only reads, with the `repo` and `project` scopes. GitHub's migration
archive would be a single file, but for a user account it needs `admin:org`,
which no agent token should carry. Not covered: code (every clone has it),
attachments, review summaries, and secrets, whose values GitHub never
returns: they are recreated from the [Secrets](#secrets) table and the
deploy repository's own docs.

## Manual steps the API cannot do

The GraphQL API creates views and sets their filter, but cannot set group-by,
sort or the board column field, and it can only list or delete built-in
workflows, not enable or configure them. `project.sh` prints a `MANUAL` line
for each of these that is still missing.

Open the project (Your profile > Projects > Recess) and:

1. **View "By priority": sort by Priority.** Click the view tab > the view's
   dropdown arrow > Sort by > Priority (ascending) > Save changes.
2. **View "By area": group by Area.** Click the view tab > dropdown arrow >
   Group by > Area > Save changes.
3. **Workflow "Item added to project".** Top-right `...` menu > Workflows >
   *Item added to project* > Edit > When: Issue (leave pull requests
   unticked) > Set value: Status = Ready > Save and turn on workflow.
   Issues that need an owner decision are then moved to Needs owner (the
   `/new-issue` command does it with `issue-status.sh`).
4. **Workflow "Pull request linked to issue".** Workflows > *Pull request
   linked to issue* > Edit > Set value: Status = In review > Save and turn
   on workflow.
5. **Check the defaults.** Workflows > *Item closed* and *Pull request
   merged*: Status = Done, both on.
6. **Auto-add from `recess`.** Workflows > *Auto-add to project* > Edit >
   Repository: `recess` > Filter: `is:issue,pr is:open` > Save and turn on
   workflow. The free plan allows one auto-add workflow, so `recess-deploy`
   has none: its issues are added when they are created (`/new-issue` runs
   `bash scripts/github/issue-status.sh N "Ready" --repo BMogetta/recess-deploy`).
   On a paid plan, duplicate the workflow for `recess-deploy` with the same
   filter. Auto-add only picks up items created or updated after it is
   turned on.
7. **Codecov GitHub App.** Install https://github.com/apps/codecov on the
   owner account with *Only select repositories* > `recess` (not
   `recess-deploy`, which uploads no coverage). Uploads work with
   `CODECOV_TOKEN` alone, but without the app Codecov warns on every PR and
   cannot reliably post its comments and statuses. Apps cannot be installed
   from a script.
8. **Optional**: Settings > Actions > General > Fork pull request workflows
   > "Require approval for all external contributors", then set
   `approval_policy` to `all_external_contributors` in
   `actions-settings.json`.

## Work flow

1. **Intake.** Every change starts as an issue (forms in
   `.github/ISSUE_TEMPLATE/`: bug, feature, decision, play-test feedback
   round), with Context, Scope and Acceptance criteria, one `type:*` and
   one or more `area:*` labels. Code issues go to `recess`; cluster,
   manifests, Helm, ArgoCD and sealed secrets to `recess-deploy`. Blank
   issues are disabled.
2. **Needs decision.** If an owner choice is needed, label `needs-decision`
   and set Status to Needs owner. The owner answers in a comment, removes
   the label and moves it to Ready (or Parked, or closes it). Nobody starts
   work on `needs-decision`, `blocked` or `parked` items.
3. **In progress.** Whoever starts an issue (human or agent) sets Status to
   In progress (`bash scripts/github/issue-status.sh N "In progress"`) and
   branches from `origin/main` as `<type>/<N>-<slug>`.
4. **Pull request.** The body starts with `Closes #N`
   (`Closes BMogetta/recess-deploy#N` across repos) and follows the PR
   template: summary, scope, test plan, contract changes, rollback. The
   title is a Conventional Commit with a component scope. Labels are set by
   automation ([Pull request labels](#pull-request-labels)); the author
   checks them and adds `breaking-change` or `type:security` where the title
   cannot say it. Status moves to
   In review; once `CI Success` and CodeQL pass, auto-merge squashes it and
   the project moves the issue to Done.
5. **Release.** release-please keeps one combined release PR
   (`chore: release main`). Merging it creates one `<component>-v<version>`
   tag per released component, protected by the `release tags` ruleset;
   each tag runs `release.yml`, which publishes images and bumps
   `recess-deploy`.
6. **Security.** An open, exploitable weakness is never a public issue, PR
   description or commit message. It goes to a private security advisory
   (Security tab > Report a vulnerability, or Advisories > New draft for the
   owner). The fix PR describes the change neutrally; the advisory is
   published after the release. Hardening that is not an open weakness is a
   normal issue with `type:security`.
7. **Infra.** Work on the cluster lives in `recess-deploy` issues and PRs,
   tracked in the same project.

### Claude Code commands

`.claude/commands/` holds three project slash commands that walk an agent
through this flow; each asks before creating anything on GitHub:

- `/new-issue <description>`: picks the target repo (or stops and points to
  a private advisory), drafts title, Context / Scope / Acceptance criteria
  and labels, then creates the issue and sets its Status.
- `/start-issue <N>`: refuses blocked items, sets In progress, assigns,
  creates the `<type>/<N>-<slug>` branch.
- `/pr-for-issue <N>`: drafts the PR with `Closes #N` and the template
  sections, opens it after a yes and sets In review.

Personal Claude Code settings (`.claude/settings.local.json`) are ignored by
git; only shared project config is committed.
