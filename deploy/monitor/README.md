# TasteCode Local Prometheus Monitor

This directory runs a local Prometheus scraper for the TasteCode monitor
coordinator. It expects the monitor to expose:

```text
http://127.0.0.1:8775/admin/monitor/metrics
```

## Start

Use the token embedded in `prometheus.yml` for the local monitor process:

```sh
export TASTECODE_MONITOR_TOKEN=tastecode-local-monitor

cd go
go run ./cmd/tastecode monitor \
  --host 127.0.0.1 \
  --port 8775 \
  --token "$TASTECODE_MONITOR_TOKEN" \
  --store ../.tastecode/monitor.sqlite
```

In another terminal, start Prometheus from the repository root:

```sh
docker compose -f deploy/monitor/prometheus.compose.yml up -d
```

Prometheus is available at:

```text
http://127.0.0.1:9090
```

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
and shutdown status to the coordinator.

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
docker compose -f deploy/monitor/prometheus.compose.yml down
```
