// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

import 'package:flutter/material.dart';

import 'license_activation_view.dart';
import 'license_controller.dart';
import 'license_models.dart';

/// Wraps the main app and gates it behind a license check.
///
/// Behavior by controller state:
///  - [LicenseState.unknown] / first fetch: loading spinner.
///  - [LicenseState.disabled] / enforcement off: shows [child] directly.
///  - [LicenseState.licensed] / [LicenseState.grace]: shows [child].
///  - [LicenseState.unlicensed] / [LicenseState.expired]: shows the
///    [LicenseActivationView].
///
/// The gate is intentionally separate from [AuthGate]: licensing and auth are
/// independent concerns. When both are configured, the typical composition is
/// AuthGate(LicenseGate(app)) — sign in first, then activate — but the gate
/// also works standalone (e.g. for deployments where auth is off but
/// licensing is on).
class LicenseGate extends StatelessWidget {
  const LicenseGate({
    super.key,
    required this.controller,
    required this.child,
    this.onBuyLicense,
    this.onContactSupport,
  });

  final LicenseController controller;
  final Widget child;

  /// Forwarded to [LicenseActivationView].
  final Future<void> Function()? onBuyLicense;

  /// Forwarded to [LicenseActivationView].
  final Future<void> Function()? onContactSupport;

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: controller,
      builder: (context, _) {
        final status = controller.state.status;
        final state = status?.state ?? LicenseState.unknown;

        // No enforcement configured (development build, or runtime that did
        // not wire a LicenseManager). Pass straight through.
        if (status != null && !status.enforcement) {
          return child;
        }

        switch (state) {
          case LicenseState.unknown:
            return const _LicenseLoadingView(message: 'Checking license…');
          case LicenseState.unlicensed:
          case LicenseState.expired:
            return LicenseActivationView(
              controller: controller,
              onBuyLicense: onBuyLicense,
              onContactSupport: onContactSupport,
            );
          case LicenseState.licensed:
            return child;
          case LicenseState.grace:
            // Grace: app still works. The status panel surfaces the warning;
            // here we just show the child. Wrap with a subtle banner via
            // [LicenseGraceBanner] if desired.
            return child;
          case LicenseState.disabled:
            return child;
        }
      },
    );
  }
}

/// A minimal loading view shown while the initial status fetch is in flight.
class _LicenseLoadingView extends StatelessWidget {
  const _LicenseLoadingView({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const CircularProgressIndicator(),
            const SizedBox(height: 16),
            Text(message),
          ],
        ),
      ),
    );
  }
}

/// A slim banner that can be placed above the main content while the license
/// is in the [LicenseState.grace] window, prompting the user to reconnect.
///
/// Not wired in by default — surfaces for the settings/status panel to use.
class LicenseGraceBanner extends StatelessWidget {
  const LicenseGraceBanner({
    super.key,
    required this.controller,
    this.onRefresh,
  });

  final LicenseController controller;
  final Future<void> Function()? onRefresh;

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: controller,
      builder: (context, _) {
        final status = controller.state.status;
        if (status?.state != LicenseState.grace) {
          return const SizedBox.shrink();
        }
        final until = status?.graceUntil;
        final untilText = until != null
            ? '${until.toLocal().day}/${until.toLocal().month}/${until.toLocal().year}'
            : 'soon';
        return Material(
          color: Theme.of(context).colorScheme.tertiaryContainer,
          child: Padding(
            padding:
                const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
            child: Row(
              children: [
                const Icon(Icons.warning_amber_outlined, size: 18),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    'Offline grace active until $untilText. Reconnect to '
                    'refresh your license.',
                    style: Theme.of(context).textTheme.bodySmall,
                  ),
                ),
                if (onRefresh != null)
                  TextButton(
                    onPressed: () => onRefresh!(),
                    child: const Text('Refresh'),
                  ),
              ],
            ),
          ),
        );
      },
    );
  }
}
