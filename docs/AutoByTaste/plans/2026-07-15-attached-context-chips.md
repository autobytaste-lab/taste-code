# Attached Context Chips Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show compact informational attached-context chips inside Flutter user message bubbles and include the chip labels in copied prompt text without revealing raw hidden/system prompt text.

**Architecture:** Add a focused presentation helper that derives attached-context chip models from existing `ChatMessage.displayElements`, specifically `ConversationElementKind.steerPrompt`, and use that helper from copy formatting and user-message rendering. Keep the backend/API/history contract unchanged for v1; live and restored messages render consistently because chips are derived from the message at render/copy time.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `tastecode_ui` presentation helper library and conversation widgets.

---

## Scope Check

The approved spec covers one coherent Flutter UI feature: derive attached-context chips from existing message data, render them in user prompt bubbles, and include labels in copied prompt text. It does not require backend/API/history schema changes, interactive chip details, or raw hidden prompt display. This is suitable for one implementation plan.

## File Structure

- Create: `clients/flutter/tastecode_ui/lib/src/domain/presentation_attached_context_chips.dart`
  - Defines `AttachedContextChipKind`, `AttachedContextChip`, and `attachedContextChipsForMessage(ChatMessage)`.
  - Owns all detection, deduplication, stable ordering, and copy-label formatting helpers.
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
  - Adds the new file as a `part` of the existing presentation helper library.
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_transcript_logs.dart`
  - Updates `formatChatMessageCopyText` for user messages to append `Attached modes: ...` when chips exist.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
  - Replaces the raw **Steering** block for attached user context with `_AttachedContextChipRow`.
  - Adds compact non-interactive chip-row widgets local to the conversation message component.
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Adds pure tests for chip derivation and copy behavior.
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Adds a widget smoke test that verifies chips render and raw steering text does not.

## Task 1: Add attached-context chip derivation helper

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/domain/presentation_attached_context_chips.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add failing model tests for chip derivation**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart` and add a call near the top of `main()` after the existing helper group calls:

```dart
  _attachedContextChipTests();
```

Then add this helper near the other private test helpers in the same file:

```dart
void _attachedContextChipTests() {
  group('attached context chips', () {
    ChatMessage userWithSteering(String steeringText, {String text = 'Build it'}) {
      final message = ChatMessage.user(text);
      message.elements.add(ConversationElement.text(text));
      message.elements.add(ConversationElement.steerPrompt(steeringText));
      return message;
    }

    List<String> labelsFor(ChatMessage message) =>
        attachedContextChipsForMessage(message).map((chip) => chip.label).toList();

    test('derive AutoByTaste chip from attached steering context', () {
      final message = userWithSteering(
        'Use the AutoByTaste brainstorming workflow before implementation.',
      );

      expect(labelsFor(message), ['AutoByTaste', 'Workflow']);
    });

    test('derive MCP chip from attached steering context', () {
      final message = userWithSteering(
        'Attach the MCP provider mode and available MCP tools.',
      );

      expect(labelsFor(message), ['MCP']);
    });

    test('derive Workflow chip from attached steering context', () {
      final message = userWithSteering(
        'Run this request in workflow mode with planning gates.',
      );

      expect(labelsFor(message), ['Workflow']);
    });

    test('dedupe multiple known signals in stable order', () {
      final message = userWithSteering(
        'MCP mode is enabled. AutoByTaste workflow mode is attached. MCP remains enabled.',
      );

      expect(labelsFor(message), ['AutoByTaste', 'MCP', 'Workflow']);
    });

    test('show generic chip for unknown attached context', () {
      final message = userWithSteering(
        'Use private repository-specific steering instructions.',
      );

      expect(labelsFor(message), ['Context attached']);
    });

    test('show no chips when there is no attached context', () {
      final message = ChatMessage.user('Please configure MCP in the visible prompt only.');

      expect(labelsFor(message), isEmpty);
    });

    test('do not infer chips from visible prompt text', () {
      final message = ChatMessage.user('Please configure MCP and AutoByTaste settings.');
      message.elements.add(ConversationElement.text(message.text));

      expect(labelsFor(message), isEmpty);
    });

    test('assistant messages never derive attached context chips', () {
      final message = ChatMessage.assistant('Done');
      message.elements.add(ConversationElement.steerPrompt('AutoByTaste MCP workflow'));

      expect(labelsFor(message), isEmpty);
    });
  });
}
```

- [ ] **Step 2: Run the new tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'attached context chips'
```

Expected: FAIL because `attachedContextChipsForMessage` is not defined.

- [ ] **Step 3: Add the helper file to the presentation helper library**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart` and add this `part` line after the existing `part 'presentation_transcript_logs.dart';` line:

```dart
part 'presentation_attached_context_chips.dart';
```

- [ ] **Step 4: Create the attached-context chip helper**

Create `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_attached_context_chips.dart` with this content:

```dart
// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

enum AttachedContextChipKind {
  autoByTaste,
  mcp,
  workflow,
  generic,
}

class AttachedContextChip {
  const AttachedContextChip({
    required this.kind,
    required this.label,
  });

  final AttachedContextChipKind kind;
  final String label;
}

List<AttachedContextChip> attachedContextChipsForMessage(
  ChatMessage message,
) {
  if (message.role != MessageRole.user) {
    return const <AttachedContextChip>[];
  }
  final attachedTexts = message.displayElements
      .where((element) => element.kind == ConversationElementKind.steerPrompt)
      .map((element) => element.text.trim())
      .where((text) => text.isNotEmpty)
      .toList(growable: false);
  if (attachedTexts.isEmpty) {
    return const <AttachedContextChip>[];
  }

  final haystack = attachedTexts.join('\n').toLowerCase();
  final kinds = <AttachedContextChipKind>{};
  if (_attachedContextMentionsAutoByTaste(haystack)) {
    kinds.add(AttachedContextChipKind.autoByTaste);
  }
  if (_attachedContextMentionsMcp(haystack)) {
    kinds.add(AttachedContextChipKind.mcp);
  }
  if (_attachedContextMentionsWorkflow(haystack)) {
    kinds.add(AttachedContextChipKind.workflow);
  }
  if (kinds.isEmpty) {
    return const <AttachedContextChip>[
      AttachedContextChip(
        kind: AttachedContextChipKind.generic,
        label: 'Context attached',
      ),
    ];
  }
  return <AttachedContextChip>[
    if (kinds.contains(AttachedContextChipKind.autoByTaste))
      const AttachedContextChip(
        kind: AttachedContextChipKind.autoByTaste,
        label: 'AutoByTaste',
      ),
    if (kinds.contains(AttachedContextChipKind.mcp))
      const AttachedContextChip(
        kind: AttachedContextChipKind.mcp,
        label: 'MCP',
      ),
    if (kinds.contains(AttachedContextChipKind.workflow))
      const AttachedContextChip(
        kind: AttachedContextChipKind.workflow,
        label: 'Workflow',
      ),
  ];
}

String attachedContextModesCopyLine(ChatMessage message) {
  final labels = attachedContextChipsForMessage(message)
      .map((chip) => chip.label.trim())
      .where((label) => label.isNotEmpty)
      .toList(growable: false);
  if (labels.isEmpty) {
    return '';
  }
  return 'Attached modes: ${labels.join(', ')}';
}

bool _attachedContextMentionsAutoByTaste(String value) {
  return value.contains('autobytaste') ||
      value.contains('auto by taste') ||
      value.contains('auto-by-taste');
}

bool _attachedContextMentionsMcp(String value) {
  return RegExp(r'(^|[^a-z0-9])mcp([^a-z0-9]|$)').hasMatch(value);
}

bool _attachedContextMentionsWorkflow(String value) {
  return value.contains('workflow') ||
      value.contains('workflow mode') ||
      value.contains('mode workflow');
}
```

- [ ] **Step 5: Run the chip derivation tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'attached context chips'
```

Expected: PASS. If the AutoByTaste test fails because it derives only `AutoByTaste`, keep the expected value as `['AutoByTaste', 'Workflow']` and update `_attachedContextMentionsWorkflow` to treat `workflow` in the attached text as the workflow signal.

- [ ] **Step 6: Format changed Dart files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/domain/presentation_helpers.dart lib/src/domain/presentation_attached_context_chips.dart test/runtime_models_test.dart
```

Expected: formatter updates files or reports they are already formatted.

- [ ] **Step 7: Commit Task 1**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart \
  clients/flutter/tastecode_ui/lib/src/domain/presentation_attached_context_chips.dart \
  clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: derive attached context chips"
```

Expected: commit succeeds with only the helper and tests staged for this task.

## Task 2: Include attached mode labels in copied prompt text

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_transcript_logs.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add failing copy-format tests**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart`, inside `_attachedContextChipTests()` after the existing derivation tests, add:

```dart
    test('copy text includes attached mode labels for user prompts', () {
      final message = userWithSteering(
        'AutoByTaste workflow mode with MCP context is attached.',
        text: 'Build the provider status view.',
      );

      expect(
        formatChatMessageCopyText(message),
        'Build the provider status view.\n\nAttached modes: AutoByTaste, MCP, Workflow',
      );
    });

    test('copy text does not include raw attached steering text', () {
      final message = userWithSteering(
        'SECRET SYSTEM PROMPT: AutoByTaste workflow mode with MCP context.',
        text: 'Build the provider status view.',
      );

      final copyText = formatChatMessageCopyText(message);

      expect(copyText, contains('Attached modes: AutoByTaste, MCP, Workflow'));
      expect(copyText, isNot(contains('SECRET SYSTEM PROMPT')));
    });

    test('copy text is unchanged when no attached context chips exist', () {
      final message = ChatMessage.user('Plain visible prompt.');

      expect(formatChatMessageCopyText(message), 'Plain visible prompt.');
    });
```

- [ ] **Step 2: Run copy tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'copy text'
```

Expected: FAIL because `formatChatMessageCopyText` returns only the visible user text.

- [ ] **Step 3: Update user copy formatting**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_transcript_logs.dart` and replace `formatChatMessageCopyText` with:

```dart
String formatChatMessageCopyText(ChatMessage message) {
  if (message.role == MessageRole.user) {
    final promptText = chatEndUserDisplayText(message.text).trimRight();
    final attachedModesLine = attachedContextModesCopyLine(message);
    if (attachedModesLine.isEmpty) {
      return promptText;
    }
    if (promptText.trim().isEmpty) {
      return attachedModesLine;
    }
    return '$promptText\n\n$attachedModesLine';
  }
  return message.copyText.trimRight();
}
```

This uses the helper from Task 1 and never copies `ConversationElementKind.steerPrompt` raw text.

- [ ] **Step 4: Run copy tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'copy text'
```

Expected: PASS.

- [ ] **Step 5: Run attached-context tests together**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'attached context chips'
```

Expected: PASS.

- [ ] **Step 6: Format changed files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/domain/presentation_transcript_logs.dart test/runtime_models_test.dart
```

Expected: formatter succeeds.

- [ ] **Step 7: Commit Task 2**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/domain/presentation_transcript_logs.dart \
  clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: include attached modes in prompt copy"
```

Expected: commit succeeds with the copy formatter change and tests.

## Task 3: Render compact chips in user message bubbles

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add failing widget smoke test**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart` and add this test inside `main()` or the relevant conversation/widget group:

```dart
  testWidgets('user message renders attached context chips without raw steering text',
      (tester) async {
    final message = ChatMessage.user('Build the provider status view.');
    message.elements.add(ConversationElement.text(message.text));
    message.elements.add(ConversationElement.steerPrompt(
      'SECRET SYSTEM PROMPT: AutoByTaste workflow mode with MCP context.',
    ));

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));

    expect(find.text('Build the provider status view.'), findsOneWidget);
    expect(find.text('AutoByTaste'), findsOneWidget);
    expect(find.text('MCP'), findsOneWidget);
    expect(find.text('Workflow'), findsOneWidget);
    expect(find.textContaining('SECRET SYSTEM PROMPT'), findsNothing);
    expect(find.text('Steering'), findsNothing);
  });
```

If `widget_test.dart` does not already import the package entrypoint, add:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';
```

Do not duplicate imports that already exist.

- [ ] **Step 2: Run the widget test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'user message renders attached context chips without raw steering text'
```

Expected: FAIL because the raw **Steering** block still renders and chip labels do not.

- [ ] **Step 3: Derive chips in the user-message branch**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`. In `_MessageView.build`, inside `if (isUser) {`, replace the existing `steerPromptText` local calculation with:

```dart
      final attachedContextChips = attachedContextChipsForMessage(message);
```

Remove the now-unused `steerPromptText` local and its `.where(...ConversationElementKind.steerPrompt...)` calculation.

- [ ] **Step 4: Replace the raw Steering block with the chip row**

In the same user-message `Column`, remove the block that starts with:

```dart
                            if (steerPromptText.isNotEmpty) ...[
```

and ends after the `SelectableText(steerPromptText, ...)` container. Insert this block in its place:

```dart
                            if (attachedContextChips.isNotEmpty) ...[
                              if (message.text.trim().isNotEmpty)
                                const SizedBox(height: 10),
                              _AttachedContextChipRow(
                                chips: attachedContextChips,
                              ),
                            ],
```

This places chips below the visible prompt text and above attachments.

- [ ] **Step 5: Add compact chip widgets**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`, add these private widgets near other private message widgets, before `_MessageCopyButton` if that class exists or near the bottom of the file:

```dart
class _AttachedContextChipRow extends StatelessWidget {
  const _AttachedContextChipRow({required this.chips});

  final List<AttachedContextChip> chips;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      spacing: 6,
      runSpacing: 6,
      children: [
        for (final chip in chips) _AttachedContextChipView(chip: chip),
      ],
    );
  }
}

class _AttachedContextChipView extends StatelessWidget {
  const _AttachedContextChipView({required this.chip});

  final AttachedContextChip chip;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
      decoration: BoxDecoration(
        color: palette.surface.withValues(
          alpha: palette.darkPanels ? 0.30 : 0.58,
        ),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(
          color: palette.line.withValues(alpha: 0.55),
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            _attachedContextChipIcon(chip.kind),
            size: 13,
            color: palette.muted,
          ),
          const SizedBox(width: 4),
          Text(
            chip.label,
            style: TextStyle(
              color: palette.muted,
              fontSize: 11.5,
              fontWeight: FontWeight.w700,
              letterSpacing: 0.15,
              height: 1.1,
            ),
          ),
        ],
      ),
    );
  }
}

IconData _attachedContextChipIcon(AttachedContextChipKind kind) {
  return switch (kind) {
    AttachedContextChipKind.autoByTaste => Icons.auto_awesome_outlined,
    AttachedContextChipKind.mcp => Icons.extension_outlined,
    AttachedContextChipKind.workflow => Icons.account_tree_outlined,
    AttachedContextChipKind.generic => Icons.info_outline,
  };
}
```

- [ ] **Step 6: Run the widget smoke test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'user message renders attached context chips without raw steering text'
```

Expected: PASS.

- [ ] **Step 7: Run model and widget tests for this feature**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'attached context chips'
flutter test test/widget_test.dart --plain-name 'user message renders attached context chips without raw steering text'
```

Expected: both commands PASS.

- [ ] **Step 8: Format changed files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/conversation/conversation_message.dart test/widget_test.dart
```

Expected: formatter succeeds.

- [ ] **Step 9: Commit Task 3**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart \
  clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: show attached context chips in chat"
```

Expected: commit succeeds with only the widget rendering change and widget smoke test.

## Task 4: Run focused regression checks and final review

**Files:**
- Review only unless test failures require changes:
  - `clients/flutter/tastecode_ui/lib/src/domain/presentation_attached_context_chips.dart`
  - `clients/flutter/tastecode_ui/lib/src/domain/presentation_transcript_logs.dart`
  - `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
  - `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Run focused Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'attached context chips'
flutter test test/widget_test.dart --plain-name 'user message renders attached context chips without raw steering text'
```

Expected: both commands PASS.

- [ ] **Step 2: Run broader touched test files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/widget_test.dart
```

Expected: PASS. If unrelated pre-existing failures appear, capture the failing test names and confirm whether they reproduce on the branch before these changes.

- [ ] **Step 3: Run static analysis for the Flutter package**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new analyzer errors. Existing warnings outside touched files should be recorded in the final handoff if present.

- [ ] **Step 4: Inspect final diff for raw hidden prompt leaks**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff -- clients/flutter/tastecode_ui/lib/src/domain/presentation_attached_context_chips.dart \
  clients/flutter/tastecode_ui/lib/src/domain/presentation_transcript_logs.dart \
  clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart \
  clients/flutter/tastecode_ui/test/runtime_models_test.dart \
  clients/flutter/tastecode_ui/test/widget_test.dart
```

Expected: the diff shows raw steering text is used only as internal detection input in the helper/tests, not rendered or copied. The UI renders `chip.label`; copy formatting appends only `attachedContextModesCopyLine(message)`.

- [ ] **Step 5: Commit final verification notes if fixes were needed**

If Task 4 required code or test fixes, commit them:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/domain/presentation_attached_context_chips.dart \
  clients/flutter/tastecode_ui/lib/src/domain/presentation_transcript_logs.dart \
  clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart \
  clients/flutter/tastecode_ui/test/runtime_models_test.dart \
  clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test: verify attached context chips"
```

Expected: commit succeeds if fixes were made. If no fixes were needed and there are no staged changes, skip this commit.

## Manual Verification

After automated checks pass, run the app in the normal local development mode and verify:

- A live prompt sent with AutoByTaste context shows an **AutoByTaste** chip in the user bubble.
- A prompt sent with MCP/workflow attached context shows **MCP** and/or **Workflow** chips.
- The chip row appears inside the user bubble below prompt text and above attachments.
- Selecting/restoring the chat history keeps the chips visible when the restored message contains steering/attached context.
- Copying the user prompt includes `Attached modes: ...` and does not include raw hidden/system/steering prompt text.

## Self-Review

Spec coverage:

- Compact non-interactive chips: Task 3.
- Derivation from existing `ChatMessage`/`ConversationElementKind.steerPrompt`: Task 1.
- Known labels and generic fallback: Task 1.
- Copy behavior with `Attached modes: ...`: Task 2.
- No raw hidden/system prompt display or copy leakage: Tasks 2, 3, and 4.
- Live/history consistency through render-time derivation: Tasks 1 and 3.
- Tests: Tasks 1, 2, 3, and 4.

Placeholder scan: none found. Every task contains concrete file paths, commands, expected outcomes, and code snippets where code changes are required.

Type consistency:

- Helper functions are consistently named `attachedContextChipsForMessage` and `attachedContextModesCopyLine`.
- Chip model types are consistently named `AttachedContextChip` and `AttachedContextChipKind`.
- UI widgets consume `List<AttachedContextChip>` and use `AttachedContextChipKind` for icons.
