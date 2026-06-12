# Browser Preview Actions Only In Turn Summary Implementation Plan

## Goal

Ensure conversation/tool-call output never shows URL-derived “Open Browser” actions inside expanded tool details or individual tool rows. Browser preview actions should be rendered only by the collapsed Turn Summary, using assistant summary text as the source of URL detection.

Approved spec: `docs/AutoByTaste/specs/2026-05-13-browser-preview-turn-summary-only-design.md`

## Current Findings

- `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart`
  - `_TurnActivitySummary` currently builds `previewSource` from both `widget.assistantText` and every `toolDisplay.tool.output`.
  - It then calls `detectConversationHttpUrls(previewSource, sourceKey: latestTool?.key ?? 'conversation')` and renders `_ToolBrowserPreviewActions` while collapsed.
  - This is the main source of the undesired behavior because tool output URLs can become Turn Summary browser actions.
- `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
  - `flushTools()` passes the full message-level `assistantText` into every `_TurnActivitySummary` it creates.
  - Tool loops are grouped into summary widgets here.
- `clients/flutter/tastecode_ui/lib/src/components/conversation_tool_rows.dart`
  - `_ToolRow` shows expanded individual tool details, but current browser preview action rendering is not directly visible here.
- `clients/flutter/tastecode_ui/lib/src/components/conversation_tool_details.dart`
  - `_CompactToolDetail` renders friendly tool details/artifacts/diffs; it does not currently render `_ToolBrowserPreviewActions` in the inspected section.
- `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
  - Contains domain-level tests for `detectLocalPreviewUrls`, `detectConversationHttpUrls`, and browser navigation helpers.
  - No widget coverage currently asserts where browser preview action chips appear.

## Implementation Strategy

Make the UI source of truth explicit:

1. Turn Summary URL detection uses assistant summary text only.
2. Tool output remains visible/selectable as text, but is never scanned for conversation browser preview actions.
3. Tests prove that a tool-output-only URL does not produce an Open Browser action, while an assistant-summary URL still does.

## Step 1: Add failing widget tests

Create or extend a Flutter widget test file under:

- `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

Add tests in a new group such as `TurnActivitySummary browser preview actions`.

### Test harness details

Because `_TurnActivitySummary` is private inside the `tastecode_ui.dart` library, expose a minimal public test harness only if needed. Prefer adding a small exported test harness pattern if an existing one is not available:

- Add to `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart` near `_TurnActivitySummary`:
  - `@visibleForTesting class TurnActivitySummaryTestHarness extends StatelessWidget`
  - Constructor accepts:
    - `required TurnActivitySummaryDisplay display`
    - `String assistantText = ''`
    - optional callbacks with safe defaults
    - `String workspacePath = ''`
    - `String runtimeBaseUrl = ''`
  - `build()` returns `_TurnActivitySummary(...)` wrapped only as needed.
- Since `tastecode_ui.dart` already imports `package:flutter/foundation.dart`, `@visibleForTesting` is available.
- `main.dart` exports `tastecode_ui.dart`, so tests importing `package:tastecode_ui/main.dart` can access the harness.

If an analyzer warning appears because the harness is production-exported, keep it intentionally minimal and annotated.

### Test data

Construct a display with one completed runtime tool:

```dart
final tool = RuntimeTool(
  id: 'tool-1',
  name: 'bash',
  input: 'npm run dev',
  output: 'Local: http://localhost:5173/',
  isError: false,
  running: false,
);

final display = buildTurnActivitySummaryDisplay(
  tools: [tool],
  workspacePath: '',
);
```

### Red test A: tool-output-only URL should not render action

Pump:

```dart
await tester.pumpWidget(MaterialApp(
  home: Directionality(
    textDirection: TextDirection.ltr,
    child: TurnActivitySummaryTestHarness(
      display: display,
      assistantText: 'Started the dev server.',
      onOpenBrowserTarget: opened.add,
    ),
  ),
));
```

Assert:

- `find.byKey(const ValueKey('turn-activity-summary'))` finds one widget.
- `find.textContaining('Open Browser')` finds nothing, or the exact action label used by `_ToolBrowserPreviewActions` finds nothing.
- `opened` remains empty.

Then tap the summary to expand and assert again that no browser action appears in expanded tool details.

### Red test B: assistant-summary URL should render action in collapsed Turn Summary

Use the same tool but with output that has no URL or keep output irrelevant. Set:

```dart
assistantText: 'Preview is ready at http://localhost:5173/.'
```

Assert:

- A browser preview action appears while summary is collapsed.
- Tapping it invokes `onOpenBrowserTarget` with `http://localhost:5173/`.

If `_ToolBrowserPreviewActions` labels by host rather than “Open Browser”, assert both robustly:

- button/icon/action finder by key if available; otherwise
- `find.textContaining('localhost:5173')`.

Do not change `detectConversationHttpUrls` domain tests; this behavior is about where detection is applied, not detector semantics.

## Step 2: Make the tests pass with the smallest UI change

Edit:

- `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart`

Change `_TurnActivitySummaryState.build()` preview source from:

```dart
final previewSource = [
  widget.assistantText,
  for (final toolDisplay in display.tools) toolDisplay.tool.output,
].where((text) => text.trim().isNotEmpty).join('\n');
final previewUrls = detectConversationHttpUrls(
  previewSource,
  sourceKey: latestTool?.key ?? 'conversation',
);
```

to assistant-summary-only detection:

```dart
final previewSource = widget.assistantText.trim();
final previewUrls = detectConversationHttpUrls(
  previewSource,
  sourceKey: 'assistant-summary',
);
```

or equivalently inline `widget.assistantText`.

Important details:

- Do not include `tool.output`, `tool.input`, or friendly tool details in this source.
- Keep `_ToolBrowserPreviewActions` rendering only under the collapsed summary condition: `if (!_expanded && previewUrls.isNotEmpty)`.
- Leave artifact/file links alone; those are not URL-derived browser preview actions.
- Leave `_RunToolShellDetail`, `_CompactToolDetail`, and `_ToolRow` behavior unchanged unless tests reveal an existing direct URL action there.

## Step 3: Add/adjust test harness only if needed

If tests cannot access `_TurnActivitySummary`, add:

```dart
@visibleForTesting
class TurnActivitySummaryTestHarness extends StatelessWidget {
  const TurnActivitySummaryTestHarness({
    super.key,
    required this.display,
    this.assistantText = '',
    this.workspacePath = '',
    this.runtimeBaseUrl = '',
    this.onOpenBrowserTarget,
  });

  final TurnActivitySummaryDisplay display;
  final String assistantText;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String>? onOpenBrowserTarget;

  @override
  Widget build(BuildContext context) {
    return _TurnActivitySummary(
      display: display,
      assistantText: assistantText,
      workspacePath: workspacePath,
      runtimeBaseUrl: runtimeBaseUrl,
      onShowArtifactInReview: (_) {},
      onOpenBrowserTarget: onOpenBrowserTarget ?? (_) {},
      onOpenArtifact: (_, __) async {},
    );
  }
}
```

Add additional optional parameters only if the widget constructor requires them.

## Step 4: Run targeted verification

From the Flutter client directory:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
```

If widget tests expose unrelated golden/layout issues, first run the specific test by name:

```bash
flutter test test/browser_preview_test.dart --plain-name 'tool-output-only URL should not render action'
flutter test test/browser_preview_test.dart --plain-name 'assistant-summary URL should render action'
```

Then run broader existing UI tests if targeted tests pass:

```bash
flutter test
```

## Step 5: Manual regression checklist

Use a conversation with a tool output like:

```text
Local: http://localhost:5173/
```

Expected:

- The URL remains visible/selectable in tool output text.
- No Open Browser action appears inside expanded tool output/details.
- No Open Browser action appears if the assistant summary text does not mention a URL.

Use a conversation where the assistant says:

```text
Preview is ready at http://localhost:5173/.
```

Expected:

- The collapsed Turn Summary shows the browser action.
- Clicking the action opens the right-panel/browser preview.
- Expanding the Turn Summary hides the summary-level browser action, consistent with existing collapsed-only behavior.

## Step 6: Commit

After tests pass, commit only relevant files:

- `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart`
- `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
- this plan file, if desired by the workflow

Suggested commit message:

```text
fix: limit browser preview actions to turn summaries
```
