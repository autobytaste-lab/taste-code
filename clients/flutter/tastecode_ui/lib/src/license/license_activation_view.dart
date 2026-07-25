// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'license_controller.dart';
import 'license_models.dart';

/// Full-screen activation view shown when the runtime has no valid license.
///
/// The user pastes a license key (either a signed license token for local
/// activation, or a short code exchangeable with the licensing server) and
/// submits. The runtime verifies the key against its embedded public key and
/// device binding; on success the [LicenseController] transitions to
/// [LicenseState.licensed] and the [LicenseGate] dismisses this view.
///
/// The visual structure mirrors the existing PasswordSignInView so the two
/// gates feel consistent.
class LicenseActivationView extends StatefulWidget {
  const LicenseActivationView({
    super.key,
    required this.controller,
    this.onBuyLicense,
    this.onContactSupport,
  });

  final LicenseController controller;

  /// Optional callback invoked when the user taps "Buy a license". Opens an
  /// external purchase flow. When null the button is hidden.
  final Future<void> Function()? onBuyLicense;

  /// Optional callback invoked when the user taps "Contact support".
  final Future<void> Function()? onContactSupport;

  @override
  State<LicenseActivationView> createState() => _LicenseActivationViewState();
}

class _LicenseActivationViewState extends State<LicenseActivationView> {
  final _keyController = TextEditingController();
  final _formKey = GlobalKey<FormState>();

  @override
  void dispose() {
    _keyController.dispose();
    super.dispose();
  }

  Future<void> _handleSubmit() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    await widget.controller.activate(_keyController.text);
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 520),
          child: Card(
            child: Padding(
              padding: const EdgeInsets.all(28),
              child: AnimatedBuilder(
                animation: widget.controller,
                builder: (context, _) {
                  final state = widget.controller.state;
                  final status = state.status;
                  final isExpired = status?.state == LicenseState.expired;
                  return Form(
                    key: _formKey,
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Icon(
                          isExpired ? Icons.lock_clock : Icons.vpn_key_outlined,
                          size: 40,
                          color: Theme.of(context).colorScheme.primary,
                        ),
                        const SizedBox(height: 12),
                        Text(
                          isExpired
                              ? 'Your license has expired'
                              : 'Activate TasteCode',
                          textAlign: TextAlign.center,
                          style: Theme.of(context).textTheme.headlineSmall,
                        ),
                        const SizedBox(height: 8),
                        Text(
                          isExpired
                              ? 'Renew your license to continue using TasteCode.'
                              : 'Paste the license key sent to you to unlock '
                                  'TasteCode on this device.',
                          textAlign: TextAlign.center,
                          style: Theme.of(context).textTheme.bodyMedium,
                        ),
                        const SizedBox(height: 20),
                        TextFormField(
                          controller: _keyController,
                          decoration: const InputDecoration(
                            labelText: 'License key',
                            prefixIcon: Icon(Icons.key),
                            border: OutlineInputBorder(),
                            hintText: 'Paste your license key here',
                          ),
                          minLines: 2,
                          maxLines: 4,
                          enabled: !state.activating,
                          textInputAction: TextInputAction.done,
                          autocorrect: false,
                          enableSuggestions: false,
                          autofillHints: const [],
                          inputFormatters: [
                            // Strip stray whitespace/newlines from pasted keys.
                            TextInputFormatter.withFunction((oldValue, newValue) {
                              final text = newValue.text.replaceAll(
                                  RegExp(r'\s+'), '');
                              return TextEditingValue(
                                text: text,
                                selection:
                                    TextSelection.collapsed(offset: text.length),
                              );
                            }),
                          ],
                          validator: (value) =>
                              (value == null || value.trim().isEmpty)
                                  ? 'License key is required'
                                  : null,
                          onFieldSubmitted: (_) => _handleSubmit(),
                        ),
                        if (state.activationError.isNotEmpty) ...[
                          const SizedBox(height: 12),
                          _ActivationError(message: state.activationError),
                        ],
                        const SizedBox(height: 20),
                        FilledButton(
                          onPressed: state.activating ? null : _handleSubmit,
                          child: state.activating
                              ? const SizedBox(
                                  height: 20,
                                  width: 20,
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2,
                                    color: Colors.white,
                                  ),
                                )
                              : Text(isExpired ? 'Renew license' : 'Activate'),
                        ),
                        if (widget.onBuyLicense != null) ...[
                          const SizedBox(height: 8),
                          OutlinedButton.icon(
                            onPressed: () => widget.onBuyLicense!(),
                            icon: const Icon(Icons.shopping_bag_outlined, size: 18),
                            label: const Text('Buy a license'),
                          ),
                        ],
                        if (widget.onContactSupport != null) ...[
                          const SizedBox(height: 8),
                          TextButton(
                            onPressed: () => widget.onContactSupport!(),
                            child: const Text('Contact support'),
                          ),
                        ],
                      ],
                    ),
                  );
                },
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _ActivationError extends StatelessWidget {
  const _ActivationError({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.errorContainer.withValues(alpha: 0.4),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(
          color: Theme.of(context).colorScheme.error.withValues(alpha: 0.4),
        ),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(Icons.error_outline,
              size: 18, color: Theme.of(context).colorScheme.error),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              message,
              style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: Theme.of(context).colorScheme.onErrorContainer,
                  ),
            ),
          ),
        ],
      ),
    );
  }
}
