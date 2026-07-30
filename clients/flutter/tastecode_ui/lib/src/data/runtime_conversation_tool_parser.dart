// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class ToolParserDisplayResult {
  const ToolParserDisplayResult({
    required this.elements,
    required this.changed,
  });

  final List<ConversationElement> elements;
  final bool changed;
}

abstract class ConversationToolParserDisplayAdapter {
  const ConversationToolParserDisplayAdapter();

  bool supports(String parserName);

  ToolParserDisplayResult parse(String text);
}

class ConversationToolParserDisplayRegistry {
  const ConversationToolParserDisplayRegistry(this.adapters);

  final List<ConversationToolParserDisplayAdapter> adapters;

  ToolParserDisplayResult parse(String text, String parserName) {
    if (text.isEmpty) {
      return const ToolParserDisplayResult(
        elements: <ConversationElement>[],
        changed: false,
      );
    }
    final adapter =
        adapters.cast<ConversationToolParserDisplayAdapter?>().firstWhere(
              (adapter) => adapter?.supports(parserName) ?? false,
              orElse: () => null,
            );
    if (adapter == null) {
      return ToolParserDisplayResult(
        elements: <ConversationElement>[ConversationElement.text(text)],
        changed: false,
      );
    }
    return adapter.parse(text);
  }
}

const ConversationToolParserDisplayRegistry
    _conversationToolParserDisplayRegistry =
    ConversationToolParserDisplayRegistry(<ConversationToolParserDisplayAdapter>[
  QwenToolParserDisplayAdapter(),
]);

ToolParserDisplayResult _conversationToolParserElementsForText(
  String text,
  String parserName,
) {
  return _conversationToolParserDisplayRegistry.parse(text, parserName);
}

class QwenToolParserDisplayAdapter
    extends ConversationToolParserDisplayAdapter {
  const QwenToolParserDisplayAdapter();

  static final RegExp _blockPattern = RegExp(
    r'🔧TOOL_CALL_START_9f8e7d6c5b4a3210\s*(.*?)\s*🔚TOOL_CALL_END_0123456789abcdef',
    dotAll: true,
  );
  static final RegExp _functionNamePattern = RegExp(
    r'<function_name>\s*([\s\S]*?)\s*</function_name>',
    caseSensitive: false,
  );
  static final RegExp _parametersPattern = RegExp(
    r'<parameters>\s*([\s\S]*?)\s*</parameters>',
    caseSensitive: false,
  );

  @override
  bool supports(String parserName) {
    final normalized = _normaliseToolParserName(parserName);
    return normalized == 'qwen-tool-parser' ||
        normalized == 'qwen-tool' ||
        normalized == 'pi-qwen-tool-parser' ||
        normalized == 'pi-qwen-tool' ||
        normalized == 'qwen-xml-delimiters';
  }

  @override
  ToolParserDisplayResult parse(String text) {
    final elements = <ConversationElement>[];
    var cursor = 0;
    var changed = false;
    var toolIndex = 0;

    void addText(String value) {
      final followsTool = elements.isNotEmpty &&
          elements.last.kind == ConversationElementKind.tool;
      final source =
          followsTool ? value.replaceFirst(RegExp(r'^[\s\r\n]+'), '') : value;
      final clean = _normaliseAssistantTextForDisplay(source);
      if (clean.isEmpty) {
        return;
      }
      final last = elements.isEmpty ? null : elements.last;
      if (last != null && last.kind == ConversationElementKind.text) {
        last.appendText(clean);
      } else {
        elements.add(ConversationElement.text(clean));
      }
    }

    for (final match in _blockPattern.allMatches(text)) {
      changed = true;
      addText(text.substring(cursor, match.start));
      final body = match.group(1) ?? '';
      final name =
          _functionNamePattern.firstMatch(body)?.group(1)?.trim() ?? '';
      if (name.isNotEmpty) {
        final args = _normaliseQwenToolArguments(
          _parametersPattern.firstMatch(body)?.group(1),
        );
        elements.add(ConversationElement.tool(RuntimeTool(
          id: 'display_qwen_tool_${toolIndex++}',
          name: name,
          input: args,
          output: '',
          isError: false,
          running: false,
        )));
      }
      cursor = match.end;
    }
    addText(text.substring(cursor));

    final withoutPartial = _stripPartialQwenToolCall(elements, text);
    if (withoutPartial.changed) {
      changed = true;
      return withoutPartial;
    }
    return ToolParserDisplayResult(
      elements: List<ConversationElement>.unmodifiable(elements),
      changed: changed,
    );
  }

  ToolParserDisplayResult _stripPartialQwenToolCall(
    List<ConversationElement> elements,
    String original,
  ) {
    final start = original.lastIndexOf('🔧TOOL_CALL_START_9f8e7d6c5b4a3210');
    if (start < 0) {
      return ToolParserDisplayResult(
        elements: List<ConversationElement>.unmodifiable(elements),
        changed: false,
      );
    }
    final end = original.indexOf('🔚TOOL_CALL_END_0123456789abcdef', start);
    if (end >= 0) {
      return ToolParserDisplayResult(
        elements: List<ConversationElement>.unmodifiable(elements),
        changed: false,
      );
    }
    final stripped = original.substring(0, start);
    final parsed = parse(stripped);
    return ToolParserDisplayResult(elements: parsed.elements, changed: true);
  }
}

String _normaliseToolParserName(String value) {
  return value.trim().toLowerCase().replaceAll('_', '-');
}

String _normaliseQwenToolArguments(String? raw) {
  final value = raw?.trim() ?? '';
  if (value.isEmpty) {
    return '{}';
  }
  try {
    final decoded = jsonDecode(value);
    return jsonEncode(decoded);
  } catch (_) {
    // Match github.com/cmcconomy/pi-qwen-tool-parser's forgiving behavior:
    // malformed <parameters> content should not prevent displaying the tool
    // call, but the arguments fall back to an empty JSON object.
    return '{}';
  }
}

class _VLLMTextSegment {
  const _VLLMTextSegment(this.kind, this.text);

  final ConversationElementKind kind;
  final String text;
}

List<ConversationElement> _vLLMConversationElementsForText(String raw) {
  if (raw.isEmpty) {
    return const [];
  }
  final elements = <ConversationElement>[];
  void addElement(ConversationElementKind kind, String text) {
    final clean = _normaliseVLLMDisplaySegment(text);
    if (clean.isEmpty) {
      return;
    }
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

  for (final segment in _splitVLLMThinkSegments(raw)) {
    if (segment.kind == ConversationElementKind.reasoning) {
      addElement(segment.kind, segment.text);
      continue;
    }
    for (final element in _vLLMToolCallElementsForText(segment.text)) {
      if (element.kind == ConversationElementKind.text) {
        addElement(ConversationElementKind.text, element.text);
      } else {
        elements.add(element);
      }
    }
  }
  return elements;
}

List<ConversationElement> _vLLMToolCallElementsForText(String raw) {
  if (raw.isEmpty) {
    return const [];
  }
  final elements = <ConversationElement>[];
  var cursor = 0;
  var toolIndex = 0;

  void addText(String value) {
    if (value.isEmpty) {
      return;
    }
    final last = elements.isEmpty ? null : elements.last;
    if (last != null && last.kind == ConversationElementKind.text) {
      last.appendText(value);
    } else {
      elements.add(ConversationElement.text(value));
    }
  }

  void addTool(RuntimeTool tool) {
    elements.add(ConversationElement.tool(
      tool.copyWith(
        id: tool.id.trim().isNotEmpty
            ? tool.id
            : 'display_vllm_tool_${toolIndex++}',
      ),
    ));
  }

  final blockPattern = RegExp(
    r'''<\s*tool_calls?\b[^>]*>[\s\S]*?<\s*/\s*tool_calls?\s*>|<\s*function\s*=\s*["']?[^>"']+["']?\s*>[\s\S]*?<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>''',
    caseSensitive: false,
  );

  for (final match in blockPattern.allMatches(raw)) {
    addText(raw.substring(cursor, match.start));
    final block = match.group(0) ?? '';
    final tools = _runtimeToolsFromVLLMToolCallBlock(block);
    if (tools.isEmpty) {
      addText(block);
    } else {
      for (final tool in tools) {
        addTool(tool);
      }
    }
    cursor = match.end;
  }
  addText(raw.substring(cursor));
  return List<ConversationElement>.unmodifiable(elements);
}

List<RuntimeTool> _runtimeToolsFromVLLMToolCallBlock(String block) {
  final tools = <RuntimeTool>[];

  RuntimeTool? toolFromJson(dynamic decoded) {
    final map = _jsonMap(decoded);
    if (map.isEmpty) {
      return null;
    }
    final function = _jsonMap(map['function']);
    final source = function.isNotEmpty ? function : map;
    final name = firstNonEmpty([
      _string(source['name']),
      _string(source['tool_name'] ?? source['toolName']),
    ]);
    if (name.isEmpty) {
      return null;
    }
    final rawArguments = source.containsKey('arguments')
        ? source['arguments']
        : source.containsKey('parameters')
            ? source['parameters']
            : source['input'];
    final input = rawArguments is String
        ? _normaliseVLLMToolArguments(rawArguments)
        : jsonEncode(rawArguments ?? const <String, dynamic>{});
    return RuntimeTool(
      id: _string(map['id']),
      name: name,
      input: input,
      output: '',
      isError: false,
      running: false,
    );
  }

  final body = block
      .replaceFirst(
          RegExp(r'^\s*<\s*tool_calls?\b[^>]*>\s*', caseSensitive: false), '')
      .replaceFirst(
          RegExp(r'\s*<\s*/\s*tool_calls?\s*>\s*$', caseSensitive: false), '')
      .trim();

  if (body.startsWith('{') || body.startsWith('[')) {
    try {
      final decoded = jsonDecode(body);
      if (decoded is List) {
        for (final item in decoded) {
          final tool = toolFromJson(item);
          if (tool != null) {
            tools.add(tool);
          }
        }
      } else {
        final tool = toolFromJson(decoded);
        if (tool != null) {
          tools.add(tool);
        }
      }
    } catch (_) {
      // Fall through to XML parsing below; some vLLM wrappers contain XML.
    }
  }

  final functionPattern = RegExp(
    r'''<\s*function\s*=\s*["']?([^>"']+)["']?\s*>([\s\S]*?)<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>''',
    caseSensitive: false,
  );
  for (final match in functionPattern.allMatches(body)) {
    final name = (match.group(1) ?? '').trim();
    if (name.isEmpty) {
      continue;
    }
    final params = <String, dynamic>{};
    final functionBody = match.group(2) ?? '';
    final parameterPattern = RegExp(
      r'''<\s*parameter\s*=\s*["']?([^>"']+)["']?\s*>([\s\S]*?)<\s*/\s*parameter(?:\s*=\s*[^>]*)?\s*>''',
      caseSensitive: false,
    );
    for (final param in parameterPattern.allMatches(functionBody)) {
      final key = (param.group(1) ?? '').trim();
      if (key.isEmpty) {
        continue;
      }
      params[key] = _decodeHtmlEntities((param.group(2) ?? '').trim());
    }
    tools.add(RuntimeTool(
      id: '',
      name: name,
      input: jsonEncode(params),
      output: '',
      isError: false,
      running: false,
    ));
  }

  return List<RuntimeTool>.unmodifiable(tools);
}

String _normaliseVLLMToolArguments(String raw) {
  final value = raw.trim();
  if (value.isEmpty) {
    return '{}';
  }
  try {
    return jsonEncode(jsonDecode(value));
  } catch (_) {
    return value;
  }
}

String _decodeHtmlEntities(String value) {
  return value
      .replaceAll('&quot;', '"')
      .replaceAll('&#34;', '"')
      .replaceAll('&apos;', "'")
      .replaceAll('&#39;', "'")
      .replaceAll('&lt;', '<')
      .replaceAll('&gt;', '>')
      .replaceAll('&amp;', '&');
}

String _normaliseVLLMDisplaySegment(String text) {
  final clean = _normaliseAssistantTextForDisplay(
    _stripDanglingVLLMThinkFragments(text),
  );
  var display = clean.replaceFirst(RegExp(r'^\s+'), '');
  // Also strip trailing blank lines to prevent empty visual gaps between
  // text segments and subsequent tool/activity elements.
  while (display.isNotEmpty && RegExp(r'[\r\n]\s*$').hasMatch(display)) {
    display = display.replaceAll(RegExp(r'[\r\n]+\s*$'), '');
  }
  return display;
}

List<_VLLMTextSegment> _splitVLLMThinkSegments(String raw) {
  final tagPattern = RegExp(
    r'<\s*(/?)\s*think(?:ing)?\s*>',
    caseSensitive: false,
  );
  final out = <_VLLMTextSegment>[];
  var cursor = 0;
  var inThink = false;

  void addSegment(int start, int end) {
    if (end <= start) {
      return;
    }
    out.add(_VLLMTextSegment(
      inThink
          ? ConversationElementKind.reasoning
          : ConversationElementKind.text,
      raw.substring(start, end),
    ));
  }

  for (final match in tagPattern.allMatches(raw)) {
    final isClose = (match.group(1) ?? '').isNotEmpty;
    if (isClose && !inThink) {
      // Some vLLM chat templates (notably Qwen3-style templates with
      // `enable_thinking`) stream the hidden reasoning prefix without an
      // opening `<think>` tag and only emit `</think>` before the final
      // assistant answer. Treat the text before a close-only marker as
      // reasoning so the UI can retroactively detect the template boundary
      // instead of rendering the raw chain-of-thought as normal answer text.
      if (match.start > cursor) {
        out.add(_VLLMTextSegment(
          ConversationElementKind.reasoning,
          raw.substring(cursor, match.start),
        ));
      }
    } else {
      addSegment(cursor, match.start);
    }
    inThink = !isClose;
    cursor = match.end;
  }
  addSegment(cursor, raw.length);
  return out;
}

String _stripDanglingVLLMThinkFragments(String text) {
  return text
      .replaceAll(
        RegExp(
          r'<\s*/?\s*t(?:h(?:i(?:n(?:k(?:i(?:n(?:g)?)?)?)?)?)?)?\s*$',
          caseSensitive: false,
        ),
        '',
      )
      .replaceAll(
        RegExp(r'<\s*/\s*think(?:ing)?\s*>', caseSensitive: false),
        '',
      );
}
