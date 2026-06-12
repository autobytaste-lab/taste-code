part of '../tastecode_ui.dart';

Future<void> playSynthesizedWavBytes(
    AudioPlayer audioPlayer, Uint8List bytes) async {
  if (kIsWeb) {
    await audioPlayer.play(BytesSource(bytes));
    return;
  }

  // On macOS/iOS, audioplayers' BytesSource is materialized as an
  // extensionless cache file, e.g. Library/Caches/.../e5407. AVPlayer can fail
  // to infer WAV content from that path and reject it with
  // AVPlayerItem.Status.failed. Persist the bytes to a .wav file so the native
  // player has both a recognizable extension and MIME type.
  final stamp = DateTime.now().microsecondsSinceEpoch;
  final file = io.File(
    '${io.Directory.systemTemp.path}/tastecode_synthesized_speech_$stamp.wav',
  );
  await file.writeAsBytes(bytes, flush: true);
  await audioPlayer.play(DeviceFileSource(file.path, mimeType: 'audio/wav'));
}
