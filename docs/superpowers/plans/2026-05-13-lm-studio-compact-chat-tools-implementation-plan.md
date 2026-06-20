# LM Studio Compact Chat Tools Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix LM Studio/local-provider chat turns so assistant text streams live, inline tool activity renders as one compact row, and repeated final assistant text is not shown or copied twice.

**Architecture:** Keep the fix in the Flutter chat display path. Add model-level LM Studio visible text helpers, stop suppressing first streamed text before tools, keep consecutive tools grouped through the existing turn activity summary, and add tests that prove duplicate text is hidden while tool details remain expandable.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `tastecode_ui.dart` library parts, `ChatMessage`, `ConversationElement`, `_buildConversationElementWidgets`, `_TurnActivitySummary`.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Add a small public/testable helper for LM Studio visible text deduplication.
  - Update `ChatMessage.copyText` so LM Studio copy/export keeps streamed text before tools and only removes repeated later blocks.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
  - Stop hiding the first assistant text block just because a later tool/ask exists for LM Studio mode.
  - Keep duplicate text removal in the renderer via `dedupeLMStudioRepeatedAssistantText`.
  - Add a test harness for rendering `_buildConversationElementWidgets` from tests.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart`
  - Ensure collapsed activity summary is a single compact line with a stable test key.
  - Preserve existing expansion behavior and details.
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add/adjust LM Studio model/copy tests.
- Create: `clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart`
  - Widget tests for live text before tools, compact inline tool row, expansion, and duplicate suppression.

---

### Task 1: Add model tests for LM Studio visible/copy text

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`

- [ ] **Step 1: Add failing tests for LM Studio copy semantics**

Append these tests near the existing `LM Studio assistant copy text suppresses repeated pre-tool text` test in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('LM Studio assistant copy keeps first streamed text before tools', () {
  final assistant = ChatMessage.assistant(
    '',
    conversationDisplayMode: ConversationDisplayMode.lmstudio,
  );
  const intro = 'I will inspect the workspace before making changes.';
  const finalText = 'The issue is caused by repeated final output.';

  assistant.appendText(intro);
  assistant.upsertTool(RuntimeTool(
    id: 'tool-1',
    name: 'bash',
    input: '{"command":"rg duplicate"}',
    output: 'match found',
    isError: false,
    running: false,
  ));
  assistant.appendText(finalText);

  expect(
    formatChatMessageCopyText(assistant),
    '$intro\n\n$finalText',
  );
});

test('LM Studio assistant copy removes repeated text after tools', () {
  final assistant = ChatMessage.assistant(
    '',
    conversationDisplayMode: ConversationDisplayMode.lmstudio,
  );
  const repeated = 'I will inspect the workspace before making changes.';
  const finalText = 'The issue is caused by repeated final output.';

  assistant.appendText(repeated);
  assistant.upsertTool(RuntimeTool(
    id: 'tool-1',
    name: 'bash',
    input: '{"command":"rg duplicate"}',
    output: 'match found',
    isError: false,
    running: false,
  ));
  assistant.appendText(repeated);
  assistant.appendText('\n$finalText');

  expect(
    formatChatMessageCopyText(assistant),
    '$repeated\n\n$finalText',
  );
});

test('Codex assistant copy keeps text blocks around tools unchanged', () {
  final assistant = ChatMessage.assistant('');
  const repeated = 'I will inspect the workspace before making changes.';

  assistant.appendText(repeated);
  assistant.upsertTool(RuntimeTool(
    id: 'tool-1',
    name: 'bash',
    input: '{"command":"rg duplicate"}',
    output: 'match found',
    isError: false,
    running: false,
  ));
  assistant.appendText(repeated);

  expect(
    formatChatMessageCopyText(assistant),
    '$repeated\n\n$repeated',
  );
});
```

- [ ] **Step 2: Run the failing model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'LM Studio assistant copy keeps first streamed text before tools'
flutter test test/runtime_models_test.dart --plain-name 'LM Studio assistant copy removes repeated text after tools'
flutter test test/runtime_models_test.dart --plain-name 'Codex assistant copy keeps text blocks around tools unchanged'
```

Expected before implementation: the first two LM Studio tests fail because current copy logic suppresses pre-tool LM Studio text.

- [ ] **Step 3: Add an LM Studio visible text helper**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, after `conversationElementHasActionAfter(...)`, add:

```dart
List<String> visibleLMStudioAssistantTextBlocks(
  List<ConversationElement> elements,
) {
  final seenTextBlocks = <String>[];
  final visible = <String>[];
  for (final element in elements) {
    if (element.kind != ConversationElementKind.text) {
      continue;
    }
    final text = element.text;
    if (text.trim().isEmpty) {
      continue;
    }
    final deduped = dedupeLMStudioRepeatedAssistantText(text, seenTextBlocks);
    if (lmStudioRepeatedAssistantTextKey(text).isNotEmpty) {
      seenTextBlocks.add(text);
    }
    if (deduped.trim().isEmpty) {
      continue;
    }
    visible.add(deduped);
  }
  return visible;
}
```

This helper keeps the first streamed text block and removes later repeats.

- [ ] **Step 4: Update `ChatMessage.copyText` for LM Studio**

In `ChatMessage.copyText`, replace the current LM Studio branch that skips text with later actions:

```dart
if (usesLMStudioConversationDisplay) {
  if (conversationElementHasActionAfter(elementsForCopy, index)) {
    if (lmStudioRepeatedAssistantTextKey(segment).isNotEmpty) {
      seenLMStudioText.add(segment);
    }
    continue;
  }
  copySegment =
      dedupeLMStudioRepeatedAssistantText(segment, seenLMStudioText);
  if (copySegment.trim().isEmpty) {
    continue;
  }
}
seenLMStudioText.add(copySegment);
segments.add(copySegment);
```

with:

```dart
if (usesLMStudioConversationDisplay) {
  copySegment =
      dedupeLMStudioRepeatedAssistantText(segment, seenLMStudioText);
  if (lmStudioRepeatedAssistantTextKey(segment).isNotEmpty) {
    seenLMStudioText.add(segment);
  }
  if (copySegment.trim().isEmpty) {
    continue;
  }
} else {
  seenLMStudioText.add(copySegment);
}
segments.add(copySegment);
```

- [ ] **Step 5: Run the model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'LM Studio assistant copy keeps first streamed text before tools'
flutter test test/runtime_models_test.dart --plain-name 'LM Studio assistant copy removes repeated text after tools'
flutter test test/runtime_models_test.dart --plain-name 'Codex assistant copy keeps text blocks around tools unchanged'
```

Expected: all three tests pass.

- [ ] **Step 6: Commit Task 1**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: keep lm studio streamed text in copied responses"
```

---

### Task 2: Add widget harness and red tests for LM Studio turn rendering

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Create: `clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart`

- [ ] **Step 1: Add a test harness for conversation element rendering**

In `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`, after `AssistantStreamingTextTestHarness`, add:

```dart
@visibleForTesting
class ConversationElementWidgetsTestHarness extends StatelessWidget {
  const ConversationElementWidgetsTestHarness({
    super.key,
    required this.elements,
    this.assistantText = '',
    this.selectableText = true,
    this.dedupeRepeatedText = false,
    this.suppressTextBeforeActions = false,
  });

  final List<ConversationElement> elements;
  final String assistantText;
  final bool selectableText;
  final bool dedupeRepeatedText;
  final bool suppressTextBeforeActions;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      home: Scaffold(
        body: SingleChildScrollView(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: _buildConversationElementWidgets(
              elements,
              messageRevealKey: 'conversation-element-test',
              onAnswerAsk: (_, __) async {},
              onStopTurn: () {},
              selectableText: selectableText,
              workspacePath: '',
              runtimeBaseUrl: '',
              onShowArtifactInReview: (_) {},
              onOpenBrowserTarget: (_) {},
              onOpenArtifact: (_, __) async {},
              isLatestAssistant: true,
              assistantText: assistantText,
              dedupeRepeatedText: dedupeRepeatedText,
              suppressTextBeforeActions: suppressTextBeforeActions,
            ),
          ),
        ),
      ),
    );
  }
}
```

- [ ] **Step 2: Create widget tests**

Create `clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart` with:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

RuntimeTool _tool({
  String id = 'tool-1',
  String name = 'bash',
  bool running = false,
  bool isError = false,
}) {
  return RuntimeTool(
    id: id,
    name: name,
    input: '{"command":"rg duplicate"}',
    output: isError ? 'exit status 1' : 'match found',
    isError: isError,
    running: running,
  );
}

void main() {
  testWidgets('LM Studio renderer keeps streamed text before inline tools',
      (tester) async {
    const intro = 'I will inspect the workspace before making changes.';
    const finalText = 'The issue is caused by repeated final output.';
    final elements = <ConversationElement>[
      ConversationElement.text(intro),
      ConversationElement.tool(_tool()),
      ConversationElement.text(finalText),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: '$intro\n$finalText',
      dedupeRepeatedText: true,
      suppressTextBeforeActions: true,
    ));

    expect(find.textContaining(intro), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.textContaining(finalText), findsOneWidget);
  });

  testWidgets('LM Studio renderer suppresses repeated text after tools',
      (tester) async {
    const repeated = 'I will inspect the workspace before making changes.';
    const finalText = 'The issue is caused by repeated final output.';
    final elements = <ConversationElement>[
      ConversationElement.text(repeated),
      ConversationElement.tool(_tool()),
      ConversationElement.text('$repeated\n$finalText'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: '$repeated\n$finalText',
      dedupeRepeatedText: true,
      suppressTextBeforeActions: true,
    ));

    expect(find.textContaining(repeated), findsOneWidget);
    expect(find.textContaining(finalText), findsOneWidget);
  });

  testWidgets('consecutive tools render as one compact expandable row',
      (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.text('I will inspect files.'),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'bash')),
      ConversationElement.tool(_tool(id: 'tool-2', name: 'read_file')),
      ConversationElement.text('I found the issue.'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: 'I will inspect files.\nI found the issue.',
      dedupeRepeatedText: true,
      suppressTextBeforeActions: true,
    ));

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-summary-row')), findsOneWidget);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('tool-row')), findsNWidgets(2));
  });

  testWidgets('failed tool loop stays compact and expandable', (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.text('I will run the command.'),
      ConversationElement.tool(_tool(isError: true)),
      ConversationElement.text('The command failed.'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: 'I will run the command.\nThe command failed.',
      dedupeRepeatedText: true,
      suppressTextBeforeActions: true,
    ));

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.textContaining('failed'), findsWidgets);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('tool-row')), findsOneWidget);
  });
}
```

- [ ] **Step 3: Run widget tests and verify failures**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/lm_studio_conversation_display_test.dart
```

Expected before implementation: tests that require visible pre-tool text and stable compact-row keys fail.

- [ ] **Step 4: Commit red tests and harness**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover lm studio compact conversation rendering"
```

---

### Task 3: Preserve live pre-tool assistant text in the renderer

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Test: `clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Update renderer text suppression logic**

In `_buildConversationElementWidgets(...)`, replace this block:

```dart
if (suppressTextBeforeActions &&
    _hasLaterConversationAction(elements, index)) {
  if (lmStudioRepeatedAssistantTextKey(text).isNotEmpty) {
    seenTextBlocks.add(text);
  }
  continue;
}
if (dedupeRepeatedText) {
  text = dedupeLMStudioRepeatedAssistantText(text, seenTextBlocks);
  if (text.trim().isEmpty) {
    continue;
  }
  seenTextBlocks.add(text);
}
```

with:

```dart
if (dedupeRepeatedText) {
  text = dedupeLMStudioRepeatedAssistantText(text, seenTextBlocks);
  if (lmStudioRepeatedAssistantTextKey(element.text).isNotEmpty) {
    seenTextBlocks.add(element.text);
  }
  if (text.trim().isEmpty) {
    continue;
  }
} else if (suppressTextBeforeActions &&
    _hasLaterConversationAction(elements, index)) {
  continue;
}
```

This keeps LM Studio's first streamed text visible because `_MessageView` passes both `dedupeRepeatedText: true` and `suppressTextBeforeActions: true` for LM Studio. Non-deduped callers still keep the old suppression behavior.

- [ ] **Step 2: Run the LM Studio renderer tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/lm_studio_conversation_display_test.dart --plain-name 'LM Studio renderer keeps streamed text before inline tools'
flutter test test/lm_studio_conversation_display_test.dart --plain-name 'LM Studio renderer suppresses repeated text after tools'
```

Expected: both pass after the renderer change.

- [ ] **Step 3: Run copy/model regression tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'LM Studio assistant copy keeps first streamed text before tools'
flutter test test/runtime_models_test.dart --plain-name 'LM Studio assistant copy removes repeated text after tools'
```

Expected: both pass.

- [ ] **Step 4: Commit Task 3**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: show lm studio streamed text before tools"
```

---

### Task 4: Make compact inline tool rows testable and keep expansion intact

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart`
- Test: `clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [ ] **Step 1: Add a stable key to the collapsed row**

In `_TurnActivitySummaryState.build`, find the first `Row(` inside the summary column and change it to:

```dart
Row(
  key: const ValueKey('turn-activity-summary-row'),
  children: [
```

- [ ] **Step 2: Add a stable key to expanded tool rows**

Find the expanded details loop:

```dart
for (final toolDisplay in display.tools) ...[
  _ToolRow(
```

Wrap `_ToolRow` with a keyed subtree:

```dart
for (final toolDisplay in display.tools) ...[
  KeyedSubtree(
    key: const ValueKey('tool-row'),
    child: _ToolRow(
      tool: toolDisplay.tool,
      onStopRunningTool: widget.onStopRunningTool,
      workspacePath: widget.workspacePath,
      runtimeBaseUrl: widget.runtimeBaseUrl,
      onShowArtifactInReview: widget.onShowArtifactInReview,
      onOpenBrowserTarget: widget.onOpenBrowserTarget,
      onOpenArtifact: widget.onOpenArtifact,
    ),
  ),
  const SizedBox(height: 4),
],
```

- [ ] **Step 3: Keep the compact row visually one-line**

Verify the existing title widget still has:

```dart
maxLines: 1,
overflow: TextOverflow.ellipsis,
```

on both `_RunningToolRevealText` and `Text` branches for `display.collapsedLabel`. If either branch lacks those fields, add them exactly.

- [ ] **Step 4: Run compact row widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/lm_studio_conversation_display_test.dart --plain-name 'consecutive tools render as one compact expandable row'
flutter test test/lm_studio_conversation_display_test.dart --plain-name 'failed tool loop stays compact and expandable'
```

Expected: both pass.

- [ ] **Step 5: Run browser preview regression tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart --plain-name 'tool-output-only URL does not render browser preview action'
flutter test test/browser_preview_test.dart --plain-name 'assistant-summary URL renders browser preview action'
```

Expected: both pass; compact row changes must not reintroduce tool-output URL action chips.

- [ ] **Step 6: Commit Task 4**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: stabilize compact tool activity rows"
```

---

### Task 5: Add final-output duplicate insertion guard helper

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add failing tests for final-output insertion decisions**

Append near the LM Studio copy tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('LM Studio final output is skipped when it repeats streamed text', () {
  final assistant = ChatMessage.assistant(
    '',
    conversationDisplayMode: ConversationDisplayMode.lmstudio,
  );
  const streamed = 'The answer is ready.';
  assistant.appendText(streamed);

  expect(shouldInsertFinalAssistantOutput(assistant, streamed), isFalse);
  expect(shouldInsertFinalAssistantOutput(assistant, ' $streamed\n'), isFalse);
});

test('LM Studio final output is inserted when no streamed text exists', () {
  final assistant = ChatMessage.assistant(
    '',
    conversationDisplayMode: ConversationDisplayMode.lmstudio,
  );

  expect(shouldInsertFinalAssistantOutput(assistant, 'The answer is ready.'), isTrue);
});

test('Codex final output insertion keeps existing empty-text behavior', () {
  final assistant = ChatMessage.assistant('');
  assistant.appendText('Already streamed.');

  expect(shouldInsertFinalAssistantOutput(assistant, 'Already streamed.'), isFalse);
});
```

- [ ] **Step 2: Run the failing helper tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'LM Studio final output is skipped when it repeats streamed text'
flutter test test/runtime_models_test.dart --plain-name 'LM Studio final output is inserted when no streamed text exists'
flutter test test/runtime_models_test.dart --plain-name 'Codex final output insertion keeps existing empty-text behavior'
```

Expected before implementation: fail because `shouldInsertFinalAssistantOutput` does not exist.

- [ ] **Step 3: Implement the helper**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, after `dedupeLMStudioRepeatedAssistantText(...)`, add:

```dart
bool shouldInsertFinalAssistantOutput(
  ChatMessage assistant,
  String finalOutput,
) {
  final output = finalOutput.trim();
  if (output.isEmpty) {
    return false;
  }
  final existing = assistant.text.trim();
  if (existing.isEmpty) {
    return true;
  }
  if (!assistant.usesLMStudioConversationDisplay) {
    return false;
  }
  final existingKey = lmStudioRepeatedAssistantTextKey(existing);
  final outputKey = lmStudioRepeatedAssistantTextKey(output);
  if (existingKey.isNotEmpty && existingKey == outputKey) {
    return false;
  }
  final deduped = dedupeLMStudioRepeatedAssistantText(
    output,
    visibleLMStudioAssistantTextBlocks(assistant.displayElements),
  );
  return deduped.trim().isNotEmpty && deduped.trim() != output;
}
```

This preserves the existing rule that final output is inserted only when assistant text is empty, and makes the LM Studio duplicate decision explicit and testable.

- [ ] **Step 4: Run helper tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'LM Studio final output is skipped when it repeats streamed text'
flutter test test/runtime_models_test.dart --plain-name 'LM Studio final output is inserted when no streamed text exists'
flutter test test/runtime_models_test.dart --plain-name 'Codex final output insertion keeps existing empty-text behavior'
```

Expected: all pass.

- [ ] **Step 5: Commit Task 5**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: document lm studio final output dedupe"
```

---

### Task 6: Wire final-output guard into active and inactive done/error handling

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Replace active done final-output condition**

In `_applyEventToChat`, inside `case 'done':`, replace:

```dart
if (assistant.text.trim().isEmpty &&
    result.output.trim().isNotEmpty) {
```

with:

```dart
if (shouldInsertFinalAssistantOutput(assistant, result.output)) {
```

Keep the existing `isUnknownAutoByTasteCommandOutput(...)` block and `assistant.insertTextBeforeToolsWhenEmpty(output);` unchanged inside the condition.

- [ ] **Step 2: Replace inactive done final-output condition**

In `_applyInactiveDoneEventToChat`, replace:

```dart
if (assistant.text.trim().isEmpty && result.output.trim().isNotEmpty) {
```

with:

```dart
if (shouldInsertFinalAssistantOutput(assistant, result.output)) {
```

Keep the body unchanged.

- [ ] **Step 3: Replace error final-output conditions**

In active `case 'error':`, replace:

```dart
if (event.result?.output.trim().isNotEmpty ?? false) {
  assistant.insertTextBeforeToolsWhenEmpty(event.result!.output);
}
```

with:

```dart
final resultOutput = event.result?.output ?? '';
if (shouldInsertFinalAssistantOutput(assistant, resultOutput)) {
  assistant.insertTextBeforeToolsWhenEmpty(resultOutput);
}
```

In `_applyInactiveErrorEventToChat`, replace:

```dart
if (result?.output.trim().isNotEmpty ?? false) {
  assistant.insertTextBeforeToolsWhenEmpty(result!.output);
}
```

with:

```dart
final resultOutput = result?.output ?? '';
if (shouldInsertFinalAssistantOutput(assistant, resultOutput)) {
  assistant.insertTextBeforeToolsWhenEmpty(resultOutput);
}
```

- [ ] **Step 4: Run targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'LM Studio final output is skipped when it repeats streamed text'
flutter test test/runtime_models_test.dart --plain-name 'LM Studio final output is inserted when no streamed text exists'
flutter test test/lm_studio_conversation_display_test.dart
```

Expected: all pass.

- [ ] **Step 5: Commit Task 6**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: skip repeated lm studio final output"
```

---

### Task 7: Run full targeted regression suite

**Files:**
- Verify only; no planned modifications.

- [ ] **Step 1: Run LM Studio widget tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/lm_studio_conversation_display_test.dart
```

Expected: all tests pass.

- [ ] **Step 2: Run runtime model tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: all tests pass.

- [ ] **Step 3: Run browser preview tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
```

Expected: all tests pass.

- [ ] **Step 4: Run Flutter analyzer if available**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new analysis errors from touched files.

- [ ] **Step 5: Commit any final test-only adjustments**

If the verification steps required small test-only fixes, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/browser_preview_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: verify lm studio compact chat regressions"
```

If no files changed, skip this commit.

---

## Self-Review

- Spec coverage:
  - Live assistant text before tools: Task 2 red test, Task 3 implementation.
  - Inline one-line tool row: Task 2 red test, Task 4 stable row and one-line verification.
  - Expansion/details preserved: Task 2 and Task 4 expansion assertions.
  - Final duplicate output hidden: Task 5 helper tests, Task 6 event wiring.
  - Copy/export no duplicates: Task 1 model tests and implementation.
  - Browser preview unchanged: Task 4 and Task 7 browser preview regression tests.
  - Non-LM Studio behavior unchanged: Task 1 Codex copy test and targeted regressions.
- Placeholder scan: no `TBD`, `TODO`, or open-ended implementation steps remain.
- Type consistency: all referenced public types/functions are existing (`ChatMessage`, `RuntimeTool`, `ConversationElement`, `ConversationDisplayMode`) or introduced before use (`visibleLMStudioAssistantTextBlocks`, `shouldInsertFinalAssistantOutput`, `ConversationElementWidgetsTestHarness`).
