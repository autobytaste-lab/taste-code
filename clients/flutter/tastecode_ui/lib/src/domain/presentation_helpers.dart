// Extracted from main.dart to keep UI components and runtime models maintainable.
import 'dart:convert';
import 'dart:io' as io;
import 'dart:math' as math;

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../app/toast.dart';
import '../data/diff_models.dart';
import '../data/runtime_models.dart';
import '../data/sidebar_project.dart';
import '../data/todo_models.dart';
import '../data/turn_summary.dart';
import '../design/tokens.dart';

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
    this.activeToolLoop = false,
  });

  final List<TurnActivityToolDisplay> tools;
  final List<DiffFileSummary> changedFiles;
  final int toolCount;
  final int changedFileCount;
  final int added;
  final int removed;
  final TurnActivityStatus status;
  final String collapsedLabel;
  final bool activeToolLoop;

  bool get hasActivity => toolCount > 0 || changedFileCount > 0;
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
  bool activeToolLoop = false,
}) {
  final toolDisplays = tools.map(_turnActivityToolDisplay).toList();
  final effectiveSummary = summary ??
      (tools.isEmpty
          ? null
          : buildTurnToolSummary(tools, workspacePath: workspacePath));
  final changedFiles =
      effectiveSummary?.changedFiles ?? const <DiffFileSummary>[];
  final added = effectiveSummary?.totalAdded ?? 0;
  final removed = effectiveSummary?.totalRemoved ?? 0;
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
    activeToolLoop: activeToolLoop,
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
  if (changedFileCount > 0) {
    parts.add(_countLabel(changedFileCount, 'file changed', 'files changed'));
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

bool isBashToolCall(RuntimeTool tool) {
  final name = tool.name.trim().toLowerCase();
  return name == 'bash' ||
      name.endsWith('.bash') ||
      name.endsWith('/bash') ||
      name.contains('bash tool') ||
      name.contains('bash_tool');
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
          ? 'Run ${previewText(command, max: 56)}'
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
    return command.isEmpty ? '' : previewText(command, max: 56);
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
  return tool.output.trim().isNotEmpty ? tool.output : '';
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
    return '';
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
    return code == '0' ? '' : 'exit $code';
  }
  if (interpretation.isNotEmpty) {
    if (interpretation == 'ok' ||
        interpretation == 'done' ||
        interpretation == 'completed') {
      return '';
    }
    return interpretation.replaceAll('_', ' ');
  }
  final exitCode = _optionalInt(outputMap['exitCode']) ??
      _optionalInt(outputMap['exit_code']) ??
      _optionalInt(outputMap['returnCode']) ??
      _optionalInt(outputMap['return_code']);
  if (exitCode != null) {
    return exitCode == 0 ? '' : 'exit $exitCode';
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
      return '';
    }
    return status;
  }
  if (tool.output.trim().isNotEmpty) {
    return '';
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

String formatChatConversationTranscript(ChatConversation chat) {
  final messages = chat.messages.where(_chatMessageHasTranscriptContent);
  if (messages.isEmpty) {
    return '';
  }
  final lines = <String>[
    '# ${chat.resolvedTitle}',
    if (chat.workspacePath.trim().isNotEmpty)
      'Workspace: ${chat.workspacePath}',
    'Messages: ${chat.userCount} user / ${chat.assistantCount} assistant',
    '',
  ];
  for (final message in messages) {
    final role = message.role == MessageRole.user ? 'User' : 'Assistant';
    lines.add('## $role');
    final body = formatChatMessageTranscript(message).trimRight();
    if (body.isNotEmpty) {
      lines.add(body);
    }
    lines.add('');
  }
  return '${lines.join('\n').trimRight()}\n';
}

String formatChatMessageCopyText(ChatMessage message) {
  if (message.role == MessageRole.user) {
    return chatEndUserDisplayText(message.text).trimRight();
  }
  return message.copyText.trimRight();
}

Future<void> copyChatMessageText(
  BuildContext context,
  ChatMessage message,
) async {
  final text = formatChatMessageCopyText(message).trimRight();
  if (text.trim().isEmpty) {
    showTasteCodeToast(context, 'Nothing to copy');
    return;
  }
  await Clipboard.setData(ClipboardData(text: text));
  if (!context.mounted) {
    return;
  }
  final label =
      message.role == MessageRole.user ? 'Prompt copied' : 'Response copied';
  showTasteCodeToast(context, label);
}

bool _chatMessageHasTranscriptContent(ChatMessage message) {
  if (message.role == MessageRole.user) {
    return message.text.trim().isNotEmpty;
  }
  for (final element in message.displayElements) {
    switch (element.kind) {
      case ConversationElementKind.steerPrompt:
      case ConversationElementKind.text:
        if (element.text.trim().isNotEmpty) {
          return true;
        }
        break;
      case ConversationElementKind.steerPrompt:
        break;
      case ConversationElementKind.reasoning:
        break;
      case ConversationElementKind.tool:
        if (element.tool != null) {
          return true;
        }
        break;
      case ConversationElementKind.ask:
        if (element.ask != null) {
          return true;
        }
        break;
    }
  }
  return false;
}

String formatChatMessageTranscript(ChatMessage message) {
  if (message.role == MessageRole.user) {
    return chatEndUserDisplayText(message.text).trimRight();
  }
  final lines = <String>[];
  for (final element in message.displayElements) {
    switch (element.kind) {
      case ConversationElementKind.steerPrompt:
      case ConversationElementKind.text:
        final text = element.text.trimRight();
        if (text.isNotEmpty) {
          lines.add(text);
        }
        break;
      case ConversationElementKind.steerPrompt:
        break;
      case ConversationElementKind.reasoning:
        break;
      case ConversationElementKind.tool:
        final tool = element.tool;
        if (tool != null) {
          lines.add(_formatTranscriptToolLine(tool));
        }
        break;
      case ConversationElementKind.ask:
        final ask = element.ask;
        if (ask != null) {
          lines.add(_formatTranscriptAsk(ask));
        }
        break;
    }
  }
  return lines.where((line) => line.trim().isNotEmpty).join('\n\n');
}

String _formatTranscriptToolLine(RuntimeTool tool) {
  final summary = buildToolLineSummary(tool);
  final parts = <String>[
    summary.title,
    if (summary.meta.trim().isNotEmpty) summary.meta.trim(),
    if (summary.added > 0 || summary.removed > 0)
      '+${summary.added} -${summary.removed}',
    if (summary.filePath.trim().isNotEmpty) summary.filePath.trim(),
  ];
  return '- Tool: ${parts.where((part) => part.trim().isNotEmpty).join(' · ')}';
}

String _formatTranscriptAsk(RuntimeAsk ask) {
  final lines = <String>[
    'Question: ${ask.question.trim()}',
    if (ask.options.isNotEmpty) 'Options: ${ask.options.join(', ')}',
    if (ask.answered && ask.answer.trim().isNotEmpty)
      'Answer: ${ask.answer.trim()}',
  ];
  return lines.where((line) => line.trim().isNotEmpty).join('\n');
}

Future<void> copyToolFullData(BuildContext context, RuntimeTool tool) async {
  await Clipboard.setData(ClipboardData(text: toolFullData(tool)));
  if (!context.mounted) {
    return;
  }
  showTasteCodeToast(context, 'Tool details copied');
}

String formatToolFriendlyDetails(RuntimeTool tool) {
  final summary = buildToolLineSummary(tool);
  final completedLegacyTimeout = _bashOutputLooksCompletedDespiteLegacyTimeout(
      _decodeToolMap(tool.output));
  final lines = <String>[
    summary.title,
    if (tool.running) 'status: running',
    if (tool.isError && !completedLegacyTimeout) 'status: failed',
  ];
  for (final detail in buildToolFriendlyDetails(tool)) {
    lines.add('${detail.label}: ${detail.value}');
  }
  return lines.join('\n');
}

Future<void> copyDeveloperLogEntry(
  BuildContext context,
  RuntimeLogEntry entry,
) async {
  await Clipboard.setData(ClipboardData(text: formatDeveloperLogEntry(entry)));
  if (!context.mounted) {
    return;
  }
  showTasteCodeToast(context, 'Log line copied');
}

Future<void> copyDeveloperLogs(
  BuildContext context,
  List<RuntimeLogEntry> logs,
) async {
  await Clipboard.setData(ClipboardData(text: formatDeveloperLogs(logs)));
  if (!context.mounted) {
    return;
  }
  showTasteCodeToast(context, '${logs.length} log lines copied');
}

String formatDeveloperLogs(List<RuntimeLogEntry> logs) {
  return logs.map(formatDeveloperLogEntry).join('\n\n---\n\n');
}

String formatRuntimeUIErrorSummary(RuntimeUIErrorSummary summary) {
  final first = summary.errors.isEmpty ? null : summary.errors.first;
  final lines = <String>[
    '',
    'TasteCode UI telemetry captured ${summary.count} error${summary.count == 1 ? '' : 's'} after this turn.',
  ];
  if (first != null) {
    final surface = [
      if (first.kind.trim().isNotEmpty) first.kind.trim(),
      if (first.context.trim().isNotEmpty) first.context.trim(),
      if (first.library.trim().isNotEmpty) first.library.trim(),
    ].join(' / ');
    lines.add('First error: ${first.message}');
    if (surface.trim().isNotEmpty) {
      lines.add('Surface: $surface');
    }
  }
  if (summary.suggestedPrompt.trim().isNotEmpty) {
    lines.add('');
    lines.add('Improvement prompt: ${summary.suggestedPrompt}');
  }
  lines.add('');
  return lines.join('\n');
}

String formatDeveloperLogSource(RuntimeLogSource source) {
  final parts = <String>[
    source.kind,
    source.exists ? 'ok' : 'missing',
    source.path,
    if (source.exists) '${source.size} bytes',
    if (source.modified.trim().isNotEmpty) 'modified ${source.modified}',
    if (source.error.trim().isNotEmpty) 'error ${source.error}',
  ];
  return parts.where((part) => part.trim().isNotEmpty).join(' · ');
}

String formatDeveloperLogEntry(RuntimeLogEntry entry) {
  final fields = <String>[
    if (entry.timestamp.trim().isNotEmpty) 'timestamp: ${entry.timestamp}',
    if (entry.level.trim().isNotEmpty) 'level: ${entry.level}',
    if (entry.kind.trim().isNotEmpty) 'kind: ${entry.kind}',
    if (entry.source.trim().isNotEmpty) 'source: ${entry.source}',
    if (entry.chatId.trim().isNotEmpty) 'chat: ${entry.chatId}',
    if (entry.sessionId.trim().isNotEmpty) 'session: ${entry.sessionId}',
    if (entry.message.trim().isNotEmpty) 'message: ${entry.message}',
    if (entry.error.trim().isNotEmpty) 'error: ${entry.error}',
    for (final item in entry.fields.entries) '${item.key}: ${item.value}',
    if (entry.line.trim().isNotEmpty) 'raw: ${entry.line}',
  ];
  return fields.join('\n');
}

String developerLogScopeLabel(
  RuntimeLogScope scope,
  int sourceCount,
  int visibleLogCount,
  int totalLogCount,
) {
  final parts = <String>[
    if (scope.chatId.trim().isNotEmpty)
      'chat ${previewText(scope.chatId, max: 18)}',
    if (scope.sessionId.trim().isNotEmpty)
      'session ${previewText(scope.sessionId, max: 18)}',
    '$sourceCount sources',
    '$visibleLogCount/$totalLogCount lines',
  ];
  return parts.join(' · ');
}

String developerLogIssueSummary(RuntimeLogEntry entry) {
  if (entry.error.trim().isNotEmpty) {
    return entry.error.trim();
  }
  final message = entry.message.trim();
  if (message.isNotEmpty) {
    return message;
  }
  return previewText(entry.line, max: 180);
}

String developerLogContextSummary(RuntimeLogEntry entry) {
  final preferred = <String>[];
  for (final key in const [
    'tool',
    'tool_name',
    'command',
    'path',
    'file',
    'cwd',
    'provider',
    'model',
    'status',
    'duration_ms',
    'exit_code',
  ]) {
    final value = entry.fields[key]?.trim() ?? '';
    if (value.isNotEmpty) {
      preferred.add('$key: $value');
    }
  }
  if (entry.chatId.trim().isNotEmpty) {
    preferred.add('chat: ${entry.chatId}');
  }
  if (entry.sessionId.trim().isNotEmpty) {
    preferred.add('session: ${entry.sessionId}');
  }
  return preferred.take(6).join(' · ');
}

String formatDeveloperLogKind(String kind) {
  switch (kind.trim().toLowerCase()) {
    case 'process':
      return 'runtime';
    case 'session':
      return 'chat session';
    case 'trace':
      return 'trace';
    case 'custom':
      return 'custom';
    default:
      return kind.trim().isEmpty ? 'log' : kind.trim();
  }
}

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
  if (_isTeamCreateTool(tool.name)) {
    return _teamCreateUserReport(parsed);
  }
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
      backgroundColor: context.tcPalette.surface,
      title: Text(
        buildToolLineSummary(tool).title,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
            color: context.tcPalette.text, fontSize: tcToolCallFontSize),
      ),
      content: SizedBox(
        width: 720,
        height: 520,
        child: Container(
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: const Color(0xff11151f),
            borderRadius: BorderRadius.circular(8),
            border: Border.all(color: context.tcPalette.line),
          ),
          child: SingleChildScrollView(
            child: SelectableText(
              data,
              style: const TextStyle(
                color: tcTerminalText,
                fontSize: tcToolCallFontSize,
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
            style: TextStyle(fontSize: tcToolCallFontSize),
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
              status: todoStatusFromString(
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
    return '$verb ${basenamePath(meta)}';
  }
  return name;
}

String displayToolName(String raw) {
  final trimmed = raw.trim();
  return trimmed.isEmpty ? 'tool' : trimmed;
}

bool _isTeamCreateTool(String raw) {
  final compact = raw.trim().toLowerCase().replaceAll(RegExp(r'[\s_-]+'), '');
  return compact == 'teamcreate';
}

String _teamCreateUserReport(Map<String, dynamic> outputMap) {
  final explicit =
      _firstKnownToolString(outputMap, const ['user_report', 'userReport']);
  if (explicit.trim().isNotEmpty) {
    return explicit.trim();
  }
  final agentCount = _firstKnownToolInt(outputMap, const [
    'agent_count',
    'agentCount',
    'launched_agent_count',
    'launchedAgentCount',
    'planned_agent_count',
    'plannedAgentCount',
  ]);
  final teamName =
      _firstKnownToolString(outputMap, const ['name', 'team_name', 'teamName'])
          .trim();
  final subject = teamName.isEmpty ? 'Team' : teamName;
  if (agentCount != null && agentCount > 0) {
    return '$subject started with $agentCount agent${agentCount == 1 ? '' : 's'}. You can monitor progress in the sidebar.';
  }
  if (outputMap.isNotEmpty) {
    return '$subject started. You can monitor progress in the sidebar.';
  }
  return '';
}

int? _firstKnownToolInt(Map<String, dynamic> map, List<String> keys) {
  for (final key in keys) {
    final value = _optionalInt(map[key]);
    if (value != null) {
      return value;
    }
  }
  for (final key in keys) {
    final value = _optionalInt(_findNestedToolValue(map, key));
    if (value != null) {
      return value;
    }
  }
  return null;
}

String simplifyToolName(String raw) {
  final name = raw.trim().toLowerCase();
  if (name.contains('todo') || name.contains('plan')) {
    return 'todo';
  }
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

enum ArtifactOpenAction {
  browserTab,
  externalBrowser,
  finder,
  terminal,
  vscode,
  copyPath
}

class ArtifactFileLink {
  const ArtifactFileLink({
    required this.displayPath,
    required this.reviewPath,
    required this.absolutePath,
  });

  factory ArtifactFileLink.fromPath(String path, String workspacePath) {
    final reviewPath = artifactReviewPath(path, workspacePath);
    final displayPath = reviewPath.trim().isEmpty ? path.trim() : reviewPath;
    return ArtifactFileLink(
      displayPath: displayPath,
      reviewPath: reviewPath,
      absolutePath: artifactAbsolutePath(path, workspacePath),
    );
  }

  final String displayPath;
  final String reviewPath;
  final String absolutePath;
}

Future<void> showArtifactLinkMenu(
  BuildContext context,
  Offset position,
  ArtifactFileLink link,
  Future<void> Function(String path, ArtifactOpenAction action) onOpenArtifact,
) async {
  final selected = await showMenu<ArtifactOpenAction>(
    context: context,
    position: RelativeRect.fromLTRB(
      position.dx,
      position.dy,
      position.dx,
      position.dy,
    ),
    color: context.tcPalette.surface,
    items: [
      if (isBrowserPreviewablePath(link.reviewPath)) ...const [
        PopupMenuItem(
          value: ArtifactOpenAction.browserTab,
          child: ArtifactMenuRow(
            icon: Icons.web_asset_outlined,
            label: 'Open in browser tab',
          ),
        ),
        PopupMenuItem(
          value: ArtifactOpenAction.externalBrowser,
          child: ArtifactMenuRow(
            icon: Icons.open_in_browser,
            label: 'Open in external browser',
          ),
        ),
        PopupMenuDivider(),
      ],
      const PopupMenuItem(
        value: ArtifactOpenAction.finder,
        child: ArtifactMenuRow(
          icon: Icons.folder_open_outlined,
          label: 'Reveal in Finder',
        ),
      ),
      const PopupMenuItem(
        value: ArtifactOpenAction.terminal,
        child: ArtifactMenuRow(
          icon: Icons.terminal,
          label: 'Open in Terminal',
        ),
      ),
      const PopupMenuItem(
        value: ArtifactOpenAction.vscode,
        child: ArtifactMenuRow(
          icon: Icons.code,
          label: 'Open in VS Code',
        ),
      ),
      const PopupMenuDivider(),
      const PopupMenuItem(
        value: ArtifactOpenAction.copyPath,
        child: ArtifactMenuRow(
          icon: Icons.copy,
          label: 'Copy path',
        ),
      ),
    ],
  );
  if (selected == null) {
    return;
  }
  await onOpenArtifact(link.reviewPath, selected);
}

class ArtifactMenuRow extends StatelessWidget {
  const ArtifactMenuRow({
    super.key,
    required this.icon,
    required this.label,
  });

  final IconData icon;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(icon, size: 16, color: context.tcPalette.muted),
        const SizedBox(width: 10),
        Text(
          label,
          style: TextStyle(
            color: context.tcPalette.text,
            fontSize: 13,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ],
    );
  }
}

double contextProgressPercent({required int used, required int max}) {
  if (max <= 0) {
    return 0;
  }
  return (used / max).clamp(0.0, 1.0).toDouble();
}

String formatContextUsage({
  required int used,
  required int max,
  bool overLimit = false,
}) {
  final clamped = displayContextUsed(used: used, max: max);
  final suffix = overLimit || (max > 0 && used > max) ? '+' : '';
  return '${formatContextTokens(clamped)}$suffix';
}

bool runtimeContextDisplayChanged(
  RuntimeContext previous,
  RuntimeContext next,
) {
  if (previous.max != next.max || previous.overLimit != next.overLimit) {
    return true;
  }
  if (next.overLimit) {
    return false;
  }
  if (next.max > 0) {
    return _contextProgressBucket(previous.used, previous.max) !=
        _contextProgressBucket(next.used, next.max);
  }

  // Unknown-window providers only show the used token count. Keep updates coarse
  // so high-frequency context events cannot rebuild the whole chat on every
  // small accounting change.
  return (previous.rawUsed - next.rawUsed).abs() >= 1024;
}

int _contextProgressBucket(int used, int max) {
  if (max <= 0) {
    return 0;
  }
  final clampedUsed = displayContextUsed(used: used, max: max);
  final percentage = ((clampedUsed * 100) ~/ max).clamp(0, 100);
  // Coarse buckets for large windows to avoid excessive rebuilds.
  // At 256k, 5% buckets give ~20 bands; at 128k+ use 2%, below that use 1%.
  final bucketSize = max >= 256000 ? 5 : (max >= 128000 ? 2 : 1);
  return percentage - (percentage % bucketSize);
}

String formatRuntimeContextOverLimitNotice(RuntimeContext context) {
  if (!context.overLimit || context.max <= 0) {
    return '';
  }
  final rawUsed = math.max(context.rawUsed, context.used);
  return 'Context warning: context window over limit '
      '(${formatContextTokens(rawUsed)} used, limit '
      '${formatContextTokens(context.max)}). The runtime may compact '
      'automatically before continuing.';
}

String formatRuntimeCompactionNotice(
  RuntimeCompaction compaction, {
  bool continuing = true,
}) {
  final details = <String>[];
  if (compaction.beforeTokens > 0 && compaction.afterTokens > 0) {
    details.add(
      '${formatContextTokens(compaction.beforeTokens)} -> '
      '${formatContextTokens(compaction.afterTokens)}',
    );
  } else if (compaction.afterTokens > 0) {
    details.add('${formatContextTokens(compaction.afterTokens)} after');
  }
  if (compaction.removedMessageCount > 0) {
    final suffix = compaction.removedMessageCount == 1 ? '' : 's';
    details.add('removed ${compaction.removedMessageCount} message$suffix');
  }
  final tail = continuing ? '; continuing...' : '';
  if (details.isEmpty) {
    return 'context compacted$tail';
  }
  return 'context compacted (${details.join('; ')})$tail';
}

RuntimeContext? freshChatRuntimeContext(RuntimeSession? session) {
  if (session == null) {
    return null;
  }
  return RuntimeContext(used: 0, max: session.contextMax);
}

String newLocalChatId(int sequence, {DateTime? now}) {
  final timestamp = (now ?? DateTime.now()).microsecondsSinceEpoch;
  return 'local-$timestamp-$sequence';
}

String formatContextTokens(int tokens) {
  if (tokens >= 1000000) {
    final value = tokens / 1000000;
    return '${value.toStringAsFixed(value >= 10 ? 0 : 1)}m';
  }
  if (tokens >= 1000) {
    return '${(tokens / 1000).round()}k';
  }
  return tokens.toString();
}

String assistantTurnStatusLabel(ChatMessage message, DateTime now) {
  final durationText = formatTurnDuration(message.elapsed(now));
  if (!message.turnDone) {
    return 'Working for $durationText';
  }
  return 'Worked for $durationText';
}

String sentenceCase(String value) {
  final trimmed = value.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  return trimmed[0].toUpperCase() + trimmed.substring(1);
}

String finishReasonDisplayText(String reason) {
  final compact = reason.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact.isEmpty) {
    return '';
  }
  return previewText(compact, max: 72);
}

String formatConversationMessageTimestamp(ChatMessage message) {
  return formatConversationDateTime(message.startedAt);
}

String formatConversationDateTime(DateTime value) {
  final local = value.toLocal();
  final year = local.year.toString().padLeft(4, '0');
  final month = local.month.toString().padLeft(2, '0');
  final day = local.day.toString().padLeft(2, '0');
  final hour = local.hour.toString().padLeft(2, '0');
  final minute = local.minute.toString().padLeft(2, '0');
  return '$year-$month-$day $hour:$minute';
}

String formatTurnDuration(Duration duration) {
  if (duration.isNegative) {
    duration = Duration.zero;
  }
  final milliseconds = duration.inMilliseconds;
  if (milliseconds < 1000) {
    return '${milliseconds}ms';
  }
  if (duration.inMinutes < 1) {
    return '${(milliseconds / 1000).toStringAsFixed(1)}s';
  }
  if (duration.inHours < 1) {
    return '${duration.inMinutes}m ${duration.inSeconds.remainder(60)}s';
  }
  return '${duration.inHours}h ${duration.inMinutes.remainder(60)}m';
}

List<String> extractToolPaths(String raw) {
  final paths = <String>{};
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return const [];
  }
  try {
    _collectPaths(jsonDecode(trimmed), paths);
  } catch (_) {
    for (final match in RegExp(
      r'((?:[\w.-]+/)+[\w.@-]+\.[A-Za-z0-9]+)',
    ).allMatches(trimmed)) {
      paths.add(match.group(1)!);
    }
  }
  return paths.take(12).toList();
}

List<ArtifactFileLink> extractArtifactFileLinks(
  String raw,
  String workspacePath,
) {
  final links = <ArtifactFileLink>[];
  final seen = <String>{};
  for (final candidate in extractArtifactFilePathCandidates(raw)) {
    final link = ArtifactFileLink.fromPath(candidate, workspacePath);
    final key = normalizeArtifactComparePath(link.reviewPath);
    if (key.isEmpty || !seen.add(key)) {
      continue;
    }
    links.add(link);
  }
  return links.take(12).toList(growable: false);
}

List<String> extractArtifactFilePathCandidates(String raw) {
  final text = raw.trim();
  if (text.isEmpty) {
    return const [];
  }
  final candidates = <String>{};
  for (final match in RegExp(
    r'''(?:(?:/[^\s`"'<>()\[\]{}]+)|(?:(?:\.{1,2}/)?(?:[\w.-]+/)+[^\s`"'<>()\[\]{}]+))''',
  ).allMatches(text)) {
    if (match.start >= 1 && text.substring(0, match.start).endsWith(':')) {
      continue;
    }
    final value = cleanArtifactCandidate(match.group(0) ?? '');
    if (looksLikeArtifactFilePath(value)) {
      candidates.add(value);
    }
  }
  return candidates.toList(growable: false);
}

String cleanArtifactCandidate(String raw) {
  var value = raw.trim();
  while (value.isNotEmpty && RegExp(r'''[.,;:!?'"`\])}>]$''').hasMatch(value)) {
    value = value.substring(0, value.length - 1).trimRight();
  }
  return value;
}

bool looksLikeArtifactFilePath(String value) {
  final path = value.trim();
  if (path.isEmpty || _looksLikeExternalLink(path)) {
    return false;
  }
  if (path.contains('://') || path.startsWith('//')) {
    return false;
  }
  final base = basenamePath(path).toLowerCase();
  if (base.isEmpty || base == '.' || base == '..') {
    return false;
  }
  if (base == 'dockerfile' || base == 'makefile') {
    return true;
  }
  return RegExp(
    r'''\.(go|dart|ts|tsx|js|jsx|mjs|cjs|py|md|json|yaml|yml|toml|rs|css|scss|sass|html|htm|sh|bash|zsh|fish|txt|lock|sql|xml|swift|kt|kts|java|c|cc|cpp|h|hpp|rb|php|vue|svelte|env|gradle|plist|proto|graphql|gql|png|jpg|jpeg|gif|webp|bmp|heic|heif|svg|pdf|csv|mp4|mov|webm|mp3|wav|m4a|srt|vtt)$''',
  ).hasMatch(base);
}

bool isMarkdownArtifactPath(String path) {
  return basenamePath(path).toLowerCase().endsWith('.md');
}

bool _looksLikeExternalLink(String value) {
  final lower = value.trim().toLowerCase();
  return lower.startsWith('http://') ||
      lower.startsWith('https://') ||
      lower.startsWith('mailto:') ||
      lower.startsWith('tel:');
}

bool isHttpUrl(String value) {
  final uri = Uri.tryParse(value.trim());
  return uri != null && (uri.scheme == 'http' || uri.scheme == 'https');
}

bool isBrowserPreviewablePath(String path) {
  final base = basenamePath(path).toLowerCase();
  return base.endsWith('.html') || base.endsWith('.htm');
}

bool isBrowserPreviewableTarget(String value) {
  final target = value.trim();
  return isHttpUrl(target) || isBrowserPreviewablePath(target);
}

Uri browserUriForTarget(String target, String workspacePath) {
  final value = target.trim();
  if (isHttpUrl(value)) {
    return Uri.parse(value);
  }
  return Uri.file(artifactAbsolutePath(value, workspacePath));
}

String markdownArtifactPath(String href, String workspacePath) {
  final value = href.trim();
  if (value.isEmpty || _looksLikeExternalLink(value)) {
    return '';
  }
  if (value.startsWith('artifact://')) {
    final encoded = value.substring('artifact://'.length);
    return Uri.decodeComponent(encoded);
  }
  final path = cleanArtifactCandidate(value);
  return looksLikeArtifactFilePath(path)
      ? artifactReviewPath(path, workspacePath)
      : '';
}

String artifactAbsolutePath(String path, String workspacePath) {
  var value = cleanArtifactCandidate(path).replaceAll('\\', '/');
  if (value.isEmpty) {
    return '';
  }
  if (value.startsWith('~/') && !kIsWeb) {
    final home = io.Platform.environment['HOME'] ?? '';
    if (home.isNotEmpty) {
      value = joinWorkspacePath(home, [value.substring(2)]);
    }
  }
  final isWindowsAbsolute = RegExp(r'^[A-Za-z]:[\\/]').hasMatch(value);
  if (value.startsWith('/') || isWindowsAbsolute) {
    return normalizeWorkspacePath(value);
  }
  final workspace = normalizeWorkspacePath(workspacePath);
  if (workspace.isEmpty) {
    return normalizeWorkspacePath(value);
  }
  return normalizeWorkspacePath(joinWorkspacePath(workspace, [value]));
}

String artifactReviewPath(String path, String workspacePath) {
  final original = cleanArtifactCandidate(path).replaceAll('\\', '/');
  if (original.isEmpty) {
    return '';
  }
  final workspace = normalizeWorkspacePath(workspacePath).replaceAll('\\', '/');
  final absolute =
      artifactAbsolutePath(original, workspacePath).replaceAll('\\', '/');
  if (workspace.isNotEmpty) {
    final prefix = workspace.endsWith('/') ? workspace : '$workspace/';
    if (absolute == workspace) {
      return basenamePath(absolute);
    }
    if (absolute.startsWith(prefix)) {
      return absolute.substring(prefix.length);
    }
  }
  if (!original.startsWith('/') && !RegExp(r'^[A-Za-z]:/').hasMatch(original)) {
    return normalizeArtifactComparePath(original);
  }
  return absolute;
}

String normalizeArtifactComparePath(String path) {
  return cleanArtifactCandidate(path)
      .replaceAll('\\', '/')
      .replaceAll(RegExp(r'/+'), '/')
      .replaceFirst(RegExp(r'^\./'), '')
      .trim();
}

bool artifactPathMatchesDiff(String selectedPath, String diffPath) {
  final selected = normalizeArtifactComparePath(selectedPath);
  final diff = normalizeArtifactComparePath(diffPath);
  if (selected.isEmpty || diff.isEmpty) {
    return false;
  }
  if (selected == diff) {
    return true;
  }
  return selected.endsWith('/$diff') || diff.endsWith('/$selected');
}

Future<String> openArtifactPath(
  String absolutePath,
  ArtifactOpenAction action,
) async {
  final target = normalizeWorkspacePath(absolutePath);
  if (target.isEmpty) {
    return '';
  }
  if (kIsWeb) {
    switch (action) {
      case ArtifactOpenAction.browserTab:
      case ArtifactOpenAction.copyPath:
        return '';
      case ArtifactOpenAction.externalBrowser:
      case ArtifactOpenAction.finder:
      case ArtifactOpenAction.terminal:
      case ArtifactOpenAction.vscode:
        throw UnsupportedError('Opening local files is unavailable on web');
    }
  }
  switch (action) {
    case ArtifactOpenAction.browserTab:
      return '';
    case ArtifactOpenAction.externalBrowser:
      await openExternalBrowser(Uri.file(target).toString());
      return 'Opened in external browser';
    case ArtifactOpenAction.finder:
      if (io.Platform.isMacOS) {
        final args = await io.File(target).exists()
            ? ['-R', target]
            : [await artifactParentDirectory(target)];
        await runOpenArtifactProcess('/usr/bin/open', args);
        return 'Opened in Finder';
      }
      final command = io.Platform.isWindows ? 'explorer' : 'xdg-open';
      await runOpenArtifactProcess(
          command, [await artifactParentDirectory(target)]);
      return 'Opened folder';
    case ArtifactOpenAction.terminal:
      final directory = await artifactParentDirectory(target);
      if (io.Platform.isMacOS) {
        await runOpenArtifactProcess(
            '/usr/bin/open', ['-a', 'Terminal', directory]);
        return 'Opened in Terminal';
      }
      if (io.Platform.isWindows) {
        await runOpenArtifactProcess(
            'cmd', ['/c', 'start', 'cmd', '/K', 'cd', '/d', directory]);
        return 'Opened in Terminal';
      }
      await runOpenArtifactProcess(
          'x-terminal-emulator', ['--working-directory', directory]);
      return 'Opened in Terminal';
    case ArtifactOpenAction.vscode:
      try {
        await runOpenArtifactProcess('code', ['-g', target]);
      } catch (_) {
        if (!io.Platform.isMacOS) {
          rethrow;
        }
        await runOpenArtifactProcess(
            '/usr/bin/open', ['-a', 'Visual Studio Code', target]);
      }
      return 'Opened in VS Code';
    case ArtifactOpenAction.copyPath:
      return '';
  }
}

Future<String> artifactParentDirectory(String absolutePath) async {
  if (kIsWeb) {
    final parts = normalizeWorkspacePath(absolutePath)
        .split(RegExp(r'[/\\]+'))
        .where((part) => part.trim().isNotEmpty)
        .toList();
    if (parts.isEmpty) {
      return '';
    }
    return parts.take(parts.length - 1).join('/');
  }
  final directory = io.Directory(absolutePath);
  if (await directory.exists()) {
    return normalizeWorkspacePath(directory.path);
  }
  return normalizeWorkspacePath(io.File(absolutePath).parent.path);
}

Future<void> openExternalBrowser(String target) async {
  final value = target.trim();
  if (value.isEmpty || kIsWeb) {
    return;
  }
  if (io.Platform.isMacOS) {
    await runOpenArtifactProcess('/usr/bin/open', [value]);
    return;
  }
  if (io.Platform.isWindows) {
    await runOpenArtifactProcess('cmd', ['/c', 'start', '', value]);
    return;
  }
  await runOpenArtifactProcess('xdg-open', [value]);
}

Future<void> runOpenArtifactProcess(String command, List<String> args) async {
  if (kIsWeb) {
    throw UnsupportedError('Running local processes is unavailable on web');
  }
  final result = await io.Process.run(command, args);
  final stderr = result.stderr?.toString().trim() ?? '';
  final stdout = result.stdout?.toString().trim() ?? '';
  if (result.exitCode != 0) {
    throw Exception(stderr.isNotEmpty
        ? stderr
        : stdout.isNotEmpty
            ? stdout
            : '$command exited ${result.exitCode}');
  }
}

void _collectPaths(Object? value, Set<String> paths) {
  if (value is Map) {
    for (final entry in value.entries) {
      final key = entry.key.toString().toLowerCase();
      final item = entry.value;
      if ((key.contains('path') || key == 'file') && item != null) {
        final text = item.toString();
        if (_looksLikePath(text)) {
          paths.add(text);
        }
      }
      _collectPaths(item, paths);
    }
  } else if (value is List) {
    for (final item in value) {
      _collectPaths(item, paths);
    }
  } else if (value is String && _looksLikePath(value)) {
    paths.add(value);
  }
}

bool _looksLikePath(String value) {
  return value.contains('/') ||
      RegExp(r'\.(go|dart|ts|tsx|js|jsx|py|md|json|yaml|yml|toml|rs|css|html)$')
          .hasMatch(value);
}

String _embeddedToolFilePath(String raw) {
  for (final pattern in const [
    r'"filePath"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"file_path"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"filepath"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"path"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"absolutePath"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"absolute_path"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"targetPath"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"target_path"\s*:\s*"((?:\\.|[^"\\])+)"',
  ]) {
    final match = RegExp(pattern).firstMatch(raw);
    final encoded = match?.group(1);
    if (encoded == null) {
      continue;
    }
    final value = _decodeJsonStringContent(encoded).trim();
    if (value.isNotEmpty && _looksLikePath(value)) {
      return value;
    }
  }
  return '';
}

String _decodeJsonStringContent(String value) {
  try {
    return jsonDecode('"$value"').toString();
  } catch (_) {
    return value.replaceAll(r'\/', '/');
  }
}

bool _hasPatchChangeInput(String raw) {
  return _patchToolFilePath(raw).isNotEmpty;
}

String _patchToolFilePath(String raw) {
  final match = RegExp(
    r'^\*\*\* (?:Add|Update|Delete) File:\s*(.+)$',
    multiLine: true,
  ).firstMatch(raw);
  return match?.group(1)?.trim() ?? '';
}

String _patchToolVerb(String raw) {
  final match = RegExp(
    r'^\*\*\* (Add|Update|Delete) File:',
    multiLine: true,
  ).firstMatch(raw);
  return switch (match?.group(1)) {
    'Add' => 'created',
    'Update' => 'edited',
    'Delete' => 'deleted',
    _ => '',
  };
}

String basenamePath(String path) {
  final parts = path.split(RegExp(r'[/\\]+'));
  return parts.isEmpty ? path : parts.last;
}

String terminalPrompt(String cwd) {
  final base = basenamePath(cwd.trim());
  return base.isEmpty ? '~' : base;
}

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
