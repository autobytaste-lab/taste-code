import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  test('summarizeToolInput extracts file paths from JSON input', () {
    expect(summarizeToolInput('{"path":"lib/main.dart"}'), 'lib/main.dart');
  });

  test('RuntimeEvent parses streamed text events', () {
    final event = RuntimeEvent.fromJson({
      'type': 'text',
      'text': 'hello',
    });
    expect(event.type, 'text');
    expect(event.text, 'hello');
  });
}
