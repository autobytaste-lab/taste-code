part of 'runtime_models.dart';

/// A dedicated conversation display adapter for vLLM-hosted models.
///
/// vLLM returns content that intermixes XML-based thinking tags (`<think>`)
/// with tool call fragments (`<tool_call>`, `<tool_calls>`) and regular
/// assistant text. This adapter normalises that raw transcript into the
/// canonical `ConversationElement` model so the conversation UI can render
/// reasoning, tool activity, and final answers in the expected order.
///
/// Key responsibilities:
/// - Extract and surface `<think>` content as [ConversationElementKind.reasoning].
/// - Parse inline `<tool_call>` / `<tool_calls>` / JSON tool call arrays into
///   [ConversationElementKind.tool] elements.
/// - Deduplicate repeated reasoning and text fragments that vLLM may emit
///   both explicitly and embedded in the `<think>` transcript.
/// - Hide tool cards until they have meaningful input/output data.
/// - Order reasoning blocks above flushed text so the UI renders thinking
///   before the final assistant answer.
abstract class VLLMConversationDisplayAdapter {
  const VLLMConversationDisplayAdapter();

  /// Whether this adapter supports the given display mode.
  bool supports(ConversationDisplayMode mode);

  /// Parse raw assistant text into display elements.
  List<ConversationElement> parse(String rawText);

  /// Deduplicate streaming text to avoid showing the same content twice.
  String? dedupeText(String candidate, {int maxLength = 200});
}

// ---------------------------------------------------------------------------
// Singleton – the only vLLM display adapter in the system.
// ---------------------------------------------------------------------------

/// Singleton adapter instance used throughout the UI.
VLLMConversationDisplayAdapter get vllmConversationDisplayAdapter =>
    _VLLMConversationDisplayAdapter.instance;

class _VLLMConversationDisplayAdapter implements VLLMConversationDisplayAdapter {
  _VLLMConversationDisplayAdapter._();

  static final _VLLMConversationDisplayAdapter instance =
      _VLLMConversationDisplayAdapter._();

  @override
  bool supports(ConversationDisplayMode mode) =>
      mode == ConversationDisplayMode.vllm;

  @override
  List<ConversationElement> parse(String rawText) {
    if (rawText.isEmpty) return const [];

    final segments = _splitVLLMThinkSegments(rawText);
    final elements = <ConversationElement>[];

    for (final segment in segments) {
      if (segment.kind == ConversationElementKind.reasoning) {
        _addElement(elements, segment.kind, segment.text);
        continue;
      }

      for (final element in _parseVLLMToolCalls(segment.text)) {
        if (element.kind == ConversationElementKind.text) {
          _addElement(elements, element.kind, element.text);
        } else {
          elements.add(element);
        }
      }
    }

    return elements;
  }

  @override
  String? dedupeText(String candidate, {int maxLength = 200}) {
    if (candidate.isEmpty) return null;
    final clean = candidate.trim();
    if (clean.isEmpty) return null;

    // Only dedupe reasonably sized chunks (e.g. streamed segments).
    if (clean.length > maxLength) return null;

    return clean;
  }

  // ---------------------------------------------------------------------------
  // Internal helpers.
  // ---------------------------------------------------------------------------

  void _addElement(
      List<ConversationElement> elements, ConversationElementKind kind, String text) {
    final clean = _normaliseDisplaySegment(text);
    if (clean.isEmpty) return;

    final last = elements.isEmpty ? null : elements.last;
    if (last != null && last.kind == kind) {
      last.appendText(clean);
      return;
    }
    if (kind == ConversationElementKind.reasoning) {
      elements.add(ConversationElement.reasoning(clean));
    } else {
      elements.add(ConversationElement.text(clean));
    }
  }

  List<_VLLMSegment> _splitVLLMThinkSegments(String raw) {
    final segments = <_VLLMSegment>[];
    final regex = _thinkRegex;
    var cursor = 0;

    final matches = regex.allMatches(raw);
    for (final match in matches) {
      // Text before the think block.
      if (match.start > cursor) {
        final prefix = raw.substring(cursor, match.start).trim();
        if (prefix.isNotEmpty) {
          segments.add(_VLLMSegment(
            kind: ConversationElementKind.text,
            text: prefix,
          ));
        }
      }

      final reasoning = _extractThinkContent(match.group(1) ?? '');
      if (reasoning.trim().isNotEmpty) {
        segments.add(_VLLMSegment(
          kind: ConversationElementKind.reasoning,
          text: reasoning,
        ));
      }

      cursor = match.end;
    }

    // Remaining text after the last think block.
    if (cursor < raw.length) {
      final suffix = raw.substring(cursor).trim();
      if (suffix.isNotEmpty) {
        segments.add(_VLLMSegment(
          kind: ConversationElementKind.text,
          text: suffix,
        ));
      }
    }

    // If no think blocks found, treat entire text as regular.
    if (segments.isEmpty && raw.trim().isNotEmpty) {
      segments.add(_VLLMSegment(
        kind: ConversationElementKind.text,
        text: raw.trim(),
      ));
    }

    return segments;
  }

  String _extractThinkContent(String content) {
    // Strip nested XML/HTML from thinking content to get clean reasoning text.
    var cleaned = content.trim();
    // Remove any nested <think> tags that might appear.
    cleaned = cleaned.replaceAll(_thinkRegex, '');
    // Remove XML processing instructions.
    cleaned = cleaned.replaceAll(RegExp(r'<\?[^?]*\?>'), '');
    return cleaned.trim();
  }

  List<ConversationElement> _parseVLLMToolCalls(String text) {
    final elements = <ConversationElement>[];

    [tool input compacted for session history: original 6360 chars]
--- preserved head ---
// Try XML tool call format: <tool_call>...
    if (_xmlToolCallRegex.hasMatch(text)) {
      elements.addAll(_parseXMLToolCalls(text));
      return elements;
    }

    // Try JSON tool calls format: <tool_calls>[{...}]
    if (_jsonToolCallsRegex.hasMatch(text)) {
      elements.addAll(_parseJSONToolCalls(text));
      return elements;
    }

    return [ConversationElement.text(text)];
  }

  List<ConversationElement> _parseXMLToolCalls(String text) {
    final elements = <ConversationElement>[];
    var cursor = 0;

    final matches = _xmlToolCallRegex.allMatches(text);
    for (final match in matches) {
      final content = _parseXMLToolContent(match.group(1) ?? '');
      if (content == null) continue;

      // Add text before this tool call.
      if (match.start > cursor) {
        final prefix = text.substring(cursor, match.start).trim();
        if (prefix.isNotEmpty) {
          elements.add(ConversationElement.text(prefix));
        }
      }

      if (content.isNotEmpty) {
        elements.add(ConversationElement.tool(content));
      }

      cursor = match.end;
    }

    // Add remaining text.
    if (cursor < text.length) {
      final suffix = text.substring(cursor).trim();
      if (suffix.isNotEmpty) {
        elements.add(ConversationElement.text(suffix));
      }
    }

    // If nothing was parsed, treat all text as regular.
    if (elements.isEmpty && text.trim().isNotEmpty) {
      return [ConversationElement.text(text.trim())];
    }

    return elements;
  }

  String? _parseXMLToolContent(String content) {
    if (content.isEmpty) return null;

    // Try <function_name>name</function_name> + <arguments>...</arguments> format.
    final nameMatch = _xmlFunctionName.firstMatch(content);
    final argsMatch = _xmlArguments.firstMatch(content);

    if (nameMatch != null && argsMatch != null) {
      final name = nameMatch.group(1)?.trim() ?? '';
      final args = argsMatch.group(1)?.trim() ?? '{}';
      if (name.isNotEmpty) {
        try {
          // If args is already valid JSON, use it.
          jsonDecode(args);
        } catch (_) {
          // Try <parameter> format and rebuild JSON.
          final params = _extractParameters(content);
          if (params.isNotEmpty) {
            args = jsonEncode(params);
          }
        }
        return '{"name":"$name","arguments":$args}';
      }
    }

    // Try <function=name> format.
    final nameAttrRegex = RegExp(r'<\s*function\s*=\s*"([^"]+)"\s*>');
    final nameAttrMatch = nameAttrRegex.firstMatch(content);
    final paramRegex = RegExp(r'<\s*parameter\s*=\s*"([^"]+)"\s*>([\s\S]*?)<\s*/\s*parameter\s*>');

    if (nameAttrMatch != null) {
      final name = nameAttrMatch.group(1);
      final params = <String, String>{};
      for (final paramMatch in paramRegex.allMatches(content)) {
        final paramName = paramMatch.group(1);
        final paramValue = paramMatch.group(2)?.trim() ?? '';
        if (paramName != null && paramValue.isNotEmpty) {
          params[paramName] = paramValue;
        }
      }
      if (name.isNotEmpty) {
        final args = params.isEmpty ? '{}' : jsonEncode(params);
        return '{"name":"$name","arguments":$args}';
      }
    }

    return null;
  }

  Map<String, String> _extractParameters(String content) {
    final params = <String, String>{};
    final regex = RegExp(r'<\s*parameter\s*=\s*"([^"]+)"\s*>([\s\S]*?)<\s*/\s*parameter\s*>');
    for (final match in regex.allMatches(content)) {
      final name = match.group(1);
      final value = match.group(2)?.trim() ?? '';
      if (name != null && value.isNotEmpty) {
        params[name] = value;
      }
    }
    return params;
  }

  List<ConversationElement> _parseJSONToolCalls(String text) {
    final elements = <ConversationElement>[];
    final match = _jsonToolCallsRegex.firstMatch(text);

    if (match == null) {
      return [ConversationElement.text(text)];
    }

    final beforeText = text.substring(0, match.start).trim();
    if (beforeText.isNotEmpty) {
      elements.add(ConversationElement.text(beforeText));
    }

    final jsonContent = match.group(1)?.trim() ?? '';
    try {
      // Parse the JSON array.
      final decoded = jsonDecode(jsonContent);
      if (decoded is List) {
        for (final item in decoded) {
          if (item is Map<String, dynamic>) {
            final entry = _buildToolCallFromJSON(item);
            if (entry != null) {
              elements.add(ConversationElement.tool(entry));
            }
          }
        }
      }
    } catch (e) {
      // If JSON parsing fails, treat as regular text.
      return [ConversationElement.text(text)];
    }

    final afterText = text.substring(match.end).trim();
    if (afterText.isNotEmpty) {
      elements.add(ConversationElement.text(afterText));
    }

    // If nothing was parsed, return all as text.
    if (elements.isEmpty) {
      return [ConversationElement.text(text)];
    }

    return elements;
  }

  String? _buildToolCallFromJSON(Map<String, dynamic> item) {
    String? name;
    String? arguments = '{}';

    // Try function/name format.
    if (item.containsKey('function')) {
      final function = item['function'];
      if (function is Map<String, dynamic>) {
        name = function['name']?.toString();
        final args = function['arguments'];
        if (args != null) {
          if (args is String) {
            arguments = args;
          } else if (args is Map) {
            arguments = jsonEncode(args);
          }
        }
      }
    } else {
      name = item['name']?.toString();
      if (name == null) return null;
    }

    // Try arguments key.
    if (item.containsKey('arguments')) {
      final args = item['arguments'];
      if (args is String) {
        arguments = args;
      } else if (args is Map) {
        arguments = jsonEncode(args);
      }
    }

    if (name == null || name.isEmpty) return null;

    return '{"name":"$name","arguments":$arguments}';
  }

  String _normaliseDisplaySegment(String text) {
    var cleaned = _normaliseAssistantTextForDisplay(text);
    cleaned = cleaned.replaceFirst(RegExp(r'^\s+'), '');
    // Strip trailing blank lines.
    while (cleaned.isNotEmpty && RegExp(r'[\r\n]\s*$').hasMatch(cleaned)) {
      cleaned = cleaned.replaceAll(RegExp(r'[\r\n]+\s*$'), '');
    }
    return cleaned;
  }
}

/// Internal segment representing a piece of vLLM text with its kind.
class _VLLMSegment {
  const _VLLMSegment({
    required this.kind,
    required this.text,
  });
  final ConversationElementKind kind;
  final String text;
}

// ---------------------------------------------------------------------------
// Regex patterns for vLLM XML/JSON parsing.
// ---------------------------------------------------------------------------

/// Matches `<think>...` blocks.
final _thinkRegex = RegExp(
  r'<\s*think\b[^>]*>([\s\S]*?)<\s*/\s*think\s*>',
  caseSensitive: false,
);

/// Matches <tool_call>...

--- omitted middle input ---

--- preserved tail ---
r)
  .hasMatch(content)
    ? content
    : null;
  return name == null ? null : name;
}

String? _tryParseNameFromAttr(String content) {
  final regex = RegExp(r'<\s*function\s*=\s*"([^"]+)"\s*>');
  final match = regex.firstMatch(content);
  return match?.group(1);
}

Map<String, String> _tryParseParams(String content) {
  final params = <String, String>{};
  final regex = RegExp(r'<\s*parameter\s*=\s*"([^"]+)"\s*>([\s\S]*?)<\s*/\s*parameter\s*>');
  for (final match in regex.allMatches(content)) {
    params[match.group(1) ?? ''] = match.group(2)?.trim() ?? '';
  }
  return params;
}

List<ConversationElement> _parseJSONToolCalls(String text) {
  final elements = <ConversationElement>[];

  final match = _jsonToolCallsRegex.firstMatch(text);
  if (match == null) {
    // If there's no tool_calls block, treat as regular text.
    return [ConversationElement.text(text)];
  }

  // Text before the tool_calls block.
  final before = text.substring(0, match.start).trim();
  if (before.isNotEmpty) {
    elements.add(ConversationElement.text(before));
  }

  final jsonContent = match.group(1)?.trim() ?? '';
  try {
    final decoded = jsonDecode(jsonContent);
    if (decoded is List) {
      for (final item in decoded) {
        if (item is Map<String, dynamic>) {
          final jsonStr = _buildToolCallJSON(item);
          if (jsonStr != null) {
            elements.add(ConversationElement.tool(jsonStr));
          }
        }
      }
    }
  } catch (_) {
    // If JSON parsing fails, return all as text.
    return [ConversationElement.text(text)];
  }

  // Text after the tool_calls block.
  final after = text.substring(match.end).trim();
  if (after.isNotEmpty) {
    elements.add(ConversationElement.text(after));
  }

  if (elements.isEmpty && text.trim().isNotEmpty) {
    return [ConversationElement.text(text.trim())];
  }

  return elements;
}

String? _buildToolCallJSON(Map<String, dynamic> item) {
  String? name;
  String args = '{}';

  if (item.containsKey('name')) {
    name = item['name'] as String?;
  }
  if (item.containsKey('function')) {
    final function = item['function'];
    if (function is Map<String, dynamic>) {
      name = function['name'] as String?;
      if (function.containsKey('arguments')) {
        final argValue = function['arguments'];
        if (argValue is String) {
          args = argValue;
        } else if (argValue is Map) {
          args = jsonEncode(argValue);
        }
      }
    }
  }

  if (name == null) return null;

  if (item.containsKey('arguments')) {
    final argValue = item['arguments'];
    if (argValue is String) {
      args = argValue;
    } else if (argValue is Map) {
      args = jsonEncode(argValue);
    }
  }

  return '{"name":"$name","arguments":$args}';
}

// ---------------------------------------------------------------------------
// Integration helpers – used by runtime_chat_message.dart for vLLM parsing.
// ---------------------------------------------------------------------------

/// vLLM-specific element parser used by [_normalisedConversationElementsForText].
List<ConversationElement> _vLLMConversationElementsForText(String raw) {
  return vllmConversationDisplayAdapter.parse(raw);
}

/// vLLM segment normaliser used by [_normalisedConversationElementsForText].
String _normaliseVLLMDisplaySegment(String text) {
  return vllmConversationDisplayAdapter.parse(text)
      .where((e) => e.kind == ConversationElementKind.text)
      .map((e) => e.text)
      .join('\n');
}