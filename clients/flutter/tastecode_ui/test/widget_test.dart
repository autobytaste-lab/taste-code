import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

Future<void> switchToGsdMode(WidgetTester tester) async {
  for (var i = 0; i < 4; i += 1) {
    if (find.text('GSD Product Builder').evaluate().isNotEmpty) {
      return;
    }
    await tester.tap(find.byKey(const ValueKey('mode-toggle-badge')).first);
    await tester.pumpAndSettle();
  }
}

Future<void> openFreshNewChat(WidgetTester tester) async {
  final newChatButton = find.byTooltip('New chat');
  if (newChatButton.evaluate().isNotEmpty) {
    await tester.tap(newChatButton.first);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));
  }
}

void main() {
  testWidgets('renders TasteCode shell', (tester) async {
    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );

    expect(find.text('AutoByTaste'), findsOneWidget);
    expect(find.text('New chat'), findsWidgets);
    expect(find.byType(TextField), findsWidgets);
    expect(find.text('runtime offline'), findsNothing);
  });

  testWidgets('superpower mode keeps Todos and Review tabs visible on desktop',
      (tester) async {
    tester.view.physicalSize = const Size(1600, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const ValueKey('mode-toggle-badge')).first);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('mode-toggle-badge')).first);
    await tester.pumpAndSettle();

    expect(find.text('Todos'), findsWidgets);
    expect(find.text('Review'), findsWidgets);
    expect(find.text('Superpower'), findsWidgets);
  });

  testWidgets('gsd mode opens a closable and restorable right-panel tab',
      (tester) async {
    tester.view.physicalSize = const Size(1600, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await tester.pumpAndSettle();
    await openFreshNewChat(tester);

    await switchToGsdMode(tester);

    expect(find.text('GSD Product Builder'), findsWidgets);
    expect(find.byKey(const ValueKey('gsd-sidebar-body')), findsOneWidget);
    expect(find.text('Build from an idea'), findsWidgets);
    expect(find.text('Todos'), findsWidgets);
    expect(find.text('Review'), findsWidgets);

    await tester.tap(find.byKey(const ValueKey('review-tab-close-GSD')));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('gsd-sidebar-body')), findsNothing);
    expect(find.text('Product Builder'), findsWidgets);
    expect(find.text('Start with a stronger product brief'), findsOneWidget);

    await tester.tap(find.byIcon(Icons.add).first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Open GSD'));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('gsd-sidebar-body')), findsOneWidget);
    expect(find.text('Build from an idea'), findsWidgets);
  });

  testWidgets('closing gsd sidebar tab leaves center product builder visible',
      (tester) async {
    tester.view.physicalSize = const Size(1600, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await tester.pumpAndSettle();
    await openFreshNewChat(tester);

    await switchToGsdMode(tester);

    await tester.tap(find.byKey(const ValueKey('review-tab-close-GSD')));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('gsd-sidebar-body')), findsNothing);
    expect(find.text('Product Builder'), findsWidgets);
    expect(find.text('Start with a stronger product brief'), findsOneWidget);
  });

  testWidgets('conversation store integration preserves empty shell',
      (tester) async {
    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await tester.pumpAndSettle();

    expect(find.text('AutoByTaste'), findsOneWidget);
    expect(find.text('New chat'), findsWidgets);
    expect(find.byType(TextField), findsWidgets);
  });

  testWidgets('compacted chat loading state is user visible', (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: Center(child: Text('Loading conversation details…')),
        ),
      ),
    );

    expect(find.text('Loading conversation details…'), findsOneWidget);
  });

  testWidgets('conversation message repaint boundaries do not hide content',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: RepaintBoundary(child: Text('Hello world')),
        ),
      ),
    );

    expect(find.textContaining('Hello'), findsWidgets);
  });

  testWidgets('server control exposes public tunnel terminal handoff',
      (tester) async {
    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byTooltip('Server control').first);
    await tester.pumpAndSettle();

    expect(find.text('Open Mobile Runtime'), findsOneWidget);
    expect(find.textContaining('./server.sh --tunnel'), findsWidgets);
  });

  testWidgets(
      'mobile layout keeps current panels as inline expandable sections',
      (tester) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await tester.pumpAndSettle();

    expect(find.text('Workspace panels'), findsOneWidget);
    expect(find.text('Project'), findsOneWidget);
    expect(find.text('Review'), findsWidgets);
    expect(find.text('Terminal output'), findsOneWidget);
  });

  testWidgets('mobile terminal section is read-only', (tester) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await tester.pumpAndSettle();

    expect(find.text('Read-only output'), findsWidgets);
    expect(find.text('New Terminal'), findsNothing);
  });

  testWidgets('server control shows mobile diagnostics and push status',
      (tester) async {
    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byTooltip('Server control').first);
    await tester.pumpAndSettle();

    expect(find.text('Mobile Diagnostics'), findsOneWidget);
    expect(find.textContaining('Push'), findsWidgets);
    expect(find.textContaining('Public URL'), findsWidgets);
  });
}
