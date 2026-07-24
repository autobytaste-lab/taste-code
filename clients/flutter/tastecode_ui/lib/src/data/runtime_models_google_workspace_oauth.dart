// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

// ============================================================
// Google Workspace OAuth Models
// ============================================================

/// Represents a Google OAuth token response.
class GoogleOAuthTokenResponse {
  GoogleOAuthTokenResponse({
    required this.accessToken,
    required this.tokenType,
    required this.expiresIn,
    required this.refreshToken,
    required this.scope,
  });

  factory GoogleOAuthTokenResponse.fromJson(Map<String, dynamic> json) {
    return GoogleOAuthTokenResponse(
      accessToken: _string(json['access_token']),
      tokenType: _string(json['token_type']),
      expiresIn: _int(json['expires_in']),
      refreshToken: _string(json['refresh_token']),
      scope: _string(json['scope']),
    );
  }

  final String accessToken;
  final String tokenType;
  final int expiresIn;
  final String refreshToken;
  final String scope;

  Map<String, dynamic> toJson() => {
        'access_token': accessToken,
        'token_type': tokenType,
        'expires_in': expiresIn,
        'refresh_token': refreshToken,
        'scope': scope,
      };
}

/// Represents the current Google OAuth status.
class GoogleOAuthStatusResponse {
  GoogleOAuthStatusResponse({
    required this.configured,
    required this.authenticated,
    required this.expired,
    required this.hasRefreshToken,
    required this.tokenPath,
    this.userInfo,
    this.scopes,
    this.error,
  });

  factory GoogleOAuthStatusResponse.fromJson(Map<String, dynamic> json) {
    return GoogleOAuthStatusResponse(
      configured: _bool(json['configured']),
      authenticated: _bool(json['authenticated']),
      expired: _bool(json['expired']),
      hasRefreshToken: _bool(json['has_refresh_token']),
      tokenPath: _string(json['token_path']),
      userInfo: json['user_info'] != null
          ? GoogleOAuthUserInfo.fromJson(_jsonMap(json['user_info']))
          : null,
      scopes: _stringList(json['scopes']),
      error: _string(json['error']),
    );
  }

  final bool configured;
  final bool authenticated;
  final bool expired;
  final bool hasRefreshToken;
  final String tokenPath;
  final GoogleOAuthUserInfo? userInfo;
  final List<String>? scopes;
  final String? error;
}

/// Represents user info from Google OAuth.
class GoogleOAuthUserInfo {
  GoogleOAuthUserInfo({
    required this.id,
    required this.email,
    required this.verifiedEmail,
    required this.name,
    required this.givenName,
    required this.familyName,
    required this.picture,
    required this.locale,
  });

  factory GoogleOAuthUserInfo.fromJson(Map<String, dynamic> json) {
    return GoogleOAuthUserInfo(
      id: _string(json['id']),
      email: _string(json['email']),
      verifiedEmail: _bool(json['verified_email']),
      name: _string(json['name']),
      givenName: _string(json['given_name']),
      familyName: _string(json['family_name']),
      picture: _string(json['picture']),
      locale: _string(json['locale']),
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

/// Represents a request to initiate Google OAuth flow.
class GoogleOAuthInitiateRequest {
  GoogleOAuthInitiateRequest({
    required this.clientId,
    required this.clientSecret,
    required this.scopes,
    this.redirectUri,
    this.state,
  });

  Map<String, dynamic> toJson() => {
        'client_id': clientId,
        'client_secret': clientSecret,
        'scopes': scopes,
        if (redirectUri != null) 'redirect_uri': redirectUri,
        if (state != null) 'state': state,
      };

  final String clientId;
  final String clientSecret;
  final List<String> scopes;
  final String? redirectUri;
  final String? state;
}

/// Represents the response from initiating Google OAuth flow.
class GoogleOAuthInitiateResponse {
  GoogleOAuthInitiateResponse({
    required this.authorizationUrl,
    required this.state,
    required this.codeVerifier,
    required this.redirectUri,
    required this.scopes,
    required this.clientId,
  });

  factory GoogleOAuthInitiateResponse.fromJson(Map<String, dynamic> json) {
    return GoogleOAuthInitiateResponse(
      authorizationUrl: _string(json['authorization_url']),
      state: _string(json['state']),
      codeVerifier: _string(json['code_verifier']),
      redirectUri: _string(json['redirect_uri']),
      scopes: _stringList(json['scopes']),
      clientId: _string(json['client_id']),
    );
  }

  final String authorizationUrl;
  final String state;
  final String codeVerifier;
  final String redirectUri;
  final List<String> scopes;
  final String clientId;
}

/// Represents a request to exchange the OAuth code.
class GoogleOAuthExchangeRequest {
  GoogleOAuthExchangeRequest({
    required this.code,
    required this.state,
    required this.codeVerifier,
    required this.redirectUri,
    required this.clientId,
    required this.clientSecret,
  });

  Map<String, dynamic> toJson() => {
        'code': code,
        'state': state,
        'code_verifier': codeVerifier,
        'redirect_uri': redirectUri,
        'client_id': clientId,
        'client_secret': clientSecret,
      };

  final String code;
  final String state;
  final String codeVerifier;
  final String redirectUri;
  final String clientId;
  final String clientSecret;
}

/// Represents the result of exchanging an OAuth code.
class GoogleOAuthExchangeResult {
  GoogleOAuthExchangeResult({
    required this.authenticated,
    required this.tokenPath,
    this.expiresAt,
    this.scopes,
    this.userInfo,
    this.error,
  });

  factory GoogleOAuthExchangeResult.fromJson(Map<String, dynamic> json) {
    return GoogleOAuthExchangeResult(
      authenticated: _bool(json['authenticated']),
      tokenPath: _string(json['token_path']),
      expiresAt: _string(json['expires_at']),
      scopes: _stringList(json['scopes']),
      userInfo: json['user_info'] != null
          ? GoogleOAuthUserInfo.fromJson(_jsonMap(json['user_info']))
          : null,
      error: _string(json['error']),
    );
  }

  final bool authenticated;
  final String tokenPath;
  final String? expiresAt;
  final List<String>? scopes;
  final GoogleOAuthUserInfo? userInfo;
  final String? error;
}

/// Represents a request to clear Google OAuth tokens.
class GoogleOAuthClearRequest {
  GoogleOAuthClearRequest({
    this.tokenPath,
  });

  Map<String, dynamic> toJson() => {
        if (tokenPath != null) 'token_path': tokenPath,
      };

  final String? tokenPath;
}

/// Represents the result of clearing OAuth tokens.
class GoogleOAuthClearResult {
  GoogleOAuthClearResult({
    required this.cleared,
    this.tokenPath,
    this.error,
  });

  factory GoogleOAuthClearResult.fromJson(Map<String, dynamic> json) {
    return GoogleOAuthClearResult(
      cleared: _bool(json['cleared']),
      tokenPath: _string(json['token_path']),
      error: _string(json['error']),
    );
  }

  final bool cleared;
  final String? tokenPath;
  final String? error;
}

/// Google OAuth scopes for common Google Workspace features.
class GoogleOAuthScopes {
  static const String driveReadonly = 'https://www.googleapis.com/auth/drive.readonly';
  static const String gmailReadonly = 'https://www.googleapis.com/auth/gmail.readonly';
  static const String calendarReadonly = 'https://www.googleapis.com/auth/calendar.readonly';
  static const String driveFull = 'https://www.googleapis.com/auth/drive';
  static const String gmailFull = 'https://www.googleapis.com/auth/gmail.modify';
  static const String calendarFull = 'https://www.googleapis.com/auth/calendar';
  static const String profile = 'https://www.googleapis.com/auth/userinfo.profile';
  static const String email = 'https://www.googleapis.com/auth/userinfo.email';

  static const List<String> readOnly = [
    driveReadonly,
    gmailReadonly,
    calendarReadonly,
    profile,
    email,
  ];

  static const List<String> fullAccess = [
    driveFull,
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