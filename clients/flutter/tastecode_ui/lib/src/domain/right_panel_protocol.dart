// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Shared protocol for conversation/right-panel communication.

enum RightPanelCapabilityKind {
  todos,
  review,
  settings,
  gsd,
  AutoByTaste,
  markdown,
  browser,
  plugin,
  generic,
}

enum RightPanelCommandSource {
  chatLink,
  userPanel,
  agent,
  plugin,
  system,
  unknown,
}

extension RightPanelCommandSourceValue on RightPanelCommandSource {
  String get apiValue {
    switch (this) {
      case RightPanelCommandSource.chatLink:
        return 'chatLink';
      case RightPanelCommandSource.userPanel:
        return 'userPanel';
      case RightPanelCommandSource.agent:
        return 'agent';
      case RightPanelCommandSource.plugin:
        return 'plugin';
      case RightPanelCommandSource.system:
        return 'system';
      case RightPanelCommandSource.unknown:
        return 'unknown';
    }
  }
}

RightPanelCommandSource rightPanelCommandSourceFromString(String raw) {
  switch (raw.trim()) {
    case 'chatLink':
    case 'chat_link':
      return RightPanelCommandSource.chatLink;
    case 'userPanel':
    case 'user_panel':
      return RightPanelCommandSource.userPanel;
    case 'agent':
      return RightPanelCommandSource.agent;
    case 'plugin':
      return RightPanelCommandSource.plugin;
    case 'system':
      return RightPanelCommandSource.system;
    default:
      return RightPanelCommandSource.unknown;
  }
}

enum RightPanelCommandType {
  openTab,
  closeTab,
  focusTab,
  openUrl,
  openArtifact,
  openMarkdown,
  showReviewFile,
  showSettingsSection,
  runPluginAction,
  startAutoByTaste,
  refreshPanel,
  unknown,
}

extension RightPanelCommandTypeValue on RightPanelCommandType {
  String get apiValue {
    switch (this) {
      case RightPanelCommandType.openTab:
        return 'open_tab';
      case RightPanelCommandType.closeTab:
        return 'close_tab';
      case RightPanelCommandType.focusTab:
        return 'focus_tab';
      case RightPanelCommandType.openUrl:
        return 'open_url';
      case RightPanelCommandType.openArtifact:
        return 'open_artifact';
      case RightPanelCommandType.openMarkdown:
        return 'open_markdown';
      case RightPanelCommandType.showReviewFile:
        return 'show_review_file';
      case RightPanelCommandType.showSettingsSection:
        return 'show_settings_section';
      case RightPanelCommandType.runPluginAction:
        return 'run_plugin_action';
      case RightPanelCommandType.startAutoByTaste:
        return 'start_AutoByTaste';
      case RightPanelCommandType.refreshPanel:
        return 'refresh_panel';
      case RightPanelCommandType.unknown:
        return 'unknown';
    }
  }
}

RightPanelCommandType rightPanelCommandTypeFromString(String raw) {
  switch (raw.trim()) {
    case 'open_tab':
      return RightPanelCommandType.openTab;
    case 'close_tab':
      return RightPanelCommandType.closeTab;
    case 'focus_tab':
      return RightPanelCommandType.focusTab;
    case 'open_url':
      return RightPanelCommandType.openUrl;
    case 'open_artifact':
      return RightPanelCommandType.openArtifact;
    case 'open_markdown':
      return RightPanelCommandType.openMarkdown;
    case 'show_review_file':
      return RightPanelCommandType.showReviewFile;
    case 'show_settings_section':
      return RightPanelCommandType.showSettingsSection;
    case 'run_plugin_action':
      return RightPanelCommandType.runPluginAction;
    case 'start_AutoByTaste':
      return RightPanelCommandType.startAutoByTaste;
    case 'refresh_panel':
      return RightPanelCommandType.refreshPanel;
    default:
      return RightPanelCommandType.unknown;
  }
}

class RightPanelCommand {
  const RightPanelCommand({
    required this.id,
    required this.type,
    required this.source,
    required this.payload,
    this.rawType = '',
  });

  factory RightPanelCommand.fromJson(Map<String, dynamic> json) {
    final rawType = _rightPanelString(json['type']);
    return RightPanelCommand(
      id: _rightPanelString(json['id']),
      type: rightPanelCommandTypeFromString(rawType),
      source: rightPanelCommandSourceFromString(
        _rightPanelString(json['source']),
      ),
      payload: _rightPanelPayload(json['payload']),
      rawType: rawType,
    );
  }

  factory RightPanelCommand.openUrl({
    required String url,
    RightPanelCommandSource source = RightPanelCommandSource.chatLink,
    String id = '',
  }) {
    return RightPanelCommand(
      id: id,
      type: RightPanelCommandType.openUrl,
      source: source,
      payload: {'url': url},
    );
  }

  factory RightPanelCommand.openArtifact({
    required String path,
    RightPanelCommandSource source = RightPanelCommandSource.chatLink,
    String preferredSurface = '',
    String id = '',
  }) {
    return RightPanelCommand(
      id: id,
      type: RightPanelCommandType.openArtifact,
      source: source,
      payload: {
        'path': path,
        if (preferredSurface.trim().isNotEmpty)
          'preferredSurface': preferredSurface.trim(),
      },
    );
  }

  factory RightPanelCommand.showReviewFile({
    required String path,
    RightPanelCommandSource source = RightPanelCommandSource.chatLink,
    String id = '',
  }) {
    return RightPanelCommand(
      id: id,
      type: RightPanelCommandType.showReviewFile,
      source: source,
      payload: {'path': path},
    );
  }

  factory RightPanelCommand.openTab({
    required String capabilityId,
    RightPanelCommandSource source = RightPanelCommandSource.userPanel,
    String id = '',
  }) {
    return RightPanelCommand(
      id: id,
      type: RightPanelCommandType.openTab,
      source: source,
      payload: {'capabilityId': capabilityId},
    );
  }

  factory RightPanelCommand.focusTab({
    required String capabilityId,
    RightPanelCommandSource source = RightPanelCommandSource.userPanel,
    String tabId = '',
    String id = '',
  }) {
    return RightPanelCommand(
      id: id,
      type: RightPanelCommandType.focusTab,
      source: source,
      payload: {
        'capabilityId': capabilityId,
        if (tabId.trim().isNotEmpty) 'tabId': tabId.trim(),
      },
    );
  }

  factory RightPanelCommand.closeTab({
    required String capabilityId,
    RightPanelCommandSource source = RightPanelCommandSource.userPanel,
    String tabId = '',
    String id = '',
  }) {
    return RightPanelCommand(
      id: id,
      type: RightPanelCommandType.closeTab,
      source: source,
      payload: {
        'capabilityId': capabilityId,
        if (tabId.trim().isNotEmpty) 'tabId': tabId.trim(),
      },
    );
  }

  factory RightPanelCommand.showSettingsSection({
    required String section,
    RightPanelCommandSource source = RightPanelCommandSource.agent,
    String id = '',
  }) {
    return RightPanelCommand(
      id: id,
      type: RightPanelCommandType.showSettingsSection,
      source: source,
      payload: {'section': section},
    );
  }

  factory RightPanelCommand.runPluginAction({
    required String pluginId,
    required String tabId,
    required String actionId,
    String input = '',
    RightPanelCommandSource source = RightPanelCommandSource.plugin,
    String id = '',
  }) {
    return RightPanelCommand(
      id: id,
      type: RightPanelCommandType.runPluginAction,
      source: source,
      payload: {
        'pluginId': pluginId,
        'tabId': tabId,
        'actionId': actionId,
        if (input.trim().isNotEmpty) 'input': input,
      },
    );
  }

  final String id;
  final RightPanelCommandType type;
  final RightPanelCommandSource source;
  final Map<String, Object?> payload;
  final String rawType;

  String get commandId => id.trim().isEmpty
      ? 'right-panel-${DateTime.now().microsecondsSinceEpoch}'
      : id.trim();

  String payloadString(String key) => _rightPanelString(payload[key]);

  Map<String, Object?> toJson() {
    return {
      if (id.trim().isNotEmpty) 'id': id.trim(),
      'type': type.apiValue,
      'source': source.apiValue,
      'payload': payload,
    };
  }
}

class RightPanelCommandResult {
  const RightPanelCommandResult({
    required this.commandId,
    required this.ok,
    required this.message,
    this.selectedCapabilityId = '',
    this.openedTabId = '',
  });

  factory RightPanelCommandResult.ok({
    required String commandId,
    String message = '',
    String selectedCapabilityId = '',
    String openedTabId = '',
  }) {
    return RightPanelCommandResult(
      commandId: commandId,
      ok: true,
      message: message,
      selectedCapabilityId: selectedCapabilityId,
      openedTabId: openedTabId,
    );
  }

  factory RightPanelCommandResult.failed({
    required String commandId,
    required String message,
    String selectedCapabilityId = '',
  }) {
    return RightPanelCommandResult(
      commandId: commandId,
      ok: false,
      message: message,
      selectedCapabilityId: selectedCapabilityId,
    );
  }

  final String commandId;
  final bool ok;
  final String message;
  final String selectedCapabilityId;
  final String openedTabId;

  Map<String, Object?> toJson() {
    return {
      'commandId': commandId,
      'ok': ok,
      'message': message,
      if (selectedCapabilityId.trim().isNotEmpty)
        'selectedCapabilityId': selectedCapabilityId.trim(),
      if (openedTabId.trim().isNotEmpty) 'openedTabId': openedTabId.trim(),
    };
  }
}

class RightPanelCommandSpec {
  const RightPanelCommandSpec({
    required this.type,
    required this.label,
    this.description = '',
  });

  final RightPanelCommandType type;
  final String label;
  final String description;
}

class RightPanelCapabilitySummary {
  const RightPanelCapabilitySummary({
    this.status = '',
    this.detail = '',
  });

  final String status;
  final String detail;
}

class RightPanelCapability {
  const RightPanelCapability({
    required this.id,
    required this.title,
    required this.kind,
    required this.available,
    required this.open,
    required this.selected,
    required this.commands,
    required this.summary,
  });

  final String id;
  final String title;
  final RightPanelCapabilityKind kind;
  final bool available;
  final bool open;
  final bool selected;
  final List<RightPanelCommandSpec> commands;
  final RightPanelCapabilitySummary summary;
}

class RightPanelSnapshot {
  const RightPanelSnapshot({
    required this.selectedCapabilityId,
    required this.capabilities,
  });

  final String selectedCapabilityId;
  final List<RightPanelCapability> capabilities;
}

String formatRightPanelSnapshotForPrompt(RightPanelSnapshot snapshot) {
  final visibleCapabilities = snapshot.capabilities
      .where((capability) => capability.available)
      .take(12)
      .toList(growable: false);
  if (visibleCapabilities.isEmpty) {
    return 'Right panel tools: none available.';
  }
  final buffer = StringBuffer('Right panel tools:');
  for (final capability in visibleCapabilities) {
    final commands = capability.commands
        .map((command) => command.type.apiValue)
        .where((value) => value.trim().isNotEmpty)
        .toSet()
        .take(6)
        .join(', ');
    final parts = <String>[
      '${capability.id}: ${commands.isEmpty ? 'no commands' : commands}',
      'open: ${capability.open}',
      'selected: ${capability.selected}',
      if (capability.summary.status.trim().isNotEmpty)
        'status: ${_rightPanelTrimForPrompt(capability.summary.status)}',
      if (capability.summary.detail.trim().isNotEmpty)
        'detail: ${_rightPanelTrimForPrompt(capability.summary.detail)}',
    ];
    buffer
      ..write('\n- ')
      ..write(parts.join('. '));
  }
  return buffer.toString();
}

const _rightPanelKnownCapabilityIds = {
  'todos',
  'review',
  'settings',
  'gsd',
  'AutoByTaste',
  'markdown',
  'browser',
  'plugin',
};

String validateRightPanelCommand(RightPanelCommand command) {
  if (command.type == RightPanelCommandType.unknown) {
    final raw = command.rawType.trim();
    return raw.isEmpty ? 'missing command type' : 'unsupported command: $raw';
  }
  if (command.type == RightPanelCommandType.openTab ||
      command.type == RightPanelCommandType.focusTab ||
      command.type == RightPanelCommandType.closeTab) {
    final capabilityId = command.payloadString('capabilityId');
    if (capabilityId.isEmpty) {
      return 'missing capability id';
    }
    if (!_rightPanelKnownCapabilityIds.contains(capabilityId)) {
      return 'unknown right-panel capability: $capabilityId';
    }
  }
  if (command.type == RightPanelCommandType.openUrl) {
    final url = command.payloadString('url');
    if (url.isEmpty) {
      return 'missing URL';
    }
    if (!_rightPanelIsHttpUrl(url)) {
      return 'unsupported URL scheme';
    }
  }
  if (command.type == RightPanelCommandType.openArtifact ||
      command.type == RightPanelCommandType.openMarkdown ||
      command.type == RightPanelCommandType.showReviewFile) {
    final path = command.payloadString('path');
    if (path.isEmpty) {
      return 'missing artifact path';
    }
  }
  return '';
}

String _rightPanelString(Object? value) {
  if (value == null) {
    return '';
  }
  return value.toString().trim();
}

Map<String, Object?> _rightPanelPayload(Object? value) {
  if (value is! Map) {
    return const {};
  }
  return Map<String, Object?>.unmodifiable({
    for (final entry in value.entries) entry.key.toString(): entry.value,
  });
}

String _rightPanelTrimForPrompt(String raw) {
  final compact = raw.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact.length <= 120) {
    return compact;
  }
  return '${compact.substring(0, 117).trim()}...';
}

bool _rightPanelIsHttpUrl(String value) {
  final uri = Uri.tryParse(value.trim());
  return uri != null &&
      (uri.scheme == 'http' || uri.scheme == 'https') &&
      uri.host.trim().isNotEmpty;
}
