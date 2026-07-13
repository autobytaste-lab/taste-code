// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

String AutoByTasteBackendCompatibilityMessage() {
  return 'AutoByTaste mode needs a newer TasteCode runtime with the bundled '
      'AutoByTaste plugin enabled. Restart the TasteCode runtime from this '
      'workspace, then try AutoByTaste mode again.';
}

String composePromptWithAttachments(
  String text,
  List<ChatAttachment> attachments,
) {
  final buffer = StringBuffer();
  final trimmed = text.trim();
  if (trimmed.isNotEmpty) {
    buffer.writeln(trimmed);
  }
  final fileAttachments =
      attachments.where((attachment) => !attachment.isPlugin).toList();
  if (fileAttachments.isNotEmpty) {
    if (buffer.isNotEmpty) {
      buffer.writeln();
    }
    buffer.writeln('Attached files:');
    for (final attachment in fileAttachments) {
      buffer.writeln(
        '- uploaded ${attachment.kind} "${attachment.name}": ${attachment.path}',
      );
    }
    buffer.writeln();
    buffer.write(
      'Use only these temporary uploaded file paths for this request. '
      'Do not access or infer the original source file paths. '
      'Inspect uploaded image paths when visual context is needed.',
    );
  }
  return buffer.toString().trimRight();
}

bool shouldRequestPronunciationMcpRecording(
  String input,
  List<ChatAttachment> attachments,
) {
  final normalized = input.toLowerCase();
  return attachments.isEmpty &&
      normalized.contains('pronunciation-mcp') &&
      !normalized.contains('@pronunciation-mcp');
}

String pronunciationMcpPromptForRecording(
  String originalPrompt, {
  required String audioPath,
}) {
  final expected = expectedTextForPronunciationPrompt(originalPrompt);
  final buffer = StringBuffer()
    ..writeln('Use the pronunciation-mcp MCP server now.')
    ..writeln('Call pronunciation_check with:')
    ..writeln('- audio_path: $audioPath')
    ..writeln('- content_type: ${audioContentTypeForPath(audioPath)}');
  if (expected.isNotEmpty) {
    buffer.writeln('- expected_text: $expected');
  } else {
    buffer.writeln(
      '- expected_text: infer the intended phrase from the user request if it is explicit; otherwise omit it and return model-only feedback.',
    );
  }
  buffer
    ..writeln()
    ..writeln(
        'After the tool call, explain the score, recognized text, missing/incorrect words, and recommendations in the chat.')
    ..writeln()
    ..writeln('Original user request:')
    ..write(originalPrompt.trim());
  return buffer.toString().trimRight();
}

String expectedTextForPronunciationPrompt(String prompt) {
  var text = prompt.trim();
  text = text.replaceAll(
      RegExp(r'@?pronunciation-mcp', caseSensitive: false), ' ');
  final quoted = RegExp(r'''["“”']([^"“”']{2,})["“”']''').firstMatch(text);
  if (quoted != null) {
    return quoted.group(1)?.trim() ?? '';
  }
  final phraseMatch = RegExp(
    r'(?:phrase|sentence|text|saying|say|pronounce)\s*[:=-]\s*(.+)$',
    caseSensitive: false,
  ).firstMatch(text);
  if (phraseMatch != null) {
    return phraseMatch.group(1)?.trim() ?? '';
  }
  return text
      .replaceAll(
        RegExp(
          r'\b(check|test|analy[sz]e|my|pronunciation|voice|recording|please|with|using|use|for)\b',
          caseSensitive: false,
        ),
        ' ',
      )
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
}

String audioContentTypeForPath(String path) {
  final lower = _stripPathQueryFragment(path).toLowerCase();
  if (lower.endsWith('.wav')) return 'audio/wav';
  if (lower.endsWith('.webm')) return 'audio/webm';
  if (lower.endsWith('.m4a')) return 'audio/mp4';
  if (lower.endsWith('.mp3')) return 'audio/mpeg';
  if (lower.endsWith('.flac')) return 'audio/flac';
  if (lower.endsWith('.aiff') || lower.endsWith('.aif')) return 'audio/aiff';
  if (lower.endsWith('.ogg') || lower.endsWith('.opus')) return 'audio/ogg';
  return 'application/octet-stream';
}
