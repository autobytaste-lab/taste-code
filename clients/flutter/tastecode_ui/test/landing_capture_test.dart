import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

Future<void> _loadCaptureFonts() async {
  Future<ByteData> fontData(String path) async {
    final bytes = await File(path).readAsBytes();
    return ByteData.sublistView(Uint8List.fromList(bytes));
  }

  await (FontLoader('monospace')
        ..addFont(fontData('/System/Library/Fonts/SFNSMono.ttf')))
      .load();
  await (FontLoader('MaterialIcons')
        ..addFont(fontData(
          '/opt/homebrew/share/flutter/bin/cache/artifacts/material_fonts/MaterialIcons-Regular.otf',
        )))
      .load();
}

Future<void> _pumpApp(WidgetTester tester) async {
  await _loadCaptureFonts();

  TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
      .setMockMethodCallHandler(
    const MethodChannel('window_manager'),
    (call) async {
      switch (call.method) {
        case 'isMaximized':
        case 'isMinimized':
        case 'isFullScreen':
        case 'isFocused':
          return false;
        case 'getBounds':
          return <String, Object?>{
            'x': 0,
            'y': 0,
            'width': 1440,
            'height': 960
          };
        default:
          return null;
      }
    },
  );

  tester.view.physicalSize = const Size(1440, 960);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(
    TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 240));
}

Finder _modeToggleFinder() {
  final badge = find.byKey(const ValueKey('mode-toggle-badge'));
  if (badge.evaluate().isNotEmpty) {
    return badge.first;
  }
  return find.byTooltip('Switch to GSD Product Builder mode').first;
}

Future<void> _captureFrame(WidgetTester tester, String name) async {
  await expectLater(
    find.byType(TasteCodeApp),
    matchesGoldenFile('../../../../landing/tastecode/assets/app/$name.png'),
  );
}

void main() {
  testWidgets(
    'captures landing real app frames',
    (tester) async {
      await _pumpApp(tester);
      await _captureFrame(tester, 'tastecode-ui-real-01-default');

      await tester.tap(_modeToggleFinder());
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 160));
      await _captureFrame(tester, 'tastecode-ui-real-02-gsd');

      await tester.tap(_modeToggleFinder());
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 160));
      await _captureFrame(tester, 'tastecode-ui-real-03-AutoByTaste');

      await tester.tap(find.byTooltip('Server control').first);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 160));
      await _captureFrame(tester, 'tastecode-ui-real-04-server-control');
    },
    skip: Platform.environment['TASTECODE_CAPTURE_LANDING'] != '1',
  );
}
