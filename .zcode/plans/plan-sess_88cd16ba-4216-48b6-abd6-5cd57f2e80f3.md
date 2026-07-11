## Add a "Diagnostics" right-panel tab for monitoring the LLM provider ↔ Go runtime ↔ client streaming pipeline

### Summary
A new **Diagnostics** tab (icon: `Icons.bug_report_outlined`) in the right panel, sitting next to the existing hardware-focused Monitor tab. It surfaces data that is **already captured by the app but only sent to `debugPrint` today**, so the feature is largely a *display* layer — minimal new plumbing, no new backend endpoints.

Four sections, in order:
1. **Stream / connection status** — online/offline, provider health/error, last-seen-event age + heartbeat staleness, reconnect attempts, live error banner.
2. **Provider & token metrics** — model/provider/contextMax, context used/max + over-limit flag, token speed (TTFT, tok/s, prompt-processing ms, output tokens), last compaction (before/after tokens, removed msgs).
3. **Live event stream** — a rolling ring buffer (~200) of the most recent `RuntimeEvent`s as they arrive over SSE (seq, type, timestamp, short payload preview), newest first, with a clear button.
4. **Performance counters** — the `ChatPerformanceCounters` already collected (home/conversation/message builds, stream flushes, scrolls, hydration buffered/replayed/skipped, evictions, policy decisions) plus recent UI errors.

"badge-kv" = the existing `RuntimeSession` fields (sessionId, sessionBackend, sessionUri, model, provider, providerHealth, providerError, permissionMode, cwd) shown as a key/value block.

### Approach
- **Pure client-side.** No Go changes. All data is already flowing through `_TasteCodeHomeState` and `ChatPerformanceProbe`.
- **Capture, don't refactor.** A lightweight `DiagnosticsProbe` (mirror of the existing `ChatPerformanceProbe` pattern) holds the recent-events ring buffer + last token-speed/compaction/connection snapshot. It's populated at the single event-ingestion choke point (`_applyEventToChat`) and at the connection-state setters (`_markServerOnline`/`_markServerOffline` / the retry loop in `_streamTurnWithConnectionRetry`), with **no** change to existing behavior.
- **Follows the established Monitor-tab pattern exactly:** add a `ReviewPanelMode.diagnostics` enum value, wire one new `*_diagnosticsTabOpen` bool through the same five places every other tab touches, and render a new `_DiagnosticsPanel` stateful widget modeled on `_VLLMMonitorPanel`.

### Files to change (Flutter only)

**1. `lib/src/components/review_panel_tabs.dart`**
- Add `diagnostics` to the `ReviewPanelMode` enum (after `monitor`).
- Add a `RightSidebarTabDescriptor` entry (id `'diagnostics'`, label `'Diagnostics'`, icon `Icons.bug_report_outlined`) in the `tabs:` list inside `effectiveReviewPanelMode(...)`.

**2. `lib/src/app/taste_code_home.dart`**
- Add field `bool _diagnosticsTabOpen = false;` (default off, like sessions/settings).
- In `initState`, construct the new `DiagnosticsProbe` (field `late final DiagnosticsProbe _diagnosticsProbe;`).

**3. `lib/src/app/taste_code_home_right_panel.dart`** — touch the 5 standard spots:
- `_resetRightPanelTabsForWorkspace`: add `_diagnosticsTabOpen = false;`
- `_selectFirstOpenRightPanelTab`: pass `diagnosticsTabOpen: _diagnosticsTabOpen` to `effectiveReviewPanelMode`.
- `_closeRightPanelCapability`: add `case 'diagnostics':`.
- `_restoreRightPanelMode` / `_openRightPanelCapability`: add the `diagnostics` branches.
- `_rightPanelCapabilityIdForMode`: add `case ReviewPanelMode.diagnostics: return 'diagnostics';`

**4. `lib/src/app/taste_code_home_adapters.dart`**
- In `_buildReviewPanel()`, pass `diagnosticsTabOpen: _diagnosticsTabOpen` and a new `diagnosticsProbe: _diagnosticsProbe` plus the session/context snapshot (`session: _session`, `serverOnline: _serverOnline`, `serverStatusDetail: _serverStatusDetail`).

**5. `lib/src/app/taste_code_home_turn_events.dart`**
- At the top of `_applyEventToChat`, after the hydration check, call `_diagnosticsProbe.recordEvent(event, chatId: chat.id, active: _chatIsActive(chat))` so the ring buffer sees every event. (No behavior change — fire-and-forget.)

**6. `lib/src/app/taste_code_home_turn_stream.dart`**
- In `_streamTurnWithConnectionRetry`, call `_diagnosticsProbe.recordConnectAttempt(attempt, maxAttempts)` / `recordEventReceived(seq)` / `recordStreamClosed()` at the existing branch points so connection status reflects reality.

**7. `lib/src/app/taste_code_home_runtime.dart`**
- In `_markServerOnline` / `_markServerOffline`, call `_diagnosticsProbe.setConnection(online: …, detail: …)`.

**8. NEW `lib/src/data/diagnostics_probe.dart`** (a `part of 'runtime_models.dart'` or a standalone import — will match whichever `tastecode_ui.dart` exports)
- `DiagnosticsProbe` (ChangeNotifier): holds
  - `recentEvents` ring buffer (max 200) of `DiagnosticsEventEntry { seq, type, timestamp, chatId, preview }`
  - `lastTokenSpeed` (`RuntimeTokenSpeed?`), `lastCompaction` (`RuntimeCompaction?`)
  - `connection` snapshot `{online, detail, lastEventAt, connectAttempts}`
  - recent UI errors list (mirrored from `RuntimeUIErrorSummary`)
  - delegates counters to `_chatPerformanceProbe.counters` (passed in) so section 4 needs no duplication.
- Methods: `recordEvent`, `setConnection`, `recordConnectAttempt`, `recordEventReceived`, `recordStreamClosed`, `clear()`.

**9. NEW `lib/src/components/diagnostics_panel.dart`** (`part of '../tastecode_ui.dart'`, matching `vllm_monitor_panel.dart`)
- `_DiagnosticsPanel` StatefulWidget, listens to the probe via `AnimatedBuilder`/`ListenableBuilder` so it updates live without polling. Layout:
  - **Header row:** online/offline pill (green/red `Icons.sensors`), last-event age ("3s ago" / "stalled"), refresh/clear buttons.
  - **Session KV block:** rows for sessionId / sessionBackend / sessionUri / model / provider / providerHealth / permissionMode / cwd (each only when non-empty) — reusing the existing `_VLLMChip`/card styling idioms.
  - **Provider & tokens:** context used/max with an over-limit warning chip; token-speed chips (TTFT, tok/s, prompt ms, output tokens); last compaction line.
  - **Event stream:** a bounded `ListView` (newest first) of `_DiagnosticsEventRow` showing `HH:mm:ss.SSS · seq · TYPE · preview`, color-coded by type (error=red, done=green, tool=blue, text=muted).
  - **Counters:** a `Wrap` of `_SummaryPill`-style chips for the key `ChatPerformanceCounters` fields.
- **Error banner:** when `connection.detail` indicates offline or `providerError` is non-empty, show a prominent `_VLLMMonitorNotice`-style red banner at the top (this directly addresses "issues between LLM provider and Go runtime").

**10. `lib/src/components/review_panel.dart`**
- Constructor: add `diagnosticsTabOpen`, `diagnosticsProbe`, `session`, `serverOnline`, `serverStatusDetail` fields (required where used).
- Tab descriptor list: add the `'diagnostics'` descriptor (mirror the monitor block at lines 350–366).
- Header switch (line ~673): add `else if (effectiveMode == ReviewPanelMode.diagnostics)` → a Row with the bug icon + "Diagnostics" + live status text.
- Body dispatch (line ~845): add the `ReviewPanelMode.diagnostics → _DiagnosticsPanel(...)` branch.

### Non-goals
- No new Go endpoint, no new SSE event types, no new "badge-kv" store.
- No change to existing event-handling behavior; the probe is observability-only.

### Verification
- `cd clients/flutter/tastecode_ui && flutter analyze` (expect 0 new warnings).
- `flutter build` (or `flutter run -d macos`) to confirm the tab renders and updates live during a turn.
- Manual: send a turn, watch the event stream fill; stop the Go runtime, confirm the connection pill flips to red and the error banner shows; check token-speed/compaction rows populate.

### Open question for implementation
The `part of` structure is unified under `lib/src/tastecode_ui.dart`. I'll add `diagnostics_probe.dart` and `diagnostics_panel.dart` as parts of that same library (matching `vllm_monitor_panel.dart`), so no new exports are needed — I'll confirm the exact barrel file during implementation.