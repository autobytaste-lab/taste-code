# Compact Tool Filename Display Design

## Context

The main Flutter chat compact tool row can show file-writing tool calls without the target filename, for example displaying only `wrote` or `writing` for a `write_file` call. Users need the compact row to identify which file was written without expanding tool details.

The relevant runtime flow is:

1. The Go web UI server emits tool events with tool name, input, output, status flags, and assets.
2. Flutter parses those events into `RuntimeTool` instances.
3. The main chat tool row calls `buildToolLineSummary(tool)`.
4. `buildToolLineSummary()` uses `toolHumanLabel()` and `_toolTargetLabel()` in `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart` to build the compact row title.

The approved scope is the main Flutter chat compact tool row. The compact title should show a basename for any file-changing tool when a path is available.

## Decision

Implement the fix in the Flutter presentation helper layer. Do not change the Go stream DTO/API for this issue.

This keeps the behavior close to the existing compact-title construction logic and avoids duplicating tool-input parsing between Go and Flutter. It also keeps related Flutter surfaces that depend on `ToolLineSummary` aligned with the main compact row.

## User-facing behavior

When a file-changing tool has a path in its input, output, embedded JSON, or patch-derived metadata, compact mode should include the basename in the title:

- `write_file` with `/repo/lib/main.dart` -> `wrote main.dart`
- running `write_file` with `/repo/lib/main.dart` -> `writing main.dart`
- `edit_file` with `/repo/go/server.go` -> `edited server.go`
- running `edit_file` with `/repo/go/server.go` -> `editing server.go`
- `create_file` or create aliases with `/repo/config.json` -> `created config.json`
- failed file-changing tools still show the filename; failure remains represented by the existing status/error styling.

The compact title should use only `basenamePath(path)`. Full paths should remain available through existing detail rows and artifact links via `summary.filePath`.

## Component design

Primary file:

- `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`

Relevant existing functions:

- `buildToolLineSummary(RuntimeTool tool)`
- `toolHumanLabel(RuntimeTool tool)`
- `_toolTargetLabel(RuntimeTool tool, Map<String, dynamic> inputMap, Map<String, dynamic> outputMap)`
- `_toolFilePath(...)`
- `basenamePath(...)`
- `simplifyToolName(...)`

The implementation should strengthen the existing compact-title path rather than adding a special case in `_ToolRow`. The helper should continue to rely on existing tool-name normalization and path extraction rules.

A file-changing tool includes existing normalized file-change categories such as `write`, `edit`, `create`, and `update`, plus tools already classified by `isFileChangeTool(tool)` because they contain patch/diff evidence.

## Path extraction rules

Path extraction should keep the existing priority order and supported field names. Recognized values include direct and nested forms such as:

- `path`
- `filePath`
- `file_path`
- `filepath`
- `absolutePath`
- `absolute_path`
- `resultPath`
- `result_path`
- `resultFile`
- `result_file`
- `changedFile`
- `changed_file`
- `editedFile`
- `edited_file`
- `targetPath`
- `target_path`
- `targetFile`
- `target_file`
- `file`

Existing embedded JSON decoding and patch-derived path fallback should continue to work. If both input and output contain paths, the current priority favoring output/result paths should remain.

## Fallbacks and edge cases

The fix should be defensive:

- If no usable path exists, keep the current fallback title instead of inventing a filename.
- If a path is non-empty but unusual, pass it through `basenamePath()` consistently with existing behavior.
- If tool input/output cannot be decoded as JSON, no exception should escape.
- Terminal, search, read, todo, browser, agent, and other non-file-changing tool titles should not change unless they already carry file-change evidence.
- Running, completed, and failed states should all preserve the filename when available.

## Testing plan

Add or update Flutter tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart` because the behavior is pure helper logic and does not require brittle widget layout assertions.

Test cases:

1. `write_file` with JSON input containing `path` returns title `wrote example.dart` and preserves the original path in `summary.filePath`.
2. Running `write_file` with a path returns `writing example.dart`.
3. `edit_file` with a path returns `edited example.dart`.
4. `create_file` or a create alias with a path returns `created example.dart`.
5. A file-changing tool with an output/result path overriding an input path uses the output basename.
6. A file-changing tool without any path does not crash and keeps a sensible fallback title.

No Go tests are required because the design does not change the Go API or stream conversion.

## Out of scope

- Changing the Go server DTO schema.
- Showing full paths in compact titles.
- Redesigning tool-row layout or styling.
- Changing non-file tool labels.
- Adding widget-level special cases for `write_file`.
