// Live integration test against the TRELLIS.2 image-to-3D API.
//
// Usage:
//   export TASTECODE_TRELLIS_API_BASE=http://192.168.100.103:7861
//   export TASTECODE_TRELLIS_IMAGE_PATH=/path/to/input.jpg
//   flutter test test/trellis_image_to_3d_integration_test.dart --reporter expanded
//
// This test intentionally exercises the real /generate endpoint and can take
// several minutes. It verifies that the API accepts an image, returns a GLB URL,
// and that the downloaded asset is a binary glTF 2.0 file.

@TestOn('vm')
@Timeout(Duration(minutes: 45))
library;

import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:path/path.dart' as p;

String _trellisApiBase() =>
    Platform.environment['TASTECODE_TRELLIS_API_BASE'] ??
    'http://192.168.100.103:7861';

String _trellisImagePath() =>
    Platform.environment['TASTECODE_TRELLIS_IMAGE_PATH'] ??
    '/Users/dev/.openclaw/tmp/tastecode_ui_attachment_uploads_2415323583/IMG_9891.jpeg';

Uri _apiUri(String path) {
  final base = _trellisApiBase().replaceFirst(RegExp(r'/+$'), '');
  return Uri.parse('$base$path');
}

Uri _resolveFromApiBase(String maybeRelativeUrl) {
  if (maybeRelativeUrl.startsWith('http://') ||
      maybeRelativeUrl.startsWith('https://')) {
    return Uri.parse(maybeRelativeUrl);
  }
  final base = _trellisApiBase().replaceFirst(RegExp(r'/+$'), '');
  final path = maybeRelativeUrl.startsWith('/')
      ? maybeRelativeUrl
      : '/$maybeRelativeUrl';
  return Uri.parse('$base$path');
}

Future<bool> _trellisHealthReachable() async {
  try {
    final response = await http
        .get(_apiUri('/health'))
        .timeout(const Duration(seconds: 20));
    if (response.statusCode < 200 || response.statusCode >= 300) {
      return false;
    }
    final data = jsonDecode(response.body) as Map<String, dynamic>;
    return data['ok'] == true;
  } catch (_) {
    return false;
  }
}

int _littleEndianUint32(Uint8List bytes, int offset) =>
    ByteData.sublistView(bytes, offset, offset + 4).getUint32(0, Endian.little);

void _expectBinaryGlb(Uint8List bytes) {
  expect(bytes.length, greaterThanOrEqualTo(20),
      reason: 'A GLB must include the 12-byte header and at least one chunk.');
  expect(String.fromCharCodes(bytes.take(4)), 'glTF',
      reason: 'Binary GLB magic header should be glTF.');
  expect(_littleEndianUint32(bytes, 4), 2,
      reason: 'TRELLIS should return a glTF 2.0 binary asset.');

  final declaredLength = _littleEndianUint32(bytes, 8);
  expect(declaredLength, bytes.length,
      reason: 'The GLB declared length should match the downloaded bytes.');

  final firstChunkLength = _littleEndianUint32(bytes, 12);
  final firstChunkType = String.fromCharCodes(bytes.sublist(16, 20));
  expect(firstChunkLength, greaterThan(0),
      reason: 'The first GLB chunk should contain JSON metadata.');
  expect(firstChunkType, 'JSON',
      reason: 'The first GLB chunk type should be JSON.');
}

void main() {
  group('TRELLIS.2 live image-to-3D generation', () {
    test('generates a downloadable binary GLB from the uploaded image',
        () async {
      final imagePath = _trellisImagePath();
      final imageFile = File(imagePath);
      if (!await imageFile.exists()) {
        markTestSkipped('Trellis input image does not exist: $imagePath');
        return;
      }
      if (!await _trellisHealthReachable()) {
        markTestSkipped('TRELLIS API is not reachable at ${_trellisApiBase()}');
        return;
      }

      final imageBytes = await imageFile.readAsBytes();
      expect(imageBytes, isNotEmpty,
          reason: 'The uploaded image fixture must contain bytes.');

      final request = http.MultipartRequest('POST', _apiUri('/generate'))
        ..fields['resolution'] =
            Platform.environment['TASTECODE_TRELLIS_RESOLUTION'] ?? '512'
        ..fields['randomize_seed'] =
            Platform.environment['TASTECODE_TRELLIS_RANDOMIZE_SEED'] ?? 'false'
        ..fields['seed'] = Platform.environment['TASTECODE_TRELLIS_SEED'] ?? '0'
        ..fields['decimation_target'] =
            Platform.environment['TASTECODE_TRELLIS_DECIMATION_TARGET'] ?? '500000'
        ..fields['texture_size'] =
            Platform.environment['TASTECODE_TRELLIS_TEXTURE_SIZE'] ?? '2048'
        ..files.add(http.MultipartFile.fromBytes(
          'image',
          imageBytes,
          filename: p.basename(imagePath),
        ));

      final stopwatch = Stopwatch()..start();
      final streamed =
          await request.send().timeout(const Duration(minutes: 40));
      final response = await http.Response.fromStream(streamed);
      stopwatch.stop();

      expect(response.statusCode, inInclusiveRange(200, 299),
          reason: 'TRELLIS /generate should succeed. Body: ${response.body}');

      final data = jsonDecode(response.body) as Map<String, dynamic>;
      final glbUrl = data['glb_url']?.toString() ?? '';
      expect(glbUrl, isNotEmpty,
          reason: 'TRELLIS /generate should return glb_url. Body: $data');

      final glbUri = _resolveFromApiBase(glbUrl);
      final glbResponse =
          await http.get(glbUri).timeout(const Duration(minutes: 2));
      expect(glbResponse.statusCode, inInclusiveRange(200, 299),
          reason: 'Generated GLB URL must be downloadable: $glbUri');
      _expectBinaryGlb(glbResponse.bodyBytes);

      final outputPath = p.join(
        Directory.systemTemp.path,
        'trellis-generated-${DateTime.now().millisecondsSinceEpoch}.glb',
      );
      await File(outputPath).writeAsBytes(glbResponse.bodyBytes);

      print('TRELLIS generated GLB successfully.');
      print('  API: ${_trellisApiBase()}');
      print('  input_image: $imagePath');
      print('  glb_url: $glbUri');
      print('  glb_bytes: ${glbResponse.bodyBytes.length}');
      print('  elapsed_test_seconds: ${stopwatch.elapsed.inSeconds}');
      print('  saved_copy: $outputPath');
      if (data['elapsed_seconds'] != null) {
        print('  api_elapsed_seconds: ${data['elapsed_seconds']}');
      }
    });
  });
}
