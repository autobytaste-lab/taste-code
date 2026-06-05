part of 'runtime_models.dart';

enum RuntimeApiTransport {
  http,
  grpc,
}

RuntimeApiTransport runtimeApiTransportFromEnvironment({
  String value = const String.fromEnvironment(
    'TASTECODE_API_TRANSPORT',
    defaultValue: 'http',
  ),
}) {
  switch (value.trim().toLowerCase()) {
    case 'grpc':
      return RuntimeApiTransport.grpc;
    case 'http':
    case '':
      return RuntimeApiTransport.http;
    default:
      throw ArgumentError.value(
        value,
        'TASTECODE_API_TRANSPORT',
        'expected http or grpc',
      );
  }
}

String runtimeGrpcEndpointFromEnvironment({
  String value = const String.fromEnvironment('TASTECODE_GRPC_ENDPOINT'),
  required String httpBaseUrl,
}) {
  final explicit = value.trim();
  if (explicit.isNotEmpty) {
    return explicit;
  }
  final uri = Uri.tryParse(httpBaseUrl.trim());
  final host = uri?.host.trim().isNotEmpty == true ? uri!.host : '127.0.0.1';
  final port = uri?.hasPort == true ? uri!.port : 8765;
  final grpcPort = port == 8765 ? 8766 : port;
  return '$host:$grpcPort';
}

RuntimeChatApiClient runtimeChatApiClientFor(
  TasteCodeApi api, {
  RuntimeApiTransport? transport,
  String grpcEndpoint = '',
}) {
  final resolvedTransport = transport ?? runtimeApiTransportFromEnvironment();
  if (resolvedTransport == RuntimeApiTransport.grpc) {
    return TasteCodeGrpcApi(
      endpoint: grpcEndpoint.trim().isEmpty
          ? runtimeGrpcEndpointFromEnvironment(httpBaseUrl: api.baseUrl)
          : grpcEndpoint.trim(),
      pairingToken: api.pairingToken,
      runtimeAuthToken: api.runtimeAuthToken,
    );
  }
  return api;
}

RuntimeBrainConfigApiClient runtimeBrainConfigApiClientFor(
  TasteCodeApi api, {
  RuntimeApiTransport? transport,
  String grpcEndpoint = '',
}) {
  final resolvedTransport = transport ?? runtimeApiTransportFromEnvironment();
  if (resolvedTransport == RuntimeApiTransport.grpc) {
    return TasteCodeGrpcApi(
      endpoint: grpcEndpoint.trim().isEmpty
          ? runtimeGrpcEndpointFromEnvironment(httpBaseUrl: api.baseUrl)
          : grpcEndpoint.trim(),
      pairingToken: api.pairingToken,
      runtimeAuthToken: api.runtimeAuthToken,
    );
  }
  return api;
}

abstract interface class RuntimeChatApiClient {
  Future<List<ProjectChatHistoryItem>> fetchProjectChatHistory({String? cwd});

  Future<ProjectChatConversation> fetchProjectChatConversation(
    String chatId, {
    String? cwd,
  });

  Future<ChatHistoryMutationResult> archiveProjectChatHistory(
    String chatId, {
    String? cwd,
  });

  Future<ChatHistoryMutationResult> archiveAllProjectChatHistory({
    String? cwd,
  });
}

abstract interface class RuntimeBrainConfigApiClient {
  Future<RuntimeSettings> fetchSettings();

  Future<RuntimeSettings> updateWorkspaceSettings(
    WorkspaceSettingsPatch patch,
  );

  Future<List<RuntimeProviderChoice>> fetchProviders();

  Future<List<String>> fetchProviderModels();

  Future<List<String>> fetchProviderModelsForConfig(
    RuntimeProviderModelFetchRequest request,
  );

  Future<RuntimeProviderState> switchProvider(
    String id, {
    String? model,
    String? baseUrl,
  });
}

abstract interface class RuntimeApiClient
    implements RuntimeChatApiClient, RuntimeBrainConfigApiClient {}

class TasteCodeGrpcApi implements RuntimeApiClient {
  TasteCodeGrpcApi({
    required this.endpoint,
    this.pairingToken = '',
    this.runtimeAuthToken = '',
    grpc.ClientChannel? channel,
  })  : _channel = channel ?? _createChannel(endpoint),
        _ownsChannel = channel == null {
    _chatClient = chatpb.ChatServiceClient(_channel);
    _brainConfigClient = brainpb.BrainConfigServiceClient(_channel);
  }

  final String endpoint;
  final String pairingToken;
  final String runtimeAuthToken;
  final grpc.ClientChannel _channel;
  final bool _ownsChannel;
  late final chatpb.ChatServiceClient _chatClient;
  late final brainpb.BrainConfigServiceClient _brainConfigClient;

  static grpc.ClientChannel _createChannel(String endpoint) {
    final target = _parseEndpoint(endpoint);
    return grpc.ClientChannel(
      target.host,
      port: target.port,
      options: const grpc.ChannelOptions(
        credentials: grpc.ChannelCredentials.insecure(),
      ),
    );
  }

  static ({String host, int port}) _parseEndpoint(String endpoint) {
    final trimmed = endpoint.trim();
    if (trimmed.isEmpty) {
      return (host: '127.0.0.1', port: 8766);
    }
    final uri = trimmed.contains('://')
        ? Uri.parse(trimmed)
        : Uri.parse('grpc://$trimmed');
    final host = uri.host.trim().isEmpty ? '127.0.0.1' : uri.host.trim();
    final port = uri.hasPort ? uri.port : 8766;
    return (host: host, port: port);
  }

  Future<void> dispose() async {
    if (_ownsChannel) {
      await _channel.shutdown();
    }
  }

  @override
  Future<ChatHistoryMutationResult> archiveAllProjectChatHistory({
    String? cwd,
  }) async {
    final response = await _chatClient.archiveAllChats(
      chatpb.ArchiveAllChatsRequest(workspaceRoot: cwd?.trim() ?? ''),
      options: _callOptions(),
    );
    return _mutationResultFromProto(response.result);
  }

  @override
  Future<ChatHistoryMutationResult> archiveProjectChatHistory(
    String chatId, {
    String? cwd,
  }) async {
    final response = await _chatClient.archiveChat(
      chatpb.ArchiveChatRequest(
        chatId: chatId.trim(),
        workspaceRoot: cwd?.trim() ?? '',
      ),
      options: _callOptions(),
    );
    return _mutationResultFromProto(response.result);
  }

  @override
  Future<RuntimeSettings> fetchSettings() async {
    final response = await _brainConfigClient.getBrainConfig(
      brainpb.GetBrainConfigRequest(),
      options: _callOptions(),
    );
    return _runtimeSettingsFromProto(response.config);
  }

  @override
  Future<List<ProjectChatHistoryItem>> fetchProjectChatHistory({
    String? cwd,
  }) async {
    final response = await _chatClient.listChatHistory(
      chatpb.ListChatHistoryRequest(workspaceRoot: cwd?.trim() ?? ''),
      options: _callOptions(),
    );
    return response.history.map(_historyItemFromProto).toList();
  }

  @override
  Future<ProjectChatConversation> fetchProjectChatConversation(
    String chatId, {
    String? cwd,
  }) async {
    final response = await _chatClient.getChat(
      chatpb.GetChatRequest(
        chatId: chatId.trim(),
        workspaceRoot: cwd?.trim() ?? '',
      ),
      options: _callOptions(),
    );
    return _conversationFromProto(response.conversation);
  }

  @override
  Future<List<RuntimeProviderChoice>> fetchProviders() async {
    final response = await _brainConfigClient.getBrainConfig(
      brainpb.GetBrainConfigRequest(),
      options: _callOptions(),
    );
    return response.config.providers.map(_providerChoiceFromProto).toList();
  }

  @override
  Future<List<String>> fetchProviderModels() async {
    final response = await _brainConfigClient.fetchProviderModels(
      brainpb.FetchProviderModelsRequest(),
      options: _callOptions(),
    );
    return response.models
        .map((model) => model.trim())
        .where((model) => model.isNotEmpty)
        .toList();
  }

  @override
  Future<List<String>> fetchProviderModelsForConfig(
    RuntimeProviderModelFetchRequest request,
  ) async {
    final response = await _brainConfigClient.fetchProviderModels(
      brainpb.FetchProviderModelsRequest(
        providerId: request.id.trim(),
        type: request.type.trim(),
        baseUrl: request.baseUrl.trim(),
        auth: request.auth.trim(),
        apiKey: request.apiKey.trim(),
        openaiApi: request.openAIAPI.trim(),
        oauthProvider: request.oauthProvider.trim(),
        oauthTokenEnv: request.oauthTokenEnv.trim(),
        oauthTokenPath: request.oauthTokenPath.trim(),
        model: request.model.trim(),
      ),
      options: _callOptions(),
    );
    return response.models
        .map((model) => model.trim())
        .where((model) => model.isNotEmpty)
        .toList();
  }

  @override
  Future<RuntimeProviderState> switchProvider(
    String id, {
    String? model,
    String? baseUrl,
  }) async {
    final response = await _brainConfigClient.switchProvider(
      brainpb.SwitchProviderRequest(
        id: id.trim(),
        model: model?.trim() ?? '',
        baseUrl: baseUrl?.trim() ?? '',
      ),
      options: _callOptions(),
    );
    return _providerStateFromProto(response);
  }

  @override
  Future<RuntimeSettings> updateWorkspaceSettings(
    WorkspaceSettingsPatch patch,
  ) async {
    final response = await _brainConfigClient.updateBrainConfig(
      brainpb.UpdateBrainConfigRequest(
        settings: brainpb.JSONValue(json: jsonEncode(patch.settings.toJson())),
      ),
      options: _callOptions(),
    );
    return _runtimeSettingsFromProto(response.config);
  }

  grpc.CallOptions _callOptions() {
    final token = runtimeAuthToken.trim().isNotEmpty
        ? runtimeAuthToken.trim()
        : pairingToken.trim();
    if (token.isEmpty) {
      return grpc.CallOptions();
    }
    return grpc.CallOptions(metadata: {'Authorization': 'Bearer $token'});
  }

  static ProjectChatHistoryItem _historyItemFromProto(
    chatpb.ChatHistoryRow row,
  ) {
    return ProjectChatHistoryItem(
      chatId: row.chatId,
      sessionGroupId: row.sessionGroupId,
      title: chatHistoryDisplayTitle(row.title, fallback: row.preview),
      preview: row.preview,
      turnCount: row.turnCount,
      userCount: row.userCount,
      assistantCount: row.assistantCount,
      messageCount: row.messageCount,
      active: row.active,
      running: row.running,
      status: row.status,
      modelRoute: _modelRouteFromProto(row.modelRoute),
      createdAt: _dateTime(row.createdAt),
      updatedAt: _dateTime(row.updated),
    );
  }

  static ProjectChatConversation _conversationFromProto(
    chatpb.ChatConversation conversation,
  ) {
    return ProjectChatConversation(
      chatId: conversation.chatId,
      sessionGroupId: conversation.sessionGroupId,
      title: chatHistoryDisplayTitle(conversation.title),
      messages: conversation.messages
          .map((message) => ProjectChatMessage(
                role: message.role,
                text: message.text,
                createdAt: _dateTime(message.createdAt),
              ))
          .where((message) => message.text.trim().isNotEmpty)
          .toList(),
      modelRoute: _modelRouteFromProto(conversation.modelRoute),
      loadedThrough: conversation.loadedThrough,
      loadedThroughSeq: conversation.loadedThroughSeq.toInt(),
    );
  }

  static ChatModelRoute _modelRouteFromProto(chatpb.ChatModelRoute route) {
    return ChatModelRoute(
      providerId: route.providerId,
      providerLabel: route.providerLabel,
      model: route.model,
      baseUrl: route.baseUrl,
      modelProfileId: route.modelProfileId,
    );
  }

  static ChatHistoryMutationResult _mutationResultFromProto(
    chatpb.ChatHistoryMutationResponse response,
  ) {
    return ChatHistoryMutationResult(
      archived: response.archived == 0 ? response.removed : response.archived,
    );
  }

  static RuntimeSettings _runtimeSettingsFromProto(
    brainpb.BrainConfigView config,
  ) {
    final runtimeSettings = config.runtimeSettings.json.trim();
    if (runtimeSettings.isNotEmpty) {
      return RuntimeSettings.fromJson(_jsonMap(jsonDecode(runtimeSettings)));
    }
    final body = <String, dynamic>{
      'settings': _jsonMap(jsonDecode(config.settings.json)),
      'secrets': {
        for (final entry in config.secrets.entries)
          entry.key: {
            'configured': entry.value.configured,
            'source': entry.value.source,
            if (entry.value.label.trim().isNotEmpty) 'label': entry.value.label,
          },
      },
      'schemaVersion': config.schemaVersion,
      'warnings': config.warnings.toList(),
    };
    return RuntimeSettings.fromJson(body);
  }

  static RuntimeProviderChoice _providerChoiceFromProto(
    brainpb.ProviderChoice choice,
  ) {
    return RuntimeProviderChoice(
      id: choice.id,
      label: choice.label,
      type: choice.type,
      provider: choice.provider,
      model: choice.model,
      baseUrl: choice.baseUrl,
      openAIAPI: choice.openaiApi,
      auth: choice.auth,
      local: choice.local,
      conversationDisplay: choice.conversationDisplay,
      enabled: choice.enabled,
      available: choice.available,
      active: choice.active,
      detail: choice.detail,
    );
  }

  static RuntimeProviderState _providerStateFromProto(
    brainpb.SwitchProviderResponse response,
  ) {
    return RuntimeProviderState(
      id: response.id,
      label: response.label,
      provider: response.provider,
      model: response.model,
      baseUrl: response.baseUrl,
      auth: response.auth,
      settingsPath: response.settingsPath,
      contextMax: response.contextMax.toInt(),
    );
  }
}
