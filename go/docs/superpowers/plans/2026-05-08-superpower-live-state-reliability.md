# AutoByTaste Live State Reliability Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make AutoByTaste Start/Refresh/action state updates reliable in the right sidebar even when live SSE updates are disconnected.

**Architecture:** REST responses become the authoritative source of AutoByTaste state. SSE is treated as an optional freshness channel whose failures only affect a connection indicator and never clear active workflow state. The work is split into small model/API helpers, Flutter state lifecycle updates, and gateway/client regression tests.

**Tech Stack:** Flutter/Dart client, `package:http`, Flutter widget/unit tests, Go gateway tests, in-memory gateway repository.

---

## File structure

- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Add small helpers to preserve AutoByTaste state with visible errors.
  - Add a typed SSE event model or parser helper so `ready` frames can be represented without pretending they are state updates.
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
  - Make Start/Refresh/milestone/approval apply REST-returned state immediately.
  - Keep active state on failures.
  - Restart SSE after successful REST calls.
  - Make live connection state separate from workflow state.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart`
  - Reuse existing warning-card display through `state.lastError`; no layout redesign.
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add unit tests for AutoByTaste state error-preservation helper and SSE `ready` parsing.
- Create: `clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart`
  - Add focused tests for pure helper functions that model Start/Refresh/SSE state transitions without needing a full app harness.
- Modify: `go/internal/gateway/server_AutoByTaste_test.go`
  - Add start-then-fetch regression test for gateway persistence consistency.

## Task 1: Add AutoByTaste state helper methods and tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart:2028-2152`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Write failing tests for error preservation helpers**

Append these tests near the existing `ProjectAutoByTastetate parses status, milestones, actions, and validation` test in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('ProjectAutoByTastetate.withError preserves active workflow fields', () {
  final active = ProjectAutoByTastetate.fromJson({
    'project_id': 'proj-1',
    'active': true,
    'skill': 'brainstorming',
    'status': 'active',
    'blocked': true,
    'next_required': 'context_explored',
    'milestones': {'context_explored': false},
    'available_actions': [
      {
        'id': 'start_brainstorming',
        'label': 'Start brainstorming',
        'skill': 'brainstorming'
      }
    ],
  });

  final failed = active.withError(
    const AutoByTasteValidationError(
      code: 'AutoByTaste_refresh_failed',
      message: 'AutoByTaste refresh failed',
    ),
  );

  expect(failed.active, isTrue);
  expect(failed.skill, 'brainstorming');
  expect(failed.status, 'active');
  expect(failed.nextRequired, 'context_explored');
  expect(failed.milestones['context_explored'], isFalse);
  expect(failed.availableActions, hasLength(1));
  expect(failed.lastError?.code, 'AutoByTaste_refresh_failed');
  expect(failed.lastError?.message, 'AutoByTaste refresh failed');
});

test('ProjectAutoByTastetate.withoutError clears stale errors', () {
  const errored = ProjectAutoByTastetate(
    projectId: 'proj-1',
    active: true,
    skill: 'brainstorming',
    status: 'active',
    blocked: true,
    nextRequired: 'context_explored',
    milestones: {'context_explored': false},
    availableActions: [],
    lastError: AutoByTasteValidationError(
      code: 'AutoByTaste_start_failed',
      message: 'AutoByTaste start failed',
    ),
  );

  final cleared = errored.withoutError();

  expect(cleared.active, isTrue);
  expect(cleared.skill, 'brainstorming');
  expect(cleared.lastError, isNull);
});
```

- [x] **Step 2: Run tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'ProjectAutoByTastetate.withError preserves active workflow fields'
```

Expected: FAIL with an error that `withError` is not defined for `ProjectAutoByTastetate`.

- [x] **Step 3: Add helper methods to `ProjectAutoByTastetate`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, inside `class ProjectAutoByTastetate` after the field declarations, add:

```dart
  ProjectAutoByTastetate copyWith({
    String? projectId,
    bool? active,
    String? skill,
    String? status,
    bool? blocked,
    String? nextRequired,
    Map<String, bool>? milestones,
    List<AutoByTasteActionItem>? availableActions,
    String? specPath,
    String? specCommit,
    String? message,
    AutoByTasteValidationError? lastError,
    bool clearLastError = false,
  }) {
    return ProjectAutoByTastetate(
      projectId: projectId ?? this.projectId,
      active: active ?? this.active,
      skill: skill ?? this.skill,
      status: status ?? this.status,
      blocked: blocked ?? this.blocked,
      nextRequired: nextRequired ?? this.nextRequired,
      milestones: milestones ?? this.milestones,
      availableActions: availableActions ?? this.availableActions,
      specPath: specPath ?? this.specPath,
      specCommit: specCommit ?? this.specCommit,
      message: message ?? this.message,
      lastError: clearLastError ? null : lastError ?? this.lastError,
    );
  }

  ProjectAutoByTastetate withError(AutoByTasteValidationError error) {
    return copyWith(lastError: error);
  }

  ProjectAutoByTastetate withoutError() {
    return copyWith(clearLastError: true);
  }
```

- [x] **Step 4: Run tests to verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'ProjectAutoByTastetate.withError preserves active workflow fields'
flutter test test/runtime_models_test.dart --plain-name 'ProjectAutoByTastetate.withoutError clears stale errors'
```

Expected: both tests PASS.

- [ ] **Step 5: Commit Task 1**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: add AutoByTaste state error helpers"
```

## Task 2: Add typed AutoByTaste SSE event parsing

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart:1489-1538`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Write failing tests for ready and state SSE frames**

Append these tests to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('ProjectAutoByTastetreamEvent parses ready frames without state', () {
  final event = ProjectAutoByTastetreamEvent.fromSseFrame(
    'event: ready\n'
    'data: {"project_id":"proj-1"}',
  );

  expect(event.type, 'ready');
  expect(event.projectId, 'proj-1');
  expect(event.state, isNull);
  expect(event.connected, isTrue);
});

test('ProjectAutoByTastetreamEvent parses state frames', () {
  final event = ProjectAutoByTastetreamEvent.fromSseFrame(
    'event: AutoByTaste_state_changed\n'
    'data: {"type":"AutoByTaste_state_changed","project_id":"proj-1","state":{"project_id":"proj-1","active":true,"skill":"brainstorming","status":"active","blocked":true,"next_required":"context_explored","milestones":{"context_explored":false}}}',
  );

  expect(event.type, 'AutoByTaste_state_changed');
  expect(event.projectId, 'proj-1');
  expect(event.connected, isTrue);
  expect(event.state?.active, isTrue);
  expect(event.state?.skill, 'brainstorming');
});
```

- [x] **Step 2: Run tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'ProjectAutoByTastetreamEvent parses ready frames without state'
```

Expected: FAIL with an error that `ProjectAutoByTastetreamEvent` is not defined.

- [x] **Step 3: Add `ProjectAutoByTastetreamEvent` model**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, after `class AutoByTasteValidationError`, add:

```dart
class ProjectAutoByTastetreamEvent {
  const ProjectAutoByTastetreamEvent({
    required this.type,
    required this.projectId,
    required this.connected,
    this.state,
  });

  factory ProjectAutoByTastetreamEvent.fromSseFrame(String frame) {
    final eventLine = frame
        .split('\n')
        .firstWhere((line) => line.startsWith('event:'), orElse: () => '');
    final eventType = eventLine.startsWith('event:')
        ? eventLine.substring(6).trim()
        : '';
    final dataLines = frame
        .split('\n')
        .where((line) => line.startsWith('data:'))
        .map((line) => line.substring(5).trim())
        .join('\n');
    if (dataLines.isEmpty) {
      return ProjectAutoByTastetreamEvent(
        type: eventType,
        projectId: '',
        connected: eventType == 'ready',
      );
    }
    final decoded = _jsonMap(jsonDecode(dataLines));
    final stateJson = decoded['state'];
    return ProjectAutoByTastetreamEvent(
      type: _string(decoded['type']).isEmpty ? eventType : _string(decoded['type']),
      projectId: _string(decoded['project_id']),
      connected: true,
      state: stateJson == null ? null : ProjectAutoByTastetate.fromJson(stateJson),
    );
  }

  final String type;
  final String projectId;
  final bool connected;
  final ProjectAutoByTastetate? state;
}
```

- [x] **Step 4: Add event stream API while preserving existing state stream API**

In `TasteCodeApi`, replace `streamProjectAutoByTaste` with these two methods:

```dart
  Stream<ProjectAutoByTastetreamEvent> streamProjectAutoByTasteEvents(
      String projectId) async* {
    final client = _streamClientFactory();
    final request = http.Request(
      'GET',
      _uri(
        '/api/gateway/projects/${Uri.encodeComponent(projectId)}/AutoByTaste/events',
      ),
    );
    try {
      final response = await client.send(request);
      if (response.statusCode != 200) {
        throw TasteCodeApiException(
          response.statusCode,
          await response.stream.bytesToString(),
        );
      }
      var buffer = '';
      await for (final chunk in response.stream.transform(utf8.decoder)) {
        buffer += chunk;
        while (buffer.contains('\n\n')) {
          final index = buffer.indexOf('\n\n');
          final frame = buffer.substring(0, index);
          buffer = buffer.substring(index + 2);
          if (frame.trim().isEmpty) {
            continue;
          }
          yield ProjectAutoByTastetreamEvent.fromSseFrame(frame);
        }
      }
    } finally {
      client.close();
    }
  }

  Stream<ProjectAutoByTastetate> streamProjectAutoByTaste(String projectId) {
    return streamProjectAutoByTasteEvents(projectId)
        .where((event) => event.state != null)
        .map((event) => event.state!);
  }
```

- [x] **Step 5: Run parser tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'ProjectAutoByTastetreamEvent parses ready frames without state'
flutter test test/runtime_models_test.dart --plain-name 'ProjectAutoByTastetreamEvent parses state frames'
```

Expected: both tests PASS.

- [x] **Step 6: Commit Task 2**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: parse AutoByTaste stream events"
```

## Task 3: Extract pure AutoByTaste lifecycle reducer helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Create: `clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart`

- [x] **Step 1: Write failing lifecycle helper tests**

Create `clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart` with:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

ProjectAutoByTastetate activeBrainstormingState() {
  return ProjectAutoByTastetate.fromJson({
    'project_id': 'proj-1',
    'active': true,
    'skill': 'brainstorming',
    'status': 'active',
    'blocked': true,
    'next_required': 'context_explored',
    'milestones': {'context_explored': false},
  });
}

void main() {
  test('applyAutoByTasteRestState clears stale errors from successful state', () {
    final previous = activeBrainstormingState().withError(
      const AutoByTasteValidationError(
        code: 'AutoByTaste_refresh_failed',
        message: 'AutoByTaste refresh failed',
      ),
    );

    final next = applyAutoByTasteRestState(previous, activeBrainstormingState());

    expect(next.active, isTrue);
    expect(next.lastError, isNull);
  });

  test('preserveAutoByTastetateOnFailure keeps active state and attaches error', () {
    final previous = activeBrainstormingState();

    final next = preserveAutoByTastetateOnFailure(
      previous,
      code: 'AutoByTaste_refresh_failed',
      message: 'AutoByTaste refresh failed',
    );

    expect(next.active, isTrue);
    expect(next.skill, 'brainstorming');
    expect(next.lastError?.code, 'AutoByTaste_refresh_failed');
  });

  test('AutoByTaste tab should open for active REST state', () {
    expect(shouldOpenAutoByTasteTabForState(activeBrainstormingState()), isTrue);
    expect(shouldOpenAutoByTasteTabForState(const ProjectAutoByTastetate.inactive()), isFalse);
  });
}
```

- [x] **Step 2: Run tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/AutoByTaste_state_lifecycle_test.dart
```

Expected: FAIL because the helper functions are not defined.

- [x] **Step 3: Add pure helper functions**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, after `ProjectAutoByTastetreamEvent`, add:

```dart
ProjectAutoByTastetate applyAutoByTasteRestState(
  ProjectAutoByTastetate previous,
  ProjectAutoByTastetate next,
) {
  return next.withoutError();
}

ProjectAutoByTastetate preserveAutoByTastetateOnFailure(
  ProjectAutoByTastetate previous, {
  required String code,
  required String message,
}) {
  return previous.withError(AutoByTasteValidationError(
    code: code,
    message: message,
  ));
}

bool shouldOpenAutoByTasteTabForState(ProjectAutoByTastetate state) {
  return state.active;
}
```

- [x] **Step 4: Run lifecycle tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/AutoByTaste_state_lifecycle_test.dart
```

Expected: PASS.

- [x] **Step 5: Commit Task 3**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover AutoByTaste state lifecycle helpers"
```

## Task 4: Update Flutter app lifecycle to use REST-authoritative state

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart:1760-1845`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart:2814-2830`

- [x] **Step 1: Update `_loadProjectAutoByTaste` failure behavior**

In `clients/flutter/tastecode_ui/lib/main.dart`, replace the `catch` block in `_loadProjectAutoByTaste` with:

```dart
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _AutoByTasteConnected = false;
        _projectAutoByTaste = preserveAutoByTastetateOnFailure(
          _projectAutoByTaste,
          code: 'AutoByTaste_refresh_failed',
          message: 'AutoByTaste refresh failed',
        );
      });
    }
```

- [x] **Step 2: Update `_subscribeProjectAutoByTaste` to consume typed events**

Replace `_subscribeProjectAutoByTaste` with:

```dart
  void _subscribeProjectAutoByTaste(String projectID) {
    unawaited(_AutoByTasteubscription?.cancel());
    _AutoByTasteubscription = _api.streamProjectAutoByTasteEvents(projectID).listen(
      (event) {
        if (!mounted) {
          return;
        }
        setState(() {
          if (event.connected) {
            _AutoByTasteConnected = true;
          }
          final state = event.state;
          if (state != null) {
            _applyProjectAutoByTastetate(state);
          }
        });
      },
      onError: (_) {
        if (!mounted) {
          return;
        }
        setState(() => _AutoByTasteConnected = false);
      },
      onDone: () {
        if (!mounted) {
          return;
        }
        setState(() => _AutoByTasteConnected = false);
      },
    );
  }
```

- [x] **Step 3: Update `_startProjectAutoByTaste` success and failure behavior**

Replace `_startProjectAutoByTaste` with:

```dart
  Future<void> _startProjectAutoByTaste() async {
    final projectID = _selectedGatewayProjectID();
    if (projectID.isEmpty) {
      return;
    }
    setState(() => _AutoByTasteBusy = true);
    try {
      final state = await _api.startProjectAutoByTaste(projectID);
      if (!mounted) {
        return;
      }
      setState(() {
        _rightPanelVisible = true;
        _AutoByTasteTabOpen = true;
        _reviewMode = ReviewPanelMode.AutoByTaste;
        _applyProjectAutoByTastetate(state);
      });
      _subscribeProjectAutoByTaste(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _projectAutoByTaste = preserveAutoByTastetateOnFailure(
          _projectAutoByTaste,
          code: 'AutoByTaste_start_failed',
          message: 'AutoByTaste start failed',
        );
      });
    } finally {
      if (mounted) {
        setState(() => _AutoByTasteBusy = false);
      }
    }
  }
```

- [x] **Step 4: Update `_applyProjectAutoByTastetate` to clear stale errors from successful REST/SSE state**

Replace `_applyProjectAutoByTastetate` with:

```dart
  void _applyProjectAutoByTastetate(ProjectAutoByTastetate state) {
    _projectAutoByTaste = applyAutoByTasteRestState(_projectAutoByTaste, state);
    if (shouldOpenAutoByTasteTabForState(state)) {
      _AutoByTasteTabOpen = true;
      if (_uiMode == TasteCodeUIMode.AutoByTaste) {
        _reviewMode = ReviewPanelMode.AutoByTaste;
      }
    }
  }
```

- [x] **Step 5: Update milestone failure behavior**

In `_requestProjectAutoByTasteMilestone`, add a `catch` before `finally`:

```dart
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _projectAutoByTaste = preserveAutoByTastetateOnFailure(
          _projectAutoByTaste,
          code: 'AutoByTaste_milestone_failed',
          message: 'AutoByTaste milestone update failed',
        );
      });
```

- [x] **Step 6: Update approval failure behavior**

In `_approveProjectAutoByTaste`, add a `catch` before `finally`:

```dart
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _projectAutoByTaste = preserveAutoByTastetateOnFailure(
          _projectAutoByTaste,
          code: 'AutoByTaste_approval_failed',
          message: 'AutoByTaste approval failed',
        );
      });
```

- [x] **Step 7: Run Dart analyzer for edited files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze lib/main.dart lib/src/data/runtime_models.dart
```

Expected: no new errors from the edited AutoByTaste code.

- [x] **Step 8: Run focused Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/AutoByTaste_state_lifecycle_test.dart test/AutoByTaste_panel_test.dart test/right_panel_tabs_test.dart
```

Expected: PASS.

- [x] **Step 9: Commit Task 4**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/main.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: keep AutoByTaste state independent of live stream"
```

## Task 5: Add gateway start-then-fetch regression test

**Files:**
- Modify: `go/internal/gateway/server_AutoByTaste_test.go`

- [x] **Step 1: Write failing or regression test for start then fetch**

Add this test after `TestServerAutoByTastetartMilestoneAndApprove` in `go/internal/gateway/server_AutoByTaste_test.go`:

```go
func TestServerAutoByTastetartThenFetchReturnsActiveState(t *testing.T) {
	server, credential, project := newAutoByTasteerverFixture(t)

	startReq := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/"+string(project.ID)+"/AutoByTaste/start", bytes.NewBufferString(`{"skill":"brainstorming"}`))
	startReq.Header.Set("Authorization", "Bearer "+credential)
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d body=%s", startRec.Code, startRec.Body.String())
	}

	fetchReq := httptest.NewRequest(http.MethodGet, "/api/gateway/projects/"+string(project.ID)+"/AutoByTaste", nil)
	fetchReq.Header.Set("Authorization", "Bearer "+credential)
	fetchRec := httptest.NewRecorder()
	server.ServeHTTP(fetchRec, fetchReq)
	if fetchRec.Code != http.StatusOK {
		t.Fatalf("fetch status = %d body=%s", fetchRec.Code, fetchRec.Body.String())
	}

	var state AutoByTasteProjectState
	if err := json.Unmarshal(fetchRec.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode fetch state: %v", err)
	}
	if !state.Active {
		t.Fatalf("expected active state after start, got %#v", state)
	}
	if state.ProjectID != project.ID {
		t.Fatalf("project id = %q, want %q", state.ProjectID, project.ID)
	}
	if state.Skill != "brainstorming" || state.NextRequired != "context_explored" {
		t.Fatalf("unexpected fetched state: %#v", state)
	}
}
```

- [x] **Step 2: Run gateway test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestServerAutoByTastetartThenFetchReturnsActiveState|TestServerAutoByTastetartMilestoneAndApprove|TestServerAutoByTasteEventsOnce'
```

Expected: PASS. If this fails, fix the gateway persistence/project-ID defect before continuing, keeping changes limited to the failing behavior.

- [x] **Step 3: Commit Task 5**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/gateway/server_AutoByTaste_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "test: verify AutoByTaste start fetch consistency"
```

## Task 6: Final verification

**Files:**
- No new code files unless prior tests exposed defects.

- [x] **Step 1: Run focused Flutter test suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/AutoByTaste_state_lifecycle_test.dart test/AutoByTaste_panel_test.dart test/right_panel_tabs_test.dart
```

Expected: PASS.

- [x] **Step 2: Run focused Go gateway tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run AutoByTaste
```

Expected: PASS.

- [x] **Step 3: Run status check**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: clean working tree after task commits, or only unrelated pre-existing generated Flutter build artifacts.

- [x] **Step 4: Summarize implementation results**

Report:

```text
Implemented AutoByTaste live state reliability:
- REST Start/Refresh/action state is applied immediately.
- SSE ready/state events are parsed separately.
- SSE disconnect preserves active workflow state.
- Gateway start->fetch consistency is covered.

Verification:
- flutter test runtime_models/AutoByTaste_state_lifecycle/AutoByTaste_panel/right_panel_tabs: PASS
- go test ./internal/gateway -run AutoByTaste: PASS
```

## Self-review

Spec coverage:
- Start applies returned state: Task 4.
- Refresh applies fetched state and preserves failures: Task 4.
- SSE disconnected does not clear active state: Tasks 2, 3, and 4.
- Visible failure feedback: Tasks 1 and 4 through `lastError` warning-card path.
- Gateway start/fetch consistency: Task 5.
- No right-sidebar redesign: no layout tasks included.

Placeholder scan:
- No `TBD`, `TODO`, `fill in later`, or unspecified implementation steps remain.

Type consistency:
- `ProjectAutoByTastetate.withError`, `withoutError`, and `copyWith` are introduced before helpers use them.
- `ProjectAutoByTastetreamEvent` is introduced before `streamProjectAutoByTasteEvents` and `_subscribeProjectAutoByTaste` use it.
- Lifecycle helper names match all later task references.
