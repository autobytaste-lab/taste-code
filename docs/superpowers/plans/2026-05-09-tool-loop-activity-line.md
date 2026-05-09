# Tool Loop Activity Line Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Render each contiguous TasteCode UI tool loop as one compact activity line whose collapsed label updates to the latest tool instead of adding one visible row per tool.

**Architecture:** Keep the existing conversation element order and `toolBuffer` boundary in `conversation.dart`. Build one `TurnActivitySummaryDisplay` per flushed contiguous tool buffer, render it with `TurnActivitySummary`, and preserve expanded access to every tool in that loop. Use helper tests for loop label/status behavior and widget tests for one-row-per-loop rendering.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode UI part-file structure under `clients/flutter/tastecode_ui/lib/src/components` and `clients/flutter/tastecode_ui/lib/src/domain`.

---

## File Structure

Modify:

- `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
  - Keep `buildTurnActivitySummaryDisplay` as the single source of collapsed loop display text.
  - Add a helper such as `turnActivityVisibleRowCount(TurnActivitySummaryDisplay display)` if widget tests need a stable semantic signal; otherwise keep helper changes minimal.
  - Keep status precedence and latest-tool label behavior here.

- `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
  - Update `_buildConversationElementWidgets.flushTools()` to render `TurnActivitySummary` for each contiguous `toolBuffer`.
  - Stop using `_ToolCallSection` for the collapsed rendering path of buffered conversation tools.
  - Keep `suppressToolBlocks`, callbacks, expansion, and details behavior intact.
  - Add stable keys/semantics only if tests need them; prefer the existing `ValueKey('turn-activity-summary')` where possible.

- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add/adjust helper tests for latest-tool label, loop status precedence, and malformed payload fallback.
  - Update outdated grouping tests only if they conflict with the new loop display contract.

- `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Add widget tests for one visible activity row per contiguous tool loop.
  - Add widget test for text-separated tools producing two activity rows.
  - Keep the existing compact expansion test.

Do not modify backend APIs, runtime model JSON shapes, or the Go runtime for this UI-only behavior.

---

### Task 1: Add failing helper tests for loop-level collapsed display

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Later modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`

- [ ] **Step 1: Add a latest-tool loop label test**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart` and insert this test after the existing test named `buildTurnActivitySummaryDisplay merges tools and changed files`:

```dart
  test('buildTurnActivitySummaryDisplay uses latest tool as loop label', () {
    final display = buildTurnActivitySummaryDisplay(
      tools: [
        RuntimeTool(
          id: 'read-1',
          name: 'read_file',
          input: '{"path":"clients/flutter/tastecode_ui/lib/src/components/conversation.dart"}',
          output: '',
          isError: false,
          running: false,
        ),
        RuntimeTool(
          id: 'grep-1',
          name: 'grep_search',
          input: '{"pattern":"TurnActivitySummary"}',
          output: '',
          isError: false,
          running: false,
        ),
        RuntimeTool(
          id: 'edit-1',
          name: 'edit_file',
          input: '{"path":"clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart"}',
          output: '{"status":"ok"}',
          isError: false,
          running: false,
        ),
      ],
      summary: null,
    );

    expect(display.toolCount, 3);
    expect(display.status, TurnActivityStatus.success);
    expect(
      display.collapsedLabel,
      'edited presentation_helpers.dart · 3 tools · success',
    );
    expect(display.tools.map((tool) => tool.title), [
      'read conversation.dart',
      'search TurnActivitySummary',
      'edited presentation_helpers.dart',
    ]);
  });
```

- [ ] **Step 2: Add a malformed payload fallback test**

In the same file, after the test from Step 1, add:

```dart
  test('buildTurnActivitySummaryDisplay safely labels malformed loop tools', () {
    final display = buildTurnActivitySummaryDisplay(
      tools: [
        RuntimeTool(
          id: 'bad-1',
          name: 'custom_tool',
          input: '{not-json',
          output: '',
          isError: false,
          running: false,
        ),
      ],
      summary: null,
    );

    expect(display.hasActivity, isTrue);
    expect(display.toolCount, 1);
    expect(display.collapsedLabel, isNotEmpty);
    expect(display.collapsedLabel, isNot(contains('{not-json')));
  });
```

- [ ] **Step 3: Run the targeted helper tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --name "buildTurnActivitySummaryDisplay"
```

Expected: The existing helper tests should pass if the current helper already supports latest-tool labels; the malformed payload fallback may fail if the current fallback leaks raw malformed input. If all pass, continue and commit the expanded coverage.

- [ ] **Step 4: Implement the minimal helper fix if Step 3 fails**

If the malformed payload test fails because `activityToolLabel` exposes raw malformed JSON-like input, edit `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart` and update `activityToolLabel` to prefer a safe simplified tool name before returning raw input summaries.

Replace the end of `activityToolLabel` with:

```dart
String activityToolLabel(RuntimeTool tool) {
  final summary = buildToolLineSummary(tool);
  final title = summary.title.trim();
  final meta = summary.meta.trim();
  if (meta.isNotEmpty && title == simplifyToolName(tool.name)) {
    return '$title $meta';
  }
  if (title.isNotEmpty && title != 'tool') {
    return title;
  }
  if (meta.isNotEmpty) {
    return meta;
  }
  final simple = simplifyToolName(tool.name);
  if (simple.isNotEmpty && simple != 'tool') {
    return simple;
  }
  final input = summarizeToolInput(tool.input);
  if (input.trim().isNotEmpty && !input.trimLeft().startsWith('{')) {
    return input;
  }
  return 'tool';
}
```

- [ ] **Step 5: Re-run the targeted helper tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --name "buildTurnActivitySummaryDisplay"
```

Expected: PASS.

- [ ] **Step 6: Commit helper coverage and any helper fix**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart
git commit -m "test: cover tool loop activity labels"
```

---

### Task 2: Add failing widget tests for one activity row per contiguous loop

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Later modify: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`

- [ ] **Step 1: Add a focused helper widget for conversation element rendering**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart`. Before the closing `}` of `main()`, add this test helper function inside `main()` so it can access private part-file symbols through `main.dart` imports:

```dart
  Widget conversationElementsHarness(List<ConversationElement> elements) {
    return MaterialApp(
      home: Scaffold(
        body: SingleChildScrollView(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: _buildConversationElementWidgets(
              elements,
              onAnswerAsk: (_, __) async {},
              onStopTurn: () {},
              selectableText: false,
              workspacePath: '/repo',
              onShowArtifactInReview: (_) {},
              onOpenBrowserTarget: (_) {},
              onOpenArtifact: (_, __) async {},
              isLatestAssistant: true,
            ),
          ),
        ),
      ),
    );
  }
```

If `widget_test.dart` cannot access `_buildConversationElementWidgets` because it is library-private, do not add this helper. Instead, use `ChatMessage.assistant(...)` and the existing app shell test pattern already present in this file. The expected behavior remains the same: test the rendered conversation UI, not the helper internals.

- [ ] **Step 2: Add the one-row contiguous loop widget test**

After the helper from Step 1, add:

```dart
  testWidgets('contiguous tool loop renders one activity summary row',
      (tester) async {
    final elements = [
      ConversationElement.text('I will inspect and edit the UI.'),
      ConversationElement.tool(RuntimeTool(
        id: 'read-1',
        name: 'read_file',
        input: '{"path":"clients/flutter/tastecode_ui/lib/src/components/conversation.dart"}',
        output: '',
        isError: false,
        running: false,
      )),
      ConversationElement.tool(RuntimeTool(
        id: 'grep-1',
        name: 'grep_search',
        input: '{"pattern":"TurnActivitySummary"}',
        output: '',
        isError: false,
        running: false,
      )),
      ConversationElement.tool(RuntimeTool(
        id: 'edit-1',
        name: 'edit_file',
        input: '{"path":"clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart"}',
        output: '{"status":"ok"}',
        isError: false,
        running: false,
      )),
    ];

    await tester.pumpWidget(conversationElementsHarness(elements));

    expect(find.text('I will inspect and edit the UI.'), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(
      find.text('edited presentation_helpers.dart · 3 tools · success'),
      findsOneWidget,
    );
    expect(find.text('read conversation.dart'), findsNothing);
    expect(find.text('search TurnActivitySummary'), findsNothing);
  });
```

- [ ] **Step 3: Add the text-boundary widget test**

After the test from Step 2, add:

```dart
  testWidgets('assistant text separates tool loops into separate activity rows',
      (tester) async {
    final elements = [
      ConversationElement.text('First assistant block.'),
      ConversationElement.tool(RuntimeTool(
        id: 'read-1',
        name: 'read_file',
        input: '{"path":"README.md"}',
        output: '',
        isError: false,
        running: false,
      )),
      ConversationElement.text('Second assistant block.'),
      ConversationElement.tool(RuntimeTool(
        id: 'bash-1',
        name: 'bash',
        input: '{"command":"flutter test"}',
        output: '{"exitCode":0}',
        isError: false,
        running: false,
      )),
    ];

    await tester.pumpWidget(conversationElementsHarness(elements));

    expect(find.text('First assistant block.'), findsOneWidget);
    expect(find.text('Second assistant block.'), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsNWidgets(2));
    expect(find.text('read README.md · success'), findsOneWidget);
    expect(find.text('run flutter test · success'), findsOneWidget);
  });
```

- [ ] **Step 4: Run the widget tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --name "tool loop"
```

Expected before implementation: FAIL, most likely because `_buildConversationElementWidgets.flushTools()` still renders `_ToolCallSection`, so `turn-activity-summary` rows are absent or separate tool rows are visible.

- [ ] **Step 5: Commit the failing widget tests only if red commits are accepted**

If the project workflow allows red commits, run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test: cover one row per tool loop"
```

If red commits are not desired, skip this commit and include the tests in Task 3's green commit.

---

### Task 3: Render one `TurnActivitySummary` for each flushed tool buffer

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Replace `_ToolCallSection` rendering inside `flushTools()`**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart` and find `flushTools()` inside `_buildConversationElementWidgets`.

Replace this block:

```dart
    addGap();
    addAnimatedBlock(
      _ToolCallSection(
        tools: List<RuntimeTool>.unmodifiable(toolBuffer),
        showHeader: false,
        onStopRunningTool: onStopTurn,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      ),
      'tools',
    );
    toolBuffer.clear();
```

with:

```dart
    final tools = List<RuntimeTool>.unmodifiable(toolBuffer);
    final summary = buildTurnToolSummary(tools);
    final display = buildTurnActivitySummaryDisplay(
      tools: tools,
      summary: summary.hasChanges ? summary : null,
    );
    if (display.hasActivity) {
      addGap();
      addAnimatedBlock(
        TurnActivitySummary(
          display: display,
          workspacePath: workspacePath,
          onShowArtifactInReview: onShowArtifactInReview,
          onOpenBrowserTarget: onOpenBrowserTarget,
          onOpenArtifact: onOpenArtifact,
        ),
        'tool-loop-${tools.map((tool) => tool.id).join('-')}',
      );
    }
    toolBuffer.clear();
```

This keeps the existing text/ask boundaries and changes only the visible rendering of each contiguous tool buffer.

- [ ] **Step 2: Verify stop-running behavior is still available**

Search `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart` for `onStopRunningTool` and `_ToolCallSection`. Confirm `_ToolCallSection` remains for any other callers, but no longer receives contiguous conversation buffers from `_buildConversationElementWidgets`.

Run:

```bash
rg -n "onStopRunningTool|_ToolCallSection\(" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart
```

Expected: `_ToolCallSection` class remains, but the flush path now uses `TurnActivitySummary`.

- [ ] **Step 3: Run the new widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --name "tool loop"
```

Expected: PASS. If labels differ only by valid status metadata, update the tests to match the helper's intended collapsed label from `buildTurnActivitySummaryDisplay`.

- [ ] **Step 4: Run the existing compact activity widget test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --name "compact turn activity expands"
```

Expected: PASS. This verifies expansion still shows tool and file details.

- [ ] **Step 5: Commit the rendering change and widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: render one activity row per tool loop"
```

---

### Task 4: Preserve expanded details and file metadata for multi-tool loops

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Modify if needed: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
- Modify if needed: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`

- [ ] **Step 1: Add an expansion regression for all tools in a loop**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart`, after `contiguous tool loop renders one activity summary row`, add:

```dart
  testWidgets('expanded tool loop exposes individual tool details',
      (tester) async {
    final elements = [
      ConversationElement.tool(RuntimeTool(
        id: 'read-1',
        name: 'read_file',
        input: '{"path":"README.md"}',
        output: '',
        isError: false,
        running: false,
      )),
      ConversationElement.tool(RuntimeTool(
        id: 'grep-1',
        name: 'grep_search',
        input: '{"pattern":"FIXME"}',
        output: '',
        isError: false,
        running: false,
      )),
      ConversationElement.tool(RuntimeTool(
        id: 'edit-1',
        name: 'edit_file',
        input: '{"path":"lib/main.dart"}',
        output: '{"changedFiles":[{"path":"lib/main.dart","addedLines":2,"removedLines":1}],"status":"ok"}',
        isError: false,
        running: false,
      )),
    ];

    await tester.pumpWidget(conversationElementsHarness(elements));

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.text('read README.md'), findsNothing);
    expect(find.text('search FIXME'), findsNothing);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    expect(find.text('read README.md'), findsOneWidget);
    expect(find.text('search FIXME'), findsOneWidget);
    expect(find.text('edited main.dart'), findsOneWidget);
    expect(find.text('lib/main.dart'), findsOneWidget);
  });
```

- [ ] **Step 2: Run the expansion regression**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --name "expanded tool loop"
```

Expected: PASS if Task 3 used `buildTurnToolSummary(tools)` and `TurnActivitySummary` expansion. If it fails because changed files are missing, ensure Task 3 passes `summary.hasChanges ? summary : null` into `buildTurnActivitySummaryDisplay`.

- [ ] **Step 3: Fix duplicate changed-file rows only if the test reveals them**

If expansion shows duplicate `lib/main.dart` rows because both tool details and changed-files summary render the same text, keep this behavior unless the test fails from ambiguity. If the test requires exact count and finds multiple rows, adjust the expectation to `findsWidgets` for `lib/main.dart`; do not remove detail content just to make the count singular.

- [ ] **Step 4: Commit the expansion regression**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart
git commit -m "test: preserve tool loop expanded details"
```

---

### Task 5: Run targeted and full Flutter validation

**Files:**
- Test only unless formatting changes are needed.

- [ ] **Step 1: Format changed Dart files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/conversation.dart lib/src/domain/presentation_helpers.dart test/runtime_models_test.dart test/widget_test.dart
```

Expected: Dart formatter completes without errors.

- [ ] **Step 2: Run helper tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --name "buildTurnActivitySummaryDisplay"
```

Expected: PASS.

- [ ] **Step 3: Run widget activity tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --name "activity"
```

Expected: PASS, including compact turn activity expansion and tool loop activity rows.

- [ ] **Step 4: Run all Flutter UI tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: PASS. If unrelated tests fail, capture the failing test names and output before deciding whether the failure is in scope.

- [ ] **Step 5: Review the final diff**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff -- clients/flutter/tastecode_ui/lib/src/components/conversation.dart clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/widget_test.dart
```

Expected: Diff only contains helper coverage/fixes, conversation rendering change, and widget tests for tool loop activity.

- [ ] **Step 6: Commit formatting or validation fixes**

If Step 1-5 changed files after previous commits, run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "chore: validate tool loop activity display"
```

If there are no changes, do not create an empty commit.

---

## Self-Review Notes

Spec coverage:

- One visible activity line per contiguous tool loop: Tasks 2 and 3.
- Latest tool overrides collapsed label: Task 1 and Task 3.
- Assistant text creates a new loop boundary: Task 2.
- Expanded details preserve all tools and changed files: Task 4.
- Error/running/success precedence and malformed fallback: Task 1 and existing helper tests.
- No backend/runtime protocol changes: file structure and task scope restrict edits to Flutter UI files.

Placeholder scan passed: the plan contains no placeholder markers or unspecified implementation steps. Each code-changing step includes exact file paths and concrete code or commands.

Type consistency: The plan uses existing symbols verified in the codebase: `RuntimeTool`, `ConversationElement`, `_buildConversationElementWidgets`, `TurnActivitySummary`, `TurnActivitySummaryDisplay`, `TurnActivityStatus`, `TurnToolSummary`, `DiffFileSummary`, and `buildTurnToolSummary`.
