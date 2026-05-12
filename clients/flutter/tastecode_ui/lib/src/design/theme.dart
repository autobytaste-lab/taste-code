import 'package:flutter/material.dart';

import 'tokens.dart';

ThemeData tasteCodeTheme() {
  return ThemeData(
    useMaterial3: true,
    brightness: Brightness.dark,
    colorScheme: ColorScheme.fromSeed(
      seedColor: tcYellow,
      brightness: Brightness.dark,
      primary: tcYellow,
      surface: tcSurface,
    ),
    scaffoldBackgroundColor: tcAppBackground,
    dividerColor: tcLine,
    fontFamily: 'monospace',
    textTheme: tasteCodeTextTheme(ThemeData.dark().textTheme),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        textStyle: const TextStyle(fontWeight: tcAppFontWeight),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        textStyle: const TextStyle(fontWeight: tcAppFontWeight),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        textStyle: const TextStyle(fontWeight: tcAppFontWeight),
      ),
    ),
  );
}

TextTheme tasteCodeTextTheme(TextTheme base) {
  final colored = base.apply(bodyColor: tcText, displayColor: tcText);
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
