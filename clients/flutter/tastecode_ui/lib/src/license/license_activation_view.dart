// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:url_launcher/url_launcher.dart';

import '../app/app_config.dart';
import 'license_controller.dart';
import 'license_models.dart';

/// Full-screen SaaS onboarding and activation view shown when the runtime has
/// no valid TasteCode subscription/license.
///
/// Production builds use this as the landing page after Google sign-in: users
/// verify a phone number, open checkout with the configured payment service,
/// then refresh/activate the license issued by the billing backend. The runtime
/// remains the source of truth for signed license verification.
class LicenseActivationView extends StatefulWidget {
  const LicenseActivationView({
    super.key,
    required this.controller,
    this.onBuyLicense,
    this.onContactSupport,
  });

  final LicenseController controller;

  /// Optional callback invoked when the user taps "Start checkout". When null,
  /// this view asks the runtime for `/api/license/checkout` and falls back to
  /// [tasteCodeCheckoutUrl].
  final Future<void> Function()? onBuyLicense;

  /// Optional callback invoked when the user taps "Contact sales/support".
  final Future<void> Function()? onContactSupport;

  @override
  State<LicenseActivationView> createState() => _LicenseActivationViewState();
}

class _LicenseActivationViewState extends State<LicenseActivationView> {
  final _keyController = TextEditingController();
  final _phoneController = TextEditingController();
  final _codeController = TextEditingController();
  final _formKey = GlobalKey<FormState>();

  @override
  void dispose() {
    _keyController.dispose();
    _phoneController.dispose();
    _codeController.dispose();
    super.dispose();
  }

  Future<void> _handleSubmit() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    await widget.controller.activate(_keyController.text);
  }

  Future<void> _requestPhoneCode() async {
    final phone = _phoneController.text.trim();
    if (phone.isEmpty) return;
    await widget.controller.requestPhoneVerification(phone);
  }

  Future<void> _confirmPhoneCode() async {
    final phone = _phoneController.text.trim();
    final code = _codeController.text.trim();
    if (phone.isEmpty || code.isEmpty) return;
    await widget.controller.confirmPhoneVerification(phone, code);
  }

  Future<void> _startCheckout(LicenseStatus? status) async {
    if (widget.onBuyLicense != null) {
      await widget.onBuyLicense!();
      return;
    }
    final url = await widget.controller.createCheckout(
      email: status?.billingEmail ?? '',
      phoneNumber: _phoneController.text.trim(),
      fallbackCheckoutUrl: _checkoutUrl(status),
    );
    if (url.trim().isEmpty) return;
    await _launchExternal(url);
  }

  Future<void> _contactSupport() async {
    if (widget.onContactSupport != null) {
      await widget.onContactSupport!();
      return;
    }
    if (tasteCodeSupportUrl.trim().isNotEmpty) {
      await _launchExternal(tasteCodeSupportUrl);
    }
  }

  Future<void> _launchExternal(String value) async {
    final uri = Uri.tryParse(value.trim());
    if (uri == null) return;
    await launchUrl(uri, mode: LaunchMode.externalApplication);
  }

  String _checkoutUrl(LicenseStatus? status) {
    if ((status?.checkoutUrl ?? '').trim().isNotEmpty) {
      return status!.checkoutUrl.trim();
    }
    return tasteCodeCheckoutUrl.trim();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Scaffold(
      backgroundColor: const Color(0xFF050816),
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(24),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 1180),
              child: AnimatedBuilder(
                animation: widget.controller,
                builder: (context, _) {
                  final state = widget.controller.state;
                  final status = state.status;
                  final isExpired = status?.state == LicenseState.expired;
                  final phoneVerified = state.phoneVerified ||
                      (status?.phoneVerified ?? false) ||
                      !tasteCodeLicenseEnabled;
                  return DecoratedBox(
                    decoration: BoxDecoration(
                      color: theme.colorScheme.surface,
                      borderRadius: BorderRadius.circular(30),
                      border: Border.all(color: const Color(0x3338BDF8)),
                      boxShadow: const [
                        BoxShadow(
                          color: Color(0x77000000),
                          blurRadius: 50,
                          offset: Offset(0, 26),
                        ),
                      ],
                    ),
                    child: ClipRRect(
                      borderRadius: BorderRadius.circular(30),
                      child: LayoutBuilder(
                        builder: (context, constraints) {
                          final compact = constraints.maxWidth < 860;
                          final hero = _SaasHero(isExpired: isExpired);
                          final flow = _SaasActivationFlow(
                            controller: widget.controller,
                            status: status,
                            formKey: _formKey,
                            keyController: _keyController,
                            phoneController: _phoneController,
                            codeController: _codeController,
                            phoneVerified: phoneVerified,
                            checkoutConfigured: _checkoutUrl(status).isNotEmpty,
                            onRequestPhone: _requestPhoneCode,
                            onConfirmPhone: _confirmPhoneCode,
                            onCheckout: () => _startCheckout(status),
                            onRefresh: widget.controller.refresh,
                            onActivate: _handleSubmit,
                            onContactSupport: _contactSupport,
                          );
                          return compact
                              ? Column(children: [hero, flow])
                              : Row(
                                  crossAxisAlignment:
                                      CrossAxisAlignment.stretch,
                                  children: [
                                    const Expanded(
                                        flex: 11, child: _SaasHero()),
                                    Expanded(flex: 10, child: flow),
                                  ],
                                );
                        },
                      ),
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

class _SaasHero extends StatelessWidget {
  const _SaasHero({this.isExpired = false});

  final bool isExpired;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      constraints: const BoxConstraints(minHeight: 680),
      padding: const EdgeInsets.all(42),
      decoration: const BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [Color(0xFF020617), Color(0xFF0F172A), Color(0xFF1E1B4B)],
        ),
      ),
      child: Stack(
        children: [
          Positioned(
            right: -90,
            top: -70,
            child: _GlowOrb(color: Color(0x5538BDF8), size: 240),
          ),
          Positioned(
            left: -70,
            bottom: -80,
            child: _GlowOrb(color: Color(0x55A78BFA), size: 220),
          ),
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Container(
                    width: 46,
                    height: 46,
                    decoration: BoxDecoration(
                      color: const Color(0xFF38BDF8),
                      borderRadius: BorderRadius.circular(16),
                    ),
                    child: const Icon(Icons.auto_awesome, color: Colors.white),
                  ),
                  const SizedBox(width: 12),
                  Text(
                    'TasteCode Platform',
                    style: theme.textTheme.titleLarge?.copyWith(
                      color: Colors.white,
                      fontWeight: FontWeight.w900,
                    ),
                  ),
                ],
              ),
              const Spacer(),
              Text(
                isExpired
                    ? 'Renew your AI coding subscription.'
                    : 'Build and ship with TasteCode SaaS.',
                style: theme.textTheme.displaySmall?.copyWith(
                  color: Colors.white,
                  fontWeight: FontWeight.w900,
                  height: 1.05,
                ),
              ),
              const SizedBox(height: 18),
              Text(
                'Google login secures your account, phone verification protects '
                'seat ownership, and subscription billing unlocks the licensed '
                'TasteCode app on this device.',
                style: theme.textTheme.bodyLarge?.copyWith(
                  color: const Color(0xFFD7E4F5),
                  height: 1.5,
                ),
              ),
              const SizedBox(height: 28),
              const Wrap(
                spacing: 10,
                runSpacing: 10,
                children: [
                  _HeroPill(icon: Icons.login, label: 'Google sign-in'),
                  _HeroPill(icon: Icons.sms_outlined, label: 'Phone verified'),
                  _HeroPill(
                      icon: Icons.payments_outlined, label: 'Subscription'),
                  _HeroPill(
                      icon: Icons.verified_user, label: 'Licensed device'),
                ],
              ),
              const SizedBox(height: 30),
              _PlanCard(),
            ],
          ),
        ],
      ),
    );
  }
}

class _SaasActivationFlow extends StatelessWidget {
  const _SaasActivationFlow({
    required this.controller,
    required this.status,
    required this.formKey,
    required this.keyController,
    required this.phoneController,
    required this.codeController,
    required this.phoneVerified,
    required this.checkoutConfigured,
    required this.onRequestPhone,
    required this.onConfirmPhone,
    required this.onCheckout,
    required this.onRefresh,
    required this.onActivate,
    required this.onContactSupport,
  });

  final LicenseController controller;
  final LicenseStatus? status;
  final GlobalKey<FormState> formKey;
  final TextEditingController keyController;
  final TextEditingController phoneController;
  final TextEditingController codeController;
  final bool phoneVerified;
  final bool checkoutConfigured;
  final Future<void> Function() onRequestPhone;
  final Future<void> Function() onConfirmPhone;
  final Future<void> Function() onCheckout;
  final Future<void> Function() onRefresh;
  final Future<void> Function() onActivate;
  final Future<void> Function() onContactSupport;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final state = controller.state;
    final activationError = state.activationError.trim();
    final subscription = status?.subscriptionState ?? SubscriptionState.none;
    return Container(
      constraints: const BoxConstraints(minHeight: 680),
      color: theme.colorScheme.surface,
      padding: const EdgeInsets.symmetric(horizontal: 36, vertical: 38),
      child: Form(
        key: formKey,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(
              'Activate your workspace',
              style: theme.textTheme.headlineMedium?.copyWith(
                fontWeight: FontWeight.w900,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              'Complete the SaaS checkout flow to receive a signed license for '
              'this TasteCode runtime.',
              style: theme.textTheme.bodyMedium?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 24),
            _OnboardingStep(
              index: 1,
              title: 'Google account',
              done: true,
              child: Text(
                (status?.billingEmail ?? '').isNotEmpty
                    ? 'Signed in as ${status!.billingEmail}'
                    : 'You are signed in with Google. Billing will attach the '
                        'subscription to this authenticated account.',
              ),
            ),
            _OnboardingStep(
              index: 2,
              title: 'Verify phone number',
              done: phoneVerified,
              child: Column(
                children: [
                  TextField(
                    controller: phoneController,
                    keyboardType: TextInputType.phone,
                    decoration: const InputDecoration(
                      labelText: 'Phone number',
                      hintText: '+1 555 123 4567',
                      prefixIcon: Icon(Icons.phone_outlined),
                      border: OutlineInputBorder(),
                    ),
                    enabled: !state.phoneVerificationSending && !phoneVerified,
                  ),
                  const SizedBox(height: 10),
                  Row(
                    children: [
                      Expanded(
                        child: TextField(
                          controller: codeController,
                          keyboardType: TextInputType.number,
                          decoration: const InputDecoration(
                            labelText: 'Verification code',
                            prefixIcon: Icon(Icons.sms_outlined),
                            border: OutlineInputBorder(),
                          ),
                          enabled:
                              state.phoneVerificationSent && !phoneVerified,
                        ),
                      ),
                      const SizedBox(width: 8),
                      OutlinedButton(
                        onPressed:
                            phoneVerified || state.phoneVerificationSending
                                ? null
                                : onRequestPhone,
                        child: state.phoneVerificationSending
                            ? const SizedBox(
                                height: 16,
                                width: 16,
                                child:
                                    CircularProgressIndicator(strokeWidth: 2),
                              )
                            : const Text('Send'),
                      ),
                      const SizedBox(width: 8),
                      FilledButton.tonal(
                        onPressed: phoneVerified ||
                                !state.phoneVerificationSent ||
                                state.phoneVerificationChecking
                            ? null
                            : onConfirmPhone,
                        child: state.phoneVerificationChecking
                            ? const SizedBox(
                                height: 16,
                                width: 16,
                                child:
                                    CircularProgressIndicator(strokeWidth: 2),
                              )
                            : const Text('Verify'),
                      ),
                    ],
                  ),
                  if (phoneVerified) ...[
                    const SizedBox(height: 8),
                    const _SuccessNote(text: 'Phone number verified.'),
                  ],
                ],
              ),
            ),
            _OnboardingStep(
              index: 3,
              title: 'Pay subscription',
              done: subscription.canUseApp,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text('Subscription: ${subscription.label}'),
                  const SizedBox(height: 10),
                  FilledButton.icon(
                    onPressed: state.checkoutCreating || !checkoutConfigured
                        ? null
                        : onCheckout,
                    icon: state.checkoutCreating
                        ? const SizedBox(
                            height: 16,
                            width: 16,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.payments_outlined),
                    label: Text(state.checkoutCreating
                        ? 'Creating checkout…'
                        : 'Start checkout'),
                  ),
                  if (!checkoutConfigured) ...[
                    const SizedBox(height: 8),
                    Text(
                      'Set TASTECODE_CHECKOUT_URL or implement '
                      '/api/license/checkout in the runtime payment service.',
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: theme.colorScheme.error,
                      ),
                    ),
                  ],
                  const SizedBox(height: 8),
                  OutlinedButton.icon(
                    onPressed: onRefresh,
                    icon: const Icon(Icons.refresh, size: 18),
                    label: const Text('I paid — refresh license status'),
                  ),
                ],
              ),
            ),
            _OnboardingStep(
              index: 4,
              title: 'Activate license key',
              done: status?.state.premiumUnlocked ?? false,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  TextFormField(
                    controller: keyController,
                    decoration: const InputDecoration(
                      labelText: 'License key or activation code',
                      prefixIcon: Icon(Icons.key),
                      border: OutlineInputBorder(),
                      hintText: 'Paste key from checkout confirmation',
                    ),
                    minLines: 2,
                    maxLines: 4,
                    enabled: !state.activating,
                    textInputAction: TextInputAction.done,
                    autocorrect: false,
                    enableSuggestions: false,
                    autofillHints: const [],
                    inputFormatters: [
                      TextInputFormatter.withFunction((oldValue, newValue) {
                        final text =
                            newValue.text.replaceAll(RegExp(r'\s+'), '');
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
                    onFieldSubmitted: (_) => onActivate(),
                  ),
                  const SizedBox(height: 10),
                  FilledButton(
                    onPressed: state.activating ? null : onActivate,
                    child: state.activating
                        ? const SizedBox(
                            height: 20,
                            width: 20,
                            child: CircularProgressIndicator(
                              strokeWidth: 2,
                              color: Colors.white,
                            ),
                          )
                        : const Text('Activate TasteCode'),
                  ),
                ],
              ),
            ),
            if (activationError.isNotEmpty) ...[
              const SizedBox(height: 12),
              _ActivationError(message: activationError),
            ],
            const Spacer(),
            TextButton.icon(
              onPressed: onContactSupport,
              icon: const Icon(Icons.support_agent_outlined, size: 18),
              label: const Text('Contact sales/support'),
            ),
          ],
        ),
      ),
    );
  }
}

class _OnboardingStep extends StatelessWidget {
  const _OnboardingStep({
    required this.index,
    required this.title,
    required this.done,
    required this.child,
  });

  final int index;
  final String title;
  final bool done;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      margin: const EdgeInsets.only(bottom: 14),
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color:
            theme.colorScheme.surfaceContainerHighest.withValues(alpha: 0.35),
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: theme.colorScheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              CircleAvatar(
                radius: 14,
                backgroundColor: done
                    ? theme.colorScheme.primary
                    : theme.colorScheme.surfaceContainerHighest,
                child: done
                    ? Icon(Icons.check,
                        size: 16, color: theme.colorScheme.onPrimary)
                    : Text('$index', style: theme.textTheme.labelSmall),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  title,
                  style: theme.textTheme.titleSmall?.copyWith(
                    fontWeight: FontWeight.w900,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          child,
        ],
      ),
    );
  }
}

class _PlanCard extends StatelessWidget {
  const _PlanCard();

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(18),
      decoration: BoxDecoration(
        color: Colors.white.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(20),
        border: Border.all(color: Colors.white.withValues(alpha: 0.16)),
      ),
      child: const Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'TasteCode Pro',
            style: TextStyle(
              color: Colors.white,
              fontWeight: FontWeight.w900,
              fontSize: 18,
            ),
          ),
          SizedBox(height: 10),
          _PlanFeature('AI coding cockpit with project-aware agents'),
          _PlanFeature('Local runtime pairing and secure device license'),
          _PlanFeature('Commercial SaaS subscription with billing portal'),
          _PlanFeature('Google sign-in plus phone ownership verification'),
        ],
      ),
    );
  }
}

class _PlanFeature extends StatelessWidget {
  const _PlanFeature(this.text);

  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 4),
      child: Row(
        children: [
          const Icon(Icons.check_circle, color: Color(0xFF67E8F9), size: 17),
          const SizedBox(width: 8),
          Expanded(
            child: Text(text, style: const TextStyle(color: Color(0xFFE2E8F0))),
          ),
        ],
      ),
    );
  }
}

class _HeroPill extends StatelessWidget {
  const _HeroPill({required this.icon, required this.label});

  final IconData icon;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
      decoration: BoxDecoration(
        color: Colors.white.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: Colors.white.withValues(alpha: 0.16)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, color: const Color(0xFFBAE6FD), size: 16),
          const SizedBox(width: 6),
          Text(
            label,
            style: const TextStyle(
              color: Colors.white,
              fontWeight: FontWeight.w800,
              fontSize: 12,
            ),
          ),
        ],
      ),
    );
  }
}

class _GlowOrb extends StatelessWidget {
  const _GlowOrb({required this.color, required this.size});

  final Color color;
  final double size;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(shape: BoxShape.circle, color: color),
    );
  }
}

class _SuccessNote extends StatelessWidget {
  const _SuccessNote({required this.text});

  final String text;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(Icons.verified,
            size: 18, color: Theme.of(context).colorScheme.primary),
        const SizedBox(width: 8),
        Text(text),
      ],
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
        color:
            Theme.of(context).colorScheme.errorContainer.withValues(alpha: 0.4),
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
