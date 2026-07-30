// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class XlsxArtifactPreviewForTest extends StatelessWidget {
  const XlsxArtifactPreviewForTest({
    super.key,
    required this.path,
    required this.onReadBytes,
    required this.onSaveBytes,
  });

  final String path;
  final Future<Uint8List> Function(String path) onReadBytes;
  final Future<void> Function(String path, Uint8List bytes) onSaveBytes;

  @override
  Widget build(BuildContext context) {
    final tab = _XlsxArtifactTab.fromPath(
      reviewPath: path,
      absolutePath: path,
    );
    return _XlsxArtifactView(
      tab: tab,
      onReadBytes: (tab) => onReadBytes(tab.absolutePath),
      onSaveBytes: (tab, bytes) => onSaveBytes(tab.absolutePath, bytes),
    );
  }
}

class _XlsxArtifactView extends StatefulWidget {
  const _XlsxArtifactView({
    required this.tab,
    required this.onReadBytes,
    required this.onSaveBytes,
  });

  final _XlsxArtifactTab tab;
  final Future<Uint8List> Function(_XlsxArtifactTab tab) onReadBytes;
  final Future<void> Function(_XlsxArtifactTab tab, Uint8List bytes)
      onSaveBytes;

  @override
  State<_XlsxArtifactView> createState() => _XlsxArtifactViewState();
}

class _XlsxArtifactViewState extends State<_XlsxArtifactView> {
  final _horizontalController = ScrollController();
  final _verticalController = ScrollController();
  xlsx.Excel? _book;
  String _sheetName = '';
  List<List<TextEditingController>> _cells = const [];
  bool _loading = true;
  bool _saving = false;
  bool _dirty = false;
  String _error = '';
  String _status = '';

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  @override
  void didUpdateWidget(covariant _XlsxArtifactView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.tab.absolutePath != widget.tab.absolutePath) {
      unawaited(_load());
    }
  }

  @override
  void dispose() {
    _disposeCells();
    _horizontalController.dispose();
    _verticalController.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _saving = false;
      _dirty = false;
      _error = '';
      _status = '';
    });
    try {
      final bytes = await widget.onReadBytes(widget.tab);
      final book = xlsx.Excel.decodeBytes(bytes);
      final sheetName = book.tables.keys.isEmpty ? '' : book.tables.keys.first;
      _replaceCells(_controllersForSheet(book, sheetName));
      if (!mounted) return;
      setState(() {
        _book = book;
        _sheetName = sheetName;
        _loading = false;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _error = 'Could not read ${widget.tab.reviewPath}: $error';
        _loading = false;
      });
    }
  }

  Future<void> _save() async {
    final book = _book;
    if (book == null || _sheetName.isEmpty || _saving) return;
    setState(() {
      _saving = true;
      _error = '';
      _status = '';
    });
    try {
      final sheet = book[_sheetName];
      for (var row = 0; row < _cells.length; row++) {
        for (var col = 0; col < _cells[row].length; col++) {
          sheet
              .cell(xlsx.CellIndex.indexByColumnRow(
                columnIndex: col,
                rowIndex: row,
              ))
              .value = xlsx.TextCellValue(_cells[row][col].text);
        }
      }
      final encoded = book.encode();
      if (encoded == null) {
        throw StateError('Excel encoder returned no bytes.');
      }
      await widget.onSaveBytes(widget.tab, Uint8List.fromList(encoded));
      if (!mounted) return;
      setState(() {
        _dirty = false;
        _saving = false;
        _status = 'Saved ${widget.tab.reviewPath}';
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _saving = false;
        _error = 'Save failed: $error';
      });
    }
  }

  void _selectSheet(String name) {
    final book = _book;
    if (book == null || name == _sheetName) return;
    setState(() {
      _sheetName = name;
      _dirty = false;
      _status = '';
      _error = '';
    });
    _replaceCells(_controllersForSheet(book, name));
  }

  void _addRow() {
    final columns = math.max(_cells.isEmpty ? 0 : _cells.first.length, 4);
    setState(() {
      _cells = [
        ..._cells,
        [for (var i = 0; i < columns; i++) _trackedController('')],
      ];
      _dirty = true;
    });
  }

  void _addColumn() {
    setState(() {
      final next = <List<TextEditingController>>[];
      final source = _cells.isEmpty ? [<TextEditingController>[]] : _cells;
      for (final row in source) {
        next.add([...row, _trackedController('')]);
      }
      _cells = next;
      _dirty = true;
    });
  }

  List<List<TextEditingController>> _controllersForSheet(
    xlsx.Excel book,
    String sheetName,
  ) {
    final table = book.tables[sheetName];
    if (table == null) return const [];
    final rowCount = math.max(table.maxRows, 1);
    final columnCount = math.max(
      table.rows.fold<int>(0, (max, row) => math.max(max, row.length)),
      1,
    );
    return [
      for (var row = 0; row < rowCount; row++)
        [
          for (var col = 0; col < columnCount; col++)
            _trackedController(_cellText(table, row, col)),
        ],
    ];
  }

  TextEditingController _trackedController(String text) {
    final controller = TextEditingController(text: text);
    controller.addListener(() {
      if (!_dirty && mounted) {
        setState(() {
          _dirty = true;
          _status = '';
        });
      }
    });
    return controller;
  }

  String _cellText(xlsx.Sheet table, int row, int col) {
    final cell = table
        .cell(xlsx.CellIndex.indexByColumnRow(columnIndex: col, rowIndex: row));
    final value = cell.value;
    if (value == null) return '';
    return value.toString();
  }

  void _replaceCells(List<List<TextEditingController>> next) {
    _disposeCells();
    _cells = next;
  }

  void _disposeCells() {
    for (final row in _cells) {
      for (final controller in row) {
        controller.dispose();
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    if (_loading) {
      return const Center(
        child: SizedBox(
          width: 22,
          height: 22,
          child: CircularProgressIndicator(strokeWidth: 2),
        ),
      );
    }
    if (_error.isNotEmpty && _book == null) {
      return _xlsxMessage(context, _error, error: true);
    }
    final book = _book;
    if (book == null || book.tables.isEmpty || _sheetName.isEmpty) {
      return _xlsxMessage(context, '${widget.tab.reviewPath} has no sheets.');
    }
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(10, 8, 10, 6),
          child: Row(
            children: [
              Expanded(
                child: DropdownButtonHideUnderline(
                  child: DropdownButton<String>(
                    value: _sheetName,
                    isDense: true,
                    dropdownColor: palette.surface,
                    style: TextStyle(
                      color: palette.text,
                      fontSize: tcRightPanelBaseFontSize,
                    ),
                    items: [
                      for (final name in book.tables.keys)
                        DropdownMenuItem(value: name, child: Text(name)),
                    ],
                    onChanged: (value) {
                      if (value != null) _selectSheet(value);
                    },
                  ),
                ),
              ),
              _RightPanelIconButton(
                tooltip: 'Add row',
                onPressed: _addRow,
                icon: Icons.table_rows_outlined,
              ),
              _RightPanelIconButton(
                tooltip: 'Add column',
                onPressed: _addColumn,
                icon: Icons.view_column_outlined,
              ),
              _RightPanelIconButton(
                tooltip: 'Reload XLSX',
                onPressed: _saving ? null : _load,
                icon: Icons.refresh,
              ),
              const SizedBox(width: 4),
              FilledButton.icon(
                onPressed: _dirty && !_saving ? _save : null,
                icon: _saving
                    ? const SizedBox(
                        width: 12,
                        height: 12,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.save_outlined, size: 15),
                label: Text(_saving ? 'Saving' : 'Save'),
              ),
            ],
          ),
        ),
        if (_error.isNotEmpty)
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 2, 12, 6),
            child: Text(_error,
                style: const TextStyle(
                    color: tcRed, fontSize: tcRightPanelSmallFontSize)),
          )
        else if (_status.isNotEmpty || _dirty)
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 2, 12, 6),
            child: Text(
              _dirty ? 'Unsaved changes' : _status,
              style: TextStyle(
                color: _dirty ? tcYellow : tcGreen,
                fontSize: tcRightPanelSmallFontSize,
              ),
            ),
          ),
        Expanded(child: _buildGrid(context)),
      ],
    );
  }

  Widget _buildGrid(BuildContext context) {
    final palette = context.tcPalette;
    final columnCount =
        _cells.fold<int>(0, (max, row) => math.max(max, row.length));
    if (_cells.isEmpty || columnCount == 0) {
      return _xlsxMessage(context,
          'This sheet is empty. Add a row or column to start editing.');
    }
    return Scrollbar(
      controller: _verticalController,
      child: SingleChildScrollView(
        controller: _verticalController,
        child: Scrollbar(
          controller: _horizontalController,
          notificationPredicate: (notification) => notification.depth == 1,
          child: SingleChildScrollView(
            controller: _horizontalController,
            scrollDirection: Axis.horizontal,
            child: DataTable(
              headingRowHeight: 32,
              dataRowMinHeight: 38,
              dataRowMaxHeight: 48,
              columnSpacing: 8,
              headingTextStyle: TextStyle(
                color: palette.muted,
                fontSize: tcRightPanelSmallFontSize,
                fontWeight: tcAppFontWeight,
              ),
              columns: [
                const DataColumn(label: Text('#')),
                for (var col = 0; col < columnCount; col++)
                  DataColumn(label: Text(_spreadsheetColumnName(col))),
              ],
              rows: [
                for (var row = 0; row < _cells.length; row++)
                  DataRow(
                    cells: [
                      DataCell(Text('${row + 1}',
                          style: TextStyle(color: palette.muted))),
                      for (var col = 0; col < columnCount; col++)
                        DataCell(_cellEditor(context, row, col)),
                    ],
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _cellEditor(BuildContext context, int row, int col) {
    while (_cells[row].length <= col) {
      _cells[row].add(_trackedController(''));
    }
    return SizedBox(
      width: 140,
      child: TextField(
        controller: _cells[row][col],
        style: TextStyle(color: context.tcPalette.text, fontSize: 12),
        decoration: InputDecoration(
          isDense: true,
          contentPadding:
              const EdgeInsets.symmetric(horizontal: 8, vertical: 8),
          border: OutlineInputBorder(borderRadius: BorderRadius.circular(6)),
        ),
      ),
    );
  }
}

Widget _xlsxMessage(BuildContext context, String message,
    {bool error = false}) {
  return Center(
    child: Padding(
      padding: const EdgeInsets.all(24),
      child: Text(
        message,
        textAlign: TextAlign.center,
        style: TextStyle(
          color: error ? tcRed : context.tcPalette.muted,
          height: 1.35,
        ),
      ),
    ),
  );
}

String _spreadsheetColumnName(int index) {
  var n = index + 1;
  final chars = <String>[];
  while (n > 0) {
    n--;
    chars.insert(0, String.fromCharCode(65 + (n % 26)));
    n ~/= 26;
  }
  return chars.join();
}
