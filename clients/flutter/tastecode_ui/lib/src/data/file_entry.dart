// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
class FileEntry {
  FileEntry({
    required this.name,
    required this.path,
    required this.isDir,
    required this.children,
    this.size = 0,
    this.modified = '',
  });

  factory FileEntry.fromJson(Map<String, dynamic> json) {
    return FileEntry(
      name: _string(json['name'], fallback: 'workspace'),
      path: _string(json['path']),
      isDir: _bool(json['isDir']),
      size: _int(json['size']),
      modified: _string(json['modified']),
      children: _list(json['children'])
          .map((item) => FileEntry.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final String name;
  final String path;
  final bool isDir;
  final List<FileEntry> children;
  final int size;
  final String modified;
}

int _int(Object? value, {int fallback = 0}) {
  if (value is int) {
    return value;
  }
  if (value is num) {
    return value.round();
  }
  return int.tryParse(value?.toString() ?? '') ?? fallback;
}

Map<String, dynamic> _jsonMap(Object? value) {
  if (value is Map<String, dynamic>) {
    return value;
  }
  if (value is Map) {
    return value.map((key, item) => MapEntry(key.toString(), item));
  }
  return <String, dynamic>{};
}

List<Object?> _list(Object? value) {
  if (value is List) {
    return value;
  }
  return const [];
}

String _string(Object? value, {String fallback = ''}) {
  if (value == null) {
    return fallback;
  }
  final text = value.toString();
  return text.isEmpty ? fallback : text;
}

bool _bool(Object? value, {bool fallback = false}) {
  if (value is bool) {
    return value;
  }
  if (value == null) {
    return fallback;
  }
  final text = value.toString().toLowerCase();
  if (text.isEmpty) {
    return fallback;
  }
  return text == 'true' || text == '1' || text == 'yes';
}
