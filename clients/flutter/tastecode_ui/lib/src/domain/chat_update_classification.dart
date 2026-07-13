// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../tastecode_ui.dart';

enum ChatUpdateClass {
  activeVisible,
  inactiveChat,
  globalSummary,
  terminal,
}

@immutable
class ChatSummarySignal {
  const ChatSummarySignal({
    required this.preview,
    required this.status,
    required this.running,
    required this.waiting,
    required this.toolCount,
  });

  final String preview;
  final String status;
  final bool running;
  final bool waiting;
  final int toolCount;
}

ChatUpdateClass classifyChatUpdate({
  required bool active,
  required String eventType,
  required bool summaryChanged,
}) {
  final normalizedType = eventType.trim().toLowerCase();
  if (normalizedType == 'done' || normalizedType == 'error') {
    return ChatUpdateClass.terminal;
  }
  if (active) {
    return ChatUpdateClass.activeVisible;
  }
  if (summaryChanged) {
    return ChatUpdateClass.globalSummary;
  }
  return ChatUpdateClass.inactiveChat;
}

bool chatSummaryChanged(ChatSummarySignal before, ChatSummarySignal after) {
  return before.preview != after.preview ||
      before.status != after.status ||
      before.running != after.running ||
      before.waiting != after.waiting ||
      before.toolCount != after.toolCount;
}
