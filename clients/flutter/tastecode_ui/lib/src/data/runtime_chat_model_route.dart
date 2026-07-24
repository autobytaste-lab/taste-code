// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class ChatModelRoute {
  const ChatModelRoute({
    this.providerId = '',
    this.providerLabel = '',
    this.model = '',
    this.baseUrl = '',
    this.modelProfileId = '',
    this.toolCallParser = '',
  });

  factory ChatModelRoute.fromJson(Map<String, dynamic> json) {
    final nested = _jsonMap(json['modelRoute'] ?? json['route']);
    final source = nested.isNotEmpty ? nested : json;
    return ChatModelRoute(
      providerId: _string(
          source['providerId'] ?? source['provider'] ?? source['provider_id']),
      providerLabel: _string(source['providerLabel'] ??
          source['providerName'] ??
          source['provider_label'] ??
          source['provider_name']),
      model: _string(source['model']),
      baseUrl:
          _string(source['baseUrl'] ?? source['baseURL'] ?? source['base_url']),
      modelProfileId:
          _string(source['modelProfileId'] ?? source['model_profile_id']),
      toolCallParser:
          _string(source['toolCallParser'] ?? source['tool_call_parser']),
    );
  }

  static const empty = ChatModelRoute();

  final String providerId;
  final String providerLabel;
  final String model;
  final String baseUrl;
  final String modelProfileId;
  final String toolCallParser;

  bool get isEmpty =>
      providerId.trim().isEmpty &&
      providerLabel.trim().isEmpty &&
      model.trim().isEmpty &&
      baseUrl.trim().isEmpty &&
      modelProfileId.trim().isEmpty;

  bool get isNotEmpty => !isEmpty;

  bool get isVllmProviderRoute {
    final provider = providerId.trim().toLowerCase();
    final label = providerLabel.trim().toLowerCase();
    return provider == 'vllm' || label == 'vllm' || label.contains('vllm');
  }

  String get displayLabel {
    final provider = providerLabel.trim().isNotEmpty
        ? providerLabel.trim()
        : providerId.trim();
    final modelName = model.trim();
    if (provider.isEmpty) {
      return modelName;
    }
    if (modelName.isEmpty) {
      return provider;
    }
    return '$provider • $modelName';
  }

  Map<String, dynamic> toJson() {
    return <String, dynamic>{
      if (providerId.trim().isNotEmpty) 'providerId': providerId.trim(),
      if (providerLabel.trim().isNotEmpty)
        'providerLabel': providerLabel.trim(),
      if (model.trim().isNotEmpty) 'model': model.trim(),
      if (baseUrl.trim().isNotEmpty) 'baseUrl': baseUrl.trim(),
      if (modelProfileId.trim().isNotEmpty)
        'modelProfileId': modelProfileId.trim(),
      if (toolCallParser.trim().isNotEmpty)
        'toolCallParser': toolCallParser.trim(),
    };
  }

  ChatModelRoute copyWith({
    String? providerId,
    String? providerLabel,
    String? model,
    String? baseUrl,
    String? modelProfileId,
    String? toolCallParser,
  }) {
    return ChatModelRoute(
      providerId: providerId ?? this.providerId,
      providerLabel: providerLabel ?? this.providerLabel,
      model: model ?? this.model,
      baseUrl: baseUrl ?? this.baseUrl,
      modelProfileId: modelProfileId ?? this.modelProfileId,
      toolCallParser: toolCallParser ?? this.toolCallParser,
    );
  }

  @override
  bool operator ==(Object other) {
    return other is ChatModelRoute &&
        other.providerId == providerId &&
        other.providerLabel == providerLabel &&
        other.model == model &&
        other.baseUrl == baseUrl &&
        other.modelProfileId == modelProfileId &&
        other.toolCallParser == toolCallParser;
  }

  @override
  int get hashCode => Object.hash(
        providerId,
        providerLabel,
        model,
        baseUrl,
        modelProfileId,
        toolCallParser,
      );
}
