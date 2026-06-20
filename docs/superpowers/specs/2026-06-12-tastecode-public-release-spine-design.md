# TasteCode Public Release Spine Design

Date: 2026-06-12

## Summary

TasteCode's north-star release is an all-in-one productivity platform with a desktop app, CLI/runtime, mobile pairing, provider configuration, and full plugin support. This design scopes the first safe release slice to a macOS desktop app plus installable CLI/runtime, optimized for a new user's first-run success.

The slice focuses on a release-oriented spine around the existing Go runtime and Flutter macOS client. A new onboarding/configuration contract will let the desktop app guide users through runtime connection, provider/model setup, bundled plugin configuration, MCP provider setup, and a first useful chat workflow. The design intentionally avoids a broad rewrite of the high-coupling runtime, webui, plugin, MCP, and client packages.

## Goals

- Ship a public-release path for macOS desktop plus CLI/runtime.
- Let a new user install, configure a provider/model, enable or configure a plugin/MCP provider, and complete a useful chat workflow without reading documentation.
- Support provider/model setup and plugin-specific credentials/settings in the UI.
- Support bundled plugins plus MCP provider install/configuration through existing catalog/deeplink surfaces where possible.
- Add stable onboarding status contracts so Flutter does not infer readiness from many unrelated APIs.
- Preserve existing runtime, tool execution, provider routing, permission, plugin, MCP, and session behavior.

## Non-goals

- Cross-platform desktop packaging for Windows/Linux in this slice.
- Making iOS/mobile pairing a required public-release path.
- Public third-party plugin publishing marketplace.
- Local custom plugin manifest installation from disk.
- Full portable configuration import/export profiles.
- Complete runtime policy, remote access, telemetry, gateway auth, or update-channel configuration.
- Deep package decomposition of all high-coupling runtime/webui areas before first release.

## Architecture

TasteCode keeps its existing architectural shape:

- `go/internal/tastecodeapp` starts the CLI, REPL, and web runtime.
- `go/internal/webui` exposes runtime, settings, plugin, MCP, and session APIs.
- `go/internal/api` and `go/internal/runtime/modelrouting` own provider/model behavior.
- `go/internal/plugin`, `go/internal/mcp`, `go/internal/mcpprovider`, and `go/internal/pluginmcp` own bundled plugin and MCP lifecycle behavior.
- `clients/flutter/tastecode_ui` owns the public macOS desktop onboarding and configuration UI.

The new conceptual layer is a **Release Onboarding + Configuration Contract**. It coordinates existing runtime APIs into a first-run path but does not own provider calls, plugin execution, chat turns, or tool execution.

The release spine performs these steps:

1. Detect runtime health.
2. Detect whether provider/model configuration exists.
3. Guide provider/model setup.
4. Show bundled plugins and MCP provider readiness.
5. Enable or configure one useful plugin/MCP provider.
6. Start a successful chat workflow.
7. Surface actionable diagnostics if any step fails.

The implementation should define small typed Go API responses for onboarding status. This gives the Flutter app a stable readiness contract and avoids duplicating backend rules in client widgets.

## Components

### Runtime launcher and connection layer

The macOS app should connect to a configured runtime API base or start/discover a bundled or local `tastecode web` runtime. The UI must show clear runtime states:

- starting,
- connected,
- failed,
- needs runtime install,
- incompatible runtime version.

The CLI remains buildable and installable as `tastecode`.

### Onboarding status API

A compact Go-side API should summarize what first-run UI needs:

- runtime version and compatibility,
- provider/model readiness,
- active model/profile,
- plugin readiness,
- MCP provider readiness,
- workspace/session readiness,
- diagnostics/warnings,
- recommended next step.

This API is a read model. Writes should continue to use existing settings, plugin, and MCP APIs unless a small addition is needed to complete the onboarding flow.

### Provider/model setup UI

The Flutter macOS UI should let users configure provider credentials, base URLs where relevant, active provider/model selection, and routing/profile selection. Validation states should be explicit:

- configured,
- missing key/token,
- invalid key/token,
- invalid base URL,
- provider unreachable,
- selected model unavailable,
- quota/rate-limit/auth failure.

### Plugin and MCP setup UI

The Flutter macOS UI should show bundled plugins and MCP providers with enough state for a new user to act:

- bundled plugin vs MCP provider,
- installed/enabled,
- needs credentials,
- failed setup,
- ready,
- disabled.

Users should be able to enable/disable bundled plugins, configure plugin credentials/settings, install/configure MCP providers from existing catalog/deeplink surfaces, and view setup/status output.

### First useful workflow

Once runtime, provider/model, and at least one plugin/MCP path are ready, the app should guide users into a normal chat workflow:

1. open or select a workspace,
2. start chat,
3. use the configured provider/model,
4. invoke or verify at least one plugin/MCP-backed capability,
5. save the session.

This same path becomes the release smoke-test path and should be mirrored in documentation and QA checklists.

## Data Flow

1. Flutter macOS starts.
2. The app checks whether a runtime API base is configured.
3. If needed, it starts or discovers `tastecode web`.
4. The app calls the onboarding status API.
5. Runtime returns a compact readiness object with version, provider/model, plugin/MCP, workspace/session, diagnostics, and recommended next step.
6. Flutter renders the next onboarding screen from that status object.
7. Provider/model setup writes through existing settings endpoints.
8. Runtime validates configuration and returns updated onboarding status.
9. Plugin/MCP setup uses existing plugin and MCP catalog/status/install/configuration APIs where possible.
10. Runtime performs setup/status checks and returns updated onboarding status.
11. Once ready, Flutter opens the normal chat workspace.
12. Chat turns use the existing runtime stream, tool executor, permission model, and session persistence.

The key rule is: onboarding reads from one status contract, while writes use existing settings/plugin/MCP APIs wherever possible.

## Error Handling and Diagnostics

Errors should be normalized for new users, not only for developers reading logs. The onboarding status API should classify failures as:

- runtime errors: runtime missing, failed to start, wrong version, port unavailable, API unreachable,
- provider errors: missing key/token, invalid key/token, invalid base URL, provider unreachable, model unavailable, quota/rate-limit/auth failure,
- plugin errors: disabled plugin, missing credentials, setup script failed, missing local dependency, manifest invalid, tool unavailable,
- MCP provider errors: install failed, OAuth incomplete, command missing, server health check failed, provider disabled,
- workspace errors: no workspace selected, inaccessible workspace, permission/sandbox denial,
- unknown/internal errors: unexpected runtime or API failure with copyable details.

Each user-facing error should include:

1. short plain-language summary,
2. specific next action,
3. show-details area with logs/status codes/command output,
4. retry action where safe,
5. documentation pointer when manual setup is required.

Diagnostics should reuse existing `doctor`, plugin status, MCP status, provider validation, and stored tool-error mechanisms where possible. The release smoke path should fail if a first-run step returns an ambiguous or unclassified error.

## Testing and Release Verification

### Go/runtime tests

- Unit tests for the onboarding status aggregator:
  - no provider configured,
  - provider configured,
  - provider validation failure,
  - plugin disabled,
  - plugin needs credentials,
  - MCP provider installed/failed/ready,
  - runtime/version metadata.
- Web/API tests for the onboarding endpoint and any settings/plugin/MCP endpoint changes.
- Regression tests for provider settings and plugin/MCP response shapes used by Flutter.

### Flutter/macOS tests

- DTO/model tests for onboarding status responses.
- Widget tests for:
  - runtime connecting and failed states,
  - provider setup states,
  - plugin/MCP setup states,
  - ready-to-chat state.
- Scripted or manual smoke path for launch, configure provider, enable/configure plugin or MCP provider, start chat, and verify session save.

### CLI/release checks

- `go build ./cmd/tastecode` succeeds.
- `tastecode doctor` gives useful output before and after setup.
- `tastecode web` starts cleanly and exposes runtime status.
- macOS app can find, start, and connect to the runtime.
- Release artifacts include enough docs for app and CLI install.

### Manual/credential-gated checks

- At least one real provider check with user-supplied credentials.
- At least one bundled plugin setup/status check.
- At least one MCP provider install/status check.
- No secrets are written into committed files or logs.

## Acceptance Criteria

The release slice is successful when a clean macOS machine can:

1. install the macOS app and CLI/runtime,
2. start the app and connect to the runtime,
3. configure a provider/model,
4. enable or configure a bundled plugin or MCP provider,
5. enter a workspace,
6. complete a useful chat workflow,
7. save the session,
8. recover from common setup errors with clear next actions,
9. complete the path without reading external documentation.

## Decomposition for Later Slices

After this release spine is stable, later specs can address:

- cross-platform desktop packaging,
- mobile pairing as a first-class release flow,
- local custom plugin manifests,
- public plugin marketplace and publishing workflow,
- portable configuration profiles,
- broader runtime policy and telemetry configuration,
- deeper decomposition of high-coupling packages such as `runtime`, `webui`, `tastecodeapp`, plugin/MCP handlers, and provider routing.
