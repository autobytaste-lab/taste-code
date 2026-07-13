// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

String stripAnsiCodes(String input) {
  return input.replaceAll(RegExp(r'\x1B\[[0-9;]*m'), '');
}

List<TextSpan> ansiTextSpans(String input, {required Color fallbackColor}) {
  final spans = <TextSpan>[];
  final matcher = RegExp(r'\x1B\[([0-9;]*)m');
  var cursor = 0;
  var color = fallbackColor;
  var bold = false;

  void appendText(String text) {
    if (text.isEmpty) {
      return;
    }
    spans.add(TextSpan(
      text: text,
      style: TextStyle(
        color: color,
        fontWeight: bold ? tcAppFontWeight : tcAppFontWeight,
      ),
    ));
  }

  for (final match in matcher.allMatches(input)) {
    appendText(input.substring(cursor, match.start));
    final codes = (match.group(1) ?? '0')
        .split(';')
        .where((part) => part.trim().isNotEmpty)
        .map((part) => int.tryParse(part) ?? 0);
    for (final code in codes) {
      if (code == 0) {
        color = fallbackColor;
        bold = false;
      } else if (code == 1) {
        bold = true;
      } else if (code == 22) {
        bold = false;
      } else {
        color = _ansiColor(code) ?? color;
      }
    }
    cursor = match.end;
  }
  appendText(input.substring(cursor));
  return spans.isEmpty ? [TextSpan(text: stripAnsiCodes(input))] : spans;
}

Color? _ansiColor(int code) {
  return switch (code) {
    30 || 90 => const Color(0xff6f7787),
    31 || 91 => tcRed,
    32 || 92 => tcGreen,
    33 || 93 => tcYellow,
    34 || 94 => tcBlue,
    35 || 95 => const Color(0xffc084fc),
    36 || 96 => const Color(0xff67e8f9),
    37 || 97 => tcTerminalText,
    _ => null,
  };
}

class _DiffTotals {
  const _DiffTotals({
    required this.files,
    required this.added,
    required this.removed,
  });

  final int files;
  final int added;
  final int removed;
}

_DiffTotals _diffTotals(RuntimeDiff? diff) {
  if (diff == null || diff.diff.trim().isEmpty) {
    return const _DiffTotals(files: 0, added: 0, removed: 0);
  }
  final files = parseDiffFileSummaries(diff.diff);
  final added = files.fold<int>(0, (sum, file) => sum + file.added);
  final removed = files.fold<int>(0, (sum, file) => sum + file.removed);
  return _DiffTotals(files: files.length, added: added, removed: removed);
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

List<SidebarProject> mergeSidebarProjects({
  required String runtimeWorkspacePath,
  required String activeWorkspacePath,
  required Iterable<SidebarProject> savedProjects,
}) {
  final runtimePath = normalizeWorkspacePath(runtimeWorkspacePath);
  final activePath = normalizeWorkspacePath(activeWorkspacePath);
  final projects = <SidebarProject>[
    SidebarProject(
      name: projectNameFromPath(runtimePath, fallback: 'taste-code'),
      path: runtimePath,
      active: sameWorkspacePath(activePath, runtimePath),
      runtime: true,
    ),
  ];
  final seen = <String>{normalizeWorkspacePath(runtimePath).toLowerCase()};
  for (final project in savedProjects) {
    final path = normalizeWorkspacePath(project.path);
    if (path.isEmpty || sameWorkspacePath(path, runtimePath)) {
      continue;
    }
    final key = path.toLowerCase();
    if (!seen.add(key)) {
      continue;
    }
    projects.add(SidebarProject(
      name: project.name.trim().isEmpty
          ? projectNameFromPath(path, fallback: 'Project')
          : project.name.trim(),
      path: path,
      active: sameWorkspacePath(path, activePath),
      runtime: false,
    ));
  }
  return projects;
}

List<SidebarProject> sidebarProjectsFromRuntimeWorkspaces(
  Iterable<RuntimeWorkspaceEntry> workspaces,
) {
  return [
    for (final workspace in workspaces)
      if (workspace.path.trim().isNotEmpty)
        SidebarProject(
          name: workspace.name.trim().isEmpty
              ? projectNameFromPath(workspace.path, fallback: 'Project')
              : workspace.name.trim(),
          path: normalizeWorkspacePath(workspace.path),
        ),
  ];
}

ChatConversation createFreshLocalChat({
  required List<ChatConversation> chats,
  required String workspacePath,
  required String Function() nextId,
  RuntimeContext? context,
  ChatModelRoute modelRoute = ChatModelRoute.empty,
}) {
  final chat = ChatConversation(
    id: nextId(),
    title: 'New chat',
    workspacePath: normalizeWorkspacePath(workspacePath),
    context: context,
    modelRoute: modelRoute,
  );
  chats.insert(0, chat);
  return chat;
}
