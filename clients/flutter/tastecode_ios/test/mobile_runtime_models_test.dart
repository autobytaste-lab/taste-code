import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:tastecode_ios/main.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  test('preferredMobileRuntimeUrl prefers public pairing URL', () {
    final pairing = RuntimePairing(
      code: '123456',
      token: 'token',
      expiresAt: '2026-05-09T12:00:00Z',
      baseUrl: 'http://127.0.0.1:8765',
      publicUrl: 'https://public.example.com',
      lanUrls: const ['http://192.168.1.10:8765'],
      message: 'pair',
    );

    expect(preferredMobileRuntimeUrl(pairing, fallback: 'http://fallback'),
        'https://public.example.com');
  });

  test('preferredMobileRuntimeUrl falls back to base and fallback URL', () {
    final pairing = RuntimePairing(
      code: '123456',
      token: 'token',
      expiresAt: '2026-05-09T12:00:00Z',
      baseUrl: 'http://127.0.0.1:8765',
      publicUrl: '',
      lanUrls: const [],
      message: 'pair',
    );

    expect(preferredMobileRuntimeUrl(pairing, fallback: 'http://fallback'),
        'http://127.0.0.1:8765');
    expect(preferredMobileRuntimeUrl(null, fallback: 'http://fallback'),
        'http://fallback');
  });

  test('MobilePushStatus parses registration and degraded state', () {
    final status = MobilePushStatus.fromJson({
      'enabled': true,
      'registered': true,
      'relayUrl': 'https://push.tastecode.app',
      'lastError': '',
      'lastEvent': 'approval_needed',
      'registeredAt': '2026-05-09T12:00:00Z',
    });

    expect(status.enabled, isTrue);
    expect(status.registered, isTrue);
    expect(status.degraded, isFalse);
    expect(status.lastEvent, 'approval_needed');

    final degraded = MobilePushStatus.fromJson(
        {'enabled': true, 'registered': false, 'lastError': 'relay down'});
    expect(degraded.degraded, isTrue);
  });

  test('IosPushBridge requests APNs device token over method channel',
      () async {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(IosPushBridge.channel, (call) async {
      expect(call.method, 'requestDeviceToken');
      return 'apns-token-1';
    });
    addTearDown(() {
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(IosPushBridge.channel, null);
    });

    final bridge = IosPushBridge();
    expect(await bridge.requestDeviceToken(), 'apns-token-1');
  });

  test('IosPairingStore migrates legacy preference token to secure storage',
      () async {
    SharedPreferences.setMockInitialValues({
      'tastecode.pairedRuntimeUrl': 'https://runtime.example.com',
      'tastecode.pairedRuntimeToken': 'legacy-token',
    });
    const secureChannel = MethodChannel('tastecode/test_secure_store');
    final writes = <String, String>{};
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(secureChannel, (call) async {
      switch (call.method) {
        case 'read':
          return '';
        case 'write':
          final args = Map<String, Object?>.from(call.arguments as Map);
          writes[args['key']! as String] = args['value']! as String;
          return null;
        case 'delete':
          return null;
      }
      fail('Unexpected secure store method ${call.method}');
    });
    addTearDown(() {
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(secureChannel, null);
    });

    final store = IosPairingStore(secureChannel: secureChannel);
    final credentials = await store.load();
    final preferences = await SharedPreferences.getInstance();

    expect(credentials.baseUrl, 'https://runtime.example.com');
    expect(credentials.token, 'legacy-token');
    expect(credentials.hasPairing, isTrue);
    expect(writes['pairingToken'], 'legacy-token');
    expect(preferences.getString('tastecode.pairedRuntimeToken'), isNull);
  });

  test('IosPairingStore keeps pairing token out of preferences on save',
      () async {
    SharedPreferences.setMockInitialValues({});
    const secureChannel = MethodChannel('tastecode/test_secure_store_save');
    final writes = <String, String>{};
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(secureChannel, (call) async {
      if (call.method == 'write') {
        final args = Map<String, Object?>.from(call.arguments as Map);
        writes[args['key']! as String] = args['value']! as String;
        return null;
      }
      if (call.method == 'read') {
        final args = Map<String, Object?>.from(call.arguments as Map);
        return writes[args['key']! as String] ?? '';
      }
      if (call.method == 'delete') {
        final args = Map<String, Object?>.from(call.arguments as Map);
        writes.remove(args['key']! as String);
        return null;
      }
      fail('Unexpected secure store method ${call.method}');
    });
    addTearDown(() {
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(secureChannel, null);
    });

    final store = IosPairingStore(secureChannel: secureChannel);
    await store.save(
      baseUrl: 'https://runtime.example.com',
      token: 'secure-token',
    );
    final preferences = await SharedPreferences.getInstance();

    expect(preferences.getString('tastecode.pairedRuntimeUrl'),
        'https://runtime.example.com');
    expect(preferences.getString('tastecode.pairedRuntimeToken'), isNull);
    expect(writes['pairingToken'], 'secure-token');
  });
}
