// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'package:cross_file/cross_file.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

import 'runtime_models.dart';

const MethodChannel _tasteCodeClipboardChannel =
    MethodChannel('tastecode/clipboard');

class ClipboardImagePayload {
  const ClipboardImagePayload({
    required this.bytes,
    required this.name,
    required this.mimeType,
  });

  final Uint8List bytes;
  final String name;
  final String mimeType;

  XFile toXFile() {
    return XFile.fromData(
      bytes,
      name: name,
      mimeType: mimeType,
      path: name,
    );
  }
}

Future<ClipboardImagePayload?> readClipboardImagePayload() async {
  if (kIsWeb) {
    return null;
  }
  try {
    final result = await _tasteCodeClipboardChannel.invokeMethod<Object?>(
      'readImage',
    );
    if (result is! Map) {
      return null;
    }
    final bytes = result['bytes'];
    if (bytes is! Uint8List || bytes.isEmpty) {
      return null;
    }
    final mimeType = (result['mimeType'] as String?)?.trim();
    final name = (result['name'] as String?)?.trim();
    return ClipboardImagePayload(
      bytes: bytes,
      name: firstNonEmpty([name ?? '', _clipboardImageNameForMime(mimeType)]),
      mimeType: firstNonEmpty([mimeType ?? '', 'image/png']),
    );
  } on MissingPluginException {
    return null;
  } on PlatformException {
    return null;
  }
}

String _clipboardImageNameForMime(String? mimeType) {
  switch ((mimeType ?? '').toLowerCase()) {
    case 'image/jpeg':
      return 'clipboard-image.jpg';
    case 'image/gif':
      return 'clipboard-image.gif';
    case 'image/webp':
      return 'clipboard-image.webp';
    case 'image/heic':
      return 'clipboard-image.heic';
    case 'image/tiff':
      return 'clipboard-image.tiff';
    case 'image/png':
    default:
      return 'clipboard-image.png';
  }
}
