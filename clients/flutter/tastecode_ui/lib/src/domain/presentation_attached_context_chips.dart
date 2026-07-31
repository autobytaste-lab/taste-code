// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

enum AttachedContextChipKind {
  autoByTaste,
  mcp,
  workflow,
  generic,
}

class AttachedContextChip {
  const AttachedContextChip({
    required this.kind,
    required this.label,
  });

  final AttachedContextChipKind kind;
  final String label;
}

List<AttachedContextChip> attachedContextChipsForMessage(
  ChatMessage message,
) {
  if (message.role != MessageRole.user) {
    return const <AttachedContextChip>[];
  }
  final attachedTexts = message.displayElements
      .where((element) => element.kind == ConversationElementKind.steerPrompt)
      .map((element) => element.text.trim())
      .where((text) => text.isNotEmpty)
      .where((text) => !chatTextIsHiddenAttachedContextPrompt(text))
      .toList(growable: false);
  if (attachedTexts.isEmpty) {
    return const <AttachedContextChip>[];
  }

  final haystack = attachedTexts.join('\n').toLowerCase();
  final kinds = <AttachedContextChipKind>{};
  if (_attachedContextMentionsAutoByTaste(haystack)) {
    kinds.add(AttachedContextChipKind.autoByTaste);
  }
  if (_attachedContextMentionsMcp(haystack)) {
    kinds.add(AttachedContextChipKind.mcp);
  }
  if (_attachedContextMentionsWorkflow(haystack)) {
    kinds.add(AttachedContextChipKind.workflow);
  }
  if (kinds.isEmpty) {
    return const <AttachedContextChip>[
      AttachedContextChip(
        kind: AttachedContextChipKind.generic,
        label: 'Context attached',
      ),
    ];
  }
  return <AttachedContextChip>[
    if (kinds.contains(AttachedContextChipKind.autoByTaste))
      const AttachedContextChip(
        kind: AttachedContextChipKind.autoByTaste,
        label: 'AutoByTaste',
      ),
    if (kinds.contains(AttachedContextChipKind.mcp))
      const AttachedContextChip(
        kind: AttachedContextChipKind.mcp,
        label: 'MCP',
      ),
    if (kinds.contains(AttachedContextChipKind.workflow))
      const AttachedContextChip(
        kind: AttachedContextChipKind.workflow,
        label: 'Workflow',
      ),
  ];
}

String attachedContextModesCopyLine(ChatMessage message) {
  final labels = attachedContextChipsForMessage(message)
      .map((chip) => chip.label.trim())
      .where((label) => label.isNotEmpty)
      .toList(growable: false);
  if (labels.isEmpty) {
    return '';
  }
  return 'Attached modes: ${labels.join(', ')}';
}

bool _attachedContextMentionsAutoByTaste(String value) {
  return value.contains('autobytaste') ||
      value.contains('auto by taste') ||
      value.contains('auto-by-taste');
}

bool _attachedContextMentionsMcp(String value) {
  return RegExp(r'(^|[^a-z0-9])mcp([^a-z0-9]|$)').hasMatch(value);
}

bool _attachedContextMentionsWorkflow(String value) {
  return value.contains('workflow') ||
      value.contains('workflow mode') ||
      value.contains('mode workflow');
}
