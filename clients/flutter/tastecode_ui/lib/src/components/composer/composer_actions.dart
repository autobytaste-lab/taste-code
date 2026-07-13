// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _ComposerQuickActions extends StatelessWidget {
  const _ComposerQuickActions({required this.onInsertQuickPrompt});

  final ValueChanged<String> onInsertQuickPrompt;

  @override
  Widget build(BuildContext context) {
    const actions = <(String, String)>[];
    return Align(
      alignment: Alignment.centerLeft,
      child: Wrap(
        spacing: 8,
        runSpacing: 3,
        children: [
          for (final action in actions)
            InkWell(
              borderRadius: BorderRadius.circular(999),
              onTap: () => onInsertQuickPrompt(action.$2),
              child: Container(
                padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 5),
                decoration: BoxDecoration(
                  color: context.tcPalette.darkPanels
                      ? Colors.white.withValues(alpha: 0.06)
                      : Colors.black.withValues(alpha: 0.045),
                  borderRadius: BorderRadius.circular(999),
                  border: Border.all(
                    color: context.tcPalette.line.withValues(alpha: 0.42),
                  ),
                ),
                child: Text(
                  action.$1,
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 11,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _SlashCommandGuideEntry {
  const _SlashCommandGuideEntry({
    required this.command,
    required this.description,
    this.example,
    this.icon = Icons.terminal_outlined,
  });

  final String command;
  final String description;
  final String? example;
  final IconData icon;
}

const _slashCommandGuideEntries = [
  _SlashCommandGuideEntry(
    command: '/help',
    description: 'Show all available slash commands.',
    icon: Icons.help_outline,
  ),
  _SlashCommandGuideEntry(
    command: '/status',
    description:
        'Show the current session, model, provider, and workspace status.',
    icon: Icons.info_outline,
  ),
  _SlashCommandGuideEntry(
    command: '/model',
    description: 'Show or switch the active model.',
    example: '/model gpt-4.1',
    icon: Icons.memory_outlined,
  ),
  _SlashCommandGuideEntry(
    command: '/provider',
    description: 'List or switch the active provider.',
    example: '/provider local',
    icon: Icons.hub_outlined,
  ),
  _SlashCommandGuideEntry(
    command: '/permissions',
    description: 'Show or switch permission mode.',
    example: '/permissions workspace-write',
    icon: Icons.lock_open_outlined,
  ),
  _SlashCommandGuideEntry(
    command: '/mcp',
    description: 'Inspect configured MCP servers and tools.',
    icon: Icons.extension_outlined,
  ),
  _SlashCommandGuideEntry(
    command: '/gsd',
    description: 'Plan, roadmap, and run GSD product-building workflows.',
    example: '/gsd status',
    icon: Icons.route_outlined,
  ),
  _SlashCommandGuideEntry(
    command: '/AutoByTaste',
    description: 'Use bundled AutoByTaste software-development skills.',
    example: '/AutoByTaste bootstrap',
    icon: Icons.bolt_outlined,
  ),
  _SlashCommandGuideEntry(
    command: '/plugin',
    description: 'Manage plugins and marketplace integrations.',
    icon: Icons.widgets_outlined,
  ),
  _SlashCommandGuideEntry(
    command: '/diff',
    description: 'Show the current git diff.',
    icon: Icons.difference_outlined,
  ),
  _SlashCommandGuideEntry(
    command: '/review',
    description: 'Review code changes for quality and bugs.',
    icon: Icons.rate_review_outlined,
  ),
  _SlashCommandGuideEntry(
    command: '/commit',
    description: 'Generate a commit message and create a git commit.',
    icon: Icons.commit_outlined,
  ),
];

String? _slashCommandGuideQuery(TextEditingValue value) {
  final text = value.text;
  final selection = value.selection;
  if (!selection.isValid || !selection.isCollapsed) {
    return null;
  }
  final cursor = selection.baseOffset;
  if (cursor < 0 || cursor > text.length) {
    return null;
  }
  final beforeCursor = text.substring(0, cursor);
  final lineStart = beforeCursor.lastIndexOf('\n') + 1;
  final linePrefix = beforeCursor.substring(lineStart);
  if (!linePrefix.startsWith('/')) {
    return null;
  }
  if (linePrefix.contains(RegExp(r'\s'))) {
    return null;
  }
  return linePrefix.substring(1).toLowerCase();
}

List<_SlashCommandGuideEntry> _filteredSlashCommandGuideEntries(String query) {
  final normalized = query.trim().toLowerCase();
  if (normalized.isEmpty) {
    return _slashCommandGuideEntries.take(8).toList(growable: false);
  }
  final matches = _slashCommandGuideEntries.where((entry) {
    final command = entry.command.toLowerCase();
    final description = entry.description.toLowerCase();
    final example = entry.example?.toLowerCase() ?? '';
    return command.contains(normalized) ||
        description.contains(normalized) ||
        example.contains(normalized);
  }).toList(growable: false);
  return matches.take(8).toList(growable: false);
}

class _SlashCommandGuidePopup extends StatelessWidget {
  const _SlashCommandGuidePopup({
    required this.query,
    required this.mobileLayout,
    required this.onSelectCommand,
  });

  final String query;
  final bool mobileLayout;
  final ValueChanged<String> onSelectCommand;

  @override
  Widget build(BuildContext context) {
    final entries = _filteredSlashCommandGuideEntries(query);
    if (entries.isEmpty) {
      return const SizedBox.shrink();
    }
    return Container(
      width: double.infinity,
      constraints: BoxConstraints(maxHeight: mobileLayout ? 245 : 310),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: context.tcPalette.line),
        boxShadow: const [
          BoxShadow(
            color: Color(0x66000000),
            blurRadius: 18,
            offset: Offset(0, 8),
          ),
        ],
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(Icons.keyboard_command_key,
                  size: 15, color: context.tcPalette.text),
              const SizedBox(width: 7),
              Text(
                'Slash commands',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 12,
                  fontWeight: tcAppStrongFontWeight,
                ),
              ),
              const Spacer(),
              Text(
                'click to insert',
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 11,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Flexible(
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  for (final entry in entries)
                    _SlashCommandGuideRow(
                      entry: entry,
                      compact: mobileLayout,
                      onTap: () =>
                          onSelectCommand(entry.example ?? entry.command),
                    ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _SlashCommandGuideRow extends StatelessWidget {
  const _SlashCommandGuideRow({
    required this.entry,
    required this.compact,
    required this.onTap,
  });

  final _SlashCommandGuideEntry entry;
  final bool compact;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(10),
      onTap: onTap,
      child: Padding(
        padding: EdgeInsets.symmetric(
          horizontal: 8,
          vertical: compact ? 7 : 8,
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Container(
              width: 24,
              height: 24,
              decoration: BoxDecoration(
                color: context.tcPalette.selectedFill,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: context.tcPalette.selectedBorder),
              ),
              child: Icon(entry.icon, size: 14, color: context.tcPalette.text),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Flexible(
                        child: Text(
                          entry.command,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: context.tcPalette.text,
                            fontSize: 12,
                            fontWeight: tcAppStrongFontWeight,
                          ),
                        ),
                      ),
                      if (entry.example != null) ...[
                        const SizedBox(width: 8),
                        Flexible(
                          child: Text(
                            entry.example!,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              color: context.tcPalette.muted,
                              fontSize: 11,
                              fontWeight: tcAppFontWeight,
                              decoration: TextDecoration.underline,
                              decorationColor: context.tcPalette.muted,
                            ),
                          ),
                        ),
                      ],
                    ],
                  ),
                  const SizedBox(height: 2),
                  Text(
                    entry.description,
                    maxLines: compact ? 1 : 2,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 11,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _ComposerContextProgress extends StatelessWidget {
  const _ComposerContextProgress({required this.contextWindow});

  final RuntimeContext? contextWindow;

  @override
  Widget build(BuildContext context) {
    final used = contextWindow?.used ?? 0;
    final max = contextWindow?.max ?? 0;
    final overLimit = contextWindow?.overLimit ?? false;
    if (max <= 0) {
      return const SizedBox.shrink();
    }
    final pct = contextProgressPercent(used: used, max: max);
    final percent = (pct * 100).round();
    final color = pct >= 0.92
        ? tcRed
        : pct >= 0.75
            ? tcYellow
            : tcGreen;
    return Tooltip(
      message:
          'Context window: ${formatContextUsage(used: used, max: max, overLimit: overLimit)} used of ${formatContextTokens(max)}',
      child: SizedBox(
        width: 28,
        height: 28,
        child: Stack(
          alignment: Alignment.center,
          children: [
            SizedBox(
              width: 28,
              height: 28,
              child: CircularProgressIndicator(
                value: pct,
                strokeWidth: 3,
                backgroundColor: const Color(0x303b4352),
                valueColor: AlwaysStoppedAnimation(color),
              ),
            ),
            Text(
              '$percent',
              style: TextStyle(
                color: color,
                fontSize: 8,
                fontWeight: tcAppFontWeight,
                height: 1,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _SkillMentionGuideQuery {
  const _SkillMentionGuideQuery({
    required this.query,
    required this.start,
    required this.end,
  });

  final String query;
  final int start;
  final int end;
}

String _skillMentionTokenFor(SkillCatalogEntry skill) {
  final raw = firstNonEmpty([skill.slug, skill.name, skill.id]);
  final token = raw
      .trim()
      .toLowerCase()
      .replaceAll(RegExp(r'[^a-z0-9_.-]+'), '-')
      .replaceAll(RegExp(r'-+'), '-')
      .replaceAll(RegExp(r'^-|-$'), '');
  return token.isEmpty ? skill.id.trim() : token;
}

extension _SkillMentionCatalogEntry on SkillCatalogEntry {
  String get mentionName => _skillMentionTokenFor(this);
}

String _normalizeSkillMention(String value) => value
    .trim()
    .toLowerCase()
    .replaceFirst(RegExp(r'^@+'), '')
    .replaceAll(RegExp(r'[^a-z0-9_.-]+'), '-');

String _normalizeSkillMentionInput(String value) {
  final trimmed = value.trim();
  if (!trimmed.startsWith('@')) {
    return '';
  }
  return _normalizeSkillMention(trimmed);
}

@visibleForTesting
String normalizeSkillMentionInputForTesting(String value) =>
    _normalizeSkillMentionInput(value);

@visibleForTesting
String? skillMentionGuideQueryForTesting(TextEditingValue value) =>
    _skillMentionGuideQuery(value)?.query;

String _inputWithoutRecognizedSkillMentions(
  String input,
  List<SkillCatalogEntry> skills,
) {
  final recognizedMentions = <String>{};
  for (final skill in skills) {
    recognizedMentions.addAll(<String>{
      _normalizeSkillMention(skill.mentionName),
      _normalizeSkillMention(skill.slug),
      _normalizeSkillMention(skill.name),
      _normalizeSkillMention(skill.id),
    }..remove(''));
  }
  if (recognizedMentions.isEmpty) {
    return input.trim();
  }
  final stripped = input.replaceAllMapped(
    RegExp(r'(^|\s)@([A-Za-z0-9_.-]+)(?=\s|$)'),
    (match) {
      final mention = _normalizeSkillMentionInput('@${match.group(2) ?? ''}');
      if (!recognizedMentions.contains(mention)) {
        return match.group(0) ?? '';
      }
      return match.group(1) ?? '';
    },
  );
  return stripped
      .split('\n')
      .map((line) => line.replaceAll(RegExp(r'[ \t]{2,}'), ' ').trim())
      .where((line) => line.isNotEmpty)
      .join('\n')
      .trim();
}

@visibleForTesting
String inputWithoutRecognizedSkillMentionsForTesting(
  String input,
  List<SkillCatalogEntry> skills,
) =>
    _inputWithoutRecognizedSkillMentions(input, skills);

_SkillMentionGuideQuery? _skillMentionGuideQuery(TextEditingValue value) {
  final text = value.text;
  final selection = value.selection;
  if (!selection.isValid || !selection.isCollapsed) {
    return null;
  }
  final cursor = selection.baseOffset;
  if (cursor < 0 || cursor > text.length) {
    return null;
  }
  final beforeCursor = text.substring(0, cursor);
  final at = beforeCursor.lastIndexOf('@');
  if (at < 0) {
    return null;
  }
  if (at > 0 && !RegExp(r'\s').hasMatch(text.substring(at - 1, at))) {
    return null;
  }
  final token = beforeCursor.substring(at + 1);
  if (token.contains(RegExp(r'\s'))) {
    return null;
  }
  if (token.contains('/')) {
    return null;
  }
  return _SkillMentionGuideQuery(
    query: token.toLowerCase(),
    start: at,
    end: cursor,
  );
}

List<SkillCatalogEntry> _filteredSkillMentionGuideEntries(
  String query,
  List<SkillCatalogEntry> skills,
) {
  final normalized = _normalizeSkillMention(query);
  final entries = skills.where((skill) => skill.id.trim().isNotEmpty).toList()
    ..sort((a, b) => a.mentionName.compareTo(b.mentionName));
  if (normalized.isEmpty) {
    return entries.take(8).toList(growable: false);
  }
  return entries
      .where((skill) {
        final mention = skill.mentionName;
        final name = skill.name.toLowerCase();
        final slug = skill.slug.toLowerCase();
        final description = skill.description.toLowerCase();
        return mention.contains(normalized) ||
            name.contains(normalized) ||
            slug.contains(normalized) ||
            description.contains(normalized);
      })
      .take(8)
      .toList(growable: false);
}

class _SkillMentionGuidePopup extends StatelessWidget {
  const _SkillMentionGuidePopup({
    required this.query,
    required this.skills,
    required this.activeSkills,
    required this.loading,
    required this.mobileLayout,
    required this.onRefreshSkills,
    required this.onSelectSkill,
  });

  final String query;
  final List<SkillCatalogEntry> skills;
  final List<ActiveSkillRef> activeSkills;
  final bool loading;
  final bool mobileLayout;
  final Future<void> Function() onRefreshSkills;
  final ValueChanged<SkillCatalogEntry> onSelectSkill;

  @override
  Widget build(BuildContext context) {
    final entries = _filteredSkillMentionGuideEntries(query, skills);
    final activeIds = activeSkills.map((skill) => skill.id).toSet();
    if (!loading && skills.isEmpty) {
      unawaited(onRefreshSkills());
    }
    if (entries.isEmpty && !loading) {
      return const SizedBox.shrink();
    }
    return Container(
      width: double.infinity,
      constraints: BoxConstraints(maxHeight: mobileLayout ? 245 : 310),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: context.tcPalette.line),
        boxShadow: const [
          BoxShadow(
            color: Color(0x66000000),
            blurRadius: 18,
            offset: Offset(0, 8),
          ),
        ],
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(Icons.auto_awesome_outlined,
                  size: 15, color: context.tcPalette.text),
              const SizedBox(width: 7),
              Text(
                'Mention a skill',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 12,
                  fontWeight: tcAppStrongFontWeight,
                ),
              ),
              const Spacer(),
              Text(
                loading ? 'loading…' : 'click to attach',
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 11,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Flexible(
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  if (loading && entries.isEmpty)
                    Padding(
                      padding: const EdgeInsets.all(10),
                      child: Text(
                        'Loading available skills…',
                        style: TextStyle(
                          color: context.tcPalette.muted,
                          fontSize: 12,
                          fontWeight: tcAppFontWeight,
                        ),
                      ),
                    ),
                  for (final skill in entries)
                    _SkillMentionGuideRow(
                      skill: skill,
                      active: activeIds.contains(skill.id),
                      compact: mobileLayout,
                      onTap: () => onSelectSkill(skill),
                    ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _SkillMentionGuideRow extends StatelessWidget {
  const _SkillMentionGuideRow({
    required this.skill,
    required this.active,
    required this.compact,
    required this.onTap,
  });

  final SkillCatalogEntry skill;
  final bool active;
  final bool compact;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final description = firstNonEmpty([
      skill.description,
      skill.origin,
      '${skill.sourceLabel} skill',
    ]);
    return InkWell(
      borderRadius: BorderRadius.circular(10),
      onTap: onTap,
      child: Padding(
        padding: EdgeInsets.symmetric(
          horizontal: 8,
          vertical: compact ? 7 : 8,
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Container(
              width: 24,
              height: 24,
              decoration: BoxDecoration(
                color: active
                    ? context.tcPalette.selectedFill
                    : context.tcPalette.surface,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: context.tcPalette.selectedBorder),
              ),
              child: Icon(
                active ? Icons.check_circle_outline : Icons.auto_awesome,
                size: 14,
                color: context.tcPalette.text,
              ),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Flexible(
                        child: Text(
                          '@${skill.mentionName}',
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: context.tcPalette.text,
                            fontSize: 12,
                            fontWeight: tcAppStrongFontWeight,
                          ),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Flexible(
                        child: Text(
                          active ? 'active' : skill.sourceLabel,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: context.tcPalette.muted,
                            fontSize: 11,
                            fontWeight: tcAppFontWeight,
                          ),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 2),
                  Text(
                    description,
                    maxLines: compact ? 1 : 2,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 11,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _SkillMentionTextEditingController extends TextEditingController {
  List<SkillCatalogEntry> _skills = const [];

  set skills(List<SkillCatalogEntry> value) {
    _skills = List.unmodifiable(value);
    notifyListeners();
  }

  @override
  TextSpan buildTextSpan({
    required BuildContext context,
    TextStyle? style,
    required bool withComposing,
  }) {
    final composingRegion = value.composing;
    final baseStyle = style ?? const TextStyle();
    final mentionStyle = baseStyle.copyWith(
      color: context.tcPalette.blue,
      fontWeight: tcAppStrongFontWeight,
      backgroundColor: context.tcPalette.softBlue,
    );
    final invalidMentionStyle = baseStyle.copyWith(
      color: context.tcPalette.muted,
    );
    final text = this.text;
    if (text.isEmpty) {
      return TextSpan(style: baseStyle, text: text);
    }

    final spans = <InlineSpan>[];
    var index = 0;
    final mentionPattern = RegExp(r'(^|\s)(@[A-Za-z0-9_.-]+)');
    for (final match in mentionPattern.allMatches(text)) {
      final prefix = match.group(1) ?? '';
      final mention = match.group(2) ?? '';
      if (mention.isEmpty) {
        continue;
      }
      final mentionStart = match.start + prefix.length;
      if (mentionStart > index) {
        _appendTextSpan(
          spans,
          text.substring(index, mentionStart),
          baseStyle,
          composingRegion,
          index,
        );
      }
      final recognized = _isRecognizedSkillMention(mention);
      _appendTextSpan(
        spans,
        mention,
        recognized ? mentionStyle : invalidMentionStyle,
        composingRegion,
        mentionStart,
      );
      index = mentionStart + mention.length;
    }
    if (index < text.length) {
      _appendTextSpan(
        spans,
        text.substring(index),
        baseStyle,
        composingRegion,
        index,
      );
    }
    return TextSpan(style: baseStyle, children: spans);
  }

  bool _isRecognizedSkillMention(String mention) {
    final normalized = _normalizeSkillMentionInput(mention);
    if (normalized.isEmpty || _skills.isEmpty) {
      return false;
    }
    return _skills.any((skill) {
      final aliases = <String>{
        _normalizeSkillMention(skill.mentionName),
        _normalizeSkillMention(skill.slug),
        _normalizeSkillMention(skill.name),
        _normalizeSkillMention(skill.id),
      }..remove('');
      return aliases.contains(normalized);
    });
  }

  void _appendTextSpan(
    List<InlineSpan> spans,
    String chunk,
    TextStyle chunkStyle,
    TextRange composingRegion,
    int chunkStart,
  ) {
    if (chunk.isEmpty) {
      return;
    }
    if (!composingRegion.isValid || composingRegion.isCollapsed) {
      spans.add(TextSpan(text: chunk, style: chunkStyle));
      return;
    }
    final chunkEnd = chunkStart + chunk.length;
    if (composingRegion.end <= chunkStart ||
        composingRegion.start >= chunkEnd) {
      spans.add(TextSpan(text: chunk, style: chunkStyle));
      return;
    }
    final composingStart = composingRegion.start.clamp(chunkStart, chunkEnd);
    final composingEnd = composingRegion.end.clamp(chunkStart, chunkEnd);
    final beforeLength = composingStart - chunkStart;
    final composingLength = composingEnd - composingStart;
    if (beforeLength > 0) {
      spans.add(
          TextSpan(text: chunk.substring(0, beforeLength), style: chunkStyle));
    }
    spans.add(TextSpan(
      text: chunk.substring(beforeLength, beforeLength + composingLength),
      style: chunkStyle.copyWith(decoration: TextDecoration.underline),
    ));
    if (beforeLength + composingLength < chunk.length) {
      spans.add(TextSpan(
        text: chunk.substring(beforeLength + composingLength),
        style: chunkStyle,
      ));
    }
  }
}
