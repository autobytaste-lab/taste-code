// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

List<ToolFriendlyDetail> buildToolFriendlyDetails(RuntimeTool tool) {
  final simple = simplifyToolName(tool.name);
  final summary = buildToolLineSummary(tool);
  final inputMap = _decodeToolMap(tool.input);
  final outputMap = _decodeToolMap(tool.output);
  final completedLegacyTimeout =
      _bashOutputLooksCompletedDespiteLegacyTimeout(outputMap);
  final details = <ToolFriendlyDetail>[];
  final seen = <String>{};

  void add(String label, String value, {bool isError = false}) {
    final normalized = value.trim();
    if (normalized.isEmpty) {
      return;
    }
    final key = '${label.toLowerCase()}::$normalized';
    if (!seen.add(key)) {
      return;
    }
    details.add(ToolFriendlyDetail(
      label: label,
      value: normalized,
      isError: isError,
    ));
  }

  final target = summary.filePath.isNotEmpty
      ? summary.filePath
      : _firstKnownToolString(inputMap, const [
          'path',
          'filePath',
          'file_path',
          'absolute_path',
          'targetPath',
          'target_path',
          'url',
        ]);
  if (target.isNotEmpty) {
    add(_looksLikePath(target) ? 'file' : 'target', target);
  }

  final command = toolCommand(tool.input);
  if (command.isNotEmpty) {
    add('command', command);
  }

  if (_isTeamCreateTool(tool.name)) {
    add('status', _teamCreateUserReport(outputMap));
  } else if (simple == 'search') {
    final query = _firstKnownToolString(inputMap, const [
      'query',
      'pattern',
      'search',
      'needle',
    ]);
    add('search', query);
    add('result', toolOutputPreview(tool));
  } else if (simple == 'read') {
    add('range', _toolReadLineRange(inputMap, outputMap));
    add('result', toolOutputPreview(tool));
  } else if (simple == 'terminal') {
    final cwd = _firstKnownToolString(inputMap, const ['cwd', 'workingDir']);
    final stderrLines = _bashOutputLooksCompletedDespiteLegacyTimeout(outputMap)
        ? const <String>[]
        : _nonLegacyTimeoutStderrLines(
            _firstKnownToolString(outputMap, const ['stderr']),
          );
    add('folder', cwd);
    final autoInstall = _bashAutoInstallPreview(outputMap);
    add('install', autoInstall,
        isError:
            autoInstall.contains('failed') || autoInstall.contains('skipped'));
    add('result', toolOutputPreview(tool),
        isError: tool.isError && !completedLegacyTimeout);
    add('stdout', _firstKnownToolString(outputMap, const ['stdout']));
    add('stderr', stderrLines.join('\n'), isError: true);
  } else if (isFileChangeTool(tool)) {
    final totals = _toolChangeTotals(tool);
    if (totals.added > 0 || totals.removed > 0) {
      add('changes', '+${totals.added} -${totals.removed}');
    }
    _addFileChangePayloadFields(add, inputMap);
    add('result', toolOutputPreview(tool),
        isError: tool.isError && !completedLegacyTimeout);
  } else if (simple == 'todo') {
    final todos = _friendlyTodoDetail(inputMap, outputMap);
    if (todos.isNotEmpty) {
      add('todos', todos);
    }
    add('result', toolOutputPreview(tool),
        isError: tool.isError && !completedLegacyTimeout);
  } else {
    _addFriendlyKnownFields(add, inputMap);
    add('result', toolOutputPreview(tool),
        isError: tool.isError && !completedLegacyTimeout);
    if (details.length < 4) {
      _addFriendlyGenericFields(add, inputMap);
    }
  }

  if (tool.isError &&
      !completedLegacyTimeout &&
      details.every((detail) => !detail.isError)) {
    final error = _firstKnownToolString(outputMap, const [
      'error',
      'message',
      'detail',
      'stderr',
    ]);
    add('error', error, isError: true);
  }
  if (details.isEmpty) {
    add('summary', summary.title);
  }
  return details;
}

List<ToolFriendlyDetail> humanReadableToolDetails(RuntimeTool tool) {
  return buildToolFriendlyDetails(tool).map((detail) {
    return ToolFriendlyDetail(
      label: _humanReadableToolDetailLabel(detail.label),
      value: _humanReadableToolDetailValue(detail.value),
      isError: detail.isError,
    );
  }).toList();
}

String _humanReadableToolDetailLabel(String label) {
  final normalized = label.trim().toLowerCase();
  return switch (normalized) {
    'command' => 'Ran',
    'folder' => 'In folder',
    'file' => 'File',
    'target' => 'Target',
    'search' => 'Searched for',
    'query' => 'Searched for',
    'range' => 'Part read',
    'result' => 'Result',
    'stdout' => 'Output',
    'stderr' => 'Problem',
    'error' => 'Problem',
    'install' => 'Setup',
    'changes' => 'Changes',
    'content' => 'New text',
    'old string' => 'Replaced',
    'new string' => 'With',
    'patch' => 'Changes',
    'todos' => 'Plan',
    'summary' => 'Summary',
    'objective' => 'Goal',
    'prompt' => 'Request',
    'url' => 'Website',
    'action' => 'Action',
    _ => _titleCaseWords(label.replaceAll('_', ' ').replaceAll('-', ' ')),
  };
}

String _humanReadableToolDetailValue(String value) {
  final trimmed = value.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  final decoded = _decodeToolMap(trimmed);
  if (decoded.isNotEmpty) {
    for (final key in const [
      'user_report',
      'userReport',
      'summary',
      'message',
      'status',
      'result',
      'output',
    ]) {
      final text = _friendlyToolValue(decoded[key]).trim();
      if (text.isNotEmpty) {
        return text;
      }
    }
    final friendly = _friendlyToolValue(decoded);
    if (friendly.trim().isNotEmpty && friendly != '${decoded.length} fields') {
      return friendly.trim();
    }
    return '${decoded.length} ${decoded.length == 1 ? 'item' : 'items'}';
  }
  return trimmed
      .replaceAll(RegExp(r'\bstdout\b', caseSensitive: false), 'output')
      .replaceAll(RegExp(r'\bstderr\b', caseSensitive: false), 'problem')
      .replaceAll(RegExp(r'\bexit_code\b', caseSensitive: false), 'exit code')
      .replaceAll(
          RegExp(r'\breturn_code\b', caseSensitive: false), 'return code');
}

String _titleCaseWords(String value) {
  return value
      .trim()
      .split(RegExp(r'\s+'))
      .where((word) => word.isNotEmpty)
      .map((word) => word.length == 1
          ? word.toUpperCase()
          : '${word.substring(0, 1).toUpperCase()}${word.substring(1).toLowerCase()}')
      .join(' ');
}

void _addFriendlyKnownFields(
  void Function(String label, String value, {bool isError}) add,
  Map<String, dynamic> inputMap,
) {
  for (final item in const [
    ('action', ['action', 'mode']),
    ('prompt', ['prompt', 'input', 'text']),
    ('objective', ['objective', 'goal']),
    ('url', ['url']),
    ('query', ['query', 'pattern']),
    ('target', ['target', 'name']),
  ]) {
    add(item.$1, _firstKnownToolString(inputMap, item.$2));
  }
}

void _addFriendlyGenericFields(
  void Function(String label, String value, {bool isError}) add,
  Map<String, dynamic> inputMap,
) {
  var count = 0;
  for (final entry in inputMap.entries) {
    if (count >= 4 || _isInternalToolField(entry.key)) {
      continue;
    }
    final value = _friendlyToolValue(entry.value);
    if (value.isEmpty) {
      continue;
    }
    add(_humanizeToolKey(entry.key), value);
    count++;
  }
}

void _addFileChangePayloadFields(
  void Function(String label, String value, {bool isError}) add,
  Map<String, dynamic> inputMap,
) {
  for (final item in const [
    ('content', ['content', 'contents', 'text', 'body', 'data']),
    ('old string', ['oldString', 'old_string', 'old']),
    ('new string', ['newString', 'new_string', 'replacement', 'new']),
    ('patch', ['patch', 'diff']),
  ]) {
    final value = _firstKnownToolString(inputMap, item.$2);
    if (value.isEmpty) {
      continue;
    }
    add(item.$1, value);
  }
}

bool _isInternalToolField(String key) {
  final normalized = key.replaceAll('_', '').replaceAll('-', '').toLowerCase();
  return const {
    'id',
    'tooluseid',
    'toolcallid',
    'callid',
    'allowedmounts',
    'sandboxpermissions',
    'sandbox',
    'timeoutms',
    'timeout',
    'metadata',
    'raw',
  }.contains(normalized);
}

String _friendlyTodoDetail(
  Map<String, dynamic> inputMap,
  Map<String, dynamic> outputMap,
) {
  final todos = [
    ..._list(outputMap['newTodos']),
    ..._list(outputMap['new_todos']),
    ..._list(outputMap['todos']),
    ..._list(inputMap['todos']),
  ];
  if (todos.isEmpty) {
    return '';
  }
  return todos.take(8).map((item) {
    final map = _jsonMap(item);
    if (map.isEmpty) {
      return '- ${item.toString()}';
    }
    final content = _string(map['content'],
        fallback: _string(map['task'],
            fallback: _string(map['title'], fallback: _string(map['text']))));
    final status = _string(map['status'], fallback: _string(map['state']));
    return status.trim().isEmpty ? '- $content' : '- [$status] $content';
  }).join('\n');
}

String _toolReadLineRange(
  Map<String, dynamic> inputMap,
  Map<String, dynamic> outputMap,
) {
  final file = _jsonMap(outputMap['file']);
  final source = file.isNotEmpty ? file : outputMap;
  final start = _int(source['startLine'],
      fallback: _int(source['start_line'],
          fallback: _int(inputMap['startLine'],
              fallback: _int(inputMap['start_line']))));
  final count = _int(source['numLines'],
      fallback: _int(source['num_lines'],
          fallback:
              _int(inputMap['limit'], fallback: _int(inputMap['lines']))));
  if (count <= 0) {
    return '';
  }
  final first = start <= 0 ? 1 : start;
  return 'lines $first-${first + count - 1}';
}

String toolCommand(String rawInput) {
  final trimmed = rawInput.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  final inputMap = _decodeToolMap(trimmed);
  if (inputMap.isEmpty) {
    return trimmed.startsWith('{') || trimmed.startsWith('[') ? '' : trimmed;
  }
  final direct = _firstKnownToolString(inputMap, const [
    'command',
    'cmd',
    'script',
    'shellCommand',
    'shell_command',
  ]);
  if (direct.isNotEmpty) {
    return direct;
  }
  final arguments =
      inputMap['arguments'] ?? inputMap['args'] ?? inputMap['argv'];
  final fromArguments = _commandFromToolValue(arguments);
  if (fromArguments.isNotEmpty) {
    return fromArguments;
  }
  return '';
}

String _commandFromToolValue(Object? value) {
  if (value == null) {
    return '';
  }
  if (value is String) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      return '';
    }
    final parsed = _decodeToolMap(trimmed);
    if (parsed.isNotEmpty) {
      return _firstKnownToolString(parsed, const [
        'command',
        'cmd',
        'script',
        'shellCommand',
        'shell_command',
      ]);
    }
    return trimmed;
  }
  if (value is List) {
    return value.map((item) => item.toString()).where((item) {
      return item.trim().isNotEmpty;
    }).join(' ');
  }
  if (value is Map) {
    return _firstKnownToolString(_jsonMap(value), const [
      'command',
      'cmd',
      'script',
      'shellCommand',
      'shell_command',
    ]);
  }
  return '';
}
