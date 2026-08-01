import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('opens a real non-xlsx artifact in the generic file viewer',
      (tester) async {
    final tempDir = Directory(
      '${Directory.current.path}/.dart_tool/test_tmp/file-viewer-artifact',
    );
    if (tempDir.existsSync()) {
      tempDir.deleteSync(recursive: true);
    }
    tempDir.createSync(recursive: true);
    addTearDown(() {
      if (tempDir.existsSync()) {
        tempDir.deleteSync(recursive: true);
      }
    });

    final file = File('${tempDir.path}/artifact.json');
    file.writeAsStringSync('{"hello":"right panel"}');

    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SizedBox(
            width: 900,
            height: 700,
            child: FileViewerArtifactPreviewForTest(
              path: file.path,
              reviewPath: 'artifacts/artifact.json',
            ),
          ),
        ),
      ),
    );

    await tester.pump(const Duration(milliseconds: 100));

    expect(find.text('artifacts/artifact.json'), findsOneWidget);
    expect(find.text('JSON • 1 line'), findsOneWidget);
    expect(find.byTooltip('Copy file contents'), findsOneWidget);
    expect(find.textContaining('hello'), findsWidgets);
    expect(find.textContaining('right panel'), findsWidgets);
  });
}
