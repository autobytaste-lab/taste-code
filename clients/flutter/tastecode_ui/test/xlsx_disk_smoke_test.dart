import 'dart:io';

import 'package:excel/excel.dart' as xlsx;
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('creates and reads an xlsx file from disk under flutter test', () async {
    final tempDir = Directory(
      '${Directory.current.path}/.dart_tool/test_tmp/xlsx-disk-smoke',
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

    final decoded = xlsx.Excel.decodeBytes(file.readAsBytesSync());
    expect(decoded.tables.keys, contains(sheetName));
    expect(
      decoded[sheetName]
          .cell(xlsx.CellIndex.indexByColumnRow(columnIndex: 0, rowIndex: 0))
          .value
          .toString(),
      'Download folder smoke',
    );
  });
}
