#!/usr/bin/env bash
# Run every setup script in order with the same arguments. With --dry-run,
# nothing is changed and the output lists every pending change.
#
# Usage: bash scripts/github/apply-all.sh [--repo O/N] [--deploy-repo O/N] [--dry-run]
#   (--owner is not forwarded: project.sh defaults it to the owner of --repo)

set -euo pipefail
dir="$(cd "$(dirname "$0")" && pwd)"
for s in repo-settings security-settings actions-settings rulesets labels project; do
  echo "=== $s"
  bash "$dir/$s.sh" "$@"
  echo
done
