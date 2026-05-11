part of '../../main.dart';

ThemeData _tasteCodeTheme() {
  return ThemeData(
    useMaterial3: true,
    brightness: Brightness.dark,
    colorScheme: ColorScheme.fromSeed(
      seedColor: _yellow,
      brightness: Brightness.dark,
      primary: _yellow,
      surface: _surface,
    ),
    scaffoldBackgroundColor: _appBackground,
    dividerColor: _line,
    fontFamily: 'monospace',
    textTheme: _tasteCodeTextTheme(ThemeData.dark().textTheme),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        textStyle: const TextStyle(fontWeight: _appFontWeight),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        textStyle: const TextStyle(fontWeight: _appFontWeight),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        textStyle: const TextStyle(fontWeight: _appFontWeight),
      ),
    ),
  );
}

TextTheme _tasteCodeTextTheme(TextTheme base) {
  final colored = base.apply(bodyColor: _text, displayColor: _text);
  TextStyle? regular(TextStyle? style, double size) {
    return style?.copyWith(fontWeight: _appFontWeight, fontSize: size);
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
