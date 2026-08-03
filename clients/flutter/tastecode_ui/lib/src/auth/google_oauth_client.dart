// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;
import 'package:url_launcher/url_launcher.dart';

/// Represents a Google OAuth token.
class GoogleOAuthToken {
  GoogleOAuthToken({
    required this.accessToken,
    required this.refreshToken,
    required this.expiresAt,
    required this.scopes,
  });

  final String accessToken;
  final String refreshToken;
  final DateTime expiresAt;
  final List<String> scopes;

  bool get isExpired => DateTime.now().isAfter(expiresAt);

  Map<String, dynamic> toJson() => {
        'access_token': accessToken,
        'refresh_token': refreshToken,
        'expires_at': expiresAt.toIso8601String(),
        'scopes': scopes,
      };

  factory GoogleOAuthToken.fromJson(Map<String, dynamic> json) {
    return GoogleOAuthToken(
      accessToken: json['access_token'] as String,
      refreshToken: json['refresh_token'] as String,
      expiresAt: DateTime.parse(json['expires_at'] as String),
      scopes: List<String>.from(json['scopes'] as List<dynamic>),
    );
  }
}

/// Service for handling Google Workspace OAuth 2.0 PKCE flow.
///
/// This service manages:
/// - PKCE code verifier and challenge generation
/// - OAuth authorization URL generation
/// - Token exchange
/// - Token refresh
/// - Browser-based OAuth flow
class GoogleOAuthClient extends ChangeNotifier {
  GoogleOAuthClient({
    required this.clientId,
    required this.clientSecret,
    required this.apiBaseUrl,
  });

  final String clientId;
  final String clientSecret;
  final String apiBaseUrl;

  String? _codeVerifier;
  String? _state;
  String? _redirectUri;
  GoogleOAuthToken? _token;

  GoogleOAuthStatus? _status;
  GoogleOAuthStatus? get status => _status;

  bool _loading = false;
  bool get loading => _loading;

  String? _error;
  String? get error => _error;

  /// Generate a random string for PKCE code verifier
  String _generateCodeVerifier() {
    final random = Random.secure();
    final bytes = Uint8List(64);
    for (int i = 0; i < 64; i++) {
      bytes[i] = random.nextInt(256);
    }
    return base64UrlEncode(bytes).replaceAll('=', '');
  }

  /// Generate PKCE code challenge from verifier
  Future<String> _generateCodeChallenge(String codeVerifier) async {
    final bytes = utf8.encode(codeVerifier);
    final digest = sha256.convert(bytes);
    return base64UrlEncode(digest.bytes).replaceAll('=', '');
  }

  /// Check OAuth status
  Future<void> checkStatus() async {
    _loading = true;
    _error = null;
    notifyListeners();

    try {
      final uri = Uri.parse(
        '$apiBaseUrl/api/google-workspace/oauth/status',
      ).replace(queryParameters: {'client_id': clientId});

      final response = await http.get(uri);
      if (response.statusCode == 200) {
        _status = GoogleOAuthStatus.fromJson(jsonDecode(response.body));
      } else {
        throw Exception('Failed to check OAuth status: ${response.statusCode}');
      }
    } catch (e) {
      _error = e.toString();
      _status = null;
    } finally {
      _loading = false;
      notifyListeners();
    }
  }

  /// Initiate OAuth flow and open browser
  Future<bool> initiateOAuth({List<String>? scopes}) async {
    _loading = true;
    _error = null;
    notifyListeners();

    try {
      // Generate PKCE verifier and challenge
      _codeVerifier = _generateCodeVerifier();
      final codeChallenge = await _generateCodeChallenge(_codeVerifier!);
      _state = _generateRandomState();
      _redirectUri = 'http://localhost:9876/oauth/callback';

      // Build authorization URL
      final authorizeUrl = Uri.parse(
        'https://accounts.google.com/o/oauth2/v2/auth',
      ).replace(
        queryParameters: {
          'client_id': clientId,
          'redirect_uri': _redirectUri!,
          'response_type': 'code',
          'scope': (scopes ?? GoogleOAuthScopes.minimal).join(' '),
          'access_type': 'offline',
          'prompt': 'consent',
          'code_challenge': codeChallenge,
          'code_challenge_method': 'S256',
          'state': _state!,
        },
      );

      // Open browser
      final uri = Uri.parse(authorizeUrl.toString());
      if (await canLaunchUrl(uri)) {
        await launchUrl(uri, mode: LaunchMode.externalApplication);
      } else {
        throw Exception('Could not launch browser for OAuth');
      }

      return true;
    } catch (e) {
      _error = e.toString();
      return false;
    } finally {
      _loading = false;
      notifyListeners();
    }
  }

  /// Exchange authorization code for tokens
  Future<bool> exchangeCode(String code) async {
    if (_codeVerifier == null || _state == null || _redirectUri == null) {
      _error = 'No OAuth session found. Please start a new flow.';
      notifyListeners();
      return false;
    }

    _loading = true;
    _error = null;
    notifyListeners();

    try {
      final response = await http.post(
        Uri.parse('https://oauth2.googleapis.com/token'),
        headers: {'Content-Type': 'application/x-www-form-urlencoded'},
        body: {
          'code': code,
          'grant_type': 'authorization_code',
          'client_id': clientId,
          'client_secret': clientSecret,
          'redirect_uri': _redirectUri!,
          'code_verifier': _codeVerifier!,
          'state': _state!,
        },
      );

      if (response.statusCode == 200) {
        final data = jsonDecode(response.body);
        _token = GoogleOAuthToken(
          accessToken: data['access_token'] as String,
          refreshToken: data['refresh_token'] as String,
          expiresAt: DateTime.now().add(
            Duration(seconds: data['expires_in'] ?? 3600),
          ),
          scopes: List<String>.from((data['scope'] as String).split(' ')),
        );

        // Refresh status after successful exchange
        await checkStatus();
        return true;
      } else {
        throw Exception(
          'Token exchange failed: ${response.statusCode} - ${response.body}',
        );
      }
    } catch (e) {
      _error = e.toString();
      return false;
    } finally {
      _loading = false;
      notifyListeners();
    }
  }

  /// Refresh access token using refresh token
  Future<bool> refreshToken() async {
    if (_token == null || _token!.refreshToken.isEmpty) {
      _error = 'No refresh token available';
      notifyListeners();
      return false;
    }

    _loading = true;
    _error = null;
    notifyListeners();

    try {
      final response = await http.post(
        Uri.parse('https://oauth2.googleapis.com/token'),
        headers: {'Content-Type': 'application/x-www-form-urlencoded'},
        body: {
          'grant_type': 'refresh_token',
          'client_id': clientId,
          'client_secret': clientSecret,
          'refresh_token': _token!.refreshToken,
        },
      );

      if (response.statusCode == 200) {
        final data = jsonDecode(response.body);
        _token = GoogleOAuthToken(
          accessToken: data['access_token'] as String,
          refreshToken: data['refresh_token'] != null
              ? data['refresh_token'] as String
              : _token!.refreshToken,
          expiresAt: DateTime.now().add(
            Duration(seconds: data['expires_in'] ?? 3600),
          ),
          scopes: List<String>.from((data['scope'] as String).split(' ')),
        );
        return true;
      } else {
        throw Exception(
          'Token refresh failed: ${response.statusCode} - ${response.body}',
        );
      }
    } catch (e) {
      _error = e.toString();
      return false;
    } finally {
      _loading = false;
      notifyListeners();
    }
  }

  /// Clear all tokens
  Future<bool> clearTokens() async {
    _loading = true;
    _error = null;
    notifyListeners();

    try {
      final response = await http.post(
        Uri.parse('$apiBaseUrl/api/google-workspace/oauth/clear'),
        headers: {'Content-Type': 'application/json'},
        body: jsonEncode({'client_id': clientId}),
      );

      if (response.statusCode == 200) {
        _token = null;
        await checkStatus();
        return true;
      } else {
        throw Exception('Failed to clear tokens: ${response.statusCode}');
      }
    } catch (e) {
      _error = e.toString();
      return false;
    } finally {
      _loading = false;
      notifyListeners();
    }
  }

  /// Get access token for API calls
  GoogleOAuthToken? get token => _token;

  /// Check if currently authenticated
  bool get isAuthenticated => _token != null && !_token!.isExpired;

  /// Check if token is expired
  bool get isTokenExpired => _token == null || _token!.isExpired;

  /// Check if there's a refresh token
  bool get hasRefreshToken => _token != null && _token!.refreshToken.isNotEmpty;

  /// Handle OAuth callback with authorization code
  Future<bool> handleCallback(String code) async {
    if (code.isEmpty) {
      _error = 'No authorization code received';
      notifyListeners();
      return false;
    }
    return exchangeCode(code);
  }

  /// Generate a random state parameter
  String _generateRandomState() {
    final random = Random.secure();
    final bytes = Uint8List(32);
    for (int i = 0; i < 32; i++) {
      bytes[i] = random.nextInt(256);
    }
    return base64UrlEncode(bytes).replaceAll('=', '');
  }
}

/// OAuth status information
class GoogleOAuthStatus {
  GoogleOAuthStatus({
    required this.configured,
    required this.authenticated,
    required this.expired,
    required this.hasRefreshToken,
    required this.tokenPath,
    this.userInfo,
    this.scopes,
    this.error,
  });

  factory GoogleOAuthStatus.fromJson(Map<String, dynamic> json) {
    return GoogleOAuthStatus(
      configured: json['configured'] ?? false,
      authenticated: json['authenticated'] ?? false,
      expired: json['expired'] ?? false,
      hasRefreshToken: json['has_refresh_token'] ?? false,
      tokenPath: json['token_path'] ?? '',
      userInfo: json['user_info'] != null
          ? OAuthUserInfo.fromJson(json['user_info'])
          : null,
      scopes: List<String>.from(json['scopes'] ?? []),
      error: json['error'],
    );
  }

  final bool configured;
  final bool authenticated;
  final bool expired;
  final bool hasRefreshToken;
  final String tokenPath;
  final OAuthUserInfo? userInfo;
  final List<String>? scopes;
  final String? error;
}

/// User information from Google OAuth
class OAuthUserInfo {
  OAuthUserInfo({
    required this.id,
    required this.email,
    required this.verifiedEmail,
    required this.name,
    required this.givenName,
    required this.familyName,
    required this.picture,
    required this.locale,
  });

  factory OAuthUserInfo.fromJson(Map<String, dynamic> json) {
    return OAuthUserInfo(
      id: json['id'] ?? '',
      email: json['email'] ?? '',
      verifiedEmail: json['verified_email'] ?? false,
      name: json['name'] ?? '',
      givenName: json['given_name'] ?? '',
      familyName: json['family_name'] ?? '',
      picture: json['picture'] ?? '',
      locale: json['locale'] ?? 'en',
    );
  }

  final String id;
  final String email;
  final bool verifiedEmail;
  final String name;
  final String givenName;
  final String familyName;
  final String picture;
  final String locale;
}

/// Google OAuth scopes
class GoogleOAuthScopes {
  static const String driveReadonly =
      'https://www.googleapis.com/auth/drive.readonly';
  static const String gmailReadonly =
      'https://www.googleapis.com/auth/gmail.readonly';
  static const String calendarReadonly =
      'https://www.googleapis.com/auth/calendar.readonly';
  static const String driveFull = 'https://www.googleapis.com/auth/drive';
  static const String spreadsheets =
      'https://www.googleapis.com/auth/spreadsheets';
  static const String documents = 'https://www.googleapis.com/auth/documents';
  static const String gmailFull =
      'https://www.googleapis.com/auth/gmail.modify';
  static const String calendarFull = 'https://www.googleapis.com/auth/calendar';
  static const String profile =
      'https://www.googleapis.com/auth/userinfo.profile';
  static const String email = 'https://www.googleapis.com/auth/userinfo.email';

  static const List<String> readOnly = [
    driveReadonly,
    gmailReadonly,
    calendarReadonly,
    profile,
    email,
  ];

  static const List<String> workspaceAuthoring = [
    driveFull,
    spreadsheets,
    documents,
    profile,
    email,
  ];

  static const List<String> fullAccess = [
    driveFull,
    spreadsheets,
    documents,
    gmailFull,
    calendarFull,
    profile,
    email,
  ];

  static const List<String> minimal = [
    profile,
    email,
  ];
}
