// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

/// Data models for the TasteCode licensing system.
///
/// These mirror the JSON shapes returned by the local runtime's
/// `/api/license/*` endpoints (see go/internal/webui/license_handlers.go).
/// The Flutter client never verifies license signatures itself — that is the
/// runtime's job, using an embedded public key. The client only displays
/// status and submits activation keys.
library;

/// The high-level license state reported by the runtime.
///
/// Mirrors `license.LicenseStateKind` on the Go side, plus the synthetic
/// [disabled] and [unknown] values the client uses before the first status
/// fetch completes or when enforcement is off.
enum LicenseState {
  /// The license is valid and premium features are unlocked.
  licensed,

  /// The hard expiry has passed but the offline-grace window is still open.
  /// Premium features work but the user should reconnect soon.
  grace,

  /// The license exists but both expiry and grace have passed.
  expired,

  /// No license is present; the app shows the activation gate.
  unlicensed,

  /// Licensing is disabled on this runtime (development builds). The gate is
  /// not shown and all features are available.
  disabled,

  /// The client has not yet fetched status from the runtime.
  unknown;

  static LicenseState fromString(String? value) {
    switch (value) {
      case 'licensed':
        return LicenseState.licensed;
      case 'grace':
        return LicenseState.grace;
      case 'expired':
        return LicenseState.expired;
      case 'unlicensed':
        return LicenseState.unlicensed;
      case 'disabled':
        return LicenseState.disabled;
      default:
        return LicenseState.unknown;
    }
  }

  /// Whether premium features are usable in this state.
  bool get premiumUnlocked => this == LicenseState.licensed || this == LicenseState.grace;

  /// Whether the activation gate should be shown (i.e. the user must do
  /// something before they can use the app).
  bool get requiresActivation =>
      this == LicenseState.unlicensed || this == LicenseState.expired;
}

/// A snapshot of the license status returned by GET /api/license/status.
class LicenseStatus {
  LicenseStatus({
    required this.state,
    required this.hasLicense,
    required this.enforcement,
    this.plan = '',
    this.seatId = '',
    this.deviceId = '',
    this.features = const [],
    this.expiresAt,
    this.graceUntil,
    this.refreshAfter,
    this.serverTime,
    this.deviceThumbprint = '',
    this.deviceFingerprintHash = '',
    this.error = '',
  });

  final LicenseState state;
  final bool hasLicense;
  final bool enforcement;

  final String plan;
  final String seatId;
  final String deviceId;
  final List<String> features;
  final DateTime? expiresAt;
  final DateTime? graceUntil;
  final DateTime? refreshAfter;
  final DateTime? serverTime;

  /// The local device's public-key thumbprint. Shown in the activation UI so
  /// the operator knows what to bind an out-of-band license to.
  final String deviceThumbprint;
  final String deviceFingerprintHash;
  final String error;

  factory LicenseStatus.fromJson(Map<String, dynamic> json) {
    DateTime? parseTime(Object? v) {
      final s = v?.toString() ?? '';
      if (s.isEmpty) return null;
      return DateTime.tryParse(s)?.toUtc();
    }

    final featuresRaw = json['features'];
    List<String> features;
    if (featuresRaw is List) {
      features = featuresRaw.map((e) => e.toString()).toList(growable: false);
    } else {
      features = const [];
    }

    return LicenseStatus(
      state: LicenseState.fromString(json['state']?.toString()),
      hasLicense: json['hasLicense'] == true,
      enforcement: json['enforcement'] == true,
      plan: json['plan']?.toString() ?? '',
      seatId: json['seatId']?.toString() ?? '',
      deviceId: json['deviceId']?.toString() ?? '',
      features: features,
      expiresAt: parseTime(json['expiresAt']),
      graceUntil: parseTime(json['graceUntil']),
      refreshAfter: parseTime(json['refreshAfter']),
      serverTime: parseTime(json['serverTime']),
      deviceThumbprint: json['deviceThumbprint']?.toString() ?? '',
      deviceFingerprintHash: json['deviceFingerprintHash']?.toString() ?? '',
      error: json['error']?.toString() ?? '',
    );
  }
}

/// A request to activate a license. Sent to POST /api/license/activate.
class LicenseActivationRequest {
  const LicenseActivationRequest(this.activationKey);

  /// Either a pasted signed license token (local-only mode) or a short
  /// activation code exchangeable with the licensing server.
  final String activationKey;

  Map<String, dynamic> toJson() => {'activation_key': activationKey};
}
