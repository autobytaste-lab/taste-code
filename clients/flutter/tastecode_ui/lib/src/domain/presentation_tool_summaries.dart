// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

String extractToolRawDiff(RuntimeTool tool, {String workspacePath = ''}) {
  final outputMap = _decodeToolMap(tool.output);
  final gitDiff = _findNestedToolValue(outputMap, 'gitDiff');
  if (gitDiff is String && parseDiffFileSummaries(gitDiff).isNotEmpty) {
    return gitDiff;
  }
  if (parseDiffFileSummaries(tool.output).isNotEmpty) {
    return tool.output;
  }
  final synthesized =
      synthesizeToolChangeDiff(tool, workspacePath: workspacePath);
  if (parseDiffFileSummaries(synthesized).isNotEmpty) {
    return synthesized;
  }
  return '';
}

String synthesizeToolChangeDiff(
  RuntimeTool tool, {
  String workspacePath = '',
}) {
  final simple = simplifyToolName(tool.name);
  if (simple != 'edit' && simple != 'write' && simple != 'create') {
    return '';
  }
  final inputMap = _decodeToolMap(tool.input);
  final outputMap = _decodeToolMap(tool.output);
  final path =
      _gitApplyRelativePath(_toolFilePath(inputMap, outputMap), workspacePath);
  if (path.isEmpty) {
    return '';
  }
  if (simple == 'edit') {
    final oldString = _string(inputMap['old_string'],
        fallback: _string(inputMap['oldString']));
    final newString = _string(inputMap['new_string'],
        fallback: _string(inputMap['newString']));
    if (oldString.isEmpty && newString.isEmpty) {
      return '';
    }
    return _simpleUnifiedDiff(
      path: path,
      oldContent: oldString,
      newContent: newString,
    );
  }
  final content = _string(inputMap['content']);
  if (content.isEmpty) {
    return '';
  }
  final original = _findNestedToolValue(outputMap, 'originalFile');
  return _simpleUnifiedDiff(
    path: path,
    oldContent: original is String ? original : '',
    newContent: content,
    create: original is! String,
  );
}

String _simpleUnifiedDiff({
  required String path,
  required String oldContent,
  required String newContent,
  bool create = false,
}) {
  final oldLines = _contentDiffLines(oldContent);
  final newLines = _contentDiffLines(newContent);
  final oldCount = create ? 0 : oldLines.length;
  final newCount = newLines.length;
  final buffer = StringBuffer()..writeln('diff --git a/$path b/$path');
  if (create) {
    buffer.writeln('new file mode 100644');
  }
  buffer
    ..writeln(create ? '--- /dev/null' : '--- a/$path')
    ..writeln('+++ b/$path')
    ..writeln(
        '@@ -${_gitApplyHunkRange(create ? 0 : 1, oldCount)} +${_gitApplyHunkRange(1, newCount)} @@');
  if (!create) {
    for (final line in oldLines) {
      buffer.writeln('-$line');
    }
  }
  for (final line in newLines) {
    buffer.writeln('+$line');
  }
  return buffer.toString();
}

List<String> _contentDiffLines(String value) {
  if (value.isEmpty) {
    return const [];
  }
  final lines =
      value.replaceAll('\r\n', '\n').replaceAll('\r', '\n').split('\n');
  if (lines.isNotEmpty && lines.last.isEmpty && value.endsWith('\n')) {
    return lines.sublist(0, lines.length - 1);
  }
  return lines;
}

const int toolCommandCompactPreviewMax = 120;

ToolLineSummary buildToolLineSummary(RuntimeTool tool) {
  final simple = simplifyToolName(tool.name);
  final inputMap = _decodeToolMap(tool.input);
  final outputMap = _decodeToolMap(tool.output);
  final patchLines = extractToolPatchPreviewLines(tool);
  final totals = _toolChangeTotals(tool);
  var filePath = _toolFilePath(inputMap, outputMap);
  if (filePath.isEmpty) {
    filePath = _patchToolFilePath(tool.input);
  }
  if (filePath.isEmpty) {
    filePath = _patchToolFilePath(tool.output);
  }
  if (filePath.isEmpty) {
    filePath = _embeddedToolFilePath(tool.input);
  }
  if (filePath.isEmpty) {
    filePath = _embeddedToolFilePath(tool.output);
  }
  final patchVerb = _patchToolVerb(tool.input);
  final hasPatchInput =
      patchVerb.isNotEmpty || _hasPatchChangeInput(tool.input);
  final isFileOperation = simple == 'read' ||
      simple == 'edit' ||
      simple == 'write' ||
      simple == 'create' ||
      simple == 'update';
  final hasFileChange = simple == 'edit' ||
      simple == 'write' ||
      simple == 'create' ||
      simple == 'update' ||
      patchLines.isNotEmpty ||
      hasPatchInput;
  final hasFileTarget =
      isFileOperation && filePath.isNotEmpty && _looksLikePath(filePath);
  final command = toolCommand(tool.input);
  final statusMeta = toolStatusMeta(tool);
  final teamCreateReport = _teamCreateUserReport(outputMap);
  if (_isTeamCreateTool(tool.name) && teamCreateReport.isNotEmpty) {
    return ToolLineSummary(
      title: tool.running ? 'Starting team' : 'Team started',
      meta: teamCreateReport,
      filePath: '',
      added: totals.added,
      removed: totals.removed,
      color: tool.running ? tcBlue : tcMuted,
    );
  }
  final readableTitle = toolHumanLabel(tool);
  final title = readableTitle.isNotEmpty
      ? readableTitle
      : simple == 'terminal' && command.isNotEmpty
          ? 'Run ${previewText(command, max: toolCommandCompactPreviewMax)}'
          : hasFileChange
              ? '${_titleCase(patchVerb.isNotEmpty ? patchVerb : _fileToolVerb(simple, outputMap))} ${basenamePath(filePath.isEmpty ? summarizeToolInput(tool.input) : filePath)}'
              : hasFileTarget
                  ? '${_titleCase(_fileToolVerb(simple, outputMap))} ${basenamePath(filePath)}'
                  : toolTitle(tool);
  final inputMeta = hasFileChange || hasFileTarget || simple == 'terminal'
      ? ''
      : previewText(summarizeToolInput(tool.input), max: 90);
  final meta = [
    if (statusMeta.isNotEmpty) statusMeta,
    if (inputMeta.isNotEmpty) inputMeta,
  ].join(' · ');
  final completedLegacyTimeout =
      _bashOutputLooksCompletedDespiteLegacyTimeout(outputMap);
  final color = tool.isError && !completedLegacyTimeout
      ? tcRed
      : tool.running
          ? tcBlue
          : hasFileChange
              ? tcYellow
              : tcMuted;
  return ToolLineSummary(
    title: title.trim().isEmpty ? 'tool' : title,
    meta: meta,
    filePath: filePath,
    added: totals.added,
    removed: totals.removed,
    color: color,
  );
}

String toolHumanLabel(RuntimeTool tool) {
  if (_isTeamCreateTool(tool.name)) {
    return tool.running ? 'starting team' : 'team started';
  }
  final simple = simplifyToolName(tool.name);
  final inputMap = _decodeToolMap(tool.input);
  final outputMap = _decodeToolMap(tool.output);
  final target = _toolTargetLabel(tool, inputMap, outputMap);
  final running = tool.running;
  final patchVerb = _patchToolVerb(tool.input);
  final patchPath = _patchToolFilePath(tool.input).trim().isNotEmpty ||
      _patchToolFilePath(tool.output).trim().isNotEmpty;
  final patchChange =
      patchVerb.isNotEmpty || patchPath || _hasPatchChangeInput(tool.input);
  final action = patchChange
      ? (patchVerb.isNotEmpty ? patchVerb : 'edited')
      : switch (simple) {
          'read' => running ? 'reading' : 'read',
          'edit' => running ? 'editing' : 'edited',
          'write' => running ? 'writing' : 'wrote',
          'create' => running ? 'creating' : 'created',
          'terminal' => running ? 'running' : 'run',
          'search' => running ? 'searching' : 'search',
          'todo' => running ? 'updating plan' : 'updated plan',
          _ => running
              ? 'using ${displayToolName(tool.name)}'
              : 'used ${displayToolName(tool.name)}',
        };
  if (target.isEmpty || action == 'updated plan' || action == 'updating plan') {
    return action;
  }
  return '$action $target';
}

String _toolTargetLabel(
  RuntimeTool tool,
  Map<String, dynamic> inputMap,
  Map<String, dynamic> outputMap,
) {
  final simple = simplifyToolName(tool.name);
  if (simple == 'terminal') {
    final command = toolCommand(tool.input).trim();
    return command.isEmpty
        ? ''
        : previewText(command, max: toolCommandCompactPreviewMax);
  }
  var path = _toolFilePath(inputMap, outputMap);
  if (path.isEmpty) {
    path = _patchToolFilePath(tool.input);
  }
  if (path.isEmpty) {
    path = _patchToolFilePath(tool.output);
  }
  if (path.isEmpty) {
    path = _embeddedToolFilePath(tool.input);
  }
  if (path.isEmpty) {
    path = _embeddedToolFilePath(tool.output);
  }
  if (path.isNotEmpty) {
    return basenamePath(path);
  }
  final query = _firstKnownToolString(inputMap, const [
    'query',
    'q',
    'pattern',
    'search',
    'url',
  ]).trim();
  if (query.isNotEmpty) {
    return previewText(query, max: 48);
  }
  if (simple == 'search') {
    final fallback = summarizeToolInput(tool.input);
    return fallback.isEmpty ? '' : previewText(fallback, max: 48);
  }
  return '';
}

String _titleCase(String value) {
  final trimmed = value.trim();
  if (trimmed.isEmpty) {
    return trimmed;
  }
  return trimmed[0].toUpperCase() + trimmed.substring(1);
}

String toolLineStatusText(RuntimeTool tool) {
  var meta = toolStatusMeta(tool).trim();
  final isTerminalStatus = meta == 'success' ||
      meta == 'failed' ||
      meta == 'fail' ||
      meta == 'failure';
  if (isTerminalStatus) {
    meta = '';
  } else if (meta.startsWith('success · ') ||
      meta.startsWith('failed · ') ||
      meta.startsWith('fail · ') ||
      meta.startsWith('failure · ')) {
    final separatorIndex = meta.indexOf(' · ');
    meta = separatorIndex >= 0 ? meta.substring(separatorIndex + 3).trim() : '';
  }
  if (meta.isNotEmpty) {
    return meta;
  }
  if (tool.running) {
    return 'running';
  }
  if (tool.isError) {
    return 'error';
  }
  return '';
}

bool toolLineSucceeded(RuntimeTool tool) {
  if (tool.running || toolLineFailed(tool)) {
    return false;
  }
  final label = _toolStatusLabel(tool, _decodeToolMap(tool.output)).trim();
  return label.isEmpty || label == 'success';
}

bool toolLineFailed(RuntimeTool tool) {
  if (tool.running) {
    return false;
  }
  final status = _toolStatusLabel(tool, _decodeToolMap(tool.output));
  if (status == 'success') {
    return false;
  }
  if (tool.isError) {
    return true;
  }
  return _toolStatusIsFailure(status);
}

bool _toolStatusIsFailure(String status) {
  final normalized = status.trim().toLowerCase();
  if (normalized.isEmpty || normalized == 'success') {
    return false;
  }
  if (normalized == 'timeout' ||
      normalized == 'idle_timeout' ||
      normalized == 'idle timeout' ||
      normalized == 'interrupted' ||
      normalized == 'error' ||
      normalized == 'failed' ||
      normalized == 'failure') {
    return true;
  }
  return normalized.startsWith('exit ') ||
      normalized.startsWith('exit_code:') ||
      normalized.startsWith('exit code');
}

String successStatusMeta(String statusText) {
  var text = statusText.trim();
  if (text == 'success' || text == 'succeeded' || text == 'successful') {
    return '';
  }
  if (text.startsWith('success · ')) {
    return text.substring('success · '.length).trim();
  }
  return text;
}

String toolLineSecondaryMeta(RuntimeTool tool, ToolLineSummary summary) {
  final meta = summary.meta.trim();
  if (meta.isEmpty) {
    return '';
  }
  final normalizedMeta = meta.toLowerCase();
  const terminalStatusLabels = {
    'success',
    'succeeded',
    'successful',
    'fail',
    'failed',
    'failure',
  };
  if (terminalStatusLabels.contains(normalizedMeta)) {
    return '';
  }
  for (final label in terminalStatusLabels) {
    final prefix = '$label · ';
    if (normalizedMeta.startsWith(prefix)) {
      return meta.substring(prefix.length).trim();
    }
  }
  final status = toolLineStatusText(tool);
  if (status.isEmpty) {
    return meta;
  }
  if (meta == status) {
    return '';
  }
  final prefix = '$status · ';
  if (meta.startsWith(prefix)) {
    return meta.substring(prefix.length).trim();
  }
  return meta;
}
