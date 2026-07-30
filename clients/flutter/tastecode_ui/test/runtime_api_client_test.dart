import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:tastecode_ui/main.dart';

void main() {
  group('runtime API transport', () {
    test('defaults to HTTP', () {
      expect(runtimeApiTransportFromEnvironment(), RuntimeApiTransport.http);
    });

    test('parses explicit gRPC transport', () {
      expect(
        runtimeApiTransportFromEnvironment(value: 'grpc'),
        RuntimeApiTransport.grpc,
      );
    });

    test('rejects unknown transport', () {
      expect(
        () => runtimeApiTransportFromEnvironment(value: 'websocket'),
        throwsArgumentError,
      );
    });

    test('infers gRPC endpoint from default HTTP runtime URL', () {
      expect(
        runtimeGrpcEndpointFromEnvironment(
          httpBaseUrl: 'http://127.0.0.1:8765',
        ),
        '127.0.0.1:8766',
      );
    });
  });

  group('runtime API clients', () {
    test('HTTP TasteCodeApi implements the migration domain interface', () {
      final api = TasteCodeApi(baseUrl: 'http://127.0.0.1:8765');

      expect(api, isA<RuntimeApiClient>());
      expect(api, isA<RuntimeChatApiClient>());
      expect(api, isA<RuntimeBrainConfigApiClient>());
      expect(api, isA<RuntimeTurnApiClient>());

      api.dispose();
    });

    test('gRPC client implements the migration domain interface', () {
      final api = TasteCodeGrpcApi(endpoint: '127.0.0.1:8766');

      expect(api, isA<RuntimeApiClient>());
      expect(api, isA<RuntimeTurnApiClient>());
    });

    test('factory selects gRPC chat client for gRPC transport', () {
      final api = TasteCodeApi(baseUrl: 'http://127.0.0.1:8765');
      final chatApi = runtimeChatApiClientFor(
        api,
        transport: RuntimeApiTransport.grpc,
      );

      expect(chatApi, isA<TasteCodeGrpcApi>());

      api.dispose();
      unawaited((chatApi as TasteCodeGrpcApi).dispose());
    });

    test('factory selects gRPC brain config client for gRPC transport', () {
      final api = TasteCodeApi(baseUrl: 'http://127.0.0.1:8765');
      final brainConfigApi = runtimeBrainConfigApiClientFor(
        api,
        transport: RuntimeApiTransport.grpc,
      );

      expect(brainConfigApi, isA<TasteCodeGrpcApi>());

      api.dispose();
      unawaited((brainConfigApi as TasteCodeGrpcApi).dispose());
    });

    test('factory selects gRPC turn client for gRPC transport', () {
      final api = TasteCodeApi(baseUrl: 'http://127.0.0.1:8765');
      final turnApi = runtimeTurnApiClientFor(
        api,
        transport: RuntimeApiTransport.grpc,
      );

      expect(turnApi, isA<TasteCodeGrpcApi>());

      api.dispose();
      unawaited((turnApi as TasteCodeGrpcApi).dispose());
    });

    test(
        'streamTurn sends image attachments with model route for vision providers',
        () async {
      final streamClient = _CapturingStreamClient();
      final api = TasteCodeApi(
        baseUrl: 'http://127.0.0.1:8765',
        streamClientFactory: () => streamClient,
      );

      final events = await api.streamTurn(
        'Describe this image',
        chatId: 'chat-vision',
        workspaceRoot: '/workspace/project',
        modelRoute: const ChatModelRoute(
          providerId: 'openai',
          providerLabel: 'OpenAI',
          model: 'gpt-4o',
        ),
        attachments: [
          ChatAttachment(
            path: '/runtime/uploads/cat.png',
            name: 'cat.png',
            isImage: true,
            temporary: true,
            previewPath: '/tmp/tastecode/cat.png',
          ),
        ],
      ).toList();

      expect(events.map((event) => event.type), contains('done'));
      expect(streamClient.requests, hasLength(1));
      final request = streamClient.requests.single;
      expect(request.url.path, '/api/turn');
      expect(request.headers['Content-Type'], 'application/json');

      final body = jsonDecode(request.body) as Map<String, dynamic>;
      expect(body['input'], 'Describe this image');
      expect(body['chatId'], 'chat-vision');
      expect(body['workspaceRoot'], '/workspace/project');
      expect(body['modelRoute'], {
        'providerId': 'openai',
        'providerLabel': 'OpenAI',
        'model': 'gpt-4o',
      });
      expect(body['attachments'], [
        {
          'type': 'image',
          'path': '/runtime/uploads/cat.png',
          'name': 'cat.png',
          'isImage': true,
          'temporary': true,
        },
      ]);

      api.dispose();
    });

    test('streamTurn resume request omits steer prompt and carries afterSeq',
        () async {
      final streamClient = _CapturingStreamClient();
      final api = TasteCodeApi(
        baseUrl: 'http://127.0.0.1:8765',
        streamClientFactory: () => streamClient,
      );

      final events = await api
          .streamTurn(
            '',
            chatId: 'chat-live',
            workspaceRoot: '/workspace/project',
            steerPrompt: 'do not resend this steer prompt',
            resume: true,
            afterSeq: 42,
          )
          .toList();

      expect(events.map((event) => event.type), contains('done'));
      expect(streamClient.requests, hasLength(1));
      final body =
          jsonDecode(streamClient.requests.single.body) as Map<String, dynamic>;
      expect(body['input'], '');
      expect(body['chatId'], 'chat-live');
      expect(body['workspaceRoot'], '/workspace/project');
      expect(body['resume'], isTrue);
      expect(body['afterSeq'], 42);
      expect(body.containsKey('steerPrompt'), isFalse);

      api.dispose();
    });

    test('bundle shares one gRPC client across runtime domains', () {
      final api = TasteCodeApi(baseUrl: 'http://127.0.0.1:8765');
      final clients = runtimeApiClientsFor(
        api,
        transport: RuntimeApiTransport.grpc,
      );

      expect(clients.chat, isA<TasteCodeGrpcApi>());
      expect(identical(clients.chat, clients.brainConfig), isTrue);
      expect(identical(clients.chat, clients.turn), isTrue);
      expect(clients.audioInference, same(api));

      api.dispose();
      unawaited(clients.disposeTransports());
    });
  });
}

class _CapturingStreamClient extends http.BaseClient {
  final requests = <http.Request>[];
  var closed = false;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    if (request is! http.Request) {
      throw StateError('Expected http.Request');
    }
    requests.add(request);
    final stream = Stream<List<int>>.fromIterable([
      utf8.encode('{"type":"done"}\n'),
    ]);
    return http.StreamedResponse(stream, 200);
  }

  @override
  void close() {
    closed = true;
    super.close();
  }
}
