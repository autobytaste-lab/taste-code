// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class RuntimeEvent {
  RuntimeEvent(this.data) : receivedAt = DateTime.now();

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
    final joinedData = dataLines.join('\n').trim();
    // OpenAI-compatible SSE streams (vLLM, OpenAI, etc.) send a terminal
    // [DONE] event after the last data frame. Skip it rather than creating
    // a spurious text event from failed JSON parsing.
    if (joinedData == '[DONE]') {
      return RuntimeEvent({'type': 'done'});
    }
    try {
      final map = _jsonMap(jsonDecode(joinedData));
      final normalizedOpenAIEvent = _normalizedOpenAICompatibleSseEvent(map);
      if (normalizedOpenAIEvent != null) {
        return RuntimeEvent.fromJson(normalizedOpenAIEvent);
      }
      if (_string(map['type']).isEmpty && eventName.isNotEmpty) {
        map['type'] = eventName;
      }
      return RuntimeEvent.fromJson(map);
    } catch (_) {
      return RuntimeEvent({'type': eventName, 'text': joinedData});
    }
  }

  final Map<String, dynamic> data;
  final DateTime receivedAt;

  DateTime get createdAt => _jsonCreatedAt(data) ?? receivedAt;

  int get seq => _int(data['seq']);
  String get type => _string(data['type']);
  String get turnId =>
      _string(data['turnId'] ?? data['turn_id'] ?? data['turnID']);
  String get workspaceId => _string(
        data['workspaceId'] ?? data['workspace_id'] ?? data['workspaceID'],
      );
  String get sessionId => _string(
        data['sessionId'] ?? data['session_id'] ?? data['sessionID'],
      );
  String get eventId =>
      _string(data['eventId'] ?? data['event_id'] ?? data['eventID']);
  String get view => _string(data['view']);
  int get viewVersion => _int(
        data['viewVersion'] ?? data['view_version'] ?? data['version'],
      );
  String get assistantMessageId => _string(
        data['assistantMessageId'] ??
            data['assistant_message_id'] ??
            data['assistantMessageID'],
      );
  String get derivedThroughEventId => _string(
        data['derivedThroughEventId'] ??
            data['derived_through_event_id'] ??
            data['derivedThroughEventID'],
      );
  String get text => _string(data['text']);
  String get reasoning => _string(data['reasoning'] ?? data['text']);
  String get status => _string(data['status']);
  String get error => _string(data['error']);
  String get finishReason => _string(
        data['finishReason'] ??
            data['finish_reason'] ??
            data['stopReason'] ??
            data['stop_reason'] ??
            data['reason'],
      );
  RuntimeTool? get tool {
    if (data['tool'] == null) {
      return null;
    }
    final parsed = RuntimeTool.fromJson(_jsonMap(data['tool']));
    return parsed.createdAt == null
        ? parsed.copyWith(createdAt: createdAt)
        : parsed;
  }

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
  RuntimeWorkforce? get workforce {
    if (data['workforce'] != null) {
      return RuntimeWorkforce.fromJson(_jsonMap(data['workforce']));
    }
    return _workforceFromMonitorEvent(data);
  }

  RuntimeProvider? get provider => data['provider'] == null
      ? null
      : RuntimeProvider.fromJson(_jsonMap(data['provider']));
  RuntimeAutoByTasteStatus? get autoByTaste => data['AutoByTaste'] == null
      ? null
      : RuntimeAutoByTasteStatus.fromJson(data['AutoByTaste']);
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

  String get chatId => _string(
        data['chatId'] ??
            data['chat_id'] ??
            data['chatID'] ??
            data['sessionGroupId'] ??
            data['session_group_id'] ??
            result?.chatId,
      );
  RuntimeSubmitResult? get result => data['result'] == null
      ? null
      : RuntimeSubmitResult.fromJson(_jsonMap(data['result']));
  TurnToolSummary? get turnSummary => parseTurnSummaryPayload(data);
}

Map<String, dynamic>? _normalizedOpenAICompatibleSseEvent(
  Map<String, dynamic> map,
) {
  // vLLM streams OpenAI-compatible chat-completion chunks directly when the
  // UI is pointed at the provider endpoint. Normalize those frames into the
  // runtime's small `text`/`done` event shape so the conversation renderer sees
  // assistant markdown instead of raw provider JSON.
  final object = _string(map['object']);
  final choices = _list(map['choices']);
  final looksLikeChatCompletionChunk = choices.isNotEmpty &&
      (object.contains('chat.completion') ||
          choices.any((choice) {
            final choiceMap = _jsonMap(choice);
            return choiceMap.containsKey('delta') ||
                choiceMap.containsKey('message') ||
                choiceMap.containsKey('text');
          }));
  if (!looksLikeChatCompletionChunk) {
    return null;
  }

  final textBuffer = StringBuffer();
  final reasoningBuffer = StringBuffer();
  var finishReason = '';
  for (final choice in choices) {
    final choiceMap = _jsonMap(choice);
    finishReason = firstNonEmpty([
      finishReason,
      _string(choiceMap['finish_reason'] ?? choiceMap['finishReason']),
    ]);
    final delta = _jsonMap(choiceMap['delta']);
    final message = _jsonMap(choiceMap['message']);
    reasoningBuffer.write(firstNonEmpty([
      _openAIContentText(delta['reasoning_content']),
      _openAIContentText(delta['reasoningContent']),
      _openAIContentText(delta['reasoning']),
      _openAIContentText(delta['thinking']),
      _openAIContentText(message['reasoning_content']),
      _openAIContentText(message['reasoningContent']),
      _openAIContentText(message['reasoning']),
      _openAIContentText(message['thinking']),
      _openAIContentText(choiceMap['reasoning_content']),
      _openAIContentText(choiceMap['reasoningContent']),
      _openAIContentText(choiceMap['reasoning']),
      _openAIContentText(choiceMap['thinking']),
    ]));
    textBuffer.write(firstNonEmpty([
      _openAIContentText(delta['content']),
      _openAIContentText(message['content']),
      _openAIContentText(choiceMap['text']),
    ]));
  }

  final text = textBuffer.toString();
  if (text.isNotEmpty) {
    return {
      'type': 'text',
      'text': text,
      if (finishReason.isNotEmpty) 'finishReason': finishReason,
    };
  }
  final reasoning = reasoningBuffer.toString();
  if (reasoning.isNotEmpty) {
    return {
      'type': 'reasoning',
      'text': reasoning,
      'reasoning': reasoning,
      if (finishReason.isNotEmpty) 'finishReason': finishReason,
    };
  }
  if (finishReason.isNotEmpty) {
    return {
      'type': 'done',
      'finishReason': finishReason,
    };
  }
  return {'type': 'noop'};
}

String _openAIContentText(dynamic content) {
  if (content is String) {
    return content;
  }
  if (content is List) {
    final buffer = StringBuffer();
    for (final part in content) {
      if (part is String) {
        buffer.write(part);
        continue;
      }
      final partMap = _jsonMap(part);
      buffer.write(firstNonEmpty([
        _string(partMap['text']),
        _string(partMap['content']),
      ]));
    }
    return buffer.toString();
  }
  return _string(content);
}

RuntimeWorkforce? _workforceFromMonitorEvent(Map<String, dynamic> data) {
  final type = _string(data['type']).trim();
  if (!type.startsWith('team.') && !type.startsWith('agent.')) {
    return null;
  }
  final teamId = _string(data['team_id'] ?? data['teamId']).trim();
  final agentId = _string(data['agent_id'] ?? data['agentId']).trim();
  if (teamId.isEmpty && agentId.isEmpty) {
    return null;
  }
  final payload = _jsonMap(data['payload']);
  final status = firstNonEmpty([
    _string(payload['status']),
    _statusForMonitorType(type),
    type.startsWith('team.') ? 'running' : 'running',
  ]);
  final activity = firstNonEmpty([
    _string(payload['activity']),
    _string(payload['current_activity']),
    _string(payload['currentActivity']),
    _string(payload['message']),
    _string(payload['summary']),
    _string(payload['tool_name']),
    _string(payload['toolName']),
    type,
  ]);
  if (type.startsWith('team.')) {
    final resultSummary = firstNonEmpty([
      _string(payload['result_summary']),
      _string(payload['resultSummary']),
      if (isCompletedWorkforceStatus(status)) _string(payload['summary']),
      if (isCompletedWorkforceStatus(status)) _string(payload['message']),
      _string(payload['user_report']),
      _string(payload['userReport']),
    ]);
    return RuntimeWorkforce.fromJson({
      'source': 'team-monitor',
      'teams': [
        {
          'team_id': teamId,
          'name': _string(payload['name']),
          'status': status,
          'orchestration': {
            'status': isActiveWorkforceStatus(status) ? 'waiting' : status,
            'activity': activity,
            'summary': resultSummary,
            'error': _string(payload['error']),
          },
        },
      ],
    });
  }
  final laneData = <String, dynamic>{
    ...payload,
    if (teamId.isNotEmpty) 'team_id': teamId,
    if (agentId.isNotEmpty) 'agent_id': agentId,
    'monitor_event_type': type,
  };
  return RuntimeWorkforce.fromJson({
    'source': 'team-monitor',
    'agents': [
      {
        'agent_id': agentId,
        'team_id': teamId,
        'name': _string(payload['name']),
        'status': status,
        'activity': activity,
        'responsibility': _string(payload['responsibility']),
        'model': _string(payload['model']),
        'provider': _string(payload['provider']),
        'workspace_mode':
            _string(payload['workspace_mode'] ?? payload['workspaceMode']),
        'error': _string(payload['error']),
        'blocker': payload['blocker'],
        'derived_state':
            _string(payload['derived_state'] ?? payload['derivedState']),
        'result_summary':
            _string(payload['result_summary'] ?? payload['resultSummary']),
        'result_detail':
            _string(payload['result_detail'] ?? payload['resultDetail']),
        'lane_events': [
          {
            'name': type,
            'at': _string(data['timestamp']),
            'detail': activity,
            'data': laneData,
          },
        ],
      },
    ],
  });
}

String _statusForMonitorType(String type) {
  switch (type.trim()) {
    case 'team.completed':
    case 'agent.completed':
      return 'completed';
    case 'team.failed':
    case 'agent.failed':
      return 'failed';
    case 'team.cancelled':
      return 'cancelled';
    case 'team.created':
    case 'agent.created':
      return 'created';
    case 'team.started':
    case 'agent.started':
    case 'team.status_changed':
    case 'agent.status_changed':
    case 'agent.activity_changed':
    case 'agent.tool_started':
    case 'agent.tool_finished':
    case 'agent.message':
    case 'agent.retrying':
      return 'running';
    default:
      return '';
  }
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

ToolDisplayMetadata? _runtimeToolDisplayMetadata(Map<String, dynamic> json) {
  final direct = _jsonMap(json['display']);
  if (direct.isNotEmpty) {
    return ToolDisplayMetadata.fromJson(direct);
  }
  final output = _string(json['output']).trim();
  if (output.isEmpty) {
    return null;
  }
  try {
    final decoded = jsonDecode(output);
    final outputMap = _jsonMap(decoded);
    final display = _jsonMap(outputMap['display']);
    return display.isEmpty ? null : ToolDisplayMetadata.fromJson(display);
  } catch (_) {
    return null;
  }
}

PluginToolProvenance _runtimeToolProvenance(Map<String, dynamic> json) {
  final plugin = _jsonMap(json['plugin']);
  final mcp = _jsonMap(json['mcp']);
  final nestedTool = _jsonMap(json['tool']);
  return PluginToolProvenance(
    pluginId: firstNonEmpty([
      _string(json['pluginId'] ?? json['plugin_id']),
      _string(plugin['id'] ?? plugin['pluginId'] ?? plugin['plugin_id']),
    ]),
    serverName: firstNonEmpty([
      _string(json['serverName'] ?? json['server_name']),
      _string(json['mcpServer'] ?? json['mcp_server']),
      _string(mcp['serverName'] ?? mcp['server_name'] ?? mcp['server']),
    ]),
    toolName: firstNonEmpty([
      _string(json['toolName'] ?? json['tool_name']),
      _string(nestedTool['name'] ??
          nestedTool['toolName'] ??
          nestedTool['tool_name']),
      _string(json['name']),
    ]),
    turnId: _string(json['turnId'] ?? json['turn_id']),
  );
}

class RuntimeTool {
  RuntimeTool({
    required this.id,
    required this.name,
    required this.input,
    required this.output,
    List<String>? imagePaths,
    List<String>? imageUrls,
    this.displayMetadata,
    PluginToolProvenance? provenance,
    this.createdAt,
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
        ),
        provenance = provenance ?? PluginToolProvenance.empty;

  factory RuntimeTool.fromJson(Map<String, dynamic> json) {
    return RuntimeTool(
      id: _string(json['id']),
      name: _runtimeToolName(json),
      input: _runtimeToolInput(json),
      output: _string(json['output']),
      imagePaths: _stringList(json['imagePaths']).isNotEmpty
          ? _stringList(json['imagePaths'])
          : _stringList(json['image_paths']),
      imageUrls: _stringList(json['imageUrls']).isNotEmpty
          ? _stringList(json['imageUrls'])
          : _stringList(json['image_urls']),
      displayMetadata: _runtimeToolDisplayMetadata(json),
      provenance: _runtimeToolProvenance(json),
      createdAt: _jsonCreatedAt(json),
      isError: _bool(json['isError'] ?? json['is_error']),
      running: _bool(json['running']),
    );
  }

  final String id;
  final String name;
  final String input;
  final String output;
  final List<String> imagePaths;
  final List<String> imageUrls;
  final ToolDisplayMetadata? displayMetadata;
  final PluginToolProvenance provenance;
  final DateTime? createdAt;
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

  RuntimeTool copyWith({
    String? id,
    String? name,
    String? input,
    String? output,
    List<String>? imagePaths,
    List<String>? imageUrls,
    ToolDisplayMetadata? displayMetadata,
    PluginToolProvenance? provenance,
    DateTime? createdAt,
    bool? isError,
    bool? running,
  }) {
    return RuntimeTool(
      id: id ?? this.id,
      name: name ?? this.name,
      input: input ?? this.input,
      output: output ?? this.output,
      imagePaths: imagePaths ?? this.imagePaths,
      imageUrls: imageUrls ?? this.imageUrls,
      displayMetadata: displayMetadata ?? this.displayMetadata,
      provenance: provenance ?? this.provenance,
      createdAt: createdAt ?? this.createdAt,
      isError: isError ?? this.isError,
      running: running ?? this.running,
    );
  }

  RuntimeTool summaryOnly() {
    return RuntimeTool(
      id: id,
      name: name,
      input: '',
      output: '',
      displayMetadata: displayMetadata,
      provenance: provenance,
      createdAt: createdAt,
      isError: isError,
      running: running,
    );
  }
}

String _runtimeToolName(Map<String, dynamic> json) {
  final function = _jsonMap(json['function']);
  return firstNonEmpty([
    _string(json['name']),
    _string(json['toolName'] ?? json['tool_name']),
    _string(function['name']),
    'tool',
  ]);
}

String _runtimeToolInput(Map<String, dynamic> json) {
  final direct = firstNonEmpty([
    _toolInputValue(json['input']),
    _toolInputValue(json['arguments']),
    _toolInputValue(json['args']),
    _toolInputValue(json['parameters']),
    _toolInputValue(json['params']),
  ]);
  if (direct.trim().isNotEmpty) {
    return direct;
  }
  final function = _jsonMap(json['function']);
  final nested = firstNonEmpty([
    _toolInputValue(function['arguments']),
    _toolInputValue(function['args']),
    _toolInputValue(function['parameters']),
    _toolInputValue(function['params']),
  ]);
  if (nested.trim().isNotEmpty) {
    return nested;
  }
  return '';
}

String _toolInputValue(Object? value) {
  if (value == null) {
    return '';
  }
  if (value is String) {
    return value;
  }
  if (value is Map || value is List) {
    try {
      return jsonEncode(value);
    } catch (_) {
      return value.toString();
    }
  }
  return _string(value);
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
  if (!incoming.running) {
    running = false;
  }
  if (incomingStaleTimeout &&
      !previousStaleTimeout &&
      previous.output.trim().isNotEmpty) {
    output = previous.output;
    isError = previous.isError;
    // Preserve the prior successful output/error classification, but never let
    // a stale timeout placeholder keep a tool in the running state after the
    // backend has sent a completed update. vLLM-compatible providers can emit a
    // late timeout-flavoured fallback payload after the real result is already
    // displayed; carrying previous.running through that merge leaves the chip
    // visually done while the conversation still thinks work is active.
    running = incoming.running;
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
    displayMetadata: incoming.displayMetadata ?? previous.displayMetadata,
    provenance: PluginToolProvenance(
      pluginId: incoming.provenance.pluginId.trim().isNotEmpty
          ? incoming.provenance.pluginId
          : previous.provenance.pluginId,
      serverName: incoming.provenance.serverName.trim().isNotEmpty
          ? incoming.provenance.serverName
          : previous.provenance.serverName,
      toolName: incoming.provenance.toolName.trim().isNotEmpty
          ? incoming.provenance.toolName
          : previous.provenance.toolName,
      turnId: incoming.provenance.turnId.trim().isNotEmpty
          ? incoming.provenance.turnId
          : previous.provenance.turnId,
    ),
    createdAt: incoming.createdAt ?? previous.createdAt,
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
  RuntimeCompaction({
    this.reason = '',
    this.taskKind = '',
    this.backupId = '',
    this.removedMessageCount = 0,
    this.beforeTokens = 0,
    required this.afterTokens,
  });

  factory RuntimeCompaction.fromJson(Map<String, dynamic> json) {
    return RuntimeCompaction(
      reason: _string(json['reason']),
      taskKind: _string(json['taskKind'] ?? json['task_kind']),
      backupId: _string(json['backupId'] ?? json['backup_id']),
      removedMessageCount:
          _int(json['removedMessageCount'] ?? json['removed_message_count']),
      beforeTokens: _int(json['beforeTokens'] ?? json['before_tokens']),
      afterTokens: _int(json['afterTokens'] ?? json['after_tokens']),
    );
  }

  final String reason;
  final String taskKind;
  final String backupId;
  final int removedMessageCount;
  final int beforeTokens;
  final int afterTokens;
}

class RuntimeProvider {
  RuntimeProvider({
    required this.model,
    required this.provider,
    required this.contextMax,
    this.toolCallParser = '',
  });

  factory RuntimeProvider.fromJson(Map<String, dynamic> json) {
    return RuntimeProvider(
      model: _string(json['model']),
      provider: _string(json['provider']),
      contextMax: _int(json['contextMax']),
      toolCallParser: _string(json['toolCallParser']),
    );
  }

  final String model;
  final String provider;
  final int contextMax;
  final String toolCallParser;
}

class RuntimeSubmitResult {
  RuntimeSubmitResult({
    required this.chatId,
    required this.output,
    required this.tools,
    required this.context,
    required this.provider,
    required this.turnSummary,
  });

  factory RuntimeSubmitResult.fromJson(Map<String, dynamic> json) {
    return RuntimeSubmitResult(
      chatId: _string(
        json['chatId'] ??
            json['chat_id'] ??
            json['chatID'] ??
            json['sessionGroupId'] ??
            json['session_group_id'],
      ),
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

  final String chatId;
  final String output;
  final List<RuntimeTool> tools;
  final RuntimeContext context;
  final RuntimeProvider? provider;
  final TurnToolSummary? turnSummary;
}
