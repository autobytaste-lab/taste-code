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
            return _SignInView(onSignIn: controller.signIn);
          case AuthStateKind.authError:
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
