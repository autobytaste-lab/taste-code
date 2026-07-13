// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
class DiffFileSummary {
  const DiffFileSummary({
    required this.path,
    required this.added,
    required this.removed,
  });

  final String path;
  final int added;
  final int removed;
}

List<DiffFileSummary> parseDiffFileSummaries(String rawDiff) {
  final files = <DiffFileSummary>[];
  String? currentPath;
  var added = 0;
  var removed = 0;

  void flush() {
    if (currentPath == null) {
      return;
    }
    files.add(DiffFileSummary(
      path: currentPath!,
      added: added,
      removed: removed,
    ));
    currentPath = null;
    added = 0;
    removed = 0;
  }

  for (final line in rawDiff.split('\n')) {
    if (line.startsWith('diff --git ')) {
      flush();
      final marker = RegExp(r' b/(.+)$').firstMatch(line);
      currentPath = marker?.group(1) ?? line.replaceFirst('diff --git ', '');
      continue;
    }
    if (currentPath == null) {
      continue;
    }
    if (line.startsWith('+') && !line.startsWith('+++')) {
      added++;
    } else if (line.startsWith('-') && !line.startsWith('---')) {
      removed++;
    }
  }
  flush();
  return files;
}

List<DiffFileSummary> parsePatchFileSummaries(String rawPatch) {
  final files = <DiffFileSummary>[];
  String? currentPath;
  var added = 0;
  var removed = 0;

  void flush() {
    if (currentPath == null) {
      return;
    }
    files.add(DiffFileSummary(
      path: currentPath!,
      added: added,
      removed: removed,
    ));
    currentPath = null;
    added = 0;
    removed = 0;
  }

  for (final line in rawPatch.split('\n')) {
    final fileMatch = RegExp(
      r'^\*\*\* (?:Add|Update|Delete) File:\s*(.+)$',
    ).firstMatch(line);
    if (fileMatch != null) {
      flush();
      currentPath = fileMatch.group(1)?.trim();
      continue;
    }
    final moveMatch = RegExp(r'^\*\*\* Move to:\s*(.+)$').firstMatch(line);
    if (moveMatch != null) {
      currentPath = moveMatch.group(1)?.trim();
      continue;
    }
    if (currentPath == null) {
      continue;
    }
    if (line.startsWith('+') && !line.startsWith('+++')) {
      added++;
    } else if (line.startsWith('-') && !line.startsWith('---')) {
      removed++;
    }
  }
  flush();
  return files.where((file) => file.path.trim().isNotEmpty).toList();
}
