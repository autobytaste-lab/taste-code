// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

import 'package:flutter/material.dart';

import 'license_controller.dart';
import 'license_models.dart';

/// A settings panel showing the current license status and management
/// actions (refresh, deactivate).
///
/// Drop into the existing settings UI as one more section. It self-manages
/// its busy state via the controller.
class LicenseStatusPanel extends StatefulWidget {
  const LicenseStatusPanel({
    super.key,
    required this.controller,
    this.onManageBilling,
  });

  final LicenseController controller;

  /// Optional callback for "Manage billing" — opens the external billing
  /// portal. When null the button is hidden.
  final Future<void> Function()? onManageBilling;

  @override
  State<LicenseStatusPanel> createState() => _LicenseStatusPanelState();
}

class _LicenseStatusPanelState extends State<LicenseStatusPanel> {
  bool _refreshing = false;
  bool _deactivating = false;

  Future<void> _handleRefresh() async {
    if (_refreshing) return;
    setState(() => _refreshing = true);
    try {
      await widget.controller.refresh();
    } finally {
      if (mounted) setState(() => _refreshing = false);
    }
  }

  Future<void> _handleDeactivate() async {
    if (_deactivating) return;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Deactivate this device?'),
        content: const Text(
          'This releases the license from this device. You can reactivate '
          'later, but you will need the license key again. This is useful '
          'before moving to a new computer.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: const Text('Cancel'),
          ),
          FilledButton.tonal(
            onPressed: () => Navigator.of(context).pop(true),
            child: const Text('Deactivate'),
          ),
        ],
      ),
    );
    if (confirmed != true) return;
    setState(() => _deactivating = true);
    try {
      await widget.controller.deactivate();
    } finally {
      if (mounted) setState(() => _deactivating = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: widget.controller,
      builder: (context, _) {
        final status = widget.controller.state.status;
        if (status == null || !status.enforcement) {
          return const SizedBox.shrink();
        }
        return Card(
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    const Icon(Icons.workspace_premium_outlined),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        'License',
                        style: Theme.of(context).textTheme.titleMedium,
                      ),
                    ),
                    _StateChip(state: status.state),
                  ],
                ),
                const SizedBox(height: 12),
                _LicenseRow(label: 'Plan', value: _planLabel(status)),
                if (status.subscriptionState != SubscriptionState.unknown)
                  _LicenseRow(
                    label: 'Subscription',
                    value: status.subscriptionState.label,
                  ),
                if (status.billingEmail.isNotEmpty)
                  _LicenseRow(
                      label: 'Billing email', value: status.billingEmail),
                _LicenseRow(
                  label: 'Phone verified',
                  value: status.phoneVerified ? 'Yes' : 'Not yet',
                ),
                _LicenseRow(
                    label: 'Device',
                    value: status.deviceId.isEmpty
                        ? 'This device'
                        : status.deviceId),
                if (status.expiresAt != null)
                  _LicenseRow(
                      label: 'Expires', value: _formatDate(status.expiresAt!)),
                if (status.state == LicenseState.grace &&
                    status.graceUntil != null)
                  _LicenseRow(
                      label: 'Offline grace until',
                      value: _formatDate(status.graceUntil!)),
                if (status.features.isNotEmpty)
                  _LicenseRow(
                      label: 'Features', value: status.features.join(', ')),
                const SizedBox(height: 8),
                Wrap(
                  spacing: 8,
                  children: [
                    OutlinedButton.icon(
                      onPressed: _refreshing ? null : _handleRefresh,
                      icon: _refreshing
                          ? const SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Icons.refresh, size: 18),
                      label: const Text('Refresh'),
                    ),
                    OutlinedButton.icon(
                      onPressed: _deactivating ? null : _handleDeactivate,
                      icon: _deactivating
                          ? const SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Icons.link_off, size: 18),
                      label: const Text('Deactivate device'),
                    ),
                    if (widget.onManageBilling != null)
                      TextButton(
                        onPressed: () => widget.onManageBilling!(),
                        child: const Text('Manage billing'),
                      ),
                  ],
                ),
              ],
            ),
          ),
        );
      },
    );
  }

  String _planLabel(LicenseStatus status) {
    final plan = status.plan.trim();
    if (plan.isEmpty) return '—';
    final seats = status.deviceId.isEmpty
        ? ''
        : ' · ${status.seatId.isEmpty ? "" : status.seatId}';
    return '$plan$seats'.trim();
  }

  String _formatDate(DateTime dt) {
    final local = dt.toLocal();
    return '${local.year}-${local.month.toString().padLeft(2, '0')}-${local.day.toString().padLeft(2, '0')}';
  }
}

class _LicenseRow extends StatelessWidget {
  const _LicenseRow({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 2),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 140,
            child: Text(label,
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    )),
          ),
          Expanded(child: Text(value)),
        ],
      ),
    );
  }
}

class _StateChip extends StatelessWidget {
  const _StateChip({required this.state});

  final LicenseState state;

  @override
  Widget build(BuildContext context) {
    final (label, color, icon) = switch (state) {
      LicenseState.licensed => ('Active', Colors.green, Icons.check_circle),
      LicenseState.grace => ('Grace', Colors.orange, Icons.access_time),
      LicenseState.expired => ('Expired', Colors.red, Icons.error_outline),
      LicenseState.unlicensed => ('Inactive', Colors.grey, Icons.lock_outline),
      LicenseState.disabled => ('Off', Colors.grey, Icons.do_not_disturb),
      LicenseState.unknown => ('…', Colors.grey, Icons.help_outline),
    };
    return Chip(
      avatar: Icon(icon, size: 16, color: color),
      label: Text(label),
      labelStyle: Theme.of(context).textTheme.labelSmall,
      padding: EdgeInsets.zero,
      visualDensity: VisualDensity.compact,
    );
  }
}
