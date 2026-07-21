// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class RuntimeAssistantView {
  const RuntimeAssistantView({
    required this.viewVersion,
    required this.derivedThroughEventId,
    required this.updatedAt,
    required this.assistantMessageId,
    required this.text,
    required this.typedParts,
    required this.finishReason,
  });

  final int viewVersion;
  final String derivedThroughEventId;
  final String updatedAt;
  final String assistantMessageId;
  final String text;
  final List<RuntimeTypedPart> typedParts;
  final String finishReason;

  factory RuntimeAssistantView.fromJson(Map<String, dynamic> json) {
    return RuntimeAssistantView(
      viewVersion: _int(json['viewVersion'] ?? json['view_version']),
      derivedThroughEventId: _string(
        json['derivedThroughEventID'] ??
            json['derivedThroughEventId'] ??
            json['derived_through_event_id'],
      ),
      updatedAt: _string(json['updatedAt'] ?? json['updated_at']),
      assistantMessageId: _string(
        json['assistantMessageID'] ??
            json['assistantMessageId'] ??
            json['assistant_message_id'],
      ),
      text: _string(json['text']),
      typedParts: _list(json['typedParts'] ?? json['typed_parts'])
          .map((item) => RuntimeTypedPart.fromJson(_jsonMap(item)))
          .toList(growable: false),
      finishReason: _string(json['finishReason'] ?? json['finish_reason']),
    );
  }
}

class RuntimeTypedPart {
  const RuntimeTypedPart({required this.type, this.text = ''});

  final String type;
  final String text;

  factory RuntimeTypedPart.fromJson(Map<String, dynamic> json) {
    return RuntimeTypedPart(
      type: _string(json['type']),
      text: _string(json['text']),
    );
  }
}

class RuntimeTurnViewInvalidation {
  const RuntimeTurnViewInvalidation({
    required this.type,
    required this.workspaceId,
    required this.sessionId,
    required this.turnId,
    required this.view,
    required this.assistantMessageId,
    required this.version,
    required this.derivedThroughEventId,
    required this.updatedAt,
  });

  final String type;
  final String workspaceId;
  final String sessionId;
  final String turnId;
  final String view;
  final String assistantMessageId;
  final int version;
  final String derivedThroughEventId;
  final String updatedAt;

  bool get isAssistantView => view == 'assistant';

  RuntimeTurnViewKey get key => RuntimeTurnViewKey(
        workspaceId: workspaceId,
        sessionId: sessionId,
        turnId: turnId,
        view: view,
        assistantMessageId: assistantMessageId,
      );

  factory RuntimeTurnViewInvalidation.fromJson(Map<String, dynamic> json) {
    return RuntimeTurnViewInvalidation(
      type: _string(json['type']),
      workspaceId: _string(
        json['workspaceID'] ?? json['workspaceId'] ?? json['workspace_id'],
      ),
      sessionId: _string(
        json['sessionID'] ?? json['sessionId'] ?? json['session_id'],
      ),
      turnId: _string(json['turnID'] ?? json['turnId'] ?? json['turn_id']),
      view: _string(json['view']),
      assistantMessageId: _string(
        json['assistantMessageID'] ??
            json['assistantMessageId'] ??
            json['assistant_message_id'],
      ),
      version: _int(json['version'] ?? json['viewVersion'] ?? json['view_version']),
      derivedThroughEventId: _string(
        json['derivedThroughEventID'] ??
            json['derivedThroughEventId'] ??
            json['derived_through_event_id'],
      ),
      updatedAt: _string(json['updatedAt'] ?? json['updated_at']),
    );
  }

  factory RuntimeTurnViewInvalidation.fromEvent(RuntimeEvent event) {
    return RuntimeTurnViewInvalidation(
      type: event.type,
      workspaceId: event.workspaceId,
      sessionId: event.sessionId,
      turnId: event.turnId,
      view: event.view,
      assistantMessageId: event.assistantMessageId,
      version: event.viewVersion,
      derivedThroughEventId: event.derivedThroughEventId,
      updatedAt: _string(event.data['updatedAt'] ?? event.data['updated_at']),
    );
  }
}

class RuntimeTurnViewKey {
  const RuntimeTurnViewKey({
    required this.workspaceId,
    required this.sessionId,
    required this.turnId,
    required this.view,
    this.assistantMessageId = '',
  });

  final String workspaceId;
  final String sessionId;
  final String turnId;
  final String view;
  final String assistantMessageId;

  bool get isComplete =>
      workspaceId.trim().isNotEmpty &&
      sessionId.trim().isNotEmpty &&
      turnId.trim().isNotEmpty &&
      view.trim().isNotEmpty;

  String get cacheKey => [
        workspaceId.trim(),
        sessionId.trim(),
        turnId.trim(),
        view.trim(),
        assistantMessageId.trim(),
      ].join('|');

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is RuntimeTurnViewKey && other.cacheKey == cacheKey;

  @override
  int get hashCode => cacheKey.hashCode;

  @override
  String toString() => cacheKey;
}

class RuntimeTurnViewCache {
  final _assistantViews = <RuntimeTurnViewKey, RuntimeAssistantView>{};
  final _requestedVersions = <RuntimeTurnViewKey, int>{};
  final _inFlight = <RuntimeTurnViewKey>{};

  RuntimeAssistantView? assistantView(RuntimeTurnViewKey key) =>
      _assistantViews[key];

  bool shouldFetch(RuntimeTurnViewInvalidation invalidation) {
    if (!invalidation.isAssistantView || !invalidation.key.isComplete) {
      return false;
    }
    final key = invalidation.key;
    final current = _assistantViews[key];
    if (current != null && current.viewVersion >= invalidation.version) {
      return false;
    }
    final requested = _requestedVersions[key] ?? 0;
    if (_inFlight.contains(key) && requested >= invalidation.version) {
      return false;
    }
    _requestedVersions[key] = invalidation.version;
    return true;
  }

  void markFetchStarted(RuntimeTurnViewKey key) {
    _inFlight.add(key);
  }

  void markFetchFinished(RuntimeTurnViewKey key) {
    _inFlight.remove(key);
  }

  bool putAssistantView(RuntimeTurnViewKey key, RuntimeAssistantView view) {
    final current = _assistantViews[key];
    if (current != null && current.viewVersion >= view.viewVersion) {
      return false;
    }
    _assistantViews[key] = view;
    return true;
  }
}
