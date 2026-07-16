// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _SettingsDialogStructureActions on _SettingsDialogState {
  Future<void> _showAddObjectFieldDialog(List<Object> objectPath) async {
    final result = await _showSettingsValueDialog(title: 'Add setting');
    if (result == null || !mounted) return;
    if (!_materializeForStructureEdit()) return;
    final object = _valueAtPath(objectPath);
    if (object is! Map<String, dynamic>) return;
    if (object.containsKey(result.key)) {
      _setSettingsState(() {
        _error = '${result.key} already exists.';
      });
      return;
    }
    _setSettingsState(() {
      object[result.key] = result.value;
      _error = null;
    });
  }

  Future<_SettingsAddedValue?> _showSettingsValueDialog({
    required String title,
  }) {
    final keyController = TextEditingController();
    final valueController = TextEditingController();
    var type = _SettingsValueType.string;
    var boolValue = false;
    return showDialog<_SettingsAddedValue>(
      context: context,
      builder: (context) => _SettingsDialogStyle(
        child: StatefulBuilder(
          builder: (context, setLocalState) {
            return _SettingsModalScaffold(
              title: title,
              subtitle: 'Create a key in the selected settings object.',
              icon: Icons.add_circle_outline,
              actions: [
                TextButton(
                  onPressed: () => Navigator.of(context).pop(),
                  style: _miniTextButtonStyle(),
                  child: const Text('Cancel'),
                ),
                FilledButton(
                  onPressed: () {
                    final key = keyController.text.trim();
                    if (key.isEmpty) return;
                    dynamic value;
                    switch (type) {
                      case _SettingsValueType.string:
                        value = valueController.text;
                        break;
                      case _SettingsValueType.number:
                        final raw = valueController.text.trim();
                        value = int.tryParse(raw) ?? double.tryParse(raw);
                        if (value == null) return;
                        break;
                      case _SettingsValueType.boolean:
                        value = boolValue;
                        break;
                      case _SettingsValueType.object:
                        value = <String, dynamic>{};
                        break;
                      case _SettingsValueType.list:
                        value = <dynamic>[];
                        break;
                    }
                    Navigator.of(context)
                        .pop(_SettingsAddedValue(key: key, value: value));
                  },
                  style: _miniButtonStyle(),
                  child: const Text('Add'),
                ),
              ],
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  TextField(
                    controller: keyController,
                    style: TextStyle(color: context.tcPalette.text),
                    decoration: InputDecoration(
                      labelText: 'Key',
                      labelStyle: TextStyle(color: context.tcPalette.muted),
                    ),
                  ),
                  const SizedBox(height: 12),
                  DropdownButtonFormField<_SettingsValueType>(
                    dropdownColor: context.tcPalette.elevatedSurface,
                    initialValue: type,
                    decoration: InputDecoration(
                      labelText: 'Type',
                      labelStyle: TextStyle(color: context.tcPalette.muted),
                    ),
                    items: const [
                      DropdownMenuItem(
                          value: _SettingsValueType.string,
                          child: Text('Text')),
                      DropdownMenuItem(
                          value: _SettingsValueType.number,
                          child: Text('Number')),
                      DropdownMenuItem(
                          value: _SettingsValueType.boolean,
                          child: Text('Boolean')),
                      DropdownMenuItem(
                          value: _SettingsValueType.object,
                          child: Text('Object')),
                      DropdownMenuItem(
                          value: _SettingsValueType.list, child: Text('List')),
                    ],
                    onChanged: (value) {
                      if (value == null) return;
                      setLocalState(() {
                        type = value;
                      });
                    },
                  ),
                  const SizedBox(height: 12),
                  if (type == _SettingsValueType.boolean)
                    SwitchListTile(
                      value: boolValue,
                      activeThumbColor: Colors.white,
                      activeTrackColor: context.tcPalette.blue,
                      onChanged: (value) {
                        setLocalState(() {
                          boolValue = value;
                        });
                      },
                      title: Text('Enabled',
                          style: TextStyle(color: context.tcPalette.text)),
                    )
                  else if (type == _SettingsValueType.string ||
                      type == _SettingsValueType.number)
                    TextField(
                      controller: valueController,
                      keyboardType: type == _SettingsValueType.number
                          ? const TextInputType.numberWithOptions(
                              decimal: true, signed: false)
                          : TextInputType.text,
                      style: TextStyle(color: context.tcPalette.text),
                      decoration: InputDecoration(
                        labelText: 'Value',
                        labelStyle: TextStyle(color: context.tcPalette.muted),
                      ),
                    ),
                ],
              ),
            );
          },
        ),
      ),
    ).whenComplete(() {
      keyController.dispose();
      valueController.dispose();
    });
  }

  void _removeValue(List<Object> path) {
    if (!_materializeForStructureEdit()) return;
    final parent = _valueAtPath(path.sublist(0, path.length - 1));
    final last = path.last;
    _setSettingsState(() {
      if (last is String && parent is Map<String, dynamic>) {
        parent.remove(last);
      } else if (last is int && parent is List && last < parent.length) {
        parent.removeAt(last);
      }
      _error = null;
    });
  }

  void _addListItem(List<Object> listPath) {
    if (!_materializeForStructureEdit()) return;
    final list = _valueAtPath(listPath);
    if (list is! List) return;
    _setSettingsState(() {
      list.add(_defaultListItemValue(list));
      _error = null;
    });
  }

  dynamic _defaultListItemValue(List<dynamic> list) {
    if (list.isEmpty) return '';
    final first = list.first;
    if (first is bool) return false;
    if (first is int) return 0;
    if (first is double) return 0.0;
    if (first is Map<String, dynamic>) return <String, dynamic>{};
    if (first is List) return <dynamic>[];
    return '';
  }
}
