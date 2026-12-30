#!/usr/bin/env bash
# Set the project Status of an issue or PR, adding it to the project first
# when it is not there yet (adding is idempotent).
#
# Usage: bash scripts/github/issue-status.sh NUMBER "STATUS" [--repo O/N] [--owner LOGIN] [--dry-run]
#   STATUS is one of the Status options in project.json, for example
#   "In progress". NUMBER is an issue or PR number in --repo.

# GraphQL documents use $variables inside single quotes on purpose.
# shellcheck disable=SC2016
# shellcheck source=scripts/github/lib.sh
source "$(dirname "$0")/lib.sh"
parse_common_args "$@"
require_tools

OWNER="${REPO%%/*}"
positional=()
set -- "${EXTRA_ARGS[@]+"${EXTRA_ARGS[@]}"}"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --owner) OWNER="$2"; shift 2 ;;
    *) positional+=("$1"); shift ;;
  esac
done
[[ "${#positional[@]}" -eq 2 ]] || { echo "usage: issue-status.sh NUMBER \"STATUS\" [--repo O/N]" >&2; exit 2; }
number="${positional[0]}"
status="${positional[1]}"
title="$(jq -r .title "$GH_SETUP_DIR/project.json")"

# A project-only token cannot see issues of a private repository, so it can
# neither add nor move their cards. Print the command for the owner's own gh
# login instead of failing halfway.
if [[ -n "${GH_PROJECT_TOKEN:-}" && "$(gh api "repos/$REPO" --jq .private)" == "true" ]]; then
  echo "cannot move $REPO#$number with GH_PROJECT_TOKEN ($REPO is private). Owner, run from the recess checkout:" >&2
  printf '  GH_TOKEN=$(gh auth token -u %s) bash scripts/github/issue-status.sh %s "%s" --repo %s\n' \
    "$OWNER" "$number" "$status" "$REPO" >&2
  exit 3
fi

content_id="$(gh api "repos/$REPO/issues/$number" --jq .node_id)"
project="$(gql 'query($l: String!) { user(login: $l) { projectsV2(first: 100) { nodes { id title
    field(name: "Status") { ... on ProjectV2SingleSelectField { id options { id name } } } } } } }' \
  "$(jq -nc --arg l "$OWNER" '{l: $l}')" | jq -c --arg t "$title" '[.user.projectsV2.nodes[] | select(.title == $t)][0]')"
[[ "$project" != "null" ]] || { echo "project '$title' not found for $OWNER" >&2; exit 1; }
option_id="$(jq -r --arg s "$status" '.field.options[] | select(.name == $s) | .id' <<<"$project")"
[[ -n "$option_id" ]] || { echo "unknown status '$status'; valid: $(jq -r '[.field.options[].name] | join(", ")' <<<"$project")" >&2; exit 2; }

if change "set $REPO#$number Status -> $status"; then
  item_id="$(gql 'mutation($p: ID!, $c: ID!) { addProjectV2ItemById(input: {projectId: $p, contentId: $c}) { item { id } } }' \
    "$(jq -nc --arg p "$(jq -r .id <<<"$project")" --arg c "$content_id" '{p: $p, c: $c}')" | jq -r .addProjectV2ItemById.item.id)"
  gql 'mutation($p: ID!, $i: ID!, $f: ID!, $o: String!) {
         updateProjectV2ItemFieldValue(input: {projectId: $p, itemId: $i, fieldId: $f, value: {singleSelectOptionId: $o}}) { clientMutationId } }' \
    "$(jq -nc --arg p "$(jq -r .id <<<"$project")" --arg i "$item_id" --arg f "$(jq -r .field.id <<<"$project")" --arg o "$option_id" \
      '{p: $p, i: $i, f: $f, o: $o}')" >/dev/null
fi
summary
