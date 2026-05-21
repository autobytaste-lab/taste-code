part of '../tastecode_ui.dart';

class _ComposerQuickActions extends StatelessWidget {
  const _ComposerQuickActions({required this.onInsertQuickPrompt});

  final ValueChanged<String> onInsertQuickPrompt;

  @override
  Widget build(BuildContext context) {
    const actions = [
      ('plan', 'Make a short implementation plan for the current task.'),
      ('review', 'Review current changes and list risks before commit.'),
      ('test', 'Run the most relevant tests for the current change.'),
    ];
    return Align(
      alignment: Alignment.centerLeft,
      child: Wrap(
        spacing: 8,
        runSpacing: 3,
        children: [
          for (final action in actions)
            InkWell(
              borderRadius: BorderRadius.circular(6),
              onTap: () => onInsertQuickPrompt(action.$2),
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 3, vertical: 2),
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
    command: '/superpower',
    description: 'Use bundled Superpowers software-development skills.',
    example: '/superpower bootstrap',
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
