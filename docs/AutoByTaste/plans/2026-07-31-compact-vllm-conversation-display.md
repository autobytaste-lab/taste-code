# Compact vLLM Conversation Display Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Render mixed vLLM assistant output as separate thinking, tool-call, and answer blocks in Flutter without changing backend runtime, session persistence, or provider schemas.

**Architecture:** Keep provider/session data intact and normalize only the Flutter conversation display representation. Reuse `ChatMessage.displayElements` and `_buildConversationElementWidgets` as the boundary: vLLM text is parsed into ordered `ConversationElement.reasoning`, `ConversationElement.tool`, and `ConversationElement.text` entries before widgets are built, then existing reasoning/tool/markdown widgets render each segment as separate vertical children.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `runtime_models.dart` part files, `ConversationElement`, `RuntimeTool`, `ConversationMessageTestHarness`, `ConversationElementWidgetsTestHarness`.

---

## Scope check

The approved spec covers one subsystem: Flutter conversation display of assistant messages. It does not require backend runtime/session changes, provider schema changes, new animation systems, or a broad conversation redesign. This is appropriate for one implementation plan.

## File structure

- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_tool_parser.dart`
  - Owns provider text parsing for display-only conversation elements.
  - Add or tighten vLLM splitting for `<think>...</think>`, close-only `</think>` boundaries, `<tool_call(s)>...</tool_call(s)>`, and `<function=...>...</function>` blocks.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`
  - Owns `ChatMessage.displayElements` and fallback display element construction.
  - Ensure vLLM display mode routes mixed raw assistant text through vLLM segmentation, including messages with no pre-existing structured elements.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart`
  - Owns rendering of `ConversationElement` lists into separate widgets.
  - Ensure text is flushed before tool rows, tools are flushed before reasoning/text boundaries, and grouped tool rows remain separate from final answer text.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
  - Owns assistant message rendering and reasoning visibility decisions.
  - Ensure the renderer uses `effectiveVisibleDisplayElements` from `message.displayElements` and passes vLLM reasoning blocks through with raw rendering where appropriate.
- Modify: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
  - Existing broad widget/regression test file for conversation rendering and assistant reveal behavior.
  - Add focused regression coverage here to avoid creating a second conversation widget harness file.

---

### Task 1: Add failing display-element tests for vLLM segmentation

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
- Exercise existing code in: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`
- Exercise existing code in: `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_tool_parser.dart`

- [ ] **Step 1: Add a helper that summarizes display elements**

Append this helper near the top of `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`, after `_assistantRevealSettleDuration` and before `void main()`:

```dart
List<String> _displayElementSummary(ChatMessage message) {
  return message.displayElements.map((element) {
    switch (element.kind) {
      case ConversationElementKind.reasoning:
        return 'reasoning:${element.text.trim()}';
      case ConversationElementKind.tool:
        final tool = element.tool;
        return 'tool:${tool?.name ?? ''}:${tool?.input ?? ''}';
      case ConversationElementKind.text:
        return 'text:${element.text.trim()}';
      case ConversationElementKind.steerPrompt:
        return 'steer:${element.text.trim()}';
      case ConversationElementKind.ask:
        return 'ask:${element.ask?.id ?? ''}';
    }
  }).toList(growable: false);
}
```

- [ ] **Step 2: Add a failing regression test for one mixed vLLM message**

Add this test inside `main()` in `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`, near the existing vLLM markdown test:

```dart
test('vLLM mixed assistant text becomes thinking tool and answer elements', () {
  final message = ChatMessage.assistant(
    '<think>Check files first.</think>\n'
    '<tool_call>{"name":"bash","arguments":{"command":"pwd"}}</tool_call>\n'
    'Done. The project root is ready.',
    conversationDisplayMode: ConversationDisplayMode.vllm,
  );

  expect(_displayElementSummary(message), [
    'reasoning:Check files first.',
    'tool:bash:{"command":"pwd"}',
    'text:Done. The project root is ready.',
  ]);
});
```

- [ ] **Step 3: Add a failing regression test for close-only `</think>` vLLM output**

Add this test immediately after the mixed-message test:

```dart
test('vLLM close-only think marker separates reasoning from answer', () {
  final message = ChatMessage.assistant(
    'I should inspect the workspace before answering.\n</think>\n'
    'The answer starts here.',
    conversationDisplayMode: ConversationDisplayMode.vllm,
  );

  expect(_displayElementSummary(message), [
    'reasoning:I should inspect the workspace before answering.',
    'text:The answer starts here.',
  ]);
});
```

- [ ] **Step 4: Add a failing regression test for multiple tool calls**

Add this test immediately after the close-only think marker test:

```dart
test('vLLM multiple tool calls become separate tool elements', () {
  final message = ChatMessage.assistant(
    '<tool_calls>['
    '{"function":{"name":"grep_search","arguments":{"pattern":"foo"}}},'
    '{"function":{"name":"read_file","arguments":{"path":"lib/main.dart"}}}'
    ']</tool_calls>\n'
    'I found the relevant files.',
    conversationDisplayMode: ConversationDisplayMode.vllm,
  );

  expect(_displayElementSummary(message), [
    'tool:grep_search:{"pattern":"foo"}',
    'tool:read_file:{"path":"lib/main.dart"}',
    'text:I found the relevant files.',
  ]);
});
```

- [ ] **Step 5: Add a no-op test for ordinary vLLM markdown**

Add this test immediately after the multiple-tool-call test:

```dart
test('vLLM ordinary assistant markdown remains one text element', () {
  final message = ChatMessage.assistant(
    '## Result\n\n- item one\n- item two',
    conversationDisplayMode: ConversationDisplayMode.vllm,
  );

  expect(message.displayElements.length, 1);
  expect(message.displayElements.single.kind, ConversationElementKind.text);
  expect(message.displayElements.single.text.trim(),
      '## Result\n\n- item one\n- item two');
});
```

- [ ] **Step 6: Run the focused tests and verify at least one new test fails before implementation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart \
  --plain-name 'vLLM mixed assistant text becomes thinking tool and answer elements'
```

Expected before implementation: FAIL if the current branch does not yet segment all mixed vLLM content into the expected ordered `ConversationElement` values. If it already passes because partial implementation exists, still keep the test and continue to Task 2 to verify the remaining edge cases.

- [ ] **Step 7: Commit the failing tests**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git commit -m "test: cover compact vllm conversation segmentation"
```

---

### Task 2: Implement conservative vLLM display segmentation

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_tool_parser.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`
- Test: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`

- [ ] **Step 1: Ensure vLLM text has an internal segment type**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_tool_parser.dart`, ensure this private type exists near the vLLM parsing helpers:

```dart
class _VLLMTextSegment {
  const _VLLMTextSegment(this.kind, this.text);

  final ConversationElementKind kind;
  final String text;
}
```

- [ ] **Step 2: Implement `_splitVLLMThinkSegments` with open-tag and close-only support**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_tool_parser.dart`, replace or add `_splitVLLMThinkSegments` with this implementation:

```dart
List<_VLLMTextSegment> _splitVLLMThinkSegments(String raw) {
  final tagPattern = RegExp(
    r'<\s*(/?)\s*think(?:ing)?\s*>' ,
    caseSensitive: false,
  );
  final out = <_VLLMTextSegment>[];
  var cursor = 0;
  var inThink = false;

  void addSegment(int start, int end) {
    if (end <= start) {
      return;
    }
    out.add(_VLLMTextSegment(
      inThink
          ? ConversationElementKind.reasoning
          : ConversationElementKind.text,
      raw.substring(start, end),
    ));
  }

  for (final match in tagPattern.allMatches(raw)) {
    final isClose = (match.group(1) ?? '').isNotEmpty;
    if (isClose && !inThink) {
      if (match.start > cursor) {
        out.add(_VLLMTextSegment(
          ConversationElementKind.reasoning,
          raw.substring(cursor, match.start),
        ));
      }
    } else {
      addSegment(cursor, match.start);
    }
    inThink = !isClose;
    cursor = match.end;
  }
  addSegment(cursor, raw.length);
  return out;
}
```

- [ ] **Step 3: Implement vLLM tool-call extraction from XML and JSON wrappers**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_tool_parser.dart`, ensure `_vLLMToolCallElementsForText` and `_runtimeToolsFromVLLMToolCallBlock` have this behavior:

```dart
List<ConversationElement> _vLLMToolCallElementsForText(String raw) {
  if (raw.isEmpty) {
    return const [];
  }
  final elements = <ConversationElement>[];
  var cursor = 0;
  var toolIndex = 0;

  void addText(String value) {
    if (value.isEmpty) {
      return;
    }
    final last = elements.isEmpty ? null : elements.last;
    if (last != null && last.kind == ConversationElementKind.text) {
      last.appendText(value);
    } else {
      elements.add(ConversationElement.text(value));
    }
  }

  void addTool(RuntimeTool tool) {
    elements.add(ConversationElement.tool(
      tool.copyWith(
        id: tool.id.trim().isNotEmpty
            ? tool.id
            : 'display_vllm_tool_${toolIndex++}',
      ),
    ));
  }

  final blockPattern = RegExp(
    r'''<\s*tool_calls?\b[^>]*>[\s\S]*?<\s*/\s*tool_calls?\s*>|<\s*function\s*=\s*["']?[^>"']+["']?\s*>[\s\S]*?<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>''',
    caseSensitive: false,
  );

  for (final match in blockPattern.allMatches(raw)) {
    addText(raw.substring(cursor, match.start));
    final block = match.group(0) ?? '';
    final tools = _runtimeToolsFromVLLMToolCallBlock(block);
    if (tools.isEmpty) {
      addText(block);
    } else {
      for (final tool in tools) {
        addTool(tool);
      }
    }
    cursor = match.end;
  }
  addText(raw.substring(cursor));
  return List<ConversationElement>.unmodifiable(elements);
}
```

Also ensure `_runtimeToolsFromVLLMToolCallBlock` returns `RuntimeTool` values with:

```dart
RuntimeTool(
  id: parsedId,
  name: parsedName,
  input: normalizedJsonOrStringArguments,
  output: '',
  isError: false,
  running: false,
)
```

Use the existing helpers `_jsonMap`, `_string`, `firstNonEmpty`, `_normaliseVLLMToolArguments`, and `_decodeHtmlEntities`; do not introduce a second JSON utility stack.

- [ ] **Step 4: Compose thinking, tool, and answer segments in `_vLLMConversationElementsForText`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_tool_parser.dart`, ensure `_vLLMConversationElementsForText` follows this structure:

```dart
List<ConversationElement> _vLLMConversationElementsForText(String raw) {
  if (raw.isEmpty) {
    return const [];
  }
  final elements = <ConversationElement>[];

  void addElement(ConversationElementKind kind, String text) {
    final clean = _normaliseVLLMDisplaySegment(text);
    if (clean.isEmpty) {
      return;
    }
    final last = elements.isEmpty ? null : elements.last;
    if (last != null && last.kind == kind) {
      last.appendText(clean);
      return;
    }
    if (kind == ConversationElementKind.reasoning) {
      elements.add(ConversationElement.reasoning(clean));
    } else {
      elements.add(ConversationElement.text(clean));
    }
  }

  for (final segment in _splitVLLMThinkSegments(raw)) {
    if (segment.kind == ConversationElementKind.reasoning) {
      addElement(segment.kind, segment.text);
      continue;
    }
    for (final element in _vLLMToolCallElementsForText(segment.text)) {
      if (element.kind == ConversationElementKind.text) {
        addElement(ConversationElementKind.text, element.text);
      } else {
        elements.add(element);
      }
    }
  }
  return List<ConversationElement>.unmodifiable(elements);
}
```

- [ ] **Step 5: Route vLLM display mode through the segmentation helper**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`, verify both code paths route vLLM text into `_vLLMConversationElementsForText`:

1. `_normalisedConversationElementsForDisplay(...)` should use `_vLLMConversationElementsForText(raw)` when `displayMode == ConversationDisplayMode.vllm` and the named tool parser did not already parse the text.
2. `_fallbackConversationElementsForDisplay(ChatMessage message)` should use `_vLLMConversationElementsForText(message.text)` when `message.usesVLLMConversationDisplay` and no parser-specific adapter changed the text.

The critical fallback shape should remain:

```dart
final toolParserParsed = _conversationToolParserElementsForText(
  message.text,
  message.toolCallParser,
);
final textElements = toolParserParsed.changed
    ? toolParserParsed.elements
    : _vLLMConversationElementsForText(message.text);
```

- [ ] **Step 6: Run the new data-level segmentation tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart \
  --plain-name 'vLLM mixed assistant text becomes thinking tool and answer elements'
flutter test test/assistant_blurry_reveal_test.dart \
  --plain-name 'vLLM close-only think marker separates reasoning from answer'
flutter test test/assistant_blurry_reveal_test.dart \
  --plain-name 'vLLM multiple tool calls become separate tool elements'
flutter test test/assistant_blurry_reveal_test.dart \
  --plain-name 'vLLM ordinary assistant markdown remains one text element'
```

Expected: all four commands PASS.

- [ ] **Step 7: Commit the segmentation implementation**

```bash
cd /Users/dev/autobytaste/taste-code
git add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_tool_parser.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git commit -m "feat: segment vllm assistant display elements"
```

---

### Task 3: Add widget-level proof that segments render as separate vertical blocks

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
- Exercise existing code in: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
- Exercise existing code in: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart`

- [ ] **Step 1: Add a widget test for mixed message rendering order**

Add this test inside `main()` in `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`:

```dart
testWidgets('vLLM mixed assistant message renders separated blocks',
    (tester) async {
  final message = ChatMessage.assistant(
    '<think>Need one command.</think>\n'
    '<tool_call>{"name":"bash","arguments":{"command":"pwd"}}</tool_call>\n'
    'The command is ready.',
    conversationDisplayMode: ConversationDisplayMode.vllm,
  );

  await tester.pumpWidget(
    ConversationMessageTestHarness(message: message),
  );
  await tester.pump();

  expect(find.textContaining('Need one command.'), findsOneWidget);
  expect(find.textContaining('bash'), findsWidgets);
  expect(find.textContaining('The command is ready.'), findsOneWidget);

  final reasoningTop = tester.getTopLeft(
    find.textContaining('Need one command.').first,
  ).dy;
  final answerTop = tester.getTopLeft(
    find.textContaining('The command is ready.').first,
  ).dy;

  expect(answerTop, greaterThan(reasoningTop));
});
```

- [ ] **Step 2: Add a widget test proving answer text is not blended into the tool row**

Add this test immediately after the mixed rendering-order test:

```dart
testWidgets('vLLM answer after tool call remains a markdown text block',
    (tester) async {
  final message = ChatMessage.assistant(
    '<tool_call>{"name":"read_file","arguments":{"path":"README.md"}}</tool_call>\n'
    '## Final answer\n\nRead the file summary.',
    conversationDisplayMode: ConversationDisplayMode.vllm,
  );

  await tester.pumpWidget(
    ConversationMessageTestHarness(message: message),
  );
  await tester.pump();

  expect(find.text('Final answer'), findsOneWidget);
  expect(find.text('Read the file summary.'), findsOneWidget);
  expect(find.textContaining('README.md'), findsWidgets);
});
```

- [ ] **Step 3: Run the widget tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart \
  --plain-name 'vLLM mixed assistant message renders separated blocks'
flutter test test/assistant_blurry_reveal_test.dart \
  --plain-name 'vLLM answer after tool call remains a markdown text block'
```

Expected: both commands PASS. If the first test cannot reliably locate tool-row text because the row summarizes with an icon-only layout, keep the reasoning and answer order assertion and change the tool assertion to `expect(find.byIcon(Icons.build_outlined), findsWidgets);` only after confirming the actual icon used by `_TurnActivityChips`.

- [ ] **Step 4: Keep `_buildConversationElementWidgets` flushing behavior intact**

Review `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart`. The implementation must preserve these boundaries:

```dart
case ConversationElementKind.text:
  flushTools();
  addAssistantTextBlock(text, blockIndex);
  break;

case ConversationElementKind.reasoning:
  flushPendingStreamingText();
  flushTools();
  addGap();
  addAnimatedBlock(_LMStudioReasoningBlock(...), 'reasoning');
  break;

case ConversationElementKind.tool:
  flushPendingStreamingText();
  toolBuffer.add(tool);
  toolBufferLastIndex = index;
  break;
```

Do not move tool rendering into markdown text rendering. The separation comes from element order and flushing, not from adding manual `\n` strings into markdown.

- [ ] **Step 5: Commit widget test coverage and any rendering hook fix**

```bash
cd /Users/dev/autobytaste/taste-code
git add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git commit -m "test: verify compact vllm blocks render separately"
```

---

### Task 4: Preserve existing reveal, markdown, and normal-message behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
- Exercise existing code in: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart`
- Exercise existing code in: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`

- [ ] **Step 1: Add a regression test for normal assistant markdown through the message harness**

Add this test inside `main()` in `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`:

```dart
testWidgets('normal assistant markdown message still renders unchanged',
    (tester) async {
  final message = ChatMessage.assistant(
    '## Heading\n\n- first\n- second',
  );

  await tester.pumpWidget(
    ConversationMessageTestHarness(message: message),
  );
  await tester.pump();

  expect(find.text('Heading'), findsOneWidget);
  expect(find.text('first'), findsOneWidget);
  expect(find.text('second'), findsOneWidget);
  expect(message.displayElements.length, 1);
  expect(message.displayElements.single.kind, ConversationElementKind.text);
});
```

- [ ] **Step 2: Run existing reveal and markdown tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart \
  --plain-name 'markdown-formatted assistant text renders without dark background panel'
flutter test test/assistant_blurry_reveal_test.dart \
  --plain-name 'vLLM chat-completion markdown chunk renders as rich text'
flutter test test/assistant_blurry_reveal_test.dart \
  --plain-name 'normal assistant markdown message still renders unchanged'
```

Expected: all three commands PASS.

- [ ] **Step 3: Run the full conversation regression test file**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart
```

Expected: PASS. Existing reveal tests must not start failing because vLLM segmentation should only affect `ConversationDisplayMode.vllm` and clearly marked tool/thinking content.

- [ ] **Step 4: Commit regression safety coverage**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git commit -m "test: preserve assistant markdown rendering"
```

---

### Task 5: Final verification and cleanup

**Files:**
- Review: `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_tool_parser.dart`
- Review: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`
- Review: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart`
- Review: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
- Review: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`

- [ ] **Step 1: Format changed Dart files**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format \
  lib/src/data/runtime_conversation_tool_parser.dart \
  lib/src/data/runtime_chat_message.dart \
  lib/src/components/conversation/conversation_markdown.dart \
  lib/src/components/conversation/conversation_message.dart \
  test/assistant_blurry_reveal_test.dart
```

Expected: `Formatted ...` output or `Changed 0 files`.

- [ ] **Step 2: Run analyzer on the Flutter package**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS with no new errors.

- [ ] **Step 3: Run the focused test file again**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart
```

Expected: PASS.

- [ ] **Step 4: Inspect the final diff for forbidden scope changes**

```bash
cd /Users/dev/autobytaste/taste-code
git diff -- \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_tool_parser.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
```

Expected: the diff only changes Flutter display parsing/rendering/tests. It must not change Go backend runtime, session persistence, provider schemas, or unrelated UI styling.

- [ ] **Step 5: Commit final formatting or cleanup if needed**

If Step 1 or review cleanup changed files after the previous commits, run:

```bash
cd /Users/dev/autobytaste/taste-code
git add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_tool_parser.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git commit -m "chore: finalize compact vllm conversation display"
```

If there are no remaining changes, do not create an empty commit.

---

## Self-review notes

- Spec coverage: Tasks 1 and 2 cover conservative display segmentation; Task 3 covers separate vertical rendering; Task 4 covers normal markdown/reveal preservation; Task 5 covers no backend/session scope changes.
- Placeholder scan: This plan contains no unresolved placeholders or deferred implementation sections.
- Type consistency: The plan uses existing `ChatMessage`, `ConversationDisplayMode.vllm`, `ConversationElement`, `ConversationElementKind`, and `RuntimeTool` names as defined in the Flutter runtime model files.
