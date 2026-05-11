# Tool Call Terminal Result Display Design

Date: 2026-05-11
Status: Approved design; awaiting written spec review

## Summary

Update TasteCode's visible tool-call result display so failed shell commands look like a real terminal transcript to the end user. The UI should not show internal model-facing retry guidance such as:

```text
Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.
Output:
...
Error: bash command failed with exit_code:1
```

For shell/terminal tools, the conversation should show the command prompt, stdout/stderr content, and exit status in a terminal-style view. The assistant/model should still receive enough failure detail to diagnose the issue and retry with a corrected tool call.

## Goals

- Hide internal retry guidance from the human-facing conversation display.
- Render failed bash/terminal tool results as terminal-like transcripts.
- Preserve stdout/stderr line breaks and existing ANSI color handling.
- Keep exit status visible in the tool row/header.
- Preserve model-facing diagnostic detail so automatic correction/retry behavior does not regress.
- Keep full-detail/copy-detail debugging affordances available.
- Avoid changing non-terminal tool display unless the known runtime failure wrapper is clearly detected.

## Non-goals

- Redesign all tool cards.
- Remove diagnostic information from the model/tool protocol.
- Change bash execution semantics, sandbox behavior, or exit-code handling.
- Implement automatic remediation for Go module path errors or other command-specific failures.
- Add visual mockups or new terminal emulator behavior.

## Current Context

The runtime currently wraps tool execution errors in `go/internal/runtime/conversation.go` through `repairableToolFailureOutput`. That wrapper intentionally tells the assistant/model to diagnose and retry. Bash execution itself returns structured JSON from `go/internal/tools/bash.go`, including `stdout`, `stderr`, `interrupted`, `returnCodeInterpretation`, and `noOutputExpected`.

The Flutter UI already has a terminal-style renderer for terminal tools in `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`, especially `_RunToolShellDetail`, `_RunToolShellTranscript`, `_runToolShellText`, and `_runToolDisplayOutput`. The problem is that the user-visible `RuntimeTool.output` can contain the model-facing wrapper instead of a clean shell transcript.

## Recommended Approach

Separate model-facing retry guidance from user-facing terminal display.

The preferred implementation is runtime-backed display metadata if it fits the existing event contract cleanly. If that would be too invasive, a targeted Flutter-side cleanup is acceptable as the first pass. In both cases, the user-visible terminal transcript should be derived from the bash command input plus structured bash stdout/stderr output, while the model-facing tool result can retain retry guidance.

### Alternatives Considered

1. **UI-only cleanup**
   - Flutter detects the known failure wrapper, extracts the embedded bash JSON, and renders terminal text.
   - Pros: minimal runtime change, preserves model behavior.
   - Cons: Flutter parses a runtime wrapper format; other clients may still need the same logic.

2. **Runtime emits structured display metadata**
   - Go keeps model output as-is but emits a separate user-display payload such as a terminal transcript.
   - Pros: clean separation of model protocol and UI presentation; reusable across clients.
   - Cons: requires event/model schema changes and broader tests.

3. **Remove the wrapper for bash failures**
   - Go returns only raw structured output or terminal transcript on bash failure.
   - Pros: simplest visible output everywhere.
   - Cons: risks regressing model retry behavior and non-bash error recovery.

The recommended behavior is option 2 when practical, otherwise option 1. Option 3 should not be used for this change.

## Architecture

Tool execution remains unchanged. `ExecuteBash` continues to return structured JSON and nonzero command exits can still surface as tool execution errors. The runtime may keep `repairableToolFailureOutput` or equivalent model-facing content for failed tool calls.

A separate user-facing shell display formatter should produce terminal transcript text for terminal/bash tools. It should use:

- command from tool input JSON
- `stdout` from bash output JSON
- `stderr` from bash output JSON
- `returnCodeInterpretation` for status text, such as `exit_code:1`

Flutter should render terminal tools from this clean display representation. If structured display data is absent, Flutter falls back to deriving the display from `RuntimeTool.output`. The existing full-detail dialog and copy-detail action can still expose raw input/output for debugging.

## Components

### Go runtime

- Keep bash execution result structure unchanged.
- Keep model-facing failure output repairable so the assistant/model can retry.
- If implementing runtime display metadata, add a focused formatter that creates clean shell display text for bash/terminal tool results without the repair wrapper.
- Preserve exit code/status metadata for the UI.

### Flutter runtime models

- Keep `RuntimeTool.output` as the raw event value for compatibility.
- Add or reuse helper logic that derives a terminal display output for terminal tools.
- When the output contains the known model-facing wrapper, strip the wrapper for display and parse the embedded bash JSON when possible.

### Flutter conversation components

- `_RunToolShellDetail` should display command prompt, clean stdout/stderr, and status text.
- `_runToolDisplayOutput` or a nearby helper should become responsible for producing user-friendly shell output.
- `_RunToolShellTranscript` should continue to handle ANSI text spans and monospace terminal styling.
- Non-terminal tools should keep the existing compact detail display unless the known wrapper is explicitly recognized and safely cleaned.

## Data Flow

```text
bash tool runs
  ↓
Go tool executor returns structured JSON plus non-nil error for nonzero exit
  ↓
Runtime creates model-facing repairable failure output
  ↓
Runtime emits tool result event
  ↓
Flutter receives RuntimeTool
  ↓
Flutter uses display metadata or derives clean terminal transcript
  ↓
User sees terminal-like command/result, not internal retry guidance
```

## Error Handling and Edge Cases

### stdout only

Show stdout below the command. Status text shows success or the exit code.

### stderr only

Show stderr below the command. For nonzero exits, do not add internal retry guidance.

### stdout and stderr

Show stdout first and stderr second, matching the current structured field order. Preserve line breaks.

### no output

Show `No output yet…` while running and `No output` after completion. If a failed command has no stdout/stderr, show a concise fallback such as the error text or `Command failed`.

### wrapped runtime failure

If output begins with the known wrapper:

```text
Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.
Output:
```

strip that wrapper for conversation display. Parse the embedded JSON if possible. If parsing fails, display the remaining output without the wrapper text.

### non-bash tools

Keep existing behavior for non-terminal tools. Do not globally strip all error text from all tools unless the exact runtime wrapper is detected.

## Example

Given raw model-facing output similar to:

```text
Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.
Output:
{"stdout":"","stderr":"go: cannot find main module, but found .git/config in /Users/dev/autobytaste/taste-code\n\tto create a module there, run:\n\tgo mod init\n","interrupted":false,"dangerouslyDisableSandbox":true,"returnCodeInterpretation":"exit_code:1","noOutputExpected":false}
Error: bash command failed with exit_code:1
```

The visible terminal display should be:

```terminal
$ go test ./...

go: cannot find main module, but found .git/config in /Users/dev/autobytaste/taste-code
        to create a module there, run:
        go mod init
```

The status/header should still show `exit_code:1`.

## Testing

### Flutter tests

Add focused helper-level tests for terminal display extraction:

- Wrapped bash failure is cleaned: display includes stdout/stderr and excludes `Tool execution failed`, `Diagnose the failure`, raw JSON braces, and duplicate `Error: bash command failed...` when structured parsing succeeds.
- Plain bash JSON displays as terminal output: stdout/stderr are joined cleanly.
- Non-JSON wrapped failure fallback: the wrapper is stripped while useful failure details remain.
- Successful bash output remains unchanged.
- Non-bash tool output remains unaffected.

### Go tests

If runtime-side display metadata is added, test that:

- Model-facing failure output still contains retry guidance.
- User-display payload excludes the repair wrapper.
- Exit code/status remains available for the UI.

If the first implementation is UI-only cleanup, Go tests are optional beyond existing runtime coverage.

## Acceptance Criteria

- The visible Flutter conversation no longer shows internal retry guidance for failed shell tool results.
- Failed shell commands render like a terminal transcript.
- The command line appears once as `$ <command>`.
- stdout/stderr content appears with preserved line breaks.
- Exit code remains visible as status text or a chip.
- Raw bash result JSON is not shown in the primary conversation display when structured parsing succeeds.
- Duplicate `Error: bash command failed with exit_code:N` is not shown when stdout/stderr already explain the failure.
- Full-detail/copy-detail debugging remains available.
- Model/runtime retry behavior has enough diagnostic detail to continue working.

## Implementation Boundary

This design is focused enough for one implementation plan. It should touch only the shell tool display path and, if chosen, a small runtime event/display metadata path. It should not include broad tool card redesign, command-specific remediation, or unrelated refactors.
