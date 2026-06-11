// ignore_for_file: avoid_web_libraries_in_flutter, deprecated_member_use

import 'dart:html' as html;
import 'dart:typed_data';

/// Reads bytes from a browser object URL created by record_web.
Future<Uint8List> readWebAudioBlobUrl(String url) async {
  final response = await html.HttpRequest.request(
    url,
    responseType: 'arraybuffer',
  );
  final buffer = response.response;
  if (buffer is ByteBuffer) {
    return Uint8List.view(buffer);
  }
  throw StateError('Unable to read microphone recording bytes');
}

/// Releases a browser object URL created by record_web.
void revokeWebAudioBlobUrl(String url) {
  html.Url.revokeObjectUrl(url);
}
