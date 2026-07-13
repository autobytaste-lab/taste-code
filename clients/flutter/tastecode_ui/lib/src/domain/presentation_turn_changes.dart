// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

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
    for (final file in extractChangedFileSummaries(
      tool,
      workspacePath: workspacePath,
    )) {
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

  final synthesizedDiff = synthesizeToolChangeDiff(
    tool,
    workspacePath: workspacePath,
  );
  if (synthesizedDiff.trim().isNotEmpty) {
    patches.add(synthesizedDiff);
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
