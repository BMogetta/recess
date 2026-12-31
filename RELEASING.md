# Releasing

This document describes the end-to-end release flow for Recess deployables.

## Overview

```
commit to main (touching files under a component's directory)
           │
           ▼
   release-please opens or updates ONE combined release PR covering
   every component with unreleased changes
           │
           ▼
   merge the release PR
           │
           ▼
   release-please creates one tag per released component:
   <component>-v<X.Y.Z>
           │
           ▼
   .github/workflows/release.yml (in recess), one run per tag, in parallel
     - builds the arm64 image natively on an ubuntu-24.04-arm runner
       (no QEMU emulation)
     - scans with Trivy: fixable CRITICAL and HIGH findings fail the release; lower severities do not block and are not uploaded
     - pushes vX.Y.Z + vX.Y + latest tags to ghcr.io
     - emits SLSA provenance + SPDX SBOM
     - cosign-signs the image digest
     - mints a GitHub App install token (recess-deploy-bot)
     - bumps infra/k8s/charts/go-service/values/<component>.yaml
       in BMogetta/recess-deploy and pushes directly to its main
       (rebase and retry with backoff if a parallel release won the push)
           │
           ▼
   ArgoCD (k3s cluster, watching recess-deploy)
     - detects the values.yaml change on recess-deploy/main
     - syncs the new tag
     - rolling update on the cluster
```

## Components and tags

| Component | Package path | Release tag format |
|---|---|---|
| game-server | `services/game-server` | `game-server-vX.Y.Z` |
| auth-service | `services/auth-service` | `auth-service-vX.Y.Z` |
| user-service | `services/user-service` | `user-service-vX.Y.Z` |
| chat-service | `services/chat-service` | `chat-service-vX.Y.Z` |
| rating-service | `services/rating-service` | `rating-service-vX.Y.Z` |
| match-service | `services/match-service` | `match-service-vX.Y.Z` |
| notification-service | `services/notification-service` | `notification-service-vX.Y.Z` |
| ws-gateway | `services/ws-gateway` | `ws-gateway-vX.Y.Z` |
| frontend | `frontend` | `frontend-vX.Y.Z` |

## How release-please assigns commits

Release-please is **path-based**, not scope-based. A commit belongs to every
component whose package path contains at least one file the commit changed.
The commit scope only affects how the line reads in the changelog:

- `feat(auth-service): ...` that also edits `services/game-server/...` shows
  up in both changelogs and bumps both components.
- A commit that only touches `shared/`, `docs/`, `.github/` or other paths
  outside the package paths releases nothing, whatever its scope.
  For `shared/` the `PR release scope` check guards this: a `feat`, `fix`
  or `perf` PR that changes code under `shared/` that ships in services (Go
  outside tests and test helpers, plus the embedded `shared/schemas` JSON)
  must also change a file under `services/` (each service that needs the
  change), or carry the `shared-no-release` label when no service needs a
  release.
- The commit type decides whether and how much to bump. A component is only
  released when at least one of its commits lands in the changelog (`feat`,
  `fix`, `perf`, `refactor`, `docs`, or any breaking change); `chore`, `ci`,
  `test`, `build` and `style` commits alone release nothing. `feat` bumps
  minor, the other changelog types bump patch, and `!` or a
  `BREAKING CHANGE` footer bumps major, also for `0.x` versions
  (`bump-minor-pre-major` is not set), so a breaking change takes
  `0.6.0-alpha.1` to `1.0.0-alpha.1`.

## Architecture

One config and one manifest at the repo root cover all 9 components:

```
release-please-config.json      # packages, release types, changelog sections
.release-please-manifest.json   # current version of each package path
```

`separate-pull-requests` is `false`, so release-please keeps a single release
PR (branch `release-please--branches--main`) that bumps every component with
unreleased changes. Each component keeps its own version, its own
`CHANGELOG.md` in its directory (`services/<component>/CHANGELOG.md`,
`frontend/CHANGELOG.md`) and its own tag (`include-component-in-tag: true`).
The `release-please.yml` workflow is one job that runs on every push to
`main`.

The workflow uses a GitHub App token (not `GITHUB_TOKEN`) so that the tags it
creates fire `release.yml`. Merging the combined PR creates every tag at once
and starts one `release.yml` run per tag. Runs for different tags proceed in
parallel (concurrency is per tag), and the recess-deploy push in each run
rebases and retries when another release pushed first (see below), so a full
9-component batch takes about as long as the slowest single release.

## Versions

The root manifest holds the version each component was last released at. The
first commit after a release that touches a component's path makes
release-please add that component to the combined PR. History is resolved
from the latest `<component>-v*` release of each component, so no
`bootstrap-sha` is configured. A new component needs a package entry in the
config and a seed version in the manifest.

## Making a release

1. Write conventional commits as usual (see "How release-please assigns
   commits" above for what ends up in which component):
   ```
   feat(game-server): add ranked tiebreaker rule
   fix(chat-service): dedupe dm_read notifications
   feat(frontend)!: drop /legacy-room route
   ```

2. Merge to `main`.

3. Release-please opens (or updates) the PR titled `chore: release main`. Its
   body has one collapsible section per component with the new version and
   changelog. Review it, then merge.

4. Merging the release PR triggers:
   - release-please creates a GitHub release and tag `<component>-v<X.Y.Z>`
     for every component in the PR
   - one `.github/workflows/release.yml` run per tag builds and publishes the
     image
   - each run commits an image.tag bump directly to `recess-deploy/main`
     with `[skip ci]`

5. ArgoCD picks up the bumps on its next poll (~3 min) and syncs the new tags.

### What runs when the release PR merges

The release PR itself runs every pull request check, like any other PR:
`paths-ignore` in `ci.yml` applies only to pushes.

On the push to `main`, CI is skipped when every changed file is a
`CHANGELOG.md`, `.release-please-manifest.json` or
`release-please-config.json` (`paths-ignore` in `ci.yml`). The Go services
use release type `go`, which changes only the changelog, but the frontend
uses release type `node`, which also bumps `frontend/package.json` and
`frontend/package-lock.json`. So:

- A release that includes the frontend runs CI on the merge push. Its
  change detection selects the frontend, and the `CD` job then builds
  `:latest` / `:<sha>` images for the frontend and every released service
  (see "Main builds" below).
- A release of services only skips CI, and CD with it. The changelog
  changes are picked up by the next push to `main` that runs CI, whose CD
  diff runs from the last build and rebuilds those services then.

The other `push` workflows on `main` have no `paths-ignore` and run on
every release merge: Release Please (which creates the tags), E2E, CodeQL
and Scorecard. Path-filtered ones (`govulncheck.yml`,
`db-migrate-image.yml`, `trivy-images.yml`) never match a release PR.
`release.yml` runs once per tag, whatever CI does.

Releases are safe to run in parallel. `release.yml` serializes runs only
per tag; runs for different components race on the push to
`recess-deploy/main`, and the bump step handles that: when the push is
rejected it fetches and rebases onto the new tip (`git pull --rebase` in two
steps) and retries with capped exponential backoff plus jitter (8 attempts
over two to three minutes). Each component edits only its own values file, so
releases of different components never conflict. Two releases of the same
component in flight at once can: the later rebase stops with a `Deploy bump
failed` error rather than overwrite the other tag. When the bump step fails,
the image is already published and signed, so bump
`infra/k8s/charts/go-service/values/<component>.yaml` in recess-deploy by
hand. Prefer that over re-running the job, which rebuilds and re-pushes the
version tag with a new digest.

If some tags are missing after merging the release PR (release-please creates
them one by one and stops at the first error), re-run the Release Please
workflow: it skips releases that already exist and creates the rest. Until
then it does not open a new release PR.

## Partial releases

The combined PR is all or nothing: merging it releases every component it
lists. Releasing a component whose only change is a changelog entry is
harmless, so the normal answer is to merge the whole PR.

If you ever need to ship only some components:

1. Close the combined release PR.
2. In a PR, set `"separate-pull-requests": true` in
   `release-please-config.json` and merge it. On that push release-please
   opens one PR per component (`chore(main): release <component> <version>`).
3. Merge only the per-component PRs you want; each fires its own
   `release.yml` run.
4. In a PR, set `"separate-pull-requests"` back to `false` and merge it.
   Release-please opens a new combined PR for the remaining components.
5. Close the leftover per-component PRs; the combined PR supersedes them.

## Rolling back

The cluster runs whatever `image.tag` says in
`infra/k8s/charts/go-service/values/<component>.yaml` on `recess-deploy/main`
(the frontend has a values file there too). Rolling back means pointing that
tag at the previous version; nothing in this repository changes what runs.

1. Find the previous version: the component's `CHANGELOG.md` or
   `gh release list` (tags `<component>-v<X.Y.Z>`). Its image is still in
   GHCR, already signed.
2. In recess-deploy, revert the bump commit of the bad release (its message
   is `chore(<component>): bump image.tag to v<X.Y.Z> [skip ci]`), or set
   `image.tag` in the values file to the previous `v<X.Y.Z>` by hand, and
   push it to `main`.
3. ArgoCD picks up the change on its next poll (~3 min) and rolls the
   Deployment back to the previous image. Check that the component's
   Application in ArgoCD is Synced and Healthy on the previous tag.

Things a rollback does not undo:

- Database migrations. They are applied by the `db-migrations` Job, not by
  the service image, so the previous image runs against the newer schema.
  Check that it can before rolling back.
- The release itself. The tag, the GitHub release and the changelog entry
  stay. Reverting the release PR in this repository after the tag exists
  changes none of that and deploys nothing. Ship the fix as a new release;
  its bump moves `image.tag` forward again.

## Pre-releases

Every component is on an alpha track: the manifest versions carry an
`-alpha.1` suffix. Release-please keeps the suffix as it is on every bump and
never increments it, so `feat` takes `0.6.0-alpha.1` to `0.7.0-alpha.1` and
`fix` takes it to `0.6.1-alpha.1`. To leave the alpha track, or to move to
another pre-release, set the version with a `Release-As: <version>` footer
in a commit that touches the component.

## Main builds (cd.yml)

Separate from releases, `cd.yml` runs on every push to `main` as the `CD`
job of the CI run, once `CI Success` passed, and publishes `:latest` and
`:<sha>` images for the components that changed (Trivy gate, SBOM,
provenance, cosign signature). Pull requests never reach it.
Nothing deploys them: the cluster runs only the `vX.Y.Z` tags from
`release.yml`. They give a signed image per main commit and keep the
GitHub Actions build cache warm for `release.yml`.

A component is built when a file in its `.github/paths-filters.yml` group
differs between the pushed commit and the commit the last successful
automatic CD run built. That commit is the head of the newest successful
push run of CI on `main` that contains the `CD / Detect changes` job, found
through the runs API: a CI run succeeds only when every job, CD included,
succeeded. Comparing against the last build, not the previous commit, keeps
changes from being lost when a pending CI run on `main` is replaced by a
newer push, a run is cancelled or a CD build fails. When no earlier build
is found (the first run after CD moved into CI), every component is built.
`main` CI runs never cancel in progress, so a newer push waits for the
current run's CD instead of interrupting an image push.

Consequences of diffing against the last build:

- A release merge rebuilds every released component once, on that push or
  the next one. Build time only. Each service's `CHANGELOG.md` sits in its
  filter group (`services/<component>/**`), and the frontend's
  `package.json` in the frontend group. Whether CI, and with it CD, runs on
  the merge itself depends on the components released: see "What runs when
  the release PR merges".
- While one component keeps failing (for example a new fixable CVE in the
  Trivy gate), every automatic run is red, the base does not move, and each
  push rebuilds everything changed since the last green run. Fix the failure
  and push, or re-run the failed jobs once fixed. A manual `target=all` run
  does not move the base: only automatic runs count.

Manual runs (Actions > CD > Run workflow):

- `target`: one component, `all-services`, `all`, or `changed` (the same
  detection as a push).
- `base`: only with `changed`, a full commit sha to diff against instead of
  the last automatic build.
- `dry_run`: print the detected targets in the run summary and build
  nothing. Dry runs use their own concurrency group, so they never delay an
  automatic run. A non-dry manual run shares `cd-main` with the automatic
  one: either replaces the other while it is still queued (a replaced
  automatic run shows its CI run as cancelled, and the next push builds
  what it missed). On a branch, pass the branch's merge-base with main as
  `base` to see what merging it would build:
  `gh workflow run cd.yml --ref <branch> -f target=changed -f dry_run=true -f base=$(git merge-base origin/main <branch>)`.
  Without `base`, the diff runs from the last main build, so main commits
  the branch lacks show up as changes too.

## Image vulnerability scanning

Trivy runs in three places, with different jobs:

| Workflow | When | Role | Code scanning |
|---|---|---|---|
| `release.yml` | every release tag | gate: a finding stops the push | category `trivy-release-<component>`, on the tag ref |
| `cd.yml` | changed components on main | gate before the `:latest` / `:<sha>` push | none (log only) |
| `trivy-images.yml` | daily, on dispatch, and when the workflow changes | report all 9 images built from main, never fails | category `trivy-<component>`, on `main` |

The code scanning tool status page only tracks the default branch. A
configuration that stops uploading on `main` is shown as "Code Scanning
results may be out of date" and the repo gets the banner "Trivy is reporting
errors". Tag uploads from `release.yml` do not count there, so
`trivy-images.yml` scans every image on a schedule to keep each `main`
configuration fresh.

If the banner comes back, open Security and quality > Code scanning > Tools >
Trivy, check which configuration has the oldest "last scan", and look at the
last `trivy-images.yml` run for it. A configuration whose workflow no longer
uploads (for example after a rename) stays in error until it is deleted from
that page (configuration menu > Delete configuration).

## GHCR image URL pattern

```
ghcr.io/<repo-owner>/recess-<component>:v<X.Y.Z>   # exact version
ghcr.io/<repo-owner>/recess-<component>:v<X.Y>     # floating minor
ghcr.io/<repo-owner>/recess-<component>:latest     # always latest
```

The floating minor comes from the version core, so a prerelease moves it
too: `0.4.1-alpha.1` publishes `:v0.4.1-alpha.1`, `:v0.4` and `:latest`.

ArgoCD values should pin to the exact `vX.Y.Z` tag (set by the bump step).
Never use `:latest` in k8s manifests — it defeats the whole point of pinning.

## Image labels

Every image (8 services, frontend, `recess-db-migrate`) carries the standard
OCI labels, set at build time by `scripts/oci-labels.sh`:

| Label | Value |
|---|---|
| `org.opencontainers.image.version` | the image's primary tag: `vX.Y.Z` from `release.yml`, the commit sha from `cd.yml`, `sha-<short>` for `recess-db-migrate` |
| `org.opencontainers.image.revision` | full commit sha the image was built from |
| `org.opencontainers.image.source` | `https://github.com/BMogetta/recess` |
| `org.opencontainers.image.created` | build time (UTC, RFC 3339) |
| `org.opencontainers.image.title` | `recess-<component>` |
| `org.opencontainers.image.description` | one line per component |

To check which commit a running or published image came from:

```bash
docker pull ghcr.io/<repo-owner>/recess-<component>:v<X.Y.Z>
docker image inspect ghcr.io/<repo-owner>/recess-<component>:v<X.Y.Z> \
  --format '{{ index .Config.Labels "org.opencontainers.image.version" }} {{ index .Config.Labels "org.opencontainers.image.revision" }}'
```

GHCR shows the description and links the source repository on the package
page. The frontend also shows the version in the app (VersionBadge, bottom
corner).

## Moving to a new repository

The config has no `bootstrap-sha` because history is resolved from each
component's latest release (see "Versions"). If the code moves to a new
repository without its tags and releases, release-please has no prior
release to start from and walks back through the history up to its commit
search depth. In that case add a `bootstrap-sha` (the first commit of the new
repository) to `release-please-config.json` before the first push; every
component is then seeded from the manifest.
