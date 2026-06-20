// Extracted from presentation_helpers.dart to keep presentation helpers maintainable.
part of '../../main.dart';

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

  void addFile(DiffFileSummary file) {
    final path = file.path.trim();
    if (path.isEmpty) {
      return;
    }
    final existing = files[path];
    files[path] = existing == null
        ? file
        : DiffFileSummary(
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
      addFile(file);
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

_DiffTotals _diffTotalsFromRaw(String rawDiff) {
  if (rawDiff.trim().isEmpty) {
    return const _DiffTotals(files: 0, added: 0, removed: 0);
  }
  final files = parseDiffFileSummaries(rawDiff);
  return _DiffTotals(
    files: files.length,
    added: files.fold<int>(0, (sum, file) => sum + file.added),
    removed: files.fold<int>(0, (sum, file) => sum + file.removed),
  );
}

TurnToolSummary buildTurnToolSummary(
  List<RuntimeTool> tools, {
  String workspacePath = '',
}) {
  final files = <String, DiffFileSummary>{};
  final rawDiffs = <String>[];
  final seenRawDiffs = <String>{};

  void addRawDiff(String value) {
    final rawDiffKey = value.trim();
    if (rawDiffKey.isEmpty ||
        !seenRawDiffs.add(rawDiffKey) ||
        parseDiffFileSummaries(rawDiffKey).isEmpty) {
      return;
    }
    rawDiffs.add(value);
  }

  for (final tool in tools) {
    for (final rawDiff in extractToolPatchesForApply(tool, workspacePath)) {
      addRawDiff(rawDiff);
    }
    for (final file in extractChangedFileSummaries(tool)) {
      final path = file.path.trim();
      if (path.isEmpty) {
        continue;
      }
      final existing = files[path];
      files[path] = existing == null
          ? file
          : DiffFileSummary(
              path: existing.path,
              added: existing.added + file.added,
              removed: existing.removed + file.removed,
            );
    }
  }
  return TurnToolSummary(
    changedFiles: files.values.take(12).toList(),
    rawDiff: rawDiffs.join('\n'),
  );
}

String buildTurnPatchForApply({
  required TurnToolSummary? summary,
  required List<RuntimeTool> tools,
  required String workspacePath,
}) {
  final patches = <String>[];
  final seen = <String>{};

  void addPatch(String value) {
    final patch = gitPatchForApply(value);
    if (patch.trim().isEmpty || !seen.add(patch)) {
      return;
    }
    patches.add(patch);
  }

  addPatch(summary?.rawDiff ?? '');
  for (final tool in tools) {
    for (final patch in extractToolPatchesForApply(tool, workspacePath)) {
      addPatch(patch);
    }
  }
  return patches.join('\n');
}

List<String> extractToolPatchesForApply(
  RuntimeTool tool,
  String workspacePath,
) {
  final inputMap = _decodeToolMap(tool.input);
  final outputMap = _decodeToolMap(tool.output);
  final patches = <String>[];

  final gitDiff = _findNestedToolValue(outputMap, 'gitDiff');
  if (gitDiff is String && parseDiffFileSummaries(gitDiff).isNotEmpty) {
    patches.add(gitDiff);
  }
  if (parseDiffFileSummaries(tool.output).isNotEmpty) {
    patches.add(tool.output);
  }

  final structuredPatch = _findNestedToolValue(outputMap, 'structuredPatch');
  final filePath = _toolFilePath(inputMap, outputMap);
  final structuredDiff = _structuredPatchToGitDiff(
    path: filePath,
    workspacePath: workspacePath,
    patch: structuredPatch,
    type: _string(outputMap['type']),
  );
  if (structuredDiff.trim().isNotEmpty) {
    patches.add(structuredDiff);
  }
  return patches;
}

String _structuredPatchToGitDiff({
  required String path,
  required String workspacePath,
  required Object? patch,
  required String type,
}) {
  final diffPath = _gitApplyRelativePath(path, workspacePath);
  if (diffPath.isEmpty) {
    return '';
  }
  final hunks = _list(patch).map(_jsonMap).where((hunk) {
    return _list(hunk['lines']).isNotEmpty;
  }).toList();
  if (hunks.isEmpty) {
    return '';
  }
  final kind = type.trim().toLowerCase();
  final create = kind == 'create' || kind == 'add';
  final delete = kind == 'delete' || kind == 'remove';
  final buffer = StringBuffer()..writeln('diff --git a/$diffPath b/$diffPath');
  if (create) {
    buffer.writeln('new file mode 100644');
  } else if (delete) {
    buffer.writeln('deleted file mode 100644');
  }
  buffer
    ..writeln(create ? '--- /dev/null' : '--- a/$diffPath')
    ..writeln(delete ? '+++ /dev/null' : '+++ b/$diffPath');
  for (final hunk in hunks) {
    final lines = _list(hunk['lines'])
        .map((line) => _gitApplyHunkLine(_string(line)))
        .toList();
    final oldStart = create ? 0 : _int(hunk['oldStart'], fallback: 1);
    final oldLines = create
        ? 0
        : _int(
            hunk['oldLines'],
            fallback: lines.where((line) => !line.startsWith('+')).length,
          );
    final newStart = delete ? 0 : _int(hunk['newStart'], fallback: 1);
    final newLines = delete
        ? 0
        : _int(
            hunk['newLines'],
            fallback: lines.where((line) => !line.startsWith('-')).length,
          );
    buffer.writeln(
      '@@ -${_gitApplyHunkRange(oldStart, oldLines)} '
      '+${_gitApplyHunkRange(newStart, newLines)} @@',
    );
    for (final line in lines) {
      buffer.writeln(line);
    }
  }
  return buffer.toString();
}

String _gitApplyRelativePath(String path, String workspacePath) {
  final reviewPath = artifactReviewPath(path, workspacePath);
  final normalized = normalizeArtifactComparePath(reviewPath);
  if (normalized.isEmpty ||
      normalized == '..' ||
      normalized.startsWith('../') ||
      normalized.startsWith('/') ||
      RegExp(r'^[A-Za-z]:/').hasMatch(normalized)) {
    return '';
  }
  return normalized;
}

String _gitApplyHunkLine(String line) {
  if (line.isEmpty) {
    return ' ';
  }
  final marker = line[0];
  if (marker == ' ' || marker == '+' || marker == '-' || marker == '\\') {
    return line;
  }
  return ' $line';
}

String _gitApplyHunkRange(int start, int count) {
  if (count <= 0) {
    return '${math.max(0, start)},0';
  }
  final safeStart = math.max(1, start);
  if (count == 1) {
    return '$safeStart';
  }
  return '$safeStart,$count';
}

TurnToolSummary? latestTurnChangeSummary(
  Iterable<ChatMessage> messages, {
  String workspacePath = '',
}) {
  for (final message in messages.toList().reversed) {
    if (message.role != MessageRole.assistant) {
      continue;
    }
    final summary = message.turnSummary ??
        (message.tools.isEmpty
            ? null
            : buildTurnToolSummary(
                message.tools.values.toList(),
                workspacePath: workspacePath,
              ));
    if (summary?.hasChanges ?? false) {
      return summary;
    }
  }
  return null;
}

List<String> askQuickAnswerSuggestions(
  RuntimeAsk ask, {
  String assistantText = '',
}) {
  if (ask.answered) {
    return const [];
  }
  if (ask.options.isNotEmpty) {
    return ask.options.take(4).toList();
  }
  final context = '${ask.question}\n$assistantText'.toLowerCase();
  final suggestions = <String>[];

  void add(String value) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      return;
    }
    final key = trimmed.toLowerCase();
    if (suggestions.any((item) => item.toLowerCase() == key)) {
      return;
    }
    suggestions.add(trimmed);
  }

  if (context.contains('approve') ||
      context.contains('approval') ||
      context.contains('approved') ||
      context.contains('spec') ||
      context.contains('plan') ||
      context.contains('design')) {
    add('Approved');
  }
  if (context.contains('right') ||
      context.contains('correct') ||
      context.contains('sounds good') ||
      context.contains('ok?') ||
      context.contains('okay?')) {
    add('Right');
  }
  if (context.contains('accept') ||
      context.contains('confirm') ||
      context.contains('proceed')) {
    add('Accept');
  }
  if (context.contains('implement') ||
      context.contains('build') ||
      context.contains('continue') ||
      context.contains('start') ||
      context.contains('next')) {
    add("Let's implement");
  }
  if (context.contains('yes') ||
      context.contains('should i') ||
      context.contains('do you want') ||
      context.contains('?')) {
    add('Yes');
  }
  add('Approved');
  add('Yes');
  add("Let's implement");
  return suggestions.take(4).toList();
}
