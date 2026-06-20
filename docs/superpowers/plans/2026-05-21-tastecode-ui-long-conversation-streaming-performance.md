# TasteCode UI Long Conversation Streaming Performance Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Keep macOS `tastecode_ui` responsive during active streaming turns in 20+ assistant-turn conversations by isolating active assistant row updates from whole-conversation rebuilds.

**Architecture:** Extend the existing chat performance governor with an explicit active-turn scoped update decision. Add a dedicated active-turn revision notifier in `_TasteCodeHomeState`, pass it into the conversation surface, and wrap only the latest running assistant row with that notifier. Route high-frequency active progress events through in-place model mutation plus active-row notification, while terminal/structural events keep the existing full conversation refresh path.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `ChatPerformancePolicy`, `ChatPerformanceGovernor`, `_TasteCodeHomeState`, `_TasteCodeConversationSurface`, `_MessageView`.

---

## File structure

- Modify `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
  - Add an update-scope enum for governor decisions.
  - Lower long-conversation thresholds to match the observed 20 assistant-turn pressure point.
  - Classify high-frequency active progress events as active-turn scoped under pressure.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
  - Add and dispose an active-turn `ValueNotifier<int>`.
  - Keep the notifier private to home state and pass it through existing adapter/surface boundaries.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`
  - Add `_notifyActiveTurnChanged(ChatConversation chat)` for active-row scoped rebuilds.
  - Keep `_notifyActiveConversationChanged()` for full transcript/structural updates.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
  - Pass the active-turn revision notifier to `_TasteCodeConversationSurface`.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
  - Add the active-turn revision parameter.
  - Wrap only the latest running assistant row in a `ValueListenableBuilder`.
  - Keep stable rows behind `RepaintBoundary`.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
  - Make pending text flushes able to notify active-turn scope instead of full conversation scope when requested.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
  - Route eligible progress events through scoped in-place mutation and active-row notification.
  - Keep terminal, structural, right-panel, diff, ask, error, stopped, and done behavior on the full refresh path.

- Modify `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
  - Add threshold/update-scope tests.

- Modify `clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart`
  - Add governor contract tests for active-turn scoped progress and terminal full refresh.

- Create `clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart`
  - Add widget tests proving active turn updates do not rebuild completed rows and still upgrade to rich completed rendering.

---

### Task 1: Add governor update-scope tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
- Modify: `clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart`

- [ ] **Step 1: Add policy threshold test for 20 assistant turns**

Append this test inside the existing `group('ChatPerformancePolicy', () { ... })` in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
    test('classifies 20 assistant turns as long conversation pressure', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-20-assistant-turns',
        messageCount: 41,
        userMessageCount: 21,
        assistantMessageCount: 20,
        totalRetainedTextChars: 64000,
        activeAssistantTextChars: 1200,
        queuedInputCount: 0,
        busy: false,
        pendingStreamTextChars: 0,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 18,
      );

      final decision = policy.evaluate(snapshot);

      expect(decision.pressure, ChatPerformancePressure.longConversation);
      expect(decision.deferLatestAssistantRichContent, isFalse);
      expect(decision.relaxStreamFlushCadence, isFalse);
    });
```

- [ ] **Step 2: Add governor scoped progress test**

Append this test inside `group('ChatPerformanceGovernor integration contracts', () { ... })` in `clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart`:

```dart
    test('high-pressure active progress uses active turn update scope', () {
      const governor = ChatPerformanceGovernor();
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-active-progress',
        messageCount: 41,
        userMessageCount: 21,
        assistantMessageCount: 20,
        totalRetainedTextChars: 64000,
        activeAssistantTextChars: 24000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 2048,
        hydratedConversationCount: 1,
        cachedSummaryCount: 2,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 36,
      );

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.tool,
        chatActive: true,
        userNearBottom: true,
      );

      expect(decision.policy.pressure,
          ChatPerformancePressure.streamingHighPressure);
      expect(decision.conversationUpdateScope,
          ChatPerformanceConversationUpdateScope.activeTurn);
      expect(decision.notifyActiveConversation, isFalse);
      expect(decision.notifyActiveTurn, isTrue);
      expect(decision.notifySummaries, isFalse);
      expect(decision.scrollAction, ChatPerformanceScrollAction.coalesce);
    });
```

- [ ] **Step 3: Add terminal full-refresh scope assertion**

In the existing `terminal governor decisions require immediate flush` test in `clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart`, add these expectations inside the loop after `expect(decision.notifyActiveConversation, isTrue, reason: kind.name);`:

```dart
        expect(
          decision.conversationUpdateScope,
          ChatPerformanceConversationUpdateScope.full,
          reason: kind.name,
        );
        expect(decision.notifyActiveTurn, isFalse, reason: kind.name);
```

- [ ] **Step 4: Run tests to verify they fail before implementation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart test/conversation_governor_streaming_test.dart
```

Expected: FAIL because `ChatPerformanceConversationUpdateScope`, `conversationUpdateScope`, and `notifyActiveTurn` do not exist yet, and the 20-assistant-turn threshold still uses the old limits.

- [ ] **Step 5: Commit failing tests**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): cover active turn streaming pressure policy"
```

---

### Task 2: Implement governor update scope and threshold tuning

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart`

- [ ] **Step 1: Add the update-scope enum**

In `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`, after `enum ChatPerformanceScrollAction`, add:

```dart
enum ChatPerformanceConversationUpdateScope {
  full,
  activeTurn,
}
```

- [ ] **Step 2: Extend `ChatPerformanceGovernorDecision` fields**

In the `ChatPerformanceGovernorDecision` constructor, add required fields:

```dart
    required this.conversationUpdateScope,
    required this.notifyActiveTurn,
```

In the class body, add:

```dart
  final ChatPerformanceConversationUpdateScope conversationUpdateScope;
  final bool notifyActiveTurn;
```

In `toLogFields()`, add:

```dart
        'conversationUpdateScope': conversationUpdateScope.name,
        'notifyActiveTurn': notifyActiveTurn,
```

- [ ] **Step 3: Lower policy thresholds**

In the `ChatPerformancePolicy` constructor defaults, change the thresholds to:

```dart
    this.longConversationMessageThreshold = 40,
    this.longConversationAssistantThreshold = 20,
    this.longConversationVisibleMessageThreshold = 32,
```

Leave `longConversationTextThreshold`, streaming text thresholds, markdown threshold, and stream delays unchanged for this pass.

- [ ] **Step 4: Compute update scope in governor evaluation**

In `ChatPerformanceGovernor.evaluate`, after `final highPressureProgress = ...;`, add:

```dart
    final useActiveTurnScope = chatActive &&
        highPressureProgress &&
        !terminal &&
        _eventCanUseActiveTurnScope(eventKind);
    final conversationUpdateScope = useActiveTurnScope
        ? ChatPerformanceConversationUpdateScope.activeTurn
        : ChatPerformanceConversationUpdateScope.full;
```

Replace the existing `final notifyActive = chatActive;` with:

```dart
    final notifyActive = chatActive &&
        conversationUpdateScope == ChatPerformanceConversationUpdateScope.full;
    final notifyActiveTurn = chatActive &&
        conversationUpdateScope == ChatPerformanceConversationUpdateScope.activeTurn;
```

Change the `notifySummaries` calculation to:

```dart
    final notifySummaries = !chatActive ||
        terminal ||
        eventKind == ChatPerformanceEventKind.ask ||
        (progress && !highPressureProgress);
```

When constructing `ChatPerformanceGovernorDecision`, pass:

```dart
      conversationUpdateScope: conversationUpdateScope,
      notifyActiveTurn: notifyActiveTurn,
```

- [ ] **Step 5: Add the active-turn-scope event helper**

Inside `ChatPerformanceGovernor`, below `_eventIsProgress`, add:

```dart
  bool _eventCanUseActiveTurnScope(ChatPerformanceEventKind eventKind) {
    switch (eventKind) {
      case ChatPerformanceEventKind.tool:
      case ChatPerformanceEventKind.reasoning:
      case ChatPerformanceEventKind.compaction:
      case ChatPerformanceEventKind.heartbeat:
      case ChatPerformanceEventKind.other:
        return true;
      case ChatPerformanceEventKind.text:
      case ChatPerformanceEventKind.ask:
      case ChatPerformanceEventKind.done:
      case ChatPerformanceEventKind.error:
      case ChatPerformanceEventKind.stopped:
        return false;
    }
  }
```

`text` stays outside this helper because text updates already enter through the pending-text flush path; Task 4 will make that flush active-row scoped under pressure.

- [ ] **Step 6: Run targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart test/conversation_governor_streaming_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit governor changes**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): classify high pressure streaming updates"
```

---

### Task 3: Add active-turn notifier and row-isolation widget test

**Files:**
- Create: `clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`

- [ ] **Step 1: Add the failing widget test file**

Create `clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart` with:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

class _BuildCounter extends StatelessWidget {
  const _BuildCounter({
    required this.label,
    required this.onBuild,
  });

  final String label;
  final VoidCallback onBuild;

  @override
  Widget build(BuildContext context) {
    onBuild();
    return Text(label);
  }
}

void main() {
  testWidgets('active turn revision rebuilds only active row subtree',
      (tester) async {
    final activeTurnRevision = ValueNotifier<int>(0);
    addTearDown(activeTurnRevision.dispose);
    var stableBuilds = 0;
    var activeBuilds = 0;

    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: ListView(
            children: [
              RepaintBoundary(
                child: _BuildCounter(
                  label: 'completed assistant row',
                  onBuild: () => stableBuilds += 1,
                ),
              ),
              ActiveTurnRevisionBuilder(
                revision: activeTurnRevision,
                childBuilder: (context) => _BuildCounter(
                  label: 'active assistant row',
                  onBuild: () => activeBuilds += 1,
                ),
              ),
            ],
          ),
        ),
      ),
    );

    expect(stableBuilds, 1);
    expect(activeBuilds, 1);

    activeTurnRevision.value += 1;
    await tester.pump();

    expect(stableBuilds, 1);
    expect(activeBuilds, 2);
  });
}
```

- [ ] **Step 2: Run the new test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_active_turn_isolation_test.dart
```

Expected: FAIL because `ActiveTurnRevisionBuilder` does not exist.

- [ ] **Step 3: Add active-turn notifier to home state**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`, near `_activeConversationRevision`, add:

```dart
  final _activeTurnRevision = ValueNotifier<int>(0);
```

In `dispose()`, after `_activeConversationRevision.dispose();`, add:

```dart
    _activeTurnRevision.dispose();
```

- [ ] **Step 4: Add scoped notification helper**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`, after `_notifyActiveConversationChanged()`, add:

```dart
  void _notifyActiveTurnChanged(ChatConversation chat) {
    if (!mounted || !_chatIsActive(chat)) {
      return;
    }
    _activeTurnRevision.value += 1;
  }
```

- [ ] **Step 5: Pass notifier through the adapter**

In `_buildConversationSurface()` in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`, add the argument to `_TasteCodeConversationSurface`:

```dart
      activeTurnRevision: _activeTurnRevision,
```

Place it next to the existing `revision: _activeConversationRevision,` argument.

- [ ] **Step 6: Add surface constructor field and exported builder**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`, add this top-level widget before `_TasteCodeConversationSurface`:

```dart
@visibleForTesting
class ActiveTurnRevisionBuilder extends StatelessWidget {
  const ActiveTurnRevisionBuilder({
    super.key,
    required this.revision,
    required this.childBuilder,
  });

  final ValueListenable<int> revision;
  final WidgetBuilder childBuilder;

  @override
  Widget build(BuildContext context) {
    return ValueListenableBuilder<int>(
      valueListenable: revision,
      builder: (context, _, __) => childBuilder(context),
    );
  }
}
```

Add the field to `_TasteCodeConversationSurface`:

```dart
    required this.activeTurnRevision,
```

and:

```dart
  final ValueListenable<int> activeTurnRevision;
```

- [ ] **Step 7: Wrap only the latest running assistant row**

In `_TasteCodeConversationSurface` itemBuilder, replace:

```dart
                    if (!stableRow) {
                      return row;
                    }
                    return RepaintBoundary(child: row);
```

with:

```dart
                    if (!stableRow) {
                      return ActiveTurnRevisionBuilder(
                        revision: activeTurnRevision,
                        childBuilder: (_) => row,
                      );
                    }
                    return RepaintBoundary(child: row);
```

- [ ] **Step 8: Run the active-turn isolation test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_active_turn_isolation_test.dart
```

Expected: PASS.

- [ ] **Step 9: Run existing cheap streaming tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_cheap_streaming_test.dart test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS.

- [ ] **Step 10: Commit notifier and row wrapper**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): isolate active assistant row rebuilds"
```

---

### Task 4: Scope pending text flushes to active row under pressure

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`

- [ ] **Step 1: Inspect the existing flush method**

Open `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart` and find `_flushPendingAssistantText({required ChatConversation chat})` and `_flushPendingAssistantTextForTerminal(chat)`.

Expected current behavior: flushing pending text appends to the assistant and notifies the full active conversation path.

- [ ] **Step 2: Add a scoped flush parameter**

Change the signature of `_flushPendingAssistantText` to:

```dart
  void _flushPendingAssistantText({
    required ChatConversation chat,
    bool activeTurnOnly = false,
  }) {
```

Inside the method, after appending pending text to the assistant, replace the unconditional full active conversation notification with:

```dart
    if (activeTurnOnly) {
      _notifyActiveTurnChanged(chat);
    } else {
      _notifyActiveConversationChanged();
    }
```

Keep all existing buffer clearing and summary behavior unchanged.

- [ ] **Step 3: Keep terminal flushes full-refresh safe**

Ensure `_flushPendingAssistantTextForTerminal(chat)` calls:

```dart
    _flushPendingAssistantText(chat: chat, activeTurnOnly: false);
```

This preserves immediate terminal correctness for done/error/ask/stopped-style events.

- [ ] **Step 4: Route nonterminal text flushes through scoped decision**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`, where pending text is flushed after governor evaluation, change:

```dart
      _flushPendingAssistantTextForTerminal(chat);
```

for nonterminal progress-triggered flushes into logic equivalent to:

```dart
      if (decision.flushPendingTextNow ||
          event.type == 'ask' ||
          event.type == 'done' ||
          event.type == 'error') {
        _flushPendingAssistantTextForTerminal(chat);
      } else {
        _flushPendingAssistantText(
          chat: chat,
          activeTurnOnly: decision.notifyActiveTurn,
        );
      }
```

Keep `tool`, `reasoning`, `compaction`, `ui_error_summary`, and `ui_command` in the existing `shouldFlushPendingTextForEvent` set so text appears before those event blocks, but allow their flush to use active-turn scope when the governor chose active-turn scope.

- [ ] **Step 5: Run targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_governor_streaming_test.dart test/conversation_cheap_streaming_test.dart test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit scoped text flush**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): scope streaming text flushes to active row"
```

---

### Task 5: Route high-frequency progress events through active-row scoped mutation

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart`
- Test: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Add a helper for scoped progress event mutation**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`, add this helper near `_applyEventToChat`:

```dart
  bool _applyActiveTurnScopedProgressEvent(
    ChatConversation chat,
    RuntimeEvent event,
  ) {
    switch (event.type) {
      case 'reasoning':
        final reasoning = event.reasoning;
        if (reasoning.isEmpty) {
          return false;
        }
        final assistant = _ensureAssistantForChat(chat);
        if (assistant.usesLMStudioConversationDisplay) {
          _finishRunningToolsForChat(chat);
        }
        assistant.appendReasoning(reasoning);
        chat.status = 'reasoning';
        return true;
      case 'tool':
        final tool = event.tool;
        if (tool == null) {
          return false;
        }
        _ensureAssistantForChat(chat).upsertTool(tool);
        _upsertToolFeedForChat(chat, tool);
        if (chat.toolFeed.any((item) => item.running)) {
          chat.status = 'using tools';
        } else if (chat.status == 'using tools') {
          chat.status = 'tool complete';
        }
        return true;
      case 'token_speed':
        final speed = event.tokenSpeed;
        if (speed == null) {
          return false;
        }
        final parts = <String>[];
        if (speed.promptProcessingMs > 0) {
          parts.add('prompt ${speed.promptProcessingMs}ms');
        }
        if (speed.outputTokens > 0) {
          parts.add('${speed.outputTokens} out');
        }
        if (parts.isNotEmpty) {
          chat.status = parts.join(' / ');
          return true;
        }
        return false;
      case 'heartbeat':
        final status = chat.status.trim();
        if (status.isEmpty || status.startsWith('reconnecting')) {
          chat.status = 'running';
          return true;
        }
        return false;
      case 'compaction':
        final compaction = event.compaction;
        if (compaction != null) {
          _appendCompactionNoticeToChat(chat, compaction);
        }
        chat.status = 'compacting context; continuing';
        return true;
      default:
        return false;
    }
  }
```

Do not include `ask`, `done`, `error`, `ui_command`, `ui_error_summary`, `provider`, `context`, `AutoByTaste_state_changed`, `workforce`, or `finish` in this scoped helper. Those remain full-refresh because they affect shell state, right panel, prompt state, final transcript, or broader session state.

- [ ] **Step 2: Use the helper when governor chooses active-turn scope**

In `_applyEventToChat`, after pending text flushing and before the existing `if (event.type == 'ui_command')` block, add:

```dart
    if (decision.notifyActiveTurn) {
      final applied = _applyActiveTurnScopedProgressEvent(chat, event);
      if (applied) {
        _notifyActiveTurnChanged(chat);
        if (decision.notifySummaries) {
          _upsertSummaryForChat(chat);
        }
        if (decision.scrollAction != ChatPerformanceScrollAction.none) {
          _scrollToBottomIfActive(chat);
        }
        return;
      }
    }
```

The `applied == false` case falls through to the existing full `_setHomeState` switch path.

- [ ] **Step 3: Keep terminal and structural behavior unchanged**

Verify the existing switch cases for `ask`, `context`, `AutoByTaste_state_changed`, `provider`, `finish`, `workforce`, `ui_error_summary`, `error`, and `done` are still inside `_setHomeState` and still followed by `_upsertSummaryForChat(chat)` and `_scrollToBottomIfActive(chat)`.

- [ ] **Step 4: Run targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_governor_streaming_test.dart test/conversation_cheap_streaming_test.dart test/completed_tool_turn_summary_display_test.dart test/conversation_active_turn_isolation_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit scoped progress mutation**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): update streaming tool progress without full transcript rebuild"
```

---

### Task 6: Add regression coverage for full rich completion after scoped streaming

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`
- Modify: `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`

- [ ] **Step 1: Add completed-rich upgrade regression**

Append this widget test to `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`:

```dart
  testWidgets('running cheap text upgrades to rich markdown after completion',
      (tester) async {
    const text = '## Upgrade Heading\n\n- rendered after done';
    final message = ChatMessage.assistant(text, turnDone: false);

    await tester.pumpWidget(ConversationMessageTestHarness(
      message: message,
    ));
    await tester.pump();

    expect(find.textContaining('Upgrade Heading'), findsOneWidget);

    message.markTurnDone();
    await tester.pumpWidget(ConversationMessageTestHarness(
      message: message,
    ));
    await tester.pumpAndSettle();

    expect(find.text('Upgrade Heading'), findsOneWidget);
    expect(find.text('rendered after done'), findsOneWidget);
  });
```

- [ ] **Step 2: Add tool summary regression with running-to-done state**

Append this widget test to `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`:

```dart
  testWidgets('running scoped tool turn finalizes to completed summary safely',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.appendText('Inspecting before tool.');
    message.upsertTool(_tool(
      id: 'tool-finalize',
      running: true,
      output: '',
    ));

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.textContaining('Inspecting before tool.'), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);

    message.upsertTool(_tool(
      id: 'tool-finalize',
      running: false,
      output: 'RAW_TOOL_RESULT should stay hidden after finalize',
    ));
    message.appendText('Final answer after tool.');
    message.markTurnDone();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.textContaining('Final answer after tool.'), findsOneWidget);
    expect(find.textContaining('RAW_TOOL_RESULT', findRichText: true),
        findsNothing);
  });
```

- [ ] **Step 3: Run regression tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_cheap_streaming_test.dart test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS.

- [ ] **Step 4: Commit regression tests**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): preserve rich completed streaming turns"
```

---

### Task 7: Run full Flutter validation and final review

**Files:**
- Verify only; no planned source modifications unless tests expose a defect.

- [ ] **Step 1: Run focused test suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test \
  test/chat_performance_diagnostics_test.dart \
  test/conversation_governor_streaming_test.dart \
  test/conversation_active_turn_isolation_test.dart \
  test/conversation_cheap_streaming_test.dart \
  test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS with no new errors.

- [ ] **Step 3: Run broader widget tests if time allows**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: PASS. If unrelated existing failures appear, record the failing test names and confirm the focused suite still passes.

- [ ] **Step 4: Inspect git diff for unintended files**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code diff --stat
```

Expected: only files listed in this plan changed for the implementation branch, plus committed plan/spec files. No generated `.dart_tool`, build artifacts, or unrelated UI files should be staged.

- [ ] **Step 5: Manual macOS acceptance check**

Run the macOS app using the project’s normal Flutter command:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter run -d macos
```

Manual scenario:

1. Open or create a chat with at least 20 assistant turns.
2. Start a new assistant turn that streams text and tool activity.
3. While it streams, type in the composer, scroll the transcript, switch side/right panels, and switch away/back to the chat.
4. Confirm typing, streaming, scrolling, and navigation remain responsive.
5. Confirm the completed assistant turn upgrades to rich markdown/tool summary display after completion.

Expected: the app remains usable during streaming and final transcript content is correct.

- [ ] **Step 6: Final commit if validation changed any files**

If validation required fixes, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add <fixed-files>
git -C /Users/dev/autobytaste/taste-code commit -m "fix(ui): stabilize long conversation streaming validation"
```

If no files changed, do not create an empty commit.

---

## Self-review against spec

- Active streaming render isolation is covered by Tasks 3, 4, and 5.
- Threshold tuning around 20 assistant turns is covered by Tasks 1 and 2.
- Terminal correctness and rich completed rendering are covered by Tasks 2, 4, 5, and 6.
- No developer-only diagnostics/profiling UI is added.
- Full transcript virtualization is intentionally excluded.
- Tests cover policy, governor contracts, active-row isolation, cheap streaming, completed rich markdown/tool summaries, and final validation commands.
