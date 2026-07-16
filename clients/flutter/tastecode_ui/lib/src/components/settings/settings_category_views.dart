// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _SettingsDialogCategoryViews on _SettingsDialogState {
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
              color: context.tcPalette.elevatedSurface,
              borderRadius: BorderRadius.circular(9),
              border: Border.all(
                color: context.tcPalette.lineSubtle.withValues(alpha: 0.74),
                width: 0.5,
              ),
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
                    style: tcMiniOutlinedButtonStyle(context).copyWith(
                      foregroundColor: WidgetStateProperty.all(tcRed),
                      side: WidgetStateProperty.all(
                        BorderSide(color: tcRed.withValues(alpha: 0.46)),
                      ),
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
            dropdownColor: context.tcPalette.elevatedSurface,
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
                    _setSettingsState(() {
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
                    _setSettingsState(() {
                      _showProviderAndModel = value;
                      _inlineSaveState = _SettingsInlineSaveState.saved;
                      _inlineSaveLabel = 'Saved';
                    });
                    widget.onShowProviderAndModelChanged(value);
                  },
          ),
        ),
        _SettingsControlCard(
          icon: Icons.terminal_outlined,
          title: 'Default temperature',
          subtitle: _chatDefaultTemperature == null
              ? 'Use provider default'
              : 'Temperature: ${_chatDefaultTemperature!.toStringAsFixed(2)} (0.0–2.0)',
          trailing: _TemperatureSlider(
            value: _chatDefaultTemperature,
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    final previous = _chatDefaultTemperature;
                    _setSettingsState(() {
                      _chatDefaultTemperature = value;
                      _inlineSaveState = _SettingsInlineSaveState.saving;
                      _inlineSaveLabel = 'Saving…';
                    });
                    unawaited(_saveInlineStructuredSetting(
                      () => _chatDefaultTemperature = value,
                      revert: () => _chatDefaultTemperature = previous,
                    ));
                  },
          ),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced notification settings',
          subtitle: 'Lower-level display preferences',
          children: [
            Text(
              'Temperature controls sampling randomness. Lower values (0.0–0.3) produce more deterministic, focused responses. Higher values (0.7–1.0) produce more varied, creative responses. Set to null to use the vLLM provider\'s default.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
            ),
            const SizedBox(height: 8),
            _settingsInfoRow(
                'chatDisplay.defaultTemperature',
                _chatDefaultTemperature?.toStringAsFixed(2) ??
                    'null (provider default)'),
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
            dropdownColor: context.tcPalette.elevatedSurface,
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
                  borderRadius: BorderRadius.circular(9),
                  border: Border.all(
                    color: context.tcPalette.lineSubtle.withValues(alpha: 0.78),
                    width: 0.5,
                  ),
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
                      _setSettingsState(() {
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
                            _setSettingsState(() {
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
}

/// A compact temperature slider for the settings panel.
/// Range: 0.0 (deterministic) to 2.0 (maximum randomness).
class _TemperatureSlider extends StatelessWidget {
  const _TemperatureSlider({
    required this.value,
    required this.onChanged,
  });

  final double? value;
  final ValueChanged<double>? onChanged;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      constraints: const BoxConstraints(minWidth: 160, maxWidth: 220),
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
      decoration: BoxDecoration(
        color: palette.elevatedSurface,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(
          color: palette.lineSubtle.withValues(alpha: 0.74),
          width: 0.5,
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            value == null ? '—' : value!.toStringAsFixed(2),
            style: TextStyle(
              color: palette.text,
              fontSize: 11,
              fontWeight: FontWeight.w600,
              fontFamily: 'monospace',
            ),
          ),
          const SizedBox(width: 6),
          Expanded(
            child: SliderTheme(
              data: SliderThemeData(
                activeTrackColor: palette.yellow,
                inactiveTrackColor: palette.appBackground,
                thumbColor: palette.yellow,
                overlayColor: palette.yellow.withValues(alpha: 0.18),
                trackHeight: 4,
                thumbShape: const RoundSliderThumbShape(enabledThumbRadius: 6),
                overlayShape: const RoundSliderOverlayShape(overlayRadius: 12),
                tickMarkShape: SliderTickMarkShape.noTickMark,
                valueIndicatorShape: const PaddleSliderValueIndicatorShape(),
                valueIndicatorTextStyle: TextStyle(
                  color: palette.text,
                  fontSize: 11,
                  fontWeight: FontWeight.w600,
                  fontFamily: 'monospace',
                ),
              ),
              child: Slider(
                value: value ?? 0.7,
                min: 0.0,
                max: 2.0,
                divisions: 20,
                label: value?.toStringAsFixed(2),
                onChanged: onChanged,
                onChangeEnd: onChanged,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
