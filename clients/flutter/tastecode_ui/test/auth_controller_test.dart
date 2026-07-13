import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('TasteCodeAuthController', () {
    test('starts signedOut when Clerk has no session', () async {
      final clerk = _FakeClerkAuthClient(hasSession: false);
      final store = _FakeRuntimeTokenStore('stale');
      final api = _FakeRuntimeAuthApi();
      final controller = TasteCodeAuthController(
        clerk: clerk,
        tokenStore: store,
        apiFactory: (_) => api,
      );

      await controller.start();

      expect(controller.state.kind, AuthStateKind.signedOut);
      expect(store.savedToken, isNull);
      expect(api.exchangeCount, 0);
    });

    test('exchanges Clerk JWT and becomes authenticated', () async {
      final clerk = _FakeClerkAuthClient(
        hasSession: true,
        sessionToken: 'clerk.jwt.value',
      );
      final store = _FakeRuntimeTokenStore();
      final api = _FakeRuntimeAuthApi();
      final controller = TasteCodeAuthController(
        clerk: clerk,
        tokenStore: store,
        apiFactory: (_) => api,
      );

      await controller.start();

      expect(controller.state.kind, AuthStateKind.authenticated);
      expect(controller.state.account?.email, 'person@example.com');
      expect(api.exchangedToken, 'clerk.jwt.value');
      expect(store.savedToken, 'tcsess_test');
    });

    test('expired runtime token triggers re-exchange', () async {
      final clerk = _FakeClerkAuthClient(
        hasSession: true,
        sessionToken: 'clerk.jwt.value',
      );
      final store = _FakeRuntimeTokenStore('expired_runtime');
      final api = _FakeRuntimeAuthApi(authMeReturnsAuthenticated: false);
      final controller = TasteCodeAuthController(
        clerk: clerk,
        tokenStore: store,
        apiFactory: (_) => api,
      );

      await controller.start();

      expect(api.fetchAuthStateCount, 1);
      expect(api.exchangeCount, 1);
      expect(store.savedToken, 'tcsess_test');
      expect(controller.state.kind, AuthStateKind.authenticated);
    });

    test('logout clears runtime token and signs out Clerk', () async {
      final clerk = _FakeClerkAuthClient(hasSession: true);
      final store = _FakeRuntimeTokenStore('tcsess_test');
      final api = _FakeRuntimeAuthApi();
      final controller = TasteCodeAuthController(
        clerk: clerk,
        tokenStore: store,
        apiFactory: (_) => api,
      );

      await controller.logout();

      expect(store.savedToken, isNull);
      expect(clerk.signedOut, isTrue);
      expect(api.logoutCount, 1);
      expect(controller.state.kind, AuthStateKind.signedOut);
    });

    test('exchange error enters authError without token text', () async {
      final clerk = _FakeClerkAuthClient(
        hasSession: true,
        sessionToken: 'clerk.jwt.secret',
      );
      final store = _FakeRuntimeTokenStore();
      final api = _FakeRuntimeAuthApi(exchangeThrows: true);
      final controller = TasteCodeAuthController(
        clerk: clerk,
        tokenStore: store,
        apiFactory: (_) => api,
      );

      await controller.start();

      expect(controller.state.kind, AuthStateKind.authError);
      expect(controller.state.message, isNot(contains('clerk.jwt')));
      expect(controller.state.message, isNot(contains('secret')));
      expect(store.savedToken, isNull);
    });
  });
}

class _FakeClerkAuthClient implements ClerkAuthClient {
  _FakeClerkAuthClient({
    required this.hasSession,
    this.sessionToken = 'clerk.jwt.value',
  });

  bool hasSession;
  String? sessionToken;
  bool signedOut = false;

  @override
  Future<ClerkAccount?> currentAccount() async => const ClerkAccount(
        id: 'clerk_user_1',
        email: 'person@example.com',
        displayName: 'Person',
      );

  @override
  Future<String?> currentSessionToken() async => sessionToken;

  @override
  Future<bool> hasActiveSession() async => hasSession;

  @override
  Future<void> signInWithProvider(String provider) async {
    hasSession = true;
    sessionToken = 'clerk.jwt.value';
  }

  @override
  Future<void> signOut() async {
    signedOut = true;
    hasSession = false;
    sessionToken = null;
  }
}

class _FakeRuntimeTokenStore implements RuntimeTokenStore {
  _FakeRuntimeTokenStore([this.savedToken]);

  String? savedToken;

  @override
  Future<void> clear() async {
    savedToken = null;
  }

  @override
  Future<String?> read() async => savedToken;

  @override
  Future<void> write(String token) async {
    final trimmed = token.trim();
    savedToken = trimmed.isEmpty ? null : trimmed;
  }
}

class _FakeRuntimeAuthApi implements RuntimeAuthApi {
  _FakeRuntimeAuthApi({
    this.authMeReturnsAuthenticated = true,
    this.exchangeThrows = false,
  });

  final bool authMeReturnsAuthenticated;
  final bool exchangeThrows;
  int fetchAuthStateCount = 0;
  int exchangeCount = 0;
  int logoutCount = 0;
  String exchangedToken = '';

  @override
  Future<RuntimeAuthExchangeResult> exchangeClerkToken(String token) async {
    exchangeCount += 1;
    exchangedToken = token;
    if (exchangeThrows) {
      throw StateError('exchange failed for $token');
    }
    final now = DateTime.utc(2026, 5, 12, 12).toIso8601String();
    return RuntimeAuthExchangeResult.fromJson({
      'token': 'tcsess_test',
      'session': {
        'id': 'sess_1',
        'user_id': 'user_1',
        'identity_id': 'ident_1',
        'provider': 'clerk',
        'expires_at': now,
      },
      'user': {
        'id': 'user_1',
        'primary_email': 'person@example.com',
        'display_name': 'Person',
      },
      'identity': {
        'id': 'ident_1',
        'user_id': 'user_1',
        'provider': 'clerk',
        'provider_subject': 'clerk_user_1',
        'email': 'person@example.com',
        'email_verified': true,
        'display_name': 'Person',
      },
    });
  }

  @override
  Future<RuntimeAuthState> fetchAuthState() async {
    fetchAuthStateCount += 1;
    return RuntimeAuthState(authenticated: authMeReturnsAuthenticated);
  }

  @override
  Future<void> logoutRuntimeAuth() async {
    logoutCount += 1;
  }

  @override
  void dispose() {}
}
