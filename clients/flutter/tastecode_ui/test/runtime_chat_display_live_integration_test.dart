import 'dart:async';
import 'dart:io' as io;

import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

/// Opt-in integration coverage for the real Go runtime chat display pipeline.
///
/// Run against a local runtime with:
///
/// ```sh
/// TASTECODE_LIVE_RUNTIME_URL=http://127.0.0.1:8765 \
/// TASTECODE_LIVE_RUNTIME_CWD=/path/to/workspace \
/// flutter test test/runtime_chat_display_live_integration_test.dart
/// ```
///
/// The test intentionally does not start the Go server itself. That keeps normal
/// CI deterministic and lets developers point the Flutter client at the same
/// runtime binary used by the desktop app.
void main() {
  final runtimeUrl =
      io.Platform.environment['TASTECODE_LIVE_RUNTIME_URL'] ?? '';
  final runtimeCwd =
      io.Platform.environment['TASTECODE_LIVE_RUNTIME_CWD'] ?? '';
  final prompt = io.Platform.environment['TASTECODE_LIVE_RUNTIME_PROMPT'] ??
      'Integration test: reply with exactly "DISPLAY-DEDUPE-OK" and no markdown.';
  final modelRoute = _liveRuntimeModelRoute();
  final enabled = runtimeUrl.trim().isNotEmpty;

  group('real Go runtime chat display integration', () {
    test(
      'streamed turn, history hydration, and display state do not duplicate visible chat rows',
      () async {
        final cwd = runtimeCwd.isNotEmpty
            ? runtimeCwd
            : io.Directory.systemTemp
                .createTempSync('tastecode-live-chat-')
                .path;
        final api = TasteCodeApi(baseUrl: runtimeUrl);
        addTearDown(api.dispose);

        final created = await api.createProjectChat(
          cwd: cwd,
          title: 'Flutter display dedupe integration',
        );
        final chatId = canonicalChatHistoryId(created.chatId);
        expect(chatId, isNotEmpty);

        final events = <RuntimeEvent>[];
        await for (final event in api
            .streamTurn(
              prompt,
              chatId: chatId,
              workspaceRoot: cwd,
              modelRoute: modelRoute,
            )
            .timeout(const Duration(minutes: 2))) {
          events.add(event);
          if (event.type == 'done' || event.type == 'error') {
            break;
          }
        }
        expect(
          events.where((event) => event.type == 'error'),
          isEmpty,
          reason: 'Go runtime returned stream error events: $events',
        );

        final hydrated = (await api.fetchProjectChatConversation(
          chatId,
          cwd: cwd,
          full: true,
        ))
            .toChatConversation(workspacePath: cwd);
        final display = (await api.fetchChatDisplayState(chatId, cwd: cwd))
            .toChatConversation(
          title: hydrated.title,
          fallbackWorkspacePath: cwd,
        );

        _expectNoDuplicateVisibleConversationRows(hydrated);
        _expectNoDuplicateVisibleConversationRows(display);

        expect(
          hydrated.messages
              .where((message) => message.role == MessageRole.user),
          hasLength(1),
        );
        expect(
          display.messages.where((message) => message.role == MessageRole.user),
          hasLength(1),
        );
        expect(
          display.messages
              .where((message) => message.role == MessageRole.assistant)
              .length,
          lessThanOrEqualTo(1),
          reason:
              'A completed one-turn chat must render only one assistant row.',
        );

        final reconciled = reconcileRefreshedChatInPlace(
          hydrated,
          display,
          backendRunning: display.busy,
        );
        expect(reconciled, same(hydrated));
        _expectNoDuplicateVisibleConversationRows(reconciled);
        expect(
          reconciled.messages
              .where((message) => message.role == MessageRole.user),
          hasLength(1),
        );
        expect(
          reconciled.messages
              .where((message) => message.role == MessageRole.assistant)
              .length,
          lessThanOrEqualTo(1),
        );
      },
      skip: enabled
          ? false
          : 'Set TASTECODE_LIVE_RUNTIME_URL to run against the real Go runtime.',
      timeout: const Timeout(Duration(minutes: 3)),
    );
  });
}

ChatModelRoute _liveRuntimeModelRoute() {
  final providerId =
      io.Platform.environment['TASTECODE_LIVE_RUNTIME_PROVIDER_ID'] ?? '';
  final providerLabel =
      io.Platform.environment['TASTECODE_LIVE_RUNTIME_PROVIDER_LABEL'] ??
          providerId;
  final model = io.Platform.environment['TASTECODE_LIVE_RUNTIME_MODEL'] ?? '';
  final baseUrl =
      io.Platform.environment['TASTECODE_LIVE_RUNTIME_PROVIDER_BASE_URL'] ?? '';
  final toolCallParser =
      io.Platform.environment['TASTECODE_LIVE_RUNTIME_TOOL_CALL_PARSER'] ?? '';
  if (providerId.trim().isEmpty &&
      providerLabel.trim().isEmpty &&
      model.trim().isEmpty &&
      baseUrl.trim().isEmpty &&
      toolCallParser.trim().isEmpty) {
    return ChatModelRoute.empty;
  }
  return ChatModelRoute(
    providerId: providerId,
    providerLabel: providerLabel,
    model: model,
    baseUrl: baseUrl,
    toolCallParser: toolCallParser,
  );
}

void _expectNoDuplicateVisibleConversationRows(ChatConversation conversation) {
  final seenStableKeys = <String>{};
  final seenVisibleRows = <String>{};
  for (final message in conversation.messages) {
    final visibleText = chatEndUserDisplayText(message.text).trim();
    if (visibleText.isEmpty && message.tools.isEmpty && message.asks.isEmpty) {
      continue;
    }

    final stableKey = message.id.trim().isNotEmpty
        ? '${message.role.name}:id:${message.id}'
        : message.seq > 0
            ? '${message.role.name}:seq:${message.seq}'
            : '';
    if (stableKey.isNotEmpty) {
      expect(
        seenStableKeys.add(stableKey),
        isTrue,
        reason: 'Duplicate stable message identity $stableKey in '
            '${conversation.messages.map((message) => '${message.role.name}:${message.id}:${message.seq}:${message.text}').toList()}',
      );
    }

    final visibleKey = '${message.role.name}:$visibleText';
    expect(
      seenVisibleRows.add(visibleKey),
      isTrue,
      reason: 'Duplicate visible chat row $visibleKey in '
          '${conversation.messages.map((message) => '${message.role.name}:${message.text}').toList()}',
    );
  }
}
