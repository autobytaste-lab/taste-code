// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _BrainTabButton extends StatelessWidget {
  const _BrainTabButton({
    super.key,
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: selected
          ? context.tcPalette.selectedFill.withValues(alpha: 0.92)
          : Colors.transparent,
      borderRadius: BorderRadius.circular(8),
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 140),
          curve: Curves.easeOut,
          height: 32,
          padding: const EdgeInsets.symmetric(horizontal: 11),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(8),
            border: selected
                ? Border.all(
                    color:
                        context.tcPalette.selectedBorder.withValues(alpha: 0.34),
                  )
                : null,
          ),
          child: Center(
            child: Text(
              label,
              style: TextStyle(
                color: selected ? context.tcPalette.text : context.tcPalette.muted,
                fontSize: 13,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _AgentBrainSummaryPill extends StatelessWidget {
  const _AgentBrainSummaryPill({required this.label, required this.icon});

  final String label;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 22,
      padding: const EdgeInsets.symmetric(horizontal: 8),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey.withValues(alpha: 0.62),
        borderRadius: BorderRadius.circular(6),
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.42)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 12, color: context.tcPalette.muted),
          const SizedBox(width: 4),
          Text(
            label,
            style: TextStyle(color: context.tcPalette.muted, fontSize: 10),
          ),
        ],
      ),
    );
  }
}

class _AgentBrainCountBadge extends StatelessWidget {
  const _AgentBrainCountBadge({required this.count});

  final int count;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 20,
      padding: const EdgeInsets.symmetric(horizontal: 7),
      decoration: BoxDecoration(
        color: count == 0
            ? context.tcPalette.softGrey.withValues(alpha: 0.58)
            : context.tcPalette.selectedFill,
        borderRadius: BorderRadius.circular(6),
        border: Border.all(
          color: count == 0
              ? context.tcPalette.line.withValues(alpha: 0.38)
              : context.tcPalette.selectedBorder,
        ),
      ),
      child: Center(
        child: Text(
          '$count',
          style: TextStyle(
            color:
                count == 0 ? context.tcPalette.muted : context.tcPalette.text,
            fontSize: 10,
            fontWeight: context.tcPalette.strongFontWeight,
          ),
        ),
      ),
    );
  }
}

class _AgentBrainSuggestion extends StatelessWidget {
  const _AgentBrainSuggestion({required this.label, required this.onTap});

  final String label;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(8),
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 6),
        decoration: BoxDecoration(
          color: context.tcPalette.softGrey.withValues(alpha: 0.42),
          borderRadius: BorderRadius.circular(7),
          border: Border.all(
            color: context.tcPalette.line.withValues(alpha: 0.24),
          ),
        ),
        child: Row(
          children: [
            Icon(Icons.auto_awesome_rounded,
                size: 13, color: context.tcPalette.muted),
            const SizedBox(width: 6),
            Expanded(
              child: Text(
                'Suggested: $label',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 10.5,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _AgentBrainModelMenuItem extends StatelessWidget {
  const _AgentBrainModelMenuItem({
    required this.option,
    required this.selected,
    required this.badge,
  });

  final _AgentRoleModelOption option;
  final bool selected;
  final String badge;

  @override
  Widget build(BuildContext context) {
    final color = option.missing
        ? tcRed
        : option.enabled
            ? context.tcPalette.text
            : context.tcPalette.muted;
    return Row(
      children: [
        Icon(
          selected ? Icons.radio_button_checked : Icons.radio_button_off,
          size: 16,
          color: selected
              ? context.tcPalette.rightPanelTabSelectedForeground
              : context.tcPalette.muted,
        ),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            option.label,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: color, fontSize: 11),
          ),
        ),
        if (badge.isNotEmpty) ...[
          const SizedBox(width: 6),
          Text(
            badge,
            style: TextStyle(color: context.tcPalette.muted, fontSize: 9),
          ),
        ],
      ],
    );
  }
}

class _AgentBrainAddFallbackButton extends StatelessWidget {
  const _AgentBrainAddFallbackButton({
    super.key,
    required this.options,
    required this.disabled,
    required this.onSelected,
  });

  final List<_AgentRoleModelOption> options;
  final bool disabled;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    return PopupMenuButton<String>(
      enabled: !disabled,
      tooltip: disabled ? 'No fallback models available' : 'Add fallback model',
      color: context.tcPalette.surface,
      position: PopupMenuPosition.under,
      onSelected: onSelected,
      itemBuilder: (context) => [
        for (final option in options)
          PopupMenuItem<String>(
            value: option.id,
            enabled: option.enabled,
            child: _AgentBrainModelMenuItem(
              option: option,
              selected: false,
              badge: option.enabled ? '' : option.disabledReason,
            ),
          ),
      ],
      child: Container(
        height: 23,
        padding: const EdgeInsets.symmetric(horizontal: 7),
        decoration: BoxDecoration(
          color: context.tcPalette.softGrey.withValues(alpha: 0.50),
          borderRadius: BorderRadius.circular(6),
          border: Border.all(
            color: context.tcPalette.line.withValues(alpha: 0.30),
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              Icons.add_rounded,
              size: 13,
              color: disabled
                  ? context.tcPalette.muted.withValues(alpha: 0.40)
                  : context.tcPalette.muted,
            ),
            const SizedBox(width: 3),
            Text(
              'Add',
              style: TextStyle(
                color: disabled
                    ? context.tcPalette.muted.withValues(alpha: 0.40)
                    : context.tcPalette.muted,
                fontSize: 10,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _AgentBrainMiniIconButton extends StatelessWidget {
  const _AgentBrainMiniIconButton({
    super.key,
    required this.tooltip,
    required this.icon,
    required this.onPressed,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final enabled = onPressed != null;
    return Tooltip(
      message: tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(999),
        onTap: onPressed,
        child: SizedBox(
          width: 18,
          height: 18,
          child: Icon(
            icon,
            size: 13,
            color: enabled
                ? context.tcPalette.muted
                : context.tcPalette.muted.withValues(alpha: 0.36),
          ),
        ),
      ),
    );
  }
}

class _AgentBrainPlaceholder extends StatelessWidget {
  const _AgentBrainPlaceholder();

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 23,
      padding: const EdgeInsets.symmetric(horizontal: 7),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey.withValues(alpha: 0.30),
        borderRadius: BorderRadius.circular(6),
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.26)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(Icons.add_circle_outline_rounded,
              size: 13, color: context.tcPalette.muted),
          const SizedBox(width: 5),
          Text(
            'No fallback set',
            style: TextStyle(color: context.tcPalette.muted, fontSize: 10),
          ),
        ],
      ),
    );
  }
}

class _AgentBrainEmptyState extends StatelessWidget {
  const _AgentBrainEmptyState({required this.onProvidersTap});

  final VoidCallback onProvidersTap;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.fromLTRB(12, 14, 12, 14),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(8),
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.58)),
      ),
      child: Row(
        children: [
          Icon(Icons.inventory_2_outlined,
              size: 18, color: context.tcPalette.muted),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              'Fetch or add provider models before assigning agent brains.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          ),
          _ProviderActionButton(
            tooltip: 'Open Providers',
            icon: Icons.arrow_back_rounded,
            label: 'Providers',
            onPressed: onProvidersTap,
          ),
        ],
      ),
    );
  }
}
