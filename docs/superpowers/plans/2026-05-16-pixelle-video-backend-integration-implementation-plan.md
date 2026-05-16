# Pixelle Video Backend Integration Implementation Plan

> Spec: `docs/superpowers/specs/2026-05-16-pixelle-video-backend-integration-design.md`
>
> Goal: add a safe, local-or-remote Pixelle-Video backend integration to the existing TasteCode video plugin so users can plan, scaffold, check, and optionally run Pixelle short-video jobs from CLI/tool actions and the Flutter plugin UI without requiring live AI generation in default tests.

## Constraints and assumptions

- Keep the integration inside the existing video plugin surface unless a narrowly-scoped shared helper is unavoidable.
- Do not vendor Pixelle-Video into this repo.
- Do not run live Pixelle generation in tests.
- Default behavior must be safe and offline-friendly: planning, setup scripts, config validation, and dry-run command previews should work without model credentials or GPU services.
- Generated artifacts must stay under `.planning/video/pixelle` by default.
- Avoid printing secrets. Environment variables and config paths may be named; secret values must not be echoed.
- Preserve existing `video.py` actions and existing Flutter plugin-panel behavior.

## Phase 1: Add Pixelle action metadata to the video plugin

### Files

- `go/plugins/video/plugin.json`
- `go/plugins/video/SKILL.md` or bundled video workflow docs if present
- `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart` only if labels/metadata require UI snapshot updates

### Steps

1. Open `go/plugins/video/plugin.json` and inspect current action ids, sidebar tabs, prompts, and input fields.
2. Add Pixelle-oriented actions while preserving all existing action ids:
   - `pixelle_plan` or `pixelle` for planning/scaffolding a Pixelle job.
   - `pixelle_setup` for local setup guidance/helper creation.
   - `pixelle_check` for config and service readiness checks.
   - `pixelle_run` for explicit execution; mark/label as advanced or live where the manifest supports it.
3. Add concise descriptions that make safety clear:
   - plan/scaffold does not generate video,
   - run requires a configured local Pixelle checkout or remote API,
   - secrets must be supplied through env/config, not UI text.
4. Add user-facing input hints for topic, style/template, duration, aspect ratio, backend URL/config path, and dry-run.
5. Update plugin docs/skill text with example commands:
   - `/video pixelle topic="Why reading changes your brain" dry_run=true`
   - `/video pixelle_setup service_dir="$HOME/.tastecode/services/pixelle-video"`
   - `/video pixelle_check`
   - `/video pixelle_run topic="..." confirm_live=true`

### Acceptance checks

- `python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py --help` still works if supported.
- `go test ./internal/webui` still compiles plugin metadata consumers.
- Flutter plugin sidebar tests still pass or are updated only for intentional text changes.

## Phase 2: Implement Pixelle session planning and artifact model in `video.py`

### Files

- `go/plugins/video/tools/video.py`
- Optional: new small helpers in the same file unless it becomes unmanageable

### Steps

1. Read existing helper patterns in `video.py`:
   - `create_session`
   - `status`
   - `resolve_workspace_file`
   - `int_value`
   - report writers such as `write_demo_report` and `write_reframe_report`
   - final JSON response shape from `main()`/action dispatch.
2. Add Pixelle input parsing helpers:
   - `pixelle_topic(input_data)` from `topic`, `objective`, `prompt`, or `args`.
   - `pixelle_backend(input_data)` with modes like `local`, `remote`, and `dry_run`.
   - `pixelle_paths(paths, input_data)` resolving:
     - session directory under `.planning/video/pixelle/<slug>-<timestamp>`
     - optional `service_dir`
     - optional config path
     - expected output path.
3. Add `create_pixelle_session(input_data, action)` that writes:
   - `job.json` containing topic, style/template, aspect ratio, duration, backend mode, created time, and requested action.
   - `README.md` or `PIXELLE.md` describing next commands and requirements.
   - optional `pixelle.config.example.yaml` or a rendered config fragment without secrets.
4. Return JSON consistent with other actions. Include at least:
   - `ok: true`
   - `mode: "pixelle"`
   - `action`
   - `session`
   - `session_dir`
   - `job_path`
   - `report_path`
   - `dry_run`
   - `next_steps`
5. Wire actions in dispatch:
   - `pixelle`, `pixelle_plan`, `pixelle_setup`, `pixelle_check`, `pixelle_run`.
6. Make `pixelle` default to plan/scaffold unless `run=true` or the action is `pixelle_run`.
7. Ensure missing topic returns a clear non-zero error for plan/run, but setup/check can run without a topic.

### Acceptance checks

Run offline commands from the workspace root:

```sh
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle","topic":"Why reading changes your brain","dry_run":true,"workspace":"/Users/dev/autobytaste/taste-code"}'
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle_setup","workspace":"/Users/dev/autobytaste/taste-code"}'
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle_check","workspace":"/Users/dev/autobytaste/taste-code"}'
```

Expected: commands exit 0, write artifacts under `.planning/video/pixelle`, and do not require Pixelle, GPU, ComfyUI, or model keys.

## Phase 3: Add setup helper generation for local Pixelle-Video

### Files

- `go/plugins/video/tools/video.py`
- Generated at runtime: `.planning/video/pixelle/bin/pixelle-helper` or `.tastecode/pixelle/pixelle-helper` depending existing plugin conventions

### Steps

1. Implement `pixelle_setup(input_data)` as a safe helper writer, not an automatic heavy installer.
2. The helper should support commands such as:
   - `status`
   - `clone`
   - `install`
   - `start-web`
   - `check-config`
   - `dry-run-job <job.json>`
3. Default helper behavior:
   - print planned commands before executing,
   - require explicit flags for network clone/install,
   - never print configured secret values,
   - place checkout at `$HOME/.tastecode/services/pixelle-video` unless overridden.
4. Setup output should include detected readiness:
   - Python available,
   - Git available,
   - service dir exists,
   - Pixelle config exists,
   - web/API endpoint configured.
5. Keep helper POSIX-shell compatible for macOS/Linux.

### Acceptance checks

```sh
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle_setup","workspace":"/Users/dev/autobytaste/taste-code"}'
sh /Users/dev/autobytaste/taste-code/.planning/video/pixelle/bin/pixelle-helper status
```

Expected: no network access is required for `status`; output redacts any env values.

## Phase 4: Implement Pixelle readiness checks and dry-run command generation

### Files

- `go/plugins/video/tools/video.py`
- `go/plugins/video/tests` if an existing plugin test folder exists; otherwise add focused Python tests near existing plugin test conventions

### Steps

1. Implement `pixelle_check(input_data)`:
   - validate `service_dir` if provided,
   - validate `config_path` if provided,
   - optionally probe `backend_url` only when `probe=true`, with short timeout,
   - report missing optional pieces as warnings, not fatal, unless `strict=true`.
2. Implement dry-run generation for a Pixelle job:
   - local command preview, for example `cd <service_dir> && ... --config <config> --topic <topic>` based on Pixelle’s actual CLI/API entrypoint discovered during implementation.
   - remote request preview, redacting Authorization/API key values.
3. For `pixelle_run`, require an explicit opt-in such as `confirm_live=true` unless `dry_run=true`.
4. If live execution is implemented in this phase, use subprocess timeout and stream-safe output capture; otherwise return a clear “prepared_not_executed” result with exact manual command.
5. Write status updates into the session `job.json` or a `status.json` file.

### Acceptance checks

```sh
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle_run","topic":"Test","dry_run":true,"workspace":"/Users/dev/autobytaste/taste-code"}'
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle_run","topic":"Test","workspace":"/Users/dev/autobytaste/taste-code"}'
```

Expected:

- dry-run exits 0 and returns a redacted command/request preview.
- non-dry-run without `confirm_live=true` exits non-zero or returns a clear guarded error without starting generation.

## Phase 5: Add Go/web plugin execution tests if route support is needed

### Files

- `go/internal/webui/plugin_mcp_handlers.go` only if a generic plugin action route needs to be added
- `go/internal/webui/api_types.go` if request/response DTOs are needed
- `go/internal/webui/server_test.go` or a new focused `plugin_action_test.go`

### Steps

1. Confirm whether plugin right-sidebar actions currently execute through chat/tool submission or through a web endpoint.
2. If there is no generic web endpoint for plugin action execution and the Pixelle UI requires one, add a narrow route:
   - `POST /api/plugins/{id}/actions/{action}` or match existing route conventions.
3. Reuse existing plugin command execution code if available; do not create a second plugin runner.
4. Validate:
   - plugin id exists,
   - action id exists in manifest,
   - disabled plugin returns a clear error if current conventions require that,
   - request JSON maps to tool input.
5. Add tests using a temporary workspace and a harmless plugin action or mocked runner.

### Acceptance checks

```sh
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui
```

Expected: route tests pass and existing split-handler refactor remains compiled.

## Phase 6: Update Flutter runtime models and plugin panel only if needed

### Files

- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart`
- `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart`
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

### Steps

1. Inspect current `PluginSummaryItem`, `PluginRightSidebarTabItem`, and `PluginRightSidebarActionItem` parsing.
2. If the Pixelle manifest uses only existing fields, do not change models.
3. If advanced/live/dry-run badges need new metadata, add optional fields with permissive JSON parsing and defaults.
4. Ensure `PluginWorkflowPanel` renders Pixelle actions without overflow:
   - long descriptions wrap,
   - live action warning is visible,
   - input guidance is understandable.
5. Add/update Flutter tests for:
   - parsing new optional fields,
   - displaying Pixelle action labels,
   - preserving run callback behavior with the selected input.

### Acceptance checks

```sh
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/plugin_sidebar_panel_test.dart
```

Expected: tests pass without requiring a running Go backend.

## Phase 7: Add documentation and examples

### Files

- `go/plugins/video/README.md` if present, otherwise `go/plugins/video/SKILL.md`
- `docs/superpowers/specs/2026-05-16-pixelle-video-backend-integration-design.md` only for small clarifying amendments if implementation discovers mismatches
- Optional new user doc under `docs/` if existing plugin docs have a location

### Steps

1. Document three workflows:
   - offline plan/scaffold,
   - local Pixelle setup/check,
   - guarded live generation.
2. Include configuration examples without real secrets.
3. Include artifact paths and troubleshooting:
   - missing Pixelle checkout,
   - missing config,
   - backend unreachable,
   - live generation not confirmed,
   - expected GPU/model dependencies are external to TasteCode.
4. Mention that Pixelle is Apache-2.0 upstream but not vendored.

### Acceptance checks

- Documentation examples match implemented action ids and JSON keys.
- No secrets or machine-specific paths beyond documented defaults.

## Phase 8: Full verification and commit

### Commands

Run targeted checks first:

```sh
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle","topic":"Why reading changes your brain","dry_run":true,"workspace":"/Users/dev/autobytaste/taste-code"}'
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle_setup","workspace":"/Users/dev/autobytaste/taste-code"}'
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle_check","workspace":"/Users/dev/autobytaste/taste-code"}'
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui ./internal/plugin/...
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/plugin_sidebar_panel_test.dart
```

If time allows, run broader checks:

```sh
cd /Users/dev/autobytaste/taste-code/go && go test ./...
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test
```

### Final review checklist

- Pixelle plan/setup/check paths work offline.
- Live run has an explicit confirmation guard.
- Generated files stay in `.planning/video/pixelle` or documented helper path.
- No secret values are printed or persisted in reports.
- Existing video plugin actions still work.
- Existing web UI plugin routes still compile.
- Flutter model parsing remains backward-compatible.
- The implementation commit message should be similar to:
  - `feat: add pixelle video backend planning integration`

## Out of scope for this plan

- Bundling or forking Pixelle-Video.
- Guaranteeing Pixelle model downloads or GPU provisioning.
- Building a full custom Pixelle editor in Flutter.
- Running live AI video generation in CI.
