// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

enum ChatAttachmentType { file, image, video, plugin }

class ChatAttachment {
  ChatAttachment({
    required this.path,
    required this.name,
    required this.isImage,
    this.temporary = false,
    this.previewPath = '',
    ChatAttachmentType? type,
    this.pluginId = '',
    this.version = '',
    this.pluginKind = '',
    this.description = '',
    this.icon = '',
    this.enabled = true,
  }) : type = type ??
            (isImage ? ChatAttachmentType.image : ChatAttachmentType.file);

  factory ChatAttachment.fromPath(String path) {
    final cleanPath = path.trim();
    final image = isImageAttachmentPath(cleanPath);
    final video = isVideoAttachmentPath(cleanPath);
    return ChatAttachment(
      path: cleanPath,
      name: _basename(cleanPath),
      isImage: image,
      type: video ? ChatAttachmentType.video : null,
    );
  }

  factory ChatAttachment.plugin(PluginSummaryItem plugin) {
    final id = plugin.id.trim();
    final name = plugin.name.trim();
    return ChatAttachment(
      path: '',
      name: firstNonEmpty([name, id, 'Plugin']),
      isImage: false,
      type: ChatAttachmentType.plugin,
      pluginId: id,
      version: plugin.version.trim(),
      pluginKind: plugin.kind.trim(),
      description: plugin.description.trim(),
      enabled: plugin.enabled,
    );
  }

  factory ChatAttachment.fromJson(Map<String, dynamic> json) {
    final rawType = _string(json['type'] ?? json['kind']).trim().toLowerCase();
    if (rawType == 'plugin' ||
        json.containsKey('id') ||
        json.containsKey('pluginId')) {
      final pluginId = _string(json['pluginId'] ?? json['id']).trim();
      final name = _string(json['name']).trim();
      return ChatAttachment(
        path: '',
        name: firstNonEmpty([name, pluginId, 'Plugin']),
        isImage: false,
        type: ChatAttachmentType.plugin,
        pluginId: pluginId,
        version: _string(json['version']).trim(),
        pluginKind: _string(json['pluginKind'] ?? json['kind']).trim(),
        description: _string(json['description']).trim(),
        icon: _string(json['icon']).trim(),
        enabled: json.containsKey('enabled') ? _bool(json['enabled']) : true,
      );
    }
    final path = _string(json['path']).trim();
    final previewPath = _string(
      json['previewPath'] ?? json['preview_path'] ?? json['sourcePath'],
    ).trim();
    final image = rawType == 'image' ||
        _bool(json['isImage']) ||
        isImageAttachmentPath(path) ||
        isImageAttachmentPath(previewPath);
    final video = rawType == 'video' ||
        isVideoAttachmentPath(path) ||
        isVideoAttachmentPath(previewPath);
    return ChatAttachment(
      path: path,
      name: _string(json['name'], fallback: _basename(path)).trim(),
      isImage: image,
      temporary: _bool(json['temporary']),
      previewPath: previewPath,
      type: image
          ? ChatAttachmentType.image
          : video
              ? ChatAttachmentType.video
              : ChatAttachmentType.file,
    );
  }

  final String path;
  final String name;
  final bool isImage;
  final bool temporary;
  final String previewPath;
  final ChatAttachmentType type;
  final String pluginId;
  final String version;
  final String pluginKind;
  final String description;
  final String icon;
  final bool enabled;

  String get kind => isPlugin
      ? 'plugin'
      : isVideo
          ? 'video'
          : (isImage ? 'image' : 'file');

  bool get isPlugin => type == ChatAttachmentType.plugin;

  bool get isVideo => type == ChatAttachmentType.video;

  String get displayName => isPlugin
      ? firstNonEmpty([name.trim(), pluginId.trim(), 'Plugin'])
      : firstNonEmpty(
          [name.trim(), _basename(path), path.trim(), 'Attachment']);

  String get stableKey => isPlugin
      ? 'plugin:${firstNonEmpty([pluginId.trim(), name.trim()])}'
      : '$kind:${path.trim().isEmpty ? name.trim() : path.trim()}';

  Map<String, dynamic> toJson() {
    if (isPlugin) {
      return {
        'type': 'plugin',
        if (pluginId.trim().isNotEmpty) 'id': pluginId.trim(),
        'name': displayName,
        if (version.trim().isNotEmpty) 'version': version.trim(),
        if (pluginKind.trim().isNotEmpty) 'kind': pluginKind.trim(),
        if (description.trim().isNotEmpty) 'description': description.trim(),
        if (icon.trim().isNotEmpty) 'icon': icon.trim(),
        'enabled': enabled,
      };
    }
    return {
      'type': kind,
      'path': path,
      'name': displayName,
      'isImage': isImage,
      if (temporary) 'temporary': true,
    };
  }
}

class QueuedChatInput {
  QueuedChatInput({
    required this.id,
    required this.input,
    required this.displayText,
    required this.attachments,
    this.turnEconomyMode = tcTurnEconomyModeOff,
    this.turnMode = '',
    this.steerPrompt = '',
    this.modelRoute = ChatModelRoute.empty,
    this.thinkingMode = ChatThinkingMode.general,
    this.inferenceParameters = const <String, double>{},
  });

  final int id;
  final String input;
  final String displayText;
  final List<ChatAttachment> attachments;
  final String turnEconomyMode;
  final String turnMode;
  final String steerPrompt;
  final ChatModelRoute modelRoute;
  final ChatThinkingMode thinkingMode;
  final Map<String, double> inferenceParameters;

  String get preview {
    if (displayText.trim().isNotEmpty) {
      return previewText(displayText, max: 140);
    }
    if (steerPrompt.trim().isNotEmpty) {
      return previewText(steerPrompt, max: 140);
    }
    if (attachments.isNotEmpty) {
      final pluginCount = attachments.where((item) => item.isPlugin).length;
      final imageCount =
          attachments.where((item) => !item.isPlugin && item.isImage).length;
      final videoCount =
          attachments.where((item) => !item.isPlugin && item.isVideo).length;
      final fileCount = attachments
          .where((item) => !item.isPlugin && !item.isImage && !item.isVideo)
          .length;
      final parts = <String>[
        if (pluginCount > 0) _countLabel(pluginCount, 'plugin', 'plugins'),
        if (imageCount > 0) _countLabel(imageCount, 'image', 'images'),
        if (videoCount > 0) _countLabel(videoCount, 'video', 'videos'),
        if (fileCount > 0) _countLabel(fileCount, 'file', 'files'),
      ];
      return parts.isEmpty ? 'Attachments' : parts.join(', ');
    }
    final text = input;
    return previewText(text, max: 140);
  }
}

String visibleQueuedInputText(QueuedChatInput queued) {
  final quotedDisplayText =
      _quotedAutoByTasteWorkflowDisplayText(queued.displayText);
  if (quotedDisplayText.isNotEmpty) {
    return quotedDisplayText;
  }
  final displayText = chatEndUserDisplayText(queued.displayText);
  if (displayText.isNotEmpty) {
    return displayText;
  }
  final quotedSteerText =
      _quotedAutoByTasteWorkflowDisplayText(queued.steerPrompt);
  if (quotedSteerText.isNotEmpty) {
    return quotedSteerText;
  }
  final steerText = chatEndUserDisplayText(queued.steerPrompt);
  if (steerText.isNotEmpty) {
    return steerText;
  }
  return queued.attachments.isEmpty ? chatEndUserDisplayText(queued.input) : '';
}
