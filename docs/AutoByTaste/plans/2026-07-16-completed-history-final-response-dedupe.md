# Completed History Final Response Dedupe Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Prevent completed chat history from rendering the canonical final assistant response as redundant activity around the Worked card.

**Architecture:** Strengthen `CompletedConversationTurnSegments` so canonical final response text is excluded from completed work transcript extraction. Keep completed-history widgets on the existing data flow: the Worked card consumes work transcript elements, while assistant rows consume `visibleFinalResponseElements(...)`.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `tastecode_ui/main.dart` exports.

---

## Scope Check

The approved spec covers one focused frontend rendering bug. It does not require backend changes, visual redesign, or broad chat-history refactoring. The plan touches one domain helper and one completed-history widget test file.

## File Structure

- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/completed_conversation_turn_segments.dart`
  - Owns completed assistant turn segmentation.
  - Add canonical-final-response comparison and pass `finalText` into work transcript extraction.

- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart`
  - Add pure segmentation regression coverage.
  - Add completed-history replay coverage proving final response appears once when duplicated in message elements.

---

### Task 1: Add failing domain segmentation regression

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart`

- [ ] **Step 1: Insert the failing test after the existing first pure segmentation test**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart` and insert this test immediately after the test named `completed turn domain segments separate work transcript from final response`:

```dart
  test(
    'completed turn domain segments exclude canonical final response from work transcript',
    () {
      final tool = RuntimeTool(
        id: 'tool-final-dedupe',
        name: 'bash',
        input: jsonEncode({'command': 'echo ok'}),
        output: 'ok',
        isError: false,
        running: false,
      );
      final segments = CompletedConversationTurnSegments.fromElements(
        [
          ConversationElement.text('I will inspect the project.'),
          ConversationElement.tool(tool),
          ConversationElement.text(
            'Final answer: completed history now replays correctly.',
          ),
        ],
        finalText: 'Final answer: completed history now replays correctly.',
      );

      expect(segments.hasWorkTranscript, isTrue);
      expect(
        segments.workTranscriptElements.map((element) => element.text).toList(),
        ['I will inspect the project.'],
      );
      expect(
        segments.workTranscriptElements.map((element) => element.kind).toList(),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
        ],
      );
      expect(
        segments
            .visibleFinalResponseElements(
              finalText: 'Final answer: completed history now replays correctly.',
            )
            .single
            .text,
        'Final answer: completed history now replays correctly.',
      );
    },
  );
```

- [ ] **Step 2: Run the new focused test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_history_worked_card_test.dart \
  --plain-name 'completed turn domain segments exclude canonical final response from work transcript'
```

Expected result before implementation: FAIL because `workTranscriptElements` still includes the canonical final response text.

- [ ] **Step 3: Commit the failing regression test**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover completed history final response transcript dedupe"
```

---

### Task 2: Implement canonical final response filtering in the segmentation domain

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/completed_conversation_turn_segments.dart`
- Test: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart`

- [ ] **Step 1: Update the factory to pass `finalText` into work transcript extraction**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/completed_conversation_turn_segments.dart`, replace the current `final workTranscriptElements = ...` block inside `CompletedConversationTurnSegments.fromElements` with:

```dart
    final workTranscriptElements =
        completedWorkTranscriptElementsBeforeFinalOutput(
      elements,
      finalOutputElements: finalOutputElements,
      finalText: finalText,
    );
```

- [ ] **Step 2: Extend the function signature**

In the same file, replace the function signature:

```dart
List<ConversationElement> completedWorkTranscriptElementsBeforeFinalOutput(
  List<ConversationElement> elements, {
  required List<ConversationElement> finalOutputElements,
}) {
```

with:

```dart
List<ConversationElement> completedWorkTranscriptElementsBeforeFinalOutput(
  List<ConversationElement> elements, {
  required List<ConversationElement> finalOutputElements,
  String finalText = '',
}) {
```

- [ ] **Step 3: Add exact canonical-final comparison helpers**

Still in `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/completed_conversation_turn_segments.dart`, add these helpers after `completedWorkTranscriptElementsBeforeFinalOutput(...)` and before `hasCompletedWorkTranscript(...)`:

```dart
bool _isCanonicalCompletedFinalTextElement(
  ConversationElement element,
  String finalText,
) {
  if (element.kind != ConversationElementKind.text) {
    return false;
  }
  final canonicalFinalText = _normalizeCompletedFinalText(finalText);
  if (canonicalFinalText.isEmpty) {
    return false;
  }
  return _normalizeCompletedFinalText(element.text) == canonicalFinalText;
}

String _normalizeCompletedFinalText(String text) => text.trim();
```

- [ ] **Step 4: Filter canonical final response text out of transcript extraction**

Inside `completedWorkTranscriptElementsBeforeFinalOutput(...)`, find the `case ConversationElementKind.text:` branch. Replace this block:

```dart
      case ConversationElementKind.text:
      case ConversationElementKind.reasoning:
        if (element.text.trim().isEmpty) {
          continue;
        }
        transcript.add(element);
        break;
```

with:

```dart
      case ConversationElementKind.text:
        if (element.text.trim().isEmpty ||
            _isCanonicalCompletedFinalTextElement(element, finalText)) {
          continue;
        }
        transcript.add(element);
        break;
      case ConversationElementKind.reasoning:
        if (element.text.trim().isEmpty) {
          continue;
        }
        transcript.add(element);
        break;
```

- [ ] **Step 5: Run the focused segmentation test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_history_worked_card_test.dart \
  --plain-name 'completed turn domain segments exclude canonical final response from work transcript'
```

Expected result after implementation: PASS.

- [ ] **Step 6: Run all completed-history worked-card tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_history_worked_card_test.dart
```

Expected result: PASS.

- [ ] **Step 7: Commit the domain implementation**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/completed_conversation_turn_segments.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: dedupe completed history final response activity"
```

---

### Task 3: Add completed-history replay widget regression

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart`

- [ ] **Step 1: Insert a widget test for collapsed and expanded replay**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart` and insert this test after the test named `completed history replay prefers canonical final text over stale post-tool transcript`:

```dart
  testWidgets(
    'completed history replay does not show canonical final response in Worked activity',
    (tester) async {
      final tool = RuntimeTool(
        id: 'tool-final-response-dedupe',
        name: 'bash',
        input: jsonEncode({'command': 'echo ok'}),
        output: 'ok',
        isError: false,
        running: false,
      );
      final assistant = ChatMessage.assistant(
        'Final answer: completed history now replays correctly.',
      )
        ..tools['tool-final-response-dedupe'] = tool
        ..elements.add(ConversationElement.text('I will inspect the project.'))
        ..elements.add(ConversationElement.tool(tool))
        ..elements.add(ConversationElement.text(
          'Final answer: completed history now replays correctly.',
        ));

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          completedHistoryReplay: true,
          messages: [
            ChatMessage.user('make it work'),
            assistant,
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('make it work'), findsOneWidget);
      expect(find.text('Worked • 1 tool'), findsOneWidget);
      expect(
        find.textContaining(
          'Final answer: completed history now replays correctly.',
          findRichText: true,
        ),
        findsOneWidget,
      );
      expect(find.text('I will inspect the project.'), findsNothing);
      expect(
        tester.getTopLeft(find.text('Worked • 1 tool')).dy,
        lessThan(
          tester
              .getTopLeft(find.textContaining(
                'Final answer: completed history now replays correctly.',
                findRichText: true,
              ))
              .dy,
        ),
      );

      await tester.tap(find.text('Worked • 1 tool'));
      await tester.pumpAndSettle();

      expect(find.text('I will inspect the project.'), findsOneWidget);
      expect(
        find.textContaining(
          'Final answer: completed history now replays correctly.',
          findRichText: true,
        ),
        findsOneWidget,
      );
      expect(
        tester.getTopLeft(find.text('I will inspect the project.')).dy,
        lessThan(
          tester
              .getTopLeft(find.textContaining(
                'Final answer: completed history now replays correctly.',
                findRichText: true,
              ))
              .dy,
        ),
      );
    },
  );
```

- [ ] **Step 2: Run the new widget test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_history_worked_card_test.dart \
  --plain-name 'completed history replay does not show canonical final response in Worked activity'
```

Expected result: PASS. If it fails because the final response is found twice, inspect whether the helper from Task 2 was applied to all transcript paths.

- [ ] **Step 3: Run all completed-history worked-card tests again**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_history_worked_card_test.dart
```

Expected result: PASS.

- [ ] **Step 4: Commit the widget regression**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: verify completed history final answer appears once"
```

---

### Task 4: Run focused validation and finalize

**Files:**
- Verify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/completed_conversation_turn_segments.dart`
- Verify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart`
- Verify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Run the focused validation suite from the spec**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_history_worked_card_test.dart test/completed_tool_turn_summary_display_test.dart
```

Expected result: PASS.

- [ ] **Step 2: Run model tests if focused validation shows model impact**

If Step 1 fails in model conversion or conversation segmentation code, run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected result: PASS, or failures unrelated to completed final response dedupe must be documented before proceeding.

- [ ] **Step 3: Check the diff is scoped**

```bash
git -C /Users/dev/autobytaste/taste-code diff -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/completed_conversation_turn_segments.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected diff: only the segmentation helper/signature call and the two regression tests. Existing unrelated modified files may remain in `git status`; do not include them in this task's final commit.

- [ ] **Step 4: Commit any final validation-only adjustments**

If Step 1 or Step 2 required small test expectation adjustments, commit only the relevant files:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/completed_conversation_turn_segments.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: validate completed history final response dedupe"
```

If there are no additional adjustments, do not create an empty commit.

---

## Self-Review

- Spec coverage: The plan implements domain-level canonical final response filtering, preserves existing UI rendering flow, and adds pure plus widget regressions for collapsed and expanded completed-history replay.
- Placeholder scan: The plan contains no placeholder implementation sections and no vague test instructions.
- Type consistency: The plan uses existing types and methods: `CompletedConversationTurnSegments`, `ConversationElement`, `ConversationElementKind`, `RuntimeTool`, `ChatMessage`, and `ConversationSurfaceTestHarness`.
- Scope check: The plan avoids backend, visual redesign, tool rendering, and broad fuzzy matching changes.
