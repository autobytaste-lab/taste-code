// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

String composerProviderLabel(
  RuntimeSession? session,
  String fallback, {
  ChatModelRoute? activeRoute,
}) {
  final routeProvider = firstNonEmpty([
    activeRoute?.providerLabel ?? '',
    activeRoute?.providerId ?? '',
  ]);
  final provider = session?.provider.trim() ?? '';
  return firstNonEmpty([routeProvider, provider, fallback, 'provider']);
}

String composerModelLabel(
  RuntimeSession? session, {
  ChatModelRoute? activeRoute,
}) {
  final routeModel = activeRoute?.model ?? '';
  if (routeModel.trim().isNotEmpty) {
    return routeModel;
  }
  // Only fall back to the session model when the session provider matches the
  // active route's provider. This prevents showing a stale model from a
  // different LLM provider after switching providers.
  final sessionProvider = session?.provider.trim().toLowerCase() ?? '';
  final routeProviderKeys = <String>[
    activeRoute?.providerId ?? '',
    activeRoute?.providerLabel ?? '',
  ]
      .map((value) => value.trim().toLowerCase())
      .where((value) => value.isNotEmpty);
  final sessionModelBelongsToRoute = sessionProvider.isEmpty ||
      routeProviderKeys.isEmpty ||
      routeProviderKeys.contains(sessionProvider);
  return firstNonEmpty([
    sessionModelBelongsToRoute ? (session?.model ?? '') : '',
    'model',
  ]);
}

const runtimeDefaultCodexModel = 'gpt-5.5';

String _defaultModelForProviderChoice(RuntimeProviderChoice? choice) {
  final values = [
    choice?.id ?? '',
    choice?.label ?? '',
    choice?.type ?? '',
    choice?.provider ?? '',
    choice?.auth ?? '',
  ].map((value) => value.trim().toLowerCase()).toSet();
  if (values.contains('codex') ||
      values.contains('chatgpt') ||
      values.contains('openai-codex') ||
      values.contains('oauth')) {
    return runtimeDefaultCodexModel;
  }
  return '';
}

ChatModelRoute chatModelRouteForProviderSelection({
  required RuntimeSession? session,
  required RuntimeProviderChoice? choice,
}) {
  // Only reuse the session model when the session is actually using the same
  // provider as the choice. Otherwise the model from a previous provider would
  // leak into the new provider's route, causing the composer to auto-select a
  // model that is not owned by the active LLM provider.
  final sessionModelBelongsToChoice =
      choice == null || sessionUsesProviderChoice(session, choice);
  return ChatModelRoute(
    providerId: firstNonEmpty([
      choice?.id ?? '',
      session?.provider ?? '',
      choice?.provider ?? '',
    ]),
    providerLabel: choice?.displayName ?? '',
    model: firstNonEmpty([
      choice?.model ?? '',
      sessionModelBelongsToChoice ? (session?.model ?? '') : '',
      _defaultModelForProviderChoice(choice),
    ]),
    baseUrl: choice?.baseUrl ?? '',
  );
}

String defaultProviderApiKeyEnv({
  required String id,
  required String label,
  required String type,
  required String provider,
  required String baseUrl,
}) {
  final values = [
    id,
    label,
    type,
    provider,
  ].map((value) => value.trim().toLowerCase()).toSet();
  final host = Uri.tryParse(baseUrl.trim())?.host.trim().toLowerCase() ?? '';
  if (values.any((value) =>
          value == 'deepseek' ||
          value == 'deep-seek' ||
          value == 'deep_seek') ||
      host == 'api.deepseek.com') {
    return 'DEEPSEEK_API_KEY';
  }
  if (values.any((value) =>
          value == 'zai' ||
          value == 'z.ai' ||
          value == 'z-ai' ||
          value == 'z_ai' ||
          value == 'bigmodel' ||
          value == 'bigmodel.cn' ||
          value == 'glm') ||
      host == 'api.z.ai' ||
      host == 'open.bigmodel.cn') {
    return 'ZAI_API_KEY';
  }
  return '';
}

RuntimeProviderChoice? activeProviderChoice(
  List<RuntimeProviderChoice> choices,
  RuntimeSession? session,
) {
  for (final choice in choices) {
    if (!choice.enabled) {
      continue;
    }
    if (choice.active) {
      return choice;
    }
  }
  final provider = session?.provider.trim().toLowerCase() ?? '';
  if (provider.isEmpty) {
    return null;
  }
  for (final choice in choices) {
    if (!choice.enabled) {
      continue;
    }
    final keys = [
      choice.id,
      choice.label,
      choice.provider,
    ].map((value) => value.trim().toLowerCase());
    if (keys.contains(provider)) {
      return choice;
    }
  }
  return null;
}

List<RuntimeProviderChoice> enabledProviderChoices(
  List<RuntimeProviderChoice> choices,
) {
  return choices
      .where((choice) => choice.id.trim().isNotEmpty && choice.enabled)
      .toList(growable: false);
}

RuntimeProviderChoice? preferredEnabledProviderChoice(
  List<RuntimeProviderChoice> choices,
  RuntimeSession? session,
) {
  final enabled = enabledProviderChoices(choices);
  if (enabled.isEmpty) {
    return null;
  }
  final active = activeProviderChoice(enabled, session);
  if (active != null) {
    return active;
  }
  final fallbackKeys = [
    session?.provider ?? '',
  ]
      .map((value) => value.trim().toLowerCase())
      .where((value) => value.isNotEmpty);
  for (final key in fallbackKeys) {
    for (final choice in enabled) {
      final keys = [
        choice.id,
        choice.label,
        choice.provider,
      ].map((value) => value.trim().toLowerCase());
      if (keys.contains(key)) {
        return choice;
      }
    }
  }
  for (final choice in enabled) {
    if (choice.available) {
      return choice;
    }
  }
  return enabled.first;
}

bool sessionUsesProviderChoice(
  RuntimeSession? session,
  RuntimeProviderChoice choice,
) {
  final provider = session?.provider.trim().toLowerCase() ?? '';
  if (provider.isEmpty) {
    return false;
  }
  final keys = [
    choice.id,
    choice.label,
    choice.provider,
  ].map((value) => value.trim().toLowerCase());
  return keys.contains(provider);
}

/// Returns true when [route]'s provider keys match any of [choice]'s
/// provider keys. Returns false when [route] has provider keys but [choice]
/// is null or does not match, indicating the route was set under a different
/// LLM provider.
bool routeBelongsToProviderChoice(
  ChatModelRoute? route,
  RuntimeProviderChoice? choice,
) {
  if (choice == null) {
    return true;
  }
  final routeProviderKeys = <String>[
    route?.providerId ?? '',
    route?.providerLabel ?? '',
    route?.baseUrl ?? '',
  ].map((v) => v.trim().toLowerCase()).where((v) => v.isNotEmpty).toSet();
  if (routeProviderKeys.isEmpty) {
    return true;
  }
  final choiceKeys = <String>[
    choice.id,
    choice.label,
    choice.provider,
    choice.displayName,
    choice.baseUrl,
  ].map((v) => v.trim().toLowerCase()).where((v) => v.isNotEmpty);
  return choiceKeys.any(routeProviderKeys.contains);
}

ConversationDisplayMode resolveConversationDisplayMode(
  RuntimeProviderChoice? choice, {
  RuntimeSession? session,
}) {
  // The chat conversation UI now uses the Codex provider's display contract as
  // the provider-independent standard. Provider-specific stream parsers can
  // still normalize incoming events before they become ConversationElement
  // instances, but once the Flutter conversation adapter renders a turn it
  // should use one consistent grouping/interface for every provider.
  return ConversationDisplayMode.codex;
}

List<String> composerModelChoices(
  RuntimeSession? session,
  List<RuntimeProviderChoice> choices,
  List<String> providerModels, {
  ChatModelRoute? activeRoute,
}) {
  final active = activeProviderChoiceForRoute(choices, session, activeRoute);

  // Exclude the route's model when it was set under a different provider.
  // This prevents the composer from auto-selecting a model that doesn't
  // belong to the currently active LLM provider.
  final routeModelBelongsToProvider =
      _routeModelBelongsToProviderChoice(activeRoute, active);

  final values = <String>[
    routeModelBelongsToProvider ? (activeRoute?.model ?? '') : '',
    ...providerModels,
    active?.model ?? '',
  ];
  final seen = <String>{};
  final models = <String>[];
  for (final value in values) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      continue;
    }
    final key = trimmed.toLowerCase();
    if (seen.add(key)) {
      models.add(trimmed);
    }
  }
  return models;
}

/// Returns true when [activeRoute] belongs to [choice] or [choice] is null.
/// Used to filter out stale model references that were set under a different
/// LLM provider.
bool _routeModelBelongsToProviderChoice(
  ChatModelRoute? activeRoute,
  RuntimeProviderChoice? choice,
) {
  if (activeRoute == null || choice == null) {
    return true;
  }
  final routeProviderKeys = <String>[
    activeRoute.providerId,
    activeRoute.providerLabel,
    activeRoute.baseUrl,
  ].map((v) => v.trim().toLowerCase()).where((v) => v.isNotEmpty);
  if (routeProviderKeys.isEmpty) {
    return false;
  }
  final choiceKeys = <String>[
    choice.id,
    choice.label,
    choice.provider,
    choice.displayName,
    choice.baseUrl,
  ].map((v) => v.trim().toLowerCase()).where((v) => v.isNotEmpty);
  return choiceKeys.any(routeProviderKeys.contains);
}

RuntimeProviderChoice? activeProviderChoiceForRoute(
  List<RuntimeProviderChoice> choices,
  RuntimeSession? session,
  ChatModelRoute? activeRoute,
) {
  final routeKeys = [
    activeRoute?.providerId ?? '',
    activeRoute?.providerLabel ?? '',
    activeRoute?.baseUrl ?? '',
  ]
      .map((value) => value.trim().toLowerCase())
      .where((value) => value.isNotEmpty)
      .toSet();
  if (routeKeys.isNotEmpty) {
    for (final choice in choices) {
      if (!choice.enabled) {
        continue;
      }
      final choiceKeys = [
        choice.id,
        choice.label,
        choice.provider,
        choice.displayName,
        choice.baseUrl,
      ]
          .map((value) => value.trim().toLowerCase())
          .where((value) => value.isNotEmpty);
      if (choiceKeys.any(routeKeys.contains)) {
        return choice;
      }
    }
  }
  return activeProviderChoice(choices, session);
}

List<RuntimeProviderChoice> markActiveProviderChoice(
  List<RuntimeProviderChoice> choices,
  String activeId,
) {
  final normalized = activeId.trim().toLowerCase();
  return [
    for (final choice in choices)
      choice.copyWith(
        active: [
          choice.id,
          choice.label,
          choice.provider,
        ].map((value) => value.trim().toLowerCase()).contains(normalized),
      ),
  ];
}
