// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _SettingsFooter extends StatelessWidget {
  const _SettingsFooter({
    required this.account,
    required this.onOpenSettings,
  });

  final ClerkAccount? account;
  final VoidCallback onOpenSettings;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final displayName = _accountDisplayName(account);
    final email = account?.email.trim() ?? '';
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onOpenSettings,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(10, 7, 10, 12),
          child: Row(
            children: [
              Icon(Icons.account_circle_outlined, size: 18, color: palette.muted),
              const SizedBox(width: 8),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      displayName,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: palette.text,
                        fontSize: 13,
                        fontWeight: FontWeight.normal,
                      ),
                    ),
                    if (email.isNotEmpty) ...[
                      const SizedBox(height: 1),
                      Text(
                        email,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: palette.muted,
                          fontSize: 11,
                          fontWeight: FontWeight.normal,
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  String _accountDisplayName(ClerkAccount? account) {
    final displayName = account?.displayName.trim() ?? '';
    if (displayName.isNotEmpty) {
      return displayName;
    }
    final email = account?.email.trim() ?? '';
    if (email.isNotEmpty) {
      return email;
    }
    return 'Account';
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
                fontWeight: FontWeight.normal,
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
    final background =
        selected ? Colors.white.withValues(alpha: 0.095) : Colors.transparent;
    final hoverColor = palette.inputBackground.withValues(alpha: 0.54);
    final foreground = selected
        ? palette.text
        : palette.text.withValues(alpha: compact ? 0.78 : 0.9);
    final radius = BorderRadius.circular(compact ? 999 : 13);
    final tileSize = compact ? 28.0 : 34.0;
    final accent = category.accent;
    return Padding(
      padding: EdgeInsets.only(right: compact ? 4 : 0, bottom: compact ? 0 : 8),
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
              horizontal: compact ? 10 : 11,
              vertical: compact ? 6 : 8,
            ),
            decoration: selected
                ? BoxDecoration(
                    color: background,
                    borderRadius: radius,
                  )
                : null,
            child: Row(
              mainAxisSize: compact ? MainAxisSize.min : MainAxisSize.max,
              children: [
                Container(
                  width: tileSize,
                  height: tileSize,
                  decoration: BoxDecoration(
                    color: selected
                        ? accent.withValues(alpha: 0.88)
                        : accent.withValues(alpha: 0.18),
                    borderRadius: BorderRadius.circular(9),
                    border: Border.all(
                      color: Colors.white.withValues(
                        alpha: selected ? 0.18 : 0.08,
                      ),
                      width: 0.5,
                    ),
                    boxShadow: selected
                        ? [
                            BoxShadow(
                              color: accent.withValues(alpha: 0.22),
                              blurRadius: 10,
                              offset: const Offset(0, 2),
                            ),
                          ]
                        : null,
                  ),
                  child: Icon(
                    category.icon,
                    size: compact ? 14 : 18,
                    color: selected ? Colors.white : accent,
                  ),
                ),
                SizedBox(width: compact ? 7 : 14),
                Flexible(
                  child: Text(
                    category.label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: foreground,
                      fontSize: 12,
                      fontWeight: FontWeight.normal,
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

class _SettingsSupportCard extends StatelessWidget {
  const _SettingsSupportCard({required this.onOpenProviderSetup});

  final VoidCallback onOpenProviderSetup;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      padding: const EdgeInsets.fromLTRB(18, 18, 18, 18),
      decoration: BoxDecoration(
        color: palette.elevatedSurface,
        borderRadius: BorderRadius.circular(18),
        border: Border.all(
          color: palette.lineSubtle.withValues(alpha: 0.72),
          width: 0.5,
        ),
        boxShadow: [
          BoxShadow(
            color: Colors.black.withValues(alpha: 0.22),
            blurRadius: 24,
            offset: const Offset(0, 12),
          ),
        ],
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(Icons.auto_awesome_rounded, color: palette.text, size: 17),
          const SizedBox(height: 10),
          Text(
            'Configure Brain',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: palette.text,
              fontSize: 13,
              fontWeight: FontWeight.normal,
            ),
          ),
          const SizedBox(height: 6),
          Text(
            'Manage providers, models, and agent brains.',
            maxLines: 3,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: palette.muted,
              fontSize: 12,
              height: 1.35,
              fontWeight: FontWeight.normal,
            ),
          ),
          const SizedBox(height: 18),
          SizedBox(
            width: double.infinity,
            child: FilledButton(
              onPressed: onOpenProviderSetup,
              style: tcMiniFilledButtonStyle(context).copyWith(
                minimumSize: WidgetStateProperty.all(const Size(0, 38)),
              ),
              child: const Text('Open Brain'),
            ),
          ),
        ],
      ),
    );
  }
}

class _SettingsSidebarAction extends StatelessWidget {
  const _SettingsSidebarAction({
    required this.icon,
    required this.label,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 8),
          child: Row(
            children: [
              Icon(icon, color: palette.muted, size: 20),
              const SizedBox(width: 14),
              Expanded(
                child: Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.text,
                    fontSize: 13,
                    fontWeight: FontWeight.normal,
                  ),
                ),
              ),
            ],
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
              fontWeight: FontWeight.normal,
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
    return LayoutBuilder(
      builder: (context, constraints) {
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
                        fontSize: 14,
                        fontWeight: FontWeight.normal,
                      ),
                    ),
                    const SizedBox(height: 6),
                    Text(
                      category.description,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: 12,
                        height: 1.35,
                        fontWeight: FontWeight.normal,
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
      },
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
      spacing: 10,
      runSpacing: 10,
      children: children,
    );
  }
}

class _SettingsSummaryTile extends StatelessWidget {
  const _SettingsSummaryTile({
    required this.icon,
    required this.label,
    required this.value,
    this.fontSize,
  });

  final IconData icon;
  final String label;
  final String value;
  final double? fontSize;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      constraints: const BoxConstraints(minWidth: 210, maxWidth: 270),
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      decoration: BoxDecoration(
        color: palette.elevatedSurface,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(
          color: palette.lineSubtle.withValues(alpha: 0.72),
          width: 0.5,
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Container(
            width: 32,
            height: 32,
            decoration: BoxDecoration(
              color: palette.inputBackground,
              borderRadius: BorderRadius.circular(8),
            ),
            child: Icon(icon, size: 15, color: palette.muted),
          ),
          const SizedBox(width: 10),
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
                    fontSize: 13,
                    fontWeight: FontWeight.normal,
                  ),
                ),
                const SizedBox(height: 3),
                Text(
                  value,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.text,
                    fontSize: 13,
                    fontWeight: FontWeight.normal,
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
                    fontSize: 13,
                    fontWeight: FontWeight.normal,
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
                      fontSize: 12,
                      fontWeight: FontWeight.normal,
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
              fontSize: 13,
              fontWeight: FontWeight.normal,
            ),
          ),
          subtitle: Text(
            subtitle,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: palette.muted,
              fontSize: 12,
              fontWeight: FontWeight.normal,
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
              fontSize: 11,
              fontWeight: FontWeight.normal,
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
  googleWorkspace,
  agents,
  audio,
  legal,
  runtime,
  remoteAccess,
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
      case _SettingsCategory.googleWorkspace:
        return 'Google Workspace';
      case _SettingsCategory.agents:
        return 'Agents';
      case _SettingsCategory.audio:
        return 'Audio';
      case _SettingsCategory.legal:
        return 'Legal';
      case _SettingsCategory.runtime:
        return 'Runtime';
      case _SettingsCategory.remoteAccess:
        return 'Remote Access';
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
      case _SettingsCategory.googleWorkspace:
        return 'Google Workspace integration and OAuth connections.';
      case _SettingsCategory.agents:
        return 'Team agent defaults.';
      case _SettingsCategory.audio:
        return 'Voice input and pronunciation helpers.';
      case _SettingsCategory.legal:
        return 'Terms, privacy, IP protection, and disclaimers.';
      case _SettingsCategory.runtime:
        return 'Monitor and sessions.';
      case _SettingsCategory.remoteAccess:
        return 'Tailnet access.';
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
      case _SettingsCategory.googleWorkspace:
        return Icons.account_circle_outlined;
      case _SettingsCategory.agents:
        return Icons.groups_2_outlined;
      case _SettingsCategory.audio:
        return Icons.record_voice_over_outlined;
      case _SettingsCategory.legal:
        return Icons.policy_outlined;
      case _SettingsCategory.runtime:
        return Icons.monitor_heart_outlined;
      case _SettingsCategory.remoteAccess:
        return Icons.vpn_lock_outlined;
    }
  }

  Color get accent {
    switch (this) {
      case _SettingsCategory.profile:
        return const Color(0xff8b8d92);
      case _SettingsCategory.notifications:
        return const Color(0xffd58b2f);
      case _SettingsCategory.security:
        return const Color(0xffd64f9a);
      case _SettingsCategory.googleWorkspace:
        return const Color(0xff4f9cf7);
      case _SettingsCategory.agents:
        return const Color(0xff9b7bff);
      case _SettingsCategory.audio:
        return const Color(0xff45b0d9);
      case _SettingsCategory.legal:
        return const Color(0xff80bd70);
      case _SettingsCategory.runtime:
        return const Color(0xff9aa0aa);
      case _SettingsCategory.remoteAccess:
        return const Color(0xff58c49b);
    }
  }
}
