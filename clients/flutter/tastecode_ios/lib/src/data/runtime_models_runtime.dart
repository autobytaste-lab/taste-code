part of '../../main.dart';

class RuntimeEvent {
  RuntimeEvent(this.data);

  factory RuntimeEvent.fromJson(Map<String, dynamic> json) =>
      RuntimeEvent(json);

  factory RuntimeEvent.fromSseFrame(String frame) {
    var eventName = '';
    final dataLines = <String>[];
    for (final rawLine in frame.split('\n')) {
      final line = rawLine.trimRight();
      if (line.startsWith('event:')) {
        eventName = line.substring('event:'.length).trim();
      } else if (line.startsWith('data:')) {
        dataLines.add(line.substring('data:'.length).trimLeft());
      }
    }
    if (dataLines.isEmpty) {
      return RuntimeEvent({'type': eventName});
    }
    try {
      final map = _jsonMap(jsonDecode(dataLines.join('\n')));
      if (_string(map['type']).isEmpty && eventName.isNotEmpty) {
        map['type'] = eventName;
      }
      return RuntimeEvent.fromJson(map);
    } catch (_) {
      return RuntimeEvent({'type': eventName, 'text': dataLines.join('\n')});
    }
  }

  final Map<String, dynamic> data;

  String get type => _string(data['type']);
  String get text => _string(data['text']);
  String get error => _string(data['error']);
  RuntimeTool? get tool => data['tool'] == null
      ? null
      : RuntimeTool.fromJson(_jsonMap(data['tool']));
  RuntimeAsk? get ask =>
      data['ask'] == null ? null : RuntimeAsk.fromJson(_jsonMap(data['ask']));
  RuntimeContext? get context => data['context'] == null
      ? null
      : RuntimeContext.fromJson(_jsonMap(data['context']));
  RuntimeTokenSpeed? get tokenSpeed => data['tokenSpeed'] == null
      ? null
      : RuntimeTokenSpeed.fromJson(_jsonMap(data['tokenSpeed']));
  RuntimeCompaction? get compaction => data['compaction'] == null
      ? null
      : RuntimeCompaction.fromJson(_jsonMap(data['compaction']));
  RuntimeWorkforce? get workforce => data['workforce'] == null
      ? null
      : RuntimeWorkforce.fromJson(_jsonMap(data['workforce']));
  RuntimeProvider? get provider => data['provider'] == null
      ? null
      : RuntimeProvider.fromJson(_jsonMap(data['provider']));
  RuntimeAutoByTastetatus? get AutoByTaste => data['AutoByTaste'] == null
      ? null
      : RuntimeAutoByTastetatus.fromJson(data['AutoByTaste']);
  RuntimeUIErrorSummary? get uiErrors => data['uiErrors'] == null
      ? null
      : RuntimeUIErrorSummary.fromJson(_jsonMap(data['uiErrors']));
  RightPanelCommand? get uiCommand {
    final raw = data['uiCommand'] ?? data['ui_command'];
    if (raw == null) {
      return null;
    }
    return RightPanelCommand.fromJson(_jsonMap(raw));
  }

  RuntimeSubmitResult? get result => data['result'] == null
      ? null
      : RuntimeSubmitResult.fromJson(_jsonMap(data['result']));
  TurnToolSummary? get turnSummary => parseTurnSummaryPayload(data);
}

class RuntimeUIErrorSummary {
  RuntimeUIErrorSummary({
    required this.count,
    required this.errors,
    required this.summary,
    required this.suggestedPrompt,
  });

  factory RuntimeUIErrorSummary.fromJson(Map<String, dynamic> json) {
    return RuntimeUIErrorSummary(
      count: _int(json['count']),
      errors: _list(json['errors'])
          .map((item) => RuntimeUIError.fromJson(_jsonMap(item)))
          .toList(),
      summary: _string(json['summary']),
      suggestedPrompt: _string(json['suggestedPrompt']),
    );
  }

  final int count;
  final List<RuntimeUIError> errors;
  final String summary;
  final String suggestedPrompt;
}

class RuntimeUIError {
  RuntimeUIError({
    required this.id,
    required this.kind,
    required this.message,
    required this.stack,
    required this.library,
    required this.context,
    required this.chatId,
    required this.route,
    required this.timestamp,
  });

  factory RuntimeUIError.fromJson(Map<String, dynamic> json) {
    return RuntimeUIError(
      id: _string(json['id']),
      kind: _string(json['kind']),
      message: _string(json['message']),
      stack: _string(json['stack']),
      library: _string(json['library']),
      context: _string(json['context']),
      chatId: _string(json['chatId']),
      route: _string(json['route']),
      timestamp: _string(json['timestamp']),
    );
  }

  final String id;
  final String kind;
  final String message;
  final String stack;
  final String library;
  final String context;
  final String chatId;
  final String route;
  final String timestamp;
}

class RuntimeTool {
  RuntimeTool({
    required this.id,
    required this.name,
    required this.input,
    required this.output,
    List<String>? imagePaths,
    List<String>? imageUrls,
    required this.isError,
    required this.running,
  })  : imagePaths = List<String>.unmodifiable(
          (imagePaths ?? const <String>[])
              .map((path) => path.trim())
              .where((path) => path.isNotEmpty),
        ),
        imageUrls = List<String>.unmodifiable(
          (imageUrls ?? const <String>[])
              .map((url) => url.trim())
              .where((url) => url.isNotEmpty),
        );

  factory RuntimeTool.fromJson(Map<String, dynamic> json) {
    return RuntimeTool(
      id: _string(json['id']),
      name: _string(json['name'], fallback: 'tool'),
      input: _string(json['input']),
      output: _string(json['output']),
      imagePaths: _stringList(json['imagePaths']).isNotEmpty
          ? _stringList(json['imagePaths'])
          : _stringList(json['image_paths']),
      imageUrls: _stringList(json['imageUrls']).isNotEmpty
          ? _stringList(json['imageUrls'])
          : _stringList(json['image_urls']),
      isError: _bool(json['isError']),
      running: _bool(json['running']),
    );
  }

  final String id;
  final String name;
  final String input;
  final String output;
  final List<String> imagePaths;
  final List<String> imageUrls;
  final bool isError;
  final bool running;

  String get key => id.isEmpty ? name : id;
  bool get hasImageAssets => imagePaths.isNotEmpty || imageUrls.isNotEmpty;

  String get displayName {
    final meta = summarizeToolInput(input);
    return meta.isEmpty ? name : '$name $meta';
  }

  String get shortOutput {
    final trimmed = output.trim().replaceAll(RegExp(r'\s+'), ' ');
    if (trimmed.isEmpty) {
      return '';
    }
    return trimmed.length > 42 ? '${trimmed.substring(0, 42)}...' : trimmed;
  }
}

RuntimeTool mergeRuntimeTool(RuntimeTool? previous, RuntimeTool incoming) {
  if (previous == null) {
    return incoming;
  }
  final incomingOutput = incoming.output.trim();
  final incomingStaleTimeout = isStaleToolTimeoutOutput(incoming.output);
  final previousStaleTimeout = isStaleToolTimeoutOutput(previous.output);
  var output = incomingOutput.isNotEmpty ? incoming.output : previous.output;
  var isError = incoming.isError;
  var running = incoming.running;
  if (incomingStaleTimeout &&
      !previousStaleTimeout &&
      previous.output.trim().isNotEmpty) {
    output = previous.output;
    isError = previous.isError;
    running = previous.running;
  } else if (!incoming.isError &&
      incomingOutput.isEmpty &&
      previousStaleTimeout) {
    output = '';
  }
  return RuntimeTool(
    id: incoming.id.isNotEmpty ? incoming.id : previous.id,
    name: incoming.name.isNotEmpty && incoming.name != 'tool'
        ? incoming.name
        : previous.name,
    input: incoming.input.trim().isNotEmpty ? incoming.input : previous.input,
    output: output,
    imagePaths: incoming.imagePaths.isNotEmpty
        ? incoming.imagePaths
        : previous.imagePaths,
    imageUrls:
        incoming.imageUrls.isNotEmpty ? incoming.imageUrls : previous.imageUrls,
    isError: isError,
    running: running,
  );
}

bool isStaleToolTimeoutOutput(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return false;
  }
  final parsed = _decodeToolMap(trimmed);
  if (parsed.isNotEmpty) {
    if (_bashOutputLooksFailedDespiteLegacyTimeout(parsed)) {
      return false;
    }
    final reason = _string(parsed['returnCodeInterpretation'],
            fallback: _string(parsed['return_code_interpretation']))
        .trim()
        .toLowerCase();
    return _bool(parsed['interrupted']) && _isLegacyTimeoutReason(reason);
  }
  if (_toolFailureEvidenceTextLooksLikeFailure(trimmed)) {
    return false;
  }
  final lower = trimmed.toLowerCase();
  if (lower.contains('command interrupted: timeout') ||
      lower.contains('command interrupted: idle_timeout') ||
      lower.contains('command exceeded timeout')) {
    return true;
  }
  return false;
}

class EmbeddedTerminalSession {
  EmbeddedTerminalSession({
    required this.id,
    required this.name,
    required this.cwd,
  })  : terminal = Terminal(
          maxLines: 10000,
          platform: currentTerminalTargetPlatform(),
        ),
        controller = TerminalController();

  final String id;
  final String name;
  final String cwd;
  final Terminal terminal;
  final TerminalController controller;

  io.WebSocket? _socket;
  StreamSubscription<dynamic>? _socketSubscription;
  bool running = false;
  bool _disposed = false;
  String title = '';

  Future<void> connect(
    TasteCodeApi api, {
    required ValueChanged<int> onExit,
  }) async {
    final socket = await io.WebSocket.connect(
      api.terminalWebSocketUri(id).toString(),
      headers: api.webSocketHeaders,
    );
    if (_disposed) {
      await socket.close();
      return;
    }
    _socket = socket;
    running = true;
    terminal.onTitleChange = (value) {
      title = value;
    };
    terminal.onOutput = (data) {
      _send({'type': 'input', 'data': data});
    };
    terminal.onResize = (width, height, pixelWidth, pixelHeight) {
      _send({'type': 'resize', 'cols': width, 'rows': height});
    };
    _socketSubscription = socket.listen(
      (message) {
        _handleMessage(message, onExit);
      },
      onError: (Object error) {
        if (_disposed) {
          return;
        }
        running = false;
        terminal.write('\r\n[terminal disconnected]\r\n');
        onExit(-1);
      },
      onDone: () {
        if (_disposed || !running) {
          return;
        }
        running = false;
        onExit(-1);
      },
    );
  }

  void _handleMessage(Object? message, ValueChanged<int> onExit) {
    final text = message is String
        ? message
        : message is List<int>
            ? utf8.decode(message)
            : '';
    if (text.isEmpty) {
      return;
    }
    final Map<String, dynamic> decoded;
    try {
      decoded = _jsonMap(jsonDecode(text));
    } catch (_) {
      return;
    }
    final type = _string(decoded['type']);
    switch (type) {
      case 'output':
        terminal.write(_string(decoded['data']));
        break;
      case 'exit':
        final code = _int(decoded['exitCode']);
        running = false;
        terminal.onOutput = null;
        terminal.write('\r\n[process exited with code $code]\r\n');
        onExit(code);
        break;
      case 'error':
        final error = _string(decoded['error'], fallback: 'terminal error');
        terminal.write('\r\n[$error]\r\n');
        break;
    }
  }

  void _send(Map<String, Object?> message) {
    final socket = _socket;
    if (socket == null || socket.readyState != io.WebSocket.open) {
      return;
    }
    socket.add(jsonEncode(message));
  }

  void clear() {
    terminal.buffer.clear();
    terminal.buffer.setCursor(0, 0);
  }

  void dispose() {
    _disposed = true;
    terminal.onOutput = null;
    terminal.onResize = null;
    unawaited(_socketSubscription?.cancel());
    unawaited(_socket?.close());
    running = false;
  }
}

TerminalTargetPlatform currentTerminalTargetPlatform() {
  if (io.Platform.isMacOS) {
    return TerminalTargetPlatform.macos;
  }
  if (io.Platform.isLinux) {
    return TerminalTargetPlatform.linux;
  }
  if (!kIsWeb && io.Platform.isWindows) {
    return TerminalTargetPlatform.windows;
  }
  return TerminalTargetPlatform.unknown;
}

class RuntimeTerminal {
  RuntimeTerminal({
    required this.id,
    required this.name,
    required this.cwd,
    required this.history,
  });

  factory RuntimeTerminal.fromJson(Map<String, dynamic> json) {
    return RuntimeTerminal(
      id: _string(json['id']),
      name: _string(json['name'], fallback: 'Terminal'),
      cwd: _string(json['cwd']),
      history: _list(json['history'])
          .map((item) => TerminalEvent.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final String id;
  final String name;
  final String cwd;
  final List<TerminalEvent> history;

  RuntimeTerminal withEvent(TerminalEvent event) {
    return RuntimeTerminal(
      id: id,
      name: name,
      cwd: cwd,
      history: [...history, event],
    );
  }

  RuntimeTerminal cleared() {
    return RuntimeTerminal(
      id: id,
      name: name,
      cwd: cwd,
      history: const [],
    );
  }
}

class TerminalEvent {
  TerminalEvent({
    required this.command,
    required this.output,
    required this.exitCode,
    required this.durationMs,
    required this.error,
  });

  factory TerminalEvent.fromJson(Map<String, dynamic> json) {
    return TerminalEvent(
      command: _string(json['command']),
      output: _string(json['output']),
      exitCode: _int(json['exitCode']),
      durationMs: _int(json['durationMs']),
      error: _string(json['error']),
    );
  }

  final String command;
  final String output;
  final int exitCode;
  final int durationMs;
  final String error;
}

class RuntimeLogSnapshot {
  RuntimeLogSnapshot({
    required this.sources,
    required this.lines,
    required this.error,
    required this.scope,
  });

  factory RuntimeLogSnapshot.fromJson(Map<String, dynamic> json) {
    return RuntimeLogSnapshot(
      sources: _list(json['sources'])
          .map((item) => RuntimeLogSource.fromJson(_jsonMap(item)))
          .toList(),
      lines: _list(json['lines'])
          .map((item) => RuntimeLogEntry.fromJson(_jsonMap(item)))
          .toList()
          .sortedByLatestTimestamp(),
      error: _string(json['error']),
      scope: RuntimeLogScope.fromJson(_jsonMap(json['scope'])),
    );
  }

  factory RuntimeLogSnapshot.endpointUnavailable() {
    return RuntimeLogSnapshot(
      sources: const [],
      lines: const [],
      error:
          'Developer log endpoint is not available in the running TasteCode backend.',
      scope: RuntimeLogScope.empty(),
    );
  }

  final List<RuntimeLogSource> sources;
  final List<RuntimeLogEntry> lines;
  final String error;
  final RuntimeLogScope scope;
}

class RuntimeLogScope {
  const RuntimeLogScope({
    required this.chatId,
    required this.sessionId,
    required this.workspace,
  });

  factory RuntimeLogScope.fromJson(Map<String, dynamic> json) {
    return RuntimeLogScope(
      chatId: _string(json['chatId']),
      sessionId: _string(json['sessionId']),
      workspace: _string(json['workspace']),
    );
  }

  factory RuntimeLogScope.empty() {
    return const RuntimeLogScope(chatId: '', sessionId: '', workspace: '');
  }

  final String chatId;
  final String sessionId;
  final String workspace;
}

class RuntimeLogSource {
  RuntimeLogSource({
    required this.kind,
    required this.path,
    required this.exists,
    required this.size,
    required this.modified,
    required this.error,
  });

  factory RuntimeLogSource.fromJson(Map<String, dynamic> json) {
    return RuntimeLogSource(
      kind: _string(json['kind'], fallback: 'log'),
      path: _string(json['path']),
      exists: _bool(json['exists']),
      size: _int(json['size']),
      modified: _string(json['modified']),
      error: _string(json['error']),
    );
  }

  final String kind;
  final String path;
  final bool exists;
  final int size;
  final String modified;
  final String error;
}

class RuntimeLogEntry {
  RuntimeLogEntry({
    required this.kind,
    required this.source,
    required this.timestamp,
    required this.level,
    required this.message,
    this.chatId = '',
    this.sessionId = '',
    this.error = '',
    this.fields = const {},
    required this.line,
  });

  factory RuntimeLogEntry.fromJson(Map<String, dynamic> json) {
    return RuntimeLogEntry(
      kind: _string(json['kind'], fallback: 'log'),
      source: _string(json['source']),
      timestamp: _string(json['timestamp']),
      level: _string(json['level']),
      message: _string(json['message']),
      chatId: _string(json['chatId']),
      sessionId: _string(json['sessionId']),
      error: _string(json['error']),
      fields: _stringMap(json['fields']),
      line: _string(json['line']),
    );
  }

  final String kind;
  final String source;
  final String timestamp;
  final String level;
  final String message;
  final String chatId;
  final String sessionId;
  final String error;
  final Map<String, String> fields;
  final String line;
}

extension RuntimeLogEntryListSorting on List<RuntimeLogEntry> {
  List<RuntimeLogEntry> sortedByLatestTimestamp() {
    final indexed = this.indexed.toList();
    indexed.sort((left, right) {
      final leftTime = _runtimeLogTimestampSortValue(left.$2.timestamp);
      final rightTime = _runtimeLogTimestampSortValue(right.$2.timestamp);
      final timeOrder = rightTime.compareTo(leftTime);
      if (timeOrder != 0) {
        return timeOrder;
      }
      return left.$1.compareTo(right.$1);
    });
    return indexed.map((item) => item.$2).toList();
  }
}

int _runtimeLogTimestampSortValue(String value) {
  final parsed = DateTime.tryParse(value);
  if (parsed == null) {
    return -1;
  }
  return parsed.toUtc().microsecondsSinceEpoch;
}

bool developerLogMatchesLevelFilter(
  RuntimeLogEntry entry,
  Set<String> levels,
) {
  if (levels.isEmpty) {
    return true;
  }
  final displayLevel = entry.level.trim().isEmpty ? entry.kind : entry.level;
  return levels.contains(normalizeDeveloperLogLevel(displayLevel));
}

String normalizeDeveloperLogLevel(String level) {
  final normalized = level.trim().toLowerCase();
  if (normalized.contains('error') || normalized == 'err') {
    return 'error';
  }
  if (normalized.contains('warn')) {
    return 'warning';
  }
  if (normalized.contains('info') || normalized.contains('infor')) {
    return 'info';
  }
  return normalized;
}

class RuntimeAsk {
  RuntimeAsk({
    required this.id,
    required this.question,
    required this.options,
    required this.multiple,
  });

  factory RuntimeAsk.fromJson(Map<String, dynamic> json) {
    return RuntimeAsk(
      id: _string(json['id']),
      question: _string(json['question']),
      options: _askOptionList(json),
      multiple: _bool(json['multiple']),
    );
  }

  final String id;
  final String question;
  final List<String> options;
  final bool multiple;
  bool answered = false;
  String answer = '';
  String? error;
}

class RuntimeContext {
  RuntimeContext({
    required int used,
    required this.max,
    int? rawUsed,
    bool overLimit = false,
  })  : rawUsed = rawUsed ?? used,
        used = displayContextUsed(used: used, max: max),
        overLimit = overLimit || (max > 0 && used > max);

  factory RuntimeContext.fromJson(Map<String, dynamic> json) {
    final used = _int(json['used']);
    final max = _int(json['max']);
    final rawUsed = _int(json['rawUsed']);
    return RuntimeContext(
      used: used,
      max: max,
      rawUsed: rawUsed > 0 ? rawUsed : null,
      overLimit: _bool(json['overLimit']),
    );
  }

  final int used;
  final int max;
  final int rawUsed;
  final bool overLimit;

  int get displayUsed => used;
}

class RuntimeTokenSpeed {
  RuntimeTokenSpeed({
    required this.outputTokens,
    required this.tokensPerSecond,
    required this.promptProcessingMs,
    required this.timeToFirstTokenMs,
    required this.decodeMs,
  });

  factory RuntimeTokenSpeed.fromJson(Map<String, dynamic> json) {
    return RuntimeTokenSpeed(
      outputTokens: _int(json['outputTokens']),
      tokensPerSecond: _double(json['tokensPerSecond']),
      promptProcessingMs: _int(json['promptProcessingMs']),
      timeToFirstTokenMs: _int(json['timeToFirstTokenMs']),
      decodeMs: _int(json['decodeMs']),
    );
  }

  final int outputTokens;
  final double tokensPerSecond;
  final int promptProcessingMs;
  final int timeToFirstTokenMs;
  final int decodeMs;
}

class RuntimeCompaction {
  RuntimeCompaction({required this.afterTokens});

  factory RuntimeCompaction.fromJson(Map<String, dynamic> json) {
    return RuntimeCompaction(afterTokens: _int(json['afterTokens']));
  }

  final int afterTokens;
}

class RuntimeProvider {
  RuntimeProvider({
    required this.model,
    required this.provider,
    required this.contextMax,
  });

  factory RuntimeProvider.fromJson(Map<String, dynamic> json) {
    return RuntimeProvider(
      model: _string(json['model']),
      provider: _string(json['provider']),
      contextMax: _int(json['contextMax']),
    );
  }

  final String model;
  final String provider;
  final int contextMax;
}

class RuntimeSubmitResult {
  RuntimeSubmitResult({
    required this.output,
    required this.tools,
    required this.context,
    required this.provider,
    required this.turnSummary,
  });

  factory RuntimeSubmitResult.fromJson(Map<String, dynamic> json) {
    return RuntimeSubmitResult(
      output: _string(json['output']),
      tools: _list(json['tools'])
          .map((item) => RuntimeTool.fromJson(_jsonMap(item)))
          .toList(),
      context: RuntimeContext.fromJson(_jsonMap(json['context'])),
      provider: json['provider'] == null
          ? null
          : RuntimeProvider.fromJson(_jsonMap(json['provider'])),
      turnSummary: parseTurnSummaryPayload(json),
    );
  }

  final String output;
  final List<RuntimeTool> tools;
  final RuntimeContext context;
  final RuntimeProvider? provider;
  final TurnToolSummary? turnSummary;
}

class RuntimeWorkforce {
  RuntimeWorkforce({
    required this.source,
    required this.teams,
    required this.agents,
  });

  factory RuntimeWorkforce.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkforce(
      source: _string(json['source']),
      teams: _list(json['teams'])
          .map((item) => RuntimeWorkforceTeam.fromJson(_jsonMap(item)))
          .where(
              (team) => team.teamId.trim().isNotEmpty || team.agents.isNotEmpty)
          .toList(),
      agents: _list(json['agents'])
          .map((item) => RuntimeWorkforceAgent.fromJson(_jsonMap(item)))
          .where((agent) => agent.agentId.trim().isNotEmpty)
          .toList(),
    );
  }

  final String source;
  final List<RuntimeWorkforceTeam> teams;
  final List<RuntimeWorkforceAgent> agents;

  int get totalAgents {
    final nested = teams.fold<int>(0, (total, team) => total + team.agentCount);
    return nested + agents.length;
  }

  int get failedAgents {
    final nested = teams.fold<int>(0, (total, team) {
      final failedLines = team.agents
          .where((agent) => normalizeWorkforceStatus(agent.status) == 'failed')
          .length;
      return total + math.max(team.summary.failed, failedLines);
    });
    final standalone = agents
        .where((agent) => normalizeWorkforceStatus(agent.status) == 'failed')
        .length;
    return nested + standalone;
  }

  bool get isEmpty => teams.isEmpty && agents.isEmpty;

  bool get hasActiveAgents {
    for (final team in teams) {
      if (isActiveWorkforceStatus(team.status)) {
        return true;
      }
      for (final agent in team.agents) {
        if (isActiveWorkforceStatus(agent.status)) {
          return true;
        }
      }
    }
    for (final agent in agents) {
      if (isActiveWorkforceStatus(agent.status)) {
        return true;
      }
    }
    return false;
  }

  RuntimeWorkforce filterToTracked(RuntimeWorkforce tracked) {
    final trackedTeamIds = <String>{};
    final trackedAgentIds = <String>{};
    for (final team in tracked.teams) {
      final teamId = team.teamId.trim();
      if (teamId.isNotEmpty) {
        trackedTeamIds.add(teamId);
      }
      for (final agent in team.agents) {
        final agentId = agent.agentId.trim();
        if (agentId.isNotEmpty) {
          trackedAgentIds.add(agentId);
        }
      }
    }
    for (final agent in tracked.agents) {
      final agentId = agent.agentId.trim();
      if (agentId.isNotEmpty) {
        trackedAgentIds.add(agentId);
      }
    }
    if (trackedTeamIds.isEmpty && trackedAgentIds.isEmpty) {
      return RuntimeWorkforce(
          source: source, teams: const [], agents: const []);
    }

    final includedAgentIds = <String>{};
    final filteredTeams = <RuntimeWorkforceTeam>[];
    for (final team in teams) {
      final teamId = team.teamId.trim();
      if (teamId.isNotEmpty && trackedTeamIds.contains(teamId)) {
        filteredTeams.add(team);
        for (final agent in team.agents) {
          final agentId = agent.agentId.trim();
          if (agentId.isNotEmpty) {
            includedAgentIds.add(agentId);
          }
        }
        continue;
      }
      final teamAgents = team.agents
          .where((agent) => trackedAgentIds.contains(agent.agentId.trim()))
          .toList(growable: false);
      if (teamAgents.isEmpty) {
        continue;
      }
      filteredTeams.add(team.copyWith(
        agentCount: teamAgents.length,
        summary: RuntimeWorkforceSummary.fromAgents(teamAgents),
        agents: teamAgents,
      ));
      for (final agent in teamAgents) {
        final agentId = agent.agentId.trim();
        if (agentId.isNotEmpty) {
          includedAgentIds.add(agentId);
        }
      }
    }

    final filteredAgents = agents.where((agent) {
      final agentId = agent.agentId.trim();
      return agentId.isNotEmpty &&
          trackedAgentIds.contains(agentId) &&
          !includedAgentIds.contains(agentId);
    }).toList(growable: false);

    return RuntimeWorkforce(
      source: source,
      teams: filteredTeams,
      agents: filteredAgents,
    );
  }
}

class RuntimeWorkforceTeam {
  RuntimeWorkforceTeam({
    required this.teamId,
    required this.name,
    required this.status,
    required this.taskCount,
    required this.agentCount,
    required this.summary,
    required this.agents,
  });

  factory RuntimeWorkforceTeam.fromJson(Map<String, dynamic> json) {
    final agentItems = <Object?>[
      ..._list(json['Agents']),
      ..._list(json['agents']),
    ];
    final agents = agentItems
        .map((item) => RuntimeWorkforceAgent.fromJson(_jsonMap(item)))
        .where((agent) => agent.agentId.trim().isNotEmpty)
        .toList();
    final agentCount = _int(
      json['AgentCount'] ?? json['agentCount'] ?? json['agent_count'],
      fallback: agents.length,
    );
    return RuntimeWorkforceTeam(
      teamId: _string(
          json['TeamID'] ?? json['teamId'] ?? json['team_id'] ?? json['id']),
      name: _string(json['Name'] ?? json['name']),
      status:
          normalizeWorkforceStatus(_string(json['Status'] ?? json['status'])),
      taskCount:
          _int(json['TaskCount'] ?? json['taskCount'] ?? json['task_count']),
      agentCount: agentCount <= 0 ? agents.length : agentCount,
      summary: RuntimeWorkforceSummary.fromJson(
          _jsonMap(json['Summary'] ?? json['summary'])),
      agents: agents,
    );
  }

  final String teamId;
  final String name;
  final String status;
  final int taskCount;
  final int agentCount;
  final RuntimeWorkforceSummary summary;
  final List<RuntimeWorkforceAgent> agents;

  RuntimeWorkforceTeam copyWith({
    String? teamId,
    String? name,
    String? status,
    int? taskCount,
    int? agentCount,
    RuntimeWorkforceSummary? summary,
    List<RuntimeWorkforceAgent>? agents,
  }) {
    return RuntimeWorkforceTeam(
      teamId: teamId ?? this.teamId,
      name: name ?? this.name,
      status: status ?? this.status,
      taskCount: taskCount ?? this.taskCount,
      agentCount: agentCount ?? this.agentCount,
      summary: summary ?? this.summary,
      agents: agents ?? this.agents,
    );
  }

  String get displayName {
    if (name.trim().isNotEmpty) {
      return name.trim();
    }
    if (teamId.trim().isNotEmpty) {
      return teamId.trim();
    }
    return 'team';
  }

  int get totalAgents => agentCount <= 0 ? agents.length : agentCount;
}

class RuntimeWorkforceSummary {
  RuntimeWorkforceSummary({
    required this.running,
    required this.completed,
    required this.failed,
    required this.unknown,
  });

  factory RuntimeWorkforceSummary.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkforceSummary(
      running: _int(json['Running'] ?? json['running']),
      completed: _int(json['Completed'] ?? json['completed']),
      failed: _int(json['Failed'] ?? json['failed']),
      unknown: _int(json['Unknown'] ?? json['unknown']),
    );
  }

  factory RuntimeWorkforceSummary.fromAgents(
      List<RuntimeWorkforceAgent> agents) {
    var running = 0;
    var completed = 0;
    var failed = 0;
    var unknown = 0;
    for (final agent in agents) {
      final status = normalizeWorkforceStatus(agent.status);
      if (agent.error.trim().isNotEmpty ||
          agent.blocker.trim().isNotEmpty ||
          status == 'failed' ||
          status == 'error') {
        failed++;
      } else if (isActiveWorkforceStatus(status)) {
        running++;
      } else if (status == 'completed' ||
          status == 'complete' ||
          status == 'done') {
        completed++;
      } else {
        unknown++;
      }
    }
    return RuntimeWorkforceSummary(
      running: running,
      completed: completed,
      failed: failed,
      unknown: unknown,
    );
  }

  final int running;
  final int completed;
  final int failed;
  final int unknown;
}

class RuntimeWorkforceAgent {
  RuntimeWorkforceAgent({
    required this.agentId,
    required this.name,
    required this.status,
    required this.activity,
    required this.responsibility,
    required this.model,
    required this.provider,
    required this.workspaceMode,
    required this.error,
    required this.blocker,
    required this.derivedState,
    required this.conversation,
  });

  factory RuntimeWorkforceAgent.fromJson(Map<String, dynamic> json) {
    final error = _string(json['Error'] ?? json['error']);
    final blocker = _workforceBlockerText(json['Blocker'] ??
        json['blocker'] ??
        json['CurrentBlocker'] ??
        json['currentBlocker'] ??
        json['current_blocker']);
    final rawStatus =
        normalizeWorkforceStatus(_string(json['Status'] ?? json['status']));
    return RuntimeWorkforceAgent(
      agentId: _string(
          json['AgentID'] ?? json['agentId'] ?? json['agent_id'] ?? json['id']),
      name: _string(json['Name'] ?? json['name']),
      status: error.trim().isNotEmpty || blocker.trim().isNotEmpty
          ? 'failed'
          : rawStatus,
      activity: _string(json['Activity'] ??
          json['activity'] ??
          json['currentActivity'] ??
          json['current_activity']),
      responsibility: _string(json['Responsibility'] ?? json['responsibility']),
      model: _string(json['Model'] ?? json['model']),
      provider: _string(json['Provider'] ?? json['provider']),
      workspaceMode: _string(json['WorkspaceMode'] ??
          json['workspaceMode'] ??
          json['workspace_mode']),
      error: error,
      blocker: blocker,
      derivedState: _string(json['DerivedState'] ??
          json['derivedState'] ??
          json['derived_state']),
      conversation: _list(json['Conversation'] ?? json['conversation'])
          .map((item) =>
              RuntimeWorkforceConversationLine.fromJson(_jsonMap(item)))
          .where((line) => line.text.trim().isNotEmpty)
          .toList(),
    );
  }

  final String agentId;
  final String name;
  final String status;
  final String activity;
  final String responsibility;
  final String model;
  final String provider;
  final String workspaceMode;
  final String error;
  final String blocker;
  final String derivedState;
  final List<RuntimeWorkforceConversationLine> conversation;

  String get displayName {
    for (final value in [name, responsibility, agentId]) {
      final trimmed = value.trim();
      if (trimmed.isNotEmpty) {
        return trimmed;
      }
    }
    return 'agent';
  }
}

String _workforceBlockerText(Object? value) {
  final map = _jsonMap(value);
  if (map.isNotEmpty) {
    final kind = _string(map['class'] ?? map['type'] ?? map['kind']);
    final message = _string(map['message'] ?? map['detail'] ?? map['reason']);
    if (kind.isNotEmpty && message.isNotEmpty) {
      return '$kind: $message';
    }
    if (message.isNotEmpty) {
      return message;
    }
    if (kind.isNotEmpty) {
      return kind;
    }
  }
  return _string(value);
}

class RuntimeWorkforceConversationLine {
  RuntimeWorkforceConversationLine({required this.role, required this.text});

  factory RuntimeWorkforceConversationLine.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkforceConversationLine(
      role: _string(json['Role'] ?? json['role'], fallback: 'message'),
      text: _string(json['Text'] ?? json['text']),
    );
  }

  final String role;
  final String text;
}

String normalizeWorkforceStatus(String status) {
  return status.trim().toLowerCase().replaceAll('-', '_');
}

bool isActiveWorkforceStatus(String status) {
  switch (normalizeWorkforceStatus(status)) {
    case 'created':
    case 'running':
    case 'working':
    case 'in_progress':
    case 'active':
    case 'queued':
    case 'pending':
    case 'waiting':
      return true;
    default:
      return false;
  }
}

String workforceBehaviorSnapshot(RuntimeWorkforce workforce) {
  final agents = <RuntimeWorkforceAgent>[
    for (final team in workforce.teams) ...team.agents,
    ...workforce.agents,
  ];
  if (agents.isEmpty) {
    return '';
  }
  final agent = agents.firstWhere(
    (agent) =>
        isActiveWorkforceStatus(agent.status) ||
        normalizeWorkforceStatus(agent.status) == 'failed',
    orElse: () => agents.first,
  );
  final detail = [
    agent.activity,
    if (agent.conversation.isNotEmpty) agent.conversation.last.text,
    agent.error,
    agent.blocker,
  ]
      .map((value) => value.trim().replaceAll(RegExp(r'\s+'), ' '))
      .where((value) => value.isNotEmpty)
      .firstOrNull;
  if (detail == null || detail.isEmpty) {
    return '';
  }
  final name = agent.displayName.trim();
  if (name.isEmpty) {
    return previewText(detail, max: 96);
  }
  return '${previewText(name, max: 28)}: ${previewText(detail, max: 96)}';
}

String summarizeToolInput(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  try {
    final decoded = jsonDecode(trimmed);
    if (decoded is Map) {
      for (final key in [
        'filePath',
        'file_path',
        'path',
        'absolute_path',
        'targetPath',
        'target_path',
        'file',
        'cmd',
        'command',
        'query',
        'url',
        'pattern'
      ]) {
        final value = decoded[key];
        if (value != null && value.toString().trim().isNotEmpty) {
          return value.toString();
        }
      }
    }
  } catch (_) {}
  final compact = trimmed.replaceAll(RegExp(r'\s+'), ' ');
  return compact.length > 96 ? '${compact.substring(0, 96)}...' : compact;
}

String projectNameFromPath(String path, {String fallback = 'Project'}) {
  final parts = path.trim().split(RegExp(r'[/\\]+')).where((p) => p.isNotEmpty);
  return parts.isEmpty ? fallback : parts.last;
}

String normalizeWorkspacePath(String path) {
  final trimmed = path.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  final normalized = trimmed.replaceAll(RegExp(r'[/\\]+$'), '');
  if (normalized.isEmpty && trimmed.startsWith('/')) {
    return '/';
  }
  return normalized;
}

Future<int> archiveLocalProjectChatHistoryFiles({
  required String workspacePath,
  String? chatId,
}) async {
  final workspace = normalizeWorkspacePath(workspacePath);
  if (workspace.isEmpty) {
    return 0;
  }
  final root = io.Directory(joinWorkspacePath(
    workspace,
    const ['.tastecode', 'sessions'],
  ));
  if (!await root.exists()) {
    return 0;
  }
  final archiveRoot = io.Directory(joinWorkspacePath(
    workspace,
    const ['.tastecode', 'archive', 'sessions'],
  ));
  final targetID = chatId?.trim() ?? '';
  var archived = 0;
  try {
    await for (final entity in root.list(recursive: true, followLinks: false)) {
      if (entity is! io.File || !entity.path.endsWith('.jsonl')) {
        continue;
      }
      final sessionID = chatSessionIDFromPath(entity.path);
      if (targetID.isNotEmpty && sessionID != targetID) {
        continue;
      }
      try {
        final target = await localArchiveTargetFile(
          source: entity,
          sessionsRoot: root,
          archiveRoot: archiveRoot,
        );
        await target.parent.create(recursive: true);
        await moveLocalFile(entity, target);
        archived++;
      } catch (_) {
        // Keep archiving other history files even if one entry cannot be moved.
      }
    }
  } on io.FileSystemException {
    // The desktop app may not have OS permission to enumerate a workspace-local
    // .tastecode/sessions directory (for example macOS sandbox/privacy denial).
    // Local archiving is only a compatibility fallback for older runtimes, so do
    // not surface PathAccessException to the chat UI.
    return archived;
  }
  return archived;
}

Future<io.File> localArchiveTargetFile({
  required io.File source,
  required io.Directory sessionsRoot,
  required io.Directory archiveRoot,
}) async {
  final root = normalizeWorkspacePath(sessionsRoot.path);
  final sourcePath = normalizeWorkspacePath(source.path);
  var relative = '${chatSessionIDFromPath(source.path)}.jsonl';
  final prefix = root.endsWith('/') ? root : '$root/';
  if (sourcePath.startsWith(prefix)) {
    relative = sourcePath.substring(prefix.length);
  }
  final segments = relative.split(RegExp(r'[/\\]+')).where((part) {
    return part.trim().isNotEmpty && part != '.' && part != '..';
  }).toList();
  var target = io.File(joinWorkspacePath(archiveRoot.path, segments));
  if (!await target.exists()) {
    return target;
  }
  final ext = RegExp(r'\.[^.]*$').firstMatch(target.path)?.group(0) ?? '';
  final stem = ext.isEmpty
      ? target.path
      : target.path.substring(0, target.path.length - ext.length);
  final stamp = DateTime.now().microsecondsSinceEpoch;
  var index = 0;
  while (true) {
    final suffix = index == 0 ? '$stamp' : '$stamp-$index';
    target = io.File('$stem-$suffix$ext');
    if (!await target.exists()) {
      return target;
    }
    index++;
  }
}

Future<void> moveLocalFile(io.File source, io.File target) async {
  try {
    await source.rename(target.path);
    return;
  } on io.FileSystemException {
    await source.copy(target.path);
    await source.delete();
  }
}

bool isArchiveFallbackError(Object error) {
  if (error is TasteCodeApiException) {
    return error.statusCode == 400 || error.statusCode == 405;
  }
  final text = error.toString().toLowerCase();
  return text.contains('http 400') ||
      text.contains('http 405') ||
      text.contains('method not allowed') ||
      text.contains('action must be');
}

bool isWorkspaceRegistryUnavailable(Object error) {
  if (error is TasteCodeApiException) {
    return error.statusCode == 404 || error.statusCode == 405;
  }
  final text = error.toString().toLowerCase();
  return text.contains('http 404') ||
      text.contains('http 405') ||
      text.contains('404 page not found') ||
      text.contains('method not allowed');
}

String chatSessionIDFromPath(String path) {
  final base = path.trim().split(RegExp(r'[/\\]+')).last;
  final ext = RegExp(r'\.[^.]*$').firstMatch(base)?.group(0) ?? '';
  return ext.isEmpty
      ? base.trim()
      : base.substring(0, base.length - ext.length);
}

String sanitizeTodoStoreSessionID(String sessionID) {
  final safe = sessionID.trim().replaceAll(RegExp(r'[^A-Za-z0-9_.-]'), '_');
  if (safe.isEmpty || safe == '.' || safe == '..') {
    return 'session';
  }
  return safe;
}

String joinWorkspacePath(String base, Iterable<String> parts) {
  var current = normalizeWorkspacePath(base);
  for (final raw in parts) {
    final part = raw.trim();
    if (part.isEmpty) {
      continue;
    }
    if (current.endsWith('/') || current.endsWith('\\')) {
      current = '$current$part';
    } else {
      current = '$current/$part';
    }
  }
  return current;
}

bool sameWorkspacePath(String left, String right) {
  final normalizedLeft = normalizeWorkspacePath(left);
  final normalizedRight = normalizeWorkspacePath(right);
  if (normalizedLeft.isEmpty || normalizedRight.isEmpty) {
    return false;
  }
  if (!kIsWeb && io.Platform.isWindows) {
    return normalizedLeft.toLowerCase() == normalizedRight.toLowerCase();
  }
  return normalizedLeft == normalizedRight;
}

const permissionModeOptions = <String>[
  _permissionModeReadOnly,
  _permissionModeWorkspaceWrite,
  _permissionModeDangerFullAccess,
];

String normalizePermissionMode(String value) {
  final normalized = value.trim().toLowerCase().replaceAll('_', '-');
  switch (normalized) {
    case 'readonly':
    case 'read-only':
    case 'read':
    case 'plan':
      return _permissionModeReadOnly;
    case 'workspace-write':
    case 'workspace':
    case 'acceptedits':
    case 'auto':
      return _permissionModeWorkspaceWrite;
    case 'danger-full-access':
    case 'full-access':
    case 'full':
    case 'dontask':
      return _permissionModeDangerFullAccess;
    default:
      return _permissionModeDangerFullAccess;
  }
}

String permissionModeLabel(String mode) {
  switch (normalizePermissionMode(mode)) {
    case _permissionModeReadOnly:
      return 'Read only';
    case _permissionModeWorkspaceWrite:
      return 'Workspace write';
    case _permissionModeDangerFullAccess:
      return 'Full access';
    default:
      return 'Full access';
  }
}

String permissionModeDescription(String mode) {
  switch (normalizePermissionMode(mode)) {
    case _permissionModeReadOnly:
      return 'Inspect files and ask before making changes.';
    case _permissionModeWorkspaceWrite:
      return 'Edit files inside the active workspace.';
    case _permissionModeDangerFullAccess:
      return 'Run unrestricted tools after macOS allows disk access.';
    default:
      return 'Run unrestricted tools after macOS allows disk access.';
  }
}

IconData permissionModeIcon(String mode) {
  switch (normalizePermissionMode(mode)) {
    case _permissionModeReadOnly:
      return Icons.visibility_outlined;
    case _permissionModeWorkspaceWrite:
      return Icons.edit_note_outlined;
    case _permissionModeDangerFullAccess:
      return Icons.security;
    default:
      return Icons.security;
  }
}

Color permissionModeColor(String mode) {
  switch (normalizePermissionMode(mode)) {
    case _permissionModeReadOnly:
      return _blue;
    case _permissionModeWorkspaceWrite:
      return _green;
    case _permissionModeDangerFullAccess:
      return _yellow;
    default:
      return _yellow;
  }
}

Map<String, dynamic> _jsonMap(Object? value) {
  if (value is Map<String, dynamic>) {
    return value;
  }
  if (value is Map) {
    return value.map((key, item) => MapEntry(key.toString(), item));
  }
  return <String, dynamic>{};
}

Map<String, String> _stringMap(Object? value) {
  final map = _jsonMap(value);
  return {
    for (final entry in map.entries)
      if (entry.value != null && entry.value.toString().trim().isNotEmpty)
        entry.key: entry.value.toString(),
  };
}

List<Object?> _list(Object? value) {
  if (value is List) {
    return value;
  }
  return const [];
}

List<String> _stringList(Object? value) {
  return _list(value).map((item) => item.toString()).toList();
}

List<String> _askOptionList(Map<String, dynamic> json) {
  final raw = _list(json['options']).isNotEmpty
      ? _list(json['options'])
      : _list(json['choices']);
  final options = <String>[];
  final seen = <String>{};
  for (final item in raw) {
    final option = _askOptionText(item);
    if (option.isEmpty || seen.contains(option)) {
      continue;
    }
    seen.add(option);
    options.add(option);
  }
  return options;
}

String _askOptionText(Object? value) {
  if (value is Map) {
    final map = _jsonMap(value);
    final label = _string(
      map['label'] ??
          map['title'] ??
          map['text'] ??
          map['value'] ??
          map['name'] ??
          map['id'],
    ).trim();
    final description = _string(
      map['description'] ?? map['summary'] ?? map['subtitle'],
    ).trim();
    if (label.isEmpty) {
      return description;
    }
    if (description.isEmpty || description == label) {
      return label;
    }
    return '$label - $description';
  }
  return _string(value).trim();
}

Color logLevelColor(String level) {
  final normalized = level.trim().toLowerCase();
  if (normalized.contains('error') || normalized == 'err') {
    return _red;
  }
  if (normalized.contains('warn')) {
    return _yellow;
  }
  if (normalized.contains('debug') || normalized.contains('trace')) {
    return _blue;
  }
  return _green;
}

bool isDeveloperLogsEndpointUnavailable(String error) {
  final normalized = error.toLowerCase();
  return normalized.contains('developer log endpoint') ||
      normalized.contains('http 404') ||
      normalized.contains('404 page not found');
}

String compactLogTimestamp(String value) {
  final parsed = DateTime.tryParse(value);
  if (parsed == null) {
    return value;
  }
  final local = parsed.toLocal();
  return '${local.hour.toString().padLeft(2, '0')}:'
      '${local.minute.toString().padLeft(2, '0')}:'
      '${local.second.toString().padLeft(2, '0')}';
}

String _string(Object? value, {String fallback = ''}) {
  if (value == null) {
    return fallback;
  }
  final text = value.toString();
  return text.isEmpty ? fallback : text;
}

int _int(Object? value, {int fallback = 0}) {
  if (value is int) {
    return value;
  }
  if (value is num) {
    return value.toInt();
  }
  return int.tryParse(value?.toString() ?? '') ?? fallback;
}

double _double(Object? value) {
  if (value is double) {
    return value;
  }
  if (value is num) {
    return value.toDouble();
  }
  return double.tryParse(value?.toString() ?? '') ?? 0;
}

bool _bool(Object? value, {bool fallback = false}) {
  if (value is bool) {
    return value;
  }
  if (value == null) {
    return fallback;
  }
  final text = value.toString().toLowerCase();
  if (text.isEmpty) {
    return fallback;
  }
  return text == 'true' || text == '1' || text == 'yes';
}
