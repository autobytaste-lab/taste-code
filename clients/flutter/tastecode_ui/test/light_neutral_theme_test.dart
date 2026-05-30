import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/tastecode_ui.dart';

void main() {
  test('light palette uses neutral focused and secondary text colors', () {
    expect(tasteCodeLightPalette.brightness, Brightness.light);
    expect(tasteCodeLightPalette.appBackground, const Color(0xffffffff));
    expect(
        tasteCodeLightPalette.conversationBackground, const Color(0xffffffff));
    expect(tasteCodeLightPalette.text, const Color(0xff111111));
    expect(tasteCodeLightPalette.conversationText, const Color(0xff111111));
    expect(tasteCodeLightPalette.muted, const Color(0xff4b5563));
    expect(tasteCodeLightPalette.toolRunningText, const Color(0xff6b7280));
    expect(tasteCodeLightPalette.toolDoneText, const Color(0xff6b7280));
  });

  test('light adaptive selected colors are neutral rather than blue tinted',
      () {
    expect(tasteCodeLightPalette.selectedFill, const Color(0xffe7ebf0));
    expect(tasteCodeLightPalette.selectedBorder, const Color(0xffc4cbd4));
    expect(tasteCodeLightPalette.subtleFill, const Color(0xfff3f5f8));
  });

  test('light header brand background is neutral gray', () {
    expect(
        tasteCodeLightPalette.headerBrandBackground, const Color(0xffe7ebf0));
    expect(tasteCodeDarkPanelsPalette.headerBrandBackground,
        tasteCodeDarkPanelsPalette.yellow);
  });

  test('light adaptive right-panel tab colors use readable light chrome', () {
    expect(
        tasteCodeLightPalette.rightPanelTabForeground, const Color(0xff4b5563));
    expect(tasteCodeLightPalette.rightPanelTabSelectedForeground,
        const Color(0xff111111));
    expect(tasteCodeLightPalette.rightPanelTabSelectedFill,
        const Color(0xffe7ebf0));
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
