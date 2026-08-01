// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'package:flutter/material.dart';

import 'auth_controller.dart';

class AuthGate extends StatelessWidget {
  const AuthGate({
    super.key,
    required this.controller,
    required this.child,
  });

  final AuthGateController controller;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: controller,
      builder: (context, _) {
        final state = controller.state;
        switch (state.kind) {
          case AuthStateKind.checkingAuth:
          case AuthStateKind.exchangingToken:
            return const _AuthLoadingView();
          case AuthStateKind.signedOut:
            if (controller is TasteCodeAuthController &&
                (controller as TasteCodeAuthController).authMode ==
                    AuthMode.google) {
              return GoogleSignInView(
                onSignIn:
                    (controller as TasteCodeAuthController).signInWithGoogle,
              );
            }
            if (controller is TasteCodeAuthController &&
                (controller as TasteCodeAuthController).authMode ==
                    AuthMode.password) {
              final ctrl = controller as TasteCodeAuthController;
              return PasswordSignInView(
                onSignIn: ctrl.signInWithPassword,
              );
            }
            return _SignInView(onSignIn: controller.signIn);
          case AuthStateKind.authError:
            if (controller is TasteCodeAuthController &&
                (controller as TasteCodeAuthController).authMode ==
                    AuthMode.password) {
              return _AuthErrorView(
                message: state.message,
                onRetry: () async {
                  controller.retryExchange();
                },
              );
            }
            return _AuthErrorView(
              message: state.message,
              onRetry: controller.retryExchange,
            );
          case AuthStateKind.authenticated:
            return child;
        }
      },
    );
  }
}

class AuthAccountBar extends StatelessWidget {
  const AuthAccountBar({super.key, required this.controller});

  final AuthGateController controller;

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: controller,
      builder: (context, _) {
        final state = controller.state;
        if (state.kind != AuthStateKind.authenticated) {
          return const SizedBox.shrink();
        }
        final account = state.account;
        final label = account?.email.trim().isNotEmpty == true
            ? account!.email.trim()
            : account?.displayName.trim().isNotEmpty == true
                ? account!.displayName.trim()
                : 'Signed in';
        return Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Flexible(
              child: Text(
                label,
                overflow: TextOverflow.ellipsis,
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ),
            const SizedBox(width: 8),
            TextButton(
              onPressed: controller.logout,
              child: const Text('Sign out'),
            ),
          ],
        );
      },
    );
  }
}

class _AuthLoadingView extends StatelessWidget {
  const _AuthLoadingView();

  @override
  Widget build(BuildContext context) {
    return const Scaffold(
      body: Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            CircularProgressIndicator(),
            SizedBox(height: 16),
            Text('Checking sign-in…'),
          ],
        ),
      ),
    );
  }
}

class _SignInView extends StatelessWidget {
  const _SignInView({required this.onSignIn});

  final Future<void> Function(String provider) onSignIn;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 420),
          child: Card(
            child: Padding(
              padding: const EdgeInsets.all(28),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                    'Sign in to TasteCode',
                    textAlign: TextAlign.center,
                    style: Theme.of(context).textTheme.headlineSmall,
                  ),
                  const SizedBox(height: 12),
                  Text(
                    'Use your organization account to connect to this local runtime.',
                    textAlign: TextAlign.center,
                    style: Theme.of(context).textTheme.bodyMedium,
                  ),
                  const SizedBox(height: 24),
                  _ProviderButton(
                    label: 'Continue with Google',
                    provider: 'google',
                    onSignIn: onSignIn,
                  ),
                  _ProviderButton(
                    label: 'Continue with Apple',
                    provider: 'apple',
                    onSignIn: onSignIn,
                  ),
                  _ProviderButton(
                    label: 'Continue with Microsoft',
                    provider: 'microsoft',
                    onSignIn: onSignIn,
                  ),
                  _ProviderButton(
                    label: 'Continue with GitHub',
                    provider: 'github',
                    onSignIn: onSignIn,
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

/// A sign-in view that shows a Google OAuth landing page.
///
/// This view is shown when the auth mode is configured for Google OAuth only.
class GoogleSignInView extends StatelessWidget {
  const GoogleSignInView({super.key, required this.onSignIn});

  final Future<void> Function() onSignIn;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Scaffold(
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 32),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 1040),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Card(
                    clipBehavior: Clip.antiAlias,
                    child: Padding(
                      padding: const EdgeInsets.all(32),
                      child: LayoutBuilder(
                        builder: (context, constraints) {
                          final compact = constraints.maxWidth < 720;
                          final hero = Column(
                            crossAxisAlignment: compact
                                ? CrossAxisAlignment.center
                                : CrossAxisAlignment.start,
                            children: [
                              Text(
                                'TasteCode + AutoByTaste',
                                style: theme.textTheme.labelLarge?.copyWith(
                                  color: theme.colorScheme.primary,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                              const SizedBox(height: 12),
                              Text(
                                'Build faster with your AI software team.',
                                textAlign: compact
                                    ? TextAlign.center
                                    : TextAlign.start,
                                style: theme.textTheme.displaySmall?.copyWith(
                                  fontWeight: FontWeight.w800,
                                  height: 1.05,
                                ),
                              ),
                              const SizedBox(height: 16),
                              Text(
                                'Sign in with Google OAuth to connect your account, unlock cloud-backed sessions, and keep your local TasteCode runtime secure.',
                                textAlign: compact
                                    ? TextAlign.center
                                    : TextAlign.start,
                                style: theme.textTheme.bodyLarge,
                              ),
                              const SizedBox(height: 24),
                              FilledButton.icon(
                                onPressed: () => onSignIn(),
                                icon: const Icon(Icons.login, size: 18),
                                label: const Text('Continue with Google'),
                              ),
                            ],
                          );
                          const highlights = _LandingHighlights();
                          if (compact) {
                            return Column(
                              children: [
                                hero,
                                const SizedBox(height: 28),
                                highlights,
                              ],
                            );
                          }
                          return Row(
                            crossAxisAlignment: CrossAxisAlignment.center,
                            children: [
                              Expanded(flex: 6, child: hero),
                              const SizedBox(width: 28),
                              const Expanded(
                                  flex: 4, child: _LandingHighlights()),
                            ],
                          );
                        },
                      ),
                    ),
                  ),
                  const SizedBox(height: 20),
                  Text(
                    'AutoByTaste pricing',
                    style: theme.textTheme.headlineSmall?.copyWith(
                      fontWeight: FontWeight.w800,
                    ),
                  ),
                  const SizedBox(height: 12),
                  const Wrap(
                    spacing: 12,
                    runSpacing: 12,
                    children: [
                      _PricingTierCard(
                        name: 'Lite User',
                        price: '\$19/mo',
                        description:
                            'For personal TasteCode workflows, local projects, and guided AI coding.',
                        features: [
                          'Google OAuth login',
                          'Local runtime access',
                          'Docs and tutorials'
                        ],
                      ),
                      _PricingTierCard(
                        name: 'Pro',
                        price: '\$49/mo',
                        description:
                            'For builders who want faster iteration, richer context, and project automation.',
                        features: [
                          'Everything in Lite',
                          'Advanced AutoByTaste agents',
                          'Priority product updates'
                        ],
                        emphasized: true,
                      ),
                      _PricingTierCard(
                        name: 'Ultra',
                        price: '\$149/mo',
                        description:
                            'For power users running larger codebases, multi-agent work, and deep reviews.',
                        features: [
                          'Everything in Pro',
                          'Higher usage limits',
                          'Multi-agent orchestration'
                        ],
                      ),
                      _PricingTierCard(
                        name: 'Enterprise Connect',
                        price: 'Contact us',
                        description:
                            'For companies that need SSO, private deployments, governance, and support.',
                        features: [
                          'Custom OAuth/SSO',
                          'Security review support',
                          'Dedicated onboarding'
                        ],
                      ),
                    ],
                  ),
                  const SizedBox(height: 20),
                  Text(
                    'Learn TasteCode',
                    style: theme.textTheme.headlineSmall?.copyWith(
                      fontWeight: FontWeight.w800,
                    ),
                  ),
                  const SizedBox(height: 12),
                  const Wrap(
                    spacing: 12,
                    runSpacing: 12,
                    children: [
                      _LandingResourceCard(
                        icon: Icons.menu_book_outlined,
                        title: 'Docs',
                        description:
                            'Read setup guides for Google OAuth, providers, local runtimes, and AutoByTaste workflows.',
                      ),
                      _LandingResourceCard(
                        icon: Icons.school_outlined,
                        title: 'Tutorial',
                        description:
                            'Start with a guided walkthrough: sign in, connect a project, ask TasteCode to review changes, and ship safely.',
                      ),
                    ],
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

class _LandingHighlights extends StatelessWidget {
  const _LandingHighlights();

  @override
  Widget build(BuildContext context) {
    return const Column(
      children: [
        _LandingHighlight(
            icon: Icons.verified_user_outlined, label: 'Secure Google OAuth'),
        SizedBox(height: 10),
        _LandingHighlight(
            icon: Icons.psychology_outlined,
            label: 'AutoByTaste AI coding workflows'),
        SizedBox(height: 10),
        _LandingHighlight(
            icon: Icons.business_outlined, label: 'Enterprise Connect ready'),
      ],
    );
  }
}

class _LandingHighlight extends StatelessWidget {
  const _LandingHighlight({required this.icon, required this.label});

  final IconData icon;
  final String label;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      decoration: BoxDecoration(
        color: theme.colorScheme.primaryContainer.withValues(alpha: 0.35),
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: theme.colorScheme.outlineVariant),
      ),
      child: Row(
        children: [
          Icon(icon, color: theme.colorScheme.primary),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              label,
              style: theme.textTheme.bodyMedium?.copyWith(
                fontWeight: FontWeight.w700,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PricingTierCard extends StatelessWidget {
  const _PricingTierCard({
    required this.name,
    required this.price,
    required this.description,
    required this.features,
    this.emphasized = false,
  });

  final String name;
  final String price;
  final String description;
  final List<String> features;
  final bool emphasized;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return SizedBox(
      width: 248,
      child: Card(
        elevation: emphasized ? 4 : null,
        child: Padding(
          padding: const EdgeInsets.all(18),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text(
                      name,
                      style: theme.textTheme.titleMedium?.copyWith(
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                  ),
                  if (emphasized)
                    Chip(
                      visualDensity: VisualDensity.compact,
                      label: Text(
                        'Popular',
                        style: theme.textTheme.labelSmall,
                      ),
                    ),
                ],
              ),
              const SizedBox(height: 8),
              Text(
                price,
                style: theme.textTheme.headlineSmall?.copyWith(
                  color: theme.colorScheme.primary,
                  fontWeight: FontWeight.w900,
                ),
              ),
              const SizedBox(height: 10),
              Text(description, style: theme.textTheme.bodySmall),
              const SizedBox(height: 12),
              for (final feature in features)
                Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Icon(
                        Icons.check_circle_outline,
                        size: 16,
                        color: theme.colorScheme.primary,
                      ),
                      const SizedBox(width: 7),
                      Expanded(
                        child: Text(feature, style: theme.textTheme.bodySmall),
                      ),
                    ],
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

class _LandingResourceCard extends StatelessWidget {
  const _LandingResourceCard({
    required this.icon,
    required this.title,
    required this.description,
  });

  final IconData icon;
  final String title;
  final String description;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return SizedBox(
      width: 506,
      child: Card(
        child: Padding(
          padding: const EdgeInsets.all(18),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(icon, color: theme.colorScheme.primary, size: 28),
              const SizedBox(width: 14),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      style: theme.textTheme.titleMedium?.copyWith(
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                    const SizedBox(height: 6),
                    Text(description, style: theme.textTheme.bodySmall),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// A username/password sign-in form shown when the runtime is configured
/// with an admin password (no Clerk/social OAuth required).
class PasswordSignInView extends StatefulWidget {
  const PasswordSignInView({super.key, required this.onSignIn});

  final Future<void> Function(String username, String password) onSignIn;

  @override
  State<PasswordSignInView> createState() => _PasswordSignInViewState();
}

class _PasswordSignInViewState extends State<PasswordSignInView> {
  final _usernameController = TextEditingController();
  final _passwordController = TextEditingController();
  final _formKey = GlobalKey<FormState>();
  bool _submitting = false;
  bool _obscurePassword = true;

  @override
  void dispose() {
    _usernameController.dispose();
    _passwordController.dispose();
    super.dispose();
  }

  Future<void> _handleSubmit() async {
    if (_submitting || !(_formKey.currentState?.validate() ?? false)) return;
    setState(() => _submitting = true);
    try {
      await widget.onSignIn(
        _usernameController.text,
        _passwordController.text,
      );
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 420),
          child: Card(
            child: Padding(
              padding: const EdgeInsets.all(28),
              child: Form(
                key: _formKey,
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text(
                      'Sign in to TasteCode',
                      textAlign: TextAlign.center,
                      style: Theme.of(context).textTheme.headlineSmall,
                    ),
                    const SizedBox(height: 12),
                    Text(
                      'Enter the admin credentials to access this runtime.',
                      textAlign: TextAlign.center,
                      style: Theme.of(context).textTheme.bodyMedium,
                    ),
                    const SizedBox(height: 24),
                    TextFormField(
                      controller: _usernameController,
                      decoration: const InputDecoration(
                        labelText: 'Username',
                        prefixIcon: Icon(Icons.person_outline),
                        border: OutlineInputBorder(),
                      ),
                      textInputAction: TextInputAction.next,
                      enabled: !_submitting,
                      autofillHints: const [AutofillHints.username],
                      validator: (value) =>
                          (value == null || value.trim().isEmpty)
                              ? 'Username is required'
                              : null,
                    ),
                    const SizedBox(height: 16),
                    TextFormField(
                      controller: _passwordController,
                      decoration: InputDecoration(
                        labelText: 'Password',
                        prefixIcon: const Icon(Icons.lock_outline),
                        border: const OutlineInputBorder(),
                        suffixIcon: IconButton(
                          icon: Icon(
                            _obscurePassword
                                ? Icons.visibility_off
                                : Icons.visibility,
                          ),
                          onPressed: () => setState(
                              () => _obscurePassword = !_obscurePassword),
                        ),
                      ),
                      obscureText: _obscurePassword,
                      enabled: !_submitting,
                      autofillHints: const [AutofillHints.password],
                      textInputAction: TextInputAction.done,
                      onFieldSubmitted: (_) => _handleSubmit(),
                      validator: (value) => (value == null || value.isEmpty)
                          ? 'Password is required'
                          : null,
                    ),
                    const SizedBox(height: 24),
                    FilledButton(
                      onPressed: _submitting ? null : _handleSubmit,
                      child: _submitting
                          ? const SizedBox(
                              height: 20,
                              width: 20,
                              child: CircularProgressIndicator(
                                strokeWidth: 2,
                                color: Colors.white,
                              ),
                            )
                          : const Text('Sign in'),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _ProviderButton extends StatelessWidget {
  const _ProviderButton({
    required this.label,
    required this.provider,
    required this.onSignIn,
  });

  final String label;
  final String provider;
  final Future<void> Function(String provider) onSignIn;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: FilledButton(
        onPressed: () => onSignIn(provider),
        child: Text(label),
      ),
    );
  }
}

class _AuthErrorView extends StatelessWidget {
  const _AuthErrorView({required this.message, required this.onRetry});

  final String message;
  final Future<void> Function() onRetry;

  @override
  Widget build(BuildContext context) {
    final displayMessage = message.trim().isEmpty
        ? 'Could not sign in to the local TasteCode runtime.'
        : message.trim();
    return Scaffold(
      body: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 420),
          child: Card(
            child: Padding(
              padding: const EdgeInsets.all(28),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                    'Sign-in failed',
                    textAlign: TextAlign.center,
                    style: Theme.of(context).textTheme.headlineSmall,
                  ),
                  const SizedBox(height: 12),
                  Text(displayMessage, textAlign: TextAlign.center),
                  const SizedBox(height: 20),
                  FilledButton(
                    onPressed: onRetry,
                    child: const Text('Retry'),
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
