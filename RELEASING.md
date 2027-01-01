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
     - pins vX.Y.Z@sha256:<digest> in
       infra/k8s/charts/go-service/values/<component>.yaml through a
       pull request in BMogetta/recess-deploy, waits for its checks and
       squash-merges it (see "Deploy pull requests")
           │
           ▼
   ArgoCD (k3s cluster, watching recess-deploy)
     - detects the values.yaml change on recess-deploy/main
     - syncs the new image (tag and digest)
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
  For `shared/` the `PR release scope` check guards this. A `feat`, `fix`
  or `perf` PR that changes Go code under `shared/` that ships in services
  (outside tests and test helpers) must also change a file under
  `services/` (each service that needs the change). A PR of those types that
  changes a `shared/schemas` file must change a file under every service
  that reads that schema at run time, and the check fails naming the ones
  it does not change. Every image embeds the whole `shared/schemas`
  directory, so a service that is not released keeps the old copy: adding a
  game to `defs/game_id.json` with only game-server changed would leave
  user-service refusing the new id as a favourite game. Either case can
  carry the `shared-no-release` label instead when no service needs a
  release.

  Which service reads which schema comes from
  `.github/schema-consumers.json`. `TestSchemaConsumers` in
  `shared/schemas` generates it from the code: the schema names that appear
  as string literals (`validate("upsert_profile.request")`,
  `"defs/game_id.json"`) in the non-test Go packages each
  `services/<name>/cmd/server` imports, shared packages included, plus every
  schema those `$ref`. The `Release scope map` CI job fails when the file
  drifts; regenerate it with
  `go test ./shared/schemas -run TestSchemaConsumers -update`. Code must
  name a schema with a full literal for the map to see it; a literal that
  looks like a schema name but names no file fails the test. Schemas no
  service reads (response schemas, which only the frontend's generated Zod
  types use) require no service. The frontend is released when
  `make gen-types` changes `schema-generated.zod.ts`; a schema edit that
  changes nothing generated (a description) releases nothing.

  The check reads the map from the base branch when it runs and does not
  re-run when the base moves. A reader added on `main` after a PR's last
  run is not required of that PR; re-run the check before merging a schema
  PR that sat while other schema work merged.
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
parallel (concurrency is per tag), and each run opens and merges its own
recess-deploy pull request (see "Deploy pull requests"), so a full
9-component batch takes about as long as the slowest single release plus the
recess-deploy checks.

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
   - each run opens a recess-deploy pull request that pins the new tag and
     its digest, and merges it once the recess-deploy checks pass

5. ArgoCD picks up the merged bumps on its next poll (~3 min) and syncs the
   new images.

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
per tag; runs for different components each open their own recess-deploy
pull request and edit only their own values file, so they merge in any order
(see "Deploy pull requests" for conflicts and failures).

## Deploy pull requests

The last step of `release.yml` (service and frontend images) and of
`db-migrate-image.yml` (the migrations image, builds from `main` only) runs
`scripts/deploy-bump-pr.sh` in a checkout of `recess-deploy`, with the
`recess-deploy-bot` App token:

1. Branch `release-bot/<component>-v<X.Y.Z>` (or
   `release-bot/db-migrations-sha-<short>`) is created from the current
   `recess-deploy/main`. One branch per release, so parallel releases never
   push to the same ref.
2. The edit, made with `yq` so comments stay:
   - a service or the frontend: `image.tag` in
     `infra/k8s/charts/go-service/values/<component>.yaml` becomes
     `v<X.Y.Z>@sha256:<digest>`, the digest the build step pushed and
     cosign signed. The chart renders `<repository>:<tag>`, so the pod spec
     reads `repo:vX.Y.Z@sha256:...` and the runtime pulls by digest.
   - migrations: in `infra/k8s/data/db-migrations/job.yaml`, the Job name
     becomes `db-migrations-sha-<short>` and the `migrate` container image
     `ghcr.io/<owner>/recess-db-migrate:sha-<short>@sha256:<digest>`. The new
     name makes ArgoCD create and run a new Job once.
3. The commit (`chore(<component>): deploy v<X.Y.Z>`, author
   `recess-deploy-bot[bot]`, no `[skip ci]`) is force-pushed to that branch
   and a pull request to `main` is opened, or the open one from an earlier
   attempt is reused.
4. The step waits for every check run on the pull request's head commit
   (today the `validate` job of recess-deploy's `Validate` workflow, which
   runs on every pull request) to finish, up to 25 minutes. Success, neutral
   and skipped pass. A failed check, or no check run at all within 5 minutes
   (the checks did not start), stops the step and leaves the pull request
   open; nothing merges unvalidated.
5. The pull request is squash-merged with the head sha it checked. If the
   merge is refused (405: not mergeable, 409: the head moved), the branch is
   rebuilt from the new `main`, the edit re-applied, the checks awaited again
   (4 attempts). The branch is deleted after the merge.

Guards against moving a pin backwards, since two runs for the same target
can finish in either order:

- A service release lower than the version `main` pins, by SemVer
  precedence (`v0.7.0-alpha.1` < `v0.7.0-alpha.2` < `v0.7.0`), is skipped
  with a warning and merges nothing.
- The migrations pin only moves to a commit that descends from the one
  `main` pins now (`git merge-base --is-ancestor`), because golang-migrate
  fails against a database ahead of the image's migrations.
  `db-migrate-image.yml` also runs one build at a time.

`scripts/deploy-bump-pr.test.mjs` runs both guards and the SemVer order
against a temporary deploy repository and a fake GitHub API, and
`scripts/release-workflows.test.mjs` checks release.yml's tag parsing and
cd.yml's service list and job name (CI's Release scripts job).

Migrations deploy on their own: every merge to `main` that changes
`shared/db/` reaches the cluster without waiting for a service release, while
the running services are still the previous release. A migration must keep
working with them (add columns and tables, backfill, grant), and a drop or
rename that the current release still uses waits until the release that
stops using it is deployed.

When nothing changes (the pin is already there, or a guard skipped it) the
step closes a leftover pull request from that branch and succeeds.

Recess-deploy is private on the free plan: no branch protection, no GitHub
auto-merge. The workflow is what waits for the checks before merging; nothing
stops a person from merging a bump pull request early.

### When the step fails

The image is already published and signed when this step runs. Prefer
finishing the bump by hand over re-running the job: a re-run rebuilds and
re-pushes the version tag with a new digest.

- **A check failed or timed out**: the pull request stays open in
  recess-deploy. Fix the cause there (push to the same branch), let the
  checks pass and squash-merge it. Do not re-run the job meanwhile: a re-run
  force-pushes the `release-bot/*` branch again and drops those commits.
- **No pull request exists** (the token, the push or the API failed): make
  the change by hand. Get the digest from the run log (`Build and push`
  step, `digest` output) or from the registry:

  ```bash
  docker buildx imagetools inspect ghcr.io/<owner>/recess-<component>:v<X.Y.Z> --format '{{.Manifest.Digest}}'
  ```

  Then, in a recess-deploy branch, set `image.tag` to
  `v<X.Y.Z>@sha256:<digest>` in the component's values file (for
  migrations, the Job name and image as in step 2 above), open a pull
  request and merge it once `Validate` passes. The tag alone (without
  `@sha256:...`) also deploys, but leaves the image unpinned.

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
2. In recess-deploy, revert the squash commit of the bad release's deploy
   pull request (its title is `chore(<component>): deploy v<X.Y.Z> (#N)`;
   older bumps read `chore(<component>): bump image.tag to v<X.Y.Z> [skip ci]`),
   which restores the previous `tag@digest`, or set `image.tag` in the values
   file to the previous `v<X.Y.Z>@sha256:<digest>` by hand, through a pull
   request.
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

ArgoCD values pin the exact `vX.Y.Z` tag plus its digest
(`vX.Y.Z@sha256:...`, set by the deploy pull request). The tag keeps the
values readable; the digest is what the runtime pulls, so a re-pushed tag
cannot change what runs. Never use `:latest` in k8s manifests.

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
