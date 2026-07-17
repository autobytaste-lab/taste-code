# Running Background Chat Stable Display Design

Date: 2026-07-17

## Summary

Running chat work may continue after the user selects another conversation. The UI must keep the selected conversation stable while background work updates its own conversation state. Background stream events should be visible only as minimal status in the sidebar until the user explicitly reopens that running chat.

The chosen approach is active-chat guarded hydration with buffered live events. Runtime state can update for any chat id, but the main transcript pane may render only the currently active chat id.

## Goals

- Preserve the currently selected conversation while another chat runs in the background.
- Prevent background stream events from replacing or appending to the visible transcript for a different chat.
- Show only a minimal running indicator in chat history for background chats.
- When the user reopens a running background chat, show a fast loading placeholder, hydrate the transcript, merge buffered live events, and continue live display.
- Show an explicit retryable error if hydration fails for the active chat.
- Avoid duplicate output when hydrated transcript data overlaps with buffered or replayed live events.

## Non-goals

- Do not auto-navigate to a background chat when it produces output or finishes.
- Do not show a completion banner or toast for finished background chats.
- Do not continuously update sidebar preview text with live background output.
- Do not redesign the full chat history visual style beyond the minimal running indicator behavior.

## User-visible behavior

If the user starts a chat and then selects another conversation, the main chat area remains on the selected conversation. Background stream events for the running chat do not alter the visible transcript.

The sidebar item for the background chat shows only a minimal running indicator, such as the existing spinner, dot, or equivalent status affordance. It does not churn its preview text with live output. When the background chat completes, the user remains where they are and the sidebar item returns to its normal completed state.

If the user clicks the running chat again, the main pane immediately shows a loading placeholder for that selected chat. Hydration then loads the saved transcript. Any live events arriving during hydration are buffered and merged after the hydrated transcript. Once hydration completes, the transcript replaces the placeholder and live output continues at the bottom.

If hydration fails while that chat is still active, the main pane shows an explicit error state with a retry action. Retrying re-enters the loading placeholder state and attempts hydration again.

## Architecture

The system separates durable runtime state from selected-chat display state.

### Conversation/runtime store

The conversation/runtime layer owns chat facts: chat id, messages, running or completed status, hydration state, stable message or event identifiers, and any pending buffered events. It accepts stream events for any chat id and updates the corresponding conversation record.

This layer may persist transcript data and expose helpers for rendering decisions, but it does not decide which conversation the main pane displays.

### Active chat display state

The main pane renders only the selected active chat. Events for non-active chat ids may update runtime state, but they must not replace, append to, or otherwise mutate the visible transcript.

The active display state supports these visible modes:

- Normal hydrated transcript.
- Loading placeholder during hydration.
- Live transcript append state after hydration.
- Hydration error with retry.

### Parent coordinator

The parent chat coordinator owns the active chat id and routes events by chat id. It is the guardrail between background runtime updates and visible transcript updates. Only events matching the active chat id can affect the main pane directly.

Widget code should render already-filtered state rather than each widget independently deciding whether an event is safe to show.

## Component responsibilities

### `runtime_chat_conversation.dart`

Own the conversation model and state transitions for running, completed, hydrating, hydrated, and hydration-failed chats. Provide deterministic merging of hydrated transcript data with buffered live events. Use stable ids or existing dedupe keys so replayed persisted messages and buffered live messages render once.

### `runtime_chat_provider_selection.dart`

Continue to handle provider and route-specific details. It should not decide whether background chat events can alter the main pane.

### `taste_code_home_chat_history.dart`

Render chat history selection and minimal running status. For background running chats, show only the running indicator and avoid live preview updates. Chat history should not own transcript hydration or buffering logic.

### `taste_code_home_turn_stream.dart`

Render the selected chat's visible transcript state: loading placeholder, hydrated transcript, live appends, and retryable hydration error. It should receive display-ready state from the coordinator/model layer.

### `taste_code_home.dart`

Coordinate active chat selection and event routing. It should prevent async background results from taking over the visible main pane if their chat id no longer matches the active chat id.

## Edge cases

### Background output while another chat is selected

Accept the events into runtime state for their own chat id. Do not append those events to the visible transcript.

### User reopens a running chat while events arrive

Set that chat as active and show the loading placeholder. Buffer incoming live events for that chat during hydration. After hydration succeeds, merge the hydrated transcript with buffered events in order and remove duplicates by stable id or equivalent dedupe key.

### Hydration succeeds after the user switches away again

Update the store for the hydrated chat, but do not swap the main pane unless that chat id is still active.

### Hydration fails

If the failed chat is still active, show the retryable error state. If the user has already switched away, record the failure for that chat without disrupting the current main pane.

### Chat completes in the background

Update runtime state and remove the running indicator. Do not auto-open the chat and do not show a banner or toast.

### Duplicate or replayed events

Hydration and live event merging must use stable identifiers or existing dedupe keys to prevent duplicate messages when persisted transcript data overlaps with buffered or replayed stream data.

## Acceptance criteria

- Starting a chat and switching to another conversation leaves the selected conversation visible while the first chat continues running.
- Background stream events for the running chat do not append to the visible transcript of the selected conversation.
- The sidebar shows only a minimal running indicator for the background chat, not continuously changing live preview text.
- When the background chat completes, there is no auto-navigation and no banner or toast; the user remains on the selected conversation.
- Clicking back into a running chat shows a loading placeholder before the transcript appears.
- Hydration replaces the placeholder with the persisted transcript plus any buffered live events.
- Live events that arrive during hydration appear once, in order, after hydration completes.
- If hydration fails while the chat is active, the main pane shows an explicit retryable error state.
- If hydration completes or fails after the user has switched away again, it does not take over the visible main pane.
- Existing provider selection, runtime conversation modeling, dedupe, and chat-history rendering tests continue to pass.

## Testing plan

Add or update model tests for event routing by chat id, hydration state transitions, buffered live events, dedupe, completion state, and failure state. Include cases where async hydration succeeds or fails after the user has switched to another active chat.

Add widget-level coverage where feasible for the visible placeholder, retryable error state, and minimal sidebar running indicator. Keep tests focused on observable behavior rather than implementation details.
