// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

enum CompletedHistoryWorkedItemKind {
  tool,
  agent,
  testRun,
  status,
  summary,
  other
}

class CompletedHistoryWorkedItem {
  const CompletedHistoryWorkedItem({
    required this.kind,
    required this.title,
    this.detail = '',
    this.timestamp,
  });

  final CompletedHistoryWorkedItemKind kind;
  final String title;
  final String detail;
  final DateTime? timestamp;
}

class CompletedHistoryWorkedCounts {
  const CompletedHistoryWorkedCounts({
    this.tools = 0,
    this.agents = 0,
    this.testRuns = 0,
    this.statuses = 0,
    this.summaries = 0,
    this.other = 0,
  });

  final int tools;
  final int agents;
  final int testRuns;
  final int statuses;
  final int summaries;
  final int other;

  bool get isEmpty =>
      tools == 0 &&
      agents == 0 &&
      testRuns == 0 &&
      statuses == 0 &&
      summaries == 0 &&
      other == 0;

  int get total => tools + agents + testRuns + statuses + summaries + other;

  String get label {
    final parts = <String>[];
    if (tools > 0) parts.add(_plural(tools, 'tool'));
    if (agents > 0) parts.add(_plural(agents, 'agent'));
    if (testRuns > 0) parts.add(_plural(testRuns, 'test run'));
    if (statuses > 0) parts.add(_plural(statuses, 'status update'));
    if (summaries > 0) parts.add(_plural(summaries, 'summary'));
    if (other > 0) parts.add(_plural(other, 'item'));
    return parts.isEmpty
        ? 'Worked • completed'
        : 'Worked • ${parts.join(' • ')}';
  }

  static String _plural(int count, String noun) =>
      count == 1 ? '1 $noun' : '$count ${noun}s';
}

class CompletedHistoryTurn {
  const CompletedHistoryTurn({
    required this.userMessage,
    required this.workedItems,
    required this.workedMessages,
    required this.assistantMessages,
    required this.counts,
  });

  final ChatMessage? userMessage;
  final List<CompletedHistoryWorkedItem> workedItems;
  final List<ChatMessage> workedMessages;
  final List<ChatMessage> assistantMessages;
  final CompletedHistoryWorkedCounts counts;
}

class CompletedHistoryMessageSnapshot {
  const CompletedHistoryMessageSnapshot({
    required this.renderRevision,
    required this.hasWorkedTranscript,
    required this.hasFinalResponse,
    required this.workedItems,
  });

  final int renderRevision;
  final bool hasWorkedTranscript;
  final bool hasFinalResponse;
  final List<CompletedHistoryWorkedItem> workedItems;
}

List<CompletedHistoryTurn> completedHistoryTurnsForMessages(
  List<ChatMessage> messages,
) {
  final turns = <CompletedHistoryTurn>[];
  _CompletedHistoryTurnBuilder? current;

  void flushCurrent() {
    final built = current?.build();
    if (built != null &&
        (built.userMessage != null || built.assistantMessages.isNotEmpty)) {
      turns.add(built);
    }
  }

  for (final message in messages) {
    if (message.role == MessageRole.user) {
      flushCurrent();
      current = _CompletedHistoryTurnBuilder(userMessage: message);
      continue;
    }

    current ??= _CompletedHistoryTurnBuilder(userMessage: null);
    if (message.role == MessageRole.assistant) {
      current.addAssistant(message);
    }
  }

  flushCurrent();
  return List.unmodifiable(turns);
}

class _CompletedHistoryTurnBuilder {
  _CompletedHistoryTurnBuilder({required this.userMessage});

  final ChatMessage? userMessage;
  final _assistantMessages = <ChatMessage>[];
  final _snapshots =
      Map<ChatMessage, CompletedHistoryMessageSnapshot>.identity();

  void addAssistant(ChatMessage message) {
    _assistantMessages.add(message);
    _snapshots[message] = completedHistorySnapshotForMessage(message);
  }

  CompletedHistoryTurn build() {
    final workedMessages = _assistantMessages
        .where((message) => _snapshots[message]?.hasWorkedTranscript ?? false)
        .toList(growable: false);
    final finalMessages = _assistantMessages
        .where((message) =>
            !(_snapshots[message]?.hasWorkedTranscript ?? false) &&
            (_snapshots[message]?.hasFinalResponse ?? false))
        .toList(growable: false);
    final assistantMessages = finalMessages.isNotEmpty
        ? finalMessages
        : _assistantMessages
            .where((message) => _snapshots[message]?.hasFinalResponse ?? false)
            .toList(growable: false);
    final items = <CompletedHistoryWorkedItem>[];
    for (final message in _assistantMessages) {
      items.addAll(
        _snapshots[message]?.workedItems ??
            const <CompletedHistoryWorkedItem>[],
      );
    }
    final ordered = items.toList(growable: false)
      ..sort((a, b) {
        final left = a.timestamp;
        final right = b.timestamp;
        if (left == null && right == null) return 0;
        if (left == null) return 1;
        if (right == null) return -1;
        return left.compareTo(right);
      });
    return CompletedHistoryTurn(
      userMessage: userMessage,
      workedItems: List.unmodifiable(ordered),
      workedMessages: List.unmodifiable(workedMessages),
      assistantMessages: List.unmodifiable(assistantMessages),
      counts: _countsForWorkedItems(ordered),
    );
  }
}

CompletedHistoryMessageSnapshot completedHistorySnapshotForMessage(
  ChatMessage message,
) {
  final cached = message._completedHistorySnapshotCache;
  if (cached != null && cached.renderRevision == message.renderRevision) {
    return cached;
  }
  final snapshot = CompletedHistoryMessageSnapshot(
    renderRevision: message.renderRevision,
    hasWorkedTranscript: _assistantMessageHasWorkedTranscript(message),
    hasFinalResponse: _assistantMessageHasFinalResponse(message),
    workedItems: List.unmodifiable(_workedItemsForAssistantMessage(message)),
  );
  message._completedHistorySnapshotCache = snapshot;
  return snapshot;
}

bool chatMessageHasCompletedHistoryWork(ChatMessage message) {
  return completedHistorySnapshotForMessage(message).hasWorkedTranscript;
}

bool _assistantMessageHasFinalResponse(ChatMessage message) {
  if (message.role != MessageRole.assistant) {
    return false;
  }
  if (message.text.trim().isNotEmpty ||
      message.reasoningText.trim().isNotEmpty ||
      message.asks.isNotEmpty) {
    return true;
  }
  return message.displayElements.any((element) =>
      (element.kind == ConversationElementKind.text ||
          element.kind == ConversationElementKind.reasoning ||
          element.kind == ConversationElementKind.ask) &&
      (element.text.trim().isNotEmpty || element.ask != null));
}

bool _assistantMessageHasWorkedTranscript(ChatMessage message) {
  if (message.role != MessageRole.assistant) {
    return false;
  }
  if (message.tools.isNotEmpty) {
    return true;
  }
  if (message.workforce != null && !message.workforce!.isEmpty) {
    return true;
  }
  if (message.activity.trim().isNotEmpty) {
    return true;
  }
  if (_looksLikeWorkedForStatus(message.text) ||
      _looksLikeWorkedForStatus(message.reasoningText)) {
    return true;
  }
  final summary = message.turnSummary;
  if (summary != null && summary.hasChanges) {
    return true;
  }
  // Avoid normalising/scanning displayElements for the common case. If explicit
  // elements are present, a direct scan finds persisted tool activity without
  // allocating a derived display list.
  if (message.elements.any(
    (element) =>
        element.kind == ConversationElementKind.tool && element.tool != null,
  )) {
    return true;
  }
  if (message.elements.isEmpty) {
    return false;
  }
  return message.displayElements.any(
    (element) =>
        (element.kind == ConversationElementKind.tool &&
            element.tool != null) ||
        ((element.kind == ConversationElementKind.text ||
                element.kind == ConversationElementKind.reasoning) &&
            _looksLikeWorkedForStatus(element.text)),
  );
}

bool _looksLikeWorkedForStatus(String value) {
  final normalized = value.trim().toLowerCase();
  if (normalized.isEmpty) {
    return false;
  }
  return normalized == 'worked' ||
      normalized.startsWith('worked for ') ||
      normalized.startsWith('worked •') ||
      normalized.startsWith('worked -') ||
      normalized.startsWith('worked —');
}

List<CompletedHistoryWorkedItem> _workedItemsForAssistantMessage(
  ChatMessage message,
) {
  final items = <CompletedHistoryWorkedItem>[];

  for (final tool in message.tools.values.toList()) {
    final title =
        tool.displayName.trim().isEmpty ? tool.name : tool.displayName;
    items.add(CompletedHistoryWorkedItem(
      kind: _toolKind(tool),
      title: title.trim().isEmpty ? 'Tool call' : title.trim(),
      detail: tool.shortOutput,
      timestamp: tool.createdAt ?? message.startedAt,
    ));
  }

  final workforce = message.workforce;
  if (workforce != null && !workforce.isEmpty) {
    final agents = <RuntimeWorkforceAgent>[
      for (final team in workforce.teams) ...team.agents,
      ...workforce.agents,
    ];
    if (agents.isEmpty) {
      for (final team in workforce.teams) {
        final teamId = team.teamId.trim();
        items.add(CompletedHistoryWorkedItem(
          kind: CompletedHistoryWorkedItemKind.agent,
          title: teamId.isEmpty ? 'Agent team' : 'Team $teamId',
          detail: team.status.trim(),
          timestamp: message.startedAt,
        ));
      }
    } else {
      for (final agent in agents) {
        final name = agent.displayName.trim().isNotEmpty
            ? agent.displayName.trim()
            : agent.agentId.trim();
        final role = agent.responsibility.trim();
        final status = agent.status.trim();
        items.add(CompletedHistoryWorkedItem(
          kind: CompletedHistoryWorkedItemKind.agent,
          title: name.isEmpty ? 'Agent' : name,
          detail: [
            if (role.isNotEmpty) role,
            if (status.isNotEmpty) status,
            if (agent.displayActivity.trim().isNotEmpty)
              agent.displayActivity.trim(),
          ].join(' • '),
          timestamp: message.startedAt,
        ));
      }
    }
  }

  if (message.activity.trim().isNotEmpty) {
    items.add(CompletedHistoryWorkedItem(
      kind: CompletedHistoryWorkedItemKind.status,
      title: message.activity.trim(),
      timestamp: message.startedAt,
    ));
  }

  final summary = message.turnSummary;
  if (summary != null && summary.hasChanges) {
    items.add(CompletedHistoryWorkedItem(
      kind: CompletedHistoryWorkedItemKind.summary,
      title: summary.changedFiles.length == 1
          ? 'Changed 1 file'
          : 'Changed ${summary.changedFiles.length} files',
      detail: summary.changedFiles.map((file) => file.path).take(3).join(', '),
      timestamp: message.completedAt ?? message.startedAt,
    ));
  }

  return items;
}

CompletedHistoryWorkedItemKind _toolKind(RuntimeTool tool) {
  final name = tool.name.toLowerCase();
  if (name.contains('agent') || name.contains('team')) {
    return CompletedHistoryWorkedItemKind.agent;
  }
  if (name.contains('test') ||
      name.contains('flutter') ||
      name.contains('dart')) {
    return CompletedHistoryWorkedItemKind.testRun;
  }
  return CompletedHistoryWorkedItemKind.tool;
}

CompletedHistoryWorkedCounts _countsForWorkedItems(
  List<CompletedHistoryWorkedItem> items,
) {
  var tools = 0;
  var agents = 0;
  var testRuns = 0;
  var statuses = 0;
  var summaries = 0;
  var other = 0;

  for (final item in items) {
    switch (item.kind) {
      case CompletedHistoryWorkedItemKind.tool:
        tools += 1;
      case CompletedHistoryWorkedItemKind.agent:
        agents += 1;
      case CompletedHistoryWorkedItemKind.testRun:
        testRuns += 1;
      case CompletedHistoryWorkedItemKind.status:
        statuses += 1;
      case CompletedHistoryWorkedItemKind.summary:
        summaries += 1;
      case CompletedHistoryWorkedItemKind.other:
        other += 1;
    }
  }

  return CompletedHistoryWorkedCounts(
    tools: tools,
    agents: agents,
    testRuns: testRuns,
    statuses: statuses,
    summaries: summaries,
    other: other,
  );
}
