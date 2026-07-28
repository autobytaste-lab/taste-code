// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

class RuntimeApiClientBundle {
  RuntimeApiClientBundle({
    required this.chat,
    required this.brainConfig,
    required this.audioInference,
    required this.turn,
    TasteCodeGrpcApi? grpcClient,
  }) : _grpcClient = grpcClient;

  final RuntimeChatApiClient chat;
  final RuntimeBrainConfigApiClient brainConfig;
  final RuntimeAudioInferenceApiClient audioInference;
  final RuntimeTurnApiClient turn;
  final TasteCodeGrpcApi? _grpcClient;

  Future<void> disposeTransports() async {
    await _grpcClient?.dispose();
  }
}

RuntimeApiClientBundle runtimeApiClientsFor(
  TasteCodeApi api, {
  RuntimeApiTransport? transport,
  String grpcEndpoint = '',
}) {
  final resolvedTransport = transport ?? runtimeApiTransportFromEnvironment();
  if (resolvedTransport == RuntimeApiTransport.grpc) {
    final grpcApi = TasteCodeGrpcApi(
      endpoint: grpcEndpoint.trim().isEmpty
          ? runtimeGrpcEndpointFromEnvironment(httpBaseUrl: api.baseUrl)
          : grpcEndpoint.trim(),
      httpBaseUrl: api.baseUrl,
      pairingToken: api.pairingToken,
      runtimeAuthToken: api.runtimeAuthToken,
    );
    return RuntimeApiClientBundle(
      chat: grpcApi,
      brainConfig: grpcApi,
      audioInference: api,
      turn: grpcApi,
      grpcClient: grpcApi,
    );
  }
  return RuntimeApiClientBundle(
    chat: api,
    brainConfig: api,
    audioInference: api,
    turn: api,
  );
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
      httpBaseUrl: api.baseUrl,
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
      httpBaseUrl: api.baseUrl,
      pairingToken: api.pairingToken,
      runtimeAuthToken: api.runtimeAuthToken,
    );
  }
  return api;
}

RuntimeAudioInferenceApiClient runtimeAudioInferenceApiClientFor(
  TasteCodeApi api, {
  RuntimeApiTransport? transport,
  String grpcEndpoint = '',
}) {
  return api;
}

RuntimeTurnApiClient runtimeTurnApiClientFor(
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
      httpBaseUrl: api.baseUrl,
      pairingToken: api.pairingToken,
      runtimeAuthToken: api.runtimeAuthToken,
    );
  }
  return api;
}

abstract interface class RuntimeChatApiClient {
  Future<ProjectChatHistoryItem> createProjectChat({
    String? cwd,
    String title = 'New chat',
    ChatModelRoute modelRoute = ChatModelRoute.empty,
  });

  Future<List<ProjectChatHistoryItem>> fetchProjectChatHistory({String? cwd});

  Future<ProjectChatConversation> fetchProjectChatConversation(
    String chatId, {
    String? cwd,
    bool full = false,
  });

  Future<ChatDisplayState> fetchChatDisplayState(
    String chatId, {
    String? cwd,
  });

  Future<PagedActivityPage> fetchOlderChatActivity(
    String chatId, {
    required String cursor,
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
  Future<RuntimeOnboardingStatus> fetchOnboardingStatus();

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

abstract interface class RuntimeAudioInferenceApiClient {
  Future<RuntimeSpeechAudio> synthesizeSpeech(
    String text, {
    String voice = '',
    String model = '',
    double speed = 1.0,
    String format = 'wav',
  });
}

abstract interface class RuntimeTurnApiClient {
  Stream<RuntimeEvent> streamTurn(
    String input, {
    String? chatId,
    String? workspaceRoot,
    ChatModelRoute modelRoute = ChatModelRoute.empty,
    List<ChatAttachment> attachments = const [],
    String turnEconomyMode = '',
    String turnMode = '',
    String steerPrompt = '',
    ChatThinkingMode thinkingMode = ChatThinkingMode.general,
    Map<String, double> inferenceParameters = const <String, double>{},
    bool resume = false,
    int afterSeq = 0,
  });

  Future<void> stopTurn({
    String? chatId,
    String? workspaceRoot,
  });

  Future<RuntimeAssistantView> fetchTurnAssistantView({
    required String workspaceId,
    required String sessionId,
    required String turnId,
    String assistantMessageId = 'assistant',
  });
}

abstract interface class RuntimeApiClient
    implements
        RuntimeChatApiClient,
        RuntimeBrainConfigApiClient,
        RuntimeAudioInferenceApiClient,
        RuntimeTurnApiClient {}

class TasteCodeGrpcApi implements RuntimeApiClient {
  TasteCodeGrpcApi({
    required this.endpoint,
    this.httpBaseUrl = '',
    this.pairingToken = '',
    this.runtimeAuthToken = '',
    grpc.ClientChannel? channel,
  })  : _channel = channel ?? _createChannel(endpoint),
        _ownsChannel = channel == null {
    _chatClient = chatpb.ChatServiceClient(_channel);
    _brainConfigClient = brainpb.BrainConfigServiceClient(_channel);
    _turnClient = turnpb.TurnServiceClient(_channel);
  }

  final String endpoint;
  final String httpBaseUrl;
  final String pairingToken;
  final String runtimeAuthToken;
  final grpc.ClientChannel _channel;
  final bool _ownsChannel;
  late final chatpb.ChatServiceClient _chatClient;
  late final brainpb.BrainConfigServiceClient _brainConfigClient;
  late final turnpb.TurnServiceClient _turnClient;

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
  Future<ProjectChatHistoryItem> createProjectChat({
    String? cwd,
    String title = 'New chat',
    ChatModelRoute modelRoute = ChatModelRoute.empty,
  }) async {
    final httpApi = TasteCodeApi(
      baseUrl: httpBaseUrl,
      pairingToken: pairingToken,
      runtimeAuthToken: runtimeAuthToken,
    );
    try {
      return await httpApi.createProjectChat(
        cwd: cwd,
        title: title,
        modelRoute: modelRoute,
      );
    } finally {
      httpApi.dispose();
    }
  }

  @override
  Future<PagedActivityPage> fetchOlderChatActivity(
    String chatId, {
    required String cursor,
    String? cwd,
  }) async {
    final httpApi = TasteCodeApi(
      baseUrl: httpBaseUrl,
      pairingToken: pairingToken,
      runtimeAuthToken: runtimeAuthToken,
    );
    try {
      return await httpApi.fetchOlderChatActivity(
        chatId,
        cursor: cursor,
        cwd: cwd,
      );
    } finally {
      httpApi.dispose();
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
  Future<RuntimeOnboardingStatus> fetchOnboardingStatus() {
    throw UnsupportedError(
      'Onboarding status is currently available over the HTTP runtime API only.',
    );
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
    bool full = false,
  }) async {
    final response = await _chatClient.getChat(
      chatpb.GetChatRequest(
        chatId: chatId.trim(),
        workspaceRoot: cwd?.trim() ?? '',
        full: full,
      ),
      options: _callOptions(),
    );
    return _conversationFromProto(response.conversation);
  }

  @override
  Future<ChatDisplayState> fetchChatDisplayState(
    String chatId, {
    String? cwd,
  }) async {
    final baseUrl = httpBaseUrl.trim();
    if (baseUrl.isEmpty) {
      throw UnsupportedError(
        'Chat display state is currently available over the HTTP runtime API only.',
      );
    }
    final httpApi = TasteCodeApi(
      baseUrl: baseUrl,
      pairingToken: pairingToken,
      runtimeAuthToken: runtimeAuthToken,
    );
    // Use try/finally rather than .whenComplete: if the returned future is
    // cancelled by the caller (which can happen in the turn-stream path),
    // whenComplete does not run and the underlying http.Client would leak.
    try {
      return await httpApi.fetchChatDisplayState(chatId, cwd: cwd);
    } finally {
      httpApi.dispose();
    }
  }

  @override
  Future<List<RuntimeProviderChoice>> fetchProviders() async {
    // Provider token usage is currently attached by the HTTP `/api/providers`
    // response. The BrainConfig gRPC ProviderChoice proto does not yet expose
    // the usage summary fields, so reading providers through gRPC silently
    // drops token counters and the right-panel dashboard renders zeros. Use the
    // HTTP endpoint for this call until the proto/schema is extended.
    final httpApi = TasteCodeApi(
      baseUrl: httpBaseUrl,
      pairingToken: pairingToken,
      runtimeAuthToken: runtimeAuthToken,
    );
    try {
      return await httpApi.fetchProviders();
    } finally {
      httpApi.dispose();
    }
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

  @override
  Future<RuntimeSpeechAudio> synthesizeSpeech(
    String text, {
    String voice = '',
    String model = '',
    double speed = 1.0,
    String format = 'wav',
  }) {
    throw UnsupportedError(
      'Speech synthesis is currently available over the HTTP runtime API only.',
    );
  }

  @override
  Stream<RuntimeEvent> streamTurn(
    String input, {
    String? chatId,
    String? workspaceRoot,
    ChatModelRoute modelRoute = ChatModelRoute.empty,
    List<ChatAttachment> attachments = const [],
    String turnEconomyMode = '',
    String turnMode = '',
    String steerPrompt = '',
    ChatThinkingMode thinkingMode = ChatThinkingMode.general,
    Map<String, double> inferenceParameters = const <String, double>{},
    bool resume = false,
    int afterSeq = 0,
  }) async* {
    final request = turnpb.SubmitTurnRequest(
      input: input,
      chatId: chatId?.trim() ?? '',
      workspaceRoot: workspaceRoot?.trim() ?? '',
      modelRoute: _modelRouteToProto(modelRoute),
      turnEconomyMode: normalizeTurnEconomyMode(turnEconomyMode),
      turnMode: turnMode.trim(),
      steerPrompt: steerPrompt.trim(),
      dangerouslyDisableSandbox: true,
      resume: resume,
      afterSeq: fixnum.Int64(afterSeq),
    );
    request.attachments.addAll(attachments.map(_attachmentToProto));
    await for (final event
        in _turnClient.submitTurn(request, options: _callOptions())) {
      yield RuntimeEvent.fromJson(_turnEventToJson(event));
    }
  }

  @override
  Future<void> stopTurn({
    String? chatId,
    String? workspaceRoot,
  }) async {
    await _turnClient.stopTurn(
      turnpb.StopTurnRequest(
        chatId: chatId?.trim() ?? '',
        workspaceRoot: workspaceRoot?.trim() ?? '',
      ),
      options: _callOptions(),
    );
  }

  @override
  Future<RuntimeAssistantView> fetchTurnAssistantView({
    required String workspaceId,
    required String sessionId,
    required String turnId,
    String assistantMessageId = 'assistant',
  }) async {
    final baseUrl = httpBaseUrl.trim();
    if (baseUrl.isEmpty) {
      throw UnsupportedError(
        'Turn assistant views are currently available over the HTTP runtime API only.',
      );
    }
    final httpApi = TasteCodeApi(
      baseUrl: baseUrl,
      pairingToken: pairingToken,
      runtimeAuthToken: runtimeAuthToken,
    );
    try {
      return await httpApi.fetchTurnAssistantView(
        workspaceId: workspaceId,
        sessionId: sessionId,
        turnId: turnId,
        assistantMessageId: assistantMessageId,
      );
    } finally {
      httpApi.dispose();
    }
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
                reasoningText: message.reasoning,
                elements: _conversationElementsFromJsonPayload(
                  message.elementsJson,
                ),
                tools: _runtimeToolsFromJsonPayload(message.toolsJson),
                conversationDisplayMode: normalizeConversationDisplayMode(
                  message.conversationDisplayMode,
                ),
                createdAt: _dateTime(message.createdAt),
                attachments: _chatAttachmentsFromJsonPayload(
                  message.attachmentsJson,
                ),
                id: message.id,
                seq: message.seq.toInt(),
              ))
          .where((message) => message.hasDisplayContent)
          .toList(),
      modelRoute: _modelRouteFromProto(conversation.modelRoute),
      loadedThrough: conversation.loadedThrough,
      loadedThroughSeq: conversation.loadedThroughSeq.toInt(),
      displayWindowFrom: conversation.displayWindowFrom,
      displayWindowTo: conversation.displayWindowTo,
      totalMessages: conversation.totalMessages,
      hasMoreBefore: conversation.hasMoreBefore,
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

  static List<ConversationElement> _conversationElementsFromJsonPayload(
    String payload,
  ) {
    final decoded = _jsonListPayload(payload);
    if (decoded.isEmpty) {
      return const [];
    }
    return decoded
        .map((item) => _projectConversationElementFromJson(_jsonMap(item)))
        .whereType<ConversationElement>()
        .toList();
  }

  static List<RuntimeTool> _runtimeToolsFromJsonPayload(String payload) {
    final decoded = _jsonListPayload(payload);
    if (decoded.isEmpty) {
      return const [];
    }
    return decoded.map((item) => RuntimeTool.fromJson(_jsonMap(item))).toList();
  }

  static List<ChatAttachment> _chatAttachmentsFromJsonPayload(String payload) {
    final decoded = _jsonListPayload(payload);
    if (decoded.isEmpty) {
      return const [];
    }
    return decoded
        .map((item) => ChatAttachment.fromJson(_jsonMap(item)))
        .where((attachment) =>
            attachment.isPlugin || attachment.path.trim().isNotEmpty)
        .toList();
  }

  static List<dynamic> _jsonListPayload(String payload) {
    final trimmed = payload.trim();
    if (trimmed.isEmpty) {
      return const [];
    }
    try {
      final decoded = jsonDecode(trimmed);
      return decoded is List ? decoded : const [];
    } catch (_) {
      return const [];
    }
  }

  static chatpb.ChatModelRoute _modelRouteToProto(ChatModelRoute route) {
    return chatpb.ChatModelRoute(
      providerId: route.providerId.trim(),
      providerLabel: route.providerLabel.trim(),
      model: route.model.trim(),
      baseUrl: route.baseUrl.trim(),
      modelProfileId: route.modelProfileId.trim(),
    );
  }

  static turnpb.TurnAttachment _attachmentToProto(ChatAttachment attachment) {
    return turnpb.TurnAttachment(
      type: attachment.kind,
      path: attachment.path.trim(),
      name: attachment.displayName,
      isImage: attachment.isImage,
      temporary: attachment.temporary,
      id: attachment.pluginId.trim(),
      version: attachment.version.trim(),
      kind: attachment.pluginKind.trim(),
      description: attachment.description.trim(),
      icon: attachment.icon.trim(),
      enabled: attachment.enabled,
    );
  }

  static Map<String, dynamic> _turnEventToJson(
    turnpb.SubmitTurnResponse event,
  ) {
    final data = <String, dynamic>{
      if (event.seq.toInt() > 0) 'seq': event.seq.toInt(),
      'type': event.type,
      if (event.text.trim().isNotEmpty) 'text': event.text,
      if (event.reasoning.trim().isNotEmpty) 'reasoning': event.reasoning,
      if (event.status.trim().isNotEmpty) 'status': event.status,
      if (event.finishReason.trim().isNotEmpty)
        'finishReason': event.finishReason,
      if (event.hasTool()) 'tool': _turnToolToJson(event.tool),
      if (event.hasAsk()) 'ask': _turnAskToJson(event.ask),
      if (event.hasContext()) 'context': _turnContextToJson(event.context),
      if (event.hasTokenSpeed())
        'tokenSpeed': _turnTokenSpeedToJson(event.tokenSpeed),
      if (event.hasCompaction())
        'compaction': _turnCompactionToJson(event.compaction),
      if (event.hasProvider()) 'provider': _turnProviderToJson(event.provider),
      if (event.error.trim().isNotEmpty) 'error': event.error,
      if (event.durationMs.toInt() > 0) 'durationMs': event.durationMs.toInt(),
    };
    _addDecodedJson(data, 'result', event.resultJson);
    _addDecodedJson(data, 'workforce', event.workforceJson);
    _addDecodedJson(data, 'AutoByTaste', event.autobytasteJson);
    _addDecodedJson(data, 'uiErrors', event.uiErrorsJson);
    return data;
  }

  static Map<String, dynamic> _turnToolToJson(turnpb.TurnTool tool) => {
        if (tool.id.trim().isNotEmpty) 'id': tool.id,
        'name': tool.name,
        if (tool.input.trim().isNotEmpty) 'input': tool.input,
        if (tool.output.trim().isNotEmpty) 'output': tool.output,
        if (tool.imagePaths.isNotEmpty) 'imagePaths': tool.imagePaths.toList(),
        if (tool.imageUrls.isNotEmpty) 'imageUrls': tool.imageUrls.toList(),
        if (tool.isError) 'isError': true,
        if (tool.running) 'running': true,
      };

  static Map<String, dynamic> _turnAskToJson(turnpb.TurnAsk ask) => {
        'id': ask.id,
        'question': ask.question,
        if (ask.options.isNotEmpty) 'options': ask.options.toList(),
        if (ask.multiple) 'multiple': true,
      };

  static Map<String, dynamic> _turnContextToJson(turnpb.TurnContext context) =>
      {
        'used': context.used,
        'max': context.max,
        if (context.rawUsed > 0) 'rawUsed': context.rawUsed,
        if (context.overLimit) 'overLimit': true,
      };

  static Map<String, dynamic> _turnTokenSpeedToJson(
    turnpb.TurnTokenSpeed speed,
  ) =>
      {
        'outputTokens': speed.outputTokens,
        'tokensPerSecond': speed.tokensPerSecond,
        if (speed.promptProcessingMs.toInt() > 0)
          'promptProcessingMs': speed.promptProcessingMs.toInt(),
        if (speed.timeToFirstTokenMs.toInt() > 0)
          'timeToFirstTokenMs': speed.timeToFirstTokenMs.toInt(),
        if (speed.decodeMs.toInt() > 0) 'decodeMs': speed.decodeMs.toInt(),
      };

  static Map<String, dynamic> _turnCompactionToJson(
    turnpb.TurnCompaction compaction,
  ) =>
      {
        if (compaction.reason.trim().isNotEmpty) 'reason': compaction.reason,
        if (compaction.taskKind.trim().isNotEmpty)
          'taskKind': compaction.taskKind,
        if (compaction.backupId.trim().isNotEmpty)
          'backupId': compaction.backupId,
        if (compaction.removedMessageCount > 0)
          'removedMessageCount': compaction.removedMessageCount,
        if (compaction.beforeTokens > 0)
          'beforeTokens': compaction.beforeTokens,
        if (compaction.afterTokens > 0) 'afterTokens': compaction.afterTokens,
      };

  static Map<String, dynamic> _turnProviderToJson(
    turnpb.TurnProvider provider,
  ) =>
      {
        if (provider.model.trim().isNotEmpty) 'model': provider.model,
        if (provider.provider.trim().isNotEmpty) 'provider': provider.provider,
        if (provider.providerHealth.trim().isNotEmpty)
          'providerHealth': provider.providerHealth,
        if (provider.providerError.trim().isNotEmpty)
          'providerError': provider.providerError,
        if (provider.contextMax > 0) 'contextMax': provider.contextMax,
      };

  static void _addDecodedJson(
    Map<String, dynamic> data,
    String key,
    String payload,
  ) {
    final trimmed = payload.trim();
    if (trimmed.isEmpty) {
      return;
    }
    try {
      data[key] = jsonDecode(trimmed);
    } catch (_) {
      data[key] = trimmed;
    }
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
