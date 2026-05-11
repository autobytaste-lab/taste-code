# Plan: Move Monitor Team Agent Status into a Right-Panel Tab

## Objective

Move live team/agent status from the current inline `liveWorkforceView()` area into a dedicated **Monitor / Team Agents** tab in the TUI right panel, so conversation history stays focused while active workforce state remains visible and navigable.

## Current State

- Team status data is produced by runtime team tools:
  - `go/internal/runtime/team_status.go`
  - `team_list` returns team summaries.
  - `team_get` returns detailed per-agent snapshots, including status, route metadata, workspace info, current activity, blocker/error, and conversation preview.
- TUI already normalizes these payloads in:
  - `go/internal/tui/workforce.go`
  - `WorkforceEventFromToolResult(...)`
  - `normalizeWorkforceTeam(...)`
  - `normalizeWorkforceAgent(...)`
- TUI stores live workforce state in `bubbleREPLModel`:
  - `workforceTeams map[string]BubbleREPLTeamStatus`
  - `workforceAgents map[string]BubbleREPLAgentStatus`
  - `lastWorkforcePoll time.Time`
- Current rendering is inline below the main content:
  - `bubbleREPLModel.View()` calls `m.liveWorkforceView()` after history/status.
  - `visibleHistoryLines()` subtracts the height of `liveWorkforceView()` from the transcript area.
  - This behaves like a bottom panel, not a right-panel tab.
- Polling currently uses `BubbleREPLConfig.WorkforceStatus`, implemented from `team_list` in `cmd/tastecode/main.go` via `tuiWorkforceStatusProvider`.
- The monitor package currently has a separate web dashboard at `/admin/monitor`, but the requested work is TUI-side: move team agent status into a monitor/team-agent tab on the right panel.

## Target UX

Add a right-side panel with tabs, including a tab for team-agent monitoring.

Suggested tab set:

1. `Status` or existing default side-panel content, if any.
2. `Monitor`
3. `Team Agents`

If there is not yet a generalized right-panel tab system, introduce one with the first useful tab being `Team Agents`.

### Team Agents Tab Content

The tab should show:

- Header: `Team Agents` / `Monitor: Team Agents`
- Last refresh age or `polling` state.
- Per-team rows:
  - team name/id
  - aggregate status
  - progress bar or `done x/y`, `run n`, `fail n`
- Per-agent rows nested under each team:
  - agent label/name/responsibility
  - status with running animation for active states
  - current activity
  - model/provider, when present
  - workspace mode, when present
  - blocker/error indicator
  - up to 2-3 conversation preview lines for selected/expanded agents, not every agent by default.
- Standalone agents, if any, below teams.
- Empty state: `No active team agents.`
- Overflow state: `... n hidden by panel size`.

### Keyboard Behavior

Proposed minimal shortcuts:

- `ctrl+r` or existing tab key: cycle right-panel tabs.
- `[` / `]` or `shift+tab` / `tab`: previous/next panel tab if compatible with existing input behavior.
- Arrow up/down while panel focus is active: select team/agent row.
- `enter`: expand/collapse selected team/agent details.
- `r`: force refresh team-agent status.

If keyboard conflicts are likely, first ship read-only tabs with tab cycling only; add row selection in a follow-up.

## Data Model Plan

### 1. Preserve Existing Workforce State Types

Keep using:

- `BubbleREPLWorkforceEvent`
- `BubbleREPLTeamStatus`
- `BubbleREPLAgentStatus`
- `BubbleREPLAgentConversationLine`

These are already decoupled from raw tool payloads and are suitable for panel rendering.

### 2. Add Right-Panel State to `bubbleREPLModel`

Add fields similar to:

```go
type bubbleRightPanelTab int

const (
    bubbleRightPanelTabStatus bubbleRightPanelTab = iota
    bubbleRightPanelTabTeamAgents
)
```

Model fields:

```go
rightPanelVisible bool
rightPanelTab bubbleRightPanelTab
rightPanelFocused bool
teamAgentSelected int
teamAgentExpanded map[string]bool
```

Use conservative defaults:

- visible only when width is sufficient, or always visible behind a toggle.
- default tab can be `Team Agents` when active workforce exists; otherwise `Status`.

### 3. Convert Bottom Workforce View to Panel Renderer

Refactor current functions instead of rewriting from scratch:

- Keep `sortedWorkforceTeams()` and `sortedStandaloneWorkforceAgents()`.
- Keep formatting helpers in `workforce.go`:
  - `formatLiveWorkforceTeamLine(...)`
  - `formatLiveWorkforceAgentLineWithFrame(...)`
  - `renderLiveWorkforceAgentBlock(...)`
- Replace or wrap `liveWorkforceView()` with right-panel specific renderer:

```go
func (m bubbleREPLModel) rightPanelView(width, height int) string
func (m bubbleREPLModel) teamAgentsTabView(width, height int) string
```

### 4. Stop Rendering Workforce Inline

In `View()`:

- Remove the inline block:

```go
if workforce := m.liveWorkforceView(); workforce != "" { ... }
```

- Compose main transcript + right panel horizontally when terminal width supports it.
- Keep fallback behavior for narrow terminals:
  - Either hide the right panel and show a compact one-line workforce footer, or keep old bottom view behind a width threshold.

In `visibleHistoryLines()`:

- Stop subtracting `liveWorkforceView()` height when right panel is active.
- Account for right-panel layout by reducing main content width, not transcript height.

## Layout Plan

### Responsive Rules

- Width `< 100`: no right panel; optionally use compact bottom/inline workforce summary.
- Width `>= 100`: show right panel at 28-40 columns.
- Right panel width formula:

```go
panelWidth := clamp(m.width/3, 32, 48)
mainWidth := m.width - panelWidth - gutter
```

### Rendering Approach

Use Lip Gloss horizontal join:

```go
main := renderMainColumn(mainWidth, height)
panel := m.rightPanelView(panelWidth, height)
return lipgloss.JoinHorizontal(lipgloss.Top, main, panel)
```

Avoid double `fitViewport` truncation issues by making each column respect width/height before joining.

### Panel Tab Header

Example:

```text
┌ Monitor ─ Team Agents ┐
│ Teams 1  Agents 4     │
│ team build running    │
│   lane qa running     │
│   lane docs completed │
└───────────────────────┘
```

Use styles already present for workforce/status where possible.

## Polling and Refresh Plan

### Existing Polling

Current behavior polls only when `shouldPollWorkforce()` sees active teams/agents. This means new teams may not appear unless a tool event seeds state first.

### Proposed Changes

- Keep the existing provider `BubbleREPLConfig.WorkforceStatus`.
- Poll when any of these are true:
  - right panel is visible and selected tab is Team Agents
  - active workforce exists
  - last workforce event was recent
- Add a manual refresh command/key that invokes `bubbleWorkforcePollCmd` regardless of active counts.

### Avoid Excessive Tool Calls

- Keep existing `workforcePollInterval`.
- Optional: add separate slower idle interval when panel is open but no active agents exist.

## Monitor Package Integration Plan

This request says “monitor team agent status,” but the required data already exists in runtime/team tools and TUI workforce state. Avoid moving team status generation into `go/internal/monitor` unless needed.

Preferred phase-1 approach:

- Treat “monitor” as the UI panel/tab label.
- Continue sourcing team-agent status through `team_list` / `team_get` and TUI `WorkforceStatus` provider.
- Do not change monitor protocol/store in phase 1.

Optional phase-2 approach:

- Extend `monitor.RuntimeSnapshotPayload` with team-agent aggregate counts only, for fleet dashboard visibility.
- Add a dedicated monitor event type or payload field for team-agent snapshots if central coordinator needs this later.
- This should be separate because monitor protocol changes require tests and compatibility review.

## Implementation Steps

### Phase 1 — Structure and Layout

1. Add right-panel tab state and enums to `go/internal/tui/bubble_repl.go`.
2. Extract current main rendering into a main-column helper that accepts width/height.
3. Add `rightPanelView(width, height)` and `rightPanelTabsHeader(width)`.
4. Render a placeholder Team Agents tab with current counts.
5. Add responsive fallback for narrow terminals.

Acceptance criteria:

- TUI still renders at narrow and wide widths.
- Wide TUI shows a right-side panel.
- No workforce data yet required for the placeholder.

### Phase 2 — Move Team-Agent Rendering

1. Move logic from `liveWorkforceView()` into `teamAgentsTabView(width, height)`.
2. Preserve current sorting and formatting behavior.
3. Remove inline `liveWorkforceView()` rendering from `View()` for wide layout.
4. Update `visibleHistoryLines()` so transcript height is not reduced by workforce panel in wide layout.
5. Keep old bottom `liveWorkforceView()` only as narrow fallback if needed.

Acceptance criteria:

- Running teams/agents appear in the right panel, not below history, on wide terminals.
- Narrow terminals remain usable.
- Existing active-workforce footer/status behavior remains intact or is intentionally replaced.

### Phase 3 — Tab Navigation and Refresh

1. Add tab cycling key handling in `Update()`.
2. Add optional panel focus and row selection state.
3. Add manual refresh key for team-agent status.
4. Update help/footer text to mention panel/tab shortcuts only when relevant.

Acceptance criteria:

- User can switch to/from Team Agents tab.
- Manual refresh updates team-agent status.
- Keybindings do not break prompt input or existing shortcuts.

### Phase 4 — Tests

Update/add tests in:

- `go/internal/tui/bubble_repl_test.go`
- `go/internal/tui/workforce.go` tests if separate tests exist or add cases to current suite.

Suggested tests:

1. Wide view renders right panel with `Team Agents` tab.
2. Wide view does not render workforce status below transcript.
3. Narrow view either hides right panel or uses compact fallback.
4. Team with many agents shows overflow marker within panel height.
5. Agent error/blocker/current activity appears in panel text.
6. Tab cycling changes selected tab.
7. Manual refresh command schedules workforce poll.

Run:

```sh
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/tui ./internal/runtime ./internal/monitor
```

### Phase 5 — Cleanup

1. Remove duplicated rendering paths if narrow fallback is not retained.
2. Rename `workforce` user-facing labels to `team agents` where appropriate, while keeping internal type names to avoid large churn.
3. Update docs/help text if the TUI has a shortcut reference.

## Risks and Mitigations

- **Layout churn in a large TUI file**: keep refactor surgical; first wrap existing rendering helpers instead of redesigning the entire layout.
- **Keyboard shortcut conflicts**: gate panel navigation behind uncommon shortcuts or only when panel focus is active.
- **Polling overhead**: reuse current interval and only broaden polling when the panel is visible or manually refreshed.
- **Narrow terminal regressions**: keep old inline/bottom workforce view as a fallback until right-panel layout is proven.
- **Protocol overreach**: do not modify `internal/monitor` protocol/store in phase 1; UI can use existing team tool snapshots.

## Files Likely to Change

Primary:

- `go/internal/tui/bubble_repl.go`
- `go/internal/tui/workforce.go`
- `go/internal/tui/bubble_repl_test.go`

Possible:

- `go/cmd/tastecode/main.go` if `tuiWorkforceStatusProvider` needs detail polling beyond `team_list`.
- `go/internal/runtime/team_status.go` only if panel needs additional fields not currently exposed.
- `go/internal/monitor/*` only in a later phase if central monitor protocol must carry team-agent snapshots.

## Open Questions

1. Should the right panel always be visible on wide terminals, or toggled by default?
2. Should `Team Agents` be a tab under a broader `Monitor` panel, or should `Monitor` be the tab name with team-agent content inside it?
3. Should the panel show all known completed teams or only active/recent teams?
4. Should conversation previews appear for every agent or only selected/expanded agents?
5. Should central monitor dashboard `/admin/monitor` also gain team-agent status later?

## Recommended First PR Scope

Implement only:

- right-panel layout on wide terminals,
- `Team Agents` tab,
- migrated current `liveWorkforceView()` content into that tab,
- narrow fallback,
- tests for wide/narrow rendering.

Leave selection, expansion, central monitor protocol, and dashboard enhancements for follow-up PRs.
