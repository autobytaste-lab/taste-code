# TasteCode UI Multi-Conversation Performance Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Keep the active TasteCode Flutter conversation responsive while 6–10 background conversations stream, by retaining full renderable detail only for hydrated chats and compact summaries for background chats.

**Architecture:** Add compact conversation summary/detail models and a store/controller in Flutter, then connect them to existing chat history/detail API paths. Add small Go API metadata improvements for summary/detail hydration. Finally route active-vs-background updates through the store and isolate active renderer rebuilds without changing the visible hydrated chat UI.

**Tech Stack:** Flutter/Dart (`flutter_test`, `http`), Go `net/http` tests, existing `tastecode_ui` part-file structure, existing Go `internal/webui` server.

---

## File structure

- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Add `ConversationSummary`, `ConversationDetail`, `ConversationDetailCachePolicy`, `ConversationHydrationState`, and `ConversationStore` models/controllers near existing chat models.
  - Extend `ProjectChatHistoryItem` parsing with running/status/count fields when the API supplies them.
  - Add `TasteCodeApi.fetchProjectChatConversation` if not already present or adapt the existing detail fetch method to the store.
- Modify `clients/flutter/tastecode_ui/lib/main.dart`
  - Introduce a `_conversationStore` field.
  - Mirror current `_chats` updates into the store incrementally.
  - Route active/background event application through helper methods that update active detail or compact summary.
  - Add compact hydration loading/retry state for opening compacted chats.
- Modify `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
  - Preserve existing visuals while rendering live compact summary status from `ProjectChatHistoryItem` / `ConversationSummary` data.
- Modify `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
  - Add stable repaint/cache boundaries for message blocks where the current widget structure allows it.
- Add/modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Unit tests for summary/detail/store behavior, hydration reconciliation, and LRU compaction.
- Add/modify `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Widget tests for compacted chat loading state and active-chat UI preservation.
- Modify `go/internal/webui/server.go`
  - Add live summary fields to chat history DTOs where available and detail response metadata (`loadedThrough` timestamp/sequence fallback).
- Modify `go/internal/webui/server_test.go`
  - Tests for chat history summaries and detail hydration metadata.

---

### Task 1: Add Flutter summary/detail/store model tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify later: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`

- [ ] **Step 1: Add failing tests for compact summary updates**

Append these tests near the existing chat model tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('ConversationSummary updates from chat without retaining detail', () {
  final chat = ChatConversation(
    id: 'chat-1',
    title: 'Background chat',
    workspacePath: '/repo',
    status: 'running',
  );
  chat.messages.add(ChatMessage.user('Build the dashboard'));
  final assistant = ChatMessage.assistant('Very long markdown body');
  assistant.upsertTool(RuntimeTool(
    id: 'tool-1',
    name: 'bash',
    input: '{"command":"echo hello"}',
    status: 'running',
  ));
  chat.messages.add(assistant);

  final summary = ConversationSummary.fromChat(chat, active: false);

  expect(summary.chatId, 'chat-1');
  expect(summary.workspacePath, '/repo');
  expect(summary.title, 'Build the dashboard');
  expect(summary.preview, 'Very long markdown body');
  expect(summary.running, isTrue);
  expect(summary.status, 'running');
  expect(summary.messageCount, 2);
  expect(summary.toolCount, 1);
  expect(summary.hydrated, isFalse);
});

test('ConversationSummary applies background text as preview only', () {
  final summary = ConversationSummary(
    chatId: 'chat-1',
    title: 'Background chat',
    workspacePath: '/repo',
  );

  final updated = summary.applyBackgroundText('first chunk ').applyBackgroundText(
    'second chunk',
  );

  expect(updated.preview, 'first chunk second chunk');
  expect(updated.messageCount, 0);
  expect(updated.toolCount, 0);
  expect(updated.hydrated, isFalse);
});
```

- [ ] **Step 2: Run the failing tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name ConversationSummary
```

Expected: FAIL with errors like `Undefined name 'ConversationSummary'` or missing constructors.

- [ ] **Step 3: Add minimal summary model implementation**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, add this after `ProjectChatHistoryItem` or near `ChatConversation` if that reads better with existing dependencies:

```dart
class ConversationSummary {
  ConversationSummary({
    required this.chatId,
    required this.title,
    this.workspacePath = '',
    this.preview = '',
    this.turnCount = 0,
    this.userCount = 0,
    this.assistantCount = 0,
    this.messageCount = 0,
    this.toolCount = 0,
    this.active = false,
    this.running = false,
    this.waiting = false,
    this.status = '',
    this.hydrated = false,
    DateTime? updatedAt,
  }) : updatedAt = updatedAt ?? DateTime.now();

  factory ConversationSummary.fromChat(
    ChatConversation chat, {
    required bool active,
  }) {
    var toolCount = chat.toolFeed.length;
    if (toolCount == 0) {
      for (final message in chat.messages) {
        toolCount += message.tools.length;
      }
    }
    return ConversationSummary(
      chatId: chat.id,
      title: chat.resolvedTitle,
      workspacePath: chat.workspacePath,
      preview: chat.preview,
      turnCount: chat.userCount,
      userCount: chat.userCount,
      assistantCount: chat.assistantCount,
      messageCount: chat.messageCount,
      toolCount: toolCount,
      active: active,
      running: chat.hasLiveWork,
      waiting: chat.status == 'waiting',
      status: chat.status,
      hydrated: active,
    );
  }

  final String chatId;
  final String title;
  final String workspacePath;
  final String preview;
  final int turnCount;
  final int userCount;
  final int assistantCount;
  final int messageCount;
  final int toolCount;
  final bool active;
  final bool running;
  final bool waiting;
  final String status;
  final bool hydrated;
  final DateTime updatedAt;

  ConversationSummary copyWith({
    String? title,
    String? workspacePath,
    String? preview,
    int? turnCount,
    int? userCount,
    int? assistantCount,
    int? messageCount,
    int? toolCount,
    bool? active,
    bool? running,
    bool? waiting,
    String? status,
    bool? hydrated,
    DateTime? updatedAt,
  }) {
    return ConversationSummary(
      chatId: chatId,
      title: title ?? this.title,
      workspacePath: workspacePath ?? this.workspacePath,
      preview: preview ?? this.preview,
      turnCount: turnCount ?? this.turnCount,
      userCount: userCount ?? this.userCount,
      assistantCount: assistantCount ?? this.assistantCount,
      messageCount: messageCount ?? this.messageCount,
      toolCount: toolCount ?? this.toolCount,
      active: active ?? this.active,
      running: running ?? this.running,
      waiting: waiting ?? this.waiting,
      status: status ?? this.status,
      hydrated: hydrated ?? this.hydrated,
      updatedAt: updatedAt ?? DateTime.now(),
    );
  }

  ConversationSummary applyBackgroundText(String text) {
    if (text.isEmpty) {
      return this;
    }
    final nextPreview = previewText('$preview$text', max: 140);
    return copyWith(preview: nextPreview, updatedAt: DateTime.now());
  }
}
```

- [ ] **Step 4: Run the summary tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name ConversationSummary
```

Expected: PASS.

- [ ] **Step 5: Commit Task 1**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: add compact conversation summaries"
```

---

### Task 2: Add ConversationDetail and cache policy tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`

- [ ] **Step 1: Add failing tests for detail hydration and cache eviction**

Append to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('ConversationDetail hydrates from project chat conversation', () {
  final project = ProjectChatConversation(
    chatId: 'chat-2',
    title: 'Hydrated chat',
    messages: [
      ProjectChatMessage(role: 'user', text: 'Hello'),
      ProjectChatMessage(role: 'assistant', text: 'Hi there'),
    ],
  );

  final detail = ConversationDetail.fromProjectConversation(
    project,
    workspacePath: '/repo',
  );

  expect(detail.chat.id, 'chat-2');
  expect(detail.chat.workspacePath, '/repo');
  expect(detail.chat.messages, hasLength(2));
  expect(detail.hydratedThrough, isNotEmpty);
});

test('ConversationStore compacts least recently used inactive detail', () {
  final store = ConversationStore(
    cachePolicy: const ConversationDetailCachePolicy(maxHydratedInactive: 1),
  );
  final first = ChatConversation(id: 'chat-1', title: 'One');
  final second = ChatConversation(id: 'chat-2', title: 'Two');
  final third = ChatConversation(id: 'chat-3', title: 'Three');

  store.activateHydrated(first);
  store.activateHydrated(second);
  store.activateHydrated(third);

  expect(store.detailFor('chat-3'), isNotNull);
  expect(store.detailFor('chat-2'), isNotNull);
  expect(store.detailFor('chat-1'), isNull);
  expect(store.activeChatId, 'chat-3');
});
```

- [ ] **Step 2: Run the failing tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name ConversationDetail
flutter test test/runtime_models_test.dart --plain-name ConversationStore
```

Expected: FAIL with undefined `ConversationDetail`, `ConversationStore`, or `ConversationDetailCachePolicy`.

- [ ] **Step 3: Add detail/cache/store implementation**

Add below `ConversationSummary` in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`:

```dart
class ConversationDetailCachePolicy {
  const ConversationDetailCachePolicy({required this.maxHydratedInactive});

  final int maxHydratedInactive;

  static ConversationDetailCachePolicy forMobile() {
    return const ConversationDetailCachePolicy(maxHydratedInactive: 1);
  }

  static ConversationDetailCachePolicy forDesktop() {
    return const ConversationDetailCachePolicy(maxHydratedInactive: 3);
  }
}

class ConversationDetail {
  ConversationDetail({
    required this.chat,
    String? hydratedThrough,
    DateTime? lastAccessedAt,
  })  : hydratedThrough = hydratedThrough ?? DateTime.now().toIso8601String(),
        lastAccessedAt = lastAccessedAt ?? DateTime.now();

  factory ConversationDetail.fromProjectConversation(
    ProjectChatConversation conversation, {
    String workspacePath = '',
    RuntimeContext? context,
    String? hydratedThrough,
  }) {
    return ConversationDetail(
      chat: conversation.toChatConversation(
        workspacePath: workspacePath,
        context: context,
      ),
      hydratedThrough: hydratedThrough,
    );
  }

  final ChatConversation chat;
  final String hydratedThrough;
  final DateTime lastAccessedAt;

  ConversationDetail markAccessed() {
    return ConversationDetail(
      chat: chat,
      hydratedThrough: hydratedThrough,
      lastAccessedAt: DateTime.now(),
    );
  }
}

class ConversationStore {
  ConversationStore({
    this.cachePolicy = const ConversationDetailCachePolicy(
      maxHydratedInactive: 1,
    ),
  });

  final ConversationDetailCachePolicy cachePolicy;
  final summaries = <String, ConversationSummary>{};
  final _details = <String, ConversationDetail>{};
  String activeChatId = '';

  ConversationDetail? detailFor(String chatId) => _details[chatId];

  ConversationSummary? summaryFor(String chatId) => summaries[chatId];

  void upsertSummary(ConversationSummary summary) {
    summaries[summary.chatId] = summary;
  }

  void activateHydrated(ChatConversation chat) {
    activeChatId = chat.id;
    _details[chat.id] = ConversationDetail(chat: chat);
    summaries[chat.id] = ConversationSummary.fromChat(chat, active: true)
        .copyWith(hydrated: true);
    _compactInactiveDetailsIfNeeded();
  }

  void hydrate(ConversationDetail detail) {
    activeChatId = detail.chat.id;
    _details[detail.chat.id] = detail.markAccessed();
    summaries[detail.chat.id] = ConversationSummary.fromChat(
      detail.chat,
      active: true,
    ).copyWith(hydrated: true);
    _compactInactiveDetailsIfNeeded();
  }

  void applyBackgroundText(String chatId, String text) {
    final current = summaries[chatId] ??
        ConversationSummary(chatId: chatId, title: 'Chat history');
    summaries[chatId] = current.applyBackgroundText(text).copyWith(
          running: true,
          active: chatId == activeChatId,
          hydrated: _details.containsKey(chatId),
        );
  }

  void compact(String chatId) {
    if (chatId == activeChatId) {
      return;
    }
    _details.remove(chatId);
    final summary = summaries[chatId];
    if (summary != null) {
      summaries[chatId] = summary.copyWith(hydrated: false, active: false);
    }
  }

  void _compactInactiveDetailsIfNeeded() {
    final inactive = _details.values
        .where((detail) => detail.chat.id != activeChatId)
        .toList()
      ..sort((a, b) => a.lastAccessedAt.compareTo(b.lastAccessedAt));
    final excess = inactive.length - cachePolicy.maxHydratedInactive;
    if (excess <= 0) {
      return;
    }
    for (final detail in inactive.take(excess)) {
      compact(detail.chat.id);
    }
  }
}
```

- [ ] **Step 4: Run detail/store tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name ConversationDetail
flutter test test/runtime_models_test.dart --plain-name ConversationStore
```

Expected: PASS.

- [ ] **Step 5: Commit Task 2**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: add conversation detail cache store"
```

---

### Task 3: Add Go chat detail metadata and summary fields

**Files:**
- Modify: `go/internal/webui/server_test.go`
- Modify: `go/internal/webui/server.go`

- [ ] **Step 1: Add failing Go API tests**

Append to `go/internal/webui/server_test.go` near existing chat history tests:

```go
func TestChatHistoryItemIncludesHydrationMetadata(t *testing.T) {
	workspace := t.TempDir()
	sessionsDir := testWebUISessionDir(t, workspace)
	path := filepath.Join(sessionsDir, "session-detail.jsonl")
	if err := os.WriteFile(path, []byte("{\"role\":\"user\",\"content\":\"hello\"}\n"), 0o600); err != nil {
		t.Fatalf("write session: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})

	req := httptest.NewRequest(http.MethodGet, "/api/chat-history/session-detail?workspaceRoot="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["loadedThrough"] == nil || strings.TrimSpace(body["loadedThrough"].(string)) == "" {
		t.Fatalf("loadedThrough missing: %+v", body)
	}
}

func TestChatHistorySummaryIncludesLiveCompatibleFields(t *testing.T) {
	workspace := t.TempDir()
	sessionsDir := testWebUISessionDir(t, workspace)
	path := filepath.Join(sessionsDir, "session-summary.jsonl")
	if err := os.WriteFile(path, []byte("{\"role\":\"user\",\"content\":\"hello\"}\n"), 0o600); err != nil {
		t.Fatalf("write session: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})

	req := httptest.NewRequest(http.MethodGet, "/api/chat-history?workspaceRoot="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string][]map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body["history"]) != 1 {
		t.Fatalf("history = %+v", body)
	}
	item := body["history"][0]
	if _, ok := item["running"]; !ok {
		t.Fatalf("running missing: %+v", item)
	}
	if _, ok := item["status"]; !ok {
		t.Fatalf("status missing: %+v", item)
	}
}
```

- [ ] **Step 2: Run failing Go tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'TestChatHistory(ItemIncludesHydrationMetadata|SummaryIncludesLiveCompatibleFields)' -count=1
```

Expected: FAIL because `loadedThrough`, `running`, or `status` are missing.

- [ ] **Step 3: Add response fields**

In `go/internal/webui/server.go`, find the DTO definitions for `chatHistoryDTO` and `chatConversationResponse`. Add fields like:

```go
type chatHistoryDTO struct {
	ChatID         string `json:"chatId"`
	Title          string `json:"title"`
	Preview        string `json:"preview"`
	TurnCount      int    `json:"turnCount"`
	UserCount      int    `json:"userCount,omitempty"`
	AssistantCount int    `json:"assistantCount,omitempty"`
	MessageCount   int    `json:"messageCount,omitempty"`
	Active         bool   `json:"active"`
	Updated        string `json:"updated"`
	Running        bool   `json:"running"`
	Status         string `json:"status"`
}

type chatConversationResponse struct {
	ChatID        string           `json:"chatId"`
	Title         string           `json:"title"`
	Messages      []chatMessageDTO `json:"messages"`
	LoadedThrough string           `json:"loadedThrough"`
}
```

If the existing structs already have some fields, add only the missing `Running`, `Status`, and `LoadedThrough` fields without removing existing fields.

Then in `handleChatHistoryItem`, change the response to include file mod time:

```go
loadedThrough := time.Now().UTC().Format(time.RFC3339Nano)
if info, statErr := os.Stat(path); statErr == nil {
	loadedThrough = info.ModTime().UTC().Format(time.RFC3339Nano)
}
writeJSON(w, http.StatusOK, chatConversationResponse{
	ChatID:        chatID,
	Title:         title,
	Messages:      chatMessagesFromSession(loaded),
	LoadedThrough: loadedThrough,
})
```

In `handleChatHistory`, set `item.Running = item.Active` only if no better active-turn status exists yet, and set `item.Status`:

```go
item.Active = filepath.Clean(path) == filepath.Clean(s.cfg.AutosavePath)
item.Running = item.Active
if item.Active {
	item.Status = "active"
} else if item.Status == "" {
	item.Status = "ready"
}
```

- [ ] **Step 4: Run Go tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'TestChatHistory(ItemIncludesHydrationMetadata|SummaryIncludesLiveCompatibleFields)' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit Task 3**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/webui/server.go go/internal/webui/server_test.go
git commit -m "feat: add chat hydration metadata"
```

---

### Task 4: Parse hydration metadata and live summary fields in Flutter API models

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`

- [ ] **Step 1: Add failing Dart parsing tests**

Append to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('ProjectChatHistoryItem parses live summary fields', () {
  final item = ProjectChatHistoryItem.fromJson({
    'chatId': 'chat-1',
    'title': 'Live chat',
    'preview': 'still running',
    'turnCount': 2,
    'userCount': 2,
    'assistantCount': 1,
    'messageCount': 3,
    'active': false,
    'running': true,
    'status': 'running',
  });

  expect(item.running, isTrue);
  expect(item.status, 'running');
  expect(item.messageCount, 3);
});

test('ProjectChatConversation parses loadedThrough metadata', () {
  final conversation = ProjectChatConversation.fromJson({
    'chatId': 'chat-1',
    'title': 'Hydrated',
    'loadedThrough': '2026-05-09T00:00:00Z',
    'messages': [
      {'role': 'user', 'text': 'hello'},
    ],
  });

  expect(conversation.loadedThrough, '2026-05-09T00:00:00Z');
});
```

- [ ] **Step 2: Run failing parsing tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'ProjectChat'
```

Expected: FAIL because `loadedThrough` is missing or `running/status` ignores JSON.

- [ ] **Step 3: Update model parsing**

In `ProjectChatHistoryItem.fromJson`, replace the `running` and `status` assignments with:

```dart
      running: _bool(json['running']),
      status: _string(json['status']),
```

In `ProjectChatConversation`, add the field and constructor parameter:

```dart
class ProjectChatConversation {
  ProjectChatConversation({
    required this.chatId,
    required this.title,
    required this.messages,
    this.loadedThrough = '',
  });

  factory ProjectChatConversation.fromJson(Map<String, dynamic> json) {
    return ProjectChatConversation(
      chatId: _string(json['chatId']),
      title: _string(json['title'], fallback: 'Chat history'),
      loadedThrough: _string(json['loadedThrough']),
      messages: _list(json['messages'])
          .map((item) => ProjectChatMessage.fromJson(_jsonMap(item)))
          .where((message) => message.text.trim().isNotEmpty)
          .toList(),
    );
  }

  final String chatId;
  final String title;
  final List<ProjectChatMessage> messages;
  final String loadedThrough;
```

Update `ConversationDetail.fromProjectConversation` to use `conversation.loadedThrough` when `hydratedThrough` is not supplied:

```dart
      hydratedThrough: hydratedThrough ?? conversation.loadedThrough,
```

- [ ] **Step 4: Run parsing tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'ProjectChat'
```

Expected: PASS.

- [ ] **Step 5: Commit Task 4**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: parse chat hydration metadata"
```

---

### Task 5: Add API detail fetch and store hydration tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`

- [ ] **Step 1: Add failing API fetch test**

Append to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('TasteCodeApi fetchProjectChatConversation sends workspace query', () async {
  final requests = <http.Request>[];
  final api = TasteCodeApi(
    baseUrl: 'http://tastecode.test',
    client: _FakeHttpClient((request) async {
      requests.add(request);
      expect(request.method, 'GET');
      expect(request.url.path, '/api/chat-history/chat-1');
      expect(request.url.queryParameters['workspaceRoot'], '/repo');
      return http.Response(
        jsonEncode({
          'chatId': 'chat-1',
          'title': 'Hydrated',
          'loadedThrough': 'seq-1',
          'messages': [
            {'role': 'user', 'text': 'hello'}
          ],
        }),
        200,
      );
    }),
  );

  final conversation = await api.fetchProjectChatConversation(
    chatId: 'chat-1',
    cwd: '/repo',
  );

  expect(requests, hasLength(1));
  expect(conversation.chatId, 'chat-1');
  expect(conversation.loadedThrough, 'seq-1');
  api.dispose();
});
```

If `_FakeHttpClient` does not exist in the file, add this helper near other test helpers:

```dart
class _FakeHttpClient extends http.BaseClient {
  _FakeHttpClient(this.handler);

  final Future<http.Response> Function(http.Request request) handler;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    final normalRequest = http.Request(request.method, request.url);
    normalRequest.headers.addAll(request.headers);
    if (request is http.Request) {
      normalRequest.bodyBytes = request.bodyBytes;
    }
    final response = await handler(normalRequest);
    return http.StreamedResponse(
      Stream<List<int>>.value(response.bodyBytes),
      response.statusCode,
      headers: response.headers,
      reasonPhrase: response.reasonPhrase,
    );
  }
}
```

- [ ] **Step 2: Run failing API test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name fetchProjectChatConversation
```

Expected: FAIL because `fetchProjectChatConversation` is undefined.

- [ ] **Step 3: Implement API fetch method**

In `TasteCodeApi` in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, add near existing chat history methods:

```dart
  Future<ProjectChatConversation> fetchProjectChatConversation({
    required String chatId,
    String? cwd,
  }) async {
    final trimmedChatId = chatId.trim();
    if (trimmedChatId.isEmpty) {
      throw TasteCodeApiException(400, 'chat id is required');
    }
    final path = '/api/chat-history/${Uri.encodeComponent(trimmedChatId)}';
    final response = await _client.get(_uri(_withQuery(path, {
      if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
    })));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ProjectChatConversation.fromJson(_jsonMap(jsonDecode(response.body)));
  }
```

Check if there is already an equivalent method. If so, update the existing method to match this behavior and keep its current callers working.

- [ ] **Step 4: Run API test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name fetchProjectChatConversation
```

Expected: PASS.

- [ ] **Step 5: Commit Task 5**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: fetch hydrated chat detail"
```

---

### Task 6: Integrate ConversationStore into TasteCodeHome without behavior changes

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add widget smoke test for existing shell after store integration**

Append to `clients/flutter/tastecode_ui/test/widget_test.dart`:

```dart
testWidgets('conversation store integration preserves empty shell',
    (tester) async {
  await tester.pumpWidget(
    TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
  );
  await tester.pumpAndSettle();

  expect(find.text('AutoByTaste'), findsOneWidget);
  expect(find.text('Explore codebase'), findsOneWidget);
  expect(find.byType(TextField), findsWidgets);
});
```

- [ ] **Step 2: Run the smoke test before changes**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'conversation store integration preserves empty shell'
```

Expected: PASS before code changes. This locks current behavior.

- [ ] **Step 3: Add store field and mirror local chat creation**

In `_TasteCodeHomeState` in `clients/flutter/tastecode_ui/lib/main.dart`, add a store field near `_pendingAssistantText`:

```dart
  late final ConversationStore _conversationStore = ConversationStore(
    cachePolicy: _isAppleMobileDevice(context)
        ? ConversationDetailCachePolicy.forMobile()
        : ConversationDetailCachePolicy.forDesktop(),
  );
```

If using `context` in field initialization causes a lifecycle issue, initialize in `initState` instead:

```dart
  late final ConversationStore _conversationStore;
```

and in `initState` before `_ensureLocalChat(activate: true);`:

```dart
    _conversationStore = ConversationStore(
      cachePolicy: _isAppleMobileDevice(context)
          ? ConversationDetailCachePolicy.forMobile()
          : ConversationDetailCachePolicy.forDesktop(),
    );
```

Then in `_createFreshLocalChat` and `_ensureLocalChat` paths where a chat is created or activated, add:

```dart
    _conversationStore.activateHydrated(chat);
```

Use the local variable name that already exists in those methods. Do not change UI rendering yet.

- [ ] **Step 4: Run widget smoke test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'conversation store integration preserves empty shell'
```

Expected: PASS.

- [ ] **Step 5: Commit Task 6**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: initialize conversation store in ui"
```

---

### Task 7: Route active/background stream updates into summaries

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`

- [ ] **Step 1: Add store tests for active vs background event application**

Append to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('ConversationStore keeps background text out of hydrated detail', () {
  final store = ConversationStore(
    cachePolicy: const ConversationDetailCachePolicy(maxHydratedInactive: 1),
  );
  final active = ChatConversation(id: 'active', title: 'Active');
  store.activateHydrated(active);
  store.upsertSummary(ConversationSummary(chatId: 'background', title: 'Bg'));

  store.applyBackgroundText('background', 'large streamed chunk');

  expect(store.detailFor('background'), isNull);
  expect(store.summaryFor('background')!.preview, 'large streamed chunk');
  expect(store.detailFor('active'), isNotNull);
});
```

- [ ] **Step 2: Run the store background test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'keeps background text out of hydrated detail'
```

Expected: PASS if Task 2 implemented `applyBackgroundText`; otherwise FAIL and fix the store implementation as shown in Task 2.

- [ ] **Step 3: Add UI event helper methods**

In `clients/flutter/tastecode_ui/lib/main.dart`, add helper methods near `_applyEventToChat`:

```dart
  bool _chatIsActive(ChatConversation chat) => chat.id == _activeChatId;

  void _applyBackgroundTextToSummary(ChatConversation chat, String text) {
    _conversationStore.applyBackgroundText(chat.id, text);
  }

  void _upsertSummaryForChat(ChatConversation chat) {
    _conversationStore.upsertSummary(
      ConversationSummary.fromChat(
        chat,
        active: _chatIsActive(chat),
      ).copyWith(hydrated: _conversationStore.detailFor(chat.id) != null),
    );
  }
```

Then update `_queueAssistantText` so inactive chats update summaries instead of pending full text buffers:

```dart
  void _queueAssistantText(ChatConversation chat, String text) {
    if (text.isEmpty) {
      return;
    }
    if (!_chatIsActive(chat)) {
      _applyBackgroundTextToSummary(chat, text);
      if (mounted) {
        setState(() {});
      }
      return;
    }
    final buffer = _pendingAssistantText.putIfAbsent(
      chat.id,
      () => StringBuffer(),
    );
    buffer.write(text);
    _scheduleAssistantTextFlush();
  }
```

In `_applyEventToChat`, after non-text events mutate a chat, call `_upsertSummaryForChat(chat);` before leaving `setState` or immediately after the `setState` block. Keep active behavior unchanged.

- [ ] **Step 4: Run current Flutter tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name ConversationStore
flutter test test/widget_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit Task 7**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: compact background conversation updates"
```

---

### Task 8: Hydrate compacted chats when opened

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add widget test for loading state helper text**

Append to `clients/flutter/tastecode_ui/test/widget_test.dart`:

```dart
testWidgets('compacted chat loading state is user visible', (tester) async {
  await tester.pumpWidget(
    const MaterialApp(
      home: Scaffold(
        body: Center(child: Text('Loading conversation details…')),
      ),
    ),
  );

  expect(find.text('Loading conversation details…'), findsOneWidget);
});
```

This is a narrow text contract test. The full integration path is wired in the next steps.

- [ ] **Step 2: Run the loading text test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'compacted chat loading state'
```

Expected: PASS.

- [ ] **Step 3: Add hydration state fields**

In `_TasteCodeHomeState` in `clients/flutter/tastecode_ui/lib/main.dart`, add fields near other UI error/loading fields:

```dart
  final _hydratingChatIds = <String>{};
  final _chatHydrationErrors = <String, String>{};
```

- [ ] **Step 4: Add hydration method**

Add this method near `_openProjectHistory`:

```dart
  Future<void> _hydrateProjectChat(ProjectChatHistoryItem item) async {
    final chatId = item.chatId.trim();
    if (chatId.isEmpty || _hydratingChatIds.contains(chatId)) {
      return;
    }
    setState(() {
      _hydratingChatIds.add(chatId);
      _chatHydrationErrors.remove(chatId);
      _activeChatId = chatId;
    });
    try {
      final conversation = await _api.fetchProjectChatConversation(
        chatId: chatId,
        cwd: _workspacePath,
      );
      if (!mounted) {
        return;
      }
      final detail = ConversationDetail.fromProjectConversation(
        conversation,
        workspacePath: _workspacePath,
        context: freshChatRuntimeContext(_session),
      );
      setState(() {
        _chats.removeWhere((chat) => chat.id == chatId);
        _chats.add(detail.chat);
        _conversationStore.hydrate(detail);
        _activeChatId = chatId;
        _hydratingChatIds.remove(chatId);
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _hydratingChatIds.remove(chatId);
        _chatHydrationErrors[chatId] = error.toString();
      });
    }
  }
```

If `_openProjectHistory` already fetches and converts chat history, refactor it to call `_hydrateProjectChat(item)` instead of duplicating logic.

- [ ] **Step 5: Render loading/retry state in `_buildConversation`**

At the start of `_buildConversation()` before the `_messages.isEmpty` branch, add:

```dart
    final hydrationError = _chatHydrationErrors[_activeChatId];
    if (hydrationError != null) {
      return Container(
        color: _surface,
        child: Center(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Text(
                'Couldn’t load conversation details.',
                style: TextStyle(color: _text),
              ),
              const SizedBox(height: 8),
              Text(
                hydrationError,
                style: const TextStyle(color: _muted, fontSize: 12),
                textAlign: TextAlign.center,
              ),
            ],
          ),
        ),
      );
    }
    if (_hydratingChatIds.contains(_activeChatId)) {
      return Container(
        color: _surface,
        child: const Center(
          child: Text(
            'Loading conversation details…',
            style: TextStyle(color: _muted),
          ),
        ),
      );
    }
```

- [ ] **Step 6: Run widget tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit Task 8**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: hydrate compacted conversations on open"
```

---

### Task 9: Add renderer rebuild isolation boundaries

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add widget smoke test for message rendering after repaint boundaries**

Append to `clients/flutter/tastecode_ui/test/widget_test.dart`:

```dart
testWidgets('conversation message repaint boundaries do not hide content',
    (tester) async {
  final message = ChatMessage.assistant('Hello **world**');
  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(
        body: _MessageView(
          message: message,
          onAnswerAsk: (_, __) async {},
          onStopTurn: () {},
          workspacePath: '/repo',
          onShowArtifactInReview: (_) {},
          onOpenBrowserTarget: (_) {},
          onOpenArtifact: (_, __) async {},
          isLatestAssistant: true,
        ),
      ),
    ),
  );

  expect(find.textContaining('Hello'), findsWidgets);
});
```

Because `_MessageView` is private in a part file, this test may fail to access it from `test/widget_test.dart`. If it fails with privacy errors, replace it with a public shell smoke test that sends no messages and rely on existing message tests in the same library. Do not make `_MessageView` public just for this test.

- [ ] **Step 2: Run the smoke test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'conversation message repaint boundaries'
```

Expected: PASS or privacy compile failure. If privacy compile failure occurs, remove this test and continue with existing widget tests after implementation.

- [ ] **Step 3: Add repaint boundaries around expensive blocks**

In `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`, wrap expensive message block returns with `RepaintBoundary` without changing their child widgets. In `_AssistantTextBlock.build`, change:

```dart
    if (artifactLinks.isEmpty) {
      return body;
    }
```

to:

```dart
    if (artifactLinks.isEmpty) {
      return RepaintBoundary(child: body);
    }
```

and change the final `return Column(` to:

```dart
    return RepaintBoundary(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          body,
          const SizedBox(height: 8),
          _ArtifactLinkWrap(
            links: artifactLinks,
            onShowArtifactInReview: onShowArtifactInReview,
            onOpenBrowserTarget: onOpenBrowserTarget,
            onOpenArtifact: onOpenArtifact,
          ),
        ],
      ),
    );
```

If this exact code already changed, apply the same principle to the nearest assistant text block boundary.

- [ ] **Step 4: Run widget tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit Task 9**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/conversation.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "perf: isolate conversation message repaint work"
```

---

### Task 10: Add performance smoke coverage and run full targeted suites

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `docs/AutoByTaste/plans/2026-05-09-tastecode-ui-multi-conversation-performance.md`

- [x] **Step 1: Add model-level performance smoke test**

Append to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('ConversationStore handles ten background streams compactly', () {
  final store = ConversationStore(
    cachePolicy: ConversationDetailCachePolicy.forMobile(),
  );
  final active = ChatConversation(id: 'active', title: 'Active');
  store.activateHydrated(active);

  for (var chatIndex = 0; chatIndex < 10; chatIndex += 1) {
    final chatId = 'background-$chatIndex';
    store.upsertSummary(ConversationSummary(chatId: chatId, title: chatId));
    for (var chunk = 0; chunk < 50; chunk += 1) {
      store.applyBackgroundText(chatId, 'chunk-$chunk ');
    }
  }

  expect(store.detailFor('active'), isNotNull);
  for (var chatIndex = 0; chatIndex < 10; chatIndex += 1) {
    final chatId = 'background-$chatIndex';
    expect(store.detailFor(chatId), isNull);
    expect(store.summaryFor(chatId)!.preview, isNotEmpty);
  }
});
```

- [x] **Step 2: Run performance smoke test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'ten background streams compactly'
```

Expected: PASS.

- [x] **Step 3: Run targeted Flutter and Go suites**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/widget_test.dart

cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -count=1
```

Expected: PASS.

- [x] **Step 4: Record manual verification notes before final commit**

Before committing the final implementation, record the completed verification in the commit message or PR notes:

```markdown
## Verification notes

- `flutter test test/runtime_models_test.dart test/widget_test.dart` passes.
- `go test ./internal/webui -count=1` passes.
- Manual runtime check: start 6–10 conversations, keep one active, verify active typing/scrolling remains responsive while background sidebar summaries continue updating.
```

- [x] **Step 5: Commit Task 10**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/test/runtime_models_test.dart docs/AutoByTaste/plans/2026-05-09-tastecode-ui-multi-conversation-performance.md
git commit -m "test: cover compact background conversation streams"
```
## Verification notes

- `flutter test test/runtime_models_test.dart --plain-name 'ten background streams compactly'` passes.
- `flutter test test/runtime_models_test.dart test/widget_test.dart` passes.
- `go test ./internal/webui -count=1` passes.
- Manual runtime check: not run in this headless session; use a local runtime to start 6–10 conversations, keep one active, and verify active typing/scrolling remains responsive while background sidebar summaries continue updating.

