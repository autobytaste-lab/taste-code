// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _SettingsDialogTailscaleStatus on _SettingsDialogState {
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
}
