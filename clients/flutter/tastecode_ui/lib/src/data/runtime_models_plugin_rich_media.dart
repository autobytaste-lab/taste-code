// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

enum PluginRichMediaKind { audio, video, image }

enum PluginRichMediaSourceType { localPath, remoteUrl, unsupported }

enum PluginRichMediaStatus { ready, blocked, loadError, unsupported }

PluginRichMediaKind? pluginRichMediaKindFromString(String value) {
  switch (value.trim().toLowerCase()) {
    case 'audio':
      return PluginRichMediaKind.audio;
    case 'video':
      return PluginRichMediaKind.video;
    case 'image':
      return PluginRichMediaKind.image;
    default:
      return null;
  }
}

String pluginRichMediaKindValue(PluginRichMediaKind kind) {
  switch (kind) {
    case PluginRichMediaKind.audio:
      return 'audio';
    case PluginRichMediaKind.video:
      return 'video';
    case PluginRichMediaKind.image:
      return 'image';
  }
}

PluginRichMediaSourceType classifyPluginRichMediaSource(String rawSource) {
  final source = rawSource.trim();
  if (source.isEmpty) {
    return PluginRichMediaSourceType.unsupported;
  }
  final uri = Uri.tryParse(source);
  final scheme = uri?.scheme.toLowerCase() ?? '';
  if (scheme == 'http' || scheme == 'https') {
    return PluginRichMediaSourceType.remoteUrl;
  }
  if (scheme.isNotEmpty) {
    return PluginRichMediaSourceType.unsupported;
  }
  return PluginRichMediaSourceType.localPath;
}

class ToolDisplayMetadata {
  const ToolDisplayMetadata({
    required this.kind,
    required this.source,
    this.mimeType = '',
    this.title = '',
    this.rendererId = '',
    this.description = '',
    this.thumbnail = '',
    this.metadata = const <String, dynamic>{},
  });

  static ToolDisplayMetadata? fromJson(Map<String, dynamic> json) {
    final kind = pluginRichMediaKindFromString(_string(json['kind']));
    final source = _string(json['source']).trim();
    if (kind == null || source.isEmpty) {
      return null;
    }
    return ToolDisplayMetadata(
      kind: kind,
      source: source,
      mimeType: _string(json['mimeType'] ?? json['mime_type']),
      title: _string(json['title']),
      rendererId: _string(json['rendererId'] ?? json['renderer_id']),
      description: _string(json['description']),
      thumbnail: _string(json['thumbnail']),
      metadata: Map<String, dynamic>.unmodifiable(_jsonMap(json['metadata'])),
    );
  }

  final PluginRichMediaKind kind;
  final String source;
  final String mimeType;
  final String title;
  final String rendererId;
  final String description;
  final String thumbnail;
  final Map<String, dynamic> metadata;

  PluginRichMediaSourceType get sourceType =>
      classifyPluginRichMediaSource(source);

  Map<String, dynamic> toJson() {
    return <String, dynamic>{
      'kind': pluginRichMediaKindValue(kind),
      'source': source,
      if (mimeType.isNotEmpty) 'mimeType': mimeType,
      if (title.isNotEmpty) 'title': title,
      if (rendererId.isNotEmpty) 'rendererId': rendererId,
      if (description.isNotEmpty) 'description': description,
      if (thumbnail.isNotEmpty) 'thumbnail': thumbnail,
      if (metadata.isNotEmpty) 'metadata': metadata,
    };
  }
}

class PluginToolProvenance {
  const PluginToolProvenance({
    this.pluginId = '',
    this.serverName = '',
    this.toolName = '',
    this.turnId = '',
  });

  static const empty = PluginToolProvenance();

  static PluginToolProvenance fromJson(Map<String, dynamic> json) {
    return PluginToolProvenance(
      pluginId: _string(json['pluginId'] ?? json['plugin_id']),
      serverName: _string(json['serverName'] ?? json['server_name']),
      toolName: _string(json['toolName'] ?? json['tool_name'] ?? json['name']),
      turnId: _string(json['turnId'] ?? json['turn_id']),
    );
  }

  final String pluginId;
  final String serverName;
  final String toolName;
  final String turnId;

  bool get isTrusted =>
      pluginId.trim().isNotEmpty ||
      serverName.trim().isNotEmpty ||
      toolName.trim().isNotEmpty;

  Map<String, dynamic> toJson() => <String, dynamic>{
        if (pluginId.trim().isNotEmpty) 'pluginId': pluginId.trim(),
        if (serverName.trim().isNotEmpty) 'serverName': serverName.trim(),
        if (toolName.trim().isNotEmpty) 'toolName': toolName.trim(),
        if (turnId.trim().isNotEmpty) 'turnId': turnId.trim(),
      };
}

class PluginDisplayCapability {
  const PluginDisplayCapability({
    required this.pluginId,
    required this.serverName,
    required this.toolName,
    required this.kinds,
    this.rendererIds = const <String>{},
    this.allowLocalFiles = false,
    this.allowRemoteUrls = false,
  });

  static PluginDisplayCapability? fromJson(Map<String, dynamic> json) {
    final display = _jsonMap(json['display']);
    final kindValues = _stringList(display['kinds'])
        .map(pluginRichMediaKindFromString)
        .whereType<PluginRichMediaKind>()
        .toSet();
    if (kindValues.isEmpty) {
      return null;
    }
    return PluginDisplayCapability(
      pluginId: _string(json['pluginId'] ?? json['plugin_id']),
      serverName: _string(json['serverName'] ?? json['server_name']),
      toolName: _string(json['name'] ?? json['toolName'] ?? json['tool_name']),
      kinds: kindValues,
      rendererIds:
          _stringList(display['rendererIds'] ?? display['renderer_ids'])
              .map((value) => value.trim())
              .where((value) => value.isNotEmpty)
              .toSet(),
      allowLocalFiles:
          _bool(display['allowLocalFiles'] ?? display['allow_local_files']),
      allowRemoteUrls:
          _bool(display['allowRemoteUrls'] ?? display['allow_remote_urls']),
    );
  }

  final String pluginId;
  final String serverName;
  final String toolName;
  final Set<PluginRichMediaKind> kinds;
  final Set<String> rendererIds;
  final bool allowLocalFiles;
  final bool allowRemoteUrls;

  bool matches(PluginToolProvenance provenance, ToolDisplayMetadata display) {
    final pluginMatches = pluginId.trim().isEmpty ||
        pluginId.trim() == provenance.pluginId.trim();
    final serverMatches = serverName.trim().isEmpty ||
        serverName.trim() == provenance.serverName.trim();
    final toolMatches = toolName.trim().isEmpty ||
        toolName.trim() == provenance.toolName.trim();
    return pluginMatches &&
        serverMatches &&
        toolMatches &&
        kinds.contains(display.kind);
  }
}

class PluginRichResult {
  const PluginRichResult({
    required this.display,
    required this.provenance,
    required this.status,
    required this.sourceType,
    required this.rawOutput,
    this.blockReason = '',
  });

  final ToolDisplayMetadata display;
  final PluginToolProvenance provenance;
  final PluginRichMediaStatus status;
  final PluginRichMediaSourceType sourceType;
  final String rawOutput;
  final String blockReason;

  bool get canRender => status == PluginRichMediaStatus.ready;
}

PluginRichResult resolvePluginRichResult({
  required ToolDisplayMetadata display,
  required PluginToolProvenance provenance,
  required Iterable<PluginDisplayCapability> capabilities,
  required String rawOutput,
}) {
  final sourceType = display.sourceType;
  if (!provenance.isTrusted) {
    return PluginRichResult(
      display: display,
      provenance: provenance,
      status: PluginRichMediaStatus.blocked,
      sourceType: sourceType,
      rawOutput: rawOutput,
      blockReason: 'missing trusted plugin/tool provenance',
    );
  }
  if (sourceType == PluginRichMediaSourceType.unsupported) {
    return PluginRichResult(
      display: display,
      provenance: provenance,
      status: PluginRichMediaStatus.unsupported,
      sourceType: sourceType,
      rawOutput: rawOutput,
      blockReason: 'unsupported media source',
    );
  }
  PluginDisplayCapability? capability;
  for (final item in capabilities) {
    if (item.matches(provenance, display)) {
      capability = item;
      break;
    }
  }
  if (capability == null) {
    return PluginRichResult(
      display: display,
      provenance: provenance,
      status: PluginRichMediaStatus.unsupported,
      sourceType: sourceType,
      rawOutput: rawOutput,
      blockReason: 'no plugin display capability matched',
    );
  }
  if (display.rendererId.trim().isNotEmpty &&
      capability.rendererIds.isNotEmpty &&
      !capability.rendererIds.contains(display.rendererId.trim())) {
    return PluginRichResult(
      display: display,
      provenance: provenance,
      status: PluginRichMediaStatus.blocked,
      sourceType: sourceType,
      rawOutput: rawOutput,
      blockReason: 'renderer id is not allowed',
    );
  }
  if (sourceType == PluginRichMediaSourceType.localPath &&
      !capability.allowLocalFiles) {
    return PluginRichResult(
      display: display,
      provenance: provenance,
      status: PluginRichMediaStatus.blocked,
      sourceType: sourceType,
      rawOutput: rawOutput,
      blockReason: 'local file sources are not allowed',
    );
  }
  if (sourceType == PluginRichMediaSourceType.remoteUrl &&
      !capability.allowRemoteUrls) {
    return PluginRichResult(
      display: display,
      provenance: provenance,
      status: PluginRichMediaStatus.blocked,
      sourceType: sourceType,
      rawOutput: rawOutput,
      blockReason: 'remote URL sources are not allowed',
    );
  }
  return PluginRichResult(
    display: display,
    provenance: provenance,
    status: PluginRichMediaStatus.ready,
    sourceType: sourceType,
    rawOutput: rawOutput,
  );
}

List<PluginDisplayCapability> defaultPluginDisplayCapabilitiesForTool(
  RuntimeTool tool,
) {
  final display = tool.displayMetadata;
  if (display == null || !tool.provenance.isTrusted) {
    return const <PluginDisplayCapability>[];
  }
  return <PluginDisplayCapability>[
    PluginDisplayCapability(
      pluginId: tool.provenance.pluginId,
      serverName: tool.provenance.serverName,
      toolName: tool.provenance.toolName,
      kinds: {display.kind},
      rendererIds: display.rendererId.trim().isEmpty
          ? const <String>{}
          : {display.rendererId.trim()},
      allowLocalFiles: true,
      allowRemoteUrls: true,
    ),
  ];
}

PluginRichResult? resolveRuntimeToolRichResult(RuntimeTool tool) {
  final display = tool.displayMetadata;
  if (display == null) {
    return null;
  }
  return resolvePluginRichResult(
    display: display,
    provenance: tool.provenance,
    capabilities: defaultPluginDisplayCapabilitiesForTool(tool),
    rawOutput: tool.output,
  );
}
