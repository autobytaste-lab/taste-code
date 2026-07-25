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
                onSignIn: (controller as TasteCodeAuthController).signInWithGoogle,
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

/// A sign-in view that shows only the Google OAuth sign-in button.
///
/// This view is shown when the auth mode is configured for Google OAuth only.
class GoogleSignInView extends StatelessWidget {
  const GoogleSignInView({super.key, required this.onSignIn});

  final Future<void> Function() onSignIn;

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
                    'Sign in with Google',
                    textAlign: TextAlign.center,
                    style: Theme.of(context).textTheme.headlineSmall,
                  ),
                  const SizedBox(height: 12),
                  Text(
                    'Use your Google account to connect to this local runtime.',
                    textAlign: TextAlign.center,
                    style: Theme.of(context).textTheme.bodyMedium,
                  ),
                  const SizedBox(height: 24),
                  FilledButton.icon(
                    onPressed: () => onSignIn(),
                    icon: const Icon(Icons.login, size: 18),
                    label: const Text('Sign in with Google'),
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
                      validator: (value) => (value == null ||
                              value.trim().isEmpty)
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
                      validator: (value) =>
                          (value == null || value.isEmpty)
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
