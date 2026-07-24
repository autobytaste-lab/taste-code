// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _SettingsDialogLayout on _SettingsDialogState {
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
        inactiveThumbColor: const Color(0xff5c5f6b),
        inactiveTrackColor: const Color(0xff2a2d36),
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
            color: palette.appBackground,
            padding: const EdgeInsets.fromLTRB(16, 14, 16, 12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                nav,
                const SizedBox(height: 12),
                Expanded(
                  child: DecoratedBox(
                    decoration: BoxDecoration(
                      color: palette.surface,
                      borderRadius: BorderRadius.circular(10),
                      border: Border.all(
                        color: palette.lineSubtle.withValues(alpha: 0.65),
                        width: 0.5,
                      ),
                    ),
                    child: Padding(
                      padding: const EdgeInsets.fromLTRB(14, 16, 14, 14),
                      child: content,
                    ),
                  ),
                ),
              ],
            ),
          );
        }
        return DecoratedBox(
          decoration: BoxDecoration(
            color: palette.appBackground,
            border: Border.all(
              color: palette.lineSubtle.withValues(alpha: 0.72),
              width: 0.5,
            ),
          ),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              SizedBox(width: 260, child: nav),
              Expanded(
                child: Container(
                  color: palette.surface,
                  padding: const EdgeInsets.fromLTRB(28, 34, 28, 28),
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
    const clientCategories = [
      _SettingsCategory.profile,
      _SettingsCategory.notifications,
      _SettingsCategory.audio,
    ];
    if (!widget.showTechnicalSettings) {
      return clientCategories;
    }
    return const [
      _SettingsCategory.profile,
      _SettingsCategory.notifications,
      _SettingsCategory.security,
      _SettingsCategory.googleWorkspace,
      _SettingsCategory.agents,
      _SettingsCategory.audio,
      _SettingsCategory.runtime,
      _SettingsCategory.remoteAccess,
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
                onTap: () =>
                    _setSettingsState(() => _selectedCategory = category),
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
      decoration: BoxDecoration(
        color: palette.sidebarBackground,
        border: Border(
          right: BorderSide(
            color: palette.lineSubtle.withValues(alpha: 0.72),
            width: 0.5,
          ),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 12, 12, 14),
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
                    color: palette.appBackground.withValues(alpha: 0.72),
                    borderRadius: BorderRadius.circular(7),
                    border: Border.all(
                      color: palette.lineSubtle.withValues(alpha: 0.82),
                      width: 0.5,
                    ),
                  ),
                  padding: const EdgeInsets.symmetric(horizontal: 8),
                  child: Row(
                    children: [
                      Icon(Icons.search, color: palette.muted, size: 14),
                      const SizedBox(width: 6),
                      Expanded(
                        child: Text(
                          'Search settings...',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: palette.muted,
                            fontSize: 12,
                            fontWeight: FontWeight.w300,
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
                        color: palette.muted,
                        fontSize: 10,
                        fontWeight: FontWeight.w500,
                        letterSpacing: 0.5,
                      ),
                    ),
                  ),
                  for (final category in group.categories)
                    _SettingsCategoryButton(
                      category: category,
                      selected: category == _selectedCategory,
                      compact: false,
                      onTap: () =>
                          _setSettingsState(() => _selectedCategory = category),
                    ),
                ],
              ],
            ),
          ),
        ],
      ),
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
      case _SettingsCategory.googleWorkspace:
        return const _SettingsSummaryGrid(children: [
          _SettingsSummaryTile(
            icon: Icons.account_circle_outlined,
            label: 'OAuth',
            value: 'Provider setup',
          ),
          _SettingsSummaryTile(
            icon: Icons.key_outlined,
            label: 'Scopes',
            value: 'Workspace',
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
      case _SettingsCategory.googleWorkspace:
        body = _buildGoogleWorkspaceOAuthSettings();
        break;
      case _SettingsCategory.agents:
        body = _buildAgentsSettings();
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
    final versionLabel = _managerVersionLabel();
    return Container(
      decoration: BoxDecoration(
        color: palette.elevatedSurface,
        border: Border(
          top: BorderSide(
            color: palette.lineSubtle.withValues(alpha: 0.75),
            width: 0.5,
          ),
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
          Flexible(
            fit: FlexFit.loose,
            child: Tooltip(
              message: versionLabel,
              waitDuration: const Duration(milliseconds: 400),
              child: Text(
                versionLabel,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: palette.muted,
                  fontSize: 11,
                  fontWeight: FontWeight.w400,
                  letterSpacing: 0.1,
                ),
              ),
            ),
          ),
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
          if (widget.showTechnicalSettings) ...[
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
        ],
      ),
    );
  }

  String _managerVersionLabel() {
    final version = tasteCodeAppVersion.trim().isEmpty
        ? 'unknown'
        : tasteCodeAppVersion.trim();
    final commit = tasteCodeAppCommit.trim();
    if (commit.isEmpty) {
      return 'Manager v$version';
    }
    final shortCommit = commit.length > 12 ? commit.substring(0, 12) : commit;
    return 'Manager v$version · $shortCommit';
  }

  Widget _buildGoogleWorkspaceOAuthSettings() {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 12),
      child: GoogleWorkspaceOAuthSettingsPanel(
        clientId: 'tastecode-gws',
        clientSecret: '',
        controllerBuilder: (api) => GoogleWorkspaceOAuthController(
          api: api,
          clientId: 'tastecode-gws',
          clientSecret: '',
        ),
        onStatusChanged: (_) {
          // Self-contained widget, status updates handled internally.
        },
      ),
    );
  }
}

/// Widget that manages Google Workspace OAuth connections within the settings dialog.
class _GoogleWorkspaceOAuthSettingsWidget extends StatefulWidget {
  const _GoogleWorkspaceOAuthSettingsWidget({
    required this.apiBaseUrl,
    required this.onStatusChanged,
  });

  final String apiBaseUrl;
  final Function(GoogleOAuthStatusResponse? status) onStatusChanged;

  @override
  State<_GoogleWorkspaceOAuthSettingsWidget> createState() =>
      _GoogleWorkspaceOAuthSettingsWidgetState();
}

class _GoogleWorkspaceOAuthSettingsWidgetState
    extends State<_GoogleWorkspaceOAuthSettingsWidget> {
  GoogleWorkspaceOAuthController? _controller;
  GoogleOAuthStatusResponse? _status;

  @override
  void initState() {
    super.initState();
    _controller = GoogleWorkspaceOAuthController(
      api: TasteCodeApi(baseUrl: widget.apiBaseUrl),
      clientId: 'tastecode-gws',
      clientSecret: '',
    );
    _controller!.addListener(_onControllerChanged);
    _loadStatus();
  }

  @override
  void dispose() {
    _controller?.removeListener(_onControllerChanged);
    _controller?.dispose();
    super.dispose();
  }

  void _onControllerChanged() {
    if (!mounted) return;
    setState(() {
      _status = _controller?.status;
    });
    widget.onStatusChanged(_status);
  }

  Future<void> _loadStatus() async {
    if (_controller != null && !_controller!.loading) {
      await _controller!.checkStatus();
      _status = _controller?.status;
    }
  }

  Future<void> _handleConnect() async {
    if (_controller == null || _controller!.loading) return;
    final palette = context.tcPalette;
    final authUrl = await _controller!.initiateOAuth();
    if (authUrl != null && mounted) {
      await Clipboard.setData(ClipboardData(text: authUrl));
      _showSnackBar('Authorization URL copied to clipboard.', palette.blue);
    }
  }

  Future<void> _handleDisconnect() async {
    if (_controller == null || _controller!.loading) return;
    final palette = context.tcPalette;
    final cleared = await _controller!.clearTokens();
    if (cleared && mounted) {
      _showSnackBar('Google Workspace tokens cleared.', palette.green);
    }
  }

  void _showSnackBar(String message, Color color) {
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(message),
        backgroundColor: color,
        duration: const Duration(seconds: 2),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;

    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: palette.elevatedSurface,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(
          color: palette.lineSubtle.withValues(alpha: 0.72),
          width: 0.5,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.account_circle_outlined, size: 18, color: palette.blue),
              const SizedBox(width: 10),
              Text(
                'Google Workspace',
                style: TextStyle(
                  color: palette.text,
                  fontSize: 14,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Text(
            'Connect your Google Workspace account to enable AI-powered access to Gmail, Drive, Calendar, and more.',
            style: TextStyle(
              color: palette.muted,
              fontSize: 12,
            ),
          ),
          const SizedBox(height: 16),
          if (_status == null || _controller!.loading)
            Row(
              children: [
                SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(
                    strokeWidth: 2,
                    color: palette.blue,
                  ),
                ),
                const SizedBox(width: 10),
                Text(
                  'Checking connection status...',
                  style: TextStyle(color: palette.muted, fontSize: 12),
                ),
              ],
            )
          else if (_status!.configured) ...[
            _buildAuthenticatedStatus(),
          ] else ...[
            _buildNotConfiguredStatus(),
          ],
        ],
      ),
    );
  }

  Widget _buildAuthenticatedStatus() {
    final palette = context.tcPalette;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Icon(Icons.check_circle, size: 16, color: palette.green),
            const SizedBox(width: 8),
            Text(
              'Connected',
              style: TextStyle(
                color: palette.green,
                fontSize: 13,
                fontWeight: FontWeight.w600,
              ),
            ),
          ],
        ),
        if (_status?.userInfo != null) ...[
          const SizedBox(height: 8),
          _SettingsOAuthInfoRow(
            icon: Icons.email_outlined,
            label: 'Account',
            value: _status!.userInfo!.email,
          ),
        ],
        if (_status?.scopes != null && _status!.scopes!.isNotEmpty) ...[
          const SizedBox(height: 4),
          Wrap(
            spacing: 4,
            runSpacing: 4,
            children: _status!.scopes!.map((scope) {
              return Container(
                padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                decoration: BoxDecoration(
                  color: palette.surface,
                  borderRadius: BorderRadius.circular(4),
                  border: Border.all(
                    color: palette.lineSubtle.withValues(alpha: 0.5),
                    width: 0.5,
                  ),
                ),
                child: Text(
                  _getScopeDisplayName(scope),
                  style: TextStyle(
                    color: palette.muted,
                    fontSize: 10,
                  ),
                ),
              );
            }).toList(),
          ),
        ],
        const SizedBox(height: 12),
        OutlinedButton.icon(
          onPressed: _controller!.loading ? null : _handleDisconnect,
          icon: _controller!.loading
              ? SizedBox(
                  width: 14,
                  height: 14,
                  child: CircularProgressIndicator(
                    strokeWidth: 2,
                    color: palette.muted,
                  ),
                )
              : const Icon(Icons.link_off, size: 14),
          label: Text(_controller!.loading ? 'Disconnecting...' : 'Disconnect'),
          style: OutlinedButton.styleFrom(
            foregroundColor: palette.red,
            side: BorderSide(color: palette.red.withValues(alpha: 0.3)),
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
            minimumSize: const Size(0, 32),
          ),
        ),
      ],
    );
  }

  Widget _buildNotConfiguredStatus() {
    final palette = context.tcPalette;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Icon(Icons.link_off, size: 16, color: palette.yellow),
            const SizedBox(width: 8),
            Text(
              'Not Connected',
              style: TextStyle(
                color: palette.yellow,
                fontSize: 13,
                fontWeight: FontWeight.w600,
              ),
            ),
          ],
        ),
        const SizedBox(height: 12),
        FilledButton.icon(
          onPressed: _controller!.loading ? null : _handleConnect,
          icon: _controller!.loading
              ? SizedBox(
                  width: 14,
                  height: 14,
                  child: CircularProgressIndicator(
                    strokeWidth: 2,
                    color: palette.surface,
                  ),
                )
              : const Icon(Icons.login, size: 14),
          label: Text(_controller!.loading ? 'Connecting...' : 'Connect Google Workspace'),
          style: FilledButton.styleFrom(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
            minimumSize: const Size(0, 36),
          ),
        ),
      ],
    );
  }

  String _getScopeDisplayName(String scope) {
    switch (scope) {
      case GoogleOAuthScopes.profile:
        return 'Profile';
      case GoogleOAuthScopes.email:
        return 'Email';
      case GoogleOAuthScopes.driveReadonly:
        return 'Drive (Read)';
      case GoogleOAuthScopes.gmailReadonly:
        return 'Gmail (Read)';
      case GoogleOAuthScopes.calendarReadonly:
        return 'Calendar (Read)';
      case GoogleOAuthScopes.driveFull:
        return 'Drive (Full)';
      case GoogleOAuthScopes.gmailFull:
        return 'Gmail (Full)';
      case GoogleOAuthScopes.calendarFull:
        return 'Calendar (Full)';
      default:
        return scope;
    }
  }
}

class _SettingsOAuthInfoRow extends StatelessWidget {
  const _SettingsOAuthInfoRow({
    required this.icon,
    required this.label,
    required this.value,
  });

  final IconData icon;
  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(
          icon,
          size: 12,
          color: context.tcPalette.muted,
        ),
        const SizedBox(width: 6),
        Text(
          '$label: ',
          style: TextStyle(
            color: context.tcPalette.muted,
            fontSize: 11,
          ),
        ),
        Flexible(
          child: Text(
            value,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 11,
              fontWeight: FontWeight.w500,
            ),
            overflow: TextOverflow.ellipsis,
          ),
        ),
      ],
    );
  }
}
