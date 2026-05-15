# Simple Terminal Panel Design

Date: 2026-05-15

## Goal

Simplify the embedded terminal panel by removing redundant terminal chrome and making the remaining top bar visually quiet. The terminal content should be the focus, while core terminal controls remain available.

## Scope

This change applies to the Flutter terminal UI in:

- `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`

This change does not alter browser preview UI, terminal session state, command execution, PTY lifecycle, or the xterm terminal theme.

## Current Context

The terminal panel currently has two layers of terminal identity chrome:

1. `_TerminalTopBar`, which shows the terminal area, terminal tabs, current working directory, and actions.
2. `_TerminalPaneHeader`, which appears inside each terminal pane and repeats title/running-state information above the terminal content.

The repeated pane header is redundant, especially for single-terminal views. In split views, the active pane can already be indicated by pane border/background styling.

## Design

### Structure

Keep the terminal panel hierarchy mostly unchanged:

- `_TerminalPanel`
  - optional `_TerminalResizeHandle`
  - simplified `_TerminalTopBar`
  - divider
  - `_TerminalSplitView`
    - one or more `_TerminalPane` widgets
      - `TerminalView` directly

Remove `_TerminalPaneHeader` from `_TerminalPane` so terminal content begins directly inside each pane.

### Top Bar Style

Keep `_TerminalTopBar` functional, but reduce visual weight:

- Remove the prominent standalone `Terminal` label when terminal tabs are present.
- Keep terminal tabs as simple compact controls.
- Use subtle selected-tab background and border styling.
- Keep the running indicator as a small muted/accent dot.
- Keep close buttons on tabs when the panel is not read-only.
- Keep split and clear actions as icon-only controls with tooltips.
- Keep `cwd` as muted, constrained text so it does not dominate the bar.
- Keep the read-only label for read-only/mobile terminal sheets because it communicates important mode context.

### Split Terminal Behavior

Split terminal behavior remains unchanged. Active and inactive panes remain distinguishable through pane background and border styling. No pane-level header is needed.

### Empty and Read-Only States

Empty terminal behavior remains unchanged. If there are no terminal tabs, the top bar may still show minimal context and available actions based on existing behavior.

Read-only panels keep their read-only label and omit mutating controls as they do today.

## Behavior Requirements

The following behavior must remain unchanged:

- Create terminal
- Select terminal
- Close terminal
- Split terminal
- Clear scrollback
- Resize terminal panel
- Copy/paste behavior in `TerminalView`
- Read-only terminal behavior

## Testing

Use existing Flutter widget tests as regression coverage. Add or adjust focused coverage if terminal panel tests already exist or can be added cheaply.

Acceptance checks:

- Single-terminal view does not render an inner pane header above `TerminalView`.
- Split-terminal view does not render duplicated pane header strips.
- Top bar still exposes terminal tab selection.
- Non-read-only top bar still exposes split and clear actions via tooltips.
- Terminal close controls remain available on tabs when allowed.
- Existing terminal behavior tests continue passing.

## Non-Goals

- Redesigning browser preview chrome.
- Changing terminal colors inside xterm content.
- Changing terminal session models or runtime APIs.
- Adding new terminal features.
- Refactoring unrelated right-panel or shell layout code.
