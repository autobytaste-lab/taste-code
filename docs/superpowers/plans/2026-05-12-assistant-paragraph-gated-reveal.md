# Assistant Paragraph-Gated Reveal Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make streaming assistant text reveal only after a full paragraph is available, while final assistant messages still reveal the full response.

**Architecture:** Keep runtime streaming and chat state unchanged. Add a pure presentation helper that computes the visible complete-paragraph prefix for streaming text, then route `_AssistantTextBlock` through that helper so `AssistantBlurryReveal` keys and profiles are based on rendered visible text instead of raw chunks.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `package:tastecode_ui/main.dart` export, existing conversation renderer in `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`.

---

## File structure

- Modify `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
  - Add public helper `assistantVisibleStreamingText(String text)` near the existing assistant reveal helpers.
  - Update `_AssistantTextBlock.build` to compute `renderText` from `assistantVisibleStreamingText` while streaming.
  - Keep `AssistantBlurryReveal` and `assistantRevealProfileForTextLength` structurally unchanged.
  - Pass rendered text into `assistantRevealKey` and rendered length into `AssistantBlurryReveal.textLength`.
- Modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add unit tests for paragraph gating, fenced code behavior, reveal-key stability for hidden chunks, and visible-length profile selection.
- Modify `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
  - Add widget tests proving hidden incomplete chunks do not restart reveal when callers use visible text keys, and completed paragraphs do restart reveal.
- Do not modify Go files, runtime stream buffering, chat models, copy/transcript helpers, tool rows, ask prompts, workforce UI, or persistence.

---

### Task 1: Add failing tests for streaming paragraph visibility helper

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Later modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`

- [ ] **Step 1: Add paragraph gate helper tests**

In `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, insert this group after the existing `assistantRevealProfileForTextLength` group and before the `assistantRevealKey` group:

```dart
group('assistantVisibleStreamingText', () {
  test('returns empty when no paragraph boundary is complete', () {
    expect(assistantVisibleStreamingText('Partial paragraph'), '');
    expect(assistantVisibleStreamingText('Partial paragraph\nnext line'), '');
    expect(assistantVisibleStreamingText('   '), '');
  });

  test('returns one completed paragraph and hides incomplete tail', () {
    const text = 'First paragraph.\n\nSecond paragraph still streaming';

    expect(assistantVisibleStreamingText(text), 'First paragraph.\n\n');
  });

  test('returns multiple completed paragraphs up to last safe boundary', () {
    const text = 'First.\n\nSecond.\n\nThird still streaming';

    expect(assistantVisibleStreamingText(text), 'First.\n\nSecond.\n\n');
  });

  test('treats whitespace-only lines as paragraph boundaries', () {
    const text = 'First paragraph.\n   \nSecond still streaming';

    expect(assistantVisibleStreamingText(text), 'First paragraph.\n   \n');
  });

  test('does not reveal content inside an unclosed fenced code block', () {
    const text = '```dart\nvoid main() {}\n\nstill inside fence';

    expect(assistantVisibleStreamingText(text), '');
  });

  test('reveals closed fenced block after following blank line', () {
    const text = '```dart\nvoid main() {}\n```\n\nNext paragraph streaming';

    expect(
      assistantVisibleStreamingText(text),
      '```dart\nvoid main() {}\n```\n\n',
    );
  });

  test('supports tilde fenced code blocks', () {
    const text = '~~~\nexample\n~~~\n\nNext paragraph streaming';

    expect(assistantVisibleStreamingText(text), '~~~\nexample\n~~~\n\n');
  });
});
```

- [ ] **Step 2: Run helper tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name assistantVisibleStreamingText
```

Expected: FAIL with an undefined function error for `assistantVisibleStreamingText`.

---

### Task 2: Implement `assistantVisibleStreamingText`

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add the helper implementation**

In `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`, add this function after `_assistantTextLooksMarkdown` and before `class AssistantRevealProfile`:

```dart
String assistantVisibleStreamingText(String text) {
  if (text.trim().isEmpty) {
    return '';
  }
  var insideCodeFence = false;
  var visibleEnd = 0;
  final linePattern = RegExp(r'[^\r\n]*(?:\r\n|\n|\r|$)');
  final trailingNewlinePattern = RegExp(r'(\r\n|\n|\r)$');

  for (final match in linePattern.allMatches(text)) {
    final line = match.group(0) ?? '';
    if (line.isEmpty) {
      continue;
    }
    final content = line.replaceFirst(trailingNewlinePattern, '');
    final trimmedLeft = content.trimLeft();
    if (trimmedLeft.startsWith('```') || trimmedLeft.startsWith('~~~')) {
      insideCodeFence = !insideCodeFence;
    }
    if (!insideCodeFence && content.trim().isEmpty) {
      visibleEnd = match.end;
    }
  }

  if (visibleEnd <= 0) {
    return '';
  }
  return text.substring(0, visibleEnd);
}
```

- [ ] **Step 2: Run helper tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name assistantVisibleStreamingText
```

Expected: PASS.

- [ ] **Step 3: Commit helper and tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: add assistant streaming paragraph gate"
```

Expected: commit succeeds with only the helper and helper tests staged.

---

### Task 3: Add failing tests for reveal-key stability with hidden chunks

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
- Later modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`

- [ ] **Step 1: Add reveal-key unit tests based on visible text**

In `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, append these tests inside the existing `group('assistantRevealKey', () { ... })`:

```dart
    test('stays stable while hidden incomplete streaming tail changes', () {
      const raw1 = 'Complete paragraph.\n\nHidden chunk';
      const raw2 = 'Complete paragraph.\n\nHidden chunk keeps growing';
      final visible1 = assistantVisibleStreamingText(raw1);
      final visible2 = assistantVisibleStreamingText(raw2);

      expect(visible1, 'Complete paragraph.\n\n');
      expect(visible2, visible1);
      expect(
        assistantRevealKey(text: visible2, selectable: false),
        assistantRevealKey(text: visible1, selectable: false),
      );
    });

    test('changes when hidden streaming tail becomes a completed paragraph', () {
      const raw1 = 'Complete paragraph.\n\nHidden chunk';
      const raw2 = 'Complete paragraph.\n\nHidden chunk is complete.\n\n';
      final visible1 = assistantVisibleStreamingText(raw1);
      final visible2 = assistantVisibleStreamingText(raw2);

      expect(visible1, 'Complete paragraph.\n\n');
      expect(visible2, 'Complete paragraph.\n\nHidden chunk is complete.\n\n');
      expect(
        assistantRevealKey(text: visible2, selectable: false),
        isNot(assistantRevealKey(text: visible1, selectable: false)),
      );
    });

    test('final selectable key includes raw final text', () {
      const raw = 'Only paragraph without trailing blank line';
      final streamingVisible = assistantVisibleStreamingText(raw);

      expect(streamingVisible, '');
      expect(
        assistantRevealKey(text: raw, selectable: true),
        isNot(assistantRevealKey(text: streamingVisible, selectable: false)),
      );
    });
```

- [ ] **Step 2: Add reveal widget behavior tests using visible keys**

In `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`, append these tests before the final closing `}` of `main()`:

```dart
  testWidgets('hidden incomplete streaming chunks do not restart reveal',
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

    await tester.pumpWidget(build('Complete paragraph.\n\nHidden'));
    await tester.pump(const Duration(milliseconds: 500));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);

    await tester.pumpWidget(
      build('Complete paragraph.\n\nHidden chunk keeps growing'),
    );
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
  });

  testWidgets('completed streaming paragraph restarts reveal', (tester) async {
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

    await tester.pumpWidget(build('Complete paragraph.\n\nHidden'));
    await tester.pump(const Duration(milliseconds: 500));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);

    await tester.pumpWidget(
      build('Complete paragraph.\n\nHidden chunk complete.\n\n'),
    );
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, lessThan(1));
  });
```

- [ ] **Step 3: Run reveal-key tests and verify they pass with the helper**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name assistantRevealKey
flutter test test/assistant_blurry_reveal_test.dart --plain-name hidden
flutter test test/assistant_blurry_reveal_test.dart --plain-name completed
```

Expected: PASS. These tests describe the expected caller behavior before `_AssistantTextBlock` is updated.

- [ ] **Step 4: Commit reveal-key tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git commit -m "test: cover paragraph-gated assistant reveal keys"
```

Expected: commit succeeds with only test changes staged.

---

### Task 4: Gate `_AssistantTextBlock` rendering to visible complete paragraphs

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`

- [ ] **Step 1: Replace `_AssistantTextBlock.build` with visible-text routing**

In `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`, replace the body of `_AssistantTextBlock.build` with this implementation:

```dart
  @override
  Widget build(BuildContext context) {
    final renderText = selectable ? text : assistantVisibleStreamingText(text);
    if (renderText.trim().isEmpty) {
      return const SizedBox.shrink();
    }
    final artifactLinks = selectable
        ? extractArtifactFileLinks(renderText, workspacePath)
        : const <ArtifactFileLink>[];
    Widget body;
    if (selectable) {
      body = _AssistantMarkdownBlock(
        text: renderText,
        selectable: true,
        baseStyle: _style,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      );
    } else if (_assistantTextLooksMarkdown(renderText)) {
      body = _StreamingAssistantMarkdownBlock(
        text: renderText,
        baseStyle: _style,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      );
    } else {
      body = _StreamingAssistantText(text: renderText, style: _style);
    }
    final reveal = AssistantBlurryReveal(
      revealKey: assistantRevealKey(
        text: renderText,
        selectable: selectable,
      ),
      textLength: renderText.length,
      isStreaming: !selectable,
      child: body,
    );
    if (artifactLinks.isEmpty) {
      return RepaintBoundary(child: reveal);
    }
    return RepaintBoundary(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          reveal,
          const SizedBox(height: 8),
          _ArtifactLinkWrap(
            links: artifactLinks,
            onShowArtifactInReview: onShowArtifactInReview,
            onOpenBrowserTarget: onOpenBrowserTarget,
            onOpenArtifact: onOpenArtifact,
          ),
        ],
      ),
    );
  }
```

- [ ] **Step 2: Run focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name assistantVisibleStreamingText
flutter test test/runtime_models_test.dart --plain-name assistantRevealKey
flutter test test/assistant_blurry_reveal_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS with no new analyzer errors.

- [ ] **Step 4: Commit renderer change**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart
git commit -m "feat: reveal assistant text by completed paragraph"
```

Expected: commit succeeds with only the renderer change staged.

---

### Task 5: Run final validation and inspect unrelated changes

**Files:**
- Validate: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Validate: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Validate: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`

- [ ] **Step 1: Run all focused reveal tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name assistantVisibleStreamingText
flutter test test/runtime_models_test.dart --plain-name assistantRevealProfileForTextLength
flutter test test/runtime_models_test.dart --plain-name assistantRevealKey
flutter test test/assistant_blurry_reveal_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run full Flutter test suite if runtime allows**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: PASS. If this fails because of an existing unrelated test, capture the failing test name and output before stopping.

- [ ] **Step 3: Verify only intended files changed in the implementation commits**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
git diff --stat HEAD~3..HEAD -- clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
```

Expected: implementation changes are limited to `conversation_markdown.dart`, `runtime_models_test.dart`, and `assistant_blurry_reveal_test.dart`. Pre-existing unrelated working-tree changes may still appear in `git status --short` and should not be staged by these tasks.

- [ ] **Step 4: Commit final validation note only if a small test fix was required**

If Step 2 required a small fix in one of the three planned files, run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git commit -m "test: validate paragraph-gated assistant reveal"
```

Expected: commit succeeds only when there was an actual validation fix. If no fix was needed, do not create an empty commit.
