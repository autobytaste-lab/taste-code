SHELL := /usr/bin/env bash

.PHONY: check check-scripts check-release-scripts check-go check-flutter check-flutter-architecture check-landing test build build-go build-flutter-macos build-flutter-ios build-flutter-macos-dmg proto-tools proto-generate monitor-stack-up monitor-stack-down monitor-infra-restart monitor-grafana-restart monitor-prometheus-up monitor-prometheus-down

check: check-scripts check-release-scripts check-go check-flutter check-landing

test: check

build: build-go build-flutter-macos build-flutter-ios

check-scripts:
	bash -n server.sh client.sh web-client.sh web.sh web-dev.sh simulator.sh start.sh release.sh scripts/tastecode-env.sh scripts/release/common.sh scripts/release/web.sh scripts/release/desktop.sh scripts/release/mobile.sh scripts/release/install_runtime_dependencies.sh scripts/stage_runtime_bundle.sh scripts/verify_desktop_bundle.sh tui-install.sh scripts/start_monitor_stack.sh scripts/restart_monitor_infra.sh scripts/build_release.sh scripts/build_macos_desktop_release.sh scripts/build_windows_desktop_release.sh scripts/build_ubuntu_desktop_release.sh scripts/proto_codegen.sh

check-release-scripts:
	python3 scripts/test_build_release.py

check-go:
	cd go && go test ./... && go vet ./...

check-flutter-architecture:
	python3 -m unittest scripts/test_check_flutter_large_file_refactor.py
	python3 scripts/check_flutter_large_file_refactor.py

check-flutter: check-flutter-architecture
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

proto-tools:
	scripts/proto_codegen.sh --tools-only

proto-generate:
	scripts/proto_codegen.sh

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
