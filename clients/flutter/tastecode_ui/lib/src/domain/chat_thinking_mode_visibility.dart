// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../tastecode_ui.dart';

bool shouldShowChatThinkingModeMenu(
  ChatModelRoute route,
  TasteCodeUIMode uiMode,
) {
  if (uiMode != TasteCodeUIMode.defaultMode) {
    return false;
  }
  final provider = '${route.providerId} ${route.providerLabel}'.toLowerCase();
  final baseUrl = route.baseUrl.toLowerCase();
  return provider.contains('local') ||
      provider.contains('lm studio') ||
      provider.contains('lmstudio') ||
      provider.contains('vllm') ||
      baseUrl.contains('localhost') ||
      baseUrl.contains('127.0.0.1') ||
      baseUrl.contains('0.0.0.0');
}
