// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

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
    final promptText = chatEndUserDisplayText(message.text).trimRight();
    final attachedModesLine = attachedContextModesCopyLine(message);
    if (attachedModesLine.isEmpty) {
      return promptText;
    }
    if (promptText.trim().isEmpty) {
      return attachedModesLine;
    }
    return '$promptText\n\n$attachedModesLine';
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
      case ConversationElementKind.text:
        if (element.text.trim().isNotEmpty) {
          return true;
        }
        break;
      case ConversationElementKind.steerPrompt:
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
      case ConversationElementKind.text:
        final text = element.text.trimRight();
        if (text.isNotEmpty) {
          lines.add(text);
        }
        break;
      case ConversationElementKind.steerPrompt:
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
