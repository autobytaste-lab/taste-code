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
        expect(
          decision.conversationUpdateScope,
          ChatPerformanceConversationUpdateScope.full,
          reason: kind.name,
        );
        expect(decision.notifyActiveTurn, isFalse, reason: kind.name);
        expect(decision.notifySummaries, isTrue, reason: kind.name);
      }
    });

    test('high-pressure active text uses active turn update scope', () {
      const governor = ChatPerformanceGovernor();
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-active-text',
        messageCount: 41,
        userMessageCount: 21,
        assistantMessageCount: 20,
        totalRetainedTextChars: 64000,
        activeAssistantTextChars: 24000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 2048,
        hydratedConversationCount: 1,
        cachedSummaryCount: 2,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 36,
      );

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.text,
        chatActive: true,
        userNearBottom: true,
      );

      expect(decision.policy.pressure,
          ChatPerformancePressure.streamingHighPressure);
      expect(decision.conversationUpdateScope,
          ChatPerformanceConversationUpdateScope.activeTurn);
      expect(decision.notifyActiveConversation, isFalse);
      expect(decision.notifyActiveTurn, isTrue);
      expect(decision.notifySummaries, isFalse);
      expect(decision.scrollAction, ChatPerformanceScrollAction.coalesce);
    });

    test('normal active text still uses active turn update scope', () {
      const governor = ChatPerformanceGovernor();
      const snapshot = ChatPerformanceSnapshot.empty(
        activeChatId: 'chat-normal-active-text',
      );

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.text,
        chatActive: true,
        userNearBottom: true,
      );

      expect(decision.policy.pressure, ChatPerformancePressure.normal);
      expect(decision.streamFlushDelay, const Duration(milliseconds: 16));
      expect(decision.conversationUpdateScope,
          ChatPerformanceConversationUpdateScope.activeTurn);
      expect(decision.notifyActiveConversation, isFalse);
      expect(decision.notifyActiveTurn, isTrue);
      expect(decision.notifySummaries, isFalse);
      expect(decision.scrollAction, ChatPerformanceScrollAction.followNow);
    });

    test('high-pressure active context uses active turn update scope', () {
      const governor = ChatPerformanceGovernor();
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-active-context',
        messageCount: 72,
        userMessageCount: 36,
        assistantMessageCount: 36,
        totalRetainedTextChars: 180000,
        activeAssistantTextChars: 48000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 0,
        hydratedConversationCount: 1,
        cachedSummaryCount: 2,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 36,
      );

      final decision = governor.evaluate(
        snapshot,
        eventKind: chatPerformanceEventKindForRuntimeType('context'),
        chatActive: true,
        userNearBottom: true,
      );

      expect(decision.policy.pressure,
          ChatPerformancePressure.streamingHighPressure);
      expect(decision.conversationUpdateScope,
          ChatPerformanceConversationUpdateScope.activeTurn);
      expect(decision.notifyActiveConversation, isFalse);
      expect(decision.notifyActiveTurn, isTrue);
      expect(decision.notifySummaries, isFalse);
    });
  });
}
