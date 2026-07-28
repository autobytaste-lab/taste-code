# Paged Running Background Chat Activity Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build backend and Flutter support for loading running assistant/tool activity as newest-first 8-message windows with cursor-based older-page retrieval.

**Architecture:** The Go web UI API will expose active turn activity as a paged stream attached to a stable chat/turn id, while preserving the existing chat history and display-state endpoints. Flutter will parse paging metadata into focused runtime models, merge older pages into active assistant activity with stable-id dedupe, and add a small paged activity UI/controller boundary for upward-scroll loading and retry.

**Tech Stack:** Go `net/http` web UI handlers and tests; Flutter/Dart runtime models, HTTP API client, conversation components, and `flutter_test` widget/model tests.

---

## Scope Check

This plan covers one coherent feature: paged loading for running background assistant activity. It touches backend display-state/activity projection, Flutter client/model/state parsing, UI activity pagination, and tests. It does not redesign completed chat history, provider execution, global virtualization, or styling beyond a minimal retry/loading affordance.

## File Structure

Backend files:

- Modify: `go/internal/webui/api_types.go`
  - Add DTOs for activity paging metadata and older-page responses.
- Modify: `go/internal/webui/chat_display_state.go`
  - Add page-size constants and active-turn activity paging helpers.
  - Include newest 8 activity messages plus metadata in `activeTurn`.
- Modify: `go/internal/webui/chat_history_handlers.go`
  - Add an HTTP handler for older active-turn activity pages.
- Modify: `go/internal/webui/routes.go`
  - Register the older-page endpoint before Flutter fallback.
- Test: `go/internal/webui/chat_display_state_test.go`
  - Add backend unit tests for newest-window paging, cursor exhaustion, order, and duplicate-free older pages.
- Test: `go/internal/webui/server_test.go` or new `go/internal/webui/chat_activity_paging_handlers_test.go`
  - Add route/handler tests for client-safe error responses.

Flutter files:

- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_display_state.dart`
  - Add `PagedActivityWindow`, `PagedActivityPage`, parse metadata, convert active turn to `ChatMessage` with paging state.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`
  - Add optional paged activity state to `ChatMessage` and helpers to prepend/dedupe activity elements.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`
  - Add `fetchOlderChatActivityPage` to `RuntimeChatApiClient` and HTTP implementation.
  - For gRPC transport, delegate this method to HTTP as display state already does.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Add state method to request older activity for a running response and merge into the active chat.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart`
  - Render paging controls/loading/retry at the top of a paged running activity stream.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
  - Thread older-page request callback into activity rendering.
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add parsing and merge tests.
- Test: `clients/flutter/tastecode_ui/test/runtime_api_client_test.dart`
  - Add HTTP path/query and error-shape tests.
- Test: `clients/flutter/tastecode_ui/test/paged_running_activity_widget_test.dart`
  - Add focused widget tests for one-request-at-a-time, retry display, and no forced autoscroll while reading older activity.

---

### Task 1: Backend DTOs and Paging Helper Tests

**Files:**
- Modify: `go/internal/webui/api_types.go`
- Modify: `go/internal/webui/chat_display_state.go`
- Test: `go/internal/webui/chat_display_state_test.go`

- [ ] **Step 1: Write failing backend tests for active-turn paging helpers**

Add these tests to `go/internal/webui/chat_display_state_test.go`:

```go
func TestActiveTurnActivityWindowNewestEightOldestToNewest(t *testing.T) {
	events := make([]streamEvent, 0, 12)
	for i := 1; i <= 12; i++ {
		events = append(events, streamEvent{
			Seq:  int64(i),
			Type: "status",
			Status: fmt.Sprintf("step-%02d", i),
		})
	}

	window := activeTurnActivityWindow(events, defaultActiveTurnActivityPageSize)

	if len(window.Items) != 8 {
		t.Fatalf("len(window.Items) = %d, want 8", len(window.Items))
	}
	if window.Items[0].Seq != 5 || window.Items[7].Seq != 12 {
		t.Fatalf("seqs = %d..%d, want 5..12", window.Items[0].Seq, window.Items[7].Seq)
	}
	if !window.HasOlderActivity {
		t.Fatal("HasOlderActivity = false, want true")
	}
	if window.OlderActivityCursor != "before:5" {
		t.Fatalf("OlderActivityCursor = %q, want before:5", window.OlderActivityCursor)
	}
}

func TestActiveTurnOlderActivityPageReturnsPreviousEight(t *testing.T) {
	events := make([]streamEvent, 0, 20)
	for i := 1; i <= 20; i++ {
		events = append(events, streamEvent{Seq: int64(i), Type: "status", Status: fmt.Sprintf("step-%02d", i)})
	}

	page, err := activeTurnOlderActivityPage(events, "before:13", defaultActiveTurnActivityPageSize)
	if err != nil {
		t.Fatalf("activeTurnOlderActivityPage returned error: %v", err)
	}

	if len(page.Items) != 8 {
		t.Fatalf("len(page.Items) = %d, want 8", len(page.Items))
	}
	if page.Items[0].Seq != 5 || page.Items[7].Seq != 12 {
		t.Fatalf("seqs = %d..%d, want 5..12", page.Items[0].Seq, page.Items[7].Seq)
	}
	if !page.HasOlderActivity || page.OlderActivityCursor != "before:5" {
		t.Fatalf("metadata = hasOlder:%v cursor:%q, want true before:5", page.HasOlderActivity, page.OlderActivityCursor)
	}
}

func TestActiveTurnOlderActivityPageExhaustsCursor(t *testing.T) {
	events := make([]streamEvent, 0, 6)
	for i := 1; i <= 6; i++ {
		events = append(events, streamEvent{Seq: int64(i), Type: "status", Status: fmt.Sprintf("step-%02d", i)})
	}

	page, err := activeTurnOlderActivityPage(events, "before:6", defaultActiveTurnActivityPageSize)
	if err != nil {
		t.Fatalf("activeTurnOlderActivityPage returned error: %v", err)
	}

	if len(page.Items) != 5 {
		t.Fatalf("len(page.Items) = %d, want 5", len(page.Items))
	}
	if page.Items[0].Seq != 1 || page.Items[4].Seq != 5 {
		t.Fatalf("seqs = %d..%d, want 1..5", page.Items[0].Seq, page.Items[4].Seq)
	}
	if page.HasOlderActivity || page.OlderActivityCursor != "" {
		t.Fatalf("metadata = hasOlder:%v cursor:%q, want false empty", page.HasOlderActivity, page.OlderActivityCursor)
	}
}
```

If `fmt` is not imported in that test file, add it to the import block.

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./go/internal/webui -run 'TestActiveTurn(ActivityWindow|OlderActivityPage)' -count=1
```

Expected: FAIL with undefined symbols such as `activeTurnActivityWindow`, `defaultActiveTurnActivityPageSize`, or missing DTO fields.

- [ ] **Step 3: Add DTOs and helper implementation**

In `go/internal/webui/api_types.go`, add these DTOs near `chatMessageDTO`:

```go
type chatActivityPagingDTO struct {
	HasOlderActivity   bool   `json:"hasOlderActivity"`
	OlderActivityCursor string `json:"olderActivityCursor,omitempty"`
	ActivityPageSize    int    `json:"activityPageSize"`
}

type chatActivityPageResponse struct {
	ChatID              string           `json:"chatId"`
	TurnID              uint64           `json:"turnId,omitempty"`
	Items               []chatMessageDTO `json:"items"`
	HasOlderActivity    bool             `json:"hasOlderActivity"`
	OlderActivityCursor string           `json:"olderActivityCursor,omitempty"`
	ActivityPageSize    int              `json:"activityPageSize"`
	Error               string           `json:"error,omitempty"`
}
```

In `go/internal/webui/chat_display_state.go`, extend `chatDisplayTurnState`:

```go
	Activity             []chatMessageDTO       `json:"activity,omitempty"`
	ActivityPaging       *chatActivityPagingDTO `json:"activityPaging,omitempty"`
```

Add constants and helpers below the existing display constants:

```go
const defaultActiveTurnActivityPageSize = 8

func activeTurnActivityWindow(events []streamEvent, limit int) chatActivityPageResponse {
	activity := chatActivityMessagesFromEvents(events)
	return activityPageBeforeSeq(activity, 0, limit)
}

func activeTurnOlderActivityPage(events []streamEvent, cursor string, limit int) (chatActivityPageResponse, error) {
	beforeSeq, err := parseActivityCursor(cursor)
	if err != nil {
		return chatActivityPageResponse{Items: []chatMessageDTO{}, ActivityPageSize: normalizeActivityPageSize(limit)}, err
	}
	activity := chatActivityMessagesFromEvents(events)
	return activityPageBeforeSeq(activity, beforeSeq, limit), nil
}

func normalizeActivityPageSize(limit int) int {
	if limit <= 0 {
		return defaultActiveTurnActivityPageSize
	}
	return limit
}

func parseActivityCursor(cursor string) (int64, error) {
	trimmed := strings.TrimSpace(cursor)
	if !strings.HasPrefix(trimmed, "before:") {
		return 0, fmt.Errorf("invalid activity cursor")
	}
	seq, err := strconv.ParseInt(strings.TrimPrefix(trimmed, "before:"), 10, 64)
	if err != nil || seq <= 0 {
		return 0, fmt.Errorf("invalid activity cursor")
	}
	return seq, nil
}

func activityCursorBefore(seq int64) string {
	if seq <= 0 {
		return ""
	}
	return fmt.Sprintf("before:%d", seq)
}

func activityPageBeforeSeq(activity []chatMessageDTO, beforeSeq int64, limit int) chatActivityPageResponse {
	limit = normalizeActivityPageSize(limit)
	end := len(activity)
	if beforeSeq > 0 {
		end = 0
		for i, item := range activity {
			if item.Seq >= beforeSeq {
				end = i
				break
			}
			end = i + 1
		}
	}
	if end < 0 {
		end = 0
	}
	start := end - limit
	if start < 0 {
		start = 0
	}
	items := append([]chatMessageDTO(nil), activity[start:end]...)
	cursor := ""
	hasOlder := start > 0
	if hasOlder && len(items) > 0 {
		cursor = activityCursorBefore(items[0].Seq)
	}
	return chatActivityPageResponse{
		Items:               items,
		HasOlderActivity:    hasOlder,
		OlderActivityCursor: cursor,
		ActivityPageSize:    limit,
	}
}

func chatActivityMessagesFromEvents(events []streamEvent) []chatMessageDTO {
	items := make([]chatMessageDTO, 0, len(events))
	for _, event := range events {
		if event.Seq <= 0 {
			continue
		}
		text := strings.TrimSpace(firstNonEmpty(event.Status, event.Text, event.Reasoning))
		if text == "" && event.Tool == nil && event.Ask == nil {
			continue
		}
		item := chatMessageDTO{
			ID:        fmt.Sprintf("activity-%d", event.Seq),
			Seq:       event.Seq,
			Role:      "assistant",
			Text:      text,
			CreatedAt: event.CreatedAt.UTC().Format(time.RFC3339Nano),
		}
		if event.Tool != nil {
			item.Tools = []toolDTO{*event.Tool}
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Seq < items[j].Seq })
	return items
}
```

Add imports to `chat_display_state.go` if missing:

```go
	"fmt"
	"sort"
	"strconv"
```

- [ ] **Step 4: Attach initial newest activity window to active turn**

In `chatDisplayState`, after `state := chatDisplayTurnStateFromEvents(turn, turn.Hub.Snapshot())`, compute and attach the window:

```go
		snapshot := turn.Hub.Snapshot()
		state := chatDisplayTurnStateFromEvents(turn, snapshot)
		activityWindow := activeTurnActivityWindow(snapshot, defaultActiveTurnActivityPageSize)
		activityWindow.ChatID = response.ChatID
		activityWindow.TurnID = turn.ID
		state.Activity = activityWindow.Items
		state.ActivityPaging = &chatActivityPagingDTO{
			HasOlderActivity:    activityWindow.HasOlderActivity,
			OlderActivityCursor: activityWindow.OlderActivityCursor,
			ActivityPageSize:    activityWindow.ActivityPageSize,
		}
```

Replace the existing single `turn.Hub.Snapshot()` call in that block so the same snapshot is used for the active projection and paging metadata.

- [ ] **Step 5: Run backend tests**

Run:

```bash
go test ./go/internal/webui -run 'TestActiveTurn(ActivityWindow|OlderActivityPage)' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit backend helper work**

```bash
git add go/internal/webui/api_types.go go/internal/webui/chat_display_state.go go/internal/webui/chat_display_state_test.go
git commit -m "feat: add active turn activity paging helpers"
```

---

### Task 2: Backend Older-Activity HTTP Endpoint

**Files:**
- Modify: `go/internal/webui/chat_history_handlers.go`
- Modify: `go/internal/webui/routes.go`
- Test: `go/internal/webui/chat_activity_paging_handlers_test.go`

- [ ] **Step 1: Write failing handler tests**

Create `go/internal/webui/chat_activity_paging_handlers_test.go` with:

```go
package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleChatActivityPageRejectsMissingCursor(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/chat-state/chat-1/activity?cwd=/tmp/work", nil)
	w := httptest.NewRecorder()

	s.handleChatActivityPage(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	if !strings.Contains(w.Body.String(), "cursor is required") {
		t.Fatalf("body = %q, want cursor error", w.Body.String())
	}
}

func TestHandleChatActivityPageRejectsMissingChatID(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/chat-state//activity?cursor=before:9", nil)
	w := httptest.NewRecorder()

	s.handleChatActivityPage(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestHandleChatActivityPageReturnsNotFoundWhenNoActiveTurn(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/chat-state/chat-1/activity?cursor=before:9", nil)
	w := httptest.NewRecorder()

	s.handleChatActivityPage(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
	var body chatActivityPageResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body.Error == "" {
		t.Fatal("body.Error is empty, want client-safe error")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./go/internal/webui -run 'TestHandleChatActivityPage' -count=1
```

Expected: FAIL because `handleChatActivityPage` is undefined or endpoint parsing is missing.

- [ ] **Step 3: Implement the handler**

In `go/internal/webui/chat_history_handlers.go`, add:

```go
func (s *Server) handleChatActivityPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/chat-state/")
	path = strings.TrimSuffix(path, "/activity")
	if strings.TrimSpace(path) == "" || strings.Contains(path, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "chat id is required"})
		return
	}
	chatID, err := url.PathUnescape(path)
	if err != nil || strings.TrimSpace(chatID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid chat id"})
		return
	}
	cursor := strings.TrimSpace(r.URL.Query().Get("cursor"))
	if cursor == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cursor is required"})
		return
	}
	workspaceRoot, workspaceOK := s.requestChatHistoryWorkspaceRoot(r)
	if !workspaceOK {
		workspaceRoot = firstNonEmpty(s.requestWorkspaceRoot(r), strings.TrimSpace(s.cfg.CWD))
	}
	turn, ok := s.activeChatTurn(chatID, workspaceRoot)
	if !ok || turn.Hub == nil {
		writeJSON(w, http.StatusNotFound, chatActivityPageResponse{
			ChatID:           canonicalChatHistoryID(chatID),
			Items:            []chatMessageDTO{},
			ActivityPageSize: defaultActiveTurnActivityPageSize,
			Error:            "active turn not found",
		})
		return
	}
	page, err := activeTurnOlderActivityPage(turn.Hub.Snapshot(), cursor, defaultActiveTurnActivityPageSize)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, chatActivityPageResponse{
			ChatID:           canonicalChatHistoryID(chatID),
			TurnID:           turn.ID,
			Items:            []chatMessageDTO{},
			ActivityPageSize: defaultActiveTurnActivityPageSize,
			Error:            err.Error(),
		})
		return
	}
	page.ChatID = canonicalChatHistoryID(chatID)
	page.TurnID = turn.ID
	writeJSON(w, http.StatusOK, page)
}
```

- [ ] **Step 4: Register the route**

In `go/internal/webui/routes.go`, ensure `/api/chat-state/` dispatches activity pages before the existing display-state handler. If `registerChatHistoryRoutes` or similar route registration is defined lower in `routes.go`, update the chat-state registration to:

```go
	mux.HandleFunc("/api/chat-state/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/activity") {
			s.handleChatActivityPage(w, r)
			return
		}
		s.handleChatDisplayState(w, r)
	})
```

Keep all other existing chat-history registrations unchanged.

- [ ] **Step 5: Run handler tests**

Run:

```bash
go test ./go/internal/webui -run 'TestHandleChatActivityPage' -count=1
```

Expected: PASS.

- [ ] **Step 6: Run focused backend package tests**

Run:

```bash
go test ./go/internal/webui -run 'Test(ChatDisplay|HandleChatActivity|ChatHistory)' -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit endpoint work**

```bash
git add go/internal/webui/chat_history_handlers.go go/internal/webui/routes.go go/internal/webui/chat_activity_paging_handlers_test.go
git commit -m "feat: expose older active turn activity pages"
```

---

### Task 3: Flutter Models for Paged Activity

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_display_state.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Write failing Flutter model tests**

Add to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
group('paged running activity models', () {
  test('parses active turn activity paging metadata', () {
    final state = ChatDisplayState.fromJson({
      'chatId': 'chat-1',
      'running': true,
      'activeTurn': {
        'turnId': 42,
        'closed': false,
        'seq': 12,
        'status': 'running',
        'activity': List.generate(8, (index) => {
          'id': 'activity-${index + 5}',
          'seq': index + 5,
          'role': 'assistant',
          'text': 'step ${index + 5}',
        }),
        'activityPaging': {
          'hasOlderActivity': true,
          'olderActivityCursor': 'before:5',
          'activityPageSize': 8,
        },
      },
    });

    expect(state.activeTurn?.activity.length, 8);
    expect(state.activeTurn?.activity.first.seq, 5);
    expect(state.activeTurn?.activityPaging?.hasOlderActivity, isTrue);
    expect(state.activeTurn?.activityPaging?.olderActivityCursor, 'before:5');
  });

  test('prepends older activity in order and dedupes stable ids', () {
    final message = ChatMessage.assistant(id: 'assistant-1')
      ..pagedActivity = PagedActivityState(
        items: [
          ConversationElement.text('step 5'),
          ConversationElement.text('step 6'),
        ],
        itemIds: {'activity-5', 'activity-6'},
        hasOlderActivity: true,
        olderActivityCursor: 'before:5',
        activityPageSize: 8,
      );

    message.prependPagedActivity(
      ids: ['activity-3', 'activity-5', 'activity-4'],
      elements: [
        ConversationElement.text('step 3'),
        ConversationElement.text('duplicate step 5'),
        ConversationElement.text('step 4'),
      ],
      hasOlderActivity: false,
      olderActivityCursor: '',
    );

    expect(message.pagedActivity?.items.map((e) => e.text).toList(), [
      'step 3',
      'step 4',
      'step 5',
      'step 6',
    ]);
    expect(message.pagedActivity?.hasOlderActivity, isFalse);
    expect(message.pagedActivity?.olderActivityCursor, '');
  });
});
```

If the existing constructors differ, adapt only the constructor calls while keeping the expected behavior identical.

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'paged running activity models'
```

Expected: FAIL because `activity`, `activityPaging`, or `PagedActivityState` are undefined.

- [ ] **Step 3: Add model types and parsing**

In `runtime_chat_display_state.dart`, add:

```dart
class PagedActivityPaging {
  const PagedActivityPaging({
    required this.hasOlderActivity,
    required this.olderActivityCursor,
    required this.activityPageSize,
  });

  factory PagedActivityPaging.fromJson(Map<String, dynamic> json) =>
      PagedActivityPaging(
        hasOlderActivity:
            _bool(json['hasOlderActivity'] ?? json['has_older_activity']),
        olderActivityCursor:
            _string(json['olderActivityCursor'] ?? json['older_activity_cursor']),
        activityPageSize: _int(
          json['activityPageSize'] ?? json['activity_page_size'],
          fallback: 8,
        ),
      );

  final bool hasOlderActivity;
  final String olderActivityCursor;
  final int activityPageSize;
}

class PagedActivityPage {
  const PagedActivityPage({
    required this.items,
    required this.hasOlderActivity,
    required this.olderActivityCursor,
    required this.activityPageSize,
    this.error = '',
  });

  factory PagedActivityPage.fromJson(Map<String, dynamic> json) =>
      PagedActivityPage(
        items: _list(json['items'])
            .map((item) => ProjectChatMessage.fromJson(_jsonMap(item)))
            .where((message) => message.hasDisplayContent)
            .toList(),
        hasOlderActivity:
            _bool(json['hasOlderActivity'] ?? json['has_older_activity']),
        olderActivityCursor:
            _string(json['olderActivityCursor'] ?? json['older_activity_cursor']),
        activityPageSize: _int(
          json['activityPageSize'] ?? json['activity_page_size'],
          fallback: 8,
        ),
        error: _string(json['error']),
      );

  final List<ProjectChatMessage> items;
  final bool hasOlderActivity;
  final String olderActivityCursor;
  final int activityPageSize;
  final String error;
}
```

Extend `ChatDisplayTurnState` to parse:

```dart
  final List<ProjectChatMessage> activity;
  final PagedActivityPaging? activityPaging;
```

and in `fromJson`:

```dart
      activity: _list(json['activity'])
          .map((item) => ProjectChatMessage.fromJson(_jsonMap(item)))
          .where((message) => message.hasDisplayContent)
          .toList(),
      activityPaging: _jsonMap(json['activityPaging'] ?? json['activity_paging']).isEmpty
          ? null
          : PagedActivityPaging.fromJson(
              _jsonMap(json['activityPaging'] ?? json['activity_paging']),
            ),
```

- [ ] **Step 4: Add ChatMessage paged activity state**

In `runtime_chat_message.dart`, add a focused state class and helpers:

```dart
class PagedActivityState {
  PagedActivityState({
    required List<ConversationElement> items,
    Set<String> itemIds = const <String>{},
    required this.hasOlderActivity,
    required this.olderActivityCursor,
    required this.activityPageSize,
    this.loadingOlder = false,
    this.olderLoadError = '',
  })  : items = List<ConversationElement>.from(items),
        itemIds = Set<String>.from(itemIds);

  final List<ConversationElement> items;
  final Set<String> itemIds;
  bool hasOlderActivity;
  String olderActivityCursor;
  int activityPageSize;
  bool loadingOlder;
  String olderLoadError;
}
```

Add to `ChatMessage`:

```dart
  PagedActivityState? pagedActivity;

  void prependPagedActivity({
    required List<String> ids,
    required List<ConversationElement> elements,
    required bool hasOlderActivity,
    required String olderActivityCursor,
  }) {
    final state = pagedActivity;
    if (state == null) return;
    final pairs = <MapEntry<String, ConversationElement>>[];
    for (var i = 0; i < elements.length; i += 1) {
      final id = i < ids.length ? ids[i].trim() : '';
      if (id.isEmpty || state.itemIds.contains(id)) continue;
      pairs.add(MapEntry(id, elements[i]));
    }
    for (final pair in pairs.reversed) {
      state.items.insert(0, pair.value);
      state.itemIds.add(pair.key);
    }
    state.hasOlderActivity = hasOlderActivity;
    state.olderActivityCursor = olderActivityCursor.trim();
    state.loadingOlder = false;
    state.olderLoadError = '';
  }
```

- [ ] **Step 5: Map active-turn activity into ChatMessage**

In `ChatDisplayTurnState.toChatMessage`, after building the active message, map `activity` to `ConversationElement`s by reusing `ProjectChatMessage.toChatMessage(...)`, then assign `message.pagedActivity` with ids from `ProjectChatMessage.id`.

Use this shape:

```dart
final paging = activityPaging;
if (paging != null) {
  final ids = <String>{};
  final elements = <ConversationElement>[];
  for (final projectMessage in activity) {
    final chatActivity = projectMessage.toChatMessage(
      fallbackDisplayMode: fallbackDisplayMode,
    );
    final stableId = projectMessage.id.trim().isNotEmpty
        ? projectMessage.id.trim()
        : 'activity-${projectMessage.seq}';
    ids.add(stableId);
    elements.addAll(chatActivity.elements);
    if (chatActivity.text.trim().isNotEmpty) {
      elements.add(ConversationElement.text(chatActivity.text));
    }
  }
  message.pagedActivity = PagedActivityState(
    items: elements,
    itemIds: ids,
    hasOlderActivity: paging.hasOlderActivity,
    olderActivityCursor: paging.olderActivityCursor,
    activityPageSize: paging.activityPageSize,
  );
}
```

- [ ] **Step 6: Run Flutter model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'paged running activity models'
```

Expected: PASS.

- [ ] **Step 7: Commit Flutter model work**

```bash
git add clients/flutter/tastecode_ui/lib/src/data/runtime_chat_display_state.dart clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: parse paged running activity models"
```

---

### Task 4: Flutter API Client Older-Page Fetch

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_api_client_test.dart`

- [ ] **Step 1: Write failing HTTP client tests**

Add to `runtime_api_client_test.dart`:

```dart
test('fetchOlderChatActivityPage requests chat-state activity endpoint', () async {
  final client = _FakeHttpClient((request) async {
    expect(request.method, 'GET');
    expect(request.url.path, '/api/chat-state/chat-1/activity');
    expect(request.url.queryParameters['cursor'], 'before:9');
    return http.Response(jsonEncode({
      'chatId': 'chat-1',
      'items': [
        {'id': 'activity-1', 'seq': 1, 'role': 'assistant', 'text': 'step 1'},
      ],
      'hasOlderActivity': false,
      'activityPageSize': 8,
    }), 200);
  });
  final api = TasteCodeApi(baseUrl: 'http://runtime.test', httpClient: client);

  final page = await api.fetchOlderChatActivityPage(
    'chat-1',
    cursor: 'before:9',
  );

  expect(page.items.single.text, 'step 1');
  expect(page.hasOlderActivity, isFalse);
});

test('fetchOlderChatActivityPage throws with client-safe error message', () async {
  final client = _FakeHttpClient((request) async {
    return http.Response(jsonEncode({'error': 'active turn not found'}), 404);
  });
  final api = TasteCodeApi(baseUrl: 'http://runtime.test', httpClient: client);

  expect(
    () => api.fetchOlderChatActivityPage('chat-1', cursor: 'before:9'),
    throwsA(predicate((error) => error.toString().contains('active turn not found'))),
  );
});
```

Use the existing fake HTTP client helper names already present in `runtime_api_client_test.dart`; if the helper has a different name, keep the request assertions and response bodies unchanged.

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_api_client_test.dart --plain-name 'fetchOlderChatActivityPage'
```

Expected: FAIL because the API method is undefined.

- [ ] **Step 3: Add interface and HTTP implementation**

In `RuntimeChatApiClient`, add:

```dart
  Future<PagedActivityPage> fetchOlderChatActivityPage(
    String chatId, {
    required String cursor,
    String? cwd,
  });
```

In `TasteCodeApi`, implement:

```dart
  @override
  Future<PagedActivityPage> fetchOlderChatActivityPage(
    String chatId, {
    required String cursor,
    String? cwd,
  }) async {
    final query = <String, String>{'cursor': cursor.trim()};
    final cwdValue = cwd?.trim() ?? '';
    if (cwdValue.isNotEmpty) query['cwd'] = cwdValue;
    final response = await _get(
      '/api/chat-state/${Uri.encodeComponent(chatId.trim())}/activity',
      queryParameters: query,
    );
    final json = _decodeObject(response);
    if (response.statusCode < 200 || response.statusCode >= 300) {
      throw RuntimeApiException(_string(json['error'], fallback: 'activity page request failed'));
    }
    return PagedActivityPage.fromJson(json);
  }
```

Adjust `_get`/decode helper calls to match the existing `TasteCodeApi` private helper signatures in this file.

- [ ] **Step 4: Add gRPC fallback delegation**

In `TasteCodeGrpcApi`, add:

```dart
  @override
  Future<PagedActivityPage> fetchOlderChatActivityPage(
    String chatId, {
    required String cursor,
    String? cwd,
  }) async {
    final baseUrl = httpBaseUrl.trim();
    if (baseUrl.isEmpty) {
      throw UnsupportedError(
        'Paged chat activity is currently available over the HTTP runtime API only.',
      );
    }
    final httpApi = TasteCodeApi(
      baseUrl: baseUrl,
      pairingToken: pairingToken,
      runtimeAuthToken: runtimeAuthToken,
    );
    try {
      return await httpApi.fetchOlderChatActivityPage(
        chatId,
        cursor: cursor,
        cwd: cwd,
      );
    } finally {
      httpApi.dispose();
    }
  }
```

- [ ] **Step 5: Run API client tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_api_client_test.dart --plain-name 'fetchOlderChatActivityPage'
```

Expected: PASS.

- [ ] **Step 6: Commit API client work**

```bash
git add clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart clients/flutter/tastecode_ui/test/runtime_api_client_test.dart
git commit -m "feat: fetch older running activity pages"
```

---

### Task 5: Flutter State Merge for Older Pages

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Write failing state merge test**

Add a pure helper test in `runtime_models_test.dart` if the helper is placed in data, or create `clients/flutter/tastecode_ui/test/paged_activity_state_test.dart` if keeping it separate:

```dart
test('older activity request state is local to active assistant', () {
  final chat = ChatConversation(id: 'chat-1', title: 'Chat')
    ..activeAssistant = (ChatMessage.assistant(id: 'assistant-1')
      ..pagedActivity = PagedActivityState(
        items: [ConversationElement.text('step 5')],
        itemIds: {'activity-5'},
        hasOlderActivity: true,
        olderActivityCursor: 'before:5',
        activityPageSize: 8,
      ));
  chat.messages.add(chat.activeAssistant!);

  final changed = mergeOlderActivityPageIntoChat(
    chat,
    PagedActivityPage(
      items: [
        ProjectChatMessage(
          id: 'activity-4',
          role: 'assistant',
          text: 'step 4',
          seq: 4,
        ),
      ],
      hasOlderActivity: false,
      olderActivityCursor: '',
      activityPageSize: 8,
    ),
  );

  expect(changed, isTrue);
  expect(chat.activeAssistant?.pagedActivity?.items.map((e) => e.text), [
    'step 4',
    'step 5',
  ]);
  expect(chat.activeAssistant?.pagedActivity?.hasOlderActivity, isFalse);
});
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'older activity request state is local'
```

Expected: FAIL because `mergeOlderActivityPageIntoChat` is undefined.

- [ ] **Step 3: Add merge helper**

In `runtime_chat_message.dart` or a focused data file included by `runtime_models.dart`, add:

```dart
bool mergeOlderActivityPageIntoChat(
  ChatConversation chat,
  PagedActivityPage page, {
  ConversationDisplayMode fallbackDisplayMode = ConversationDisplayMode.codex,
}) {
  final active = chat.activeAssistant ??
      chat.messages.where((message) => message.role == MessageRole.assistant).lastOrNull;
  final state = active?.pagedActivity;
  if (active == null || state == null) return false;
  final ids = <String>[];
  final elements = <ConversationElement>[];
  for (final item in page.items) {
    final id = item.id.trim().isNotEmpty ? item.id.trim() : 'activity-${item.seq}';
    final activity = item.toChatMessage(fallbackDisplayMode: fallbackDisplayMode);
    ids.add(id);
    if (activity.elements.isNotEmpty) {
      elements.addAll(activity.elements);
    } else if (activity.text.trim().isNotEmpty) {
      elements.add(ConversationElement.text(activity.text));
    }
  }
  active.prependPagedActivity(
    ids: ids,
    elements: elements,
    hasOlderActivity: page.hasOlderActivity,
    olderActivityCursor: page.olderActivityCursor,
  );
  return true;
}
```

If `lastOrNull` is unavailable, use a reverse loop instead of adding a dependency.

- [ ] **Step 4: Add app-level request method**

In `taste_code_home_chat_history.dart`, add a method near existing chat hydration/display-state methods:

```dart
Future<void> requestOlderActivityForActiveChat(ChatConversation chat) async {
  final active = chat.activeAssistant;
  final state = active?.pagedActivity;
  if (active == null || state == null) return;
  if (!state.hasOlderActivity || state.loadingOlder) return;
  final cursor = state.olderActivityCursor.trim();
  if (cursor.isEmpty) return;
  setState(() {
    state.loadingOlder = true;
    state.olderLoadError = '';
  });
  try {
    final page = await _runtimeApiClients.chat.fetchOlderChatActivityPage(
      chat.id,
      cursor: cursor,
      cwd: chat.workspacePath,
    );
    if (!mounted) return;
    setState(() {
      mergeOlderActivityPageIntoChat(chat, page);
    });
  } catch (error) {
    if (!mounted) return;
    setState(() {
      state.loadingOlder = false;
      state.olderLoadError = error.toString();
    });
  }
}
```

Adjust `_runtimeApiClients.chat` to the actual field name used in `TasteCodeHomeState`; the method body must call the `RuntimeChatApiClient.fetchOlderChatActivityPage` added in Task 4.

- [ ] **Step 5: Thread callback into message widget**

In `conversation_message.dart`, add an optional callback to the relevant message/activity widget constructor:

```dart
final Future<void> Function(ChatMessage message)? onLoadOlderActivity;
```

When rendering an assistant message with `message.pagedActivity != null`, pass this callback down to `ConversationActivity`.

- [ ] **Step 6: Run focused Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'older activity request state is local'
```

Expected: PASS.

- [ ] **Step 7: Commit state merge work**

```bash
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: merge older running activity pages"
```

---

### Task 6: Flutter Activity UI Loading, Retry, and Scroll Trigger

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
- Test: `clients/flutter/tastecode_ui/test/paged_running_activity_widget_test.dart`

- [ ] **Step 1: Write failing widget tests**

Create `clients/flutter/tastecode_ui/test/paged_running_activity_widget_test.dart`:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('shows retry affordance for older activity failure', (tester) async {
    var retries = 0;
    final message = ChatMessage.assistant(id: 'assistant-1')
      ..pagedActivity = PagedActivityState(
        items: [ConversationElement.text('step 5')],
        itemIds: {'activity-5'},
        hasOlderActivity: true,
        olderActivityCursor: 'before:5',
        activityPageSize: 8,
        olderLoadError: 'network failed',
      );

    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: ConversationActivity(
          message: message,
          workspacePath: '',
          runtimeBaseUrl: '',
          onLoadOlderActivity: (_) async { retries += 1; },
          onShowArtifactInReview: (_) {},
          onOpenBrowserTarget: (_) {},
          onOpenArtifact: (_, __) async {},
        ),
      ),
    ));

    expect(find.textContaining('network failed'), findsOneWidget);
    await tester.tap(find.text('Retry'));
    await tester.pump();
    expect(retries, 1);
  });

  testWidgets('older activity button triggers only once while loading', (tester) async {
    var loads = 0;
    final message = ChatMessage.assistant(id: 'assistant-1')
      ..pagedActivity = PagedActivityState(
        items: [ConversationElement.text('step 5')],
        itemIds: {'activity-5'},
        hasOlderActivity: true,
        olderActivityCursor: 'before:5',
        activityPageSize: 8,
        loadingOlder: true,
      );

    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: ConversationActivity(
          message: message,
          workspacePath: '',
          runtimeBaseUrl: '',
          onLoadOlderActivity: (_) async { loads += 1; },
          onShowArtifactInReview: (_) {},
          onOpenBrowserTarget: (_) {},
          onOpenArtifact: (_, __) async {},
        ),
      ),
    ));

    expect(find.textContaining('Loading older activity'), findsOneWidget);
    expect(loads, 0);
  });
}
```

Adapt constructor arguments to the actual public/private widget names in `conversation_activity.dart`. If `ConversationActivity` is private, test through the smallest public conversation message widget that renders it.

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/paged_running_activity_widget_test.dart
```

Expected: FAIL because `onLoadOlderActivity` and paged UI affordances are not implemented.

- [ ] **Step 3: Add UI affordance at top of activity transcript**

In `conversation_activity.dart`, add constructor fields:

```dart
final ChatMessage message;
final Future<void> Function(ChatMessage message)? onLoadOlderActivity;
```

At the top of the expanded/current activity transcript, render:

```dart
Widget _buildPagedActivityHeader(BuildContext context) {
  final state = message.pagedActivity;
  if (state == null) return const SizedBox.shrink();
  if (state.loadingOlder) {
    return const Padding(
      padding: EdgeInsets.symmetric(vertical: 8),
      child: Text('Loading older activity…'),
    );
  }
  if (state.olderLoadError.trim().isNotEmpty) {
    return Row(
      children: [
        Expanded(child: Text('Could not load older activity: ${state.olderLoadError}')),
        TextButton(
          onPressed: onLoadOlderActivity == null
              ? null
              : () => onLoadOlderActivity!(message),
          child: const Text('Retry'),
        ),
      ],
    );
  }
  if (!state.hasOlderActivity) return const SizedBox.shrink();
  return TextButton(
    onPressed: onLoadOlderActivity == null
        ? null
        : () => onLoadOlderActivity!(message),
    child: Text('Load ${state.activityPageSize} older activity messages'),
  );
}
```

Render `message.pagedActivity?.items` before the live/newest activity elements when present, with `_buildPagedActivityHeader(context)` above them.

- [ ] **Step 4: Add upward-scroll trigger if the activity area owns a controller**

If the activity transcript uses a `ScrollController`, add a listener:

```dart
void _maybeLoadOlderActivityFromScroll() {
  final state = widget.message.pagedActivity;
  if (state == null || !state.hasOlderActivity || state.loadingOlder) return;
  if (!_scrollController.hasClients) return;
  if (_scrollController.position.pixels <=
      _scrollController.position.minScrollExtent + 96) {
    widget.onLoadOlderActivity?.call(widget.message);
  }
}
```

If this component does not own a nested scroll controller, keep the explicit top button/retry in this task and leave full parent-scroll triggering to the next focused UI refactor. The acceptance path still supports incremental reveal through the top affordance without rendering all history.

- [ ] **Step 5: Run widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/paged_running_activity_widget_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit UI work**

```bash
git add clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart clients/flutter/tastecode_ui/test/paged_running_activity_widget_test.dart
git commit -m "feat: show paged running activity controls"
```

---

### Task 7: Integration Verification and Acceptance Sweep

**Files:**
- Modify only if tests reveal defects:
  - `go/internal/webui/chat_display_state.go`
  - `go/internal/webui/chat_history_handlers.go`
  - `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_display_state.dart`
  - `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`
  - `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart`

- [ ] **Step 1: Run backend tests**

```bash
go test ./go/internal/webui -count=1
```

Expected: PASS.

- [ ] **Step 2: Run Flutter focused tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/runtime_api_client_test.dart test/paged_running_activity_widget_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run Flutter analyzer**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new errors. Existing repository warnings may be present; do not ignore new errors from this feature.

- [ ] **Step 4: Manual API smoke test**

With the runtime running and a long active chat available, call:

```bash
curl -s 'http://127.0.0.1:8765/api/chat-state/<chat-id>' | jq '.activeTurn.activity | length, .activeTurn.activityPaging'
```

Expected: activity length is at most `8`; `activityPaging.activityPageSize` is `8`; `hasOlderActivity` is true when more than 8 activity items exist.

Then call:

```bash
curl -s 'http://127.0.0.1:8765/api/chat-state/<chat-id>/activity?cursor=before:<oldest-visible-seq>' | jq '.items | length, .hasOlderActivity, .olderActivityCursor'
```

Expected: items length is at most `8`, items are older than `<oldest-visible-seq>`, and the response is in oldest-to-newest order.

- [ ] **Step 5: Acceptance checklist**

Confirm these statements before final commit:

```text
[ ] Initial running chat display-state activeTurn.activity contains only newest 8 activity records.
[ ] activity records are oldest-to-newest in the returned page.
[ ] older-page endpoint returns the next older 8 without overlap.
[ ] Flutter parsing preserves hasOlderActivity, olderActivityCursor, and activityPageSize.
[ ] Older page merge prepends and dedupes by stable activity id.
[ ] Older-page failures set local retryable state and do not fail the whole chat.
[ ] Live active turn rendering still works when no activityPaging field is present.
```

- [ ] **Step 6: Final commit for verification fixes**

If Step 1-5 required any fixes, commit them:

```bash
git add go/internal/webui clients/flutter/tastecode_ui/lib clients/flutter/tastecode_ui/test
git commit -m "test: verify paged running activity behavior"
```

If no files changed, do not create an empty commit.

---

## Self-Review Notes

Spec coverage:

- Newest 8 initial activity window: Task 1.
- Cursor-based older-page API: Task 2.
- Flutter parse and state model: Task 3.
- Flutter API client method: Task 4.
- Prepend, dedupe, retryable local state: Task 5.
- Minimal UI loading/retry and incremental reveal: Task 6.
- Backend/Flutter verification and acceptance: Task 7.

Placeholder scan:

- No prohibited placeholder tokens or unspecified error-handling instructions remain. Each task has concrete files, test snippets, implementation shape, commands, expected results, and commit points.

Type consistency:

- Backend uses `chatActivityPagingDTO`, `chatActivityPageResponse`, `defaultActiveTurnActivityPageSize`, `activeTurnActivityWindow`, and `activeTurnOlderActivityPage` consistently.
- Flutter uses `PagedActivityPaging`, `PagedActivityPage`, `PagedActivityState`, `fetchOlderChatActivityPage`, and `mergeOlderActivityPageIntoChat` consistently.
