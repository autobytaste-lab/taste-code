// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

enum _SettingsValueType { string, number, boolean, object, list }

class _SettingsAddedValue {
  const _SettingsAddedValue({required this.key, required this.value});

  final String key;
  final dynamic value;
}

Map<String, dynamic> _settingsMapFromSettings(
  RuntimeSettings? settings,
  String permissionMode, {
  String scope = _settingsScopeProject,
}) {
  final raw = scope == _settingsScopeUser
      ? settings?.userRawJson.trim() ?? ''
      : (settings?.projectRawJson.trim().isNotEmpty == true
          ? settings!.projectRawJson.trim()
          : settings?.rawJson.trim() ?? '');
  if (raw.isNotEmpty) {
    try {
      final decoded = jsonDecode(raw);
      final normalized = _normalizeSettingsValue(decoded);
      if (normalized is Map<String, dynamic>) {
        return normalized;
      }
    } catch (_) {
      // Fall back to structured fields below when older runtimes send invalid raw data.
    }
  }
  return <String, dynamic>{
    'permissionMode': normalizePermissionMode(permissionMode),
  };
}

dynamic _normalizeSettingsValue(dynamic value) {
  if (value is Map) {
    return <String, dynamic>{
      for (final entry in value.entries)
        entry.key.toString(): _normalizeSettingsValue(entry.value),
    };
  }
  if (value is List) {
    return [for (final item in value) _normalizeSettingsValue(item)];
  }
  return value;
}

List<String> _splitSettingsList(String raw) {
  return raw
      .split(RegExp(r'[\s,]+'))
      .map((value) => value.trim())
      .where((value) => value.isNotEmpty)
      .toList();
}

String _settingsControllerKey(List<Object> path) => jsonEncode(path);

String _settingsPathLabel(List<Object> path) {
  final parts = <String>[];
  for (final segment in path) {
    if (segment is int) {
      if (parts.isEmpty) {
        parts.add('[$segment]');
      } else {
        parts[parts.length - 1] = '${parts.last}[$segment]';
      }
    } else {
      parts.add(segment.toString());
    }
  }
  return parts.join('.');
}

String _settingsFieldTitle(String key) {
  final spaced = key
      .replaceAll('_', ' ')
      .replaceAllMapped(RegExp(r'([a-z0-9])([A-Z])'),
          (match) => '${match.group(1)} ${match.group(2)}')
      .trim();
  if (spaced.isEmpty) return key;
  return spaced[0].toUpperCase() + spaced.substring(1);
}
