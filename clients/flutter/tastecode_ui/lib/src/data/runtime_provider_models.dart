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
    if (raw is! Map) {
      return const RuntimeProviderUsage();
    }
    final root = Map<String, dynamic>.from(raw);
    final sources = <Map<String, dynamic>>[
      root,
      for (final key in const [
        'usage',
        'usageMetadata',
        'usage_metadata',
        'tokenUsage',
        'token_usage',
        'token_counts',
        'tokenCounts',
        'metrics',
      ])
        if (root[key] is Map) Map<String, dynamic>.from(root[key] as Map),
    ];

    int parseInt(Object? value) {
      if (value is num && value.toInt() > 0) {
        return value.toInt();
      }
      if (value is String) {
        final normalized = value.trim().replaceAll(',', '');
        final parsed =
            int.tryParse(normalized) ?? double.tryParse(normalized)?.round();
        if (parsed != null && parsed > 0) {
          return parsed;
        }
      }
      return 0;
    }

    int firstInt(List<String> keys) {
      for (final source in sources) {
        for (final key in keys) {
          final parsed = parseInt(source[key]);
          if (parsed > 0) return parsed;
        }
      }
      return 0;
    }

    int sumInts(List<String> keys) {
      var total = 0;
      for (final source in sources) {
        for (final key in keys) {
          total += parseInt(source[key]);
        }
      }
      return total;
    }

    String firstString(List<String> keys) {
      for (final source in sources) {
        for (final key in keys) {
          final value = source[key];
          if (value is String && value.trim().isNotEmpty) {
            return value.trim();
          }
        }
      }
      return '';
    }

    final inputTokens = firstInt(const [
      'inputTokens',
      'input_tokens',
      'promptTokens',
      'prompt_tokens',
      'promptTokenCount',
      'prompt_token_count',
      'inputTokenCount',
      'input_token_count',
      'inputTokenUsage',
      'input_token_usage',
      'promptEvalCount',
      'prompt_eval_count',
      'promptTokensDetails',
      'prompt_tokens_details',
    ]);
    final cacheInputTokens = sumInts(const [
      // Anthropic cache counters are input-side usage but can be emitted
      // separately from `input_tokens` by some SDKs/proxies.
      'cacheCreationInputTokens',
      'cache_creation_input_tokens',
      'cacheReadInputTokens',
      'cache_read_input_tokens',
      'cachedInputTokens',
      'cached_input_tokens',
    ]);
    final outputTokens = firstInt(const [
      'outputTokens',
      'output_tokens',
      'completionTokens',
      'completion_tokens',
      'completionTokenCount',
      'completion_token_count',
      'outputTokenCount',
      'output_token_count',
      'candidatesTokenCount',
      'candidates_token_count',
      'generatedTokens',
      'generated_tokens',
      'generationTokens',
      'generation_tokens',
      'generationTokenCount',
      'generation_token_count',
      'evalCount',
      'eval_count',
    ]);

    return RuntimeProviderUsage(
      inputTokens: inputTokens + cacheInputTokens,
      outputTokens: outputTokens,
      totalTokens: firstInt(const [
        'totalTokens',
        'total_tokens',
        'totalTokenCount',
        'total_token_count',
        'tokens',
        'tokenCount',
        'token_count',
      ]),
      requests: firstInt(const [
        'requests',
        'requestCount',
        'request_count',
        'calls',
        'callCount',
        'call_count',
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

  RuntimeProviderUsage copyWith({
    int? inputTokens,
    int? outputTokens,
    int? totalTokens,
    int? requests,
    int? costMicros,
    int? models,
    String? updatedAt,
  }) {
    return RuntimeProviderUsage(
      inputTokens: inputTokens ?? this.inputTokens,
      outputTokens: outputTokens ?? this.outputTokens,
      totalTokens: totalTokens ?? this.totalTokens,
      requests: requests ?? this.requests,
      costMicros: costMicros ?? this.costMicros,
      models: models ?? this.models,
      updatedAt: updatedAt ?? this.updatedAt,
    );
  }

  Map<String, dynamic> toJson() {
    return <String, dynamic>{
      'inputTokens': inputTokens,
      'outputTokens': outputTokens,
      'totalTokens': totalTokens,
      'requests': requests,
      'costMicros': costMicros,
      'models': models,
      if (updatedAt.trim().isNotEmpty) 'updatedAt': updatedAt,
    };
  }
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
