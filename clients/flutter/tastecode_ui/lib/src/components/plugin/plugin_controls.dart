// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _PluginTabButton extends StatelessWidget {
  const _PluginTabButton({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final foreground = selected
        ? palette.rightPanelTabSelectedForeground
        : palette.rightPanelTabForeground;
    return Material(
      color: selected ? palette.rightPanelTabSelectedFill : Colors.transparent,
      borderRadius: BorderRadius.circular(8),
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: SizedBox(
          height: 32,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 10),
            child: Center(
              child: Text(
                label,
                style: TextStyle(
                  color: foreground,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _PluginTopButton extends StatelessWidget {
  const _PluginTopButton({
    required this.label,
    this.icon,
    this.onTap,
    this.busy = false,
  });

  final String label;
  final IconData? icon;
  final VoidCallback? onTap;
  final bool busy;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final enabled = onTap != null;
    final foreground = enabled ? palette.text : palette.muted;
    final child = Container(
      height: 32,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(
        color: enabled ? palette.surface : palette.subtleFill,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: palette.line),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (busy) ...[
            SizedBox(
              width: 16,
              height: 16,
              child: CircularProgressIndicator(
                strokeWidth: 2,
                color: palette.muted,
              ),
            ),
            const SizedBox(width: 8),
          ] else if (icon != null) ...[
            Icon(icon, size: 15, color: foreground),
            const SizedBox(width: 6),
          ],
          Text(
            label,
            style: TextStyle(
              color: foreground,
              fontSize: 13,
              fontWeight: tcAppFontWeight,
            ),
          ),
        ],
      ),
    );
    if (!enabled) {
      return child;
    }
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: child,
      ),
    );
  }
}

class _PluginFilterPill extends StatelessWidget {
  const _PluginFilterPill({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 34,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            label,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 13,
              fontWeight: tcAppFontWeight,
            ),
          ),
          const SizedBox(width: 4),
          Icon(Icons.keyboard_arrow_down,
              color: context.tcPalette.muted, size: 16),
        ],
      ),
    );
  }
}

class _PluginBackButton extends StatelessWidget {
  const _PluginBackButton({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: SizedBox(
          height: 30,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 8),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.arrow_back,
                    color: context.tcPalette.muted, size: 15),
                const SizedBox(width: 6),
                Text(
                  'Plugins',
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 12,
                    fontWeight: tcAppFontWeight,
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
