import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:tastecode_ui/src/data/runtime_models.dart';

void main() {
  test('RuntimeSettings API round-trips provider and agent brain config',
      () async {
    final requests = <http.Request>[];
    Map<String, dynamic>? savedSettings;

    final api = TasteCodeApi(
      baseUrl: 'http://runtime.test',
      client: MockClient((request) async {
        requests.add(request);
        if (request.method == 'POST' && request.url.path == '/api/settings') {
          final decoded = jsonDecode(request.body) as Map<String, dynamic>;
          savedSettings = decoded['settings'] as Map<String, dynamic>;
          return http.Response(
            jsonEncode({
              'permissionMode': 'workspace-write',
              'settings': savedSettings,
              'secrets': <String, Object>{},
              'schemaVersion': 1,
              'restartRequired': false,
            }),
            200,
            headers: {'content-type': 'application/json'},
          );
        }
        if (request.method == 'GET' && request.url.path == '/api/settings') {
          return http.Response(
            jsonEncode({
              'permissionMode': 'workspace-write',
              'settings': savedSettings,
              'secrets': <String, Object>{},
              'schemaVersion': 1,
              'restartRequired': false,
            }),
            200,
            headers: {'content-type': 'application/json'},
          );
        }
        return http.Response('not found', 404);
      }),
    );

    final patch = WorkspaceSettingsPatch(
      settings: WorkspaceSettingsBody(
        teamAgent: TeamAgentSettings.defaults(),
        monitor: MonitorSettingsView.defaults(),
        activeRuntime: const ActiveRuntimeSettings(
          defaultProvider: 'deepseek',
          model: 'deepseek-chat',
          baseURL: 'https://api.deepseek.com/v1',
          openAIAPI: 'chat_completions',
          auth: 'api_key',
        ),
        agentModelRouting: const {
          'enabled': true,
          'roles': {
            'implement': {
              'provider': 'deepseek',
              'model': 'deepseek-chat',
              'complexity': 'medium',
              'responsibility': 'implement',
            },
          },
        },
        providers: const {
          'deepseek': {
            'label': 'DeepSeek',
            'type': 'openai-compatible',
            'enabled': true,
            'baseURL': 'https://api.deepseek.com/v1',
            'openAIAPI': 'chat_completions',
            'apiKey': 'deepseek-secret',
            'auth': 'api_key',
          },
        },
        models: const {
          'deepseek_chat': {
            'provider': 'deepseek',
            'model': 'deepseek-chat',
            'enabled': true,
            'supportedInferenceParameters': [
              'temperature',
              'topP',
              'bad_key',
            ],
          },
        },
        performance: const {},
      ),
    );

    final saved = await api.updateWorkspaceSettings(patch);
    final loaded = await api.fetchSettings();

    expect(requests.map((request) => '${request.method} ${request.url.path}'), [
      'POST /api/settings',
      'GET /api/settings',
    ]);

    for (final settings in [saved, loaded]) {
      final body = settings.workspace.settings;
      expect(body.activeRuntime.defaultProvider, 'deepseek');
      expect(body.activeRuntime.model, 'deepseek-chat');
      expect(body.activeRuntime.baseURL, 'https://api.deepseek.com/v1');
      expect(body.activeRuntime.openAIAPI, 'chat_completions');
      expect(body.activeRuntime.auth, 'api_key');

      final provider = body.providers['deepseek'] as Map<String, dynamic>;
      expect(provider['baseURL'], 'https://api.deepseek.com/v1');
      expect(provider['apiKey'], 'deepseek-secret');
      expect(provider['enabled'], isTrue);

      final model = body.models['deepseek_chat'] as Map<String, dynamic>;
      expect(model['provider'], 'deepseek');
      expect(model['model'], 'deepseek-chat');
      expect(model['enabled'], isTrue);
      expect(model['supportedInferenceParameters'], [
        'temperature',
        'topP',
        'bad_key',
      ]);

      expect(body.agentModelRouting['enabled'], isTrue);
      final roles = body.agentModelRouting['roles'] as Map<String, dynamic>;
      final implement = roles['implement'] as Map<String, dynamic>;
      expect(implement['provider'], 'deepseek');
      expect(implement['model'], 'deepseek-chat');
      expect(implement['responsibility'], 'implement');
    }

    expect(savedSettings!['providers'], contains('deepseek'));
    expect(savedSettings!['models'], contains('deepseek_chat'));
    expect(savedSettings!['agentModelRouting'], contains('roles'));
  });
}
