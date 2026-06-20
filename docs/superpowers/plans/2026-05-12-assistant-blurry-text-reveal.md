# Assistant Blurry Text Reveal Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an adaptive message-level Blurry Text Reveal animation for assistant conversation text while preserving current streaming, markdown, and tool UI behavior.

**Architecture:** Keep the existing runtime stream and chat data flow unchanged. Add focused presentation helpers and a reusable assistant reveal wrapper in the Flutter conversation markdown renderer, then route assistant text bodies through that wrapper while disabling stacked section-level blur for the same text.

**Tech Stack:** Flutter/Dart, `flutter_test`, `flutter_markdown_plus`, existing `package:tastecode_ui/main.dart` library export.

---

## File structure

- Modify `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
  - Add `AssistantRevealProfile` and `assistantRevealProfileForTextLength` near the streaming text helpers.
  - Add `AssistantBlurryReveal`, a stateful wrapper that animates blur, opacity, and small vertical translation.
  - Wrap `_AssistantTextBlock` output with `AssistantBlurryReveal` for streaming and final assistant text.
  - Suppress existing `_StreamingSectionContainer` section blur for assistant text to avoid stacked animation.
- Modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add pure Dart tests for adaptive reveal profiles because this file already imports `package:tastecode_ui/main.dart` and exercises helpers exported through `package:tastecode_ui/main.dart`.
- Create `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
  - Add widget tests for the reveal wrapper, restart behavior, final-message stability, and non-stacked section rendering.
- No backend, Go, runtime event, stream buffering, tool row, ask prompt, or right-panel files should change.

---

### Task 1: Add adaptive reveal profile helper

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add failing tests for profile thresholds**

Append this test group near the existing markdown helper tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
group('assistantRevealProfileForTextLength', () {
  test('uses cinematic settings for short assistant text', () {
    final profile = assistantRevealProfileForTextLength(120);

    expect(profile.maxBlur, greaterThanOrEqualTo(3.0));
    expect(profile.duration, const Duration(milliseconds: 420));
    expect(profile.translateY, greaterThanOrEqualTo(6.0));
  });

  test('reduces blur and duration as assistant text grows', () {
    final short = assistantRevealProfileForTextLength(120);
    final medium = assistantRevealProfileForTextLength(2500);
    final long = assistantRevealProfileForTextLength(12000);
    final huge = assistantRevealProfileForTextLength(65000);

    expect(medium.maxBlur, lessThan(short.maxBlur));
    expect(long.maxBlur, lessThan(medium.maxBlur));
    expect(huge.maxBlur, lessThanOrEqualTo(0.8));
    expect(huge.duration, const Duration(milliseconds: 160));
    expect(huge.translateY, 0);
  });

  test('treats negative text lengths as empty text', () {
    final negative = assistantRevealProfileForTextLength(-1);
    final empty = assistantRevealProfileForTextLength(0);

    expect(negative.maxBlur, empty.maxBlur);
    expect(negative.duration, empty.duration);
    expect(negative.translateY, empty.translateY);
  });
});
```

- [ ] **Step 2: Run the profile tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name assistantRevealProfileForTextLength
```

Expected: FAIL because `assistantRevealProfileForTextLength` and `AssistantRevealProfile` do not exist.

- [ ] **Step 3: Implement the minimal profile helper**

In `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`, add this code after `_assistantTextLooksMarkdown` and before `_StreamingAssistantText`:

```dart
class AssistantRevealProfile {
  const AssistantRevealProfile({
    required this.maxBlur,
    required this.duration,
    required this.translateY,
  });

  final double maxBlur;
  final Duration duration;
  final double translateY;
}

AssistantRevealProfile assistantRevealProfileForTextLength(int textLength) {
  final length = math.max(0, textLength);
  if (length >= 60000) {
    return const AssistantRevealProfile(
      maxBlur: 0.6,
      duration: Duration(milliseconds: 160),
      translateY: 0,
    );
  }
  if (length >= 12000) {
    return const AssistantRevealProfile(
      maxBlur: 1.0,
      duration: Duration(milliseconds: 200),
      translateY: 1,
    );
  }
  if (length >= 2500) {
    return const AssistantRevealProfile(
      maxBlur: 1.8,
      duration: Duration(milliseconds: 260),
      translateY: 3,
    );
  }
  return const AssistantRevealProfile(
    maxBlur: 3.4,
    duration: Duration(milliseconds: 420),
    translateY: 7,
  );
}
```

- [ ] **Step 4: Run the profile tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name assistantRevealProfileForTextLength
```

Expected: PASS.

- [ ] **Step 5: Commit the profile helper**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: add assistant reveal profile"
```

Expected: commit succeeds with only the profile helper and tests staged.

---

### Task 2: Add the message-level blurry reveal widget

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Create: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`

- [ ] **Step 1: Add failing widget tests for the reveal wrapper**

Create `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart` with this content:

```dart
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('AssistantBlurryReveal starts blurred and settles sharp',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: ValueKey('stream-1'),
            textLength: 80,
            isStreaming: true,
            child: Text('hello assistant'),
          ),
        ),
      ),
    );

    ImageFiltered filter() => tester.widget<ImageFiltered>(
          find.descendant(
            of: find.byType(AssistantBlurryReveal),
            matching: find.byType(ImageFiltered),
          ),
        );

    expect(filter().imageFilter, isA<ui.ImageFilter>());
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, lessThan(1));

    await tester.pump(const Duration(milliseconds: 500));

    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
  });

  testWidgets('AssistantBlurryReveal restarts when reveal key changes',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: ValueKey('stream-1'),
            textLength: 80,
            isStreaming: true,
            child: Text('hello assistant'),
          ),
        ),
      ),
    );
    await tester.pump(const Duration(milliseconds: 500));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);

    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: ValueKey('stream-2'),
            textLength: 90,
            isStreaming: true,
            child: Text('hello assistant again'),
          ),
        ),
      ),
    );

    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, lessThan(1));
  });
}
```

- [ ] **Step 2: Run the reveal widget tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart
```

Expected: FAIL because `AssistantBlurryReveal` does not exist.

- [ ] **Step 3: Implement the reveal wrapper**

In `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`, add this code after `assistantRevealProfileForTextLength` and before `_StreamingAssistantText`:

```dart
class AssistantBlurryReveal extends StatefulWidget {
  const AssistantBlurryReveal({
    required this.child,
    required this.revealKey,
    required this.textLength,
    required this.isStreaming,
  });

  final Widget child;
  final Object revealKey;
  final int textLength;
  final bool isStreaming;

  @override
  State<AssistantBlurryReveal> createState() => _AssistantBlurryRevealState();
}

class _AssistantBlurryRevealState extends State<AssistantBlurryReveal>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: assistantRevealProfileForTextLength(widget.textLength).duration,
    )..forward();
  }

  @override
  void didUpdateWidget(covariant AssistantBlurryReveal oldWidget) {
    super.didUpdateWidget(oldWidget);
    final profile = assistantRevealProfileForTextLength(widget.textLength);
    _controller.duration = profile.duration;
    if (widget.revealKey != oldWidget.revealKey) {
      _controller
        ..reset()
        ..forward();
    }
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final profile = assistantRevealProfileForTextLength(widget.textLength);
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, child) {
        final value = Curves.easeOutCubic.transform(_controller.value);
        final blur = (1 - value) * profile.maxBlur;
        final translateY = (1 - value) * profile.translateY;
        return Transform.translate(
          offset: Offset(0, translateY),
          child: Opacity(
            opacity: value.clamp(0.0, 1.0),
            child: ImageFiltered(
              imageFilter: ui.ImageFilter.blur(sigmaX: blur, sigmaY: blur),
              child: child,
            ),
          ),
        );
      },
      child: widget.child,
    );
  }
}
```

- [ ] **Step 4: Run the reveal widget tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit the reveal wrapper**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git commit -m "feat: add assistant blurry reveal widget"
```

Expected: commit succeeds with the widget and tests staged.

---

### Task 3: Wrap assistant text bodies and disable stacked section blur

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Modify: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`

- [ ] **Step 1: Add failing widget tests for public wrapper behavior used by assistant text**

Append these tests to `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`:

```dart
testWidgets('AssistantBlurryReveal keeps artifact widgets outside caller control',
    (tester) async {
  await tester.pumpWidget(
    const MaterialApp(
      home: Directionality(
        textDirection: TextDirection.ltr,
        child: Column(
          children: [
            AssistantBlurryReveal(
              revealKey: ValueKey('assistant-text'),
              textLength: 30,
              isStreaming: true,
              child: Text('assistant text'),
            ),
            Text('artifact preview outside reveal'),
          ],
        ),
      ),
    ),
  );

  final revealFinder = find.byType(AssistantBlurryReveal);
  expect(revealFinder, findsOneWidget);
  expect(
    find.descendant(of: revealFinder, matching: find.text('assistant text')),
    findsOneWidget,
  );
  expect(
    find.descendant(
      of: revealFinder,
      matching: find.text('artifact preview outside reveal'),
    ),
    findsNothing,
  );
});

testWidgets('AssistantBlurryReveal accepts final selectable markdown profile',
    (tester) async {
  await tester.pumpWidget(
    const MaterialApp(
      home: Directionality(
        textDirection: TextDirection.ltr,
        child: AssistantBlurryReveal(
          revealKey: ValueKey('final-markdown'),
          textLength: 28,
          isStreaming: false,
          child: SelectableText('final assistant markdown'),
        ),
      ),
    ),
  );

  expect(find.byType(AssistantBlurryReveal), findsOneWidget);
  expect(find.text('final assistant markdown'), findsOneWidget);
});
```

These tests keep direct access to package-visible `AssistantBlurryReveal` only. They do not try to construct private `_AssistantTextBlock`, which is inaccessible from external Dart test libraries.

- [ ] **Step 2: Run the wrapper tests and verify they pass before integration**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart --plain-name AssistantBlurryReveal
```

Expected: PASS for the public wrapper tests from Task 2 and this task. If imports fail, confirm the reveal widget class is named `AssistantBlurryReveal` and is in the exported `src/tastecode_ui.dart` library via its `part` file.

- [ ] **Step 3: Add reveal wrapping to `_AssistantTextBlock`**

In `_AssistantTextBlock.build`, replace the existing final return logic:

```dart
if (artifactLinks.isEmpty) {
  return RepaintBoundary(child: body);
}
return RepaintBoundary(
  child: Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      body,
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
```

with:

```dart
final reveal = AssistantBlurryReveal(
  revealKey: assistantRevealKey(
    text: text,
    selectable: selectable,
  ),
  textLength: text.length,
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
```

Then add this public deterministic helper after `_AssistantTextBlock` so tests and future diagnostics can verify reveal generation behavior without exposing the private text block:

```dart
Object assistantRevealKey({
  required String text,
  required bool selectable,
}) {
  return Object.hash(selectable, text.length, text.hashCode);
}
```

- [ ] **Step 4: Add failing tests for reveal key generation**

Append this test group to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
group('assistantRevealKey', () {
  test('changes when text content, length, or final state changes', () {
    final streaming = assistantRevealKey(text: 'hello', selectable: false);
    final streamingMore = assistantRevealKey(text: 'hello!', selectable: false);
    final replacedSameLength = assistantRevealKey(text: 'hullo', selectable: false);
    final finalSameText = assistantRevealKey(text: 'hello', selectable: true);

    expect(streamingMore, isNot(streaming));
    expect(replacedSameLength, isNot(streaming));
    expect(finalSameText, isNot(streaming));
  });

  test('stays stable for identical text and final state', () {
    expect(
      assistantRevealKey(text: 'same assistant text', selectable: true),
      assistantRevealKey(text: 'same assistant text', selectable: true),
    );
  });
});
```

- [ ] **Step 5: Run the reveal key tests and verify they pass after adding the helper**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name assistantRevealKey
```

Expected: PASS after Step 3. If this fails because the helper is still private, rename it exactly to `assistantRevealKey`.

- [ ] **Step 6: Disable section-level blur inside streaming text/markdown**

In `_StreamingAssistantMarkdownBlockState.build`, change:

```dart
final animateSections = sections.length <= _animatedSectionLimit;
```

to:

```dart
const animateSections = false;
```

In `_StreamingAssistantTextState.build`, change:

```dart
final animateSections = sections.length <= _animatedSectionLimit;
```

to:

```dart
const animateSections = false;
```

This leaves `_StreamingSectionContainer` available but prevents assistant text from stacking section-level blur with the new message-level reveal.

- [ ] **Step 7: Run relevant tests and analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart test/runtime_models_test.dart --plain-name assistant
flutter analyze
```

Expected: tests PASS. Analyzer PASS. If the analyzer reports unused `_animatedSectionLimit` constants after disabling section animation, remove those constants from `_StreamingAssistantMarkdownBlockState` and `_StreamingAssistantTextState`.

- [ ] **Step 8: Commit text-body integration**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: reveal assistant text with blur animation"
```

Expected: commit succeeds with assistant text integration and tests staged.


### Task 4: Verify completed-message stability and full Flutter test suite

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
- Possibly modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`

- [ ] **Step 1: Add a widget test for stable completed-message rebuilds**

Append this test to `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`:

```dart
testWidgets('completed assistant reveal does not restart for same reveal key',
    (tester) async {
  Widget build(String label) {
    return MaterialApp(
      home: Directionality(
        textDirection: TextDirection.ltr,
        child: Column(
          children: [
            Text(label),
            const AssistantBlurryReveal(
              revealKey: ValueKey('final-same-text'),
              textLength: 120,
              isStreaming: false,
              child: Text('completed assistant text'),
            ),
          ],
        ),
      ),
    );
  }

  await tester.pumpWidget(build('first'));
  await tester.pump(const Duration(milliseconds: 500));
  expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);

  await tester.pumpWidget(build('second'));
  expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
});
```

- [ ] **Step 2: Run the stability test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart --plain-name "completed assistant reveal does not restart"
```

Expected: PASS. If it fails because `didUpdateWidget` restarts for unchanged keys, update `_AssistantBlurryRevealState.didUpdateWidget` so it only resets when `widget.revealKey != oldWidget.revealKey`.

- [ ] **Step 3: Run all reveal/profile tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart test/runtime_models_test.dart --plain-name assistant
```

Expected: PASS for assistant reveal/profile tests selected by `--plain-name assistant`.

- [ ] **Step 4: Run static analysis**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS with no new analyzer errors. If the analyzer reports unused `_animatedSectionLimit` constants after disabling section animation, remove those constants from `_StreamingAssistantMarkdownBlockState` and `_StreamingAssistantTextState`.

- [ ] **Step 5: Run the full Flutter test suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: PASS.

- [ ] **Step 6: Commit verification fixes and tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git commit -m "test: cover assistant reveal stability"
```

Expected: commit succeeds if Step 1 added a new test or Step 4 required cleanup. If there are no changes after successful verification, skip this commit and record that no verification commit was needed.

---

### Task 5: Final review and handoff

**Files:**
- Inspect: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Inspect: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
- Inspect: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Confirm only intended files changed**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
```

Expected: no unstaged implementation changes. Existing unrelated untracked files, such as `docs/conversation-chat-after-turn-done.md`, may remain untracked and must not be added.

- [ ] **Step 2: Review recent commits**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git log --oneline -6
```

Expected: recent commits include the spec commit and the assistant reveal implementation/test commits.

- [ ] **Step 3: Summarize implementation**

Prepare a final note with:

```markdown
Implemented adaptive assistant Blurry Text Reveal.

Changed:
- Added adaptive reveal profile helper.
- Added message-level `AssistantBlurryReveal` wrapper.
- Wrapped streaming and final assistant text bodies in the reveal.
- Disabled stacked section-level reveal for assistant text.
- Added profile, widget, integration, and stability tests.

Verified:
- `flutter analyze`
- `flutter test`
```
