import 'dart:typed_data';

/// Reads bytes from a browser object URL created by record_web.
///
/// Native builds never receive browser blob URLs from the recorder, so this
/// fallback intentionally reports unsupported usage.
Future<Uint8List> readWebAudioBlobUrl(String url) {
  throw UnsupportedError('Browser audio blobs are only available on web');
}

/// Releases a browser object URL created by record_web.
void revokeWebAudioBlobUrl(String url) {}

/// Plays synthesized speech bytes using browser audio APIs.
///
/// Native builds use audioplayers directly instead.
Future<void> playWebSynthesizedWavBytes(Uint8List bytes) {
  throw UnsupportedError('Browser audio playback is only available on web');
}
