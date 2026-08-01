// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'package:flutter/foundation.dart';
import 'package:google_sign_in/google_sign_in.dart';

import '../data/runtime_models.dart';
import 'clerk_auth_client.dart';
import 'google_oauth_client.dart' as google_oauth;
import 'google_oauth_token_store.dart';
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
    this.runtimeToken = '',
  });

  final AuthStateKind kind;
  final ClerkAccount? account;
  final String message;
  final String runtimeToken;
}

abstract class RuntimeAuthApi {
  Future<RuntimeAuthState> fetchAuthState();
  Future<RuntimeAuthExchangeResult> exchangeClerkToken(String token);
  Future<RuntimeAuthExchangeResult> exchangeGoogleToken({
    required String idToken,
    required String accessToken,
  });
  Future<void> logoutRuntimeAuth();

  /// Releases any underlying HTTP resources. Implementations that own an
  /// [http.Client] (e.g. [TasteCodeRuntimeAuthApi]) override this; the default
  /// is a no-op so other implementations are not forced to comply.
  void dispose() {}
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
  Future<RuntimeAuthExchangeResult> exchangeGoogleToken({
    required String idToken,
    required String accessToken,
  }) =>
      _api.exchangeGoogleToken(idToken: idToken, accessToken: accessToken);

  @override
  Future<void> logoutRuntimeAuth() => _api.logoutRuntimeAuth();

  /// Releases the underlying [http.Client]. The factory creates a fresh
  /// [TasteCodeApi] (and thus a new HTTP client) per call, so each one must be
  /// disposed to avoid leaking connection pools across auth refreshes.
  @override
  void dispose() => _api.dispose();
}

enum AuthMode { clerk, password, google }

typedef RuntimeAuthApiFactory = RuntimeAuthApi Function(String? runtimeToken);

abstract class AuthGateController extends Listenable {
  TasteCodeAuthState get state;
  Future<void> signIn(String provider);
  Future<void> retryExchange();
  Future<void> logout();
}

class TasteCodeAuthController extends ChangeNotifier
    implements AuthGateController {
  TasteCodeAuthController({
    required this.clerk,
    required this.apiFactory,
    required this.tokenStore,
    required this.googleOAuthClient,
    required this.googleTokenStore,
    required this.googleSignIn,
    this.authMode = AuthMode.clerk,
    this.baseApi,
  });

  final ClerkAuthClient clerk;
  final RuntimeAuthApiFactory apiFactory;
  final RuntimeTokenStore tokenStore;
  final google_oauth.GoogleOAuthClient googleOAuthClient;
  final GoogleOAuthTokenStore googleTokenStore;
  final GoogleSignIn googleSignIn;
  final AuthMode authMode;
  final TasteCodeApi? baseApi;

  TasteCodeAuthState _state =
      const TasteCodeAuthState(AuthStateKind.checkingAuth);
  @override
  TasteCodeAuthState get state => _state;

  Future<void> start() async {
    _set(const TasteCodeAuthState(AuthStateKind.checkingAuth));

    // Password auth mode: check for stored token.
    if (authMode == AuthMode.password) {
      await _startPassword();
      return;
    }

    // Google OAuth mode: check for stored Google token.
    if (authMode == AuthMode.google) {
      await _startGoogle();
      return;
    }

    // Clerk auth mode.
    final hasSession = await clerk.hasActiveSession();
    if (!hasSession) {
      await _safeClearToken();
      _set(const TasteCodeAuthState(AuthStateKind.signedOut));
      return;
    }

    final runtimeToken = await tokenStore.read();
    if (runtimeToken != null) {
      final api = apiFactory(runtimeToken);
      try {
        final authState = await api.fetchAuthState();
        if (authState.authenticated) {
          _set(TasteCodeAuthState(
            AuthStateKind.authenticated,
            account: await clerk.currentAccount(),
            runtimeToken: runtimeToken,
          ));
          return;
        }
      } catch (_) {
        // A stale or rejected runtime token is replaced by a fresh Clerk exchange.
      } finally {
        // apiFactory builds a fresh TasteCodeApi (and http.Client) per call;
        // release it so the connection pool isn't leaked on every auth check.
        api.dispose();
      }
    }

    await _exchangeCurrentClerkToken();
  }

  Future<void> _startGoogle() async {
    try {
      final runtimeToken = await tokenStore.read();
      if (runtimeToken != null && runtimeToken.trim().isNotEmpty) {
        final api = apiFactory(runtimeToken);
        try {
          final authState = await api.fetchAuthState();
          if (authState.authenticated) {
            _set(TasteCodeAuthState(
              AuthStateKind.authenticated,
              account: _accountFromRuntimeAuthState(authState),
              runtimeToken: runtimeToken,
            ));
            return;
          }
        } catch (_) {
          // A stale or rejected runtime token is replaced by a fresh Google
          // exchange below if a reusable Google access token is available.
        } finally {
          api.dispose();
        }
      }

      await googleTokenStore.load().timeout(const Duration(seconds: 5));
      final googleToken = googleTokenStore.token;
      if (googleToken != null &&
          !googleToken.isExpired &&
          googleToken.accessToken.isNotEmpty) {
        final exchangeApi = apiFactory(null);
        try {
          final result = await exchangeApi.exchangeGoogleToken(
            idToken: '',
            accessToken: googleToken.accessToken,
          );

          if (result.token.isNotEmpty) {
            await tokenStore.write(result.token);
            _set(TasteCodeAuthState(
              AuthStateKind.authenticated,
              account: _accountFromRuntimeExchangeResult(result),
              runtimeToken: result.token,
            ));
            return;
          }
        } catch (_) {
          // Stale Google token — clear and show sign-in.
        } finally {
          exchangeApi.dispose();
        }
      }
      await _safeClearToken();
      _set(const TasteCodeAuthState(AuthStateKind.signedOut));
    } catch (_) {
      await _safeClearToken();
      _set(const TasteCodeAuthState(AuthStateKind.signedOut));
    }
  }

  ClerkAccount? _accountFromRuntimeAuthState(RuntimeAuthState authState) {
    return _accountFromRuntimeUserIdentity(
      user: authState.user,
      identity: authState.identity,
    );
  }

  ClerkAccount _accountFromRuntimeExchangeResult(
      RuntimeAuthExchangeResult result) {
    return _accountFromRuntimeUserIdentity(
          user: result.user,
          identity: result.identity,
        ) ??
        const ClerkAccount(id: '', displayName: 'User');
  }

  ClerkAccount? _accountFromRuntimeUserIdentity({
    required RuntimeAuthUser? user,
    required RuntimeAuthIdentity? identity,
  }) {
    if (user == null && identity == null) {
      return null;
    }
    final email = user?.primaryEmail.trim().isNotEmpty == true
        ? user!.primaryEmail.trim()
        : identity?.email.trim().isNotEmpty == true
            ? identity!.email.trim()
            : identity?.providerSubject.trim().contains('@') == true
                ? identity!.providerSubject.trim()
                : '';
    final displayName = user?.displayName.trim().isNotEmpty == true
        ? user!.displayName.trim()
        : identity?.displayName.trim().isNotEmpty == true
            ? identity!.displayName.trim()
            : email.isNotEmpty
                ? email.split('@').first
                : 'User';
    return ClerkAccount(
      id: user?.id.trim().isNotEmpty == true
          ? user!.id.trim()
          : identity?.providerSubject.trim() ?? '',
      email: email,
      displayName: displayName,
      avatarUrl: identity?.avatarUrl ?? '',
    );
  }

  Future<void> _startPassword() async {
    try {
      final storedToken =
          await tokenStore.read().timeout(const Duration(seconds: 5));
      if (storedToken != null && storedToken.trim().isNotEmpty) {
        try {
          final authState = await baseApi!
              .withRuntimeAuthToken(storedToken)
              .fetchAuthState()
              .timeout(const Duration(seconds: 10));
          if (authState.authenticated) {
            final displayName =
                authState.user?.displayName.trim().isNotEmpty == true
                    ? authState.user!.displayName.trim()
                    : 'Admin';
            _set(TasteCodeAuthState(
              AuthStateKind.authenticated,
              account: ClerkAccount(
                id: authState.user?.id ?? 'admin',
                displayName: displayName,
                email: authState.user?.primaryEmail ?? '',
              ),
              runtimeToken: storedToken,
            ));
            return;
          }
        } catch (_) {
          // Stale token — clear and show sign-in.
        }
        await _safeClearToken();
      }
      _set(const TasteCodeAuthState(AuthStateKind.signedOut));
    } catch (_) {
      // If token store read or anything else hangs, fall back to signedOut
      // rather than staying stuck at checkingAuth.
      await _safeClearToken();
      _set(const TasteCodeAuthState(AuthStateKind.signedOut));
    }
  }

  Future<void> _safeClearToken() async {
    try {
      await tokenStore.clear().timeout(const Duration(seconds: 3));
    } catch (_) {
      // Best-effort clear; don't block the UI.
    }
    // Also clear Google OAuth tokens
    try {
      await googleTokenStore.clear();
    } catch (_) {}
    // Sign out from Google Sign-In if available
    try {
      await googleSignIn.signOut();
    } catch (_) {}
  }

  @override
  Future<void> signIn(String provider) async {
    if (authMode == AuthMode.password) {
      // Password auth uses signInWithPassword instead.
      return;
    }
    if (authMode == AuthMode.google && provider.toLowerCase() == 'google') {
      await signInWithGoogle();
      return;
    }
    try {
      await clerk.signInWithProvider(provider.trim());
    } catch (_) {
      _set(const TasteCodeAuthState(
        AuthStateKind.authError,
        message: 'Clerk native sign-in is not configured for this build.',
      ));
      return;
    }
    await _exchangeCurrentClerkToken();
  }

  /// Sign in with username and password (password auth mode).
  Future<void> signInWithPassword(String username, String password) async {
    if (username.trim().isEmpty || password.trim().isEmpty) {
      _set(const TasteCodeAuthState(
        AuthStateKind.authError,
        message: 'Username and password are required.',
      ));
      return;
    }
    _set(const TasteCodeAuthState(AuthStateKind.exchangingToken));
    final api = baseApi!;
    try {
      final result = await api.loginWithAdminPassword(
        username: username,
        password: password,
      );
      final token = result.token.trim();
      if (token.isEmpty) {
        _set(const TasteCodeAuthState(
          AuthStateKind.authError,
          message: 'The runtime returned an empty token.',
        ));
        return;
      }
      await tokenStore.write(token);
      _set(TasteCodeAuthState(
        AuthStateKind.authenticated,
        account: ClerkAccount(
          id: 'admin',
          displayName: result.displayName.trim().isNotEmpty
              ? result.displayName.trim()
              : username.trim(),
        ),
        runtimeToken: token,
      ));
    } on TasteCodeApiException catch (e) {
      await _safeClearToken();
      final message = e.statusCode == 401
          ? 'Invalid username or password.'
          : 'Sign-in failed (${e.statusCode}).';
      _set(TasteCodeAuthState(AuthStateKind.authError, message: message));
    } catch (e) {
      await _safeClearToken();
      final detail = e.toString();
      final message = detail.contains('TasteCodeApiException') ||
              detail.contains('SocketException') ||
              detail.contains('Connection refused') ||
              detail.contains('Failed host lookup') ||
              detail.contains('TimeoutException')
          ? 'Could not sign in. Please check your connection and retry.'
          : 'Sign-in error: $detail';
      _set(TasteCodeAuthState(AuthStateKind.authError, message: message));
    }
  }

  /// Sign in with Google OAuth using the native Google Sign-In flow.
  Future<void> signInWithGoogle() async {
    if (authMode != AuthMode.google) {
      _set(const TasteCodeAuthState(
        AuthStateKind.authError,
        message: 'Google OAuth auth mode is not enabled.',
      ));
      return;
    }

    _set(const TasteCodeAuthState(AuthStateKind.exchangingToken));

    try {
      // Trigger the Google Sign-In flow
      final GoogleSignInAccount? googleUser = await googleSignIn.signIn();

      if (googleUser == null) {
        // User cancelled the sign-in
        _set(const TasteCodeAuthState(AuthStateKind.signedOut));
        return;
      }

      // Obtain the auth details from the request.
      final GoogleSignInAuthentication googleAuth =
          await googleUser.authentication;

      // google_sign_in returns a null id_token on macOS/desktop unless
      // serverClientId is configured. The runtime verifier accepts either an
      // id_token or an access_token, so require at least one and pass empty
      // strings for whichever is missing.
      final idToken = googleAuth.idToken ?? '';
      final accessToken = googleAuth.accessToken ?? '';
      if (idToken.isEmpty && accessToken.isEmpty) {
        _set(const TasteCodeAuthState(
          AuthStateKind.authError,
          message: 'Google authentication tokens not available.',
        ));
        return;
      }

      // Exchange the Google token for a runtime token
      final exchangeApi = apiFactory(null);
      try {
        final result = await exchangeApi.exchangeGoogleToken(
          idToken: idToken,
          accessToken: accessToken,
        );

        if (result.token.isEmpty) {
          _set(const TasteCodeAuthState(
            AuthStateKind.authError,
            message: 'The runtime returned an empty token.',
          ));
          return;
        }

        // Store the Google access token for future refresh when Google
        // provides one. id_token-only responses are still valid for the
        // runtime exchange, but cannot be reused as an OAuth access token.
        if (accessToken.isNotEmpty) {
          final googleToken = google_oauth.GoogleOAuthToken(
            accessToken: accessToken,
            refreshToken: '',
            expiresAt: DateTime.now().add(const Duration(hours: 1)),
            scopes: google_oauth.GoogleOAuthScopes.minimal,
          );
          await googleTokenStore.store(googleToken);
        }

        // Store the runtime token
        await tokenStore.write(result.token);

        // Build the account info from Google user data
        _set(TasteCodeAuthState(
          AuthStateKind.authenticated,
          account: ClerkAccount(
            id: googleUser.id,
            displayName:
                googleUser.displayName ?? googleUser.email.split('@').first,
            email: googleUser.email,
            avatarUrl: googleUser.photoUrl ?? '',
          ),
          runtimeToken: result.token,
        ));
      } finally {
        exchangeApi.dispose();
      }
    } on TasteCodeApiException catch (e) {
      await _safeClearToken();
      final message = e.statusCode == 401
          ? 'Google authentication failed. Please try again.'
          : 'Sign-in failed (${e.statusCode}).';
      _set(TasteCodeAuthState(AuthStateKind.authError, message: message));
    } catch (e) {
      await _safeClearToken();
      final detail = e.toString();
      final message = detail.contains('TasteCodeApiException') ||
              detail.contains('SocketException') ||
              detail.contains('Connection refused') ||
              detail.contains('Failed host lookup') ||
              detail.contains('TimeoutException')
          ? 'Could not sign in. Please check your connection and retry.'
          : 'Sign-in error: $detail';
      _set(TasteCodeAuthState(AuthStateKind.authError, message: message));
    }
  }

  @override
  Future<void> retryExchange() async {
    if (authMode == AuthMode.password || authMode == AuthMode.google) {
      _set(const TasteCodeAuthState(AuthStateKind.signedOut));
      return;
    }
    return _exchangeCurrentClerkToken();
  }

  @override
  Future<void> logout() async {
    final token = await tokenStore.read();
    if (token != null && token.trim().isNotEmpty) {
      RuntimeAuthApi? disposable;
      try {
        if (authMode == AuthMode.password && baseApi != null) {
          await baseApi!.withRuntimeAuthToken(token).logoutRuntimeAuth();
        } else {
          disposable = apiFactory(token);
          await disposable.logoutRuntimeAuth();
        }
      } catch (_) {
        // Local sign-out must succeed even if the runtime is unavailable.
      } finally {
        disposable?.dispose();
      }
    }
    await _safeClearToken();
    if (authMode == AuthMode.clerk) {
      await clerk.signOut();
    }
    _set(const TasteCodeAuthState(AuthStateKind.signedOut));
  }

  Future<void> _exchangeCurrentClerkToken() async {
    _set(const TasteCodeAuthState(AuthStateKind.exchangingToken));
    try {
      final clerkToken = await clerk.currentSessionToken();
      if (clerkToken == null || clerkToken.trim().isEmpty) {
        await _safeClearToken();
        _set(const TasteCodeAuthState(AuthStateKind.signedOut));
        return;
      }
      final exchangeApi = apiFactory(null);
      try {
        final result = await exchangeApi.exchangeClerkToken(clerkToken);
        await tokenStore.write(result.token);
        _set(TasteCodeAuthState(
          AuthStateKind.authenticated,
          account: await clerk.currentAccount(),
          runtimeToken: result.token,
        ));
      } finally {
        exchangeApi.dispose();
      }
    } catch (_) {
      await _safeClearToken();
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
