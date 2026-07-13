// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'dart:async';

import 'package:flutter/services.dart';

class TasteCodeDeepLinkBridge {
  TasteCodeDeepLinkBridge({MethodChannel? channel})
      : _channel = channel ?? TasteCodeDeepLinkBridge.channel,
        _testLinks = null;

  TasteCodeDeepLinkBridge.test(Stream<String> links)
      : _channel = null,
        _testLinks = links;

  static const MethodChannel channel = MethodChannel('tastecode/deeplink');

  final MethodChannel? _channel;
  final Stream<String>? _testLinks;
  final StreamController<String> _linksController =
      StreamController<String>.broadcast();
  bool _started = false;

  Stream<String> get links => _testLinks ?? _linksController.stream;

  Future<List<String>> start() async {
    if (_started) {
      return const [];
    }
    _started = true;
    final channel = _channel;
    if (channel == null) {
      return const [];
    }
    channel.setMethodCallHandler(_handleMethodCall);
    try {
      final links = await channel.invokeListMethod<String>('listen');
      return (links ?? const <String>[])
          .map((link) => link.trim())
          .where((link) => link.isNotEmpty)
          .toList();
    } on MissingPluginException {
      return const [];
    }
  }

  Future<dynamic> _handleMethodCall(MethodCall call) async {
    if (call.method == 'onLink') {
      final link = call.arguments?.toString().trim() ?? '';
      if (link.isNotEmpty && !_linksController.isClosed) {
        _linksController.add(link);
      }
      return null;
    }
    throw MissingPluginException('Unknown deep link method ${call.method}');
  }

  void dispose() {
    _channel?.setMethodCallHandler(null);
    if (!_linksController.isClosed) {
      _linksController.close();
    }
  }
}
