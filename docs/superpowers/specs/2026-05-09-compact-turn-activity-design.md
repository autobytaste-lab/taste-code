# Compact Turn Activity Display Design

## Goal

Make TasteCode UI conversations shorter and clearer by replacing the current multi-row tool-call display and separate highlighted files-changed summary with one compact per-turn activity line. The line expands on click to show friendly, readable details.

The design keeps the conversation simple:

- one collapsed line per assistant turn for tools and file changes,
- no card border around turn summary,
- no colored summary background,
- no yellow “Files changed” treatment,
- normal conversation background with muted text,
- friendly expanded details before raw input/output.

## Current Context

Relevant Flutter UI lives mainly in:

- `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
- `clients/flutter/tastecode_ui/lib/main.dart`

Current relevant widgets:

- `_MessageView` renders assistant messages, display elements, workforce progress, and `_TurnSummaryCard`.
- `_ToolCallSection` renders grouped tool activity with `_ToolActivityBlock` and `_ToolRow`.
- `_TurnSummaryCard` renders changed files as a separate bordered section with yellow-accent title text.
- `_CompactToolDetail` and `_RunToolShellDetail` render expanded tool detail surfaces.

The current UI already has useful parsing and presentation helpers. The implementation should reuse these instead of changing runtime models or backend data.

## Recommended Approach

Use one compact per-turn activity widget, named `_TurnActivitySummary`, rendered by `_MessageView`.

The widget receives existing turn data:

- `List<RuntimeTool>` from `message.tools.values` or display tool elements,
- `TurnToolSummary?` from `message.turnSummary` or `buildTurnToolSummary(...)`,
- workspace path and artifact callbacks already passed through `_MessageView`.

The widget owns only UI state:

- collapsed by default for completed turns,
- expandable on click,
- active/running turns may still show `running` in the collapsed row.

No runtime model, API, session, or backend changes are required.

## Collapsed Row

Collapsed row examples:

```text
▸ 5 tools · 3 files changed · +120 -8 · success
▸ 2 tools · running
▸ 1 file changed · +8 -2
▸ 4 tools · failed
```

Behavior:

- Render only when the turn has tool activity, file changes, or both.
- Merge tool summary and changed-file summary into the same row.
- Keep the row to one line and use ellipsis on narrow widths.
- Clicking the row toggles expanded details.
- Do not render the old separate turn-summary card for turns represented by this row.

Visual style:

- Plain row on the normal conversation background.
- No border.
- No fill/background container.
- No yellow summary card treatment.
- Use `_muted`, `_toolDoneText`, and `_text` sparingly.
- Keep semantic delta colors for `+added` and `-removed`, but avoid large colored surfaces.
- Use a small chevron/icon to communicate expand/collapse.

Status rules:

- `running` if any tool is running.
- `failed` if no tools are running and any tool failed.
- `success` if tools exist and completed without failure.
- Omit status when no reliable status is available.

## Expanded Details

Expanded details should show friendly summaries first, not raw data.

Order:

1. Tool activity rows.
2. Changed-file rows.
3. Lightweight detail actions where useful.

Tool activity rows:

- one thin row per tool or grouped display item,
- small icon,
- friendly title/result from existing helper output,
- status text or success icon,
- relevant file/path when available,
- no raw JSON by default.

Changed-file rows:

- plain list of changed files,
- path as an artifact link using existing callbacks,
- `+added -removed` values at the end,
- bounded display for large change sets with a clear `+N more files` note.

Detail actions:

- `Full detail` and `Copy details` remain available for individual tools where relevant.
- These actions should look like lightweight text actions, not large buttons.
- Raw input/output and terminal output should stay behind explicit full-detail affordances.

Terminal and shell tools:

- Expanded summary shows command/status first.
- Large terminal-style raw output should not dominate the expanded view.
- Full shell output remains available through full detail/copy actions.

Patch previews:

- If patch preview lines are shown, keep them short and subtle.
- Friendly summary remains the default expanded experience.

## Edge Cases

- Running turn: show compact row with `running`; allow expansion when details exist.
- Failed tool: collapsed row says `failed`; expanded row shows a friendly error summary.
- Many tools: collapsed remains one line; expanded list is readable and may be bounded.
- Many changed files: expanded list shows the first meaningful subset plus a `+N more files` note.
- Narrow/mobile widths: use `Expanded`, ellipsis, and avoid fixed-width metadata that can overflow.
- No tools and no changed files: render no activity summary row.

## Testing Strategy

Add or update Flutter tests where practical.

Coverage should verify:

- compact activity summary text includes tool and file counts,
- tool activity and file changes are represented by one merged turn activity row,
- old yellow/bordered `_TurnSummaryCard` styling is no longer used for the merged activity display,
- expanded view exposes friendly details before raw/full detail,
- narrow widths do not trigger `RenderFlex overflowed` errors.

Run relevant `tastecode_ui` Flutter tests after implementation.

## Non-Goals

- No backend/runtime model changes.
- No redesign of assistant message text rendering.
- No broad theme overhaul outside this conversation activity display.
- No removal of full raw details; raw details remain available behind explicit actions.
