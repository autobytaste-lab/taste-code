# Live Child-Agent Activity in TasteCode UI

## Summary

Fix the TasteCode UI agent-detail experience so child-agent work is visible while it is happening. The team details view must live-update from the current workforce state, and each agent activity view must show the best available child-agent session transcript: full user/assistant text plus compact tool activity names. Tool arguments and raw tool-result payloads are intentionally hidden by default.

## Goals

- Keep the team details dialog live while child agents run.
- Show full child-agent user and assistant transcript lines in the agent activity detail view.
- Show tool activity by name, such as `bash`, `read_file`, or a generic `Tool result` when no name is available.
- Avoid showing large tool argument JSON or raw tool-result payloads in the default UI.
- Use existing workforce stream/snapshot infrastructure, with polling as a fallback.
- Preserve bounded backend payloads so large sessions do not make the UI or API unstable.

## Non-goals

- Do not add a new dedicated per-agent event endpoint in the first implementation.
- Do not build a raw debug transcript viewer as the default experience.
- Do not expose full tool arguments or tool result output by default.
- Do not refactor unrelated chat, runtime, or team orchestration code.

## Recommended Approach

Use the existing workforce update path as the live source, strengthened with richer per-agent detail data. Runtime-backed child agents already write progress through stream callbacks, session persistence, live conversation preview files, and lane events. The implementation should make those existing signals reliably available to Flutter and ensure open dialogs bind to the latest `RuntimeWorkforce`, not a stale snapshot captured when the dialog opened.

This approach gives a live-enough experience through SSE plus snapshot polling while avoiding the extra lifecycle, auth, and API surface of a new per-agent stream.

## Data Flow

1. Child agents continue writing progress from Go runtime:
   - session JSONL remains the canonical transcript source when available;
   - live conversation preview remains a fallback while the session file is incomplete or unavailable;
   - lane events remain the source for tool-use and tool-result activity names.

2. Team/workforce status snapshots carry the per-agent fields Flutter needs:
   - `conversation` for preview transcript lines;
   - `full_conversation` for the agent detail transcript when requested or available on the workforce UI path;
   - `lane_events` for tool activity names and timestamps;
   - `current_activity`, `status`, `error`, and `blocker` for live state.

3. Flutter keeps subscribing and polling workspace workforce updates:
   - the main workforce card updates from the latest `RuntimeWorkforce`;
   - the team details dialog resolves rows from the latest workforce state while it remains open;
   - the agent activity dialog resolves the selected agent from the latest workforce state instead of retaining a stale `RuntimeWorkforceAgent` instance;
   - snapshot polling refreshes the dialog if SSE misses events.

4. The agent detail UI renders a chronological transcript:
   - use `fullConversation` when available;
   - fall back to `conversation`;
   - supplement with lane events for tool activity names when transcript lines do not contain tool rows.

## UI Behavior

### Team Details Dialog

- Opening “View team details” must not freeze workforce state.
- Agent rows update status, current activity, and activity-log availability while the dialog is open.
- Completion and failure transitions appear without requiring the user to close and reopen the dialog.

### Agent Activity Dialog

- The title shows the agent display name and current status.
- A compact header shows status, current activity, model/provider, and relevant error or blocker text.
- The main body defaults to the session transcript:
  - user prompt/message blocks;
  - assistant response blocks with full text;
  - compact tool rows by tool name;
  - generic `Tool result` rows when only result activity is known.
- Tool argument JSON and raw result payloads are hidden in the default view.
- Existing technical details can remain available for model, status, team, and error metadata.

### Empty and Loading States

- If the transcript is still being written, show current activity and “Waiting for session transcript…”.
- If the session file is unavailable but live preview exists, show the live preview.
- If neither transcript source exists but lane events exist, show activity/tool events.
- If no activity exists, show “No child-agent activity has been recorded yet.”

## Backend and Runtime Behavior

- Keep the existing runtime child-agent stream callback behavior.
- Continue updating current activity from assistant events.
- Continue recording tool-use and tool-result lane events.
- Continue writing live conversation preview lines for assistant text and tool events.
- Ensure team/workforce status snapshots include enough conversation data for the Flutter detail view.
- Prefer canonical session JSONL when it has readable messages.
- Fall back to live conversation preview when the session is missing, unreadable, or empty during an active run.
- Keep transcript and event payloads bounded with existing or adjusted max-line/max-event options.
- Keep full tool args/results available only for diagnostics or backend records; the default Flutter UI should not render them.

## Testing Plan

### Flutter Model Tests

- `RuntimeWorkforceAgent` parses `full_conversation`, `conversation`, and `lane_events`.
- `detailConversation` prefers `fullConversation` over preview `conversation`.
- Tool lane events expose usable tool names without requiring args/results display.

### Flutter Widget Tests

- Team details dialog updates when parent `RuntimeWorkforce` changes while open.
- Agent activity dialog shows full user and assistant transcript lines.
- Agent activity dialog shows tool activity by name.
- Agent activity dialog does not show large tool argument/result payloads by default.
- Empty and loading transcript states render clear messages.

### Go Runtime and Status Tests

- Live child-agent preview includes assistant text during an active run.
- Tool-use and tool-result events produce lane events usable by the UI.
- Team status/workforce snapshots include conversation data needed by the full transcript path.
- Status falls back to live preview when session loading fails or the session is empty.
- Snapshot limits prevent unbounded transcript/event payloads.

## Manual Acceptance Criteria

1. Start a team or child-agent task from `tastecode_ui`.
2. Open “View team details.”
3. Open a specific agent’s activity view.
4. While the child agent runs, assistant messages appear or refresh in the detail view.
5. Tool calls appear by tool name.
6. The user does not need to close and reopen either dialog to see updates.
7. Raw tool arguments and raw result payloads are not displayed by default.
8. Completed and failed child agents show their final status and available transcript.

## Implementation Notes

- Start with Approach 2: existing workforce stream and snapshot path with enriched payloads.
- Treat polling as the robustness fallback for missed stream events.
- Defer a dedicated per-agent event stream unless existing workforce updates cannot satisfy the live dialog behavior.
- Keep changes narrowly scoped to the workforce runtime/status path, Flutter workforce models, and workforce detail UI.
