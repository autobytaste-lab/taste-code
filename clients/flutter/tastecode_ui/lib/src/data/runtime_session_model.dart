// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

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
    RuntimeAutoByTasteStatus? AutoByTaste,
  }) : AutoByTaste = AutoByTaste ?? const RuntimeAutoByTasteStatus.inactive();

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
      AutoByTaste: RuntimeAutoByTasteStatus.fromJson(json['AutoByTaste']),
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
  final RuntimeAutoByTasteStatus AutoByTaste;

  RuntimeSession copyWith({
    String? model,
    String? provider,
    int? contextMax,
    String? permissionMode,
    String? sessionBackend,
    String? sessionUri,
    RuntimeAutoByTasteStatus? AutoByTaste,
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
