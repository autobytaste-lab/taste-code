# TasteCode UI Light Neutral Colors Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the whole `tastecode_ui` light theme use a restrained neutral black/gray hierarchy while keeping semantic colors only for meaningful state.

**Architecture:** Start with shared light palette tokens and adaptive helpers, then migrate decorative component color usage to those shared roles. Keep dark panel mode branches unchanged, and use tests for palette/theme guarantees plus targeted grep checks for remaining decorative light-mode accents.

**Tech Stack:** Flutter, Dart, Material 3 `ThemeData`, `flutter_test`, `flutter_markdown_plus`.

---

## File structure

- Modify: `clients/flutter/tastecode_ui/lib/src/design/tokens.dart`
  - Owns light/dark palette constants and adaptive helper colors. Add the neutral light hierarchy here.
- Modify: `clients/flutter/tastecode_ui/lib/src/design/theme.dart`
  - Owns `ThemeData` construction. Keep text theme and icon theme using palette roles.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
  - Largest source of decorative direct accent usage in composer, slash command popup, workflow/skill chips, selected controls, and drop-active borders.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
  - Ensure markdown body/link/code styling remains neutral in light mode.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_header.dart`
  - Replace decorative light-mode header accent usage; keep online/offline semantic color.
- Modify as needed after grep review: files under `clients/flutter/tastecode_ui/lib/src/components/`
  - `conversation_activity.dart`, `conversation_artifacts.dart`, `conversation_ask.dart`, `conversation_message.dart`, `conversation_tool_assets.dart`, `conversation_tool_details.dart`, `conversation_workforce.dart`, `mcp_marketplace_beginner_view.dart`, `mcp_marketplace_connect_dialog.dart`, `mcp_provider_widgets.dart`, `plugin_marketplace_page.dart`, `plugin_marketplace_widgets.dart`, `plugin_sidebar_panel.dart`, `provider_settings_panel.dart`, `review_panel.dart`, `right_sidebar.dart`, `server_control.dart`, `sidebar_controls.dart`, `sidebar_history.dart`, `sidebar_projects.dart`, `sidebar_settings.dart`, `skill_badges.dart`, `skills_manager_page.dart`, `AutoByTaste_panel.dart`, `terminal_panel.dart`.
- Create: `clients/flutter/tastecode_ui/test/light_neutral_theme_test.dart`
  - Tests light palette/theme values and adaptive selected colors without screenshots.
- Reference spec: `docs/AutoByTaste/specs/2026-05-21-tastecode-ui-light-neutral-colors-design.md`

---

### Task 1: Add light neutral palette/theme tests

**Files:**
- Create: `clients/flutter/tastecode_ui/test/light_neutral_theme_test.dart`
- Read: `clients/flutter/tastecode_ui/lib/src/design/tokens.dart`
- Read: `clients/flutter/tastecode_ui/lib/src/design/theme.dart`

- [ ] **Step 1: Create failing palette/theme tests**

Create `clients/flutter/tastecode_ui/test/light_neutral_theme_test.dart` with this content:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/tastecode_ui.dart';

void main() {
  test('light palette uses neutral focused and secondary text colors', () {
    expect(tasteCodeLightPalette.brightness, Brightness.light);
    expect(tasteCodeLightPalette.text, const Color(0xff111111));
    expect(tasteCodeLightPalette.conversationText, const Color(0xff111111));
    expect(tasteCodeLightPalette.muted, const Color(0xff4b5563));
    expect(tasteCodeLightPalette.toolRunningText, const Color(0xff6b7280));
    expect(tasteCodeLightPalette.toolDoneText, const Color(0xff6b7280));
  });

  test('light adaptive selected colors are neutral rather than blue tinted', () {
    expect(tasteCodeLightPalette.selectedFill, const Color(0xffe7ebf0));
    expect(tasteCodeLightPalette.selectedBorder, const Color(0xffc4cbd4));
    expect(tasteCodeLightPalette.subtleFill, const Color(0xfff3f5f8));
  });

  test('light theme applies neutral text and icon defaults', () {
    final theme = tasteCodeTheme(tasteCodeLightPalette);

    expect(theme.textTheme.bodyMedium?.color, const Color(0xff111111));
    expect(theme.textTheme.titleLarge?.color, const Color(0xff111111));
    expect(theme.iconTheme.color, const Color(0xff4b5563));
    expect(theme.textButtonTheme.style?.foregroundColor?.resolve({}),
        const Color(0xff111111));
    expect(theme.outlinedButtonTheme.style?.foregroundColor?.resolve({}),
        const Color(0xff111111));
  });

  test('dark panel palette remains on the existing dark colors', () {
    expect(tasteCodeDarkPanelsPalette.brightness, Brightness.dark);
    expect(tasteCodeDarkPanelsPalette.text, const Color(0xfff2f4f8));
    expect(tasteCodeDarkPanelsPalette.conversationText, const Color(0xffd6dce7));
    expect(tasteCodeDarkPanelsPalette.muted, const Color(0xffa8b0c0));
    expect(tasteCodeDarkPanelsPalette.selectedFill,
        Color.alphaBlend(const Color(0x1ff0d35a), const Color(0xff242b3a)));
  });
}
```

- [ ] **Step 2: Run the new test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/light_neutral_theme_test.dart
```

Expected: FAIL. At least the light `text`, `muted`, `toolRunningText`, `selectedFill`, `selectedBorder`, and `subtleFill` expectations should fail because the current light palette still uses `#333333`, blue-tinted selected colors, and old grays.

- [ ] **Step 3: Commit the failing test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/test/light_neutral_theme_test.dart
git commit -m "test: cover light neutral theme tokens"
```

Expected: commit created with only the new test file.

---

### Task 2: Update shared light palette tokens and adaptive helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/design/tokens.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/design/theme.dart`
- Test: `clients/flutter/tastecode_ui/test/light_neutral_theme_test.dart`

- [ ] **Step 1: Update light constants in `tokens.dart`**

In `clients/flutter/tastecode_ui/lib/src/design/tokens.dart`, replace the existing light constants block with these values:

```dart
const tcLightBlue = Color(0xff2563eb);
const tcLightAppBackground = Color(0xfff5f6f8);
const tcLightSurface = Color(0xfaffffff);
const tcLightConversationBackground = Color(0xfff8f9fb);
const tcLightSidebarBackground = Color(0xffeef1f4);
const tcLightLine = Color(0xffd4d9df);
const tcLightText = Color(0xff111111);
const tcLightConversationText = Color(0xff111111);
const tcLightMuted = Color(0xff4b5563);
const tcLightToolText = Color(0xff6b7280);
const tcLightSoftGrey = Color(0xffe7ebf0);
const tcLightSoftBlue = Color(0x00000000);
const tcLightGreen = Color(0xff0f9f6e);
const tcLightRed = Color(0xffdc4661);
const tcLightYellow = Color(0xffb7791f);
```

Keep `tcLightBlue`, `tcLightGreen`, `tcLightRed`, and `tcLightYellow` because semantic states still need them. The cleanup comes from not using them for decorative light-mode selected/focus states.

- [ ] **Step 2: Update adaptive helpers in `tokens.dart`**

Replace the current `TasteCodeAdaptiveColors` extension body with this exact implementation:

```dart
extension TasteCodeAdaptiveColors on TasteCodePalette {
  Color get panel => surface;
  Color get panelSoft => softGrey;
  Color get subtleFill =>
      darkPanels ? const Color(0x0f0b0e14) : const Color(0xfff3f5f8);
  Color get elevatedPanel => darkPanels ? tcSurface : const Color(0xffffffff);
  Color get selectedFill => darkPanels
      ? Color.alphaBlend(yellow.withValues(alpha: 0.12), softGrey)
      : const Color(0xffe7ebf0);
  Color get selectedBorder => darkPanels
      ? yellow.withValues(alpha: 0.34)
      : const Color(0xffc4cbd4);
  Color get shadow => darkPanels
      ? Colors.black.withValues(alpha: 0.40)
      : const Color(0x1f111111);
  Color get inverseText => darkPanels ? tcAppBackground : Colors.white;

  Color get neutralActive => darkPanels ? text : const Color(0xff111111);
  Color get neutralSecondary => darkPanels ? muted : const Color(0xff4b5563);
  Color get neutralTertiary =>
      darkPanels ? toolDoneText : const Color(0xff6b7280);
  Color get neutralSelectedFill => selectedFill;
  Color get neutralSelectedBorder => selectedBorder;
}
```

These added neutral getters are small aliases for component migration. They avoid adding a large new theme API while making intent clear in component code.

- [ ] **Step 3: Keep `theme.dart` palette-driven**

Open `clients/flutter/tastecode_ui/lib/src/design/theme.dart` and verify the following lines still use palette roles:

```dart
textTheme: tasteCodeTextTheme(baseTextTheme, palette),
iconTheme: IconThemeData(color: palette.muted, size: 19, weight: 200),
```

Do not change dark palette behavior. If `filledButtonTheme` still sets light foreground to `palette.text`, leave it as-is:

```dart
foregroundColor:
    palette.darkPanels ? palette.appBackground : palette.text,
```

- [ ] **Step 4: Run the focused test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/light_neutral_theme_test.dart
```

Expected: PASS.

- [ ] **Step 5: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new errors.

- [ ] **Step 6: Commit palette changes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/design/tokens.dart clients/flutter/tastecode_ui/lib/src/design/theme.dart clients/flutter/tastecode_ui/test/light_neutral_theme_test.dart
git commit -m "feat: define light neutral theme palette"
```

Expected: commit created with palette/helper updates and the now-passing test.

---

### Task 3: Neutralize composer decorative light-mode colors

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
- Test: `clients/flutter/tastecode_ui/test/light_neutral_theme_test.dart`

- [ ] **Step 1: Replace the composer-specific light text constant**

In `clients/flutter/tastecode_ui/lib/src/components/composer.dart`, delete this constant:

```dart
const _tcLightComposerPlainText = Color(0xff343a46);
```

Then replace both uses of `_tcLightComposerPlainText` around the composer input with palette roles:

```dart
final plainTextColor = palette.darkPanels ? palette.text : palette.neutralActive;
```

and:

```dart
color: palette.darkPanels
    ? palette.muted
    : palette.neutralTertiary,
```

For the mode/status display near the bottom of the file, replace:

```dart
final plainColor = lightMode ? _tcLightComposerPlainText : valueColor;
final mutedColor = lightMode
    ? _tcLightComposerPlainText.withValues(alpha: 0.68)
    : palette.muted;
```

with:

```dart
final plainColor = lightMode ? palette.neutralActive : valueColor;
final mutedColor = lightMode ? palette.neutralSecondary : palette.muted;
```

- [ ] **Step 2: Neutralize `_tcNeoKeyDecoration` selected states**

Replace the current `_tcNeoKeyDecoration` implementation with:

```dart
BoxDecoration _tcNeoKeyDecoration({
  bool selected = false,
  Color? selectedColor,
  BoxShape shape = BoxShape.circle,
  double radius = 999,
}) {
  final borderColor = selected ? const Color(0xffc4cbd4) : const Color(0xd8ffffff);
  return BoxDecoration(
    color: selected ? const Color(0xffe7ebf0) : tcLightSoftGrey,
    shape: shape,
    borderRadius:
        shape == BoxShape.rectangle ? BorderRadius.circular(radius) : null,
    border: Border.all(color: borderColor),
    boxShadow: _tcRaisedSoftShadows(blur: 12, offset: const Offset(4, 5)),
  );
}
```

This intentionally ignores `selectedColor` for light-mode neo keys because selected state is not semantic color.

- [ ] **Step 3: Replace slash command popup decorative yellow/blue**

In `_SlashCommandGuidePopup` in `composer.dart`, make these exact local changes:

Replace:

```dart
const Icon(Icons.keyboard_command_key, size: 15, color: tcYellow),
```

with:

```dart
Icon(Icons.keyboard_command_key, size: 15, color: context.tcPalette.text),
```

Replace the command row icon decoration block:

```dart
decoration: BoxDecoration(
  color: const Color(0x15f0d35a),
  borderRadius: BorderRadius.circular(8),
  border: Border.all(color: const Color(0x33f0d35a)),
),
child: Icon(entry.icon, size: 14, color: tcYellow),
```

with:

```dart
decoration: BoxDecoration(
  color: context.tcPalette.selectedFill,
  borderRadius: BorderRadius.circular(8),
  border: Border.all(color: context.tcPalette.selectedBorder),
),
child: Icon(entry.icon, size: 14, color: context.tcPalette.text),
```

Replace the example text style:

```dart
style: const TextStyle(
  color: tcBlue,
  fontSize: 11,
  fontWeight: tcAppFontWeight,
),
```

with:

```dart
style: TextStyle(
  color: context.tcPalette.muted,
  fontSize: 11,
  fontWeight: tcAppFontWeight,
  decoration: TextDecoration.underline,
  decorationColor: context.tcPalette.muted,
),
```

- [ ] **Step 4: Neutralize drag/drop active borders**

In `_ComposerCard.build`, replace:

```dart
final composerBorder = dropActive ? palette.yellow : palette.line;
```

with:

```dart
final composerBorder = dropActive ? palette.selectedBorder : palette.line;
```

Replace both occurrences of:

```dart
color: dropActive
    ? palette.blue.withValues(alpha: 0.7)
    : palette.line,
```

with:

```dart
color: dropActive ? palette.selectedBorder : palette.line,
```

- [ ] **Step 5: Replace decorative selected/action icons in composer with neutral roles**

Use targeted replacements for decorative selected states only. Do not change token meter colors or semantic warning/error/success colors.

Run this search before editing:

```bash
cd /Users/dev/autobytaste/taste-code
rg -n "tcYellow|tcBlue|palette\.yellow|palette\.blue|tcLightMuted" clients/flutter/tastecode_ui/lib/src/components/composer.dart
```

For decorative UI icons and selected controls, use these replacements:

```dart
color: selected ? tcYellow : tcMuted
```

becomes:

```dart
color: selected ? context.tcPalette.text : context.tcPalette.muted
```

```dart
color: ready ? tcYellow : tcMuted
```

becomes:

```dart
color: ready ? context.tcPalette.text : context.tcPalette.muted
```

```dart
const Icon(Icons.route_outlined, color: tcYellow)
```

becomes:

```dart
Icon(Icons.route_outlined, color: context.tcPalette.text)
```

```dart
const Icon(Icons.route_outlined, size: 18, color: tcYellow)
```

becomes:

```dart
Icon(Icons.route_outlined, size: 18, color: context.tcPalette.text)
```

```dart
Icon(icon, color: tcYellow, size: 20)
```

becomes:

```dart
Icon(icon, color: context.tcPalette.text, size: 20)
```

```dart
const Icon(Icons.edit_note_outlined, size: 18, color: tcYellow)
```

becomes:

```dart
Icon(Icons.edit_note_outlined, size: 18, color: context.tcPalette.text)
```

```dart
const Icon(Icons.auto_awesome_outlined, size: 15, color: tcYellow)
```

becomes:

```dart
Icon(Icons.auto_awesome_outlined, size: 15, color: context.tcPalette.text)
```

```dart
const Icon(Icons.terminal, size: 15, color: tcYellow)
```

becomes:

```dart
Icon(Icons.terminal, size: 15, color: context.tcPalette.text)
```

```dart
Icon(action.icon, color: tcYellow, size: 18)
```

becomes:

```dart
Icon(action.icon, color: context.tcPalette.text, size: 18)
```

Keep this token-meter semantic code unchanged because it communicates capacity state:

```dart
final color = pct >= 0.9
    ? tcRed
    : pct >= 0.75
        ? tcYellow
        : tcGreen;
```

- [ ] **Step 6: Run analyzer and focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
flutter test test/light_neutral_theme_test.dart
```

Expected: both pass.

- [ ] **Step 7: Commit composer cleanup**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/composer.dart
git commit -m "feat: neutralize light composer colors"
```

Expected: commit created with only composer changes.

---

### Task 4: Neutralize markdown and conversation chrome

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_header.dart`
- Modify as needed: `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart`, `conversation_artifacts.dart`, `conversation_ask.dart`, `conversation_message.dart`, `conversation_tool_assets.dart`, `conversation_tool_details.dart`, `conversation_workforce.dart`
- Test: `clients/flutter/tastecode_ui/test/light_neutral_theme_test.dart`

- [ ] **Step 1: Confirm markdown text uses neutral palette roles**

In `conversation_markdown.dart`, keep this existing text color behavior:

```dart
final style = _baseStyle.copyWith(
  color: context.tcPalette.conversationText,
);
```

and:

```dart
final markdownTextColor = palette.conversationText;
```

If the markdown style sheet contains direct blue/yellow styling for links, code, or headings, replace it with neutral styling:

```dart
styleSheet: MarkdownStyleSheet.fromTheme(Theme.of(context)).copyWith(
  p: TextStyle(color: markdownTextColor, fontSize: tcAssistantBodyFontSize),
  a: TextStyle(
    color: palette.text,
    decoration: TextDecoration.underline,
    decorationColor: palette.muted,
  ),
  code: TextStyle(
    color: palette.text,
    backgroundColor: palette.selectedFill,
    fontFamily: 'monospace',
  ),
  blockquote: TextStyle(color: palette.muted),
)
```

Use the exact property names already present in the file when editing the existing `MarkdownStyleSheet`; do not introduce a second markdown widget.

- [ ] **Step 2: Neutralize decorative header accents**

In `conversation_header.dart`, replace decorative light-mode accent selection:

```dart
final accent = darkPanelsMode ? palette.yellow : palette.blue;
```

with:

```dart
final accent = darkPanelsMode ? palette.yellow : palette.text;
```

Replace:

```dart
final accent = palette.darkPanels ? palette.yellow : palette.blue;
```

with:

```dart
final accent = palette.darkPanels ? palette.yellow : palette.text;
```

Keep online/offline semantic status color unchanged:

```dart
final color = online ? palette.green : palette.red;
```

- [ ] **Step 3: Sweep conversation files for decorative accent usage**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
rg -n "tcBlue|tcYellow|tcLightBlue|tcLightMuted|palette\.blue|palette\.yellow" clients/flutter/tastecode_ui/lib/src/components/conversation_*.dart
```

For each non-semantic match in conversation files, use this mapping:

```dart
palette.blue
```

becomes:

```dart
palette.text
```

```dart
palette.yellow
```

becomes:

```dart
palette.text
```

```dart
tcBlue
```

becomes:

```dart
context.tcPalette.text
```

```dart
tcYellow
```

becomes:

```dart
context.tcPalette.text
```

Do not change matches that represent errors, warnings, online/offline, success/done, running/attention, diff additions/deletions, or test state. If a file does not have `context` in scope, introduce a local palette at the top of `build`:

```dart
final palette = context.tcPalette;
```

and use `palette.text` or `palette.muted`.

- [ ] **Step 4: Run analyzer and focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
flutter test test/light_neutral_theme_test.dart
```

Expected: both pass.

- [ ] **Step 5: Commit conversation cleanup**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart clients/flutter/tastecode_ui/lib/src/components/conversation_header.dart clients/flutter/tastecode_ui/lib/src/components/conversation_*.dart
git commit -m "feat: neutralize light conversation colors"
```

Expected: commit created with markdown/conversation component changes.

---

### Task 5: Sweep sidebars, panels, marketplace, settings, and review UI

**Files:**
- Modify as needed: `clients/flutter/tastecode_ui/lib/src/components/sidebar*.dart`
- Modify as needed: `clients/flutter/tastecode_ui/lib/src/components/right_sidebar.dart`
- Modify as needed: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
- Modify as needed: `clients/flutter/tastecode_ui/lib/src/components/plugin_*.dart`
- Modify as needed: `clients/flutter/tastecode_ui/lib/src/components/mcp_*.dart`
- Modify as needed: `clients/flutter/tastecode_ui/lib/src/components/skills_manager_page.dart`
- Modify as needed: `clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart`
- Modify as needed: `clients/flutter/tastecode_ui/lib/src/components/server_control.dart`
- Modify as needed: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`

- [ ] **Step 1: Generate the remaining decorative accent list**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
rg -n "tcBlue|tcYellow|tcLightBlue|tcLightMuted|palette\.blue|palette\.yellow|Colors\.(blue|amber|yellow|purple|cyan|pink|orange)" clients/flutter/tastecode_ui/lib/src/components clients/flutter/tastecode_ui/lib/src/app clients/flutter/tastecode_ui/lib/src/features
```

Expected: output lists remaining direct accent usages. Save the output in the terminal scrollback for review.

- [ ] **Step 2: Apply the light-mode neutral mapping**

For decorative usage only, apply this mapping:

```dart
palette.blue
```

becomes:

```dart
palette.text
```

```dart
palette.yellow
```

becomes:

```dart
palette.text
```

```dart
tcBlue
```

becomes one of:

```dart
context.tcPalette.text
```

or, if `palette` already exists:

```dart
palette.text
```

```dart
tcYellow
```

becomes one of:

```dart
context.tcPalette.text
```

or:

```dart
palette.text
```

```dart
tcLightMuted
```

becomes:

```dart
tasteCodeLightPalette.muted
```

only in non-widget code without `BuildContext`; otherwise use:

```dart
context.tcPalette.muted
```

For selected fills/borders in light mode, replace accent blends with:

```dart
palette.selectedFill
```

and:

```dart
palette.selectedBorder
```

When code already handles dark and light separately, use this pattern:

```dart
final activeColor = palette.darkPanels ? palette.yellow : palette.text;
final activeFill = palette.darkPanels
    ? Color.alphaBlend(palette.yellow.withValues(alpha: 0.12), palette.softGrey)
    : palette.selectedFill;
final activeBorder = palette.darkPanels
    ? palette.yellow.withValues(alpha: 0.34)
    : palette.selectedBorder;
```

- [ ] **Step 3: Preserve semantic colors deliberately**

Do not neutralize direct color usage when it matches one of these code meanings:

```dart
final color = online ? palette.green : palette.red;
```

```dart
final color = error ? palette.red : palette.green;
```

```dart
color: deleted ? palette.red : palette.green
```

```dart
color: warning ? palette.yellow : palette.text
```

```dart
color: running ? palette.yellow : palette.muted
```

For ambiguous matches, inspect the label/tooltip/variable. If the user sees the color because a process is running, warning, failed, successful, online, offline, added, or deleted, keep the semantic color.

- [ ] **Step 4: Re-run grep and review remaining matches**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
rg -n "tcBlue|tcYellow|tcLightBlue|tcLightMuted|palette\.blue|palette\.yellow|Colors\.(blue|amber|yellow|purple|cyan|pink|orange)" clients/flutter/tastecode_ui/lib/src/components clients/flutter/tastecode_ui/lib/src/app clients/flutter/tastecode_ui/lib/src/features
```

Expected: remaining matches are semantic states or dark-mode-only branches. For each remaining line, add an inline comment only if the semantic reason is not obvious from the variable name or nearby label. Use this comment format:

```dart
// Keep semantic color: warning/running state.
```

- [ ] **Step 5: Run analyzer and focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
flutter test test/light_neutral_theme_test.dart
```

Expected: both pass.

- [ ] **Step 6: Commit the app-wide sweep**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components clients/flutter/tastecode_ui/lib/src/app clients/flutter/tastecode_ui/lib/src/features
git commit -m "feat: neutralize light app component colors"
```

Expected: commit created with sidebars, panels, marketplace, settings, review, server, and app component color cleanup.

---

### Task 6: Final verification and acceptance evidence

**Files:**
- Read: `docs/AutoByTaste/specs/2026-05-21-tastecode-ui-light-neutral-colors-design.md`
- Verify: `clients/flutter/tastecode_ui/lib/src/design/tokens.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/components/`

- [ ] **Step 1: Run the full Flutter test suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: PASS. If unrelated pre-existing tests fail, capture the failing test names and error text before deciding whether they are related to color/theme changes.

- [ ] **Step 2: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new errors.

- [ ] **Step 3: Run final decorative accent audit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
rg -n "tcBlue|tcYellow|tcLightBlue|tcLightMuted|palette\.blue|palette\.yellow|Colors\.(blue|amber|yellow|purple|cyan|pink|orange)" clients/flutter/tastecode_ui/lib/src/components clients/flutter/tastecode_ui/lib/src/app clients/flutter/tastecode_ui/lib/src/features
```

Expected: any remaining matches are semantic or dark-mode-only. Review each remaining line against the semantic exceptions in the spec.

- [ ] **Step 4: Manual light-mode acceptance pass**

Launch the app:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter run -d macos
```

Inspect these areas in light mode:

```text
- Sidebar and project/history rows
- Conversation messages and markdown content
- Composer input, placeholder, quick actions, slash command popup, chips, send/stop/settings controls
- Conversation header and server status
- Right sidebar tabs and panels
- Provider/settings/plugin/skills/review panels
- Marketplace cards and MCP connect flows
```

Expected visual result:

```text
- Focused text/icons are soft dark black (#111111 or palette.text).
- Secondary/inactive text/icons are dark gray (#4b5563 or palette.muted).
- Placeholder/disabled/tertiary content is #6b7280 or palette.toolDoneText/toolRunningText.
- Selected states use neutral fills/borders rather than decorative blue/yellow.
- Red/green/yellow remain only for meaningful errors, success/online, warnings/running, diffs, tests, or status.
- Dark panel mode still looks like the previous dark design.
```

- [ ] **Step 5: Commit final verification notes if any code changed during fixes**

If Step 1 through Step 4 required additional code fixes, commit them:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui
git commit -m "fix: complete light neutral color audit"
```

If no code changed, do not create an empty commit.

- [ ] **Step 6: Report completion**

Report this summary:

```text
Implemented the light neutral color cleanup. Shared light palette now uses #111111, #4b5563, and #6b7280 for primary, secondary, and tertiary emphasis. Decorative light-mode blue/yellow usage was replaced by neutral palette roles, while semantic red/green/yellow status colors remain. Verified with flutter analyze, flutter test, focused theme tests, grep audit, and manual light-mode inspection.
```
