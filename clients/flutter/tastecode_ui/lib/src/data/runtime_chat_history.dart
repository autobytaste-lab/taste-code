// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

bool chatVisibleInProjectHistory(ChatConversation chat) {
  return !chat.isReusableEmptyChat;
}

bool shouldShowNewChatLandingForChat({
  required ChatConversation chat,
  ConversationSummary? summary,
  required bool showStandalonePage,
  required bool hydrating,
}) {
  if (showStandalonePage || hydrating || chat.messages.isNotEmpty) {
    return false;
  }
  final awaitingOptimisticOutgoingTurn = chat.isEmptyOutgoingTurnShell &&
      chat.busy &&
      chat.activeInput.trim().isEmpty &&
      chat.status == 'starting';
  if (awaitingOptimisticOutgoingTurn) {
    return true;
  }
  if (!chat.isReusableEmptyChat) {
    return false;
  }
  if (chat.isReusableEmptyChat &&
      !conversationSummaryTitleIsPlaceholder(chat.title)) {
    return false;
  }
  if (_chatIsLoadingHistoryDetail(chat, summary)) {
    return false;
  }
  return true;
}

bool _chatIsLoadingHistoryDetail(
  ChatConversation chat,
  ConversationSummary? summary,
) {
  if (chat.status.trim().toLowerCase() == 'loading chat') {
    return true;
  }
  if (summary == null || summary.hydrated) {
    return false;
  }
  return summary.messageCount > 0 ||
      summary.userCount > 0 ||
      summary.assistantCount > 0 ||
      summary.preview.trim().isNotEmpty ||
      !conversationSummaryTitleIsPlaceholder(summary.title);
}

const String chatHydrationLoadingStatus = 'loading recent activity';
const String chatHydrationFailedStatus = 'chat load failed';

void markChatHydrationLoading(ChatConversation chat) {
  chat.hydrationError = '';
  chat.status = chatHydrationLoadingStatus;
}

void clearChatHydrationFailureState(
  ChatConversation chat, {
  String resumedStatus = 'ready',
}) {
  chat.hydrationError = '';
  final status = resumedStatus.trim();
  chat.status = status.isEmpty ? 'ready' : status;
}

bool isTerminalConversationStatus(String status) {
  switch (status.trim().toLowerCase()) {
    case 'ready':
    case 'completed':
    case 'complete':
    case 'done':
    case 'finished':
    case 'success':
    case 'succeeded':
    case 'error':
    case 'stopped':
    case 'chat load failed':
      return true;
    default:
      return false;
  }
}

String canonicalChatHistoryId(String value) {
  var id = value.trim();
  for (final extension in const ['.jsonl', '.json']) {
    if (id.endsWith(extension)) {
      id = id.substring(0, id.length - extension.length);
      break;
    }
  }
  for (final marker in const ['.rot-', '.r']) {
    final index = id.lastIndexOf(marker);
    if (index > 0 && index + marker.length < id.length) {
      final suffix = id.substring(index + marker.length);
      if (RegExp(r'^\d+$').hasMatch(suffix)) {
        id = id.substring(0, index);
        break;
      }
    }
  }
  return id.trim();
}

bool chatIdsReferToSameActiveConversation({
  required String chatId,
  required String activeChatId,
}) {
  final chatCanonical = canonicalChatHistoryId(chatId);
  final activeCanonical = canonicalChatHistoryId(activeChatId);
  return chatCanonical.isNotEmpty && chatCanonical == activeCanonical;
}

bool refreshedChatMayUpdateActiveConversation({
  required String refreshedChatId,
  required String activeChatIdAtApplyTime,
}) {
  return chatIdsReferToSameActiveConversation(
    chatId: refreshedChatId,
    activeChatId: activeChatIdAtApplyTime,
  );
}

String canonicalProjectChatHistoryId(String chatId) =>
    canonicalChatHistoryId(chatId);

List<ProjectChatHistoryItem> filterArchivedChatHistory(
  Iterable<ProjectChatHistoryItem> history,
  Set<String> archivedIds,
) {
  return dedupeProjectChatHistory(
    _filterArchivedChatHistoryEntries(history, archivedIds),
  );
}

Iterable<ProjectChatHistoryItem> _filterArchivedChatHistoryEntries(
  Iterable<ProjectChatHistoryItem> history,
  Set<String> archivedIds,
) sync* {
  final archivedLogicalIds = {
    for (final id in archivedIds)
      if (canonicalChatHistoryId(id).isNotEmpty) canonicalChatHistoryId(id),
  };
  for (final item in history) {
    final chatId = canonicalProjectChatHistoryId(item.chatId);
    final sessionGroupId = canonicalProjectChatHistoryId(item.sessionGroupId);
    if (archivedLogicalIds.contains(chatId) ||
        archivedLogicalIds.contains(sessionGroupId)) {
      continue;
    }
    yield item;
  }
}

List<ProjectChatHistoryItem> dedupeProjectChatHistory(
  Iterable<ProjectChatHistoryItem> history,
) {
  final byId = <String, ProjectChatHistoryItem>{};
  final firstIndexById = <String, int>{};
  final aliasToId = <String, String>{};
  var index = 0;
  for (final item in history) {
    final chatId = canonicalProjectChatHistoryId(item.chatId);
    final sessionGroupId = canonicalProjectChatHistoryId(item.sessionGroupId);
    final primaryId = sessionGroupId.isNotEmpty ? sessionGroupId : chatId;
    if (primaryId.isEmpty) {
      index++;
      continue;
    }
    final aliases = <String>{
      primaryId,
      if (chatId.isNotEmpty) chatId,
      if (sessionGroupId.isNotEmpty) sessionGroupId,
    };
    final id = aliases
            .map((alias) => aliasToId[alias])
            .whereType<String>()
            .firstOrNull ??
        primaryId;
    final normalized = item.copyWith(chatId: id, sessionGroupId: id);
    final existing = byId[id];
    firstIndexById.putIfAbsent(id, () => index);
    if (existing == null || _projectHistoryItemIsBetter(normalized, existing)) {
      byId[id] = normalized;
    }
    for (final alias in aliases) {
      aliasToId[alias] = id;
    }
    index++;
  }
  final items = byId.entries.toList();
  items.sort((a, b) {
    final byOriginalIndex =
        (firstIndexById[a.key] ?? 0).compareTo(firstIndexById[b.key] ?? 0);
    if (byOriginalIndex != 0) {
      return byOriginalIndex;
    }
    return a.key.compareTo(b.key);
  });
  return _dedupeProjectChatHistorySemanticMirrors(
    [for (final entry in items) entry.value],
  );
}

List<ProjectChatHistoryItem> _dedupeProjectChatHistorySemanticMirrors(
  List<ProjectChatHistoryItem> history,
) {
  final deduped = <ProjectChatHistoryItem>[];
  for (final item in history) {
    var merged = false;
    for (var i = 0; i < deduped.length; i++) {
      final existing = deduped[i];
      if (!_projectHistoryRowsMirrorLocalDurableConversation(existing, item)) {
        continue;
      }
      deduped[i] = _preferredProjectHistoryMirror(existing, item);
      merged = true;
      break;
    }
    if (!merged) {
      deduped.add(item);
    }
  }
  return deduped;
}

bool _projectHistoryRowsMirrorLocalDurableConversation(
  ProjectChatHistoryItem a,
  ProjectChatHistoryItem b,
) {
  final aIsLocal = a.chatId.trim().startsWith('local-');
  final bIsLocal = b.chatId.trim().startsWith('local-');
  if (aIsLocal == bIsLocal) {
    return false;
  }
  final local = aIsLocal ? a : b;
  final durable = aIsLocal ? b : a;
  return _savedHistoryMirrorsLiveLocalChat(durable, [local]);
}

ProjectChatHistoryItem _preferredProjectHistoryMirror(
  ProjectChatHistoryItem a,
  ProjectChatHistoryItem b,
) {
  final aIsLocal = a.chatId.trim().startsWith('local-');
  final local = aIsLocal ? a : b;
  final durable = aIsLocal ? b : a;
  if (local.active || local.running) {
    return local;
  }
  return _projectHistoryItemIsBetter(durable, local) ? durable : local;
}

bool _projectHistoryItemIsBetter(
  ProjectChatHistoryItem candidate,
  ProjectChatHistoryItem existing,
) {
  if (candidate.running != existing.running) {
    if (isTerminalConversationStatus(candidate.status)) {
      return true;
    }
    if (isTerminalConversationStatus(existing.status)) {
      return false;
    }
    return candidate.running;
  }
  if (candidate.active != existing.active) {
    return candidate.active;
  }
  final byActivity = candidate.updatedAt.compareTo(existing.updatedAt);
  if (byActivity != 0) {
    return byActivity > 0;
  }
  final byCreated = candidate.createdAt.compareTo(existing.createdAt);
  if (byCreated != 0) {
    return byCreated > 0;
  }
  if (candidate.messageCount != existing.messageCount) {
    return candidate.messageCount > existing.messageCount;
  }
  return candidate.preview.length > existing.preview.length;
}

String? projectArchiveNextActiveChatId({
  required String archivedChatId,
  required String activeChatBeforeArchive,
  required bool activeChatStillExists,
}) {
  final archived = canonicalChatHistoryId(archivedChatId);
  final previous = canonicalChatHistoryId(activeChatBeforeArchive);
  if (archived.isEmpty || previous.isEmpty || archived == previous) {
    return null;
  }
  return activeChatStillExists ? previous : null;
}

List<ProjectChatHistoryItem> mergeProjectChatHistory({
  required Iterable<ProjectChatHistoryItem> local,
  required Iterable<ProjectChatHistoryItem> saved,
  Set<String> archivedIds = const <String>{},
}) {
  final visibleLocal =
      _filterArchivedChatHistoryEntries(local, archivedIds).toList();
  final dedupedLocal = dedupeProjectChatHistory(visibleLocal);
  final visibleSaved =
      _filterArchivedChatHistoryEntries(saved, archivedIds).toList();
  final localLogicalIds = <String>{
    for (final item in dedupedLocal) ...[
      canonicalProjectChatHistoryId(item.chatId),
      canonicalProjectChatHistoryId(item.sessionGroupId),
    ],
  }..removeWhere((id) => id.isEmpty);
  final savedWithoutLocalMirrors = <ProjectChatHistoryItem>[
    for (final item in visibleSaved)
      if (!localLogicalIds
              .contains(canonicalProjectChatHistoryId(item.chatId)) &&
          !localLogicalIds
              .contains(canonicalProjectChatHistoryId(item.sessionGroupId)) &&
          !_savedHistoryMirrorsLiveLocalChat(item, dedupedLocal))
        item,
  ];
  return sortProjectChatHistoryByCreatedDesc(
    dedupeProjectChatHistory([
      ...dedupedLocal,
      ...savedWithoutLocalMirrors,
    ]),
  );
}

List<ProjectChatHistoryItem> mergeProjectChatHistoryRefresh({
  required Iterable<ProjectChatHistoryItem> existing,
  required Iterable<ProjectChatHistoryItem> refreshed,
  Set<String> archivedIds = const <String>{},
}) {
  final visibleExisting = dedupeProjectChatHistory(
    _filterArchivedChatHistoryEntries(existing, archivedIds),
  );
  final visibleRefreshed = dedupeProjectChatHistory(
    _filterArchivedChatHistoryEntries(refreshed, archivedIds),
  );
  final byId = <String, ProjectChatHistoryItem>{
    for (final item in visibleExisting)
      if (canonicalProjectChatHistoryId(item.chatId).isNotEmpty)
        canonicalProjectChatHistoryId(item.chatId): item,
  };
  for (final item in visibleRefreshed) {
    final chatId = canonicalProjectChatHistoryId(item.chatId);
    final sessionGroupId = canonicalProjectChatHistoryId(item.sessionGroupId);
    final existingId = <String>[chatId, sessionGroupId]
        .where((id) => id.isNotEmpty)
        .firstWhere(
          byId.containsKey,
          orElse: () => chatId.isNotEmpty ? chatId : sessionGroupId,
        );
    if (existingId.isEmpty) {
      continue;
    }
    final previous = byId[existingId];
    byId[existingId] = previous == null
        ? item.copyWith(chatId: existingId, sessionGroupId: existingId)
        : mergeProjectChatHistoryItemPreservingOrder(
            existing: previous,
            replacement: item.copyWith(
              chatId: existingId,
              sessionGroupId: existingId,
            ),
          );
  }
  return sortProjectChatHistoryByCreatedDesc(
    dedupeProjectChatHistory(byId.values),
  );
}

List<ProjectChatHistoryItem> sortProjectChatHistoryByCreatedDesc(
  Iterable<ProjectChatHistoryItem> history,
) {
  final sorted = history.toList();
  sorted.sort((a, b) {
    final byCreated = b.createdAt.compareTo(a.createdAt);
    if (byCreated != 0) {
      return byCreated;
    }
    final byUpdated = b.updatedAt.compareTo(a.updatedAt);
    if (byUpdated != 0) {
      return byUpdated;
    }
    final byLocal = _localChatSortRank(a).compareTo(_localChatSortRank(b));
    if (byLocal != 0) {
      return byLocal;
    }
    final byLocalId = _compareLocalChatIdsDesc(a.chatId, b.chatId);
    if (byLocalId != 0) {
      return byLocalId;
    }
    return b.chatId.compareTo(a.chatId);
  });
  return sorted;
}

ProjectChatHistoryItem mergeProjectChatHistoryItemPreservingOrder({
  required ProjectChatHistoryItem existing,
  required ProjectChatHistoryItem replacement,
}) {
  return replacement.copyWith(
    createdAt: existing.createdAt,
    updatedAt: existing.updatedAt,
  );
}

List<ProjectChatHistoryItem> sortProjectChatHistoryByTimestampDesc(
  Iterable<ProjectChatHistoryItem> history,
) {
  final sorted = history.toList();
  sorted.sort((a, b) {
    final byUpdated = b.updatedAt.compareTo(a.updatedAt);
    if (byUpdated != 0) {
      return byUpdated;
    }
    final byCreated = b.createdAt.compareTo(a.createdAt);
    if (byCreated != 0) {
      return byCreated;
    }
    final byLocal = _localChatSortRank(a).compareTo(_localChatSortRank(b));
    if (byLocal != 0) {
      return byLocal;
    }
    final byLocalId = _compareLocalChatIdsDesc(a.chatId, b.chatId);
    if (byLocalId != 0) {
      return byLocalId;
    }
    return b.chatId.compareTo(a.chatId);
  });
  return sorted;
}

int _compareLocalChatIdsDesc(String a, String b) {
  final parsedA = _parseLocalChatId(a);
  final parsedB = _parseLocalChatId(b);
  if (parsedA == null || parsedB == null) {
    return 0;
  }
  final byTimestamp = parsedB.timestamp.compareTo(parsedA.timestamp);
  if (byTimestamp != 0) {
    return byTimestamp;
  }
  return parsedB.sequence.compareTo(parsedA.sequence);
}

({int timestamp, int sequence})? _parseLocalChatId(String value) {
  final match = RegExp(r'^local-(\d+)-(\d+)$').firstMatch(value.trim());
  if (match == null) {
    return null;
  }
  final timestamp = int.tryParse(match.group(1) ?? '');
  final sequence = int.tryParse(match.group(2) ?? '');
  if (timestamp == null || sequence == null) {
    return null;
  }
  return (timestamp: timestamp, sequence: sequence);
}

int _localChatSortRank(ProjectChatHistoryItem item) {
  return item.chatId.trim().startsWith('local-') ? 0 : 1;
}

bool _savedHistoryMirrorsLiveLocalChat(
  ProjectChatHistoryItem saved,
  Iterable<ProjectChatHistoryItem> local,
) {
  final savedId = saved.chatId.trim();
  if (savedId.isEmpty || savedId.startsWith('local-')) {
    return false;
  }
  for (final candidate in local) {
    final candidateId = candidate.chatId.trim();
    if (!candidateId.startsWith('local-') ||
        candidateId == savedId ||
        candidate.userCount <= 0 ||
        saved.userCount <= 0) {
      continue;
    }
    // A running local chat may receive a persisted server id/fork snapshot
    // before the UI has learned the durable id. While that turn is active the
    // local row can have a stale/generated title or lower assistant/message
    // counts than the saved row, so exact title + count matching is too strict
    // and lets the same active session appear twice in the sidebar. Prefer the
    // live local row when the saved snapshot looks like the same in-flight turn.
    if ((candidate.running || candidate.active || saved.running) &&
        _savedHistoryMirrorsRunningLocalChat(saved, candidate)) {
      return true;
    }
    if (_normalizedHistoryText(candidate.title) !=
        _normalizedHistoryText(saved.title)) {
      continue;
    }
    if (candidate.userCount != saved.userCount) {
      continue;
    }
    if (_savedHistoryMirrorsCompletedLocalChat(saved, candidate)) {
      return true;
    }
  }
  return false;
}

bool _savedHistoryMirrorsRunningLocalChat(
  ProjectChatHistoryItem saved,
  ProjectChatHistoryItem local,
) {
  final sameCreatedWindow =
      _historyTimesLookPaired(saved.createdAt, local.createdAt);
  final sameUpdatedWindow =
      _historyTimesLookPaired(saved.updatedAt, local.updatedAt);
  final hasComparableTime =
      _historyComparableTimeKnown(saved.createdAt, local.createdAt) ||
          _historyComparableTimeKnown(saved.updatedAt, local.updatedAt);
  if (hasComparableTime && !sameCreatedWindow && !sameUpdatedWindow) {
    return false;
  }
  if (!_historyCountsLookRelated(saved.userCount, local.userCount)) {
    return false;
  }
  if (_historyTextLooksRelated(saved, local)) {
    return true;
  }
  // During the first streamed turn, one side may still have a placeholder title
  // or an empty preview. If the row is explicitly active/running and the turn
  // counts line up in the same creation window, treat it as the same session.
  return sameCreatedWindow &&
      (saved.running || local.running || local.active) &&
      saved.turnCount <= local.turnCount + 1 &&
      local.turnCount <= saved.turnCount + 1;
}

bool _savedHistoryMirrorsCompletedLocalChat(
  ProjectChatHistoryItem saved,
  ProjectChatHistoryItem local,
) {
  if (!_historyTimesLookPaired(saved.createdAt, local.createdAt)) {
    return false;
  }
  if (saved.messageCount == 0 || local.messageCount == 0) {
    return false;
  }
  if (saved.messageCount < local.messageCount) {
    return false;
  }
  if (saved.assistantCount < local.assistantCount) {
    return false;
  }
  return true;
}

bool _historyTimesLookPaired(DateTime saved, DateTime local) {
  if (!_historyComparableTimeKnown(saved, local)) {
    return false;
  }
  return saved.difference(local).abs() <= const Duration(minutes: 10);
}

bool _historyComparableTimeKnown(DateTime saved, DateTime local) {
  return saved.millisecondsSinceEpoch > 0 && local.millisecondsSinceEpoch > 0;
}

bool _historyCountsLookRelated(int a, int b) {
  if (a <= 0 || b <= 0) {
    return false;
  }
  return (a - b).abs() <= 1;
}

bool _historyTextLooksRelated(
  ProjectChatHistoryItem a,
  ProjectChatHistoryItem b,
) {
  final aTexts = _historyComparableTexts(a);
  final bTexts = _historyComparableTexts(b);
  for (final left in aTexts) {
    for (final right in bTexts) {
      if (left == right) {
        return true;
      }
      final shortest = left.length < right.length ? left : right;
      final longest = left.length < right.length ? right : left;
      if (shortest.length >= 16 && longest.contains(shortest)) {
        return true;
      }
    }
  }
  return false;
}

Set<String> _historyComparableTexts(ProjectChatHistoryItem item) {
  return {
    _normalizedHistoryText(item.title),
    _normalizedHistoryText(item.preview),
    _normalizedHistoryText(item.promptSummary),
  }.where((text) => text.isNotEmpty && text != 'chat history').toSet();
}

String _normalizedHistoryText(String value) {
  return value.trim().replaceAll(RegExp(r'\s+'), ' ').toLowerCase();
}

const String autoByTasteWorkflowDisplayLabel = 'AutoByTaste';
const String gsdWorkflowDisplayLabel = 'GSD';
const String automationWorkflowDisplayLabel = 'Automation';
const String pluginMcpWorkflowDisplayLabel = 'Plugin MCP';
const String featureManagerWorkflowDisplayLabel = 'Feature Manager';
const String mcpConnectWorkflowDisplayLabel = 'MCP Connect';

bool chatTextIsWorkflowSlashPrompt(String text) {
  final trimmed = text.trim().toLowerCase();
  if (trimmed.isEmpty) {
    return false;
  }
  return trimmed == '/autobytaste' ||
      trimmed.startsWith('/autobytaste ') ||
      trimmed == '/gsd' ||
      trimmed.startsWith('/gsd ') ||
      trimmed == '/automation' ||
      trimmed.startsWith('/automation ') ||
      trimmed == '/mcp' ||
      trimmed.startsWith('/mcp ');
}

String workflowSlashPromptDisplayLabel(String text) {
  final trimmed = text.trim().toLowerCase();
  if (trimmed == '/autobytaste' || trimmed.startsWith('/autobytaste ')) {
    return autoByTasteWorkflowDisplayLabel;
  }
  if (trimmed == '/gsd' || trimmed.startsWith('/gsd ')) {
    return gsdWorkflowDisplayLabel;
  }
  if (trimmed == '/automation' || trimmed.startsWith('/automation ')) {
    return automationWorkflowDisplayLabel;
  }
  if (trimmed == '/mcp' || trimmed.startsWith('/mcp ')) {
    return mcpConnectWorkflowDisplayLabel;
  }
  return '';
}

bool chatTextIsAutoByTasteWorkflowPrompt(String text) {
  final trimmed = text.trim();
  if (trimmed.isEmpty) {
    return false;
  }
  if (isAutoByTastelashPrompt(trimmed)) {
    return true;
  }
  return RegExp(r'^AutoByTaste:\s*".+"$', caseSensitive: false)
      .hasMatch(trimmed);
}

String _quotedAutoByTasteWorkflowDisplayText(String text) {
  final match = RegExp(
    r'^AutoByTaste:\s*"([\s\S]*)"$',
    caseSensitive: false,
  ).firstMatch(text.trim());
  return match?.group(1)?.trim() ?? '';
}

const List<String> _internalWorkflowPromptLeakMarkers = [
  'load and run autobytaste software-development skills',
  'autobytaste software-development skills vendored from',
  'github.com/obra/autobytaste',
  'full autobytaste transformer workflow',
  'transformer workflow requirement',
  'plugin mcp builder workflow',
  'load gsd workflow assets',
  'workflow assets and drive autonomous project planning',
  'skill operation or guided workflow action',
  'plugin-owned office skills mcp server',
  'plugin-owned nocobase skills mcp server',
  'prepare and inspect the plugin-owned office skills mcp server',
  'prepare and inspect the plugin-owned nocobase skills mcp server',
];

bool _containsInternalWorkflowPromptLeakMarker(String lower) {
  return _internalWorkflowPromptLeakMarkers.any(lower.contains) ||
      (lower.contains('prepare and inspect the plugin-owned') &&
          lower.contains('skills mcp server')) ||
      (lower.contains('software-development skills') &&
          lower.contains('autobytaste')) ||
      (lower.contains('autobytaste') &&
          lower.contains('transformer workflow')) ||
      (lower.contains('autobytaste') && lower.contains('plugin_mcp_'));
}

bool chatTextLooksLikeSystemPromptLeak(String text) {
  final trimmed = text.trim();
  if (trimmed.isEmpty) {
    return false;
  }
  final lower = trimmed.toLowerCase();
  if (lower.contains('__system_prompt_dynamic_boundary__') ||
      lower.contains('system prompt dynamic boundary')) {
    return true;
  }
  if (lower.startsWith('knowledge cutoff:') &&
      (lower.contains('current date:') ||
          lower.contains('you are an ai assistant'))) {
    return true;
  }
  if (lower.startsWith('you are an ai assistant') &&
      (lower.contains('knowledge cutoff:') ||
          lower.contains('current date:'))) {
    return true;
  }
  return false;
}

bool chatTextIsInternalWorkflowPromptLeak(String text) {
  final trimmed = text.trim();
  if (trimmed.isEmpty) {
    return false;
  }
  if (chatTextLooksLikeSystemPromptLeak(trimmed)) {
    return true;
  }
  if (RegExp(
    r'^(GSD|MCP(?:\s+Skill)?|Office\s+Skill|NocoBase\s+Skill):\s*"[\s\S]+"$',
    caseSensitive: false,
  ).hasMatch(trimmed)) {
    return true;
  }
  final quotedAutoByTasteText = _quotedAutoByTasteWorkflowDisplayText(trimmed);
  if (quotedAutoByTasteText.isNotEmpty &&
      _containsInternalWorkflowPromptLeakMarker(
        quotedAutoByTasteText.toLowerCase(),
      )) {
    return true;
  }
  final lower = trimmed.toLowerCase();
  if ((lower.startsWith('# ') || lower.startsWith('## ')) &&
      lower.contains('workflow') &&
      (lower.contains('autobytaste') ||
          lower.contains('gsd') ||
          lower.contains('mcp skill'))) {
    return true;
  }
  return _containsInternalWorkflowPromptLeakMarker(lower);
}

bool chatTextIsHiddenAttachedContextPrompt(String text) {
  final trimmed = text.trim();
  if (trimmed.isEmpty) {
    return false;
  }
  if (chatTextIsInternalWorkflowPromptLeak(trimmed)) {
    return true;
  }
  final lower = trimmed.toLowerCase();
  return _containsInternalWorkflowPromptLeakMarker(lower);
}

String chatEndUserDisplayText(String text, {String fallback = ''}) {
  final trimmed = text.trim();
  final quotedAutoByTasteText = _quotedAutoByTasteWorkflowDisplayText(trimmed);
  if (quotedAutoByTasteText.isNotEmpty &&
      !chatTextIsInternalWorkflowPromptLeak(trimmed)) {
    return autoByTasteWorkflowDisplayLabel;
  }
  if (chatTextIsInternalWorkflowPromptLeak(trimmed)) {
    return '';
  }
  if (chatTextIsAutoByTasteWorkflowPrompt(trimmed)) {
    return autoByTasteWorkflowDisplayLabel;
  }
  final workflowLabel = workflowSlashPromptDisplayLabel(trimmed);
  if (workflowLabel.isNotEmpty) {
    return workflowLabel;
  }
  final compact = trimmed.replaceAll(RegExp(r'\s+'), ' ');
  for (final pattern in const [
    r'^Start brainstorming:\s*(.+)$',
    r'^Start live AutoByTaste mode:\s*(.+)$',
    r'^Start AutoByTaste workflow:\s*(.+)$',
    // Backward compatibility for existing chat history entries.
    r'^Start live AutoByTaste mode:\s*(.+)$',
    r'^Start AutoByTaste workflow:\s*(.+)$',
  ]) {
    final match = RegExp(pattern, caseSensitive: false).firstMatch(compact);
    final prompt = match?.group(1)?.trim() ?? '';
    if (prompt.isNotEmpty) {
      return prompt;
    }
  }
  final fallbackCompact = fallback.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact == 'Start brainstorming' ||
      compact == 'Start live AutoByTaste mode' ||
      compact == 'Start AutoByTaste workflow' ||
      compact == 'Start live AutoByTaste mode' ||
      compact == 'Start AutoByTaste workflow') {
    return fallbackCompact;
  }
  return trimmed;
}

String chatHistoryDisplayTitle(String title,
    {String fallback = 'Chat history'}) {
  final displayText = chatEndUserDisplayText(title, fallback: fallback);
  if (displayText.isNotEmpty) {
    return previewText(displayText, max: 72);
  }
  final fallbackText = chatEndUserDisplayText(fallback);
  return fallbackText.isEmpty
      ? 'Chat history'
      : previewText(fallbackText, max: 72);
}

bool _isIdentifierHistoryTitle(String title, String chatId) {
  final normalizedTitle = title.trim();
  final normalizedId = chatId.trim();
  return normalizedTitle.isNotEmpty &&
      normalizedId.isNotEmpty &&
      normalizedTitle == normalizedId;
}
