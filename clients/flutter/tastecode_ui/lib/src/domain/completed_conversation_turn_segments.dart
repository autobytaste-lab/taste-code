// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../tastecode_ui.dart';

@immutable
class CompletedConversationTurnSegments {
  const CompletedConversationTurnSegments({
    required this.finalOutputElements,
    required this.workTranscriptElements,
    required this.hasWorkTranscript,
  });

  factory CompletedConversationTurnSegments.fromElements(
    List<ConversationElement> elements, {
    required String finalText,
  }) {
    final finalOutputElements = completedFinalOutputElementsAfterLastTool(
      elements,
      finalText: finalText,
    );
    final workTranscriptElements =
        completedWorkTranscriptElementsBeforeFinalOutput(
      elements,
      finalOutputElements: finalOutputElements,
      finalText: finalText,
    );
    return CompletedConversationTurnSegments(
      finalOutputElements: finalOutputElements,
      workTranscriptElements: workTranscriptElements,
      hasWorkTranscript: hasCompletedWorkTranscript(workTranscriptElements),
    );
  }

  final List<ConversationElement> finalOutputElements;
  final List<ConversationElement> workTranscriptElements;
  final bool hasWorkTranscript;

  List<ConversationElement> visibleFinalResponseElements({
    required String finalText,
  }) {
    return completedHistoryFinalResponseElements(
      finalOutputElements,
      finalText: finalText,
    );
  }
}

List<ConversationElement> completedWorkTranscriptElementsBeforeFinalOutput(
  List<ConversationElement> elements, {
  required List<ConversationElement> finalOutputElements,
  String finalText = '',
}) {
  if (elements.isEmpty) {
    return const <ConversationElement>[];
  }
  final finalOutputIdentities = finalOutputElements.toSet();
  final transcript = <ConversationElement>[];
  for (final element in elements) {
    if (finalOutputIdentities.contains(element)) {
      continue;
    }
    switch (element.kind) {
      case ConversationElementKind.steerPrompt:
        continue;
      case ConversationElementKind.text:
        if (element.text.trim().isEmpty ||
            _isCanonicalCompletedFinalTextElement(element, finalText)) {
          continue;
        }
        transcript.add(element);
        break;
      case ConversationElementKind.reasoning:
        if (element.text.trim().isEmpty) {
          continue;
        }
        transcript.add(element);
        break;
      case ConversationElementKind.tool:
        if (element.tool == null) {
          continue;
        }
        transcript.add(element);
        break;
      case ConversationElementKind.ask:
        if (element.ask == null) {
          continue;
        }
        transcript.add(element);
        break;
    }
  }
  return transcript;
}

bool _isCanonicalCompletedFinalTextElement(
  ConversationElement element,
  String finalText,
) {
  if (element.kind != ConversationElementKind.text) {
    return false;
  }
  final canonicalFinalText = _normalizeCompletedFinalText(finalText);
  if (canonicalFinalText.isEmpty) {
    return false;
  }
  return _normalizeCompletedFinalText(element.text) == canonicalFinalText;
}

String _normalizeCompletedFinalText(String text) => text.trim();

bool hasCompletedWorkTranscript(List<ConversationElement> elements) {
  for (final element in elements) {
    switch (element.kind) {
      case ConversationElementKind.reasoning:
        if (element.text.trim().isNotEmpty) {
          return true;
        }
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
      case ConversationElementKind.steerPrompt:
      case ConversationElementKind.text:
        break;
    }
  }
  return false;
}

List<ConversationElement> completedHistoryFinalResponseElements(
  List<ConversationElement> completedFinalOutputElements, {
  required String finalText,
}) {
  final canonicalFinalText = finalText.trim();
  final finalOutputText = completedFinalOutputElements
      .where((element) => element.kind == ConversationElementKind.text)
      .map((element) => element.text.trim())
      .where((text) => text.isNotEmpty)
      .join('\n\n')
      .trim();
  if (canonicalFinalText.isNotEmpty) {
    // Live turns can leave earlier assistant activity in message.text while the
    // ordered elements still identify the real post-tool final answer. Prefer
    // that post-tool suffix when it is contained in the canonical text; otherwise
    // hydrated history can contain stale streamed text elements after the last
    // tool call, so prefer the backend's canonical final assistant response.
    if (finalOutputText.isNotEmpty &&
        canonicalFinalText != finalOutputText &&
        canonicalFinalText.endsWith(finalOutputText)) {
      return completedFinalOutputElements;
    }
    return <ConversationElement>[
      ConversationElement.text(canonicalFinalText),
    ];
  }
  return completedFinalOutputElements;
}

List<ConversationElement> completedFinalOutputElementsAfterLastTool(
  List<ConversationElement> elements, {
  String finalText = '',
}) {
  var lastToolIndex = -1;
  for (var index = 0; index < elements.length; index++) {
    final element = elements[index];
    if (element.kind == ConversationElementKind.tool && element.tool != null) {
      lastToolIndex = index;
    }
  }
  if (lastToolIndex < 0) {
    return const <ConversationElement>[];
  }

  final deduped = <ConversationElement>[];
  var lastText = '';
  var hasFinalTextElement = false;
  for (final element in elements.skip(lastToolIndex + 1)) {
    // Completed tool turns replace the live activity transcript with the
    // final assistant output. Reasoning is part of that live transcript and
    // must not survive beside the final answer as a stale thinking block.
    if (element.kind == ConversationElementKind.reasoning) {
      continue;
    }
    if (element.kind == ConversationElementKind.text) {
      final current = element.text.trim();
      if (current.isEmpty || current == lastText) {
        continue;
      }
      lastText = current;
      hasFinalTextElement = true;
    }
    deduped.add(element);
  }
  if (hasFinalTextElement) {
    return deduped;
  }

  final fallbackFinalText = finalText.trim();
  if (fallbackFinalText.isNotEmpty) {
    final parsedFinalText = _lastAssistantTextAfterAnyTool(elements);
    if (parsedFinalText != null &&
        parsedFinalText.text.trim().isNotEmpty &&
        _completedFinalTextContainsSegment(
          fallbackFinalText,
          parsedFinalText.text,
        )) {
      return <ConversationElement>[parsedFinalText];
    }
    return <ConversationElement>[
      ConversationElement.text(fallbackFinalText),
    ];
  }
  return deduped;
}

ConversationElement? _lastAssistantTextAfterAnyTool(
  List<ConversationElement> elements,
) {
  for (var index = elements.length - 1; index >= 0; index--) {
    final element = elements[index];
    if (element.kind != ConversationElementKind.text ||
        element.text.trim().isEmpty) {
      continue;
    }
    for (var earlier = index - 1; earlier >= 0; earlier--) {
      final previous = elements[earlier];
      if (previous.kind == ConversationElementKind.tool &&
          previous.tool != null) {
        return element;
      }
    }
  }
  return null;
}

bool _completedFinalTextContainsSegment(String finalText, String segmentText) {
  final canonicalFinal = _normalizeCompletedFinalText(finalText);
  final canonicalSegment = _normalizeCompletedFinalText(segmentText);
  if (canonicalFinal.isEmpty || canonicalSegment.isEmpty) {
    return false;
  }
  return canonicalFinal == canonicalSegment ||
      canonicalFinal.endsWith(canonicalSegment) ||
      canonicalFinal.contains(canonicalSegment);
}
