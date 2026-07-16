// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _SettingsFooter extends StatelessWidget {
  const _SettingsFooter({
    required this.settings,
    required this.onOpenSettings,
  });

  final RuntimeSettings? settings;
  final VoidCallback onOpenSettings;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onOpenSettings,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(10, 7, 10, 12),
          child: Row(
            children: [
              Icon(Icons.settings_outlined, size: 16, color: palette.muted),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  'Settings',
                  style: TextStyle(
                    color: palette.text,
                    fontWeight: FontWeight.w400,
                  ),
                ),
              ),
              Text(
                settings == null
                    ? 'Load'
                    : permissionModeLabel(settings!.permissionMode),
                style: TextStyle(
                  color: palette.muted,
                  fontSize: 10.5,
                  fontWeight: FontWeight.w300,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _SettingsSection extends StatelessWidget {
  const _SettingsSection({required this.title, required this.child});

  final String title;
  final Widget child;

  @override
  Widget build(BuildContext context) => Container(
        margin: const EdgeInsets.only(bottom: 12),
        padding: const EdgeInsets.all(0),
        decoration: BoxDecoration(
          color: Colors.transparent,
          borderRadius: BorderRadius.circular(8),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(
              title,
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: 13,
                fontWeight: FontWeight.w600,
              ),
            ),
            const SizedBox(height: 10),
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: context.tcPalette.elevatedSurface,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(
                  color: context.tcPalette.lineSubtle.withValues(alpha: 0.76),
                  width: 0.5,
                ),
              ),
              child: child,
            ),
          ],
        ),
      );
}

class _SettingsCategoryButton extends StatelessWidget {
  const _SettingsCategoryButton({
    required this.category,
    required this.selected,
    required this.compact,
    required this.onTap,
  });

  final _SettingsCategory category;
  final bool selected;
  final bool compact;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final background = selected ? palette.selectedFill : Colors.transparent;
    final hoverColor = palette.inputBackground.withValues(alpha: 0.58);
    final foreground =
        selected ? palette.text : palette.text.withValues(alpha: 0.76);
    final iconColor = selected ? palette.yellow : palette.muted;
    final radius = BorderRadius.circular(compact ? 999 : 7);
    return Padding(
      padding: EdgeInsets.only(right: compact ? 4 : 0, bottom: compact ? 0 : 4),
      child: Material(
        color: background,
        borderRadius: radius,
        child: InkWell(
          key: ValueKey('settings-nav-${category.label}'),
          borderRadius: radius,
          hoverColor: hoverColor,
          onTap: onTap,
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 150),
            curve: Curves.easeOutCubic,
            padding: EdgeInsets.symmetric(
              horizontal: compact ? 10 : 10,
              vertical: compact ? 5 : 7,
            ),
            decoration: selected
                ? BoxDecoration(
                    color: palette.selectedFill,
                    borderRadius: radius,
                    border: Border.all(
                      color: palette.selectedBorder,
                      width: 0.5,
                    ),
                  )
                : null,
            child: Row(
              mainAxisSize: compact ? MainAxisSize.min : MainAxisSize.max,
              children: [
                Icon(category.icon, size: compact ? 13 : 14, color: iconColor),
                const SizedBox(width: 6),
                Flexible(
                  child: Text(
                    category.label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: foreground,
                      fontSize: compact ? 11 : 12,
                      fontWeight: selected ? FontWeight.w500 : FontWeight.w400,
                    ),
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

enum _SettingsInlineSaveState { idle, saving, saved, error }

class _SettingsInlineSaveBadge extends StatelessWidget {
  const _SettingsInlineSaveBadge({required this.label, required this.state});

  final String label;
  final _SettingsInlineSaveState state;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final color = switch (state) {
      _SettingsInlineSaveState.saving => palette.blue,
      _SettingsInlineSaveState.saved => tcGreen,
      _SettingsInlineSaveState.error => tcRed,
      _SettingsInlineSaveState.idle => palette.muted,
    };
    final icon = switch (state) {
      _SettingsInlineSaveState.saving => Icons.sync,
      _SettingsInlineSaveState.saved => Icons.check_circle_outline,
      _SettingsInlineSaveState.error => Icons.error_outline,
      _SettingsInlineSaveState.idle => Icons.info_outline,
    };
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.15)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 12, color: color),
          const SizedBox(width: 4),
          Text(
            label,
            style: TextStyle(
              color: color,
              fontSize: 11,
              fontWeight: FontWeight.w600,
              letterSpacing: 0.2,
            ),
          ),
        ],
      ),
    );
  }
}

class _SettingsCategoryHero extends StatelessWidget {
  const _SettingsCategoryHero({
    required this.category,
    this.statusText,
    this.statusState = _SettingsInlineSaveState.idle,
  });

  final _SettingsCategory category;
  final String? statusText;
  final _SettingsInlineSaveState statusState;

  @override
  Widget build(BuildContext context) {
    return Container(
      key: ValueKey('settings-hero-${category.label}'),
      padding: EdgeInsets.zero,
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  category.label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 18,
                    fontWeight: FontWeight.w700,
                  ),
                ),
                const SizedBox(height: 8),
                Text(
                  category.description,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 12.5,
                    height: 1.3,
                  ),
                ),
              ],
            ),
          ),
          if ((statusText ?? '').trim().isNotEmpty) ...[
            const SizedBox(width: 6),
            _SettingsInlineSaveIndicator(
              state: statusState,
              label: statusText!,
            ),
          ],
        ],
      ),
    );
  }
}

class _SettingsSummaryGrid extends StatelessWidget {
  const _SettingsSummaryGrid({required this.children});

  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      key: const ValueKey('settings-summary-grid'),
      spacing: 6,
      runSpacing: 6,
      children: children,
    );
  }
}

class _SettingsWindowDot extends StatelessWidget {
  const _SettingsWindowDot({required this.color});

  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 12,
      height: 12,
      decoration: BoxDecoration(color: color, shape: BoxShape.circle),
    );
  }
}

class _SettingsSummaryTile extends StatelessWidget {
  const _SettingsSummaryTile({
    required this.icon,
    required this.label,
    required this.value,
  });

  final IconData icon;
  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      constraints: const BoxConstraints(minWidth: 90, maxWidth: 160),
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
      decoration: BoxDecoration(
        color: palette.elevatedSurface,
        borderRadius: BorderRadius.circular(7),
        border: Border.all(
          color: palette.lineSubtle.withValues(alpha: 0.72),
          width: 0.5,
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 12, color: palette.blue),
          const SizedBox(width: 5),
          Flexible(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.muted,
                    fontSize: 9,
                    fontWeight: FontWeight.w400,
                    letterSpacing: 0.2,
                  ),
                ),
                const SizedBox(height: 1),
                Text(
                  value,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.text,
                    fontSize: 11,
                    fontWeight: FontWeight.w500,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _SettingsControlCard extends StatelessWidget {
  const _SettingsControlCard({
    required this.icon,
    required this.title,
    required this.subtitle,
    required this.trailing,
  });

  final IconData icon;
  final String title;
  final String subtitle;
  final Widget trailing;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: palette.elevatedSurface,
        borderRadius: BorderRadius.circular(9),
        border: Border.all(
          color: palette.lineSubtle.withValues(alpha: 0.74),
          width: 0.5,
        ),
        boxShadow: [
          BoxShadow(
            color: Colors.black.withValues(alpha: 0.12),
            blurRadius: 8,
            offset: const Offset(0, 1),
          ),
        ],
      ),
      child: Row(
        children: [
          Icon(icon, size: 15, color: palette.muted),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.text,
                    fontSize: 12,
                    fontWeight: FontWeight.w500,
                  ),
                ),
                if (subtitle.trim().isNotEmpty) ...[
                  const SizedBox(height: 1),
                  Text(
                    subtitle,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 11,
                    ),
                  ),
                ],
              ],
            ),
          ),
          const SizedBox(width: 10),
          trailing,
        ],
      ),
    );
  }
}

class _SettingsAdvancedDisclosure extends StatelessWidget {
  const _SettingsAdvancedDisclosure({
    required this.title,
    required this.subtitle,
    required this.children,
    this.hasError = false,
  });

  final String title;
  final String subtitle;
  final List<Widget> children;
  final bool hasError;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Theme(
      data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
      child: Container(
        key: ValueKey('settings-advanced-$title'),
        decoration: BoxDecoration(
          color: palette.elevatedSurface,
          borderRadius: BorderRadius.circular(9),
          border: Border.all(
            color: (hasError ? palette.red : palette.lineSubtle)
                .withValues(alpha: hasError ? 0.74 : 0.74),
            width: 0.5,
          ),
        ),
        child: ExpansionTile(
          initiallyExpanded: false,
          tilePadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
          childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
          iconColor: palette.muted,
          collapsedIconColor: palette.muted,
          leading: Icon(
            hasError ? Icons.error_outline : Icons.tune_outlined,
            color: hasError ? palette.red : palette.blue,
            size: 14,
          ),
          title: Text(
            title,
            style: TextStyle(
              color: palette.text,
              fontSize: 11,
              fontWeight: FontWeight.w500,
            ),
          ),
          subtitle: Text(
            subtitle,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: palette.muted,
              fontSize: 9.5,
              fontWeight: FontWeight.w300,
            ),
          ),
          children: children,
        ),
      ),
    );
  }
}

class _SettingsInlineSaveIndicator extends StatelessWidget {
  const _SettingsInlineSaveIndicator({
    required this.state,
    required this.label,
  });

  final _SettingsInlineSaveState state;
  final String label;

  @override
  Widget build(BuildContext context) {
    final color = switch (state) {
      _SettingsInlineSaveState.saving => context.tcPalette.blue,
      _SettingsInlineSaveState.saved => context.tcPalette.green,
      _SettingsInlineSaveState.error => context.tcPalette.red,
      _SettingsInlineSaveState.idle => context.tcPalette.muted,
    };
    return Container(
      key: const ValueKey('settings-inline-save-indicator'),
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 4),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.25)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (state == _SettingsInlineSaveState.saving) ...[
            SizedBox(
              width: 9,
              height: 9,
              child: CircularProgressIndicator(
                strokeWidth: 1.7,
                color: color,
              ),
            ),
            const SizedBox(width: 5),
          ],
          Text(
            label,
            style: TextStyle(
              color: color,
              fontSize: 9.5,
              fontWeight: FontWeight.w600,
              letterSpacing: 0.2,
            ),
          ),
        ],
      ),
    );
  }
}

enum _SettingsDialogSection { all, tailscale }

enum _SettingsCategory {
  profile,
  notifications,
  security,
  agents,
  providers,
  audio,
  runtime,
  remoteAccess,
  advanced,
}

extension _SettingsCategoryMetadata on _SettingsCategory {
  String get label {
    switch (this) {
      case _SettingsCategory.profile:
        return 'Profile';
      case _SettingsCategory.notifications:
        return 'Notifications';
      case _SettingsCategory.security:
        return 'Security';
      case _SettingsCategory.agents:
        return 'Agents';
      case _SettingsCategory.providers:
        return 'Providers';
      case _SettingsCategory.audio:
        return 'Audio';
      case _SettingsCategory.runtime:
        return 'Runtime';
      case _SettingsCategory.remoteAccess:
        return 'Remote Access';
      case _SettingsCategory.advanced:
        return 'Advanced';
    }
  }

  String get description {
    switch (this) {
      case _SettingsCategory.profile:
        return 'Workspace identity and scope.';
      case _SettingsCategory.notifications:
        return 'Small interface signals.';
      case _SettingsCategory.security:
        return 'Trust, privacy, and secrets.';
      case _SettingsCategory.agents:
        return 'Team agent defaults.';
      case _SettingsCategory.providers:
        return 'Model providers and keys.';
      case _SettingsCategory.audio:
        return 'Voice input and pronunciation helpers.';
      case _SettingsCategory.runtime:
        return 'Monitor and sessions.';
      case _SettingsCategory.remoteAccess:
        return 'Tailnet access.';
      case _SettingsCategory.advanced:
        return 'Raw settings JSON.';
    }
  }

  IconData get icon {
    switch (this) {
      case _SettingsCategory.profile:
        return Icons.person_outline;
      case _SettingsCategory.notifications:
        return Icons.notifications_none_outlined;
      case _SettingsCategory.security:
        return Icons.verified_user_outlined;
      case _SettingsCategory.agents:
        return Icons.groups_2_outlined;
      case _SettingsCategory.providers:
        return Icons.hub_outlined;
      case _SettingsCategory.audio:
        return Icons.record_voice_over_outlined;
      case _SettingsCategory.runtime:
        return Icons.monitor_heart_outlined;
      case _SettingsCategory.remoteAccess:
        return Icons.vpn_lock_outlined;
      case _SettingsCategory.advanced:
        return Icons.data_object_outlined;
    }
  }
}

class _SettingsCategoryGroup {
  const _SettingsCategoryGroup(this.label, this.categories);

  final String label;
  final List<_SettingsCategory> categories;
}

List<_SettingsCategoryGroup> _settingsCategoryGroups(
  List<_SettingsCategory> categories,
) {
  final personal = <_SettingsCategory>[
    _SettingsCategory.profile,
    _SettingsCategory.notifications,
    _SettingsCategory.security,
    _SettingsCategory.agents,
    _SettingsCategory.audio,
  ].where(categories.contains).toList();
  final coding = <_SettingsCategory>[
    _SettingsCategory.runtime,
    _SettingsCategory.remoteAccess,
    _SettingsCategory.advanced,
  ].where(categories.contains).toList();
  return [
    if (personal.isNotEmpty) _SettingsCategoryGroup('Personal', personal),
    if (coding.isNotEmpty) _SettingsCategoryGroup('Coding', coding),
  ];
}
