# Running Chat Hydration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Selecting a running background chat hydrates completed history and reconnects to the live stream without rendering duplicate active assistant/tool rows.

**Architecture:** The backend exposes additive active-turn boundary metadata on chat-state/chat-conversation responses. Flutter parses that metadata into `ProjectChatConversation`, then `RuntimeChatHistory` applies a boundary-based reconciliation helper before messages reach conversation widgets. Widgets continue to render only the reconciled `ChatMessage` list.

**Tech Stack:** Go HTTP/gRPC web UI handlers and tests; Protocol Buffers for Flutter runtime API models; Dart/Flutter data-model helpers and unit/widget tests.

---

## File structure and responsibilities

- `go/internal/webui/api_types.go`
  - Add JSON DTO fields for active-turn boundary metadata on `chatConversationResponse`.
- `go/internal/webui/chat_history_handlers.go`
  - Populate chat-state response boundary fields for active/running chats.
- `go/internal/webui/grpc_services.go`
  - Map backend `chatConversationResponse` boundary fields into the gRPC `ChatConversation` response.
- `go/internal/webui/turn_ndjson_test.go`
  - Add a backend test proving selected running chat state exposes enough sequence metadata for client reconciliation.
- `proto/tastecode/ui/v1/chat.proto`
  - Add optional/additive active-turn boundary fields to `ChatConversation`.
- Generated protobuf files, if this repo updates generated artifacts in-source:
  - `clients/flutter/tastecode_ui/lib/src/generated/proto/tastecode/ui/v1/chat.pb.dart`
  - `clients/flutter/tastecode_ui/lib/src/generated/proto/tastecode/ui/v1/chat.pbenum.dart`
  - `clients/flutter/tastecode_ui/lib/src/generated/proto/tastecode/ui/v1/chat.pbjson.dart`
  - `go/internal/generated/...` only if the repository has Go generated protobuf outputs for `chat.proto`.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart`
  - Extend `ProjectChatConversation` with active-turn boundary fields.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`
  - Parse protobuf boundary fields into `ProjectChatConversation`.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart`
  - Add pure reconciliation helper(s) for suppressing persisted assistant/tool overlap and ensuring one canonical active row.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Apply the reconciliation helper when hydrating selected chat detail.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`
  - Ensure delayed stream reattach uses the canonical active row and stream events merge into it.
- `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
  - No suppression logic should be added here. Only adjust rendering tests or diagnostics if existing expectations count suppressed rows.
- `clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart`
  - New focused Dart tests for reconciliation behavior.
- `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
  - Adjust only if message-count expectations need the canonical active row.

---

### Task 1: Backend DTO and protobuf boundary contract

**Files:**
- Modify: `go/internal/webui/api_types.go`
- Modify: `proto/tastecode/ui/v1/chat.proto`
- Modify: `go/internal/webui/grpc_services.go`
- Modify generated protobuf outputs if required by repo conventions.

- [ ] **Step 1: Add additive JSON fields to the backend chat conversation DTO**

In `/Users/dev/autobytaste/taste-code/go/internal/webui/api_types.go`, extend `chatConversationResponse` with these fields immediately after `LoadedThroughSeq`:

```go
type chatConversationResponse struct {
	ChatID             string           `json:"chatId"`
	SessionGroupID     string           `json:"sessionGroupId,omitempty"`
	Title              string           `json:"title"`
	Messages           []chatMessageDTO `json:"messages"`
	ModelRoute         ChatModelRoute   `json:"modelRoute,omitempty"`
	LoadedThrough      string           `json:"loadedThrough,omitempty"`
	LoadedThroughSeq   int64            `json:"loadedThroughSeq,omitempty"`
	Running            bool             `json:"running,omitempty"`
	ActiveTurnStartSeq int64            `json:"activeTurnStartSeq,omitempty"`
	ActiveTurnLastSeq  int64            `json:"activeTurnLastSeq,omitempty"`
	DisplayWindowFrom  int              `json:"displayWindowFrom,omitempty"`
	DisplayWindowTo    int              `json:"displayWindowTo,omitempty"`
	TotalMessages      int              `json:"totalMessages,omitempty"`
	HasMoreBefore      bool             `json:"hasMoreBefore,omitempty"`
	Error              string           `json:"error,omitempty"`
}
```

These are additive because zero values are omitted from JSON.

- [ ] **Step 2: Add additive protobuf fields to `ChatConversation`**

In `/Users/dev/autobytaste/taste-code/proto/tastecode/ui/v1/chat.proto`, extend `message ChatConversation` after `bool has_more_before = 12;`:

```proto
message ChatConversation {
  string chat_id = 1;
  string session_group_id = 2;
  string title = 3;
  repeated ChatMessage messages = 4;
  ChatModelRoute model_route = 5;
  string loaded_through = 6;
  int64 loaded_through_seq = 7;
  string error = 8;
  int32 display_window_from = 9;
  int32 display_window_to = 10;
  int32 total_messages = 11;
  bool has_more_before = 12;
  bool running = 13;
  int64 active_turn_start_seq = 14;
  int64 active_turn_last_seq = 15;
}
```

Do not renumber existing fields.

- [ ] **Step 3: Regenerate protobuf outputs**

Run from the repository root:

```bash
cd /Users/dev/autobytaste/taste-code
buf generate
```

Expected: command exits 0 and updates generated files for `chat.proto`. If the repo uses a wrapper instead, run the project’s existing proto generation command, then verify generated Flutter `chat.pb.dart` exposes:

```dart
bool get running;
fixnum.Int64 get activeTurnStartSeq;
fixnum.Int64 get activeTurnLastSeq;
```

- [ ] **Step 4: Map backend response fields into gRPC response**

In `/Users/dev/autobytaste/taste-code/go/internal/webui/grpc_services.go`, find the function that converts `chatConversationResponse` to `chatpb.ChatConversation`. Add these assignments alongside the existing `LoadedThroughSeq`, `TotalMessages`, and `HasMoreBefore` mapping:

```go
Running:            conversation.Running,
ActiveTurnStartSeq: conversation.ActiveTurnStartSeq,
ActiveTurnLastSeq:  conversation.ActiveTurnLastSeq,
```

If the converter builds the proto in multiple statements rather than a literal, add:

```go
protoConversation.Running = conversation.Running
protoConversation.ActiveTurnStartSeq = conversation.ActiveTurnStartSeq
protoConversation.ActiveTurnLastSeq = conversation.ActiveTurnLastSeq
```

- [ ] **Step 5: Run backend compilation for changed package**

```bash
cd /Users/dev/autobytaste/taste-code
go test ./go/internal/webui -run TestDoesNotExist
```

Expected: package compiles and reports `testing: warning: no tests to run` or `ok ... [no tests to run]`.

- [ ] **Step 6: Commit backend/proto contract**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/webui/api_types.go go/internal/webui/grpc_services.go proto/tastecode/ui/v1/chat.proto clients/flutter/tastecode_ui/lib/src/generated/proto/tastecode/ui/v1/chat.pb.dart clients/flutter/tastecode_ui/lib/src/generated/proto/tastecode/ui/v1/chat.pbjson.dart clients/flutter/tastecode_ui/lib/src/generated/proto/tastecode/ui/v1/chat.pbenum.dart
git commit -m "feat: expose running chat active boundary"
```

If a listed generated file is unchanged or absent, remove it from `git add` and commit the files that changed.

---

### Task 2: Backend chat-state active boundary population and test

**Files:**
- Modify: `go/internal/webui/chat_history_handlers.go`
- Modify: `go/internal/webui/turn_ndjson_test.go`

- [ ] **Step 1: Write the failing backend test**

Append this test to `/Users/dev/autobytaste/taste-code/go/internal/webui/turn_ndjson_test.go`. Adjust only helper names if the file already has helpers for creating a server and decoding chat-state responses.

```go
func TestChatStateForRunningChatIncludesActiveTurnBoundary(t *testing.T) {
	workspaceRoot := t.TempDir()
	srv := NewHandler(Config{
		CWD: workspaceRoot,
		SubmitChat: func(ctx context.Context, req tui.BubbleREPLChatRequest, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			emit(tui.BubbleREPLStreamEvent{Text: "partial active text"})
			<-ctx.Done()
			return tui.BubbleREPLSubmitResult{}, ctx.Err()
		},
	})

	startReq := httptest.NewRequest(
		http.MethodPost,
		"/api/turn",
		strings.NewReader(`{"input":"hello","chatId":"running-chat","workspaceRoot":"`+workspaceRoot+`"}`),
	)
	startRec := httptest.NewRecorder()
	go srv.ServeHTTP(startRec, startReq)

	var body chatConversationResponse
	for attempt := 0; attempt < 50; attempt++ {
		time.Sleep(20 * time.Millisecond)
		stateReq := httptest.NewRequest(
			http.MethodGet,
			"/api/chat-state/running-chat?cwd="+url.QueryEscape(workspaceRoot),
			nil,
		)
		stateRec := httptest.NewRecorder()
		srv.ServeHTTP(stateRec, stateReq)
		if stateRec.Code != http.StatusOK {
			continue
		}
		body = chatConversationResponse{}
		if err := json.Unmarshal(stateRec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode chat state: %v: %s", err, stateRec.Body.String())
		}
		if body.Running && body.ActiveTurnStartSeq > 0 && body.ActiveTurnLastSeq >= body.ActiveTurnStartSeq {
			break
		}
	}

	if !body.Running {
		t.Fatalf("running = false, want true; body = %+v", body)
	}
	if body.LoadedThroughSeq <= 0 {
		t.Fatalf("loadedThroughSeq = %d, want positive", body.LoadedThroughSeq)
	}
	if body.ActiveTurnStartSeq <= 0 {
		t.Fatalf("activeTurnStartSeq = %d, want positive", body.ActiveTurnStartSeq)
	}
	if body.ActiveTurnLastSeq < body.ActiveTurnStartSeq {
		t.Fatalf("activeTurnLastSeq = %d, want >= activeTurnStartSeq %d", body.ActiveTurnLastSeq, body.ActiveTurnStartSeq)
	}
}
```

Add missing imports at the top of the file:

```go
import (
	"net/url"
	"time"
)
```

Keep the existing imports and let `gofmt` sort them.

- [ ] **Step 2: Run the test and verify it fails before implementation**

```bash
cd /Users/dev/autobytaste/taste-code
go test ./go/internal/webui -run TestChatStateForRunningChatIncludesActiveTurnBoundary -count=1
```

Expected before implementation: FAIL because `running`, `activeTurnStartSeq`, or `activeTurnLastSeq` is not populated.

- [ ] **Step 3: Add a helper that computes active-turn boundary metadata**

In `/Users/dev/autobytaste/taste-code/go/internal/webui/chat_history_handlers.go`, add this helper near other chat-state helper functions:

```go
type chatActiveTurnBoundary struct {
	Running bool
	StartSeq int64
	LastSeq  int64
}

func (s *Server) activeTurnBoundaryForChat(chatID string, workspaceRoot string) chatActiveTurnBoundary {
	if s == nil {
		return chatActiveTurnBoundary{}
	}
	key := turnContextKey(chatID, workspaceRoot)
	s.turnCancelMu.Lock()
	active, ok := s.activeTurns[key]
	s.turnCancelMu.Unlock()
	if !ok || active.Hub == nil || active.Hub.Closed() {
		return chatActiveTurnBoundary{}
	}
	lastSeq := int64(active.Hub.LastSeq())
	if lastSeq <= 0 {
		lastSeq = 1
	}
	return chatActiveTurnBoundary{
		Running: true,
		StartSeq: 1,
		LastSeq:  lastSeq,
	}
}
```

If active turn start sequence is already tracked elsewhere in `activeTurn`, use that value instead of `1`. The invariant is `StartSeq > 0` and `LastSeq >= StartSeq` for a running turn.

- [ ] **Step 4: Populate the chat-state response from the helper**

In the function that builds `chatConversationResponse` for `/api/chat-state/{chatId}`, add:

```go
boundary := s.activeTurnBoundaryForChat(chatID, workspaceRoot)
if boundary.Running {
	response.Running = true
	response.ActiveTurnStartSeq = boundary.StartSeq
	response.ActiveTurnLastSeq = boundary.LastSeq
	if response.LoadedThroughSeq < boundary.LastSeq {
		response.LoadedThroughSeq = boundary.LastSeq
	}
}
```

Use the local variable names from the existing function. The response variable may be named `body`, `result`, or `conversation`; assign the same fields on that variable.

- [ ] **Step 5: Format and run the backend test**

```bash
cd /Users/dev/autobytaste/taste-code
gofmt -w go/internal/webui/chat_history_handlers.go go/internal/webui/turn_ndjson_test.go
go test ./go/internal/webui -run TestChatStateForRunningChatIncludesActiveTurnBoundary -count=1
```

Expected: PASS.

- [ ] **Step 6: Run the full webui backend test package**

```bash
cd /Users/dev/autobytaste/taste-code
go test ./go/internal/webui
```

Expected: PASS.

- [ ] **Step 7: Commit backend boundary population**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/webui/chat_history_handlers.go go/internal/webui/turn_ndjson_test.go
git commit -m "test: cover running chat boundary state"
```

---

### Task 3: Flutter model parsing for active boundary metadata

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Write the failing Dart model test**

Append to `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('ProjectChatConversation carries running active-turn boundary metadata', () {
  final conversation = ProjectChatConversation(
    chatId: 'chat-1',
    sessionGroupId: 'chat-1',
    title: 'Chat',
    messages: const [],
    loadedThroughSeq: 7,
    running: true,
    activeTurnStartSeq: 5,
    activeTurnLastSeq: 7,
  );

  expect(conversation.running, isTrue);
  expect(conversation.activeTurnStartSeq, 5);
  expect(conversation.activeTurnLastSeq, 7);
  expect(conversation.hasUsableActiveTurnBoundary, isTrue);
});
```

- [ ] **Step 2: Run the failing test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'ProjectChatConversation carries running active-turn boundary metadata'
```

Expected before implementation: FAIL because constructor parameters/getters do not exist.

- [ ] **Step 3: Extend `ProjectChatConversation`**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart`, update the class constructor and fields:

```dart
class ProjectChatConversation {
  const ProjectChatConversation({
    required this.chatId,
    required this.sessionGroupId,
    required this.title,
    required this.messages,
    this.modelRoute = ChatModelRoute.empty,
    this.loadedThrough = '',
    this.loadedThroughSeq = 0,
    this.displayWindowFrom = 0,
    this.displayWindowTo = 0,
    this.totalMessages = 0,
    this.hasMoreBefore = false,
    this.running = false,
    this.activeTurnStartSeq = 0,
    this.activeTurnLastSeq = 0,
  });

  final String chatId;
  final String sessionGroupId;
  final String title;
  final List<ProjectChatMessage> messages;
  final ChatModelRoute modelRoute;
  final String loadedThrough;
  final int loadedThroughSeq;
  final int displayWindowFrom;
  final int displayWindowTo;
  final int totalMessages;
  final bool hasMoreBefore;
  final bool running;
  final int activeTurnStartSeq;
  final int activeTurnLastSeq;

  bool get hasUsableActiveTurnBoundary =>
      running && activeTurnStartSeq > 0 && activeTurnLastSeq >= activeTurnStartSeq;
}
```

If the class already has more fields or methods, merge only the new constructor defaults, fields, and getter into the existing class.

- [ ] **Step 4: Parse protobuf fields in the runtime API client**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`, inside `_conversationFromProto`, add these constructor arguments:

```dart
running: conversation.running,
activeTurnStartSeq: conversation.activeTurnStartSeq.toInt(),
activeTurnLastSeq: conversation.activeTurnLastSeq.toInt(),
```

The call should end like:

```dart
return ProjectChatConversation(
  chatId: conversation.chatId,
  sessionGroupId: conversation.sessionGroupId,
  title: chatHistoryDisplayTitle(conversation.title),
  messages: conversation.messages
      .map((message) => ProjectChatMessage(
            role: message.role,
            text: message.text,
            reasoningText: message.reasoning,
            elements: _conversationElementsFromJsonPayload(message.elementsJson),
            tools: _runtimeToolsFromJsonPayload(message.toolsJson),
            conversationDisplayMode: normalizeConversationDisplayMode(
              message.conversationDisplayMode,
            ),
            createdAt: _dateTime(message.createdAt),
            attachments: _chatAttachmentsFromJsonPayload(message.attachmentsJson),
            id: message.id,
            seq: message.seq.toInt(),
          ))
      .where((message) => message.hasDisplayContent)
      .toList(),
  modelRoute: _modelRouteFromProto(conversation.modelRoute),
  loadedThrough: conversation.loadedThrough,
  loadedThroughSeq: conversation.loadedThroughSeq.toInt(),
  displayWindowFrom: conversation.displayWindowFrom,
  displayWindowTo: conversation.displayWindowTo,
  totalMessages: conversation.totalMessages,
  hasMoreBefore: conversation.hasMoreBefore,
  running: conversation.running,
  activeTurnStartSeq: conversation.activeTurnStartSeq.toInt(),
  activeTurnLastSeq: conversation.activeTurnLastSeq.toInt(),
);
```

- [ ] **Step 5: Run Dart model tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/data/runtime_models_api.dart lib/src/data/runtime_api_client.dart test/runtime_models_test.dart
flutter test test/runtime_models_test.dart --plain-name 'ProjectChatConversation carries running active-turn boundary metadata'
```

Expected: PASS.

- [ ] **Step 6: Commit Flutter model parsing**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: parse running chat boundary metadata"
```

---

### Task 4: Pure Flutter reconciliation helper and tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart`
- Create: `clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart`

- [ ] **Step 1: Create focused failing tests**

Create `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart`:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('reconcileRunningChatHydration', () {
    test('suppresses overlapping assistant rows while preserving prior history', () {
      final priorUser = ChatMessage.user('before user')..seq = 1;
      final priorAssistant = ChatMessage.assistant('before assistant')..seq = 2;
      final activeUser = ChatMessage.user('current prompt')..seq = 3;
      final persistedPartialAssistant = ChatMessage.assistant(
        'partial active text',
        turnDone: false,
      )..seq = 4;
      final activeAssistant = ChatMessage.assistant(
        'live active text',
        turnDone: false,
      )..seq = 4;

      final messages = reconcileRunningChatHydration(
        hydratedMessages: [
          priorUser,
          priorAssistant,
          activeUser,
          persistedPartialAssistant,
        ],
        activeAssistant: activeAssistant,
        running: true,
        activeTurnStartSeq: 3,
        activeTurnLastSeq: 4,
      );

      expect(messages, [priorUser, priorAssistant, activeUser, activeAssistant]);
      expect(messages.where((message) => message.role == MessageRole.assistant),
          hasLength(2));
      expect(messages.map((message) => message.text), [
        'before user',
        'before assistant',
        'current prompt',
        'live active text',
      ]);
    });

    test('falls back to normal hydrated history when boundary is missing', () {
      final user = ChatMessage.user('prompt')..seq = 1;
      final persistedAssistant = ChatMessage.assistant('persisted partial')..seq = 2;
      final activeAssistant = ChatMessage.assistant('live partial', turnDone: false);

      final messages = reconcileRunningChatHydration(
        hydratedMessages: [user, persistedAssistant],
        activeAssistant: activeAssistant,
        running: true,
        activeTurnStartSeq: 0,
        activeTurnLastSeq: 0,
      );

      expect(messages, [user, persistedAssistant]);
    });

    test('creates one reconnecting active row when stream has not reattached', () {
      final user = ChatMessage.user('prompt')..seq = 1;
      final persistedPartialAssistant = ChatMessage.assistant(
        'persisted partial',
        turnDone: false,
      )..seq = 2;

      final messages = reconcileRunningChatHydration(
        hydratedMessages: [user, persistedPartialAssistant],
        activeAssistant: null,
        running: true,
        activeTurnStartSeq: 1,
        activeTurnLastSeq: 2,
      );

      expect(messages, hasLength(2));
      expect(messages.first, user);
      expect(messages.last.role, MessageRole.assistant);
      expect(messages.last.turnDone, isFalse);
      expect(messages.last.text.toLowerCase(), contains('reconnecting'));
    });

    test('stream reattach replaces reconnecting row with canonical live row', () {
      final user = ChatMessage.user('prompt')..seq = 1;
      final persistedPartialAssistant = ChatMessage.assistant(
        'persisted partial',
        turnDone: false,
      )..seq = 2;
      final liveAssistant = ChatMessage.assistant('live text', turnDone: false)..seq = 2;

      final messages = reconcileRunningChatHydration(
        hydratedMessages: [user, persistedPartialAssistant],
        activeAssistant: liveAssistant,
        running: true,
        activeTurnStartSeq: 1,
        activeTurnLastSeq: 2,
      );

      expect(messages, [user, liveAssistant]);
    });
  });
}
```

- [ ] **Step 2: Run tests and verify they fail before implementation**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_running_chat_hydration_test.dart
```

Expected before implementation: FAIL because `reconcileRunningChatHydration` does not exist.

- [ ] **Step 3: Add the reconciliation helper**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart`, add this helper near other top-level chat-history helpers:

```dart
@visibleForTesting
List<ChatMessage> reconcileRunningChatHydration({
  required Iterable<ChatMessage> hydratedMessages,
  required ChatMessage? activeAssistant,
  required bool running,
  required int activeTurnStartSeq,
  required int activeTurnLastSeq,
}) {
  final hydrated = hydratedMessages.toList(growable: false);
  final hasBoundary =
      running && activeTurnStartSeq > 0 && activeTurnLastSeq >= activeTurnStartSeq;
  if (!hasBoundary) {
    return List<ChatMessage>.from(hydrated);
  }

  final reconciled = <ChatMessage>[];
  for (final message in hydrated) {
    if (_hydratedMessageOverlapsActiveTurn(
      message,
      activeTurnStartSeq: activeTurnStartSeq,
      activeTurnLastSeq: activeTurnLastSeq,
    )) {
      continue;
    }
    reconciled.add(message);
  }

  final canonicalActive = activeAssistant ??
      ChatMessage.assistant(
        'Reconnecting to running turn…',
        turnDone: false,
      )..seq = activeTurnLastSeq;
  if (!reconciled.contains(canonicalActive)) {
    reconciled.add(canonicalActive);
  }
  return insertChatMessagesInDisplayOrder(reconciled);
}

bool _hydratedMessageOverlapsActiveTurn(
  ChatMessage message, {
  required int activeTurnStartSeq,
  required int activeTurnLastSeq,
}) {
  if (message.role != MessageRole.assistant) {
    return false;
  }
  final seq = message.seq;
  if (seq <= 0) {
    return false;
  }
  return seq >= activeTurnStartSeq && seq <= activeTurnLastSeq;
}
```

This intentionally suppresses only assistant rows. User prompts at the active boundary remain visible.

- [ ] **Step 4: Run the focused tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/data/runtime_chat_history.dart test/runtime_running_chat_hydration_test.dart
flutter test test/runtime_running_chat_hydration_test.dart
```

Expected: PASS.

- [ ] **Step 5: Run nearby Flutter model tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/chat_message_ordering_test.dart test/chat_performance_diagnostics_test.dart
```

Expected: PASS or only diagnostic count failures that Task 6 addresses.

- [ ] **Step 6: Commit pure reconciliation helper**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart
git commit -m "feat: reconcile running chat hydration"
```

---

### Task 5: Apply reconciliation during selected chat hydration and live stream reattach

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart`

- [ ] **Step 1: Add an integration-style hydration test for applying conversation metadata**

Extend `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart` with this test in the same group:

```dart
test('reconciles from ProjectChatConversation boundary fields', () {
  final activeAssistant = ChatMessage.assistant('live row', turnDone: false)..seq = 5;
  final chat = ChatConversation(id: 'chat-1', title: 'Chat')
    ..busy = true
    ..activeAssistant = activeAssistant;
  final conversation = ProjectChatConversation(
    chatId: 'chat-1',
    sessionGroupId: 'chat-1',
    title: 'Chat',
    loadedThroughSeq: 5,
    running: true,
    activeTurnStartSeq: 4,
    activeTurnLastSeq: 5,
    messages: [
      ProjectChatMessage(role: 'user', text: 'old user', seq: 1),
      ProjectChatMessage(role: 'assistant', text: 'old answer', seq: 2),
      ProjectChatMessage(role: 'user', text: 'new prompt', seq: 4),
      ProjectChatMessage(role: 'assistant', text: 'persisted partial', seq: 5),
    ],
  );

  final hydrated = projectConversationMessagesToChatMessages(conversation);
  chat.messages
    ..clear()
    ..addAll(reconcileRunningChatHydration(
      hydratedMessages: hydrated,
      activeAssistant: chat.activeAssistant,
      running: conversation.running,
      activeTurnStartSeq: conversation.activeTurnStartSeq,
      activeTurnLastSeq: conversation.activeTurnLastSeq,
    ));

  expect(chat.messages.map((message) => message.text), [
    'old user',
    'old answer',
    'new prompt',
    'live row',
  ]);
});
```

If `ProjectChatMessage` constructor or conversion helper names differ, use the existing conversion function from the hydration path and keep the same assertions.

- [ ] **Step 2: Run the test and verify current hydration path still needs wiring**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_running_chat_hydration_test.dart --plain-name 'reconciles from ProjectChatConversation boundary fields'
```

Expected: PASS for the pure helper path. The next steps wire this logic into app hydration.

- [ ] **Step 3: Apply reconciliation in selected chat hydration**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`, find the code that applies `ProjectChatConversation conversation` into a `ChatConversation chat` by clearing and adding hydrated messages. Change the assignment from direct add-all to:

```dart
final hydratedMessages = projectConversationMessagesToChatMessages(conversation);
final reconciledMessages = reconcileRunningChatHydration(
  hydratedMessages: hydratedMessages,
  activeAssistant: chat.activeAssistant,
  running: conversation.running,
  activeTurnStartSeq: conversation.activeTurnStartSeq,
  activeTurnLastSeq: conversation.activeTurnLastSeq,
);
chat.messages
  ..clear()
  ..addAll(reconciledMessages);
```

If the existing conversion helper is named differently, use the existing helper and keep the reconciliation call exactly at the seam between backend DTO and `chat.messages`.

- [ ] **Step 4: Preserve the canonical active assistant reference**

Immediately after updating `chat.messages`, ensure the active assistant is present and references the canonical row:

```dart
if (conversation.hasUsableActiveTurnBoundary) {
  final liveActive = chat.activeAssistant;
  if (liveActive != null && !chat.messages.contains(liveActive)) {
    chat.messages.add(liveActive);
    chat.messages
      ..clear()
      ..addAll(insertChatMessagesInDisplayOrder(chat.messages));
  }
  chat.busy = true;
  if (chat.status.trim().isEmpty || isTerminalConversationStatus(chat.status)) {
    chat.status = 'reconnecting to running turn';
  }
}
```

If `insertChatMessagesInDisplayOrder` only inserts one item rather than sorting a list, use the available list-ordering helper from `runtime_chat_message.dart`.

- [ ] **Step 5: Ensure stream reattach merges into `chat.activeAssistant`**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`, find the resume/reattach path that subscribes with `resume: true` and `afterSeq`. Before processing incoming text/tool events, ensure the active assistant exists and is in the message list:

```dart
ChatMessage ensureCanonicalActiveAssistant(ChatConversation chat, {int seq = 0}) {
  final existing = chat.activeAssistant;
  if (existing != null && !existing.turnDone) {
    if (!chat.messages.contains(existing)) {
      chat.messages.add(existing);
      chat.messages
        ..clear()
        ..addAll(insertChatMessagesInDisplayOrder(chat.messages));
    }
    return existing;
  }
  final assistant = ChatMessage.assistant(
    '',
    turnDone: false,
  )..seq = seq;
  chat.activeAssistant = assistant;
  chat.messages.add(assistant);
  chat.messages
    ..clear()
    ..addAll(insertChatMessagesInDisplayOrder(chat.messages));
  return assistant;
}
```

If an equivalent helper already exists, update that helper rather than adding a duplicate. Incoming stream events should append text/tools to this returned `ChatMessage`, not create a second assistant row.

- [ ] **Step 6: Run focused Flutter tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/app/taste_code_home_chat_history.dart lib/src/app/taste_code_home_turn_stream.dart test/runtime_running_chat_hydration_test.dart
flutter test test/runtime_running_chat_hydration_test.dart test/runtime_chat_display_live_integration_test.dart test/conversation_cheap_streaming_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit hydration/reattach wiring**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart
git commit -m "fix: hydrate running chats with one active row"
```

---

### Task 6: Diagnostics/widget expectations and no widget suppression logic

**Files:**
- Modify if needed: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
- Inspect only: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`

- [ ] **Step 1: Verify conversation widgets contain no boundary suppression logic**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
rg -n "activeTurnStartSeq|activeTurnLastSeq|reconcileRunningChatHydration|suppress.*active" clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart
```

Expected: no matches. If matches exist, move that logic back into `runtime_chat_history.dart` or app hydration seams.

- [ ] **Step 2: Run diagnostics tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS. If it fails only because message counts now use one canonical active row, update expected counts to the reconciled message count.

- [ ] **Step 3: Adjust diagnostics expectations only if needed**

If the failing assertion expects both a persisted partial assistant and a live active assistant, change it to expect one assistant row for the active turn. For example:

```dart
expect(snapshot.messageCount, 72);
expect(snapshot.visibleMessageCountEstimate, 40);
```

Do not change logging privacy assertions such as:

```dart
expect(snapshot.toLogFields().toString(), isNot(contains('secret')));
```

- [ ] **Step 4: Run diagnostics after any adjustment**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format test/chat_performance_diagnostics_test.dart
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit diagnostics/widget cleanup**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart
git commit -m "test: align diagnostics with canonical active row"
```

If neither file changed, skip this commit.

---

### Task 7: End-to-end validation

**Files:**
- No new files expected.

- [ ] **Step 1: Run backend validation**

```bash
cd /Users/dev/autobytaste/taste-code
go test ./go/internal/webui
```

Expected: PASS.

- [ ] **Step 2: Run focused Flutter validation**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_running_chat_hydration_test.dart test/runtime_models_test.dart test/chat_message_ordering_test.dart test/runtime_chat_display_live_integration_test.dart test/conversation_cheap_streaming_test.dart test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run static formatting checks**

```bash
cd /Users/dev/autobytaste/taste-code
gofmt -w go/internal/webui/api_types.go go/internal/webui/chat_history_handlers.go go/internal/webui/grpc_services.go go/internal/webui/turn_ndjson_test.go
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/data/runtime_models_api.dart lib/src/data/runtime_api_client.dart lib/src/data/runtime_chat_history.dart lib/src/app/taste_code_home_chat_history.dart lib/src/app/taste_code_home_turn_stream.dart test/runtime_models_test.dart test/runtime_running_chat_hydration_test.dart test/chat_performance_diagnostics_test.dart
```

Expected: no formatting errors.

- [ ] **Step 4: Inspect final diff for scope boundaries**

```bash
cd /Users/dev/autobytaste/taste-code
git diff --stat
git diff -- go/internal/webui clients/flutter/tastecode_ui/lib/src/data clients/flutter/tastecode_ui/lib/src/app clients/flutter/tastecode_ui/test proto/tastecode/ui/v1/chat.proto
```

Expected: changes are limited to backend chat-state boundary metadata, Flutter parsing/reconciliation/reattach wiring, tests, and generated proto artifacts.

- [ ] **Step 5: Commit final validation fixes if any**

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
git add go/internal/webui clients/flutter/tastecode_ui/lib/src/data clients/flutter/tastecode_ui/lib/src/app clients/flutter/tastecode_ui/test proto/tastecode/ui/v1/chat.proto clients/flutter/tastecode_ui/lib/src/generated/proto/tastecode/ui/v1
git commit -m "chore: validate running chat hydration"
```

If `git status --short` is clean, skip this commit.

---

## Self-review checklist

- Spec coverage:
  - Backend boundary contract: Tasks 1 and 2.
  - Flutter model parsing: Task 3.
  - RuntimeChatHistory reconciliation: Task 4.
  - Selected running chat hydration and delayed reattach: Task 5.
  - Widgets render reconciled model only: Task 6.
  - Tests for suppression, prior history preservation, fallback, reconnecting row, and stream merge: Tasks 2, 4, 5, and 7.
- Red-flag scan: plan uses concrete filenames, commands, field names, and code snippets without unresolved feature-name markers.
- Type consistency:
  - Backend JSON/proto fields use `running`, `activeTurnStartSeq`, `activeTurnLastSeq` / `running`, `active_turn_start_seq`, `active_turn_last_seq`.
  - Flutter fields use `running`, `activeTurnStartSeq`, `activeTurnLastSeq`, and `hasUsableActiveTurnBoundary`.
  - Reconciliation helper signature is consistent across tests and app wiring.
- Scope check: plan remains a single focused feature; it does not include turn-ID migration, broad UI redesign, or storage refactors.
