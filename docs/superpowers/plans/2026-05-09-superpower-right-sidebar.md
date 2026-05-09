# Superpower Right Sidebar Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move Superpower UI out of the conversation/composer surface so Superpower mode uses the default chat composer and workflow controls live only in the right sidebar Superpower tab.

**Architecture:** Keep the existing right-panel tab system as the owner of Superpower workflow UI. `main.dart` controls mode transitions and selected tabs, `review_panel.dart` renders the right sidebar body, and `superpower_panel.dart` continues to render workflow status/actions. Remove Superpower-specific conversation landing/guide behavior and default to normal chat input behavior in Superpower mode.

**Tech Stack:** Flutter/Dart widget UI, existing `TasteCodeApp`, Flutter widget tests with `flutter_test`.

---

## File structure

- Modify `clients/flutter/tastecode_ui/lib/main.dart`
  - Keep Superpower mode/right-panel state transitions.
  - Make new-chat landing in Superpower mode use the default welcome content.
  - Remove Superpower turn guide rendering from conversation messages.
  - Stop auto-wrapping normal chat submissions in `/superpower bootstrap ...` so the composer behavior is default.
- Modify `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
  - Delete unused Superpower conversation/composer widgets: `_SuperpowerWorkflowLanding`, `_SuperpowerHeader`, `_SuperpowerBootstrapStrip`, `_SuperpowerWorkflowCard`, `_SuperpowerProcessRail`, `_SuperpowerTurnGuide`, `_SuperpowerGuideButton`, and private helpers used only by those widgets.
  - Keep normal `_Composer` behavior unchanged.
- Modify `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Add/update widget tests proving Superpower mode opens/selects the right sidebar tab and no longer renders the Superpower conversation landing.
  - Add mobile coverage that Superpower mode keeps the default composer surface and exposes Superpower through the review drawer/right panel surface.
- Modify `clients/flutter/tastecode_ui/test/superpower_state_lifecycle_test.dart`
  - Remove tests for the deleted `shouldShowSuperpowerTurnGuide()` helper.
- Modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Remove or narrow tests for `shouldInjectSuperpowerBootstrap()` if that helper is deleted from production code.
- Modify `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart` only if duplicate Superpower presentation helpers live there after cleanup.

---

### Task 1: Add failing widget coverage for Superpower right-sidebar ownership

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a helper to switch directly to Superpower mode**

In `clients/flutter/tastecode_ui/test/widget_test.dart`, add this helper after `switchToGsdMode()`:

```dart
Future<void> switchToSuperpowerMode(WidgetTester tester) async {
  for (var i = 0; i < 4; i += 1) {
    if (find.text('Superpower workflow').evaluate().isNotEmpty) {
      return;
    }
    await tester.tap(find.byKey(const ValueKey('mode-toggle-badge')).first);
    await tester.pumpAndSettle();
  }
}
```

- [ ] **Step 2: Replace the existing desktop Superpower tab test with stricter assertions**

In `clients/flutter/tastecode_ui/test/widget_test.dart`, replace the body of the test named `superpower mode keeps Todos and Review tabs visible on desktop` with:

```dart
testWidgets(
    'superpower mode opens right sidebar tab and keeps default new-chat composer',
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

  await switchToSuperpowerMode(tester);

  expect(find.text('Todos'), findsWidgets);
  expect(find.text('Review'), findsWidgets);
  expect(find.text('Superpower'), findsWidgets);
  expect(find.text('Superpower workflow'), findsOneWidget);
  expect(find.text('No active workflow'), findsOneWidget);

  expect(find.text('Superpower Mode'), findsNothing);
  expect(find.textContaining('Run Superpowers workflows'), findsNothing);
  expect(find.text('Start brainstorming'), findsOneWidget);
  expect(find.byType(TextField), findsWidgets);
});
```

- [ ] **Step 3: Add mobile coverage for the same ownership model**

Append this test before the final `server control shows mobile diagnostics and push status` test:

```dart
testWidgets(
    'mobile superpower mode keeps composer default and uses review drawer tab',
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

  await switchToSuperpowerMode(tester);

  expect(find.text('Superpower Mode'), findsNothing);
  expect(find.textContaining('Run Superpowers workflows'), findsNothing);
  expect(find.byType(TextField), findsWidgets);

  await tester.tap(find.byTooltip('Open review panel').first);
  await tester.pumpAndSettle();

  expect(find.text('Superpower workflow'), findsOneWidget);
  expect(find.text('No active workflow'), findsOneWidget);
  expect(find.text('Start brainstorming'), findsOneWidget);
});
```

- [ ] **Step 4: Run widget tests to verify they fail before implementation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart
```

Expected: FAIL because Superpower mode still renders `Superpower Mode`/Superpower conversation landing and may still expose conversation-level Superpower UI.

- [ ] **Step 5: Commit failing tests**

```bash
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover superpower right sidebar ownership"
```

---

### Task 2: Remove Superpower conversation landing and guide behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Make Superpower new-chat landing use the default welcome banner**

In `clients/flutter/tastecode_ui/lib/main.dart`, in `_buildNewChatLanding()`, replace the `TasteCodeUIMode.superpower` switch arm:

```dart
TasteCodeUIMode.superpower =>
  _SuperpowerWorkflowLanding(
    projectName: _projectName,
    bootstrapped: _activeChat.superpowerBootstrapped,
    onRunPrompt: _submitPrompt,
  ),
```

with:

```dart
TasteCodeUIMode.superpower =>
  _NewChatWelcomeBanner(projectName: _projectName),
```

- [ ] **Step 2: Remove Superpower turn guide rendering from messages**

In `clients/flutter/tastecode_ui/lib/main.dart`, inside `_buildConversation()`, replace:

```dart
if (_shouldShowSuperpowerTurnGuide(index, message)) ...[
  const SizedBox(height: 12),
  _SuperpowerTurnGuide(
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

- [ ] **Step 3: Delete `_shouldShowSuperpowerTurnGuide()` from `main.dart`**

Remove this method from `clients/flutter/tastecode_ui/lib/main.dart`:

```dart
bool _shouldShowSuperpowerTurnGuide(int index, ChatMessage message) {
  return shouldShowSuperpowerTurnGuide(
    mode: _uiMode,
    message: message,
    isLatestMessage: index == _messages.length - 1,
    chatBusy: _activeChat.busy,
  );
}
```

- [ ] **Step 4: Delete Superpower conversation widgets from `composer.dart`**

In `clients/flutter/tastecode_ui/lib/src/components/composer.dart`, delete the private Superpower UI block beginning with:

```dart
class _SuperpowerWorkflowLanding extends StatefulWidget {
```

and ending after:

```dart
IconData _superpowerGuideIcon(String id) {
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

- [ ] **Step 6: Commit Superpower conversation UI removal**

```bash
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/components/composer.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor: move superpower ui out of conversation"
```

---

### Task 3: Make normal chat submission behavior default in Superpower mode

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `clients/flutter/tastecode_ui/test/superpower_state_lifecycle_test.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/superpower_state_lifecycle_test.dart`

- [ ] **Step 1: Remove auto-bootstrap wrapping from `_sendCurrentInput()`**

In `clients/flutter/tastecode_ui/lib/main.dart`, replace the start of `_sendCurrentInput()` after `rawInput` is computed:

```dart
final rawInput = composePromptWithAttachments(typedInput, attachments);
var input = rawInput;
var displayText = rawInput;
if (shouldInjectSuperpowerBootstrap(
  mode: _uiMode,
  alreadyBootstrapped: chat.superpowerBootstrapped,
  input: rawInput,
)) {
  input = superpowerBootstrapPrompt(rawInput);
  chat.superpowerBootstrapped = true;
} else if (isSuperpowerSlashPrompt(rawInput)) {
  chat.superpowerBootstrapped = true;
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
if (isSuperpowerSlashPrompt(rawInput)) {
  chat.superpowerBootstrapped = true;
}
await _queueInputForActiveChat(
  input: rawInput,
  displayText: rawInput,
  attachments: attachments,
);
```

This keeps explicit `/superpower ...` commands recognized but stops normal chat text from behaving differently in Superpower mode.

- [ ] **Step 2: Delete unused `shouldShowSuperpowerTurnGuide()` helper from `main.dart`**

Remove this top-level helper from `clients/flutter/tastecode_ui/lib/main.dart`:

```dart
bool shouldShowSuperpowerTurnGuide({
  required TasteCodeUIMode mode,
  required ChatMessage message,
  required bool isLatestMessage,
  required bool chatBusy,
}) {
  if (mode != TasteCodeUIMode.superpower ||
      message.role != MessageRole.assistant ||
      isLatestMessage ||
      !chatBusy ||
      message.turnDone) {
    return false;
  }
  return superpowerTurnGuideActions(message.text).isNotEmpty;
}
```

- [ ] **Step 3: Delete unused `shouldInjectSuperpowerBootstrap()` helper if no references remain**

After Step 1, run:

```bash
rg -n "shouldInjectSuperpowerBootstrap" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test
```

If only tests reference it, delete this helper from `clients/flutter/tastecode_ui/lib/main.dart`:

```dart
bool shouldInjectSuperpowerBootstrap({
  required TasteCodeUIMode mode,
  required bool alreadyBootstrapped,
  required String input,
}) {
  if (mode != TasteCodeUIMode.superpower || alreadyBootstrapped) {
    return false;
  }
  final trimmed = input.trim();
  if (trimmed.isEmpty) {
    return false;
  }
  return !isSuperpowerSlashPrompt(trimmed);
}
```

Keep `superpowerBootstrapPrompt()`, `superpowerRunPrompt()`, and `superpowerWorkflowPrompt()` if any tests or slash-command helpers still use them.

- [ ] **Step 4: Remove obsolete helper tests**

In `clients/flutter/tastecode_ui/test/superpower_state_lifecycle_test.dart`, delete these tests because the guide helper no longer exists:

```dart
test('superpower turn guide is hidden after turn completion', () {
  final completed = ChatMessage.assistant('Done with superpowers')
    ..markTurnDone();

  expect(
    shouldShowSuperpowerTurnGuide(
      mode: TasteCodeUIMode.superpower,
      message: completed,
      isLatestMessage: true,
      chatBusy: false,
    ),
    isFalse,
  );
});

test('superpower turn guide is visible only for non-latest busy turn', () {
  final previous = ChatMessage.assistant('Use the brainstorming skill next');

  expect(
    shouldShowSuperpowerTurnGuide(
      mode: TasteCodeUIMode.superpower,
      message: previous,
      isLatestMessage: false,
      chatBusy: true,
    ),
    isTrue,
  );
  expect(
    shouldShowSuperpowerTurnGuide(
      mode: TasteCodeUIMode.defaultMode,
      message: previous,
      isLatestMessage: false,
      chatBusy: true,
    ),
    isFalse,
  );
});
```

In `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, delete tests that call `shouldInjectSuperpowerBootstrap()` if that helper was removed in Step 3. Keep tests for `superpowerBootstrapPrompt()` and `superpowerRunPrompt()` if those functions remain.

- [ ] **Step 5: Run focused unit tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/superpower_state_lifecycle_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit default submission behavior cleanup**

```bash
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/superpower_state_lifecycle_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: keep superpower chat submission default"
```

---

### Task 4: Verify right-panel tab availability and fallback behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart` only if tests expose a gap
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] **Step 1: Add coverage for unavailable Superpower mode fallback**

Append this test to the `effectiveReviewPanelMode` group in `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`:

```dart
test('falls back when selected Superpower is unavailable even if open flag is true', () {
  expect(
    effectiveReviewPanelMode(
      mode: ReviewPanelMode.superpower,
      todosTabOpen: true,
      reviewTabOpen: true,
      gsdTabAvailable: false,
      gsdTabOpen: false,
      hasBrowserTabs: false,
      hasMarkdownTabs: false,
      superpowerTabAvailable: false,
      superpowerTabOpen: true,
    ),
    ReviewPanelMode.todos,
  );
});
```

- [ ] **Step 2: Add coverage for active Superpower fallback when defaults are closed**

Append this test to the same group:

```dart
test('selects Superpower when it is the only available open workflow tab', () {
  expect(
    effectiveReviewPanelMode(
      mode: ReviewPanelMode.review,
      todosTabOpen: false,
      reviewTabOpen: false,
      gsdTabAvailable: false,
      gsdTabOpen: false,
      hasBrowserTabs: false,
      hasMarkdownTabs: false,
      superpowerTabAvailable: true,
      superpowerTabOpen: true,
    ),
    ReviewPanelMode.superpower,
  );
});
```

- [ ] **Step 3: Run right-panel tab tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/right_panel_tabs_test.dart
```

Expected: PASS. If it fails, fix only `effectiveReviewPanelMode()` in `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart` to preserve the existing priority order: Todos, Review, GSD, Superpower, Markdown, Browser.

- [ ] **Step 4: Commit tab fallback coverage**

```bash
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover superpower right tab fallback"
```

---

### Task 5: Full validation and final cleanup

**Files:**
- Modify only files required by analyzer/test failures from previous tasks.
- Test: Flutter test suite.

- [ ] **Step 1: Run formatting**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && dart format lib/main.dart lib/src/components/composer.dart lib/src/components/review_panel.dart test/widget_test.dart test/right_panel_tabs_test.dart test/runtime_models_test.dart test/superpower_state_lifecycle_test.dart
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
git -C /Users/dev/autobytaste/taste-code diff -- clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/components/composer.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/test/widget_test.dart clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/superpower_state_lifecycle_test.dart
```

Expected: changes are limited to Superpower conversation removal, right sidebar ownership tests, and necessary helper cleanup.

- [ ] **Step 5: Commit final cleanup if needed**

If formatting/analyzer fixes changed files after the previous commits, run:

```bash
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/components/composer.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/test/widget_test.dart clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/superpower_state_lifecycle_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "chore: validate superpower sidebar move"
```

If there are no changes, skip this commit.

---

## Self-review

- Spec coverage: The plan covers default composer behavior, right sidebar Superpower ownership, automatic open/select behavior, tab availability/fallback, desktop and mobile behavior, and tests.
- Placeholder scan: No `TBD`, `TODO`, or vague test instructions remain. Each task includes concrete paths, code snippets, commands, and expected results.
- Type consistency: The plan uses existing names from the codebase: `TasteCodeUIMode.superpower`, `ReviewPanelMode.superpower`, `SuperpowerPanel`, `_superpowerTabOpen`, `_rightPanelVisible`, and `_reviewMode`.
