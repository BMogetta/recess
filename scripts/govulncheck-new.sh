#!/usr/bin/env bash
# govulncheck-new.sh <module-dir> <base-ref>
#
# Fail only on vulnerabilities a change introduces: run govulncheck on the
# module at HEAD and at <base-ref> with the same toolchain and vuln database,
# and report advisories reachable at HEAD that were not reachable at the base.
#
# Advisories published after the base was scanned show up on both sides and
# do not fail the PR. They are the job of the scheduled govulncheck workflow,
# which scans main in full. This keeps a new advisory from turning every
# unrelated PR red, including the dependency bumps that would fix it.
#
# "Reachable" matches govulncheck's default text mode: a finding whose trace
# reaches a vulnerable function.
set -euo pipefail

if [ $# -ne 2 ]; then
  echo "usage: $0 <module-dir> <base-ref>" >&2
  exit 2
fi
MOD="$1"
BASE="$2"
ROOT="$(git rev-parse --show-toplevel)"
WORK="$(mktemp -d)"
BASE_TREE="$WORK/base"

cleanup() {
  git -C "$ROOT" worktree remove --force "$BASE_TREE" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

# govulncheck v1.2 fails on go.work when run per module, so resolve each
# module on its own, the same way the Docker builds do.
export GOWORK=off

reachable() {
  (cd "$1" && govulncheck -format json ./...) \
    | jq -r 'select(.finding != null and .finding.trace[0].function != null) | .finding.osv' \
    | sort -u
}

echo "==> $MOD at HEAD"
reachable "$ROOT/$MOD" >"$WORK/head.txt"

git -C "$ROOT" worktree add --quiet --detach "$BASE_TREE" "$BASE"
if [ -f "$BASE_TREE/$MOD/go.mod" ]; then
  echo "==> $MOD at $BASE"
  reachable "$BASE_TREE/$MOD" >"$WORK/base.txt"
else
  echo "==> $MOD does not exist at $BASE; every finding is new"
  : >"$WORK/base.txt"
fi

comm -23 "$WORK/head.txt" "$WORK/base.txt" >"$WORK/new.txt"
existing=$(comm -12 "$WORK/head.txt" "$WORK/base.txt" | paste -sd ' ' -)
fixed=$(comm -13 "$WORK/head.txt" "$WORK/base.txt" | paste -sd ' ' -)
[ -n "$existing" ] && echo "Already reachable at base (not blocking, tracked by the scheduled scan): $existing"
[ -n "$fixed" ] && echo "No longer reachable: $fixed"

if [ -s "$WORK/new.txt" ]; then
  echo "ERROR: this change makes new vulnerabilities reachable in $MOD: $(paste -sd ' ' - <"$WORK/new.txt")" >&2
  echo "Details:" >&2
  (cd "$ROOT/$MOD" && govulncheck ./...) >&2 || true
  exit 1
fi
echo "OK: no new reachable vulnerabilities in $MOD"
