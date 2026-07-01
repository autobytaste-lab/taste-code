part of '../tastecode_ui.dart';

const _settingsDialogPalette = TasteCodePalette(
  brightness: Brightness.light,
  blue: Color(0xff2563eb),
  appBackground: Color(0xfff7f7f4),
  surface: Color(0xffffffff),
  conversationBackground: Color(0xfffcfcfa),
  sidebarBackground: Color(0xfff3f3f0),
  userPromptBackground: Color(0xffececea),
  line: Color(0xffdeded9),
  text: Color(0xff0d0d0d),
  conversationText: Color(0xff0d0d0d),
  muted: Color(0xff5f6368),
  toolRunningText: Color(0xff8a8f98),
  toolDoneText: Color(0xff8a8f98),
  softGrey: Color(0xfff1f1ee),
  softBlue: Color(0xffeef4ff),
  green: Color(0xff10a37f),
  red: Color(0xffd93025),
  yellow: Color(0xffb7791f),
  fontFamily: '.SF Pro Text',
  strongFontWeight: FontWeight.w500,
);

class _SettingsDialogStyle extends StatelessWidget {
  const _SettingsDialogStyle({required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    return TasteCodePaletteScope(
      palette: _settingsDialogPalette,
      child: Theme(
        data: tasteCodeTheme(_settingsDialogPalette),
        child: child,
      ),
    );
  }
}

class _SettingsModalScaffold extends StatelessWidget {
  const _SettingsModalScaffold({
    required this.title,
    required this.actions,
    required this.child,
    this.subtitle,
    this.icon = Icons.settings_outlined,
  });

  final String title;
  final String? subtitle;
  final IconData icon;
  final List<Widget> actions;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final subtitleText = subtitle?.trim() ?? '';
    return Dialog(
      elevation: 0,
      backgroundColor: Colors.transparent,
      insetPadding: const EdgeInsets.symmetric(horizontal: 28, vertical: 28),
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 460),
        child: ClipRRect(
          borderRadius: BorderRadius.circular(10),
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: palette.surface,
              borderRadius: BorderRadius.circular(10),
              border: Border.all(color: palette.line),
              boxShadow: [
                BoxShadow(
                  color: Colors.black.withValues(alpha: 0.16),
                  blurRadius: 34,
                  offset: const Offset(0, 18),
                ),
              ],
            ),
            child: Material(
              color: Colors.transparent,
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Padding(
                    padding: const EdgeInsets.fromLTRB(18, 16, 12, 12),
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Container(
                          width: 30,
                          height: 30,
                          decoration: BoxDecoration(
                            color: palette.softBlue,
                            borderRadius: BorderRadius.circular(8),
                            border: Border.all(
                              color: palette.blue.withValues(alpha: 0.12),
                            ),
                          ),
                          child: Icon(icon, color: palette.blue, size: 16),
                        ),
                        const SizedBox(width: 12),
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
                                  fontSize: 15,
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                              if (subtitleText.isNotEmpty) ...[
                                const SizedBox(height: 3),
                                Text(
                                  subtitleText,
                                  maxLines: 2,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(
                                    color: palette.muted,
                                    fontSize: 11.5,
                                    height: 1.25,
                                  ),
                                ),
                              ],
                            ],
                          ),
                        ),
                        const SizedBox(width: 8),
                        tcMiniCloseButton(context),
                      ],
                    ),
                  ),
                  Divider(height: 1, color: palette.line),
                  Flexible(
                    child: SingleChildScrollView(
                      padding: const EdgeInsets.fromLTRB(18, 16, 18, 14),
                      child: child,
                    ),
                  ),
                  Container(
                    padding: const EdgeInsets.fromLTRB(18, 10, 18, 14),
                    decoration: BoxDecoration(
                      color: palette.appBackground,
                      border: Border(top: BorderSide(color: palette.line)),
                    ),
                    child: Row(
                      mainAxisAlignment: MainAxisAlignment.end,
                      children: [
                        for (var index = 0; index < actions.length; index++)
                          Padding(
                            padding: EdgeInsets.only(
                              left: index == 0 ? 0 : 8,
                            ),
                            child: actions[index],
                          ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _SettingsFooter extends StatelessWidget {
  const _SettingsFooter({
    required this.settings,
    required this.onOpenSettings,
  });

  final RuntimeSettings? settings;
  final VoidCallback onOpenSettings;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onOpenSettings,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(10, 7, 10, 12),
          child: Row(
            children: [
              Icon(Icons.settings_outlined,
                  size: 16, color: context.tcPalette.text),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  'Settings',
                  style: TextStyle(
                      color: context.tcPalette.text,
                      fontWeight: tcAppFontWeight),
                ),
              ),
              Text(
                settings == null
                    ? 'Load'
                    : permissionModeLabel(settings!.permissionMode),
                style:
                    TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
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
                color: context.tcPalette.softGrey.withValues(alpha: 0.82),
                borderRadius: BorderRadius.circular(8),
                border: Border.all(
                  color: context.tcPalette.line,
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
    final background = selected ? palette.softBlue : Colors.transparent;
    final hoverColor = palette.softGrey;
    final foreground =
        selected ? palette.text : palette.text.withValues(alpha: 0.88);
    final iconColor =
        selected ? palette.blue : palette.text.withValues(alpha: 0.70);
    final radius = BorderRadius.circular(compact ? 999 : 8);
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
            duration: const Duration(milliseconds: 120),
            curve: Curves.easeOutCubic,
            padding: EdgeInsets.symmetric(
              horizontal: compact ? 8 : 10,
              vertical: compact ? 5 : 8,
            ),
            decoration: BoxDecoration(
              borderRadius: radius,
            ),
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
                      fontWeight: selected ? FontWeight.w600 : FontWeight.w400,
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
    return Container(
      constraints: const BoxConstraints(minWidth: 90, maxWidth: 160),
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey.withValues(alpha: 0.58),
        borderRadius: BorderRadius.circular(6),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 12, color: context.tcPalette.blue),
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
                  style: TextStyle(color: context.tcPalette.muted, fontSize: 9),
                ),
                const SizedBox(height: 1),
                Text(
                  value,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 11,
                    fontWeight: FontWeight.w600,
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
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 11),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey.withValues(alpha: 0.82),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Row(
        children: [
          Icon(icon, size: 15, color: context.tcPalette.muted),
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
                    color: context.tcPalette.text,
                    fontSize: 12,
                    fontWeight: FontWeight.w600,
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
    return Theme(
      data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
      child: Container(
        key: ValueKey('settings-advanced-$title'),
        decoration: BoxDecoration(
          color: context.tcPalette.softGrey.withValues(alpha: 0.82),
          borderRadius: BorderRadius.circular(8),
          border: Border.all(
            color: (hasError ? context.tcPalette.red : Colors.white)
                .withValues(alpha: hasError ? 0.74 : 0.08),
          ),
        ),
        child: ExpansionTile(
          initiallyExpanded: false,
          tilePadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
          childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
          iconColor: context.tcPalette.muted,
          collapsedIconColor: context.tcPalette.muted,
          leading: Icon(
            hasError ? Icons.error_outline : Icons.tune_outlined,
            color: hasError ? context.tcPalette.red : context.tcPalette.blue,
            size: 14,
          ),
          title: Text(
            title,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 11,
              fontWeight: FontWeight.w600,
            ),
          ),
          subtitle: Text(
            subtitle,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: context.tcPalette.muted, fontSize: 9.5),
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
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.35)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (state == _SettingsInlineSaveState.saving) ...[
            SizedBox(
              width: 9,
              height: 9,
              child: CircularProgressIndicator(strokeWidth: 1.7, color: color),
            ),
            const SizedBox(width: 5),
          ],
          Text(label, style: TextStyle(color: color, fontSize: 9.5)),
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

class _SettingsDialog extends StatefulWidget {
  const _SettingsDialog({
    required this.settings,
    required this.onboardingStatus,
    required this.onboardingLoading,
    required this.onboardingError,
    required this.permissionMode,
    required this.showProviderAndModel,
    required this.onReload,
    required this.onRefreshOnboarding,
    required this.onOpenProviderSetup,
    required this.onFetchTailnetStatus,
    required this.onFetchTailnetDevices,
    required this.onFetchTailnetUsers,
    required this.onFetchTailnetPolicyPreview,
    required this.onFetchSessionPersistence,
    required this.onRunSessionPersistenceAction,
    required this.onValidateRawSettings,
    required this.onSaveRawSettings,
    required this.onSaveWorkspaceSettings,
    required this.onFetchProviderModelsForConfig,
    required this.onShowProviderAndModelChanged,
    this.embedded = false,
    this.initialSection = _SettingsDialogSection.all,
    this.onSignOut,
  });

  final RuntimeSettings? settings;
  final RuntimeOnboardingStatus? onboardingStatus;
  final bool onboardingLoading;
  final String onboardingError;
  final String permissionMode;
  final bool showProviderAndModel;
  final Future<RuntimeSettings?> Function() onReload;
  final Future<void> Function() onRefreshOnboarding;
  final VoidCallback onOpenProviderSetup;
  final Future<TailnetRuntimeStatus> Function() onFetchTailnetStatus;
  final Future<List<TailnetDevice>> Function() onFetchTailnetDevices;
  final Future<List<TailnetUser>> Function() onFetchTailnetUsers;
  final Future<TailnetPolicyPreview> Function() onFetchTailnetPolicyPreview;
  final Future<SessionPersistenceStatus> Function() onFetchSessionPersistence;
  final Future<SessionPersistenceActionResult> Function(String)
      onRunSessionPersistenceAction;
  final Future<RuntimeSettingsValidationResult> Function(String, String)
      onValidateRawSettings;
  final Future<void> Function(String, String) onSaveRawSettings;
  final Future<void> Function(WorkspaceSettingsPatch) onSaveWorkspaceSettings;
  final Future<List<String>> Function(RuntimeProviderModelFetchRequest)
      onFetchProviderModelsForConfig;
  final ValueChanged<bool> onShowProviderAndModelChanged;
  final bool embedded;
  final _SettingsDialogSection initialSection;
  final VoidCallback? onSignOut;

  @override
  State<_SettingsDialog> createState() => _SettingsDialogState();
}

class _SettingsDialogState extends State<_SettingsDialog> {
  final Map<String, TextEditingController> _fieldControllers = {};
  final _rawSettingsController = TextEditingController();
  final _settingsScrollController = ScrollController();
  final _teamLaneCountController = TextEditingController();
  final _teamTimeoutController = TextEditingController();
  final _teamProviderController = TextEditingController();
  final _teamModelController = TextEditingController();
  final _teamBaseUrlController = TextEditingController();
  final _teamResponsibilityController = TextEditingController();
  final _teamComplexityController = TextEditingController();
  final _monitorCoordinatorController = TextEditingController();
  final _monitorRuntimeIdController = TextEditingController();
  final _monitorNameController = TextEditingController();
  final _monitorSnapshotIntervalController = TextEditingController();
  final _monitorQueueSizeController = TextEditingController();
  final _tailscaleHostnameController = TextEditingController();
  final _tailscaleStateDirController = TextEditingController();
  final _tailscaleClientIdController = TextEditingController();
  final _tailscaleTagsController = TextEditingController();
  final _tailscaleListenPortController = TextEditingController();
  final _tailscaleAdminTailnetController = TextEditingController();
  final _tailscaleAdminOAuthClientIdController = TextEditingController();
  final _tailscaleAdminScopesController = TextEditingController();
  final Map<String, Map<String, dynamic>> _settingsForms = {};
  final Map<String, String> _settingsPaths = {};
  _SettingsCategory _selectedCategory = _SettingsCategory.profile;
  String _settingsScope = _settingsScopeUser;
  bool _saving = false;
  bool _teamIsolateWorkspace = true;
  String _teamPrivacy = 'allow_cloud';
  bool _monitorEnabled = false;
  bool _audioInferenceEnabled = true;
  bool _audioSpeakAloudTurnActivitySummary = false;
  bool _showProviderAndModel = true;
  bool _tailscaleEnabled = false;
  bool _tailscaleEphemeral = true;
  bool _tailscaleServeRuntimeAPI = true;
  bool _tailscaleServeMonitor = false;
  bool _tailscaleAllowFunnel = false;
  bool _tailscaleAdminEnabled = false;
  TailnetRuntimeStatus? _tailnetStatus;
  List<TailnetDevice> _tailnetDevices = const [];
  List<TailnetUser> _tailnetUsers = const [];
  TailnetPolicyPreview? _tailnetPolicyPreview;
  SessionPersistenceStatus? _sessionPersistenceStatus;
  SessionPersistenceActionResult? _sessionPersistenceLastResult;
  bool _tailnetStatusLoading = false;
  bool _tailnetInventoryLoading = false;
  bool _tailnetPolicyLoading = false;
  bool _sessionPersistenceLoading = false;
  bool _sessionPersistenceRunning = false;
  String? _tailnetError;
  String? _sessionPersistenceError;
  String? _rawValidationMessage;
  bool _rawValidationOK = false;
  String? _error;
  _SettingsInlineSaveState _inlineSaveState = _SettingsInlineSaveState.idle;
  String _inlineSaveLabel = 'Saved';

  Map<String, dynamic> get _settingsForm =>
      _settingsForms.putIfAbsent(_settingsScope, () => <String, dynamic>{});

  set _settingsForm(Map<String, dynamic> value) {
    _settingsForms[_settingsScope] = value;
  }

  String get _settingsPath => _settingsPaths[_settingsScope] ?? '';

  void _syncRawSettingsControllerFromForm() {
    final raw = const JsonEncoder.withIndent('  ').convert(_settingsForm);
    _rawSettingsController.text = '$raw\n';
  }

  @override
  void initState() {
    super.initState();
    _replaceSettingsForm(widget.settings);
    if (widget.initialSection == _SettingsDialogSection.tailscale) {
      _selectedCategory = _SettingsCategory.remoteAccess;
    }
    if (widget.initialSection == _SettingsDialogSection.all) {
      unawaited(_refreshSessionPersistenceStatus());
    }
  }

  @override
  void didUpdateWidget(covariant _SettingsDialog oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.settings != widget.settings ||
        oldWidget.permissionMode != widget.permissionMode) {
      _replaceSettingsForm(widget.settings);
    }
    if (oldWidget.showProviderAndModel != widget.showProviderAndModel) {
      _showProviderAndModel = widget.showProviderAndModel;
    }
  }

  @override
  void dispose() {
    _settingsScrollController.dispose();
    _rawSettingsController.dispose();
    _teamLaneCountController.dispose();
    _teamTimeoutController.dispose();
    _teamProviderController.dispose();
    _teamModelController.dispose();
    _teamBaseUrlController.dispose();
    _teamResponsibilityController.dispose();
    _teamComplexityController.dispose();
    _monitorCoordinatorController.dispose();
    _monitorRuntimeIdController.dispose();
    _monitorNameController.dispose();
    _monitorSnapshotIntervalController.dispose();
    _monitorQueueSizeController.dispose();
    _tailscaleHostnameController.dispose();
    _tailscaleStateDirController.dispose();
    _tailscaleClientIdController.dispose();
    _tailscaleTagsController.dispose();
    _tailscaleListenPortController.dispose();
    _tailscaleAdminTailnetController.dispose();
    _tailscaleAdminOAuthClientIdController.dispose();
    _tailscaleAdminScopesController.dispose();
    _disposeFieldControllers();
    super.dispose();
  }

  void _replaceSettingsForm(RuntimeSettings? settings) {
    _disposeFieldControllers();
    _settingsPaths
      ..clear()
      ..[_settingsScopeUser] = settings?.userSettingsPath.trim() ?? ''
      ..[_settingsScopeProject] = settings?.projectSettingsPath.trim() ??
          settings?.settingsPath.trim() ??
          '';
    _settingsForms
      ..clear()
      ..[_settingsScopeUser] = _settingsMapFromSettings(
        settings,
        widget.permissionMode,
        scope: _settingsScopeUser,
      )
      ..[_settingsScopeProject] = _settingsMapFromSettings(
        settings,
        widget.permissionMode,
        scope: _settingsScopeProject,
      );
    if (_settingsScope != _settingsScopeUser &&
        _settingsScope != _settingsScopeProject) {
      _settingsScope = _settingsScopeUser;
    }
    _syncRawSettingsControllerFromForm();
    _rawValidationMessage = null;
    _rawValidationOK = false;
    final workspace =
        settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final team = workspace.teamAgent;
    _teamLaneCountController.text = '${team.laneCount}';
    _teamTimeoutController.text = '${team.timeoutSeconds}';
    _teamProviderController.text = team.defaultProvider;
    _teamModelController.text = team.defaultModel;
    _teamBaseUrlController.text = team.defaultBaseURL;
    _teamResponsibilityController.text = team.defaultResponsibility;
    _teamComplexityController.text = team.defaultComplexity;
    _teamIsolateWorkspace = team.isolateWorkspace;
    _teamPrivacy = const {'local_only', 'allow_cloud', 'cloud_preferred'}
            .contains(team.privacy)
        ? team.privacy
        : 'allow_cloud';
    final monitor = workspace.monitor;
    _monitorEnabled = monitor.enabled;
    final audioInference = workspace.audioInference;
    _audioInferenceEnabled = audioInference.enabled;
    _audioSpeakAloudTurnActivitySummary =
        audioInference.speakAloudTurnActivitySummary;
    _showProviderAndModel = widget.showProviderAndModel;
    _monitorCoordinatorController.text = monitor.coordinatorURL;
    _monitorRuntimeIdController.text = monitor.runtimeID;
    _monitorNameController.text = monitor.name;
    _monitorSnapshotIntervalController.text = '${monitor.snapshotIntervalMs}';
    _monitorQueueSizeController.text = '${monitor.queueSize}';
    final tailscale = workspace.tailscale;
    _tailscaleEnabled = tailscale.enabled;
    _tailscaleHostnameController.text = tailscale.hostname;
    _tailscaleStateDirController.text = tailscale.stateDir;
    _tailscaleClientIdController.text = tailscale.clientID;
    _tailscaleEphemeral = tailscale.ephemeral;
    _tailscaleTagsController.text = tailscale.tags.join(', ');
    _tailscaleServeRuntimeAPI = tailscale.serveRuntimeAPI;
    _tailscaleServeMonitor = tailscale.serveMonitor;
    _tailscaleAllowFunnel = tailscale.allowFunnel;
    _tailscaleListenPortController.text = '${tailscale.listenPort}';
    _tailscaleAdminEnabled = tailscale.adminAPI.enabled;
    _tailscaleAdminTailnetController.text = tailscale.adminAPI.tailnet;
    _tailscaleAdminOAuthClientIdController.text =
        tailscale.adminAPI.oauthClientID;
    _tailscaleAdminScopesController.text = tailscale.adminAPI.scopes.join(', ');
  }

  void _disposeFieldControllers() {
    for (final controller in _fieldControllers.values) {
      controller.dispose();
    }
    _fieldControllers.clear();
  }

  TextEditingController _controllerFor(List<Object> path, Object? value) {
    final key = _settingsControllerKey(path);
    return _fieldControllers.putIfAbsent(
      key,
      () => TextEditingController(text: value?.toString() ?? ''),
    );
  }

  dynamic _valueAtPath(List<Object> path) {
    dynamic current = _settingsForm;
    for (final segment in path) {
      if (segment is String && current is Map<String, dynamic>) {
        current = current[segment];
      } else if (segment is int &&
          current is List &&
          segment < current.length) {
        current = current[segment];
      } else {
        return null;
      }
    }
    return current;
  }

  void _setValueAtPath(List<Object> path, dynamic value) {
    final parent = _valueAtPath(path.sublist(0, path.length - 1));
    final last = path.last;
    if (last is String && parent is Map<String, dynamic>) {
      parent[last] = value;
    } else if (last is int && parent is List && last < parent.length) {
      parent[last] = value;
    }
  }

  Map<String, dynamic>? _collectSettingsForm() {
    try {
      final collected = _collectSettingsValue(_settingsForm, const []);
      if (collected is! Map<String, dynamic>) {
        throw const FormatException('settings must be a JSON object');
      }
      setState(() {
        _settingsForm = collected;
        _error = null;
      });
      return collected;
    } catch (error) {
      setState(() {
        _error = error.toString();
      });
      return null;
    }
  }

  dynamic _collectSettingsValue(dynamic value, List<Object> path) {
    if (value is Map<String, dynamic>) {
      return <String, dynamic>{
        for (final entry in value.entries)
          entry.key: _collectSettingsValue(entry.value, [...path, entry.key]),
      };
    }
    if (value is List) {
      return [
        for (var index = 0; index < value.length; index++)
          _collectSettingsValue(value[index], [...path, index]),
      ];
    }
    if (value is bool) return value;
    final controller = _fieldControllers[_settingsControllerKey(path)];
    if (value is num) {
      final raw = controller?.text.trim() ?? '$value';
      if (raw.isEmpty) {
        throw FormatException('${_settingsPathLabel(path)} must be a number');
      }
      if (value is int) {
        final parsed = int.tryParse(raw);
        if (parsed == null) {
          throw FormatException(
              '${_settingsPathLabel(path)} must be an integer');
        }
        return parsed;
      }
      final parsed = double.tryParse(raw);
      if (parsed == null) {
        throw FormatException('${_settingsPathLabel(path)} must be a number');
      }
      return parsed;
    }
    return controller?.text ?? (value?.toString() ?? '');
  }

  bool _materializeForStructureEdit() {
    final collected = _collectSettingsForm();
    if (collected == null) return false;
    _disposeFieldControllers();
    _settingsForm = collected;
    return true;
  }

  Future<bool> _saveStructuredSettings() async {
    final laneCount = int.tryParse(_teamLaneCountController.text.trim());
    final timeout = int.tryParse(_teamTimeoutController.text.trim());
    final snapshot =
        int.tryParse(_monitorSnapshotIntervalController.text.trim());
    final queue = int.tryParse(_monitorQueueSizeController.text.trim());
    final tailnetPort =
        int.tryParse(_tailscaleListenPortController.text.trim());
    if (laneCount == null || laneCount <= 0) {
      setState(
          () => _error = 'Team agent lane count must be a positive integer.');
      return false;
    }
    if (timeout == null || timeout <= 0) {
      setState(() => _error = 'Team agent timeout must be a positive integer.');
      return false;
    }
    if (snapshot == null || snapshot < 0) {
      setState(() => _error =
          'Monitor snapshot interval must be zero or a positive integer.');
      return false;
    }
    if (queue == null || queue < 0) {
      setState(() =>
          _error = 'Monitor queue size must be zero or a positive integer.');
      return false;
    }
    if (tailnetPort == null || tailnetPort <= 0 || tailnetPort > 65535) {
      setState(() =>
          _error = 'Tailscale listen port must be an integer from 1 to 65535.');
      return false;
    }
    final current =
        widget.settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final body = WorkspaceSettingsBody(
      teamAgent: TeamAgentSettings(
        laneCount: laneCount,
        isolateWorkspace: _teamIsolateWorkspace,
        privacy: _teamPrivacy,
        timeoutSeconds: timeout,
        defaultProvider: _teamProviderController.text.trim(),
        defaultModel: _teamModelController.text.trim(),
        defaultBaseURL: _teamBaseUrlController.text.trim(),
        defaultResponsibility: _teamResponsibilityController.text.trim(),
        defaultComplexity: _teamComplexityController.text.trim(),
      ),
      monitor: MonitorSettingsView(
        enabled: _monitorEnabled,
        coordinatorURL: _monitorCoordinatorController.text.trim(),
        runtimeID: _monitorRuntimeIdController.text.trim(),
        name: _monitorNameController.text.trim(),
        labels: current.monitor.labels,
        snapshotIntervalMs: snapshot,
        queueSize: queue,
      ),
      tailscale: TailscaleSettingsView(
        enabled: _tailscaleEnabled,
        hostname: _tailscaleHostnameController.text.trim(),
        stateDir: _tailscaleStateDirController.text.trim(),
        clientID: _tailscaleClientIdController.text.trim(),
        ephemeral: _tailscaleEphemeral,
        tags: _splitSettingsList(_tailscaleTagsController.text),
        serveRuntimeAPI: _tailscaleServeRuntimeAPI,
        serveMonitor: _tailscaleServeMonitor,
        listenPort: tailnetPort,
        allowFunnel: _tailscaleAllowFunnel,
        adminAPI: TailscaleAdminSettingsView(
          enabled: _tailscaleAdminEnabled,
          tailnet: _tailscaleAdminTailnetController.text.trim(),
          oauthClientID: _tailscaleAdminOAuthClientIdController.text.trim(),
          scopes: _splitSettingsList(_tailscaleAdminScopesController.text),
        ),
      ),
      agentModelRouting: current.agentModelRouting,
      providers: current.providers,
      models: current.models,
      performance: current.performance,
    );
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      await widget
          .onSaveWorkspaceSettings(WorkspaceSettingsPatch(settings: body));
      return true;
    } catch (error) {
      if (mounted) {
        setState(() => _error = error.toString());
      }
      return false;
    } finally {
      if (mounted) {
        setState(() => _saving = false);
      }
    }
  }

  Future<void> _saveInlineStructuredSetting(
    VoidCallback apply, {
    VoidCallback? revert,
  }) async {
    if (_saving || _structuredSettingsDisabled) {
      return;
    }
    setState(() {
      apply();
      _inlineSaveState = _SettingsInlineSaveState.saving;
      _inlineSaveLabel = 'Saving…';
      _error = null;
    });
    final saved = await _saveStructuredSettings();
    if (!mounted) return;
    setState(() {
      if (saved) {
        _inlineSaveState = _SettingsInlineSaveState.saved;
        _inlineSaveLabel = 'Saved';
      } else {
        revert?.call();
        _inlineSaveState = _SettingsInlineSaveState.error;
        _inlineSaveLabel = 'Save failed';
      }
    });
  }

  Future<void> _saveProviderSettings(
    Map<String, dynamic> providers,
    Map<String, dynamic> models,
    Map<String, dynamic> agentModelRouting,
    ActiveRuntimeSettings activeRuntime,
  ) async {
    final current =
        widget.settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final body = WorkspaceSettingsBody(
      teamAgent: current.teamAgent,
      monitor: current.monitor,
      tailscale: current.tailscale,
      audioInference: current.audioInference,
      activeRuntime: activeRuntime,
      agentModelRouting: agentModelRouting,
      providers: providers,
      models: models,
      performance: current.performance,
    );
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      await widget
          .onSaveWorkspaceSettings(WorkspaceSettingsPatch(settings: body));
    } catch (error) {
      if (mounted) {
        setState(() => _error = error.toString());
      }
      rethrow;
    } finally {
      if (mounted) {
        setState(() => _saving = false);
      }
    }
  }

  String? _rawSettingsValidationError(String rawJson) {
    dynamic decoded;
    try {
      decoded = jsonDecode(rawJson);
    } catch (error) {
      return 'Settings JSON parse error: $error';
    }
    if (decoded is! Map) {
      return 'Settings JSON must be a JSON object.';
    }
    return null;
  }

  Future<RuntimeSettingsValidationResult?> _validateRawSettingsJSON({
    required bool showSuccess,
  }) async {
    final rawJson = _rawSettingsController.text;
    final localError = _rawSettingsValidationError(rawJson);
    if (localError != null) {
      setState(() {
        _rawValidationOK = false;
        _rawValidationMessage = localError;
        _error = localError;
      });
      return null;
    }
    setState(() {
      _saving = true;
      _error = null;
      _rawValidationMessage = 'Validating settings JSON…';
      _rawValidationOK = false;
    });
    try {
      final result = await widget.onValidateRawSettings(
        _settingsScope,
        rawJson,
      );
      if (!mounted) return result;
      setState(() {
        _rawValidationOK = result.ok;
        _rawValidationMessage = result.ok
            ? (showSuccess ? 'Settings JSON is valid.' : null)
            : result.summary;
        _error = result.ok ? null : result.summary;
      });
      return result;
    } catch (error) {
      if (mounted) {
        setState(() {
          _rawValidationOK = false;
          _rawValidationMessage = error.toString();
          _error = error.toString();
        });
      }
      return null;
    } finally {
      if (mounted) {
        setState(() {
          _saving = false;
        });
      }
    }
  }

  Future<void> _saveSettingsForm() async {
    final rawJson = _rawSettingsController.text;
    final validation = await _validateRawSettingsJSON(showSuccess: false);
    if (!mounted || validation == null || !validation.ok) {
      return;
    }
    dynamic decoded;
    try {
      decoded = jsonDecode(rawJson);
      if (decoded is! Map) {
        throw const FormatException('settings must be a JSON object');
      }
    } catch (error) {
      if (mounted) {
        setState(() {
          _error = error.toString();
          _rawValidationOK = false;
          _rawValidationMessage = error.toString();
        });
      }
      return;
    }
    setState(() {
      _saving = true;
      _error = null;
      _inlineSaveState = _SettingsInlineSaveState.saving;
      _inlineSaveLabel = 'Saving…';
    });
    try {
      final formatted = const JsonEncoder.withIndent('  ').convert(decoded);
      await widget.onSaveRawSettings(_settingsScope, '$formatted\n');
      if (mounted) {
        _disposeFieldControllers();
        setState(() {
          _settingsForm =
              _normalizeSettingsValue(decoded) as Map<String, dynamic>;
          _rawSettingsController.text = '$formatted\n';
          _rawValidationOK = true;
          _rawValidationMessage = 'Settings JSON is valid.';
          _inlineSaveState = _SettingsInlineSaveState.saved;
          _inlineSaveLabel = 'Saved';
        });
      }
      if (mounted && !widget.embedded) Navigator.of(context).pop();
    } catch (error) {
      if (mounted) {
        setState(() {
          _error = error.toString();
          _inlineSaveState = _SettingsInlineSaveState.error;
          _inlineSaveLabel = 'Save failed';
        });
      }
    } finally {
      if (mounted) {
        setState(() {
          _saving = false;
        });
      }
    }
  }

  Future<void> _reloadSettings() async {
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      final settings = await widget.onReload();
      if (!mounted) return;
      if (settings == null) {
        setState(() {
          _error = 'Settings reload failed.';
        });
        return;
      }
      setState(() {
        _replaceSettingsForm(settings);
      });
    } finally {
      if (mounted) {
        setState(() {
          _saving = false;
        });
      }
    }
  }

  Future<void> _refreshTailnetStatus() async {
    setState(() {
      _tailnetStatusLoading = true;
      _tailnetError = null;
    });
    try {
      final status = await widget.onFetchTailnetStatus();
      if (!mounted) return;
      setState(() {
        _tailnetStatus = status;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _tailnetError = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() => _tailnetStatusLoading = false);
      }
    }
  }

  Future<void> _refreshTailnetInventory() async {
    setState(() {
      _tailnetInventoryLoading = true;
      _tailnetError = null;
    });
    try {
      final devicesFuture = widget.onFetchTailnetDevices();
      final usersFuture = widget.onFetchTailnetUsers();
      final devices = await devicesFuture;
      final users = await usersFuture;
      if (!mounted) return;
      setState(() {
        _tailnetDevices = devices;
        _tailnetUsers = users;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _tailnetError = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() => _tailnetInventoryLoading = false);
      }
    }
  }

  Future<void> _refreshTailnetPolicyPreview() async {
    setState(() {
      _tailnetPolicyLoading = true;
      _tailnetError = null;
    });
    try {
      final preview = await widget.onFetchTailnetPolicyPreview();
      if (!mounted) return;
      setState(() {
        _tailnetPolicyPreview = preview;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _tailnetError = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() => _tailnetPolicyLoading = false);
      }
    }
  }

  Future<void> _refreshSessionPersistenceStatus() async {
    setState(() {
      _sessionPersistenceLoading = true;
      _sessionPersistenceError = null;
    });
    try {
      final status = await widget.onFetchSessionPersistence();
      if (!mounted) return;
      setState(() {
        _sessionPersistenceStatus = status;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _sessionPersistenceError = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() => _sessionPersistenceLoading = false);
      }
    }
  }

  Future<void> _runSessionPersistenceAction(String action) async {
    setState(() {
      _sessionPersistenceRunning = true;
      _sessionPersistenceError = null;
      _sessionPersistenceLastResult = null;
    });
    try {
      final result = await widget.onRunSessionPersistenceAction(action);
      if (!mounted) return;
      setState(() {
        _sessionPersistenceLastResult = result;
        _sessionPersistenceStatus = result.status;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _sessionPersistenceError = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() => _sessionPersistenceRunning = false);
      }
    }
  }

  Future<void> _showAddObjectFieldDialog(List<Object> objectPath) async {
    final result = await _showSettingsValueDialog(title: 'Add setting');
    if (result == null || !mounted) return;
    if (!_materializeForStructureEdit()) return;
    final object = _valueAtPath(objectPath);
    if (object is! Map<String, dynamic>) return;
    if (object.containsKey(result.key)) {
      setState(() {
        _error = '${result.key} already exists.';
      });
      return;
    }
    setState(() {
      object[result.key] = result.value;
      _error = null;
    });
  }

  Future<_SettingsAddedValue?> _showSettingsValueDialog({
    required String title,
  }) {
    final keyController = TextEditingController();
    final valueController = TextEditingController();
    var type = _SettingsValueType.string;
    var boolValue = false;
    return showDialog<_SettingsAddedValue>(
      context: context,
      builder: (context) => _SettingsDialogStyle(
        child: StatefulBuilder(
          builder: (context, setLocalState) {
            return _SettingsModalScaffold(
              title: title,
              subtitle: 'Create a key in the selected settings object.',
              icon: Icons.add_circle_outline,
              actions: [
                TextButton(
                  onPressed: () => Navigator.of(context).pop(),
                  style: _miniTextButtonStyle(),
                  child: const Text('Cancel'),
                ),
                FilledButton(
                  onPressed: () {
                    final key = keyController.text.trim();
                    if (key.isEmpty) return;
                    dynamic value;
                    switch (type) {
                      case _SettingsValueType.string:
                        value = valueController.text;
                        break;
                      case _SettingsValueType.number:
                        final raw = valueController.text.trim();
                        value = int.tryParse(raw) ?? double.tryParse(raw);
                        if (value == null) return;
                        break;
                      case _SettingsValueType.boolean:
                        value = boolValue;
                        break;
                      case _SettingsValueType.object:
                        value = <String, dynamic>{};
                        break;
                      case _SettingsValueType.list:
                        value = <dynamic>[];
                        break;
                    }
                    Navigator.of(context)
                        .pop(_SettingsAddedValue(key: key, value: value));
                  },
                  style: _miniButtonStyle(),
                  child: const Text('Add'),
                ),
              ],
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  TextField(
                    controller: keyController,
                    style: TextStyle(color: context.tcPalette.text),
                    decoration: InputDecoration(
                      labelText: 'Key',
                      labelStyle: TextStyle(color: context.tcPalette.muted),
                    ),
                  ),
                  const SizedBox(height: 12),
                  DropdownButtonFormField<_SettingsValueType>(
                    dropdownColor: context.tcPalette.surface,
                    initialValue: type,
                    decoration: InputDecoration(
                      labelText: 'Type',
                      labelStyle: TextStyle(color: context.tcPalette.muted),
                    ),
                    items: const [
                      DropdownMenuItem(
                          value: _SettingsValueType.string,
                          child: Text('Text')),
                      DropdownMenuItem(
                          value: _SettingsValueType.number,
                          child: Text('Number')),
                      DropdownMenuItem(
                          value: _SettingsValueType.boolean,
                          child: Text('Boolean')),
                      DropdownMenuItem(
                          value: _SettingsValueType.object,
                          child: Text('Object')),
                      DropdownMenuItem(
                          value: _SettingsValueType.list, child: Text('List')),
                    ],
                    onChanged: (value) {
                      if (value == null) return;
                      setLocalState(() {
                        type = value;
                      });
                    },
                  ),
                  const SizedBox(height: 12),
                  if (type == _SettingsValueType.boolean)
                    SwitchListTile(
                      value: boolValue,
                      activeThumbColor: Colors.white,
                      activeTrackColor: context.tcPalette.blue,
                      onChanged: (value) {
                        setLocalState(() {
                          boolValue = value;
                        });
                      },
                      title: Text('Enabled',
                          style: TextStyle(color: context.tcPalette.text)),
                    )
                  else if (type == _SettingsValueType.string ||
                      type == _SettingsValueType.number)
                    TextField(
                      controller: valueController,
                      keyboardType: type == _SettingsValueType.number
                          ? const TextInputType.numberWithOptions(
                              decimal: true, signed: false)
                          : TextInputType.text,
                      style: TextStyle(color: context.tcPalette.text),
                      decoration: InputDecoration(
                        labelText: 'Value',
                        labelStyle: TextStyle(color: context.tcPalette.muted),
                      ),
                    ),
                ],
              ),
            );
          },
        ),
      ),
    ).whenComplete(() {
      keyController.dispose();
      valueController.dispose();
    });
  }

  void _removeValue(List<Object> path) {
    if (!_materializeForStructureEdit()) return;
    final parent = _valueAtPath(path.sublist(0, path.length - 1));
    final last = path.last;
    setState(() {
      if (last is String && parent is Map<String, dynamic>) {
        parent.remove(last);
      } else if (last is int && parent is List && last < parent.length) {
        parent.removeAt(last);
      }
      _error = null;
    });
  }

  void _addListItem(List<Object> listPath) {
    if (!_materializeForStructureEdit()) return;
    final list = _valueAtPath(listPath);
    if (list is! List) return;
    setState(() {
      list.add(_defaultListItemValue(list));
      _error = null;
    });
  }

  dynamic _defaultListItemValue(List<dynamic> list) {
    if (list.isEmpty) return '';
    final first = list.first;
    if (first is bool) return false;
    if (first is int) return 0;
    if (first is double) return 0.0;
    if (first is Map<String, dynamic>) return <String, dynamic>{};
    if (first is List) return <dynamic>[];
    return '';
  }

  Widget _compactSwitch({
    Key? key,
    required bool value,
    required ValueChanged<bool>? onChanged,
  }) {
    return Transform.scale(
      scale: 0.76,
      child: Switch(
        key: key,
        value: value,
        materialTapTargetSize: MaterialTapTargetSize.shrinkWrap,
        activeThumbColor: Colors.white,
        activeTrackColor: context.tcPalette.blue,
        inactiveThumbColor: const Color(0xff8a8a8f),
        inactiveTrackColor: Colors.black.withValues(alpha: 0.18),
        onChanged: onChanged,
      ),
    );
  }

  ButtonStyle _miniButtonStyle() {
    return tcMiniFilledButtonStyle(context);
  }

  ButtonStyle _miniTextButtonStyle() {
    return tcMiniTextButtonStyle(context);
  }

  ButtonStyle _miniOutlinedButtonStyle() {
    return tcMiniOutlinedButtonStyle(context);
  }

  ButtonStyle _compactButtonStyle() {
    return tcCompactFilledButtonStyle(context);
  }

  ButtonStyle _compactIconButtonStyle() {
    return tcMiniIconButtonStyle(context);
  }

  @override
  Widget build(BuildContext context) {
    Widget buildStyledDialog(BuildContext context) {
      final palette = context.tcPalette;
      if (widget.embedded) {
        return DecoratedBox(
          decoration: BoxDecoration(color: palette.appBackground),
          child: _buildSettingsContent(),
        );
      }

      return Dialog(
        elevation: 0,
        backgroundColor: Colors.transparent,
        insetPadding: const EdgeInsets.symmetric(horizontal: 44, vertical: 30),
        child: ConstrainedBox(
          constraints: const BoxConstraints(
            maxWidth: 1180,
            maxHeight: 820,
            minWidth: 760,
            minHeight: 540,
          ),
          child: ClipRRect(
            borderRadius: BorderRadius.circular(12),
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: palette.surface,
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: palette.line),
                boxShadow: [
                  BoxShadow(
                    color: Colors.black.withValues(alpha: 0.18),
                    blurRadius: 36,
                    offset: const Offset(0, 18),
                  ),
                ],
              ),
              child: Stack(
                children: [
                  Column(
                    children: [
                      Expanded(child: _buildSettingsContent()),
                      _buildSettingsFooter(standalone: true),
                    ],
                  ),
                  Positioned(
                    top: 12,
                    right: 12,
                    child: _SettingsMiniButton(
                      tooltip: 'Close settings',
                      icon: Icons.close,
                      onPressed:
                          _saving ? null : () => Navigator.of(context).pop(),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      );
    }

    return TasteCodePaletteScope(
      palette: _settingsDialogPalette,
      child: Theme(
        data: tasteCodeTheme(_settingsDialogPalette),
        child: Builder(builder: buildStyledDialog),
      ),
    );
  }

  Widget _buildSettingsWorkspace() {
    final categories = _settingsCategoriesForCurrentDialog();
    if (!categories.contains(_selectedCategory)) {
      _selectedCategory = categories.first;
    }
    final palette = context.tcPalette;
    return LayoutBuilder(
      builder: (context, constraints) {
        final compact = constraints.maxWidth < 620;
        final nav = _buildSettingsNavigation(categories, compact: compact);
        final content = KeyedSubtree(
          key: const ValueKey('settings-category-content'),
          child: _buildSelectedSettingsCategory(),
        );
        if (compact) {
          return Container(
            color: palette.surface,
            padding: const EdgeInsets.fromLTRB(16, 14, 16, 12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                nav,
                const SizedBox(height: 12),
                Expanded(child: content),
              ],
            ),
          );
        }
        return DecoratedBox(
          decoration: BoxDecoration(color: palette.surface),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              SizedBox(width: 276, child: nav),
              Expanded(
                child: Container(
                  color: palette.surface,
                  padding: const EdgeInsets.fromLTRB(0, 54, 0, 28),
                  child: Align(
                    alignment: Alignment.topCenter,
                    child: ConstrainedBox(
                      constraints: const BoxConstraints(maxWidth: 660),
                      child: content,
                    ),
                  ),
                ),
              ),
            ],
          ),
        );
      },
    );
  }

  List<_SettingsCategory> _settingsCategoriesForCurrentDialog() {
    if (widget.initialSection == _SettingsDialogSection.tailscale) {
      return const [_SettingsCategory.remoteAccess];
    }
    return const [
      _SettingsCategory.profile,
      _SettingsCategory.notifications,
      _SettingsCategory.security,
      _SettingsCategory.agents,
      _SettingsCategory.audio,
      _SettingsCategory.runtime,
      _SettingsCategory.remoteAccess,
      _SettingsCategory.advanced,
    ];
  }

  Widget _buildSettingsNavigation(
    List<_SettingsCategory> categories, {
    required bool compact,
  }) {
    if (compact) {
      return SingleChildScrollView(
        key: const ValueKey('settings-category-nav'),
        scrollDirection: Axis.horizontal,
        child: Row(
          children: [
            for (final category in categories) ...[
              _SettingsCategoryButton(
                category: category,
                selected: category == _selectedCategory,
                compact: true,
                onTap: () => setState(() => _selectedCategory = category),
              ),
              const SizedBox(width: 6),
            ],
          ],
        ),
      );
    }
    final palette = context.tcPalette;
    return Container(
      key: const ValueKey('settings-category-nav'),
      color: palette.sidebarBackground,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 12, 12, 12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (!widget.embedded) ...[
                  const Row(
                    children: [
                      _SettingsWindowDot(color: Color(0xffff5f57)),
                      SizedBox(width: 7),
                      _SettingsWindowDot(color: Color(0xffffbd2e)),
                      SizedBox(width: 7),
                      _SettingsWindowDot(color: Color(0xff28c840)),
                    ],
                  ),
                  const SizedBox(height: 18),
                ],
                InkWell(
                  borderRadius: BorderRadius.circular(6),
                  onTap: widget.embedded || _saving
                      ? null
                      : () => Navigator.of(context).pop(),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(vertical: 4),
                    child: Row(
                      children: [
                        Icon(Icons.arrow_back,
                            color: palette.text.withValues(alpha: 0.68),
                            size: 15),
                        const SizedBox(width: 8),
                        Text(
                          widget.embedded ? 'Settings' : 'Back to app',
                          style: TextStyle(
                            color: palette.text.withValues(alpha: 0.72),
                            fontSize: 12,
                            fontWeight: FontWeight.w400,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
                const SizedBox(height: 10),
                Container(
                  height: 28,
                  decoration: BoxDecoration(
                    color: palette.surface,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(
                      color: palette.line,
                    ),
                  ),
                  padding: const EdgeInsets.symmetric(horizontal: 9),
                  child: Row(
                    children: [
                      Icon(Icons.search,
                          color: palette.text.withValues(alpha: 0.52),
                          size: 15),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          'Search settings...',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: palette.text.withValues(alpha: 0.52),
                            fontSize: 12,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
          Expanded(
            child: ListView(
              primary: false,
              padding: const EdgeInsets.fromLTRB(14, 0, 14, 16),
              children: [
                for (final group in _settingsCategoryGroups(categories)) ...[
                  Padding(
                    padding: const EdgeInsets.fromLTRB(2, 12, 0, 6),
                    child: Text(
                      group.label,
                      style: TextStyle(
                        color: palette.text.withValues(alpha: 0.45),
                        fontSize: 11,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ),
                  for (final category in group.categories)
                    _SettingsCategoryButton(
                      category: category,
                      selected: category == _selectedCategory,
                      compact: false,
                      onTap: () => setState(() => _selectedCategory = category),
                    ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildProfileSettings() {
    final path = _settingsPath;
    return ListView(
      primary: false,
      children: [
        _OnboardingStatusCard(
          status: widget.onboardingStatus,
          loading: widget.onboardingLoading,
          error: widget.onboardingError,
          onRefresh: widget.onRefreshOnboarding,
          onOpenProviderSetup: widget.onOpenProviderSetup,
        ),
        const SizedBox(height: 8),
        if (widget.onSignOut != null) ...[
          Container(
            margin: const EdgeInsets.only(bottom: 12),
            padding: const EdgeInsets.all(14),
            decoration: BoxDecoration(
              color: context.tcPalette.elevatedPanel,
              borderRadius: BorderRadius.circular(8),
              border: Border.all(color: context.tcPalette.line),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(Icons.account_circle_outlined,
                        color: context.tcPalette.text, size: 20),
                    const SizedBox(width: 8),
                    Text(
                      'Account',
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontWeight: FontWeight.w600,
                        fontSize: 14,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                SizedBox(
                  width: double.infinity,
                  child: OutlinedButton.icon(
                    onPressed: widget.onSignOut,
                    icon: const Icon(Icons.logout, size: 18),
                    label: const Text('Sign out'),
                    style: OutlinedButton.styleFrom(
                      foregroundColor: tcRed,
                      side: BorderSide(color: tcRed.withValues(alpha: 0.5)),
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
        _SettingsControlCard(
          icon: Icons.folder_open_outlined,
          title: 'Settings scope',
          subtitle: 'Save changes to user or project config.',
          trailing: DropdownButton<String>(
            value: _settingsScope,
            dropdownColor: context.tcPalette.elevatedPanel,
            underline: const SizedBox.shrink(),
            items: const [
              DropdownMenuItem(value: _settingsScopeUser, child: Text('User')),
              DropdownMenuItem(
                  value: _settingsScopeProject, child: Text('Project')),
            ],
            onChanged: _saving
                ? null
                : (value) {
                    if (value == null) return;
                    setState(() {
                      _settingsScope = value;
                      _syncRawSettingsControllerFromForm();
                      _rawValidationMessage = null;
                      _rawValidationOK = false;
                      _error = null;
                    });
                  },
          ),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced profile settings',
          subtitle: 'Scope and path details',
          children: [
            Text(
              'Raw scope and path details',
              style: TextStyle(
                color: context.tcPalette.text,
                fontWeight: FontWeight.w700,
              ),
            ),
            const SizedBox(height: 8),
            _settingsInfoRow('Settings scope', _settingsScope),
            const SizedBox(height: 6),
            _settingsInfoRow(
              'Settings path',
              path.trim().isEmpty ? 'Default' : path,
            ),
            const SizedBox(height: 6),
            _settingsInfoRow('Permission', widget.permissionMode),
          ],
        ),
      ],
    );
  }

  Widget _buildNotificationSettings() {
    return ListView(
      primary: false,
      children: [
        _SettingsControlCard(
          icon: Icons.visibility_outlined,
          title: 'Provider controls',
          subtitle: 'Show model picker in composer.',
          trailing: _compactSwitch(
            key: const ValueKey('settings-inline-toggle-show-provider-model'),
            value: _showProviderAndModel,
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    setState(() {
                      _showProviderAndModel = value;
                      _inlineSaveState = _SettingsInlineSaveState.saved;
                      _inlineSaveLabel = 'Saved';
                    });
                    widget.onShowProviderAndModelChanged(value);
                  },
          ),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced notification settings',
          subtitle: 'Lower-level display preferences',
          children: [
            Text(
              'No additional notification settings are currently exposed.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
            ),
          ],
        ),
      ],
    );
  }

  Widget _buildSecuritySettings() {
    final secretMap = widget.settings?.workspace.secrets ??
        const <String, SettingsSecretState>{};
    final configuredSecrets =
        secretMap.values.where((secret) => secret.configured).length;
    return ListView(
      primary: false,
      children: [
        _SettingsControlCard(
          icon: Icons.verified_user_outlined,
          title: 'Permission mode',
          subtitle: permissionModeLabel(widget.permissionMode),
          trailing: Icon(Icons.lock_outline,
              color: context.tcPalette.muted, size: 18),
        ),
        _SettingsControlCard(
          icon: Icons.cloud_outlined,
          title: 'Cloud use',
          subtitle: 'Team agents default to $_teamPrivacy.',
          trailing: Icon(Icons.policy_outlined,
              color: context.tcPalette.muted, size: 18),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced security settings',
          subtitle: 'Secrets and raw permission fields',
          children: [
            Text(
              'Secrets are never displayed directly. Use provider and remote-access advanced sections to edit secret-backed configuration.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
            ),
            const SizedBox(height: 8),
            _settingsInfoRow('Secrets', '$configuredSecrets configured'),
            const SizedBox(height: 6),
            _settingsInfoRow('Raw permission mode', widget.permissionMode),
          ],
        ),
      ],
    );
  }

  bool get _structuredSettingsDisabled =>
      (widget.settings?.parseError.trim() ?? '').isNotEmpty;

  Widget _buildAgentsSettings() {
    return ListView(
      primary: false,
      children: [
        _SettingsControlCard(
          icon: Icons.workspaces_outline,
          title: 'Isolate workspace',
          subtitle: 'Use separate worktrees.',
          trailing: _compactSwitch(
            value: _teamIsolateWorkspace,
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    final previous = _teamIsolateWorkspace;
                    unawaited(_saveInlineStructuredSetting(
                      () => _teamIsolateWorkspace = value,
                      revert: () => _teamIsolateWorkspace = previous,
                    ));
                  },
          ),
        ),
        _SettingsControlCard(
          icon: Icons.privacy_tip_outlined,
          title: 'Agent privacy',
          subtitle: 'Default routing.',
          trailing: DropdownButton<String>(
            value: _teamPrivacy,
            dropdownColor: context.tcPalette.elevatedPanel,
            underline: const SizedBox.shrink(),
            items: const [
              DropdownMenuItem(value: 'local_only', child: Text('Local only')),
              DropdownMenuItem(
                  value: 'allow_cloud', child: Text('Allow cloud')),
              DropdownMenuItem(
                value: 'cloud_preferred',
                child: Text('Cloud preferred'),
              ),
            ],
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    if (value == null) return;
                    final previous = _teamPrivacy;
                    unawaited(_saveInlineStructuredSetting(
                      () => _teamPrivacy = value,
                      revert: () => _teamPrivacy = previous,
                    ));
                  },
          ),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced agent settings',
          subtitle:
              'Lane count, timeout, provider, model, and routing defaults',
          hasError: (_error ?? '').contains('Team agent'),
          children: [
            _settingsTextField('Lane count', _teamLaneCountController,
                keyboardType: TextInputType.number),
            _settingsTextField('Timeout seconds', _teamTimeoutController,
                keyboardType: TextInputType.number),
            _settingsTextField('Default Provider', _teamProviderController),
            _settingsTextField('Default Model', _teamModelController),
            _settingsTextField('Default Base URL', _teamBaseUrlController),
            _settingsTextField(
                'Default Responsibility', _teamResponsibilityController),
            _settingsTextField('Default Complexity', _teamComplexityController),
            const SizedBox(height: 8),
            Align(
              alignment: Alignment.centerLeft,
              child: FilledButton.icon(
                onPressed: _saving || _structuredSettingsDisabled
                    ? null
                    : _saveStructuredSettings,
                style: _compactButtonStyle(),
                icon: const Icon(Icons.save_outlined, size: 14),
                label: Text(_saving ? 'Saving…' : 'Apply'),
              ),
            ),
          ],
        ),
      ],
    );
  }

  Widget _buildProvidersSettings() {
    final settings = widget.settings;
    final workspace =
        settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final secretMap =
        settings?.workspace.secrets ?? const <String, SettingsSecretState>{};
    final providers = workspace.providers;
    final enabled = providers.values
        .whereType<Map>()
        .where((provider) => provider['enabled'] == true)
        .length;
    return ListView(
      primary: false,
      children: [
        _SettingsControlCard(
          icon: Icons.hub_outlined,
          title: 'Provider summary',
          subtitle: '$enabled of ${providers.length} providers enabled.',
          trailing: const Icon(Icons.info_outline, size: 18),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced provider settings',
          subtitle: 'Provider, model, API-key, and priority configuration',
          children: [
            KeyedSubtree(
              key: const ValueKey('settings-providers-panel'),
              child: _ProviderSettingsPanel(
                settings: workspace,
                secrets: secretMap,
                saving: _saving,
                disabled: _structuredSettingsDisabled,
                onSave: _saveProviderSettings,
                onFetchModels: widget.onFetchProviderModelsForConfig,
              ),
            ),
          ],
        ),
      ],
    );
  }

  Widget _buildAudioSettings() {
    return ListView(
      primary: false,
      children: [
        _SettingsControlCard(
          icon: Icons.graphic_eq_outlined,
          title: 'Audio inference',
          subtitle: _audioInferenceEnabled
              ? 'Local audio features on.'
              : 'Local audio features off.',
          trailing: _compactSwitch(
            key: const ValueKey(
                'settings-inline-toggle-audio-inference-enabled'),
            value: _audioInferenceEnabled,
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    final previous = _audioInferenceEnabled;
                    unawaited(_saveInlineStructuredSetting(
                      () => _audioInferenceEnabled = value,
                      revert: () => _audioInferenceEnabled = previous,
                    ));
                  },
          ),
        ),
        _SettingsControlCard(
          icon: Icons.record_voice_over_outlined,
          title: 'Speak turn activity summaries',
          subtitle: 'Speak turn summaries.',
          trailing: _compactSwitch(
            key: const ValueKey(
              'settings-inline-toggle-speak-aloud-turn-activity-summary',
            ),
            value: _audioSpeakAloudTurnActivitySummary,
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    final previous = _audioSpeakAloudTurnActivitySummary;
                    unawaited(_saveInlineStructuredSetting(
                      () => _audioSpeakAloudTurnActivitySummary = value,
                      revert: () =>
                          _audioSpeakAloudTurnActivitySummary = previous,
                    ));
                  },
          ),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced audio settings',
          subtitle: 'JSON keys saved under audioInference',
          children: [
            _settingsInfoRow(
              'audioInference.enabled',
              _audioInferenceEnabled ? 'true' : 'false',
            ),
            const SizedBox(height: 6),
            _settingsInfoRow(
              'audioInference.speakAloudTurnActivitySummary',
              _audioSpeakAloudTurnActivitySummary ? 'true' : 'false',
            ),
          ],
        ),
      ],
    );
  }

  Widget _buildRuntimeSettings() {
    final secretMap = widget.settings?.workspace.secrets ??
        const <String, SettingsSecretState>{};
    final monitorSecrets = secretMap.entries
        .where((entry) => entry.key.startsWith('monitor.'))
        .toList();
    return ListView(
      primary: false,
      children: [
        _SettingsControlCard(
          icon: Icons.monitor_heart_outlined,
          title: 'Monitor',
          subtitle: 'Send monitor snapshots.',
          trailing: _compactSwitch(
            value: _monitorEnabled,
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    final previous = _monitorEnabled;
                    unawaited(_saveInlineStructuredSetting(
                      () => _monitorEnabled = value,
                      revert: () => _monitorEnabled = previous,
                    ));
                  },
          ),
        ),
        _SettingsControlCard(
          icon: Icons.storage_outlined,
          title: 'Session status',
          subtitle: _sessionPersistenceStatus?.backend ?? 'Not loaded',
          trailing: IconButton(
            style: _compactIconButtonStyle(),
            tooltip: 'Refresh session status',
            onPressed: _sessionPersistenceLoading
                ? null
                : _refreshSessionPersistenceStatus,
            icon: const Icon(Icons.refresh, size: 18),
          ),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced runtime settings',
          subtitle: 'Monitor internals and session migration tools',
          hasError: (_error ?? '').contains('Monitor') ||
              (_sessionPersistenceError ?? '').isNotEmpty,
          children: [
            _settingsTextField(
                'Coordinator URL', _monitorCoordinatorController),
            _settingsTextField('Runtime ID', _monitorRuntimeIdController),
            _settingsTextField('Runtime name', _monitorNameController),
            _settingsTextField(
                'Snapshot interval ms', _monitorSnapshotIntervalController,
                keyboardType: TextInputType.number),
            _settingsTextField('Queue size', _monitorQueueSizeController,
                keyboardType: TextInputType.number),
            if (monitorSecrets.isNotEmpty) ...[
              const SizedBox(height: 8),
              for (final entry in monitorSecrets) _settingsSecretRow(entry),
            ],
            const SizedBox(height: 8),
            _buildStructuredSaveButton(),
            const SizedBox(height: 12),
            _buildSessionPersistenceSettingsSection(),
          ],
        ),
      ],
    );
  }

  Widget _buildRemoteAccessSettings() {
    final secretMap = widget.settings?.workspace.secrets ??
        const <String, SettingsSecretState>{};
    final tailscaleSecrets = secretMap.entries
        .where((entry) => entry.key.startsWith('tailscale.'))
        .toList();
    return ListView(
      primary: false,
      children: [
        _SettingsControlCard(
          icon: Icons.vpn_lock_outlined,
          title: 'Tailscale access',
          subtitle: _tailscaleEnabled
              ? 'Private tailnet access on.'
              : 'Private tailnet access off.',
          trailing: _compactSwitch(
            value: _tailscaleEnabled,
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    final previous = _tailscaleEnabled;
                    unawaited(_saveInlineStructuredSetting(
                      () => _tailscaleEnabled = value,
                      revert: () => _tailscaleEnabled = previous,
                    ));
                  },
          ),
        ),
        _buildTailscaleOverviewCard(
          structuredDisabled: _structuredSettingsDisabled,
          secrets: tailscaleSecrets,
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced remote access settings',
          subtitle: 'Hostname, tags, admin API, inventory, and policy preview',
          hasError: (_tailnetError ?? '').isNotEmpty ||
              (_error ?? '').contains('Tailscale'),
          children: [
            _buildTailnetStatusPanel(
                structuredDisabled: _structuredSettingsDisabled),
            const SizedBox(height: 12),
            _buildTailnetInventoryPanel(
                structuredDisabled: _structuredSettingsDisabled),
            const SizedBox(height: 12),
            _buildTailnetPolicyPanel(
                structuredDisabled: _structuredSettingsDisabled),
            const SizedBox(height: 12),
            _buildTailscaleAdvancedSettingsSection(
              secrets: tailscaleSecrets,
              structuredDisabled: _structuredSettingsDisabled,
            ),
          ],
        ),
      ],
    );
  }

  Widget _buildAdvancedSettings() {
    final validationMessage = _rawValidationMessage?.trim() ?? '';
    return ListView(
      primary: false,
      children: [
        const _SettingsControlCard(
          icon: Icons.warning_amber_outlined,
          title: 'Raw settings editor',
          subtitle:
              'Edit the complete JSON document. TasteCode validates before saving.',
          trailing: Icon(Icons.data_object_outlined, size: 18),
        ),
        _SettingsSection(
          title: 'Raw JSON',
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (_settingsPath.trim().isNotEmpty) ...[
                _settingsInfoRow('Target', _settingsPath),
                const SizedBox(height: 10),
              ],
              Container(
                decoration: BoxDecoration(
                  color: context.tcPalette.conversationBackground,
                  borderRadius: BorderRadius.circular(8),
                  border: Border.all(color: context.tcPalette.line),
                ),
                child: TextField(
                  key: const ValueKey('advanced-settings-raw-json-editor'),
                  controller: _rawSettingsController,
                  enabled: !_saving,
                  minLines: 16,
                  maxLines: 28,
                  keyboardType: TextInputType.multiline,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 12,
                    height: 1.35,
                    fontFamily: 'monospace',
                  ),
                  decoration: InputDecoration(
                    border: InputBorder.none,
                    contentPadding: const EdgeInsets.all(12),
                    hintText: '{\n  "permissionMode": "default"\n}',
                    hintStyle: TextStyle(color: context.tcPalette.muted),
                  ),
                  onChanged: (_) {
                    if (_rawValidationMessage != null || _error != null) {
                      setState(() {
                        _rawValidationMessage = null;
                        _rawValidationOK = false;
                        _error = null;
                      });
                    }
                  },
                ),
              ),
              const SizedBox(height: 10),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  FilledButton.icon(
                    key: const ValueKey('advanced-settings-save-raw-json'),
                    onPressed: _saving ? null : _saveSettingsForm,
                    icon: Icon(
                        _saving ? Icons.hourglass_empty : Icons.save_outlined,
                        size: 14),
                    label: Text(_saving ? 'Saving…' : 'Validate & save'),
                    style: _miniButtonStyle(),
                  ),
                  OutlinedButton.icon(
                    key: const ValueKey('advanced-settings-validate-raw-json'),
                    onPressed: _saving
                        ? null
                        : () => _validateRawSettingsJSON(showSuccess: true),
                    icon: const Icon(Icons.fact_check_outlined, size: 14),
                    label: const Text('Validate'),
                    style: _miniOutlinedButtonStyle(),
                  ),
                  TextButton.icon(
                    onPressed: _saving
                        ? null
                        : () {
                            setState(() {
                              _syncRawSettingsControllerFromForm();
                              _rawValidationMessage = null;
                              _rawValidationOK = false;
                              _error = null;
                            });
                          },
                    icon: const Icon(Icons.restore_page_outlined, size: 14),
                    label: const Text('Reset editor'),
                    style: _miniTextButtonStyle(),
                  ),
                ],
              ),
              if (validationMessage.isNotEmpty) ...[
                const SizedBox(height: 10),
                _SettingsInlineMessage(
                  icon: _rawValidationOK
                      ? Icons.check_circle_outline
                      : Icons.error_outline,
                  text: validationMessage,
                  color: _rawValidationOK ? tcGreen : tcRed,
                  copyable: !_rawValidationOK,
                ),
              ],
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildStructuredSaveButton() {
    return Align(
      alignment: Alignment.centerRight,
      child: FilledButton(
        onPressed: _saving || _structuredSettingsDisabled
            ? null
            : _saveStructuredSettings,
        style: _miniButtonStyle(),
        child: Text(_saving ? 'Saving…' : 'Save'),
      ),
    );
  }

  Widget _buildCategorySummary(_SettingsCategory category) {
    final settings = widget.settings;
    final workspace = settings?.workspace.settings;
    final tailnet = workspace?.tailscale;
    final teamAgent = workspace?.teamAgent;
    final monitor = workspace?.monitor;
    final providers = workspace?.providers ?? const <String, dynamic>{};
    final rawKeyCount = _settingsForm.length;
    switch (category) {
      case _SettingsCategory.profile:
        return _SettingsSummaryGrid(children: [
          _SettingsSummaryTile(
            icon: Icons.account_tree_outlined,
            label: 'Scope',
            value: _settingsScope == _settingsScopeUser ? 'User' : 'Project',
          ),
          _SettingsSummaryTile(
            icon: Icons.folder_outlined,
            label: 'Path',
            value: _settingsPath.trim().isEmpty ? 'Not set' : _settingsPath,
          ),
          _SettingsSummaryTile(
            icon: Icons.lock_outline,
            label: 'Permission',
            value: widget.permissionMode,
          ),
        ]);
      case _SettingsCategory.notifications:
        return const _SettingsSummaryGrid(children: [
          _SettingsSummaryTile(
            icon: Icons.notifications_none_outlined,
            label: 'Updates',
            value: 'On',
          ),
          _SettingsSummaryTile(
            icon: Icons.mark_unread_chat_alt_outlined,
            label: 'Chat badges',
            value: 'On',
          ),
        ]);
      case _SettingsCategory.security:
        return _SettingsSummaryGrid(children: [
          _SettingsSummaryTile(
            icon: Icons.verified_user_outlined,
            label: 'Trust',
            value: permissionModeLabel(widget.permissionMode),
          ),
          _SettingsSummaryTile(
            icon: Icons.vpn_lock_outlined,
            label: 'Tailnet',
            value: tailnet?.enabled == true ? 'Enabled' : 'Disabled',
          ),
        ]);
      case _SettingsCategory.agents:
        return _SettingsSummaryGrid(children: [
          _SettingsSummaryTile(
            icon: Icons.groups_2_outlined,
            label: 'Lanes',
            value: '${teamAgent?.laneCount ?? 1}',
          ),
          _SettingsSummaryTile(
            icon: Icons.cloud_outlined,
            label: 'Privacy',
            value: teamAgent?.privacy ?? 'allow_cloud',
          ),
        ]);
      case _SettingsCategory.providers:
        return _SettingsSummaryGrid(children: [
          _SettingsSummaryTile(
            icon: Icons.hub_outlined,
            label: 'Providers',
            value: '${providers.length}',
          ),
          _SettingsSummaryTile(
            icon: Icons.visibility_outlined,
            label: 'Composer model',
            value: _showProviderAndModel ? 'Shown' : 'Hidden',
          ),
        ]);
      case _SettingsCategory.audio:
        return _SettingsSummaryGrid(children: [
          _SettingsSummaryTile(
            icon: Icons.record_voice_over_outlined,
            label: 'Inference',
            value: _audioInferenceEnabled ? 'Enabled' : 'Disabled',
          ),
          _SettingsSummaryTile(
            icon: Icons.volume_up_outlined,
            label: 'Speak summaries',
            value: _audioSpeakAloudTurnActivitySummary ? 'On' : 'Off',
          ),
        ]);
      case _SettingsCategory.runtime:
        return _SettingsSummaryGrid(children: [
          _SettingsSummaryTile(
            icon: Icons.monitor_heart_outlined,
            label: 'Monitor status',
            value: monitor?.enabled == true ? 'Enabled' : 'Disabled',
          ),
          _SettingsSummaryTile(
            icon: Icons.storage_outlined,
            label: 'Persistence',
            value: _sessionPersistenceStatus?.backend ?? 'Not loaded',
          ),
        ]);
      case _SettingsCategory.remoteAccess:
        return _SettingsSummaryGrid(children: [
          _SettingsSummaryTile(
            icon: Icons.vpn_lock_outlined,
            label: 'Tailscale',
            value: tailnet?.enabled == true ? 'Enabled' : 'Disabled',
          ),
          _SettingsSummaryTile(
            icon: Icons.dns_outlined,
            label: 'Hostname',
            value: (tailnet?.hostname.trim().isNotEmpty ?? false)
                ? tailnet!.hostname
                : 'Not set',
          ),
        ]);
      case _SettingsCategory.advanced:
        return _SettingsSummaryGrid(children: [
          _SettingsSummaryTile(
            icon: Icons.data_object_outlined,
            label: 'Top-level keys',
            value: '$rawKeyCount',
          ),
          _SettingsSummaryTile(
            icon: Icons.account_tree_outlined,
            label: 'Editing scope',
            value: _settingsScope == _settingsScopeUser ? 'User' : 'Project',
          ),
        ]);
    }
  }

  Widget _buildSelectedSettingsCategory() {
    Widget body;
    switch (_selectedCategory) {
      case _SettingsCategory.profile:
        body = _buildProfileSettings();
        break;
      case _SettingsCategory.notifications:
        body = _buildNotificationSettings();
        break;
      case _SettingsCategory.security:
        body = _buildSecuritySettings();
        break;
      case _SettingsCategory.agents:
        body = _buildAgentsSettings();
        break;
      case _SettingsCategory.providers:
        body = _buildProvidersSettings();
        break;
      case _SettingsCategory.audio:
        body = _buildAudioSettings();
        break;
      case _SettingsCategory.runtime:
        body = _buildRuntimeSettings();
        break;
      case _SettingsCategory.remoteAccess:
        body = _buildRemoteAccessSettings();
        break;
      case _SettingsCategory.advanced:
        body = _buildAdvancedSettings();
        break;
    }
    final parseError = widget.settings?.parseError.trim() ?? '';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _SettingsCategoryHero(
          category: _selectedCategory,
          statusText: _inlineSaveState != _SettingsInlineSaveState.idle
              ? _inlineSaveLabel
              : null,
          statusState: _inlineSaveState,
        ),
        const SizedBox(height: 8),
        _buildCategorySummary(_selectedCategory),
        const SizedBox(height: 8),
        if (parseError.isNotEmpty) ...[
          _SettingsInlineMessage(
            icon: Icons.error_outline,
            text: 'Settings JSON parse error: $parseError',
            color: tcRed,
          ),
          const SizedBox(height: 12),
        ],
        Expanded(child: body),
        if (_error != null) ...[
          const SizedBox(height: 8),
          _SettingsInlineMessage(
            icon: Icons.error_outline,
            text: _error!,
            color: tcRed,
          ),
        ],
      ],
    );
  }

  Widget _buildSettingsContent() {
    return _buildSettingsWorkspace();
  }

  Widget _buildSettingsFooter({required bool standalone}) {
    final palette = context.tcPalette;
    return Container(
      decoration: BoxDecoration(
        color: palette.surface,
        border: Border(
          top: BorderSide(color: palette.line),
        ),
      ),
      padding: const EdgeInsets.fromLTRB(18, 12, 18, 12),
      child: Row(
        children: [
          _SettingsInlineSaveBadge(
            label: _inlineSaveLabel,
            state: _inlineSaveState,
          ),
          const SizedBox(width: 10),
          const Spacer(),
          TextButton.icon(
            onPressed: _saving ? null : _reloadSettings,
            icon: const Icon(Icons.refresh, size: 14),
            label: const Text('Reload'),
            style: _miniTextButtonStyle(),
          ),
          const SizedBox(width: 8),
          OutlinedButton(
            onPressed: _saving ? null : () => Navigator.of(context).pop(),
            style: _miniOutlinedButtonStyle(),
            child: const Text('Cancel'),
          ),
          const SizedBox(width: 8),
          FilledButton.icon(
            onPressed: _saving ? null : _saveSettingsForm,
            icon: _saving
                ? const SizedBox(
                    width: 12,
                    height: 12,
                    child: CircularProgressIndicator(strokeWidth: 1.5),
                  )
                : const Icon(Icons.check, size: 14),
            label: Text(_saving ? 'Saving…' : 'Save'),
            style: _miniButtonStyle(),
          ),
        ],
      ),
    );
  }

  Widget _buildSessionPersistenceSettingsSection() {
    final status = _sessionPersistenceStatus;
    final busy = _sessionPersistenceLoading || _sessionPersistenceRunning;
    final error = _sessionPersistenceError?.trim() ?? '';
    final last = _sessionPersistenceLastResult;
    return _SettingsSection(
      title: 'Session persistence',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.storage_outlined,
                  color: context.tcPalette.text, size: 18),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  status == null
                      ? 'Status not loaded'
                      : 'Backend: ${status.backend}',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              if (busy)
                const SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(strokeWidth: 2),
                ),
            ],
          ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              _SettingsMetaPill(
                label: 'JSONL ${status?.jsonlSessions ?? 0}',
              ),
              _SettingsMetaPill(
                label: 'SQLite ${status?.sqliteSessions ?? 0}',
              ),
              _SettingsMetaPill(
                label: status?.postgresConfigured == true
                    ? 'Postgres env set'
                    : 'Postgres env missing',
              ),
            ],
          ),
          if ((status?.sqlitePath.trim() ?? '').isNotEmpty) ...[
            const SizedBox(height: 10),
            _settingsInfoRow('SQLite', status!.sqlitePath),
          ],
          if ((status?.workspaceRoot.trim() ?? '').isNotEmpty) ...[
            const SizedBox(height: 6),
            _settingsInfoRow('Workspace', status!.workspaceRoot),
          ],
          if (last != null) ...[
            const SizedBox(height: 10),
            _SettingsInlineMessage(
              icon: Icons.check_circle_outline,
              text:
                  '${last.imported} imported, ${last.skipped} skipped (${last.from} -> ${last.to}).',
              color: tcGreen,
            ),
          ],
          if (error.isNotEmpty) ...[
            const SizedBox(height: 10),
            _SettingsInlineMessage(
              icon: Icons.error_outline,
              text: error,
              color: tcRed,
            ),
          ] else if (status?.hasError == true) ...[
            const SizedBox(height: 10),
            _SettingsInlineMessage(
              icon: Icons.error_outline,
              text: firstNonEmpty([
                status!.activeError,
                status.jsonlError,
                status.sqliteError,
              ]),
              color: tcRed,
            ),
          ],
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              OutlinedButton.icon(
                onPressed: busy ? null : _refreshSessionPersistenceStatus,
                icon: Icon(
                  _sessionPersistenceLoading
                      ? Icons.hourglass_empty
                      : Icons.refresh,
                  size: 14,
                ),
                label: const Text('Refresh'),
                style: _miniOutlinedButtonStyle(),
              ),
              FilledButton.icon(
                onPressed: busy
                    ? null
                    : () => _runSessionPersistenceAction(
                          sessionPersistenceActionMigrateJSONLToSQLite,
                        ),
                icon: const Icon(Icons.move_to_inbox_outlined, size: 14),
                label: const Text('Migrate to SQLite'),
                style: _miniButtonStyle(),
              ),
              OutlinedButton.icon(
                onPressed: busy
                    ? null
                    : () => _runSessionPersistenceAction(
                          sessionPersistenceActionRestoreSQLiteToJSONL,
                        ),
                icon: const Icon(Icons.restore_page_outlined, size: 14),
                label: const Text('Restore JSONL'),
                style: _miniOutlinedButtonStyle(),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _settingsInfoRow(String label, String value) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SizedBox(
          width: 76,
          child: Text(
            label,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
          ),
        ),
        Expanded(
          child: Text(
            value,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
                color: context.tcPalette.text, fontSize: 11, height: 1.25),
          ),
        ),
      ],
    );
  }

  Widget _buildTailscaleOverviewCard({
    required bool structuredDisabled,
    required List<MapEntry<String, SettingsSecretState>> secrets,
  }) {
    final status = _tailnetStatus;
    final state =
        status?.state ?? (_tailscaleEnabled ? 'not loaded' : 'disabled');
    final color = _tailnetStatusColor(state);
    final configuredSecrets =
        secrets.where((entry) => entry.value.configured).length;
    final remoteUrl = status?.remoteUrl.trim() ?? '';
    final hostname = status?.hostname.trim().isNotEmpty == true
        ? status!.hostname.trim()
        : _tailscaleHostnameController.text.trim();
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey.withValues(alpha: 0.82),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.vpn_lock_outlined, color: color, size: 18),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  _tailscaleEnabled
                      ? 'Tailnet runtime access'
                      : 'Tailscale is off',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              _SettingsMetaPill(label: state),
            ],
          ),
          const SizedBox(height: 8),
          Text(
            _tailscaleEnabled
                ? 'Private runtime access uses the configured tailnet tags and requires an app restart after settings changes.'
                : 'Enable Tailscale below when this workspace should be reachable from your private tailnet.',
            style: TextStyle(
                color: context.tcPalette.muted, fontSize: 12, height: 1.25),
          ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              _SettingsMetaPill(
                  label: _tailscaleServeRuntimeAPI ? 'Runtime API' : 'API off'),
              _SettingsMetaPill(
                  label: _tailscaleEphemeral ? 'Ephemeral' : 'Persistent'),
              if (_tailscaleAllowFunnel)
                const _SettingsMetaPill(label: 'Funnel'),
              _SettingsMetaPill(
                  label: _tailscaleAdminEnabled ? 'Admin API' : 'Admin off'),
              if (configuredSecrets > 0)
                _SettingsMetaPill(label: '$configuredSecrets secrets'),
            ],
          ),
          if (hostname.isNotEmpty || remoteUrl.isNotEmpty) ...[
            const SizedBox(height: 10),
            if (hostname.isNotEmpty) _tailnetInfoRow('Hostname', hostname),
            if (remoteUrl.isNotEmpty) _tailnetInfoRow('Runtime URL', remoteUrl),
          ],
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              OutlinedButton.icon(
                onPressed: _tailnetStatusLoading || structuredDisabled
                    ? null
                    : _refreshTailnetStatus,
                icon: Icon(
                  _tailnetStatusLoading ? Icons.hourglass_empty : Icons.refresh,
                  size: 14,
                ),
                label: const Text('Refresh Status'),
                style: _miniOutlinedButtonStyle(),
              ),
              OutlinedButton.icon(
                onPressed: structuredDisabled ||
                        _tailnetInventoryLoading ||
                        !_tailscaleAdminEnabled
                    ? null
                    : _refreshTailnetInventory,
                icon: Icon(
                  _tailnetInventoryLoading
                      ? Icons.hourglass_empty
                      : Icons.devices_other_outlined,
                  size: 14,
                ),
                label: const Text('Inventory'),
                style: _miniOutlinedButtonStyle(),
              ),
              OutlinedButton.icon(
                onPressed: structuredDisabled ||
                        _tailnetPolicyLoading ||
                        !_tailscaleAdminEnabled
                    ? null
                    : _refreshTailnetPolicyPreview,
                icon: Icon(
                  _tailnetPolicyLoading
                      ? Icons.hourglass_empty
                      : Icons.policy_outlined,
                  size: 14,
                ),
                label: const Text('Policy'),
                style: _miniOutlinedButtonStyle(),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _buildTailscaleAdvancedSettingsSection({
    required List<MapEntry<String, SettingsSecretState>> secrets,
    required bool structuredDisabled,
  }) {
    return Theme(
      data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
      child: Container(
        decoration: BoxDecoration(
          color: context.tcPalette.softGrey.withValues(alpha: 0.82),
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: context.tcPalette.line),
        ),
        child: ExpansionTile(
          initiallyExpanded: !_tailscaleEnabled,
          tilePadding: const EdgeInsets.symmetric(horizontal: 10),
          childrenPadding: const EdgeInsets.fromLTRB(10, 0, 10, 10),
          iconColor: context.tcPalette.muted,
          collapsedIconColor: context.tcPalette.muted,
          title: Text(
            'Configuration',
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 13,
              fontWeight: tcAppFontWeight,
            ),
          ),
          subtitle: Text(
            'Settings, admin API, and secret status',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
          ),
          children: [
            Text(
              'Changes apply after restarting the runtime/app. Secrets are shown only as configured/not configured.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
            ),
            const SizedBox(height: 10),
            _buildTailscaleSettingsForm(
              secrets: secrets,
              includeRuntimePanels: false,
            ),
            Align(
              alignment: Alignment.centerLeft,
              child: FilledButton.icon(
                onPressed: _saving || structuredDisabled
                    ? null
                    : _saveStructuredSettings,
                style: _compactButtonStyle(),
                icon: const Icon(Icons.save_outlined, size: 14),
                label: Text(_saving ? 'Saving…' : 'Save'),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildTailscaleSettingsForm({
    required List<MapEntry<String, SettingsSecretState>> secrets,
    bool includeRuntimePanels = true,
    bool structuredDisabled = false,
  }) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SwitchListTile(
          title:
              Text('Enabled', style: TextStyle(color: context.tcPalette.text)),
          value: _tailscaleEnabled,
          activeThumbColor: Colors.white,
          activeTrackColor: context.tcPalette.blue,
          onChanged: _saving
              ? null
              : (value) => setState(() {
                    _tailscaleEnabled = value;
                  }),
        ),
        _settingsTextField('Hostname', _tailscaleHostnameController),
        _settingsTextField('State directory', _tailscaleStateDirController),
        _settingsTextField(
            'Runtime OAuth client ID', _tailscaleClientIdController),
        _settingsTextField('Tags', _tailscaleTagsController),
        _settingsTextField('Listen port', _tailscaleListenPortController,
            keyboardType: TextInputType.number),
        SwitchListTile(
          title: Text('Ephemeral node',
              style: TextStyle(color: context.tcPalette.text)),
          value: _tailscaleEphemeral,
          activeThumbColor: Colors.white,
          activeTrackColor: context.tcPalette.blue,
          onChanged: _saving
              ? null
              : (value) => setState(() {
                    _tailscaleEphemeral = value;
                  }),
        ),
        SwitchListTile(
          title: Text('Serve runtime API',
              style: TextStyle(color: context.tcPalette.text)),
          value: _tailscaleServeRuntimeAPI,
          activeThumbColor: Colors.white,
          activeTrackColor: context.tcPalette.blue,
          onChanged: _saving
              ? null
              : (value) => setState(() {
                    _tailscaleServeRuntimeAPI = value;
                  }),
        ),
        SwitchListTile(
          title: Text('Serve monitor',
              style: TextStyle(color: context.tcPalette.text)),
          value: _tailscaleServeMonitor,
          activeThumbColor: Colors.white,
          activeTrackColor: context.tcPalette.blue,
          onChanged: _saving
              ? null
              : (value) => setState(() {
                    _tailscaleServeMonitor = value;
                  }),
        ),
        SwitchListTile(
          title: Text('Public Funnel',
              style: TextStyle(color: context.tcPalette.text)),
          value: _tailscaleAllowFunnel,
          activeThumbColor: Colors.white,
          activeTrackColor: context.tcPalette.blue,
          onChanged: _saving
              ? null
              : (value) => setState(() {
                    _tailscaleAllowFunnel = value;
                  }),
        ),
        Divider(height: 20, color: context.tcPalette.line),
        SwitchListTile(
          title: Text('Admin API',
              style: TextStyle(color: context.tcPalette.text)),
          value: _tailscaleAdminEnabled,
          activeThumbColor: Colors.white,
          activeTrackColor: context.tcPalette.blue,
          onChanged: _saving
              ? null
              : (value) => setState(() {
                    _tailscaleAdminEnabled = value;
                  }),
        ),
        _settingsTextField('Tailnet', _tailscaleAdminTailnetController),
        _settingsTextField(
            'Admin OAuth client ID', _tailscaleAdminOAuthClientIdController),
        _settingsTextField('Admin scopes', _tailscaleAdminScopesController),
        if (secrets.isNotEmpty) ...[
          const SizedBox(height: 6),
          for (final entry in secrets) _settingsSecretRow(entry),
        ],
        if (includeRuntimePanels) ...[
          const SizedBox(height: 12),
          _buildTailnetStatusPanel(structuredDisabled: structuredDisabled),
          const SizedBox(height: 12),
          _buildTailnetInventoryPanel(structuredDisabled: structuredDisabled),
          const SizedBox(height: 12),
          _buildTailnetPolicyPanel(structuredDisabled: structuredDisabled),
        ],
      ],
    );
  }

  Widget _settingsSecretRow(MapEntry<String, SettingsSecretState> entry) {
    final configured = entry.value.configured;
    final source = entry.value.source.trim();
    return Padding(
      padding: const EdgeInsets.only(bottom: 4),
      child: Row(
        children: [
          Icon(
            configured
                ? Icons.check_circle_outline
                : Icons.radio_button_unchecked,
            size: 14,
            color:
                configured ? context.tcPalette.green : context.tcPalette.muted,
          ),
          const SizedBox(width: 7),
          Expanded(
            child: Text(
              '${entry.key}: ${configured ? 'Configured' : 'Not configured'}${source.isEmpty ? '' : ' via $source'}',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildTailnetStatusPanel({required bool structuredDisabled}) {
    final status = _tailnetStatus;
    final state = status?.state ?? 'not loaded';
    final color = _tailnetStatusColor(state);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Icon(Icons.vpn_lock_outlined, color: color, size: 16),
            const SizedBox(width: 7),
            Expanded(
              child: Text(
                'Remote Access',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
            _SettingsMiniButton(
              tooltip: 'Refresh remote access status',
              icon:
                  _tailnetStatusLoading ? Icons.hourglass_empty : Icons.refresh,
              onPressed: _tailnetStatusLoading || structuredDisabled
                  ? null
                  : _refreshTailnetStatus,
            ),
          ],
        ),
        const SizedBox(height: 8),
        _tailnetInfoRow('State', state, valueColor: color),
        if (status != null) ...[
          _tailnetInfoRow('Hostname', status.hostname),
          _tailnetInfoRow('IPv4', status.tailscaleIPv4),
          _tailnetInfoRow('IPv6', status.tailscaleIPv6),
          _tailnetInfoRow('Runtime URL', status.remoteUrl),
          _tailnetInfoRow('Funnel URL', status.funnelUrl),
          _tailnetInfoRow('Funnel', status.allowFunnel ? 'enabled' : ''),
          _tailnetInfoRow('Auth URL', status.authUrl),
          _tailnetInfoRow('Auth mode', status.authMode),
          if (status.lastError.trim().isNotEmpty)
            _tailnetInfoRow('Last error', status.lastError, valueColor: tcRed),
        ],
        if (_tailnetError != null) ...[
          const SizedBox(height: 6),
          _SettingsInlineMessage(
            icon: Icons.error_outline,
            text: _tailnetError!,
            color: tcRed,
          ),
        ],
      ],
    );
  }

  Widget _buildTailnetInventoryPanel({required bool structuredDisabled}) {
    final disabled = structuredDisabled ||
        _tailnetInventoryLoading ||
        !_tailscaleAdminEnabled;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Icon(Icons.devices_other_outlined,
                color: context.tcPalette.muted, size: 16),
            const SizedBox(width: 7),
            Expanded(
              child: Text(
                'Devices and Users',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
            _SettingsMiniButton(
              tooltip: 'Refresh devices and users',
              icon: _tailnetInventoryLoading
                  ? Icons.hourglass_empty
                  : Icons.refresh,
              onPressed: disabled ? null : _refreshTailnetInventory,
            ),
          ],
        ),
        const SizedBox(height: 8),
        if (!_tailscaleAdminEnabled)
          Text(
            'Admin API: disabled',
            style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
          )
        else if (_tailnetDevices.isEmpty && _tailnetUsers.isEmpty)
          Text(
            'No inventory loaded',
            style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
          )
        else ...[
          if (_tailnetDevices.isNotEmpty) ...[
            Text('Devices',
                style:
                    TextStyle(color: context.tcPalette.muted, fontSize: 10.5)),
            const SizedBox(height: 5),
            for (final device in _tailnetDevices.take(5))
              _tailnetInfoRow(
                device.hostname.isEmpty ? device.name : device.hostname,
                [
                  if (device.user.isNotEmpty) device.user,
                  if (device.addresses.isNotEmpty) device.addresses.first,
                  if (device.tags.isNotEmpty) device.tags.join(' '),
                ].join('  '),
              ),
          ],
          if (_tailnetUsers.isNotEmpty) ...[
            const SizedBox(height: 8),
            Text('Users',
                style:
                    TextStyle(color: context.tcPalette.muted, fontSize: 10.5)),
            const SizedBox(height: 5),
            for (final user in _tailnetUsers.take(5))
              _tailnetInfoRow(
                user.displayName.isEmpty ? user.loginName : user.displayName,
                [
                  if (user.loginName.isNotEmpty) user.loginName,
                  if (user.role.isNotEmpty) user.role,
                  '${user.deviceCount} devices',
                ].join('  '),
              ),
          ],
        ],
      ],
    );
  }

  Widget _buildTailnetPolicyPanel({required bool structuredDisabled}) {
    final disabled =
        structuredDisabled || _tailnetPolicyLoading || !_tailscaleAdminEnabled;
    final preview = _tailnetPolicyPreview;
    final parseError = preview?.policyParseError.trim() ?? '';
    final missingTags = preview?.missingTags ?? const <String>[];
    final tagOwnershipChecks =
        preview?.tagOwnershipChecks ?? const <TailnetPolicyTagOwnershipCheck>[];
    final missingGroups = preview?.missingReferencedGroups ?? const <String>[];
    final accessChecks =
        preview?.accessChecks ?? const <TailnetPolicyAccessCheck>[];
    final labelTagMappings =
        preview?.labelTagMappings ?? const <TailnetPolicyLabelTagMapping>[];
    final proposedPatch = preview?.proposedPatch;
    final unexpectedDevices =
        preview?.devicesWithUnexpectedTags ?? const <TailnetDeviceTagPreview>[];
    final hasIssues = parseError.isNotEmpty ||
        missingTags.isNotEmpty ||
        tagOwnershipChecks.any((check) => !check.explicitlyAssignable) ||
        missingGroups.isNotEmpty ||
        accessChecks.any((check) => !check.allowed) ||
        labelTagMappings.any((mapping) => !mapping.assignable) ||
        unexpectedDevices.isNotEmpty;
    final iconColor = preview == null
        ? context.tcPalette.muted
        : parseError.isNotEmpty
            ? context.tcPalette.red
            : hasIssues
                ? context.tcPalette.yellow
                : context.tcPalette.green;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Icon(Icons.policy_outlined, color: iconColor, size: 16),
            const SizedBox(width: 7),
            Expanded(
              child: Text(
                'Policy Preview',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
            _SettingsMiniButton(
              tooltip: 'Refresh policy preview',
              icon:
                  _tailnetPolicyLoading ? Icons.hourglass_empty : Icons.refresh,
              onPressed: disabled ? null : _refreshTailnetPolicyPreview,
            ),
          ],
        ),
        const SizedBox(height: 8),
        if (!_tailscaleAdminEnabled)
          Text(
            'Admin API: disabled',
            style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
          )
        else if (preview == null)
          Text(
            'No policy preview loaded',
            style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
          )
        else ...[
          _tailnetInfoRow('Policy ETag', preview.policyETag),
          _tailnetInfoRow('Required tags', preview.requiredTags.join(' ')),
          _tailnetInfoRow('Declared tags', preview.declaredTags.join(' ')),
          _tailnetInfoRow('Declared groups', preview.declaredGroups.join(' ')),
          if (parseError.isNotEmpty) ...[
            const SizedBox(height: 4),
            _SettingsInlineMessage(
              icon: Icons.error_outline,
              text: parseError,
              color: tcRed,
            ),
          ] else if (!hasIssues) ...[
            const SizedBox(height: 4),
            const _SettingsInlineMessage(
              icon: Icons.check_circle_outline,
              text: 'Policy tags match runtime settings',
              color: tcGreen,
            ),
          ],
          if (missingTags.isNotEmpty)
            _tailnetInfoRow('Missing tags', missingTags.join(' '),
                valueColor: tcYellow),
          if (tagOwnershipChecks.isNotEmpty) ...[
            const SizedBox(height: 8),
            Text('Tag ownership',
                style:
                    TextStyle(color: context.tcPalette.muted, fontSize: 10.5)),
            const SizedBox(height: 5),
            for (final check in tagOwnershipChecks.take(5))
              _tailnetInfoRow(
                check.tag,
                _tailnetTagOwnershipValue(check),
                valueColor: check.explicitlyAssignable ? tcGreen : tcYellow,
              ),
          ],
          if (missingGroups.isNotEmpty)
            _tailnetInfoRow('Missing groups', missingGroups.join(' '),
                valueColor: tcYellow),
          if (accessChecks.isNotEmpty) ...[
            const SizedBox(height: 8),
            Text('Access checks',
                style:
                    TextStyle(color: context.tcPalette.muted, fontSize: 10.5)),
            const SizedBox(height: 5),
            for (final check in accessChecks.take(5))
              _tailnetInfoRow(
                check.name,
                _tailnetAccessCheckValue(check),
                valueColor: check.allowed ? tcGreen : tcYellow,
              ),
          ],
          if (labelTagMappings.isNotEmpty) ...[
            const SizedBox(height: 8),
            Text('Label tag mapping',
                style:
                    TextStyle(color: context.tcPalette.muted, fontSize: 10.5)),
            const SizedBox(height: 5),
            for (final mapping in labelTagMappings.take(5))
              _tailnetInfoRow(
                '${mapping.labelKey}:${mapping.labelValue}',
                _tailnetLabelTagMappingValue(mapping),
                valueColor: mapping.assignable ? tcGreen : tcYellow,
              ),
          ],
          if (proposedPatch != null) ...[
            const SizedBox(height: 8),
            Text('Patch proposal',
                style:
                    TextStyle(color: context.tcPalette.muted, fontSize: 10.5)),
            const SizedBox(height: 5),
            for (final update in proposedPatch.tagOwnerUpdates.take(4))
              _tailnetInfoRow(
                update.tag,
                'owners ${update.owners.join(' ')}',
                valueColor: tcYellow,
              ),
            for (final rule in proposedPatch.accessRules.take(4))
              _tailnetInfoRow(
                'ACL',
                [
                  rule.action,
                  'src ${rule.source.join(' ')}',
                  'dst ${rule.destination.join(' ')}',
                ].join('  '),
                valueColor: tcYellow,
              ),
            for (final group in proposedPatch.missingGroups.take(4))
              _tailnetInfoRow('Group', group, valueColor: tcYellow),
            for (final note in proposedPatch.notes.take(2))
              _SettingsInlineMessage(
                icon: Icons.info_outline,
                text: note,
                color: context.tcPalette.muted,
              ),
            if (proposedPatch.hujsonSnippet.trim().isNotEmpty) ...[
              const SizedBox(height: 6),
              SelectableText(
                proposedPatch.hujsonSnippet,
                maxLines: 8,
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontFamily: 'monospace',
                  fontSize: 11,
                  height: 1.25,
                ),
              ),
            ],
          ],
          if (unexpectedDevices.isNotEmpty) ...[
            const SizedBox(height: 8),
            Text('Unexpected device tags',
                style:
                    TextStyle(color: context.tcPalette.muted, fontSize: 10.5)),
            const SizedBox(height: 5),
            for (final device in unexpectedDevices.take(5))
              _tailnetInfoRow(
                device.hostname.isEmpty ? device.name : device.hostname,
                device.unexpectedTags.join(' '),
                valueColor: tcYellow,
              ),
          ],
        ],
      ],
    );
  }

  String _tailnetTagOwnershipValue(TailnetPolicyTagOwnershipCheck check) {
    if (!check.declared) {
      return 'Missing tag owner entry';
    }
    if (check.selfOwned) {
      return 'Self-owned';
    }
    if (check.ownedByConfiguredTag) {
      return 'Owned by configured tag';
    }
    final owners = check.owners.join(' ');
    return [
      'Exact tag-set match required',
      if (owners.isNotEmpty) owners,
    ].join(' ');
  }

  String _tailnetAccessCheckValue(TailnetPolicyAccessCheck check) {
    final target = [
      check.destinationTag,
      if (check.port > 0) '${check.port}',
    ].join(':');
    if (!check.allowed) {
      return 'Missing $target';
    }
    final matchedBy = check.matchedBy.trim();
    final sources = check.matchedSources.join(' ');
    return [
      'Allowed',
      if (matchedBy.isNotEmpty) 'by $matchedBy',
      target,
      if (sources.isNotEmpty) sources,
    ].join(' ');
  }

  String _tailnetLabelTagMappingValue(TailnetPolicyLabelTagMapping mapping) {
    if (mapping.assignable) {
      return 'Assignable ${mapping.tag}';
    }
    if (!mapping.declared) {
      return 'Missing ${mapping.tag}';
    }
    return 'Not assignable ${mapping.tag}';
  }

  Widget _tailnetInfoRow(String label, String value, {Color? valueColor}) {
    final display = value.trim().isEmpty ? '—' : value.trim();
    return Padding(
      padding: const EdgeInsets.only(bottom: 5),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 96,
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: SelectableText(
              display,
              maxLines: 2,
              style: TextStyle(
                color: valueColor ?? tcText,
                fontSize: 12,
                height: 1.25,
              ),
            ),
          ),
        ],
      ),
    );
  }

  Color _tailnetStatusColor(String state) {
    switch (state.trim().toLowerCase()) {
      case 'online':
        return tcGreen;
      case 'starting':
      case 'connecting':
      case 'waiting_for_auth':
        return tcYellow;
      case 'failed':
        return tcRed;
      case 'disabled':
        return tcMuted;
      default:
        return tcMuted;
    }
  }

  Widget _settingsTextField(
    String label,
    TextEditingController controller, {
    TextInputType? keyboardType,
  }) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: TextField(
        controller: controller,
        keyboardType: keyboardType,
        style: TextStyle(color: context.tcPalette.text, fontSize: 12),
        decoration: InputDecoration(
          labelText: label,
          labelStyle: TextStyle(color: context.tcPalette.muted),
          isDense: true,
          filled: true,
          fillColor: context.tcPalette.conversationBackground,
          enabledBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: BorderSide(color: context.tcPalette.line),
          ),
          focusedBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: BorderSide(color: context.tcPalette.blue),
          ),
        ),
        onChanged: (_) => setState(() {}),
      ),
    );
  }

  Widget _buildSettingsValue(
    String label,
    dynamic value,
    List<Object> path, {
    required int depth,
    required bool removable,
  }) {
    if (value is Map<String, dynamic>) {
      return _buildSettingsObject(label, value, path,
          depth: depth, removable: removable);
    }
    if (value is List) {
      return _buildSettingsList(label, value, path,
          depth: depth, removable: removable);
    }
    if (value is bool) {
      return _buildBoolSetting(label, value, path, removable: removable);
    }
    if (_settingsPathLabel(path) == 'permissionMode') {
      return _buildPermissionModeSetting(
        label,
        value?.toString() ?? '',
        path,
        removable: removable,
      );
    }
    return _buildTextSetting(label, value, path, removable: removable);
  }

  Widget _buildSettingsObject(
    String label,
    Map<String, dynamic> object,
    List<Object> path, {
    required int depth,
    required bool removable,
  }) {
    return Container(
      margin: EdgeInsets.only(bottom: depth == 0 ? 10 : 6),
      decoration: BoxDecoration(
        color: depth == 0
            ? context.tcPalette.softGrey.withValues(alpha: 0.78)
            : context.tcPalette.softGrey.withValues(alpha: 0.46),
        border: Border.all(color: context.tcPalette.line),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Theme(
        data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
        child: ExpansionTile(
          initiallyExpanded: depth < 1,
          tilePadding: const EdgeInsets.symmetric(horizontal: 12),
          childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 10),
          iconColor: context.tcPalette.muted,
          collapsedIconColor: context.tcPalette.muted,
          title: Row(
            children: [
              Expanded(
                child: Text(
                  _settingsFieldTitle(label),
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              _SettingsMetaPill(label: '${object.length} fields'),
              if (removable)
                IconButton(
                  tooltip: 'Remove ${_settingsPathLabel(path)}',
                  onPressed: () => _removeValue(path),
                  icon: Icon(Icons.close,
                      size: 15, color: context.tcPalette.muted),
                  style: _compactIconButtonStyle(),
                ),
            ],
          ),
          children: [
            if (object.isEmpty)
              Align(
                alignment: Alignment.centerLeft,
                child: Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: Text('No settings yet.',
                      style: TextStyle(
                          color: context.tcPalette.muted, fontSize: 12)),
                ),
              ),
            for (final entry in object.entries)
              _buildSettingsValue(
                entry.key,
                entry.value,
                [...path, entry.key],
                depth: depth + 1,
                removable: true,
              ),
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton.icon(
                onPressed:
                    _saving ? null : () => _showAddObjectFieldDialog(path),
                icon: const Icon(Icons.add, size: 14),
                label: const Text('Add field'),
                style: _miniTextButtonStyle(),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildSettingsList(
    String label,
    List<dynamic> list,
    List<Object> path, {
    required int depth,
    required bool removable,
  }) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.fromLTRB(12, 9, 12, 9),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey
            .withValues(alpha: depth == 0 ? 0.78 : 0.46),
        border: Border.all(color: context.tcPalette.line),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  _settingsFieldTitle(label),
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              _SettingsMetaPill(label: '${list.length} items'),
              if (removable)
                IconButton(
                  tooltip: 'Remove ${_settingsPathLabel(path)}',
                  onPressed: () => _removeValue(path),
                  icon: Icon(Icons.close,
                      size: 15, color: context.tcPalette.muted),
                ),
            ],
          ),
          if (list.isEmpty)
            Padding(
              padding: const EdgeInsets.only(bottom: 6),
              child: Text('No items.',
                  style: TextStyle(color: context.tcPalette.muted)),
            ),
          for (var index = 0; index < list.length; index++)
            Padding(
              padding: const EdgeInsets.only(bottom: 7),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  SizedBox(
                    width: 28,
                    child: Padding(
                      padding: const EdgeInsets.only(top: 12),
                      child: Text(
                        '${index + 1}',
                        style: TextStyle(
                            color: context.tcPalette.muted, fontSize: 11),
                      ),
                    ),
                  ),
                  Expanded(
                    child: _buildSettingsValue(
                      'item',
                      list[index],
                      [...path, index],
                      depth: depth + 1,
                      removable: false,
                    ),
                  ),
                  IconButton(
                    tooltip: 'Remove item',
                    onPressed: () => _removeValue([...path, index]),
                    icon: Icon(Icons.close,
                        color: context.tcPalette.muted, size: 15),
                  ),
                ],
              ),
            ),
          TextButton.icon(
            onPressed: _saving ? null : () => _addListItem(path),
            icon: const Icon(Icons.add, size: 14),
            label: const Text('Add item'),
            style: _miniTextButtonStyle(),
          ),
        ],
      ),
    );
  }

  Widget _buildTextSetting(
    String label,
    dynamic value,
    List<Object> path, {
    required bool removable,
  }) {
    final isNumber = value is num;
    return _SettingsFormTextField(
      label: _settingsFieldTitle(label),
      controller: _controllerFor(path, value),
      keyboardType: isNumber
          ? const TextInputType.numberWithOptions(decimal: true, signed: false)
          : TextInputType.text,
      meta: isNumber ? 'number' : 'text',
      removable: removable,
      onRemove: () => _removeValue(path),
    );
  }

  Widget _buildPermissionModeSetting(
    String label,
    String value,
    List<Object> path, {
    required bool removable,
  }) {
    final normalized = normalizePermissionMode(value);
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey.withValues(alpha: 0.62),
        border: Border.all(color: context.tcPalette.line),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Row(
        children: [
          Expanded(
            flex: 2,
            child: Text(
              _settingsFieldTitle(label),
              style: TextStyle(color: context.tcPalette.text, fontSize: 12),
            ),
          ),
          Expanded(
            flex: 3,
            child: DropdownButtonFormField<String>(
              dropdownColor: context.tcPalette.surface,
              initialValue: permissionModeOptions.contains(normalized)
                  ? normalized
                  : tcPermissionModeDangerFullAccess,
              decoration: const InputDecoration(
                isDense: true,
                border: InputBorder.none,
              ),
              items: [
                for (final option in permissionModeOptions)
                  DropdownMenuItem(
                    value: option,
                    child: Text(permissionModeLabel(option),
                        style: TextStyle(color: context.tcPalette.text)),
                  ),
              ],
              onChanged: (next) {
                if (next == null) return;
                setState(() {
                  _setValueAtPath(path, next);
                });
              },
            ),
          ),
          if (removable)
            IconButton(
              tooltip: 'Remove ${_settingsPathLabel(path)}',
              onPressed: () => _removeValue(path),
              icon: Icon(Icons.close, color: context.tcPalette.muted, size: 15),
            ),
        ],
      ),
    );
  }

  Widget _buildBoolSetting(
    String label,
    bool value,
    List<Object> path, {
    required bool removable,
  }) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey.withValues(alpha: 0.62),
        border: Border.all(color: context.tcPalette.line),
        borderRadius: BorderRadius.circular(8),
      ),
      child: SwitchListTile(
        dense: true,
        value: value,
        activeThumbColor: Colors.white,
        activeTrackColor: context.tcPalette.blue,
        onChanged: (next) {
          setState(() {
            _setValueAtPath(path, next);
          });
        },
        title: Text(
          _settingsFieldTitle(label),
          style: TextStyle(color: context.tcPalette.text, fontSize: 12),
        ),
        subtitle: Text(
          _settingsPathLabel(path),
          style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
        ),
        secondary: removable
            ? IconButton(
                tooltip: 'Remove ${_settingsPathLabel(path)}',
                onPressed: () => _removeValue(path),
                icon:
                    Icon(Icons.close, color: context.tcPalette.muted, size: 15),
              )
            : null,
      ),
    );
  }
}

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
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey.withValues(alpha: 0.62),
        border: Border.all(color: context.tcPalette.line),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Row(
        children: [
          Expanded(
            flex: 2,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(label,
                    style:
                        TextStyle(color: context.tcPalette.text, fontSize: 13)),
                Text(meta,
                    style: TextStyle(
                        color: context.tcPalette.muted, fontSize: 10)),
              ],
            ),
          ),
          Expanded(
            flex: 3,
            child: TextField(
              controller: controller,
              keyboardType: keyboardType,
              style: TextStyle(color: context.tcPalette.text, fontSize: 12),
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
              icon: Icon(Icons.close, color: context.tcPalette.muted, size: 15),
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
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Icon(icon, size: 14, color: color),
        const SizedBox(width: 7),
        Expanded(
          child: SelectableText(
            text,
            style: TextStyle(color: color, fontSize: 11, height: 1.3),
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
                child: Icon(Icons.copy, size: 13, color: color),
              ),
            ),
          ),
        ],
      ],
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
        color: context.tcPalette.softGrey,
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Text(
        label,
        style: TextStyle(color: context.tcPalette.muted, fontSize: 9.5),
      ),
    );
  }
}

const _settingsScopeUser = 'user';
const _settingsScopeProject = 'project';

enum _SettingsValueType { string, number, boolean, object, list }

class _SettingsAddedValue {
  const _SettingsAddedValue({required this.key, required this.value});

  final String key;
  final dynamic value;
}

Map<String, dynamic> _settingsMapFromSettings(
  RuntimeSettings? settings,
  String permissionMode, {
  String scope = _settingsScopeProject,
}) {
  final raw = scope == _settingsScopeUser
      ? settings?.userRawJson.trim() ?? ''
      : (settings?.projectRawJson.trim().isNotEmpty == true
          ? settings!.projectRawJson.trim()
          : settings?.rawJson.trim() ?? '');
  if (raw.isNotEmpty) {
    try {
      final decoded = jsonDecode(raw);
      final normalized = _normalizeSettingsValue(decoded);
      if (normalized is Map<String, dynamic>) {
        return normalized;
      }
    } catch (_) {
      // Fall back to structured fields below when older runtimes send invalid raw data.
    }
  }
  return <String, dynamic>{
    'permissionMode': normalizePermissionMode(permissionMode),
  };
}

dynamic _normalizeSettingsValue(dynamic value) {
  if (value is Map) {
    return <String, dynamic>{
      for (final entry in value.entries)
        entry.key.toString(): _normalizeSettingsValue(entry.value),
    };
  }
  if (value is List) {
    return [for (final item in value) _normalizeSettingsValue(item)];
  }
  return value;
}

List<String> _splitSettingsList(String raw) {
  return raw
      .split(RegExp(r'[\s,]+'))
      .map((value) => value.trim())
      .where((value) => value.isNotEmpty)
      .toList();
}

String _settingsControllerKey(List<Object> path) => jsonEncode(path);

String _settingsPathLabel(List<Object> path) {
  final parts = <String>[];
  for (final segment in path) {
    if (segment is int) {
      if (parts.isEmpty) {
        parts.add('[$segment]');
      } else {
        parts[parts.length - 1] = '${parts.last}[$segment]';
      }
    } else {
      parts.add(segment.toString());
    }
  }
  return parts.join('.');
}

String _settingsFieldTitle(String key) {
  final spaced = key
      .replaceAll('_', ' ')
      .replaceAllMapped(RegExp(r'([a-z0-9])([A-Z])'),
          (match) => '${match.group(1)} ${match.group(2)}')
      .trim();
  if (spaced.isEmpty) return key;
  return spaced[0].toUpperCase() + spaced.substring(1);
}
