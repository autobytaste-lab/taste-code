import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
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
