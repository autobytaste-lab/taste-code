import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('renders TasteCode shell', (tester) async {
    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );

    expect(find.text('Update'), findsOneWidget);
    expect(
      find.textContaining(RegExp(
        r'^(How can I help you today\?|How are you today\?|What should I build with .+\?)$',
      )),
      findsOneWidget,
    );
    expect(find.text('Explore codebase'), findsOneWidget);
    expect(find.text('runtime offline'), findsNothing);
  });
}
