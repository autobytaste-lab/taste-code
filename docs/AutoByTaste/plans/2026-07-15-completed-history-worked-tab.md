# Completed History Worked Tab Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Render completed chat history as user message → one collapsed Worked card per assistant turn → assistant response, while leaving live conversation behavior unchanged.

**Architecture:** Add a Flutter-side completed-history turn normalizer in the runtime model layer, then add a completed-history-specific Worked card and branch the conversation surface rendering only for non-live completed transcripts. The normalizer groups messages by user-message boundaries and derives chronological visible timeline rows/count labels from existing assistant tool/workforce/summary data.

**Tech Stack:** Flutter/Dart, existing `runtime_models.dart` part files, `tastecode_ui.dart` part-based UI components, `flutter_test` widget/model tests.

---

## File Structure

- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_completed_history_turns.dart`
  - Defines `CompletedHistoryTurn`, `CompletedHistoryWorkedItem`, `CompletedHistoryWorkedItemKind`, `CompletedHistoryWorkedCounts`, and `completedHistoryTurnsForMessages`.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Adds `part 'runtime_completed_history_turns.dart';` after existing chat/workforce parts.
- Create: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_completed_history_worked.dart`
  - Defines `_CompletedHistoryWorkedCard` and timeline row helpers.
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
  - Adds the new conversation component part.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
  - Adds a completed-history render branch to `_TasteCodeConversationSurface` without changing live streaming rendering.
  - Extends `ConversationSurfaceTestHarness` with a `completedHistoryReplay` flag for widget tests.
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Adds normalizer unit tests.
- Create: `clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart`
  - Adds widget tests for card ordering, default collapse, expansion, and live-path separation.

---

### Task 1: Add completed-history turn model and normalizer tests

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_completed_history_turns.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Register the new model part**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, add this line after `part 'runtime_chat_workforce_scope.dart';`:

```dart
part 'runtime_completed_history_turns.dart';
```

- [ ] **Step 2: Create the model file with public API stubs**

Create `clients/flutter/tastecode_ui/lib/src/data/runtime_completed_history_turns.dart`:

```dart
// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

enum CompletedHistoryWorkedItemKind { tool, agent, testRun, status, summary, other }

class CompletedHistoryWorkedItem {
  const CompletedHistoryWorkedItem({
    required this.kind,
    required this.title,
    this.detail = '',
    this.timestamp,
  });

  final CompletedHistoryWorkedItemKind kind;
  final String title;
  final String detail;
  final DateTime? timestamp;
}

class CompletedHistoryWorkedCounts {
  const CompletedHistoryWorkedCounts({
    this.tools = 0,
    this.agents = 0,
    this.testRuns = 0,
    this.statuses = 0,
    this.summaries = 0,
    this.other = 0,
  });

  final int tools;
  final int agents;
  final int testRuns;
  final int statuses;
  final int summaries;
  final int other;

  bool get isEmpty =>
      tools == 0 &&
      agents == 0 &&
      testRuns == 0 &&
      statuses == 0 &&
      summaries == 0 &&
      other == 0;

  String get label {
    final parts = <String>[];
    if (tools > 0) parts.add(_plural(tools, 'tool'));
    if (agents > 0) parts.add(_plural(agents, 'agent'));
    if (testRuns > 0) parts.add(_plural(testRuns, 'test run'));
    if (statuses > 0) parts.add(_plural(statuses, 'status update'));
    if (summaries > 0) parts.add(_plural(summaries, 'summary'));
    if (other > 0) parts.add(_plural(other, 'item'));
    return parts.isEmpty ? 'Worked • completed' : 'Worked • ${parts.join(' • ')}';
  }

  static String _plural(int count, String noun) =>
      count == 1 ? '1 $noun' : '$count ${noun}s';
}

class CompletedHistoryTurn {
  const CompletedHistoryTurn({
    required this.userMessage,
    required this.workedItems,
    required this.assistantMessages,
    required this.counts,
  });

  final ChatMessage? userMessage;
  final List<CompletedHistoryWorkedItem> workedItems;
  final List<ChatMessage> assistantMessages;
  final CompletedHistoryWorkedCounts counts;
}

List<CompletedHistoryTurn> completedHistoryTurnsForMessages(
  List<ChatMessage> messages,
) {
  throw UnimplementedError('completedHistoryTurnsForMessages not implemented');
}
```

- [ ] **Step 3: Add failing normalizer tests**

In `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, add this helper group near `_turnWorkSummaryTests()` and call it from `main()` after `_turnWorkSummaryTests();`:

```dart
void _completedHistoryTurnTests() {
  group('completed history turns', () {
    test('groups a simple user assistant exchange into one turn', () {
      final messages = [
        ChatMessage.user('first prompt'),
        ChatMessage.assistant('first answer'),
      ];

      final turns = completedHistoryTurnsForMessages(messages);

      expect(turns, hasLength(1));
      expect(turns.single.userMessage?.text, 'first prompt');
      expect(turns.single.assistantMessages.map((m) => m.text), ['first answer']);
      expect(turns.single.workedItems, isEmpty);
      expect(turns.single.counts.label, 'Worked • completed');
    });

    test('keeps multiple assistant messages in one user-bounded turn', () {
      final messages = [
        ChatMessage.user('prompt'),
        ChatMessage.assistant('first answer'),
        ChatMessage.assistant('second answer'),
      ];

      final turns = completedHistoryTurnsForMessages(messages);

      expect(turns, hasLength(1));
      expect(turns.single.assistantMessages.map((m) => m.text), [
        'first answer',
        'second answer',
      ]);
    });

    test('creates one turn per user-message boundary', () {
      final messages = [
        ChatMessage.user('first prompt'),
        ChatMessage.assistant('first answer'),
        ChatMessage.user('second prompt'),
        ChatMessage.assistant('second answer'),
      ];

      final turns = completedHistoryTurnsForMessages(messages);

      expect(turns, hasLength(2));
      expect(turns[0].userMessage?.text, 'first prompt');
      expect(turns[0].assistantMessages.single.text, 'first answer');
      expect(turns[1].userMessage?.text, 'second prompt');
      expect(turns[1].assistantMessages.single.text, 'second answer');
    });

    test('derives visible tool and agent worked items from assistant message', () {
      final tool = RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: jsonEncode({'command': 'echo ok'}),
        output: 'ok',
        isError: false,
        running: false,
      );
      final assistant = ChatMessage.assistant(
        'answer',
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      )
        ..tools['tool-1'] = tool
        ..workforce = _testWorkforce('team-a', 'agent-a', 'completed');
      final messages = [ChatMessage.user('prompt'), assistant];

      final turn = completedHistoryTurnsForMessages(messages).single;

      expect(turn.workedItems.map((item) => item.kind), [
        CompletedHistoryWorkedItemKind.tool,
        CompletedHistoryWorkedItemKind.agent,
      ]);
      expect(turn.workedItems.first.title, contains('bash'));
      expect(turn.workedItems.last.title, contains('agent-a'));
      expect(turn.counts.label, 'Worked • 1 tool • 1 agent');
    });
  });
}
```

Also add this call in `main()`:

```dart
  _completedHistoryTurnTests();
```

- [ ] **Step 4: Run tests to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "completed history turns"
```

Expected: FAIL because `completedHistoryTurnsForMessages` throws `UnimplementedError`.

- [ ] **Step 5: Commit the failing tests and stubs**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_completed_history_turns.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart

git -C /Users/dev/autobytaste/taste-code commit -m "test: specify completed history turn normalization"
```

---

### Task 2: Implement completed-history turn normalization

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_completed_history_turns.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Replace the normalizer stub with implementation**

Replace `completedHistoryTurnsForMessages` and add helper functions in `runtime_completed_history_turns.dart`:

```dart
List<CompletedHistoryTurn> completedHistoryTurnsForMessages(
  List<ChatMessage> messages,
) {
  final turns = <CompletedHistoryTurn>[];
  _CompletedHistoryTurnBuilder? current;

  void flushCurrent() {
    final built = current?.build();
    if (built != null &&
        (built.userMessage != null || built.assistantMessages.isNotEmpty)) {
      turns.add(built);
    }
  }

  for (final message in messages) {
    if (message.role == MessageRole.user) {
      flushCurrent();
      current = _CompletedHistoryTurnBuilder(userMessage: message);
      continue;
    }

    current ??= _CompletedHistoryTurnBuilder(userMessage: null);
    current.addAssistant(message);
  }

  flushCurrent();
  return List.unmodifiable(turns);
}

class _CompletedHistoryTurnBuilder {
  _CompletedHistoryTurnBuilder({required this.userMessage});

  final ChatMessage? userMessage;
  final _assistantMessages = <ChatMessage>[];

  void addAssistant(ChatMessage message) {
    _assistantMessages.add(message);
  }

  CompletedHistoryTurn build() {
    final items = <CompletedHistoryWorkedItem>[];
    for (final message in _assistantMessages) {
      items.addAll(_workedItemsForAssistantMessage(message));
    }
    final ordered = items.toList(growable: false)
      ..sort((a, b) {
        final left = a.timestamp;
        final right = b.timestamp;
        if (left == null && right == null) return 0;
        if (left == null) return 1;
        if (right == null) return -1;
        return left.compareTo(right);
      });
    return CompletedHistoryTurn(
      userMessage: userMessage,
      workedItems: List.unmodifiable(ordered),
      assistantMessages: List.unmodifiable(_assistantMessages),
      counts: CompletedHistoryWorkedCounts.fromItems(ordered),
    );
  }
}

extension on CompletedHistoryWorkedCounts {
  static CompletedHistoryWorkedCounts fromItems(
    List<CompletedHistoryWorkedItem> items,
  ) {
    var tools = 0;
    var agents = 0;
    var testRuns = 0;
    var statuses = 0;
    var summaries = 0;
    var other = 0;
    for (final item in items) {
      switch (item.kind) {
        case CompletedHistoryWorkedItemKind.tool:
          tools++;
        case CompletedHistoryWorkedItemKind.agent:
          agents++;
        case CompletedHistoryWorkedItemKind.testRun:
          testRuns++;
        case CompletedHistoryWorkedItemKind.status:
          statuses++;
        case CompletedHistoryWorkedItemKind.summary:
          summaries++;
        case CompletedHistoryWorkedItemKind.other:
          other++;
      }
    }
    return CompletedHistoryWorkedCounts(
      tools: tools,
      agents: agents,
      testRuns: testRuns,
      statuses: statuses,
      summaries: summaries,
      other: other,
    );
  }
}

List<CompletedHistoryWorkedItem> _workedItemsForAssistantMessage(
  ChatMessage message,
) {
  final items = <CompletedHistoryWorkedItem>[];
  for (final tool in message.tools.values) {
    final summary = buildToolLineSummary(tool);
    items.add(CompletedHistoryWorkedItem(
      kind: CompletedHistoryWorkedItemKind.tool,
      title: summary.title.trim().isEmpty ? tool.name : summary.title,
      detail: summary.subtitle,
      timestamp: message.startedAt,
    ));
  }

  final workforce = message.workforce;
  if (workforce != null && !workforce.isEmpty) {
    for (final team in workforce.teams) {
      for (final agent in team.agents) {
        final name = agent.name.trim().isNotEmpty ? agent.name.trim() : agent.id;
        final status = normalizeWorkforceStatus(agent.status);
        final title = status.isEmpty ? name : '$name • $status';
        items.add(CompletedHistoryWorkedItem(
          kind: CompletedHistoryWorkedItemKind.agent,
          title: title,
          detail: agent.summary.trim(),
          timestamp: message.completedAt ?? message.startedAt,
        ));
      }
    }
  }

  final turnSummary = message.turnSummary;
  if (turnSummary != null) {
    final fileCount = turnSummary.files.length;
    final title = fileCount == 0
        ? 'Turn summary'
        : fileCount == 1
            ? 'Turn summary • 1 file changed'
            : 'Turn summary • $fileCount files changed';
    items.add(CompletedHistoryWorkedItem(
      kind: CompletedHistoryWorkedItemKind.summary,
      title: title,
      detail: turnSummary.summary.trim(),
      timestamp: message.completedAt ?? message.startedAt,
    ));
  }

  final activity = message.activity.trim();
  if (activity.isNotEmpty) {
    items.add(CompletedHistoryWorkedItem(
      kind: CompletedHistoryWorkedItemKind.status,
      title: activity,
      timestamp: message.completedAt ?? message.startedAt,
    ));
  }

  return items;
}
```

- [ ] **Step 2: Move `fromItems` into the counts class if Dart rejects extension static access**

If the compiler reports that `CompletedHistoryWorkedCounts.fromItems` is not defined, edit the class to include this factory directly:

```dart
  factory CompletedHistoryWorkedCounts.fromItems(
    List<CompletedHistoryWorkedItem> items,
  ) {
    var tools = 0;
    var agents = 0;
    var testRuns = 0;
    var statuses = 0;
    var summaries = 0;
    var other = 0;
    for (final item in items) {
      switch (item.kind) {
        case CompletedHistoryWorkedItemKind.tool:
          tools++;
        case CompletedHistoryWorkedItemKind.agent:
          agents++;
        case CompletedHistoryWorkedItemKind.testRun:
          testRuns++;
        case CompletedHistoryWorkedItemKind.status:
          statuses++;
        case CompletedHistoryWorkedItemKind.summary:
          summaries++;
        case CompletedHistoryWorkedItemKind.other:
          other++;
      }
    }
    return CompletedHistoryWorkedCounts(
      tools: tools,
      agents: agents,
      testRuns: testRuns,
      statuses: statuses,
      summaries: summaries,
      other: other,
    );
  }
```

Then delete the `extension on CompletedHistoryWorkedCounts` block.

- [ ] **Step 3: Run normalizer tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "completed history turns"
```

Expected: PASS.

- [ ] **Step 4: Run related model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "turn work summaries"
```

Expected: PASS, proving existing live/workforce summary helpers still behave as before.

- [ ] **Step 5: Commit implementation**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_completed_history_turns.dart

git -C /Users/dev/autobytaste/taste-code commit -m "feat: normalize completed history turns"
```

---

### Task 3: Add completed-history Worked card widget

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_completed_history_worked.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Create: `clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart`

- [ ] **Step 1: Register the new UI part**

In `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`, add this line in the conversation parts block after `conversation_activity.dart`:

```dart
part 'components/conversation/conversation_completed_history_worked.dart';
```

- [ ] **Step 2: Create the Worked card widget**

Create `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_completed_history_worked.dart`:

```dart
// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _CompletedHistoryWorkedCard extends StatefulWidget {
  const _CompletedHistoryWorkedCard({
    required this.turn,
  });

  final CompletedHistoryTurn turn;

  @override
  State<_CompletedHistoryWorkedCard> createState() =>
      _CompletedHistoryWorkedCardState();
}

class _CompletedHistoryWorkedCardState
    extends State<_CompletedHistoryWorkedCard> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final items = widget.turn.workedItems;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 4),
      child: Align(
        alignment: Alignment.centerLeft,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 720),
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: palette.elevatedPanel.withValues(alpha: 0.72),
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: palette.line.withValues(alpha: 0.72)),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                InkWell(
                  key: const ValueKey('completed-history-worked-toggle'),
                  borderRadius: BorderRadius.circular(12),
                  onTap: () => setState(() => _expanded = !_expanded),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 12,
                      vertical: 8,
                    ),
                    child: Row(
                      children: [
                        Icon(
                          _expanded
                              ? Icons.keyboard_arrow_down_rounded
                              : Icons.keyboard_arrow_right_rounded,
                          size: 18,
                          color: palette.muted,
                        ),
                        const SizedBox(width: 6),
                        Icon(Icons.build_circle_outlined,
                            size: 15, color: palette.muted),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            widget.turn.counts.label,
                            key: const ValueKey('completed-history-worked-label'),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              color: palette.text,
                              fontSize: 12,
                              fontWeight: tcAppStrongFontWeight,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
                if (_expanded)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(12, 0, 12, 10),
                    child: items.isEmpty
                        ? Text(
                            'No recorded activity',
                            key: const ValueKey(
                              'completed-history-worked-empty',
                            ),
                            style: TextStyle(
                              color: palette.muted,
                              fontSize: 12,
                            ),
                          )
                        : Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              for (final item in items)
                                _CompletedHistoryWorkedTimelineRow(item: item),
                            ],
                          ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _CompletedHistoryWorkedTimelineRow extends StatelessWidget {
  const _CompletedHistoryWorkedTimelineRow({required this.item});

  final CompletedHistoryWorkedItem item;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Padding(
      padding: const EdgeInsets.only(top: 8),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(_iconForKind(item.kind), size: 14, color: palette.muted),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  item.title,
                  key: const ValueKey('completed-history-worked-item-title'),
                  style: TextStyle(
                    color: palette.text,
                    fontSize: 12,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                if (item.detail.trim().isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    item.detail.trim(),
                    key: const ValueKey('completed-history-worked-item-detail'),
                    style: TextStyle(
                      color: palette.muted,
                      fontSize: 11,
                      height: 1.3,
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }

  IconData _iconForKind(CompletedHistoryWorkedItemKind kind) {
    switch (kind) {
      case CompletedHistoryWorkedItemKind.tool:
        return Icons.terminal_rounded;
      case CompletedHistoryWorkedItemKind.agent:
        return Icons.smart_toy_outlined;
      case CompletedHistoryWorkedItemKind.testRun:
        return Icons.check_circle_outline_rounded;
      case CompletedHistoryWorkedItemKind.status:
        return Icons.info_outline_rounded;
      case CompletedHistoryWorkedItemKind.summary:
        return Icons.summarize_outlined;
      case CompletedHistoryWorkedItemKind.other:
        return Icons.circle_outlined;
    }
  }
}
```

- [ ] **Step 3: Add a widget test harness for the card**

Create `clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart`:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('completed history Worked card is collapsed by default',
      (tester) async {
    final turn = CompletedHistoryTurn(
      userMessage: ChatMessage.user('prompt'),
      workedItems: const [
        CompletedHistoryWorkedItem(
          kind: CompletedHistoryWorkedItemKind.tool,
          title: 'run echo ok',
          detail: 'ok',
        ),
      ],
      assistantMessages: [ChatMessage.assistant('answer')],
      counts: const CompletedHistoryWorkedCounts(tools: 1),
    );

    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: _CompletedHistoryWorkedCard(turn: turn)),
      ),
    );

    expect(find.text('Worked • 1 tool'), findsOneWidget);
    expect(find.text('run echo ok'), findsNothing);
  });

  testWidgets('completed history Worked card expands timeline',
      (tester) async {
    final turn = CompletedHistoryTurn(
      userMessage: ChatMessage.user('prompt'),
      workedItems: const [
        CompletedHistoryWorkedItem(
          kind: CompletedHistoryWorkedItemKind.tool,
          title: 'run echo ok',
          detail: 'ok',
        ),
      ],
      assistantMessages: [ChatMessage.assistant('answer')],
      counts: const CompletedHistoryWorkedCounts(tools: 1),
    );

    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: _CompletedHistoryWorkedCard(turn: turn)),
      ),
    );

    await tester.tap(find.byKey(const ValueKey('completed-history-worked-toggle')));
    await tester.pumpAndSettle();

    expect(find.text('run echo ok'), findsOneWidget);
    expect(find.text('ok'), findsOneWidget);
  });
}
```

- [ ] **Step 4: Run widget test to verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_history_worked_card_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit card widget**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_completed_history_worked.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart

git -C /Users/dev/autobytaste/taste-code commit -m "feat: add completed history worked card"
```

---

### Task 4: Render normalized completed history in the conversation surface

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
- Modify: `clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart`

- [ ] **Step 1: Add completed-history replay flag to the surface and harness**

In `ConversationSurfaceTestHarness`, add a field and constructor parameter:

```dart
    this.completedHistoryReplay = false,
```

```dart
  final bool completedHistoryReplay;
```

Pass it into `_TasteCodeConversationSurface`:

```dart
          completedHistoryReplay: widget.completedHistoryReplay,
```

In `_TasteCodeConversationSurface`, add constructor parameter and field:

```dart
    this.completedHistoryReplay = false,
```

```dart
  final bool completedHistoryReplay;
```

- [ ] **Step 2: Add a completed-history item count helper**

Inside `_TasteCodeConversationSurface`, add:

```dart
  List<CompletedHistoryTurn> get _completedHistoryTurns =>
      completedHistoryTurnsForMessages(messages);

  int get _completedHistoryItemCount =>
      _completedHistoryTurns.fold<int>(
        hasMoreBefore ? 1 : 0,
        (count, turn) =>
            count +
            (turn.userMessage == null ? 0 : 1) +
            1 +
            turn.assistantMessages.length,
      );
```

- [ ] **Step 3: Branch the `ListView.builder` count and item builder**

In `_TasteCodeConversationSurface.build`, before returning the container, add:

```dart
    final completedTurns =
        completedHistoryReplay ? completedHistoryTurnsForMessages(messages) : const <CompletedHistoryTurn>[];
    final itemCount = completedHistoryReplay
        ? completedTurns.fold<int>(
            hasMoreBefore ? 1 : 0,
            (count, turn) =>
                count +
                (turn.userMessage == null ? 0 : 1) +
                1 +
                turn.assistantMessages.length,
          )
        : _totalItemCount;
```

Replace `itemCount: _totalItemCount,` with:

```dart
                  itemCount: itemCount,
```

At the start of `itemBuilder`, after the load-earlier branch, add:

```dart
                    if (completedHistoryReplay) {
                      final replayIndex = hasMoreBefore ? listIndex - 1 : listIndex;
                      return _CompletedHistoryReplayListItem(
                        key: ValueKey('completed-history-item-$chatId-$replayIndex'),
                        turns: completedTurns,
                        replayIndex: replayIndex,
                        activeTurnRevision: activeTurnRevision,
                        performanceProbe: performanceProbe,
                        onAnswerAsk: onAnswerAsk,
                        onStopTurn: onStopTurn,
                        workspacePath: workspacePath,
                        runtimeBaseUrl: runtimeBaseUrl,
                        onRightPanelCommand: onRightPanelCommand,
                        onOpenArtifact: onOpenArtifact,
                        turnChangeControlsForMessage:
                            turnChangeControlsForMessage,
                        deferLatestAssistantRichContent: false,
                      );
                    }
```

- [ ] **Step 4: Add `_CompletedHistoryReplayListItem`**

Add this class near `_StreamRevisionAwareMessage` in `taste_code_home_content.dart`:

```dart
class _CompletedHistoryReplayListItem extends StatelessWidget {
  const _CompletedHistoryReplayListItem({
    super.key,
    required this.turns,
    required this.replayIndex,
    required this.activeTurnRevision,
    required this.performanceProbe,
    required this.onAnswerAsk,
    required this.onStopTurn,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onRightPanelCommand,
    required this.onOpenArtifact,
    required this.turnChangeControlsForMessage,
    required this.deferLatestAssistantRichContent,
  });

  final List<CompletedHistoryTurn> turns;
  final int replayIndex;
  final ValueListenable<int> activeTurnRevision;
  final ChatPerformanceProbe? performanceProbe;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;
  final VoidCallback onStopTurn;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<RightPanelCommand> onRightPanelCommand;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final TurnChangeSummaryControls? Function(ChatMessage message)
      turnChangeControlsForMessage;
  final bool deferLatestAssistantRichContent;

  @override
  Widget build(BuildContext context) {
    var cursor = 0;
    for (var turnIndex = 0; turnIndex < turns.length; turnIndex++) {
      final turn = turns[turnIndex];
      final user = turn.userMessage;
      if (user != null) {
        if (cursor == replayIndex) {
          return _completedHistoryMessageRow(user, cursor);
        }
        cursor++;
      }
      if (cursor == replayIndex) {
        return Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 850),
            child: _CompletedHistoryWorkedCard(turn: turn),
          ),
        );
      }
      cursor++;
      for (final assistant in turn.assistantMessages) {
        if (cursor == replayIndex) {
          return _completedHistoryMessageRow(assistant, cursor);
        }
        cursor++;
      }
    }
    return const SizedBox.shrink();
  }

  Widget _completedHistoryMessageRow(ChatMessage message, int index) {
    return _StreamRevisionAwareMessage(
      key: ValueKey(
        'completed-history-message-${message.role.name}-${message.startedAt.microsecondsSinceEpoch}-${identityHashCode(message)}',
      ),
      activeTurnRevision: activeTurnRevision,
      isLatestStreaming: false,
      message: message,
      messages: const <ChatMessage>[],
      messageIndex: index,
      messageCount: index + 1,
      compactAssistantHistory: false,
      performanceProbe: performanceProbe,
      onAnswerAsk: onAnswerAsk,
      onStopTurn: onStopTurn,
      workspacePath: workspacePath,
      runtimeBaseUrl: runtimeBaseUrl,
      onRightPanelCommand: onRightPanelCommand,
      onOpenArtifact: onOpenArtifact,
      turnChangeControlsForMessage: turnChangeControlsForMessage,
      deferLatestAssistantRichContent: deferLatestAssistantRichContent,
    );
  }
}
```

- [ ] **Step 5: Add ordering widget test**

Append to `test/completed_history_worked_card_test.dart`:

```dart
testWidgets('completed history replay renders prompt, Worked, then answer',
    (tester) async {
  final assistant = ChatMessage.assistant('assistant answer')
    ..tools['tool-1'] = RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: '{"command":"echo ok"}',
      output: 'ok',
      isError: false,
      running: false,
    );

  await tester.pumpWidget(
    ConversationSurfaceTestHarness(
      completedHistoryReplay: true,
      messages: [ChatMessage.user('user prompt'), assistant],
    ),
  );

  final userTop = tester.getTopLeft(find.text('user prompt')).dy;
  final workedTop = tester.getTopLeft(find.text('Worked • 1 tool')).dy;
  final answerTop = tester.getTopLeft(find.text('assistant answer')).dy;

  expect(userTop, lessThan(workedTop));
  expect(workedTop, lessThan(answerTop));
});
```

- [ ] **Step 6: Run widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_history_worked_card_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit completed-history rendering branch**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart

git -C /Users/dev/autobytaste/taste-code commit -m "feat: render completed history worked cards"
```

---

### Task 5: Gate completed-history replay to loaded completed chats only

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
- Modify: caller file that constructs `_TasteCodeConversationSurface` in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart` or nearby app layout file if the call site is in the same file.
- Test: `clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart`

- [ ] **Step 1: Identify the surface call site**

Run:

```bash
rg -n "_TasteCodeConversationSurface\(" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components
```

Expected: at least the harness and the production call site. Edit the production call site, not only the harness.

- [ ] **Step 2: Add production gating expression**

At the production `_TasteCodeConversationSurface(` call, pass:

```dart
completedHistoryReplay: activeConversation != null &&
    !activeConversation.busy &&
    activeConversation.activeAssistant == null &&
    activeConversation.messages.any((message) => message.role == MessageRole.assistant),
```

If the local variable is named `chat` instead of `activeConversation`, use:

```dart
completedHistoryReplay: chat != null &&
    !chat.busy &&
    chat.activeAssistant == null &&
    chat.messages.any((message) => message.role == MessageRole.assistant),
```

Do not enable the flag for the latest streaming assistant. The `activeAssistant == null` and `!busy` checks are the live conversation boundary.

- [ ] **Step 3: Add live-path regression widget test**

Append to `test/completed_history_worked_card_test.dart`:

```dart
testWidgets('live conversation path does not insert completed-history Worked card',
    (tester) async {
  final assistant = ChatMessage.assistant('assistant answer')
    ..tools['tool-1'] = RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: '{"command":"echo ok"}',
      output: 'ok',
      isError: false,
      running: false,
    );

  await tester.pumpWidget(
    ConversationSurfaceTestHarness(
      completedHistoryReplay: false,
      messages: [ChatMessage.user('user prompt'), assistant],
    ),
  );

  expect(find.text('user prompt'), findsOneWidget);
  expect(find.text('assistant answer'), findsOneWidget);
  expect(find.byKey(const ValueKey('completed-history-worked-label')), findsNothing);
});
```

- [ ] **Step 4: Run targeted widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_history_worked_card_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit gating**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart

git -C /Users/dev/autobytaste/taste-code commit -m "fix: gate worked replay to completed conversations"
```

---

### Task 6: Final verification and cleanup

**Files:**
- Potentially modify files from earlier tasks if tests expose compile errors.

- [ ] **Step 1: Run model tests touched by this feature**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "completed history turns"
flutter test test/runtime_models_test.dart --plain-name "turn work summaries"
```

Expected: both PASS.

- [ ] **Step 2: Run completed-history widget tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_history_worked_card_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run analyzer on touched Flutter package**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new errors. If existing unrelated warnings appear, record them in the final handoff and do not widen scope.

- [ ] **Step 4: Inspect git diff for scope control**

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat
git -C /Users/dev/autobytaste/taste-code diff -- \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_completed_history_turns.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_completed_history_worked.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart
```

Expected: only feature files changed. Existing unrelated `logs/*.log` changes must remain unstaged.

- [ ] **Step 5: Final commit if cleanup changed files**

If Step 1–4 required fixes after the last task commit, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_completed_history_turns.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_completed_history_worked.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart

git -C /Users/dev/autobytaste/taste-code commit -m "test: verify completed history worked replay"
```

If no cleanup changes are needed, do not create an empty commit.

---

## Self-Review

- Spec coverage:
  - Completed history only: Task 5 gating and regression test.
  - One turn by user-message boundary: Task 1/2 normalizer tests and implementation.
  - Multiple assistant messages in one turn: Task 1/2 tests.
  - Worked card between prompt and assistant answer: Task 4 rendering test.
  - Collapsed by default: Task 3 widget test.
  - Count-focused label from visible items: Task 1/2 counts tests.
  - Chronological available activity: Task 2 sort and model tests can be extended with timestamp assertions if needed during implementation.
  - Quiet missing detail: Task 1 fallback label and Task 3 neutral empty expanded state.
  - Live behavior unchanged: Task 5 live-path regression.
- Placeholder scan: no placeholder marker words or deferred-work instructions are present.
- Type consistency: plan consistently uses `CompletedHistoryTurn`, `CompletedHistoryWorkedItem`, `CompletedHistoryWorkedCounts`, and `completedHistoryTurnsForMessages`.
