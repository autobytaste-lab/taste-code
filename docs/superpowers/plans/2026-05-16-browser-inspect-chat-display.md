# Browser Inspect Chat Display Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Browser inspect mode sends full element context to the backend while the chat conversation displays only compact `Inspect ...` text chosen from accessible labels.

**Architecture:** Keep the fix in the existing Flutter browser preview and chat submission boundary. `browser_preview.dart` formats the full private prompt and compact display text; the existing chat queue/message flow preserves `input` for execution and `displayText` for user-visible rendering.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode UI runtime models and browser preview domain.

---

## File Structure

- Modify `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`
  - Add compact semantic label helpers for inspect display text.
  - Keep full prompt formatting pointer-first for rendered surfaces.
  - Preserve minimum send context when pointer/hit-test context exists.
- Modify `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
  - Add/adjust unit tests for accessible-label priority, fallback order, private prompt content, and compact display text privacy.
- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` only if tests reveal a missing display-text contract.
  - Expected likely no-op: current `QueuedChatInput.displayText` and `visibleQueuedInputText` already support the required split.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart` only if tests reveal browser inspect is not passing both values.
  - Expected likely no-op: `_submitBrowserElementPrompt` already calls `_submitPrompt(message, displayText: displayText)`.
- Modify `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart` only if a widget test shows user rendering ignores compact message text.
  - Expected likely no-op: queued input becomes `ChatMessage.user(visibleQueuedInputText(queued))`, so the rendered message should already be compact.

Do not add backend request types. Do not redesign the browser picker. Do not show full inspect prompts in chat by default.

---

### Task 1: Lock down inspect prompt and display-text formatting

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`

- [ ] **Step 1: Write failing tests for semantic display labels and privacy**

In `clients/flutter/tastecode_ui/test/browser_preview_test.dart`, inside `group('formatBrowserElementChatPrompt', () {`, replace the existing two display text tests at the end of the group with these tests:

```dart
    test('formats compact display text from accessible labels first', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'selector': '#save-button',
        'text': 'Save changes',
        'tagName': 'button',
        'id': 'save-button',
        'classes': ['primary'],
        'attributes': {
          'aria-label': 'Save project',
          'title': 'Save title fallback',
        },
        'domSnippet': '<button id="save-button" aria-label="Save project">Save changes</button>',
      });

      final displayText = formatBrowserElementChatDisplayText(
        userRequest: 'Make this primary.',
        context: context,
      );

      expect(displayText, 'Inspect Save project');
      expect(displayText, isNot(contains('Make this primary.')));
      expect(displayText, isNot(contains('Selected browser element context')));
      expect(displayText, isNot(contains('<button')));
    });

    test('display text falls back through title text selector tag and generic label', () {
      final titleContext = BrowserElementContext.fromJson({
        'tagName': 'button',
        'attributes': {'title': 'Open settings'},
      });
      expect(
        formatBrowserElementChatDisplayText(
          userRequest: 'Update this.',
          context: titleContext,
        ),
        'Inspect Open settings',
      );

      final textContext = BrowserElementContext.fromJson({
        'tagName': 'span',
        'text': 'Account menu',
      });
      expect(
        formatBrowserElementChatDisplayText(
          userRequest: 'Update this.',
          context: textContext,
        ),
        'Inspect Account menu',
      );

      final selectorContext = BrowserElementContext.fromJson({
        'selector': 'main > button.primary',
        'tagName': 'button',
      });
      expect(
        formatBrowserElementChatDisplayText(
          userRequest: 'Update this.',
          context: selectorContext,
        ),
        'Inspect main > button.primary',
      );

      final tagContext = BrowserElementContext.fromJson({
        'tagName': 'section',
      });
      expect(
        formatBrowserElementChatDisplayText(
          userRequest: 'Update this.',
          context: tagContext,
        ),
        'Inspect section',
      );

      final genericContext = BrowserElementContext.fromJson({});
      expect(
        formatBrowserElementChatDisplayText(
          userRequest: 'Update this.',
          context: genericContext,
        ),
        'Inspect selected element',
      );
    });

    test('partial pointer context remains sendable and includes precise point', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'selectionPoint': {
          'available': true,
          'viewportX': 300,
          'viewportY': 200,
          'pageX': 300,
          'pageY': 200,
          'elementX': 20,
          'elementY': 10,
          'eventType': 'pointerdown',
        },
        'hitTargetPath': ['flt-glass-pane', 'body'],
      });

      expect(context.hasMinimumSendContext, isTrue);

      final message = formatBrowserElementChatPrompt(
        userRequest: 'Fix the clicked item.',
        context: context,
      );

      expect(message, contains('Fix the clicked item.'));
      expect(message, contains('- Selection source: pointerdown'));
      expect(message, contains('- Selected point: viewport 300,200'));
      expect(message, contains('- Hit test path: flt-glass-pane -> body'));
      expect(message, contains('Context extraction was partial.'));
    });
```

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart --plain-name "formats compact display text from accessible labels first"
```

Expected: FAIL because `formatBrowserElementChatDisplayText` currently returns text like `Inspect item #save-button: Make this primary.` instead of `Inspect Save project`.

Then run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart --plain-name "display text falls back through title text selector tag and generic label"
```

Expected: FAIL for the same display-text format/fallback mismatch.

- [ ] **Step 3: Implement semantic compact display labels**

In `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`, replace the current `formatBrowserElementChatDisplayText` implementation with this implementation and helper functions near it:

```dart
String formatBrowserElementChatDisplayText({
  required String userRequest,
  required BrowserElementContext context,
}) {
  final label = _browserElementDisplayName(context);
  return 'Inspect $label';
}

String _browserElementDisplayName(BrowserElementContext context) {
  final semantic = _firstNonEmpty([
    context.attributes['aria-label'],
    context.attributes['title'],
    context.attributes['alt'],
    context.attributes['data-testid'],
    context.attributes['data-test-id'],
    context.attributes['name'],
  ]);
  if (semantic.isNotEmpty) {
    return _compactBrowserDisplayName(semantic);
  }

  final role = context.attributes['role']?.trim() ?? '';
  final text = _compactBrowserDisplayName(context.text);
  if (role.isNotEmpty && text.isNotEmpty) {
    return _compactBrowserDisplayName('$text $role');
  }
  if (text.isNotEmpty) {
    return text;
  }

  final selector = _compactBrowserDisplayName(context.selector);
  if (selector.isNotEmpty) {
    return selector;
  }

  final tag = _compactBrowserDisplayName(context.tagName);
  if (tag.isNotEmpty && tag != 'element') {
    return tag;
  }

  return 'selected element';
}

String _firstNonEmpty(Iterable<String?> values) {
  for (final value in values) {
    final trimmed = value?.trim() ?? '';
    if (trimmed.isNotEmpty) {
      return trimmed;
    }
  }
  return '';
}

String _compactBrowserDisplayName(String value, {int max = 80}) {
  final compact = value.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact.length <= max) {
    return compact;
  }
  return '${compact.substring(0, max).trim()}…';
}
```

If `_firstNonEmpty` already exists in the file after implementation begins, do not duplicate it; reuse or rename the helper consistently.

- [ ] **Step 4: Run browser preview tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit Task 1**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/browser_preview_test.dart

git -C /Users/dev/autobytaste/taste-code commit -m "fix(ui): compact browser inspect display text"
```

Expected: commit succeeds.

---

### Task 2: Lock down queued input preservation for full inspect input and compact display text

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` only if the test fails for missing behavior

- [ ] **Step 1: Write failing or characterization tests for queued input display contract**

In `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, add a new group near the other chat/runtime model tests:

```dart
  group('queued input visible text', () {
    test('prefers compact display text while preserving full input', () {
      const fullInspectPrompt = '''
Update the selected browser preview element:

User request:
Make this primary.

Selected browser element context:
- Selector: #save-button
- Text: Save changes
''';
      final queued = QueuedChatInput(
        id: 42,
        input: fullInspectPrompt,
        displayText: 'Inspect Save project',
        attachments: const [],
      );

      expect(queued.input, contains('Selected browser element context'));
      expect(visibleQueuedInputText(queued), 'Inspect Save project');
      expect(visibleQueuedInputText(queued), isNot(contains('Selected browser element context')));
    });

    test('falls back to full input when display text is empty', () {
      final queued = QueuedChatInput(
        id: 43,
        input: 'Plain user request',
        displayText: '   ',
        attachments: const [],
      );

      expect(visibleQueuedInputText(queued), 'Plain user request');
    });
  });
```

- [ ] **Step 2: Run tests to verify current behavior**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "queued input visible text"
```

Expected: PASS if the current model already supports the contract. If it fails, the expected failure should show `visibleQueuedInputText` returning the full prompt or blank text.

- [ ] **Step 3: Implement only if Step 2 fails**

If the tests fail, update `visibleQueuedInputText` in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` to prefer non-empty `displayText` and fall back to `input`:

```dart
String visibleQueuedInputText(QueuedChatInput queued) {
  final display = queued.displayText.trim();
  if (display.isNotEmpty) {
    return display;
  }
  return queued.input.trim();
}
```

Do not remove any existing special handling unless the failing test output proves it conflicts with inspect display text. If special handling exists, preserve it after the non-empty display text preference.

- [ ] **Step 4: Run runtime model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit Task 2**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart

git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): cover compact queued inspect text"
```

Expected: commit succeeds. If `runtime_models.dart` was unchanged, Git will commit only the test file.

---

### Task 3: Add conversation rendering coverage for hidden full inspect prompt

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart` only if the test fails for missing behavior

- [ ] **Step 1: Write widget test for compact inspect user message**

In `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`, add this test near other conversation message rendering tests:

```dart
  testWidgets('inspect user message renders compact text without full prompt',
      (tester) async {
    const fullInspectPrompt = '''
Update the selected browser preview element:

User request:
Make this primary.

Selected browser element context:
- Selector: #save-button
- Text: Save changes
''';

    await tester.pumpWidget(
      ConversationMessageTestHarness(
        message: ChatMessage.user('Inspect Save project'),
      ),
    );

    expect(find.text('Inspect Save project'), findsOneWidget);
    expect(find.textContaining('Selected browser element context'), findsNothing);
    expect(find.textContaining(fullInspectPrompt), findsNothing);
  });
```

If `ConversationMessageTestHarness` is not available in this file, use the existing harness pattern in the same file that pumps a user `ChatMessage` through `_MessageView`. If no single-message harness exists, add a minimal test harness to `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart` test exports only if existing test exports already follow that pattern; otherwise place the test in the existing conversation test file with the available harness.

- [ ] **Step 2: Run the widget test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart --plain-name "inspect user message renders compact text without full prompt"
```

Expected: PASS if the current chat flow creates `ChatMessage.user(visibleQueuedInputText(queued))`. If it fails because the harness name is wrong, adjust only the test harness usage to match existing local harness names. If it fails because the UI renders full prompt text, continue to Step 3.

- [ ] **Step 3: Implement only if rendering ignores compact text**

If the test shows `conversation_message.dart` renders a full prompt despite the `ChatMessage.user('Inspect Save project')` input, update the user-message render branch in `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart` to render `message.text` exactly for `MessageRole.user` and avoid recomputing from hidden input metadata.

The user branch should effectively preserve this behavior:

```dart
final visibleText = message.text.trim();
return SelectableText(
  visibleText,
  // keep existing style and selection configuration here
);
```

Do not change assistant rendering.

- [ ] **Step 4: Run the focused widget test and related conversation tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart --plain-name "inspect user message renders compact text without full prompt"
flutter test test/conversation_cheap_streaming_test.dart test/conversation_mermaid_display_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit Task 3**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart

git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): hide full browser inspect prompt in chat"
```

Expected: commit succeeds. If `conversation_message.dart` was unchanged, Git will commit only the test file.

---

### Task 4: Verify browser inspect submission boundary

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart` only if inspection submission no longer passes compact display text

- [ ] **Step 1: Add a pure contract test for the submission values**

In `clients/flutter/tastecode_ui/test/browser_preview_test.dart`, add this test inside `group('formatBrowserElementChatPrompt', () {` after the display text tests:

```dart
    test('inspect submission pair keeps full input separate from compact display text', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'selector': '#save-button',
        'text': 'Save changes',
        'tagName': 'button',
        'attributes': {'aria-label': 'Save project'},
        'domSnippet': '<button id="save-button">Save changes</button>',
        'selectionPoint': {
          'available': true,
          'viewportX': 100,
          'viewportY': 50,
          'elementX': 20,
          'elementY': 10,
          'eventType': 'pointerdown',
        },
      });

      final fullInput = formatBrowserElementChatPrompt(
        userRequest: 'Make this primary.',
        context: context,
      );
      final displayText = formatBrowserElementChatDisplayText(
        userRequest: 'Make this primary.',
        context: context,
      );

      expect(fullInput, contains('Update the selected browser preview element:'));
      expect(fullInput, contains('Selected browser element context:'));
      expect(fullInput, contains('Make this primary.'));
      expect(displayText, 'Inspect Save project');
      expect(displayText, isNot(contains('Make this primary.')));
      expect(displayText, isNot(contains('Selected browser element context:')));
    });
```

This locks the same pair that `_submitBrowserElementPrompt` sends to `_submitPrompt(message, displayText: displayText)`.

- [ ] **Step 2: Run browser preview tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
```

Expected: PASS.

- [ ] **Step 3: Inspect submission code manually**

Open `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart` and confirm `_submitBrowserElementPrompt` still contains this flow:

```dart
    final message = formatBrowserElementChatPrompt(
      userRequest: trimmed,
      context: context,
      sourceTrace: sourceTrace,
    );
    final displayText = formatBrowserElementChatDisplayText(
      userRequest: trimmed,
      context: context,
    );
    await _submitPrompt(message, displayText: displayText);
```

If this exact flow is missing, restore it.

- [ ] **Step 4: Commit Task 4**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/browser_preview_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart

git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): verify browser inspect input display split"
```

Expected: commit succeeds. If `taste_code_home_chat_history.dart` was unchanged, Git will commit only the test file.

---

### Task 5: Final validation and cleanup

**Files:**
- Verify: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
- Verify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Verify: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`

- [ ] **Step 1: Run focused Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test \
  test/browser_preview_test.dart \
  test/runtime_models_test.dart \
  test/assistant_blurry_reveal_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run static analysis for the Flutter UI package**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: exits 0 with no new errors.

- [ ] **Step 3: Review git diff for accidental full prompt display**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff -- \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/browser_preview_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
```

Expected: Diff shows compact display text uses `Inspect ...`, full prompt remains only in backend input formatting tests, and no user-visible UI path renders `Selected browser element context` for inspect messages.

- [ ] **Step 4: Commit final validation changes if any**

If Step 2 or Step 3 required cleanup, commit it:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/browser_preview_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart

git -C /Users/dev/autobytaste/taste-code commit -m "chore(ui): validate browser inspect chat display"
```

Expected: commit succeeds, or there are no changes to commit.

---

## Self-Review

- Spec coverage:
  - Full prompt to backend: Tasks 1 and 4 cover prompt generation and input/display split.
  - Compact visible chat text: Tasks 1, 2, and 3 cover display formatter, queued visible text, and rendered message behavior.
  - Pointer target authoritative: Task 1 keeps point/hit-test prompt coverage and partial pointer sendability.
  - Accessible-label priority: Task 1 tests and implements semantic label fallback order.
  - No backend API change: File structure and tasks avoid backend files.
- Placeholder scan: The plan contains concrete steps, commands, and code snippets rather than deferred work markers.
- Type consistency: Plan uses existing `BrowserElementContext`, `BrowserSelectionPoint`, `QueuedChatInput`, `visibleQueuedInputText`, `ChatMessage.user`, `formatBrowserElementChatPrompt`, and `formatBrowserElementChatDisplayText` names as observed in the codebase.
