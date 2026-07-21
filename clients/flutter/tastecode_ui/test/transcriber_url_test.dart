import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('Vietnamese transcriber API URL resolution', () {
    test('does not synthesize codes.autobytaste.uk:8767 for public web runtime',
        () {
      expect(
        transcriberApiBaseFromRuntimeUrl('https://codes.autobytaste.uk'),
        '/api/transcriber',
      );
      expect(
        transcriberApiBaseFromRuntimeUrl('https://codes.autobytaste.uk/'),
        '/api/transcriber',
      );
    });

    test('derives same-runtime proxy URL for non-public paired runtimes', () {
      expect(
        transcriberApiBaseFromRuntimeUrl('http://192.168.100.103:8765'),
        'http://192.168.100.103:8765/api/transcriber',
      );
      expect(
        transcriberApiBaseFromRuntimeUrl('http://127.0.0.1:8765'),
        'http://127.0.0.1:8765/api/transcriber',
      );
    });

    test('returns empty string for invalid or empty runtime URLs', () {
      expect(transcriberApiBaseFromRuntimeUrl(''), '');
      expect(transcriberApiBaseFromRuntimeUrl('not a url'), '');
    });
  });
}
