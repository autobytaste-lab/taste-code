# AutoByTaste Right Sidebar Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move AutoByTaste UI out of the conversation/composer surface so AutoByTaste mode uses the default chat composer and workflow controls live only in the right sidebar AutoByTaste tab.

**Architecture:** Keep the existing right-panel tab system as the owner of AutoByTaste workflow UI. `main.dart` controls mode transitions and selected tabs, `review_panel.dart` renders the right sidebar body, and `AutoByTaste_panel.dart` continues to render workflow status/actions. Remove AutoByTaste-specific conversation landing/guide behavior and default to normal chat input behavior in AutoByTaste mode.

**Tech Stack:** Flutter/Dart widget UI, existing `TasteCodeApp`, Flutter widget tests with `flutter_test`.

---

## File structure

- Modify `clients/flutter/tastecode_ui/lib/main.dart`
  - Keep AutoByTaste mode/right-panel state transitions.
  - Make new-chat landing in AutoByTaste mode use the default welcome content.
  - Remove AutoByTaste turn guide rendering from conversation messages.
  - Stop auto-wrapping normal chat submissions in `/AutoByTaste bootstrap ...` so the composer behavior is default.
- Modify `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
  - Delete unused AutoByTaste conversation/composer widgets: `_AutoByTasteWorkflowLanding`, `_AutoByTasteHeader`, `_AutoByTasteBootstrapStrip`, `_AutoByTasteWorkflowCard`, `_AutoByTasteProcessRail`, `_AutoByTasteTurnGuide`, `_AutoByTasteGuideButton`, and private helpers used only by those widgets.
  - Keep normal `_Composer` behavior unchanged.
- Modify `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Add/update widget tests proving AutoByTaste mode opens/selects the right sidebar tab and no longer renders the AutoByTaste conversation landing.
  - Add mobile coverage that AutoByTaste mode keeps the default composer surface and exposes AutoByTaste through the review drawer/right panel surface.
- Modify `clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart`
  - Remove tests for the deleted `shouldShowAutoByTasteTurnGuide()` helper.
- Modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Remove or narrow tests for `shouldInjectAutoByTasteBootstrap()` if that helper is deleted from production code.
- Modify `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart` only if duplicate AutoByTaste presentation helpers live there after cleanup.

---

### Task 1: Add failing widget coverage for AutoByTaste right-sidebar ownership

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a helper to switch directly to AutoByTaste mode**

In `clients/flutter/tastecode_ui/test/widget_test.dart`, add this helper after `switchToGsdMode()`:

```dart
Future<void> switchToAutoByTasteMode(WidgetTester tester) async {
  for (var i = 0; i < 4; i += 1) {
    if (find.text('AutoByTaste workflow').evaluate().isNotEmpty) {
      return;
    }
    await tester.tap(find.byKey(const ValueKey('mode-toggle-badge')).first);
    await tester.pumpAndSettle();
  }
}
```

- [ ] **Step 2: Replace the existing desktop AutoByTaste tab test with stricter assertions**

In `clients/flutter/tastecode_ui/test/widget_test.dart`, replace the body of the test named `AutoByTaste mode keeps Todos and Review tabs visible on desktop` with:

```dart
testWidgets(
    'AutoByTaste mode opens right sidebar tab and keeps default new-chat composer',
    (tester) async {
  tester.view.physicalSize = const Size(1600, 1000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(
    TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
  );
  await tester.pumpAndSettle();
  await openFreshNewChat(tester);

  await switchToAutoByTasteMode(tester);

  expect(find.text('Todos'), findsWidgets);
  expect(find.text('Review'), findsWidgets);
  expect(find.text('AutoByTaste'), findsWidgets);
  expect(find.text('AutoByTaste workflow'), findsOneWidget);
  expect(find.text('No active workflow'), findsOneWidget);

  expect(find.text('AutoByTaste Mode'), findsNothing);
  expect(find.textContaining('Run AutoByTaste workflows'), findsNothing);
  expect(find.text('Start brainstorming'), findsOneWidget);
  expect(find.byType(TextField), findsWidgets);
});
```

- [ ] **Step 3: Add mobile coverage for the same ownership model**

Append this test before the final `server control shows mobile diagnostics and push status` test:

```dart
testWidgets(
    'mobile AutoByTaste mode keeps composer default and uses review drawer tab',
    (tester) async {
  tester.view.physicalSize = const Size(390, 844);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(
    TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
  );
  await tester.pumpAndSettle();
  await openFreshNewChat(tester);

  await switchToAutoByTasteMode(tester);

  expect(find.text('AutoByTaste Mode'), findsNothing);
  expect(find.textContaining('Run AutoByTaste workflows'), findsNothing);
  expect(find.byType(TextField), findsWidgets);

  await tester.tap(find.byTooltip('Open review panel').first);
  await tester.pumpAndSettle();

  expect(find.text('AutoByTaste workflow'), findsOneWidget);
  expect(find.text('No active workflow'), findsOneWidget);
  expect(find.text('Start brainstorming'), findsOneWidget);
});
```

- [ ] **Step 4: Run widget tests to verify they fail before implementation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart
```

Expected: FAIL because AutoByTaste mode still renders `AutoByTaste Mode`/AutoByTaste conversation landing and may still expose conversation-level AutoByTaste UI.

- [ ] **Step 5: Commit failing tests**

```bash
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover AutoByTaste right sidebar ownership"
```

---

### Task 2: Remove AutoByTaste conversation landing and guide behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Make AutoByTaste new-chat landing use the default welcome banner**

In `clients/flutter/tastecode_ui/lib/main.dart`, in `_buildNewChatLanding()`, replace the `TasteCodeUIMode.AutoByTaste` switch arm:

```dart
TasteCodeUIMode.AutoByTaste =>
  _AutoByTasteWorkflowLanding(
    projectName: _projectName,
    bootstrapped: _activeChat.AutoByTasteBootstrapped,
    onRunPrompt: _submitPrompt,
  ),
```

with:

```dart
TasteCodeUIMode.AutoByTaste =>
  _NewChatWelcomeBanner(projectName: _projectName),
```

- [ ] **Step 2: Remove AutoByTaste turn guide rendering from messages**

In `clients/flutter/tastecode_ui/lib/main.dart`, inside `_buildConversation()`, replace:

```dart
if (_shouldShowAutoByTasteTurnGuide(index, message)) ...[
  const SizedBox(height: 12),
  _AutoByTasteTurnGuide(
    assistantText: message.text,
    onRunPrompt: _submitPrompt,
  ),
],
```

with no widget entries. The `children` list should end after `_MessageView(...)` for this section:

```dart
_MessageView(
  message: message,
  onAnswerAsk: _answerAsk,
  onStopTurn: _stopActiveChatTurn,
  workspacePath: _workspacePath,
  onShowArtifactInReview: _showArtifactInReview,
  onOpenBrowserTarget: _showBrowserInRightPanel,
  onOpenArtifact: _openArtifact,
  turnChangeControls: _turnChangeControlsForMessage(message),
  isLatestAssistant: message.role == MessageRole.assistant &&
      index == _messages.length - 1,
),
```

- [ ] **Step 3: Delete `_shouldShowAutoByTasteTurnGuide()` from `main.dart`**

Remove this method from `clients/flutter/tastecode_ui/lib/main.dart`:

```dart
bool _shouldShowAutoByTasteTurnGuide(int index, ChatMessage message) {
  return shouldShowAutoByTasteTurnGuide(
    mode: _uiMode,
    message: message,
    isLatestMessage: index == _messages.length - 1,
    chatBusy: _activeChat.busy,
  );
}
```

- [ ] **Step 4: Delete AutoByTaste conversation widgets from `composer.dart`**

In `clients/flutter/tastecode_ui/lib/src/components/composer.dart`, delete the private AutoByTaste UI block beginning with:

```dart
class _AutoByTasteWorkflowLanding extends StatefulWidget {
```

and ending after:

```dart
IconData _AutoByTasteGuideIcon(String id) {
  switch (id) {
    case 'writing-plans':
      return Icons.list_alt;
    case 'finishing':
      return Icons.flag_circle_outlined;
    case 'debugging':
      return Icons.bug_report_outlined;
    case 'testing':
      return Icons.science_outlined;
    case 'review':
      return Icons.fact_check_outlined;
    default:
      return Icons.auto_awesome;
  }
}
```

This removes the conversation landing, process rail, workflow cards, turn guide, and guide buttons. Do not delete `_GSDProductBuilderLanding` or normal `_Composer` classes.

- [ ] **Step 5: Run widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart
```

Expected: tests from Task 1 pass or move to failures about deleted helper references in unit tests.

- [ ] **Step 6: Commit AutoByTaste conversation UI removal**

```bash
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/components/composer.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor: move AutoByTaste ui out of conversation"
```

---

### Task 3: Make normal chat submission behavior default in AutoByTaste mode

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart`

- [ ] **Step 1: Remove auto-bootstrap wrapping from `_sendCurrentInput()`**

In `clients/flutter/tastecode_ui/lib/main.dart`, replace the start of `_sendCurrentInput()` after `rawInput` is computed:

```dart
final rawInput = composePromptWithAttachments(typedInput, attachments);
var input = rawInput;
var displayText = rawInput;
if (shouldInjectAutoByTasteBootstrap(
  mode: _uiMode,
  alreadyBootstrapped: chat.AutoByTasteBootstrapped,
  input: rawInput,
)) {
  input = AutoByTasteBootstrapPrompt(rawInput);
  chat.AutoByTasteBootstrapped = true;
} else if (isAutoByTastelashPrompt(rawInput)) {
  chat.AutoByTasteBootstrapped = true;
}
await _queueInputForActiveChat(
  input: input,
  displayText: displayText,
  attachments: attachments,
);
```

with:

```dart
final rawInput = composePromptWithAttachments(typedInput, attachments);
if (isAutoByTastelashPrompt(rawInput)) {
  chat.AutoByTasteBootstrapped = true;
}
await _queueInputForActiveChat(
  input: rawInput,
  displayText: rawInput,
  attachments: attachments,
);
```

This keeps explicit `/AutoByTaste ...` commands recognized but stops normal chat text from behaving differently in AutoByTaste mode.

- [ ] **Step 2: Delete unused `shouldShowAutoByTasteTurnGuide()` helper from `main.dart`**

Remove this top-level helper from `clients/flutter/tastecode_ui/lib/main.dart`:

```dart
bool shouldShowAutoByTasteTurnGuide({
  required TasteCodeUIMode mode,
  required ChatMessage message,
  required bool isLatestMessage,
  required bool chatBusy,
}) {
  if (mode != TasteCodeUIMode.AutoByTaste ||
      message.role != MessageRole.assistant ||
      isLatestMessage ||
      !chatBusy ||
      message.turnDone) {
    return false;
  }
  return AutoByTasteTurnGuideActions(message.text).isNotEmpty;
}
```

- [ ] **Step 3: Delete unused `shouldInjectAutoByTasteBootstrap()` helper if no references remain**

After Step 1, run:

```bash
rg -n "shouldInjectAutoByTasteBootstrap" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test
```

If only tests reference it, delete this helper from `clients/flutter/tastecode_ui/lib/main.dart`:

```dart
bool shouldInjectAutoByTasteBootstrap({
  required TasteCodeUIMode mode,
  required bool alreadyBootstrapped,
  required String input,
}) {
  if (mode != TasteCodeUIMode.AutoByTaste || alreadyBootstrapped) {
    return false;
  }
  final trimmed = input.trim();
  if (trimmed.isEmpty) {
    return false;
  }
  return !isAutoByTastelashPrompt(trimmed);
}
```

Keep `AutoByTasteBootstrapPrompt()`, `AutoByTasteRunPrompt()`, and `AutoByTasteWorkflowPrompt()` if any tests or slash-command helpers still use them.

- [ ] **Step 4: Remove obsolete helper tests**

In `clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart`, delete these tests because the guide helper no longer exists:

```dart
test('AutoByTaste turn guide is hidden after turn completion', () {
  final completed = ChatMessage.assistant('Done with AutoByTaste')
    ..markTurnDone();

  expect(
    shouldShowAutoByTasteTurnGuide(
      mode: TasteCodeUIMode.AutoByTaste,
      message: completed,
      isLatestMessage: true,
      chatBusy: false,
    ),
    isFalse,
  );
});

test('AutoByTaste turn guide is visible only for non-latest busy turn', () {
  final previous = ChatMessage.assistant('Use the brainstorming skill next');

  expect(
    shouldShowAutoByTasteTurnGuide(
      mode: TasteCodeUIMode.AutoByTaste,
      message: previous,
      isLatestMessage: false,
      chatBusy: true,
    ),
    isTrue,
  );
  expect(
    shouldShowAutoByTasteTurnGuide(
      mode: TasteCodeUIMode.defaultMode,
      message: previous,
      isLatestMessage: false,
      chatBusy: true,
    ),
    isFalse,
  );
});
```

In `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, delete tests that call `shouldInjectAutoByTasteBootstrap()` if that helper was removed in Step 3. Keep tests for `AutoByTasteBootstrapPrompt()` and `AutoByTasteRunPrompt()` if those functions remain.

- [ ] **Step 5: Run focused unit tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/AutoByTaste_state_lifecycle_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit default submission behavior cleanup**

```bash
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: keep AutoByTaste chat submission default"
```

---

### Task 4: Verify right-panel tab availability and fallback behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart` only if tests expose a gap
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] **Step 1: Add coverage for unavailable AutoByTaste mode fallback**

Append this test to the `effectiveReviewPanelMode` group in `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`:

```dart
test('falls back when selected AutoByTaste is unavailable even if open flag is true', () {
  expect(
    effectiveReviewPanelMode(
      mode: ReviewPanelMode.AutoByTaste,
      todosTabOpen: true,
      reviewTabOpen: true,
      gsdTabAvailable: false,
      gsdTabOpen: false,
      hasBrowserTabs: false,
      hasMarkdownTabs: false,
      AutoByTasteTabAvailable: false,
      AutoByTasteTabOpen: true,
    ),
    ReviewPanelMode.todos,
  );
});
```

- [ ] **Step 2: Add coverage for active AutoByTaste fallback when defaults are closed**

Append this test to the same group:

```dart
test('selects AutoByTaste when it is the only available open workflow tab', () {
  expect(
    effectiveReviewPanelMode(
      mode: ReviewPanelMode.review,
      todosTabOpen: false,
      reviewTabOpen: false,
      gsdTabAvailable: false,
      gsdTabOpen: false,
      hasBrowserTabs: false,
      hasMarkdownTabs: false,
      AutoByTasteTabAvailable: true,
      AutoByTasteTabOpen: true,
    ),
    ReviewPanelMode.AutoByTaste,
  );
});
```

- [ ] **Step 3: Run right-panel tab tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/right_panel_tabs_test.dart
```

Expected: PASS. If it fails, fix only `effectiveReviewPanelMode()` in `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart` to preserve the existing priority order: Todos, Review, GSD, AutoByTaste, Markdown, Browser.

- [ ] **Step 4: Commit tab fallback coverage**

```bash
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover AutoByTaste right tab fallback"
```

---

### Task 5: Full validation and final cleanup

**Files:**
- Modify only files required by analyzer/test failures from previous tasks.
- Test: Flutter test suite.

- [ ] **Step 1: Run formatting**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && dart format lib/main.dart lib/src/components/composer.dart lib/src/components/review_panel.dart test/widget_test.dart test/right_panel_tabs_test.dart test/runtime_models_test.dart test/AutoByTaste_state_lifecycle_test.dart
```

Expected: files formatted with no fatal errors.

- [ ] **Step 2: Run full Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test
```

Expected: PASS.

- [ ] **Step 3: Run analyzer if available for the Flutter package**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
```

Expected: no errors. Existing warnings outside touched files may be documented, but errors introduced by this plan must be fixed.

- [ ] **Step 4: Inspect final diff for scope**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat
git -C /Users/dev/autobytaste/taste-code diff -- clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/components/composer.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/test/widget_test.dart clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart
```

Expected: changes are limited to AutoByTaste conversation removal, right sidebar ownership tests, and necessary helper cleanup.

- [ ] **Step 5: Commit final cleanup if needed**

If formatting/analyzer fixes changed files after the previous commits, run:

```bash
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/components/composer.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/test/widget_test.dart clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "chore: validate AutoByTaste sidebar move"
```

If there are no changes, skip this commit.

---

## Self-review

- Spec coverage: The plan covers default composer behavior, right sidebar AutoByTaste ownership, automatic open/select behavior, tab availability/fallback, desktop and mobile behavior, and tests.
- Placeholder scan: No `TBD`, `TODO`, or vague test instructions remain. Each task includes concrete paths, code snippets, commands, and expected results.
- Type consistency: The plan uses existing names from the codebase: `TasteCodeUIMode.AutoByTaste`, `ReviewPanelMode.AutoByTaste`, `AutoByTastePanel`, `_AutoByTasteTabOpen`, `_rightPanelVisible`, and `_reviewMode`.
