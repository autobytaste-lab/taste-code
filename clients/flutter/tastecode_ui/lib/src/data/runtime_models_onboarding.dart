// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class RuntimeOnboardingStatus {
  const RuntimeOnboardingStatus(
      {required this.ready,
      required this.runtime,
      required this.provider,
      required this.plugins,
      required this.mcp,
      required this.workspace,
      required this.diagnostics,
      required this.recommendedStep});
  factory RuntimeOnboardingStatus.fromJson(Map<String, dynamic> json) =>
      RuntimeOnboardingStatus(
        ready: _bool(json['ready']),
        runtime:
            RuntimeOnboardingRuntimeStatus.fromJson(_jsonMap(json['runtime'])),
        provider: RuntimeOnboardingProviderStatus.fromJson(
            _jsonMap(json['provider'])),
        plugins: RuntimeOnboardingIntegrationStatus.fromJson(
            _jsonMap(json['plugins'])),
        mcp: RuntimeOnboardingIntegrationStatus.fromJson(_jsonMap(json['mcp'])),
        workspace: RuntimeOnboardingWorkspaceStatus.fromJson(
            _jsonMap(json['workspace'])),
        diagnostics: _list(json['diagnostics'])
            .map((item) => RuntimeOnboardingDiagnostic.fromJson(_jsonMap(item)))
            .toList(growable: false),
        recommendedStep: RuntimeOnboardingRecommendedStep.fromJson(
            _jsonMap(json['recommendedStep'])),
      );
  final bool ready;
  final RuntimeOnboardingRuntimeStatus runtime;
  final RuntimeOnboardingProviderStatus provider;
  final RuntimeOnboardingIntegrationStatus plugins;
  final RuntimeOnboardingIntegrationStatus mcp;
  final RuntimeOnboardingWorkspaceStatus workspace;
  final List<RuntimeOnboardingDiagnostic> diagnostics;
  final RuntimeOnboardingRecommendedStep recommendedStep;
}

class RuntimeOnboardingRuntimeStatus {
  const RuntimeOnboardingRuntimeStatus(
      {required this.ready,
      required this.status,
      required this.version,
      required this.sessionId,
      required this.cwd,
      required this.permissionMode,
      required this.sessionBackend,
      required this.sessionUri,
      required this.autosavePath,
      required this.contextUsed,
      required this.contextMax});
  factory RuntimeOnboardingRuntimeStatus.fromJson(Map<String, dynamic> json) =>
      RuntimeOnboardingRuntimeStatus(
          ready: _bool(json['ready']),
          status:
              _firstOnboardingNonEmpty([_string(json['status']), 'unknown']),
          version: _string(json['version']),
          sessionId: _string(json['sessionId']),
          cwd: _string(json['cwd']),
          permissionMode: _string(json['permissionMode']),
          sessionBackend: _string(json['sessionBackend']),
          sessionUri: _string(json['sessionUri']),
          autosavePath: _string(json['autosavePath']),
          contextUsed: _int(json['contextUsed']),
          contextMax: _int(json['contextMax']));
  final bool ready;
  final String status;
  final String version;
  final String sessionId;
  final String cwd;
  final String permissionMode;
  final String sessionBackend;
  final String sessionUri;
  final String autosavePath;
  final int contextUsed;
  final int contextMax;
}

class RuntimeOnboardingProviderStatus {
  const RuntimeOnboardingProviderStatus(
      {required this.ready,
      required this.status,
      required this.provider,
      required this.providerId,
      required this.providerLabel,
      required this.model,
      required this.modelProfileId,
      required this.baseUrl,
      required this.auth,
      required this.health,
      required this.error});
  factory RuntimeOnboardingProviderStatus.fromJson(Map<String, dynamic> json) =>
      RuntimeOnboardingProviderStatus(
          ready: _bool(json['ready']),
          status: _firstOnboardingNonEmpty(
              [_string(json['status']), 'missing_configuration']),
          provider: _string(json['provider']),
          providerId: _string(json['providerId']),
          providerLabel: _string(json['providerLabel']),
          model: _string(json['model']),
          modelProfileId: _string(json['modelProfileId']),
          baseUrl: _string(json['baseUrl']),
          auth: _string(json['auth']),
          health: _string(json['health']),
          error: _string(json['error']));
  final bool ready;
  final String status;
  final String provider;
  final String providerId;
  final String providerLabel;
  final String model;
  final String modelProfileId;
  final String baseUrl;
  final String auth;
  final String health;
  final String error;
}

class RuntimeOnboardingIntegrationStatus {
  const RuntimeOnboardingIntegrationStatus(
      {required this.ready,
      required this.status,
      required this.total,
      required this.readyCount,
      required this.needsAction,
      required this.failed,
      required this.disabled});
  factory RuntimeOnboardingIntegrationStatus.fromJson(
          Map<String, dynamic> json) =>
      RuntimeOnboardingIntegrationStatus(
          ready: _bool(json['ready']),
          status: _firstOnboardingNonEmpty(
              [_string(json['status']), 'not_configured']),
          total: _int(json['total']),
          readyCount: _int(json['readyCount']),
          needsAction: _int(json['needsAction']),
          failed: _int(json['failed']),
          disabled: _int(json['disabled']));
  final bool ready;
  final String status;
  final int total;
  final int readyCount;
  final int needsAction;
  final int failed;
  final int disabled;
}

class RuntimeOnboardingWorkspaceStatus {
  const RuntimeOnboardingWorkspaceStatus(
      {required this.ready,
      required this.status,
      required this.cwd,
      required this.sessionId,
      required this.sessionBackend,
      required this.sessionUri});
  factory RuntimeOnboardingWorkspaceStatus.fromJson(
          Map<String, dynamic> json) =>
      RuntimeOnboardingWorkspaceStatus(
          ready: _bool(json['ready']),
          status: _firstOnboardingNonEmpty(
              [_string(json['status']), 'missing_workspace']),
          cwd: _string(json['cwd']),
          sessionId: _string(json['sessionId']),
          sessionBackend: _string(json['sessionBackend']),
          sessionUri: _string(json['sessionUri']));
  final bool ready;
  final String status;
  final String cwd;
  final String sessionId;
  final String sessionBackend;
  final String sessionUri;
}

class RuntimeOnboardingDiagnostic {
  const RuntimeOnboardingDiagnostic(
      {required this.category,
      required this.code,
      required this.severity,
      required this.summary,
      required this.action,
      required this.details});
  factory RuntimeOnboardingDiagnostic.fromJson(Map<String, dynamic> json) =>
      RuntimeOnboardingDiagnostic(
          category: _string(json['category']),
          code: _string(json['code']),
          severity: _string(json['severity']),
          summary: _string(json['summary']),
          action: _string(json['action']),
          details: _string(json['details']));
  final String category;
  final String code;
  final String severity;
  final String summary;
  final String action;
  final String details;
}

class RuntimeOnboardingRecommendedStep {
  const RuntimeOnboardingRecommendedStep(
      {required this.id,
      required this.title,
      required this.message,
      required this.action});
  factory RuntimeOnboardingRecommendedStep.fromJson(
          Map<String, dynamic> json) =>
      RuntimeOnboardingRecommendedStep(
          id: _firstOnboardingNonEmpty(
              [_string(json['id']), 'configure_provider']),
          title: _string(json['title']),
          message: _string(json['message']),
          action: _string(json['action']));
  final String id;
  final String title;
  final String message;
  final String action;
}

String _firstOnboardingNonEmpty(Iterable<String> values) {
  for (final value in values) {
    final trimmed = value.trim();
    if (trimmed.isNotEmpty) return trimmed;
  }
  return '';
}
