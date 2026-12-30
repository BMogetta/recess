#!/usr/bin/env bash
# Apply the GitHub Actions settings in actions-settings.json to --repo:
# allowed actions + required SHA pinning, default GITHUB_TOKEN permissions
# (read-only, cannot create or approve PRs) and the fork PR approval policy.
#
# Before turning SHA pinning on for a new repo, check every workflow:
#   grep -rnE 'uses:\s*[^ #]+' .github/workflows | grep -vE '@[0-9a-f]{40}|uses:\s*\./'
# must print nothing, or those workflows stop running.
#
# Usage: bash scripts/github/actions-settings.sh [--repo O/N] [--dry-run]

# shellcheck source=scripts/github/lib.sh
source "$(dirname "$0")/lib.sh"
parse_common_args "$@"
require_tools

cfg="$(cat "$GH_SETUP_DIR/actions-settings.json")"

# sync_endpoint KEY PATH: compare the keys of cfg[KEY] with GET PATH, PUT the
# desired object when any differs.
sync_endpoint() {
  local key="$1" path="$2" want have
  want="$(jq -c --arg k "$key" '.[$k]' <<<"$cfg")"
  have="$(gh api "repos/$REPO/$path")"
  if [[ "$(jq -c --argjson w "$want" '. as $h | $w | with_entries(select(.value != $h[.key]))' <<<"$have")" == "{}" ]]; then
    ok "$path"
  else
    if change "PUT $path: $(jq -c --argjson w "$want" 'with_entries(select(.key as $k | $w | has($k)))' <<<"$have") -> $want"; then
      gh api -X PUT "repos/$REPO/$path" --input - <<<"$want" >/dev/null
    fi
  fi
}

log "Actions settings on $REPO"
sync_endpoint permissions actions/permissions
sync_endpoint workflow actions/permissions/workflow
sync_endpoint fork_pr_contributor_approval actions/permissions/fork-pr-contributor-approval
summary
