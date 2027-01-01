#!/usr/bin/env bash
# Validates the alerting config: the Prometheus config and its rule files
# (promtool check config / check rules), the rule unit tests (promtool test
# rules, infra/prometheus-rules/tests), and the Alertmanager config (amtool
# check-config). Also fails when an alert has no unit test or lacks a
# summary, description or runbook annotation.
#
# Runs the tools from the official images, pinned by digest, so it needs
# Docker and nothing else. CI runs it in the Alert rules job.
#
# Usage: bash scripts/check-alerts.sh  (from anywhere in the repo)
set -euo pipefail

PROMETHEUS_IMAGE="prom/prometheus:v3.17.0@sha256:a6f2ddb4d32d78318cb4b13444db5bc15121785be19b74599ae1067a9a20761c"
ALERTMANAGER_IMAGE="prom/alertmanager:v0.28.1@sha256:27c475db5fb156cab31d5c18a4251ac7ed567746a2483ff264516437a39b15ba"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
RULES_DIR="${ROOT}/infra/prometheus-rules"
cd "${RULES_DIR}"

rule_files=(*.yml)
test_files=(tests/*.yml)

failed=0

# Every alert needs a unit test and the three annotations Alertmanager and
# the docs rely on. Rule files are kept one alert block per `- alert:` line,
# so counting keys per file is enough.
alerts=$(grep -hE '^[[:space:]]+- alert:' "${rule_files[@]}" | awk '{print $3}' | sort -u)
tested=$(grep -hE '^[[:space:]]+alertname:' "${test_files[@]}" | awk '{print $2}' | sort -u)
untested=$(comm -23 <(echo "${alerts}") <(echo "${tested}"))
if [[ -n "${untested}" ]]; then
  echo "Alerts without a promtool unit test in infra/prometheus-rules/tests:" >&2
  echo "${untested}" | sed 's/^/  /' >&2
  failed=1
fi
for f in "${rule_files[@]}"; do
  n=$(grep -cE '^[[:space:]]+- alert:' "$f" || true)
  for key in summary description runbook; do
    k=$(grep -cE "^[[:space:]]+${key}:" "$f" || true)
    if [[ "$k" != "$n" ]]; then
      echo "${f}: ${n} alerts but ${k} '${key}' annotations" >&2
      failed=1
    fi
  done
done

echo "== promtool check config (with the rule files)"
docker run --rm --entrypoint promtool \
  -v "${ROOT}/infra/prometheus.yaml:/etc/prometheus/prometheus.yml:ro" \
  -v "${RULES_DIR}:/etc/prometheus/rules:ro" \
  "${PROMETHEUS_IMAGE}" check config /etc/prometheus/prometheus.yml || failed=1

echo "== promtool check rules"
docker run --rm --entrypoint promtool -v "${RULES_DIR}:/rules:ro" -w /rules \
  "${PROMETHEUS_IMAGE}" check rules "${rule_files[@]}" || failed=1

echo "== promtool test rules"
docker run --rm --entrypoint promtool -v "${RULES_DIR}:/rules:ro" -w /rules \
  "${PROMETHEUS_IMAGE}" test rules "${test_files[@]}" || failed=1

echo "== amtool check-config"
docker run --rm --entrypoint amtool -v "${ROOT}/infra/alertmanager:/cfg:ro" \
  "${ALERTMANAGER_IMAGE}" check-config /cfg/alertmanager.yml || failed=1

exit "${failed}"
