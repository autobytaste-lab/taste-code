// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

import 'dart:convert';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import 'google_oauth_client.dart';

/// Securely stores and retrieves Google OAuth tokens using platform-native
/// encrypted storage.
class GoogleOAuthTokenStore {
  GoogleOAuthTokenStore({required this.storage}) {
    _loadFuture = _read();
  }

  final FlutterSecureStorage storage;

  static const _accessTokenKey = 'google_oauth_access_token';
  static const _refreshTokenKey = 'google_oauth_refresh_token';
  static const _expiresAtKey = 'google_oauth_expires_at';
  static const _scopesKey = 'google_oauth_scopes';

  GoogleOAuthToken? _token;
  late final Future<void> _loadFuture;

  /// Returns the current stored token, or `null` if not yet loaded or
  /// expired/invalid.
  GoogleOAuthToken? get token => _token;

  /// Returns `true` when a valid, non-expired token is held in memory.
  bool get hasValidToken =>
      _token != null && !_token!.isExpired && _token!.accessToken.isNotEmpty;

  /// Waits until the initial secure-storage read has completed.
  Future<void> load() => _loadFuture;

  Future<void> _read() async {
    try {
      final accessToken = await storage.read(key: _accessTokenKey);
      final refreshToken = await storage.read(key: _refreshTokenKey);
      final expiresAtStr = await storage.read(key: _expiresAtKey);
      final scopesStr = await storage.read(key: _scopesKey);

      if (accessToken != null &&
          refreshToken != null &&
          expiresAtStr != null &&
          scopesStr != null) {
        _token = GoogleOAuthToken(
          accessToken: accessToken,
          refreshToken: refreshToken,
          expiresAt: DateTime.parse(expiresAtStr),
          scopes: (jsonDecode(scopesStr) as List<dynamic>)
              .map((scope) => scope.toString())
              .toList(),
        );
      }
    } catch (_) {
      _token = null;
    }
  }

  /// Stores a new token.
  Future<void> store(GoogleOAuthToken token) async {
    _token = token;
    await storage.write(
      key: _accessTokenKey,
      value: token.accessToken,
    );
    await storage.write(
      key: _refreshTokenKey,
      value: token.refreshToken,
    );
    await storage.write(
      key: _expiresAtKey,
      value: token.expiresAt.toIso8601String(),
    );
    await storage.write(
      key: _scopesKey,
      value: jsonEncode(token.scopes),
    );
  }

  /// Clears stored credentials.
  Future<void> clear() async {
    _token = null;
    await storage.delete(key: _accessTokenKey);
    await storage.delete(key: _refreshTokenKey);
    await storage.delete(key: _expiresAtKey);
    await storage.delete(key: _scopesKey);
  }
}
