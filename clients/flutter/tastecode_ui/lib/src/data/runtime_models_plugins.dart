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
        keys.contains('openai_codex');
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
    );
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

class ProjectAutoByTastetate {
  const ProjectAutoByTastetate({
    required this.projectId,
    required this.active,
    required this.skill,
    this.mode = '',
    this.requirement = '',
    this.autoClearSpecGate = false,
    this.workflowStage = '',
    this.selectedSkills = const [],
    required this.status,
    required this.blocked,
    required this.nextRequired,
    required this.milestones,
    required this.availableActions,
    this.specPath = '',
    this.specCommit = '',
    this.message = '',
    this.lastError,
  });

  const ProjectAutoByTastetate.inactive()
      : projectId = '',
        active = false,
        skill = '',
        mode = '',
        requirement = '',
        autoClearSpecGate = false,
        workflowStage = '',
        selectedSkills = const [],
        status = 'inactive',
        blocked = false,
        nextRequired = '',
        milestones = const {},
        availableActions = const [],
        specPath = '',
        specCommit = '',
        message = '',
        lastError = null;

  factory ProjectAutoByTastetate.fromJson(Object? json) {
    final data = _jsonMap(json);
    final status = _string(data['status']);
    return ProjectAutoByTastetate(
      projectId: _string(data['project_id']),
      active: data['active'] == true,
      skill: _string(data['skill']),
      mode: _string(data['mode']),
      requirement: _string(data['requirement']),
      autoClearSpecGate: data['auto_clear_spec_gate'] == true,
      workflowStage: _string(data['workflow_stage']),
      selectedSkills: _list(data['selected_skills']).map(_string).toList(),
      status: status.isEmpty ? 'inactive' : status,
      blocked: data['blocked'] == true,
      nextRequired: _string(data['next_required']),
      milestones: {
        for (final entry in _jsonMap(data['milestones']).entries)
          entry.key: entry.value == true,
      },
      availableActions: _list(data['available_actions'])
          .map((item) => AutoByTasteActionItem.fromJson(item))
          .toList(),
      specPath: _string(data['spec_path']),
      specCommit: _string(data['spec_commit']),
      message: _string(data['message']),
      lastError: data['last_error'] == null
          ? null
          : AutoByTasteValidationError.fromJson(data['last_error']),
    );
  }

  final String projectId;
  final bool active;
  final String skill;
  final String mode;
  final String requirement;
  final bool autoClearSpecGate;
  final String workflowStage;
  final List<String> selectedSkills;
  final String status;
  final bool blocked;
  final String nextRequired;
  final Map<String, bool> milestones;
  final List<AutoByTasteActionItem> availableActions;
  final String specPath;
  final String specCommit;
  final String message;
  final AutoByTasteValidationError? lastError;

  ProjectAutoByTastetate copyWith({
    String? projectId,
    bool? active,
    String? skill,
    String? mode,
    String? requirement,
    bool? autoClearSpecGate,
    String? workflowStage,
    List<String>? selectedSkills,
    String? status,
    bool? blocked,
    String? nextRequired,
    Map<String, bool>? milestones,
    List<AutoByTasteActionItem>? availableActions,
    String? specPath,
    String? specCommit,
    String? message,
    AutoByTasteValidationError? lastError,
    bool clearLastError = false,
  }) {
    return ProjectAutoByTastetate(
      projectId: projectId ?? this.projectId,
      active: active ?? this.active,
      skill: skill ?? this.skill,
      mode: mode ?? this.mode,
      requirement: requirement ?? this.requirement,
      autoClearSpecGate: autoClearSpecGate ?? this.autoClearSpecGate,
      workflowStage: workflowStage ?? this.workflowStage,
      selectedSkills: selectedSkills ?? this.selectedSkills,
      status: status ?? this.status,
      blocked: blocked ?? this.blocked,
      nextRequired: nextRequired ?? this.nextRequired,
      milestones: milestones ?? this.milestones,
      availableActions: availableActions ?? this.availableActions,
      specPath: specPath ?? this.specPath,
      specCommit: specCommit ?? this.specCommit,
      message: message ?? this.message,
      lastError: clearLastError ? null : lastError ?? this.lastError,
    );
  }

  bool get isTransformer => mode == 'transformer';

  ProjectAutoByTastetate withError(AutoByTasteValidationError error) {
    return copyWith(lastError: error);
  }

  ProjectAutoByTastetate withoutError() {
    return copyWith(clearLastError: true);
  }
}

class AutoByTasteActionItem {
  const AutoByTasteActionItem({
    required this.id,
    required this.label,
    this.skill = '',
    this.description = '',
  });

  factory AutoByTasteActionItem.fromJson(Object? json) {
    final data = _jsonMap(json);
    return AutoByTasteActionItem(
      id: _string(data['id']),
      label: _string(data['label']),
      skill: _string(data['skill']),
      description: _string(data['description']),
    );
  }

  final String id;
  final String label;
  final String skill;
  final String description;
}

class AutoByTasteValidationError {
  const AutoByTasteValidationError({
    required this.code,
    required this.message,
    this.milestone = '',
    this.nextRequired = '',
    this.missingPrerequisites = const [],
  });

  factory AutoByTasteValidationError.fromJson(Object? json) {
    final data = _jsonMap(json);
    return AutoByTasteValidationError(
      code: _string(data['code']),
      message: _string(data['message']),
      milestone: _string(data['milestone']),
      nextRequired: _string(data['next_required']),
      missingPrerequisites: _list(data['missing_prerequisites'])
          .map(_string)
          .where((value) => value.isNotEmpty)
          .toList(),
    );
  }

  final String code;
  final String message;
  final String milestone;
  final String nextRequired;
  final List<String> missingPrerequisites;
}

class ProjectAutoByTastetreamEvent {
  const ProjectAutoByTastetreamEvent({
    required this.type,
    required this.projectId,
    required this.connected,
    this.state,
  });

  factory ProjectAutoByTastetreamEvent.fromSseFrame(String frame) {
    final eventLine = frame
        .split('\n')
        .firstWhere((line) => line.startsWith('event:'), orElse: () => '');
    final eventType =
        eventLine.startsWith('event:') ? eventLine.substring(6).trim() : '';
    final dataLines = frame
        .split('\n')
        .where((line) => line.startsWith('data:'))
        .map((line) => line.substring(5).trim())
        .join('\n');
    if (dataLines.isEmpty) {
      return ProjectAutoByTastetreamEvent(
        type: eventType,
        projectId: '',
        connected: eventType == 'ready',
      );
    }
    final decoded = _jsonMap(jsonDecode(dataLines));
    final stateJson = decoded['state'];
    return ProjectAutoByTastetreamEvent(
      type: _string(decoded['type']).isEmpty
          ? eventType
          : _string(decoded['type']),
      projectId: _string(decoded['project_id']),
      connected: true,
      state:
          stateJson == null ? null : ProjectAutoByTastetate.fromJson(stateJson),
    );
  }

  final String type;
  final String projectId;
  final bool connected;
  final ProjectAutoByTastetate? state;
}

ProjectAutoByTastetate applyAutoByTasteRestState(
  ProjectAutoByTastetate previous,
  ProjectAutoByTastetate next,
) {
  return next.withoutError();
}

ProjectAutoByTastetate preserveAutoByTastetateOnFailure(
  ProjectAutoByTastetate previous, {
  required String code,
  required String message,
}) {
  return previous.withError(AutoByTasteValidationError(
    code: code,
    message: message,
  ));
}

bool shouldMarkAutoByTastetreamConnected(ProjectAutoByTastetreamEvent event) {
  return event.connected || event.state != null || event.type.trim().isNotEmpty;
}

bool shouldOpenAutoByTasteTabForState(ProjectAutoByTastetate state) {
  return state.active;
}

String AutoByTastetatusLabel(String status) {
  switch (status) {
    case 'active':
      return 'Active';
    case 'awaiting_user_review':
      return 'Awaiting review';
    case 'cleared':
      return 'Cleared';
    default:
      return 'Inactive';
  }
}

bool canRequestAutoByTasteMilestone(
  ProjectAutoByTastetate state,
  String milestone,
) {
  return state.nextRequired == milestone &&
      (!state.milestones.containsKey(milestone) ||
          state.milestones[milestone] == false);
}

ProjectAutoByTastetate projectAutoByTastetateFromRuntimeStatus(
  RuntimeAutoByTastetatus status, {
  required String projectId,
}) {
  if (!status.active) {
    return const ProjectAutoByTastetate.inactive();
  }
  return ProjectAutoByTastetate(
    projectId: projectId.trim(),
    active: status.active,
    skill: status.skill,
    mode: status.mode,
    requirement: status.requirement,
    autoClearSpecGate: status.autoClearSpecGate,
    workflowStage: status.workflowStage,
    selectedSkills: status.selectedSkills,
    status: status.status.trim().isEmpty ? 'active' : status.status,
    blocked: status.blocked,
    nextRequired: status.nextRequired,
    milestones: status.milestones,
    availableActions: const [],
    specPath: status.specPath,
    specCommit: status.specCommit,
    message: status.message,
  );
}

class RuntimeAutoByTastetatus {
  const RuntimeAutoByTastetatus({
    required this.active,
    required this.skill,
    required this.mode,
    required this.requirement,
    required this.autoClearSpecGate,
    required this.workflowStage,
    required this.gate,
    required this.status,
    required this.nextRequired,
    required this.blocked,
    required this.specPath,
    required this.specCommit,
    required this.message,
    this.milestones = const {},
    this.selectedSkills = const [],
  });

  const RuntimeAutoByTastetatus.inactive()
      : active = false,
        skill = '',
        mode = '',
        requirement = '',
        autoClearSpecGate = false,
        workflowStage = '',
        gate = '',
        status = 'inactive',
        nextRequired = '',
        blocked = false,
        specPath = '',
        specCommit = '',
        message = '',
        milestones = const {},
        selectedSkills = const [];

  factory RuntimeAutoByTastetatus.fromJson(Object? json) {
    if (json is! Map) {
      return const RuntimeAutoByTastetatus.inactive();
    }
    return RuntimeAutoByTastetatus(
      active: json['active'] == true,
      skill: _string(json['skill']),
      mode: _string(json['mode']),
      requirement: _string(json['requirement']),
      autoClearSpecGate: json['auto_clear_spec_gate'] == true,
      workflowStage: _string(json['workflow_stage']),
      gate: _string(json['gate']),
      status: _string(json['status'], fallback: 'inactive'),
      nextRequired: _string(json['next_required']),
      blocked: json['blocked'] == true,
      specPath: _string(json['spec_path']),
      specCommit: _string(json['spec_commit']),
      message: _string(json['message']),
      milestones: {
        for (final entry in _jsonMap(json['milestones']).entries)
          entry.key: entry.value == true,
      },
      selectedSkills: _list(json['selected_skills']).map(_string).toList(),
    );
  }

  final bool active;
  final String skill;
  final String mode;
  final String requirement;
  final bool autoClearSpecGate;
  final String workflowStage;
  final String gate;
  final String status;
  final String nextRequired;
  final bool blocked;
  final String specPath;
  final String specCommit;
  final String message;
  final Map<String, bool> milestones;
  final List<String> selectedSkills;

  String get label {
    if (!active) {
      return 'AutoByTaste inactive';
    }
    final stateLabel = switch (status) {
      'awaiting_user_review' => 'awaiting user review',
      'cleared' => 'cleared',
      _ => 'gate active',
    };
    final name = skill.trim().isEmpty ? 'AutoByTaste' : skill.trim();
    if (mode == 'transformer') {
      return '$name · transformer · $stateLabel';
    }
    return '$name · $stateLabel';
  }
}

class RuntimeSession {
  RuntimeSession({
    required this.model,
    required this.provider,
    required this.sessionId,
    required this.autosavePath,
    this.sessionBackend = '',
    this.sessionUri = '',
    required this.permissionMode,
    required this.cwd,
    required this.providerHealth,
    required this.providerError,
    required this.contextUsed,
    required this.contextMax,
    RuntimeAutoByTastetatus? AutoByTaste,
  }) : AutoByTaste = AutoByTaste ?? const RuntimeAutoByTastetatus.inactive();

  factory RuntimeSession.fromJson(Map<String, dynamic> json) {
    return RuntimeSession(
      model: _string(json['model']),
      provider: _string(json['provider']),
      sessionId: _string(json['sessionId']),
      autosavePath: _string(json['autosavePath']),
      sessionBackend: _string(json['sessionBackend']),
      sessionUri: _string(json['sessionUri']),
      permissionMode: normalizePermissionMode(_string(
        json['permissionMode'],
        fallback: tcPermissionModeDangerFullAccess,
      )),
      cwd: _string(json['cwd']),
      providerHealth: _string(json['providerHealth']),
      providerError: _string(json['providerError']),
      contextUsed: _int(json['contextUsed']),
      contextMax: _int(json['contextMax']),
      AutoByTaste: RuntimeAutoByTastetatus.fromJson(json['AutoByTaste']),
    );
  }

  final String model;
  final String provider;
  final String sessionId;
  final String autosavePath;
  final String sessionBackend;
  final String sessionUri;
  final String permissionMode;
  final String cwd;
  final String providerHealth;
  final String providerError;
  final int contextUsed;
  final int contextMax;
  final RuntimeAutoByTastetatus AutoByTaste;

  RuntimeSession copyWith({
    String? model,
    String? provider,
    int? contextMax,
    String? permissionMode,
    String? sessionBackend,
    String? sessionUri,
    RuntimeAutoByTastetatus? AutoByTaste,
  }) {
    return RuntimeSession(
      model: model ?? this.model,
      provider: provider ?? this.provider,
      sessionId: sessionId,
      autosavePath: autosavePath,
      sessionBackend: sessionBackend ?? this.sessionBackend,
      sessionUri: sessionUri ?? this.sessionUri,
      permissionMode: permissionMode ?? this.permissionMode,
      cwd: cwd,
      providerHealth: providerHealth,
      providerError: providerError,
      contextUsed: contextUsed,
      contextMax: contextMax ?? this.contextMax,
      AutoByTaste: AutoByTaste ?? this.AutoByTaste,
    );
  }
}

class ConversationSummary {
  ConversationSummary({
    required String chatId,
    required this.title,
    this.workspacePath = '',
    this.preview = '',
    this.turnCount = 0,
    this.userCount = 0,
    this.assistantCount = 0,
    this.messageCount = 0,
    this.toolCount = 0,
    this.active = false,
    this.running = false,
    this.waiting = false,
    this.status = '',
    this.modelRoute = ChatModelRoute.empty,
    this.hydrated = false,
    DateTime? createdAt,
    DateTime? updatedAt,
  })  : chatId = canonicalChatHistoryId(chatId),
        createdAt = createdAt ?? updatedAt ?? DateTime.now(),
        updatedAt = updatedAt ?? DateTime.now();

  factory ConversationSummary.fromChat(
    ChatConversation chat, {
    required bool active,
  }) {
    var toolCount = chat.toolFeed.length;
    var hasRunningTool = chat.toolFeed.any((tool) => tool.running);
    final countMessageTools = toolCount == 0;
    var title = chat.title;
    var titleResolved = false;
    var preview = chat.busy ? chat.status : 'No messages yet';
    var userCount = 0;
    var assistantCount = 0;
    for (final message in chat.messages) {
      final rawText = message.text;
      final text = chatMessagePreviewSource(message);
      final hasText = text.trim().isNotEmpty;
      if (message.role == MessageRole.user) {
        userCount += 1;
        if (!titleResolved && rawText.trim().isNotEmpty) {
          title = previewText(rawText, max: 72);
          titleResolved = true;
        }
      } else if (message.role == MessageRole.assistant) {
        assistantCount += 1;
      }
      if (hasText) {
        preview = previewText(text, max: 140);
      }
      if (countMessageTools) {
        toolCount += message.tools.length;
      }
      if (!hasRunningTool) {
        if (message.tools.values.any((tool) => tool.running)) {
          hasRunningTool = true;
        }
      }
    }
    return ConversationSummary(
      chatId: canonicalChatHistoryId(chat.id),
      title: title,
      workspacePath: chat.workspacePath,
      preview: preview,
      turnCount: userCount,
      userCount: userCount,
      assistantCount: assistantCount,
      messageCount: userCount + assistantCount,
      toolCount: toolCount,
      active: active,
      running: chat.hasLiveWork ||
          (hasRunningTool && !isTerminalConversationStatus(chat.status)),
      waiting: chat.status == 'waiting',
      status: chat.status,
      modelRoute: chat.modelRoute,
      hydrated: active,
      createdAt: chat.createdAt,
      updatedAt: chat.updatedAt,
    );
  }

  final String chatId;
  final String title;
  final String workspacePath;
  final String preview;
  final int turnCount;
  final int userCount;
  final int assistantCount;
  final int messageCount;
  final int toolCount;
  final bool active;
  final bool running;
  final bool waiting;
  final String status;
  final ChatModelRoute modelRoute;
  final bool hydrated;
  final DateTime createdAt;
  final DateTime updatedAt;

  ConversationSummary copyWith({
    String? chatId,
    String? title,
    String? workspacePath,
    String? preview,
    int? turnCount,
    int? userCount,
    int? assistantCount,
    int? messageCount,
    int? toolCount,
    bool? active,
    bool? running,
    bool? waiting,
    String? status,
    ChatModelRoute? modelRoute,
    bool? hydrated,
    DateTime? createdAt,
    DateTime? updatedAt,
  }) {
    return ConversationSummary(
      chatId: chatId ?? this.chatId,
      title: title ?? this.title,
      workspacePath: workspacePath ?? this.workspacePath,
      preview: preview ?? this.preview,
      turnCount: turnCount ?? this.turnCount,
      userCount: userCount ?? this.userCount,
      assistantCount: assistantCount ?? this.assistantCount,
      messageCount: messageCount ?? this.messageCount,
      toolCount: toolCount ?? this.toolCount,
      active: active ?? this.active,
      running: running ?? this.running,
      waiting: waiting ?? this.waiting,
      status: status ?? this.status,
      modelRoute: modelRoute ?? this.modelRoute,
      hydrated: hydrated ?? this.hydrated,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
    );
  }

  ConversationSummary applyBackgroundText(String text) {
    if (text.isEmpty) {
      return this;
    }
    final separator = preview.isEmpty || preview.endsWith(' ') ? '' : ' ';
    final nextPreview = previewText('$preview$separator$text', max: 140);
    return copyWith(preview: nextPreview, updatedAt: DateTime.now());
  }
}

bool conversationSummaryVisibleFieldsChanged(
  ConversationSummary before,
  ConversationSummary after,
) {
  return before.title != after.title ||
      before.preview != after.preview ||
      before.status != after.status ||
      before.running != after.running ||
      before.waiting != after.waiting ||
      before.active != after.active ||
      before.hydrated != after.hydrated ||
      before.toolCount != after.toolCount;
}

class ConversationDetailCachePolicy {
  const ConversationDetailCachePolicy({required this.maxHydratedInactive});

  final int maxHydratedInactive;

  static ConversationDetailCachePolicy forMobile() {
    return const ConversationDetailCachePolicy(maxHydratedInactive: 1);
  }

  static ConversationDetailCachePolicy forDesktop() {
    return const ConversationDetailCachePolicy(maxHydratedInactive: 3);
  }
}

class ConversationDetail {
  ConversationDetail({
    required this.chat,
    String? hydratedThrough,
    this.hydratedThroughSeq = 0,
    this.originalMessageCount = 0,
    this.isFullyLoaded = false,
    DateTime? lastAccessedAt,
  })  : hydratedThrough = hydratedThrough ?? DateTime.now().toIso8601String(),
        lastAccessedAt = lastAccessedAt ?? DateTime.now();

  factory ConversationDetail.fromProjectConversation(
    ProjectChatConversation conversation, {
    String workspacePath = '',
    RuntimeContext? context,
    String? hydratedThrough,
  }) {
    return ConversationDetail(
      chat: conversation.toChatConversation(
        workspacePath: workspacePath,
        context: context,
      ),
      hydratedThrough: hydratedThrough ??
          (conversation.loadedThrough.trim().isEmpty
              ? null
              : conversation.loadedThrough),
      hydratedThroughSeq: conversation.loadedThroughSeq,
      originalMessageCount: conversation.totalMessages,
      isFullyLoaded: !conversation.hasMoreBefore,
    );
  }

  final ChatConversation chat;
  final String hydratedThrough;
  final int hydratedThroughSeq;
  final int originalMessageCount;
  final bool isFullyLoaded;
  final DateTime lastAccessedAt;

  ConversationDetail markAccessed() {
    return ConversationDetail(
      chat: chat,
      hydratedThrough: hydratedThrough,
      hydratedThroughSeq: hydratedThroughSeq,
      originalMessageCount: originalMessageCount,
      isFullyLoaded: isFullyLoaded,
      lastAccessedAt: DateTime.now(),
    );
  }

  ConversationDetail markFullyLoaded() {
    return ConversationDetail(
      chat: chat,
      hydratedThrough: hydratedThrough,
      hydratedThroughSeq: hydratedThroughSeq,
      originalMessageCount: originalMessageCount,
      isFullyLoaded: true,
      lastAccessedAt: lastAccessedAt,
    );
  }
}

class ConversationStore {
  ConversationStore({
    this.cachePolicy = const ConversationDetailCachePolicy(
      maxHydratedInactive: 1,
    ),
  });

  final ConversationDetailCachePolicy cachePolicy;
  final summaries = <String, ConversationSummary>{};
  final _details = <String, ConversationDetail>{};
  String activeChatId = '';
  int _detailEvictionCount = 0;
  int _inactiveStreamTextCharsReceived = 0;
  int _inactiveStreamTextCharsRetained = 0;
  final _protectedDetailIds = <String>{};

  int get cachedSummaryCount => summaries.length;

  int get hydratedDetailCount => _details.length;

  int get detailEvictionCount => _detailEvictionCount;

  int get inactiveStreamTextCharsReceived => _inactiveStreamTextCharsReceived;

  int get inactiveStreamTextCharsRetained => _inactiveStreamTextCharsRetained;

  Set<String> get protectedDetailIds => Set.unmodifiable(_protectedDetailIds);

  ConversationDetail? detailFor(String chatId) =>
      _details[canonicalChatHistoryId(chatId)];

  ConversationSummary? summaryFor(String chatId) =>
      summaries[canonicalChatHistoryId(chatId)];

  void upsertSummary(ConversationSummary summary) {
    final canonical = canonicalChatHistoryId(summary.chatId);
    if (canonical.isEmpty) {
      return;
    }
    summaries[canonical] = summary.copyWith(chatId: canonical);
  }

  ConversationSummary _summaryForHydratedChat(
    ChatConversation chat, {
    required bool active,
    required bool hydrated,
    int originalMessageCount = 0,
  }) {
    final chatId = canonicalChatHistoryId(chat.id);
    final previous = summaries[chatId];
    return ConversationSummary.fromChat(chat, active: active).copyWith(
      chatId: chatId,
      hydrated: hydrated,
      messageCount: originalMessageCount > chat.messages.length
          ? originalMessageCount
          : chat.messages.length,
      // Hydrating/selecting a saved history item is a read action, not new chat
      // activity. Keep the summary timestamps that came from the history index
      // so sidebar ordering stays stable when the user clicks a chat.
      createdAt: previous?.createdAt,
      updatedAt: previous?.updatedAt,
    );
  }

  void activateHydrated(ChatConversation chat) {
    final chatId = canonicalChatHistoryId(chat.id);
    activeChatId = chatId;
    _details[chatId] = ConversationDetail(chat: chat);
    summaries[chatId] = _summaryForHydratedChat(
      chat,
      active: true,
      hydrated: true,
    );
    _markInactiveSummaries();
    _compactInactiveDetailsIfNeeded();
  }

  void hydrate(ConversationDetail detail) {
    final chatId = canonicalChatHistoryId(detail.chat.id);
    activeChatId = chatId;
    _details[chatId] = detail.markAccessed();
    summaries[chatId] = _summaryForHydratedChat(
      detail.chat,
      active: true,
      hydrated: true,
      originalMessageCount: detail.originalMessageCount,
    );
    _markInactiveSummaries();
    _compactInactiveDetailsIfNeeded();
  }

  void cacheHydratedDetail(ConversationDetail detail) {
    final chatId = canonicalChatHistoryId(detail.chat.id);
    _details[chatId] = detail.markAccessed();
    summaries[chatId] = _summaryForHydratedChat(
      detail.chat,
      active: chatId == canonicalChatHistoryId(activeChatId),
      hydrated: true,
      originalMessageCount: detail.originalMessageCount,
    );
    _markInactiveSummaries();
    _compactInactiveDetailsIfNeeded();
  }

  void enforceCachePressure({
    required String activeChatId,
    required bool highPressure,
    Set<String> protectedChatIds = const {},
  }) {
    setProtectedDetails(protectedChatIds);
    if (!highPressure) {
      return;
    }
    this.activeChatId = canonicalChatHistoryId(activeChatId);
    _compactInactiveDetailsIfNeeded();
  }

  void setProtectedDetails(Set<String> chatIds) {
    _protectedDetailIds
      ..clear()
      ..addAll(chatIds.map(canonicalChatHistoryId).where(
            (chatId) => chatId.isNotEmpty,
          ));
  }

  void applyBackgroundText(
    String chatId,
    String text, {
    bool? running,
    bool? waiting,
    String? status,
    bool? active,
    bool? hydrated,
  }) {
    final canonical = canonicalChatHistoryId(chatId);
    final current = summaries[canonical] ??
        ConversationSummary(chatId: canonical, title: 'Chat history');
    summaries[canonical] = current.applyBackgroundText(text).copyWith(
          chatId: canonical,
          running: running ?? true,
          waiting: waiting ?? current.waiting,
          status: status ?? current.status,
          active: active ?? canonical == canonicalChatHistoryId(activeChatId),
          hydrated: hydrated ?? _details.containsKey(canonical),
        );
  }

  void recordInactiveStreamTextRetention({
    required int receivedChars,
    required int retainedChars,
  }) {
    if (receivedChars <= 0 && retainedChars <= 0) {
      return;
    }
    _inactiveStreamTextCharsReceived += receivedChars < 0 ? 0 : receivedChars;
    _inactiveStreamTextCharsRetained += retainedChars < 0 ? 0 : retainedChars;
  }

  void compact(String chatId) {
    final canonical = canonicalChatHistoryId(chatId);
    if (canonical == canonicalChatHistoryId(activeChatId) ||
        _isProtectedDetail(canonical)) {
      return;
    }
    final removed = _details.remove(canonical) != null;
    if (removed) {
      _detailEvictionCount += 1;
    }
    final summary = summaries[canonical];
    if (summary != null) {
      summaries[canonical] = summary.copyWith(hydrated: false, active: false);
    }
  }

  void remove(String chatId) {
    final canonical = canonicalChatHistoryId(chatId);
    _details.remove(canonical);
    summaries.remove(canonical);
    if (canonicalChatHistoryId(activeChatId) == canonical) {
      activeChatId = '';
    }
  }

  void clear() {
    _details.clear();
    summaries.clear();
    activeChatId = '';
    _detailEvictionCount = 0;
    _inactiveStreamTextCharsReceived = 0;
    _inactiveStreamTextCharsRetained = 0;
    _protectedDetailIds.clear();
  }

  void _markInactiveSummaries() {
    final active = canonicalChatHistoryId(activeChatId);
    for (final entry in summaries.entries.toList()) {
      if (entry.key != active && entry.value.active) {
        summaries[entry.key] = entry.value.copyWith(active: false);
      }
    }
  }

  void _compactInactiveDetailsIfNeeded() {
    final evictableInactive = _details.values
        .where((detail) =>
            canonicalChatHistoryId(detail.chat.id) !=
                canonicalChatHistoryId(activeChatId) &&
            !_isProtectedDetail(detail.chat.id))
        .toList()
      ..sort((a, b) => _compareEvictionPriority(a, b));
    final excess = evictableInactive.length - cachePolicy.maxHydratedInactive;
    if (excess <= 0) {
      return;
    }
    for (final detail in evictableInactive.take(excess)) {
      compact(detail.chat.id);
    }
  }

  bool _isProtectedDetail(String chatId) {
    final canonical = canonicalChatHistoryId(chatId);
    if (_protectedDetailIds.contains(canonical)) {
      return true;
    }
    final detail = _details[canonical];
    final chat = detail?.chat;
    final summary = summaries[canonical];
    if (chat != null) {
      if (chat.hasLiveWork) {
        return true;
      }
      if (_isWaitingStatus(chat.status)) {
        return true;
      }
      if (chat.activeAssistant?.asks.isNotEmpty == true) {
        return true;
      }
    }
    return summary?.running == true ||
        summary?.waiting == true ||
        _isWaitingStatus(summary?.status ?? '');
  }

  int _compareEvictionPriority(ConversationDetail a, ConversationDetail b) {
    final byCompletion = _evictionCompletionRank(a.chat)
        .compareTo(_evictionCompletionRank(b.chat));
    if (byCompletion != 0) {
      return byCompletion;
    }
    final bySize =
        _retainedTextChars(b.chat).compareTo(_retainedTextChars(a.chat));
    if (bySize != 0) {
      return bySize;
    }
    return a.lastAccessedAt.compareTo(b.lastAccessedAt);
  }

  int _retainedTextChars(ChatConversation chat) {
    var total = 0;
    for (final message in chat.messages) {
      total += message.text.length + message.reasoningText.length;
    }
    return total;
  }

  int _evictionCompletionRank(ChatConversation chat) {
    return isTerminalConversationStatus(chat.status) ? 0 : 1;
  }

  bool _isWaitingStatus(String status) {
    final normalized = status.trim().toLowerCase();
    return normalized == 'waiting' ||
        normalized == 'waiting for answer' ||
        normalized == 'waiting for approval' ||
        normalized == 'waiting for permission' ||
        normalized.contains('waiting');
  }
}

class ProjectChatHistoryItem {
  ProjectChatHistoryItem({
    required String chatId,
    String? sessionGroupId,
    required this.title,
    required this.preview,
    required this.turnCount,
    required this.userCount,
    required this.assistantCount,
    required this.messageCount,
    required this.active,
    required this.running,
    required this.status,
    this.modelRoute = ChatModelRoute.empty,
    DateTime? createdAt,
    DateTime? updatedAt,
  })  : chatId = canonicalChatHistoryId(chatId),
        sessionGroupId = canonicalChatHistoryId(
          sessionGroupId?.trim().isNotEmpty == true ? sessionGroupId! : chatId,
        ),
        createdAt = createdAt ?? updatedAt ?? DateTime.now(),
        updatedAt = updatedAt ?? createdAt ?? DateTime.now();

  factory ProjectChatHistoryItem.fromJson(Map<String, dynamic> json) {
    final chatId = canonicalChatHistoryId(_string(json['chatId']));
    final sessionGroupId = canonicalChatHistoryId(
      _string(
        json['sessionGroupId'] ??
            json['session_group_id'] ??
            json['groupId'] ??
            json['group_id'],
        fallback: chatId,
      ),
    );
    final rawTitle = _string(json['title']);
    final preview = _string(json['preview']);
    return ProjectChatHistoryItem(
      chatId: chatId,
      sessionGroupId: sessionGroupId,
      title: chatHistoryDisplayTitle(
        _isIdentifierHistoryTitle(rawTitle, chatId) ? '' : rawTitle,
        fallback: preview,
      ),
      preview: preview,
      turnCount: _int(json['turnCount']),
      userCount: _int(json['userCount'], fallback: _int(json['turnCount'])),
      assistantCount: _int(json['assistantCount']),
      messageCount: _int(json['messageCount']),
      active: _bool(json['active']),
      running: _bool(json['running']),
      status: _string(json['status']),
      modelRoute: ChatModelRoute.fromJson(json),
      createdAt: _dateTime(
        json['createdAt'] ?? json['created'] ?? json['updated'],
        fallback: DateTime.fromMillisecondsSinceEpoch(0),
      ),
      updatedAt: _dateTime(
        json['updatedAt'] ??
            json['updated'] ??
            json['createdAt'] ??
            json['created'],
        fallback: DateTime.fromMillisecondsSinceEpoch(0),
      ),
    );
  }

  factory ProjectChatHistoryItem.fromChat(
    ChatConversation chat, {
    required bool active,
  }) {
    final rawTitle = chat.resolvedTitle;
    return ProjectChatHistoryItem(
      chatId: canonicalChatHistoryId(chat.id),
      sessionGroupId: canonicalChatHistoryId(chat.id),
      title: chatHistoryDisplayTitle(
        _isIdentifierHistoryTitle(rawTitle, chat.id) ? '' : rawTitle,
        fallback: chat.preview,
      ),
      preview: chat.preview,
      turnCount: chat.userCount,
      userCount: chat.userCount,
      assistantCount: chat.assistantCount,
      messageCount: chat.messageCount,
      active: active,
      running: chat.hasLiveWork,
      status: chat.status,
      modelRoute: chat.modelRoute,
      createdAt: chat.createdAt,
      updatedAt: chat.updatedAt,
    );
  }

  factory ProjectChatHistoryItem.fromSummary(ConversationSummary summary) {
    final rawTitle =
        summary.title.trim().isEmpty ? 'Chat history' : summary.title;
    return ProjectChatHistoryItem(
      chatId: canonicalChatHistoryId(summary.chatId),
      sessionGroupId: canonicalChatHistoryId(summary.chatId),
      title: chatHistoryDisplayTitle(
        _isIdentifierHistoryTitle(rawTitle, summary.chatId) ? '' : rawTitle,
        fallback: summary.preview,
      ),
      preview: summary.preview,
      turnCount: summary.turnCount,
      userCount: summary.userCount,
      assistantCount: summary.assistantCount,
      messageCount: summary.messageCount,
      active: summary.active,
      running: summary.running,
      status: summary.status,
      modelRoute: summary.modelRoute,
      createdAt: summary.createdAt,
      updatedAt: summary.updatedAt,
    );
  }

  final String chatId;
  final String sessionGroupId;
  final String title;
  final String preview;
  final int turnCount;
  final int userCount;
  final int assistantCount;
  final int messageCount;
  final bool active;
  final bool running;
  final String status;
  final ChatModelRoute modelRoute;
  final DateTime createdAt;
  final DateTime updatedAt;

  String get promptSummary {
    final summary = title.trim().isNotEmpty ? title.trim() : preview.trim();
    return summary.isEmpty ? 'Chat history' : summary;
  }

  ProjectChatHistoryItem copyWith({
    String? chatId,
    String? sessionGroupId,
    String? title,
    String? preview,
    int? turnCount,
    int? userCount,
    int? assistantCount,
    int? messageCount,
    bool? active,
    bool? running,
    String? status,
    ChatModelRoute? modelRoute,
    DateTime? createdAt,
    DateTime? updatedAt,
  }) {
    return ProjectChatHistoryItem(
      chatId: chatId ?? this.chatId,
      sessionGroupId: sessionGroupId ?? this.sessionGroupId,
      title: title ?? this.title,
      preview: preview ?? this.preview,
      turnCount: turnCount ?? this.turnCount,
      userCount: userCount ?? this.userCount,
      assistantCount: assistantCount ?? this.assistantCount,
      messageCount: messageCount ?? this.messageCount,
      active: active ?? this.active,
      running: running ?? this.running,
      status: status ?? this.status,
      modelRoute: modelRoute ?? this.modelRoute,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
    );
  }
}

class ChatDisplayState {
  ChatDisplayState({
    required String chatId,
    this.workspaceRoot = '',
    this.status = 'ready',
    this.running = false,
    this.loadedThroughSeq = 0,
    List<ProjectChatMessage> messages = const [],
    this.activeTurn,
    this.retainedByBackend = false,
    this.truncated = false,
    this.omittedMessages = 0,
    this.modelRoute = ChatModelRoute.empty,
    this.context,
    ChatDisplayStateMetrics? metrics,
  })  : chatId = canonicalChatHistoryId(chatId),
        messages = List<ProjectChatMessage>.unmodifiable(messages),
        metrics = metrics ?? ChatDisplayStateMetrics.empty;

  factory ChatDisplayState.fromJson(Map<String, dynamic> json) {
    final activeTurnJson = _jsonMap(json['activeTurn'] ?? json['active_turn']);
    final contextJson = _jsonMap(json['context']);
    return ChatDisplayState(
      chatId: _string(json['chatId']),
      workspaceRoot: _string(json['workspaceRoot'] ?? json['workspace_root']),
      status: _string(json['status'], fallback: 'ready'),
      running: _bool(json['running']),
      loadedThroughSeq:
          _int(json['loadedThroughSeq'] ?? json['loaded_through_seq']),
      messages: _list(json['messages'])
          .map((item) => ProjectChatMessage.fromJson(_jsonMap(item)))
          .where((message) => message.hasDisplayContent)
          .toList(),
      activeTurn: activeTurnJson.isEmpty
          ? null
          : ChatDisplayTurnState.fromJson(activeTurnJson),
      retainedByBackend:
          _bool(json['retainedByBackend'] ?? json['retained_by_backend']),
      truncated: _bool(json['truncated']),
      omittedMessages:
          _int(json['omittedMessages'] ?? json['omitted_messages']),
      modelRoute: ChatModelRoute.fromJson(json),
      context:
          contextJson.isEmpty ? null : RuntimeContext.fromJson(contextJson),
      metrics: ChatDisplayStateMetrics.fromJson(_jsonMap(json['metrics'])),
    );
  }

  final String chatId;
  final String workspaceRoot;
  final String status;
  final bool running;
  final int loadedThroughSeq;
  final List<ProjectChatMessage> messages;
  final ChatDisplayTurnState? activeTurn;
  final bool retainedByBackend;
  final bool truncated;
  final int omittedMessages;
  final ChatModelRoute modelRoute;
  final RuntimeContext? context;
  final ChatDisplayStateMetrics metrics;

  bool get hasActiveTurn => activeTurn != null;

  ChatConversation toChatConversation({
    String title = 'Chat history',
    List<ActiveSkillRef> activeSkills = const [],
    RuntimeContext? fallbackContext,
    String fallbackWorkspacePath = '',
  }) {
    final conversation = ProjectChatConversation(
      chatId: chatId,
      title: title,
      messages: messages,
      activeSkills: activeSkills,
      modelRoute: modelRoute,
      loadedThroughSeq: loadedThroughSeq,
      totalMessages: metrics.messageCount > 0
          ? metrics.messageCount
          : omittedMessages + messages.length,
      hasMoreBefore: truncated || omittedMessages > 0,
    ).toChatConversation(
      context: context ?? fallbackContext,
      workspacePath:
          workspaceRoot.trim().isEmpty ? fallbackWorkspacePath : workspaceRoot,
    );
    conversation.status = status;
    conversation.busy = running;
    final active = running
        ? activeTurn?.toChatMessage(
            fallbackDisplayMode: _conversationDisplayModeForRoute(modelRoute),
          )
        : null;
    if (active != null &&
        (active.text.trim().isNotEmpty ||
            active.reasoningText.trim().isNotEmpty ||
            active.tools.isNotEmpty ||
            active.asks.isNotEmpty ||
            active.activity.trim().isNotEmpty)) {
      conversation.activeAssistant = active;
      insertChatMessageInDisplayOrder(conversation.messages, active);
    }
    return conversation;
  }
}

class ChatDisplayTurnState {
  ChatDisplayTurnState({
    this.turnId = 0,
    this.startedAt,
    this.closed = false,
    this.seq = 0,
    this.text = '',
    this.textPreview = '',
    this.reasoning = '',
    this.reasoningPreview = '',
    this.status = 'running',
    this.finishReason = '',
    this.error = '',
    List<RuntimeTool> tools = const [],
    List<RuntimeAsk> asks = const [],
    this.context,
    this.provider,
    this.tokenSpeed,
    this.outputTruncated = false,
  })  : tools = List<RuntimeTool>.unmodifiable(tools),
        asks = List<RuntimeAsk>.unmodifiable(asks);

  factory ChatDisplayTurnState.fromJson(Map<String, dynamic> json) {
    final contextJson = _jsonMap(json['context']);
    final providerJson = _jsonMap(json['provider']);
    final tokenSpeedJson = _jsonMap(json['tokenSpeed'] ?? json['token_speed']);
    return ChatDisplayTurnState(
      turnId: _int(json['turnId'] ?? json['turn_id']),
      startedAt:
          DateTime.tryParse(_string(json['startedAt'] ?? json['started_at'])),
      closed: _bool(json['closed']),
      seq: _int(json['seq']),
      text: _string(json['text']),
      textPreview: _string(json['textPreview'] ?? json['text_preview']),
      reasoning: _string(json['reasoning']),
      reasoningPreview:
          _string(json['reasoningPreview'] ?? json['reasoning_preview']),
      status: _string(json['status'], fallback: 'running'),
      finishReason: _string(json['finishReason'] ?? json['finish_reason']),
      error: _string(json['error']),
      tools: _list(json['tools'])
          .map((item) => RuntimeTool.fromJson(_jsonMap(item)))
          .toList(),
      asks: _list(json['asks'])
          .map((item) => RuntimeAsk.fromJson(_jsonMap(item)))
          .toList(),
      context:
          contextJson.isEmpty ? null : RuntimeContext.fromJson(contextJson),
      provider:
          providerJson.isEmpty ? null : RuntimeProvider.fromJson(providerJson),
      tokenSpeed: tokenSpeedJson.isEmpty
          ? null
          : RuntimeTokenSpeed.fromJson(tokenSpeedJson),
      outputTruncated:
          _bool(json['outputTruncated'] ?? json['output_truncated']),
    );
  }

  final int turnId;
  final DateTime? startedAt;
  final bool closed;
  final int seq;
  final String text;
  final String textPreview;
  final String reasoning;
  final String reasoningPreview;
  final String status;
  final String finishReason;
  final String error;
  final List<RuntimeTool> tools;
  final List<RuntimeAsk> asks;
  final RuntimeContext? context;
  final RuntimeProvider? provider;
  final RuntimeTokenSpeed? tokenSpeed;
  final bool outputTruncated;

  String get displayText =>
      outputTruncated && textPreview.trim().isNotEmpty ? textPreview : text;

  String get displayReasoning =>
      outputTruncated && reasoningPreview.trim().isNotEmpty
          ? reasoningPreview
          : reasoning;

  ChatMessage? toChatMessage({
    ConversationDisplayMode fallbackDisplayMode = ConversationDisplayMode.codex,
  }) {
    if (!hasDisplayPayload) {
      return null;
    }
    final message = ChatMessage.assistant(
      '',
      turnDone: closed,
      startedAt: startedAt,
      conversationDisplayMode: fallbackDisplayMode,
      finishReason: finishReason,
    );
    final reasoningText = displayReasoning;
    if (reasoningText.trim().isNotEmpty) {
      message.appendReasoning(reasoningText);
    }
    final visibleText = displayText;
    if (visibleText.trim().isNotEmpty) {
      message.appendText(visibleText);
    }
    for (final tool in tools) {
      message.upsertTool(tool);
    }
    for (final ask in asks) {
      message.appendAsk(ask);
    }
    if (closed) {
      message.markTurnDone();
    } else {
      message.setActivity(status);
    }
    if (finishReason.trim().isNotEmpty) {
      message.setFinishReason(finishReason);
    }
    final speed = tokenSpeed;
    if (speed != null) {
      message.ttftMs = speed.timeToFirstTokenMs;
      message.tokensPerSecond = speed.tokensPerSecond;
    }
    return message;
  }

  bool get hasDisplayPayload =>
      displayText.trim().isNotEmpty ||
      displayReasoning.trim().isNotEmpty ||
      tools.isNotEmpty ||
      asks.isNotEmpty ||
      status.trim().isNotEmpty ||
      error.trim().isNotEmpty;
}

class ChatDisplayStateMetrics {
  const ChatDisplayStateMetrics({
    required this.messageCount,
    required this.renderedMessages,
    required this.retainedEventCount,
    required this.textChars,
    required this.reasoningChars,
    required this.toolCount,
  });

  factory ChatDisplayStateMetrics.fromJson(Map<String, dynamic> json) {
    return ChatDisplayStateMetrics(
      messageCount: _int(json['messageCount'] ?? json['message_count']),
      renderedMessages:
          _int(json['renderedMessages'] ?? json['rendered_messages']),
      retainedEventCount:
          _int(json['retainedEventCount'] ?? json['retained_event_count']),
      textChars: _int(json['textChars'] ?? json['text_chars']),
      reasoningChars: _int(json['reasoningChars'] ?? json['reasoning_chars']),
      toolCount: _int(json['toolCount'] ?? json['tool_count']),
    );
  }

  static const empty = ChatDisplayStateMetrics(
    messageCount: 0,
    renderedMessages: 0,
    retainedEventCount: 0,
    textChars: 0,
    reasoningChars: 0,
    toolCount: 0,
  );

  final int messageCount;
  final int renderedMessages;
  final int retainedEventCount;
  final int textChars;
  final int reasoningChars;
  final int toolCount;
}

class ChatHistoryMutationResult {
  ChatHistoryMutationResult({required this.archived});

  factory ChatHistoryMutationResult.fromJson(Map<String, dynamic> json) {
    return ChatHistoryMutationResult(
      archived: _int(json['archived'], fallback: _int(json['removed'])),
    );
  }

  final int archived;
}

class ProjectChatConversation {
  ProjectChatConversation({
    required String chatId,
    String? sessionGroupId,
    required this.title,
    required List<ProjectChatMessage> messages,
    this.activeSkills = const [],
    this.modelRoute = ChatModelRoute.empty,
    this.loadedThrough = '',
    this.loadedThroughSeq = 0,
    this.displayWindowFrom = 0,
    this.displayWindowTo = 0,
    this.totalMessages = 0,
    this.hasMoreBefore = false,
  })  : chatId = canonicalChatHistoryId(chatId),
        sessionGroupId = canonicalChatHistoryId(
          sessionGroupId?.trim().isNotEmpty == true ? sessionGroupId! : chatId,
        ),
        messages = orderProjectChatMessagesForDisplay(messages);

  factory ProjectChatConversation.fromJson(Map<String, dynamic> json) {
    final chatId = canonicalChatHistoryId(_string(json['chatId']));
    final sessionGroupId = canonicalChatHistoryId(
      _string(
        json['sessionGroupId'] ??
            json['session_group_id'] ??
            json['groupId'] ??
            json['group_id'],
        fallback: chatId,
      ),
    );
    final messages = _list(json['messages'])
        .map((item) => ProjectChatMessage.fromJson(_jsonMap(item)))
        .where((message) => message.hasDisplayContent)
        .toList();
    final rawTitle = _string(json['title'], fallback: 'Chat history');
    final fallbackTitle = messages
        .firstWhere(
          (message) => message.role.trim().toLowerCase() == 'user',
          orElse: () => messages.isEmpty
              ? ProjectChatMessage(role: '', text: '')
              : messages.first,
        )
        .text;
    return ProjectChatConversation(
      chatId: chatId,
      sessionGroupId: sessionGroupId,
      title: chatHistoryDisplayTitle(
        _isIdentifierHistoryTitle(rawTitle, chatId) ? '' : rawTitle,
        fallback: fallbackTitle,
      ),
      messages: messages,
      activeSkills: _list(json['activeSkills'] ?? json['active_skills'])
          .map((item) => ActiveSkillRef.fromJson(_jsonMap(item)))
          .where((skill) => skill.id.trim().isNotEmpty)
          .toList(),
      modelRoute: ChatModelRoute.fromJson(json),
      loadedThrough: _string(json['loadedThrough']),
      loadedThroughSeq:
          _int(json['loadedThroughSeq'] ?? json['loaded_through_seq']),
      displayWindowFrom:
          _int(json['displayWindowFrom'] ?? json['display_window_from']),
      displayWindowTo: _int(
        json['displayWindowTo'] ?? json['display_window_to'],
        fallback: messages.length,
      ),
      totalMessages: _int(
        json['totalMessages'] ?? json['total_messages'] ?? json['messageCount'],
        fallback: messages.length,
      ),
      hasMoreBefore: _bool(json['hasMoreBefore'] ?? json['has_more_before']),
    );
  }

  final String chatId;
  final String sessionGroupId;
  final String title;
  final List<ProjectChatMessage> messages;
  final List<ActiveSkillRef> activeSkills;
  final ChatModelRoute modelRoute;
  final String loadedThrough;
  final int loadedThroughSeq;
  final int displayWindowFrom;
  final int displayWindowTo;
  final int totalMessages;
  final bool hasMoreBefore;

  ChatConversation toChatConversation({
    RuntimeContext? context,
    String workspacePath = '',
  }) {
    final chat = ChatConversation(
      id: chatId,
      title: title.trim().isEmpty ? 'Chat history' : title.trim(),
      workspacePath: workspacePath,
      context: context,
      modelRoute: modelRoute,
      activeSkills: activeSkills,
      createdAt: messages.isEmpty ? null : messages.first.createdAt,
    );
    var AutoByTasteBootstrapped = false;
    final displayMode = _conversationDisplayModeForRoute(modelRoute);
    for (final message in messages) {
      chat.messages.add(message.toChatMessage(
        fallbackDisplayMode: displayMode,
      ));
      if (_messageBootstrapsAutoByTaste(message)) {
        AutoByTasteBootstrapped = true;
      }
    }
    chat.AutoByTasteBootstrapped = AutoByTasteBootstrapped;
    chat.hasMoreBefore = hasMoreBefore;
    chat.totalBackendMessages = totalMessages;
    return chat;
  }
}

ConversationDisplayMode _conversationDisplayModeForRoute(ChatModelRoute route) {
  // Historical/project chat turns are rendered with the same provider-independent
  // conversation contract as live turns. Provider-specific stream normalization
  // happens before elements reach the UI.
  return ConversationDisplayMode.codex;
}

bool _messageBootstrapsAutoByTaste(ProjectChatMessage message) {
  if (message.role.trim().toLowerCase() != 'user') {
    return false;
  }
  final text = message.text.trim();
  return isAutoByTastelashPrompt(text) || text.startsWith('AutoByTaste: "');
}

List<ProjectChatMessage> orderProjectChatMessagesForDisplay(
  Iterable<ProjectChatMessage> messages,
) {
  // The backend already returns persisted history in the same sequence the live
  // conversation used: user prompt, assistant reasoning/text/tool elements, then
  // follow-up messages.  Many saved history DTOs do not carry reliable
  // per-message createdAt values, so timestamp sorting can scramble hydrated
  // chats when parsed messages receive near-identical client-side timestamps.
  // Preserve the backend array order to keep history display aligned with live
  // conversation display.
  return List<ProjectChatMessage>.unmodifiable(messages);
}

class ProjectChatMessage {
  ProjectChatMessage({
    required this.role,
    required this.text,
    this.reasoningText = '',
    List<ConversationElement> elements = const [],
    List<RuntimeTool> tools = const [],
    this.conversationDisplayMode = ConversationDisplayMode.auto,
    DateTime? createdAt,
    List<ChatAttachment> attachments = const [],
  })  : createdAt = createdAt ?? DateTime.now(),
        elements = List<ConversationElement>.unmodifiable(elements),
        tools = List<RuntimeTool>.unmodifiable(tools),
        attachments = List<ChatAttachment>.unmodifiable(attachments);

  factory ProjectChatMessage.fromJson(Map<String, dynamic> json) {
    final mode = autoFixConversationDisplayMode(
      _string(json['conversationDisplayMode'] ??
          json['conversation_display_mode'] ??
          json['displayMode'] ??
          json['display_mode']),
    );
    return ProjectChatMessage(
      role: _string(json['role'], fallback: 'assistant'),
      text: _string(json['text']),
      reasoningText: _string(json['reasoning'] ?? json['reasoningText']),
      elements: _list(json['elements'])
          .map((item) => _projectConversationElementFromJson(_jsonMap(item)))
          .whereType<ConversationElement>()
          .toList(),
      tools: _list(json['tools'])
          .map((item) => RuntimeTool.fromJson(_jsonMap(item)))
          .toList(),
      conversationDisplayMode: mode,
      createdAt: _dateTime(json['createdAt'] ?? json['created_at']),
      attachments: _list(json['attachments'])
          .map((item) => ChatAttachment.fromJson(_jsonMap(item)))
          .where((attachment) =>
              attachment.isPlugin || attachment.path.trim().isNotEmpty)
          .toList(),
    );
  }

  final String role;
  final String text;
  final String reasoningText;
  final List<ConversationElement> elements;
  final List<RuntimeTool> tools;
  final ConversationDisplayMode conversationDisplayMode;
  final DateTime createdAt;
  final List<ChatAttachment> attachments;

  bool get hasDisplayContent =>
      text.trim().isNotEmpty ||
      reasoningText.trim().isNotEmpty ||
      elements.isNotEmpty ||
      tools.isNotEmpty ||
      attachments.isNotEmpty;

  ChatMessage toChatMessage({
    ConversationDisplayMode fallbackDisplayMode = ConversationDisplayMode.codex,
  }) {
    if (role.trim().toLowerCase() == 'user') {
      final user = ChatMessage.user(
        text,
        startedAt: createdAt,
        attachments: attachments,
      );
      for (final element in elements) {
        if (element.kind == ConversationElementKind.steerPrompt) {
          user.appendSteerPrompt(element.text);
        }
      }
      return user;
    }
    final displayMode = conversationDisplayMode == ConversationDisplayMode.auto
        ? fallbackDisplayMode
        : conversationDisplayMode;
    if (elements.isEmpty) {
      final assistant = ChatMessage.assistant(
        text,
        startedAt: createdAt,
        reasoningText: reasoningText,
        conversationDisplayMode: displayMode,
      );
      for (final tool in tools) {
        assistant.upsertTool(tool);
      }
      return assistant;
    }
    final assistant = ChatMessage.assistant(
      '',
      startedAt: createdAt,
      conversationDisplayMode: displayMode,
    );
    for (final element in elements) {
      switch (element.kind) {
        case ConversationElementKind.text:
          assistant.appendText(element.text);
          break;
        case ConversationElementKind.reasoning:
          assistant.appendReasoning(element.text);
          break;
        case ConversationElementKind.tool:
          final tool = element.tool;
          if (tool != null) {
            assistant.upsertTool(tool);
          }
          break;
        case ConversationElementKind.steerPrompt:
          break;
        case ConversationElementKind.ask:
          final ask = element.ask;
          if (ask != null) {
            assistant.appendAsk(ask);
          }
          break;
      }
    }
    if (assistant.text.trim().isEmpty && text.trim().isNotEmpty) {
      assistant.insertTextBeforeToolsWhenEmpty(text);
    }
    if (assistant.reasoningText.trim().isEmpty &&
        reasoningText.trim().isNotEmpty) {
      assistant.appendReasoning(reasoningText);
    }
    for (final tool in tools) {
      assistant.upsertTool(tool);
    }
    return assistant;
  }
}

ConversationElement? _projectConversationElementFromJson(
  Map<String, dynamic> json,
) {
  final startedAt = _dateTime(json['createdAt'] ?? json['created_at']);
  switch (_string(json['kind'] ?? json['type']).trim().toLowerCase()) {
    case 'text':
      return ConversationElement.text(
        _string(json['text']),
        startedAt: startedAt,
      );
    case 'reasoning':
      return ConversationElement.reasoning(
        _string(json['text']),
        startedAt: startedAt,
      );
    case 'steer_prompt':
    case 'steerprompt':
    case 'steer-prompt':
      return ConversationElement.steerPrompt(
        _string(json['text']),
        startedAt: startedAt,
      );
    case 'tool':
      final rawTool = json['tool'];
      if (rawTool == null) {
        return null;
      }
      return ConversationElement.tool(
        RuntimeTool.fromJson(_jsonMap(rawTool)),
        startedAt: startedAt,
      );
    default:
      return null;
  }
}

class SkillCatalogEntry {
  const SkillCatalogEntry({
    required this.id,
    required this.name,
    required this.slug,
    required this.source,
    required this.format,
    required this.editable,
    required this.readOnly,
    this.description = '',
    this.origin = '',
    this.path = '',
    this.warning = '',
  });

  factory SkillCatalogEntry.fromJson(Map<String, dynamic> json) {
    return SkillCatalogEntry(
      id: _string(json['id']),
      name: _string(json['name'], fallback: _string(json['slug'])),
      slug: _string(json['slug']),
      description: _string(json['description']),
      source: _string(json['source']),
      origin: _string(json['origin']),
      format: _string(json['format']),
      path: _string(json['path']),
      editable: _bool(json['editable']),
      readOnly: _bool(json['readOnly'] ?? json['read_only']),
      warning: _string(json['warning']),
    );
  }

  final String id;
  final String name;
  final String slug;
  final String description;
  final String source;
  final String origin;
  final String format;
  final String path;
  final bool editable;
  final bool readOnly;
  final String warning;

  String get sourceLabel {
    switch (source.trim().toLowerCase()) {
      case 'project':
        return 'Project';
      case 'user':
        return 'User';
      case 'bundled':
        return 'Bundled';
      case 'plugin':
        return 'Plugin';
      case 'compatibility':
        return 'Compatibility';
      default:
        return source.trim().isEmpty ? 'Skill' : source.trim();
    }
  }

  ActiveSkillRef toActiveRef({bool primary = false}) {
    return ActiveSkillRef(
      id: id,
      name: name,
      source: source,
      path: path,
      primary: primary,
    );
  }
}

class SkillDetail extends SkillCatalogEntry {
  const SkillDetail({
    required super.id,
    required super.name,
    required super.slug,
    required super.source,
    required super.format,
    required super.editable,
    required super.readOnly,
    required this.markdown,
    super.description,
    super.origin,
    super.path,
    super.warning,
  });

  factory SkillDetail.fromJson(Map<String, dynamic> json) {
    return SkillDetail(
      id: _string(json['id']),
      name: _string(json['name'], fallback: _string(json['slug'])),
      slug: _string(json['slug']),
      description: _string(json['description']),
      source: _string(json['source']),
      origin: _string(json['origin']),
      format: _string(json['format']),
      path: _string(json['path']),
      editable: _bool(json['editable']),
      readOnly: _bool(json['readOnly'] ?? json['read_only']),
      warning: _string(json['warning']),
      markdown: _string(json['markdown']),
    );
  }

  final String markdown;
}

class ActiveSkillRef {
  const ActiveSkillRef({
    required this.id,
    required this.name,
    required this.source,
    this.path = '',
    this.primary = false,
  });

  factory ActiveSkillRef.fromJson(Map<String, dynamic> json) {
    return ActiveSkillRef(
      id: _string(json['id']),
      name: _string(json['name']),
      source: _string(json['source']),
      path: _string(json['path']),
      primary: _bool(json['primary']),
    );
  }

  final String id;
  final String name;
  final String source;
  final String path;
  final bool primary;

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'source': source,
        if (path.trim().isNotEmpty) 'path': path,
        'primary': primary,
      };
}

class SkillDoctorResult {
  const SkillDoctorResult({
    required this.cwd,
    required this.installRoot,
    required this.skillCount,
    this.roots = const [],
    this.checks = const [],
  });

  factory SkillDoctorResult.fromJson(Map<String, dynamic> json) {
    return SkillDoctorResult(
      cwd: _string(json['cwd']),
      installRoot: _string(json['installRoot'] ?? json['install_root']),
      skillCount: _int(json['skillCount'] ?? json['skill_count']),
      roots: _list(json['roots'])
          .map((item) => SkillDoctorRoot.fromJson(_jsonMap(item)))
          .toList(),
      checks: _list(json['checks'])
          .map((item) => SkillDoctorCheck.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final String cwd;
  final String installRoot;
  final int skillCount;
  final List<SkillDoctorRoot> roots;
  final List<SkillDoctorCheck> checks;
}

class SkillDoctorRoot {
  const SkillDoctorRoot({
    required this.path,
    required this.origin,
    required this.format,
    required this.project,
  });

  factory SkillDoctorRoot.fromJson(Map<String, dynamic> json) {
    return SkillDoctorRoot(
      path: _string(json['path']),
      origin: _string(json['origin']),
      format: _string(json['format']),
      project: _bool(json['project']),
    );
  }

  final String path;
  final String origin;
  final String format;
  final bool project;
}

class SkillDoctorCheck {
  const SkillDoctorCheck({
    required this.name,
    required this.status,
    required this.message,
    this.detail = '',
  });

  factory SkillDoctorCheck.fromJson(Map<String, dynamic> json) {
    return SkillDoctorCheck(
      name: _string(json['name']),
      status: _string(json['status']),
      message: _string(json['message']),
      detail: _string(json['detail']),
    );
  }

  final String name;
  final String status;
  final String message;
  final String detail;
}

class SkillMarketplaceCatalog {
  const SkillMarketplaceCatalog({
    required this.repository,
    required this.ref,
    required this.source,
    this.bundles = const [],
    this.skills = const [],
    this.warnings = const [],
  });

  factory SkillMarketplaceCatalog.fromJson(Map<String, dynamic> json) {
    return SkillMarketplaceCatalog(
      repository: _string(json['repository']),
      ref: _string(json['ref']),
      source: _string(json['source']),
      bundles: _list(json['bundles'])
          .map((item) => SkillMarketplaceBundle.fromJson(_jsonMap(item)))
          .toList(),
      skills: _list(json['skills'])
          .map((item) => SkillMarketplaceEntry.fromJson(_jsonMap(item)))
          .toList(),
      warnings: _stringList(json['warnings']),
    );
  }

  final String repository;
  final String ref;
  final String source;
  final List<SkillMarketplaceBundle> bundles;
  final List<SkillMarketplaceEntry> skills;
  final List<String> warnings;
}

class SkillMarketplaceBundle {
  const SkillMarketplaceBundle({
    required this.name,
    this.description = '',
    this.source = '',
    this.strict = false,
    this.skills = const [],
  });

  factory SkillMarketplaceBundle.fromJson(Map<String, dynamic> json) {
    return SkillMarketplaceBundle(
      name: _string(json['name']),
      description: _string(json['description']),
      source: _string(json['source']),
      strict: _bool(json['strict']),
      skills: _stringList(json['skills']),
    );
  }

  final String name;
  final String description;
  final String source;
  final bool strict;
  final List<String> skills;
}

class SkillMarketplaceEntry {
  const SkillMarketplaceEntry({
    required this.id,
    required this.name,
    required this.slug,
    required this.repository,
    required this.ref,
    required this.path,
    this.description = '',
    this.bundle = '',
    this.license = '',
    this.hasScripts = false,
    this.hasAssets = false,
    this.warnings = const [],
  });

  factory SkillMarketplaceEntry.fromJson(Map<String, dynamic> json) {
    return SkillMarketplaceEntry(
      id: _string(json['id']),
      name: _string(json['name']),
      slug: _string(json['slug']),
      description: _string(json['description']),
      repository: _string(json['repository']),
      ref: _string(json['ref']),
      path: _string(json['path']),
      bundle: _string(json['bundle']),
      license: _string(json['license']),
      hasScripts: _bool(json['hasScripts'] ?? json['has_scripts']),
      hasAssets: _bool(json['hasAssets'] ?? json['has_assets']),
      warnings: _stringList(json['warnings']),
    );
  }

  final String id;
  final String name;
  final String slug;
  final String description;
  final String repository;
  final String ref;
  final String path;
  final String bundle;
  final String license;
  final bool hasScripts;
  final bool hasAssets;
  final List<String> warnings;

  String get displayName => name.trim().isEmpty ? slug : name;
}

class SkillMarketplaceInstallResult {
  const SkillMarketplaceInstallResult({
    this.installed = const [],
    this.warnings = const [],
  });

  factory SkillMarketplaceInstallResult.fromJson(Map<String, dynamic> json) {
    return SkillMarketplaceInstallResult(
      installed: _list(json['installed'])
          .map((item) => SkillCatalogEntry.fromJson(_jsonMap(item)))
          .toList(),
      warnings: _stringList(json['warnings']),
    );
  }

  final List<SkillCatalogEntry> installed;
  final List<String> warnings;
}

class McpAuthDiagnostic {
  const McpAuthDiagnostic({
    required this.configured,
    required this.source,
    required this.header,
    required this.redacted,
    required this.required,
    required this.message,
  });

  factory McpAuthDiagnostic.fromJson(Map<String, dynamic> json) =>
      McpAuthDiagnostic(
        configured: _bool(json['configured']),
        source: _string(json['source']),
        header: _string(json['header']),
        redacted: _bool(json['redacted']),
        required: _bool(json['required']),
        message: _string(json['message']),
      );

  static const empty = McpAuthDiagnostic(
    configured: false,
    source: '',
    header: '',
    redacted: false,
    required: false,
    message: '',
  );

  final bool configured;
  final String source;
  final String header;
  final bool redacted;
  final bool required;
  final String message;
}

class McpNextAction {
  const McpNextAction({
    required this.kind,
    required this.label,
    required this.command,
    required this.envVar,
    required this.url,
    required this.message,
  });

  factory McpNextAction.fromJson(Map<String, dynamic> json) => McpNextAction(
        kind: _string(json['kind']),
        label: _string(json['label']),
        command: _string(json['command']),
        envVar: _string(json['envVar']),
        url: _string(json['url']),
        message: _string(json['message']),
      );

  static const empty = McpNextAction(
    kind: '',
    label: '',
    command: '',
    envVar: '',
    url: '',
    message: '',
  );

  final String kind;
  final String label;
  final String command;
  final String envVar;
  final String url;
  final String message;
}

class McpReadinessDiagnostic {
  const McpReadinessDiagnostic({
    required this.serverName,
    required this.ready,
    required this.state,
    required this.phase,
    required this.transport,
    required this.auth,
    required this.toolCount,
    required this.promptCount,
    required this.resourceCount,
    required this.restartCount,
    required this.lastError,
    required this.reason,
    required this.unsupported,
    required this.previousState,
    required this.previousPhase,
    required this.previousError,
    required this.nextAction,
  });

  factory McpReadinessDiagnostic.fromJson(Map<String, dynamic> json) =>
      McpReadinessDiagnostic(
        serverName: _string(json['server']),
        ready: _bool(json['ready']),
        state: _string(json['state']),
        phase: _string(json['phase']),
        transport: _string(json['transport']),
        auth: McpAuthDiagnostic.fromJson(_jsonMap(json['auth'])),
        toolCount: _int(json['toolCount']),
        promptCount: _int(json['promptCount']),
        resourceCount: _int(json['resourceCount']),
        restartCount: _int(json['restartCount']),
        lastError: _string(json['lastError']),
        reason: _string(json['reason']),
        unsupported: _bool(json['unsupported']),
        previousState: _string(json['previousState']),
        previousPhase: _string(json['previousPhase']),
        previousError: _string(json['previousError']),
        nextAction: json['nextAction'] == null
            ? McpNextAction.empty
            : McpNextAction.fromJson(_jsonMap(json['nextAction'])),
      );

  final String serverName;
  final bool ready;
  final String state;
  final String phase;
  final String transport;
  final McpAuthDiagnostic auth;
  final int toolCount;
  final int promptCount;
  final int resourceCount;
  final int restartCount;
  final String lastError;
  final String reason;
  final bool unsupported;
  final String previousState;
  final String previousPhase;
  final String previousError;
  final McpNextAction nextAction;

  bool get hasNextAction =>
      nextAction.kind.trim().isNotEmpty ||
      nextAction.label.trim().isNotEmpty ||
      nextAction.message.trim().isNotEmpty;
}

class McpDoctorResponse {
  const McpDoctorResponse({
    required this.ready,
    required this.serverCount,
    required this.readyCount,
    required this.blockedCount,
    required this.degradedCount,
    required this.servers,
  });

  factory McpDoctorResponse.fromJson(Map<String, dynamic> json) =>
      McpDoctorResponse(
        ready: _bool(json['ready']),
        serverCount: _int(json['serverCount']),
        readyCount: _int(json['readyCount']),
        blockedCount: _int(json['blockedCount']),
        degradedCount: _int(json['degradedCount']),
        servers: _list(json['servers'])
            .map((item) => McpReadinessDiagnostic.fromJson(_jsonMap(item)))
            .toList(),
      );

  static const empty = McpDoctorResponse(
    ready: false,
    serverCount: 0,
    readyCount: 0,
    blockedCount: 0,
    degradedCount: 0,
    servers: [],
  );

  final bool ready;
  final int serverCount;
  final int readyCount;
  final int blockedCount;
  final int degradedCount;
  final List<McpReadinessDiagnostic> servers;

  McpReadinessDiagnostic? diagnosticFor(McpProviderItem provider) {
    final names = {
      provider.runtimeName.trim(),
      provider.declaredName.trim(),
      provider.id.trim(),
    }..remove('');
    for (final diagnostic in servers) {
      if (names.contains(diagnostic.serverName.trim())) {
        return diagnostic;
      }
    }
    return null;
  }
}

class McpProvidersResponse {
  const McpProvidersResponse({
    required this.providers,
    required this.failures,
  });

  factory McpProvidersResponse.fromJson(Map<String, dynamic> json) =>
      McpProvidersResponse(
        providers: _list(json['providers'])
            .map((item) => McpProviderItem.fromJson(_jsonMap(item)))
            .toList(),
        failures: _list(json['failures'])
            .map((item) => McpProviderFailure.fromJson(_jsonMap(item)))
            .toList(),
      );

  final List<McpProviderItem> providers;
  final List<McpProviderFailure> failures;
}

class McpProviderDetailResponse {
  const McpProviderDetailResponse({required this.provider});

  factory McpProviderDetailResponse.fromJson(Map<String, dynamic> json) =>
      McpProviderDetailResponse(
        provider: McpProviderItem.fromJson(_jsonMap(json['provider'])),
      );

  final McpProviderItem provider;
}

class McpMarketplaceTemplate {
  const McpMarketplaceTemplate({
    required this.key,
    required this.name,
    required this.description,
    required this.transport,
    required this.command,
    this.args = const [],
    this.env = const {},
    required this.url,
    this.headers = const {},
    required this.homepage,
    required this.sourceUrl,
    this.displayCapabilities = const <PluginDisplayCapability>[],
  });

  factory McpMarketplaceTemplate.fromJson(Map<String, dynamic> json) =>
      McpMarketplaceTemplate(
        key: _string(json['key']),
        name: _string(json['name']),
        description: _string(json['description']),
        transport: _string(json['transport']),
        command: _string(json['command']),
        args: _stringList(json['args']),
        env: _stringMap(json['env']),
        url: _string(json['url']),
        headers: _stringMap(json['headers']),
        homepage: _string(json['homepage']),
        sourceUrl: _string(json['sourceUrl']),
        displayCapabilities: _list(json['tools'])
            .map((item) => PluginDisplayCapability.fromJson({
                  ..._jsonMap(item),
                  'pluginId': _string(
                    json['id'] ??
                        json['pluginId'] ??
                        json['plugin_id'] ??
                        json['key'],
                  ),
                  'serverName': _string(
                    json['serverName'] ??
                        json['server_name'] ??
                        json['mcpServer'] ??
                        json['key'],
                  ),
                }))
            .whereType<PluginDisplayCapability>()
            .toList(growable: false),
      );

  Map<String, Object?> toJson() => {
        if (key.trim().isNotEmpty) 'key': key.trim(),
        if (name.trim().isNotEmpty) 'name': name.trim(),
        if (description.trim().isNotEmpty) 'description': description.trim(),
        if (transport.trim().isNotEmpty) 'transport': transport.trim(),
        if (command.trim().isNotEmpty) 'command': command.trim(),
        if (args.isNotEmpty) 'args': args,
        if (env.isNotEmpty) 'env': env,
        if (url.trim().isNotEmpty) 'url': url.trim(),
        if (headers.isNotEmpty) 'headers': headers,
        if (homepage.trim().isNotEmpty) 'homepage': homepage.trim(),
        if (sourceUrl.trim().isNotEmpty) 'sourceUrl': sourceUrl.trim(),
      };

  final String key;
  final String name;
  final String description;
  final String transport;
  final String command;
  final List<String> args;
  final Map<String, String> env;
  final String url;
  final Map<String, String> headers;
  final String homepage;
  final String sourceUrl;
  final List<PluginDisplayCapability> displayCapabilities;
}

class McpMarketplaceCatalog {
  const McpMarketplaceCatalog({
    required this.templates,
    required this.sourceUrl,
    required this.fetchedAt,
    required this.cached,
  });

  factory McpMarketplaceCatalog.fromJson(Map<String, dynamic> json) =>
      McpMarketplaceCatalog(
        templates: _list(json['templates'])
            .map((item) => McpMarketplaceTemplate.fromJson(_jsonMap(item)))
            .toList(),
        sourceUrl: _string(json['sourceUrl']),
        fetchedAt: _string(json['fetchedAt']),
        cached: _bool(json['cached']),
      );

  final List<McpMarketplaceTemplate> templates;
  final String sourceUrl;
  final String fetchedAt;
  final bool cached;
}

class McpMarketplaceParameter {
  const McpMarketplaceParameter({
    required this.name,
    required this.type,
    required this.description,
    required this.secret,
    required this.defaultEnv,
  });

  factory McpMarketplaceParameter.fromJson(Map<String, dynamic> json) =>
      McpMarketplaceParameter(
        name: _string(json['name']),
        type: _string(json['type'], fallback: 'string'),
        description: _string(json['description']),
        secret: _bool(json['secret']),
        defaultEnv: _string(json['defaultEnv']),
      );

  final String name;
  final String type;
  final String description;
  final bool secret;
  final String defaultEnv;
}

class McpProviderInstallTemplateRequest {
  const McpProviderInstallTemplateRequest({
    required this.template,
    this.values = const {},
    this.secretEnv = const {},
    this.enabled,
    this.previewOnly = false,
  });

  Map<String, Object?> toJson() => {
        'template': template.toJson(),
        if (values.isNotEmpty) 'values': values,
        if (secretEnv.isNotEmpty) 'secretEnv': secretEnv,
        if (enabled != null) 'enabled': enabled,
        if (previewOnly) 'previewOnly': true,
      };

  final McpMarketplaceTemplate template;
  final Map<String, String> values;
  final Map<String, String> secretEnv;
  final bool? enabled;
  final bool previewOnly;
}

class McpProviderInstallTemplateResponse {
  const McpProviderInstallTemplateResponse({
    required this.providerId,
    required this.serverKey,
    required this.displayName,
    required this.configPreview,
    required this.parameters,
    required this.missing,
    required this.providers,
  });

  factory McpProviderInstallTemplateResponse.fromJson(
    Map<String, dynamic> json,
  ) =>
      McpProviderInstallTemplateResponse(
        providerId: _string(json['providerId']),
        serverKey: _string(json['serverKey']),
        displayName: _string(json['displayName']),
        configPreview: _string(json['configPreview']),
        parameters: _list(json['parameters'])
            .map((item) => McpMarketplaceParameter.fromJson(_jsonMap(item)))
            .toList(),
        missing: _list(json['missing'])
            .map((item) => McpMarketplaceParameter.fromJson(_jsonMap(item)))
            .toList(),
        providers: McpProvidersResponse.fromJson(_jsonMap(json['providers'])),
      );

  final String providerId;
  final String serverKey;
  final String displayName;
  final String configPreview;
  final List<McpMarketplaceParameter> parameters;
  final List<McpMarketplaceParameter> missing;
  final McpProvidersResponse providers;
}

class McpProviderInstallCustomRequest {
  const McpProviderInstallCustomRequest({
    required this.serverKey,
    required this.url,
    this.displayName = '',
    this.description = '',
    this.transport = 'http',
    this.headers = const {},
    this.headersHelper = '',
    this.bearerToken = '',
    this.enabled = true,
    this.approvalPolicy = '',
  });

  Map<String, Object?> toJson() => {
        'serverKey': serverKey.trim(),
        'url': url.trim(),
        if (displayName.trim().isNotEmpty) 'displayName': displayName.trim(),
        if (description.trim().isNotEmpty) 'description': description.trim(),
        if (transport.trim().isNotEmpty) 'transport': transport.trim(),
        if (headers.isNotEmpty) 'headers': headers,
        if (headersHelper.trim().isNotEmpty)
          'headersHelper': headersHelper.trim(),
        if (bearerToken.trim().isNotEmpty) 'bearerToken': bearerToken.trim(),
        'enabled': enabled,
        if (approvalPolicy.trim().isNotEmpty)
          'approvalPolicy': approvalPolicy.trim(),
      };

  final String serverKey;
  final String displayName;
  final String description;
  final String url;
  final String transport;
  final Map<String, String> headers;
  final String headersHelper;
  final String bearerToken;
  final bool enabled;
  final String approvalPolicy;
}

class McpProviderInstallCustomResponse {
  const McpProviderInstallCustomResponse({
    required this.providerId,
    required this.serverKey,
    required this.displayName,
    required this.providers,
    required this.installed,
    required this.activationStatus,
  });

  factory McpProviderInstallCustomResponse.fromJson(
    Map<String, dynamic> json,
  ) =>
      McpProviderInstallCustomResponse(
        providerId: _string(json['providerId']),
        serverKey: _string(json['serverKey']),
        displayName: _string(json['displayName']),
        providers: McpProvidersResponse.fromJson(_jsonMap(json['providers'])),
        installed: _bool(json['installed']),
        activationStatus: _string(json['activationStatus']),
      );

  final String providerId;
  final String serverKey;
  final String displayName;
  final McpProvidersResponse providers;
  final bool installed;
  final String activationStatus;
}

class McpProviderInstallDeepLinkResponse {
  const McpProviderInstallDeepLinkResponse({
    required this.template,
    required this.configPreview,
    required this.parameters,
    required this.missing,
  });

  factory McpProviderInstallDeepLinkResponse.fromJson(
    Map<String, dynamic> json,
  ) =>
      McpProviderInstallDeepLinkResponse(
        template: McpMarketplaceTemplate.fromJson(_jsonMap(json['template'])),
        configPreview: _string(json['configPreview']),
        parameters: _list(json['parameters'])
            .map((item) => McpMarketplaceParameter.fromJson(_jsonMap(item)))
            .toList(),
        missing: _list(json['missing'])
            .map((item) => McpMarketplaceParameter.fromJson(_jsonMap(item)))
            .toList(),
      );

  final McpMarketplaceTemplate template;
  final String configPreview;
  final List<McpMarketplaceParameter> parameters;
  final List<McpMarketplaceParameter> missing;
}

class McpProviderItem {
  const McpProviderItem({
    required this.id,
    required this.displayName,
    required this.description,
    required this.origin,
    required this.configScope,
    required this.pluginId,
    required this.pluginName,
    required this.declaredName,
    required this.runtimeName,
    required this.sourceUrl,
    required this.transport,
    required this.command,
    required this.args,
    required this.url,
    required this.active,
    required this.approvalPolicy,
    required this.status,
    required this.phase,
    required this.authType,
    required this.authRequired,
    required this.configKeys,
    required this.missingSecrets,
    required this.toolCount,
    required this.tools,
    required this.declaredToolNames,
    required this.promptCount,
    required this.prompts,
    required this.resourceCount,
    required this.resources,
    required this.lastError,
    required this.lastTestResult,
  });

  factory McpProviderItem.fromJson(Map<String, dynamic> json) =>
      McpProviderItem(
        id: _string(json['id']),
        displayName: _string(json['displayName']),
        description: _string(json['description']),
        origin: _string(json['origin']),
        configScope: _string(json['configScope']),
        pluginId: _string(json['pluginId']),
        pluginName: _string(json['pluginName']),
        declaredName: _string(json['declaredName']),
        runtimeName: _string(json['runtimeName']),
        sourceUrl: _string(json['sourceUrl']),
        transport: _string(json['transport']),
        command: _string(json['command']),
        args: _stringList(json['args']),
        url: _string(json['url']),
        active: _bool(json['active']),
        approvalPolicy: _string(json['approvalPolicy'], fallback: 'never'),
        status: _string(json['status']),
        phase: _string(json['phase']),
        authType: _string(json['authType']),
        authRequired: _bool(json['authRequired']),
        configKeys: _stringList(json['configKeys']),
        missingSecrets: _list(json['missingSecrets'])
            .map((item) => McpProviderMissingSecret.fromJson(_jsonMap(item)))
            .toList(),
        toolCount: _int(json['toolCount']),
        tools: _list(json['tools'])
            .map((item) => McpProviderToolItem.fromJson(_jsonMap(item)))
            .toList(),
        declaredToolNames: _stringList(json['declaredToolNames']),
        promptCount: _int(json['promptCount']),
        prompts: _list(json['prompts'])
            .map((item) => McpProviderPromptItem.fromJson(_jsonMap(item)))
            .toList(),
        resourceCount: _int(json['resourceCount']),
        resources: _list(json['resources'])
            .map((item) => McpProviderResourceItem.fromJson(_jsonMap(item)))
            .toList(),
        lastError: _string(json['lastError']),
        lastTestResult: _string(json['lastTestResult']),
      );

  final String id;
  final String displayName;
  final String description;
  final String origin;
  final String configScope;
  final String pluginId;
  final String pluginName;
  final String declaredName;
  final String runtimeName;
  final String sourceUrl;
  final String transport;
  final String command;
  final List<String> args;
  final String url;
  final bool active;
  final String approvalPolicy;
  final String status;
  final String phase;
  final String authType;
  final bool authRequired;
  final List<String> configKeys;
  final List<McpProviderMissingSecret> missingSecrets;
  final int toolCount;
  final List<McpProviderToolItem> tools;
  final List<String> declaredToolNames;
  final int promptCount;
  final List<McpProviderPromptItem> prompts;
  final int resourceCount;
  final List<McpProviderResourceItem> resources;
  final String lastError;
  final String lastTestResult;

  bool get isPluginBacked =>
      pluginId.trim().isNotEmpty && declaredName.trim().isNotEmpty;
  bool get isReady => status == 'ready';
  bool get isDisabled => !active || status == 'disabled';
  bool get isBlocked => status == 'blocked_missing_secret';
  bool get needsSecrets => missingSecrets.isNotEmpty;
  bool get usesOAuth => authType.trim().toLowerCase() == 'oauth';

  List<String> get availableToolNames {
    final discovered = tools
        .map((tool) => tool.name)
        .where((name) => name.trim().isNotEmpty)
        .toList();
    return discovered.isNotEmpty ? discovered : declaredToolNames;
  }
}

class McpProviderMissingSecret {
  const McpProviderMissingSecret({
    required this.key,
    required this.prompt,
    required this.scope,
  });

  factory McpProviderMissingSecret.fromJson(Map<String, dynamic> json) =>
      McpProviderMissingSecret(
        key: _string(json['key']),
        prompt: _string(json['prompt']),
        scope: _string(json['scope'], fallback: 'user'),
      );

  final String key;
  final String prompt;
  final String scope;
}

class McpProviderToolItem {
  const McpProviderToolItem({
    required this.name,
    required this.description,
    required this.serverName,
  });

  factory McpProviderToolItem.fromJson(Map<String, dynamic> json) =>
      McpProviderToolItem(
        name: _string(json['name']),
        description: _string(json['description']),
        serverName: _string(json['serverName']),
      );

  final String name;
  final String description;
  final String serverName;
}

class McpProviderPromptItem {
  const McpProviderPromptItem({
    required this.name,
    required this.description,
    required this.arguments,
    required this.serverName,
  });

  factory McpProviderPromptItem.fromJson(Map<String, dynamic> json) =>
      McpProviderPromptItem(
        name: _string(json['name']),
        description: _string(json['description']),
        arguments: _list(json['arguments'])
            .map((item) =>
                McpProviderPromptArgumentItem.fromJson(_jsonMap(item)))
            .toList(),
        serverName: _string(json['serverName']),
      );

  final String name;
  final String description;
  final List<McpProviderPromptArgumentItem> arguments;
  final String serverName;
}

class McpProviderPromptArgumentItem {
  const McpProviderPromptArgumentItem({
    required this.name,
    required this.description,
    required this.required,
  });

  factory McpProviderPromptArgumentItem.fromJson(Map<String, dynamic> json) =>
      McpProviderPromptArgumentItem(
        name: _string(json['name']),
        description: _string(json['description']),
        required: _bool(json['required']),
      );

  final String name;
  final String description;
  final bool required;
}

class McpProviderResourceItem {
  const McpProviderResourceItem({
    required this.uri,
    required this.name,
    required this.description,
    required this.mimeType,
    required this.serverName,
  });

  factory McpProviderResourceItem.fromJson(Map<String, dynamic> json) =>
      McpProviderResourceItem(
        uri: _string(json['uri']),
        name: _string(json['name']),
        description: _string(json['description']),
        mimeType: _string(json['mimeType']),
        serverName: _string(json['serverName']),
      );

  final String uri;
  final String name;
  final String description;
  final String mimeType;
  final String serverName;
}

class McpProviderFailure {
  const McpProviderFailure({
    required this.pluginRoot,
    required this.kind,
    required this.source,
    required this.error,
  });

  factory McpProviderFailure.fromJson(Map<String, dynamic> json) =>
      McpProviderFailure(
        pluginRoot: _string(json['pluginRoot']),
        kind: _string(json['kind']),
        source: _string(json['source']),
        error: _string(json['error']),
      );

  final String pluginRoot;
  final String kind;
  final String source;
  final String error;
}

class PluginSummaryItem {
  PluginSummaryItem({
    required this.id,
    required this.name,
    required this.version,
    required this.description,
    required this.kind,
    required this.enabled,
    required this.state,
    required this.lastError,
    required this.toolCount,
    required this.root,
    required this.ui,
    required this.mcp,
    required this.mcpClient,
  });

  factory PluginSummaryItem.fromJson(Map<String, dynamic> json) {
    return PluginSummaryItem(
      id: _string(json['id']),
      name: _string(json['name'], fallback: _string(json['id'])),
      version: _string(json['version']),
      description: _string(json['description']),
      kind: _string(json['kind']),
      enabled: _bool(json['enabled']),
      state: _string(json['state']),
      lastError: _string(json['lastError']),
      toolCount: _int(json['toolCount']),
      root: _string(json['root']),
      ui: PluginUIManifestItem.fromJson(_jsonMap(json['ui'])),
      mcp: PluginMcpSummary.fromJson(_jsonMap(json['mcp'])),
      mcpClient: PluginMcpClientSummary.fromJson(_jsonMap(json['mcpClient'])),
    );
  }

  final String id;
  final String name;
  final String version;
  final String description;
  final String kind;
  final bool enabled;
  final String state;
  final String lastError;
  final int toolCount;
  final String root;
  final PluginUIManifestItem ui;
  final PluginMcpSummary mcp;
  final PluginMcpClientSummary mcpClient;

  bool get hasRightSidebarTabs => ui.rightSidebarTabs.isNotEmpty;

  bool get isMcpConnectGeneratedClient {
    if (mcpClient.isMcpConnectClient) {
      return true;
    }
    return version.trim().toLowerCase() == 'mcp-connect' &&
        description.trim().toLowerCase() ==
            'mcp client generated by mcp connect' &&
        root.trim().isEmpty;
  }
}

class PluginMcpClientSummary {
  const PluginMcpClientSummary({
    required this.clientKind,
    required this.sourceUrl,
    required this.intent,
    required this.serverKey,
    required this.transportSummary,
    required this.authStatus,
    required this.status,
    required this.lastTestResult,
    required this.discoveredToolCount,
    required this.discoveredResourceCount,
  });

  factory PluginMcpClientSummary.fromJson(Map<String, dynamic> json) =>
      PluginMcpClientSummary(
        clientKind: _string(json['clientKind']),
        sourceUrl: _string(json['sourceUrl']),
        intent: _string(json['intent']),
        serverKey: _string(json['serverKey']),
        transportSummary: _string(json['transportSummary']),
        authStatus: _string(json['authStatus']),
        status: _string(json['status']),
        lastTestResult: _string(json['lastTestResult']),
        discoveredToolCount: _int(json['discoveredToolCount']),
        discoveredResourceCount: _int(json['discoveredResourceCount']),
      );

  static const empty = PluginMcpClientSummary(
    clientKind: '',
    sourceUrl: '',
    intent: '',
    serverKey: '',
    transportSummary: '',
    authStatus: '',
    status: '',
    lastTestResult: '',
    discoveredToolCount: 0,
    discoveredResourceCount: 0,
  );

  final String clientKind;
  final String sourceUrl;
  final String intent;
  final String serverKey;
  final String transportSummary;
  final String authStatus;
  final String status;
  final String lastTestResult;
  final int discoveredToolCount;
  final int discoveredResourceCount;

  bool get isMcpConnectClient => clientKind == 'mcp-connect';

  bool get canConnect {
    final normalized = status.trim().toLowerCase();
    return isMcpConnectClient &&
        (normalized.isEmpty ||
            normalized == 'not connected' ||
            normalized == 'failed' ||
            normalized == 'needs auth' ||
            normalized == 'missing credentials');
  }
}

class PluginMcpSummary {
  const PluginMcpSummary({
    required this.declaredCount,
    required this.readyCount,
    required this.blockedCount,
    required this.failedCount,
    required this.toolCount,
    required this.toolNames,
    required this.tools,
    required this.servers,
  });

  factory PluginMcpSummary.fromJson(Map<String, dynamic> json) {
    final parsedTools = _list(json['tools'])
        .map((item) => PluginMcpToolItem.fromJson(_jsonMap(item)))
        .where((tool) => tool.name.isNotEmpty)
        .toList();
    final toolNames = _stringList(json['toolNames']);
    final tools = parsedTools.isNotEmpty
        ? parsedTools
        : toolNames
            .map((name) => PluginMcpToolItem(
                  name: name,
                  serverName: '',
                  description: '',
                ))
            .toList();
    return PluginMcpSummary(
      declaredCount: _int(json['declaredCount']),
      readyCount: _int(json['readyCount']),
      blockedCount: _int(json['blockedCount']),
      failedCount: _int(json['failedCount']),
      toolCount: _int(json['toolCount']),
      toolNames: toolNames.isNotEmpty
          ? toolNames
          : tools.map((tool) => tool.name).toList(),
      tools: tools,
      servers: _list(json['servers'])
          .map((item) => PluginMcpServerStatus.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  static const empty = PluginMcpSummary(
    declaredCount: 0,
    readyCount: 0,
    blockedCount: 0,
    failedCount: 0,
    toolCount: 0,
    toolNames: <String>[],
    tools: <PluginMcpToolItem>[],
    servers: <PluginMcpServerStatus>[],
  );

  final int declaredCount;
  final int readyCount;
  final int blockedCount;
  final int failedCount;
  final int toolCount;
  final List<String> toolNames;
  final List<PluginMcpToolItem> tools;
  final List<PluginMcpServerStatus> servers;

  bool get hasServers => declaredCount > 0;
  bool get needsSecrets => blockedCount > 0;
}

class PluginMcpToolItem {
  const PluginMcpToolItem({
    required this.name,
    required this.serverName,
    required this.description,
  });

  factory PluginMcpToolItem.fromJson(Map<String, dynamic> json) =>
      PluginMcpToolItem(
        name: _string(json['name']),
        serverName: _string(json['serverName']),
        description: _string(json['description']),
      );

  final String name;
  final String serverName;
  final String description;
}

class PluginMcpSmokeTestSpec {
  const PluginMcpSmokeTestSpec({
    required this.name,
    required this.tool,
  });

  Map<String, Object?> toJson() => {
        'name': name,
        'tool': tool,
        'expect': {'success': true, 'nonEmpty': true},
      };

  final String name;
  final String tool;
}

class PluginMcpGuideRequest {
  const PluginMcpGuideRequest({
    required this.source,
    required this.serverName,
    required this.bundleName,
    this.requiredSecrets = const {},
    this.smokeTests = const [],
  });

  Map<String, Object?> toJson() => {
        'source': source,
        if (serverName.trim().isNotEmpty) 'serverName': serverName.trim(),
        if (bundleName.trim().isNotEmpty) 'bundleName': bundleName.trim(),
        if (requiredSecrets.isNotEmpty) 'requiredSecrets': requiredSecrets,
        if (smokeTests.isNotEmpty)
          'smokeTests': smokeTests.map((test) => test.toJson()).toList(),
      };

  final String source;
  final String serverName;
  final String bundleName;
  final Map<String, String> requiredSecrets;
  final List<PluginMcpSmokeTestSpec> smokeTests;
}

class PluginMcpGuideResult {
  PluginMcpGuideResult({
    required this.pluginId,
    required this.manifestPath,
    required this.sourceKind,
    required this.serverName,
    required this.plugins,
  });

  factory PluginMcpGuideResult.fromJson(Map<String, dynamic> json) {
    final pluginsJson = _jsonMap(json['plugins']);
    return PluginMcpGuideResult(
      pluginId: _string(json['pluginId']),
      manifestPath: _string(json['manifestPath']),
      sourceKind: _string(json['sourceKind']),
      serverName: _string(json['serverName']),
      plugins: _list(pluginsJson['plugins'])
          .map((item) => PluginSummaryItem.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final String pluginId;
  final String manifestPath;
  final String sourceKind;
  final String serverName;
  final List<PluginSummaryItem> plugins;
}

class PluginMcpStatus {
  PluginMcpStatus({
    required this.pluginId,
    required this.servers,
    required this.summary,
  });

  factory PluginMcpStatus.fromJson(Map<String, dynamic> json) =>
      PluginMcpStatus(
        pluginId: _string(json['pluginId']),
        servers: _list(json['servers'])
            .map((item) => PluginMcpServerStatus.fromJson(_jsonMap(item)))
            .toList(),
        summary: PluginMcpSummary.fromJson(_jsonMap(json['summary'])),
      );

  final String pluginId;
  final List<PluginMcpServerStatus> servers;
  final PluginMcpSummary summary;
}

class PluginMcpServerStatus {
  PluginMcpServerStatus({
    required this.declaredName,
    required this.runtimeName,
    required this.connectServer,
    required this.transport,
    required this.url,
    required this.authType,
    required this.authRequired,
    required this.oauthStatus,
    required this.canOAuthConnect,
    required this.state,
    required this.phase,
    required this.toolCount,
    required this.resourceCount,
    required this.missingSecrets,
    required this.smokeTests,
    required this.toolsets,
    required this.defaultToolsets,
    required this.toolsetsSource,
    required this.toolsetsHeader,
    required this.toolsHeader,
    required this.readOnlyHeader,
    required this.lockdownHeader,
    required this.insidersHeader,
    required this.error,
  });

  factory PluginMcpServerStatus.fromJson(Map<String, dynamic> json) =>
      PluginMcpServerStatus(
        declaredName: _string(json['declaredName']),
        runtimeName: _string(json['runtimeName']),
        connectServer: _string(json['connectServer']),
        transport: _string(json['transport']),
        url: _string(json['url']),
        authType: _string(json['authType']),
        authRequired: _bool(json['authRequired']),
        oauthStatus: _string(json['oauthStatus']),
        canOAuthConnect: _bool(json['canOAuthConnect']),
        state: _string(json['state']),
        phase: _string(json['phase']),
        toolCount: _int(json['toolCount']),
        resourceCount: _int(json['resourceCount']),
        missingSecrets: _list(json['missingSecrets'])
            .map((item) => PluginMcpMissingSecret.fromJson(_jsonMap(item)))
            .toList(),
        smokeTests: _list(json['smokeTests'])
            .map((item) => PluginMcpSmokeStatus.fromJson(_jsonMap(item)))
            .toList(),
        toolsets: _list(json['toolsets'])
            .map((item) => PluginMcpToolsetItem.fromJson(_jsonMap(item)))
            .toList(),
        defaultToolsets: _stringList(json['defaultToolsets']),
        toolsetsSource: _string(json['toolsetsSource']),
        toolsetsHeader: _string(json['toolsetsHeader']),
        toolsHeader: _string(json['toolsHeader']),
        readOnlyHeader: _string(json['readOnlyHeader']),
        lockdownHeader: _string(json['lockdownHeader']),
        insidersHeader: _string(json['insidersHeader']),
        error: _string(json['error']),
      );

  final String declaredName;
  final String runtimeName;
  final String connectServer;
  final String transport;
  final String url;
  final String authType;
  final bool authRequired;
  final String oauthStatus;
  final bool canOAuthConnect;
  final String state;
  final String phase;
  final int toolCount;
  final int resourceCount;
  final List<PluginMcpMissingSecret> missingSecrets;
  final List<PluginMcpSmokeStatus> smokeTests;
  final List<PluginMcpToolsetItem> toolsets;
  final List<String> defaultToolsets;
  final String toolsetsSource;
  final String toolsetsHeader;
  final String toolsHeader;
  final String readOnlyHeader;
  final String lockdownHeader;
  final String insidersHeader;
  final String error;

  bool get isReady => state == 'ready';
  bool get isBlocked => state == 'blocked_missing_secret';
  bool get usesOAuth => authType.trim().toLowerCase() == 'oauth';
}

class PluginMcpToolsetItem {
  const PluginMcpToolsetItem({
    required this.name,
    required this.description,
    required this.availability,
    required this.url,
    required this.readOnlyUrl,
    required this.isDefault,
    required this.special,
  });

  factory PluginMcpToolsetItem.fromJson(Map<String, dynamic> json) =>
      PluginMcpToolsetItem(
        name: _string(json['name']),
        description: _string(json['description']),
        availability: _string(json['availability']),
        url: _string(json['url']),
        readOnlyUrl: _string(json['readOnlyUrl']),
        isDefault: _bool(json['default']),
        special: _bool(json['special']),
      );

  final String name;
  final String description;
  final String availability;
  final String url;
  final String readOnlyUrl;
  final bool isDefault;
  final bool special;
}

class PluginMcpOAuthBeginResult {
  PluginMcpOAuthBeginResult({
    required this.pluginId,
    required this.serverName,
    required this.connectServer,
    required this.status,
    required this.authorizationUrl,
    required this.redirectUri,
    required this.message,
    required this.opened,
    required this.auth,
  });

  factory PluginMcpOAuthBeginResult.fromJson(Map<String, dynamic> json) =>
      PluginMcpOAuthBeginResult(
        pluginId: _string(json['pluginId']),
        serverName:
            _string(json['serverName'], fallback: _string(json['server'])),
        connectServer: _string(json['connectServer']),
        status: _string(json['status']),
        authorizationUrl: _string(json['authorizationUrl']),
        redirectUri: _string(json['redirectUri']),
        message: _string(json['message']),
        opened: _bool(json['opened']),
        auth: Map<String, dynamic>.from(_jsonMap(json['auth'])),
      );

  final String pluginId;
  final String serverName;
  final String connectServer;
  final String status;
  final String authorizationUrl;
  final String redirectUri;
  final String message;
  final bool opened;
  final Map<String, dynamic> auth;
}

class PluginMcpToolCallResponse {
  PluginMcpToolCallResponse({
    required this.pluginId,
    required this.serverName,
    required this.runtimeName,
    required this.toolName,
    required this.result,
    required this.providers,
  });

  factory PluginMcpToolCallResponse.fromJson(Map<String, dynamic> json) =>
      PluginMcpToolCallResponse(
        pluginId: _string(json['pluginId']),
        serverName: _string(json['server']),
        runtimeName: _string(json['runtime']),
        toolName: _string(json['tool']),
        result: PluginMcpToolCallResult.fromJson(_jsonMap(json['result'])),
        providers: McpProvidersResponse.fromJson(_jsonMap(json['providers'])),
      );

  final String pluginId;
  final String serverName;
  final String runtimeName;
  final String toolName;
  final PluginMcpToolCallResult result;
  final McpProvidersResponse providers;
}

class PluginMcpToolCallResult {
  PluginMcpToolCallResult({
    required this.content,
    required this.isError,
  });

  factory PluginMcpToolCallResult.fromJson(Map<String, dynamic> json) =>
      PluginMcpToolCallResult(
        content: _list(json['content'])
            .map((item) => PluginMcpToolCallContent.fromJson(_jsonMap(item)))
            .toList(),
        isError: _bool(json['isError']),
      );

  final List<PluginMcpToolCallContent> content;
  final bool isError;

  String get text {
    for (final item in content) {
      if (item.text.trim().isNotEmpty) {
        return item.text.trim();
      }
    }
    return '';
  }

  Map<String, dynamic> get jsonText {
    final raw = text;
    if (raw.isEmpty) {
      return const {};
    }
    try {
      return _jsonMap(jsonDecode(raw));
    } catch (_) {
      return const {};
    }
  }
}

class PluginMcpToolCallContent {
  PluginMcpToolCallContent({
    required this.type,
    required this.text,
  });

  factory PluginMcpToolCallContent.fromJson(Map<String, dynamic> json) =>
      PluginMcpToolCallContent(
        type: _string(json['type']),
        text: _string(json['text']),
      );

  final String type;
  final String text;
}

class PluginMcpMissingSecret {
  PluginMcpMissingSecret({
    required this.key,
    required this.prompt,
    required this.scope,
  });

  factory PluginMcpMissingSecret.fromJson(Map<String, dynamic> json) =>
      PluginMcpMissingSecret(
        key: _string(json['key']),
        prompt: _string(json['prompt']),
        scope: _string(json['scope'], fallback: 'user'),
      );

  final String key;
  final String prompt;
  final String scope;
}

class PluginMcpSmokeStatus {
  PluginMcpSmokeStatus({
    required this.name,
    required this.tool,
    required this.state,
    required this.error,
  });

  factory PluginMcpSmokeStatus.fromJson(Map<String, dynamic> json) =>
      PluginMcpSmokeStatus(
        name: _string(json['name']),
        tool: _string(json['tool']),
        state: _string(json['state']),
        error: _string(json['error']),
      );

  final String name;
  final String tool;
  final String state;
  final String error;
}

class PluginUIManifestItem {
  const PluginUIManifestItem({
    required this.icon,
    required this.rightSidebarTabs,
  });

  factory PluginUIManifestItem.fromJson(Map<String, dynamic> json) {
    return PluginUIManifestItem(
      icon: _string(json['icon'], fallback: 'extension'),
      rightSidebarTabs: _list(json['rightSidebarTabs'])
          .map((item) => PluginRightSidebarTabItem.fromJson(_jsonMap(item)))
          .where((tab) => tab.id.isNotEmpty && tab.title.isNotEmpty)
          .toList(),
    );
  }

  static const empty = PluginUIManifestItem(
    icon: 'extension',
    rightSidebarTabs: [],
  );

  final String icon;
  final List<PluginRightSidebarTabItem> rightSidebarTabs;
}

class PluginRightSidebarTabItem {
  const PluginRightSidebarTabItem({
    required this.id,
    required this.title,
    required this.icon,
    required this.description,
    required this.renderer,
    required this.tool,
    required this.inputLabel,
    required this.inputHint,
    required this.defaultOpen,
    required this.actions,
  });

  factory PluginRightSidebarTabItem.fromJson(Map<String, dynamic> json) {
    final title = _string(json['title'], fallback: _string(json['id']));
    return PluginRightSidebarTabItem(
      id: _string(json['id']),
      title: title,
      icon: _string(json['icon'], fallback: 'extension'),
      description: _string(json['description']),
      renderer: _string(json['renderer'], fallback: 'workflowPanel'),
      tool: _string(json['tool']),
      inputLabel: _string(json['inputLabel'], fallback: 'Request'),
      inputHint: _string(json['inputHint']),
      defaultOpen: _bool(json['defaultOpen']),
      actions: _list(json['actions'])
          .map((item) => PluginRightSidebarActionItem.fromJson(_jsonMap(item)))
          .where((action) => action.label.isNotEmpty)
          .toList(),
    );
  }

  final String id;
  final String title;
  final String icon;
  final String description;
  final String renderer;
  final String tool;
  final String inputLabel;
  final String inputHint;
  final bool defaultOpen;
  final List<PluginRightSidebarActionItem> actions;
}

const pluginActionExecutionAssistantWorkflow = 'assistant_workflow';
const pluginActionExecutionDirect = 'direct';

class PluginRightSidebarActionItem {
  const PluginRightSidebarActionItem({
    required this.id,
    required this.label,
    required this.description,
    required this.tool,
    required this.action,
    required this.promptTemplate,
    required this.execution,
    required this.primary,
  });

  factory PluginRightSidebarActionItem.fromJson(Map<String, dynamic> json) {
    final action = _string(json['action']);
    return PluginRightSidebarActionItem(
      id: _string(json['id'], fallback: action),
      label: _string(json['label']),
      description: _string(json['description']),
      tool: _string(json['tool']),
      action: action,
      promptTemplate: _string(json['promptTemplate']),
      execution: _string(json['execution']),
      primary: _bool(json['primary']),
    );
  }

  final String id;
  final String label;
  final String description;
  final String tool;
  final String action;
  final String promptTemplate;
  final String execution;
  final bool primary;

  bool get isAssistantWorkflow =>
      execution.trim() == pluginActionExecutionAssistantWorkflow;

  bool get isDirectExecution => execution.trim() == pluginActionExecutionDirect;
}

String pluginRightSidebarActionExecution(
  PluginRightSidebarTabItem tab,
  PluginRightSidebarActionItem action,
) {
  final execution = action.execution.trim();
  if (execution == pluginActionExecutionDirect ||
      execution == pluginActionExecutionAssistantWorkflow) {
    return execution;
  }
  if (tab.renderer.trim() == 'workflowPanel') {
    return pluginActionExecutionAssistantWorkflow;
  }
  return pluginActionExecutionDirect;
}

String pluginRightSidebarTabKey(
  PluginSummaryItem plugin,
  PluginRightSidebarTabItem tab,
) {
  return '${plugin.id}:${tab.id}';
}

String pluginDisplayName(PluginSummaryItem plugin) {
  final pluginName =
      plugin.name.trim().isEmpty ? plugin.id.trim() : plugin.name.trim();
  final normalizedName = pluginName.toLowerCase();
  final normalizedId = plugin.id.trim().toLowerCase();
  if (normalizedName == 'AutoByTaste' ||
      normalizedName == 'AutoByTaste' ||
      normalizedId == 'AutoByTaste' ||
      normalizedId.startsWith('AutoByTaste@')) {
    return 'AutoByTaste';
  }
  return pluginName;
}

String pluginSidebarActionDisplayText({
  required PluginSummaryItem plugin,
  required PluginRightSidebarActionItem action,
}) {
  final pluginName = pluginDisplayName(plugin);
  final actionLabel = action.label.trim();
  if (actionLabel.isEmpty) {
    return '$pluginName action';
  }
  return '$pluginName: $actionLabel';
}

String pluginSidebarDirectActionPrompt({
  required PluginSummaryItem plugin,
  required PluginRightSidebarTabItem tab,
  required PluginRightSidebarActionItem action,
  required String input,
}) {
  final trimmedInput = input.trim();
  final tool = (action.tool.trim().isNotEmpty ? action.tool : tab.tool).trim();
  final actionName = action.action.trim();
  final template = action.promptTemplate.trim();
  if (template.isNotEmpty) {
    return template
        .replaceAll('{plugin}', plugin.name)
        .replaceAll('{tool}', tool)
        .replaceAll('{action}', actionName)
        .replaceAll('{input}', trimmedInput);
  }
  final payload = <String, Object>{};
  if (actionName.isNotEmpty) {
    payload['action'] = actionName;
  }
  if (trimmedInput.isNotEmpty) {
    payload['args'] = trimmedInput;
    payload['objective'] = trimmedInput;
  }
  final encoded = jsonEncode(payload);
  return '/plugin run ${tool.isEmpty ? plugin.name : tool} $encoded';
}

String pluginSidebarActionPrompt({
  required PluginSummaryItem plugin,
  required PluginRightSidebarTabItem tab,
  required PluginRightSidebarActionItem action,
  required String input,
}) {
  return pluginSidebarDirectActionPrompt(
    plugin: plugin,
    tab: tab,
    action: action,
    input: input,
  );
}

String pluginSidebarAssistantWorkflowPrompt({
  required PluginSummaryItem plugin,
  required PluginRightSidebarTabItem tab,
  required PluginRightSidebarActionItem action,
  required String input,
}) {
  final pluginName = pluginDisplayName(plugin);
  final actionLabel =
      action.label.trim().isEmpty ? action.action.trim() : action.label.trim();
  final actionName = action.action.trim();
  final tool = (action.tool.trim().isNotEmpty ? action.tool : tab.tool).trim();
  final trimmedInput = input.trim();
  final buffer = StringBuffer()
    ..writeln('Run the $pluginName right-panel workflow "$actionLabel".')
    ..writeln()
    ..writeln('Workflow metadata:')
    ..writeln('- Plugin: $pluginName')
    ..writeln('- Tool: ${tool.isEmpty ? plugin.id : tool}')
    ..writeln('- Action: ${actionName.isEmpty ? action.id : actionName}')
    ..writeln('- Source: right panel')
    ..writeln();
  if (trimmedInput.isNotEmpty) {
    buffer
      ..writeln('User-provided context:')
      ..writeln(trimmedInput)
      ..writeln();
  } else {
    buffer
      ..writeln('User-provided context: none')
      ..writeln();
  }
  final hasMcpServers = plugin.mcp.hasServers;
  buffer
    ..writeln('Instructions:')
    ..writeln(
      '1. Use the $pluginName plugin tool with action `${actionName.isEmpty ? action.id : actionName}` when the workflow needs plugin execution.',
    );
  if (hasMcpServers) {
    buffer
      ..writeln(
        '2. Use the configured MCP server when the workflow needs live external state.',
      )
      ..writeln(
        '3. Discover available MCP tools before attempting live $pluginName operations.',
      )
      ..writeln(
        '4. Ask only for missing blockers, such as required context, credentials, dependencies, or approval for mutations.',
      )
      ..writeln(
        '5. Do not post comments, apply labels, merge, close, create releases, or perform other destructive, publishing, deployment, or external-state-changing operations unless the user explicitly approves that mutation in this conversation.',
      )
      ..writeln(
        '6. If the $pluginName plugin or MCP server is unavailable, explain the recovery steps clearly and avoid exposing raw plugin workflow JSON.',
      )
      ..writeln(
        '7. Present the result as a concise assistant response for the user, not as a plugin tool transcript.',
      );
  } else {
    buffer
      ..writeln(
        '2. Use the configured MCP server when the workflow needs live external state.',
      )
      ..writeln(
        '3. Ask only for missing blockers, such as required context, credentials, dependencies, or approval for mutations.',
      )
      ..writeln(
        '4. Do not post comments, apply labels, merge, close, create releases, or perform other destructive, publishing, deployment, or external-state-changing operations unless the user explicitly approves that mutation in this conversation.',
      )
      ..writeln(
        '5. If the $pluginName plugin is unavailable, explain the recovery steps clearly and avoid exposing raw plugin workflow JSON.',
      )
      ..writeln(
        '6. Present the result as a concise assistant response for the user, not as a plugin tool transcript.',
      );
  }
  return buffer.toString().trimRight();
}
