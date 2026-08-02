// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

_ProviderSettingsDrafts _providerDraftsFromSettings(
  WorkspaceSettingsBody settings,
  Map<String, SettingsSecretState> secrets,
) {
  final providerMap = settings.providers;
  final providers = <String, _ProviderDraft>{};
  void addTemplate(_ProviderDraft draft) {
    providers[draft.id] = draft;
  }

  addTemplate(_ProviderDraft(
    id: 'anthropic',
    label: 'Anthropic',
    type: 'anthropic',
    baseUrl: 'https://api.anthropic.com',
    openAIAPI: '',
    conversationDisplay: 'codex',
    auth: 'api_key',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 90,
    secretConfigured: false,
    secretSource: '',
    usage: _ProviderUsageDraft.empty,
  ));
  addTemplate(_ProviderDraft(
    id: 'openai',
    label: 'OpenAI',
    type: 'openai',
    baseUrl: 'https://api.openai.com/v1',
    openAIAPI: 'responses',
    conversationDisplay: 'codex',
    auth: 'api_key',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 80,
    secretConfigured: false,
    secretSource: '',
    usage: _ProviderUsageDraft.empty,
  ));
  addTemplate(_ProviderDraft(
    id: 'openai-gpt',
    label: 'OpenAI GPT',
    type: 'openai',
    baseUrl: 'https://chatgpt.com/backend-api/codex',
    openAIAPI: 'responses',
    conversationDisplay: 'codex',
    auth: 'oauth',
    apiKey: '',
    oauthProvider: 'codex',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 75,
    secretConfigured: false,
    secretSource: '',
    usage: _ProviderUsageDraft.empty,
  ));
  addTemplate(_ProviderDraft(
    id: 'local',
    label: 'Local OpenAI',
    type: 'openai-compatible',
    baseUrl: 'http://localhost:1234/v1',
    openAIAPI: 'responses',
    conversationDisplay: 'codex',
    auth: 'none',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: true,
    priority: 70,
    secretConfigured: false,
    secretSource: '',
    usage: _ProviderUsageDraft.empty,
  ));
  addTemplate(_ProviderDraft(
    id: 'vllm',
    label: 'vLLM',
    type: 'vllm',
    baseUrl: 'http://localhost:8000/v1',
    openAIAPI: 'chat_completions',
    conversationDisplay: 'codex',
    toolCallParser: 'openai',
    auth: 'none',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: true,
    priority: 68,
    secretConfigured: false,
    secretSource: '',
    chatTemplateKwargs: const {'enable_thinking': true},
    usage: _ProviderUsageDraft.empty,
  ));
  addTemplate(_ProviderDraft(
    id: 'openclaw',
    label: 'OpenClaw',
    type: 'openclaw',
    baseUrl: '',
    openAIAPI: 'acpx',
    conversationDisplay: 'codex',
    auth: 'none',
    apiKey: '',
    oauthProvider: 'openclaw',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: true,
    priority: 66,
    secretConfigured: false,
    secretSource: '',
    usage: _ProviderUsageDraft.empty,
  ));
  addTemplate(_ProviderDraft(
    id: 'vmlx',
    label: 'vMLX',
    type: 'vmlx',
    baseUrl: 'http://localhost:8000/v1',
    openAIAPI: 'chat_completions',
    conversationDisplay: 'codex',
    auth: 'none',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: true,
    priority: 65,
    secretConfigured: false,
    secretSource: '',
    usage: _ProviderUsageDraft.empty,
  ));
  addTemplate(_ProviderDraft(
    id: 'xai',
    label: 'xAI',
    type: 'xai',
    baseUrl: 'https://api.x.ai/v1',
    openAIAPI: 'chat_completions',
    conversationDisplay: 'codex',
    auth: 'api_key',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 60,
    secretConfigured: false,
    secretSource: '',
    usage: _ProviderUsageDraft.empty,
  ));
  addTemplate(_ProviderDraft(
    id: 'dashscope',
    label: 'DashScope',
    type: 'dashscope',
    baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    openAIAPI: 'chat_completions',
    conversationDisplay: 'codex',
    auth: 'api_key',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 55,
    secretConfigured: false,
    secretSource: '',
    usage: _ProviderUsageDraft.empty,
  ));
  addTemplate(_ProviderDraft(
    id: 'deepseek',
    label: 'DeepSeek',
    type: 'deepseek',
    baseUrl: 'https://api.deepseek.com/v1',
    openAIAPI: 'chat_completions',
    conversationDisplay: 'codex',
    auth: 'api_key',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 50,
    secretConfigured: false,
    secretSource: '',
    usage: _ProviderUsageDraft.empty,
  ));
  addTemplate(_ProviderDraft(
    id: 'zai',
    label: 'Z.ai',
    type: 'zai',
    baseUrl: 'https://api.z.ai/api/paas/v4',
    openAIAPI: 'chat_completions',
    conversationDisplay: 'codex',
    auth: 'api_key',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 45,
    secretConfigured: false,
    secretSource: '',
    usage: _ProviderUsageDraft.empty,
  ));

  for (final entry in providerMap.entries) {
    final id = entry.key.trim();
    if (id.isEmpty) {
      continue;
    }
    final raw = _providerJsonMap(entry.value);
    final existing = providers[id];
    final secret = secrets['providers.$id.apiKey'];
    providers[id] = _ProviderDraft(
      id: id,
      label: _providerString(
        raw['label'] ??
            raw['name'] ??
            raw['displayName'] ??
            raw['display_name'],
        fallback: existing?.label ?? _titleFromProviderId(id),
      ),
      type: _providerString(
        raw['type'],
        fallback: existing?.type ?? 'openai-compatible',
      ),
      baseUrl: _providerString(
        raw['baseURL'] ?? raw['baseUrl'] ?? raw['base_url'],
        fallback: existing?.baseUrl ?? '',
      ),
      openAIAPI: _providerString(
        raw['openAIAPI'] ?? raw['openaiAPI'] ?? raw['openai_api'] ?? raw['api'],
        fallback: existing?.openAIAPI ?? '',
      ),
      conversationDisplay: _normalizeProviderConversationDisplay(
        _providerString(
          raw['conversationDisplay'] ??
              raw['conversation_display'] ??
              raw['chatDisplay'] ??
              raw['chat_display'],
          fallback: existing?.conversationDisplay ?? 'auto',
        ),
      ),
      auth: _providerString(raw['auth'], fallback: existing?.auth ?? 'api_key'),
      apiKey: '',
      oauthProvider: _providerString(
        raw['oauthProvider'] ?? raw['oauth_provider'],
        fallback: existing?.oauthProvider ?? '',
      ),
      oauthTokenEnv: _providerString(
        raw['oauthTokenEnv'] ?? raw['oauth_token_env'],
        fallback: existing?.oauthTokenEnv ?? '',
      ),
      oauthTokenPath: _providerString(
        raw['oauthTokenPath'] ?? raw['oauth_token_path'],
        fallback: existing?.oauthTokenPath ?? '',
      ),
      enabled:
          raw.containsKey('enabled') ? _providerBool(raw['enabled']) : true,
      configured: true,
      local: raw.containsKey('local')
          ? _providerBool(raw['local'])
          : (existing?.local ?? false),
      priority:
          _providerInt(raw['priority'], fallback: existing?.priority ?? 0),
      secretConfigured: secret?.configured ?? false,
      secretSource: secret?.source ?? '',
      usage: _providerUsageFromJson(raw),
      chatTemplateKwargs: _providerChatTemplateKwargsFromJson(raw, existing),
      toolCallParser: _providerString(
        raw['toolCallParser'] ?? raw['tool_call_parser'],
        fallback: existing?.toolCallParser ?? '',
      ),
    );
  }

  final models = <_ProviderModelDraft>[];
  for (final entry in settings.models.entries) {
    final id = entry.key.trim();
    final raw = _providerJsonMap(entry.value);
    final model = _providerString(raw['model']);
    final provider = _providerString(raw['provider']);
    if (id.isEmpty || model.isEmpty || provider.isEmpty) {
      continue;
    }
    models.add(_ProviderModelDraft(
      id: id,
      providerId: provider,
      model: model,
      enabled:
          raw.containsKey('enabled') ? _providerBool(raw['enabled']) : true,
      capabilities: _providerStringList(raw['capabilities']),
      responsibilities: _providerStringList(raw['responsibilities']),
      contextWindow: _providerFirstInt(raw, const [
        'contextWindow',
        'context_window',
        'maxContextWindow',
        'max_context_window',
        'maximumContextWindow',
        'maximum_context_window',
        'maximumContextSize',
        'maximum_context_size',
      ]),
      compactContextWindow: _providerFirstInt(raw, const [
        'compactContextWindow',
        'compact_context_window',
        'effectiveContextWindow',
        'effective_context_window',
      ]),
      supportedInferenceParameters: supportedInferenceParametersFromJsonValue(
        raw['supportedInferenceParameters'] ??
            raw['supported_inference_parameters'] ??
            raw['inferenceParameters'] ??
            raw['inference_parameters'],
      ),
    ));
  }

  final providerList = providers.values.toList()
    ..sort((a, b) {
      if (a.enabled != b.enabled) {
        return a.enabled ? -1 : 1;
      }
      final priority = b.priority.compareTo(a.priority);
      if (priority != 0) {
        return priority;
      }
      return a.label.compareTo(b.label);
    });
  models.sort((a, b) => a.model.compareTo(b.model));
  return _ProviderSettingsDrafts(providers: providerList, models: models);
}

List<_AgentRoleDraft> _agentRoleDraftsFromRouting(
  Map<String, dynamic> routing, {
  List<_ProviderModelDraft> models = const [],
}) {
  final responsibilities = _providerJsonMap(routing['responsibilities']);
  final legacyRoles = _providerJsonMap(routing['roles']);
  final drafts = <_AgentRoleDraft>[
    for (final role in _curatedAgentRoles)
      _AgentRoleDraft(
        role: role,
        modelEntryIds: _agentRoleModelEntryIdsForRoutingRole(
          role: role,
          responsibilities: responsibilities,
          legacyRoles: legacyRoles,
          models: models,
        ),
      ),
  ];
  final seen = drafts.map((draft) => draft.role).toSet();
  final customRoles = <String>[
    ..._providerStringList(routing['customRoles']),
    ...responsibilities.keys,
  ];
  for (final rawRole in customRoles) {
    final role = _cleanProviderId(rawRole);
    if (role.isEmpty || !seen.add(role)) {
      continue;
    }
    drafts.add(_AgentRoleDraft(
      role: role,
      modelEntryIds: _agentRoleModelEntryIdsForRoutingRole(
        role: role,
        responsibilities: responsibilities,
        legacyRoles: legacyRoles,
        models: models,
      ),
      custom: true,
    ));
  }
  return drafts;
}

List<String> _agentRoleModelEntryIdsForRoutingRole({
  required String role,
  required Map<String, dynamic> responsibilities,
  required Map<String, dynamic> legacyRoles,
  required List<_ProviderModelDraft> models,
}) {
  final values = _providerStringList(responsibilities[role]);
  if (values.isNotEmpty) {
    return values;
  }
  final legacy = _providerJsonMap(legacyRoles[role]);
  if (legacy.isEmpty) {
    return const [];
  }
  final providerId = _providerString(legacy['provider']);
  final modelName = _providerString(legacy['model']);
  if (providerId.isEmpty || modelName.isEmpty) {
    return const [];
  }
  final model = _modelEntryForProviderModel(models, providerId, modelName);
  return [model?.id ?? _stableModelEntryId(providerId, modelName)];
}

_ProviderModelDraft? _modelEntryForProviderModel(
  List<_ProviderModelDraft> models,
  String providerId,
  String modelName,
) {
  final provider = providerId.trim();
  final model = modelName.trim();
  for (final entry in models) {
    if (entry.providerId == provider && entry.model == model) {
      return entry;
    }
  }
  return null;
}

Map<String, dynamic> _mergeAgentModelRouting({
  required Map<String, dynamic> existing,
  required List<_AgentRoleDraft> drafts,
}) {
  final merged = Map<String, dynamic>.from(existing);
  final existingResponsibilities =
      _providerJsonMap(existing['responsibilities']);
  final responsibilities = <String, dynamic>{};
  final customRoles = <String>[];
  final seenCustomRoles = <String>{};

  void rememberCustomRole(String role) {
    final cleaned = _cleanProviderId(role);
    if (cleaned.isEmpty || _curatedAgentRoles.contains(cleaned)) {
      return;
    }
    if (seenCustomRoles.add(cleaned)) {
      customRoles.add(cleaned);
    }
  }

  for (final role in _providerStringList(existing['customRoles'])) {
    rememberCustomRole(role);
  }
  for (final entry in existingResponsibilities.entries) {
    if (!_curatedAgentRoles.contains(entry.key)) {
      rememberCustomRole(entry.key);
    }
  }

  var hasManaged = false;
  for (final draft in drafts) {
    rememberCustomRole(draft.role);
    final seen = <String>{};
    final values = <String>[];
    for (final id in draft.modelEntryIds) {
      final trimmed = id.trim();
      if (trimmed.isEmpty || !seen.add(trimmed)) {
        continue;
      }
      values.add(trimmed);
    }
    if (values.isNotEmpty) {
      hasManaged = true;
      responsibilities[draft.role] = values;
    }
  }

  if (responsibilities.isEmpty) {
    merged.remove('responsibilities');
  } else {
    merged['responsibilities'] = responsibilities;
  }
  if (customRoles.isEmpty) {
    merged.remove('customRoles');
  } else {
    merged['customRoles'] = customRoles;
  }

  if (hasManaged) {
    merged['enabled'] = true;
  } else if (responsibilities.isEmpty) {
    merged['enabled'] = false;
  }
  return merged;
}

Map<String, dynamic> _providerChatTemplateKwargsFromJson(
  Map<String, dynamic> raw,
  _ProviderDraft? existing,
) {
  final explicit = _providerJsonMap(
    raw['chatTemplateKwargs'] ??
        raw['chat_template_kwargs'] ??
        raw['chatTemplateArgs'] ??
        raw['chat_template_args'],
  );
  final out = explicit.isNotEmpty
      ? Map<String, dynamic>.from(explicit)
      : Map<String, dynamic>.from(existing?.chatTemplateKwargs ?? const {});
  final type = _providerString(raw['type'], fallback: existing?.type ?? '');
  final isVllm = type.trim().toLowerCase() == 'vllm';
  if (isVllm && !out.containsKey('enable_thinking')) {
    out['enable_thinking'] = true;
  }
  return out;
}

_ProviderUsageDraft _providerUsageFromJson(Map<String, dynamic> raw) {
  final usage = _providerJsonMap(raw['usage']);
  final source = usage.isEmpty ? raw : usage;
  final inputTokens = _providerFirstInt(source, const [
    'inputTokens',
    'input_tokens',
    'promptTokens',
    'prompt_tokens',
    'promptTokenCount',
    'prompt_token_count',
    'inputTokenCount',
    'input_token_count',
  ]);
  final outputTokens = _providerFirstInt(source, const [
    'outputTokens',
    'output_tokens',
    'completionTokens',
    'completion_tokens',
    'completionTokenCount',
    'completion_token_count',
    'outputTokenCount',
    'output_token_count',
  ]);
  final totalTokens = _providerFirstInt(source, const [
    'totalTokens',
    'total_tokens',
    'totalTokenCount',
    'total_token_count',
    'tokens',
  ]);
  final requests = _providerFirstInt(source, const [
    'requests',
    'requestCount',
    'request_count',
    'calls',
  ]);
  final costMicros = _providerFirstInt(source, const [
    'costMicros',
    'cost_micros',
    'estimatedCostMicros',
    'estimated_cost_micros',
  ]);
  return _ProviderUsageDraft(
    inputTokens: inputTokens,
    outputTokens: outputTokens,
    totalTokens: totalTokens,
    requests: requests,
    costMicros: costMicros,
    window: _providerFirstString(source, const [
      'window',
      'period',
      'range',
    ]),
    updatedAt: _providerFirstString(source, const [
      'updatedAt',
      'updated_at',
      'lastUpdated',
      'last_updated',
    ]),
  );
}
