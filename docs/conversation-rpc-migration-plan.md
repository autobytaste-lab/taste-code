# Conversation RPC Migration Spec and Plan

## Goal

Move heavy conversation/chat state logic from the Flutter `tastecode_ui` client into the Go runtime/server, while keeping Flutter focused on UI rendering and user interaction.

The Go server should become the **canonical owner of conversation state**:

- active chat lifecycle,
- turn execution,
- queueing,
- event reduction,
- text coalescing,
- tool/ask/workforce state,
- summaries,
- hydration,
- reconnect/replay.

Flutter should become a **thin conversation view client**:

- sends commands,
- receives snapshots/patches,
- renders UI blocks,
- keeps local composer state.

---

## 1. Current Problem

Currently the Flutter client owns a large amount of non-UI state-machine logic.

Important current Flutter responsibilities include:

- creating user and assistant messages,
- running turns,
- subscribing to runtime streams,
- applying `RuntimeEvent` objects,
- buffering assistant text,
- tracking running tools,
- constructing display elements,
- tracking asks,
- updating conversation summaries,
- hydrating old conversations,
- replaying buffered live events,
- queueing prompts,
- handling reconnect/resume,
- computing turn summaries,
- mutating active/inactive chat state.

This causes:

1. **Performance pressure**
   - Many streamed events trigger Dart state changes and rebuilds.
   - Long conversations keep rich Dart objects in memory.
   - Tool summaries and display elements are recomputed in Flutter.

2. **Complex UI state**
   - Flutter owns a state machine that is not really UI-specific.

3. **Harder reconnect/history behavior**
   - Hydration and live-stream replay are complicated on the client.

4. **Duplicated semantics risk**
   - Runtime semantics are interpreted in the UI instead of in the server.

---

## 2. Target Architecture

### Before

```text
Flutter tastecode_ui
  |
  | POST /api/turn
  v
Go runtime/server
  |
  | streams raw RuntimeEvent JSON lines
  v
Flutter applies RuntimeEvent into ChatConversation/ChatMessage
  |
  v
Flutter renders messages/tools/asks/summaries
```

### After

```text
Flutter tastecode_ui
  |
  | RPC commands
  v
Go conversation service
  |
  | owns canonical ConversationState
  | runs turns
  | consumes raw RuntimeEvent internally
  | reduces RuntimeEvent -> ConversationState
  | emits UI-ready ConversationPatch
  v
Flutter receives ConversationSnapshot/ConversationPatch
  |
  v
Flutter renders neutral blocks
```

---

## 3. Non-goals

The server should **not** generate Flutter widgets.

Do not move these to Go:

- Flutter layout,
- theme,
- responsive behavior,
- hover/animation state,
- scroll/focus state,
- copy-button UI,
- artifact preview widget details,
- markdown widget implementation,
- expanded/collapsed local UI state.

The server should produce **platform-neutral semantic blocks**, not widget instructions.

Good server output:

```json
{
  "kind": "markdown",
  "text": "I fixed the failing test."
}
```

Bad server output:

```json
{
  "widget": "SelectableText",
  "style": "tcConversationFontWeight"
}
```

---

## 4. Transport Choice

## Recommended Initial Transport

Use:

```text
HTTP JSON commands + streaming JSON lines/SSE updates
```

The current system already uses streamed JSON lines for `/api/turn`, so NDJSON streaming is the lowest-risk migration path.

### Command endpoints

```text
POST /api/conversations
POST /api/conversations/{chatId}/messages
POST /api/conversations/{chatId}/stop
POST /api/conversations/{chatId}/asks/{askId}/answer
POST /api/conversations/{chatId}/model-route
POST /api/conversations/{chatId}/archive
```

### Query endpoints

```text
GET /api/conversations
GET /api/conversations/{chatId}
GET /api/conversations/{chatId}/events?afterSeq=123
GET /api/conversations/events?afterSeq=123
```

Where:

- `GET /api/conversations/{chatId}` returns a full normalized snapshot.
- `GET /api/conversations/{chatId}/events?afterSeq=N` streams/replays patches after sequence `N`.

### Future optional transport

Later this can be upgraded to WebSocket or gRPC, but do not start there unless needed.

---

## 5. Core Server Concepts

## 5.1 ConversationService

New Go service responsible for all chat state.

```go
type ConversationService interface {
    CreateConversation(ctx context.Context, req CreateConversationRequest) (*ConversationSnapshot, error)
    ListConversations(ctx context.Context, req ListConversationsRequest) (*ConversationListResponse, error)
    GetConversation(ctx context.Context, req GetConversationRequest) (*ConversationSnapshot, error)

    SendMessage(ctx context.Context, req SendMessageRequest) (*SendMessageResponse, error)
    StopTurn(ctx context.Context, req StopTurnRequest) (*StopTurnResponse, error)
    AnswerAsk(ctx context.Context, req AnswerAskRequest) (*AnswerAskResponse, error)

    SubscribeConversation(ctx context.Context, req SubscribeConversationRequest) (<-chan ConversationPatch, error)
    ArchiveConversation(ctx context.Context, req ArchiveConversationRequest) (*ArchiveConversationResponse, error)
}
```

---

## 5.2 ConversationStore

Server-side store for canonical state.

Initial implementation can be in-memory plus existing history persistence.

Later it can be persisted more formally.

```go
type ConversationStore interface {
    Get(chatID string) (*ConversationState, bool)
    Upsert(state *ConversationState) error
    List(workspaceRoot string) ([]ConversationSummary, error)
    AppendPatch(chatID string, patch ConversationPatch) error
    PatchesAfter(chatID string, afterSeq int64) ([]ConversationPatch, error)
    Archive(chatID string) error
}
```

---

## 5.3 ConversationReducer

Converts raw runtime events into canonical state mutations and outgoing patches.

```go
type ConversationReducer interface {
    ApplyRuntimeEvent(state *ConversationState, event RuntimeEvent) ([]ConversationPatchOp, error)
}
```

This replaces most Flutter-side `_applyEventToChat`.

---

## 5.4 PatchHub

Broadcasts patches to subscribed clients.

```go
type PatchHub interface {
    Publish(chatID string, patch ConversationPatch)
    Subscribe(chatID string, afterSeq int64) (<-chan ConversationPatch, func(), error)
}
```

Responsibilities:

- replay patches after sequence,
- stream new patches,
- close subscription on context cancel,
- support reconnect.

---

## 6. Data Model Specification

## 6.1 ConversationState

Server canonical state.

```json
{
  "id": "chat_123",
  "title": "Fix failing tests",
  "workspaceRoot": "/Users/dev/project",
  "createdAt": "2026-05-25T12:00:00Z",
  "updatedAt": "2026-05-25T12:04:00Z",
  "status": "running",
  "busy": true,
  "runningTurnId": "turn_456",
  "messages": [],
  "queuedInputs": [],
  "modelRoute": {},
  "context": {},
  "summary": {},
  "lastSeq": 42
}
```

Go struct:

```go
type ConversationState struct {
    ID            string
    Title         string
    WorkspaceRoot string
    CreatedAt     time.Time
    UpdatedAt     time.Time

    Status        string
    Busy          bool
    StopRequested bool
    RunningTurnID string

    Messages     []ConversationMessage
    QueuedInputs []QueuedInput

    ModelRoute ChatModelRoute
    Context    RuntimeContext

    Summary ConversationSummary

    LastSeq int64

    // Internal fields.
    ActiveAssistantMessageID string
    ActiveTurn              *TurnState
}
```

---

## 6.2 ConversationMessage

```json
{
  "id": "msg_1",
  "role": "assistant",
  "startedAt": "2026-05-25T12:01:00Z",
  "completedAt": null,
  "turnDone": false,
  "finishReason": "",
  "blocks": [],
  "copyText": "",
  "activity": "using tools"
}
```

Go struct:

```go
type ConversationMessage struct {
    ID           string
    Role         string // user | assistant
    StartedAt    time.Time
    CompletedAt  *time.Time
    TurnDone      bool
    FinishReason  string
    Activity      string

    Text          string
    ReasoningText string
    Attachments   []ChatAttachment

    Blocks      []ConversationBlock
    Tools       map[string]RuntimeTool
    Asks        []RuntimeAsk
    Workforce   *RuntimeWorkforce
    TurnSummary *TurnToolSummary
}
```

---

## 6.3 ConversationBlock

Server-generated semantic render blocks.

```go
type ConversationBlock struct {
    ID     string         `json:"id"`
    Kind   string         `json:"kind"`
    Text   string         `json:"text,omitempty"`
    Status string         `json:"status,omitempty"`
    Title  string         `json:"title,omitempty"`
    Data   map[string]any `json:"data,omitempty"`
}
```

Supported block kinds:

```text
text
markdown
reasoning
tool
ask
workforce
artifact
turn_summary
status
error
system_notice
```

### Text block

```json
{
  "id": "block_text_1",
  "kind": "markdown",
  "text": "I will inspect the repository."
}
```

### Tool block

```json
{
  "id": "tool_shell_1",
  "kind": "tool",
  "title": "Shell command",
  "status": "running",
  "data": {
    "toolId": "tool_1",
    "name": "bash",
    "command": "go test ./...",
    "output": "",
    "running": true,
    "exitCode": null
  }
}
```

### Ask block

```json
{
  "id": "ask_1",
  "kind": "ask",
  "title": "Permission required",
  "status": "waiting",
  "data": {
    "askId": "ask_1",
    "prompt": "Allow running tests?",
    "options": ["yes", "no"]
  }
}
```

### Reasoning block

```json
{
  "id": "reasoning_1",
  "kind": "reasoning",
  "text": "I need to identify the failing package first.",
  "status": "complete"
}
```

### Turn summary block

```json
{
  "id": "summary_1",
  "kind": "turn_summary",
  "title": "Changed 3 files",
  "data": {
    "filesChanged": 3,
    "insertions": 18,
    "deletions": 4,
    "artifacts": []
  }
}
```

---

## 6.4 ConversationSummary

Used for sidebar/list.

```json
{
  "id": "chat_123",
  "title": "Fix failing tests",
  "preview": "Updated parser expectations...",
  "workspaceRoot": "/Users/dev/project",
  "createdAt": "2026-05-25T12:00:00Z",
  "updatedAt": "2026-05-25T12:04:00Z",
  "messageCount": 8,
  "userCount": 4,
  "assistantCount": 4,
  "running": false,
  "status": "ready",
  "hydrated": true,
  "archived": false
}
```

---

## 6.5 ConversationPatch

Patches are streamed from server to Flutter.

```json
{
  "type": "conversation.patch",
  "chatId": "chat_123",
  "seq": 43,
  "serverTime": "2026-05-25T12:04:00Z",
  "status": "using tools",
  "summary": {},
  "operations": []
}
```

Go struct:

```go
type ConversationPatch struct {
    Type       string                `json:"type"`
    ChatID     string                `json:"chatId"`
    Seq        int64                 `json:"seq"`
    ServerTime time.Time             `json:"serverTime"`
    Status     string                `json:"status,omitempty"`
    Summary    *ConversationSummary  `json:"summary,omitempty"`
    Operations []ConversationPatchOp `json:"operations"`
}
```

---

## 6.6 Patch Operations

Supported operations:

```text
appendMessage
replaceMessage
updateMessage
appendBlock
replaceBlock
upsertBlock
appendBlockText
setBlockStatus
removeBlock
markMessageDone
setConversationStatus
setConversationSummary
setContext
setModelRoute
setWorkforce
setError
```

### appendMessage

```json
{
  "op": "appendMessage",
  "message": {
    "id": "msg_user_1",
    "role": "user",
    "text": "Fix tests",
    "blocks": [
      {
        "id": "user_text_1",
        "kind": "markdown",
        "text": "Fix tests"
      }
    ]
  }
}
```

### appendBlockText

```json
{
  "op": "appendBlockText",
  "messageId": "msg_assistant_1",
  "blockId": "assistant_text_1",
  "text": "I found the issue."
}
```

### upsertBlock

```json
{
  "op": "upsertBlock",
  "messageId": "msg_assistant_1",
  "block": {
    "id": "tool_1",
    "kind": "tool",
    "status": "complete",
    "title": "go test ./...",
    "data": {
      "exitCode": 0
    }
  }
}
```

### markMessageDone

```json
{
  "op": "markMessageDone",
  "messageId": "msg_assistant_1",
  "completedAt": "2026-05-25T12:04:00Z",
  "finishReason": "stop"
}
```

---

## 7. API Specification

## 7.1 Create Conversation

```http
POST /api/conversations
Content-Type: application/json
```

Request:

```json
{
  "workspaceRoot": "/Users/dev/project",
  "standalone": false,
  "title": "New chat",
  "modelRoute": {
    "providerId": "openai",
    "providerLabel": "OpenAI",
    "model": "gpt-4.1",
    "baseUrl": "",
    "modelProfileId": ""
  }
}
```

Response:

```json
{
  "conversation": {}
}
```

---

## 7.2 List Conversations

```http
GET /api/conversations?workspaceRoot=/Users/dev/project
```

Response:

```json
{
  "conversations": [
    {
      "id": "chat_123",
      "title": "Fix failing tests",
      "preview": "Updated parser expectations...",
      "running": false,
      "status": "ready"
    }
  ]
}
```

---

## 7.3 Get Conversation Snapshot

```http
GET /api/conversations/{chatId}
```

Optional:

```http
GET /api/conversations/{chatId}?workspaceRoot=/Users/dev/project
```

Response:

```json
{
  "conversation": {
    "id": "chat_123",
    "messages": [],
    "summary": {},
    "lastSeq": 82
  }
}
```

---

## 7.4 Send Message

```http
POST /api/conversations/{chatId}/messages
Content-Type: application/json
```

Request:

```json
{
  "input": "Fix the failing tests",
  "displayText": "Fix the failing tests",
  "workspaceRoot": "/Users/dev/project",
  "attachments": [],
  "modelRoute": {},
  "turnEconomyMode": "balanced"
}
```

Response:

```json
{
  "accepted": true,
  "chatId": "chat_123",
  "queued": false,
  "turnId": "turn_456",
  "seq": 12
}
```

If chat is busy:

```json
{
  "accepted": true,
  "chatId": "chat_123",
  "queued": true,
  "queueDepth": 1
}
```

---

## 7.5 Stop Turn

```http
POST /api/conversations/{chatId}/stop
Content-Type: application/json
```

Request:

```json
{
  "workspaceRoot": "/Users/dev/project"
}
```

Response:

```json
{
  "stopping": true,
  "chatId": "chat_123"
}
```

---

## 7.6 Answer Ask

```http
POST /api/conversations/{chatId}/asks/{askId}/answer
Content-Type: application/json
```

Request:

```json
{
  "answer": "yes"
}
```

Response:

```json
{
  "accepted": true
}
```

---

## 7.7 Stream Conversation Patches

Option A: JSON lines:

```http
GET /api/conversations/{chatId}/events?afterSeq=82
Accept: application/x-ndjson
```

Response stream:

```json
{"type":"conversation.patch","chatId":"chat_123","seq":83,"operations":[]}
{"type":"conversation.patch","chatId":"chat_123","seq":84,"operations":[]}
```

Option B: SSE:

```http
GET /api/conversations/{chatId}/events?afterSeq=82
Accept: text/event-stream
```

Response:

```text
event: conversation.patch
id: 83
data: {"type":"conversation.patch","chatId":"chat_123","seq":83,"operations":[]}

event: conversation.patch
id: 84
data: {"type":"conversation.patch","chatId":"chat_123","seq":84,"operations":[]}
```

Recommendation: start with **NDJSON** because it matches current `/api/turn`.

---

## 8. Runtime Event Reduction Spec

The Go reducer consumes existing raw `RuntimeEvent` and mutates `ConversationState`.

## 8.1 `start`

Server behavior:

- set `state.Busy = true`,
- set status `running`,
- ensure active assistant message exists,
- emit `setConversationStatus`.

Patch:

```json
{
  "op": "setConversationStatus",
  "status": "running"
}
```

---

## 8.2 `text`

Server behavior:

- append to active assistant `Text`,
- append/coalesce into assistant markdown block,
- do not emit one patch per tiny token unless flush threshold is reached.

Patch after coalescing:

```json
{
  "op": "appendBlockText",
  "messageId": "msg_assistant_1",
  "blockId": "assistant_text_1",
  "text": "I found the failing test."
}
```

Coalescing policy:

Emit text patch when any is true:

- 40ms elapsed since last text flush,
- buffered text length >= 256 chars,
- newline boundary and buffer >= 80 chars,
- before non-text event,
- before `done`,
- before `error`,
- client requested low-latency mode.

---

## 8.3 `reasoning`

Server behavior:

- append to `ReasoningText`,
- create/update reasoning block,
- mark status `reasoning`.

Patch:

```json
{
  "op": "appendBlockText",
  "messageId": "msg_assistant_1",
  "blockId": "reasoning_1",
  "text": "Need to inspect tests first."
}
```

---

## 8.4 `tool`

Server behavior:

- upsert tool into assistant `Tools`,
- upsert tool block,
- update status:
  - `using tools` if running,
  - `running` if no running tools.

Patch:

```json
{
  "op": "upsertBlock",
  "messageId": "msg_assistant_1",
  "block": {
    "id": "tool_bash_1",
    "kind": "tool",
    "title": "go test ./...",
    "status": "running",
    "data": {}
  }
}
```

---

## 8.5 `ask`

Server behavior:

- append ask to assistant,
- create ask block,
- status `waiting`.

Patch:

```json
{
  "op": "appendBlock",
  "messageId": "msg_assistant_1",
  "block": {
    "id": "ask_1",
    "kind": "ask",
    "status": "waiting",
    "data": {
      "askId": "ask_1",
      "prompt": "Allow command?"
    }
  }
}
```

---

## 8.6 `context`

Server behavior:

- update conversation runtime context,
- if over limit, add system notice block.

Patch:

```json
{
  "op": "setContext",
  "context": {}
}
```

Optional notice:

```json
{
  "op": "appendBlock",
  "messageId": "msg_assistant_1",
  "block": {
    "id": "context_notice_1",
    "kind": "system_notice",
    "text": "Context is over limit."
  }
}
```

---

## 8.7 `provider`

Server behavior:

- update model/provider metadata,
- emit model route/provider patch.

Patch:

```json
{
  "op": "setModelRoute",
  "modelRoute": {}
}
```

---

## 8.8 `status`

Server behavior:

- update conversation status,
- update active assistant activity.

Patch:

```json
{
  "op": "updateMessage",
  "messageId": "msg_assistant_1",
  "fields": {
    "activity": "thinking"
  }
}
```

---

## 8.9 `finish`

Server behavior:

- set finish reason on active assistant,
- do not necessarily mark done until `done`.

Patch:

```json
{
  "op": "updateMessage",
  "messageId": "msg_assistant_1",
  "fields": {
    "finishReason": "stop"
  }
}
```

---

## 8.10 `done`

Server behavior:

- flush pending text,
- apply final output if present,
- apply final tools if present,
- build turn summary,
- mark assistant done,
- set `Busy = false`,
- set status `ready`,
- start next queued input if any.

Patch:

```json
{
  "op": "markMessageDone",
  "messageId": "msg_assistant_1",
  "completedAt": "2026-05-25T12:04:00Z",
  "finishReason": "stop"
}
```

Then:

```json
{
  "op": "setConversationStatus",
  "status": "ready"
}
```

If queue has next input, server immediately starts next turn and emits new append-message patches.

---

## 8.11 `error`

Server behavior:

- flush pending text,
- append error block,
- mark assistant done,
- set status `error`,
- set busy false,
- possibly continue queued turns only if policy allows.

Patch:

```json
{
  "op": "appendBlock",
  "messageId": "msg_assistant_1",
  "block": {
    "id": "error_1",
    "kind": "error",
    "text": "Runtime failed: ..."
  }
}
```

---

## 8.12 `workforce`

Server behavior:

- update assistant workforce state,
- upsert workforce block.

Patch:

```json
{
  "op": "upsertBlock",
  "messageId": "msg_assistant_1",
  "block": {
    "id": "workforce_1",
    "kind": "workforce",
    "status": "running",
    "data": {}
  }
}
```

---

## 9. Server-side Turn Lifecycle

## 9.1 Send Message Flow

```text
POST /api/conversations/{id}/messages
        |
        v
ConversationService.SendMessage
        |
        v
Load ConversationState
        |
        +-- if busy:
        |       append QueuedInput
        |       emit queue summary patch
        |       return queued=true
        |
        +-- if idle:
                start turn immediately
```

## 9.2 Start Turn

Server creates:

1. user message,
2. assistant placeholder,
3. active turn state.

Patch:

```json
{
  "operations": [
    {
      "op": "appendMessage",
      "message": {
        "id": "msg_user_1",
        "role": "user",
        "text": "Fix tests"
      }
    },
    {
      "op": "appendMessage",
      "message": {
        "id": "msg_assistant_1",
        "role": "assistant",
        "turnDone": false,
        "blocks": []
      }
    }
  ]
}
```

Then Go starts runtime turn in a goroutine.

---

## 9.3 Runtime Turn Goroutine

Pseudo-code:

```go
func (s *ConversationService) runTurn(ctx context.Context, chatID string, turn TurnRequest) {
    state := store.Get(chatID)

    stream, err := runtime.StreamTurn(ctx, turn)
    if err != nil {
        s.applyTurnError(state, err)
        return
    }

    for event := range stream {
        ops := reducer.ApplyRuntimeEvent(state, event)
        s.publishPatch(chatID, ops)
    }

    if !state.ActiveTurn.Done {
        s.applyUnexpectedStreamEnd(state)
    }

    s.maybeStartNextQueuedTurn(chatID)
}
```

---

## 10. Flutter Client Changes

## 10.1 New Flutter DTOs

Add new data models, separate from old `ChatConversation`.

Suggested files:

```text
lib/src/data/conversation_rpc_models.dart
lib/src/data/conversation_rpc_api.dart
```

DTOs:

```dart
class ConversationSnapshot
class ConversationSummaryDto
class ConversationMessageDto
class ConversationBlockDto
class ConversationPatchDto
class ConversationPatchOperationDto
```

---

## 10.2 New API Client

Add methods:

```dart
class ConversationRpcApi {
  Future<ConversationSnapshot> createConversation(...);
  Future<List<ConversationSummaryDto>> listConversations(...);
  Future<ConversationSnapshot> getConversation(String chatId);
  Future<SendMessageResponse> sendMessage(...);
  Future<void> stopTurn(String chatId);
  Future<void> answerAsk(...);
  Stream<ConversationPatchDto> streamPatches(String chatId, {int afterSeq = 0});
}
```

This can initially live next to `TasteCodeApi`.

---

## 10.3 Client-side Patch Application

Flutter still needs a **lightweight view reducer**, but only for server patches.

```dart
class ConversationViewStore {
  ConversationSnapshot active;
  List<ConversationSummaryDto> summaries;

  void applyPatch(ConversationPatchDto patch);
}
```

Important: this reducer should not understand raw runtime semantics. It only applies generic patch operations.

Example:

```dart
void applyPatch(ConversationPatchDto patch) {
  for (final op in patch.operations) {
    switch (op.op) {
      case 'appendMessage':
        active.messages.add(op.message);
        break;
      case 'appendBlockText':
        final block = findBlock(op.messageId, op.blockId);
        block.text += op.text;
        break;
      case 'upsertBlock':
        upsertBlock(op.messageId, op.block);
        break;
      case 'markMessageDone':
        markMessageDone(op.messageId, op.completedAt, op.finishReason);
        break;
    }
  }
  active.lastSeq = patch.seq;
}
```

---

## 10.4 Rendering Server Blocks

Update `_MessageView` gradually so assistant messages can render `ConversationBlockDto`.

Mapping:

```text
markdown      -> existing markdown renderer
text          -> SelectableText or markdown
reasoning     -> existing reasoning block UI
tool          -> existing tool row/card UI
ask           -> existing ask UI
workforce     -> existing workforce UI
artifact      -> existing artifact link/preview UI
turn_summary  -> existing turn summary UI
error         -> error text/card
system_notice -> notice row
```

---

## 11. Compatibility Strategy

Do not remove old `/api/turn` immediately.

Add a feature flag:

```dart
bool useServerConversationState = true;
```

Possible sources:

- compile-time environment,
- settings JSON,
- runtime feature toggle.

Modes:

```text
Legacy mode:
  Flutter uses current /api/turn RuntimeEvent stream.

RPC mode:
  Flutter uses /api/conversations/... commands and patch stream.
```

This allows safe incremental rollout.

---

## 12. Migration Plan

## Phase 0: Baseline and Instrumentation

### Goals

Measure current behavior before changing architecture.

### Tasks

1. Add metrics around:
   - streamed runtime event count,
   - Flutter rebuild count,
   - text chunk count,
   - average chunk size,
   - time to first token,
   - time to final response,
   - active conversation memory size estimate,
   - history hydration duration.

2. Add debug logging in development mode for:
   - queue depth,
   - reconnect attempts,
   - hydration replay events,
   - number of display elements.

### Acceptance Criteria

- Can compare before/after performance.
- No behavior changes yet.

---

## Phase 1: Add Server-side Conversation Snapshots

### Goals

Introduce normalized server conversation state without replacing live turn flow yet.

### Backend Tasks

1. Add `ConversationState` structs.
2. Add `ConversationSummary` structs.
3. Add `ConversationSnapshot` response.
4. Add endpoint:

```text
GET /api/conversations/{chatId}
```

5. Add endpoint:

```text
GET /api/conversations
```

6. Convert existing project chat history into normalized snapshots.

### Flutter Tasks

1. Add DTOs for snapshot and summary.
2. Add API methods to fetch snapshots.
3. Add optional code path to display server snapshot for historical chats.

### Acceptance Criteria

- Existing chat history can be loaded as normalized snapshot.
- Flutter can render snapshot messages.
- Legacy live turn still works.

---

## Phase 2: Add Patch Stream Infrastructure

### Goals

Build server patch stream and Flutter patch consumer.

### Backend Tasks

1. Implement `ConversationPatch`.
2. Implement patch sequence numbers.
3. Implement patch persistence/ring buffer.
4. Implement `PatchHub`.
5. Add endpoint:

```text
GET /api/conversations/{chatId}/events?afterSeq=N
```

6. Add test endpoint or internal test that emits patches.

### Flutter Tasks

1. Add patch stream parser.
2. Add `ConversationViewStore.applyPatch`.
3. Add reconnect with `afterSeq`.
4. Add feature flag for patch stream rendering.

### Acceptance Criteria

- Flutter can subscribe to a conversation patch stream.
- Reconnect resumes after last sequence.
- Duplicate patches are ignored.
- Out-of-order patches are detected.

---

## Phase 3: Move Text Coalescing to Server

### Goals

Reduce Flutter rebuild pressure with minimal semantic migration.

### Backend Tasks

1. Wrap current raw runtime stream.
2. Buffer text events server-side.
3. Emit coalesced `appendBlockText` patches.
4. Flush before non-text events and done/error.

### Flutter Tasks

1. Render assistant markdown block from patch stream.
2. Remove or bypass `_pendingAssistantText` in RPC mode.

### Acceptance Criteria

- Same visible streaming behavior.
- Fewer UI updates than raw token stream.
- No missing text.
- Text final output matches legacy mode.

---

## Phase 4: Move Full RuntimeEvent Reducer to Go

### Goals

Server consumes raw runtime events and emits semantic patches.

### Backend Tasks

Implement reducer handling:

- `start`,
- `text`,
- `reasoning`,
- `tool`,
- `ask`,
- `context`,
- `provider`,
- `status`,
- `finish`,
- `done`,
- `error`,
- `compaction`,
- `workforce`,
- `heartbeat`,
- `ui_error_summary`,
- `ui_command`.

### Flutter Tasks

1. Replace raw runtime event handling in RPC mode.
2. Render server blocks for:
   - text,
   - reasoning,
   - tools,
   - asks,
   - workforce,
   - summaries,
   - errors.

### Acceptance Criteria

- Normal chat turn works fully in RPC mode.
- Tool activity appears correctly.
- Ask prompts work.
- Reasoning displays correctly.
- Done/error finalization is correct.
- Legacy mode still works.

---

## Phase 5: Move Queueing and Stop Semantics to Server

### Goals

Server owns per-chat queue and active turn state.

### Backend Tasks

1. Add server `QueuedInput`.
2. If chat is busy, enqueue input.
3. Start next queued input when current turn finishes.
4. Implement stop:
   - mark stop requested,
   - call runtime stop,
   - cancel active stream,
   - finalize assistant with stopped reason.

### Flutter Tasks

1. Remove/bypass local `queuedInputs` logic in RPC mode.
2. Make `_sendCurrentInput` call:

```text
POST /api/conversations/{chatId}/messages
```

3. Make stop button call:

```text
POST /api/conversations/{chatId}/stop
```

### Acceptance Criteria

- Submitting while busy queues server-side.
- Queued turns run in order.
- Stop works.
- Stop does not corrupt queue.
- Reconnect still shows correct running/queued state.

---

## Phase 6: Move History Hydration/Replay to Server

### Goals

Eliminate Flutter hydration buffering and replay complexity.

### Backend Tasks

1. Server returns hydrated `ConversationSnapshot`.
2. Server tracks `lastSeq`.
3. Server replays patches after snapshot seq.
4. Server skips duplicate runtime events internally.

### Flutter Tasks

1. Replace `_hydrateProjectChat` internals in RPC mode.
2. Remove/bypass `_hydrationBufferedEvents` in RPC mode.
3. On open history:
   - fetch snapshot,
   - subscribe after `snapshot.lastSeq`.

### Acceptance Criteria

- Opening old running chat works.
- No lost live updates during hydration.
- No duplicate messages or tools after replay.
- Client logic becomes simpler.

---

## Phase 7: Move Summaries and Sidebar State to Server

### Goals

Server owns conversation summaries.

### Backend Tasks

1. Compute summary on every state mutation.
2. Emit summary patches.
3. List summaries by workspace.
4. Support archive.

### Flutter Tasks

1. Sidebar reads summaries from server.
2. Sidebar updates from patch summaries.
3. Archive calls server endpoint.

### Acceptance Criteria

- Sidebar stays updated during live turns.
- Running status is correct.
- Archive works.
- Message counts and previews match conversation.

---

## Phase 8: Remove Legacy Heavy Flutter Logic

### Goals

Delete or isolate old code after RPC mode is stable.

### Flutter candidates to remove or reduce:

- raw `_applyEventToChat` in active path,
- `_pendingAssistantText`,
- local queueing,
- hydration replay buffering,
- summary aggregation,
- large parts of `ChatConversation` mutation logic.

### Acceptance Criteria

- RPC mode is default.
- Legacy mode optional or removed.
- Tests updated.
- No performance regression.

---

## 13. Testing Plan

## 13.1 Go Unit Tests

Test reducer with event sequences.

### Text stream test

Input:

```text
start
text "Hello"
text " world"
done
```

Expected:

- one user message,
- one assistant message,
- assistant text `Hello world`,
- assistant done,
- status ready.

### Tool test

Input:

```text
start
tool running
tool complete
done
```

Expected:

- tool block upserted,
- final status complete,
- turn summary exists.

### Ask test

Input:

```text
start
ask
answer
done
```

Expected:

- ask block waiting,
- answer accepted,
- block resolved or updated.

### Error test

Input:

```text
start
text "Partial"
error "failed"
```

Expected:

- text preserved,
- error block appended,
- message done,
- status error.

### Queue test

Input:

```text
send A
send B while A running
done A
```

Expected:

- B queued,
- B starts after A.

### Reconnect test

Input:

```text
subscribe afterSeq=10
```

Expected:

- patches `seq > 10` replayed,
- no duplicate patches.

---

## 13.2 Flutter Unit Tests

Test patch application only.

Cases:

- append message,
- append block,
- append block text,
- upsert block,
- mark message done,
- ignore duplicate sequence,
- apply summary update.

---

## 13.3 Flutter Widget Tests

Test rendering of server block types:

- markdown block,
- reasoning block,
- tool block running/complete,
- ask block,
- workforce block,
- turn summary block,
- error block.

---

## 13.4 Integration Tests

End-to-end tests:

1. Start new conversation.
2. Send message.
3. Receive streamed assistant response.
4. Tool call appears.
5. Stop turn.
6. Queue second prompt.
7. Open history while turn is running.
8. Reconnect stream after dropped connection.
9. Archive conversation.

---

## 14. Performance Requirements

## Target Metrics

After migration:

1. Flutter should receive fewer live update messages.

Target:

```text
At least 50% fewer streamed UI updates for long text responses.
```

2. Flutter rebuilds should reduce.

Target:

```text
Active conversation rebuilds reduced by 30–70% during streaming.
```

3. History hydration should be simpler and faster.

Target:

```text
No client-side replay buffer needed for normal hydration.
```

4. Memory retained by inactive chats should reduce.

Target:

```text
Inactive chats represented mostly by summaries unless opened.
```

---

## 15. Error Handling Requirements

## Patch Stream Disconnect

Flutter behavior:

1. Mark stream as reconnecting.
2. Reconnect with:

```text
afterSeq = lastAppliedSeq
```

3. Apply replayed patches.
4. Return to normal.

Server behavior:

- replay available patches after `afterSeq`,
- if patches no longer available, return a signal requiring snapshot reload.

Example:

```json
{
  "type": "resync_required",
  "chatId": "chat_123",
  "reason": "patch history expired"
}
```

Flutter then fetches full snapshot.

---

## Runtime Failure

Server should emit:

- error block,
- mark assistant done,
- status error,
- summary update.

Flutter should not need to interpret raw runtime failure.

---

## Server Restart

Initial behavior:

- Flutter reconnects,
- if server lost in-memory patch history, returns `resync_required`,
- Flutter reloads snapshot.

Long-term:

- persist conversation state and patch log.

---

## 16. Security and Validation

Server must validate:

- workspace root is allowed,
- chat belongs to workspace,
- attachment paths are safe,
- artifact paths are safe,
- ask id belongs to chat,
- stop request belongs to active chat/turn,
- archive request targets valid chat.

Never trust Flutter-provided:

- workspace paths,
- artifact paths,
- chat ids,
- attachment metadata,
- model route without validation.

---

## 17. Backward Compatibility

Keep current API until migration complete:

```text
POST /api/turn
POST /api/turn/stop
```

New RPC path:

```text
/api/conversations/...
```

Flutter flag:

```dart
final useConversationRpc = settings.useConversationRpc;
```

Rollout order:

1. Development only.
2. Hidden setting.
3. Default on for local testing.
4. Default on for all.
5. Remove legacy path.

---

## 18. Suggested Implementation Order

Immediate next tasks:

1. Add Go DTOs:
   - `ConversationState`
   - `ConversationMessage`
   - `ConversationBlock`
   - `ConversationSummary`
   - `ConversationPatch`

2. Add snapshot endpoints:
   - `GET /api/conversations`
   - `GET /api/conversations/{chatId}`

3. Add Flutter DTOs and API client.

4. Add patch stream endpoint with test patches.

5. Add Flutter patch reducer.

6. Implement server-side text coalescing.

7. Implement full runtime event reducer.

8. Move queue/stop.

9. Move hydration/sidebar summaries.

10. Remove old Flutter-heavy state in RPC mode.

---

## 19. Acceptance Criteria for Full Project

The project is complete when:

1. Flutter can start a new chat using conversation RPC.
2. Flutter can send a prompt through server-owned conversation state.
3. Server runs the turn and consumes raw runtime events internally.
4. Flutter receives only conversation patches/snapshots.
5. Tool, ask, reasoning, workforce, status, and error states render correctly.
6. Queued prompts are server-owned.
7. Stop is server-owned.
8. Reconnect uses `afterSeq`.
9. Opening history uses server snapshot plus patch resume.
10. Sidebar summaries are server-provided.
11. Legacy Flutter `_applyEventToChat` is not used in RPC mode.
12. Performance is measurably better or equal.
13. Existing chat behavior remains visually equivalent.

---

## 20. Final Target File Ownership

## Go Server Owns

```text
Conversation lifecycle
Conversation state
Runtime event reducer
Text coalescing
Tool state
Ask state
Workforce state
Turn summaries
Queueing
Stop/resume
Hydration
Summaries
Patch replay
Persistence/archive
```

## Flutter Owns

```text
Composer UI
Pending local input
Pending local attachment previews
Conversation rendering
Patch application to view model
Scroll/focus
Theme/layout
Artifact/browser panel UI
Copy actions
User interaction
```

---

## 21. Summary

The best design is to make the Go server the canonical conversation state machine and make Flutter a semantic block renderer.

Use this protocol shape:

```text
POST /api/conversations
GET  /api/conversations
GET  /api/conversations/{chatId}
POST /api/conversations/{chatId}/messages
POST /api/conversations/{chatId}/stop
POST /api/conversations/{chatId}/asks/{askId}/answer
GET  /api/conversations/{chatId}/events?afterSeq=N
```

Use server-generated:

```text
ConversationSnapshot
ConversationPatch
ConversationBlock
ConversationSummary
```

Then migrate incrementally:

```text
snapshots
  -> patch stream
  -> text coalescing
  -> full event reducer
  -> queue/stop
  -> hydration/replay
  -> summaries/sidebar
  -> remove old Flutter-heavy logic
```

This will reduce Flutter-side complexity, reduce rebuild pressure, improve reconnect behavior, and make conversation behavior easier to test in Go.
