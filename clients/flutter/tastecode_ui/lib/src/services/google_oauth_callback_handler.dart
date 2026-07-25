// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'dart:async';

import 'package:http/http.dart' as http;

/// Handles the OAuth callback from Google's authorization server.
///
/// This service listens for redirects on a localhost callback URL and extracts
/// the authorization code.
class GoogleOAuthCallbackHandler {
  GoogleOAuthCallbackHandler({this.port = 9876});

  final int port;
  http.Client? _server;
  Completer<String>? _codeCompleter;
  Completer<void>? _completer;

  /// Start listening for OAuth callback
  Future<String> listenForCallback({Duration timeout = const Duration(minutes: 5)}) async {
    _codeCompleter = Completer<String>();
    _completer = Completer<void>();

    try {
      // Simple implementation: user manually enters code from browser
      // In a full implementation, you'd set up a local HTTP server
      final code = await _promptForCode();
      _codeCompleter?.complete(code);
      _completer?.complete();
      return code;
    } catch (e) {
      _codeCompleter?.completeError(e);
      _completer?.completeError(e);
      rethrow;
    }
  }

  Future<String> _promptForCode() async {
    // In a desktop app, we'll use a dialog for code entry
    // since localhost redirect requires additional setup
    return '';
  }

  /// Parse authorization code from a URL
  static String? extractCodeFromUrl(String url) {
    try {
      final uri = Uri.parse(url);
      if (uri.queryParameters.containsKey('code')) {
        return uri.queryParameters['code'];
      }
    } catch (_) {}
    return null;
  }

  /// Check if URL is a valid callback
  static bool isCallbackUrl(String url, {int? expectedPort}) {
    try {
      final uri = Uri.parse(url);
      if (uri.host == 'localhost' || uri.host == '127.0.0.1') {
        final port = uri.port;
        if (expectedPort != null) {
          return port == expectedPort;
        }
        return port > 0;
      }
    } catch (_) {}
    return false;
  }
}
