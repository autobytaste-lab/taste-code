part of 'light_neutral_theme_test.dart';

Future<void> pumpSettingsModalAppearanceHarness(
  WidgetTester tester, {
  required TasteCodePalette palette,
}) async {
  await tester.pumpWidget(
    TasteCodePaletteScope(
      palette: palette,
      child: MaterialApp(
        theme: tasteCodeTheme(palette),
        home: Builder(
          builder: (context) => Center(
            child: TextButton(
              onPressed: () {
                showDialog<void>(
                  context: context,
                  builder: (context) => settingsDialogStyleForTesting(
                    child: settingsModalScaffoldForTesting(
                      title: 'Appearance check',
                      subtitle: 'Matches the active user appearance.',
                      actions: [
                        TextButton(
                          onPressed: () => Navigator.of(context).pop(),
                          child: const Text('Close'),
                        ),
                      ],
                      child: const Text('Dialog body'),
                    ),
                  ),
                );
              },
              child: const Text('Open settings'),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.tap(find.text('Open settings'));
  await tester.pumpAndSettle();
}
