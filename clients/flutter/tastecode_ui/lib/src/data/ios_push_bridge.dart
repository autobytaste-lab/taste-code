import 'package:flutter/services.dart';

class IosPushBridge {
  IosPushBridge({MethodChannel? channel})
      : _channel = channel ?? IosPushBridge.channel;

  static const MethodChannel channel = MethodChannel('tastecode/ios_push');

  final MethodChannel _channel;

  Future<String> requestDeviceToken() async {
    try {
      final token = await _channel.invokeMethod<String>('requestDeviceToken');
      return token?.trim() ?? '';
    } on MissingPluginException {
      return '';
    } on PlatformException {
      rethrow;
    }
  }
}
