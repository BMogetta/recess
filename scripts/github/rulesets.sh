#!/usr/bin/env bash
# Sync repository rulesets with the JSON files in scripts/github/rulesets/.
# Each file holds one ruleset (name, target, enforcement, conditions,
# bypass_actors, rules); rulesets are matched by name, created when missing
# and replaced when they differ. Live rulesets with no file are reported,
# never deleted.
#
# Usage:
#   bash scripts/github/rulesets.sh [--repo O/N] [--dry-run]
#   bash scripts/github/rulesets.sh --export [--repo O/N]
#     Overwrite rulesets/*.json with the live config (after a UI change).

# shellcheck source=scripts/github/lib.sh
source "$(dirname "$0")/lib.sh"
parse_common_args "$@"
require_tools

EXPORT=0
for a in "${EXTRA_ARGS[@]+"${EXTRA_ARGS[@]}"}"; do
  case "$a" in
    --export) EXPORT=1 ;;
    *) echo "unknown argument: $a" >&2; exit 2 ;;
  esac
done

RULESET_DIR="$GH_SETUP_DIR/rulesets"
# GitHub returns rules and bypass actors in its own order, so both are sorted
# before comparing; order carries no meaning in a ruleset.
NORMALIZE='{name, target, enforcement, conditions, bypass_actors: (.bypass_actors | sort_by(.actor_type, .actor_id)), rules: (.rules | sort_by(.type))}'

live_list="$(gh api "repos/$REPO/rulesets?includes_parents=false" --jq '[.[] | {id, name}]')"

if [[ "$EXPORT" -eq 1 ]]; then
  mkdir -p "$RULESET_DIR"
  while IFS=$'\t' read -r id name; do
    slug="$(tr '[:upper:] ' '[:lower:]-' <<<"$name")"
    gh api "repos/$REPO/rulesets/$id" | jq "$NORMALIZE" >"$RULESET_DIR/$slug.json"
    log "exported '$name' -> rulesets/$slug.json"
  done < <(jq -r '.[] | "\(.id)\t\(.name)"' <<<"$live_list")
  exit 0
fi

log "Rulesets on $REPO"
for file in "$RULESET_DIR"/*.json; do
  want="$(jq -c "$NORMALIZE" "$file")"
  name="$(jq -r .name <<<"$want")"
  id="$(jq -r --arg n "$name" '.[] | select(.name == $n) | .id' <<<"$live_list")"
  if [[ -z "$id" ]]; then
    if change "create ruleset '$name' from $(basename "$file")"; then
      gh api -X POST "repos/$REPO/rulesets" --input - <<<"$want" >/dev/null
    fi
    continue
  fi
  have="$(gh api "repos/$REPO/rulesets/$id" | jq -c "$NORMALIZE")"
  if json_eq "$want" "$have"; then
    ok "ruleset '$name' (id $id)"
  else
    if [[ "$DRY_RUN" -eq 1 ]]; then
      diff <(jq -S . <<<"$have") <(jq -S . <<<"$want") | sed 's/^/          /' || true
    fi
    if change "replace ruleset '$name' (id $id) with $(basename "$file")"; then
      gh api -X PUT "repos/$REPO/rulesets/$id" --input - <<<"$want" >/dev/null
    fi
  fi
done

while IFS= read -r name; do
  found=0
  for file in "$RULESET_DIR"/*.json; do
    [[ "$(jq -r .name "$file")" == "$name" ]] && found=1
  done
  [[ "$found" -eq 1 ]] || log "  note    live ruleset '$name' has no file in rulesets/ (left alone)"
done < <(jq -r '.[].name' <<<"$live_list")
summary
