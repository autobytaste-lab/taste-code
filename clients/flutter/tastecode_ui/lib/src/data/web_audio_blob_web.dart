// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

final Set<html.AudioElement> _activeSynthesizedAudioElements =
    <html.AudioElement>{};

/// Plays synthesized speech bytes on web using an explicit audio MIME type.
///
/// The audioplayers web BytesSource path can create a blob without enough type
/// information for browser decoding, which makes valid WAV speech fail to
/// start in some browsers. Creating the object URL here with `audio/wav` keeps
/// the synthesized response decodable on web.
Future<void> playWebSynthesizedWavBytes(Uint8List bytes) async {
  final blob = html.Blob(<Object>[bytes], 'audio/wav');
  final url = html.Url.createObjectUrlFromBlob(blob);
  final audio = html.AudioElement(url)
    ..preload = 'auto'
    ..autoplay = false;

  void cleanup() {
    _activeSynthesizedAudioElements.remove(audio);
    audio.pause();
    audio.src = '';
    html.Url.revokeObjectUrl(url);
  }

  _activeSynthesizedAudioElements.add(audio);
  audio.onEnded.first.then<void>((_) => cleanup());
  audio.onError.first.then<void>((_) => cleanup());

  try {
    await audio.play();
  } catch (_) {
    cleanup();
    rethrow;
  }
}
