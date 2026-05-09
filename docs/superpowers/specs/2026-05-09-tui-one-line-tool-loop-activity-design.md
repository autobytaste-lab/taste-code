# TUI One-Line Tool Loop Activity Design

## Goal

Update the Go terminal TUI so each assistant tool loop displays as one compact activity row by default. Multiple tool calls in the same loop must not add more visible rows. Instead, the existing row updates to a single aggregate summary. The conversation flow should read as:

```text
● assistant message
◆ Tools running · 3 tools · Executing $ go test ./...
● assistant message
◆ Tools done · 2 tools · read README.md, grep TODO
```

The display should keep the current TasteCode tool-call style: fixed `◆` marker, running animation/color, muted metadata, concise tool details, and readable command/path/query summaries.

## Current Context

The Go TUI stores tool calls as `bubbleEntry{Role: "tool"}` values in `go/internal/tui/bubble_repl.go`. Tool stream events are processed through `upsertToolEntry`, which preserves `ToolUseID`, `ToolLoopID`, running state, error state, input, output, and duration.

Rendering already groups consecutive tool entries with `renderToolSectionWithFrame`, `groupToolEntries`, and `renderToolGroupWithFrame`. Some exploration tools are compacted today, but non-exploration tools can still create multiple visible rows. Existing tests cover tool loop separation, grouped exploration tools, running tool animation, parallel running tools, and expanded tool output.

## Recommended Approach

Keep the history/data model unchanged and implement the feature in the rendering layer.

Each contiguous tool loop should render as one aggregate activity row when `showToolOutput` is false. The individual tool entries remain in history so existing behavior for changed-file detection, copyable output, debugging, timing, and expanded details is preserved.

When `showToolOutput` is true, the TUI should render the aggregate row first, then append the existing detailed per-tool rows below it. This keeps `ctrl+o` as the way to inspect full tool details.

## Alternatives Considered

### Overwrite tool entries in history

A new tool event could replace the previous tool entry in the same loop. This closely matches the phrase “override the line,” but it risks losing important details unless a second hidden storage path is added. It would complicate changed-file summaries, copy behavior, and debugging.

### Add a synthetic `tool_summary` history role

The TUI could add or update a separate summary entry per tool loop while hiding raw tool entries. This creates a clean concept, but it requires more changes across grouping, scrolling, copy, expansion, and order handling.

### Renderer-level aggregate row

This is the chosen approach. It is a presentation-only change that reuses current history entries and current detail renderers. It offers the requested default UI while preserving existing functionality.

## Architecture

The implementation should add a small renderer-side summary builder for slices of tool `bubbleEntry` values that belong to one loop. It should derive:

- total tool count
- running count
- failed count
- completed count
- aggregate phase label
- current or most relevant activity detail
- optional short completed detail list

The history flow remains unchanged:

1. Stream events call `upsertToolEntry`.
2. `upsertToolEntry` appends or updates individual tool entries and preserves `ToolLoopID`.
3. `historyView` collects consecutive tools as it does today.
4. `renderToolSectionWithFrame` renders one aggregate row for that section by default.
5. Expanded mode renders aggregate row plus detailed rows.

This should be isolated to `go/internal/tui/bubble_repl.go` and Go TUI tests.

## Aggregate Row Behavior

A contiguous tool loop renders as exactly one visible activity row by default.

The row should use existing visual conventions:

- `◆` glyph
- animated/running style when any tool is running
- error style when any tool failed
- done style when all tools have completed successfully
- muted ` · ` separators
- existing detail helpers such as `toolHeaderDetail`, `displayToolName`, `shortenMiddle`, and `fitLine`

Suggested collapsed examples:

```text
◆ Tools running  ·  3 tools  ·  Executing $ go test ./...
◆ Tools done  ·  2 tools  ·  read README.md, grep TODO
◆ Tools error  ·  4 tools  ·  1 failed  ·  edit main.go
```

Running loops should prefer the most recent running tool detail. If no tools are running, completed loops should show a compact list of useful tool details. Failed loops should show the error state if any tool failed while still including a useful detail.

A later assistant message visually closes the previous tool loop. The next tool loop gets its own aggregate row. Tool calls from separate assistant/tool loops must not merge.

## Expanded Details

When `showToolOutput` is true, the TUI should keep the aggregate row and then render individual tool details underneath using existing renderers. This preserves detailed command output, tool result summaries, todo output, file change previews, ask-user-question rows, and exploration tool details.

When `showToolOutput` is false, the TUI should not render individual tool rows beneath the aggregate row. This is the core one-line-per-loop behavior.

## Terminal Constraints

The aggregate row must remain one visual line after ANSI stripping. Long commands, paths, patterns, URLs, and generated details should be shortened before final width fitting.

The row should prioritize information in this order:

1. marker and status label
2. tool count
3. failed/running count when relevant
4. current or representative detail

No raw JSON should appear in the collapsed aggregate row.

## Out of Scope

This design does not change:

- Flutter UI compact activity display
- runtime API payloads
- tool execution
- provider streaming protocol
- session persistence
- user configuration flags

## Testing Plan

Add or update focused tests in `go/internal/tui/bubble_repl_test.go`.

### Same loop collapses to one row

Stream assistant text and several tool calls in the same loop. Assert `historyView()` contains one aggregate tool activity row and does not contain separate default-visible rows such as `◆ read`, `◆ grep`, or `◆ bash` for that loop.

### Assistant text separates loops

Preserve the flow:

```text
assistant → one tool activity row → assistant → one tool activity row
```

Assert tool calls from different loops do not merge into one aggregate row.

### Running aggregate updates

Start one running tool, then another in the same loop. Assert the visible row updates from `1 tool` to `2 tools` and includes the current or most relevant running detail.

### Expanded mode preserves details

With `showToolOutput = false`, assert only the aggregate row appears for a loop. With `showToolOutput = true`, assert the aggregate row remains and individual tool detail rows appear underneath.

### Failure state

Include one failed tool in a loop. Assert the aggregate row shows an error/failed state, includes the failed count when useful, and remains a single row.

## Acceptance Criteria

- Default TUI rendering shows one activity row per contiguous tool loop.
- Multiple tools in the same loop update the aggregate row instead of adding visible rows.
- Assistant messages still separate tool loops.
- `ctrl+o` still exposes detailed per-tool output.
- Collapsed aggregate rows contain no raw JSON.
- Existing changed-file detection, copy behavior, timing, and tool state tracking continue to work because individual tool entries remain in history.
- Tests cover default collapse, loop separation, running updates, expanded details, and failed loops.
