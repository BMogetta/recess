#!/usr/bin/env bash
# Apply the general repository settings in repo-settings.json (features,
# merge methods, auto-merge, branch cleanup) to --repo. Only keys listed in
# the JSON are compared and changed.
#
# Usage: bash scripts/github/repo-settings.sh [--repo O/N] [--dry-run]

# shellcheck source=scripts/github/lib.sh
source "$(dirname "$0")/lib.sh"
parse_common_args "$@"
require_tools

desired="$(cat "$GH_SETUP_DIR/repo-settings.json")"
live="$(gh api "repos/$REPO")"

log "Repository settings on $REPO"
diff_json="$(jq -n --argjson d "$desired" --argjson l "$live" \
  '$d | with_entries(select(.value != $l[.key]))')"

if [[ "$diff_json" == "{}" ]]; then
  ok "all $(jq 'length' <<<"$desired") settings match"
else
  while IFS= read -r line; do
    if change "set $line"; then :; fi
  done < <(jq -r --argjson l "$live" 'to_entries[] | "\(.key): \($l[.key]) -> \(.value)"' <<<"$diff_json")
  if [[ "$DRY_RUN" -eq 0 ]]; then
    gh api -X PATCH "repos/$REPO" --input - <<<"$diff_json" >/dev/null
  fi
fi
summary
