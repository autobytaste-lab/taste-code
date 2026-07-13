// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

List<DiffFileSummary> extractChangedFileSummaries(
  RuntimeTool tool, {
  String workspacePath = '',
}) {
  final inputMap = _decodeToolMap(tool.input);
  final outputMap = _decodeToolMap(tool.output);

  final recordFiles = _changedFileRecordSummaries(outputMap);
  if (recordFiles.isNotEmpty) {
    return recordFiles;
  }

  final gitDiff = _findNestedToolValue(outputMap, 'gitDiff');
  if (gitDiff is String && gitDiff.trim().isNotEmpty) {
    final files = parseDiffFileSummaries(gitDiff);
    if (files.isNotEmpty) {
      return files;
    }
  }

  final outputDiffFiles = parseDiffFileSummaries(tool.output);
  if (outputDiffFiles.isNotEmpty) {
    return outputDiffFiles;
  }

  final synthesizedDiff =
      synthesizeToolChangeDiff(tool, workspacePath: workspacePath);
  final synthesizedFiles = parseDiffFileSummaries(synthesizedDiff);
  if (synthesizedFiles.isNotEmpty) {
    return synthesizedFiles;
  }

  final patch = _findNestedToolValue(outputMap, 'structuredPatch');
  final patchTotals = _countPatchLines(patch);
  if (patchTotals.added > 0 || patchTotals.removed > 0) {
    final filePath = _toolFilePath(inputMap, outputMap);
    if (filePath.isNotEmpty) {
      return [
        DiffFileSummary(
          path: filePath,
          added: patchTotals.added,
          removed: patchTotals.removed,
        ),
      ];
    }
  }

  final patchFiles = [
    ...parsePatchFileSummaries(tool.input),
    ...parsePatchFileSummaries(tool.output),
  ];
  if (patchFiles.isNotEmpty) {
    return patchFiles;
  }

  final simple = simplifyToolName(tool.name);
  if (simple == 'edit' ||
      simple == 'write' ||
      simple == 'create' ||
      simple == 'update') {
    final summary = buildToolLineSummary(tool);
    if (summary.filePath.isNotEmpty) {
      return [
        DiffFileSummary(
          path: summary.filePath,
          added: summary.added,
          removed: summary.removed,
        ),
      ];
    }
  }

  return const [];
}

List<DiffFileSummary> _changedFileRecordSummaries(
  Map<String, dynamic> outputMap,
) {
  final files = <DiffFileSummary>[];

  void collect(Iterable<Object?> records, {required bool allowZeroChange}) {
    for (final item in records) {
      final record = _jsonMap(item);
      if (record.isEmpty) {
        continue;
      }
      final path = _changedFileRecordPath(record);
      if (path.isEmpty) {
        continue;
      }
      final added = _addedLineCount(record);
      final removed = _removedLineCount(record);
      if (!allowZeroChange && added == 0 && removed == 0) {
        continue;
      }
      files.add(DiffFileSummary(path: path, added: added, removed: removed));
    }
  }

  collect(_list(outputMap['changedFiles']), allowZeroChange: true);
  collect(_list(outputMap['changed_files']), allowZeroChange: true);
  collect(_list(outputMap['fileChanges']), allowZeroChange: true);
  collect(_list(outputMap['file_changes']), allowZeroChange: true);
  collect(_list(outputMap['resultFiles']), allowZeroChange: true);
  collect(_list(outputMap['result_files']), allowZeroChange: true);
  collect(_list(outputMap['editedFiles']), allowZeroChange: true);
  collect(_list(outputMap['edited_files']), allowZeroChange: true);
  collect(_list(outputMap['files']), allowZeroChange: false);
  collect([
    outputMap['changedFile'],
    outputMap['changed_file'],
    outputMap['fileChange'],
    outputMap['file_change'],
    outputMap['resultFile'],
    outputMap['result_file'],
    outputMap['editedFile'],
    outputMap['edited_file'],
  ], allowZeroChange: true);
  return files;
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
    'filePath',
    'file_path',
    'filepath',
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
    'file',
    'name',
  ]) {
    final value = _string(record[key]).trim();
    if (value.isNotEmpty && _looksLikePath(value)) {
      return value;
    }
  }
  return '';
}

_DiffTotals _toolChangeTotals(RuntimeTool tool) {
  final outputMap = _decodeToolMap(tool.output);
  final patch = _findNestedToolValue(outputMap, 'structuredPatch');
  final patchTotals = _countPatchLines(patch);
  if (patchTotals.added > 0 || patchTotals.removed > 0) {
    return patchTotals;
  }
  final gitDiff = _findNestedToolValue(outputMap, 'gitDiff');
  if (gitDiff is String && gitDiff.trim().isNotEmpty) {
    return _diffTotals(RuntimeDiff(
      diff: gitDiff,
      hasChanges: true,
      truncated: false,
      error: '',
    ));
  }
  final changedFileTotals = _countChangedFileRecords(outputMap);
  if (changedFileTotals.added > 0 || changedFileTotals.removed > 0) {
    return changedFileTotals;
  }
  final inputMap = _decodeToolMap(tool.input);
  final simple = simplifyToolName(tool.name);
  if (simple == 'edit') {
    return _DiffTotals(
      files: 1,
      added: _lineCount(_string(inputMap['new_string'])),
      removed: _lineCount(_string(inputMap['old_string'])),
    );
  }
  if (simple == 'write' || simple == 'create') {
    final contentLines = _lineCount(_string(inputMap['content']));
    final original = _findNestedToolValue(outputMap, 'originalFile');
    return _DiffTotals(
      files: 1,
      added: contentLines,
      removed: original is String ? _lineCount(original) : 0,
    );
  }
  return const _DiffTotals(files: 0, added: 0, removed: 0);
}

_DiffTotals _countChangedFileRecords(Map<String, dynamic> outputMap) {
  final records = [
    ..._list(outputMap['changedFiles']),
    ..._list(outputMap['changed_files']),
    ..._list(outputMap['fileChanges']),
    ..._list(outputMap['file_changes']),
    ..._list(outputMap['resultFiles']),
    ..._list(outputMap['result_files']),
    ..._list(outputMap['editedFiles']),
    ..._list(outputMap['edited_files']),
    ..._list(outputMap['files']),
    outputMap['changedFile'],
    outputMap['changed_file'],
    outputMap['fileChange'],
    outputMap['file_change'],
    outputMap['resultFile'],
    outputMap['result_file'],
    outputMap['editedFile'],
    outputMap['edited_file'],
  ];
  var files = 0;
  var added = 0;
  var removed = 0;
  for (final item in records) {
    final record = _jsonMap(item);
    if (record.isEmpty) {
      continue;
    }
    files++;
    added += _int(record['addedLines'],
        fallback: _int(record['added_lines'],
            fallback:
                _int(record['additions'], fallback: _int(record['added']))));
    removed += _int(record['removedLines'],
        fallback: _int(record['removed_lines'],
            fallback:
                _int(record['deletions'], fallback: _int(record['removed']))));
  }
  return _DiffTotals(files: files, added: added, removed: removed);
}

List<String> extractToolPatchPreviewLines(RuntimeTool tool) {
  final outputMap = _decodeToolMap(tool.output);
  final patch = _findNestedToolValue(outputMap, 'structuredPatch');
  if (patch is! List) {
    return const [];
  }
  final lines = <String>[];
  for (final hunk in patch) {
    if (hunk is! Map) {
      continue;
    }
    for (final line in _list(hunk['lines'])) {
      final text = line.toString();
      if (text.startsWith('+') || text.startsWith('-')) {
        lines.add(text);
      }
    }
  }
  return lines;
}

_DiffTotals _countPatchLines(Object? patch) {
  if (patch is! List) {
    return const _DiffTotals(files: 0, added: 0, removed: 0);
  }
  var added = 0;
  var removed = 0;
  for (final hunk in patch) {
    if (hunk is! Map) {
      continue;
    }
    for (final rawLine in _list(hunk['lines'])) {
      final line = rawLine.toString();
      if (line.startsWith('+') && !line.startsWith('+++')) {
        added++;
      } else if (line.startsWith('-') && !line.startsWith('---')) {
        removed++;
      }
    }
  }
  return _DiffTotals(
    files: added > 0 || removed > 0 ? 1 : 0,
    added: added,
    removed: removed,
  );
}

Map<String, dynamic> _decodeToolMap(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return <String, dynamic>{};
  }
  try {
    return _jsonMap(jsonDecode(trimmed));
  } catch (_) {
    return _decodeEmbeddedToolMap(trimmed);
  }
}

Map<String, dynamic> _decodeEmbeddedToolMap(String raw) {
  for (var start = raw.indexOf('{');
      start >= 0;
      start = raw.indexOf('{', start + 1)) {
    final candidate = _balancedJsonObjectSubstring(raw, start);
    if (candidate.isEmpty) {
      continue;
    }
    try {
      final decoded = _jsonMap(jsonDecode(candidate));
      if (decoded.isNotEmpty) {
        return decoded;
      }
    } catch (_) {
      // Keep scanning: compacted tool output may contain prose before the
      // preserved JSON payload or truncated objects before a complete one.
    }
  }
  return <String, dynamic>{};
}

String _balancedJsonObjectSubstring(String raw, int start) {
  var depth = 0;
  var inString = false;
  var escaped = false;
  for (var index = start; index < raw.length; index += 1) {
    final codeUnit = raw.codeUnitAt(index);
    if (inString) {
      if (escaped) {
        escaped = false;
      } else if (codeUnit == 0x5c) {
        escaped = true;
      } else if (codeUnit == 0x22) {
        inString = false;
      }
      continue;
    }
    if (codeUnit == 0x22) {
      inString = true;
      continue;
    }
    if (codeUnit == 0x7b) {
      depth += 1;
      continue;
    }
    if (codeUnit == 0x7d) {
      depth -= 1;
      if (depth == 0) {
        return raw.substring(start, index + 1);
      }
      if (depth < 0) {
        return '';
      }
    }
  }
  return '';
}

Object? _findNestedToolValue(Object? value, String key) {
  if (value is Map) {
    for (final entry in value.entries) {
      if (entry.key.toString() == key) {
        return entry.value;
      }
      final found = _findNestedToolValue(entry.value, key);
      if (found != null) {
        return found;
      }
    }
  } else if (value is List) {
    for (final item in value) {
      final found = _findNestedToolValue(item, key);
      if (found != null) {
        return found;
      }
    }
  }
  return null;
}

String _toolFilePath(
  Map<String, dynamic> inputMap,
  Map<String, dynamic> outputMap,
) {
  for (final value in [
    outputMap['filePath'],
    outputMap['path'],
    outputMap['file_path'],
    outputMap['filepath'],
    outputMap['absolutePath'],
    outputMap['absolute_path'],
    outputMap['resultPath'],
    outputMap['result_path'],
    outputMap['resultFile'],
    outputMap['result_file'],
    outputMap['changedFile'],
    outputMap['changed_file'],
    outputMap['editedFile'],
    outputMap['edited_file'],
    outputMap['targetFile'],
    outputMap['target_file'],
    _findNestedToolValue(outputMap, 'filePath'),
    _findNestedToolValue(outputMap, 'file_path'),
    _findNestedToolValue(outputMap, 'filepath'),
    _findNestedToolValue(outputMap, 'path'),
    _findNestedToolValue(outputMap, 'absolutePath'),
    _findNestedToolValue(outputMap, 'absolute_path'),
    _findNestedToolValue(outputMap, 'resultPath'),
    _findNestedToolValue(outputMap, 'result_path'),
    _findNestedToolValue(outputMap, 'resultFile'),
    _findNestedToolValue(outputMap, 'result_file'),
    _findNestedToolValue(outputMap, 'changedFile'),
    _findNestedToolValue(outputMap, 'changed_file'),
    _findNestedToolValue(outputMap, 'editedFile'),
    _findNestedToolValue(outputMap, 'edited_file'),
    _findNestedToolValue(outputMap, 'targetPath'),
    _findNestedToolValue(outputMap, 'target_path'),
    _findNestedToolValue(outputMap, 'targetFile'),
    _findNestedToolValue(outputMap, 'target_file'),
    inputMap['path'],
    inputMap['filePath'],
    inputMap['file_path'],
    inputMap['filepath'],
    inputMap['absolutePath'],
    inputMap['absolute_path'],
    inputMap['resultPath'],
    inputMap['result_path'],
    inputMap['resultFile'],
    inputMap['result_file'],
    inputMap['changedFile'],
    inputMap['changed_file'],
    inputMap['editedFile'],
    inputMap['edited_file'],
    inputMap['targetPath'],
    inputMap['target_path'],
    inputMap['targetFile'],
    inputMap['target_file'],
    inputMap['file'],
    _findNestedToolValue(inputMap, 'filePath'),
    _findNestedToolValue(inputMap, 'file_path'),
    _findNestedToolValue(inputMap, 'filepath'),
    _findNestedToolValue(inputMap, 'path'),
    _findNestedToolValue(inputMap, 'absolutePath'),
    _findNestedToolValue(inputMap, 'absolute_path'),
    _findNestedToolValue(inputMap, 'resultPath'),
    _findNestedToolValue(inputMap, 'result_path'),
    _findNestedToolValue(inputMap, 'resultFile'),
    _findNestedToolValue(inputMap, 'result_file'),
    _findNestedToolValue(inputMap, 'changedFile'),
    _findNestedToolValue(inputMap, 'changed_file'),
    _findNestedToolValue(inputMap, 'editedFile'),
    _findNestedToolValue(inputMap, 'edited_file'),
    _findNestedToolValue(inputMap, 'targetPath'),
    _findNestedToolValue(inputMap, 'target_path'),
    _findNestedToolValue(inputMap, 'targetFile'),
    _findNestedToolValue(inputMap, 'target_file'),
  ]) {
    final text = _string(value).trim();
    if (text.isNotEmpty) {
      return text;
    }
  }
  return '';
}

String _fileToolVerb(String simple, Map<String, dynamic> outputMap) {
  final type = _string(outputMap['type']).toLowerCase();
  if (type == 'create') {
    return 'created';
  }
  return switch (simple) {
    'edit' => 'edited',
    'write' => 'wrote',
    'create' => 'created',
    'read' => 'read',
    _ => 'changed',
  };
}

int _lineCount(String value) {
  if (value.isEmpty) {
    return 0;
  }
  final lines = value.split('\n');
  if (lines.isNotEmpty && lines.last.isEmpty && value.endsWith('\n')) {
    return lines.length - 1;
  }
  return lines.length;
}
