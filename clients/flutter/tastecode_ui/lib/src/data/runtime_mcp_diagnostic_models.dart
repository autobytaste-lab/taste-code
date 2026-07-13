// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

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
