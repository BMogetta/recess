#!/usr/bin/env bash
# Create or update the user-level GitHub Project (v2) described in
# project.json: title, single-select fields (Status, Priority, Area), text
# fields (Phase), links to --repo and --deploy-repo, and views with their
# layout and filter.
#
# The API cannot set a view's group-by, sort or board column field, and it
# cannot enable built-in workflows: the script prints those as MANUAL lines
# (they do not count as pending changes). See docs/github-setup.md.
#
# Single-select options that exist on the Project but not in project.json
# (for example added in the web UI) are kept and reported, because replacing
# the option list deletes them and clears that value on every item. Add them
# to project.json, or pass --prune to delete them.
#
# The token needs the `project` scope: gh auth refresh -s project
#
# Usage: bash scripts/github/project.sh [--repo O/N] [--deploy-repo O/N] [--owner LOGIN] [--prune] [--dry-run]
#   --owner defaults to the owner of --repo.

# GraphQL documents use $variables inside single quotes on purpose.
# shellcheck disable=SC2016
# shellcheck source=scripts/github/lib.sh
source "$(dirname "$0")/lib.sh"
parse_common_args "$@"
require_tools

OWNER="${REPO%%/*}"
PRUNE=0
set -- "${EXTRA_ARGS[@]+"${EXTRA_ARGS[@]}"}"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --owner) OWNER="$2"; shift 2 ;;
    --prune) PRUNE=1; shift ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

cfg="$(cat "$GH_SETUP_DIR/project.json")"
title="$(jq -r .title <<<"$cfg")"

log "Project '$title' owned by $OWNER"

owner_data="$(gql 'query($l: String!) { user(login: $l) { id projectsV2(first: 100) { nodes { id number title url } } } }' \
  "$(jq -nc --arg l "$OWNER" '{l: $l}')")"
owner_id="$(jq -r .user.id <<<"$owner_data")"
project_id="$(jq -r --arg t "$title" '[.user.projectsV2.nodes[] | select(.title == $t)][0].id // empty' <<<"$owner_data")"

if [[ -z "$project_id" ]]; then
  if change "create project '$title' for $OWNER"; then
    project_id="$(gql 'mutation($o: ID!, $t: String!) { createProjectV2(input: {ownerId: $o, title: $t}) { projectV2 { id } } }' \
      "$(jq -nc --arg o "$owner_id" --arg t "$title" '{o: $o, t: $t}')" | jq -r .createProjectV2.projectV2.id)"
  else
    log "  (dry-run: fields, repo links and views would be created next)"
    summary
    exit 0
  fi
fi

PROJECT_QUERY='query($p: ID!) { node(id: $p) { ... on ProjectV2 {
  url shortDescription
  fields(first: 50) { nodes {
    ... on ProjectV2FieldCommon { id name dataType }
    ... on ProjectV2SingleSelectField { options { id name color description } } } }
  repositories(first: 20) { nodes { nameWithOwner } }
  views(first: 30) { nodes { id name layout filter
    groupByFields(first: 5) { nodes { ... on ProjectV2FieldCommon { name } } }
    verticalGroupByFields(first: 5) { nodes { ... on ProjectV2FieldCommon { name } } }
    sortByFields(first: 5) { nodes { field { ... on ProjectV2FieldCommon { name } } direction } } } }
  workflows(first: 30) { nodes { name enabled } } } } }'
pvars="$(jq -nc --arg p "$project_id" '{p: $p}')"
project="$(gql "$PROJECT_QUERY" "$pvars" | jq .node)"
log "  url     $(jq -r .url <<<"$project")"

want_desc="$(jq -r .short_description <<<"$cfg")"
if [[ "$(jq -r '.shortDescription // ""' <<<"$project")" != "$want_desc" ]]; then
  if change "set project short description"; then
    gql 'mutation($p: ID!, $d: String!) { updateProjectV2(input: {projectId: $p, shortDescription: $d}) { projectV2 { id } } }' \
      "$(jq -nc --arg p "$project_id" --arg d "$want_desc" '{p: $p, d: $d}')" >/dev/null
  fi
else
  ok "short description"
fi

# Single-select fields. Existing option ids are passed back so items keep
# their values when only a color or description changes.
while IFS= read -r field; do
  fname="$(jq -r .name <<<"$field")"
  want_opts="$(jq -c '.options' <<<"$field")"
  cur="$(jq -c --arg n "$fname" '.fields.nodes[] | select(.name == $n)' <<<"$project")"
  if [[ -z "$cur" ]]; then
    if change "create single-select field '$fname'"; then
      gql 'mutation($p: ID!, $n: String!, $o: [ProjectV2SingleSelectFieldOptionInput!]) {
             createProjectV2Field(input: {projectId: $p, dataType: SINGLE_SELECT, name: $n, singleSelectOptions: $o}) { clientMutationId } }' \
        "$(jq -nc --arg p "$project_id" --arg n "$fname" --argjson o "$want_opts" '{p: $p, n: $n, o: $o}')" >/dev/null
    fi
    continue
  fi
  have_opts="$(jq -c '[.options[] | {name, color, description}]' <<<"$cur")"
  # Options on the Project that project.json does not list.
  extra_opts="$(jq -c --argjson w "$want_opts" '[.options[] | select(.name as $n | $w | map(.name) | index($n) | not)]' <<<"$cur")"
  extra_names="$(jq -r '[.[].name] | join(", ")' <<<"$extra_opts")"
  if [[ "$PRUNE" -eq 1 || -z "$extra_names" ]]; then
    keep_opts='[]'
  else
    keep_opts="$extra_opts"
    log "  WARN    field '$fname' has options not in project.json: $extra_names (kept after the listed ones, which can reorder them once; add them to project.json or run with --prune)"
  fi
  target_opts="$(jq -c --argjson k "$keep_opts" '. + ($k | map({name, color, description}))' <<<"$want_opts")"
  if json_eq "$have_opts" "$target_opts"; then
    ok "field '$fname' ($(jq -r '[.[].name] | join(", ")' <<<"$target_opts"))"
  elif change "set options of '$fname': $(jq -r '[.[].name] | join(", ")' <<<"$have_opts") -> $(jq -r '[.[].name] | join(", ")' <<<"$target_opts")"; then
    # Reuse option ids so items keep their values.
    merged="$(jq -c --argjson have "$(jq -c .options <<<"$cur")" \
      'map(. as $w | ($have | map(select(.name == $w.name))[0].id) as $id | if $id then . + {id: $id} else . end)' <<<"$target_opts")"
    gql 'mutation($f: ID!, $o: [ProjectV2SingleSelectFieldOptionInput!]) {
           updateProjectV2Field(input: {fieldId: $f, singleSelectOptions: $o}) { clientMutationId } }' \
      "$(jq -nc --arg f "$(jq -r .id <<<"$cur")" --argjson o "$merged" '{f: $f, o: $o}')" >/dev/null
  fi
done < <(jq -c '.single_select_fields[]' <<<"$cfg")

while IFS= read -r fname; do
  dtype="$(jq -r --arg n "$fname" '.fields.nodes[] | select(.name == $n) | .dataType' <<<"$project")"
  if [[ -z "$dtype" ]]; then
    if change "create text field '$fname'"; then
      gql 'mutation($p: ID!, $n: String!) { createProjectV2Field(input: {projectId: $p, dataType: TEXT, name: $n}) { clientMutationId } }' \
        "$(jq -nc --arg p "$project_id" --arg n "$fname" '{p: $p, n: $n}')" >/dev/null
    fi
  elif [[ "$dtype" != "TEXT" ]]; then
    log "  WARN    field '$fname' exists with type $dtype (expected TEXT); left alone"
  else
    ok "field '$fname' (text)"
  fi
done < <(jq -r '.text_fields[]' <<<"$cfg")

for repo in "$REPO" "$DEPLOY_REPO"; do
  if jq -e --arg r "$repo" '.repositories.nodes | map(.nameWithOwner) | index($r)' <<<"$project" >/dev/null; then
    ok "linked to $repo"
  elif change "link project to $repo"; then
    rid="$(gh api "repos/$repo" --jq .node_id)"
    gql 'mutation($p: ID!, $r: ID!) { linkProjectV2ToRepository(input: {projectId: $p, repositoryId: $r}) { clientMutationId } }' \
      "$(jq -nc --arg p "$project_id" --arg r "$rid" '{p: $p, r: $r}')" >/dev/null
  fi
done

# Views. A new project starts with one table view called "View 1": it is
# reused for the first view in project.json instead of leaving it around.
view_names="$(jq -c '[.views.nodes[].name]' <<<"$project")"
first_view="$(jq -r '.views[0].name' <<<"$cfg")"
while IFS= read -r view; do
  vname="$(jq -r .name <<<"$view")"
  vlayout="$(jq -r .layout <<<"$view")"
  vfilter="$(jq -r .filter <<<"$view")"
  cur="$(jq -c --arg n "$vname" '.views.nodes[] | select(.name == $n)' <<<"$project")"
  if [[ -z "$cur" && "$vname" == "$first_view" ]] && jq -e 'index("View 1")' <<<"$view_names" >/dev/null; then
    cur="$(jq -c '.views.nodes[] | select(.name == "View 1")' <<<"$project")"
  fi
  if [[ -z "$cur" ]]; then
    if change "create view '$vname' ($vlayout, filter '$vfilter')"; then
      vid="$(gql 'mutation($p: ID!, $n: String!, $l: ProjectV2ViewLayout!) {
                createProjectV2View(input: {projectId: $p, name: $n, layout: $l}) { projectV2View { id } } }' \
        "$(jq -nc --arg p "$project_id" --arg n "$vname" --arg l "$vlayout" '{p: $p, n: $n, l: $l}')" \
        | jq -r .createProjectV2View.projectV2View.id)"
      gql 'mutation($v: ID!, $f: String!) { updateProjectV2View(input: {viewId: $v, filter: $f}) { clientMutationId } }' \
        "$(jq -nc --arg v "$vid" --arg f "$vfilter" '{v: $v, f: $f}')" >/dev/null
    fi
    continue
  fi
  if [[ "$(jq -r .name <<<"$cur")" == "$vname" && "$(jq -r .layout <<<"$cur")" == "$vlayout" && "$(jq -r '.filter // ""' <<<"$cur")" == "$vfilter" ]]; then
    ok "view '$vname'"
  elif change "update view '$(jq -r .name <<<"$cur")' -> '$vname' ($vlayout, filter '$vfilter')"; then
    gql 'mutation($v: ID!, $n: String!, $l: ProjectV2ViewLayout!, $f: String!) {
           updateProjectV2View(input: {viewId: $v, name: $n, layout: $l, filter: $f}) { clientMutationId } }' \
      "$(jq -nc --arg v "$(jq -r .id <<<"$cur")" --arg n "$vname" --arg l "$vlayout" --arg f "$vfilter" '{v: $v, n: $n, l: $l, f: $f}')" >/dev/null
  fi
done < <(jq -c '.views[]' <<<"$cfg")

# Report what only the UI can do, from the live state.
project="$(gql "$PROJECT_QUERY" "$pvars" | jq .node)"
view_state() { jq -r --arg n "$1" ".views.nodes[] | select(.name == \$n) | $2" <<<"$project"; }
check_view() {
  if [[ "$(view_state "$1" "$2")" != "null" ]]; then ok "$3"; else manual "$4"; fi
}
check_view "By priority" '[.sortByFields.nodes[].field.name] | index("Priority")' \
  "view 'By priority' sorted by Priority" "view 'By priority': sort by Priority (ascending)"
check_view "By area" '[.groupByFields.nodes[].name] | index("Area")' \
  "view 'By area' grouped by Area" "view 'By area': group by Area"
check_view "Board" '[.verticalGroupByFields.nodes[].name] | index("Status")' \
  "view 'Board' columns by Status" "view 'Board': set column field to Status"
for wf in "Item added to project" "Item closed" "Pull request merged" "Pull request linked to issue" "Auto-add to project"; do
  state="$(jq -r --arg n "$wf" '[.workflows.nodes[] | select(.name == $n) | .enabled] | if length == 0 then "missing" else (if all then "enabled" else "disabled" end) end' <<<"$project")"
  if [[ "$state" == "enabled" ]]; then ok "workflow '$wf' enabled"; else manual "workflow '$wf' is $state: enable and configure it (docs/github-setup.md)"; fi
done
summary
