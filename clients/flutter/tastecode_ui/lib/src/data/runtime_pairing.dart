// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
class RuntimePairing {
  RuntimePairing({
    required this.code,
    required this.token,
    required this.expiresAt,
    required this.baseUrl,
    required this.publicUrl,
    required this.lanUrls,
    required this.message,
  });

  factory RuntimePairing.fromJson(Map<String, dynamic> json) {
    return RuntimePairing(
      code: _string(json['code']),
      token: _string(json['token']),
      expiresAt: _string(json['expiresAt']),
      baseUrl: _string(json['baseUrl']),
      publicUrl: _string(json['publicUrl']),
      lanUrls: _stringList(json['lanUrls']),
      message: _string(json['message']),
    );
  }

  final String code;
  final String token;
  final String expiresAt;
  final String baseUrl;
  final String publicUrl;
  final List<String> lanUrls;
  final String message;
}

List<Object?> _list(Object? value) {
  if (value is List) {
    return value;
  }
  return const [];
}

List<String> _stringList(Object? value) {
  return _list(value).map((item) => item.toString()).toList();
}

String _string(Object? value, {String fallback = ''}) {
  if (value == null) {
    return fallback;
  }
  final text = value.toString();
  return text.isEmpty ? fallback : text;
}
