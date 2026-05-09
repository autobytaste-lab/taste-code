# Superpower Live State Reliability Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make Superpower Start/Refresh/action state updates reliable in the right sidebar even when live SSE updates are disconnected.

**Architecture:** REST responses become the authoritative source of Superpower state. SSE is treated as an optional freshness channel whose failures only affect a connection indicator and never clear active workflow state. The work is split into small model/API helpers, Flutter state lifecycle updates, and gateway/client regression tests.

**Tech Stack:** Flutter/Dart client, `package:http`, Flutter widget/unit tests, Go gateway tests, in-memory gateway repository.

---

## File structure

- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Add small helpers to preserve Superpower state with visible errors.
  - Add a typed SSE event model or parser helper so `ready` frames can be represented without pretending they are state updates.
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
  - Make Start/Refresh/milestone/approval apply REST-returned state immediately.
  - Keep active state on failures.
  - Restart SSE after successful REST calls.
  - Make live connection state separate from workflow state.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/superpower_panel.dart`
  - Reuse existing warning-card display through `state.lastError`; no layout redesign.
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add unit tests for Superpower state error-preservation helper and SSE `ready` parsing.
- Create: `clients/flutter/tastecode_ui/test/superpower_state_lifecycle_test.dart`
  - Add focused tests for pure helper functions that model Start/Refresh/SSE state transitions without needing a full app harness.
- Modify: `go/internal/gateway/server_superpower_test.go`
  - Add start-then-fetch regression test for gateway persistence consistency.

## Task 1: Add Superpower state helper methods and tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart:2028-2152`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Write failing tests for error preservation helpers**

Append these tests near the existing `ProjectSuperpowerState parses status, milestones, actions, and validation` test in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('ProjectSuperpowerState.withError preserves active workflow fields', () {
  final active = ProjectSuperpowerState.fromJson({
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
    const SuperpowerValidationError(
      code: 'superpower_refresh_failed',
      message: 'Superpower refresh failed',
    ),
  );

  expect(failed.active, isTrue);
  expect(failed.skill, 'brainstorming');
  expect(failed.status, 'active');
  expect(failed.nextRequired, 'context_explored');
  expect(failed.milestones['context_explored'], isFalse);
  expect(failed.availableActions, hasLength(1));
  expect(failed.lastError?.code, 'superpower_refresh_failed');
  expect(failed.lastError?.message, 'Superpower refresh failed');
});

test('ProjectSuperpowerState.withoutError clears stale errors', () {
  const errored = ProjectSuperpowerState(
    projectId: 'proj-1',
    active: true,
    skill: 'brainstorming',
    status: 'active',
    blocked: true,
    nextRequired: 'context_explored',
    milestones: {'context_explored': false},
    availableActions: [],
    lastError: SuperpowerValidationError(
      code: 'superpower_start_failed',
      message: 'Superpower start failed',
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
flutter test test/runtime_models_test.dart --plain-name 'ProjectSuperpowerState.withError preserves active workflow fields'
```

Expected: FAIL with an error that `withError` is not defined for `ProjectSuperpowerState`.

- [x] **Step 3: Add helper methods to `ProjectSuperpowerState`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, inside `class ProjectSuperpowerState` after the field declarations, add:

```dart
  ProjectSuperpowerState copyWith({
    String? projectId,
    bool? active,
    String? skill,
    String? status,
    bool? blocked,
    String? nextRequired,
    Map<String, bool>? milestones,
    List<SuperpowerActionItem>? availableActions,
    String? specPath,
    String? specCommit,
    String? message,
    SuperpowerValidationError? lastError,
    bool clearLastError = false,
  }) {
    return ProjectSuperpowerState(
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

  ProjectSuperpowerState withError(SuperpowerValidationError error) {
    return copyWith(lastError: error);
  }

  ProjectSuperpowerState withoutError() {
    return copyWith(clearLastError: true);
  }
```

- [x] **Step 4: Run tests to verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'ProjectSuperpowerState.withError preserves active workflow fields'
flutter test test/runtime_models_test.dart --plain-name 'ProjectSuperpowerState.withoutError clears stale errors'
```

Expected: both tests PASS.

- [ ] **Step 5: Commit Task 1**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: add superpower state error helpers"
```

## Task 2: Add typed Superpower SSE event parsing

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart:1489-1538`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Write failing tests for ready and state SSE frames**

Append these tests to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('ProjectSuperpowerStreamEvent parses ready frames without state', () {
  final event = ProjectSuperpowerStreamEvent.fromSseFrame(
    'event: ready\n'
    'data: {"project_id":"proj-1"}',
  );

  expect(event.type, 'ready');
  expect(event.projectId, 'proj-1');
  expect(event.state, isNull);
  expect(event.connected, isTrue);
});

test('ProjectSuperpowerStreamEvent parses state frames', () {
  final event = ProjectSuperpowerStreamEvent.fromSseFrame(
    'event: superpower_state_changed\n'
    'data: {"type":"superpower_state_changed","project_id":"proj-1","state":{"project_id":"proj-1","active":true,"skill":"brainstorming","status":"active","blocked":true,"next_required":"context_explored","milestones":{"context_explored":false}}}',
  );

  expect(event.type, 'superpower_state_changed');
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
flutter test test/runtime_models_test.dart --plain-name 'ProjectSuperpowerStreamEvent parses ready frames without state'
```

Expected: FAIL with an error that `ProjectSuperpowerStreamEvent` is not defined.

- [x] **Step 3: Add `ProjectSuperpowerStreamEvent` model**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, after `class SuperpowerValidationError`, add:

```dart
class ProjectSuperpowerStreamEvent {
  const ProjectSuperpowerStreamEvent({
    required this.type,
    required this.projectId,
    required this.connected,
    this.state,
  });

  factory ProjectSuperpowerStreamEvent.fromSseFrame(String frame) {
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
      return ProjectSuperpowerStreamEvent(
        type: eventType,
        projectId: '',
        connected: eventType == 'ready',
      );
    }
    final decoded = _jsonMap(jsonDecode(dataLines));
    final stateJson = decoded['state'];
    return ProjectSuperpowerStreamEvent(
      type: _string(decoded['type']).isEmpty ? eventType : _string(decoded['type']),
      projectId: _string(decoded['project_id']),
      connected: true,
      state: stateJson == null ? null : ProjectSuperpowerState.fromJson(stateJson),
    );
  }

  final String type;
  final String projectId;
  final bool connected;
  final ProjectSuperpowerState? state;
}
```

- [x] **Step 4: Add event stream API while preserving existing state stream API**

In `TasteCodeApi`, replace `streamProjectSuperpower` with these two methods:

```dart
  Stream<ProjectSuperpowerStreamEvent> streamProjectSuperpowerEvents(
      String projectId) async* {
    final client = _streamClientFactory();
    final request = http.Request(
      'GET',
      _uri(
        '/api/gateway/projects/${Uri.encodeComponent(projectId)}/superpower/events',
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
          yield ProjectSuperpowerStreamEvent.fromSseFrame(frame);
        }
      }
    } finally {
      client.close();
    }
  }

  Stream<ProjectSuperpowerState> streamProjectSuperpower(String projectId) {
    return streamProjectSuperpowerEvents(projectId)
        .where((event) => event.state != null)
        .map((event) => event.state!);
  }
```

- [x] **Step 5: Run parser tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'ProjectSuperpowerStreamEvent parses ready frames without state'
flutter test test/runtime_models_test.dart --plain-name 'ProjectSuperpowerStreamEvent parses state frames'
```

Expected: both tests PASS.

- [x] **Step 6: Commit Task 2**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: parse superpower stream events"
```

## Task 3: Extract pure Superpower lifecycle reducer helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Create: `clients/flutter/tastecode_ui/test/superpower_state_lifecycle_test.dart`

- [x] **Step 1: Write failing lifecycle helper tests**

Create `clients/flutter/tastecode_ui/test/superpower_state_lifecycle_test.dart` with:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

ProjectSuperpowerState activeBrainstormingState() {
  return ProjectSuperpowerState.fromJson({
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
  test('applySuperpowerRestState clears stale errors from successful state', () {
    final previous = activeBrainstormingState().withError(
      const SuperpowerValidationError(
        code: 'superpower_refresh_failed',
        message: 'Superpower refresh failed',
      ),
    );

    final next = applySuperpowerRestState(previous, activeBrainstormingState());

    expect(next.active, isTrue);
    expect(next.lastError, isNull);
  });

  test('preserveSuperpowerStateOnFailure keeps active state and attaches error', () {
    final previous = activeBrainstormingState();

    final next = preserveSuperpowerStateOnFailure(
      previous,
      code: 'superpower_refresh_failed',
      message: 'Superpower refresh failed',
    );

    expect(next.active, isTrue);
    expect(next.skill, 'brainstorming');
    expect(next.lastError?.code, 'superpower_refresh_failed');
  });

  test('superpower tab should open for active REST state', () {
    expect(shouldOpenSuperpowerTabForState(activeBrainstormingState()), isTrue);
    expect(shouldOpenSuperpowerTabForState(const ProjectSuperpowerState.inactive()), isFalse);
  });
}
```

- [x] **Step 2: Run tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/superpower_state_lifecycle_test.dart
```

Expected: FAIL because the helper functions are not defined.

- [x] **Step 3: Add pure helper functions**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, after `ProjectSuperpowerStreamEvent`, add:

```dart
ProjectSuperpowerState applySuperpowerRestState(
  ProjectSuperpowerState previous,
  ProjectSuperpowerState next,
) {
  return next.withoutError();
}

ProjectSuperpowerState preserveSuperpowerStateOnFailure(
  ProjectSuperpowerState previous, {
  required String code,
  required String message,
}) {
  return previous.withError(SuperpowerValidationError(
    code: code,
    message: message,
  ));
}

bool shouldOpenSuperpowerTabForState(ProjectSuperpowerState state) {
  return state.active;
}
```

- [x] **Step 4: Run lifecycle tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/superpower_state_lifecycle_test.dart
```

Expected: PASS.

- [x] **Step 5: Commit Task 3**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/superpower_state_lifecycle_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover superpower state lifecycle helpers"
```

## Task 4: Update Flutter app lifecycle to use REST-authoritative state

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart:1760-1845`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart:2814-2830`

- [x] **Step 1: Update `_loadProjectSuperpower` failure behavior**

In `clients/flutter/tastecode_ui/lib/main.dart`, replace the `catch` block in `_loadProjectSuperpower` with:

```dart
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _superpowerConnected = false;
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_refresh_failed',
          message: 'Superpower refresh failed',
        );
      });
    }
```

- [x] **Step 2: Update `_subscribeProjectSuperpower` to consume typed events**

Replace `_subscribeProjectSuperpower` with:

```dart
  void _subscribeProjectSuperpower(String projectID) {
    unawaited(_superpowerSubscription?.cancel());
    _superpowerSubscription = _api.streamProjectSuperpowerEvents(projectID).listen(
      (event) {
        if (!mounted) {
          return;
        }
        setState(() {
          if (event.connected) {
            _superpowerConnected = true;
          }
          final state = event.state;
          if (state != null) {
            _applyProjectSuperpowerState(state);
          }
        });
      },
      onError: (_) {
        if (!mounted) {
          return;
        }
        setState(() => _superpowerConnected = false);
      },
      onDone: () {
        if (!mounted) {
          return;
        }
        setState(() => _superpowerConnected = false);
      },
    );
  }
```

- [x] **Step 3: Update `_startProjectSuperpower` success and failure behavior**

Replace `_startProjectSuperpower` with:

```dart
  Future<void> _startProjectSuperpower() async {
    final projectID = _selectedGatewayProjectID();
    if (projectID.isEmpty) {
      return;
    }
    setState(() => _superpowerBusy = true);
    try {
      final state = await _api.startProjectSuperpower(projectID);
      if (!mounted) {
        return;
      }
      setState(() {
        _rightPanelVisible = true;
        _superpowerTabOpen = true;
        _reviewMode = ReviewPanelMode.superpower;
        _applyProjectSuperpowerState(state);
      });
      _subscribeProjectSuperpower(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_start_failed',
          message: 'Superpower start failed',
        );
      });
    } finally {
      if (mounted) {
        setState(() => _superpowerBusy = false);
      }
    }
  }
```

- [x] **Step 4: Update `_applyProjectSuperpowerState` to clear stale errors from successful REST/SSE state**

Replace `_applyProjectSuperpowerState` with:

```dart
  void _applyProjectSuperpowerState(ProjectSuperpowerState state) {
    _projectSuperpower = applySuperpowerRestState(_projectSuperpower, state);
    if (shouldOpenSuperpowerTabForState(state)) {
      _superpowerTabOpen = true;
      if (_uiMode == TasteCodeUIMode.superpower) {
        _reviewMode = ReviewPanelMode.superpower;
      }
    }
  }
```

- [x] **Step 5: Update milestone failure behavior**

In `_requestProjectSuperpowerMilestone`, add a `catch` before `finally`:

```dart
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_milestone_failed',
          message: 'Superpower milestone update failed',
        );
      });
```

- [x] **Step 6: Update approval failure behavior**

In `_approveProjectSuperpower`, add a `catch` before `finally`:

```dart
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_approval_failed',
          message: 'Superpower approval failed',
        );
      });
```

- [x] **Step 7: Run Dart analyzer for edited files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze lib/main.dart lib/src/data/runtime_models.dart
```

Expected: no new errors from the edited Superpower code.

- [x] **Step 8: Run focused Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/superpower_state_lifecycle_test.dart test/superpower_panel_test.dart test/right_panel_tabs_test.dart
```

Expected: PASS.

- [x] **Step 9: Commit Task 4**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/main.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/superpower_state_lifecycle_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: keep superpower state independent of live stream"
```

## Task 5: Add gateway start-then-fetch regression test

**Files:**
- Modify: `go/internal/gateway/server_superpower_test.go`

- [x] **Step 1: Write failing or regression test for start then fetch**

Add this test after `TestServerSuperpowerStartMilestoneAndApprove` in `go/internal/gateway/server_superpower_test.go`:

```go
func TestServerSuperpowerStartThenFetchReturnsActiveState(t *testing.T) {
	server, credential, project := newSuperpowerServerFixture(t)

	startReq := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/"+string(project.ID)+"/superpower/start", bytes.NewBufferString(`{"skill":"brainstorming"}`))
	startReq.Header.Set("Authorization", "Bearer "+credential)
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d body=%s", startRec.Code, startRec.Body.String())
	}

	fetchReq := httptest.NewRequest(http.MethodGet, "/api/gateway/projects/"+string(project.ID)+"/superpower", nil)
	fetchReq.Header.Set("Authorization", "Bearer "+credential)
	fetchRec := httptest.NewRecorder()
	server.ServeHTTP(fetchRec, fetchReq)
	if fetchRec.Code != http.StatusOK {
		t.Fatalf("fetch status = %d body=%s", fetchRec.Code, fetchRec.Body.String())
	}

	var state SuperpowerProjectState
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
go test ./internal/gateway -run 'TestServerSuperpowerStartThenFetchReturnsActiveState|TestServerSuperpowerStartMilestoneAndApprove|TestServerSuperpowerEventsOnce'
```

Expected: PASS. If this fails, fix the gateway persistence/project-ID defect before continuing, keeping changes limited to the failing behavior.

- [x] **Step 3: Commit Task 5**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/gateway/server_superpower_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "test: verify superpower start fetch consistency"
```

## Task 6: Final verification

**Files:**
- No new code files unless prior tests exposed defects.

- [x] **Step 1: Run focused Flutter test suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/superpower_state_lifecycle_test.dart test/superpower_panel_test.dart test/right_panel_tabs_test.dart
```

Expected: PASS.

- [x] **Step 2: Run focused Go gateway tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run Superpower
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
Implemented Superpower live state reliability:
- REST Start/Refresh/action state is applied immediately.
- SSE ready/state events are parsed separately.
- SSE disconnect preserves active workflow state.
- Gateway start->fetch consistency is covered.

Verification:
- flutter test runtime_models/superpower_state_lifecycle/superpower_panel/right_panel_tabs: PASS
- go test ./internal/gateway -run Superpower: PASS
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
- `ProjectSuperpowerState.withError`, `withoutError`, and `copyWith` are introduced before helpers use them.
- `ProjectSuperpowerStreamEvent` is introduced before `streamProjectSuperpowerEvents` and `_subscribeProjectSuperpower` use it.
- Lifecycle helper names match all later task references.
