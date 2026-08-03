// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

/// Controller for managing Google Workspace OAuth connections.
///
/// This controller handles the full OAuth 2.0 PKCE flow:
/// 1. Check status
/// 2. Initiate authorization (get auth URL)
/// 3. Exchange authorization code for tokens
/// 4. Clear tokens
class GoogleWorkspaceOAuthController extends ChangeNotifier {
  GoogleWorkspaceOAuthController({
    required this.api,
    required this.clientId,
    required this.clientSecret,
  });

  final TasteCodeApi api;
  final String clientId;
  final String clientSecret;

  GoogleOAuthStatusResponse? _status;
  GoogleOAuthStatusResponse? get status => _status;

  bool _loading = false;
  bool get loading => _loading;

  String? _error;
  String? get error => _error;

  GoogleOAuthInitiateResponse? _initiateResponse;
  GoogleOAuthInitiateResponse? get initiateResponse => _initiateResponse;

  /// Check the current OAuth status from the runtime.
  Future<void> checkStatus() async {
    _loading = true;
    _error = null;
    notifyListeners();

    try {
      _status = await api.googleOAuthStatusWithResponse(clientId);
    } catch (e) {
      _error = e.toString();
      _status = null;
    } finally {
      _loading = false;
      notifyListeners();
    }
  }

  /// Initiate the OAuth authorization flow.
  ///
  /// Returns the authorization URL to open in a browser.
  Future<String?> initiateOAuth({
    List<String>? scopes,
  }) async {
    _loading = true;
    _error = null;
    _initiateResponse = null;
    notifyListeners();

    try {
      final resolvedScopes = scopes ?? GoogleOAuthScopes.workspaceAuthoring;
      _initiateResponse = await api.googleOAuthInitiate(
        clientId: clientId,
        clientSecret: clientSecret,
        scopes: resolvedScopes,
      );

      return _initiateResponse?.authorizationUrl;
    } catch (e) {
      _error = e.toString();
      _initiateResponse = null;
      return null;
    } finally {
      _loading = false;
      notifyListeners();
    }
  }

  /// Exchange an authorization code for tokens.
  ///
  /// This is called after the user completes the OAuth flow in a browser
  /// and is redirected back with an authorization code.
  Future<GoogleOAuthExchangeResult?> exchangeCode({
    required String code,
  }) async {
    final initiateResponse = _initiateResponse;
    if (initiateResponse == null) {
      _error =
          'No OAuth initiation found. Please start a new authorization flow.';
      notifyListeners();
      return null;
    }

    _loading = true;
    _error = null;
    notifyListeners();

    try {
      final result = await api.googleOAuthExchange(
        code: code,
        state: initiateResponse.state,
        codeVerifier: initiateResponse.codeVerifier,
        redirectUri: initiateResponse.redirectUri,
        clientId: clientId,
        clientSecret: clientSecret,
      );

      // Refresh status after successful exchange
      if (result.authenticated) {
        await checkStatus();
      }

      return result;
    } catch (e) {
      _error = e.toString();
      return null;
    } finally {
      _loading = false;
      notifyListeners();
    }
  }

  /// Clear stored OAuth tokens.
  Future<bool> clearTokens({String? tokenPath}) async {
    _loading = true;
    _error = null;
    notifyListeners();

    try {
      final result = await api.googleOAuthClear(tokenPath: tokenPath);
      if (result.cleared) {
        await checkStatus();
        return true;
      } else {
        _error = result.error ?? 'Failed to clear tokens.';
        return false;
      }
    } catch (e) {
      _error = e.toString();
      return false;
    } finally {
      _loading = false;
      notifyListeners();
    }
  }

  /// Check if the user is authenticated with Google Workspace.
  bool get isAuthenticated => _status?.authenticated ?? false;

  /// Check if the OAuth configuration exists.
  bool get isConfigured => _status?.configured ?? false;

  /// Check if the current token is expired.
  bool get isExpired => _status?.expired ?? false;

  /// Check if there's a refresh token available.
  bool get hasRefreshToken => _status?.hasRefreshToken ?? false;

  /// Check if the user info is available.
  GoogleOAuthUserInfo? get userInfo => _status?.userInfo;

  /// Check if scopes are available.
  List<String>? get scopes => _status?.scopes;
}
