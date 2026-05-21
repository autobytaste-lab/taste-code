part of '../../main.dart';

ThemeData _tasteCodeIosTheme() {
  final scheme = ColorScheme.fromSeed(
    seedColor: _blue,
    brightness: Brightness.light,
    primary: const Color(0xff4c8eda),
    surface: _surface,
  );
  return ThemeData(
    useMaterial3: true,
    brightness: Brightness.light,
    colorScheme: scheme,
    scaffoldBackgroundColor: _appBackground,
    dividerColor: _line,
    fontFamily: 'Roboto',
    textTheme: ThemeData.light().textTheme.apply(
          bodyColor: _text,
          displayColor: _text,
          fontFamily: 'Roboto',
        ),
    iconTheme: const IconThemeData(color: _muted, size: 20),
    appBarTheme: const AppBarTheme(
      centerTitle: false,
      elevation: 0,
      scrolledUnderElevation: 0,
      backgroundColor: _appBackground,
      foregroundColor: _text,
      titleTextStyle: TextStyle(
        color: _text,
        fontSize: 18,
        fontWeight: FontWeight.w500,
      ),
    ),
    navigationBarTheme: NavigationBarThemeData(
      backgroundColor: _appBackground,
      indicatorColor: _softBlue,
      labelTextStyle: WidgetStateProperty.resolveWith(
        (states) => TextStyle(
          color: states.contains(WidgetState.selected) ? _text : _muted,
          fontSize: 11,
          fontWeight: FontWeight.w500,
        ),
      ),
    ),
    cardTheme: CardThemeData(
      color: _surface,
      elevation: 0,
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(18),
        side: const BorderSide(color: _line),
      ),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: const Color(0xfff8f8f8),
      hintStyle: const TextStyle(color: _muted),
      border: OutlineInputBorder(
        borderRadius: BorderRadius.circular(28),
        borderSide: BorderSide.none,
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(28),
        borderSide: BorderSide.none,
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(28),
        borderSide: BorderSide.none,
      ),
    ),
  );
}
