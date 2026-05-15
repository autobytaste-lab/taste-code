# Implement per-chat provider/model routing

## Goal

Allow TasteCode chats to keep using the provider/model they were created with, while the composer/header provider selector remains a global default for newly created chats. Existing chats must not silently change provider/model when the global selector changes. When the active chat’s locked route differs from the global default, the UI should show a subtle mismatch hint/badge and offer an explicit fork/new-chat path rather than changing the existing chat.

## Constraints and decisions

- New chats snapshot the current global provider/model into chat metadata.
- Existing chats retain their locked provider/model across app refresh, chat hydration, and runtime reconnect.
- The global selector continues to update runtime-wide defaults and is used for newly created chats.
- Mid-chat provider/model changes create an explicit fork/new chat rather than mutating the active chat.
- If a selected chat’s provider/model is no longer configured or healthy, the chat remains locked; sending a turn should fail with a clear actionable error instead of silently falling back.
- Preserve backwards compatibility: chats with no persisted route metadata use the runtime/session provider/model as their effective route until they are first sent or hydrated with metadata.

## Phase 1 — Shared route model and Flutter chat state

### Files

- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

### Tasks

1. Add a small immutable route value object, e.g. `ChatModelRoute`, with:
   - `providerId`
   - `providerLabel` or `providerName` if available
   - `model`
   - optional `baseUrl`/`modelProfileId` only if already surfaced by provider settings; otherwise defer
   - `isEmpty`, `displayLabel`, `toJson`, `fromJson`, equality helpers
2. Add `ChatConversation.modelRoute` (or similarly named `lockedRoute`) to the constructor and stored fields.
3. Add `ConversationSummary.modelRoute` so sidebar/header UI can render compact route labels without hydrating every detail.
4. Add route metadata to project history models:
   - `ProjectChatHistoryItem`
   - `ProjectChatConversation`
   - `ConversationDetail.fromProjectConversation(...)`
   - `ProjectChatConversation.toChatConversation(...)`
5. Keep all JSON parsing tolerant:
   - missing route fields produce `ChatModelRoute.empty`
   - unknown fields are ignored
   - empty strings are normalized to empty
6. Unit tests:
   - route JSON round-trips
   - old chat JSON without route fields parses correctly
   - `ConversationSummary.fromChat` includes route info
   - hydrated project conversation preserves route info

## Phase 2 — Snapshot route on local chat creation

### Files

- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
- `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart` if helper placement fits
- tests in `clients/flutter/tastecode_ui/test/`

### Tasks

1. Add a helper on `_TasteCodeHomeState`, e.g. `_currentGlobalModelRoute()`, derived from:
   - `_session?.provider`
   - `_session?.model`
   - active provider choice label from `_providerChoices`
2. Update `_createFreshLocalChat` and `_createFreshStandaloneChat` in `taste_code_home_conversation_state.dart` to pass the current global route to `createFreshLocalChat(...)`.
3. Update the pure helper `createFreshLocalChat(...)` to accept the route and store it on the `ChatConversation`.
4. When reusing an empty chat in `_ensureLocalChat`, update its route to the current global route only if it is still reusable/empty. Do not update non-empty chats.
5. Update `_startNewLocalChat` and `_startNewStandaloneChat` flows indirectly through the fresh-chat helpers; do not add separate route logic there unless needed for tests.
6. Unit tests:
   - new local chat snapshots current provider/model
   - changing `_session`/global selector does not mutate existing non-empty chat route
   - reusable empty chat route refreshes to current default

## Phase 3 — Send route with `/api/turn`

### Files

- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

### Tasks

1. Extend `TasteCodeApi.streamTurn(...)` to accept optional route fields:
   - `provider`
   - `model`
   - optionally `baseUrl` / `modelProfileId` only if available in Phase 1
2. In `_streamTurnWithConnectionRetry`, pass `chat.modelRoute` with every turn request.
3. If `chat.modelRoute` is empty before the first send, fill it from `_currentGlobalModelRoute()` and update the summary. This preserves backward compatibility for local legacy chats.
4. Ensure retry/resume sends the same route metadata as the original turn. Do not recompute route from global defaults during retry.
5. Unit tests:
   - `streamTurn` includes route fields when set
   - `streamTurn` omits route fields for empty route
   - retry path keeps chat route stable even if global selector changes

## Phase 4 — Go `/api/turn` request support and validation

### Files

- `go/internal/webui/server.go`
- `go/internal/webui/server_test.go`
- potentially the runtime bootstrap/submit wiring file that builds `webui.Config.SubmitChat`

### Tasks

1. Extend `turnRequest` in `go/internal/webui/server.go` with JSON fields matching Flutter:
   - `provider,omitempty`
   - `model,omitempty`
   - optional route fields only if implemented in Flutter
2. Update `ChatSubmit` signature or add a request/options struct. Prefer an options struct to avoid signature churn later, for example:
   - `type ChatSubmitRequest struct { ChatID, WorkspaceRoot, Input, Provider, Model string }`
   - `type ChatSubmit func(ctx context.Context, req ChatSubmitRequest, emit tui.BubbleREPLEmit) (...)`
   If changing the signature is too invasive, add a sibling `ChatSubmitWithRoute` and keep `SubmitChat` compatibility until call sites are migrated.
3. In `runChatTurn`, pass the route from `turnRequest` into chat submission.
4. Validate route fields before starting the turn:
   - if provider/model is present and configured/available, use it
   - if missing, preserve existing behavior
   - if invalid/unavailable, emit a terminal `error` event with a clear message
5. Ensure route is scoped per chat turn and does not mutate global runtime provider defaults.
6. Go tests:
   - `/api/turn` decodes and forwards provider/model to `SubmitChat`
   - absent provider/model preserves old submit behavior
   - invalid/unavailable route returns/streams clear error
   - resume path does not start a duplicate turn and remains tied to the original route

## Phase 5 — Runtime provider resolution per chat turn

### Files

- runtime wiring that implements `webui.Config.SubmitChat`
- likely files under `go/internal/runtime/`, `go/internal/tui/`, and runtime bootstrap code
- provider routing helpers under `go/internal/api/` and `go/internal/runtime/modelrouting/` as needed

### Tasks

1. Locate the current `SubmitChat` implementation and identify where provider/model are resolved today.
2. Add per-turn route override plumbing at the lowest layer that constructs the API/model client for the chat turn.
3. Route precedence:
   1. explicit chat route from `/api/turn`
   2. existing runtime/session default
   3. configured fallback behavior already present today
4. The route override must apply only to the current chat turn. It must not call the existing global provider switch endpoint and must not update persisted workspace settings.
5. Add targeted tests around the submit implementation if a test harness exists. If not, add a narrow unit test around the extracted route-resolution function.

## Phase 6 — Persist route metadata in chat history

### Files

- `go/internal/session/persist/repository.go`
- backend implementations under:
  - `go/internal/session/persist/jsonl/`
  - `go/internal/session/persist/sqlite/`
  - `go/internal/session/persist/postgres/` if present
- `go/internal/webui/server.go` chat-history mapping functions around `handleChatHistory` and `handleChatHistoryItem`
- related tests under `go/internal/session/persist/**` and `go/internal/webui/server_test.go`

### Tasks

1. Add provider/model route metadata to persistence in a backwards-compatible location. Prefer existing `Metadata map[string]string` on session creation if enough:
   - `tastecode.provider`
   - `tastecode.model`
   - optional `tastecode.providerLabel`
2. Ensure session creation for new chat turns stores route metadata when present.
3. Ensure `SessionSummary` exposes route metadata, either with explicit fields or metadata pass-through if already supported by backends.
4. Update chat-history DTO mapping so Flutter receives route metadata in:
   - `/api/chat-history`
   - `/api/chat-history/{id}`
5. Backfill behavior: no migration required; missing metadata is treated as unknown/empty by Flutter.
6. Persistence tests:
   - JSONL saves/loads route metadata
   - SQLite saves/loads route metadata
   - chat-history list/detail includes metadata
   - old persisted sessions without metadata still list/load

## Phase 7 — UI mismatch hint and explicit fork action

### Files

- `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- presentation helpers/tests as appropriate

### Tasks

1. Add a derived UI state: `activeChatRouteDiffersFromGlobal`.
2. Render a subtle badge/hint near the provider selector or composer:
   - Example text: `Chat uses Claude Sonnet • New chats use GPT-4.1`
   - Keep it secondary/low-emphasis.
3. Do not show a primary CTA as the default state.
4. Add an overflow/menu action or subtle inline link for explicit fork/new chat with selected global route:
   - creates a new chat with the current input optionally copied
   - snapshots current global route
   - leaves original chat unchanged
5. Update `_switchProvider` and `_switchModel` statuses so they read as global defaults, e.g. `default provider switched` / `new chats use ...`, not as active chat mutation.
6. Widget/helper tests:
   - mismatch badge text appears only when routes differ
   - no badge when route matches global default
   - switching provider while an old chat is active does not mutate `chat.modelRoute`
   - explicit fork/new-chat action creates a new chat with the selected route

## Phase 8 — Error messaging for missing providers/models

### Files

- Flutter turn-stream error rendering in `taste_code_home_turn_stream.dart`
- Go validation in `go/internal/webui/server.go` / runtime route resolver
- tests in both Go and Flutter

### Tasks

1. Standardize error text for invalid locked routes, e.g.:
   - `This chat is locked to provider "openai" model "gpt-4.1", but that route is not configured. Re-enable it or fork the chat with the current default.`
2. Ensure this error appears as a normal assistant error message in the chat, not as a silent status-only failure.
3. Include enough provider/model identifiers for users to fix settings.
4. Test disabled/missing route scenarios.

## Phase 9 — Verification

Run targeted tests first:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui ./internal/session/persist/...
```

Then broader suites if targeted tests pass:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./...
```

## Rollout notes

- This can ship without a data migration because old sessions parse with an empty/unknown route.
- The first implemented slice should be model/API plumbing plus tests before UI polish.
- Avoid using the global provider switch endpoint as implementation for per-chat routes; that would reintroduce cross-chat mutation.
- Keep route metadata small and stable; future model-profile/base-url support can extend the value object without changing the high-level flow.

## Acceptance criteria

- A new chat uses the provider/model selected globally at creation time.
- Switching the global provider/model while viewing an existing chat does not alter that chat’s route.
- Sending a message in an existing chat uses its locked provider/model, not the latest global default.
- Chat history list/detail preserves and restores route metadata.
- A subtle UI hint appears when active chat route differs from the global default.
- Users can explicitly fork/start a new chat with the current global default.
- Disabled/missing locked provider/model produces a clear actionable error.
