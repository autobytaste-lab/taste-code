part of '../../main.dart';

String preferredMobileRuntimeUrl(RuntimePairing? pairing,
    {required String fallback}) {
  final publicUrl = pairing?.publicUrl.trim() ?? '';
  if (publicUrl.isNotEmpty) {
    return publicUrl.replaceAll(RegExp(r'/+$'), '');
  }
  final baseUrl = pairing?.baseUrl.trim() ?? '';
  if (baseUrl.isNotEmpty) {
    return baseUrl.replaceAll(RegExp(r'/+$'), '');
  }
  return fallback.trim().replaceAll(RegExp(r'/+$'), '');
}

class MobilePushStatus {
  const MobilePushStatus({
    required this.enabled,
    required this.registered,
    required this.relayUrl,
    required this.lastError,
    required this.lastEvent,
    required this.registeredAt,
  });

  factory MobilePushStatus.fromJson(Map<String, dynamic> json) {
    return MobilePushStatus(
      enabled: _bool(json['enabled']),
      registered: _bool(json['registered']),
      relayUrl: _string(json['relayUrl']),
      lastError: _string(json['lastError']),
      lastEvent: _string(json['lastEvent']),
      registeredAt: _string(json['registeredAt']),
    );
  }

  final bool enabled;
  final bool registered;
  final String relayUrl;
  final String lastError;
  final String lastEvent;
  final String registeredAt;

  bool get degraded => enabled && (!registered || lastError.trim().isNotEmpty);
}

class MobilePushRegistration {
  const MobilePushRegistration({
    required this.deviceToken,
    this.runtimeId = '',
    this.projectId = '',
  });

  final String deviceToken;
  final String runtimeId;
  final String projectId;

  Map<String, dynamic> toJson() => {
        'deviceToken': deviceToken.trim(),
        'platform': 'ios',
        if (runtimeId.trim().isNotEmpty) 'runtimeId': runtimeId.trim(),
        if (projectId.trim().isNotEmpty) 'projectId': projectId.trim(),
      };
}
