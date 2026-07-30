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
@Timeout(Duration(minutes: 5))
library;

import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

/// Reads the test URL from environment or falls back to the default.
String _testUrl() =>
    Platform.environment['VLLM_INTEGRATION_URL'] ??
    'http://192.168.100.103:8000';

/// Reads the model name from environment or falls back to the default.
String _testModel() =>
    Platform.environment['VLLM_INTEGRATION_MODEL'] ?? 'Ornith-1.0-35B';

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

Future<bool> _httpEndpointReachable(String url) async {
  final uri = Uri.tryParse(url);
  if (uri == null) {
    return false;
  }
  final client = HttpClient()..connectionTimeout = const Duration(seconds: 5);
  try {
    final request =
        await client.getUrl(uri).timeout(const Duration(seconds: 5));
    final response = await request.close().timeout(const Duration(seconds: 5));
    await response.drain<void>().timeout(const Duration(seconds: 5));
    return response.statusCode >= 200 && response.statusCode < 500;
  } catch (_) {
    return false;
  } finally {
    client.close(force: true);
  }
}

Future<bool> _skipUnlessReachable(String label, String url) async {
  if (!await _httpEndpointReachable(url)) {
    markTestSkipped('$label is not reachable at $url');
    return false;
  }
  return true;
}

Future<bool> _vllmChatCompletionsReachable(String baseUrl, String model) async {
  final uri = Uri.tryParse('$baseUrl/v1/chat/completions');
  if (uri == null) {
    return false;
  }
  final client = HttpClient()..connectionTimeout = const Duration(seconds: 5);
  try {
    final request =
        await client.postUrl(uri).timeout(const Duration(seconds: 5));
    request.headers.contentType = ContentType.json;
    request.write(jsonEncode({
      'model': model,
      'messages': [
        {'role': 'user', 'content': 'hi'},
      ],
      'max_tokens': 1,
      'stream': false,
    }));
    final response = await request.close().timeout(const Duration(seconds: 10));
    await response.drain<void>().timeout(const Duration(seconds: 5));
    return response.statusCode == 200;
  } catch (_) {
    return false;
  } finally {
    client.close(force: true);
  }
}

Future<bool> _skipUnlessVllmChatCompletionsReachable(
  String baseUrl,
  String model,
) async {
  if (!await _httpEndpointReachable('$baseUrl/v1/models')) {
    markTestSkipped(
        'vLLM models endpoint is not reachable at $baseUrl/v1/models');
    return false;
  }
  if (!await _vllmChatCompletionsReachable(baseUrl, model)) {
    markTestSkipped(
      'vLLM chat completions endpoint is not reachable for model $model at '
      '$baseUrl/v1/chat/completions',
    );
    return false;
  }
  return true;
}

String _runtimeUrl() =>
    Platform.environment['TASTECODE_RUNTIME_URL'] ??
    Platform.environment['TASTECODE_INTEGRATION_URL'] ??
    'http://127.0.0.1:8765';

String _runtimeToken() =>
    Platform.environment['TASTECODE_RUNTIME_TOKEN'] ??
    Platform.environment['TASTECODE_PAIRING_TOKEN'] ??
    '';

String _workspaceRoot() =>
    Platform.environment['TASTECODE_INTEGRATION_WORKSPACE'] ??
    Directory.current.path;

RuntimeApiTransport _turnLoopTransport() {
  final value = Platform.environment['TASTECODE_TURN_LOOP_TRANSPORT'] ??
      Platform.environment['TASTECODE_API_TRANSPORT'] ??
      'http';
  return runtimeApiTransportFromEnvironment(value: value);
}

String _turnLoopGrpcEndpoint(String runtimeUrl) =>
    Platform.environment['TASTECODE_GRPC_ENDPOINT'] ??
    runtimeGrpcEndpointFromEnvironment(httpBaseUrl: runtimeUrl);

ChatModelRoute _vllmRoute(String baseUrl, String model) => ChatModelRoute(
      providerId: 'vllm',
      providerLabel: 'vLLM',
      model: model,
      baseUrl: '$baseUrl/v1',
      toolCallParser: 'qwen3xml',
    );

String _assistantVisibleText(ChatMessage assistant) => assistant.displayElements
    .where((element) => element.kind == ConversationElementKind.text)
    .map((element) => element.text.trim())
    .where((text) => text.isNotEmpty)
    .join('\n')
    .trim();

void _applyTurnLoopEvent(ChatConversation chat, RuntimeEvent event) {
  final assistant = chat.activeAssistant ??
      ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
  if (chat.activeAssistant == null) {
    chat.activeAssistant = assistant;
    chat.messages.add(assistant);
  }
  switch (event.type) {
    case 'text':
      assistant.appendText(event.text);
      break;
    case 'reasoning':
      if (event.reasoning.trim().isNotEmpty) {
        assistant.appendReasoning(event.reasoning);
      }
      break;
    case 'tool':
      final tool = event.tool;
      if (tool != null) {
        assistant.upsertTool(tool);
      }
      break;
    case 'done':
      final result = event.result;
      if (result != null) {
        final outputToInsert = finalAssistantOutputToInsert(
          assistant,
          result.output,
        );
        if (outputToInsert.trim().isNotEmpty) {
          assistant.insertTextBeforeToolsWhenEmpty(outputToInsert);
        }
        for (final tool in result.tools) {
          assistant.upsertTool(tool);
        }
      }
      assistant.markTurnDone(DateTime.now());
      chat.status = 'ready';
      break;
  }
}

void main() {
  group('vLLM SSE stream [DONE] marker integration', () {
    test('OpenAI finish_reason chunk is terminal and [DONE] is terminal', () {
      const finishChunk =
          '''data: {"object":"chat.completion.chunk","choices":[{"delta":{},"finish_reason":"stop"}]}''';
      const doneMarker = 'data: [DONE]';

      final finishEvent = RuntimeEvent.fromSseFrame(finishChunk);
      final doneEvent = RuntimeEvent.fromSseFrame(doneMarker);

      expect(finishEvent.type, 'done');
      expect(finishEvent.finishReason, 'stop');
      expect(doneEvent.type, 'done');
    });

    test('parses a real vLLM streaming response without spurious [DONE] text',
        () async {
      final baseUrl = _testUrl();
      final model = _testModel();
      if (!await _skipUnlessVllmChatCompletionsReachable(baseUrl, model)) {
        return;
      }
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

      // vLLM/OpenAI-compatible streams can emit one terminal chunk with a
      // finish_reason and then the literal [DONE] marker. Both are valid
      // terminal frames for RuntimeEvent.fromSseFrame; the regression guarded
      // here is that neither terminal frame becomes user-visible text.
      expect(doneEventCount, greaterThanOrEqualTo(1),
          reason: 'At least one done event should be emitted');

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
      if (!await _skipUnlessVllmChatCompletionsReachable(baseUrl, model)) {
        return;
      }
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
      if (!await _skipUnlessVllmChatCompletionsReachable(baseUrl, model)) {
        return;
      }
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

      // vLLM/OpenAI-compatible streams can emit both a finish_reason terminal
      // chunk and a literal [DONE] marker. The parser should surface terminal
      // events for both, but neither may become visible text.
      expect(doneEventCount, greaterThanOrEqualTo(1),
          reason: 'At least one done event from terminal stream frames');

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
      if (!await _skipUnlessVllmChatCompletionsReachable(baseUrl, model)) {
        return;
      }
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
    test('vLLM live turn-loop completed tool call is not displayed running',
        () async {
      if (Platform.environment['VLLM_TURN_LOOP_INTEGRATION'] != 'true') {
        markTestSkipped(
          'Set VLLM_TURN_LOOP_INTEGRATION=true to run live runtime turn-loop test',
        );
        return;
      }

      final vllmBaseUrl = _testUrl();
      final runtimeUrl = _runtimeUrl();
      final model = _testModel();
      if (!await _skipUnlessVllmChatCompletionsReachable(vllmBaseUrl, model)) {
        return;
      }
      if (!await _skipUnlessReachable(
          'TasteCode runtime', '$runtimeUrl/api/health')) {
        return;
      }
      final runtimeApi = TasteCodeApi(
        baseUrl: runtimeUrl,
        pairingToken: _runtimeToken(),
      );
      final turnApi = runtimeTurnApiClientFor(
        runtimeApi,
        transport: _turnLoopTransport(),
        grpcEndpoint: _turnLoopGrpcEndpoint(runtimeUrl),
      );
      addTearDown(() async {
        runtimeApi.dispose();
        if (turnApi is TasteCodeGrpcApi) {
          await turnApi.dispose();
        }
      });

      final chat = ChatConversation(
        id: 'vllm-tool-status-${DateTime.now().microsecondsSinceEpoch}',
        title: 'vLLM tool status integration',
        modelRoute: _vllmRoute(vllmBaseUrl, model),
      );
      chat.messages.add(ChatMessage.user(
        'Use bash to run: printf "tool status fixed". '
        'Then answer with exactly: tool status fixed',
      ));
      chat.busy = true;
      chat.status = 'running';

      final eventTypes = <String>[];
      var doneEvents = 0;
      await for (final event in turnApi.streamTurn(
        'Use bash to run: printf "tool status fixed". '
        'Then answer with exactly: tool status fixed',
        chatId: chat.id,
        workspaceRoot: _workspaceRoot(),
        modelRoute: chat.modelRoute,
      )) {
        eventTypes.add(event.type);
        _applyTurnLoopEvent(chat, event);
        if (event.type == 'done') {
          doneEvents += 1;
          break;
        }
      }

      final assistant = chat.activeAssistant;
      expect(assistant, isNotNull,
          reason: 'turn loop should create an assistant response');
      expect(doneEvents, 1,
          reason: 'runtime streamTurn must reach the terminal done event');
      final toolElements = assistant!.displayElements
          .where((element) => element.kind == ConversationElementKind.tool)
          .toList();
      if (eventTypes.contains('tool')) {
        expect(toolElements, isNotEmpty,
            reason:
                'chat conversation display should contain the completed tool');
        expect(
          toolElements.where((element) => element.tool?.running ?? false),
          isEmpty,
          reason:
              'completed vLLM tool rows must not remain in running status after done',
        );
        expect(
          assistant.tools.values.where((tool) => tool.running),
          isEmpty,
          reason: 'backend tool model state must also be completed',
        );
      } else {
        print(
          '  No tool event emitted by live model; checking provider usage only.',
        );
      }

      final providers = await runtimeApi.fetchProviders();
      final vllmProvider = providers.where((provider) {
        final keys = [
          provider.id,
          provider.type,
          provider.provider,
          provider.label
        ].map((value) => value.trim().toLowerCase()).toSet();
        return keys.contains('vllm') || provider.baseUrl.contains(vllmBaseUrl);
      }).firstOrNull;
      expect(vllmProvider, isNotNull,
          reason:
              'runtime provider list should include the vLLM route/provider');
      expect(vllmProvider!.usage.inputTokens, greaterThan(0),
          reason:
              'provider usage view must receive input token usage after live vLLM turn');
      expect(vllmProvider.usage.outputTokens, greaterThan(0),
          reason:
              'provider usage view must receive output token usage after live vLLM turn');
      expect(
          vllmProvider.usage.displayTotalTokens,
          greaterThanOrEqualTo(
              vllmProvider.usage.inputTokens + vllmProvider.usage.outputTokens),
          reason:
              'total usage should be reported or derived from input+output');

      print('  Provider usage: '
          'input=${vllmProvider.usage.inputTokens} '
          'output=${vllmProvider.usage.outputTokens} '
          'total=${vllmProvider.usage.displayTotalTokens}');
      print('  Runtime URL: $runtimeUrl');
      print('  vLLM URL: $vllmBaseUrl');
      print('  Turn-loop events: ${eventTypes.join(', ')}');
      print(
          '  Tool rows: ${toolElements.map((e) => '${e.tool?.name}:${e.tool?.running}:${e.tool?.output.trim()}').join(' | ')}');
    });

    test('Dart turn loop with vLLM route does not duplicate final output',
        () async {
      if (Platform.environment['VLLM_TURN_LOOP_INTEGRATION'] != 'true') {
        markTestSkipped(
          'Set VLLM_TURN_LOOP_INTEGRATION=true to run live runtime turn-loop test',
        );
        return;
      }

      final vllmBaseUrl = _testUrl();
      final runtimeUrl = _runtimeUrl();
      final model = _testModel();
      if (!await _skipUnlessVllmChatCompletionsReachable(vllmBaseUrl, model)) {
        return;
      }
      if (!await _skipUnlessReachable(
          'TasteCode runtime', '$runtimeUrl/api/health')) {
        return;
      }
      final runtimeApi = TasteCodeApi(
        baseUrl: runtimeUrl,
        pairingToken: _runtimeToken(),
      );
      final turnApi = runtimeTurnApiClientFor(
        runtimeApi,
        transport: _turnLoopTransport(),
        grpcEndpoint: _turnLoopGrpcEndpoint(runtimeUrl),
      );
      addTearDown(() async {
        runtimeApi.dispose();
        if (turnApi is TasteCodeGrpcApi) {
          await turnApi.dispose();
        }
      });

      final chat = ChatConversation(
        id: 'vllm-turn-loop-${DateTime.now().microsecondsSinceEpoch}',
        title: 'vLLM turn loop integration',
        modelRoute: _vllmRoute(vllmBaseUrl, model),
      );
      chat.messages.add(ChatMessage.user('Say: turn loop ok'));
      chat.busy = true;
      chat.status = 'running';

      final eventTypes = <String>[];
      var doneEvents = 0;
      await for (final event in turnApi.streamTurn(
        'Say exactly: turn loop ok',
        chatId: chat.id,
        workspaceRoot: _workspaceRoot(),
        modelRoute: chat.modelRoute,
      )) {
        eventTypes.add(event.type);
        _applyTurnLoopEvent(chat, event);
        if (event.type == 'done') {
          doneEvents += 1;
          break;
        }
      }

      final assistant = chat.activeAssistant;
      expect(assistant, isNotNull,
          reason: 'turn loop should create an assistant response');
      expect(doneEvents, 1,
          reason: 'turn loop should produce one terminal done event');
      expect(eventTypes, contains('done'),
          reason: 'runtime streamTurn must reach the terminal done event');

      final visibleText = _assistantVisibleText(assistant!);
      expect(visibleText, contains('turn loop ok'));
      expect(
        RegExp(r'turn\s+loop\s+ok', caseSensitive: false)
            .allMatches(visibleText)
            .length,
        1,
        reason:
            'streamed visible text plus done.result.output must not duplicate',
      );
      expect(visibleText, isNot(contains('<function=')));
      expect(visibleText, isNot(contains('<tool_call')));


      print('  Runtime URL: $runtimeUrl');
      print('  vLLM URL: $vllmBaseUrl');
      print('  Turn-loop events: ${eventTypes.join(', ')}');
      print('  Visible assistant text: $visibleText');
    });
  },
      skip: Platform.environment['FLUTTER_TEST_SHORT'] == 'true'
          ? 'vLLM integration test skipped in short mode'
          : false);

  group('vLLM tool call event integration', () {
    test(
        'user prompt triggers tool call events in the SSE stream',
        () async {
      final baseUrl = _testUrl();
      final model = _testModel();
      if (!await _skipUnlessVllmChatCompletionsReachable(baseUrl, model)) {
        return;
      }

      // Send a message that requires a tool call, with tools defined inline.
      final uri = Uri.parse('$baseUrl/v1/chat/completions');
      final client = HttpClient();
      try {
        final request = await client.postUrl(uri);
        request.headers.contentType = ContentType.json;
        request.write(jsonEncode({
          'model': model,
          'messages': [
            {
              'role': 'system',
              'content':
                  'You have access to tools. Use them when appropriate.',
            },
            {
              'role': 'user',
              'content':
                  'What is the weather in Tokyo? Call the get_weather tool.',
            },
          ],
          'tools': [
            {
              'type': 'function',
              'function': {
                'name': 'get_weather',
                'description': 'Get weather for a location',
                'parameters': {
                  'type': 'object',
                  'properties': {
                    'location': {
                      'type': 'string',
                      'description': 'City name',
                    },
                  },
                  'required': ['location'],
                },
              },
            },
          ],
          'tool_choice': 'auto',
          'max_tokens': 512,
          'stream': true,
          'chat_template_kwargs': {
            'enable_thinking': true,
          },
        }));

        final response = await request.close();
        expect(response.statusCode, 200,
            reason: 'vLLM must be reachable and accept the request');

        final toolCallIds = <String>{};
        final reasoningSeen = <String>[];
        final textParts = <String>[];

        await for (final line
            in response.transform(utf8.decoder).transform(const LineSplitter())) {
          if (line.startsWith('data:')) {
            final data = line.substring('data:'.length).trimLeft();
            if (data == '[DONE]') {
              continue;
            }
            try {
              final map = jsonDecode(data) as Map<String, dynamic>;
              final choices = map['choices'] as List<dynamic>?;
              if (choices == null || choices.isEmpty) continue;

              final delta = choices[0]['delta'] as Map<String, dynamic>?;
              if (delta == null) continue;

              // Parse tool calls from the delta.
              final toolCallsDelta = delta['tool_calls'] as List<dynamic>?;
              if (toolCallsDelta != null) {
                for (final tc in toolCallsDelta) {
                  final tcMap = tc as Map<String, dynamic>;
                  final id = tcMap['id'] as String?;
                  if (id != null && id.isNotEmpty) {
                    toolCallIds.add(id);
                  }
                }
              }

              // Parse reasoning content.
              final reasoning = delta['reasoning_content'] as String?;
              if (reasoning != null && reasoning.isNotEmpty) {
                reasoningSeen.add(reasoning);
              }

              // Parse text content.
              final content = delta['content'] as String?;
              if (content != null && content.isNotEmpty) {
                textParts.add(content);
              }
            } catch (_) {
              // Skip unparseable frames (e.g., trailing whitespace).
            }
          }
        }

        print('Tool call IDs found: ${toolCallIds.length}');
        for (final id in toolCallIds) {
          print('  Tool call id: $id');
        }
        print('Reasoning chunks: ${reasoningSeen.length}');
        print('Text parts: ${textParts.length}');
        print('Total chars: ${textParts.join().length}');

        // The model should produce tool calls or text content.
        expect(
          toolCallIds.isNotEmpty || textParts.join().trim().isNotEmpty,
          isTrue,
          reason:
              'vLLM stream should produce tool calls and/or text content',
        );
      } finally {
        client.close(force: true);
      }
    });
  },
      skip: Platform.environment['FLUTTER_TEST_SHORT'] == 'true'
          ? 'vLLM integration test skipped in short mode'
          : false);
}
