part of '../tastecode_ui.dart';

class TasteCodeApp extends StatelessWidget {
  const TasteCodeApp({super.key, required this.api});

  final TasteCodeApi api;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      debugShowCheckedModeBanner: false,
      title: 'TasteCode',
      theme: tasteCodeTheme(),
      home: TasteCodeHome(api: api),
    );
  }
}
