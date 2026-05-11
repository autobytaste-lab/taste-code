SHELL := /usr/bin/env bash

.PHONY: check check-scripts check-go check-flutter check-landing test build build-go build-flutter-macos build-flutter-ios build-flutter-macos-dmg monitor-stack-up monitor-stack-down monitor-infra-restart monitor-grafana-restart monitor-prometheus-up monitor-prometheus-down

check: check-scripts check-go check-flutter check-landing

test: check

build: build-go build-flutter-macos build-flutter-ios

check-scripts:
	bash -n server.sh client.sh simulator.sh tui-install.sh scripts/start_monitor_stack.sh scripts/restart_monitor_infra.sh

check-go:
	cd go && go test ./... && go vet ./...

check-flutter:
	cd clients/flutter/tastecode_ui && flutter test && flutter analyze
	cd clients/flutter/tastecode_ios && flutter test && flutter analyze

check-landing:
	cd landing/tastecode && npm run check

build-go:
	cd go && go build ./cmd/tastecode

build-flutter-macos:
	cd clients/flutter/tastecode_ui && flutter build macos --release

build-flutter-ios:
	cd clients/flutter/tastecode_ios && flutter build ios --no-codesign


build-flutter-macos-dmg:
	scripts/build_flutter_macos_dmg.sh

monitor-stack-up:
	scripts/start_monitor_stack.sh

monitor-stack-down:
	scripts/start_monitor_stack.sh --stop

monitor-infra-restart:
	scripts/restart_monitor_infra.sh

monitor-grafana-restart:
	scripts/restart_monitor_infra.sh --grafana-only

monitor-prometheus-up:
	docker compose -f deploy/monitor/prometheus.compose.yml up -d

monitor-prometheus-down:
	docker compose -f deploy/monitor/prometheus.compose.yml down
