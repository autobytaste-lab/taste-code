// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

// ──────────────────────────────────────────────────────────────────────────────
// Mac Artisan Settings Form Widgets
// • macOS-style input fields with refined borders and backgrounds
// • Crisp typography and subtle elevation
// ──────────────────────────────────────────────────────────────────────────────

class _SettingsFormTextField extends StatelessWidget {
  const _SettingsFormTextField({
    required this.label,
    required this.controller,
    required this.keyboardType,
    required this.meta,
    required this.removable,
    required this.onRemove,
  });

  final String label;
  final TextEditingController controller;
  final TextInputType keyboardType;
  final String meta;
  final bool removable;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: palette.elevatedSurface,
        borderRadius: BorderRadius.circular(9),
        border: Border.all(
          color: palette.lineSubtle.withValues(alpha: 0.74),
          width: 0.5,
        ),
      ),
      child: Row(
        children: [
          Expanded(
            flex: 2,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  label,
                  style: TextStyle(
                    color: palette.text,
                    fontSize: 13,
                    fontWeight: FontWeight.w400,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  meta,
                  style: TextStyle(
                    color: palette.muted,
                    fontSize: 10,
                  ),
                ),
              ],
            ),
          ),
          Expanded(
            flex: 3,
            child: TextField(
              controller: controller,
              keyboardType: keyboardType,
              style: TextStyle(
                color: palette.text,
                fontSize: 12,
                fontWeight: FontWeight.w300,
              ),
              decoration: const InputDecoration(
                isDense: true,
                border: InputBorder.none,
              ),
            ),
          ),
          if (removable)
            IconButton(
              tooltip: 'Remove setting',
              onPressed: onRemove,
              icon: Icon(
                Icons.close,
                color: palette.muted,
                size: 15,
              ),
              padding: EdgeInsets.zero,
              constraints: const BoxConstraints(),
            ),
        ],
      ),
    );
  }
}

class _SettingsMiniButton extends StatelessWidget {
  const _SettingsMiniButton({
    required this.tooltip,
    required this.icon,
    required this.onPressed,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    return IconButton(
      tooltip: tooltip,
      onPressed: onPressed,
      icon: Icon(icon, size: 15),
      style: tcMiniIconButtonStyle(context),
    );
  }
}

class _SettingsInlineMessage extends StatelessWidget {
  const _SettingsInlineMessage({
    required this.icon,
    required this.text,
    required this.color,
    this.copyable = false,
  });

  final IconData icon;
  final String text;
  final Color color;
  final bool copyable;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(
          color: color.withValues(alpha: 0.2),
          width: 0.5,
        ),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, size: 14, color: color),
          const SizedBox(width: 7),
          Expanded(
            child: SelectableText(
              text,
              style: TextStyle(
                color: color,
                fontSize: 11,
                height: 1.3,
                fontWeight: FontWeight.w300,
              ),
            ),
          ),
          if (copyable) ...[
            const SizedBox(width: 6),
            Tooltip(
              message: 'Copy error',
              child: InkWell(
                borderRadius: BorderRadius.circular(6),
                onTap: () async {
                  await Clipboard.setData(ClipboardData(text: text));
                  if (context.mounted) {
                    showTasteCodeToast(context, 'Error copied');
                  }
                },
                child: Padding(
                  padding: const EdgeInsets.all(4),
                  child: Icon(Icons.copy, size: 13, color: palette.muted),
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _SettingsMetaPill extends StatelessWidget {
  const _SettingsMetaPill({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2.5),
      decoration: BoxDecoration(
        color: context.tcPalette.elevatedSurface,
        borderRadius: BorderRadius.circular(999),
        border: Border.all(
          color: context.tcPalette.lineSubtle.withValues(alpha: 0.74),
          width: 0.5,
        ),
      ),
      child: Text(
        label,
        style: TextStyle(
          color: context.tcPalette.muted,
          fontSize: 9.5,
          fontWeight: FontWeight.w400,
        ),
      ),
    );
  }
}

const _settingsScopeUser = 'user';
const _settingsScopeProject = 'project';
