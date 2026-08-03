// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

/// Data models for the TasteCode licensing system.
///
/// These mirror the JSON shapes returned by the local runtime's
/// `/api/license/*` endpoints (see go/internal/webui/license_handlers.go) and
/// the cloud SaaS payment/licensing service used by production builds. The
/// Flutter client never verifies license signatures itself — that is the
/// runtime's job, using an embedded public key. The client only displays
/// status and submits activation or subscription metadata.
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
  bool get premiumUnlocked =>
      this == LicenseState.licensed || this == LicenseState.grace;

  /// Whether the activation gate should be shown (i.e. the user must do
  /// something before they can use the app).
  bool get requiresActivation =>
      this == LicenseState.unlicensed || this == LicenseState.expired;
}

enum SubscriptionState {
  active,
  trialing,
  pastDue,
  canceled,
  incomplete,
  unpaid,
  none,
  unknown;

  static SubscriptionState fromString(String? value) {
    switch ((value ?? '').trim().toLowerCase()) {
      case 'active':
        return SubscriptionState.active;
      case 'trialing':
      case 'trial':
        return SubscriptionState.trialing;
      case 'past_due':
      case 'past-due':
        return SubscriptionState.pastDue;
      case 'canceled':
      case 'cancelled':
        return SubscriptionState.canceled;
      case 'incomplete':
        return SubscriptionState.incomplete;
      case 'unpaid':
        return SubscriptionState.unpaid;
      case 'none':
      case '':
        return SubscriptionState.none;
      default:
        return SubscriptionState.unknown;
    }
  }

  bool get canUseApp => this == active || this == trialing;

  String get label => switch (this) {
        SubscriptionState.active => 'Active',
        SubscriptionState.trialing => 'Trial',
        SubscriptionState.pastDue => 'Past due',
        SubscriptionState.canceled => 'Canceled',
        SubscriptionState.incomplete => 'Incomplete',
        SubscriptionState.unpaid => 'Unpaid',
        SubscriptionState.none => 'Not subscribed',
        SubscriptionState.unknown => 'Unknown',
      };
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
    this.subscriptionState = SubscriptionState.unknown,
    this.subscriptionId = '',
    this.customerId = '',
    this.billingEmail = '',
    this.phoneVerified = false,
    this.phoneNumber = '',
    this.checkoutUrl = '',
    this.billingPortalUrl = '',
    this.activationKeyHint = '',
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

  /// SaaS subscription/payment metadata. The runtime may proxy these from the
  /// AutoByTaste/Supercomputer payment service (Stripe-compatible checkout,
  /// billing portal, phone verification, and subscription entitlement status).
  final SubscriptionState subscriptionState;
  final String subscriptionId;
  final String customerId;
  final String billingEmail;
  final bool phoneVerified;
  final String phoneNumber;
  final String checkoutUrl;
  final String billingPortalUrl;
  final String activationKeyHint;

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

    final subscription = _jsonMap(json['subscription']);
    final billing = _jsonMap(json['billing']);
    final phone = _jsonMap(json['phone']);

    return LicenseStatus(
      state: LicenseState.fromString(json['state']?.toString()),
      hasLicense: json['hasLicense'] == true,
      enforcement: json['enforcement'] == true,
      plan: json['plan']?.toString() ??
          subscription['plan']?.toString() ??
          billing['plan']?.toString() ??
          '',
      seatId: json['seatId']?.toString() ?? '',
      deviceId: json['deviceId']?.toString() ?? '',
      features: features,
      expiresAt:
          parseTime(json['expiresAt'] ?? subscription['currentPeriodEnd']),
      graceUntil: parseTime(json['graceUntil']),
      refreshAfter: parseTime(json['refreshAfter']),
      serverTime: parseTime(json['serverTime']),
      deviceThumbprint: json['deviceThumbprint']?.toString() ?? '',
      deviceFingerprintHash: json['deviceFingerprintHash']?.toString() ?? '',
      error: json['error']?.toString() ?? '',
      subscriptionState: SubscriptionState.fromString(
        json['subscriptionState']?.toString() ??
            subscription['state']?.toString() ??
            subscription['status']?.toString(),
      ),
      subscriptionId: json['subscriptionId']?.toString() ??
          subscription['id']?.toString() ??
          '',
      customerId: json['customerId']?.toString() ??
          subscription['customerId']?.toString() ??
          billing['customerId']?.toString() ??
          '',
      billingEmail: json['billingEmail']?.toString() ??
          subscription['email']?.toString() ??
          billing['email']?.toString() ??
          '',
      phoneVerified: json['phoneVerified'] == true ||
          phone['verified'] == true ||
          subscription['phoneVerified'] == true,
      phoneNumber: json['phoneNumber']?.toString() ??
          phone['number']?.toString() ??
          subscription['phoneNumber']?.toString() ??
          '',
      checkoutUrl: json['checkoutUrl']?.toString() ??
          billing['checkoutUrl']?.toString() ??
          '',
      billingPortalUrl: json['billingPortalUrl']?.toString() ??
          billing['portalUrl']?.toString() ??
          '',
      activationKeyHint: json['activationKeyHint']?.toString() ?? '',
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

class LicenseCheckoutSessionRequest {
  const LicenseCheckoutSessionRequest({
    this.email = '',
    this.phoneNumber = '',
    this.plan = 'pro',
  });

  final String email;
  final String phoneNumber;
  final String plan;

  Map<String, dynamic> toJson() => {
        if (email.trim().isNotEmpty) 'email': email.trim(),
        if (phoneNumber.trim().isNotEmpty) 'phone_number': phoneNumber.trim(),
        if (plan.trim().isNotEmpty) 'plan': plan.trim(),
      };
}

class LicenseCheckoutSession {
  const LicenseCheckoutSession({
    required this.url,
    this.id = '',
    this.provider = '',
  });

  final String url;
  final String id;
  final String provider;

  factory LicenseCheckoutSession.fromJson(Map<String, dynamic> json) =>
      LicenseCheckoutSession(
        url: json['url']?.toString() ?? json['checkoutUrl']?.toString() ?? '',
        id: json['id']?.toString() ?? json['sessionId']?.toString() ?? '',
        provider: json['provider']?.toString() ?? '',
      );
}

class PhoneVerificationRequest {
  const PhoneVerificationRequest({required this.phoneNumber});

  final String phoneNumber;

  Map<String, dynamic> toJson() => {'phone_number': phoneNumber.trim()};
}

class PhoneVerificationConfirmRequest {
  const PhoneVerificationConfirmRequest({
    required this.phoneNumber,
    required this.code,
  });

  final String phoneNumber;
  final String code;

  Map<String, dynamic> toJson() => {
        'phone_number': phoneNumber.trim(),
        'code': code.trim(),
      };
}

class PhoneVerificationResult {
  const PhoneVerificationResult({
    required this.sent,
    required this.verified,
    this.message = '',
  });

  final bool sent;
  final bool verified;
  final String message;

  factory PhoneVerificationResult.fromJson(Map<String, dynamic> json) =>
      PhoneVerificationResult(
        sent: json['sent'] == true || json['ok'] == true,
        verified: json['verified'] == true,
        message: json['message']?.toString() ?? '',
      );
}

Map<String, dynamic> _jsonMap(Object? value) {
  if (value is Map<String, dynamic>) return value;
  if (value is Map) return value.cast<String, dynamic>();
  return <String, dynamic>{};
}
