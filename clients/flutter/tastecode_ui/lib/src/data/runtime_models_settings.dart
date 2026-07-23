// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class WorkspaceSettingsEnvelope {
  WorkspaceSettingsEnvelope({
    required this.settings,
    required this.secrets,
    required this.schemaVersion,
  });

  factory WorkspaceSettingsEnvelope.defaults() => WorkspaceSettingsEnvelope(
        settings: WorkspaceSettingsBody.defaults(),
        secrets: const {},
        schemaVersion: 1,
      );

  factory WorkspaceSettingsEnvelope.fromJson(Map<String, dynamic> json) {
    return WorkspaceSettingsEnvelope(
      settings: WorkspaceSettingsBody.fromJson(_jsonMap(json['settings'])),
      secrets: {
        for (final entry in _jsonMap(json['secrets']).entries)
          entry.key: SettingsSecretState.fromJson(_jsonMap(entry.value)),
      },
      schemaVersion: _int(json['schemaVersion'], fallback: 1),
    );
  }

  final WorkspaceSettingsBody settings;
  final Map<String, SettingsSecretState> secrets;
  final int schemaVersion;
}

class WorkspaceSettingsPatch {
  WorkspaceSettingsPatch({required this.settings});

  final WorkspaceSettingsBody settings;

  Map<String, dynamic> toJson() => {'settings': settings.toJson()};
}

class WorkspaceSettingsBody {
  WorkspaceSettingsBody({
    required this.teamAgent,
    required this.monitor,
    TailscaleSettingsView? tailscale,
    AudioInferenceSettings? audioInference,
    ChatDisplaySettings? chatDisplay,
    ActiveRuntimeSettings? activeRuntime,
    required this.agentModelRouting,
    required this.providers,
    required this.models,
    required this.performance,
  })  : tailscale = tailscale ?? TailscaleSettingsView.defaults(),
        audioInference = audioInference ?? AudioInferenceSettings.defaults(),
        chatDisplay = chatDisplay ?? ChatDisplaySettings.defaults(),
        activeRuntime = activeRuntime ?? ActiveRuntimeSettings.defaults();

  factory WorkspaceSettingsBody.defaults() => WorkspaceSettingsBody(
        teamAgent: TeamAgentSettings.defaults(),
        monitor: MonitorSettingsView.defaults(),
        tailscale: TailscaleSettingsView.defaults(),
        audioInference: AudioInferenceSettings.defaults(),
        chatDisplay: ChatDisplaySettings.defaults(),
        activeRuntime: ActiveRuntimeSettings.defaults(),
        agentModelRouting: const {'enabled': false},
        providers: const {},
        models: const {},
        performance: const {},
      );

  factory WorkspaceSettingsBody.fromJson(Map<String, dynamic> json) {
    return WorkspaceSettingsBody(
      teamAgent: TeamAgentSettings.fromJson(_jsonMap(json['teamAgent'])),
      monitor: MonitorSettingsView.fromJson(_jsonMap(json['monitor'])),
      tailscale: TailscaleSettingsView.fromJson(_jsonMap(json['tailscale'])),
      audioInference:
          AudioInferenceSettings.fromJson(_jsonMap(json['audioInference'])),
      chatDisplay: ChatDisplaySettings.fromJson(
        _jsonMap(json['chatDisplay']),
      ),
      activeRuntime:
          ActiveRuntimeSettings.fromJson(_jsonMap(json['activeRuntime'])),
      agentModelRouting:
          Map<String, dynamic>.from(_jsonMap(json['agentModelRouting'])),
      providers: Map<String, dynamic>.from(_jsonMap(json['providers'])),
      models: Map<String, dynamic>.from(_jsonMap(json['models'])),
      performance: Map<String, dynamic>.from(_jsonMap(json['performance'])),
    );
  }

  final TeamAgentSettings teamAgent;
  final MonitorSettingsView monitor;
  final TailscaleSettingsView tailscale;
  final AudioInferenceSettings audioInference;
  final ChatDisplaySettings chatDisplay;
  final ActiveRuntimeSettings activeRuntime;
  final Map<String, dynamic> agentModelRouting;
  final Map<String, dynamic> providers;
  final Map<String, dynamic> models;
  final Map<String, dynamic> performance;

  Map<String, dynamic> toJson() => {
        'teamAgent': teamAgent.toJson(),
        'monitor': monitor.toJson(),
        'tailscale': tailscale.toJson(),
        'audioInference': audioInference.toJson(),
        'chatDisplay': chatDisplay.toJson(),
        'activeRuntime': activeRuntime.toJson(),
        'agentModelRouting': agentModelRouting,
        'providers': providers,
        'models': models,
        'performance': performance,
      };
}

class ChatDisplaySettings {
  const ChatDisplaySettings({
    this.showPerformanceMetrics = true,
    this.showThinkingBlocksInFullConversation = true,
    this.defaultTemperature,
  });

  factory ChatDisplaySettings.defaults() => const ChatDisplaySettings(
        showPerformanceMetrics: true,
        showThinkingBlocksInFullConversation: true,
      );

  factory ChatDisplaySettings.fromJson(Map<String, dynamic> json) {
    final defaults = ChatDisplaySettings.defaults();
    return ChatDisplaySettings(
      showPerformanceMetrics: _bool(
        json['showPerformanceMetrics'],
        fallback: defaults.showPerformanceMetrics,
      ),
      showThinkingBlocksInFullConversation: _bool(
        json['showThinkingBlocksInFullConversation'] ??
            json['show_thinking_blocks_in_full_conversation'],
        fallback: defaults.showThinkingBlocksInFullConversation,
      ),
      defaultTemperature: _jsonDouble(json['defaultTemperature']),
    );
  }

  final bool showPerformanceMetrics;

  /// Whether completed full-conversation history renders assistant reasoning/
  /// thinking blocks. Disable to keep full mode focused on final answers and
  /// tool work summaries.
  final bool showThinkingBlocksInFullConversation;

  /// Default temperature to send to the vLLM inference provider.
  /// null means the provider's own default will be used.
  /// Range: 0.0 to 2.0 (vLLM typically accepts 0.0–2.0, most models 0.0–1.0).
  final double? defaultTemperature;

  ChatDisplaySettings copyWith({
    bool? showPerformanceMetrics,
    bool? showThinkingBlocksInFullConversation,
    double? defaultTemperature,
  }) {
    return ChatDisplaySettings(
      showPerformanceMetrics:
          showPerformanceMetrics ?? this.showPerformanceMetrics,
      showThinkingBlocksInFullConversation:
          showThinkingBlocksInFullConversation ??
              this.showThinkingBlocksInFullConversation,
      defaultTemperature: defaultTemperature ?? this.defaultTemperature,
    );
  }

  Map<String, dynamic> toJson() => {
        'showPerformanceMetrics': showPerformanceMetrics,
        'showThinkingBlocksInFullConversation':
            showThinkingBlocksInFullConversation,
        if (defaultTemperature != null)
          'defaultTemperature': defaultTemperature,
      };
}

class AudioInferenceSettings {
  const AudioInferenceSettings({
    this.enabled = true,
    this.speakAloudTurnActivitySummary = false,
    this.speakAloudVoice = '',
  });

  factory AudioInferenceSettings.defaults() => const AudioInferenceSettings();

  factory AudioInferenceSettings.fromJson(Map<String, dynamic> json) {
    final defaults = AudioInferenceSettings.defaults();
    return AudioInferenceSettings(
      enabled: _bool(json['enabled'], fallback: defaults.enabled),
      speakAloudTurnActivitySummary: _bool(
        json['speakAloudTurnActivitySummary'],
        fallback: defaults.speakAloudTurnActivitySummary,
      ),
      speakAloudVoice: _string(json['speakAloudVoice']),
    );
  }

  final bool enabled;
  final bool speakAloudTurnActivitySummary;
  final String speakAloudVoice;

  AudioInferenceSettings copyWith({
    bool? enabled,
    bool? speakAloudTurnActivitySummary,
    String? speakAloudVoice,
  }) {
    return AudioInferenceSettings(
      enabled: enabled ?? this.enabled,
      speakAloudTurnActivitySummary:
          speakAloudTurnActivitySummary ?? this.speakAloudTurnActivitySummary,
      speakAloudVoice: speakAloudVoice ?? this.speakAloudVoice,
    );
  }

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'speakAloudTurnActivitySummary': speakAloudTurnActivitySummary,
        if (speakAloudVoice.trim().isNotEmpty)
          'speakAloudVoice': speakAloudVoice.trim(),
      };
}

class ActiveRuntimeSettings {
  const ActiveRuntimeSettings({
    this.defaultProvider = '',
    this.model = '',
    this.baseURL = '',
    this.openAIAPI = '',
    this.conversationDisplay = '',
    this.auth = '',
    this.oauthProvider = '',
    this.oauthTokenEnv = '',
    this.oauthTokenPath = '',
    this.warnings = const [],
  });

  factory ActiveRuntimeSettings.defaults() => const ActiveRuntimeSettings();

  factory ActiveRuntimeSettings.fromJson(Map<String, dynamic> json) {
    return ActiveRuntimeSettings(
      defaultProvider: _string(json['defaultProvider']),
      model: _string(json['model']),
      baseURL: _string(json['baseURL'] ?? json['baseUrl'] ?? json['base_url']),
      openAIAPI: _string(
        json['openAIAPI'] ?? json['openaiAPI'] ?? json['openai_api'],
      ),
      conversationDisplay: _string(
        json['conversationDisplay'] ??
            json['conversation_display'] ??
            json['chatDisplay'] ??
            json['chat_display'],
      ),
      auth: _string(json['auth'] ?? json['authMode'] ?? json['auth_mode']),
      oauthProvider: _string(json['oauthProvider'] ?? json['oauth_provider']),
      oauthTokenEnv: _string(json['oauthTokenEnv'] ?? json['oauth_token_env']),
      oauthTokenPath:
          _string(json['oauthTokenPath'] ?? json['oauth_token_path']),
      warnings: _stringList(json['warnings']),
    );
  }

  final String defaultProvider;
  final String model;
  final String baseURL;
  final String openAIAPI;
  final String conversationDisplay;
  final String auth;
  final String oauthProvider;
  final String oauthTokenEnv;
  final String oauthTokenPath;
  final List<String> warnings;

  ActiveRuntimeSettings copyWith({
    String? defaultProvider,
    String? model,
    String? baseURL,
    String? openAIAPI,
    String? conversationDisplay,
    String? auth,
    String? oauthProvider,
    String? oauthTokenEnv,
    String? oauthTokenPath,
    List<String>? warnings,
  }) {
    return ActiveRuntimeSettings(
      defaultProvider: defaultProvider ?? this.defaultProvider,
      model: model ?? this.model,
      baseURL: baseURL ?? this.baseURL,
      openAIAPI: openAIAPI ?? this.openAIAPI,
      conversationDisplay: conversationDisplay ?? this.conversationDisplay,
      auth: auth ?? this.auth,
      oauthProvider: oauthProvider ?? this.oauthProvider,
      oauthTokenEnv: oauthTokenEnv ?? this.oauthTokenEnv,
      oauthTokenPath: oauthTokenPath ?? this.oauthTokenPath,
      warnings: warnings ?? this.warnings,
    );
  }

  Map<String, dynamic> toJson() => {
        if (defaultProvider.trim().isNotEmpty)
          'defaultProvider': defaultProvider.trim(),
        if (model.trim().isNotEmpty) 'model': model.trim(),
        if (baseURL.trim().isNotEmpty) 'baseURL': baseURL.trim(),
        if (openAIAPI.trim().isNotEmpty) 'openAIAPI': openAIAPI.trim(),
        if (conversationDisplay.trim().isNotEmpty)
          'conversationDisplay': conversationDisplay.trim(),
        if (auth.trim().isNotEmpty) 'auth': auth.trim(),
        if (oauthProvider.trim().isNotEmpty)
          'oauthProvider': oauthProvider.trim(),
        if (oauthTokenEnv.trim().isNotEmpty)
          'oauthTokenEnv': oauthTokenEnv.trim(),
        if (oauthTokenPath.trim().isNotEmpty)
          'oauthTokenPath': oauthTokenPath.trim(),
        if (warnings.isNotEmpty) 'warnings': warnings,
      };
}

class TeamAgentSettings {
  TeamAgentSettings({
    required this.laneCount,
    required this.isolateWorkspace,
    required this.privacy,
    required this.timeoutSeconds,
    required this.defaultProvider,
    required this.defaultModel,
    required this.defaultBaseURL,
    required this.defaultResponsibility,
    required this.defaultComplexity,
  });

  factory TeamAgentSettings.defaults() => TeamAgentSettings(
        laneCount: 3,
        isolateWorkspace: true,
        privacy: 'allow_cloud',
        timeoutSeconds: 600,
        defaultProvider: '',
        defaultModel: '',
        defaultBaseURL: '',
        defaultResponsibility: '',
        defaultComplexity: '',
      );

  factory TeamAgentSettings.fromJson(Map<String, dynamic> json) {
    final defaults = TeamAgentSettings.defaults();
    return TeamAgentSettings(
      laneCount: _int(json['laneCount'], fallback: defaults.laneCount),
      isolateWorkspace:
          _bool(json['isolateWorkspace'], fallback: defaults.isolateWorkspace),
      privacy: _string(json['privacy'], fallback: defaults.privacy),
      timeoutSeconds:
          _int(json['timeoutSeconds'], fallback: defaults.timeoutSeconds),
      defaultProvider: _string(json['defaultProvider']),
      defaultModel: _string(json['defaultModel']),
      defaultBaseURL: _string(json['defaultBaseURL']),
      defaultResponsibility: _string(json['defaultResponsibility']),
      defaultComplexity: _string(json['defaultComplexity']),
    );
  }

  final int laneCount;
  final bool isolateWorkspace;
  final String privacy;
  final int timeoutSeconds;
  final String defaultProvider;
  final String defaultModel;
  final String defaultBaseURL;
  final String defaultResponsibility;
  final String defaultComplexity;

  TeamAgentSettings copyWith({
    int? laneCount,
    bool? isolateWorkspace,
    String? privacy,
    int? timeoutSeconds,
    String? defaultProvider,
    String? defaultModel,
    String? defaultBaseURL,
    String? defaultResponsibility,
    String? defaultComplexity,
  }) {
    return TeamAgentSettings(
      laneCount: laneCount ?? this.laneCount,
      isolateWorkspace: isolateWorkspace ?? this.isolateWorkspace,
      privacy: privacy ?? this.privacy,
      timeoutSeconds: timeoutSeconds ?? this.timeoutSeconds,
      defaultProvider: defaultProvider ?? this.defaultProvider,
      defaultModel: defaultModel ?? this.defaultModel,
      defaultBaseURL: defaultBaseURL ?? this.defaultBaseURL,
      defaultResponsibility:
          defaultResponsibility ?? this.defaultResponsibility,
      defaultComplexity: defaultComplexity ?? this.defaultComplexity,
    );
  }

  Map<String, dynamic> toJson() => {
        'laneCount': laneCount,
        'isolateWorkspace': isolateWorkspace,
        'privacy': privacy,
        'timeoutSeconds': timeoutSeconds,
        'defaultProvider': defaultProvider,
        'defaultModel': defaultModel,
        'defaultBaseURL': defaultBaseURL,
        'defaultResponsibility': defaultResponsibility,
        'defaultComplexity': defaultComplexity,
      };
}

class MonitorSettingsView {
  MonitorSettingsView({
    required this.enabled,
    required this.coordinatorURL,
    required this.runtimeID,
    required this.name,
    required this.labels,
    required this.snapshotIntervalMs,
    required this.queueSize,
  });

  factory MonitorSettingsView.defaults() => MonitorSettingsView(
        enabled: false,
        coordinatorURL: '',
        runtimeID: '',
        name: '',
        labels: const {},
        snapshotIntervalMs: 5000,
        queueSize: 128,
      );

  factory MonitorSettingsView.fromJson(Map<String, dynamic> json) {
    final defaults = MonitorSettingsView.defaults();
    return MonitorSettingsView(
      enabled: _bool(json['enabled'], fallback: defaults.enabled),
      coordinatorURL: _string(json['coordinatorURL']),
      runtimeID: _string(json['runtimeID']),
      name: _string(json['name']),
      labels: {
        for (final entry in _jsonMap(json['labels']).entries)
          entry.key: _string(entry.value),
      },
      snapshotIntervalMs: _int(json['snapshotIntervalMs'],
          fallback: defaults.snapshotIntervalMs),
      queueSize: _int(json['queueSize'], fallback: defaults.queueSize),
    );
  }

  final bool enabled;
  final String coordinatorURL;
  final String runtimeID;
  final String name;
  final Map<String, String> labels;
  final int snapshotIntervalMs;
  final int queueSize;

  MonitorSettingsView copyWith({
    bool? enabled,
    String? coordinatorURL,
    String? runtimeID,
    String? name,
    Map<String, String>? labels,
    int? snapshotIntervalMs,
    int? queueSize,
  }) {
    return MonitorSettingsView(
      enabled: enabled ?? this.enabled,
      coordinatorURL: coordinatorURL ?? this.coordinatorURL,
      runtimeID: runtimeID ?? this.runtimeID,
      name: name ?? this.name,
      labels: labels ?? this.labels,
      snapshotIntervalMs: snapshotIntervalMs ?? this.snapshotIntervalMs,
      queueSize: queueSize ?? this.queueSize,
    );
  }

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'coordinatorURL': coordinatorURL,
        'runtimeID': runtimeID,
        'name': name,
        'labels': labels,
        'snapshotIntervalMs': snapshotIntervalMs,
        'queueSize': queueSize,
      };
}

class TailscaleSettingsView {
  TailscaleSettingsView({
    required this.enabled,
    required this.hostname,
    required this.stateDir,
    required this.clientID,
    required this.ephemeral,
    required this.tags,
    required this.serveRuntimeAPI,
    required this.serveMonitor,
    required this.listenPort,
    required this.allowFunnel,
    required this.adminAPI,
  });

  factory TailscaleSettingsView.defaults() => TailscaleSettingsView(
        enabled: false,
        hostname: '',
        stateDir: '',
        clientID: '',
        ephemeral: true,
        tags: const ['tag:tastecode-runtime'],
        serveRuntimeAPI: true,
        serveMonitor: false,
        listenPort: 8765,
        allowFunnel: false,
        adminAPI: TailscaleAdminSettingsView.defaults(),
      );

  factory TailscaleSettingsView.fromJson(Map<String, dynamic> json) {
    final defaults = TailscaleSettingsView.defaults();
    final tags = _stringList(json['tags'])
        .where((tag) => tag.trim().isNotEmpty)
        .toList();
    return TailscaleSettingsView(
      enabled: _bool(json['enabled'], fallback: defaults.enabled),
      hostname: _string(json['hostname']),
      stateDir: _string(json['stateDir']),
      clientID: _string(json['clientID']),
      ephemeral: _bool(json['ephemeral'], fallback: defaults.ephemeral),
      tags: tags.isEmpty ? defaults.tags : tags,
      serveRuntimeAPI:
          _bool(json['serveRuntimeAPI'], fallback: defaults.serveRuntimeAPI),
      serveMonitor:
          _bool(json['serveMonitor'], fallback: defaults.serveMonitor),
      listenPort: _int(json['listenPort'], fallback: defaults.listenPort),
      allowFunnel: _bool(json['allowFunnel']),
      adminAPI: TailscaleAdminSettingsView.fromJson(_jsonMap(json['adminAPI'])),
    );
  }

  final bool enabled;
  final String hostname;
  final String stateDir;
  final String clientID;
  final bool ephemeral;
  final List<String> tags;
  final bool serveRuntimeAPI;
  final bool serveMonitor;
  final int listenPort;
  final bool allowFunnel;
  final TailscaleAdminSettingsView adminAPI;

  TailscaleSettingsView copyWith({
    bool? enabled,
    String? hostname,
    String? stateDir,
    String? clientID,
    bool? ephemeral,
    List<String>? tags,
    bool? serveRuntimeAPI,
    bool? serveMonitor,
    int? listenPort,
    bool? allowFunnel,
    TailscaleAdminSettingsView? adminAPI,
  }) {
    return TailscaleSettingsView(
      enabled: enabled ?? this.enabled,
      hostname: hostname ?? this.hostname,
      stateDir: stateDir ?? this.stateDir,
      clientID: clientID ?? this.clientID,
      ephemeral: ephemeral ?? this.ephemeral,
      tags: tags ?? this.tags,
      serveRuntimeAPI: serveRuntimeAPI ?? this.serveRuntimeAPI,
      serveMonitor: serveMonitor ?? this.serveMonitor,
      listenPort: listenPort ?? this.listenPort,
      allowFunnel: allowFunnel ?? this.allowFunnel,
      adminAPI: adminAPI ?? this.adminAPI,
    );
  }

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'hostname': hostname,
        'stateDir': stateDir,
        'clientID': clientID,
        'ephemeral': ephemeral,
        'tags': tags,
        'serveRuntimeAPI': serveRuntimeAPI,
        'serveMonitor': serveMonitor,
        'listenPort': listenPort,
        'allowFunnel': allowFunnel,
        'adminAPI': adminAPI.toJson(),
      };
}

class TailscaleAdminSettingsView {
  TailscaleAdminSettingsView({
    required this.enabled,
    required this.tailnet,
    required this.oauthClientID,
    required this.scopes,
  });

  factory TailscaleAdminSettingsView.defaults() => TailscaleAdminSettingsView(
        enabled: false,
        tailnet: '',
        oauthClientID: '',
        scopes: const ['all:read'],
      );

  factory TailscaleAdminSettingsView.fromJson(Map<String, dynamic> json) {
    final defaults = TailscaleAdminSettingsView.defaults();
    final scopes = _stringList(json['scopes'])
        .where((scope) => scope.trim().isNotEmpty)
        .toList();
    return TailscaleAdminSettingsView(
      enabled: _bool(json['enabled'], fallback: defaults.enabled),
      tailnet: _string(json['tailnet']),
      oauthClientID: _string(json['oauthClientID']),
      scopes: scopes.isEmpty ? defaults.scopes : scopes,
    );
  }

  final bool enabled;
  final String tailnet;
  final String oauthClientID;
  final List<String> scopes;

  TailscaleAdminSettingsView copyWith({
    bool? enabled,
    String? tailnet,
    String? oauthClientID,
    List<String>? scopes,
  }) {
    return TailscaleAdminSettingsView(
      enabled: enabled ?? this.enabled,
      tailnet: tailnet ?? this.tailnet,
      oauthClientID: oauthClientID ?? this.oauthClientID,
      scopes: scopes ?? this.scopes,
    );
  }

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'tailnet': tailnet,
        'oauthClientID': oauthClientID,
        'scopes': scopes,
      };
}

class SettingsSecretState {
  SettingsSecretState({required this.configured, required this.source});

  factory SettingsSecretState.fromJson(Map<String, dynamic> json) {
    return SettingsSecretState(
      configured: _bool(json['configured']),
      source: _string(json['source']),
    );
  }

  final bool configured;
  final String source;
}

class RuntimeSettingsValidationError {
  const RuntimeSettingsValidationError({
    required this.field,
    required this.message,
  });

  factory RuntimeSettingsValidationError.fromJson(Map<String, dynamic> json) {
    return RuntimeSettingsValidationError(
      field: _string(json['field']),
      message: _string(json['message']),
    );
  }

  final String field;
  final String message;

  String get displayText {
    final trimmedField = field.trim();
    final trimmedMessage = message.trim();
    if (trimmedField.isEmpty) {
      return trimmedMessage;
    }
    if (trimmedMessage.isEmpty) {
      return trimmedField;
    }
    return '$trimmedField: $trimmedMessage';
  }
}

class RuntimeSettingsValidationResult {
  const RuntimeSettingsValidationResult({
    required this.ok,
    required this.errors,
  });

  factory RuntimeSettingsValidationResult.fromJson(Map<String, dynamic> json) {
    return RuntimeSettingsValidationResult(
      ok: _bool(json['ok']),
      errors: _list(json['errors'])
          .map(
              (item) => RuntimeSettingsValidationError.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final bool ok;
  final List<RuntimeSettingsValidationError> errors;

  String get summary {
    if (errors.isEmpty) {
      return ok ? 'Settings JSON is valid.' : 'Settings JSON is invalid.';
    }
    return errors.map((error) => error.displayText).join('\n');
  }
}

class RuntimeSettings {
  RuntimeSettings({
    required this.permissionMode,
    WorkspaceSettingsEnvelope? workspace,
    this.restartRequired = false,
    this.parseError = '',
    this.settingsPath = '',
    this.rawJson = '',
    this.projectSettingsPath = '',
    this.projectRawJson = '',
    this.userSettingsPath = '',
    this.userRawJson = '',
    this.warnings = const [],
  }) : workspace = workspace ?? WorkspaceSettingsEnvelope.defaults();

  factory RuntimeSettings.fromJson(Map<String, dynamic> json) {
    final settingsPath = _string(json['settingsPath']);
    final rawJson = _string(json['rawJson']);
    return RuntimeSettings(
      permissionMode: normalizePermissionMode(
        _string(
          json['permissionMode'],
          fallback: tcPermissionModeDangerFullAccess,
        ),
      ),
      settingsPath: settingsPath,
      rawJson: rawJson,
      projectSettingsPath:
          _string(json['projectSettingsPath'], fallback: settingsPath),
      projectRawJson: _string(json['projectRawJson'], fallback: rawJson),
      userSettingsPath: _string(json['userSettingsPath']),
      userRawJson: _string(json['userRawJson']),
      workspace: WorkspaceSettingsEnvelope.fromJson(json),
      restartRequired: _bool(json['restartRequired']),
      parseError: _string(json['parseError']),
      warnings: _stringList(json['warnings']),
    );
  }

  final String permissionMode;
  final WorkspaceSettingsEnvelope workspace;
  final bool restartRequired;
  final String parseError;
  final String settingsPath;
  final String rawJson;
  final String projectSettingsPath;
  final String projectRawJson;
  final String userSettingsPath;
  final String userRawJson;
  final List<String> warnings;

  Map<String, dynamic> toJson() => {
        'permissionMode': normalizePermissionMode(permissionMode),
      };
}

const sessionPersistenceActionMigrateJSONLToSQLite = 'migrate-jsonl-to-sqlite';
const sessionPersistenceActionRestoreSQLiteToJSONL = 'restore-sqlite-to-jsonl';

class SessionPersistenceStatus {
  const SessionPersistenceStatus({
    required this.backend,
    required this.workspaceRoot,
    required this.sqlitePath,
    required this.postgresDsnEnv,
    required this.postgresConfigured,
    required this.activeSessions,
    required this.jsonlSessions,
    required this.sqliteSessions,
    required this.activeError,
    required this.jsonlError,
    required this.sqliteError,
  });

  factory SessionPersistenceStatus.fromJson(Map<String, dynamic> json) {
    return SessionPersistenceStatus(
      backend: _string(json['backend'], fallback: 'jsonl'),
      workspaceRoot: _string(json['workspaceRoot']),
      sqlitePath: _string(json['sqlitePath']),
      postgresDsnEnv: _string(json['postgresDsnEnv']),
      postgresConfigured: _bool(json['postgresConfigured']),
      activeSessions: _int(json['activeSessions']),
      jsonlSessions: _int(json['jsonlSessions']),
      sqliteSessions: _int(json['sqliteSessions']),
      activeError: _string(json['activeError']),
      jsonlError: _string(json['jsonlError']),
      sqliteError: _string(json['sqliteError']),
    );
  }

  final String backend;
  final String workspaceRoot;
  final String sqlitePath;
  final String postgresDsnEnv;
  final bool postgresConfigured;
  final int activeSessions;
  final int jsonlSessions;
  final int sqliteSessions;
  final String activeError;
  final String jsonlError;
  final String sqliteError;

  bool get hasError =>
      activeError.trim().isNotEmpty ||
      jsonlError.trim().isNotEmpty ||
      sqliteError.trim().isNotEmpty;
}

class SessionPersistenceActionResult {
  const SessionPersistenceActionResult({
    required this.kind,
    required this.action,
    required this.workspaceRoot,
    required this.from,
    required this.to,
    required this.sqlitePath,
    required this.imported,
    required this.skipped,
    required this.sources,
    required this.status,
  });

  factory SessionPersistenceActionResult.fromJson(Map<String, dynamic> json) {
    return SessionPersistenceActionResult(
      kind: _string(json['kind']),
      action: _string(json['action']),
      workspaceRoot: _string(json['workspaceRoot']),
      from: _string(json['from']),
      to: _string(json['to']),
      sqlitePath: _string(json['sqlitePath']),
      imported: _int(json['imported']),
      skipped: _int(json['skipped']),
      sources: _int(json['sources']),
      status: SessionPersistenceStatus.fromJson(_jsonMap(json['status'])),
    );
  }

  final String kind;
  final String action;
  final String workspaceRoot;
  final String from;
  final String to;
  final String sqlitePath;
  final int imported;
  final int skipped;
  final int sources;
  final SessionPersistenceStatus status;
}

class TailnetRuntimeStatus {
  TailnetRuntimeStatus({
    required this.enabled,
    required this.state,
    required this.hostname,
    required this.tailscaleIPv4,
    required this.tailscaleIPv6,
    required this.remoteUrl,
    required this.funnelUrl,
    required this.authUrl,
    required this.authMode,
    required this.tags,
    required this.serveRuntimeAPI,
    required this.serveMonitor,
    required this.allowFunnel,
    required this.lastError,
  });

  factory TailnetRuntimeStatus.fromJson(Map<String, dynamic> json) {
    return TailnetRuntimeStatus(
      enabled: _bool(json['enabled']),
      state: _string(json['state'], fallback: 'disabled'),
      hostname: _string(json['hostname']),
      tailscaleIPv4: _string(json['tailscaleIPv4']),
      tailscaleIPv6: _string(json['tailscaleIPv6']),
      remoteUrl: _string(json['remoteUrl']),
      funnelUrl: _string(json['funnelUrl']),
      authUrl: _string(json['authUrl']),
      authMode: _string(json['authMode']),
      tags: _stringList(json['tags']),
      serveRuntimeAPI: _bool(json['serveRuntimeAPI']),
      serveMonitor: _bool(json['serveMonitor']),
      allowFunnel: _bool(json['allowFunnel']),
      lastError: _string(json['lastError']),
    );
  }

  final bool enabled;
  final String state;
  final String hostname;
  final String tailscaleIPv4;
  final String tailscaleIPv6;
  final String remoteUrl;
  final String funnelUrl;
  final String authUrl;
  final String authMode;
  final List<String> tags;
  final bool serveRuntimeAPI;
  final bool serveMonitor;
  final bool allowFunnel;
  final String lastError;
}

class TailnetDevice {
  TailnetDevice({
    required this.id,
    required this.nodeId,
    required this.name,
    required this.hostname,
    required this.user,
    required this.addresses,
    required this.os,
    required this.clientVersion,
    required this.tags,
    required this.authorized,
    required this.keyExpiryDisabled,
    required this.expires,
    required this.lastSeen,
    required this.connectedToControl,
    required this.isEphemeral,
    required this.isExternal,
    required this.blocksIncomingConnections,
    required this.updateAvailable,
    required this.advertisedRoutes,
    required this.enabledRoutes,
  });

  factory TailnetDevice.fromJson(Map<String, dynamic> json) => TailnetDevice(
        id: _string(json['id']),
        nodeId: _string(json['nodeId']),
        name: _string(json['name']),
        hostname: _string(json['hostname']),
        user: _string(json['user']),
        addresses: _stringList(json['addresses']),
        os: _string(json['os']),
        clientVersion: _string(json['clientVersion']),
        tags: _stringList(json['tags']),
        authorized: _bool(json['authorized']),
        keyExpiryDisabled: _bool(json['keyExpiryDisabled']),
        expires: _string(json['expires']),
        lastSeen: _string(json['lastSeen']),
        connectedToControl: _bool(json['connectedToControl']),
        isEphemeral: _bool(json['isEphemeral']),
        isExternal: _bool(json['isExternal']),
        blocksIncomingConnections: _bool(json['blocksIncomingConnections']),
        updateAvailable: _bool(json['updateAvailable']),
        advertisedRoutes: _stringList(json['advertisedRoutes']),
        enabledRoutes: _stringList(json['enabledRoutes']),
      );

  final String id;
  final String nodeId;
  final String name;
  final String hostname;
  final String user;
  final List<String> addresses;
  final String os;
  final String clientVersion;
  final List<String> tags;
  final bool authorized;
  final bool keyExpiryDisabled;
  final String expires;
  final String lastSeen;
  final bool connectedToControl;
  final bool isEphemeral;
  final bool isExternal;
  final bool blocksIncomingConnections;
  final bool updateAvailable;
  final List<String> advertisedRoutes;
  final List<String> enabledRoutes;
}

class TailnetUser {
  TailnetUser({
    required this.id,
    required this.displayName,
    required this.loginName,
    required this.tailnetId,
    required this.created,
    required this.type,
    required this.role,
    required this.status,
    required this.deviceCount,
    required this.lastSeen,
    required this.currentlyConnected,
  });

  factory TailnetUser.fromJson(Map<String, dynamic> json) => TailnetUser(
        id: _string(json['id']),
        displayName: _string(json['displayName']),
        loginName: _string(json['loginName']),
        tailnetId: _string(json['tailnetId']),
        created: _string(json['created']),
        type: _string(json['type']),
        role: _string(json['role']),
        status: _string(json['status']),
        deviceCount: _int(json['deviceCount']),
        lastSeen: _string(json['lastSeen']),
        currentlyConnected: _bool(json['currentlyConnected']),
      );

  final String id;
  final String displayName;
  final String loginName;
  final String tailnetId;
  final String created;
  final String type;
  final String role;
  final String status;
  final int deviceCount;
  final String lastSeen;
  final bool currentlyConnected;
}

class TailnetKey {
  TailnetKey({
    required this.id,
    required this.keyType,
    required this.description,
    required this.created,
    required this.updated,
    required this.expires,
    required this.revoked,
    required this.invalid,
    required this.scopes,
    required this.tags,
    required this.userId,
    required this.audience,
    required this.issuer,
    required this.subject,
  });

  factory TailnetKey.fromJson(Map<String, dynamic> json) => TailnetKey(
        id: _string(json['id']),
        keyType: _string(json['keyType']),
        description: _string(json['description']),
        created: _string(json['created']),
        updated: _string(json['updated']),
        expires: _string(json['expires']),
        revoked: _string(json['revoked']),
        invalid: _bool(json['invalid']),
        scopes: _stringList(json['scopes']),
        tags: _stringList(json['tags']),
        userId: _string(json['userId']),
        audience: _string(json['audience']),
        issuer: _string(json['issuer']),
        subject: _string(json['subject']),
      );

  final String id;
  final String keyType;
  final String description;
  final String created;
  final String updated;
  final String expires;
  final String revoked;
  final bool invalid;
  final List<String> scopes;
  final List<String> tags;
  final String userId;
  final String audience;
  final String issuer;
  final String subject;
}

class TailnetPolicyPreview {
  TailnetPolicyPreview({
    required this.requiredTags,
    required this.declaredTags,
    required this.missingTags,
    required this.tagOwnershipChecks,
    required this.declaredGroups,
    required this.missingReferencedGroups,
    required this.accessChecks,
    required this.labelTagMappings,
    required this.proposedPatch,
    required this.devicesWithUnexpectedTags,
    required this.policyETag,
    required this.policyParseError,
  });

  factory TailnetPolicyPreview.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyPreview(
        requiredTags: _stringList(json['requiredTags']),
        declaredTags: _stringList(json['declaredTags']),
        missingTags: _stringList(json['missingTags']),
        tagOwnershipChecks: _list(json['tagOwnershipChecks'])
            .map((item) => TailnetPolicyTagOwnershipCheck.fromJson(
                  _jsonMap(item),
                ))
            .toList(),
        declaredGroups: _stringList(json['declaredGroups']),
        missingReferencedGroups: _stringList(json['missingReferencedGroups']),
        accessChecks: _list(json['accessChecks'])
            .map((item) => TailnetPolicyAccessCheck.fromJson(_jsonMap(item)))
            .toList(),
        labelTagMappings: _list(json['labelTagMappings'])
            .map((item) => TailnetPolicyLabelTagMapping.fromJson(
                  _jsonMap(item),
                ))
            .toList(),
        proposedPatch: TailnetPolicyPatchProposal.fromJsonOrNull(
          json['proposedPatch'],
        ),
        devicesWithUnexpectedTags: _list(json['devicesWithUnexpectedTags'])
            .map((item) => TailnetDeviceTagPreview.fromJson(_jsonMap(item)))
            .toList(),
        policyETag: _string(json['policyETag']),
        policyParseError: _string(json['policyParseError']),
      );

  final List<String> requiredTags;
  final List<String> declaredTags;
  final List<String> missingTags;
  final List<TailnetPolicyTagOwnershipCheck> tagOwnershipChecks;
  final List<String> declaredGroups;
  final List<String> missingReferencedGroups;
  final List<TailnetPolicyAccessCheck> accessChecks;
  final List<TailnetPolicyLabelTagMapping> labelTagMappings;
  final TailnetPolicyPatchProposal? proposedPatch;
  final List<TailnetDeviceTagPreview> devicesWithUnexpectedTags;
  final String policyETag;
  final String policyParseError;
}

class TailnetPolicyLabelTagMapping {
  TailnetPolicyLabelTagMapping({
    required this.labelKey,
    required this.labelValue,
    required this.tag,
    required this.declared,
    required this.assignable,
    required this.status,
    required this.description,
  });

  factory TailnetPolicyLabelTagMapping.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyLabelTagMapping(
        labelKey: _string(json['labelKey']),
        labelValue: _string(json['labelValue']),
        tag: _string(json['tag']),
        declared: _bool(json['declared']),
        assignable: _bool(json['assignable']),
        status: _string(json['status']),
        description: _string(json['description']),
      );

  final String labelKey;
  final String labelValue;
  final String tag;
  final bool declared;
  final bool assignable;
  final String status;
  final String description;
}

class TailnetPolicyTagOwnershipCheck {
  TailnetPolicyTagOwnershipCheck({
    required this.tag,
    required this.owners,
    required this.declared,
    required this.explicitlyAssignable,
    required this.selfOwned,
    required this.ownedByConfiguredTag,
    required this.exactMatchRequired,
    required this.status,
  });

  factory TailnetPolicyTagOwnershipCheck.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyTagOwnershipCheck(
        tag: _string(json['tag']),
        owners: _stringList(json['owners']),
        declared: _bool(json['declared']),
        explicitlyAssignable: _bool(json['explicitlyAssignable']),
        selfOwned: _bool(json['selfOwned']),
        ownedByConfiguredTag: _bool(json['ownedByConfiguredTag']),
        exactMatchRequired: _bool(json['exactMatchRequired']),
        status: _string(json['status']),
      );

  final String tag;
  final List<String> owners;
  final bool declared;
  final bool explicitlyAssignable;
  final bool selfOwned;
  final bool ownedByConfiguredTag;
  final bool exactMatchRequired;
  final String status;
}

class TailnetPolicyPatchProposal {
  TailnetPolicyPatchProposal({
    required this.hasChanges,
    required this.tagOwnerUpdates,
    required this.missingGroups,
    required this.accessRules,
    required this.hujsonSnippet,
    required this.notes,
  });

  factory TailnetPolicyPatchProposal.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyPatchProposal(
        hasChanges: _bool(json['hasChanges']),
        tagOwnerUpdates: _list(json['tagOwnerUpdates'])
            .map((item) => TailnetPolicyTagOwnerProposal.fromJson(
                  _jsonMap(item),
                ))
            .toList(),
        missingGroups: _stringList(json['missingGroups']),
        accessRules: _list(json['accessRules'])
            .map((item) => TailnetPolicyAclProposal.fromJson(_jsonMap(item)))
            .toList(),
        hujsonSnippet: _string(json['hujsonSnippet']),
        notes: _stringList(json['notes']),
      );

  static TailnetPolicyPatchProposal? fromJsonOrNull(Object? value) {
    if (value == null) {
      return null;
    }
    final proposal = TailnetPolicyPatchProposal.fromJson(_jsonMap(value));
    return proposal.hasChanges ? proposal : null;
  }

  final bool hasChanges;
  final List<TailnetPolicyTagOwnerProposal> tagOwnerUpdates;
  final List<String> missingGroups;
  final List<TailnetPolicyAclProposal> accessRules;
  final String hujsonSnippet;
  final List<String> notes;
}

class TailnetPolicyTagOwnerProposal {
  TailnetPolicyTagOwnerProposal({
    required this.tag,
    required this.owners,
  });

  factory TailnetPolicyTagOwnerProposal.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyTagOwnerProposal(
        tag: _string(json['tag']),
        owners: _stringList(json['owners']),
      );

  final String tag;
  final List<String> owners;
}

class TailnetPolicyAclProposal {
  TailnetPolicyAclProposal({
    required this.action,
    required this.source,
    required this.destination,
  });

  factory TailnetPolicyAclProposal.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyAclProposal(
        action: _string(json['action']),
        source: _stringList(json['src']),
        destination: _stringList(json['dst']),
      );

  final String action;
  final List<String> source;
  final List<String> destination;
}

class TailnetPolicyAccessCheck {
  TailnetPolicyAccessCheck({
    required this.name,
    required this.destinationTag,
    required this.port,
    required this.allowed,
    required this.matchedBy,
    required this.matchedSources,
  });

  factory TailnetPolicyAccessCheck.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyAccessCheck(
        name: _string(json['name']),
        destinationTag: _string(json['destinationTag']),
        port: _int(json['port']),
        allowed: _bool(json['allowed']),
        matchedBy: _string(json['matchedBy']),
        matchedSources: _stringList(json['matchedSources']),
      );

  final String name;
  final String destinationTag;
  final int port;
  final bool allowed;
  final String matchedBy;
  final List<String> matchedSources;
}

class TailnetDeviceTagPreview {
  TailnetDeviceTagPreview({
    required this.id,
    required this.nodeId,
    required this.name,
    required this.hostname,
    required this.tags,
    required this.unexpectedTags,
  });

  factory TailnetDeviceTagPreview.fromJson(Map<String, dynamic> json) =>
      TailnetDeviceTagPreview(
        id: _string(json['id']),
        nodeId: _string(json['nodeId']),
        name: _string(json['name']),
        hostname: _string(json['hostname']),
        tags: _stringList(json['tags']),
        unexpectedTags: _stringList(json['unexpectedTags']),
      );

  final String id;
  final String nodeId;
  final String name;
  final String hostname;
  final List<String> tags;
  final List<String> unexpectedTags;
}
