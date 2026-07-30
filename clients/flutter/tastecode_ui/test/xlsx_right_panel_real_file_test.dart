import 'dart:io';
import 'dart:typed_data';

import 'package:excel/excel.dart' as xlsx;
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('opens a real xlsx file in the right panel Excel preview',
      (tester) async {
    final tempDir = Directory(
      '${Directory.current.path}/.dart_tool/test_tmp/xlsx-right-panel',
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

    final file = File('${tempDir.path}/downloads-smoke.xlsx');
    final workbook = xlsx.Excel.createExcel();
    const sheetName = 'RealFileSmoke';
    final sheet = workbook[sheetName];
    workbook.setDefaultSheet(sheetName);
    sheet
        .cell(xlsx.CellIndex.indexByColumnRow(columnIndex: 0, rowIndex: 0))
        .value = xlsx.TextCellValue('Download folder smoke');
    sheet
        .cell(xlsx.CellIndex.indexByColumnRow(columnIndex: 1, rowIndex: 0))
        .value = xlsx.TextCellValue('42');
    final bytes = workbook.encode();
    expect(bytes, isNotNull);
    file.writeAsBytesSync(bytes!);

    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SizedBox(
            width: 900,
            height: 700,
            child: XlsxArtifactPreviewForTest(
              path: file.path,
              onReadBytes: (path) =>
                  Future<Uint8List>.value(File(path).readAsBytesSync()),
              onSaveBytes: (path, bytes) {
                File(path).writeAsBytesSync(bytes);
                return Future<void>.value();
              },
            ),
          ),
        ),
      ),
    );

    await tester.pump(const Duration(milliseconds: 100));
    await tester.pump(const Duration(milliseconds: 100));

    expect(find.text('RealFileSmoke'), findsOneWidget);
    expect(find.text('A'), findsOneWidget);
    expect(find.text('B'), findsOneWidget);
    expect(find.text('1'), findsOneWidget);
    expect(find.widgetWithText(TextField, 'Download folder smoke'),
        findsOneWidget);
    expect(find.widgetWithText(TextField, '42'), findsOneWidget);

    await tester.enterText(
      find.widgetWithText(TextField, 'Download folder smoke'),
      'Edited from preview',
    );
    await tester.pump();
    await tester.tap(find.text('Save'));
    await tester.pump(const Duration(milliseconds: 100));
    await tester.pump(const Duration(milliseconds: 100));

    final saved = xlsx.Excel.decodeBytes(file.readAsBytesSync());
    expect(
      saved['RealFileSmoke']
          .cell(xlsx.CellIndex.indexByColumnRow(columnIndex: 0, rowIndex: 0))
          .value
          .toString(),
      'Edited from preview',
    );
  });
}
