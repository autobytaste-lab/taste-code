// Extracted from presentation_helpers.dart to keep presentation helpers maintainable.
part of '../../main.dart';

class ToolLineSummary {
  const ToolLineSummary({
    required this.title,
    required this.meta,
    required this.filePath,
    required this.added,
    required this.removed,
    required this.color,
  });

  final String title;
  final String meta;
  final String filePath;
  final int added;
  final int removed;
  final Color color;
}

class ToolFriendlyDetail {
  const ToolFriendlyDetail({
    required this.label,
    required this.value,
    this.isError = false,
  });

  final String label;
  final String value;
  final bool isError;
}

class ToolDisplayGroup {
  const ToolDisplayGroup({
    required this.tools,
    required this.kind,
  });

  final List<RuntimeTool> tools;
  final ToolDisplayGroupKind kind;

  bool get exploring => kind == ToolDisplayGroupKind.exploring;
  bool get activity => kind == ToolDisplayGroupKind.activity;
  bool get independent => kind == ToolDisplayGroupKind.independent;
}

enum ToolDisplayGroupKind { exploring, activity, independent }

enum TurnActivityStatus { none, running, failed, success }

class TurnActivityToolDisplay {
  const TurnActivityToolDisplay({
    required this.tool,
    required this.summary,
    required this.title,
    required this.meta,
    required this.statusText,
    required this.status,
    required this.details,
  });

  final RuntimeTool tool;
  final ToolLineSummary summary;
  final String title;
  final String meta;
  final String statusText;
  final TurnActivityStatus status;
  final List<ToolFriendlyDetail> details;
}

class TurnActivitySummaryDisplay {
  const TurnActivitySummaryDisplay({
    required this.tools,
    required this.changedFiles,
    required this.toolCount,
    required this.changedFileCount,
    required this.added,
    required this.removed,
    required this.status,
    required this.collapsedLabel,
  });

  final List<TurnActivityToolDisplay> tools;
  final List<DiffFileSummary> changedFiles;
  final int toolCount;
  final int changedFileCount;
  final int added;
  final int removed;
  final TurnActivityStatus status;
  final String collapsedLabel;

  bool get hasActivity => toolCount > 0 || changedFileCount > 0;
}

bool shouldRenderStandaloneTurnSummary({
  required TurnToolSummary? summary,
  required bool hasToolActivity,
  required int toolLoopCount,
}) {
  if (summary == null || !summary.hasChanges) {
    return false;
  }
  if (!hasToolActivity) {
    return true;
  }
  return toolLoopCount != 1;
}

List<ToolDisplayGroup> groupToolDisplayItems(List<RuntimeTool> tools) {
  final groups = <ToolDisplayGroup>[];
  var pending = <RuntimeTool>[];
  ToolDisplayGroupKind? pendingKind;

  void flushPending() {
    if (pending.isEmpty || pendingKind == null) {
      return;
    }
    groups.add(ToolDisplayGroup(
      tools: List<RuntimeTool>.unmodifiable(pending),
      kind: pendingKind!,
    ));
    pending = <RuntimeTool>[];
    pendingKind = null;
  }

  void addPending(RuntimeTool tool, ToolDisplayGroupKind kind) {
    if (pendingKind != kind) {
      flushPending();
      pendingKind = kind;
    }
    pending.add(tool);
  }

  for (final tool in tools) {
    if (isIndependentTool(tool)) {
      flushPending();
      groups.add(ToolDisplayGroup(
        tools: [tool],
        kind: ToolDisplayGroupKind.independent,
      ));
      continue;
    }
    if (isExplorationTool(tool.name)) {
      addPending(tool, ToolDisplayGroupKind.exploring);
      continue;
    }
    addPending(tool, ToolDisplayGroupKind.activity);
  }
  flushPending();
  return groups;
}

TurnActivitySummaryDisplay buildTurnActivitySummaryDisplay({
  required List<RuntimeTool> tools,
  required TurnToolSummary? summary,
  String workspacePath = '',
}) {
  final toolDisplays = tools.map(_turnActivityToolDisplay).toList();
  final effectiveSummary = summary ??
      (tools.isEmpty
          ? null
          : buildTurnToolSummary(tools, workspacePath: workspacePath));
  final changedFiles =
      effectiveSummary?.changedFiles ?? const <DiffFileSummary>[];
  final added = effectiveSummary?.added ?? 0;
  final removed = effectiveSummary?.removed ?? 0;
  final status = _turnActivityStatus(tools);
  final collapsedLabel = _turnActivityCollapsedLabel(
    tools: toolDisplays,
    changedFileCount: changedFiles.length,
    added: added,
    removed: removed,
    status: status,
  );
  return TurnActivitySummaryDisplay(
    tools: List<TurnActivityToolDisplay>.unmodifiable(toolDisplays),
    changedFiles: List<DiffFileSummary>.unmodifiable(changedFiles),
    toolCount: tools.length,
    changedFileCount: changedFiles.length,
    added: added,
    removed: removed,
    status: status,
    collapsedLabel: collapsedLabel,
  );
}

TurnActivityToolDisplay _turnActivityToolDisplay(RuntimeTool tool) {
  final summary = buildToolLineSummary(tool);
  final status = _turnActivityToolStatus(tool);
  return TurnActivityToolDisplay(
    tool: tool,
    summary: summary,
    title: activityToolLabel(tool),
    meta: toolLineSecondaryMeta(tool, summary),
    statusText: toolLineStatusText(tool),
    status: status,
    details:
        List<ToolFriendlyDetail>.unmodifiable(buildToolFriendlyDetails(tool)),
  );
}

TurnActivityStatus _turnActivityStatus(List<RuntimeTool> tools) {
  if (tools.any((tool) => tool.running)) {
    return TurnActivityStatus.running;
  }
  if (tools.any(toolLineFailed)) {
    return TurnActivityStatus.failed;
  }
  if (tools.any(toolLineSucceeded)) {
    return TurnActivityStatus.success;
  }
  return TurnActivityStatus.none;
}

TurnActivityStatus _turnActivityToolStatus(RuntimeTool tool) {
  if (tool.running) {
    return TurnActivityStatus.running;
  }
  if (toolLineFailed(tool)) {
    return TurnActivityStatus.failed;
  }
  if (toolLineSucceeded(tool)) {
    return TurnActivityStatus.success;
  }
  return TurnActivityStatus.none;
}

String _turnActivityCollapsedLabel({
  required List<TurnActivityToolDisplay> tools,
  required int changedFileCount,
  required int added,
  required int removed,
  required TurnActivityStatus status,
}) {
  final parts = <String>[];
  if (tools.isNotEmpty) {
    final latest = tools.last.title.trim();
    parts.add(latest.isEmpty ? 'tool activity' : latest);
  }
  if (tools.length > 1) {
    parts.add(_countLabel(tools.length, 'tool', 'tools'));
  }
  if (changedFileCount > 0 && tools.isEmpty) {
    parts.add(_countLabel(changedFileCount, 'file changed', 'files changed'));
  }
  if (added > 0 || removed > 0) {
    parts.add('+$added -$removed');
  }
  final statusLabel = _turnActivityStatusLabel(status);
  if (statusLabel.isNotEmpty) {
    parts.add(statusLabel);
  }
  if (parts.isEmpty) {
    return '';
  }
  return parts.join(' · ');
}

String _turnActivityStatusLabel(TurnActivityStatus status) {
  return switch (status) {
    TurnActivityStatus.none => '',
    TurnActivityStatus.running => 'running',
    TurnActivityStatus.failed => 'failed',
    TurnActivityStatus.success => 'success',
  };
}

String _countLabel(int count, String singular, String plural) {
  return count == 1 ? '1 $singular' : '$count $plural';
}

bool isExplorationTool(String name) {
  final simple = simplifyToolName(name);
  return simple == 'read' || simple == 'search';
}

bool showToolRawDetailActions(RuntimeTool tool) {
  return simplifyToolName(tool.name) != 'search';
}

bool isIndependentTool(RuntimeTool tool) {
  return isFileChangeTool(tool) || isExecutionTool(tool);
}

bool isExecutionTool(RuntimeTool tool) {
  return simplifyToolName(tool.name) == 'terminal';
}

bool isFileChangeTool(RuntimeTool tool) {
  final simple = simplifyToolName(tool.name);
  if (simple == 'edit' ||
      simple == 'write' ||
      simple == 'create' ||
      simple == 'update') {
    return true;
  }
  if (_hasPatchChangeInput(tool.input)) {
    return true;
  }
  if (extractToolPatchPreviewLines(tool).isNotEmpty) {
    return true;
  }
  final totals = _toolChangeTotals(tool);
  return totals.added > 0 || totals.removed > 0;
}

String activityToolLabel(RuntimeTool tool) {
  return toolHumanLabel(tool);
}

String explorationToolLabel(RuntimeTool tool) => activityToolLabel(tool);

String extractToolRawDiff(RuntimeTool tool) {
  final outputMap = _decodeToolMap(tool.output);
  final gitDiff = _findNestedToolValue(outputMap, 'gitDiff');
  if (gitDiff is String && parseDiffFileSummaries(gitDiff).isNotEmpty) {
    return gitDiff;
  }
  if (parseDiffFileSummaries(tool.output).isNotEmpty) {
    return tool.output;
  }
  return '';
}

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
  final command = _toolCommand(tool.input);
  final statusMeta = toolStatusMeta(tool);
  final readableTitle = toolHumanLabel(tool);
  final title = readableTitle.isNotEmpty
      ? readableTitle
      : simple == 'terminal' && command.isNotEmpty
          ? 'Run ${previewText(command, max: 56)}'
          : hasFileChange
              ? '${_titleCase(patchVerb.isNotEmpty ? patchVerb : _fileToolVerb(simple, outputMap))} ${_basename(filePath.isEmpty ? summarizeToolInput(tool.input) : filePath)}'
              : hasFileTarget
                  ? '${_titleCase(_fileToolVerb(simple, outputMap))} ${_basename(filePath)}'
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
      ? _red
      : tool.running
          ? _blue
          : hasFileChange
              ? _yellow
              : _muted;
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
          _ => running ? 'working' : 'used tool',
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
    final command = _toolCommand(tool.input).trim();
    return command.isEmpty ? '' : previewText(command, max: 56);
  }
  var path = _toolFilePath(inputMap, outputMap);
  if (path.isEmpty) {
    path = _patchToolFilePath(tool.input);
  }
  if (path.isEmpty) {
    path = _patchToolFilePath(tool.output);
  }
  if (path.isNotEmpty) {
    return _basename(path);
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
  final meta = toolStatusMeta(tool).trim();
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

String _successStatusMeta(String statusText) {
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

List<DiffFileSummary> extractChangedFileSummaries(RuntimeTool tool) {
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
    return <String, dynamic>{};
  }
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

  final command = _toolCommand(tool.input);
  if (command.isNotEmpty) {
    add('command', command);
  }

  if (simple == 'search') {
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

String _toolCommand(String rawInput) {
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

const String _repairableToolFailurePrefix =
    'Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.';
const String _repairableToolFailureOutputMarker = 'Output:';

String terminalToolDisplayOutput(RuntimeTool tool) {
  if (!isExecutionTool(tool)) {
    return tool.output.trim().isNotEmpty ? tool.output : tool.input;
  }
  final outputMap = _terminalToolDisplayOutputMap(tool);
  if (outputMap.isNotEmpty) {
    final stdout = _firstKnownToolString(outputMap, const ['stdout']);
    final stderr = _nonLegacyTimeoutStderrLines(
      _firstKnownToolString(outputMap, const ['stderr']),
    ).join('\n');
    final error = _firstKnownToolString(outputMap, const [
      'error',
      'message',
      'detail',
    ]);
    final parts = <String>[
      if (stdout.trim().isNotEmpty) stdout.trimRight(),
      if (stderr.trim().isNotEmpty) stderr.trimRight(),
      if (error.trim().isNotEmpty) error.trimRight(),
    ];
    if (parts.isNotEmpty) {
      return parts.join('\n');
    }
    if (outputMap['noOutputExpected'] == true) {
      return '';
    }
  }

  final stripped = _stripRepairableToolFailureWrapper(tool.output);
  if (stripped.trim().isNotEmpty) {
    return stripped.trimRight();
  }
  return tool.output.trim().isNotEmpty ? tool.output : tool.input;
}

Map<String, dynamic> _terminalToolDisplayOutputMap(RuntimeTool tool) {
  if (!isExecutionTool(tool)) {
    return const <String, dynamic>{};
  }
  final direct = _decodeToolMap(tool.output);
  if (direct.isNotEmpty) {
    return direct;
  }
  final stripped = _stripRepairableToolFailureWrapper(tool.output);
  if (stripped.trim().isEmpty) {
    return const <String, dynamic>{};
  }
  final embedded = _decodeToolMap(stripped);
  if (embedded.isNotEmpty) {
    return embedded;
  }
  final jsonObject = _leadingJsonObjectText(stripped);
  if (jsonObject.isEmpty) {
    return const <String, dynamic>{};
  }
  return _decodeToolMap(jsonObject);
}

String _stripRepairableToolFailureWrapper(String raw) {
  final normalized = raw.replaceAll('\r\n', '\n').replaceAll('\r', '\n').trim();
  if (!normalized.startsWith(_repairableToolFailurePrefix)) {
    return '';
  }
  var body =
      normalized.substring(_repairableToolFailurePrefix.length).trimLeft();
  if (body.startsWith(_repairableToolFailureOutputMarker)) {
    body = body.substring(_repairableToolFailureOutputMarker.length).trimLeft();
  }
  final lines = body.split('\n');
  while (lines.isNotEmpty && _isRepairableToolFailureErrorLine(lines.last)) {
    lines.removeLast();
  }
  return lines.join('\n').trimRight();
}

bool _isRepairableToolFailureErrorLine(String line) {
  final trimmed = line.trim();
  if (trimmed.isEmpty) {
    return true;
  }
  final lower = trimmed.toLowerCase();
  return lower.startsWith('error: bash command failed') ||
      lower.startsWith('error: command failed') ||
      lower.startsWith('error: tool execution failed');
}

String _leadingJsonObjectText(String text) {
  final trimmed = text.trimLeft();
  if (!trimmed.startsWith('{')) {
    return '';
  }
  var depth = 0;
  var inString = false;
  var escaping = false;
  for (var index = 0; index < trimmed.length; index += 1) {
    final codeUnit = trimmed.codeUnitAt(index);
    if (inString) {
      if (escaping) {
        escaping = false;
      } else if (codeUnit == 0x5c) {
        escaping = true;
      } else if (codeUnit == 0x22) {
        inString = false;
      }
      continue;
    }
    if (codeUnit == 0x22) {
      inString = true;
    } else if (codeUnit == 0x7b) {
      depth += 1;
    } else if (codeUnit == 0x7d) {
      depth -= 1;
      if (depth == 0) {
        return trimmed.substring(0, index + 1);
      }
    }
  }
  return '';
}

String toolStatusMeta(RuntimeTool tool) {
  final outputMap = isExecutionTool(tool)
      ? _terminalToolDisplayOutputMap(tool)
      : _decodeToolMap(tool.output);
  final status = _toolStatusLabel(tool, outputMap);
  final duration = _toolDurationLabel(outputMap);
  return [
    if (status.isNotEmpty) status,
    if (duration.isNotEmpty) duration,
  ].join(' · ');
}

String _toolStatusLabel(RuntimeTool tool, Map<String, dynamic> outputMap) {
  if (tool.running) {
    return 'running';
  }
  if (_bashOutputLooksFailedDespiteLegacyTimeout(outputMap)) {
    return 'error';
  }
  if (_bashOutputLooksCompletedDespiteLegacyTimeout(outputMap)) {
    return 'success';
  }
  if (_bool(outputMap['interrupted'])) {
    final reason = _string(outputMap['returnCodeInterpretation'],
            fallback: _string(outputMap['return_code_interpretation']))
        .trim();
    return reason.isEmpty ? 'interrupted' : reason;
  }
  final interpretation = _string(outputMap['returnCodeInterpretation'],
          fallback: _string(outputMap['return_code_interpretation']))
      .trim();
  if (interpretation.startsWith('exit_code:')) {
    final code = interpretation.substring('exit_code:'.length).trim();
    return code == '0' ? 'success' : 'exit $code';
  }
  if (interpretation.isNotEmpty) {
    if (interpretation == 'ok' ||
        interpretation == 'done' ||
        interpretation == 'completed') {
      return 'success';
    }
    return interpretation.replaceAll('_', ' ');
  }
  final exitCode = _optionalInt(outputMap['exitCode']) ??
      _optionalInt(outputMap['exit_code']) ??
      _optionalInt(outputMap['returnCode']) ??
      _optionalInt(outputMap['return_code']);
  if (exitCode != null) {
    return exitCode == 0 ? 'success' : 'exit $exitCode';
  }
  if (simplifyToolName(tool.name) == 'terminal' &&
      _toolFailureEvidenceTextLooksLikeFailure(
        outputMap.isEmpty ? tool.output : _toolFailureEvidenceText(outputMap),
      )) {
    return 'error';
  }
  if (tool.isError) {
    return 'error';
  }
  final status = _string(outputMap['status']).trim().toLowerCase();
  if (status.isNotEmpty) {
    if (status == 'ok' || status == 'done' || status == 'completed') {
      return 'success';
    }
    return status;
  }
  if (tool.output.trim().isNotEmpty) {
    return 'success';
  }
  return '';
}

bool _bashOutputLooksCompletedDespiteLegacyTimeout(
  Map<String, dynamic> outputMap,
) {
  if (!_bool(outputMap['interrupted'])) {
    return false;
  }
  final reason = _string(outputMap['returnCodeInterpretation'],
          fallback: _string(outputMap['return_code_interpretation']))
      .trim()
      .toLowerCase();
  if (!_isLegacyTimeoutReason(reason)) {
    return false;
  }
  if (_bashOutputLooksFailedDespiteLegacyTimeout(outputMap)) {
    return false;
  }
  final stdout = _string(outputMap['stdout']).trim();
  if (stdout.isEmpty) {
    return false;
  }
  return _nonLegacyTimeoutStderrLines(_string(outputMap['stderr'])).isEmpty;
}

bool _bashOutputLooksFailedDespiteLegacyTimeout(
  Map<String, dynamic> outputMap,
) {
  if (!_bool(outputMap['interrupted'])) {
    return false;
  }
  final reason = _string(outputMap['returnCodeInterpretation'],
          fallback: _string(outputMap['return_code_interpretation']))
      .trim()
      .toLowerCase();
  if (!_isLegacyTimeoutReason(reason)) {
    return false;
  }
  return _toolFailureEvidenceTextLooksLikeFailure(
    _toolFailureEvidenceText(outputMap),
  );
}

bool _isLegacyTimeoutReason(String reason) {
  return reason == 'timeout' ||
      reason == 'idle_timeout' ||
      reason == 'idle timeout';
}

List<String> _nonLegacyTimeoutStderrLines(String stderr) {
  final lines = stderr
      .split('\n')
      .map((line) => line.trimRight())
      .where((line) => line.trim().isNotEmpty)
      .toList();
  return [
    for (final line in lines)
      if (!_isLegacyTimeoutMarker(line)) line,
  ];
}

bool _isLegacyTimeoutMarker(String text) {
  final lower = text.trim().toLowerCase();
  return lower == 'command interrupted: timeout' ||
      lower == 'command interrupted: idle_timeout' ||
      lower == 'command interrupted: idle timeout' ||
      lower == 'command exceeded timeout' ||
      lower.startsWith('command exceeded timeout of ');
}

String _toolFailureEvidenceText(Map<String, dynamic> outputMap) {
  return [
    _string(outputMap['stdout']),
    _nonLegacyTimeoutStderrLines(_string(outputMap['stderr'])).join('\n'),
    _string(outputMap['error']),
    _string(outputMap['message']),
    _string(outputMap['detail']),
  ].where((item) => item.trim().isNotEmpty).join('\n');
}

bool _toolFailureEvidenceTextLooksLikeFailure(String text) {
  final lower = text.toLowerCase();
  if (lower.trim().isEmpty) {
    return false;
  }
  return lower.contains('traceback (most recent call last)') ||
      lower.contains('filenotfounderror') ||
      lower.contains('modulenotfounderror') ||
      lower.contains('permissionerror') ||
      lower.contains('syntaxerror') ||
      lower.contains('systemexit') ||
      lower.contains('target block not found') ||
      lower.contains('no such file or directory') ||
      lower.contains('file not found');
}

String _toolDurationLabel(Map<String, dynamic> outputMap) {
  final durationMs = _optionalInt(outputMap['durationMs']) ??
      _optionalInt(outputMap['duration_ms']) ??
      _optionalInt(outputMap['elapsedMs']) ??
      _optionalInt(outputMap['elapsed_ms']);
  if (durationMs == null || durationMs <= 0) {
    return '';
  }
  if (durationMs < 1000) {
    return '${durationMs}ms';
  }
  final seconds = durationMs / 1000;
  return seconds >= 10
      ? '${seconds.toStringAsFixed(0)}s'
      : '${seconds.toStringAsFixed(1)}s';
}

int? _optionalInt(Object? value) {
  if (value == null) {
    return null;
  }
  if (value is int) {
    return value;
  }
  if (value is num) {
    return value.toInt();
  }
  return int.tryParse(value.toString());
}

String _firstKnownToolString(Map<String, dynamic> map, List<String> keys) {
  for (final key in keys) {
    final value = _string(map[key]).trim();
    if (value.isNotEmpty) {
      return value;
    }
  }
  for (final key in keys) {
    final value = _findNestedToolValue(map, key);
    final text = _string(value).trim();
    if (text.isNotEmpty) {
      return text;
    }
  }
  return '';
}

String _friendlyToolValue(Object? value) {
  if (value == null) {
    return '';
  }
  if (value is String) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      return '';
    }
    return trimmed;
  }
  if (value is num || value is bool) {
    return value.toString();
  }
  if (value is List) {
    if (value.isEmpty) {
      return '';
    }
    return value.take(6).map(_friendlyToolValue).where((item) {
      return item.trim().isNotEmpty;
    }).join('\n');
  }
  if (value is Map) {
    final map = _jsonMap(value);
    for (final key in const ['message', 'summary', 'status', 'path', 'name']) {
      final text = _string(map[key]).trim();
      if (text.isNotEmpty) {
        return text;
      }
    }
    return '${map.length} fields';
  }
  return value.toString();
}

String toolFullData(RuntimeTool tool) {
  return formatToolFriendlyDetails(tool);
}
