import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('signed out shows auth shell instead of runtime UI',
      (tester) async {
    final controller = _FakeAuthController(
      const TasteCodeAuthState(AuthStateKind.signedOut),
    );

    await tester.pumpWidget(MaterialApp(
      home: AuthGate(
        controller: controller,
        child: const Text('Runtime UI'),
      ),
    ));

    expect(find.text('Sign in to TasteCode'), findsOneWidget);
    expect(find.text('Runtime UI'), findsNothing);
  });

  testWidgets('authenticated shows runtime UI', (tester) async {
    final controller = _FakeAuthController(
      const TasteCodeAuthState(AuthStateKind.authenticated),
    );

    await tester.pumpWidget(MaterialApp(
      home: AuthGate(
        controller: controller,
        child: const Text('Runtime UI'),
      ),
    ));

    expect(find.text('Runtime UI'), findsOneWidget);
  });

  testWidgets('auth error offers retry', (tester) async {
    final controller = _FakeAuthController(
      const TasteCodeAuthState(
        AuthStateKind.authError,
        message: 'Could not sign in',
      ),
    );

    await tester.pumpWidget(MaterialApp(
      home: AuthGate(
        controller: controller,
        child: const Text('Runtime UI'),
      ),
    ));

    expect(find.text('Could not sign in'), findsOneWidget);
    await tester.tap(find.text('Retry'));
    expect(controller.retryCount, 1);
  });

  testWidgets('sign-in buttons call matching Clerk provider ids',
      (tester) async {
    final controller = _FakeAuthController(
      const TasteCodeAuthState(AuthStateKind.signedOut),
    );

    await tester.pumpWidget(MaterialApp(
      home: AuthGate(
        controller: controller,
        child: const Text('Runtime UI'),
      ),
    ));

    await tester.tap(find.text('Continue with GitHub'));

    expect(controller.signInProviders, ['github']);
  });

  testWidgets('account bar shows account and signs out', (tester) async {
    final controller = _FakeAuthController(
      const TasteCodeAuthState(
        AuthStateKind.authenticated,
        account: ClerkAccount(id: 'user_1', email: 'person@example.com'),
      ),
    );

    await tester.pumpWidget(MaterialApp(
      home: Scaffold(body: AuthAccountBar(controller: controller)),
    ));

    expect(find.text('person@example.com'), findsOneWidget);
    await tester.tap(find.text('Sign out'));
    expect(controller.logoutCount, 1);
  });
}

class _FakeAuthController extends ChangeNotifier implements AuthGateController {
  _FakeAuthController(this._state);

  TasteCodeAuthState _state;
  int retryCount = 0;
  int logoutCount = 0;
  final List<String> signInProviders = [];

  @override
  TasteCodeAuthState get state => _state;

  set state(TasteCodeAuthState next) {
    _state = next;
    notifyListeners();
  }

  @override
  Future<void> logout() async {
    logoutCount += 1;
  }

  @override
  Future<void> retryExchange() async {
    retryCount += 1;
  }

  @override
  Future<void> signIn(String provider) async {
    signInProviders.add(provider);
  }
}
