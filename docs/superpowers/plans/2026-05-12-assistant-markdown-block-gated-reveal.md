# Assistant Markdown Block-Gated Streaming Reveal Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make streaming assistant messages reveal only complete Markdown blocks, showing a subtle writing placeholder while no block is ready, while final assistant messages still render the full response.

**Architecture:** Keep runtime/session data unchanged. Implement a conservative pure Dart Markdown block visibility scanner in the Flutter conversation presentation layer, route streaming assistant render text through it, and render a placeholder when raw streaming text exists but no complete block is visible. Base reveal keys/profiles on visible text so hidden raw chunk growth does not restart the blur reveal.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `package:tastecode_ui/main.dart` exports, existing conversation renderer in `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`.

---

## File structure

- Modify `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
  - Replace `assistantVisibleStreamingText(String text)` with a conservative Markdown block scanner.
  - Add small private scanner helpers/classes near `assistantVisibleStreamingText`.
  - Add a private `_AssistantStreamingPlaceholder` widget near `_AssistantTextBlock`.
  - Update `_AssistantTextBlock.build` so empty visible streaming text renders `_AssistantStreamingPlaceholder` instead of `SizedBox.shrink()`.
  - Keep final/selectable rendering unchanged.
- Modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Replace current first-paragraph-live expectations with strict block-gated expectations.
  - Add unit tests for headings, thematic breaks, lists, blockquotes, tables, CRLF/CR, code fences, and reveal-key stability.
- Modify `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
  - Adjust reveal-key tests for the strict helper behavior.
  - Add placeholder render tests through `AssistantStreamingTextTestHarness`, a `@visibleForTesting` wrapper around the private assistant text block.
- Do not modify Go files, session/event schemas, persistence, copy/final transcript behavior, tool rendering, ask prompts, or workforce UI.

---

### Task 1: Add failing strict block-gate helper tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Later modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`

- [ ] **Step 1: Replace the first helper test with strict hidden-first-paragraph expectations**

In `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, inside `group('assistantVisibleStreamingText', () {`, replace the test named `reveals first in-progress paragraph immediately` with:

```dart
    test('hides first in-progress paragraph until a block boundary', () {
      expect(assistantVisibleStreamingText('Partial paragraph'), '');
      expect(assistantVisibleStreamingText('Partial paragraph\nnext line'), '');
      expect(assistantVisibleStreamingText('   '), '');
    });
```

- [ ] **Step 2: Add Markdown block helper tests**

Still inside `group('assistantVisibleStreamingText', () {`, after the existing `supports tilde fenced code blocks` test, add:

```dart
    test('reveals heading after newline and hides following incomplete paragraph', () {
      const text = '# Heading\nPartial paragraph';

      expect(assistantVisibleStreamingText(text), '# Heading\n');
    });

    test('reveals thematic break after newline', () {
      const text = '---\nPartial paragraph';

      expect(assistantVisibleStreamingText(text), '---\n');
    });

    test('reveals bullet list only after blank line ends the group', () {
      const incomplete = '- one\n- two';
      const complete = '- one\n- two\n\nNext paragraph streaming';

      expect(assistantVisibleStreamingText(incomplete), '');
      expect(assistantVisibleStreamingText(complete), '- one\n- two\n\n');
    });

    test('reveals numbered list only after blank line ends the group', () {
      const incomplete = '1. one\n2. two';
      const complete = '1. one\n2. two\n\nNext paragraph streaming';

      expect(assistantVisibleStreamingText(incomplete), '');
      expect(assistantVisibleStreamingText(complete), '1. one\n2. two\n\n');
    });

    test('reveals blockquote only after blank line ends the group', () {
      const incomplete = '> one\n> two';
      const complete = '> one\n> two\n\nNext paragraph streaming';

      expect(assistantVisibleStreamingText(incomplete), '');
      expect(assistantVisibleStreamingText(complete), '> one\n> two\n\n');
    });

    test('reveals markdown table only after separator and blank line', () {
      const incomplete = '| A | B |\n| - | - |\n| 1 | 2 |';
      const complete = '| A | B |\n| - | - |\n| 1 | 2 |\n\nNext paragraph streaming';

      expect(assistantVisibleStreamingText(incomplete), '');
      expect(
        assistantVisibleStreamingText(complete),
        '| A | B |\n| - | - |\n| 1 | 2 |\n\n',
      );
    });

    test('does not treat table-looking text without separator as complete table', () {
      const text = '| A | B |\npartial row';

      expect(assistantVisibleStreamingText(text), '');
    });

    test('reveals closed fenced block at end of text', () {
      const text = '```dart\nvoid main() {}\n```';

      expect(assistantVisibleStreamingText(text), '```dart\nvoid main() {}\n```');
    });

    test('handles CRLF and CR paragraph boundaries', () {
      expect(
        assistantVisibleStreamingText('First paragraph.\r\n\r\nSecond streaming'),
        'First paragraph.\r\n\r\n',
      );
      expect(
        assistantVisibleStreamingText('First paragraph.\r\rSecond streaming'),
        'First paragraph.\r\r',
      );
    });
```

- [ ] **Step 3: Update single-paragraph reveal-key test expectation**

In `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, inside `group('assistantRevealKey', () {`, replace the test named `streaming and final selectable keys match for visible single paragraph` with:

```dart
    test('final selectable key includes hidden single-paragraph text', () {
      const raw = 'Only paragraph without trailing blank line';
      final streamingVisible = assistantVisibleStreamingText(raw);

      expect(streamingVisible, '');
      expect(
        assistantRevealKey(text: raw, selectable: true),
        isNot(assistantRevealKey(text: streamingVisible, selectable: false)),
      );
    });
```

- [ ] **Step 4: Run strict helper tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name assistantVisibleStreamingText
```

Expected: FAIL. At minimum, `hides first in-progress paragraph until a block boundary`, heading/list/table tests, or related strict Markdown block tests should fail against the current helper.

---

### Task 2: Implement the Markdown-aware visibility scanner

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Replace `assistantVisibleStreamingText` with scanner-based implementation**

In `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`, replace the whole existing `assistantVisibleStreamingText(String text)` function with this code and add the private helpers immediately below it, before `class AssistantRevealProfile`:

```dart
String assistantVisibleStreamingText(String text) {
  if (text.trim().isEmpty) {
    return '';
  }
  final lines = _assistantMarkdownLines(text);
  var visibleEnd = 0;
  var blockStart = 0;
  var blockKind = _AssistantMarkdownBlockKind.none;
  var insideFence = false;
  var fenceMarker = '';
  var tableHasSeparator = false;

  void closeBlockAt(int end) {
    if (!insideFence && end > visibleEnd) {
      visibleEnd = end;
    }
    blockKind = _AssistantMarkdownBlockKind.none;
    blockStart = end;
    tableHasSeparator = false;
  }

  for (var index = 0; index < lines.length; index += 1) {
    final line = lines[index];
    if (line.text.isEmpty && line.end == text.length) {
      continue;
    }
    final content = line.content;
    final trimmed = content.trim();
    final hasTerminator = line.terminator.isNotEmpty;
    final nextLine = index + 1 < lines.length ? lines[index + 1] : null;
    final nextIsBlank = nextLine != null && nextLine.content.trim().isEmpty;
    final isEnd = line.end >= text.length;

    if (insideFence) {
      if (_assistantFenceMarker(content) == fenceMarker) {
        insideFence = false;
        blockKind = _AssistantMarkdownBlockKind.fence;
        if (nextIsBlank) {
          closeBlockAt(nextLine.end);
        } else if (isEnd) {
          closeBlockAt(line.end);
        }
      }
      continue;
    }

    final fence = _assistantFenceMarker(content);
    if (fence.isNotEmpty) {
      insideFence = true;
      fenceMarker = fence;
      blockKind = _AssistantMarkdownBlockKind.fence;
      blockStart = line.start;
      continue;
    }

    if (trimmed.isEmpty) {
      if (blockKind == _AssistantMarkdownBlockKind.paragraph ||
          blockKind == _AssistantMarkdownBlockKind.list ||
          blockKind == _AssistantMarkdownBlockKind.blockquote ||
          (blockKind == _AssistantMarkdownBlockKind.table && tableHasSeparator)) {
        closeBlockAt(line.end);
      } else {
        blockStart = line.end;
        blockKind = _AssistantMarkdownBlockKind.none;
        tableHasSeparator = false;
      }
      continue;
    }

    if (_assistantIsHeading(content) || _assistantIsThematicBreak(content)) {
      if (hasTerminator) {
        closeBlockAt(line.end);
      } else {
        blockKind = _AssistantMarkdownBlockKind.paragraph;
        blockStart = line.start;
      }
      continue;
    }

    if (_assistantIsListLine(content)) {
      if (blockKind != _AssistantMarkdownBlockKind.list) {
        blockKind = _AssistantMarkdownBlockKind.list;
        blockStart = line.start;
      }
      continue;
    }

    if (_assistantIsBlockquoteLine(content)) {
      if (blockKind != _AssistantMarkdownBlockKind.blockquote) {
        blockKind = _AssistantMarkdownBlockKind.blockquote;
        blockStart = line.start;
      }
      continue;
    }

    if (_assistantIsTableLine(content)) {
      if (blockKind != _AssistantMarkdownBlockKind.table) {
        blockKind = _AssistantMarkdownBlockKind.table;
        blockStart = line.start;
        tableHasSeparator = false;
      }
      tableHasSeparator = tableHasSeparator || _assistantIsTableSeparator(content);
      continue;
    }

    if (blockKind == _AssistantMarkdownBlockKind.none) {
      blockKind = _AssistantMarkdownBlockKind.paragraph;
      blockStart = line.start;
    } else if (blockKind != _AssistantMarkdownBlockKind.paragraph) {
      blockKind = _AssistantMarkdownBlockKind.paragraph;
      blockStart = math.min(blockStart, line.start);
      tableHasSeparator = false;
    }
  }

  if (visibleEnd <= 0) {
    return '';
  }
  return text.substring(0, visibleEnd);
}

enum _AssistantMarkdownBlockKind {
  none,
  paragraph,
  list,
  blockquote,
  table,
  fence,
}

class _AssistantMarkdownLine {
  const _AssistantMarkdownLine({
    required this.start,
    required this.end,
    required this.text,
    required this.content,
    required this.terminator,
  });

  final int start;
  final int end;
  final String text;
  final String content;
  final String terminator;
}

List<_AssistantMarkdownLine> _assistantMarkdownLines(String text) {
  final lines = <_AssistantMarkdownLine>[];
  final pattern = RegExp(r'[^\r\n]*(?:\r\n|\n|\r|$)');
  final terminatorPattern = RegExp(r'(\r\n|\n|\r)$');
  for (final match in pattern.allMatches(text)) {
    final raw = match.group(0) ?? '';
    if (raw.isEmpty && match.start == text.length) {
      continue;
    }
    final terminator = terminatorPattern.firstMatch(raw)?.group(0) ?? '';
    final content = terminator.isEmpty
        ? raw
        : raw.substring(0, raw.length - terminator.length);
    lines.add(_AssistantMarkdownLine(
      start: match.start,
      end: match.end,
      text: raw,
      content: content,
      terminator: terminator,
    ));
  }
  return lines;
}

String _assistantFenceMarker(String line) {
  final trimmed = line.trimLeft();
  if (trimmed.startsWith('```')) {
    return '```';
  }
  if (trimmed.startsWith('~~~')) {
    return '~~~';
  }
  return '';
}

bool _assistantIsHeading(String line) {
  return RegExp(r'^\s{0,3}#{1,6}\s+\S').hasMatch(line);
}

bool _assistantIsThematicBreak(String line) {
  final trimmed = line.trim();
  return RegExp(r'^([-*_])(?:\s*\1){2,}$').hasMatch(trimmed);
}

bool _assistantIsListLine(String line) {
  return RegExp(r'^\s{0,3}(?:[-*+]\s+|\d+[.)]\s+)\S').hasMatch(line);
}

bool _assistantIsBlockquoteLine(String line) {
  return RegExp(r'^\s{0,3}>\s?.*').hasMatch(line);
}

bool _assistantIsTableLine(String line) {
  final trimmed = line.trim();
  return trimmed.startsWith('|') && trimmed.endsWith('|') && trimmed.length >= 3;
}

bool _assistantIsTableSeparator(String line) {
  final trimmed = line.trim();
  if (!_assistantIsTableLine(trimmed)) {
    return false;
  }
  final cells = trimmed.substring(1, trimmed.length - 1).split('|');
  if (cells.isEmpty) {
    return false;
  }
  return cells.every((cell) {
    final value = cell.trim();
    return RegExp(r'^:?-{3,}:?$').hasMatch(value) || RegExp(r'^-{1,}$').hasMatch(value);
  });
}
```

- [ ] **Step 2: Run helper tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name assistantVisibleStreamingText
```

Expected: PASS. If the table separator test fails because `| - | - |` is intentionally accepted by the existing test, keep the permissive `^-{1,}$` branch in `_assistantIsTableSeparator`.

- [ ] **Step 3: Run reveal-key unit tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name assistantRevealKey
```

Expected: PASS.

- [ ] **Step 4: Commit scanner and unit tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: gate assistant streaming text by markdown blocks"
```

Expected: commit succeeds with only the scanner and runtime unit test changes staged.

---

### Task 3: Add streaming placeholder render behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Modify: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`

- [ ] **Step 1: Add failing placeholder-focused widget tests**

In `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`, before the final closing `}`, add these tests:

```dart
  testWidgets('streaming placeholder appears before first complete block',
      (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: 'Partial paragraph',
            selectable: false,
          ),
        ),
      ),
    );

    expect(find.text('Partial paragraph'), findsNothing);
    expect(find.text('Writing…'), findsOneWidget);
  });

  testWidgets('streaming placeholder is replaced by completed visible block',
      (tester) async {
    Widget build(String text) {
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: text,
            selectable: false,
          ),
        ),
      );
    }

    await tester.pumpWidget(build('Partial paragraph'));
    expect(find.text('Writing…'), findsOneWidget);
    expect(find.text('Partial paragraph'), findsNothing);

    await tester.pumpWidget(build('Complete paragraph.\n\nHidden tail'));
    await tester.pump();

    expect(find.text('Writing…'), findsNothing);
    expect(find.text('Complete paragraph.\n\n'), findsOneWidget);
    expect(find.textContaining('Hidden tail'), findsNothing);
  });

  testWidgets('final selectable assistant text bypasses streaming placeholder',
      (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: 'Only paragraph without trailing blank line',
            selectable: true,
          ),
        ),
      ),
    );

    expect(find.text('Writing…'), findsNothing);
    expect(find.text('Only paragraph without trailing blank line'), findsOneWidget);
  });
```

- [ ] **Step 2: Add a temporary public test harness export in production code**

In `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`, after `_AssistantTextBlock`, add this debug-only harness so tests can exercise the private render path without exposing `_AssistantTextBlock` itself:

```dart
@visibleForTesting
class AssistantStreamingTextTestHarness extends StatelessWidget {
  const AssistantStreamingTextTestHarness({
    super.key,
    required this.text,
    required this.selectable,
  });

  final String text;
  final bool selectable;

  @override
  Widget build(BuildContext context) {
    return _AssistantTextBlock(
      text: text,
      selectable: selectable,
      workspacePath: '',
      onShowArtifactInReview: (_) {},
      onOpenBrowserTarget: (_) {},
      onOpenArtifact: (_, __) async {},
    );
  }
}
```

Because `conversation_markdown.dart` is part of `tastecode_ui.dart` and `main.dart` exports `src/tastecode_ui.dart`, the test can import `package:tastecode_ui/main.dart` and access this harness.

- [ ] **Step 3: Run placeholder tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart --plain-name "streaming placeholder"
```

Expected: FAIL because `_AssistantTextBlock` still returns `SizedBox.shrink()` for empty visible streaming text and `_AssistantStreamingPlaceholder` does not exist yet.

- [ ] **Step 4: Implement `_AssistantStreamingPlaceholder`**

In `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`, add this private widget immediately before `_AssistantTextBlock`:

```dart
class _AssistantStreamingPlaceholder extends StatelessWidget {
  const _AssistantStreamingPlaceholder();

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Container(
          width: 6,
          height: 6,
          decoration: BoxDecoration(
            color: tcMuted.withValues(alpha: 0.7),
            shape: BoxShape.circle,
          ),
        ),
        const SizedBox(width: 8),
        Text(
          'Writing…',
          style: TextStyle(
            color: tcMuted.withValues(alpha: 0.85),
            fontWeight: tcConversationFontWeight,
            height: 1.55,
            fontSize: tcAssistantBodyFontSize,
          ),
        ),
      ],
    );
  }
}
```

If `Color.withValues` is unavailable in the local Flutter version, use `tcMuted.withOpacity(0.7)` and `tcMuted.withOpacity(0.85)` instead.

- [ ] **Step 5: Route empty visible streaming text to the placeholder**

In `_AssistantTextBlock.build`, replace:

```dart
    if (renderText.trim().isEmpty) {
      return const SizedBox.shrink();
    }
```

with:

```dart
    if (renderText.trim().isEmpty) {
      if (!selectable && text.trim().isNotEmpty) {
        return const RepaintBoundary(child: _AssistantStreamingPlaceholder());
      }
      return const SizedBox.shrink();
    }
```

- [ ] **Step 6: Run placeholder tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart --plain-name "streaming placeholder"
```

Expected: PASS.

- [ ] **Step 7: Commit placeholder and tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git commit -m "feat: show assistant writing placeholder before visible block"
```

Expected: commit succeeds with only placeholder implementation and widget test changes staged.

---

### Task 4: Update reveal animation tests for strict gating

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
- Test: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`

- [ ] **Step 1: Update hidden-tail reveal tests to start from a completed block**

In `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`, keep the existing tests named `hidden incomplete streaming chunks do not restart reveal` and `completed streaming paragraph restarts reveal`, but make sure their initial raw text starts with a completed visible paragraph exactly like this:

```dart
    await tester.pumpWidget(build('Complete paragraph.\n\nHidden'));
```

and the growing hidden-tail update remains:

```dart
    await tester.pumpWidget(
      build('Complete paragraph.\n\nHidden chunk keeps growing'),
    );
```

and the completed-block update remains:

```dart
    await tester.pumpWidget(
      build('Complete paragraph.\n\nHidden chunk is complete.\n\n'),
    );
```

These tests should continue to use `assistantVisibleStreamingText(rawText)` for `visibleText`, `assistantRevealKey(text: visibleText, selectable: false)`, and `textLength: visibleText.length`.

- [ ] **Step 2: Add a strict no-first-block reveal animation test**

Before the final closing `}` in `assistant_blurry_reveal_test.dart`, add:

```dart
  testWidgets('hidden first streaming paragraph keeps reveal key stable',
      (tester) async {
    Widget build(String rawText) {
      final visibleText = assistantVisibleStreamingText(rawText);
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: assistantRevealKey(
              text: visibleText,
              selectable: false,
            ),
            textLength: visibleText.length,
            isStreaming: true,
            child: Text(visibleText),
          ),
        ),
      );
    }

    await tester.pumpWidget(build('Partial'));
    await tester.pump(const Duration(milliseconds: 500));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
    expect(find.text(''), findsOneWidget);

    await tester.pumpWidget(build('Partial keeps growing'));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
  });
```

- [ ] **Step 3: Run reveal tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart --plain-name reveal
```

Expected: PASS.

- [ ] **Step 4: Commit reveal test updates**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git commit -m "test: cover strict assistant reveal stability"
```

Expected: commit succeeds if test changes remain after Task 3. If Task 3 already staged and committed all `assistant_blurry_reveal_test.dart` changes, this commit may report nothing to commit; in that case continue to Task 5.

---

### Task 5: Run focused regression suite and document outcome

**Files:**
- Test only: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test only: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`

- [ ] **Step 1: Run runtime model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run assistant reveal widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run Dart formatting on changed Dart files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/conversation_markdown.dart test/runtime_models_test.dart test/assistant_blurry_reveal_test.dart
```

Expected: formatter exits successfully and reports the files as formatted.

- [ ] **Step 4: Re-run focused tests after formatting**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/assistant_blurry_reveal_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit formatting-only changes if needed**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git status --short /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
```

If files are modified only by formatting, run:

```bash
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git commit -m "style: format assistant block reveal changes"
```

Expected: commit succeeds only if formatting changed files. If `git status --short` prints nothing for these files, skip the commit.

---

### Task 6: Final verification and handoff notes

**Files:**
- Inspect: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Inspect: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Inspect: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`

- [ ] **Step 1: Verify no forbidden backend/session files are staged for this feature**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff --name-only HEAD~5..HEAD
```

Expected: recent commits for this feature include only Flutter conversation renderer/tests and this plan/spec/doc commits. No new Go/session files should be required for this feature.

- [ ] **Step 2: Verify final strict behavior with helper spot checks**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "hides first in-progress paragraph until a block boundary"
flutter test test/runtime_models_test.dart --plain-name "reveals markdown table only after separator and blank line"
flutter test test/assistant_blurry_reveal_test.dart --plain-name "streaming placeholder appears before first complete block"
```

Expected: all three commands PASS.

- [ ] **Step 3: Prepare final implementation summary**

Use this summary template in the final handoff:

```text
Implemented strict Markdown block-gated assistant streaming reveal.

Changed:
- assistantVisibleStreamingText now reveals only completed Markdown block prefixes.
- Streaming assistant rows show a subtle Writing… placeholder when raw text exists but no block is complete.
- Reveal keys/profiles continue to use visible text so hidden raw chunks do not restart reveal.

Verified:
- flutter test test/runtime_models_test.dart
- flutter test test/assistant_blurry_reveal_test.dart
```
