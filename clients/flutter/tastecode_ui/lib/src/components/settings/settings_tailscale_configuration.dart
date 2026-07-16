// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _SettingsDialogTailscaleConfiguration on _SettingsDialogState {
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
        color: context.tcPalette.elevatedSurface,
        borderRadius: BorderRadius.circular(9),
        border: Border.all(
          color: context.tcPalette.lineSubtle.withValues(alpha: 0.74),
          width: 0.5,
        ),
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
          color: context.tcPalette.elevatedSurface,
          borderRadius: BorderRadius.circular(9),
          border: Border.all(
            color: context.tcPalette.lineSubtle.withValues(alpha: 0.74),
            width: 0.5,
          ),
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
              : (value) => _setSettingsState(() {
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
              : (value) => _setSettingsState(() {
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
              : (value) => _setSettingsState(() {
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
              : (value) => _setSettingsState(() {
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
              : (value) => _setSettingsState(() {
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
              : (value) => _setSettingsState(() {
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
}
