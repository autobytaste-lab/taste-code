// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

String lmStudioRepeatedAssistantTextKey(String text) {
  final compact = text.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact.length < 24) {
    return '';
  }
  return compact.toLowerCase();
}

bool conversationElementHasActionAfter(
  List<ConversationElement> elements,
  int index,
) {
  for (var i = index + 1; i < elements.length; i++) {
    final element = elements[i];
    if (element.kind == ConversationElementKind.tool && element.tool != null) {
      return true;
    }
    if (element.kind == ConversationElementKind.ask && element.ask != null) {
      return true;
    }
  }
  return false;
}

List<String> visibleLMStudioAssistantTextBlocks(
  List<ConversationElement> elements,
) {
  final seenTextBlocks = <String>[];
  final visible = <String>[];
  for (final element in elements) {
    if (element.kind != ConversationElementKind.text) {
      continue;
    }
    final text = element.text;
    if (text.trim().isEmpty) {
      continue;
    }
    final deduped = dedupeLMStudioRepeatedAssistantText(text, seenTextBlocks);
    rememberLMStudioRepeatedAssistantText(text, seenTextBlocks);
    if (deduped.trim().isEmpty) {
      continue;
    }
    visible.add(deduped);
  }
  return visible;
}

List<String> lmStudioAssistantTextDedupeBlocks(
  List<ConversationElement> elements,
) {
  final blocks = <String>[];
  for (final element in elements) {
    if (element.kind != ConversationElementKind.text) {
      continue;
    }
    rememberLMStudioRepeatedAssistantText(element.text, blocks);
  }
  return blocks;
}

void rememberLMStudioRepeatedAssistantText(
  String text,
  List<String> previousTextBlocks,
) {
  final trimmed = text.trim();
  if (lmStudioRepeatedAssistantTextKey(trimmed).isEmpty) {
    return;
  }
  previousTextBlocks.add(trimmed);
  for (final part in trimmed.split(RegExp(r'\n\s*\n+'))) {
    final normalized = part.trim();
    if (lmStudioRepeatedAssistantTextKey(normalized).isEmpty) {
      continue;
    }
    if (lmStudioRepeatedAssistantTextKey(normalized) ==
        lmStudioRepeatedAssistantTextKey(trimmed)) {
      continue;
    }
    previousTextBlocks.add(normalized);
  }
}

String dedupeLMStudioRepeatedAssistantText(
  String text,
  List<String> previousTextBlocks,
) {
  var value = text;
  for (final previous in previousTextBlocks) {
    value = _stripLMStudioRepeatedTextPrefix(value, previous);
    if (value.trim().isEmpty) {
      return '';
    }
  }
  value = _collapseLMStudioRepeatedParagraphs(value);
  final key = lmStudioRepeatedAssistantTextKey(value);
  if (key.isEmpty) {
    return value;
  }
  for (final previous in previousTextBlocks) {
    if (lmStudioRepeatedAssistantTextKey(previous) == key) {
      return '';
    }
  }
  return value;
}

String _collapseLMStudioRepeatedParagraphs(String text) {
  final parts = text
      .trim()
      .split(RegExp(r'\n\s*\n+'))
      .map((part) => part.trim())
      .where((part) => part.isNotEmpty)
      .toList();
  if (parts.length < 2) {
    return text;
  }
  final collapsed = <String>[];
  var lastKey = '';
  for (final part in parts) {
    final key = lmStudioRepeatedAssistantTextKey(part);
    if (key.isNotEmpty && key == lastKey) {
      continue;
    }
    collapsed.add(part);
    lastKey = key;
  }
  return collapsed.join('\n\n');
}

bool shouldInsertFinalAssistantOutput(
  ChatMessage assistant,
  String finalOutput,
) {
  return finalAssistantOutputToInsert(assistant, finalOutput).trim().isNotEmpty;
}

String finalAssistantOutputToInsert(
  ChatMessage assistant,
  String finalOutput,
) {
  final output = finalOutput.trim();
  if (output.isEmpty) {
    return '';
  }
  final existing = assistant.text.trim();
  if (existing.isEmpty) {
    return output;
  }
  if (existing == output) {
    return '';
  }
  if (assistant.usesVLLMConversationDisplay) {
    return _finalOutputDeltaForStreamedAssistantText(
      _vLLMTextForFinalOutputDedupe(existing),
      _vLLMTextForFinalOutputDedupe(output),
    ).trimLeft();
  }
  if (!assistant.usesLMStudioConversationDisplay) {
    final normalizedExisting =
        _normaliseAssistantTextForDisplay(existing).trim();
    final normalizedOutput = _normaliseAssistantTextForDisplay(output).trim();
    if (normalizedOutput.isEmpty || normalizedOutput == normalizedExisting) {
      return '';
    }
    final visibleExisting = _normalisedAssistantVisibleText(assistant);
    if (visibleExisting.isNotEmpty) {
      final visibleDelta = _finalOutputDeltaForStreamedAssistantText(
        visibleExisting,
        normalizedOutput,
      );
      if (visibleDelta.trim().isEmpty) {
        return '';
      }
      if (visibleDelta != normalizedOutput) {
        return visibleDelta;
      }
    }
    final normalizedDelta = _finalOutputDeltaForStreamedAssistantText(
      normalizedExisting,
      normalizedOutput,
    );
    if (normalizedDelta.trim().isEmpty) {
      return '';
    }
    if (normalizedDelta != normalizedOutput) {
      if (output.startsWith(existing)) {
        return output.substring(existing.length);
      }
      return normalizedDelta;
    }
    return '';
  }
  if (output.startsWith(existing)) {
    final suffix = output.substring(existing.length);
    final dedupedSuffix = dedupeLMStudioRepeatedAssistantText(
      suffix,
      lmStudioAssistantTextDedupeBlocks(assistant.displayElements),
    ).trim();
    if (dedupedSuffix.isEmpty) {
      return '';
    }
    final suffixCompareKey = _lmStudioAssistantTextCompareKey(dedupedSuffix);
    final visibleBlocks =
        visibleLMStudioAssistantTextBlocks(assistant.displayElements);
    if (visibleBlocks.any(
      (block) => _lmStudioAssistantTextCompareKey(block) == suffixCompareKey,
    )) {
      return '';
    }
    return dedupedSuffix;
  }
  if (!assistant.usesLMStudioConversationDisplay) {
    return '';
  }
  final outputCompareKey = _lmStudioAssistantTextCompareKey(output);
  final visibleBlocks =
      visibleLMStudioAssistantTextBlocks(assistant.displayElements);
  if (visibleBlocks.any(
      (block) => _lmStudioAssistantTextCompareKey(block) == outputCompareKey)) {
    return '';
  }
  final deduped = dedupeLMStudioRepeatedAssistantText(
    output,
    lmStudioAssistantTextDedupeBlocks(assistant.displayElements),
  );
  return deduped.trim();
}

String _finalOutputDeltaForStreamedAssistantText(
  String existingText,
  String finalOutput,
) {
  final normalizedExisting =
      _normaliseAssistantTextForDisplay(existingText).trim();
  final normalizedOutput =
      _normaliseAssistantTextForDisplay(finalOutput).trim();
  if (normalizedOutput.isEmpty || normalizedExisting == normalizedOutput) {
    return '';
  }
  if (normalizedExisting.isEmpty) {
    return normalizedOutput;
  }

  final compactExisting = _assistantTextDedupeKey(normalizedExisting);
  final compactOutput = _assistantTextDedupeKey(normalizedOutput);
  if (compactOutput.isEmpty || compactOutput == compactExisting) {
    return '';
  }

  if (normalizedOutput.startsWith(normalizedExisting)) {
    return normalizedOutput.substring(normalizedExisting.length);
  }
  if (compactOutput.startsWith(compactExisting)) {
    final overlap = _longestWhitespaceInsensitivePrefixOverlap(
      normalizedExisting,
      normalizedOutput,
    );
    if (overlap >= 0 && overlap < normalizedOutput.length) {
      return normalizedOutput.substring(overlap);
    }
    return '';
  }

  // Terminal "done" payloads can be a final-answer summary rather than the
  // whole streamed assistant transcript. In that shape the live message may
  // already end with the start of the terminal output, while the terminal
  // output adds a footer such as "1 file changed". Append only that new suffix;
  // otherwise the UI repeats the old assistant/final-answer text immediately
  // above the file-changes block.
  final suffixPrefixOverlap = _longestWhitespaceInsensitiveSuffixPrefixOverlap(
    normalizedExisting,
    normalizedOutput,
  );
  if (suffixPrefixOverlap > 0) {
    final overlappedPrefix = normalizedOutput.substring(0, suffixPrefixOverlap);
    final overlapKey = _assistantTextDedupeKey(overlappedPrefix);
    if (overlapKey.length >= 24) {
      if (suffixPrefixOverlap >= normalizedOutput.length) {
        return '';
      }
      return normalizedOutput.substring(suffixPrefixOverlap);
    }
  }

  // Some OpenAI-compatible/vLLM runtimes send the full assistant output again
  // in the terminal result after all token deltas have already been streamed.
  // Avoid appending that payload when the visible text is already present in
  // the active assistant message, even if display/tool-call normalization or
  // whitespace chunking means the raw strings are not byte-for-byte equal.
  if (compactExisting.endsWith(compactOutput) ||
      compactExisting.contains(compactOutput)) {
    return '';
  }
  return normalizedOutput;
}

String _vLLMTextForFinalOutputDedupe(String value) {
  return _vLLMConversationElementsForText(value)
      .where((element) => element.kind == ConversationElementKind.text)
      .map((element) => element.text.trim())
      .where((text) => text.isNotEmpty)
      .join('\n')
      .trim();
}

String _assistantTextDedupeKey(String value) {
  return _normaliseAssistantTextForDisplay(value)
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
}

int _longestWhitespaceInsensitivePrefixOverlap(
  String existingText,
  String finalOutput,
) {
  var existingIndex = 0;
  var outputIndex = 0;
  var lastOutputIndex = -1;

  bool isWhitespace(String char) => char.trim().isEmpty;

  while (
      existingIndex < existingText.length && outputIndex < finalOutput.length) {
    final existingChar = existingText[existingIndex];
    final outputChar = finalOutput[outputIndex];
    if (isWhitespace(existingChar) && isWhitespace(outputChar)) {
      while (existingIndex < existingText.length &&
          isWhitespace(existingText[existingIndex])) {
        existingIndex++;
      }
      while (outputIndex < finalOutput.length &&
          isWhitespace(finalOutput[outputIndex])) {
        outputIndex++;
      }
      lastOutputIndex = outputIndex;
      continue;
    }
    if (existingChar != outputChar) {
      return -1;
    }
    existingIndex++;
    outputIndex++;
    lastOutputIndex = outputIndex;
  }

  while (existingIndex < existingText.length &&
      isWhitespace(existingText[existingIndex])) {
    existingIndex++;
  }
  return existingIndex == existingText.length ? lastOutputIndex : -1;
}

int _longestWhitespaceInsensitiveSuffixPrefixOverlap(
  String existingText,
  String finalOutput,
) {
  if (existingText.trim().isEmpty || finalOutput.trim().isEmpty) {
    return 0;
  }
  final maxStart = existingText.length - 1;
  var bestOutputIndex = 0;
  for (var start = 0; start <= maxStart; start++) {
    final overlap = _whitespaceInsensitiveSuffixPrefixOverlapFrom(
      existingText,
      finalOutput,
      start,
    );
    if (overlap > bestOutputIndex) {
      bestOutputIndex = overlap;
    }
  }
  return bestOutputIndex;
}

int _whitespaceInsensitiveSuffixPrefixOverlapFrom(
  String existingText,
  String finalOutput,
  int existingStart,
) {
  var existingIndex = existingStart;
  var outputIndex = 0;
  var lastOutputIndex = 0;

  bool isWhitespace(String char) => char.trim().isEmpty;

  while (existingIndex < existingText.length &&
      isWhitespace(existingText[existingIndex])) {
    existingIndex++;
  }
  while (outputIndex < finalOutput.length &&
      isWhitespace(finalOutput[outputIndex])) {
    outputIndex++;
  }
  while (
      existingIndex < existingText.length && outputIndex < finalOutput.length) {
    final existingChar = existingText[existingIndex];
    final outputChar = finalOutput[outputIndex];
    if (isWhitespace(existingChar) && isWhitespace(outputChar)) {
      while (existingIndex < existingText.length &&
          isWhitespace(existingText[existingIndex])) {
        existingIndex++;
      }
      while (outputIndex < finalOutput.length &&
          isWhitespace(finalOutput[outputIndex])) {
        outputIndex++;
      }
      lastOutputIndex = outputIndex;
      continue;
    }
    if (existingChar != outputChar) {
      return 0;
    }
    existingIndex++;
    outputIndex++;
    lastOutputIndex = outputIndex;
  }
  while (existingIndex < existingText.length &&
      isWhitespace(existingText[existingIndex])) {
    existingIndex++;
  }
  return existingIndex == existingText.length ? lastOutputIndex : 0;
}

String _normalisedAssistantVisibleText(ChatMessage assistant) {
  final visible = assistant.displayElements
      .where((element) => element.kind == ConversationElementKind.text)
      .map((element) => _normaliseAssistantTextForDisplay(element.text).trim())
      .where((text) => text.isNotEmpty)
      .join('\n');
  return visible.trim();
}

String _stripLMStudioRepeatedTextPrefix(String text, String previous) {
  final previousTrimmed = previous.trim();
  if (lmStudioRepeatedAssistantTextKey(previousTrimmed).isEmpty) {
    return text;
  }
  var value = text;
  while (true) {
    final leftTrimmed = value.trimLeft();
    if (!leftTrimmed.startsWith(previousTrimmed)) {
      return value;
    }
    final leadingLength = value.length - leftTrimmed.length;
    final tail = leftTrimmed.substring(previousTrimmed.length).trimLeft();
    if (tail.isEmpty) {
      return '';
    }
    value = '${value.substring(0, leadingLength)}$tail';
  }
}

String _lmStudioAssistantTextCompareKey(String text) {
  return text.trim().replaceAll(RegExp(r'\s+'), ' ').toLowerCase();
}
