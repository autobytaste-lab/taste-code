// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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
