part of '../../main.dart';

class RuntimeProviderChoice {
  RuntimeProviderChoice({
    required this.id,
    required this.label,
    required this.provider,
    required this.model,
    required this.baseUrl,
    required this.auth,
    required this.available,
    required this.active,
    required this.detail,
  });

  factory RuntimeProviderChoice.fromJson(Map<String, dynamic> json) {
    return RuntimeProviderChoice(
      id: _string(json['id']),
      label: _string(json['label']),
      provider: _string(json['provider']),
      model: _string(json['model']),
      baseUrl: _string(json['baseUrl']),
      auth: _string(json['auth']),
      available:
          json.containsKey('available') ? _bool(json['available']) : true,
      active: _bool(json['active']),
      detail: _string(json['detail']),
    );
  }

  final String id;
  final String label;
  final String provider;
  final String model;
  final String baseUrl;
  final String auth;
  final bool available;
  final bool active;
  final String detail;

  String get displayName => _firstNonEmpty([label, id, provider, 'provider']);

  String get summary {
    final parts = [
      if (provider.trim().isNotEmpty) provider.trim(),
      if (model.trim().isNotEmpty) model.trim(),
      if (auth.trim().isNotEmpty) auth.trim(),
    ];
    return parts.isEmpty ? detail : parts.join(' · ');
  }

  bool get canReauthorizeOAuth {
    if (available || auth.trim().toLowerCase() != 'oauth') {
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
      provider: provider,
      model: model,
      baseUrl: baseUrl,
      auth: auth,
      available: available,
      active: active ?? this.active,
      detail: detail,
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
      permissionMode: normalizePermissionMode(_string(
        json['permissionMode'],
        fallback: _permissionModeDangerFullAccess,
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
    RuntimeAutoByTastetatus? AutoByTaste,
  }) {
    return RuntimeSession(
      model: model ?? this.model,
      provider: provider ?? this.provider,
      sessionId: sessionId,
      autosavePath: autosavePath,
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

class RuntimePairing {
  RuntimePairing({
    required this.code,
    required this.token,
    required this.expiresAt,
    required this.baseUrl,
    required this.publicUrl,
    required this.lanUrls,
    required this.message,
  });

  factory RuntimePairing.fromJson(Map<String, dynamic> json) {
    return RuntimePairing(
      code: _string(json['code']),
      token: _string(json['token']),
      expiresAt: _string(json['expiresAt']),
      baseUrl: _string(json['baseUrl']),
      publicUrl: _string(json['publicUrl']),
      lanUrls: _stringList(json['lanUrls']),
      message: _string(json['message']),
    );
  }

  final String code;
  final String token;
  final String expiresAt;
  final String baseUrl;
  final String publicUrl;
  final List<String> lanUrls;
  final String message;
}

class FileEntry {
  FileEntry({
    required this.name,
    required this.path,
    required this.isDir,
    required this.children,
  });

  factory FileEntry.fromJson(Map<String, dynamic> json) {
    return FileEntry(
      name: _string(json['name'], fallback: 'workspace'),
      path: _string(json['path']),
      isDir: _bool(json['isDir']),
      children: _list(json['children'])
          .map((item) => FileEntry.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final String name;
  final String path;
  final bool isDir;
  final List<FileEntry> children;
}

class ConversationSummary {
  ConversationSummary({
    required this.chatId,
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
    this.hydrated = false,
    DateTime? updatedAt,
  }) : updatedAt = updatedAt ?? DateTime.now();

  factory ConversationSummary.fromChat(
    ChatConversation chat, {
    required bool active,
  }) {
    var toolCount = chat.toolFeed.length;
    final countMessageTools = toolCount == 0;
    var title = chat.title;
    var titleResolved = false;
    var preview = chat.busy ? chat.status : 'No messages yet';
    var userCount = 0;
    var assistantCount = 0;
    for (final message in chat.messages) {
      final text = message.text;
      final hasText = text.trim().isNotEmpty;
      if (message.role == MessageRole.user) {
        userCount += 1;
        if (!titleResolved && hasText) {
          title = previewText(text, max: 72);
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
    }
    return ConversationSummary(
      chatId: chat.id,
      title: title,
      workspacePath: chat.workspacePath,
      preview: preview,
      turnCount: userCount,
      userCount: userCount,
      assistantCount: assistantCount,
      messageCount: userCount + assistantCount,
      toolCount: toolCount,
      active: active,
      running: chat.hasLiveWork || toolCount > 0,
      waiting: chat.status == 'waiting',
      status: chat.status,
      hydrated: active,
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
  final bool hydrated;
  final DateTime updatedAt;

  ConversationSummary copyWith({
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
    bool? hydrated,
    DateTime? updatedAt,
  }) {
    return ConversationSummary(
      chatId: chatId,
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
      hydrated: hydrated ?? this.hydrated,
      updatedAt: updatedAt ?? DateTime.now(),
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
      hydratedThrough: hydratedThrough,
    );
  }

  final ChatConversation chat;
  final String hydratedThrough;
  final DateTime lastAccessedAt;

  ConversationDetail markAccessed() {
    return ConversationDetail(
      chat: chat,
      hydratedThrough: hydratedThrough,
      lastAccessedAt: DateTime.now(),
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

  ConversationDetail? detailFor(String chatId) => _details[chatId];

  ConversationSummary? summaryFor(String chatId) => summaries[chatId];

  void upsertSummary(ConversationSummary summary) {
    summaries[summary.chatId] = summary;
  }

  void activateHydrated(ChatConversation chat) {
    activeChatId = chat.id;
    _details[chat.id] = ConversationDetail(chat: chat);
    summaries[chat.id] = ConversationSummary.fromChat(chat, active: true)
        .copyWith(hydrated: true);
    _markInactiveSummaries();
    _compactInactiveDetailsIfNeeded();
  }

  void hydrate(ConversationDetail detail) {
    activeChatId = detail.chat.id;
    _details[detail.chat.id] = detail.markAccessed();
    summaries[detail.chat.id] = ConversationSummary.fromChat(
      detail.chat,
      active: true,
    ).copyWith(hydrated: true);
    _markInactiveSummaries();
    _compactInactiveDetailsIfNeeded();
  }

  void applyBackgroundText(String chatId, String text) {
    final current = summaries[chatId] ??
        ConversationSummary(chatId: chatId, title: 'Chat history');
    summaries[chatId] = current.applyBackgroundText(text).copyWith(
          running: true,
          active: chatId == activeChatId,
          hydrated: _details.containsKey(chatId),
        );
  }

  void compact(String chatId) {
    if (chatId == activeChatId) {
      return;
    }
    _details.remove(chatId);
    final summary = summaries[chatId];
    if (summary != null) {
      summaries[chatId] = summary.copyWith(hydrated: false, active: false);
    }
  }

  void remove(String chatId) {
    _details.remove(chatId);
    summaries.remove(chatId);
    if (activeChatId == chatId) {
      activeChatId = '';
    }
  }

  void clear() {
    _details.clear();
    summaries.clear();
    activeChatId = '';
  }

  void _markInactiveSummaries() {
    for (final entry in summaries.entries.toList()) {
      if (entry.key != activeChatId && entry.value.active) {
        summaries[entry.key] = entry.value.copyWith(active: false);
      }
    }
  }

  void _compactInactiveDetailsIfNeeded() {
    final inactive = _details.values
        .where((detail) => detail.chat.id != activeChatId)
        .toList()
      ..sort((a, b) => a.lastAccessedAt.compareTo(b.lastAccessedAt));
    final excess = inactive.length - cachePolicy.maxHydratedInactive;
    if (excess <= 0) {
      return;
    }
    for (final detail in inactive.take(excess)) {
      compact(detail.chat.id);
    }
  }
}

class ProjectChatHistoryItem {
  ProjectChatHistoryItem({
    required this.chatId,
    required this.title,
    required this.preview,
    required this.turnCount,
    required this.userCount,
    required this.assistantCount,
    required this.messageCount,
    required this.active,
    required this.running,
    required this.status,
  });

  factory ProjectChatHistoryItem.fromJson(Map<String, dynamic> json) {
    return ProjectChatHistoryItem(
      chatId: _string(json['chatId']),
      title: _string(json['title'], fallback: 'Untitled chat'),
      preview: _string(json['preview']),
      turnCount: _int(json['turnCount']),
      userCount: _int(json['userCount'], fallback: _int(json['turnCount'])),
      assistantCount: _int(json['assistantCount']),
      messageCount: _int(json['messageCount']),
      active: _bool(json['active']),
      running: _bool(json['running']),
      status: _string(json['status']),
    );
  }

  factory ProjectChatHistoryItem.fromChat(
    ChatConversation chat, {
    required bool active,
  }) {
    return ProjectChatHistoryItem(
      chatId: chat.id,
      title: chat.resolvedTitle,
      preview: chat.preview,
      turnCount: chat.userCount,
      userCount: chat.userCount,
      assistantCount: chat.assistantCount,
      messageCount: chat.messageCount,
      active: active,
      running: chat.hasLiveWork,
      status: chat.status,
    );
  }

  factory ProjectChatHistoryItem.fromSummary(ConversationSummary summary) {
    return ProjectChatHistoryItem(
      chatId: summary.chatId,
      title: summary.title.trim().isEmpty ? 'Chat history' : summary.title,
      preview: summary.preview,
      turnCount: summary.turnCount,
      userCount: summary.userCount,
      assistantCount: summary.assistantCount,
      messageCount: summary.messageCount,
      active: summary.active,
      running: summary.running,
      status: summary.status,
    );
  }

  final String chatId;
  final String title;
  final String preview;
  final int turnCount;
  final int userCount;
  final int assistantCount;
  final int messageCount;
  final bool active;
  final bool running;
  final String status;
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
    required this.chatId,
    required this.title,
    required this.messages,
    this.loadedThrough = '',
  });

  factory ProjectChatConversation.fromJson(Map<String, dynamic> json) {
    return ProjectChatConversation(
      chatId: _string(json['chatId']),
      title: _string(json['title'], fallback: 'Chat history'),
      messages: _list(json['messages'])
          .map((item) => ProjectChatMessage.fromJson(_jsonMap(item)))
          .where((message) => message.text.trim().isNotEmpty)
          .toList(),
      loadedThrough: _string(json['loadedThrough']),
    );
  }

  final String chatId;
  final String title;
  final List<ProjectChatMessage> messages;
  final String loadedThrough;

  ChatConversation toChatConversation({
    RuntimeContext? context,
    String workspacePath = '',
  }) {
    final chat = ChatConversation(
      id: chatId,
      title: title.trim().isEmpty ? 'Chat history' : title.trim(),
      workspacePath: workspacePath,
      context: context,
    );
    var AutoByTasteBootstrapped = false;
    for (final message in messages) {
      chat.messages.add(message.toChatMessage());
      if (_messageBootstrapsAutoByTaste(message)) {
        AutoByTasteBootstrapped = true;
      }
    }
    chat.AutoByTasteBootstrapped = AutoByTasteBootstrapped;
    return chat;
  }
}

bool _messageBootstrapsAutoByTaste(ProjectChatMessage message) {
  if (message.role.trim().toLowerCase() != 'user') {
    return false;
  }
  final text = message.text.trim();
  return isAutoByTastelashPrompt(text) || text.startsWith('AutoByTaste: "');
}

class ProjectChatMessage {
  ProjectChatMessage({
    required this.role,
    required this.text,
  });

  factory ProjectChatMessage.fromJson(Map<String, dynamic> json) {
    return ProjectChatMessage(
      role: _string(json['role'], fallback: 'assistant'),
      text: _string(json['text']),
    );
  }

  final String role;
  final String text;

  ChatMessage toChatMessage() {
    if (role.trim().toLowerCase() == 'user') {
      return ChatMessage.user(text);
    }
    return ChatMessage.assistant(text);
  }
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

  bool get hasRightSidebarTabs => ui.rightSidebarTabs.isNotEmpty;
}

class PluginUIManifestItem {
  const PluginUIManifestItem({required this.rightSidebarTabs});

  factory PluginUIManifestItem.fromJson(Map<String, dynamic> json) {
    return PluginUIManifestItem(
      rightSidebarTabs: _list(json['rightSidebarTabs'])
          .map((item) => PluginRightSidebarTabItem.fromJson(_jsonMap(item)))
          .where((tab) => tab.id.isNotEmpty && tab.title.isNotEmpty)
          .toList(),
    );
  }

  static const empty = PluginUIManifestItem(rightSidebarTabs: []);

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

class PluginRightSidebarActionItem {
  const PluginRightSidebarActionItem({
    required this.id,
    required this.label,
    required this.description,
    required this.tool,
    required this.action,
    required this.promptTemplate,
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
      primary: _bool(json['primary']),
    );
  }

  final String id;
  final String label;
  final String description;
  final String tool;
  final String action;
  final String promptTemplate;
  final bool primary;
}

String pluginRightSidebarTabKey(
  PluginSummaryItem plugin,
  PluginRightSidebarTabItem tab,
) {
  return '${plugin.id}:${tab.id}';
}

String pluginSidebarActionPrompt({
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
