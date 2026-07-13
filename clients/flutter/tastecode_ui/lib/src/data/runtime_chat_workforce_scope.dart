// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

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
  return chat.busy || chatHasWorkforceTracking(chat);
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
