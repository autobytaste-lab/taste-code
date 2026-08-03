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

class GoogleSignInView extends StatefulWidget {
  const GoogleSignInView({super.key, required this.onSignIn});

  final Future<void> Function() onSignIn;

  @override
  State<GoogleSignInView> createState() => _GoogleSignInViewState();
}

class _GoogleSignInViewState extends State<GoogleSignInView> {
  bool _acceptedPolicies = false;
  bool _submitting = false;

  Future<void> _handleSignIn() async {
    if (!_acceptedPolicies || _submitting) return;
    setState(() => _submitting = true);
    try {
      await widget.onSignIn();
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  void _showPolicy(String title, String body) {
    showDialog<void>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(title),
        content: SingleChildScrollView(child: Text(body)),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: const Text('Close'),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Scaffold(
      backgroundColor: const Color(0xFF070B12),
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(24),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 1120),
              child: LayoutBuilder(
                builder: (context, constraints) {
                  // ignore: prefer_const_declarations
                  final compact = constraints.maxWidth < 760;
                  const hero = _AutoByTasteLoginHero();
                  final form = _GoogleLoginForm(
                    acceptedPolicies: _acceptedPolicies,
                    submitting: _submitting,
                    onAcceptChanged: (value) => setState(
                      () => _acceptedPolicies = value ?? false,
                    ),
                    onSignIn: _handleSignIn,
                    onPrivacy: () => _showPolicy(
                      'Privacy Policy',
                      'AutoByTaste uses your Google OAuth identity to verify '
                          'your account, protect the local runtime, and connect '
                          'TasteCode services. We only request the account data '
                          'needed for sign-in and do not sell personal data.',
                    ),
                    onTerms: () => _showPolicy(
                      'Terms of Service',
                      'By using TasteCode, you agree to use the app responsibly, '
                          'respect software licenses, protect workspace secrets, '
                          'and follow the AutoByTaste Commercial License and '
                          'acceptable-use requirements.',
                    ),
                  );
                  final content = compact
                      ? Column(children: [hero, form])
                      : Row(
                          children: [
                            const Expanded(flex: 11, child: hero),
                            Expanded(flex: 9, child: form),
                          ],
                        );
                  return DecoratedBox(
                    decoration: BoxDecoration(
                      color: theme.colorScheme.surface,
                      borderRadius: BorderRadius.circular(32),
                      border: Border.all(color: const Color(0x2238BDF8)),
                      boxShadow: const [
                        BoxShadow(
                          color: Color(0x66000000),
                          blurRadius: 50,
                          offset: Offset(0, 28),
                        ),
                      ],
                    ),
                    child: ClipRRect(
                      borderRadius: BorderRadius.circular(32),
                      child: content,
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

class _AutoByTasteLoginHero extends StatelessWidget {
  const _AutoByTasteLoginHero();

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      constraints: const BoxConstraints(minHeight: 620),
      padding: const EdgeInsets.all(40),
      decoration: const BoxDecoration(
        color: Color(0xEE020617),
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [Color(0xF0020617), Color(0xE3121A2F)],
        ),
      ),
      child: Stack(
        children: [
          const Positioned.fill(child: _CodingMatrixBackdrop()),
          Positioned.fill(
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: const Color(0xCC020617),
                borderRadius: BorderRadius.circular(24),
              ),
            ),
          ),
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Container(
                    width: 42,
                    height: 42,
                    decoration: BoxDecoration(
                      color: const Color(0xFF38BDF8),
                      borderRadius: BorderRadius.circular(14),
                    ),
                    child: const Icon(Icons.auto_awesome, color: Colors.white),
                  ),
                  const SizedBox(width: 12),
                  Text(
                    'AutoByTaste',
                    style: theme.textTheme.titleLarge?.copyWith(
                      color: Colors.white,
                      fontWeight: FontWeight.w900,
                    ),
                  ),
                ],
              ),
              const Spacer(),
              Text(
                'Your AI coding cockpit.',
                style: theme.textTheme.displaySmall?.copyWith(
                  color: Colors.white,
                  fontWeight: FontWeight.w900,
                  height: 1.05,
                ),
              ),
              const SizedBox(height: 18),
              Text(
                'AutoByTaste pairs TasteCode with local runtimes, project-aware '
                'agents, and guided workflows so builders can plan, code, review, '
                'and ship software from one desktop app.',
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
                  _HeroPill(icon: Icons.code, label: 'Coding agents'),
                  _HeroPill(icon: Icons.security, label: 'Secure runtime'),
                  _HeroPill(icon: Icons.rocket_launch, label: 'Ship faster'),
                ],
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _GoogleLoginForm extends StatelessWidget {
  const _GoogleLoginForm({
    required this.acceptedPolicies,
    required this.submitting,
    required this.onAcceptChanged,
    required this.onSignIn,
    required this.onPrivacy,
    required this.onTerms,
  });

  final bool acceptedPolicies;
  final bool submitting;
  final ValueChanged<bool?> onAcceptChanged;
  final VoidCallback onSignIn;
  final VoidCallback onPrivacy;
  final VoidCallback onTerms;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      constraints: const BoxConstraints(minHeight: 620),
      color: theme.colorScheme.surface,
      padding: const EdgeInsets.symmetric(horizontal: 42, vertical: 46),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            'Welcome back',
            style: theme.textTheme.headlineMedium?.copyWith(
              fontWeight: FontWeight.w900,
            ),
          ),
          const SizedBox(height: 8),
          Text(
            'Sign in to TasteCode with Google OAuth to continue.',
            style: theme.textTheme.bodyMedium?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 36),
          OutlinedButton.icon(
            onPressed: acceptedPolicies && !submitting ? onSignIn : null,
            icon: submitting
                ? const SizedBox(
                    width: 18,
                    height: 18,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.login),
            label:
                Text(submitting ? 'Opening Google…' : 'Continue with Google'),
            style: OutlinedButton.styleFrom(
              padding: const EdgeInsets.symmetric(vertical: 16),
              textStyle: theme.textTheme.titleSmall?.copyWith(
                fontWeight: FontWeight.w800,
              ),
            ),
          ),
          const SizedBox(height: 18),
          DecoratedBox(
            decoration: BoxDecoration(
              color: theme.colorScheme.surfaceContainerHighest
                  .withValues(alpha: 0.45),
              borderRadius: BorderRadius.circular(16),
              border: Border.all(color: theme.colorScheme.outlineVariant),
            ),
            child: CheckboxListTile(
              value: acceptedPolicies,
              onChanged: submitting ? null : onAcceptChanged,
              controlAffinity: ListTileControlAffinity.leading,
              title: const Text('I accept before using the app'),
              subtitle: Wrap(
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  const Text('I agree to the '),
                  _PolicyLink(label: 'Privacy Policy', onTap: onPrivacy),
                  const Text(', '),
                  _PolicyLink(label: 'Terms of Service', onTap: onTerms),
                  const Text(', and product usage policies.'),
                ],
              ),
            ),
          ),
          if (!acceptedPolicies) ...[
            const SizedBox(height: 10),
            Text(
              'Please accept the privacy and terms requirements to enable login.',
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.error,
                fontWeight: FontWeight.w600,
              ),
            ),
          ],
          const Spacer(),
          const Divider(),
          const SizedBox(height: 14),
          Text(
            'Protected by Google OAuth. Your workspace stays local unless you '
            'choose to connect cloud-backed AutoByTaste features.',
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}

class _PolicyLink extends StatelessWidget {
  const _PolicyLink({required this.label, required this.onTap});

  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      child: Text(
        label,
        style: TextStyle(
          color: Theme.of(context).colorScheme.primary,
          fontWeight: FontWeight.w800,
          decoration: TextDecoration.underline,
        ),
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
          Icon(icon, size: 16, color: const Color(0xFF7DD3FC)),
          const SizedBox(width: 7),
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

class _CodingMatrixBackdrop extends StatelessWidget {
  const _CodingMatrixBackdrop();

  @override
  Widget build(BuildContext context) {
    const snippets = [
      'const agent = build();',
      'git diff --review',
      'await taste.ship()',
      '<AutoByTaste />',
      'plan → code → test',
      'context.add(repo)',
      'run agents --safe',
      'deploy when green',
    ];
    return Opacity(
      opacity: 0.34,
      child: GridView.builder(
        physics: const NeverScrollableScrollPhysics(),
        padding: const EdgeInsets.all(10),
        gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
          maxCrossAxisExtent: 170,
          mainAxisExtent: 34,
          mainAxisSpacing: 10,
          crossAxisSpacing: 12,
        ),
        itemCount: 96,
        itemBuilder: (context, index) => Text(
          snippets[index % snippets.length],
          overflow: TextOverflow.fade,
          softWrap: false,
          style: TextStyle(
            color: index.isEven
                ? const Color(0xFF22D3EE)
                : const Color(0xFF86EFAC),
            fontFamily: 'monospace',
            fontSize: 12,
            fontWeight: FontWeight.w700,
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
