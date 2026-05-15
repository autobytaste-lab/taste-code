# Simple Terminal Panel Design

Date: 2026-05-15

## Goal

Simplify the embedded terminal panel by removing the redundant per-pane terminal header and making the terminal body visually flatter. The top terminal bar remains the single place for terminal identity, tab selection, cwd, split, and clear controls.

## Scope

In scope:

- Update the Flutter terminal panel UI in `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`.
- Remove the internal per-pane title/status header from terminal panes.
- Keep terminal splitting behavior intact.
- Reduce card-like pane chrome so terminal panes feel like one simple workspace.
- Add or update focused widget coverage for the terminal panel.

Out of scope:

- Browser preview UI changes.
- Terminal runtime/session behavior changes.
- Terminal text rendering, copy/paste, focus, scrollback, or keyboard behavior changes.
- A redesign of the top terminal bar.

## Current State

The terminal panel renders three visible chrome layers:

1. An optional resize handle.
2. A top terminal bar containing the `Terminal` label, terminal tabs, cwd, and terminal actions.
3. A per-pane `_TerminalPaneHeader` inside each terminal pane showing terminal title/status.

The third layer repeats identity already available in the top bar and makes the terminal area feel heavier than needed.

## Proposed Design

### Structure

Keep the existing terminal panel composition:

- `_TerminalPanel` owns the outer container, resize handle, top bar, divider, and split view.
- `_TerminalTopBar` remains the only terminal identity/control header.
- `_TerminalSplitView` keeps the current pane layout rules:
  - one terminal: one full pane;
  - two terminals: side-by-side panes;
  - more than two terminals: active pane plus secondary panes.
- `_TerminalPane` no longer renders `_TerminalPaneHeader` above `TerminalView`.

This is a visual simplification only. Pane selection still works by tapping a pane, and terminal tabs in the top bar still select terminals.

### Visual Style

Terminal panes should read as a flat terminal workspace:

- Use a consistent dark terminal pane background.
- Remove the heavy active/inactive pane border treatment.
- Keep split dividers only where panes are actually split.
- Avoid adding any new labels, badges, or replacement mini headers.
- Preserve the existing terminal font, padding, theme, and text behavior unless a small padding adjustment is needed after header removal.

The active pane may retain only a subtle indication if needed for usability, but it should not create another visible chrome layer.

## Testing Plan

Add or update widget tests to cover the focused UI behavior:

- The terminal top bar still renders and remains the place for terminal tabs/actions.
- A terminal pane no longer renders the per-pane header title/status row.
- Multiple terminals still produce split panes/dividers.
- Tapping panes and selecting tabs continue to call the existing selection callbacks.

Existing tests for unrelated browser preview or chat behavior should not need changes.

## Acceptance Criteria

- A single terminal no longer shows a second internal title/header row.
- Split terminals keep their layout but appear flat and minimal.
- Dividers appear only between split panes.
- Top-bar terminal controls remain visible and functional.
- No browser preview behavior or styling is changed.
