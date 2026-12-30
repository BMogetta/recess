#!/usr/bin/env bash
# Apply the security settings in security-settings.json to --repo (public):
# private vulnerability reporting, immutable releases, Dependabot alerts and
# the secret scanning toggles under security_and_analysis.
#
# Not managed here: secret scanning validity checks and non-provider
# patterns. On a free personal public repo the API accepts the change and
# silently keeps them disabled (they need a Secret Protection license), so
# listing them would leave a permanent pending change. CodeQL is configured
# by .github/workflows/codeql.yml (advanced setup), not by this script.
#
# Usage: bash scripts/github/security-settings.sh [--repo O/N] [--dry-run]

# shellcheck source=scripts/github/lib.sh
source "$(dirname "$0")/lib.sh"
parse_common_args "$@"
require_tools

cfg="$(cat "$GH_SETUP_DIR/security-settings.json")"
log "Security settings on $REPO"

want_pvr="$(jq -r .private_vulnerability_reporting <<<"$cfg")"
have_pvr="$(gh api "repos/$REPO/private-vulnerability-reporting" --jq .enabled)"
if [[ "$want_pvr" == "$have_pvr" ]]; then
  ok "private vulnerability reporting = $have_pvr"
elif change "set private vulnerability reporting $have_pvr -> $want_pvr"; then
  if [[ "$want_pvr" == "true" ]]; then
    gh api -X PUT "repos/$REPO/private-vulnerability-reporting" >/dev/null
  else
    gh api -X DELETE "repos/$REPO/private-vulnerability-reporting" >/dev/null
  fi
fi

want_imm="$(jq -r .immutable_releases <<<"$cfg")"
have_imm="$(gh api "repos/$REPO/immutable-releases" --jq .enabled 2>/dev/null || echo false)"
if [[ "$want_imm" == "$have_imm" ]]; then
  ok "immutable releases = $have_imm"
elif change "set immutable releases $have_imm -> $want_imm (applies to releases published from now on)"; then
  if [[ "$want_imm" == "true" ]]; then
    gh api -X PUT "repos/$REPO/immutable-releases" >/dev/null
  else
    gh api -X DELETE "repos/$REPO/immutable-releases" >/dev/null
  fi
fi

# GET vulnerability-alerts answers 204 when enabled and 404 when disabled.
want_dep="$(jq -r .dependabot_alerts <<<"$cfg")"
if gh api "repos/$REPO/vulnerability-alerts" >/dev/null 2>&1; then have_dep=true; else have_dep=false; fi
if [[ "$want_dep" == "$have_dep" ]]; then
  ok "Dependabot alerts = $have_dep"
elif change "set Dependabot alerts $have_dep -> $want_dep"; then
  if [[ "$want_dep" == "true" ]]; then
    gh api -X PUT "repos/$REPO/vulnerability-alerts" >/dev/null
  else
    gh api -X DELETE "repos/$REPO/vulnerability-alerts" >/dev/null
  fi
fi

live_sa="$(gh api "repos/$REPO" --jq '.security_and_analysis // {}')"
while IFS=$'\t' read -r key want; do
  have="$(jq -r --arg k "$key" '.[$k].status // "unknown"' <<<"$live_sa")"
  if [[ "$have" == "$want" ]]; then
    ok "$key = $have"
  elif change "set $key $have -> $want"; then
    jq -n --arg k "$key" --arg v "$want" '{security_and_analysis: {($k): {status: $v}}}' \
      | gh api -X PATCH "repos/$REPO" --input - >/dev/null
  fi
done < <(jq -r '.security_and_analysis | to_entries[] | "\(.key)\t\(.value)"' <<<"$cfg")
summary
