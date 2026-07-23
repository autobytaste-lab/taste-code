// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

/// Normalises assistant text for display in the conversation UI.
///
/// Removes trailing newlines and whitespace that would create unwanted empty
/// visual gaps between the assistant's text and subsequent elements like tool
/// calls, especially when streamed from local/vLLM providers.
///
/// Also strips all known tool call markup formats that can leak into the
/// visible text output, such as:
///   - <tool_call>...</tool_call> / <tool_calls>...</tool_calls> (vLLM XML wrappers)
///   - function=NAME><parameter=K>...</parameter>            (orphaned vLLM fragments)
///   - <function=NAME>...</function>                         (qwen3xml inline)
///   - <invoke name="NAME"><parameter name="K">V</parameter>...</invoke> (hermes)
///   - <invoke name="NAME">...</invoke>                      (hermes short)
///   - [TOOL_CALLS][{"name":"NAME","arguments":{...}}]       (mistral)
///   - <tool_code>...</tool_code>                            (legacy)
String _normaliseAssistantTextForDisplay(String text) {
  var result = text;

  // Layer 0: <tool_call>...</tool_call> and <tool_calls>...</tool_calls>
  // wrappers. This must run before the inner XML/JSON formats so empty
  // wrappers are not left visible. vLLM-compatible parsers vary in case and
  // can emit plural wrappers.
  result = result.replaceAll(
      RegExp(r'<\s*tool_calls?\b[^>]*>.*?(?:<\s*/\s*tool_calls?\s*>|$)',
          dotAll: true, caseSensitive: false),
      '');

  // Layer 1: orphaned or complete <function=...>...</function> fragments.
  // vLLM streams can fail after the opening tag was already consumed by a
  // previous chunk, leaving visible text like function=bash><parameter=...
  result = result.replaceAll(
      RegExp(
          r'''(?:<\s*function\s*=\s*["']?[^>"']+["']?\s*>.*?(?:<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>|$)|(?:^|\s)function\s*=\s*["']?[^>"']+["']?\s*>.*?(?:(?:<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>(?:<\s*/\s*tool_calls?\s*>)?)|<\s*/\s*tool_calls?\s*>|$)\s*)''',
          dotAll: true, caseSensitive: false),
      '');

  // Layer 1b: orphaned parameter fragments when the stream starts even later.
  result = result.replaceAll(
      RegExp(
          r'''(?:<\s*parameter\s*=\s*["']?[^>"']+["']?\s*>.*?(?:<\s*/\s*parameter(?:\s*=\s*[^>]*)?\s*>|$)|(?:^|\s)parameter\s*=\s*["']?[^>"']+["']?\s*>.*?(?:(?:<\s*/\s*parameter(?:\s*=\s*[^>]*)?\s*>(?:<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>)?(?:<\s*/\s*tool_calls?\s*>)?)|(?:<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>(?:<\s*/\s*tool_calls?\s*>)?)|<\s*/\s*tool_calls?\s*>|$)\s*)''',
          dotAll: true, caseSensitive: false),
      '');

  // Layer 2: <invoke name="...">...</invoke> (hermes format)
  result = result.replaceAll(
      RegExp(
          r'''<\s*invoke\s+name\s*=\s*["'][^"']*["'][^>]*>.*?<\s*/\s*invoke\s*>''',
          dotAll: true, caseSensitive: false),
      '');

  // Layer 3: [TOOL_CALLS][...] (mistral format)
  result = result.replaceAll(
      RegExp(r'\[TOOL_CALLS\]\[.*?\]', dotAll: true, caseSensitive: false), '');

  // Layer 4: <tool_code>...</tool_code> (legacy)
  result = result.replaceAll(
      RegExp(r'<\s*tool_code\b[^>]*>.*?<\s*/\s*tool_code\s*>',
          dotAll: true, caseSensitive: false),
      '');

  // Layer 5: dangling close tags from partial stream chunks.
  result = result.replaceAll(
      RegExp(
          r'<\s*/\s*(?:parameter|function)(?:\s*=\s*[^>]*)?\s*>|<\s*/\s*tool_calls?\s*>',
          dotAll: true,
          caseSensitive: false),
      '');

  // Layer 5b: orphaned named close-tag tails from chunk boundaries. For
  // example, a split </function=bash> close tag can leave just "=bash>" visible
  // after the preceding "</function" fragment was already filtered. A split
  // </function=grep_search> can also leave just "grep_search>" if the slash,
  // tag name, and equals sign were consumed in a previous chunk. Some streams
  // can also leave a short prefix like "t=todo_write>".
  result = result.replaceAllMapped(
      RegExp(
          r'(^|\s)(?:=\s*[A-Za-z_][\w.-]*|[A-Za-z_][\w.-]*\s*=\s*[A-Za-z_][\w.-]*[_-][\w.-]*|[A-Za-z_][\w.-]*[_-][\w.-]*)\s*>',
          caseSensitive: false),
      (match) => match.group(1) ?? '');

  result = _collapseAdjacentRepeatedAssistantText(result);

  // Strip trailing line whitespace/newlines that always create visual gaps.
  // The markdown/text renderers treat trailing \n\n as extra blank lines,
  // which appear between the assistant text block and the next tool call
  // or activity summary. Preserve ordinary trailing spaces because live
  // token streams can split prose at word boundaries before a tool event.
  result = result.replaceFirst(RegExp(r'[\t ]*[\r\n]+[\t \r\n]*$'), '');

  // Parser-specific optimisations can be added here in the future:
  //   if (toolCallParser == 'hermes') { ... }
  //   if (toolCallParser == 'mistral') { ... }

  return result;
}

const int _assistantWholeRepeatCollapseMaxChars = 12000;

String _collapseAdjacentRepeatedAssistantText(String text) {
  // Whole-string repeated-output collapse is useful for small LM Studio
  // glitches, but its split-point scan is O(n²) because each candidate creates
  // and normalizes two substrings. Skip that pass for large final messages; the
  // adjacent-sentence pass below is linear and catches the common visible
  // duplicate pattern without pegging the UI isolate.
  var value = text;
  if (text.length <= _assistantWholeRepeatCollapseMaxChars) {
    while (true) {
      final collapsed = _collapseWholeAdjacentRepeatedAssistantText(value);
      if (collapsed == value) {
        break;
      }
      value = collapsed;
    }
  }
  return _collapseAdjacentRepeatedAssistantSentences(value);
}

String _collapseWholeAdjacentRepeatedAssistantText(String text) {
  final core = text.trim();
  if (lmStudioRepeatedAssistantTextKey(core).isEmpty) {
    return text;
  }
  final leading = RegExp(r'^\s*').firstMatch(text)?.group(0) ?? '';
  final trailing = RegExp(r'\s*$').firstMatch(text)?.group(0) ?? '';
  for (var i = 1; i < core.length; i++) {
    if (!_assistantRepeatedTextSplitBoundary(core, i)) {
      continue;
    }
    final left = core.substring(0, i).trim();
    final right = core.substring(i).trim();
    final key = lmStudioRepeatedAssistantTextKey(left);
    if (key.isNotEmpty && key == lmStudioRepeatedAssistantTextKey(right)) {
      return '$leading$left$trailing';
    }
  }
  return text;
}

bool _assistantRepeatedTextSplitBoundary(String text, int index) {
  if (index <= 0 || index >= text.length) {
    return false;
  }
  final previous = text.codeUnitAt(index - 1);
  final next = text.codeUnitAt(index);
  return previous == 0x20 ||
      previous == 0x09 ||
      previous == 0x0A ||
      previous == 0x0D ||
      previous == 0x2E ||
      previous == 0x21 ||
      previous == 0x3F ||
      previous == 0x3A ||
      next == 0x20 ||
      next == 0x09 ||
      next == 0x0A ||
      next == 0x0D;
}

String _collapseAdjacentRepeatedAssistantSentences(String text) {
  if (text.trim().isEmpty) {
    return text;
  }
  final pattern = RegExp(r'(\s*[^.!?:\n][^.!?:\n]*[.!?:])(\s*)');
  final buffer = StringBuffer();
  var cursor = 0;
  var lastKey = '';
  var changed = false;

  for (final match in pattern.allMatches(text)) {
    final gap = text.substring(cursor, match.start);
    if (gap.isNotEmpty) {
      buffer.write(gap);
      if (gap.trim().isNotEmpty) {
        lastKey = '';
      }
    }

    final sentence = match.group(1) ?? '';
    final trailing = match.group(2) ?? '';
    final key = lmStudioRepeatedAssistantTextKey(sentence);
    if (key.isNotEmpty && key == lastKey) {
      buffer.write(trailing);
      changed = true;
    } else {
      buffer.write(sentence);
      buffer.write(trailing);
      lastKey = key;
    }
    cursor = match.end;
  }

  if (cursor == 0) {
    return text;
  }
  buffer.write(text.substring(cursor));
  return changed ? buffer.toString() : text;
}
