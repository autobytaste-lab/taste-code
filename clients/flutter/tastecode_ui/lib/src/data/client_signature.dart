// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Provides Flutter client signature computation for HMAC-SHA256 request
// authentication. Each request sent to the TasteCode runtime includes a
// signature that proves the request originated from the trusted Flutter UI.

import 'dart:convert';
import 'dart:math';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';

/// Configuration values loaded from Flutter build-time definitions.
class FlutterClientConfig {
  /// The client ID identifying this Flutter app instance.
  final String clientId;

  /// The shared secret used for HMAC-SHA256 signature computation.
  final String clientSecret;

  /// Whether client signature enforcement is active on the server.
  final bool enforcementEnabled;

  /// Maximum age (in seconds) of a signed request before rejection.
  final int timestampToleranceSeconds;

  const FlutterClientConfig({
    required this.clientId,
    required this.clientSecret,
    this.enforcementEnabled = false,
    this.timestampToleranceSeconds = 60,
  });

  /// Whether client identity is configured.
  bool get configured => clientId.isNotEmpty && clientSecret.isNotEmpty;
}

/// Compile-time defaults for fromEnvironment values.
const String _kClientId = String.fromEnvironment('TASTECODE_CLIENT_ID', defaultValue: '');
const String _kClientSecret = String.fromEnvironment('TASTECODE_CLIENT_SECRET', defaultValue: '');
const bool _kEnforcementEnabled = bool.fromEnvironment('TASTECODE_REQUIRE_FLUTTER_CLIENT', defaultValue: false);

/// Creates the Flutter client config from build-time dart-define values.
///
/// To build with client signature support:
///   flutter build ... --dart-define=TASTECODE_CLIENT_ID=... --dart-define=TASTECODE_CLIENT_SECRET=...
FlutterClientConfig flutterClientConfig() {
  return FlutterClientConfig(
    clientId: _kClientId,
    clientSecret: _kClientSecret,
    enforcementEnabled: _kEnforcementEnabled,
    timestampToleranceSeconds: const int.fromEnvironment('TASTECODE_FLUTTER_TIMESTAMP_TOLERANCE_SECONDS', defaultValue: 60),
  );
}

/// A computed signature payload that is attached to HTTP requests.
class ClientSignature {
  /// The client ID that signed this request.
  final String clientId;

  /// The HTTP path that was signed.
  final String path;

  /// Unix epoch timestamp in seconds.
  final int timestamp;

  /// Random nonce (hex-encoded) to prevent replay attacks.
  final String nonce;

  /// HMAC-SHA256 signature (hex-encoded).
  final String signature;

  /// Creates a new client signature for the given path.
  factory ClientSignature({
    required String clientId,
    required String clientSecret,
    required String path,
    int? timestamp,
    String? nonce,
  }) {
    final now = timestamp ?? DateTime.now().millisecondsSinceEpoch ~/ 1000;
    final randomNonce = nonce ?? _randomHex(16);

    // signing input: "clientId:path:timestamp:nonce"
    final signingInput = '$clientId:$path:$now:$randomNonce';
    final hmac = _computeHmac(clientSecret, signingInput);

    return ClientSignature._(
      clientId: clientId,
      path: path,
      timestamp: now,
      nonce: randomNonce,
      signature: hmac,
    );
  }

  ClientSignature._({
    required this.clientId,
    required this.path,
    required this.timestamp,
    required this.nonce,
    required this.signature,
  });

  /// Returns headers to attach to an HTTP request.
  Map<String, String> toHeaders() {
    return {
      'X-TasteCode-Client-ID': clientId,
      'X-TasteCode-Client-Timestamp': timestamp.toString(),
      'X-TasteCode-Client-Nonce': nonce,
      'X-TasteCode-Client-Signature': signature,
    };
  }

  /// Whether this signature is still valid (not expired).
  bool isValid(int toleranceSeconds) {
    final age = DateTime.now().millisecondsSinceEpoch ~/ 1000 - timestamp;
    return age >= 0 && age <= toleranceSeconds;
  }

  @override
  String toString() => 'ClientSignature(clientId=$clientId, path=$path, timestamp=$timestamp)';
}

/// Computes HMAC-SHA256 of [data] using [key].
String _computeHmac(String key, String data) {
  final keyBytes = utf8.encode(key);
  final dataBytes = utf8.encode(data);
  final hmacSha256 = Hmac(sha256, keyBytes);
  final digest = hmacSha256.convert(dataBytes);
  return digest.toString();
}

/// Generates a random hex string of [length] characters.
String _randomHex(int length) {
  final bytes = Uint8List(length ~/ 2);
  final random = Random.secure();
  for (int i = 0; i < bytes.length; i++) {
    bytes[i] = random.nextInt(256);
  }
  return base64Url.encode(bytes).replaceAll('=', '').substring(0, length);
}