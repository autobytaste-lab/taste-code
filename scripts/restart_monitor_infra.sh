#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COMPOSE_FILE="$ROOT_DIR/deploy/monitor/prometheus.compose.yml"

GRAFANA_HOST="${TASTECODE_GRAFANA_HOST:-127.0.0.1}"
GRAFANA_PORT="${TASTECODE_GRAFANA_PORT:-3000}"
PROMETHEUS_HOST="${TASTECODE_PROMETHEUS_HOST:-127.0.0.1}"
PROMETHEUS_PORT="${TASTECODE_PROMETHEUS_PORT:-9090}"

PULL_IMAGES=0
RECREATE=1
SERVICES=(prometheus grafana)

usage() {
  cat <<'EOF'
Usage: scripts/restart_monitor_infra.sh [options]

Restarts the local monitor infrastructure Docker Compose services:
  - Prometheus on 127.0.0.1:9090
  - Grafana on 127.0.0.1:3000

By default the services are force-recreated so Grafana provisioning and
Prometheus rule/config changes are picked up.

Options:
  --grafana-only      Restart only Grafana.
  --prometheus-only   Restart only Prometheus.
  --pull              Pull the service images before restarting.
  --no-recreate       Use docker compose restart instead of force-recreate.
  -h, --help          Show this help.

Environment overrides:
  TASTECODE_GRAFANA_HOST=127.0.0.1
  TASTECODE_GRAFANA_PORT=3000
  TASTECODE_PROMETHEUS_HOST=127.0.0.1
  TASTECODE_PROMETHEUS_PORT=9090
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --grafana-only)
      SERVICES=(grafana)
      ;;
    --prometheus-only)
      SERVICES=(prometheus)
      ;;
    --pull)
      PULL_IMAGES=1
      ;;
    --no-recreate)
      RECREATE=0
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
  shift
done

require_command() {
  local name="$1"
  if ! command -v "$name" >/dev/null 2>&1; then
    echo "Missing required command: $name" >&2
    exit 1
  fi
}

port_open() {
  local host="$1"
  local port="$2"
  python3 - "$host" "$port" <<'PY'
import socket
import sys

host = sys.argv[1]
port = int(sys.argv[2])
sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
sock.settimeout(0.35)
try:
    sock.connect((host, port))
except OSError:
    sys.exit(1)
finally:
    sock.close()
PY
}

wait_for_port() {
  local name="$1"
  local host="$2"
  local port="$3"
  local timeout_seconds="${4:-60}"
  local deadline=$((SECONDS + timeout_seconds))

  while (( SECONDS < deadline )); do
    if port_open "$host" "$port"; then
      echo "$name is listening on $host:$port"
      return 0
    fi
    sleep 1
  done

  echo "$name did not start listening on $host:$port within ${timeout_seconds}s" >&2
  return 1
}

contains_service() {
  local needle="$1"
  local service
  for service in "${SERVICES[@]}"; do
    [[ "$service" == "$needle" ]] && return 0
  done
  return 1
}

main() {
  require_command docker
  require_command python3
  docker compose version >/dev/null

  if [[ ! -f "$COMPOSE_FILE" ]]; then
    echo "Missing compose file: $COMPOSE_FILE" >&2
    exit 1
  fi

  if [[ "$PULL_IMAGES" == "1" ]]; then
    echo "Pulling monitor infra images: ${SERVICES[*]}"
    docker compose -f "$COMPOSE_FILE" pull "${SERVICES[@]}"
  fi

  if [[ "$RECREATE" == "1" ]]; then
    echo "Recreating monitor infra services: ${SERVICES[*]}"
    docker compose -f "$COMPOSE_FILE" up -d --force-recreate "${SERVICES[@]}"
  else
    echo "Restarting monitor infra services: ${SERVICES[*]}"
    if ! docker compose -f "$COMPOSE_FILE" restart "${SERVICES[@]}"; then
      echo "One or more services were not running; starting them instead."
      docker compose -f "$COMPOSE_FILE" up -d "${SERVICES[@]}"
    fi
  fi

  if contains_service prometheus; then
    wait_for_port "Prometheus" "$PROMETHEUS_HOST" "$PROMETHEUS_PORT" 60
  fi
  if contains_service grafana; then
    wait_for_port "Grafana" "$GRAFANA_HOST" "$GRAFANA_PORT" 90
  fi

  cat <<EOF

Monitor infra restarted.
  Prometheus: http://$PROMETHEUS_HOST:$PROMETHEUS_PORT
  Grafana:    http://$GRAFANA_HOST:$GRAFANA_PORT  (admin / tastecode-local-monitor)
EOF
}

main "$@"
