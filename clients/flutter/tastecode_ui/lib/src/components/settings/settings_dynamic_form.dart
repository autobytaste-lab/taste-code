part of '../../tastecode_ui.dart';

extension _SettingsDialogDynamicForm on _SettingsDialogState {
  Widget _settingsTextField(
    String label,
    TextEditingController controller, {
    TextInputType? keyboardType,
  }) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: TextField(
        controller: controller,
        keyboardType: keyboardType,
        style: TextStyle(color: context.tcPalette.text, fontSize: 12),
        decoration: InputDecoration(
          labelText: label,
          labelStyle: TextStyle(color: context.tcPalette.muted),
          isDense: true,
          filled: true,
          fillColor: context.tcPalette.conversationBackground,
          enabledBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: BorderSide(color: context.tcPalette.line),
          ),
          focusedBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: BorderSide(color: context.tcPalette.blue),
          ),
        ),
        onChanged: (_) => _setSettingsState(() {}),
      ),
    );
  }

  Widget _buildSettingsValue(
    String label,
    dynamic value,
    List<Object> path, {
    required int depth,
    required bool removable,
  }) {
    if (value is Map<String, dynamic>) {
      return _buildSettingsObject(label, value, path,
          depth: depth, removable: removable);
    }
    if (value is List) {
      return _buildSettingsList(label, value, path,
          depth: depth, removable: removable);
    }
    if (value is bool) {
      return _buildBoolSetting(label, value, path, removable: removable);
    }
    if (_settingsPathLabel(path) == 'permissionMode') {
      return _buildPermissionModeSetting(
        label,
        value?.toString() ?? '',
        path,
        removable: removable,
      );
    }
    return _buildTextSetting(label, value, path, removable: removable);
  }

  Widget _buildSettingsObject(
    String label,
    Map<String, dynamic> object,
    List<Object> path, {
    required int depth,
    required bool removable,
  }) {
    return Container(
      margin: EdgeInsets.only(bottom: depth == 0 ? 10 : 6),
      decoration: BoxDecoration(
        color: depth == 0
            ? context.tcPalette.softGrey.withValues(alpha: 0.78)
            : context.tcPalette.softGrey.withValues(alpha: 0.46),
        border: Border.all(color: context.tcPalette.line),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Theme(
        data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
        child: ExpansionTile(
          initiallyExpanded: depth < 1,
          tilePadding: const EdgeInsets.symmetric(horizontal: 12),
          childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 10),
          iconColor: context.tcPalette.muted,
          collapsedIconColor: context.tcPalette.muted,
          title: Row(
            children: [
              Expanded(
                child: Text(
                  _settingsFieldTitle(label),
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              _SettingsMetaPill(label: '${object.length} fields'),
              if (removable)
                IconButton(
                  tooltip: 'Remove ${_settingsPathLabel(path)}',
                  onPressed: () => _removeValue(path),
                  icon: Icon(Icons.close,
                      size: 15, color: context.tcPalette.muted),
                  style: _compactIconButtonStyle(),
                ),
            ],
          ),
          children: [
            if (object.isEmpty)
              Align(
                alignment: Alignment.centerLeft,
                child: Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: Text('No settings yet.',
                      style: TextStyle(
                          color: context.tcPalette.muted, fontSize: 12)),
                ),
              ),
            for (final entry in object.entries)
              _buildSettingsValue(
                entry.key,
                entry.value,
                [...path, entry.key],
                depth: depth + 1,
                removable: true,
              ),
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton.icon(
                onPressed:
                    _saving ? null : () => _showAddObjectFieldDialog(path),
                icon: const Icon(Icons.add, size: 14),
                label: const Text('Add field'),
                style: _miniTextButtonStyle(),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildSettingsList(
    String label,
    List<dynamic> list,
    List<Object> path, {
    required int depth,
    required bool removable,
  }) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.fromLTRB(12, 9, 12, 9),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey
            .withValues(alpha: depth == 0 ? 0.78 : 0.46),
        border: Border.all(color: context.tcPalette.line),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  _settingsFieldTitle(label),
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              _SettingsMetaPill(label: '${list.length} items'),
              if (removable)
                IconButton(
                  tooltip: 'Remove ${_settingsPathLabel(path)}',
                  onPressed: () => _removeValue(path),
                  icon: Icon(Icons.close,
                      size: 15, color: context.tcPalette.muted),
                ),
            ],
          ),
          if (list.isEmpty)
            Padding(
              padding: const EdgeInsets.only(bottom: 6),
              child: Text('No items.',
                  style: TextStyle(color: context.tcPalette.muted)),
            ),
          for (var index = 0; index < list.length; index++)
            Padding(
              padding: const EdgeInsets.only(bottom: 7),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  SizedBox(
                    width: 28,
                    child: Padding(
                      padding: const EdgeInsets.only(top: 12),
                      child: Text(
                        '${index + 1}',
                        style: TextStyle(
                            color: context.tcPalette.muted, fontSize: 11),
                      ),
                    ),
                  ),
                  Expanded(
                    child: _buildSettingsValue(
                      'item',
                      list[index],
                      [...path, index],
                      depth: depth + 1,
                      removable: false,
                    ),
                  ),
                  IconButton(
                    tooltip: 'Remove item',
                    onPressed: () => _removeValue([...path, index]),
                    icon: Icon(Icons.close,
                        color: context.tcPalette.muted, size: 15),
                  ),
                ],
              ),
            ),
          TextButton.icon(
            onPressed: _saving ? null : () => _addListItem(path),
            icon: const Icon(Icons.add, size: 14),
            label: const Text('Add item'),
            style: _miniTextButtonStyle(),
          ),
        ],
      ),
    );
  }

  Widget _buildTextSetting(
    String label,
    dynamic value,
    List<Object> path, {
    required bool removable,
  }) {
    final isNumber = value is num;
    return _SettingsFormTextField(
      label: _settingsFieldTitle(label),
      controller: _controllerFor(path, value),
      keyboardType: isNumber
          ? const TextInputType.numberWithOptions(decimal: true, signed: false)
          : TextInputType.text,
      meta: isNumber ? 'number' : 'text',
      removable: removable,
      onRemove: () => _removeValue(path),
    );
  }

  Widget _buildPermissionModeSetting(
    String label,
    String value,
    List<Object> path, {
    required bool removable,
  }) {
    final normalized = normalizePermissionMode(value);
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey.withValues(alpha: 0.62),
        border: Border.all(color: context.tcPalette.line),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Row(
        children: [
          Expanded(
            flex: 2,
            child: Text(
              _settingsFieldTitle(label),
              style: TextStyle(color: context.tcPalette.text, fontSize: 12),
            ),
          ),
          Expanded(
            flex: 3,
            child: DropdownButtonFormField<String>(
              dropdownColor: context.tcPalette.surface,
              initialValue: permissionModeOptions.contains(normalized)
                  ? normalized
                  : tcPermissionModeDangerFullAccess,
              decoration: const InputDecoration(
                isDense: true,
                border: InputBorder.none,
              ),
              items: [
                for (final option in permissionModeOptions)
                  DropdownMenuItem(
                    value: option,
                    child: Text(permissionModeLabel(option),
                        style: TextStyle(color: context.tcPalette.text)),
                  ),
              ],
              onChanged: (next) {
                if (next == null) return;
                _setSettingsState(() {
                  _setValueAtPath(path, next);
                });
              },
            ),
          ),
          if (removable)
            IconButton(
              tooltip: 'Remove ${_settingsPathLabel(path)}',
              onPressed: () => _removeValue(path),
              icon: Icon(Icons.close, color: context.tcPalette.muted, size: 15),
            ),
        ],
      ),
    );
  }

  Widget _buildBoolSetting(
    String label,
    bool value,
    List<Object> path, {
    required bool removable,
  }) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey.withValues(alpha: 0.62),
        border: Border.all(color: context.tcPalette.line),
        borderRadius: BorderRadius.circular(8),
      ),
      child: SwitchListTile(
        dense: true,
        value: value,
        activeThumbColor: Colors.white,
        activeTrackColor: context.tcPalette.blue,
        onChanged: (next) {
          _setSettingsState(() {
            _setValueAtPath(path, next);
          });
        },
        title: Text(
          _settingsFieldTitle(label),
          style: TextStyle(color: context.tcPalette.text, fontSize: 12),
        ),
        subtitle: Text(
          _settingsPathLabel(path),
          style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
        ),
        secondary: removable
            ? IconButton(
                tooltip: 'Remove ${_settingsPathLabel(path)}',
                onPressed: () => _removeValue(path),
                icon:
                    Icon(Icons.close, color: context.tcPalette.muted, size: 15),
              )
            : null,
      ),
    );
  }
}
