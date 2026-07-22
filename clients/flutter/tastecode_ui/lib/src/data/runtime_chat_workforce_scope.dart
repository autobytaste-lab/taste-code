// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class ChatTurnWorkSummary {
  const ChatTurnWorkSummary({
    required this.message,
    required this.workforce,
    required this.completed,
    required this.active,
  });

  final ChatMessage message;
  final RuntimeWorkforce workforce;
  final bool completed;
  final bool active;

  Duration elapsed([DateTime? now]) => message.elapsed(now);
}

List<ChatTurnWorkSummary> turnWorkSummariesForChat(ChatConversation chat) {
  final summaries = <ChatTurnWorkSummary>[];
  final activeAssistant = chat.activeAssistant;
  final activeWorkforce = activeAssistant?.workforce;
  if (activeAssistant != null &&
      activeWorkforce != null &&
      !activeWorkforce.isEmpty) {
    summaries.add(ChatTurnWorkSummary(
      message: activeAssistant,
      workforce: activeWorkforce,
      completed: activeAssistant.turnDone,
      active: true,
    ));
  }

  for (final message in chat.messages) {
    if (message.role != MessageRole.assistant) {
      continue;
    }
    if (activeAssistant != null &&
        _messageDuplicatesActiveWorkSummary(message, activeAssistant)) {
      continue;
    }
    final workforce = message.workforce;
    if (workforce == null || workforce.isEmpty) {
      continue;
    }
    summaries.add(ChatTurnWorkSummary(
      message: message,
      workforce: workforce,
      completed: message.turnDone,
      active: false,
    ));
  }
  return List.unmodifiable(summaries);
}

List<ChatTurnWorkSummary> turnWorkSummariesForReviewPanel(
  ChatConversation chat,
) {
  final trackedMessage = trackedWorkforceMessageForChat(chat);
  final trackedWorkforce = trackedMessage?.workforce;
  final summaries = turnWorkSummariesForChat(chat);
  if (trackedMessage == null ||
      trackedWorkforce == null ||
      trackedWorkforce.isEmpty ||
      summaries.isEmpty) {
    return summaries;
  }
  return List.unmodifiable(
    summaries.where((summary) {
      if (identical(summary.message, trackedMessage) ||
          _chatMessagesRepresentSameBackendMessage(
            summary.message,
            trackedMessage,
          )) {
        return false;
      }
      return !_workforcesOverlapForActiveSummaryDedupe(
        summary.workforce,
        trackedWorkforce,
      );
    }),
  );
}

bool _messageDuplicatesActiveWorkSummary(
  ChatMessage message,
  ChatMessage activeAssistant,
) {
  if (identical(message, activeAssistant) ||
      _chatMessagesRepresentSameBackendMessage(message, activeAssistant)) {
    return true;
  }
  if (message.role != MessageRole.assistant ||
      activeAssistant.role != MessageRole.assistant ||
      activeAssistant.turnDone) {
    return false;
  }
  final messageWorkforce = message.workforce;
  final activeWorkforce = activeAssistant.workforce;
  if (messageWorkforce == null ||
      messageWorkforce.isEmpty ||
      activeWorkforce == null ||
      activeWorkforce.isEmpty) {
    return false;
  }
  return _workforcesOverlapForActiveSummaryDedupe(
    messageWorkforce,
    activeWorkforce,
  );
}

bool _workforcesOverlapForActiveSummaryDedupe(
  RuntimeWorkforce a,
  RuntimeWorkforce b,
) {
  final aTeamTokens = _workforceTeamTokens(a);
  final bTeamTokens = _workforceTeamTokens(b);
  if (_setsOverlap(aTeamTokens, bTeamTokens)) {
    return true;
  }
  final aAgentTokens = _workforceAgentTokens(a);
  final bAgentTokens = _workforceAgentTokens(b);
  if (_setsOverlap(aAgentTokens, bAgentTokens)) {
    return true;
  }
  final hasStableWorkforceTokens = aTeamTokens.isNotEmpty ||
      bTeamTokens.isNotEmpty ||
      aAgentTokens.isNotEmpty ||
      bAgentTokens.isNotEmpty;
  if (hasStableWorkforceTokens) {
    return false;
  }
  final aSource = a.source.trim().toLowerCase();
  final bSource = b.source.trim().toLowerCase();
  return aSource.isNotEmpty && aSource == bSource;
}

Set<String> _workforceTeamTokens(RuntimeWorkforce workforce) {
  return workforce.teams
      .map((team) => team.teamId.trim().toLowerCase())
      .where((teamId) => teamId.isNotEmpty)
      .toSet();
}

Set<String> _workforceAgentTokens(RuntimeWorkforce workforce) {
  final tokens = <String>{};
  for (final team in workforce.teams) {
    for (final agent in team.agents) {
      final agentId = agent.agentId.trim().toLowerCase();
      if (agentId.isNotEmpty) {
        tokens.add(agentId);
      }
    }
  }
  for (final agent in workforce.agents) {
    final agentId = agent.agentId.trim().toLowerCase();
    if (agentId.isNotEmpty) {
      tokens.add(agentId);
    }
  }
  return tokens;
}

bool _setsOverlap(Set<String> a, Set<String> b) {
  if (a.isEmpty || b.isEmpty) {
    return false;
  }
  for (final item in a) {
    if (b.contains(item)) {
      return true;
    }
  }
  return false;
}

RuntimeWorkforce? trackedWorkforceForChat(ChatConversation chat) {
  final activeWorkforce = chat.activeAssistant?.workforce;
  if (activeWorkforce != null && !activeWorkforce.isEmpty) {
    return activeWorkforce;
  }
  for (final message in chat.messages.reversed) {
    final workforce = message.workforce;
    if (workforce != null && !workforce.isEmpty) {
      return workforce;
    }
  }
  return null;
}

ChatMessage? trackedWorkforceMessageForChat(ChatConversation chat) {
  final activeAssistant = chat.activeAssistant;
  final activeWorkforce = activeAssistant?.workforce;
  if (activeAssistant != null &&
      activeWorkforce != null &&
      !activeWorkforce.isEmpty) {
    return activeAssistant;
  }
  for (final message in chat.messages.reversed) {
    final workforce = message.workforce;
    if (workforce != null && !workforce.isEmpty) {
      return message;
    }
  }
  return null;
}

bool chatHasWorkforceTracking(ChatConversation chat) {
  return trackedWorkforceForChat(chat) != null;
}

bool shouldApplyWorkforceUpdateToChat({
  required ChatConversation chat,
  required RuntimeWorkforce workforce,
}) {
  if (workforce.isEmpty) {
    return false;
  }
  if (!chat.busy && !chatHasWorkforceTracking(chat)) {
    return false;
  }
  final current = trackedWorkforceForChat(chat);
  final activeAssistant = chat.activeAssistant;
  final activeWorkforce = activeAssistant?.workforce;
  final activeWorkforceIsPersisted = activeAssistant != null &&
      activeWorkforce != null &&
      chat.messages.any((message) => identical(message, activeAssistant));
  if (current != null &&
      (activeWorkforce != current || activeWorkforceIsPersisted) &&
      runtimeWorkforceVisibleFingerprint(current) ==
          runtimeWorkforceVisibleFingerprint(workforce)) {
    return false;
  }
  return true;
}

String runtimeWorkforceVisibleFingerprint(RuntimeWorkforce workforce) {
  if (workforce.isEmpty) {
    return 'empty';
  }
  final parts = <String>[
    'total=${workforce.totalAgents}',
    'failed=${workforce.failedAgents}',
    'active=${workforce.hasActiveAgents}',
  ];
  final teams = workforce.teams.toList(growable: false)
    ..sort((a, b) => a.teamId.compareTo(b.teamId));
  for (final team in teams) {
    parts.add(_runtimeWorkforceTeamVisibleFingerprint(team));
  }
  final agents = workforce.agents.toList(growable: false)
    ..sort((a, b) {
      final byTeam = a.teamId.compareTo(b.teamId);
      if (byTeam != 0) {
        return byTeam;
      }
      return a.agentId.compareTo(b.agentId);
    });
  for (final agent in agents) {
    parts.add(_runtimeWorkforceAgentVisibleFingerprint(agent));
  }
  return parts.join('\n');
}

String _runtimeWorkforceTeamVisibleFingerprint(RuntimeWorkforceTeam team) {
  final agents = team.agents.toList(growable: false)
    ..sort((a, b) => a.agentId.compareTo(b.agentId));
  return <String>[
    'team',
    team.teamId.trim(),
    team.name.trim(),
    normalizeWorkforceStatus(team.status),
    'tasks=${team.taskCount}',
    'agents=${team.totalAgents}',
    'summary=${team.summary.running}/${team.summary.completed}/${team.summary.failed}/${team.summary.unknown}',
    _runtimeWorkforceOrchestrationVisibleFingerprint(team.orchestration),
    for (final agent in agents) _runtimeWorkforceAgentVisibleFingerprint(agent),
  ].join('|');
}

String _runtimeWorkforceOrchestrationVisibleFingerprint(
  RuntimeWorkforceOrchestration orchestration,
) {
  if (orchestration.isEmpty) {
    return 'orchestration=empty';
  }
  return <String>[
    'orchestration',
    normalizeWorkforceStatus(orchestration.status),
    orchestration.activity.trim(),
    orchestration.resultSummary.trim(),
    orchestration.resultFile.trim(),
    orchestration.error.trim(),
    normalizeWorkforceStatus(orchestration.verificationStatus),
    'merged=${orchestration.mergedCount}',
    'skipped=${orchestration.skippedCount}',
  ].join('|');
}

String _runtimeWorkforceAgentVisibleFingerprint(RuntimeWorkforceAgent agent) {
  // Keep the hot-path fingerprint intentionally cheap and low-churn. Large
  // detail fields such as resultDetail, full conversation, and latest lane
  // event detail are rendered lazily elsewhere and can change very frequently
  // during long-running tasks. Including them here makes every event look
  // visibly different and can force repeated broad UI rebuilds.
  return <String>[
    'agent',
    agent.teamId.trim(),
    agent.agentId.trim(),
    agent.name.trim(),
    normalizeWorkforceStatus(agent.status),
    agent.activity.trim(),
    agent.displayActivity.trim(),
    agent.error.trim(),
    agent.blocker.trim(),
    agent.derivedState.trim(),
    agent.resultSummary.trim(),
    'usage=${agent.usage.inputTokens}/${agent.usage.outputTokens}',
  ].join('|');
}

RuntimeWorkforce scopedWorkforceForChatUpdate({
  required ChatConversation chat,
  required RuntimeWorkforce workforce,
}) {
  final tracked = trackedWorkforceForChat(chat);
  if (tracked == null ||
      tracked.isEmpty ||
      workforce.isEmpty ||
      isDirectWorkforceEvent(workforce)) {
    return workforce;
  }
  final scoped =
      workforce.filterToTracked(tracked).mergeMissingTrackedAgents(tracked);
  final replacement = workforce.activeReplacementForFailedTracked(tracked);
  if (!replacement.isEmpty &&
      (scoped.isEmpty || !scoped.hasActiveAgents && scoped.hasFailedState)) {
    return replacement;
  }
  return scoped;
}

bool isDirectWorkforceEvent(RuntimeWorkforce workforce) {
  switch (workforce.source.trim().toLowerCase()) {
    case 'team_create':
    case 'team_get':
    case 'autonomous':
    case 'automation':
    case 'agent':
      return !workforce.isEmpty;
    default:
      return false;
  }
}

bool shouldApplyStreamedWorkforceToChat({
  required ChatConversation chat,
  required RuntimeWorkforce workforce,
}) {
  if (workforce.isEmpty) {
    return false;
  }
  if (isDirectWorkforceEvent(workforce) &&
      !chatHasWorkforceTracking(chat) &&
      !chat.busy) {
    return true;
  }
  if (!shouldApplyWorkforceUpdateToChat(chat: chat, workforce: workforce)) {
    return false;
  }
  return chat.busy ||
      chatHasWorkforceTracking(chat) ||
      isDirectWorkforceEvent(workforce);
}

bool isUnknownAutoByTasteCommandOutput({
  required String activeInput,
  required String output,
}) {
  if (!isAutoByTastelashPrompt(activeInput)) {
    return false;
  }
  final normalized = output.trim().toLowerCase();
  return normalized == 'unknown command: /AutoByTaste' ||
      normalized == 'unknown command: /AutoByTaste' ||
      normalized.contains('unknown command /AutoByTaste') ||
      normalized.contains('unknown command /AutoByTaste');
}
