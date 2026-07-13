// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'diff_models.dart';

class TurnToolSummary {
  const TurnToolSummary({
    required this.changedFiles,
    this.rawDiff = '',
  });

  final List<DiffFileSummary> changedFiles;
  final String rawDiff;

  bool get hasChanges => changedFiles.isNotEmpty || rawDiff.trim().isNotEmpty;

  int get added => changedFiles.fold<int>(0, (sum, file) => sum + file.added);

  int get removed =>
      changedFiles.fold<int>(0, (sum, file) => sum + file.removed);

  int get totalAdded => added > 0 ? added : _diffTotalsFromRaw(rawDiff).added;

  int get totalRemoved =>
      removed > 0 ? removed : _diffTotalsFromRaw(rawDiff).removed;
}

TurnToolSummary? parseTurnSummaryPayload(Object? payload) {
  final map = _jsonMap(payload);
  if (map.isEmpty) {
    return null;
  }
  for (final key in const [
    'result',
    'turnSummary',
    'turn_summary',
    'turnDiff',
    'turn_diff',
    'diffSummary',
    'diff_summary',
    'gitDiffSummary',
    'git_diff_summary',
  ]) {
    final nested = parseTurnSummaryPayload(map[key]);
    if (nested != null) {
      return nested;
    }
  }

  final rawDiff = _string(
    map['gitDiff'],
    fallback: _string(map['git_diff'],
        fallback: _string(map['diff'], fallback: _string(map['rawDiff']))),
  );
  final files = <String, DiffFileSummary>{};

  void addFile(DiffFileSummary file, {bool supplementOnly = false}) {
    final path = file.path.trim();
    if (path.isEmpty) {
      return;
    }
    final existing = files[path];
    if (existing == null) {
      files[path] = file;
      return;
    }
    if (supplementOnly) {
      if (existing.added == 0 && existing.removed == 0) {
        files[path] = file;
      }
      return;
    }
    files[path] = DiffFileSummary(
      path: existing.path,
      added: existing.added + file.added,
      removed: existing.removed + file.removed,
    );
  }

  for (final key in const [
    'changedFiles',
    'changed_files',
    'files',
    'fileChanges',
    'file_changes',
  ]) {
    for (final item in _list(map[key])) {
      final record = _jsonMap(item);
      if (record.isNotEmpty) {
        final path = _changedFileRecordPath(record);
        if (path.isEmpty) {
          continue;
        }
        final added = _addedLineCount(record);
        final removed = _removedLineCount(record);
        addFile(DiffFileSummary(path: path, added: added, removed: removed));
        continue;
      }
      final path = item.toString().trim();
      if (path.isNotEmpty && _looksLikePath(path)) {
        addFile(DiffFileSummary(path: path, added: 0, removed: 0));
      }
    }
  }

  if (rawDiff.trim().isNotEmpty) {
    for (final file in parseDiffFileSummaries(rawDiff)) {
      addFile(file, supplementOnly: true);
    }
  }

  if (files.isEmpty && rawDiff.trim().isEmpty) {
    return null;
  }
  return TurnToolSummary(
    changedFiles: files.values.take(12).toList(),
    rawDiff: rawDiff,
  );
}

_TurnDiffTotals _diffTotalsFromRaw(String rawDiff) {
  if (rawDiff.trim().isEmpty) {
    return const _TurnDiffTotals(added: 0, removed: 0);
  }
  final files = parseDiffFileSummaries(rawDiff);
  return _TurnDiffTotals(
    added: files.fold<int>(0, (sum, file) => sum + file.added),
    removed: files.fold<int>(0, (sum, file) => sum + file.removed),
  );
}

int _addedLineCount(Map<String, dynamic> record) {
  return _int(record['addedLines'],
      fallback: _int(record['added_lines'],
          fallback: _int(record['additions'],
              fallback: _int(record['added'],
                  fallback: _int(record['linesAdded'],
                      fallback: _int(record['lines_added'],
                          fallback: _int(record['insertions'])))))));
}

int _removedLineCount(Map<String, dynamic> record) {
  return _int(record['removedLines'],
      fallback: _int(record['removed_lines'],
          fallback: _int(record['deletions'],
              fallback: _int(record['removed'],
                  fallback: _int(record['linesRemoved'],
                      fallback: _int(record['lines_removed'],
                          fallback: _int(record['deleted'])))))));
}

String _changedFileRecordPath(Map<String, dynamic> record) {
  for (final key in const [
    'path',
    'file',
    'filePath',
    'file_path',
    'name',
    'filename',
    'absolutePath',
    'absolute_path',
    'resultPath',
    'result_path',
    'resultFile',
    'result_file',
    'changedFile',
    'changed_file',
    'editedFile',
    'edited_file',
    'targetFile',
    'target_file',
    'targetPath',
    'target_path',
  ]) {
    final value = _string(record[key]).trim();
    if (value.isNotEmpty && _looksLikePath(value)) {
      return value;
    }
  }
  return '';
}

bool _looksLikePath(String value) {
  final text = value.trim();
  return text.contains('/') ||
      text.contains(r'\') ||
      RegExp(r'\.[A-Za-z0-9]{1,8}$').hasMatch(text);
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

int _int(Object? value, {int fallback = 0}) {
  if (value is int) {
    return value;
  }
  if (value is num) {
    return value.toInt();
  }
  return int.tryParse(value?.toString() ?? '') ?? fallback;
}

class _TurnDiffTotals {
  const _TurnDiffTotals({
    required this.added,
    required this.removed,
  });

  final int added;
  final int removed;
}
