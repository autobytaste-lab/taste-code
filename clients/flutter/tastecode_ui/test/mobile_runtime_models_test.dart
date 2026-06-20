import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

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

  test('TasteCodeDeepLinkBridge returns queued native links', () async {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(TasteCodeDeepLinkBridge.channel,
            (call) async {
      expect(call.method, 'listen');
      return [' tastecode://install-mcp#abc ', ''];
    });
    addTearDown(() {
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(TasteCodeDeepLinkBridge.channel, null);
    });

    final bridge = TasteCodeDeepLinkBridge();
    addTearDown(bridge.dispose);

    expect(await bridge.start(), ['tastecode://install-mcp#abc']);
  });

  test('TasteCodeDeepLinkBridge test stream emits links', () async {
    final controller = StreamController<String>();
    addTearDown(controller.close);
    final bridge = TasteCodeDeepLinkBridge.test(controller.stream);

    expect(await bridge.start(), isEmpty);
    final emitted =
        expectLater(bridge.links, emits('tastecode://install-mcp#def'));
    controller.add('tastecode://install-mcp#def');
    await emitted;
  });
}
