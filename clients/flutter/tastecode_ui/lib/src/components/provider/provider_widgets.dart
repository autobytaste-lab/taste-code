// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _ProviderGroupHeader extends StatelessWidget {
  const _ProviderGroupHeader({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 5, 12, 3),
      child: Text(
        label,
        style: TextStyle(
          color: context.tcPalette.muted,
          fontSize: 11,
          fontWeight: tcAppFontWeight,
        ),
      ),
    );
  }
}

class _ProviderIconButton extends StatelessWidget {
  const _ProviderIconButton({
    required this.tooltip,
    required this.icon,
    required this.onPressed,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip,
      child: IconButton(
        onPressed: onPressed,
        visualDensity: VisualDensity.compact,
        icon: Icon(icon, size: 15),
        color: context.tcPalette.muted,
      ),
    );
  }
}

class _ProviderAllRow extends StatelessWidget {
  const _ProviderAllRow();

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 3),
      child: Row(
        children: [
          Icon(Icons.inventory_2_outlined,
              size: 16, color: context.tcPalette.muted),
          const SizedBox(width: 10),
          Text(
            'All',
            style: TextStyle(color: context.tcPalette.muted, fontSize: 13),
          ),
        ],
      ),
    );
  }
}

class _ProviderHelpDot extends StatelessWidget {
  const _ProviderHelpDot();

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 18,
      height: 18,
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey,
        shape: BoxShape.circle,
      ),
      child: Center(
        child: Text(
          '?',
          style: TextStyle(
            color: context.tcPalette.muted,
            fontSize: 10,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ),
    );
  }
}

class _ProviderActionButton extends StatelessWidget {
  const _ProviderActionButton({
    required this.tooltip,
    required this.icon,
    required this.onPressed,
    this.label = '',
  });

  final String tooltip;
  final IconData icon;
  final String label;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final disabled = onPressed == null;
    return Tooltip(
      message: tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(6),
        onTap: onPressed,
        child: Container(
          height: 26,
          padding: EdgeInsets.symmetric(horizontal: label.isEmpty ? 7 : 8),
          decoration: BoxDecoration(
            color: context.tcPalette.softGrey,
            borderRadius: BorderRadius.circular(6),
            border: Border.all(color: context.tcPalette.line),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(icon,
                  size: 13,
                  color: disabled
                      ? context.tcPalette.muted.withValues(alpha: 0.55)
                      : context.tcPalette.text),
              if (label.isNotEmpty) ...[
                const SizedBox(width: 6),
                Text(
                  label,
                  style: TextStyle(
                    color: disabled
                        ? context.tcPalette.muted.withValues(alpha: 0.55)
                        : context.tcPalette.text,
                    fontSize: 11,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _ProviderModelTab extends StatelessWidget {
  const _ProviderModelTab({
    required this.icon,
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.only(bottom: 7),
        child: DecoratedBox(
          decoration: BoxDecoration(
            border: Border(
              bottom: BorderSide(
                color: selected ? context.tcPalette.text : Colors.transparent,
                width: 2,
              ),
            ),
          ),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(12, 0, 12, 7),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(icon,
                    size: 15,
                    color: selected
                        ? context.tcPalette.text
                        : context.tcPalette.muted),
                const SizedBox(width: 8),
                Text(
                  label,
                  style: TextStyle(
                    color: selected
                        ? context.tcPalette.text
                        : context.tcPalette.muted,
                    fontSize: 12,
                    fontWeight: selected ? tcAppFontWeight : FontWeight.w400,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _ProviderModelAvatar extends StatelessWidget {
  const _ProviderModelAvatar();

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 28,
      height: 28,
      decoration: const BoxDecoration(
        color: Color(0xffd57952),
        shape: BoxShape.circle,
      ),
      child: const Center(
        child: Icon(Icons.auto_awesome, size: 15, color: Colors.white),
      ),
    );
  }
}

class _ProviderCompactSwitch extends StatelessWidget {
  const _ProviderCompactSwitch({
    required this.value,
    required this.onChanged,
  });

  final bool value;
  final ValueChanged<bool>? onChanged;

  @override
  Widget build(BuildContext context) {
    final disabled = onChanged == null;
    final trackColor =
        value ? context.tcPalette.text : context.tcPalette.softGrey;
    final thumbColor = value
        ? context.tcPalette.appBackground
        : context.tcPalette.muted.withValues(alpha: 0.72);
    return Semantics(
      toggled: value,
      enabled: !disabled,
      button: true,
      child: Tooltip(
        message: value ? 'Enabled' : 'Disabled',
        child: InkWell(
          borderRadius: BorderRadius.circular(999),
          onTap: disabled ? null : () => onChanged!(!value),
          child: Opacity(
            opacity: disabled ? 0.55 : 1,
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 140),
              curve: Curves.easeOut,
              width: 26,
              height: 14,
              padding: const EdgeInsets.all(2),
              decoration: BoxDecoration(
                color: trackColor,
                borderRadius: BorderRadius.circular(999),
              ),
              child: AnimatedAlign(
                duration: const Duration(milliseconds: 140),
                curve: Curves.easeOut,
                alignment: value ? Alignment.centerRight : Alignment.centerLeft,
                child: Container(
                  width: 10,
                  height: 10,
                  decoration: BoxDecoration(
                    color: thumbColor,
                    shape: BoxShape.circle,
                    border: Border.all(
                      color:
                          value ? Colors.transparent : context.tcPalette.line,
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _ProviderSegmentedControl extends StatelessWidget {
  const _ProviderSegmentedControl({
    required this.values,
    required this.selected,
    required this.labelFor,
    required this.onSelected,
  });

  final List<String> values;
  final String selected;
  final String Function(String value) labelFor;
  final ValueChanged<String>? onSelected;

  @override
  Widget build(BuildContext context) {
    final disabled = onSelected == null;
    return Container(
      height: 32,
      padding: const EdgeInsets.all(3),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey,
        borderRadius: BorderRadius.circular(8),
      ),
      child: Row(
        children: [
          for (final value in values) ...[
            Expanded(
              child: InkWell(
                borderRadius: BorderRadius.circular(6),
                onTap: disabled ? null : () => onSelected!(value),
                child: AnimatedContainer(
                  duration: const Duration(milliseconds: 130),
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                    color: value == selected
                        ? context.tcPalette.selectedFill
                        : Colors.transparent,
                    borderRadius: BorderRadius.circular(6),
                  ),
                  child: Text(
                    labelFor(value),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: disabled
                          ? context.tcPalette.muted.withValues(alpha: 0.55)
                          : value == selected
                              ? context.tcPalette.text
                              : context.tcPalette.muted,
                      fontSize: 11,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
              ),
            ),
            if (value != values.last) const SizedBox(width: 3),
          ],
        ],
      ),
    );
  }
}

class _ProviderModelIdChip extends StatelessWidget {
  const _ProviderModelIdChip({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return ConstrainedBox(
      constraints: const BoxConstraints(maxWidth: 190),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
        decoration: BoxDecoration(
          color: context.tcPalette.softGrey,
          borderRadius: BorderRadius.circular(5),
        ),
        child: Text(
          label,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(color: context.tcPalette.muted, fontSize: 10),
        ),
      ),
    );
  }
}

class _ProviderFeatureChip extends StatelessWidget {
  const _ProviderFeatureChip({
    required this.icon,
    this.color = const Color(0xff314d08),
    this.iconColor = const Color(0xffb8ff3f),
  });

  final IconData icon;
  final Color color;
  final Color iconColor;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 21,
      height: 19,
      decoration: BoxDecoration(
        color: color,
        borderRadius: BorderRadius.circular(5),
      ),
      child: Icon(icon, size: 12, color: iconColor),
    );
  }
}

class _ProviderTextBadge extends StatelessWidget {
  const _ProviderTextBadge({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 19,
      padding: const EdgeInsets.symmetric(horizontal: 8),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey,
        borderRadius: BorderRadius.circular(5),
      ),
      alignment: Alignment.center,
      child: Text(
        label,
        style: TextStyle(color: context.tcPalette.muted, fontSize: 10),
      ),
    );
  }
}

class _ProviderAvatar extends StatelessWidget {
  const _ProviderAvatar({required this.provider, this.large = false});

  final _ProviderDraft provider;
  final bool large;

  @override
  Widget build(BuildContext context) {
    final size = large ? 28.0 : 22.0;
    final color = _providerBrandColor(provider.id);
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: large ? color : color.withValues(alpha: 0.92),
        borderRadius: BorderRadius.circular(large ? 999 : 6),
        border: Border.all(color: color.withValues(alpha: 0.35)),
      ),
      child: Center(
        child: provider.id == 'anthropic' || large
            ? Icon(Icons.auto_awesome,
                size: large ? 15 : 13, color: Colors.white)
            : Text(
                _firstProviderLetter(provider.label),
                style: TextStyle(
                  color: Colors.white,
                  fontSize: large ? 12 : 10,
                  fontWeight: tcAppFontWeight,
                ),
              ),
      ),
    );
  }
}

const _curatedAgentRoles = <String>[
  'research',
  'plan',
  'architecture',
  'implement',
  'qa',
  'review',
  'debug',
  'summary',
  'docs',
  'multimodal',
];

const _curatedAgentRoleLabels = <String, String>{
  'research': 'Research',
  'plan': 'Plan',
  'architecture': 'Architecture',
  'implement': 'Implement',
  'qa': 'QA',
  'review': 'Review',
  'debug': 'Debug',
  'summary': 'Summary',
  'docs': 'Docs',
  'multimodal': 'Multimodal',
};
