# Search Tool URL Preview Filter Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Prevent URLs that appear only inside search tool call results from rendering "Open Browser preview" actions, while preserving assistant-mentioned URL actions and existing eligible non-search tool URL behavior.

**Architecture:** Keep URL parsing generic and place the new policy at the tool-to-preview boundary in `conversation_tool_rows.dart`. Add a conservative search-tool classifier and skip those tools before `_toolConversationPreviewUrls()` calls `detectConversationHttpUrls()`. Validate behavior with Flutter widget tests at the turn-summary UI boundary.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode UI conversation components.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_tool_rows.dart`
  - Responsibility: decide which tool input/output content is eligible to produce browser preview URLs and render tool rows.
  - Add `_isSearchResultTool(RuntimeTool tool)` near `_shouldSurfaceConversationUrlsForTool()`.
  - Update `_toolConversationPreviewUrls()` to skip search tools before URL extraction.

- Modify: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
  - Responsibility: verify browser-preview URL surfacing behavior from user-visible conversation/turn-summary widgets.
  - Add tests for search output suppression, assistant-text preservation, and non-search eligible tool preservation.

---

### Task 1: Add failing tests for search-result URL suppression and preserved non-search behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [ ] **Step 1: Insert failing widget tests in the `TurnActivitySummary browser preview actions` group**

In `clients/flutter/tastecode_ui/test/browser_preview_test.dart`, inside `group('TurnActivitySummary browser preview actions', () { ... })`, add these tests after the existing `tool-output-only URL does not render browser preview action` test and before the image-asset tests:

```dart
    testWidgets('search tool result URL does not render browser preview action',
        (tester) async {
      final opened = <String>[];
      final searchTool = RuntimeTool(
        id: 'search-tool-1',
        name: 'mcp.web_search',
        input: '{"query":"TasteCode browser preview"}',
        output: '''
Search results:
1. TasteCode docs - https://example.com/tastecode/docs
2. Browser preview guide - https://docs.example.com/browser-preview
''',
        isError: false,
        running: false,
      );
      final display = displayFor(searchTool);

      await pumpSummary(
        tester,
        display: display,
        assistantText: 'I found two relevant search results.',
        onOpenBrowserTarget: opened.add,
      );

      expect(
          find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
      expect(find.byKey(const ValueKey('tool-open-browser-preview')),
          findsNothing);
      expect(find.byKey(const ValueKey('tool-open-browser-preview-menu')),
          findsNothing);
      expect(opened, isEmpty);

      await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
      await tester.pumpAndSettle();

      expect(find.textContaining('https://example.com/tastecode/docs'),
          findsWidgets);
      expect(find.byKey(const ValueKey('tool-open-browser-preview')),
          findsNothing);
      expect(find.byKey(const ValueKey('tool-open-browser-preview-menu')),
          findsNothing);
      expect(opened, isEmpty);
    });

    testWidgets('assistant URL still renders when search output has same URL',
        (tester) async {
      final opened = <String>[];
      final searchTool = RuntimeTool(
        id: 'search-tool-2',
        name: 'web_search',
        input: '{"query":"TasteCode docs"}',
        output: 'Result: https://example.com/tastecode/docs',
        isError: false,
        running: false,
      );
      final display = displayFor(searchTool);

      await pumpSummary(
        tester,
        display: display,
        assistantText: 'Open https://example.com/tastecode/docs to review.',
        onOpenBrowserTarget: opened.add,
      );

      final action = find.byKey(const ValueKey('tool-open-browser-preview'));
      expect(action, findsOneWidget);
      expect(find.textContaining('example.com/tastecode/docs'), findsOneWidget);

      await tester.tap(action);
      await tester.pump();

      expect(opened, ['https://example.com/tastecode/docs']);
    });

    testWidgets('non-search MCP tool URL still renders browser preview action',
        (tester) async {
      final opened = <String>[];
      final tool = RuntimeTool(
        id: 'mcp-browser-tool',
        name: 'mcp.browser_snapshot',
        input: '{"url":"https://example.com/app"}',
        output: 'Snapshot captured from https://example.com/app',
        isError: false,
        running: false,
      );
      final display = displayFor(tool);

      await pumpSummary(
        tester,
        display: display,
        assistantText: 'Captured the page snapshot.',
        onOpenBrowserTarget: opened.add,
      );

      final action = find.byKey(const ValueKey('tool-open-browser-preview'));
      expect(action, findsOneWidget);
      expect(find.textContaining('example.com/app'), findsOneWidget);

      await tester.tap(action);
      await tester.pump();

      expect(opened, ['https://example.com/app']);
    });
```

- [ ] **Step 2: Run the focused Flutter test and verify the new search suppression test fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/browser_preview_test.dart
```

Expected: FAIL. The first new test should fail because `mcp.web_search` currently passes `_shouldSurfaceConversationUrlsForTool()` via `name.contains('mcp')`, so `_ToolBrowserPreviewActions` renders a browser preview action from the search result URL.

- [ ] **Step 3: Commit the failing tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/test/browser_preview_test.dart && git commit -m "test: cover search result url preview suppression"
```

Expected: commit succeeds with only `browser_preview_test.dart` staged. If project policy rejects committing failing tests, skip this commit and include the tests in the implementation commit.

---

### Task 2: Implement search-tool filtering at the tool URL policy boundary

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_tool_rows.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [ ] **Step 1: Update `_toolConversationPreviewUrls()` to skip recognized search tools**

In `clients/flutter/tastecode_ui/lib/src/components/conversation_tool_rows.dart`, replace the beginning of the loop in `_toolConversationPreviewUrls()` with this code:

```dart
  for (final tool in tools) {
    if (_isSearchResultTool(tool) ||
        !_shouldSurfaceConversationUrlsForTool(tool)) {
      index += 1;
      continue;
    }
```

The full function should start like this after the edit:

```dart
List<DetectedPreviewUrl> _toolConversationPreviewUrls(
  Iterable<RuntimeTool> tools, {
  required String sourcePrefix,
}) {
  final urls = <DetectedPreviewUrl>[];
  var index = 0;
  for (final tool in tools) {
    if (_isSearchResultTool(tool) ||
        !_shouldSurfaceConversationUrlsForTool(tool)) {
      index += 1;
      continue;
    }
    final text = [tool.input, tool.output]
        .map((value) => value.trim())
        .where((value) => value.isNotEmpty)
        .join('\n');
    urls.addAll(
      detectConversationHttpUrls(
        text,
        sourceKey: '$sourcePrefix-${tool.key.isEmpty ? index : tool.key}',
      ),
    );
    index += 1;
  }
  return _mergeDetectedPreviewUrls(urls);
}
```

- [ ] **Step 2: Add `_isSearchResultTool(RuntimeTool tool)` below `_toolConversationPreviewUrls()` and above `_shouldSurfaceConversationUrlsForTool()`**

Add this helper in `clients/flutter/tastecode_ui/lib/src/components/conversation_tool_rows.dart`:

```dart
bool _isSearchResultTool(RuntimeTool tool) {
  final name = tool.name.trim().toLowerCase().replaceAll('_', '-');
  final input = tool.input.trim().toLowerCase().replaceAll('_', '-');

  if (name == 'search' ||
      name == 'web-search' ||
      name == 'web.search' ||
      name.endsWith('.search') ||
      name.endsWith('-search') ||
      name.contains('web-search') ||
      name.contains('web.search') ||
      name.contains('search-results') ||
      name.contains('search-results')) {
    return true;
  }

  if ((input.contains('"query"') || input.contains("'query'")) &&
      (input.contains('"search"') ||
          input.contains("'search'") ||
          input.contains('web-search') ||
          input.contains('web.search'))) {
    return true;
  }

  return false;
}
```

- [ ] **Step 3: Simplify the duplicated `search-results` condition before running tests**

In the helper from Step 2, replace the duplicated final two conditions:

```dart
      name.contains('search-results') ||
      name.contains('search-results')) {
```

with a single condition:

```dart
      name.contains('search-results')) {
```

The final helper should be:

```dart
bool _isSearchResultTool(RuntimeTool tool) {
  final name = tool.name.trim().toLowerCase().replaceAll('_', '-');
  final input = tool.input.trim().toLowerCase().replaceAll('_', '-');

  if (name == 'search' ||
      name == 'web-search' ||
      name == 'web.search' ||
      name.endsWith('.search') ||
      name.endsWith('-search') ||
      name.contains('web-search') ||
      name.contains('web.search') ||
      name.contains('search-results')) {
    return true;
  }

  if ((input.contains('"query"') || input.contains("'query'")) &&
      (input.contains('"search"') ||
          input.contains("'search'") ||
          input.contains('web-search') ||
          input.contains('web.search'))) {
    return true;
  }

  return false;
}
```

- [ ] **Step 4: Run Dart format on changed files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && dart format lib/src/components/conversation_tool_rows.dart test/browser_preview_test.dart
```

Expected: command completes and reports the two files as formatted or unchanged.

- [ ] **Step 5: Run the focused Flutter test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/browser_preview_test.dart
```

Expected: PASS. The new search-result test should no longer find `tool-open-browser-preview`, the assistant-text URL test should find and open the URL, and the non-search MCP tool test should still find and open the URL.

- [ ] **Step 6: Commit the implementation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/src/components/conversation_tool_rows.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart && git commit -m "fix(ui): hide browser preview for search results"
```

Expected: commit succeeds with the implementation and passing tests.

---

### Task 3: Run regression checks and review the final diff

**Files:**
- Verify: `clients/flutter/tastecode_ui/lib/src/components/conversation_tool_rows.dart`
- Verify: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [ ] **Step 1: Run the focused browser preview test again**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/browser_preview_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run the broader TasteCode UI test suite if local time allows**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test
```

Expected: PASS. If unrelated existing failures occur, capture the failing test names and error summary in the implementation handoff.

- [ ] **Step 3: Inspect the final diff for scope control**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git diff --stat HEAD~1..HEAD && git diff HEAD~1..HEAD -- clients/flutter/tastecode_ui/lib/src/components/conversation_tool_rows.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart
```

Expected: diff only changes the tool URL surfacing policy and browser preview tests. It should not modify URL parsing in `browser_preview.dart`, browser navigation, artifact handling, or unrelated tool row rendering.

- [ ] **Step 4: Record completion status**

Add this note to the final implementation response:

```text
Implemented search-result URL preview filtering at the tool URL surfacing boundary. Focused browser preview tests pass. Assistant-mentioned URLs and non-search eligible MCP tool URLs still render browser preview actions.
```

No commit is required for this status note.

---

## Self-Review

**Spec coverage:**

- Search result URLs do not create browser preview actions: Task 1 adds a failing test; Task 2 implements `_isSearchResultTool()` and skips search tools.
- Assistant text URLs still render browser preview actions: Task 1 adds `assistant URL still renders when search output has same URL`.
- Existing non-search tool URL behavior remains unchanged: Task 1 adds `non-search MCP tool URL still renders browser preview action`.
- Generic URL detection remains unchanged: Task 2 only edits `conversation_tool_rows.dart`; Task 3 checks the final diff scope.
- Expanded search tool details remain visible: Task 1 checks the result URL text is still present after expanding the turn summary.

**Placeholder scan:** No `TBD`, `TODO`, `FIXME`, or placeholder implementation steps remain.

**Type consistency:** The plan uses existing `RuntimeTool`, `TurnActivitySummaryTestHarness`, `displayFor`, `pumpSummary`, `_toolConversationPreviewUrls()`, `_shouldSurfaceConversationUrlsForTool()`, `detectConversationHttpUrls()`, `tool-open-browser-preview`, and `tool-open-browser-preview-menu` names consistently with the current codebase.
