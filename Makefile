SHELL := /usr/bin/env bash

.PHONY: check check-scripts check-go check-flutter check-landing test build build-go build-flutter-macos build-flutter-macos-dmg

check: check-scripts check-go check-flutter check-landing

test: check

build: build-go build-flutter-macos

check-scripts:
	bash -n server.sh client.sh simulator.sh tui-install.sh

check-go:
	cd go && go test ./... && go vet ./...

check-flutter:
	cd clients/flutter/tastecode_ui && flutter test && flutter analyze

check-landing:
	cd landing/tastecode && npm run check

build-go:
	cd go && go build ./cmd/tastecode

build-flutter-macos:
	cd clients/flutter/tastecode_ui && flutter build macos --release


build-flutter-macos-dmg:
	scripts/build_flutter_macos_dmg.sh
