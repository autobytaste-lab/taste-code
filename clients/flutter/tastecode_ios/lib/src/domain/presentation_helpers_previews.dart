// Extracted from presentation_helpers.dart to keep presentation helpers maintainable.
part of '../../main.dart';

String toolOutputPreview(RuntimeTool tool) {
  final raw = tool.output.trim();
  if (raw.isEmpty) {
    return '';
  }
  final parsed = _decodeToolMap(raw);
  if (parsed.isEmpty) {
    if (simplifyToolName(tool.name) == 'terminal' &&
        _toolFailureEvidenceTextLooksLikeFailure(raw)) {
      final failurePreview = _rawTerminalFailurePreview(raw);
      if (failurePreview.isNotEmpty) {
        return failurePreview;
      }
    }
    try {
      final decoded = jsonDecode(raw);
      if (decoded is Map) {
        return '';
      }
      if (decoded is List) {
        return '${decoded.length} items';
      }
      return _friendlyToolValue(decoded);
    } catch (_) {
      // Plain text output is already user-facing.
    }
    return raw;
  }
  final simple = simplifyToolName(tool.name);
  if (simple == 'terminal') {
    return _bashToolOutputPreview(parsed);
  }
  if (tool.isError) {
    return _firstToolString(parsed, const [
          'error',
          'message',
          'detail',
          'stderr',
        ]) ??
        _genericToolOutputPreview(parsed);
  }
  if (simple == 'read') {
    return _readToolOutputPreview(parsed);
  }
  if (simple == 'search') {
    return _searchToolOutputPreview(parsed);
  }
  if (simple == 'write' ||
      simple == 'edit' ||
      simple == 'create' ||
      simple == 'update') {
    return _fileChangeToolOutputPreview(tool, parsed);
  }
  if (simple == 'todo') {
    return _todoToolOutputPreview(parsed);
  }
  if (simple == 'video') {
    return _videoToolOutputPreview(parsed);
  }
  return _genericToolOutputPreview(parsed);
}

String _bashToolOutputPreview(Map<String, dynamic> parsed) {
  final parts = <String>[];
  final status = _toolStatusLabel(
    RuntimeTool(
      id: '',
      name: 'bash',
      input: '',
      output: '',
      isError: false,
      running: false,
    ),
    parsed,
  );
  if (status.isNotEmpty) {
    parts.add(status);
  }
  final autoInstall = _bashAutoInstallPreview(parsed);
  if (autoInstall.isNotEmpty) {
    parts.add(autoInstall);
  }
  final stdout = _string(parsed['stdout']).trimRight();
  final stderr = _string(parsed['stderr']).trimRight();
  final stderrLines = _bashOutputLooksCompletedDespiteLegacyTimeout(parsed)
      ? const <String>[]
      : _nonLegacyTimeoutStderrLines(stderr);
  final failurePreview = _bashFailureOutputPreview(parsed);
  if (failurePreview.isNotEmpty) {
    parts.add(failurePreview);
  }
  if (stdout.isNotEmpty) {
    final stdoutLines = _lineCount(stdout);
    if (failurePreview.isEmpty || stdoutLines > 1) {
      parts.add('stdout $stdoutLines lines');
    }
  }
  if (stderrLines.isNotEmpty) {
    if (failurePreview.isEmpty || stderrLines.length > 1) {
      parts.add('stderr ${stderrLines.length} lines');
    }
  }
  final duration = _toolDurationLabel(parsed);
  if (duration.isNotEmpty) {
    parts.add(duration);
  }
  return parts.join(' · ');
}

String _bashFailureOutputPreview(Map<String, dynamic> parsed) {
  if (!_toolFailureEvidenceTextLooksLikeFailure(
      _toolFailureEvidenceText(parsed))) {
    return '';
  }
  final bestLine = _bestFailureEvidenceLine([
    _string(parsed['stdout']),
    _nonLegacyTimeoutStderrLines(_string(parsed['stderr'])).join('\n'),
    _firstKnownToolString(parsed, const ['error', 'message', 'detail']),
  ]);
  if (bestLine.isNotEmpty) {
    return previewText(bestLine, max: 140);
  }
  final stdout = _string(parsed['stdout']).trimRight();
  final stdoutLine = _firstNonEmptyLine(stdout);
  if (stdoutLine.isNotEmpty) {
    return 'stdout: ${previewText(stdoutLine, max: 140)}';
  }
  final stderrLines = _nonLegacyTimeoutStderrLines(_string(parsed['stderr']));
  final stderrLine = stderrLines.isEmpty ? '' : stderrLines.first;
  if (stderrLine.isNotEmpty) {
    return 'stderr: ${previewText(stderrLine, max: 140)}';
  }
  final error = _firstKnownToolString(parsed, const [
    'error',
    'message',
    'detail',
  ]);
  return error.isEmpty ? '' : previewText(error, max: 140);
}

String _bestFailureEvidenceLine(Iterable<String> texts) {
  final lines = <String>[];
  for (final text in texts) {
    for (final line in text.split('\n')) {
      final trimmed = line.trim();
      if (trimmed.isNotEmpty && !_isLegacyTimeoutMarker(trimmed)) {
        lines.add(trimmed);
      }
    }
  }
  for (final line in lines.reversed) {
    if (_lineLooksLikeSpecificFailure(line)) {
      return line;
    }
  }
  for (final line in lines) {
    if (_toolFailureEvidenceTextLooksLikeFailure(line)) {
      return line;
    }
  }
  return '';
}

bool _lineLooksLikeSpecificFailure(String line) {
  final lower = line.toLowerCase();
  return lower.contains('modulenotfounderror') ||
      lower.contains('importerror') ||
      lower.contains('filenotfounderror') ||
      lower.contains('permissionerror') ||
      lower.contains('syntaxerror') ||
      lower.contains('nameerror') ||
      lower.contains('typeerror') ||
      lower.contains('valueerror') ||
      lower.contains('no such file or directory') ||
      lower.contains('file not found');
}

String _rawTerminalFailurePreview(String raw) {
  final lines = raw
      .split('\n')
      .map((line) => line.trim())
      .where((line) => line.isNotEmpty && !_isLegacyTimeoutMarker(line))
      .toList();
  final bestLine = _bestFailureEvidenceLine(lines);
  if (bestLine.isNotEmpty) {
    return previewText(bestLine, max: 140);
  }
  for (final line in lines) {
    if (_toolFailureEvidenceTextLooksLikeFailure(line)) {
      return previewText(line, max: 140);
    }
  }
  return '';
}

String _firstNonEmptyLine(String text) {
  for (final line in text.split('\n')) {
    final trimmed = line.trim();
    if (trimmed.isNotEmpty) {
      return trimmed;
    }
  }
  return '';
}

String _bashAutoInstallPreview(Map<String, dynamic> parsed) {
  final install = _jsonMap(parsed['autoInstall']);
  if (install.isEmpty) {
    return '';
  }
  final missing = _string(install['missingCommand']);
  final manager = _string(install['manager']);
  final pkg = _string(install['package']);
  final target = missing.isNotEmpty
      ? missing
      : pkg.isNotEmpty
          ? pkg
          : 'tool';
  if (_bool(install['succeeded'])) {
    return manager.isEmpty
        ? 'installed $target'
        : 'installed $target with $manager';
  }
  final reason = _string(install['skippedReason']);
  if (reason.isNotEmpty) {
    return 'install skipped $target: $reason';
  }
  final error = _string(install['error']);
  if (error.isNotEmpty) {
    return 'install failed $target: ${previewText(error, max: 80)}';
  }
  if (_bool(install['attempted'])) {
    return 'install attempted $target';
  }
  return '';
}

String _readToolOutputPreview(Map<String, dynamic> parsed) {
  final file = _jsonMap(parsed['file']);
  final source = file.isNotEmpty ? file : parsed;
  final path =
      _firstToolString(source, const ['path', 'filePath', 'file_path']);
  final count = _int(source['numLines'], fallback: _int(source['num_lines']));
  final start = _int(source['startLine'], fallback: _int(source['start_line']));
  if (path != null && count > 0) {
    final first = start <= 0 ? 1 : start;
    return '$path · lines $first-${first + count - 1}';
  }
  return path ?? _genericToolOutputPreview(parsed);
}

String _searchToolOutputPreview(Map<String, dynamic> parsed) {
  final matches =
      _int(parsed['numMatches'], fallback: _int(parsed['num_matches']));
  final files = _int(parsed['numFiles'], fallback: _int(parsed['num_files']));
  final lines = _int(parsed['numLines'], fallback: _int(parsed['num_lines']));
  if (matches > 0) {
    return '${_countLabel(matches, 'match', 'matches')} in '
        '${_countLabel(files, 'file', 'files')}';
  }
  if (files > 0 && lines > 0) {
    return '${_countLabel(lines, 'line', 'lines')} in '
        '${_countLabel(files, 'file', 'files')}';
  }
  if (files > 0) {
    return '${_countLabel(files, 'file', 'files')} with matches';
  }
  final count = _int(parsed['count'], fallback: _int(parsed['total']));
  if (count > 0) {
    return '$count results';
  }
  return _genericToolOutputPreview(parsed);
}

String _fileChangeToolOutputPreview(
  RuntimeTool tool,
  Map<String, dynamic> parsed,
) {
  final path =
      _firstToolString(parsed, const ['path', 'filePath', 'file_path']) ??
          buildToolLineSummary(tool).filePath;
  final totals = _toolChangeTotals(tool);
  final simple = simplifyToolName(tool.name);
  final verb = simple == 'edit'
      ? 'updated'
      : simple == 'create'
          ? 'created'
          : 'written';
  final parts = <String>[
    if (path.trim().isNotEmpty) path else 'file',
    verb,
  ];
  if (totals.added > 0 || totals.removed > 0) {
    parts.add('+${totals.added} -${totals.removed}');
  }
  parts.add('review changes');
  return parts.join(' · ');
}

String _todoToolOutputPreview(Map<String, dynamic> parsed) {
  final todos = [
    ..._list(parsed['newTodos']),
    ..._list(parsed['new_todos']),
    ..._list(parsed['todos']),
  ];
  if (todos.isEmpty) {
    return _genericToolOutputPreview(parsed);
  }
  final completed = todos.where((item) {
    final status = _string(_jsonMap(item)['status']).toLowerCase();
    return status.contains('complete') || status == 'done';
  }).length;
  return 'todos updated · $completed/${todos.length} done';
}

String _videoToolOutputPreview(Map<String, dynamic> parsed) {
  final parts = <String>[];
  final action = _firstToolString(parsed, const ['action', 'mode']);
  final status = _firstToolString(parsed, const ['status']);
  final output = _firstToolString(parsed, const ['output_path', 'output']);
  if (action != null) {
    parts.add(action);
  }
  if (status != null) {
    parts.add(status);
  }
  if (output != null) {
    parts.add(output);
  }
  return parts.isEmpty ? _genericToolOutputPreview(parsed) : parts.join(' · ');
}

String _genericToolOutputPreview(Map<String, dynamic> parsed) {
  final priority = <String>[
    'message',
    'status',
    'summary',
    'result',
    'error',
    'path',
    'filePath',
    'output_path',
    'url',
    'id',
  ];
  final lines = <String>[];
  final used = <String>{};
  void addKey(String key) {
    if (used.contains(key) || !parsed.containsKey(key)) {
      return;
    }
    final summary = _summarizeToolValue(parsed[key]);
    if (summary.isEmpty) {
      return;
    }
    used.add(key);
    lines.add('${_humanizeToolKey(key)} $summary');
  }

  for (final key in priority) {
    addKey(key);
  }
  for (final key in parsed.keys) {
    if (lines.length >= 5) {
      break;
    }
    addKey(key);
  }
  return lines.join(' · ');
}

String _summarizeToolValue(Object? value) {
  if (value == null) {
    return '';
  }
  if (value is String) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      return '';
    }
    if (trimmed.contains('\n')) {
      return '${_lineCount(trimmed)} lines';
    }
    return previewText(trimmed, max: 72);
  }
  if (value is num || value is bool) {
    return value.toString();
  }
  if (value is List) {
    return '${value.length} items';
  }
  if (value is Map) {
    return '${value.length} fields';
  }
  return previewText(value.toString(), max: 72);
}

String _humanizeToolKey(String key) {
  return key.replaceAll('_', ' ').replaceAllMapped(RegExp(r'([a-z])([A-Z])'),
      (match) {
    return '${match.group(1)} ${match.group(2)}';
  }).toLowerCase();
}

String? _firstToolString(Map<String, dynamic> parsed, List<String> keys) {
  for (final key in keys) {
    final value = _string(parsed[key]).trim();
    if (value.isNotEmpty) {
      return value;
    }
  }
  return null;
}

void showToolFullDetailDialog(BuildContext context, RuntimeTool tool) {
  final data = toolFullData(tool);
  showDialog<void>(
    context: context,
    builder: (context) => AlertDialog(
      backgroundColor: _surface,
      title: Text(
        buildToolLineSummary(tool).title,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(color: _text, fontSize: _toolCallFontSize),
      ),
      content: SizedBox(
        width: 720,
        height: 520,
        child: Container(
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: const Color(0xff11151f),
            borderRadius: BorderRadius.circular(8),
            border: Border.all(color: _line),
          ),
          child: SingleChildScrollView(
            child: SelectableText(
              data,
              style: const TextStyle(
                color: _terminalText,
                fontSize: _toolCallFontSize,
                height: 1.35,
                fontFamily: 'monospace',
              ),
            ),
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text(
            'Close',
            style: TextStyle(fontSize: _toolCallFontSize),
          ),
        ),
      ],
    ),
  );
}

List<TodoListItem> extractTodoListItems(Iterable<RuntimeTool> tools) {
  final fallbackTodos = <TodoListItem>[];
  for (final tool in tools) {
    final name = tool.name.toLowerCase();
    if (!name.contains('todo') && !name.contains('plan')) {
      continue;
    }
    final toolTodos = <TodoListItem>[
      ..._extractTodosFromText(tool.output),
      ..._extractTodosFromText(tool.input),
    ];
    if (_isTodoWriteToolName(name) && toolTodos.isNotEmpty) {
      return _dedupeTodoList(toolTodos);
    }
    fallbackTodos.addAll(toolTodos);
  }
  return _dedupeTodoList(fallbackTodos);
}

bool _isTodoWriteToolName(String name) {
  final normalized = name.replaceAll('_', '').replaceAll('-', '');
  return normalized == 'todowrite' || normalized == 'todo';
}

List<TodoListItem> _dedupeTodoList(List<TodoListItem> todos) {
  final seen = <String>{};
  return [
    for (final todo in todos)
      if (todo.content.trim().isNotEmpty && seen.add(todo.content)) todo,
  ];
}

List<TodoListItem> _extractTodosFromText(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return const [];
  }
  try {
    return _extractTodosFromDecoded(jsonDecode(trimmed));
  } catch (_) {
    return _extractTodosFromLines(trimmed);
  }
}

List<TodoListItem> _extractTodosFromDecoded(Object? decoded) {
  final todos = <TodoListItem>[];
  if (decoded is Map) {
    final list = decoded['newTodos'] ??
        decoded['new_todos'] ??
        decoded['todos'] ??
        decoded['todo'] ??
        decoded['plan'];
    if (list is List) {
      for (final item in list) {
        if (item is Map) {
          final content =
              item['content'] ?? item['step'] ?? item['title'] ?? item['text'];
          if (content != null) {
            todos.add(TodoListItem(
              content: content.toString(),
              activeForm:
                  (item['activeForm'] ?? item['active_form'] ?? '').toString(),
              status: _todoStatus(
                  (item['status'] ?? item['state'] ?? '').toString()),
            ));
          }
        } else if (item != null) {
          todos.add(TodoListItem(
            content: item.toString(),
            status: TodoStatus.pending,
          ));
        }
      }
    }
  } else if (decoded is List) {
    for (final item in decoded) {
      todos.addAll(_extractTodosFromDecoded(item));
    }
  }
  return todos;
}

List<TodoListItem> _extractTodosFromLines(String raw) {
  final todos = <TodoListItem>[];
  for (final line in raw.split('\n')) {
    final trimmed = line.trim();
    if (!trimmed.startsWith('- [') && !trimmed.toLowerCase().contains('todo')) {
      continue;
    }
    var status = TodoStatus.pending;
    if (trimmed.startsWith('- [x]') || trimmed.startsWith('- [X]')) {
      status = TodoStatus.completed;
    } else if (trimmed.contains('[~]') ||
        trimmed.toLowerCase().contains('in_progress')) {
      status = TodoStatus.inProgress;
    }
    final content = trimmed
        .replaceFirst(RegExp(r'^[-*]\s*\[[ xX~]\]\s*'), '')
        .replaceFirst(RegExp(r'^todo[:\s-]*', caseSensitive: false), '')
        .trim();
    if (content.isNotEmpty) {
      todos.add(TodoListItem(content: content, status: status));
    }
  }
  return todos;
}

TodoStatus _todoStatus(String raw) {
  final status = raw.toLowerCase().replaceAll('-', '_');
  if (status.contains('complete') || status == 'done') {
    return TodoStatus.completed;
  }
  if (status.contains('progress') ||
      status == 'running' ||
      status == 'active') {
    return TodoStatus.inProgress;
  }
  return TodoStatus.pending;
}

String toolTitle(RuntimeTool tool) {
  final name = simplifyToolName(tool.name);
  final meta = summarizeToolInput(tool.input);
  if (meta.isEmpty) {
    return name;
  }
  if (_looksLikePath(meta)) {
    final verb = switch (name) {
      'read' => 'read',
      'edit' => 'edit',
      'write' => 'write',
      'create' => 'create',
      _ => name,
    };
    return '$verb ${_basename(meta)}';
  }
  return name;
}

String simplifyToolName(String raw) {
  final name = raw.trim().toLowerCase();
  if (name.contains('edit') || name.contains('update')) {
    return 'edit';
  }
  if (name.contains('write')) {
    return 'write';
  }
  if (name.contains('create') && name.contains('file')) {
    return 'create';
  }
  if (name.contains('read') || name.contains('open')) {
    return 'read';
  }
  if (name == 'run' ||
      name.startsWith('run_') ||
      name.contains('terminal') ||
      name.contains('bash') ||
      name.contains('shell') ||
      name.contains('exec')) {
    return 'terminal';
  }
  if (name.contains('search') || name == 'rg') {
    return 'search';
  }
  if (name.contains('todo') || name.contains('plan')) {
    return 'todo';
  }
  return raw.trim().isEmpty ? 'tool' : raw.trim();
}

IconData toolIcon(String name, String input) {
  final raw = name.trim().toLowerCase();
  final compactInput = input.trim().toLowerCase();
  final simple = simplifyToolName(name);
  if (raw.contains('web') ||
      raw.contains('fetch') ||
      raw.contains('browser') ||
      raw.contains('http') ||
      compactInput.contains('"url"') ||
      compactInput.startsWith('http://') ||
      compactInput.startsWith('https://')) {
    return Icons.public;
  }
  if (raw.contains('git') || raw.contains('branch') || raw.contains('commit')) {
    return Icons.account_tree_outlined;
  }
  if (raw.contains('diff') || raw.contains('review')) {
    return Icons.difference_outlined;
  }
  if (raw.contains('video') || raw.contains('movie')) {
    return Icons.movie_outlined;
  }
  if (raw.contains('audio') ||
      raw.contains('voice') ||
      raw.contains('speech')) {
    return Icons.mic_none_outlined;
  }
  if (raw.contains('image') ||
      raw.contains('vision') ||
      raw.contains('photo')) {
    return Icons.image_outlined;
  }
  return switch (simple) {
    'edit' => Icons.edit_outlined,
    'write' => Icons.note_add_outlined,
    'create' => Icons.note_add_outlined,
    'read' => Icons.description_outlined,
    'terminal' => Icons.terminal,
    'search' => Icons.search,
    'todo' => Icons.task_alt,
    _ => Icons.extension_outlined,
  };
}

String previewText(String raw, {int max = 120}) {
  final compact = raw.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact.length <= max) {
    return compact;
  }
  return '${compact.substring(0, max).trim()}...';
}
