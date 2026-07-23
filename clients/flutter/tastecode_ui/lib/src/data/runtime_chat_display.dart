// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

enum MessageRole { user, assistant }

enum ConversationElementKind { text, reasoning, tool, ask, steerPrompt }

enum ConversationDisplayMode { auto, codex, lmstudio, vllm }

ConversationDisplayMode normalizeConversationDisplayMode(String value) {
  final normalized = value.trim().toLowerCase().replaceAll('_', '-');
  switch (normalized) {
    case 'lmstudio':
    case 'lm-studio':
    case 'local':
      return ConversationDisplayMode.lmstudio;
    case 'vllm':
    case 'vllm-mlx':
      return ConversationDisplayMode.vllm;
    case 'codex':
    case 'openai':
      return ConversationDisplayMode.codex;
    default:
      return ConversationDisplayMode.auto;
  }
}

ConversationDisplayMode autoFixConversationDisplayMode(String value) {
  final mode = normalizeConversationDisplayMode(value);
  return mode == ConversationDisplayMode.vllm
      ? ConversationDisplayMode.codex
      : mode;
}

String autoFixConversationDisplayValue(String value) {
  if (value.trim().isEmpty) {
    return '';
  }
  return conversationDisplayModeValue(autoFixConversationDisplayMode(value));
}

String conversationDisplayModeValue(ConversationDisplayMode mode) {
  switch (mode) {
    case ConversationDisplayMode.lmstudio:
      return 'lmstudio';
    case ConversationDisplayMode.vllm:
      return 'vllm';
    case ConversationDisplayMode.codex:
      return 'codex';
    case ConversationDisplayMode.auto:
      return 'auto';
  }
}

String previewText(String raw, {int max = 120}) {
  final display = prettyPrintCompactToolCallText(raw).trim();
  if (display.contains('\n')) {
    if (display.length <= max) {
      return display;
    }
    return '${display.substring(0, max).trimRight()}...';
  }
  final compact = display.replaceAll(RegExp(r'\s+'), ' ');
  if (compact.length <= max) {
    return compact;
  }
  return '${compact.substring(0, max).trim()}...';
}

@visibleForTesting
String prettyPrintCompactToolCallText(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty || trimmed.contains('\n')) {
    return trimmed;
  }
  final prettyJson = _prettyPrintCompactJson(trimmed);
  if (prettyJson.isNotEmpty) {
    return prettyJson;
  }
  return _prettyPrintCompactToolXml(trimmed);
}

String _prettyPrintCompactJson(String trimmed) {
  final startsJson = trimmed.startsWith('{') || trimmed.startsWith('[');
  if (!startsJson) {
    return '';
  }
  try {
    final decoded = jsonDecode(trimmed);
    return const JsonEncoder.withIndent('  ').convert(decoded);
  } catch (_) {
    return '';
  }
}

String _prettyPrintCompactToolXml(String trimmed) {
  if (!RegExp(r'<\s*/?\s*(tool_call|function|arguments|tool|name)\b')
      .hasMatch(trimmed)) {
    return trimmed;
  }
  var formatted = trimmed
      .replaceAllMapped(RegExp(r'>\s*<'), (_) => '>\n<')
      .replaceAllMapped(RegExp(r'(<arguments[^>]*>)\s*({)'), (match) {
    return '${match.group(1)}\n${match.group(2)}';
  }).replaceAllMapped(RegExp(r'(})\s*(</arguments>)'), (match) {
    return '${match.group(1)}\n${match.group(2)}';
  });

  final lines = formatted.split('\n');
  var indent = 0;
  final output = <String>[];
  for (final rawLine in lines) {
    final line = rawLine.trim();
    if (line.isEmpty) {
      continue;
    }
    final closes = RegExp(r'^</').hasMatch(line);
    if (closes) {
      indent = math.max(0, indent - 1);
    }
    output.add('${''.padLeft(indent * 2)}$line');
    final opens = RegExp(r'^<[^!?/][^>]*>$').hasMatch(line) &&
        !RegExp(r'/\s*>$').hasMatch(line) &&
        !RegExp(r'</[^>]+>$').hasMatch(line);
    if (opens) {
      indent += 1;
    }
  }
  return output.join('\n');
}

int displayContextUsed({required int used, required int max}) {
  if (max > 0 && used > max) {
    return max;
  }
  return used < 0 ? 0 : used;
}
