import 'package:flutter/foundation.dart';

import '../data/runtime_models.dart';
import 'clerk_auth_client.dart';
import 'runtime_token_store.dart';

enum AuthStateKind {
  checkingAuth,
  signedOut,
  exchangingToken,
  authenticated,
  authError,
}

class TasteCodeAuthState {
  const TasteCodeAuthState(
    this.kind, {
    this.account,
    this.message = '',
  });

  final AuthStateKind kind;
  final ClerkAccount? account;
  final String message;
}

abstract class RuntimeAuthApi {
  Future<RuntimeAuthState> fetchAuthState();
  Future<RuntimeAuthExchangeResult> exchangeClerkToken(String token);
  Future<void> logoutRuntimeAuth();
}

class TasteCodeRuntimeAuthApi implements RuntimeAuthApi {
  TasteCodeRuntimeAuthApi(this._api);

  final TasteCodeApi _api;

  @override
  Future<RuntimeAuthState> fetchAuthState() => _api.fetchAuthState();

  @override
  Future<RuntimeAuthExchangeResult> exchangeClerkToken(String token) =>
      _api.exchangeClerkToken(token);

  @override
  Future<void> logoutRuntimeAuth() => _api.logoutRuntimeAuth();
}

typedef RuntimeAuthApiFactory = RuntimeAuthApi Function(String? runtimeToken);

class TasteCodeAuthController extends ChangeNotifier {
  TasteCodeAuthController({
    required this.clerk,
    required this.apiFactory,
    required this.tokenStore,
  });

  final ClerkAuthClient clerk;
  final RuntimeAuthApiFactory apiFactory;
  final RuntimeTokenStore tokenStore;

  TasteCodeAuthState _state =
      const TasteCodeAuthState(AuthStateKind.checkingAuth);
  TasteCodeAuthState get state => _state;

  Future<void> start() async {
    _set(const TasteCodeAuthState(AuthStateKind.checkingAuth));
    final hasSession = await clerk.hasActiveSession();
    if (!hasSession) {
      await tokenStore.clear();
      _set(const TasteCodeAuthState(AuthStateKind.signedOut));
      return;
    }

    final runtimeToken = await tokenStore.read();
    if (runtimeToken != null) {
      try {
        final authState = await apiFactory(runtimeToken).fetchAuthState();
        if (authState.authenticated) {
          _set(TasteCodeAuthState(
            AuthStateKind.authenticated,
            account: await clerk.currentAccount(),
          ));
          return;
        }
      } catch (_) {
        // A stale or rejected runtime token is replaced by a fresh Clerk exchange.
      }
    }

    await _exchangeCurrentClerkToken();
  }

  Future<void> signIn(String provider) async {
    await clerk.signInWithProvider(provider.trim());
    await _exchangeCurrentClerkToken();
  }

  Future<void> retryExchange() => _exchangeCurrentClerkToken();

  Future<void> logout() async {
    final token = await tokenStore.read();
    if (token != null) {
      try {
        await apiFactory(token).logoutRuntimeAuth();
      } catch (_) {
        // Local sign-out must succeed even if the runtime is unavailable.
      }
    }
    await tokenStore.clear();
    await clerk.signOut();
    _set(const TasteCodeAuthState(AuthStateKind.signedOut));
  }

  Future<void> _exchangeCurrentClerkToken() async {
    _set(const TasteCodeAuthState(AuthStateKind.exchangingToken));
    try {
      final clerkToken = await clerk.currentSessionToken();
      if (clerkToken == null || clerkToken.trim().isEmpty) {
        await tokenStore.clear();
        _set(const TasteCodeAuthState(AuthStateKind.signedOut));
        return;
      }
      final result = await apiFactory(null).exchangeClerkToken(clerkToken);
      await tokenStore.write(result.token);
      _set(TasteCodeAuthState(
        AuthStateKind.authenticated,
        account: await clerk.currentAccount(),
      ));
    } catch (_) {
      await tokenStore.clear();
      _set(const TasteCodeAuthState(
        AuthStateKind.authError,
        message:
            'Could not sign in to the local TasteCode runtime. Please retry.',
      ));
    }
  }

  void _set(TasteCodeAuthState next) {
    _state = next;
    notifyListeners();
  }
}
