// Integration test against a live vLLM server.
//
// Validates that RuntimeEvent.fromSseFrame correctly handles OpenAI-compatible
// SSE streams, specifically the terminal data: [DONE] marker that vLLM sends
// after the last chunk. Without the fix, [DONE] would be parsed as a spurious
// text event displayed in the UI as "extra data stream message".
//
// Usage:
//   export VLLM_INTEGRATION_URL=http://192.168.100.242:8000
//   flutter test test/vllm_stream_integration_test.dart --reporter expanded
//
// The default URL is http://192.168.100.242:8000.
// The default model is "nvidia/Qwen3.6-35B-A3B-NVFP4".

@TestOn('vm')
library;

import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

/// Reads the test URL from environment or falls back to the default.
String _testUrl() =>
    Platform.environment['VLLM_INTEGRATION_URL'] ??
    'http://192.168.100.242:8000';

/// Reads the model name from environment or falls back to the default.
String _testModel() =>
    Platform.environment['VLLM_INTEGRATION_MODEL'] ??
    'nvidia/Qwen3.6-35B-A3B-NVFP4';

/// Sends a streaming chat completions request to the vLLM server and yields
/// raw SSE frames (including the data: line and [DONE] marker when present).
Stream<String> _sseFrames(
    String baseUrl, String model, String userMessage) async* {
  final uri = Uri.parse('$baseUrl/v1/chat/completions');
  final client = HttpClient();
  try {
    final request = await client.postUrl(uri);
    request.headers.contentType = ContentType.json;
    request.write(jsonEncode({
      'model': model,
      'messages': [
        {'role': 'user', 'content': userMessage},
      ],
      'max_tokens': 100,
      'stream': true,
    }));

    final response = await request.close();
    expect(response.statusCode, 200,
        reason: 'vLLM server must be reachable and responding');

    // Read the SSE stream line by line.
    // Each SSE frame is terminated by \n\n. OpenAI-compatible SSE sends one
    // data: line per frame, separated by \n\n between frames.
    // We buffer lines and yield complete frames.
    final StringBuffer frame = StringBuffer();
    await for (final line
        in response.transform(utf8.decoder).transform(const LineSplitter())) {
      if (line.isEmpty) {
        // Empty line = end of SSE frame
        if (frame.isNotEmpty) {
          yield frame.toString();
          frame.clear();
        }
      } else {
        if (frame.isNotEmpty) frame.write('\n');
        frame.write(line);
      }
    }
    // Yield any trailing frame
    if (frame.isNotEmpty) {
      yield frame.toString();
    }
  } finally {
    client.close(force: true);
  }
}

void main() {
  group('vLLM SSE stream [DONE] marker integration', () {
    // Skip in short mode so CI doesn't require a live vLLM server.
    setUpAll(() {
      if (Platform.environment['FLUTTER_TEST_SHORT'] == 'true') {
        markTestSkipped('vLLM integration test skipped in short mode');
        return;
      }
    });

    test('parses a real vLLM streaming response without spurious [DONE] text',
        () async {
      final baseUrl = _testUrl();
      final model = _testModel();
      final seenTypes = <String>[];
      String? lastDoneType;
      int doneEventCount = 0;
      int spuriousTextCount = 0;

      await for (final frame in _sseFrames(
        baseUrl,
        model,
        'Say hello in exactly 3 words. Reply with only those 3 words.',
      )) {
        final event = RuntimeEvent.fromSseFrame(frame);
        seenTypes.add(event.type);

        // Detect the spurious-text bug: type '' with non-empty text
        if (event.type.isEmpty && event.text.isNotEmpty) {
          spuriousTextCount++;
          // Log the spurious event content for debugging
          addTearDown(() => print(
              '  Spurious event detected: type="${event.type}" text="${event.text}"'));
        }

        if (event.type == 'done') {
          doneEventCount++;
          lastDoneType = event.type;
        }
      }

      // The stream must have produced some content events
      expect(seenTypes, isNotEmpty,
          reason: 'vLLM streaming should produce at least one event');

      // There should be exactly one 'done' event from the [DONE] marker
      expect(doneEventCount, 1,
          reason: 'Exactly one done event should be emitted from [DONE]');

      // CRITICAL: There must be zero spurious text events
      expect(spuriousTextCount, 0,
          reason: 'The [DONE] fix should prevent spurious text events');

      // The last event type should be 'done'
      expect(lastDoneType, 'done',
          reason: 'The final event emitted should be the done event');

      print('  Events seen: ${seenTypes.join(', ')}');
      print('  Done events: $doneEventCount');
      print('  Spurious text events prevented: $spuriousTextCount');
    });

    test('vLLM streaming with minimal tokens produces valid done event',
        () async {
      final baseUrl = _testUrl();
      final model = _testModel();
      final events = <RuntimeEvent>[];
      int spuriousTextCount = 0;

      await for (final frame in _sseFrames(
        baseUrl,
        model,
        'hi',
      )) {
        final event = RuntimeEvent.fromSseFrame(frame);
        events.add(event);

        if (event.type.isEmpty && event.text.isNotEmpty) {
          spuriousTextCount++;
        }
      }

      // Should have events
      expect(events.length, greaterThan(0),
          reason: 'Stream should produce events');

      // Last event should be done
      expect(events.last.type, 'done', reason: 'Last event should be done');

      // Total done events should be 1 or more (we count all [DONE] markers)
      final doneEvents = events.where((e) => e.type == 'done');
      expect(doneEvents.length, greaterThanOrEqualTo(1),
          reason: 'At least one done event from [DONE] marker');

      // No spurious text
      expect(spuriousTextCount, 0, reason: 'No spurious text from [DONE]');

      print('  Total events: ${events.length}');
      print('  Done events: ${doneEvents.length}');
      print('  First event type: ${events.first.type}');
      print('  Last event type: ${events.last.type}');
    });

    test(
        'all SSE frames from real vLLM stream are parsed without spurious text',
        () async {
      final baseUrl = _testUrl();
      final model = _testModel();
      final events = <RuntimeEvent>[];
      int spuriousTextCount = 0;
      int doneEventCount = 0;

      await for (final frame in _sseFrames(
        baseUrl,
        model,
        'Count from 1 to 5. Reply with only the numbers.',
      )) {
        final event = RuntimeEvent.fromSseFrame(frame);
        events.add(event);
        // Spurious text bug: type '' with non-empty text from [DONE] parse
        if (event.type.isEmpty && event.text.isNotEmpty) {
          spuriousTextCount++;
          addTearDown(() => print(
              '  Spurious event detected: type="${event.type}" text="${event.text}"'));
        }
        if (event.type == 'done') {
          doneEventCount++;
        }
      }

      // There should be multiple frames from the real server
      expect(events.length, greaterThan(1),
          reason: 'Real vLLM streaming should produce multiple SSE frames');

      // Every frame must be either a data frame or the [DONE] done event
      expect(spuriousTextCount, 0,
          reason: 'No spurious text events from [DONE] marker');

      // Exactly one done event from the [DONE] marker
      expect(doneEventCount, 1,
          reason: 'Exactly one done event from [DONE] marker');

      // The final event must be done
      expect(events.last.type, 'done',
          reason: 'Last event should be done from [DONE] marker');

      print('  Total frames: ${events.length}');
      print('  Done events: $doneEventCount');
      print('  Spurious text: $spuriousTextCount');
      print('  First frame type: "${events.first.type}"');
      print('  Last frame type: "${events.last.type}"');
    });
    test(
        'vLLM streaming response text does not contain raw XML tool call blocks',
        () async {
      final baseUrl = _testUrl();
      final model = _testModel();
      final events = <RuntimeEvent>[];
      int xmlBlockCount = 0;
      int textPayloadCount = 0;

      // Prompt the model to use tools so it may emit <function=...> blocks.
      await for (final frame in _sseFrames(
        baseUrl,
        model,
        'List the files in the current directory using bash. '
        'Show only the command output.',
      )) {
        final event = RuntimeEvent.fromSseFrame(frame);
        events.add(event);

        // Check every non-empty text payload. vLLM may produce tool-only
        // responses for this prompt, so the contract is "no raw tool XML if
        // text is emitted", not "text must always be emitted".
        if (event.text.isNotEmpty) {
          textPayloadCount++;
          if (event.text.contains('<tool_call>') ||
              event.text.contains('</tool_call>') ||
              event.text.contains('<function=') ||
              event.text.contains('function=') ||
              event.text.contains('</function>') ||
              event.text.contains('<parameter=') ||
              event.text.contains('parameter=') ||
              event.text.contains('</parameter>')) {
            xmlBlockCount++;
            addTearDown(() => print(
                '  XML block detected in event text: "${event.text.substring(0, event.text.length.clamp(0, 120))}"'));
          }
        }
      }

      expect(events, isNotEmpty,
          reason: 'vLLM streaming should produce at least one event');

      // IMPORTANT: No raw XML blocks should appear in text events.
      // The model may emit <function=...> blocks, but they should be
      // stripped before being emitted as text events. If this test fails,
      // the XML stripping logic needs to be applied earlier in the SSE
      // event pipeline (e.g., in RuntimeEvent.fromSseFrame).
      expect(xmlBlockCount, 0,
          reason: 'Text events must not contain raw <function=...> XML blocks');

      print('  Total events: ${events.length}');
      print('  Text payload events: $textPayloadCount');
      print('  XML block occurrences: $xmlBlockCount');
    });
  });
}
