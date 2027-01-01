# Alerts

Prometheus alert rules live in `infra/prometheus-rules/*.yml`, one file per
area, and Alertmanager's routing in `infra/alertmanager/alertmanager.yml`.
The local stack loads both with `make up-all`: firing alerts show in the
Alertmanager UI at `http://127.0.0.1:59093` (no notification channel is
configured locally).

The cluster copies the rule files by hand (recess-deploy, the platform's
`rules-source.yaml`): a change here reaches the cluster only when it is
synced there. The unit tests under `tests/` are not copied.

## Checks

`make check-alerts` (`scripts/check-alerts.sh`, CI job `Alert rules`) runs
promtool and amtool from the official images, pinned by digest in the
script, and fails when:

- `promtool check config` or `promtool check rules` rejects the Prometheus
  config or a rule file;
- a unit test in `infra/prometheus-rules/tests/` fails (`promtool test
  rules`): one test file per rule group, series in, alerts out;
- an alert has no unit test, or lacks a `summary`, `description` or
  `runbook` annotation;
- `amtool check-config` rejects the Alertmanager config.

Adding an alert: put it in the rule file of its area with a comment saying
why the threshold and `for` sit where they do, give it the three
annotations and a `severity` label (`critical` when players are affected
now, `warning` otherwise) and a `service` label when the expression keeps
one (`"{{ $labels.job }}"` for metrics scraped from a service), then add
the firing case and a case that must stay quiet to the group's test file.
promtool compares annotations exactly, so the test lists them expanded.

## Routing

Alertmanager groups by `alertname`, `service`, `action`, `stream`, `group`
and `queue`, so an outage of one service never hides another's. Inhibit
rules:

- `AuthTokenSignerUnavailable` inhibits `AuthTokenSigningFailing` (same
  `service`): the failed signatures are a symptom of the signer outage.
- `TargetDown` inhibits every `warning` alert of the same `service`.

## Alert list

Thresholds are conservative: each needs a real share of traffic to be
failing for several minutes, and error rate alerts have a traffic floor so
one failed request on an idle stack does not fire.

| Alert | File | Fires when | Severity |
|---|---|---|---|
| `TargetDown` | `availability.yml` | a scrape target (service, Traefik, collector) has been down for 5m | critical |
| `HTTPErrorRateHigh` | `http.yml` | more than 5% 5xx through Traefik for a service for 10m, at 0.1 req/s or more | warning |
| `ServiceHTTPErrorRateHigh` | `http.yml` | the same on `recess_http_requests_total` (game-server) | warning |
| `HTTPLatencyHigh` | `http.yml` | Traefik p95 above 2s for 15m, at 0.1 req/s or more; long-lived connections (ws-gateway, Grafana, Unleash, collector) left out | warning |
| `DBPoolSaturated` | `database.yml` | more than 90% of a service's Postgres pool in use for 10m | warning |
| `DBPoolAcquireWaiting` | `database.yml` | more than half of the pool acquires wait for a connection for 10m, at 1 acquire/s or more | warning |
| `WebSocketConnectionsDropped` | `websocket.yml` | no WebSocket connection on any ws-gateway replica for 10m while Traefik routes more than 0.5 req/s to the other services | critical |
| `AsynqRetryBacklog` | `asynq-failures.yml` | more than 50 tasks of a queue waiting for a retry for 15m | warning |
| `AsynqTasksFailing` | `asynq-failures.yml` | more than 25% of a queue's handler runs fail over 15m, with at least 5 failures | warning |
| `AsynqQueuePaused` | `asynq-failures.yml` | a queue has been paused for 15m | warning |
| `OtelCollectorExportFailing` | `collector.yml` | a collector exporter fails to send or queue data for 10m | warning |
| `StreamDLQGrowing` | `async.yml` | a consumer group moved an entry to the DLQ in the last 15m | warning |
| `StreamPendingStuck` | `async.yml` | an unacked entry older than 5m, for 5m | warning |
| `StreamConsumerLagHigh` | `async.yml` | more than 100 undelivered entries for 10m | warning |
| `StreamHandlerFailing` | `async.yml` | more than 0.1 retries or dead letters per second for 10m | warning |
| `AsynqQueueLatencyHigh` | `async.yml` | the oldest ready task waited more than 60s, for 5m | warning |
| `AsynqTasksArchived` | `async.yml` | a task was archived after its last retry in the last 15m | warning |
| `AuthTokenSigningFailing` | `auth.yml` | sign-in or refresh signatures fail for 5m | critical |
| `AuthTokenSignerUnavailable` | `auth.yml` | the background OpenBao key check fails for 3m | critical |
| `AdminActionRateLimited` | `admin.yml` | an admin action was refused by the per-admin rate limit in the last 15m | warning |

Each alert's `runbook` annotation says where to look first. Metric sources:
`shared/contracts.md` ("Queue and DLQ visibility") for the Streams and
Asynq metrics, `docs/security.md` for the auth and admin ones. The database
pool metrics come from `shared/pgpool` (otelpgx) through the OTel
Collector, which names them `otel_pgxpool_*` with a `service_name` label.

## Not covered

- **Failing readiness**: no service exports its `/readyz` result as a
  metric, so a replica that is up but not ready is not alerted on here.
  `TargetDown` covers a process that is down. In the cluster, the
  orchestrator's readiness state (kube-state-metrics) is the source for it.
- **Valkey memory**: the local Prometheus scrapes no Redis exporter, so
  there is no memory alert (docs/infrastructure/docker.md, Valkey).
