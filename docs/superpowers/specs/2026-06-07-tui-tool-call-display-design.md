# TUI Compact and Expanded Tool Call Display Design

Date: 2026-06-07

## Goal

Design the Go terminal TUI tool-call display so compact mode is suitable for non-technical users and expanded mode is suitable for technical users.

Compact mode should communicate what kind of work the assistant is doing without exposing implementation details. Expanded mode should preserve raw technical detail for audit and debugging.

## Context

The relevant implementation is in the Go Bubble Tea TUI package under `go/internal/tui`. Existing files include:

- `tool_display.go` for live tool action summaries and safe field extraction.
- `bubble_repl_render_tools.go` for tool section rendering, aggregate rows, collapsed preview rows, and detailed tool blocks.
- `bubble_repl.go` and `bubble_repl_render_assistant.go` for REPL model and assistant/history rendering.
- `bubble_repl_test.go`, `tool_display_test.go`, and `tool_block_test.go` for renderer behavior coverage.

Prior AutoByTaste plans already target one-line tool loop activity. This design refines the product contract: compact mode should be one plain-English activity line per tool loop/group; expanded mode should be a raw technical audit view.

## User-Facing Behavior

### Compact mode

Compact mode is the default non-technical display. It shows one line per tool loop/group, not one line per individual tool. The line answers only:

1. What kind of work is happening?
2. How many steps are involved?
3. How can the user see details?

Example compact lines:

```text
Working: Searching project · 2 steps · press ctrl+o for details
Working: Running checks · 3 steps · press ctrl+o for details
Done: Reading files · 4 steps · press ctrl+o for details
Problem: Running checks failed · 3 steps · missing package · press ctrl+o for details
```

Compact wording must avoid tool names such as `read_file`, `rg`, `bash`, and `grep_search`. It must also avoid raw JSON, raw logs, full commands, and individual per-tool rows.

For errors, compact mode remains one line, but includes a short plain-English reason when a safe reason is available.

### Expanded mode

Expanded mode is the technical audit/debug view. After the user presses `ctrl+o`, the TUI shows raw per-tool detail in execution order.

Expanded mode should include, as much as the current renderer supports:

- exact tool name, such as `bash`, `read_file`, or `grep_search`
- raw input JSON
- raw output text or JSON
- status: running, success, or error
- error output and non-zero exit details
- original ordering within the loop
- visually separate loops

The compact group line may remain visible as a group header above the expanded raw blocks. Expanded mode must not replace raw details with plain-English summaries.

## Architecture

The runtime/TUI boundary should remain unchanged. Runtime continues to emit and persist tool events as it does today. The design belongs in the Go Bubble Tea TUI renderer.

The renderer should have three clear units.

### 1. Tool loop grouping

The renderer should reuse existing contiguous tool-loop grouping and `ToolLoopID` behavior. A compact row represents a group, not a single tool. Assistant text between tools starts a separate visible group.

### 2. Plain-English compact summarizer

The compact summarizer converts a group of tool entries into:

- status: `Working`, `Done`, or `Problem`
- activity phrase, such as `Reading files`, `Searching project`, or `Running checks`
- step count, such as `1 step` or `3 steps`
- optional short error reason
- hint: `press ctrl+o for details`

The summarizer must be safe by default. It must not expose raw JSON, secret-like fields, internal tool names, full commands, multiline logs, or uncertain data.

### 3. Expanded raw renderer

The expanded raw renderer should preserve the existing detailed per-tool rendering path as much as possible. It should not depend on the compact summarizer for raw detail. This keeps compact UX changes isolated while preserving expanded/debug behavior.

## Compact Summarization Rules

### Status precedence

The compact status is determined by group state:

1. Any running tool means `Working`.
2. If no tools are running and any tool failed, use `Problem`.
3. Otherwise use `Done`.

### Activity phrase selection

The activity phrase is selected with an explicit precedence so the same group always produces the same user-facing category:

1. If any tool is running, classify from the latest running tool.
2. Else if any tool failed, classify from the latest failed tool.
3. Else classify from the latest completed tool.
4. If the selected tool is unknown or unsafe to summarize, use `Working`.

The selected tool is then mapped to non-technical language:

| Tool category | Compact phrase |
| --- | --- |
| file reads | `Reading files` |
| file writes or edits | `Editing files` |
| search or glob tools | `Searching project` |
| shell/test/check commands | `Running checks` |
| todo/task tools | `Updating task list` |
| team/agent tools | `Coordinating agents` |
| AutoByTaste/GSD tools | `Running workflow` |
| unknown tools | `Working` |

The compact display should prefer these generic phrases over specific paths, commands, or tool names.

### Line format

Normal, running, and successful groups use:

```text
<Status>: <Activity phrase> · <N steps> · press ctrl+o for details
```

Error groups use:

```text
Problem: <Activity phrase> failed · <N steps> · <optional safe reason> · press ctrl+o for details
```

If no safe error reason is available, omit the reason:

```text
Problem: Running checks failed · 3 steps · press ctrl+o for details
```

## Error Handling and Safety

Compact mode should fail safe. If the renderer cannot confidently summarize a tool or parse its input/output, it should show a generic but useful line rather than leaking internals:

```text
Working: Working · 2 steps · press ctrl+o for details
Problem: Working failed · 2 steps · press ctrl+o for details
```

Safety rules for compact mode:

- Do not show raw JSON input or output.
- Do not show internal tool names.
- Do not show multiline logs.
- Do not show secret-like fields or values.
- Do not show full shell commands.
- Do not show file paths unless explicitly added in a later approved design.
- Truncate short error reasons to a fixed small length.
- Prefer generic phrases over exposing uncertain data.

Expanded mode intentionally preserves raw technical content because the user explicitly requested a technical view. It should continue to use existing rendering behavior and existing redaction or sandbox conventions, but it should not hide ordinary raw details just because compact mode hides them.

## Testing and Acceptance Criteria

Testing should focus on TUI renderer behavior, not runtime or tool execution.

### Compact default

- A contiguous group of tool calls renders as exactly one compact line.
- The compact line contains plain-English activity, step count, and `press ctrl+o for details`.
- The compact line does not contain raw JSON, raw tool names, raw commands, or individual per-tool rows.

### Expanded technical mode

- With `ctrl+o` or expanded mode enabled, the same group shows raw per-tool detail in order.
- Raw input/output content remains available.
- Tool names remain visible.

### Error compact line

- A failed group renders one compact line with `Problem:`.
- If a safe short reason exists, it appears inline.
- The line still includes the details hint.
- The group does not auto-expand.

### Grouping

- Consecutive tools in the same loop produce one compact line.
- Assistant text between tools creates separate visible groups.
- Running updates update the single compact line rather than append new compact rows.

### Safety

- Compact tests cover malformed JSON, unknown tools, secret-like fields, and long outputs.
- Expanded tests confirm raw details remain available.

Likely test locations:

- `go/internal/tui/bubble_repl_test.go` for history rendering and compact/expanded behavior.
- `go/internal/tui/tool_display_test.go` or a focused helper test file for compact summarizer behavior.

## Non-Goals

- Do not change runtime tool execution.
- Do not change provider streaming or session persistence.
- Do not change API payload shapes.
- Do not redesign Flutter/Web UI tool-call display in this spec.
- Do not introduce per-group expansion controls beyond the existing `ctrl+o` details affordance.

## Implementation Notes

The likely implementation path is to adjust the current tool-section renderer so collapsed mode renders only the compact group line and no compact per-tool preview rows. Expanded mode should continue rendering per-tool detail rows/blocks in order.

The existing `tool_display.go` safe-summary helpers can inform compact phrase generation, but the final compact line should use non-technical category phrases rather than concrete tool names, paths, or commands.
