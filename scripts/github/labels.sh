#!/usr/bin/env bash
# Create or update the work-tracking labels from labels.json on both repos.
# Labels not listed in labels.json (GitHub defaults, Dependabot labels,
# release-please's "autorelease: *") are never touched or deleted.
#
# Usage: bash scripts/github/labels.sh [--repo O/N] [--deploy-repo O/N] [--dry-run]

# shellcheck source=scripts/github/lib.sh
source "$(dirname "$0")/lib.sh"
parse_common_args "$@"
require_tools

desired="$(jq -c '.[]' "$GH_SETUP_DIR/labels.json")"

sync_repo_labels() {
  local repo="$1" live name color desc cur enc
  log "Labels on $repo"
  live="$(gh api --paginate "repos/$repo/labels?per_page=100" --jq '.[] | {name, color, description}' | jq -s .)"
  while IFS= read -r label; do
    name="$(jq -r .name <<<"$label")"
    color="$(jq -r .color <<<"$label")"
    desc="$(jq -r .description <<<"$label")"
    cur="$(jq -c --arg n "$name" '.[] | select(.name == $n)' <<<"$live")"
    if [[ -z "$cur" ]]; then
      if change "create label '$name' on $repo"; then
        gh api -X POST "repos/$repo/labels" -f name="$name" -f color="$color" -f description="$desc" >/dev/null
      fi
    elif [[ "$(jq -r .color <<<"$cur")" != "$color" || "$(jq -r '.description // ""' <<<"$cur")" != "$desc" ]]; then
      if change "update label '$name' on $repo (color/description)"; then
        enc="$(jq -rn --arg n "$name" '$n | @uri')"
        gh api -X PATCH "repos/$repo/labels/$enc" -f color="$color" -f description="$desc" >/dev/null
      fi
    else
      ok "label '$name'"
    fi
  done <<<"$desired"
}

sync_repo_labels "$REPO"
sync_repo_labels "$DEPLOY_REPO"
summary
