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
  final messageId = message.id.trim();
  final activeId = activeAssistant.id.trim();
  if (messageId.isNotEmpty && activeId.isNotEmpty && messageId != activeId) {
    return false;
  }
  if (message.seq > 0 &&
      activeAssistant.seq > 0 &&
      message.seq != activeAssistant.seq) {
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
  return !_workforceVisibleStateEquals(
      trackedWorkforceForChat(chat), workforce);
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
  if (!(chat.busy ||
      chatHasWorkforceTracking(chat) ||
      isDirectWorkforceEvent(workforce))) {
    return false;
  }
  return !_workforceVisibleStateEquals(
      trackedWorkforceForChat(chat), workforce);
}

bool _workforceVisibleStateEquals(
  RuntimeWorkforce? current,
  RuntimeWorkforce next,
) {
  if (current == null || current.isEmpty || next.isEmpty) {
    return false;
  }
  return _workforceVisibleFingerprint(current) ==
      _workforceVisibleFingerprint(next);
}

String _workforceVisibleFingerprint(RuntimeWorkforce workforce) {
  final parts = <String>[
    'source:${workforce.source.trim().toLowerCase()}',
  ];
  for (final team in workforce.teams) {
    parts.add([
      'team',
      team.teamId.trim(),
      team.name.trim(),
      normalizeWorkforceStatus(team.status),
      team.taskCount.toString(),
      team.totalAgents.toString(),
      team.summary.running.toString(),
      team.summary.completed.toString(),
      team.summary.failed.toString(),
      team.summary.unknown.toString(),
      team.orchestration.status.trim(),
      team.orchestration.displayText.trim(),
    ].join('\u001f'));
    for (final agent in team.agents) {
      parts.add(_workforceAgentVisibleFingerprint(agent));
    }
  }
  for (final agent in workforce.agents) {
    parts.add(_workforceAgentVisibleFingerprint(agent));
  }
  return parts.join('\u001e');
}

String _workforceAgentVisibleFingerprint(RuntimeWorkforceAgent agent) {
  return [
    'agent',
    agent.agentId.trim(),
    agent.teamId.trim(),
    agent.displayName.trim(),
    normalizeWorkforceStatus(agent.status),
    agent.displayActivity.trim(),
    agent.error.trim(),
    agent.blocker.trim(),
    agent.detailResult.trim(),
    agent.usage.inputTokens.toString(),
    agent.usage.outputTokens.toString(),
  ].join('\u001f');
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
