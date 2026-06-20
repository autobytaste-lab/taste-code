part of '../../main.dart';

class TasteCodeIosApp extends StatelessWidget {
  const TasteCodeIosApp({
    super.key,
    required this.api,
    this.initiallyPaired = false,
  });

  final TasteCodeApi api;
  final bool initiallyPaired;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      debugShowCheckedModeBanner: false,
      title: 'TasteCode',
      theme: _tasteCodeIosTheme(),
      home: TasteCodeIosHome(api: api, initiallyPaired: initiallyPaired),
    );
  }
}
