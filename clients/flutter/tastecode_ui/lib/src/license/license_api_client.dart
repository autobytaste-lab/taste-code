// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

import 'dart:convert';

import 'package:http/http.dart' as http;

import '../data/client_signature.dart' as client_sig;
import '../data/runtime_models.dart';
import 'license_models.dart';

/// A typed client for the `/api/license/*` endpoints exposed by the local
/// TasteCode runtime.
///
/// It wraps a [TasteCodeApi] to inherit its base URL and authentication
/// (pairing token or runtime auth token). License endpoints are reachable
/// while unauthenticated (the runtime allowlists `/api/license/*`), so this
/// client works even before the user has signed in — which is necessary,
/// because activation may need to happen before auth in some deployments.
class LicenseApiClient {
  LicenseApiClient(this._api, {http.Client? client})
      : _client = client ?? http.Client();

  final TasteCodeApi _api;
  final http.Client _client;

  static const Duration _timeout = Duration(seconds: 15);

  Uri _uri(String path) => Uri.parse('${_api.baseUrl}$path');

  Map<String, String> get _headers {
    final token = _api.runtimeAuthToken.trim().isNotEmpty
        ? _api.runtimeAuthToken.trim()
        : _api.pairingToken.trim();
    final headers = <String, String>{
      'Accept': 'application/json',
      'Content-Type': 'application/json',
    };
    if (token.isNotEmpty) {
      headers['Authorization'] = 'Bearer $token';
    }
    // Attach Flutter client signature headers on every request.
    final config = client_sig.flutterClientConfig();
    if (config.configured) {
      // Extract the path (without query string) for signing.
      final path = _uri('').path;
      final sig = client_sig.ClientSignature(
        clientId: config.clientId,
        clientSecret: config.clientSecret,
        path: path,
      );
      headers.addAll(sig.toHeaders());
    }
    return headers;
  }

  /// Fetches the current license status. This is the primary call the gate
  /// uses to decide whether to show the activation screen.
  Future<LicenseStatus> fetchStatus() async {
    final response = await _client
        .get(_uri('/api/license/status'), headers: _headers)
        .timeout(_timeout);
    if (response.statusCode != 200) {
      throw LicenseApiException(response.statusCode, response.body);
    }
    return LicenseStatus.fromJson(_jsonMap(response.body));
  }

  /// Submits an activation key. On success returns the updated status; on
  /// failure throws [LicenseActivationException] with a user-facing message.
  Future<LicenseStatus> activate(LicenseActivationRequest request) async {
    final response = await _client
        .post(_uri('/api/license/activate'),
            headers: _headers, body: jsonEncode(request.toJson()))
        .timeout(_timeout);
    if (response.statusCode == 200) {
      return LicenseStatus.fromJson(_jsonMap(response.body));
    }
    throw LicenseActivationException(
      statusCode: response.statusCode,
      message: _activationMessage(response),
    );
  }

  /// Creates a payment checkout session with the SaaS billing service.
  ///
  /// Runtime implementations can proxy this to Stripe, Paddle, Lemon Squeezy,
  /// or the AutoByTaste/Supercomputer payment service. Clients tolerate 404s
  /// and may fall back to the compile-time checkout URL.
  Future<LicenseCheckoutSession> createCheckout(
    LicenseCheckoutSessionRequest request,
  ) async {
    final response = await _client
        .post(_uri('/api/license/checkout'),
            headers: _headers, body: jsonEncode(request.toJson()))
        .timeout(_timeout);
    if (response.statusCode == 200) {
      return LicenseCheckoutSession.fromJson(_jsonMap(response.body));
    }
    throw LicenseApiException(response.statusCode, response.body);
  }

  Future<PhoneVerificationResult> requestPhoneVerification(
    PhoneVerificationRequest request,
  ) async {
    final response = await _client
        .post(_uri('/api/license/phone/request'),
            headers: _headers, body: jsonEncode(request.toJson()))
        .timeout(_timeout);
    if (response.statusCode == 200) {
      return PhoneVerificationResult.fromJson(_jsonMap(response.body));
    }
    throw LicenseActivationException(
      statusCode: response.statusCode,
      message: _phoneVerificationMessage(response),
    );
  }

  Future<PhoneVerificationResult> confirmPhoneVerification(
    PhoneVerificationConfirmRequest request,
  ) async {
    final response = await _client
        .post(_uri('/api/license/phone/confirm'),
            headers: _headers, body: jsonEncode(request.toJson()))
        .timeout(_timeout);
    if (response.statusCode == 200) {
      return PhoneVerificationResult.fromJson(_jsonMap(response.body));
    }
    throw LicenseActivationException(
      statusCode: response.statusCode,
      message: _phoneVerificationMessage(response),
    );
  }

  /// Forces a refresh against the licensing server.
  Future<LicenseStatus> refresh() async {
    final response = await _client
        .post(_uri('/api/license/refresh'), headers: _headers)
        .timeout(_timeout);
    if (response.statusCode == 200) {
      return LicenseStatus.fromJson(_jsonMap(response.body));
    }
    throw LicenseApiException(response.statusCode, response.body);
  }

  /// Deactivates this device, wiping the local license and identity.
  Future<LicenseStatus> deactivate() async {
    final response = await _client
        .post(_uri('/api/license/deactivate'), headers: _headers)
        .timeout(_timeout);
    if (response.statusCode == 200) {
      return LicenseStatus.fromJson(_jsonMap(response.body));
    }
    throw LicenseApiException(response.statusCode, response.body);
  }

  /// Releases the underlying HTTP client. Call when the controller is disposed.
  void close() {
    _client.close();
  }
}

/// Generic license API error carrying the HTTP status and raw body.
class LicenseApiException implements Exception {
  LicenseApiException(this.statusCode, this.body);

  final int statusCode;
  final String body;

  @override
  String toString() => 'LicenseApiException($statusCode): $body';
}

/// Error from an activation attempt, with a message suitable for direct
/// display in the activation UI.
class LicenseActivationException implements Exception {
  LicenseActivationException({required this.statusCode, required this.message});

  final int statusCode;
  final String message;

  @override
  String toString() => message;
}

// Decode a JSON body into a Map, tolerating empty/non-JSON responses.
Map<String, dynamic> _jsonMap(String body) {
  if (body.trim().isEmpty) return <String, dynamic>{};
  final decoded = jsonDecode(body);
  if (decoded is Map<String, dynamic>) return decoded;
  if (decoded is Map) return decoded.cast<String, dynamic>();
  return <String, dynamic>{};
}

// Translate the runtime's activation error responses into a short,
// user-facing message. Mirrors the reasons emitted by
// webui/license_handlers.go writeLicenseError.
String _activationMessage(http.Response response) {
  final body = _jsonMap(response.body);
  final reason = body['reason']?.toString() ?? '';
  final error = body['error']?.toString() ?? 'Activation failed.';
  switch (reason) {
    case 'malformed_token':
    case 'bad_signature':
    case 'unknown_signing_key':
    case 'unsupported_algorithm':
      return 'This license key is invalid or has been tampered with.';
    case 'wrong_device':
      return 'This license is bound to a different device. Each license can '
          'only be used on the machine it was issued for.';
    case 'version_out_of_range':
      return 'This license does not cover the installed app version. Update '
          'the app or contact support for a renewed license.';
    case 'replayed_nonce':
      return 'This license has already been used. Each activation can only be '
          'redeemed once.';
    case 'expired':
    case 'grace_expired':
      return 'This license has expired. Renew to continue using TasteCode.';
    case 'server_unreachable':
      return 'Could not reach the TasteCode licensing server. Check your '
          'internet connection and try again.';
    default:
      return error;
  }
}

String _phoneVerificationMessage(http.Response response) {
  final body = _jsonMap(response.body);
  final error = body['error']?.toString() ?? body['message']?.toString() ?? '';
  if (error.isNotEmpty) return error;
  switch (response.statusCode) {
    case 400:
      return 'Enter a valid phone number and verification code.';
    case 429:
      return 'Too many verification attempts. Wait a moment and try again.';
    case 501:
    case 404:
      return 'Phone verification is not configured on this runtime yet.';
    default:
      return 'Could not verify the phone number. Try again.';
  }
}
