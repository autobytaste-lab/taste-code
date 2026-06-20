# TasteCode Remaining Gaps Build Plan

Date: 2026-05-15

## Execution Update

Implemented on 2026-05-15:

- Fixed the stale Go MCP default-server test and added explicit Higgsfield
  assertions.
- Fixed desktop Flutter analyzer lints.
- Fixed the inline Markdown artifact/Mermaid widget test hang by removing
  real async temp-file setup from the test and making bounded inline Markdown
  preview reads deterministic for widget tests.
- Added `clients/flutter/tastecode_ios/**` to workspace CI path filters.
- Updated TestFlight deployment docs to point at
  `clients/flutter/tastecode_ios`.
- Made chat performance diagnostics opt-in with
  `--dart-define=TASTECODE_CHAT_PERF=true`, removing default widget-test log
  noise.

Post-build verification passed:

- `make check-go`
- `cd clients/flutter/tastecode_ui && flutter test && flutter analyze`
- `cd clients/flutter/tastecode_ios && flutter test && flutter analyze`
- `python3 .github/scripts/check_doc_source_of_truth.py`
- `cd landing/tastecode && npm run check`
- `cd go && go build -o /tmp/tastecode-build-check.* ./cmd/tastecode`
- `cd clients/flutter/tastecode_ui && flutter build macos --release`

Remaining environment-only blocker:

- `cd clients/flutter/tastecode_ios && flutter build ios --no-codesign` still
  requires installing the missing local Xcode iOS 26.5 platform support.

## Goal

Get the current TasteCode WIP into a buildable, CI-safe, release-ready state
without widening scope. The current WIP spans:

- standalone/no-workspace chat behavior in the macOS Flutter client;
- inline Markdown artifact previews and Mermaid rendering in the macOS Flutter client;
- bundled Higgsfield plugin/tool metadata and default MCP config in the Go runtime.

## Verification Snapshot

Commands that passed:

- `bash -n server.sh client.sh simulator.sh tui-install.sh scripts/start_monitor_stack.sh scripts/restart_monitor_infra.sh`
- `cd go && go vet ./...`
- `cd go && go build ./cmd/tastecode`
- `cd landing/tastecode && npm run check`
- `python3 .github/scripts/check_doc_source_of_truth.py`
- `python3 go/plugins/higgsfield/tools/higgsfield_test.py`
- `cd clients/flutter/tastecode_ios && flutter test && flutter analyze`
- `cd clients/flutter/tastecode_ui && flutter build macos --release`
- Focused desktop Mermaid sanity: `flutter test test/conversation_mermaid_display_test.dart --plain-name "completed assistant markdown renders Mermaid diagrams"`

Commands that failed or were blocked:

- `make check-go`
  - Fails in `go/internal/tastecodeapp` because `TestMcpServerConfigsFromConfigIncludesDefaultMCPServers` expects 5 default MCP servers, but the Higgsfield addition makes the runtime return 6.
- `cd clients/flutter/tastecode_ui && flutter test`
  - Hangs on `test/conversation_mermaid_display_test.dart` test `linked markdown artifacts render inline in the main conversation`.
- `cd clients/flutter/tastecode_ui && flutter analyze`
  - Fails on four missing `@override` annotations in `lib/src/auth/auth_controller.dart` and one `prefer_const_constructors` lint in `lib/src/components/sidebar.dart`.
- `cd clients/flutter/tastecode_ios && flutter build ios --no-codesign`
  - Blocked by local Xcode setup: iOS 26.5 platform is not installed for the generic iOS device destination.

## Remaining Gaps

### 1. Go MCP default-server test is stale

`go/internal/config/types.go` now adds the default hosted Higgsfield MCP server.
`go/internal/config/config_test.go` has coverage for that config, and
`go/internal/runtime/plugin_tools_test.go` covers the bundled plugin discovery.
The remaining failure is the app-level count assertion in
`go/internal/tastecodeapp/main_test.go`.

Fix:

- Replace the hard-coded `len(servers) != 5` assertion with either `want 6` or,
  preferably, a name-based assertion that requires the known default server set.
- Add explicit Higgsfield assertions alongside the existing Cloudflare, GitHub,
  and Railway assertions.

Acceptance:

- `cd go && go test ./internal/tastecodeapp`
- `make check-go`

### 2. Desktop inline Markdown artifact preview test hangs

The focused desktop test
`linked markdown artifacts render inline in the main conversation` does not
finish. A simpler Mermaid test passes, so the problem is likely in the new
inline Markdown artifact preview path, the nested Mermaid card lifecycle, or a
pending render timer/test fake WebView interaction.

Fix:

- Reproduce with:
  `cd clients/flutter/tastecode_ui && flutter test test/conversation_mermaid_display_test.dart --plain-name "linked markdown artifacts render inline in the main conversation"`
- Inspect `_InlineMarkdownArtifactPreview` in
  `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
  and `_MermaidDiagramCardState` in
  `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`.
- Make the test close the Mermaid timer deterministically, likely by emitting a
  rendered event for the nested Mermaid card or by making `_MermaidDiagramCard`
  cancel the timeout after test/fake WebView rendering is observed.
- Keep production behavior intact: real Mermaid render timeout should still
  protect users when CDN/WebView rendering fails.

Acceptance:

- Focused test above completes without manual kill.
- `cd clients/flutter/tastecode_ui && flutter test test/conversation_mermaid_display_test.dart`
- `cd clients/flutter/tastecode_ui && flutter test`

### 3. Desktop Flutter analyzer is not green

Current analyzer failures:

- `clients/flutter/tastecode_ui/lib/src/auth/auth_controller.dart`
  - add `@override` to `state`, `signIn`, `retryExchange`, and `logout`.
- `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
  - make the storage icon at the session-persistence settings section `const`.

Acceptance:

- `cd clients/flutter/tastecode_ui && flutter analyze`

### 4. CI misses iOS-only changes

`.github/workflows/workspace-ci.yml` runs `make check-flutter`, and that target
does include `clients/flutter/tastecode_ios`. However, the workflow path filters
only include `clients/flutter/tastecode_ui/**`. An iOS-only PR can therefore
avoid CI even though the checked target expects iOS to be part of the workspace.

Fix:

- Add `clients/flutter/tastecode_ios/**` to the `push` and `pull_request` path filters.

Acceptance:

- `python3 .github/scripts/check_doc_source_of_truth.py`
- Manual review of `.github/workflows/workspace-ci.yml`

### 5. TestFlight docs point at the old iOS location

`docs/testflight/deploy-ios-app-to-testflight.md` still says the iOS app lives
under `clients/flutter/tastecode_ui` and references
`clients/flutter/tastecode_ui/ios/Runner.xcworkspace`. The root README and the
actual package now use `clients/flutter/tastecode_ios`.

Fix:

- Update the TestFlight deployment doc to use `clients/flutter/tastecode_ios`.
- Update build/archive output paths and examples.
- Keep the checklist linked from `docs/testflight/iphone-public-runtime-beta-checklist.md`.

Acceptance:

- `python3 .github/scripts/check_doc_source_of_truth.py`
- Manual grep:
  `rg -n "tastecode_ui/ios|clients/flutter/tastecode_ui" docs/testflight`

### 6. iOS release build is blocked by local Xcode platform support

The iOS tests and analyzer are green, but `flutter build ios --no-codesign`
fails because this local Xcode install lacks the iOS 26.5 platform support for
the generic device destination.

Fix:

- Install the missing iOS platform in Xcode Settings > Components, or switch to
  a compatible Xcode/platform setup.
- Re-run the unsigned build from `clients/flutter/tastecode_ios`.

Acceptance:

- `cd clients/flutter/tastecode_ios && flutter build ios --no-codesign`

### 7. Test output is noisy from chat performance diagnostics

Desktop Flutter tests print many `[chat_perf]` lines. This does not currently
fail tests, but it makes CI failures harder to read and hid the point where the
desktop test hung.

Fix:

- Gate chat performance diagnostic prints behind an explicit debug/test flag, or
  suppress them by default in widget tests.

Acceptance:

- `cd clients/flutter/tastecode_ui && flutter test` has focused output and still
  preserves diagnostics when explicitly enabled.

## Build Order

1. Stabilize current WIP correctness:
   - fix the Go MCP default-server test;
   - fix the desktop inline Markdown/Mermaid hanging test;
   - clear desktop analyzer lints.
2. Restore repository-wide checks:
   - `make check-go`;
   - `cd clients/flutter/tastecode_ui && flutter test && flutter analyze`;
   - `cd clients/flutter/tastecode_ios && flutter test && flutter analyze`;
   - `cd landing/tastecode && npm run check`;
   - `python3 .github/scripts/check_doc_source_of_truth.py`.
3. Restore release builds:
   - `cd go && go build ./cmd/tastecode`;
   - `cd clients/flutter/tastecode_ui && flutter build macos --release`;
   - install missing Xcode iOS platform support;
   - `cd clients/flutter/tastecode_ios && flutter build ios --no-codesign`.
4. Patch release infrastructure and docs:
   - add iOS path filters to workspace CI;
   - update TestFlight docs to the standalone iOS package;
   - decide whether chat performance diagnostic logs should be opt-in for tests.
5. Final acceptance:
   - `make check`;
   - `make build`;
   - `scripts/build_flutter_macos_dmg.sh` if shipping a macOS DMG.

## Out Of Scope For This Build Plan

- New product features beyond the current WIP.
- Live Higgsfield generation, credit-consuming media operations, or hosted MCP
  authentication validation.
- Full TestFlight upload/signing; this plan only restores the unsigned iOS build
  gate and fixes stale deployment docs.
