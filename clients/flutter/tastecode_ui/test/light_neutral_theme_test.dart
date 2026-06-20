import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/tastecode_ui.dart';

void main() {
  test('light palette uses Open WebUI-style neutral text colors', () {
    expect(tasteCodeLightPalette.brightness, Brightness.light);
    expect(tasteCodeLightPalette.appBackground, const Color(0xffffffff));
    expect(tasteCodeLightPalette.surface, const Color(0xffffffff));
    expect(tasteCodeLightPalette.sidebarBackground, const Color(0xfff9f9f9));
    expect(tasteCodeLightPalette.userPromptBackground, const Color(0xfff4f4f5));
    expect(
        tasteCodeLightPalette.conversationBackground, const Color(0xffffffff));
    expect(tasteCodeLightPalette.text, const Color(0xff111827));
    expect(tasteCodeLightPalette.conversationText, const Color(0xff111827));
    expect(tasteCodeLightPalette.muted, const Color(0xff6b7280));
    expect(tasteCodeLightPalette.line, const Color(0xffe5e7eb));
    expect(tasteCodeLightPalette.toolRunningText, const Color(0xff6b7280));
    expect(tasteCodeLightPalette.toolDoneText, const Color(0xff6b7280));
  });

  test('light adaptive selected colors are subtle neutral grays', () {
    expect(tasteCodeLightPalette.selectedFill, const Color(0xfff4f4f5));
    expect(tasteCodeLightPalette.selectedBorder, const Color(0xffe5e7eb));
    expect(tasteCodeLightPalette.subtleFill, const Color(0xfff9fafb));
  });

  test('light header brand background is neutral gray', () {
    expect(
        tasteCodeLightPalette.headerBrandBackground, const Color(0xfff4f4f5));
    expect(tasteCodeDarkPanelsPalette.headerBrandBackground,
        tasteCodeDarkPanelsPalette.yellow);
  });

  test('light adaptive right-panel tab colors use readable light chrome', () {
    expect(
        tasteCodeLightPalette.rightPanelTabForeground, const Color(0xff6b7280));
    expect(tasteCodeLightPalette.rightPanelTabSelectedForeground,
        const Color(0xff111827));
    expect(tasteCodeLightPalette.rightPanelTabSelectedFill,
        const Color(0xfff4f4f5));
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

    expect(theme.textTheme.bodyMedium?.color, const Color(0xff111827));
    expect(theme.textTheme.titleLarge?.color, const Color(0xff111827));
    expect(theme.iconTheme.color, const Color(0xff6b7280));
    expect(theme.textButtonTheme.style?.foregroundColor?.resolve({}),
        const Color(0xff111827));
    expect(theme.outlinedButtonTheme.style?.foregroundColor?.resolve({}),
        const Color(0xff111827));
  });

  test('dark panel palette remains on the existing dark colors', () {
    expect(tasteCodeDarkPanelsPalette.brightness, Brightness.dark);
    expect(tasteCodeDarkPanelsPalette.text, const Color(0xfff2f4f8));
    expect(
        tasteCodeDarkPanelsPalette.conversationText, const Color(0xffd6dce7));
    expect(tasteCodeDarkPanelsPalette.muted, const Color(0xffa8b0c0));
    expect(
        tasteCodeDarkPanelsPalette.selectedFill,
        Color.alphaBlend(
            tasteCodeDarkPanelsPalette.yellow.withValues(alpha: 0.12),
            tasteCodeDarkPanelsPalette.softGrey));
  });
}
