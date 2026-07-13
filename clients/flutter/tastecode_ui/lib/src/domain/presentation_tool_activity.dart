// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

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

bool isFileOperationTool(RuntimeTool tool) {
  final simple = simplifyToolName(tool.name);
  return simple == 'read' ||
      simple == 'edit' ||
      simple == 'write' ||
      simple == 'create' ||
      simple == 'update';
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
