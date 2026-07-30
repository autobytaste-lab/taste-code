import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/tastecode_ui.dart';

part 'settings_modal_appearance_test.g.dart';

void main() {
  test('light palette uses Codex-style neutral colors', () {
    expect(tasteCodeLightPalette.brightness, Brightness.light);
    expect(tasteCodeLightPalette.appBackground, const Color(0xfff7f7f4));
    expect(tasteCodeLightPalette.surface, const Color(0xffffffff));
    expect(tasteCodeLightPalette.sidebarBackground, const Color(0xfff3f3f0));
    expect(tasteCodeLightPalette.userPromptBackground, const Color(0xffececea));
    expect(
        tasteCodeLightPalette.conversationBackground, const Color(0xfffcfcfa));
    expect(tasteCodeLightPalette.text, const Color(0xff0d0d0d));
    expect(tasteCodeLightPalette.conversationText, const Color(0xff0d0d0d));
    expect(tasteCodeLightPalette.muted, const Color(0xff5f6368));
    expect(tasteCodeLightPalette.line, const Color(0xffdeded9));
    expect(tasteCodeLightPalette.toolRunningText, const Color(0xff8a8f98));
    expect(tasteCodeLightPalette.toolDoneText, const Color(0xff8a8f98));
    expect(tasteCodeLightPalette.blue, const Color(0xff2563eb));
    expect(tasteCodeLightPalette.green, const Color(0xff10a37f));
  });

  test('light adaptive selected colors are subtle neutral grays', () {
    expect(tasteCodeLightPalette.selectedFill, const Color(0xffececea));
    expect(tasteCodeLightPalette.selectedBorder, const Color(0xffd7d7d2));
    expect(tasteCodeLightPalette.subtleFill, const Color(0xfff7f7f4));
  });

  test('light header brand background is neutral gray', () {
    expect(
        tasteCodeLightPalette.headerBrandBackground, const Color(0xfff1f1ee));
    expect(tasteCodeDarkPanelsPalette.headerBrandBackground,
        tasteCodeDarkPanelsPalette.yellow);
  });

  test('light adaptive right-panel tab colors use readable light chrome', () {
    expect(
        tasteCodeLightPalette.rightPanelTabForeground, const Color(0xff5f6368));
    expect(tasteCodeLightPalette.rightPanelTabSelectedForeground,
        const Color(0xff0d0d0d));
    expect(tasteCodeLightPalette.rightPanelTabSelectedFill,
        const Color(0xffececea));
  });

  test('dark adaptive right-panel tab colors keep existing dark chrome', () {
    expect(tasteCodeDarkPanelsPalette.rightPanelTabForeground,
        tasteCodeDarkPanelsPalette.muted);
    expect(tasteCodeDarkPanelsPalette.rightPanelTabSelectedForeground,
        tasteCodeDarkPanelsPalette.text);
    expect(tasteCodeDarkPanelsPalette.rightPanelTabSelectedFill,
        const Color(0xff242426));
  });

  test('light theme applies neutral text and icon defaults', () {
    final theme = tasteCodeTheme(tasteCodeLightPalette);

    expect(theme.colorScheme.primary, const Color(0xff0d0d0d));
    expect(theme.textTheme.bodyMedium?.color, const Color(0xff0d0d0d));
    expect(theme.textTheme.titleLarge?.color, const Color(0xff0d0d0d));
    expect(theme.iconTheme.color, const Color(0xff5f6368));
    expect(theme.textButtonTheme.style?.foregroundColor?.resolve({}),
        const Color(0xff0d0d0d));
    expect(theme.filledButtonTheme.style?.backgroundColor?.resolve({}),
        const Color(0xff0d0d0d));
    expect(theme.outlinedButtonTheme.style?.foregroundColor?.resolve({}),
        const Color(0xff0d0d0d));
  });

  test('app text theme keeps baseline while diff stays compact', () {
    final theme = tasteCodeTheme(tasteCodeLightPalette);

    expect(theme.textTheme.titleMedium?.fontSize, 14);
    expect(theme.textTheme.titleSmall?.fontSize, 14);
    expect(theme.textTheme.bodyMedium?.fontSize, 14);
    expect(theme.textTheme.bodySmall?.fontSize, 14);
    expect(theme.textTheme.labelSmall?.fontSize, 14);
    expect(tcRightPanelBaseFontSize, 14);
    expect(tcReviewDiffFontSize, 12);
  });

  testWidgets('settings modal inherits the configured light appearance',
      (tester) async {
    await pumpSettingsModalAppearanceHarness(
      tester,
      palette: tasteCodeLightPalette,
    );

    final material = tester.widget<Material>(
      find
          .descendant(
            of: find.byType(Dialog),
            matching: find.byType(Material),
          )
          .first,
    );
    final context = tester.element(find.text('Appearance check'));

    expect(TasteCodePaletteScope.of(context), same(tasteCodeLightPalette));
    expect(Theme.of(context).brightness, Brightness.light);
    expect(material.color, Colors.transparent);
    expect(find.text('Matches the active user appearance.'), findsOneWidget);
  });

  testWidgets('settings modal inherits the configured dark-panel appearance',
      (tester) async {
    await pumpSettingsModalAppearanceHarness(
      tester,
      palette: tasteCodeDarkPanelsPalette,
    );

    final context = tester.element(find.text('Appearance check'));

    expect(TasteCodePaletteScope.of(context), same(tasteCodeDarkPanelsPalette));
    expect(Theme.of(context).brightness, Brightness.dark);
  });

  test('dark panel palette remains on the existing dark colors', () {
    expect(tasteCodeDarkPanelsPalette.brightness, Brightness.dark);
    expect(tasteCodeDarkPanelsPalette.text, const Color(0xffe8eaf0));
    expect(
        tasteCodeDarkPanelsPalette.conversationText, const Color(0xffd6dce7));
    expect(tasteCodeDarkPanelsPalette.muted, const Color(0xff9ba1b0));
    expect(
        tasteCodeDarkPanelsPalette.selectedFill,
        Color.alphaBlend(
            tasteCodeDarkPanelsPalette.yellow.withValues(alpha: 0.12),
            tasteCodeDarkPanelsPalette.softGrey));
  });
}
