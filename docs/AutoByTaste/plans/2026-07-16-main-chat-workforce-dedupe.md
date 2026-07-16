# Main Chat Workforce Dedupe Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Prevent duplicate `worked for {time}` workforce cards in the main chat conversation/right workforce panel for one active running assistant turn.

**Architecture:** Keep the fix in the data projection used by the main chat UI: `turnWorkSummariesForChat`. Add focused tests first in `runtime_models_test.dart`, then add private helper predicates in `runtime_chat_workforce_scope.dart` that suppress message-backed workforce summaries when they duplicate the active assistant's running workforce without changing strict message identity or completed-history rendering.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode runtime model classes (`ChatConversation`, `ChatMessage`, `RuntimeWorkforce`).

---

## File map

- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Owns runtime model unit tests, including the existing `turn work summaries` group and `_testWorkforce` helper.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_workforce_scope.dart`
  - Owns `ChatTurnWorkSummary`, `turnWorkSummariesForChat`, and workforce scoping helpers. Add private duplicate-detection helpers here.
- Do not modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
  - Reconciliation helpers remain unchanged for this fix.
- Do not modify: completed-history widgets/data helpers.
  - The bug scope excludes completed-history worked-tab rendering.

## Validation commands

Run commands from the Flutter app directory:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Optional broader validation after the focused test passes:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/completed_history_worked_card_test.dart
```

---

### Task 1: Add failing regression tests for active workforce summary dedupe

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add the missing regression tests**

In `void _turnWorkSummaryTests()`, inside `group('turn work summaries', () { ... })`, add these tests after the existing test named `dedupes active assistant work against same persisted backend turn` and before `skips plain text-only assistant turns`:

```dart
    test('dedupes active assistant work against refreshed projection without backend identity',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true;
      final active = ChatMessage.assistant(
        'live streamed answer with more detail',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:05Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      final refreshedProjection = ChatMessage.assistant(
        '',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      chat.messages.addAll([
        ChatMessage.user('background prompt'),
        refreshedProjection,
      ]);
      chat.activeAssistant = active;

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(1));
      expect(summaries.single.active, isTrue);
      expect(summaries.single.message, same(active));
      expect(summaries.single.workforce.teamIds, ['team-active']);
    });

    test('keeps separate active and historical workforce turns with different workforce identity',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true;
      final historical = ChatMessage.assistant(
        'previous answer',
        startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
      )
        ..completedAt = DateTime.parse('2026-07-15T00:00:08Z')
        ..workforce = _testWorkforce('team-history', 'agent-history', 'completed');
      final active = ChatMessage.assistant(
        'live answer',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:01:00Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      chat.messages.addAll([
        ChatMessage.user('previous prompt'),
        historical,
        ChatMessage.user('active prompt'),
      ]);
      chat.activeAssistant = active;

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(2));
      expect(summaries.first.message, same(active));
      expect(summaries.first.active, isTrue);
      expect(summaries.first.workforce.teamIds, ['team-active']);
      expect(summaries.last.message, same(historical));
      expect(summaries.last.active, isFalse);
      expect(summaries.last.workforce.teamIds, ['team-history']);
    });

    test('keeps active and message workforce summaries with conflicting backend ids',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true;
      final messageBacked = ChatMessage.assistant(
        'other backend answer',
        id: 'msg-other',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      final active = ChatMessage.assistant(
        'active backend answer',
        id: 'msg-active',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:05Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      chat.messages.addAll([
        ChatMessage.user('prompt'),
        messageBacked,
      ]);
      chat.activeAssistant = active;

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(2));
      expect(summaries.first.message, same(active));
      expect(summaries.last.message, same(messageBacked));
    });

    test('keeps active and message workforce summaries with conflicting backend seq values',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true;
      final messageBacked = ChatMessage.assistant(
        'other sequenced answer',
        seq: 2,
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      final active = ChatMessage.assistant(
        'active sequenced answer',
        seq: 4,
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:05Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      chat.messages.addAll([
        ChatMessage.user('prompt'),
        messageBacked,
      ]);
      chat.activeAssistant = active;

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(2));
      expect(summaries.first.message, same(active));
      expect(summaries.last.message, same(messageBacked));
    });
```

- [ ] **Step 2: Run the focused tests and verify the new regression fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "dedupes active assistant work against refreshed projection without backend identity"
```

Expected result before implementation: FAIL. The failure should report that the summaries list has length 2 instead of 1.

- [ ] **Step 3: Commit the failing tests only**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add -- clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover main chat active workforce dedupe" -- clients/flutter/tastecode_ui/test/runtime_models_test.dart
```

Expected result: a commit containing only the regression tests. If repository policy rejects committing failing tests, skip this commit and include the tests with Task 2's implementation commit.

---

### Task 2: Dedupe active assistant workforce projections in `turnWorkSummariesForChat`

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_workforce_scope.dart`
- Test: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Update the message-scan skip condition**

In `turnWorkSummariesForChat`, replace the existing active-assistant skip condition:

```dart
    if (identical(message, activeAssistant) ||
        activeAssistant != null &&
            _chatMessagesRepresentSameBackendMessage(
                message, activeAssistant)) {
      continue;
    }
```

with:

```dart
    if (activeAssistant != null &&
        _messageDuplicatesActiveWorkSummary(message, activeAssistant)) {
      continue;
    }
```

This single call will include the existing identity and strict backend identity checks.

- [ ] **Step 2: Add the active-work duplicate helper**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_workforce_scope.dart`, add the following private helpers immediately after `turnWorkSummariesForChat` and before `trackedWorkforceForChat`:

```dart
bool _messageDuplicatesActiveWorkSummary(
  ChatMessage message,
  ChatMessage activeAssistant,
) {
  if (identical(message, activeAssistant) ||
      _chatMessagesRepresentSameBackendMessage(message, activeAssistant)) {
    return true;
  }
  if (message.role != MessageRole.assistant ||
      activeAssistant.role != MessageRole.assistant ||
      activeAssistant.turnDone) {
    return false;
  }
  final messageWorkforce = message.workforce;
  final activeWorkforce = activeAssistant.workforce;
  if (messageWorkforce == null ||
      messageWorkforce.isEmpty ||
      activeWorkforce == null ||
      activeWorkforce.isEmpty) {
    return false;
  }
  final messageId = message.id.trim();
  final activeId = activeAssistant.id.trim();
  if (messageId.isNotEmpty && activeId.isNotEmpty && messageId != activeId) {
    return false;
  }
  if (message.seq > 0 &&
      activeAssistant.seq > 0 &&
      message.seq != activeAssistant.seq) {
    return false;
  }
  return _workforcesOverlapForActiveSummaryDedupe(
    messageWorkforce,
    activeWorkforce,
  );
}

bool _workforcesOverlapForActiveSummaryDedupe(
  RuntimeWorkforce a,
  RuntimeWorkforce b,
) {
  final aSource = a.source.trim().toLowerCase();
  final bSource = b.source.trim().toLowerCase();
  if (aSource.isNotEmpty && aSource == bSource) {
    return true;
  }
  if (_setsOverlap(_workforceTeamTokens(a), _workforceTeamTokens(b))) {
    return true;
  }
  if (_setsOverlap(_workforceAgentTokens(a), _workforceAgentTokens(b))) {
    return true;
  }
  return false;
}

Set<String> _workforceTeamTokens(RuntimeWorkforce workforce) {
  return workforce.teams
      .map((team) => team.teamId.trim().toLowerCase())
      .where((teamId) => teamId.isNotEmpty)
      .toSet();
}

Set<String> _workforceAgentTokens(RuntimeWorkforce workforce) {
  final tokens = <String>{};
  for (final team in workforce.teams) {
    for (final agent in team.agents) {
      final agentId = agent.agentId.trim().toLowerCase();
      if (agentId.isNotEmpty) {
        tokens.add(agentId);
      }
    }
  }
  for (final agent in workforce.agents) {
    final agentId = agent.agentId.trim().toLowerCase();
    if (agentId.isNotEmpty) {
      tokens.add(agentId);
    }
  }
  return tokens;
}

bool _setsOverlap(Set<String> a, Set<String> b) {
  if (a.isEmpty || b.isEmpty) {
    return false;
  }
  for (final item in a) {
    if (b.contains(item)) {
      return true;
    }
  }
  return false;
}
```

Design notes for the implementer:

- `activeAssistant.turnDone` is the running-turn gate. Completed active messages do not use the broader heuristic.
- Different non-empty ids or different non-zero seq values are strong conflicts and must keep both summaries.
- Source/team/agent overlap is enough to dedupe only after passing the running active assistant and no-conflict gates.

- [ ] **Step 3: Format the changed files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/data/runtime_chat_workforce_scope.dart test/runtime_models_test.dart
```

Expected result: formatter completes and prints the formatted file paths if changes were made.

- [ ] **Step 4: Run the focused test that failed in Task 1**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "dedupes active assistant work against refreshed projection without backend identity"
```

Expected result: PASS.

- [ ] **Step 5: Run all turn work summary tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "turn work summaries"
```

Expected result: PASS for every test in the `turn work summaries` group, including the pre-existing tests and the new conflict-preservation tests.

- [ ] **Step 6: Commit implementation and tests**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add -- clients/flutter/tastecode_ui/lib/src/data/runtime_chat_workforce_scope.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: dedupe active chat workforce summaries" -- clients/flutter/tastecode_ui/lib/src/data/runtime_chat_workforce_scope.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
```

Expected result: a commit containing the helper and the tests. If Task 1's failing-test commit was skipped, this commit includes both test and implementation changes.

---

### Task 3: Validate completed-history behavior remains isolated

**Files:**
- Test only: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test only: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart`

- [ ] **Step 1: Run runtime model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected result: PASS.

- [ ] **Step 2: Run completed-history worked-card tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_history_worked_card_test.dart
```

Expected result: PASS. This validates the fix did not require or introduce completed-history worked-tab changes.

- [ ] **Step 3: Inspect the final diff for scope control**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat HEAD~1..HEAD
git -C /Users/dev/autobytaste/taste-code diff -- clients/flutter/tastecode_ui/lib/src/data/runtime_chat_workforce_scope.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
```

Expected result: the implementation diff is limited to `runtime_chat_workforce_scope.dart` and `runtime_models_test.dart`. If a failing-test-only commit exists from Task 1, inspect `HEAD~2..HEAD` instead for the combined task scope.

- [ ] **Step 4: Record validation in the implementation summary**

When reporting completion, include this checklist with actual command results:

```text
Validation:
- flutter test test/runtime_models_test.dart: PASS
- flutter test test/completed_history_worked_card_test.dart: PASS

Scope:
- Changed runtime workforce summary projection only.
- Did not change completed-history rendering code.
- Did not change chat reconciliation code.
```

---

## Self-review

- Spec coverage: Task 1 covers active-only duplicate projection, historical preservation, and backend identity conflicts. Task 2 implements source-level dedupe in `turnWorkSummariesForChat`. Task 3 validates completed-history isolation and scope.
- Completeness scan: no incomplete implementation steps remain; code snippets and commands are explicit.
- Type consistency: all snippets use existing public types and fields: `ChatConversation`, `ChatMessage`, `RuntimeWorkforce`, `RuntimeWorkforceTeam.teamId`, `RuntimeWorkforceAgent.agentId`, `turnDone`, `id`, `seq`, and `workforce`.
