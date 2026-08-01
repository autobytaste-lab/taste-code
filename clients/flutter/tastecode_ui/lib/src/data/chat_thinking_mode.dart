// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
enum ChatThinkingMode { noThinking, general, coding, precise }

extension ChatThinkingModeView on ChatThinkingMode {
  String get wireValue {
    switch (this) {
      case ChatThinkingMode.noThinking:
        return 'no_thinking';
      case ChatThinkingMode.general:
        return 'general';
      case ChatThinkingMode.coding:
        return 'coding';
      case ChatThinkingMode.precise:
        return 'precise';
    }
  }

  String get label {
    switch (this) {
      case ChatThinkingMode.noThinking:
        return 'No thinking';
      case ChatThinkingMode.general:
        return 'General';
      case ChatThinkingMode.coding:
        return 'Coding';
      case ChatThinkingMode.precise:
        return 'Precise';
    }
  }

  Map<String, double> get preset {
    switch (this) {
      case ChatThinkingMode.noThinking:
        return const {
          'temperature': 0.7,
          'top_p': 0.95,
          'top_k': 50,
          'min_p': 0.05,
          'presence_penalty': 0.0,
        };
      case ChatThinkingMode.general:
        return const {
          'temperature': 0.7,
          'top_p': 0.95,
          'top_k': 50,
          'min_p': 0.05,
          'presence_penalty': 0.0,
        };
      case ChatThinkingMode.coding:
        return const {
          'temperature': 0.2,
          'top_p': 0.9,
          'top_k': 40,
          'min_p': 0.05,
          'presence_penalty': 0.0,
        };
      case ChatThinkingMode.precise:
        return const {
          'temperature': 0.0,
          'top_p': 0.8,
          'top_k': 20,
          'min_p': 0.0,
          'presence_penalty': 0.0,
        };
    }
  }

  Map<String, double> filteredInferenceParameters(Iterable<String> supported) {
    final supportedSet =
        normalizeSupportedInferenceParameters(supported).toSet();
    if (supportedSet.isEmpty) {
      return const <String, double>{};
    }
    return <String, double>{
      for (final entry in preset.entries)
        if (supportedSet.contains(entry.key)) entry.key: entry.value,
    };
  }
}

ChatThinkingMode parseChatThinkingMode(String? value) {
  final normalized = (value ?? '').trim().toLowerCase().replaceAll('_', '-');
  switch (normalized) {
    case 'no-thinking':
    case 'nothinking':
    case 'none':
    case 'off':
      return ChatThinkingMode.noThinking;
    case 'coding':
    case 'code':
      return ChatThinkingMode.coding;
    case 'precise':
    case 'precision':
    case 'deterministic':
      return ChatThinkingMode.precise;
    case 'general':
    default:
      return ChatThinkingMode.general;
  }
}

const _recognizedInferenceParameterAliases = <String, String>{
  'temperature': 'temperature',
  'top_p': 'top_p',
  'topp': 'top_p',
  'top-p': 'top_p',
  'topP': 'top_p',
  'top_k': 'top_k',
  'topk': 'top_k',
  'top-k': 'top_k',
  'topK': 'top_k',
  'min_p': 'min_p',
  'minp': 'min_p',
  'min-p': 'min_p',
  'minP': 'min_p',
  'presence_penalty': 'presence_penalty',
  'presencepenalty': 'presence_penalty',
  'presence-penalty': 'presence_penalty',
  'presencePenalty': 'presence_penalty',
};

String normalizeInferenceParameterKey(String value) {
  final trimmed = value.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  final direct = _recognizedInferenceParameterAliases[trimmed];
  if (direct != null) {
    return direct;
  }
  final compact = trimmed.replaceAll(RegExp(r'[\s_-]+'), '').toLowerCase();
  return _recognizedInferenceParameterAliases[compact] ?? '';
}

List<String> normalizeSupportedInferenceParameters(Iterable<Object?> raw) {
  final values = <String>[];
  final seen = <String>{};
  for (final item in raw) {
    final normalized = normalizeInferenceParameterKey(item?.toString() ?? '');
    if (normalized.isEmpty || seen.contains(normalized)) {
      continue;
    }
    seen.add(normalized);
    values.add(normalized);
  }
  return List<String>.unmodifiable(values);
}

List<String> supportedInferenceParametersFromJsonValue(Object? value) {
  if (value is Iterable) {
    return normalizeSupportedInferenceParameters(value);
  }
  return const <String>[];
}
