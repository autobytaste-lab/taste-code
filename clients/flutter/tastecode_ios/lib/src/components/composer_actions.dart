// Extracted from composer.dart to keep composer UI maintainable.
part of '../../main.dart';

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
        spacing: 10,
        runSpacing: 4,
        children: [
          for (final action in actions)
            InkWell(
              borderRadius: BorderRadius.circular(6),
              onTap: () => onInsertQuickPrompt(action.$2),
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 3),
                child: Text(
                  action.$1,
                  style: const TextStyle(
                    color: _muted,
                    fontSize: 11,
                    fontWeight: _appFontWeight,
                  ),
                ),
              ),
            ),
        ],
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
        ? _red
        : pct >= 0.75
            ? _yellow
            : _green;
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
                fontWeight: _appFontWeight,
                height: 1,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
