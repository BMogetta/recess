#!/usr/bin/env bash
# deploy-bump-pr.sh: pin a freshly published image (tag plus digest) in the
# deploy repository through a pull request, wait for that pull request's
# checks and squash-merge it. Run by release.yml (service and frontend
# images) and db-migrate-image.yml (the migrations image).
#
# Usage, from the root of a recess-deploy checkout whose `origin` can push:
#   deploy-bump-pr.sh service <component> <tag> <digest>
#   deploy-bump-pr.sh migrations <tag> <digest> <image-repository>
#
#   component         game-server, ..., ws-gateway or frontend
#   tag               the image tag just pushed (v1.2.3-alpha.1, sha-abc1234)
#   digest            the pushed manifest digest (sha256:...)
#   image-repository  ghcr.io/<owner>/recess-db-migrate
#
# Environment:
#   GH_TOKEN         App installation token for the deploy repo: contents
#                    write, pull requests write, checks read
#   DEPLOY_REPO      owner/name of the deploy repo
#   APP_SLUG         the App's slug, for the commit author
#   SOURCE_DIR       migrations only: a full-history checkout of this repo,
#                    used to refuse moving the migrations image backwards
#   CHECKS_TIMEOUT   seconds to wait for checks to finish (default 1500)
#   CHECKS_GRACE     seconds to wait for a first check run to appear; with
#                    none by then the checks did not start and nothing
#                    merges (default 300)
#   MAX_ATTEMPTS     merge attempts, each on a branch rebuilt from the new
#                    main (default 4)
#
# Every release uses its own branch (release-bot/<component>-<tag>), so
# parallel releases never push to the same ref. Different components edit
# different files and merge cleanly in any order. When a merge is refused
# (main moved under a conflicting change, or the head changed), the branch is
# rebuilt from the new main, the edit re-applied and the checks awaited again.
# A release older than what main already pins is skipped, not merged.
set -euo pipefail

usage() {
  echo "usage: $0 service <component> <tag> <digest>" >&2
  echo "       $0 migrations <tag> <digest> <image-repository>" >&2
  exit 2
}

[ "$#" -eq 4 ] || usage
kind="$1"
case "$kind" in
  service)
    component="$2"; tag="$3"; digest="$4"
    file="infra/k8s/charts/go-service/values/${component}.yaml"
    branch="release-bot/${component}-${tag}"
    title="chore(${component}): deploy ${tag}"
    ;;
  migrations)
    component="db-migrations"; tag="$2"; digest="$3"; image_repo="$4"
    file="infra/k8s/data/db-migrations/job.yaml"
    branch="release-bot/db-migrations-${tag}"
    title="chore(db-migrations): deploy ${tag}"
    : "${SOURCE_DIR:?SOURCE_DIR is required for migrations}"
    ;;
  *) usage ;;
esac

: "${GH_TOKEN:?GH_TOKEN is required}"
: "${DEPLOY_REPO:?DEPLOY_REPO is required}"
: "${APP_SLUG:?APP_SLUG is required}"
checks_timeout="${CHECKS_TIMEOUT:-1500}"
checks_grace="${CHECKS_GRACE:-300}"
max_attempts="${MAX_ATTEMPTS:-4}"

if ! [[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]; then
  echo "::error title=Deploy bump failed::digest '${digest}' is not a sha256 digest"
  exit 1
fi
pinned="${tag}@${digest}"

run_url="${GITHUB_SERVER_URL:-https://github.com}/${GITHUB_REPOSITORY:-}/actions/runs/${GITHUB_RUN_ID:-}"
body="Pins \`${component}\` to \`${pinned}\`.

Image built, scanned and cosign-signed by ${run_url}.
Opened and merged by the release workflow once the checks pass."

resp="$(mktemp)"
trap 'rm -f "$resp"' EXIT
status=""

# api METHOD PATH [JSON]: the response body lands in $resp, the HTTP status
# in $status. Bodies are never printed: only their `message` on errors.
api() {
  local method="$1" path="$2" data="${3:-}"
  local args=(-sS -o "$resp" -w '%{http_code}' -X "$method"
    -H "Authorization: Bearer ${GH_TOKEN}"
    -H "Accept: application/vnd.github+json"
    -H "X-GitHub-Api-Version: 2022-11-28")
  if [ -n "$data" ]; then
    args+=(--data "$data")
  fi
  status="$(curl "${args[@]}" "https://api.github.com/${path}")" || status="000"
}

api_message() {
  jq -r '.message // "no message"' "$resp" 2>/dev/null || echo "unreadable response"
}

# semver_lt A B: true when version A is lower than B under SemVer
# precedence (build metadata ignored): the core first, then a prerelease is
# lower than its release, then prereleases compare with sort -V (alpha.2
# before alpha.10).
semver_lt() {
  local a="${1#v}" b="${2#v}"
  a="${a%%+*}"; b="${b%%+*}"
  local a_core="${a%%-*}" b_core="${b%%-*}" a_pre="" b_pre=""
  if [ "$a" != "$a_core" ]; then a_pre="${a#*-}"; fi
  if [ "$b" != "$b_core" ]; then b_pre="${b#*-}"; fi
  if [ "$a_core" != "$b_core" ]; then
    [ "$(printf '%s\n%s\n' "$a_core" "$b_core" | sort -V | head -n 1)" = "$a_core" ]
    return
  fi
  if [ "$a_pre" = "$b_pre" ] || [ -z "$a_pre" ]; then return 1; fi
  if [ -z "$b_pre" ]; then return 0; fi
  [ "$(printf '%s\n%s\n' "$a_pre" "$b_pre" | sort -V | head -n 1)" = "$a_pre" ]
}

# apply_edit: change the deploy file on the current branch. Sets `changed`
# to true when the file differs from main afterwards.
apply_edit() {
  changed=false
  if [ ! -f "$file" ]; then
    echo "::warning title=Deploy bump skipped::${file} does not exist in ${DEPLOY_REPO}."
    return 0
  fi

  if [ "$kind" = "service" ]; then
    local current current_tag
    current="$(yq '.image.tag' "$file")"
    current_tag="${current%%@*}"
    # Two releases of one component can run at once. Never let the one that
    # finishes last move the pin back to a lower version.
    if [[ "$current_tag" =~ ^v?[0-9] ]] && semver_lt "$tag" "$current_tag"; then
      echo "::warning title=Deploy bump skipped::${DEPLOY_REPO} already pins ${component} to ${current_tag}, newer than ${tag}."
      return 0
    fi
    PINNED="$pinned" yq -i '.image.tag = strenv(PINNED)' "$file"
  else
    local current current_ref current_tag current_rev
    current="$(yq '.spec.template.spec.containers[] | select(.name == "migrate") | .image' "$file")"
    current_ref="${current##*/}"
    current_ref="${current_ref#*:}"
    current_tag="${current_ref%%@*}"
    current_rev="${current_tag#sha-}"
    # golang-migrate fails on a database ahead of the image's migrations, so
    # the pin only moves to a descendant of the commit it pins now.
    if [ "$current_tag" != "$tag" ] && [ -n "$current_rev" ]; then
      if git -C "$SOURCE_DIR" cat-file -e "${current_rev}^{commit}" 2>/dev/null; then
        if ! git -C "$SOURCE_DIR" merge-base --is-ancestor "$current_rev" "${tag#sha-}"; then
          echo "::warning title=Deploy bump skipped::${DEPLOY_REPO} pins the migrations image to ${current_tag}, which ${tag} does not descend from."
          return 0
        fi
      else
        echo "::warning title=Deploy bump::${current_tag} is not a commit of this repository; replacing it with ${tag}."
      fi
    fi
    # The Job name carries the tag so a new tag creates a new Job that
    # ArgoCD runs once (see the comment at the top of job.yaml).
    NAME="db-migrations-${tag}" IMAGE="${image_repo}:${pinned}" yq -i '
      .metadata.name = strenv(NAME) |
      (.spec.template.spec.containers[] | select(.name == "migrate") | .image) = strenv(IMAGE)
    ' "$file"
  fi

  if ! git diff --quiet -- "$file"; then
    changed=true
  fi
}

# find_pr: number of the open pull request from $branch, or empty.
find_pr() {
  local owner="${DEPLOY_REPO%%/*}" head
  head="$(jq -rn --arg v "${owner}:${branch}" '$v | @uri')"
  api GET "repos/${DEPLOY_REPO}/pulls?state=open&head=${head}"
  if [ "$status" != "200" ]; then
    echo "::error title=Deploy bump failed::listing pull requests returned ${status}: $(api_message)" >&2
    return 1
  fi
  jq -r '.[0].number // empty' "$resp"
}

close_pr() {
  local pr="$1"
  api PATCH "repos/${DEPLOY_REPO}/pulls/${pr}" '{"state":"closed"}'
  api DELETE "repos/${DEPLOY_REPO}/git/refs/heads/${branch}"
}

# wait_checks SHA: wait until every check run on SHA has completed. Fails on
# any conclusion other than success, neutral or skipped, or on timeout.
# The deploy repo validates every pull request, so no check run within the
# grace period means its checks did not start: fail rather than merge
# unvalidated.
wait_checks() {
  local sha="$1" start now elapsed total pending failed
  start="$(date +%s)"
  while true; do
    now="$(date +%s)"
    elapsed=$((now - start))
    api GET "repos/${DEPLOY_REPO}/commits/${sha}/check-runs?per_page=100"
    if [ "$status" != "200" ]; then
      echo "::error title=Deploy bump failed::reading check runs returned ${status}: $(api_message). The App needs Checks read on ${DEPLOY_REPO}."
      return 1
    fi
    total="$(jq -r '.total_count' "$resp")"
    pending="$(jq -r '[.check_runs[] | select(.status != "completed")] | length' "$resp")"
    failed="$(jq -r '[.check_runs[] | select(.status == "completed" and (.conclusion | IN("success", "neutral", "skipped") | not)) | "\(.name) (\(.conclusion))"] | join(", ")' "$resp")"

    if [ -n "$failed" ]; then
      echo "::error title=Deploy bump failed::checks failed on ${DEPLOY_REPO}@${sha:0:7}: ${failed}"
      return 1
    fi
    if [ "$total" -gt 0 ] && [ "$pending" -eq 0 ]; then
      echo "All ${total} check(s) passed on ${sha:0:7} after ${elapsed}s"
      return 0
    fi
    if [ "$total" -eq 0 ] && [ "$elapsed" -ge "$checks_grace" ]; then
      echo "::error title=Deploy bump failed::no check run started on ${DEPLOY_REPO}@${sha:0:7} after ${elapsed}s"
      return 1
    fi
    if [ "$elapsed" -ge "$checks_timeout" ]; then
      echo "::error title=Deploy bump failed::checks on ${DEPLOY_REPO}@${sha:0:7} still running after ${elapsed}s"
      return 1
    fi
    sleep 15
  done
}

if [ "$branch" = "main" ]; then
  echo "::error::refusing to use main as the bump branch"
  exit 1
fi

api GET "users/${APP_SLUG}%5Bbot%5D"
if [ "$status" != "200" ]; then
  echo "::error title=Deploy bump failed::looking up the bot user returned ${status}: $(api_message)"
  exit 1
fi
bot_id="$(jq -r .id "$resp")"
git config user.name "${APP_SLUG}[bot]"
git config user.email "${bot_id}+${APP_SLUG}[bot]@users.noreply.github.com"

pr=""
for attempt in $(seq 1 "$max_attempts"); do
  git fetch --quiet origin main
  git checkout --quiet -B "$branch" FETCH_HEAD

  apply_edit
  if [ "$changed" != "true" ]; then
    echo "Nothing to merge in ${DEPLOY_REPO} for ${component} ${pinned}"
    pr="$(find_pr)"
    if [ -n "$pr" ]; then
      close_pr "$pr"
      echo "Closed the now empty pull request #${pr}"
    fi
    exit 0
  fi

  git add -- "$file"
  git commit --quiet -m "$title" -m "$body"
  # The branch belongs to this release alone; a retry replaces it.
  git push --quiet --force origin "HEAD:refs/heads/${branch}"
  head="$(git rev-parse HEAD)"

  pr="$(find_pr)"
  if [ -z "$pr" ]; then
    api POST "repos/${DEPLOY_REPO}/pulls" "$(jq -n --arg t "$title" --arg h "$branch" --arg b "$body" \
      '{title: $t, head: $h, base: "main", body: $b}')"
    if [ "$status" != "201" ]; then
      echo "::error title=Deploy bump failed::opening the pull request returned ${status}: $(api_message)"
      exit 1
    fi
    pr="$(jq -r '.number' "$resp")"
    echo "Opened ${DEPLOY_REPO}#${pr} for ${pinned}"
  else
    echo "Updated ${DEPLOY_REPO}#${pr} for ${pinned} (attempt ${attempt})"
  fi

  if ! wait_checks "$head"; then
    echo "::error title=Deploy bump failed::${DEPLOY_REPO}#${pr} is left open. The image is published and signed: fix and merge that pull request by hand."
    exit 1
  fi

  api PUT "repos/${DEPLOY_REPO}/pulls/${pr}/merge" "$(jq -n --arg s "$head" --arg t "${title} (#${pr})" --arg m "$body" \
    '{merge_method: "squash", sha: $s, commit_title: $t, commit_message: $m}')"
  case "$status" in
    200)
      echo "Merged ${DEPLOY_REPO}#${pr}: ${component} pinned to ${pinned}"
      # recess-deploy deletes merged branches itself; this covers a repo
      # without that setting (a 422 means it is already gone).
      api DELETE "repos/${DEPLOY_REPO}/git/refs/heads/${branch}"
      exit 0
      ;;
    405 | 409)
      # 405: not mergeable (main changed the same lines); 409: the head
      # moved. Rebuild the branch from the new main and try again.
      echo "::notice title=Deploy bump retry::merge of #${pr} refused (${status}: $(api_message)), attempt ${attempt}/${max_attempts}"
      sleep $((5 + RANDOM % 10))
      ;;
    *)
      echo "::error title=Deploy bump failed::merging ${DEPLOY_REPO}#${pr} returned ${status}: $(api_message). Merge it by hand."
      exit 1
      ;;
  esac
done

echo "::error title=Deploy bump failed::${DEPLOY_REPO}#${pr} could not be merged after ${max_attempts} attempts. The image is published and signed: merge or redo the bump by hand."
exit 1
