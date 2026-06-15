import 'package:flutter/material.dart';

import 'tokens.dart';

ThemeData tasteCodeTheme([TasteCodePalette palette = tasteCodeLightPalette]) {
  final baseTextTheme = palette.brightness == Brightness.dark
      ? ThemeData.dark().textTheme
      : ThemeData.light().textTheme;
  return ThemeData(
    useMaterial3: true,
    brightness: palette.brightness,
    colorScheme: ColorScheme.fromSeed(
      seedColor: palette.darkPanels ? palette.yellow : palette.green,
      brightness: palette.brightness,
      primary: palette.darkPanels ? palette.yellow : palette.green,
      secondary: palette.blue,
      surface: palette.surface,
      onSurface: palette.text,
      outline: palette.line,
    ),
    scaffoldBackgroundColor: palette.appBackground,
    dividerColor: palette.line,
    fontFamily: palette.fontFamily,
    textTheme: tasteCodeTextTheme(baseTextTheme, palette),
    iconTheme: IconThemeData(
      color: palette.darkPanels ? palette.muted : const Color(0xff4f5f4f),
      size: 19,
      weight: 200,
    ),
    extensions: [TasteCodeLegacyTokenTheme(palette: palette)],
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        foregroundColor: palette.text,
        textStyle: const TextStyle(fontWeight: tcAppFontWeight),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        backgroundColor: palette.darkPanels ? palette.yellow : palette.green,
        foregroundColor:
            palette.darkPanels ? palette.appBackground : Colors.white,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(999)),
        textStyle: const TextStyle(fontWeight: tcAppFontWeight),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        foregroundColor: palette.text,
        side: BorderSide(color: palette.line),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(999)),
        textStyle: const TextStyle(fontWeight: tcAppFontWeight),
      ),
    ),
  );
}

TextTheme tasteCodeTextTheme(
  TextTheme base, [
  TasteCodePalette palette = tasteCodeLightPalette,
]) {
  final colored =
      base.apply(bodyColor: palette.text, displayColor: palette.text);
  TextStyle? regular(TextStyle? style, double size) {
    return style?.copyWith(fontWeight: tcAppFontWeight, fontSize: size);
  }

  return colored.copyWith(
    displayLarge: regular(colored.displayLarge, 14),
    displayMedium: regular(colored.displayMedium, 14),
    displaySmall: regular(colored.displaySmall, 14),
    headlineLarge: regular(colored.headlineLarge, 14),
    headlineMedium: regular(colored.headlineMedium, 14),
    headlineSmall: regular(colored.headlineSmall, 14),
    titleLarge: regular(colored.titleLarge, 14),
    titleMedium: regular(colored.titleMedium, 13),
    titleSmall: regular(colored.titleSmall, 12),
    bodyLarge: regular(colored.bodyLarge, 14),
    bodyMedium: regular(colored.bodyMedium, 13),
    bodySmall: regular(colored.bodySmall, 12),
    labelLarge: regular(colored.labelLarge, 12),
    labelMedium: regular(colored.labelMedium, 12),
    labelSmall: regular(colored.labelSmall, 11),
  );
}
