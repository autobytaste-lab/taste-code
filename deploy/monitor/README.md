# TasteCode Local Monitor Stack

This directory runs a local Prometheus and Grafana stack for the TasteCode
monitor coordinator. It expects the monitor to expose:

```text
http://127.0.0.1:8775/admin/monitor/metrics
```

## Start

From the repository root, start the full local stack with:

```sh
scripts/start_monitor_stack.sh
```

To restart only the Docker monitor infrastructure after changing Prometheus
rules or Grafana dashboards/provisioning, run:

```sh
scripts/restart_monitor_infra.sh
# or only Grafana
scripts/restart_monitor_infra.sh --grafana-only
```

This starts the TasteCode monitor coordinator, Prometheus, Grafana, and a
monitored `tastecode web` process. It temporarily writes monitor settings to
`.tastecode/settings.local.json` for process startup, then restores the file
unless `--keep-monitor-config` is passed.

Use the token embedded in `prometheus.yml` for the local monitor process if you
start the pieces manually:

```sh
export TASTECODE_MONITOR_TOKEN=tastecode-local-monitor

cd go
go run ./cmd/tastecode monitor \
  --host 127.0.0.1 \
  --port 8775 \
  --token "$TASTECODE_MONITOR_TOKEN" \
  --store ../.tastecode/monitor.sqlite
```

In another terminal, start Prometheus and Grafana from the repository root:

```sh
docker compose -f deploy/monitor/prometheus.compose.yml up -d
```

Prometheus is available at:

```text
http://127.0.0.1:9090
```

Grafana is available at:

```text
http://127.0.0.1:3000
```

The local Grafana login is `admin` / `tastecode-local-monitor`. The
`TasteCode Runtime Monitor` dashboard is provisioned automatically with panels
for runtime status, active work, memory, goroutines, telemetry warnings, LLM
token usage, tool latency, and dropped monitor events.

The TasteCode monitor dashboard is available at:

```text
http://127.0.0.1:8775/admin/monitor
```

## Enable a Runtime Agent

Add this to `.tastecode/settings.local.json` or another TasteCode config file
loaded by the runtime:

```json
{
  "monitor": {
    "enabled": true,
    "coordinatorURL": "ws://127.0.0.1:8775/admin/monitor/v1/runtime-stream",
    "token": "tastecode-local-monitor",
    "runtimeID": "local-dev-runtime",
    "name": "Local dev runtime",
    "snapshotIntervalMs": 5000,
    "labels": {
      "env": "local"
    }
  }
}
```

Then start a normal TasteCode runtime or web server. The monitor agent sends
runtime identity, process snapshots, queued session/turn/tool telemetry events,
LLM token usage, permission/hook decisions, feature events, and shutdown status
to the coordinator.

For `tastecode web`, the same token enables runtime-process pprof at:

```text
http://127.0.0.1:8765/admin/runtime/debug/pprof/
```

Example:

```sh
curl -H "Authorization: Bearer $TASTECODE_MONITOR_TOKEN" \
  http://127.0.0.1:8765/admin/runtime/debug/pprof/goroutine?debug=1
```

## Change the Token

If you change `--token`, update `bearer_token` in `prometheus.yml` to match.
Keep this deployment local; the checked-in token is only a development default.

## Stop

```sh
scripts/start_monitor_stack.sh --stop
```
