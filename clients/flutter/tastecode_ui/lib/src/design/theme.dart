// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'package:flutter/material.dart';

import 'tokens.dart';

// ──────────────────────────────────────────────────────────────────────────────
// Mac Artisan Theme — macOS Dark Aesthetic
// • SF Pro typography (Apple's system font)
// • Refined elevation via subtle shadows
// • Rounded corners matching macOS UI conventions (8–12px)
// • Vibrancy-aware color scheme
// ──────────────────────────────────────────────────────────────────────────────

ThemeData tasteCodeTheme([TasteCodePalette palette = tasteCodeLightPalette]) {
  final baseTextTheme = palette.brightness == Brightness.dark
      ? ThemeData.dark().textTheme
      : ThemeData.light().textTheme;
  return ThemeData(
    useMaterial3: true,
    brightness: palette.brightness,
    colorScheme: ColorScheme.fromSeed(
      seedColor: palette.darkPanels ? palette.yellow : palette.blue,
      brightness: palette.brightness,
      primary: palette.darkPanels ? palette.yellow : palette.blue,
      secondary: palette.blue,
      surface: palette.surface,
      onSurface: palette.text,
      outline: palette.line,
    ),
    scaffoldBackgroundColor: palette.appBackground,
    dividerColor: palette.lineSubtle,
    fontFamily: palette.fontFamily,
    textTheme: tasteCodeTextTheme(baseTextTheme, palette),
    iconTheme: IconThemeData(
      color: palette.muted,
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
        backgroundColor: palette.darkPanels ? palette.yellow : palette.blue,
        foregroundColor: palette.darkPanels
            ? palette.appBackground
            : const Color(0xfffbfaf6),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
        textStyle: const TextStyle(fontWeight: tcAppFontWeight),
        elevation: 0,
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        foregroundColor: palette.text,
        side: BorderSide(color: palette.line, width: 0.5),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
        textStyle: const TextStyle(fontWeight: tcAppFontWeight),
      ),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: palette.inputBackground,
      border: OutlineInputBorder(
        borderRadius: BorderRadius.circular(8),
        borderSide: BorderSide(color: palette.line, width: 0.5),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(8),
        borderSide: BorderSide(color: palette.lineSubtle, width: 0.5),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(8),
        borderSide: BorderSide(color: palette.blue, width: 0.8),
      ),
      contentPadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: palette.surface,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(12),
      ),
      elevation: 8,
      shadowColor: Colors.black.withValues(alpha: 0.25),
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
    titleMedium: regular(colored.titleMedium, 14),
    titleSmall: regular(colored.titleSmall, 14),
    bodyLarge: regular(colored.bodyLarge, 14),
    bodyMedium: regular(colored.bodyMedium, 14),
    bodySmall: regular(colored.bodySmall, 14),
    labelLarge: regular(colored.labelLarge, 14),
    labelMedium: regular(colored.labelMedium, 14),
    labelSmall: regular(colored.labelSmall, 14),
  );
}
