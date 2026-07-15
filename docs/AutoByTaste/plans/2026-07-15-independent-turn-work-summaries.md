# Independent Turn Work Summaries Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make each user prompt/assistant turn keep its own compact work summary and let the Workforce/Worked sidebar show all loaded turn work summaries instead of only the newest one.

**Architecture:** Keep `ChatMessage` as the per-turn ownership boundary. Add a small immutable `ChatTurnWorkSummary` model and derive a list from loaded assistant messages in `runtime_chat_workforce_scope.dart`; then pass that list through `_ReviewPanel` into the workforce monitor widgets while preserving the existing single-workforce helper for legacy call sites.

**Tech Stack:** Flutter/Dart, existing `runtime_models.dart` part files, Flutter widget/model tests via `flutter test`.

---

## Scope Check

This plan implements one focused frontend behavior: multi-turn work summary derivation and display for the selected chat. It does not change backend schemas, persisted history shape, tool parsing, or compact transcript row styling.

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_workforce_scope.dart`
  - Add `ChatTurnWorkSummary` and `turnWorkSummariesForChat(ChatConversation chat)`.
  - Keep `trackedWorkforceForChat` unchanged for current single-workforce consumers.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
  - Pass `turnWorkSummariesForChat(_activeChat)` into `_ReviewPanel`.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel.dart`
  - Add a `turnWorkSummaries` constructor field.
  - Pass summaries into `_WorkforceMonitorHeader` and `_WorkforceMonitorView`.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_workforce.dart`
  - Update workforce monitor widgets to render multiple compact turn cards when summaries are present.
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add pure model tests for multi-turn derivation.
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Add or update one targeted widget test only if the existing test harness can instantiate the panel without excessive setup.

## Task 1: Add the per-turn work summary model and derivation tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify later in Task 2: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_workforce_scope.dart`

- [ ] **Step 1: Add failing tests for multiple assistant work turns**

In `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, add `_turnWorkSummaryTests();` inside `main()` after the existing helper-test registrations:

```dart
void main() {
  _toolParserDisplayAdapterTests();
  _runningChatReselectionReconciliationTests();
  _backgroundChatCompletionActivationTests();
  _attachedContextChipTests();
  _turnWorkSummaryTests();
```

Then add this helper near the other private test groups:

```dart
void _turnWorkSummaryTests() {
  group('turn work summaries', () {
    test('returns one summary for each loaded assistant workforce turn', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat');
      chat.messages.addAll([
        ChatMessage.user('first prompt'),
        ChatMessage.assistant(
          'first answer',
          startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
        )
          ..completedAt = DateTime.parse('2026-07-15T00:00:08Z')
          ..workforce = _testWorkforce('team-a', 'agent-a', 'completed'),
        ChatMessage.user('second prompt'),
        ChatMessage.assistant(
          'second answer',
          startedAt: DateTime.parse('2026-07-15T00:01:00Z'),
        )
          ..completedAt = DateTime.parse('2026-07-15T00:01:12Z')
          ..workforce = _testWorkforce('team-b', 'agent-b', 'completed'),
      ]);

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(2));
      expect(summaries.map((summary) => summary.message.text).toList(), [
        'first answer',
        'second answer',
      ]);
      expect(summaries.map((summary) => summary.workforce.teamIds).toList(), [
        ['team-a'],
        ['team-b'],
      ]);
      expect(summaries.map((summary) => summary.completed).toList(), [
        isTrue,
        isTrue,
      ]);
    });

    test('includes active assistant work without dropping completed turns', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat');
      final active = ChatMessage.assistant(
        '',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:02:00Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      chat.messages.addAll([
        ChatMessage.user('first prompt'),
        ChatMessage.assistant(
          'first answer',
          startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
        )
          ..completedAt = DateTime.parse('2026-07-15T00:00:08Z')
          ..workforce = _testWorkforce('team-a', 'agent-a', 'completed'),
        ChatMessage.user('second prompt'),
      ]);
      chat.activeAssistant = active;

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(2));
      expect(summaries.first.workforce.teamIds, ['team-active']);
      expect(summaries.first.completed, isFalse);
      expect(summaries.last.workforce.teamIds, ['team-a']);
      expect(summaries.last.completed, isTrue);
    });

    test('skips plain text-only assistant turns', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat');
      chat.messages.addAll([
        ChatMessage.user('first prompt'),
        ChatMessage.assistant('plain answer'),
        ChatMessage.user('second prompt'),
        ChatMessage.assistant('worked answer')
          ..workforce = _testWorkforce('team-b', 'agent-b', 'completed'),
      ]);

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(1));
      expect(summaries.single.message.text, 'worked answer');
      expect(summaries.single.workforce.teamIds, ['team-b']);
    });
  });
}

RuntimeWorkforce _testWorkforce(
  String teamId,
  String agentId,
  String status,
) {
  return RuntimeWorkforce.fromJson({
    'source': 'test',
    'teams': [
      {
        'id': teamId,
        'name': teamId,
        'agents': [
          {
            'id': agentId,
            'name': agentId,
            'status': status,
            'role': 'implement',
            'summary': '$agentId summary',
          },
        ],
      },
    ],
  });
}
```

- [ ] **Step 2: Run the failing model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "turn work summaries"
```

Expected: FAIL because `turnWorkSummariesForChat` and `ChatTurnWorkSummary` are not defined.

- [ ] **Step 3: Commit the failing tests**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover independent turn work summaries"
```

## Task 2: Implement multi-turn work summary derivation

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_workforce_scope.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add `ChatTurnWorkSummary` and `turnWorkSummariesForChat`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_workforce_scope.dart`, insert this code above `trackedWorkforceForChat`:

```dart
class ChatTurnWorkSummary {
  const ChatTurnWorkSummary({
    required this.message,
    required this.workforce,
    required this.completed,
    required this.active,
  });

  final ChatMessage message;
  final RuntimeWorkforce workforce;
  final bool completed;
  final bool active;

  Duration elapsed([DateTime? now]) => message.elapsed(now);
}

List<ChatTurnWorkSummary> turnWorkSummariesForChat(ChatConversation chat) {
  final summaries = <ChatTurnWorkSummary>[];
  final activeAssistant = chat.activeAssistant;
  final activeWorkforce = activeAssistant?.workforce;
  if (activeAssistant != null &&
      activeWorkforce != null &&
      !activeWorkforce.isEmpty) {
    summaries.add(ChatTurnWorkSummary(
      message: activeAssistant,
      workforce: activeWorkforce,
      completed: activeAssistant.turnDone,
      active: true,
    ));
  }

  for (final message in chat.messages.reversed) {
    if (message.role != MessageRole.assistant) {
      continue;
    }
    if (identical(message, activeAssistant)) {
      continue;
    }
    final workforce = message.workforce;
    if (workforce == null || workforce.isEmpty) {
      continue;
    }
    summaries.add(ChatTurnWorkSummary(
      message: message,
      workforce: workforce,
      completed: message.turnDone,
      active: false,
    ));
  }
  return List.unmodifiable(summaries);
}
```

This ordering intentionally returns active work first, then completed loaded history newest-first.

- [ ] **Step 2: Run the model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "turn work summaries"
```

Expected: PASS.

- [ ] **Step 3: Run the full runtime model test file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 4: Commit the model implementation**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_workforce_scope.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: derive independent turn work summaries"
```

## Task 3: Thread turn summaries into the review panel

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel.dart`

- [ ] **Step 1: Add the review panel constructor field**

In `_ReviewPanel` in `clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel.dart`, add a required constructor parameter next to `workforce`:

```dart
    required this.workforce,
    required this.turnWorkSummaries,
    required this.workforceTabOpen,
```

Add the field next to `final RuntimeWorkforce? workforce;`:

```dart
  final RuntimeWorkforce? workforce;
  final List<ChatTurnWorkSummary> turnWorkSummaries;
  final bool workforceTabOpen;
```

- [ ] **Step 2: Pass summaries from home state**

In `_buildReviewPanel()` in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`, replace the workforce argument block with:

```dart
      workforce: trackedWorkforceForChat(_activeChat),
      turnWorkSummaries: turnWorkSummariesForChat(_activeChat),
      workforceTabOpen: _workforceTabOpen,
```

- [ ] **Step 3: Pass summaries into workforce widgets**

In `clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel.dart`, replace:

```dart
                      _WorkforceMonitorHeader(workforce: workforce)
```

with:

```dart
                      _WorkforceMonitorHeader(
                        workforce: workforce,
                        turnWorkSummaries: turnWorkSummaries,
                      )
```

Replace:

```dart
                                    ? _WorkforceMonitorView(
                                        workforce: workforce,
                                        onStopTeam: onStopTeam,
                                      )
```

with:

```dart
                                    ? _WorkforceMonitorView(
                                        workforce: workforce,
                                        turnWorkSummaries: turnWorkSummaries,
                                        onStopTeam: onStopTeam,
                                      )
```

- [ ] **Step 4: Run analyzer to find constructor call errors**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: FAIL only because `_WorkforceMonitorHeader` and `_WorkforceMonitorView` do not yet accept `turnWorkSummaries`.

Do not commit this intermediate broken state.

## Task 4: Render multiple compact turn work entries in the Workforce tab

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_workforce.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel.dart`

- [ ] **Step 1: Update widget signatures**

In `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_workforce.dart`, update `_WorkforceMonitorHeader` and `_WorkforceMonitorView` constructors to accept summaries:

```dart
class _WorkforceMonitorHeader extends StatelessWidget {
  const _WorkforceMonitorHeader({
    required this.workforce,
    this.turnWorkSummaries = const [],
  });

  final RuntimeWorkforce? workforce;
  final List<ChatTurnWorkSummary> turnWorkSummaries;
```

```dart
class _WorkforceMonitorView extends StatelessWidget {
  const _WorkforceMonitorView({
    required this.workforce,
    required this.onStopTeam,
    this.turnWorkSummaries = const [],
  });

  final RuntimeWorkforce? workforce;
  final ValueChanged<String> onStopTeam;
  final List<ChatTurnWorkSummary> turnWorkSummaries;
```

- [ ] **Step 2: Add compact turn card widgets**

In the same file, add these private widgets near the other workforce monitor widgets:

```dart
class _TurnWorkSummaryCard extends StatelessWidget {
  const _TurnWorkSummaryCard({required this.summary});

  final ChatTurnWorkSummary summary;

  @override
  Widget build(BuildContext context) {
    final counts = _WorkforceCounts.fromWorkforce(summary.workforce);
    final label = summary.active
        ? 'Current turn'
        : summary.completed
            ? 'Completed turn'
            : 'Turn in progress';
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                summary.active ? Icons.play_circle_outline : Icons.check_circle_outline,
                size: 14,
                color: summary.active ? tcBlue : tcGreen,
              ),
              const SizedBox(width: 6),
              Expanded(
                child: Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontWeight: tcAppFontWeight,
                    fontSize: tcRightPanelBaseFontSize,
                  ),
                ),
              ),
              Text(
                'Worked for ${formatDuration(summary.elapsed())}',
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: tcRightPanelSmallFontSize,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              _WorkforceMonitorStatChip(label: 'Agents', value: counts.total, color: tcBlue),
              _WorkforceMonitorStatChip(label: 'Done', value: counts.done, color: tcGreen),
              _WorkforceMonitorStatChip(label: 'Running', value: counts.running, color: tcYellow),
              _WorkforceMonitorStatChip(label: 'Needs help', value: counts.failed, color: tcRed),
            ],
          ),
        ],
      ),
    );
  }
}
```

If `formatDuration` is not available in this part file, use the existing local duration formatter used by the compact-work row. If no shared formatter exists, add a private helper in this file:

```dart
String _formatTurnWorkDuration(Duration duration) {
  final safe = duration.isNegative ? Duration.zero : duration;
  final minutes = safe.inMinutes;
  final seconds = safe.inSeconds.remainder(60);
  if (minutes <= 0) {
    return '${seconds}s';
  }
  return '${minutes}m ${seconds}s';
}
```

and change the text line to:

```dart
                'Worked for ${_formatTurnWorkDuration(summary.elapsed())}',
```

- [ ] **Step 3: Render summary cards above the existing monitor details**

In `_WorkforceMonitorView.build`, keep the existing empty-state behavior only when both `workforce` is empty and `turnWorkSummaries` is empty. At the top of the non-empty body, render:

```dart
if (turnWorkSummaries.isNotEmpty) ...[
  for (final summary in turnWorkSummaries)
    _TurnWorkSummaryCard(summary: summary),
  const SizedBox(height: 8),
],
```

Then leave the existing detailed monitor table for `workforce` below the cards. This preserves current live details while adding independent compact historical work entries.

- [ ] **Step 4: Update header to count all summaries**

In `_WorkforceMonitorHeader.build`, if `turnWorkSummaries.isNotEmpty`, compute the displayed total from the summary list:

```dart
final visibleTurnCount = turnWorkSummaries.length;
```

Add a small trailing label such as:

```dart
Text(
  visibleTurnCount == 1 ? '1 turn' : '$visibleTurnCount turns',
  maxLines: 1,
  overflow: TextOverflow.ellipsis,
  style: TextStyle(
    color: context.tcPalette.muted,
    fontSize: tcRightPanelSmallFontSize,
  ),
),
```

Keep existing workforce status chips in the header so current behavior remains familiar.

- [ ] **Step 5: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS.

- [ ] **Step 6: Run runtime model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit panel threading and rendering**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_workforce.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: show multiple turn work summaries in workforce panel"
```

## Task 5: Add widget coverage if the harness remains lightweight

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a targeted widget test for two compact turn cards**

If `_WorkforceMonitorView` is private but accessible through `main.dart` part exports in tests, add a test near other right-panel/widget tests:

```dart
testWidgets('workforce panel renders multiple turn work summaries', (tester) async {
  final first = ChatMessage.assistant(
    'first answer',
    startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
  )
    ..completedAt = DateTime.parse('2026-07-15T00:00:08Z')
    ..workforce = _testWorkforce('team-a', 'agent-a', 'completed');
  final second = ChatMessage.assistant(
    'second answer',
    startedAt: DateTime.parse('2026-07-15T00:01:00Z'),
  )
    ..completedAt = DateTime.parse('2026-07-15T00:01:12Z')
    ..workforce = _testWorkforce('team-b', 'agent-b', 'completed');

  await tester.pumpWidget(
    TasteCodeAppShellForTest(
      child: _WorkforceMonitorView(
        workforce: second.workforce,
        turnWorkSummaries: [
          ChatTurnWorkSummary(
            message: second,
            workforce: second.workforce!,
            completed: true,
            active: false,
          ),
          ChatTurnWorkSummary(
            message: first,
            workforce: first.workforce!,
            completed: true,
            active: false,
          ),
        ],
        onStopTeam: (_) {},
      ),
    ),
  );

  expect(find.text('Completed turn'), findsNWidgets(2));
  expect(find.text('Worked for 12s'), findsOneWidget);
  expect(find.text('Worked for 8s'), findsOneWidget);
});
```

If there is no existing `TasteCodeAppShellForTest`, wrap the widget with the app's existing `MaterialApp`/theme test wrapper used in this file. If private part access or theme setup makes this test heavy, skip this widget test and rely on Task 1 model coverage plus analyzer. Do not introduce public API solely for the test.

- [ ] **Step 2: Run widget test if added**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "workforce panel renders multiple turn work summaries"
```

Expected: PASS if the test was added. If the test was skipped because the harness is too heavy, this step is not run and no widget-test commit is made.

- [ ] **Step 3: Commit widget coverage if added**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: render multiple workforce turn summaries"
```

Skip this commit if Task 5 Step 1 was intentionally skipped.

## Task 6: Final verification and cleanup

**Files:**
- Verify all modified Dart files.

- [ ] **Step 1: Run analyzer**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS.

- [ ] **Step 2: Run focused tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

If Task 5 added a widget test, also run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "workforce panel renders multiple turn work summaries"
```

Expected: PASS.

- [ ] **Step 3: Inspect git status**

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: only intentional files are modified. Log files under `/Users/dev/autobytaste/taste-code/logs` may already be dirty from local runtime activity; do not add them.

- [ ] **Step 4: Commit final cleanup if needed**

If analyzer/test fixes changed files after the previous commits, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_workforce_scope.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_workforce.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: finalize independent turn work summaries"
```

Expected: commit succeeds, or there is nothing to commit because previous task commits captured all changes.

## Self-Review

- Spec coverage: Tasks 1 and 2 cover per-message derivation, active plus completed turns, skipped plain messages, and loaded-message reconstruction. Tasks 3 and 4 cover Worked/Workforce tab threading and multi-turn display. Task 6 covers final analyzer/test verification.
- Red-flag scan: The plan does not contain incomplete markers or deferred-work wording. The only conditional is Task 5, which explicitly defines when to skip widget coverage to avoid public API or heavyweight harness changes.
- Type consistency: The plan uses one new type, `ChatTurnWorkSummary`, and one new helper, `turnWorkSummariesForChat(ChatConversation chat)`, consistently across tests, adapter, review panel, and workforce monitor widgets.
