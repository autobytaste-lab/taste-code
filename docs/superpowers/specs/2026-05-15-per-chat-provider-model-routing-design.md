# Per-Chat Provider/Model Routing Design

Date: 2026-05-15
Status: Draft for user review

## Summary

TasteCode should let users choose a default provider/model for newly created chats while preserving the provider/model originally assigned to existing chats. A chat captures its provider/model when created, persists that assignment across app restarts and history reloads, and always uses that locked assignment for sends. If a user wants to use a different provider/model with an existing conversation, they explicitly fork the chat. The fork copies visible conversation messages/context and uses the current global default provider/model, without copying transient runtime state.

## Goals

- Preserve existing chat behavior and reproducibility by locking each chat to its captured provider/model.
- Allow provider/model changes to affect future new chats without surprising active chats.
- Provide a clear fork path for continuing an existing conversation with a different provider/model.
- Persist per-chat provider/model metadata across app restarts and chat history reloads.
- Keep restored chats readable when their provider/model is unavailable, but prevent sending until the user creates/chooses a valid route.
- Keep the UI lightweight: global selector controls new-chat defaults; active chat displays its locked route separately.

## Non-Goals

- Do not switch the provider/model of an existing chat in place.
- Do not cancel or retry an active streaming turn when the global provider/model selector changes.
- Do not prompt every time the user sends in a chat whose locked route differs from the global default.
- Do not copy running tool executions, queued inputs, active subscriptions, or transient busy state into forked chats.
- Do not silently fall back to another provider/model when a restored chat references an unavailable route.

## User Decisions Captured

- Provider/model changes apply only to newly created chats.
- New chats snapshot the current composer/header provider/model at creation time.
- Existing chats can use a different provider/model only through a fork action.
- Forked chats copy all visible messages/context.
- Forked chats copy only messages/context, not active tool executions, queued inputs, subscriptions, or busy state.
- Chat provider/model metadata persists across app restart and chat history reload.
- If a restored provider/model is unavailable, the chat remains readable, shows a warning, and sending is blocked until the user forks/selects a valid provider.
- The global provider/model selector remains the default for new chats.
- The active chat displays its locked provider/model separately.
- If the global default differs from the active chat route, show a subtle hint/badge rather than a primary call-to-action.
- Sending in an existing locked chat always uses the chat's locked provider/model; the global selector is ignored for that chat.

## Data Model

### Chat Route Metadata

Add route metadata to `ChatConversation` and its persisted representation:

- `provider`: selected provider identifier or route provider name.
- `model`: selected model identifier.
- `baseUrl` or `baseURL`: optional provider endpoint override when the selected provider/model requires it.
- `modelEntryId`: optional stable model registry entry ID when available.
- `routeLabel`: optional display label for UI readability.
- `routeCapturedAt`: optional timestamp for debugging/history display.

The exact field names should follow existing Dart/Go JSON conventions in the surrounding models. Existing chats without route metadata should be migrated lazily by assigning the current default route when they are loaded, while clearly marking this as a legacy migration path if needed.

### Runtime Context Separation

Route metadata is separate from runtime context usage (`used`, `max`) and separate from transient turn state. A chat's route answers "which provider/model should this chat use?"; it does not imply anything about current context pressure, active turn subscriptions, or tool execution state.

## New Chat Creation

When a chat is created, TasteCode snapshots the current global provider/model selector into the new `ChatConversation` route metadata.

This applies to:

- Standard new chat creation.
- Reusable empty chat creation.
- Skill-started chats.
- Plugin/workflow-started chats that create a chat.
- Any chat created from a project/history affordance.

If the current global selector is incomplete or invalid, new-chat creation should either use the resolved workspace default route or show an actionable error before the chat sends its first turn. It should not create a chat that appears sendable but has no valid route.

## Existing Chat Send Behavior

When the user sends a message in an existing chat:

1. Read the active chat's locked route metadata.
2. Validate that the provider/model is currently available.
3. If valid, submit the turn using that route, regardless of the current global selector.
4. If invalid, keep the message unsent and show a warning with a fork/select recovery path.

Changing the global provider/model selector while viewing an existing chat does not mutate that chat and does not affect an active streaming turn.

## Fork With New Provider/Model

Add an explicit fork action for existing chats. The action creates a new chat that:

- Uses the current global provider/model selector as its locked route.
- Copies the source chat's visible messages/context.
- Copies stable chat metadata where appropriate, such as workspace path, title, active skills, and relevant local display metadata.
- Does not copy active turn subscriptions, busy state, queued inputs, active tool executions, or transient tool-feed state.
- Receives a distinct chat ID and persists as a separate conversation/history item.

Suggested title behavior:

- Keep the original title with a short suffix such as `Fork` only when necessary to disambiguate.
- Optionally display source/fork provenance in metadata rather than cluttering the title.

The fork action should be explicit from a menu or contextual affordance, not automatically triggered by sending.

## Unavailable Provider/Model Handling

When loading a saved chat whose locked provider/model is no longer available:

- Keep the chat readable.
- Display a warning near the active chat route display.
- Disable or block sending for that chat.
- Offer recovery via fork/select valid provider/model.
- Do not silently fall back to the current default.
- Do not mutate the saved route metadata unless the user explicitly creates a new fork or performs an explicit repair action.

The warning should identify the missing provider/model and explain the next action concisely, for example:

> This chat uses `openai/gpt-4.1`, which is not currently available. Fork this chat with an available provider/model to continue.

## UI/UX

### Global Selector

The existing composer/header provider/model selector remains a global default selector. Its purpose is to choose the route for newly created chats and forks.

Changing this selector should:

- Update the default route for future new chats.
- Not mutate the active chat route.
- Not interrupt an active turn.
- Not block sending in the active chat if the active chat has a valid locked route.

### Active Chat Route Display

The active chat should display its locked provider/model separately from the global selector. This can be a compact badge or metadata row in the chat header/composer area.

When the active chat route differs from the global selector:

- Show a subtle mismatch hint/badge.
- Do not show a primary call-to-action.
- Do not prompt on send.
- Make the fork action discoverable through the badge, menu, or chat actions.

Example copy:

- Badge: `Chat uses Anthropic / Claude Sonnet`
- Subtle mismatch hint: `New chats use OpenAI / GPT-4.1`
- Fork menu item: `Fork with current default provider/model`

### Empty and Legacy Chats

For reusable empty chats, prefer capturing the route at chat creation. If existing code reuses a placeholder empty chat, ensure route metadata is refreshed only when the chat is truly reusable/empty and has no meaningful history or state.

For legacy chats loaded without route metadata, use a deterministic migration strategy and avoid surprising route changes after the chat becomes non-empty.

## Runtime/API Turn Routing

The turn submission path should carry route metadata from the active chat to the runtime. The runtime should prefer explicit per-turn/per-chat route fields over global process defaults.

Expected request fields may include:

- `provider`
- `model`
- `baseURL` / `base_url`
- `modelEntryId` / `model_entry_id`

The implementation should align these with existing Go request types and Flutter API models rather than introducing duplicate naming conventions.

Server-side validation should:

- Resolve the requested provider/model through the existing model registry/provider routing system.
- Return structured errors for unavailable providers/models.
- Preserve existing global defaults for callers that do not yet provide explicit route metadata.
- Avoid breaking CLI or existing API /Users/dev/autobytaste/taste-code/clients during migration.

## Persistence and Migration

Persist route metadata wherever chat/session metadata is saved today. This includes local conversation store/history paths used by the Flutter app and any gateway/runtime chat persistence used for project history.

Migration rules:

1. Chats with route metadata use it unchanged.
2. Non-empty legacy chats without route metadata receive a legacy default route on load or first save, using the best available current default.
3. Empty reusable chats may refresh to the current global selector when reused, but only before any messages/tool feed/queued input/active skill state makes them non-empty.
4. Restored routes that are unavailable are not overwritten automatically.

## Error Handling

Use actionable, user-facing errors:

- Missing provider: identify the provider and suggest enabling/configuring it or forking with another provider.
- Missing model: identify the model and suggest choosing another model for a fork.
- Invalid route payload: show a concise internal routing error and keep the chat readable.
- Runtime rejection: preserve the chat message draft and avoid recording a failed user message as successfully sent unless current behavior already does so consistently.

## Testing Plan

### Flutter Model Tests

Update focused model tests to verify:

- `ChatConversation` serializes/deserializes route metadata.
- Legacy chat JSON without route metadata still loads.
- Fork copies visible messages/context and route-locks to the current global default.
- Fork does not copy queued inputs, busy state, active subscriptions, or transient tool state.
- Unavailable route state is represented for UI warnings.

Likely test area:

- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

### Flutter UI/State Tests

Add or update focused tests for:

- New chats capture current global provider/model.
- Existing chats continue sending with their locked provider/model after the global selector changes.
- Mismatch badge appears when active chat route differs from global default.
- Sending is blocked when the active chat route is unavailable.
- Fork action creates a new chat with copied visible messages and current global route.

Likely test areas include existing right-panel/sidebar/composer/chat state tests, depending on where chat creation and submission are covered.

### Go Runtime/API Tests

Add or update focused tests for:

- Turn request route fields parse correctly.
- Explicit provider/model route overrides global defaults.
- Missing/unavailable provider/model returns structured errors.
- Legacy callers without explicit route still use existing defaults.
- Provider routing remains compatible with existing model registry behavior.

Likely test areas:

- `go/internal/api/request_types_test.go`
- `go/internal/api/provider_routing_test.go`
- `go/internal/gateway/server_runtime_test.go`
- `go/internal/runtime/modelrouting/modelrouting_test.go`

## Implementation Notes

- Prefer reusing existing provider/model registry types instead of introducing a parallel route abstraction.
- Keep global provider/model selector state separate from active chat route state.
- Treat `baseURL`/`base_url` naming carefully because both Flutter and Go models currently use mixed conventions in different contexts.
- Avoid broad UI redesign. The feature needs compact metadata and a fork action, not a new provider management page.
- Ensure any persistence updates are backward-compatible with existing saved chat history.

## Acceptance Criteria

- A new chat captures the current global provider/model at creation.
- Existing chats keep their captured provider/model even when the global selector changes.
- Sending in an existing chat uses the chat's locked provider/model.
- A subtle mismatch hint appears when the global selector differs from the active chat route.
- Forking creates a new chat using the current global provider/model and copies visible messages/context only.
- Forking does not copy active turn subscriptions, queued inputs, running tool executions, or busy state.
- Chat route metadata persists across restart/history reload.
- Restored chats with unavailable routes remain readable but cannot send until the user forks/selects a valid route.
- Existing API/CLI callers without per-chat route metadata continue to work through current defaults.
- Focused Flutter and Go tests cover model persistence, fork behavior, route validation, and send routing.

## Open Questions for Implementation

- Which exact existing persisted chat-history format should become the source of truth for route metadata?
- Should `modelEntryId` be required when available, or should provider/model strings remain the canonical persisted identity?
- Where is the least intrusive UI location for the active chat route badge in the current header/composer layout?
