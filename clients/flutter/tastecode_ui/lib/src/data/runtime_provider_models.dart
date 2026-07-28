// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class RuntimeProviderChoice {
  RuntimeProviderChoice({
    required this.id,
    required this.label,
    required this.type,
    required this.provider,
    required this.model,
    required this.baseUrl,
    required this.openAIAPI,
    required this.auth,
    required this.local,
    required this.conversationDisplay,
    required this.enabled,
    required this.available,
    required this.active,
    required this.detail,
    this.toolCallParser = '',
    this.usage = RuntimeProviderUsage.empty,
  });

  factory RuntimeProviderChoice.fromJson(Map<String, dynamic> json) {
    final id = _string(json['id']);
    final label = _string(json['label']);
    final type = _string(json['type']);
    final provider = _string(json['provider']);
    final baseUrl = _string(json['baseUrl']);
    return RuntimeProviderChoice(
      id: id,
      label: label,
      type: type,
      provider: provider,
      model: _string(json['model']),
      baseUrl: baseUrl,
      openAIAPI: _string(json['openAIAPI'] ?? json['openaiAPI']),
      auth: _string(json['auth']),
      local: _bool(json['local']),
      conversationDisplay: autoFixConversationDisplayValue(_string(
        json['conversationDisplay'] ?? json['conversation_display'],
      )),
      enabled: json.containsKey('enabled') ? _bool(json['enabled']) : true,
      available:
          json.containsKey('available') ? _bool(json['available']) : true,
      active: _bool(json['active']),
      detail: _string(json['detail']),
      toolCallParser:
          _string(json['toolCallParser'] ?? json['tool_call_parser']),
      usage: RuntimeProviderUsage.fromJson(json['usage']),
    );
  }

  final String id;
  final String label;
  final String type;
  final String provider;
  final String model;
  final String baseUrl;
  final String openAIAPI;
  final String auth;
  final bool local;
  final String conversationDisplay;
  final bool enabled;
  final bool available;
  final bool active;
  final String detail;
  final String toolCallParser;
  final RuntimeProviderUsage usage;

  String get displayName => firstNonEmpty([label, id, provider, 'provider']);

  String get summary {
    final parts = [
      if (provider.trim().isNotEmpty) provider.trim(),
      if (model.trim().isNotEmpty) model.trim(),
      if (auth.trim().isNotEmpty) auth.trim(),
    ];
    return parts.isEmpty ? detail : parts.join(' · ');
  }

  bool get canReauthorizeOAuth {
    if (!enabled || available || auth.trim().toLowerCase() != 'oauth') {
      return false;
    }
    final keys = [id, label, provider]
        .map((value) => value.trim().toLowerCase())
        .toSet();
    return keys.contains('codex') ||
        keys.contains('chatgpt') ||
        keys.contains('openai-codex') ||
        keys.contains('openai_codex') ||
        keys.contains('openai-gpt') ||
        keys.contains('openai_gpt');
  }

  RuntimeProviderChoice copyWith({bool? active}) {
    return RuntimeProviderChoice(
      id: id,
      label: label,
      type: type,
      provider: provider,
      model: model,
      baseUrl: baseUrl,
      openAIAPI: openAIAPI,
      auth: auth,
      local: local,
      conversationDisplay: conversationDisplay,
      enabled: enabled,
      available: available,
      active: active ?? this.active,
      detail: detail,
      toolCallParser: toolCallParser,
      usage: usage,
    );
  }
}

/// Aggregated LLM token usage for a single provider, mirrored from the Go
/// `ProviderUsageSummary`. Populated from the `/api/providers` response when
/// the monitor store has data; stays empty (`.empty`) otherwise so the
/// dashboard renders its "ready" placeholder.
class RuntimeProviderUsage {
  const RuntimeProviderUsage({
    this.inputTokens = 0,
    this.outputTokens = 0,
    this.totalTokens = 0,
    this.requests = 0,
    this.costMicros = 0,
    this.models = 0,
    this.updatedAt = '',
  });

  static const empty = RuntimeProviderUsage();

  factory RuntimeProviderUsage.fromJson(Object? raw) {
    if (raw is! Map<String, dynamic>) {
      return const RuntimeProviderUsage();
    }
    final source = raw.containsKey('usage') && raw['usage'] is Map
        ? Map<String, dynamic>.from(raw['usage'] as Map)
        : raw;
    int firstInt(List<String> keys) {
      for (final key in keys) {
        final value = source[key];
        if (value is num && value.toInt() > 0) {
          return value.toInt();
        }
      }
      return 0;
    }

    String firstString(List<String> keys) {
      for (final key in keys) {
        final value = source[key];
        if (value is String && value.trim().isNotEmpty) {
          return value.trim();
        }
      }
      return '';
    }

    return RuntimeProviderUsage(
      inputTokens: firstInt(const [
        'inputTokens',
        'input_tokens',
        'promptTokens',
        'prompt_tokens',
        'promptTokenCount',
        'prompt_token_count',
        'inputTokenCount',
        'input_token_count',
      ]),
      outputTokens: firstInt(const [
        'outputTokens',
        'output_tokens',
        'completionTokens',
        'completion_tokens',
        'completionTokenCount',
        'completion_token_count',
        'outputTokenCount',
        'output_token_count',
      ]),
      totalTokens: firstInt(const [
        'totalTokens',
        'total_tokens',
        'totalTokenCount',
        'total_token_count',
        'tokens',
      ]),
      requests: firstInt(const [
        'requests',
        'requestCount',
        'request_count',
        'calls',
      ]),
      costMicros: firstInt(const [
        'costMicros',
        'cost_micros',
        'estimatedCostMicros',
        'estimated_cost_micros',
      ]),
      models: firstInt(const ['models', 'modelCount', 'model_count']),
      updatedAt: firstString(const [
        'updatedAt',
        'updated_at',
        'lastUpdated',
        'last_updated',
      ]),
    );
  }

  final int inputTokens;
  final int outputTokens;
  final int totalTokens;
  final int requests;
  final int costMicros;
  final int models;
  final String updatedAt;

  bool get hasReportedUsage =>
      inputTokens > 0 || outputTokens > 0 || totalTokens > 0 || requests > 0;

  int get displayTotalTokens =>
      totalTokens > 0 ? totalTokens : inputTokens + outputTokens;
}

class RuntimeProviderAuthResult {
  RuntimeProviderAuthResult({
    required this.provider,
    required this.status,
    required this.path,
    required this.accountId,
    required this.expiresAt,
  });

  factory RuntimeProviderAuthResult.fromJson(Map<String, dynamic> json) {
    return RuntimeProviderAuthResult(
      provider: _string(json['provider']),
      status: _string(json['status']),
      path: _string(json['path']),
      accountId: _string(json['accountId']),
      expiresAt: _string(json['expiresAt']),
    );
  }

  final String provider;
  final String status;
  final String path;
  final String accountId;
  final String expiresAt;
}

class RuntimeProviderState {
  RuntimeProviderState({
    required this.id,
    required this.label,
    required this.provider,
    required this.model,
    required this.baseUrl,
    required this.auth,
    required this.settingsPath,
    required this.contextMax,
  });

  factory RuntimeProviderState.fromJson(Map<String, dynamic> json) {
    return RuntimeProviderState(
      id: _string(json['id']),
      label: _string(json['label']),
      provider: _string(json['provider']),
      model: _string(json['model']),
      baseUrl: _string(json['baseUrl']),
      auth: _string(json['auth']),
      settingsPath: _string(json['settingsPath']),
      contextMax: _int(json['contextMax']),
    );
  }

  final String id;
  final String label;
  final String provider;
  final String model;
  final String baseUrl;
  final String auth;
  final String settingsPath;
  final int contextMax;
}

class RuntimeProviderModelFetchRequest {
  RuntimeProviderModelFetchRequest({
    required this.id,
    required this.type,
    required this.baseUrl,
    this.openAIAPI = '',
    required this.auth,
    this.apiKey = '',
    this.oauthProvider = '',
    this.oauthTokenEnv = '',
    this.oauthTokenPath = '',
    required this.model,
  });

  final String id;
  final String type;
  final String baseUrl;
  final String openAIAPI;
  final String auth;
  final String apiKey;
  final String oauthProvider;
  final String oauthTokenEnv;
  final String oauthTokenPath;
  final String model;

  Map<String, dynamic> toJson() => {
        'id': id.trim(),
        'type': type.trim(),
        'baseUrl': baseUrl.trim(),
        if (openAIAPI.trim().isNotEmpty) 'openAIAPI': openAIAPI.trim(),
        'auth': auth.trim(),
        if (apiKey.trim().isNotEmpty) 'apiKey': apiKey.trim(),
        if (oauthProvider.trim().isNotEmpty)
          'oauthProvider': oauthProvider.trim(),
        if (oauthTokenEnv.trim().isNotEmpty)
          'oauthTokenEnv': oauthTokenEnv.trim(),
        if (oauthTokenPath.trim().isNotEmpty)
          'oauthTokenPath': oauthTokenPath.trim(),
        if (model.trim().isNotEmpty) 'model': model.trim(),
      };
}
