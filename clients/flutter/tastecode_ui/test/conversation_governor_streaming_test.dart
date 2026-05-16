import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('ChatPerformanceGovernor integration contracts', () {
    test('terminal governor decisions require immediate flush', () {
      const governor = ChatPerformanceGovernor();
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-terminal',
        messageCount: 80,
        userMessageCount: 40,
        assistantMessageCount: 40,
        totalRetainedTextChars: 220000,
        activeAssistantTextChars: 50000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 8192,
        hydratedConversationCount: 1,
        cachedSummaryCount: 2,
        visibleMessageCountEstimate: 30,
        markdownBlockCountEstimate: 34,
      );

      for (final kind in [
        ChatPerformanceEventKind.ask,
        ChatPerformanceEventKind.done,
        ChatPerformanceEventKind.error,
        ChatPerformanceEventKind.stopped,
      ]) {
        final decision = governor.evaluate(
          snapshot,
          eventKind: kind,
          chatActive: true,
          userNearBottom: true,
        );

        expect(decision.flushPendingTextNow, isTrue, reason: kind.name);
        expect(decision.streamFlushDelay, Duration.zero, reason: kind.name);
        expect(decision.notifyActiveConversation, isTrue, reason: kind.name);
        expect(decision.notifySummaries, isTrue, reason: kind.name);
      }
    });
  });
}
