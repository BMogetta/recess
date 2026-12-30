#!/usr/bin/env bash
# Export what the setup scripts cannot recreate, as JSON: issues, pull
# requests, issue and review comments, releases, labels and milestones of
# --repo and --deploy-repo, plus the items and fields of the Project.
# Run it by hand, for example every quarter and before archiving a repo.
#
# Read-only, with paginated REST reads. The token needs the `repo` scope (and
# `project` for the Project export). GitHub's migration archive would be one
# file, but for a user account it needs the `admin:org` scope, which agent
# sessions must not hold.
#
# Not included: pull request review summaries (inline review comments are),
# attachments, Actions secrets and variables (GitHub never returns their
# values; docs/github-setup.md lists them so they can be set again), and
# code, which every clone already holds.
#
# Usage: bash scripts/github/backup.sh --out DIR [--repo O/N] [--deploy-repo O/N]
#   DIR must be outside the repository; files land in DIR/<UTC date>/.

# jq programs use $variables inside single quotes on purpose.
# shellcheck disable=SC2016
# shellcheck source=scripts/github/lib.sh
source "$(dirname "$0")/lib.sh"
parse_common_args "$@"
require_tools

OUT=""
set -- "${EXTRA_ARGS[@]+"${EXTRA_ARGS[@]}"}"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --out) OUT="$2"; shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done
[[ -n "$OUT" ]] || { echo "missing --out DIR" >&2; exit 2; }

repo_root="$(cd "$(git -C "$GH_SETUP_DIR" rev-parse --show-toplevel)" && pwd -P)"
# Resolve --out without creating it: walk up to the nearest existing parent.
probe="$OUT"; rest=""
while [[ ! -d "$probe" ]]; do rest="/$(basename "$probe")$rest"; probe="$(dirname "$probe")"; done
out_abs="$(cd "$probe" && pwd -P)$rest"
case "$out_abs/" in
  "$repo_root/"*) echo "--out must be outside the repository" >&2; exit 2 ;;
esac
dest="$out_abs/$(date -u +%Y-%m-%d)"

if [[ "$DRY_RUN" -eq 1 ]]; then
  log "DRY-RUN would export $REPO and $DEPLOY_REPO and the Project to $dest"
  exit 0
fi
mkdir -p "$dest"

for repo in "$REPO" "$DEPLOY_REPO"; do
  rdir="$dest/${repo//\//_}"
  mkdir -p "$rdir"
  log "Exporting $repo"
  # name|endpoint; the issues list also holds pull requests (pull_request key).
  for spec in \
    "issues|issues?state=all&per_page=100" \
    "pulls|pulls?state=all&per_page=100" \
    "issue-comments|issues/comments?per_page=100" \
    "review-comments|pulls/comments?per_page=100" \
    "releases|releases?per_page=100" \
    "labels|labels?per_page=100" \
    "milestones|milestones?state=all&per_page=100"; do
    name="${spec%%|*}"
    gh api --paginate --slurp "repos/$repo/${spec#*|}" | jq 'add // []' >"$rdir/$name.json"
    log "  saved   $name.json ($(jq length "$rdir/$name.json"))"
  done
done

owner="${REPO%%/*}"
title="$(jq -r .title "$GH_SETUP_DIR/project.json")"
number="$(gh project list --owner "$owner" --format json --jq ".projects[] | select(.title == \"$title\") | .number")"
if [[ -n "$number" ]]; then
  gh project field-list "$number" --owner "$owner" --format json >"$dest/project-fields.json"
  gh project item-list "$number" --owner "$owner" --format json --limit 5000 >"$dest/project-items.json"
  log "  saved   project-fields.json, project-items.json ($(jq '.items | length' "$dest/project-items.json") items)"
else
  log "  note    no Project titled '$title' under $owner; skipped"
fi

log "Backup written to $dest"
