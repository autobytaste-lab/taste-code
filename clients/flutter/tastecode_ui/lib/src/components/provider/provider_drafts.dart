// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _AgentRoleDraft {
  _AgentRoleDraft({
    required this.role,
    required List<String> modelEntryIds,
    this.custom = false,
  }) : modelEntryIds = List<String>.from(modelEntryIds);

  final String role;
  final List<String> modelEntryIds;
  final bool custom;

  String get label =>
      _curatedAgentRoleLabels[role] ?? _titleFromProviderId(role);
}

class _AgentRoleModelOption {
  const _AgentRoleModelOption({
    required this.id,
    required this.label,
    required this.enabled,
    required this.missing,
    this.disabledReason = '',
  });

  final String id;
  final String label;
  final bool enabled;
  final bool missing;
  final String disabledReason;
}

class _ProviderSettingsDrafts {
  _ProviderSettingsDrafts({required this.providers, required this.models});

  final List<_ProviderDraft> providers;
  final List<_ProviderModelDraft> models;
}

class _ProviderUsageDraft {
  const _ProviderUsageDraft({
    this.inputTokens = 0,
    this.outputTokens = 0,
    this.totalTokens = 0,
    this.requests = 0,
    this.costMicros = 0,
    this.lifetimeInputTokens = 0,
    this.lifetimeOutputTokens = 0,
    this.lifetimeTotalTokens = 0,
    this.lifetimeRequests = 0,
    this.lifetimeCostMicros = 0,
    this.window = '',
    this.updatedAt = '',
  });

  final int inputTokens;
  final int outputTokens;
  final int totalTokens;
  final int requests;
  final int costMicros;
  final int lifetimeInputTokens;
  final int lifetimeOutputTokens;
  final int lifetimeTotalTokens;
  final int lifetimeRequests;
  final int lifetimeCostMicros;
  final String window;
  final String updatedAt;

  static const empty = _ProviderUsageDraft();

  bool get hasReportedUsage =>
      inputTokens > 0 || outputTokens > 0 || totalTokens > 0 || requests > 0;

  bool get hasLifetimeUsage =>
      lifetimeInputTokens > 0 ||
      lifetimeOutputTokens > 0 ||
      lifetimeTotalTokens > 0 ||
      lifetimeRequests > 0;

  int get displayTotalTokens =>
      totalTokens > 0 ? totalTokens : inputTokens + outputTokens;

  int get displayLifetimeTotalTokens => lifetimeTotalTokens > 0
      ? lifetimeTotalTokens
      : lifetimeInputTokens + lifetimeOutputTokens;
}

class _ProviderDraft {
  _ProviderDraft({
    required this.id,
    required this.label,
    required this.type,
    required this.baseUrl,
    required this.openAIAPI,
    required this.conversationDisplay,
    required this.auth,
    required this.apiKey,
    required this.oauthProvider,
    required this.oauthTokenEnv,
    required this.oauthTokenPath,
    required this.enabled,
    required this.configured,
    required this.local,
    required this.priority,
    required this.secretConfigured,
    required this.secretSource,
    this.toolCallParser = '',
    this.chatTemplateKwargs = const <String, dynamic>{},
    this.usage = _ProviderUsageDraft.empty,
  });

  final String id;
  String label;
  String type;
  String baseUrl;
  String openAIAPI;
  String conversationDisplay;
  String auth;
  String apiKey;
  String oauthProvider;
  String oauthTokenEnv;
  String oauthTokenPath;
  bool enabled;
  bool configured;
  bool local;
  int priority;
  bool secretConfigured;
  String secretSource;
  String toolCallParser;
  Map<String, dynamic> chatTemplateKwargs;
  _ProviderUsageDraft usage;

  bool get shouldPersist =>
      configured || enabled || _defaultProviderTemplateIds.contains(id);

  Color get statusColor {
    if (!enabled) {
      return tcMuted;
    }
    if (auth == 'none' || auth == 'oauth' || secretConfigured) {
      return tcGreen;
    }
    return tcYellow;
  }

  Map<String, dynamic> toJson() {
    final out = <String, dynamic>{
      'label': label.trim().isEmpty ? id : label.trim(),
      'type': type,
      'enabled': enabled,
    };
    if (baseUrl.trim().isNotEmpty) {
      out['baseURL'] = baseUrl.trim();
    }
    if (openAIAPI.trim().isNotEmpty) {
      out['openAIAPI'] = openAIAPI.trim();
    }
    final display = _normalizeProviderConversationDisplay(conversationDisplay);
    if (display.isNotEmpty) {
      out['conversationDisplay'] = display;
    }
    if (auth.trim().isNotEmpty) {
      out['auth'] = auth.trim();
    }
    if (apiKey.trim().isNotEmpty) {
      out['apiKey'] = apiKey.trim();
    }
    if (oauthProvider.trim().isNotEmpty) {
      out['oauthProvider'] = oauthProvider.trim();
    }
    if (oauthTokenEnv.trim().isNotEmpty) {
      out['oauthTokenEnv'] = oauthTokenEnv.trim();
    }
    if (oauthTokenPath.trim().isNotEmpty) {
      out['oauthTokenPath'] = oauthTokenPath.trim();
    }
    if (local) {
      out['local'] = true;
    }
    if (priority != 0) {
      out['priority'] = priority;
    }
    if (chatTemplateKwargs.isNotEmpty) {
      out['chatTemplateKwargs'] = Map<String, dynamic>.from(chatTemplateKwargs);
    }
    if (toolCallParser.trim().isNotEmpty) {
      out['toolCallParser'] = toolCallParser.trim();
    }
    return out;
  }
}

class _ProviderModelDraft {
  _ProviderModelDraft({
    required this.id,
    required this.providerId,
    required this.model,
    required this.enabled,
    required this.capabilities,
    required this.responsibilities,
    required this.contextWindow,
    required this.compactContextWindow,
    this.supportedInferenceParameters = const <String>[],
  });

  final String id;
  final String providerId;
  final String model;
  bool enabled;
  final List<String> capabilities;
  final List<String> responsibilities;
  final int contextWindow;
  final int compactContextWindow;
  final List<String> supportedInferenceParameters;

  Map<String, dynamic> toJson() {
    final out = <String, dynamic>{
      'provider': providerId,
      'model': model,
      'enabled': enabled,
    };
    if (capabilities.isNotEmpty) {
      out['capabilities'] = capabilities;
    }
    if (responsibilities.isNotEmpty) {
      out['responsibilities'] = responsibilities;
    }
    if (contextWindow > 0) {
      out['contextWindow'] = contextWindow;
    }
    if (compactContextWindow > 0) {
      out['compactContextWindow'] = compactContextWindow;
    }
    if (supportedInferenceParameters.isNotEmpty) {
      out['supportedInferenceParameters'] = supportedInferenceParameters;
    }
    return out;
  }
}

const _providerOpenAIAPIOptions = [
  '',
  'responses',
  'chat_completions',
  'acpx',
];

String _providerOpenAIAPILabel(String value) {
  switch (value.trim()) {
    case 'responses':
      return 'Responses';
    case 'chat_completions':
      return 'Chat Completions';
    case 'acpx':
      return 'ACP-X';
    default:
      return 'Auto';
  }
}

const _providerToolCallParserOptions = [
  '',
  'openai',
  'qwen3_xml',
  'auto',
  'disabled',
];

String _providerToolCallParserLabel(String value) {
  switch (value.trim()) {
    case 'openai':
      return 'Native OpenAI';
    case 'qwen3_xml':
      return 'Prompt XML';
    case 'auto':
      return 'Auto';
    case 'disabled':
      return 'Disabled';
    default:
      return 'Default';
  }
}

const _providerTypeOptions = [
  'anthropic',
  'openai',
  'openai-compatible',
  'vllm',
  'openclaw',
  'vmlx',
  'codex',
  'xai',
  'dashscope',
  'deepseek',
  'zai',
];

const _defaultProviderTemplateIds = {
  'anthropic',
  'openai',
  'codex',
  'local',
  'vllm',
  'openclaw',
  'vmlx',
  'xai',
  'dashscope',
  'deepseek',
  'zai',
};

const _providerAuthOptions = [
  'api_key',
  'none',
  'oauth',
  'default',
];

const _providerConversationDisplayOptions = [
  'auto',
  'codex',
  'lmstudio',
];
