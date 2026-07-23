// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class ConversationElement {
  ConversationElement.text(String text, {DateTime? startedAt})
      : kind = ConversationElementKind.text,
        toolKey = '',
        _textBuffer = StringBuffer(text),
        _textCache = text,
        tool = null,
        ask = null,
        startedAt = startedAt ?? DateTime.now();

  ConversationElement.reasoning(String text, {DateTime? startedAt})
      : kind = ConversationElementKind.reasoning,
        toolKey = '',
        _textBuffer = StringBuffer(text),
        _textCache = text,
        tool = null,
        ask = null,
        startedAt = startedAt ?? DateTime.now();

  ConversationElement.steerPrompt(String text, {DateTime? startedAt})
      : kind = ConversationElementKind.steerPrompt,
        toolKey = '',
        _textBuffer = StringBuffer(text),
        _textCache = text,
        tool = null,
        ask = null,
        startedAt = startedAt ?? DateTime.now();

  ConversationElement.tool(RuntimeTool value, {DateTime? startedAt})
      : kind = ConversationElementKind.tool,
        toolKey = value.key,
        _textBuffer = StringBuffer(),
        _textCache = '',
        tool = value,
        ask = null,
        startedAt = startedAt ?? value.createdAt ?? DateTime.now();

  ConversationElement.ask(RuntimeAsk value, {DateTime? startedAt})
      : kind = ConversationElementKind.ask,
        toolKey = '',
        _textBuffer = StringBuffer(),
        _textCache = '',
        tool = null,
        ask = value,
        startedAt = startedAt ?? DateTime.now();

  final ConversationElementKind kind;
  final String toolKey;
  final DateTime startedAt;
  DateTime? completedAt;
  StringBuffer _textBuffer;
  String? _textCache;
  String? _normalisedAssistantTextCache;
  RuntimeTool? tool;
  RuntimeAsk? ask;

  String get text => _textCache ??= _textBuffer.toString();

  /// Cached assistant-display normalization for this element's current text.
  ///
  /// Large final assistant messages are rebuilt several times as turn state
  /// settles. Normalization runs a stack of regex filters, so cache it at the
  /// element level and invalidate only when this element's text changes.
  String get normalisedAssistantTextForDisplay =>
      _normalisedAssistantTextCache ??= _normaliseAssistantTextForDisplay(text);

  Duration? get completedDuration {
    final end = completedAt;
    if (end == null) {
      return null;
    }
    final duration = end.difference(startedAt);
    return duration.isNegative ? Duration.zero : duration;
  }

  void markCompleted([DateTime? at]) {
    completedAt ??= at ?? DateTime.now();
  }

  set text(String value) {
    _textBuffer = StringBuffer(value);
    _textCache = value;
    _normalisedAssistantTextCache = null;
  }

  void appendText(String value) {
    if (value.isEmpty) {
      return;
    }
    _textBuffer.write(value);
    _textCache = null;
    _normalisedAssistantTextCache = null;
  }
}
