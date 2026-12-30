# shellcheck shell=bash disable=SC2034
# (SC2034: the variables below are read by the scripts that source this file.)
# Shared helpers for the scripts in scripts/github/. Source it, do not run it.
#
# Every script accepts:
#   --repo OWNER/NAME          main (public) repository   (default BMogetta/recess)
#   --deploy-repo OWNER/NAME   GitOps (private) repository (default BMogetta/recess-deploy)
#   --dry-run                  read the live state and print what would change
#   -h | --help
#
# Requirements: gh (authenticated as a repo admin), jq. Run with bash, also
# from a zsh prompt: `bash scripts/github/<script>.sh ...`.

set -euo pipefail

GH_SETUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="BMogetta/recess"
DEPLOY_REPO="BMogetta/recess-deploy"
DRY_RUN=0
PENDING=0
# Script-specific flags are collected here for the caller to parse.
EXTRA_ARGS=()

usage() {
  sed -n '2,/^$/p' "$0" | sed 's/^# \{0,1\}//'
  exit 0
}

parse_common_args() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --repo) REPO="$2"; shift 2 ;;
      --deploy-repo) DEPLOY_REPO="$2"; shift 2 ;;
      --dry-run) DRY_RUN=1; shift ;;
      -h|--help) usage ;;
      *) EXTRA_ARGS+=("$1"); shift ;;
    esac
  done
}

require_tools() {
  local t
  for t in gh jq; do
    command -v "$t" >/dev/null 2>&1 || { echo "missing required tool: $t" >&2; exit 1; }
  done
}

log() { printf '%s\n' "$*"; }
ok() { printf '  ok      %s\n' "$*"; }
manual() { printf '  MANUAL  %s\n' "$*"; }

# change "description": records a pending change. Returns 0 when the caller
# should apply it (normal run) and 1 in dry-run mode, so the usual pattern is
#   if change "set X"; then gh api ...; fi
change() {
  PENDING=$((PENDING + 1))
  if [[ "$DRY_RUN" -eq 1 ]]; then
    printf '  DRY-RUN would %s\n' "$*"
    return 1
  fi
  printf '  apply   %s\n' "$*"
  return 0
}

summary() {
  if [[ "$PENDING" -eq 0 ]]; then
    log "No pending changes."
  elif [[ "$DRY_RUN" -eq 1 ]]; then
    log "$PENDING pending change(s). Run without --dry-run to apply."
  else
    log "$PENDING change(s) applied."
  fi
}

# json_eq A B: true when two JSON documents are equal after key sorting.
json_eq() {
  [[ "$(jq -S . <<<"$1")" == "$(jq -S . <<<"$2")" ]]
}

# gql QUERY [VARIABLES_JSON]: run a GraphQL request, print the data object.
# Every gql call targets the user-level Project. Fine-grained tokens cannot
# reach a user Project, so agent sessions pass a classic `project`-only token
# as GH_PROJECT_TOKEN; REST calls keep using GH_TOKEN.
gql() {
  local q="$1" vars="${2:-}"
  [[ -n "$vars" ]] || vars='{}'
  jq -n --arg q "$q" --argjson v "$vars" '{query: $q, variables: $v}' \
    | if [[ -n "${GH_PROJECT_TOKEN:-}" ]]; then
        GH_TOKEN="$GH_PROJECT_TOKEN" gh api graphql --input - --jq '.data'
      else
        gh api graphql --input - --jq '.data'
      fi
}
