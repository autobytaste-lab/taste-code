import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('ChatPerformanceSnapshot', () {
    test('fromChat counts messages and retained text without content', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Private title')
        ..busy = true
        ..queuedInputs = [
          QueuedChatInput(
            id: 1,
            input: 'secret queued input',
            displayText: 'secret queued display',
            attachments: const [],
          ),
        ];
      chat.messages.add(ChatMessage.user('secret user prompt'));
      final assistant = ChatMessage.assistant('secret assistant response');
      chat.messages.add(assistant);
      chat.activeAssistant = assistant;

      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        pendingStreamTextChars: 7,
        hydratedConversationCount: 2,
        cachedSummaryCount: 5,
      );

      expect(snapshot.activeChatId, 'chat-1');
      expect(snapshot.messageCount, 2);
      expect(snapshot.userMessageCount, 1);
      expect(snapshot.assistantMessageCount, 1);
      expect(
        snapshot.totalRetainedTextChars,
        'secret user prompt'.length + 'secret assistant response'.length,
      );
      expect(snapshot.activeAssistantTextChars,
          'secret assistant response'.length);
      expect(snapshot.queuedInputCount, 1);
      expect(snapshot.busy, isTrue);
      expect(snapshot.pendingStreamTextChars, 7);
      expect(snapshot.hydratedConversationCount, 2);
      expect(snapshot.cachedSummaryCount, 5);

      final logLine = snapshot.toLogFields().toString();
      expect(logLine, isNot(contains('secret')));
      expect(logLine, contains('totalRetainedTextChars'));
    });

    test('empty creates a zero-count snapshot', () {
      const snapshot = ChatPerformanceSnapshot.empty(
        activeChatId: 'empty-chat',
        hydratedConversationCount: 0,
        cachedSummaryCount: 1,
      );

      expect(snapshot.activeChatId, 'empty-chat');
      expect(snapshot.messageCount, 0);
      expect(snapshot.userMessageCount, 0);
      expect(snapshot.assistantMessageCount, 0);
      expect(snapshot.totalRetainedTextChars, 0);
      expect(snapshot.activeAssistantTextChars, 0);
      expect(snapshot.queuedInputCount, 0);
      expect(snapshot.busy, isFalse);
      expect(snapshot.pendingStreamTextChars, 0);
      expect(snapshot.cachedSummaryCount, 1);
    });

    test('fromChat carries store-level aggregate counts', () {
      final chat = ChatConversation(id: 'chat-store', title: 'Store');
      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        hydratedConversationCount: 3,
        cachedSummaryCount: 8,
      );

      expect(snapshot.hydratedConversationCount, 3);
      expect(snapshot.cachedSummaryCount, 8);
      expect(snapshot.toLogFields()['hydratedConversationCount'], 3);
      expect(snapshot.toLogFields()['cachedSummaryCount'], 8);
    });

    test('fromChat records render pressure fields without content', () {
      final chat = ChatConversation(id: 'chat-pressure', title: 'Pressure')
        ..busy = true;
      chat.messages.add(ChatMessage.user('secret prompt'));
      final assistant = ChatMessage.assistant('## Heading\n\n- secret item');
      chat.messages.add(assistant);
      chat.activeAssistant = assistant;

      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        pendingStreamTextChars: 11,
        hydratedConversationCount: 4,
        cachedSummaryCount: 9,
        visibleMessageCountEstimate: 2,
        markdownBlockCountEstimate: 3,
      );

      expect(snapshot.visibleMessageCountEstimate, 2);
      expect(snapshot.markdownBlockCountEstimate, 3);
      expect(snapshot.toLogFields()['visibleMessageCountEstimate'], 2);
      expect(snapshot.toLogFields()['markdownBlockCountEstimate'], 3);
      expect(snapshot.toLogFields().toString(), isNot(contains('secret')));
    });

    test('fromChat estimates visible messages and rich markdown pressure', () {
      final chat = ChatConversation(id: 'chat-estimates', title: 'Private')
        ..busy = true;
      for (var i = 0; i < 36; i += 1) {
        chat.messages.add(ChatMessage.user('prompt $i'));
        final assistant = ChatMessage.assistant('''
## Heading $i

- item one
- item two

~~~dart
void main() {}
~~~
''');
        assistant.markTurnDone();
        chat.messages.add(assistant);
      }
      final active = ChatMessage.assistant('''
## Streaming

- live item
- another item

| A | B |
| - | - |
| 1 | 2 |
''', turnDone: false);
      chat.messages.add(active);
      chat.activeAssistant = active;

      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        pendingStreamTextChars: 512,
        hydratedConversationCount: 2,
        cachedSummaryCount: 4,
      );

      expect(snapshot.messageCount, 73);
      expect(snapshot.visibleMessageCountEstimate, 40);
      expect(snapshot.markdownBlockCountEstimate, greaterThanOrEqualTo(37));
      expect(snapshot.toLogFields().toString(), isNot(contains('Streaming')));
      expect(snapshot.toLogFields().toString(), isNot(contains('item one')));
    });

    test('fromChat accepts explicit pressure estimates for widget callers', () {
      final chat = ChatConversation(id: 'chat-explicit', title: 'Private');
      chat.messages.add(ChatMessage.user('secret'));

      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        visibleMessageCountEstimate: 12,
        markdownBlockCountEstimate: 9,
      );

      expect(snapshot.visibleMessageCountEstimate, 12);
      expect(snapshot.markdownBlockCountEstimate, 9);
      expect(snapshot.toLogFields().toString(), isNot(contains('secret')));
    });
  });

  group('ChatPerformancePolicy', () {
    const policy = ChatPerformancePolicy();

    test('shouldFollowStreamingOutput only follows near bottom', () {
      expect(
        policy.shouldFollowStreamingOutput(
          pixels: 900,
          maxScrollExtent: 1000,
          viewportDimension: 600,
        ),
        isTrue,
      );
      expect(
        policy.shouldFollowStreamingOutput(
          pixels: 250,
          maxScrollExtent: 1000,
          viewportDimension: 600,
        ),
        isFalse,
      );
    });

    test('classifies short idle chats as normal', () {
      const snapshot = ChatPerformanceSnapshot.empty(activeChatId: 'chat-1');

      final decision = policy.evaluate(snapshot);

      expect(decision.pressure, ChatPerformancePressure.normal);
      expect(decision.deferLatestAssistantRichContent, isFalse);
      expect(decision.relaxStreamFlushCadence, isFalse);
      expect(decision.evictInactiveDetails, isFalse);
      expect(decision.streamFlushDelay, const Duration(milliseconds: 16));
    });

    test('classifies 20 assistant turns as long conversation pressure', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-20-assistant-turns',
        messageCount: 41,
        userMessageCount: 21,
        assistantMessageCount: 20,
        totalRetainedTextChars: 64000,
        activeAssistantTextChars: 1200,
        queuedInputCount: 0,
        busy: false,
        pendingStreamTextChars: 0,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 18,
      );

      final decision = policy.evaluate(snapshot);

      expect(decision.pressure, ChatPerformancePressure.longConversation);
      expect(decision.deferLatestAssistantRichContent, isFalse);
      expect(decision.relaxStreamFlushCadence, isFalse);
    });

    test('classifies retained text pressure as long conversation', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-long',
        messageCount: 80,
        userMessageCount: 40,
        assistantMessageCount: 40,
        totalRetainedTextChars: 220000,
        activeAssistantTextChars: 0,
        queuedInputCount: 0,
        busy: false,
        pendingStreamTextChars: 0,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 24,
        markdownBlockCountEstimate: 0,
      );

      final decision = policy.evaluate(snapshot);

      expect(decision.pressure, ChatPerformancePressure.longConversation);
      expect(decision.deferLatestAssistantRichContent, isFalse);
      expect(decision.evictInactiveDetails, isFalse);
    });

    test(
        'defers rich latest assistant rendering during high-pressure streaming',
        () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-stream',
        messageCount: 90,
        userMessageCount: 45,
        assistantMessageCount: 45,
        totalRetainedTextChars: 260000,
        activeAssistantTextChars: 65000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 4096,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 28,
        markdownBlockCountEstimate: 45,
      );

      final decision = policy.evaluate(snapshot);

      expect(decision.pressure, ChatPerformancePressure.streamingHighPressure);
      expect(decision.deferLatestAssistantRichContent, isTrue);
      expect(decision.relaxStreamFlushCadence, isTrue);
      expect(decision.streamFlushDelay, const Duration(milliseconds: 96));
      expect(decision.evictInactiveDetails, isFalse);
    });

    test('classifies 30-50 assistant streaming loops as high pressure', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-loop',
        messageCount: 72,
        userMessageCount: 36,
        assistantMessageCount: 36,
        totalRetainedTextChars: 90000,
        activeAssistantTextChars: 18000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 1536,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 36,
      );

      final decision = policy.evaluate(snapshot);

      expect(decision.pressure, ChatPerformancePressure.streamingHighPressure);
      expect(decision.deferLatestAssistantRichContent, isTrue);
      expect(decision.relaxStreamFlushCadence, isTrue);
      expect(decision.streamFlushDelay, const Duration(milliseconds: 96));
    });

    test('classifies 30-50 assistant completed loops as long conversation', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-loop-complete',
        messageCount: 72,
        userMessageCount: 36,
        assistantMessageCount: 36,
        totalRetainedTextChars: 90000,
        activeAssistantTextChars: 0,
        queuedInputCount: 0,
        busy: false,
        pendingStreamTextChars: 0,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 36,
      );

      final decision = policy.evaluate(snapshot);

      expect(decision.pressure, ChatPerformancePressure.longConversation);
      expect(decision.deferLatestAssistantRichContent, isFalse);
      expect(decision.relaxStreamFlushCadence, isFalse);
    });

    test('classifies too many hydrated details as multi-chat pressure', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-many',
        messageCount: 8,
        userMessageCount: 4,
        assistantMessageCount: 4,
        totalRetainedTextChars: 1200,
        activeAssistantTextChars: 0,
        queuedInputCount: 0,
        busy: false,
        pendingStreamTextChars: 0,
        hydratedConversationCount: 5,
        cachedSummaryCount: 12,
        visibleMessageCountEstimate: 8,
        markdownBlockCountEstimate: 0,
      );

      final decision = policy.evaluate(snapshot);

      expect(decision.pressure, ChatPerformancePressure.multiChatPressure);
      expect(decision.deferLatestAssistantRichContent, isFalse);
      expect(decision.evictInactiveDetails, isTrue);
    });

    test('toLogFields contains policy state without message content', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-secret',
        messageCount: 100,
        userMessageCount: 50,
        assistantMessageCount: 50,
        totalRetainedTextChars: 300000,
        activeAssistantTextChars: 80000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 8192,
        hydratedConversationCount: 4,
        cachedSummaryCount: 9,
        visibleMessageCountEstimate: 25,
        markdownBlockCountEstimate: 50,
      );

      final fields = policy.evaluate(snapshot).toLogFields();

      expect(fields['pressure'], 'streamingHighPressure');
      expect(fields['deferLatestAssistantRichContent'], true);
      expect(fields['streamFlushDelayMs'], 96);
      expect(fields.toString(), isNot(contains('secret prompt')));
    });
  });

  group('app streaming policy inputs', () {
    test('estimated snapshot for active long loop drives relaxed cadence', () {
      final chat = ChatConversation(id: 'chat-app-loop', title: 'Loop')
        ..busy = true;
      for (var i = 0; i < 36; i += 1) {
        chat.messages.add(ChatMessage.user('prompt $i'));
        final done = ChatMessage.assistant('## Done $i\n\n- result');
        done.markTurnDone();
        chat.messages.add(done);
      }
      final active =
          ChatMessage.assistant('## Active\n\n- streaming', turnDone: false);
      chat.messages.add(active);
      chat.activeAssistant = active;

      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        pendingStreamTextChars: 1536,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
      );
      const governor = ChatPerformanceGovernor(
        policy: ChatPerformancePolicy(
          normalStreamFlushDelay: Duration(milliseconds: 16),
          relaxedStreamFlushDelay: Duration(milliseconds: 96),
        ),
      );

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.text,
        chatActive: true,
        userNearBottom: true,
      );

      expect(snapshot.visibleMessageCountEstimate, 40);
      expect(snapshot.markdownBlockCountEstimate, greaterThanOrEqualTo(36));
      expect(decision.streamFlushDelay, const Duration(milliseconds: 96));
      expect(decision.policy.deferLatestAssistantRichContent, isTrue);
      expect(decision.scrollAction, ChatPerformanceScrollAction.coalesce);
    });
  });

  group('chatPerformanceEventKindForRuntimeType', () {
    test('classifies runtime event types by urgency', () {
      expect(chatPerformanceEventKindForRuntimeType('text'),
          ChatPerformanceEventKind.text);
      expect(chatPerformanceEventKindForRuntimeType('reasoning'),
          ChatPerformanceEventKind.reasoning);
      expect(chatPerformanceEventKindForRuntimeType('tool'),
          ChatPerformanceEventKind.tool);
      expect(chatPerformanceEventKindForRuntimeType('ask'),
          ChatPerformanceEventKind.ask);
      expect(chatPerformanceEventKindForRuntimeType('done'),
          ChatPerformanceEventKind.done);
      expect(chatPerformanceEventKindForRuntimeType('error'),
          ChatPerformanceEventKind.error);
      expect(chatPerformanceEventKindForRuntimeType('stopped'),
          ChatPerformanceEventKind.stopped);
      expect(chatPerformanceEventKindForRuntimeType('compaction'),
          ChatPerformanceEventKind.compaction);
      expect(chatPerformanceEventKindForRuntimeType('heartbeat'),
          ChatPerformanceEventKind.heartbeat);
      expect(chatPerformanceEventKindForRuntimeType('token_speed'),
          ChatPerformanceEventKind.heartbeat);
      expect(chatPerformanceEventKindForRuntimeType('tokenSpeed'),
          ChatPerformanceEventKind.heartbeat);
      expect(chatPerformanceEventKindForRuntimeType('unknown'),
          ChatPerformanceEventKind.other);
    });
  });

  group('ChatPerformanceGovernor', () {
    const governor = ChatPerformanceGovernor(
      policy: ChatPerformancePolicy(
        normalStreamFlushDelay: Duration(milliseconds: 16),
        relaxedStreamFlushDelay: Duration(milliseconds: 96),
      ),
      maxStreamFlushDelay: Duration(milliseconds: 160),
    );

    test('active stream-only text avoids summary notifications under pressure',
        () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-active-stream-only',
        messageCount: 72,
        userMessageCount: 36,
        assistantMessageCount: 36,
        totalRetainedTextChars: 90000,
        activeAssistantTextChars: 18000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 1536,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 36,
      );

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.text,
        chatActive: true,
        userNearBottom: false,
      );

      expect(decision.notifyActiveConversation, isFalse);
      expect(decision.conversationUpdateScope,
          ChatPerformanceConversationUpdateScope.activeTurn);
      expect(decision.notifyActiveTurn, isTrue);
      expect(decision.notifySummaries, isFalse);
      expect(decision.scrollAction, ChatPerformanceScrollAction.none);
      expect(decision.streamFlushDelay, const Duration(milliseconds: 96));
    });

    test('high-pressure progress events coalesce summary work', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-progress',
        messageCount: 72,
        userMessageCount: 36,
        assistantMessageCount: 36,
        totalRetainedTextChars: 90000,
        activeAssistantTextChars: 18000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 1536,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 36,
      );

      final toolDecision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.tool,
        chatActive: true,
        userNearBottom: true,
      );
      final heartbeatDecision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.heartbeat,
        chatActive: true,
        userNearBottom: true,
      );

      expect(toolDecision.notifyActiveConversation, isFalse);
      expect(toolDecision.conversationUpdateScope,
          ChatPerformanceConversationUpdateScope.activeTurn);
      expect(toolDecision.notifyActiveTurn, isTrue);
      expect(toolDecision.notifySummaries, isFalse);
      expect(toolDecision.scrollAction, ChatPerformanceScrollAction.coalesce);
      expect(heartbeatDecision.notifyActiveConversation, isFalse);
      expect(heartbeatDecision.conversationUpdateScope,
          ChatPerformanceConversationUpdateScope.activeTurn);
      expect(heartbeatDecision.notifyActiveTurn, isTrue);
      expect(heartbeatDecision.notifySummaries, isFalse);
    });

    test('ask and terminal events remain immediate under high pressure', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-immediate',
        messageCount: 72,
        userMessageCount: 36,
        assistantMessageCount: 36,
        totalRetainedTextChars: 90000,
        activeAssistantTextChars: 18000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 1536,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 36,
      );

      for (final eventKind in [
        ChatPerformanceEventKind.ask,
        ChatPerformanceEventKind.done,
        ChatPerformanceEventKind.error,
        ChatPerformanceEventKind.stopped,
      ]) {
        final decision = governor.evaluate(
          snapshot,
          eventKind: eventKind,
          chatActive: true,
          userNearBottom: true,
        );
        expect(decision.flushPendingTextNow, isTrue, reason: eventKind.name);
        expect(decision.streamFlushDelay, Duration.zero,
            reason: eventKind.name);
        expect(decision.notifyActiveConversation, isTrue,
            reason: eventKind.name);
        expect(decision.notifySummaries, isTrue, reason: eventKind.name);
        expect(
          decision.scrollAction,
          ChatPerformanceScrollAction.followNow,
          reason: eventKind.name,
        );
      }
    });

    test('uses normal cadence for short active turns', () {
      const snapshot =
          ChatPerformanceSnapshot.empty(activeChatId: 'chat-short');

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.text,
        chatActive: true,
        userNearBottom: true,
      );

      expect(decision.policy.pressure, ChatPerformancePressure.normal);
      expect(decision.streamFlushDelay, const Duration(milliseconds: 16));
      expect(decision.flushPendingTextNow, isFalse);
      expect(decision.conversationUpdateScope,
          ChatPerformanceConversationUpdateScope.activeTurn);
      expect(decision.notifyActiveConversation, isFalse);
      expect(decision.notifyActiveTurn, isTrue);
      expect(decision.notifySummaries, isFalse);
      expect(decision.scrollAction, ChatPerformanceScrollAction.followNow);
      expect(decision.toLogFields().toString(), isNot(contains('secret')));
    });

    test('bounds high pressure streaming cadence', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-long',
        messageCount: 90,
        userMessageCount: 45,
        assistantMessageCount: 45,
        totalRetainedTextChars: 260000,
        activeAssistantTextChars: 70000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 12000,
        hydratedConversationCount: 2,
        cachedSummaryCount: 6,
        visibleMessageCountEstimate: 28,
        markdownBlockCountEstimate: 40,
      );

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.text,
        chatActive: true,
        userNearBottom: true,
      );

      expect(decision.policy.pressure,
          ChatPerformancePressure.streamingHighPressure);
      expect(decision.streamFlushDelay, const Duration(milliseconds: 96));
      expect(decision.streamFlushDelay <= const Duration(milliseconds: 160),
          isTrue);
      expect(decision.flushPendingTextNow, isFalse);
      expect(decision.notifyActiveConversation, isFalse);
      expect(decision.notifyActiveTurn, isTrue);
    });

    test('terminal events flush pending text immediately', () {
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

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.done,
        chatActive: true,
        userNearBottom: true,
      );

      expect(decision.flushPendingTextNow, isTrue);
      expect(decision.streamFlushDelay, Duration.zero);
      expect(decision.notifyActiveConversation, isTrue);
      expect(decision.notifySummaries, isTrue);
    });

    test('inactive text updates summaries but not active conversation', () {
      const snapshot =
          ChatPerformanceSnapshot.empty(activeChatId: 'chat-inactive');

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.text,
        chatActive: false,
        userNearBottom: true,
      );

      expect(decision.notifyActiveConversation, isFalse);
      expect(decision.notifySummaries, isTrue);
      expect(decision.scrollAction, ChatPerformanceScrollAction.none);
    });

    test('does not follow output when user is away from bottom', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-scroll',
        messageCount: 80,
        userMessageCount: 40,
        assistantMessageCount: 40,
        totalRetainedTextChars: 220000,
        activeAssistantTextChars: 50000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 4096,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 24,
        markdownBlockCountEstimate: 20,
      );

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.text,
        chatActive: true,
        userNearBottom: false,
      );

      expect(decision.scrollAction, ChatPerformanceScrollAction.none);
      expect(decision.notifyActiveConversation, isFalse);
      expect(decision.notifyActiveTurn, isTrue);
    });

    test(
        'high pressure near bottom coalesces scroll instead of forcing every tick',
        () {
      const governor = ChatPerformanceGovernor();
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-scroll-coalesce',
        messageCount: 90,
        userMessageCount: 45,
        assistantMessageCount: 45,
        totalRetainedTextChars: 250000,
        activeAssistantTextChars: 64000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 6000,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 30,
        markdownBlockCountEstimate: 36,
      );

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.text,
        chatActive: true,
        userNearBottom: true,
      );

      expect(decision.scrollAction, ChatPerformanceScrollAction.coalesce);
    });

    test('invalid snapshots keep active streaming updates scoped to the turn',
        () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-invalid',
        messageCount: -1,
        userMessageCount: 0,
        assistantMessageCount: 0,
        totalRetainedTextChars: -1,
        activeAssistantTextChars: -1,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: -1,
        hydratedConversationCount: -1,
        cachedSummaryCount: -1,
        visibleMessageCountEstimate: -1,
        markdownBlockCountEstimate: -1,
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
    });

    test('uses max bounded delay when policy delay is too large', () {
      const governor = ChatPerformanceGovernor(
        policy: ChatPerformancePolicy(
          relaxedStreamFlushDelay: Duration(milliseconds: 500),
        ),
        maxStreamFlushDelay: Duration(milliseconds: 160),
      );
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-bound',
        messageCount: 80,
        userMessageCount: 40,
        assistantMessageCount: 40,
        totalRetainedTextChars: 240000,
        activeAssistantTextChars: 64000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 12000,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 30,
        markdownBlockCountEstimate: 40,
      );

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.text,
        chatActive: true,
        userNearBottom: true,
      );

      expect(decision.streamFlushDelay, const Duration(milliseconds: 160));
    });
  });

  group('ConversationStore diagnostics', () {
    test('desktop and mobile cache policies use expected defaults', () {
      expect(ConversationDetailCachePolicy.forDesktop().maxHydratedInactive, 3);
      expect(ConversationDetailCachePolicy.forMobile().maxHydratedInactive, 1);
    });

    test('conversationSummaryVisibleFieldsChanged detects visible changes', () {
      final chat = ChatConversation(id: 'chat-summary', title: 'Summary')
        ..status = 'running';
      final summary = ConversationSummary.fromChat(chat, active: false);

      expect(
        conversationSummaryVisibleFieldsChanged(summary, summary.copyWith()),
        isFalse,
      );
      expect(
        conversationSummaryVisibleFieldsChanged(
          summary,
          summary.copyWith(status: 'using tools'),
        ),
        isTrue,
      );
    });

    test('activating hydrated history preserves sidebar ordering timestamps',
        () {
      final store = ConversationStore();
      final oldCreatedAt = DateTime(2026, 1, 1);
      final oldUpdatedAt = DateTime(2026, 1, 2);
      final newerCreatedAt = DateTime(2026, 1, 3);
      final newerUpdatedAt = DateTime(2026, 1, 4);
      final oldSummary = ConversationSummary(
        chatId: 'old-chat',
        title: 'Old chat',
        createdAt: oldCreatedAt,
        updatedAt: oldUpdatedAt,
        messageCount: 2,
      );
      final newerSummary = ConversationSummary(
        chatId: 'newer-chat',
        title: 'Newer chat',
        createdAt: newerCreatedAt,
        updatedAt: newerUpdatedAt,
        messageCount: 2,
      );

      store.upsertSummary(oldSummary);
      store.upsertSummary(newerSummary);
      store.activateHydrated(
        ChatConversation(
          id: 'old-chat',
          title: 'Old chat hydrated',
          createdAt: DateTime(2026, 5, 1),
        )..messages.add(ChatMessage.user('opened old chat')),
      );

      expect(store.summaryFor('old-chat')!.createdAt, oldCreatedAt);
      expect(store.summaryFor('old-chat')!.updatedAt, oldUpdatedAt);
      expect(
        sortProjectChatHistoryByCreatedDesc(
          store.summaries.values.map(ProjectChatHistoryItem.fromSummary),
        ).map((item) => item.chatId),
        ['newer-chat', 'old-chat'],
      );
    });

    test('standalone live row projection preserves existing sidebar order', () {
      final oldExisting = ProjectChatHistoryItem(
        chatId: 'old-chat',
        title: 'Old chat',
        preview: 'saved preview',
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        messageCount: 2,
        active: false,
        running: false,
        status: 'ready',
        createdAt: DateTime(2026, 1, 1),
        updatedAt: DateTime(2026, 1, 2),
      );
      final oldReplacement = ProjectChatHistoryItem(
        chatId: 'old-chat',
        title: 'Old chat hydrated',
        preview: 'opened old chat',
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        messageCount: 2,
        active: true,
        running: false,
        status: 'ready',
        createdAt: DateTime(2026, 5, 1),
        updatedAt: DateTime(2026, 5, 1),
      );
      final newer = ProjectChatHistoryItem(
        chatId: 'newer-chat',
        title: 'Newer chat',
        preview: 'newer preview',
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        messageCount: 2,
        active: false,
        running: false,
        status: 'ready',
        createdAt: DateTime(2026, 1, 3),
        updatedAt: DateTime(2026, 1, 4),
      );

      final merged = mergeProjectChatHistoryItemPreservingOrder(
        existing: oldExisting,
        replacement: oldReplacement,
      );

      expect(merged.active, isTrue);
      expect(merged.title, 'Old chat hydrated');
      expect(merged.createdAt, oldExisting.createdAt);
      expect(merged.updatedAt, oldExisting.updatedAt);
      expect(
        sortProjectChatHistoryByCreatedDesc([merged, newer])
            .map((item) => item.chatId),
        ['newer-chat', 'old-chat'],
      );
    });

    test('sidebar history order follows chat creation time', () {
      final olderButRecentlyUpdated = ProjectChatHistoryItem(
        chatId: 'older-chat',
        title: 'Older chat',
        preview: 'recent activity',
        turnCount: 2,
        userCount: 2,
        assistantCount: 2,
        messageCount: 4,
        active: true,
        running: false,
        status: 'ready',
        createdAt: DateTime(2026, 1, 1),
        updatedAt: DateTime(2026, 1, 10),
      );
      final newerCreated = ProjectChatHistoryItem(
        chatId: 'newer-chat',
        title: 'Newer chat',
        preview: 'older activity',
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        messageCount: 2,
        active: false,
        running: false,
        status: 'ready',
        createdAt: DateTime(2026, 1, 2),
        updatedAt: DateTime(2026, 1, 3),
      );

      expect(
        sortProjectChatHistoryByCreatedDesc(
          [olderButRecentlyUpdated, newerCreated],
        ).map((item) => item.chatId),
        ['newer-chat', 'older-chat'],
      );
    });

    test('conversation summary replaces New chat with first user message', () {
      final store = ConversationStore();
      final chat = ChatConversation(id: 'chat-title', title: 'New chat');

      store.upsertSummary(
        ConversationSummary(
          chatId: chat.id,
          title: 'New chat',
          preview: 'starting',
          createdAt: DateTime(2026, 1, 1),
          updatedAt: DateTime(2026, 1, 1),
        ),
      );
      chat.messages.add(ChatMessage.user('Build the dashboard page'));

      store.upsertIncrementalChatSummary(
        chat,
        active: true,
        hydrated: true,
      );

      expect(store.summaryFor(chat.id)!.title, 'Build the dashboard page');
    });

    test('history refresh keeps existing rows missing from a partial reload',
        () {
      final old = ProjectChatHistoryItem(
        chatId: 'old-chat',
        title: 'Old chat',
        preview: 'old preview',
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        messageCount: 2,
        active: false,
        running: false,
        status: 'ready',
        createdAt: DateTime(2026, 1, 1),
        updatedAt: DateTime(2026, 1, 2),
      );
      final newer = ProjectChatHistoryItem(
        chatId: 'newer-chat',
        title: 'Newer chat',
        preview: 'newer preview',
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        messageCount: 2,
        active: false,
        running: false,
        status: 'ready',
        createdAt: DateTime(2026, 1, 3),
        updatedAt: DateTime(2026, 1, 4),
      );
      final refreshedOld = old.copyWith(
        title: 'Old chat refreshed',
        preview: 'fresh preview',
        createdAt: DateTime(2026, 5, 1),
        updatedAt: DateTime(2026, 5, 1),
      );

      final merged = mergeProjectChatHistoryRefresh(
        existing: [newer, old],
        refreshed: [refreshedOld],
      );

      expect(merged.map((item) => item.chatId), ['newer-chat', 'old-chat']);
      expect(merged.last.title, 'Old chat refreshed');
      expect(merged.last.updatedAt, old.updatedAt);
    });

    test('history refresh applies archive filter to retained rows', () {
      final archived = ProjectChatHistoryItem(
        chatId: 'archived-chat',
        title: 'Archived chat',
        preview: 'archived preview',
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        messageCount: 2,
        active: false,
        running: false,
        status: 'ready',
        createdAt: DateTime(2026, 1, 1),
        updatedAt: DateTime(2026, 1, 2),
      );
      final visible = archived.copyWith(
        chatId: 'visible-chat',
        sessionGroupId: 'visible-chat',
        title: 'Visible chat',
      );

      final merged = mergeProjectChatHistoryRefresh(
        existing: [archived, visible],
        refreshed: const [],
        archivedIds: {'archived-chat'},
      );

      expect(merged.map((item) => item.chatId), ['visible-chat']);
    });

    test('reports cached summary and hydrated detail counts', () {
      final store = ConversationStore();
      final active = ChatConversation(id: 'active', title: 'Active');
      final inactive = ChatConversation(id: 'inactive', title: 'Inactive');

      store.activateHydrated(active);
      store.cacheHydratedDetail(ConversationDetail(chat: inactive));

      expect(store.cachedSummaryCount, 2);
      expect(store.hydratedDetailCount, 2);

      store.compact('inactive');

      expect(store.cachedSummaryCount, 2);
      expect(store.hydratedDetailCount, 1);
    });

    test('tracks inactive stream text summarized outside full details', () {
      final store = ConversationStore();

      store.applyBackgroundText(
        'background',
        'first hidden chunk',
        running: true,
        status: 'running',
        hydrated: false,
      );
      store.recordInactiveStreamTextRetention(
        receivedChars: 'first hidden chunk'.length,
        retainedChars: 0,
      );

      expect(store.summaryFor('background')?.preview, 'first hidden chunk');
      expect(store.summaryFor('background')?.running, isTrue);
      expect(
        store.inactiveStreamTextCharsReceived,
        'first hidden chunk'.length,
      );
      expect(store.inactiveStreamTextCharsRetained, 0);
      expect(store.detailFor('background'), isNull);
    });

    test(
        'evicts inactive completed large details first while preserving summaries',
        () {
      final store = ConversationStore(
        cachePolicy:
            const ConversationDetailCachePolicy(maxHydratedInactive: 1),
      );
      final active = ChatConversation(id: 'active', title: 'Active');
      final oldLarge = ChatConversation(id: 'old-large', title: 'Old Large')
        ..messages.add(ChatMessage.user('x' * 200000));
      final recentSmall =
          ChatConversation(id: 'recent-small', title: 'Recent Small')
            ..messages.add(ChatMessage.user('small'));

      store.activateHydrated(active);
      store.cacheHydratedDetail(ConversationDetail(
        chat: oldLarge,
        lastAccessedAt: DateTime(2026, 1, 1),
      ));
      store.cacheHydratedDetail(ConversationDetail(
        chat: recentSmall,
        lastAccessedAt: DateTime(2026, 1, 2),
      ));

      expect(store.detailFor('active'), isNotNull);
      expect(store.detailFor('old-large'), isNull);
      expect(store.detailFor('recent-small'), isNotNull);
      expect(store.summaryFor('old-large'), isNotNull);
      expect(store.summaryFor('old-large')!.hydrated, isFalse);
      expect(store.detailEvictionCount, 1);
    });

    test('prefers completed inactive details before incomplete details', () {
      final store = ConversationStore(
        cachePolicy:
            const ConversationDetailCachePolicy(maxHydratedInactive: 1),
      );
      final active = ChatConversation(id: 'active', title: 'Active');
      final incompleteLarge =
          ChatConversation(id: 'incomplete-large', title: 'Incomplete')
            ..status = 'thinking'
            ..messages.add(ChatMessage.user('x' * 300000));
      final completedSmall =
          ChatConversation(id: 'completed-small', title: 'Completed')
            ..status = 'ready'
            ..messages.add(ChatMessage.user('done'));

      store.activateHydrated(active);
      store.cacheHydratedDetail(ConversationDetail(
        chat: incompleteLarge,
        lastAccessedAt: DateTime(2026, 1, 1),
      ));
      store.cacheHydratedDetail(ConversationDetail(
        chat: completedSmall,
        lastAccessedAt: DateTime(2026, 1, 2),
      ));

      expect(store.detailFor('completed-small'), isNull);
      expect(store.detailFor('incomplete-large'), isNotNull);
    });

    test('does not evict running queued or waiting inactive chats', () {
      final store = ConversationStore(
        cachePolicy:
            const ConversationDetailCachePolicy(maxHydratedInactive: 0),
      );
      final active = ChatConversation(id: 'active', title: 'Active');
      final running = ChatConversation(id: 'running', title: 'Running')
        ..busy = true;
      final queued = ChatConversation(id: 'queued', title: 'Queued')
        ..queuedInputs = [
          QueuedChatInput(
            id: 1,
            input: 'queued secret',
            displayText: 'queued display',
            attachments: const [],
          ),
        ];
      final waiting = ChatConversation(id: 'waiting', title: 'Waiting')
        ..status = 'waiting';

      store.activateHydrated(active);
      store.cacheHydratedDetail(ConversationDetail(chat: running));
      store.cacheHydratedDetail(ConversationDetail(chat: queued));
      store.cacheHydratedDetail(ConversationDetail(chat: waiting));

      expect(store.detailFor('running'), isNotNull);
      expect(store.detailFor('queued'), isNotNull);
      expect(store.detailFor('waiting'), isNotNull);
      expect(store.detailEvictionCount, 0);
    });

    test('excludes protected hydrating chats from inactive cache budget', () {
      final store = ConversationStore(
        cachePolicy:
            const ConversationDetailCachePolicy(maxHydratedInactive: 1),
      );
      final active = ChatConversation(id: 'active', title: 'Active');
      final hydrating = ChatConversation(id: 'hydrating', title: 'Hydrating')
        ..status = 'ready';
      final retained = ChatConversation(id: 'retained', title: 'Retained')
        ..status = 'ready'
        ..messages.add(ChatMessage.user('small'));
      final evicted = ChatConversation(id: 'evicted', title: 'Evicted')
        ..status = 'ready'
        ..messages.add(ChatMessage.user('x' * 1000));

      store.activateHydrated(active);
      store.setProtectedDetails({'hydrating'});
      store.cacheHydratedDetail(ConversationDetail(
        chat: hydrating,
        lastAccessedAt: DateTime(2026, 1, 1),
      ));
      store.cacheHydratedDetail(ConversationDetail(
        chat: retained,
        lastAccessedAt: DateTime(2026, 1, 3),
      ));
      store.cacheHydratedDetail(ConversationDetail(
        chat: evicted,
        lastAccessedAt: DateTime(2026, 1, 2),
      ));

      expect(store.detailFor('hydrating'), isNotNull);
      expect(store.detailFor('retained'), isNotNull);
      expect(store.detailFor('evicted'), isNull);
      expect(store.hydratedDetailCount, 3);
      expect(store.protectedDetailIds, contains('hydrating'));
    });

    test('enforceCachePressure evicts inactive details only under pressure',
        () {
      final store = ConversationStore(
        cachePolicy:
            const ConversationDetailCachePolicy(maxHydratedInactive: 1),
      );
      final active = ChatConversation(id: 'active', title: 'Active');
      final old = ChatConversation(id: 'old', title: 'Old')
        ..messages.add(ChatMessage.user('old text'));

      store.activateHydrated(active);
      store.cacheHydratedDetail(ConversationDetail(
        chat: old,
        lastAccessedAt: DateTime(2026, 1, 1),
      ));

      // Simulate a later active-chat switch that leaves the previous active
      // detail cached; this creates inactive pressure without adding a new
      // detail through the auto-compacting cache path.
      store.activeChatId = 'recent';
      final before = store.detailEvictionCount;
      store.enforceCachePressure(activeChatId: 'recent', highPressure: false);

      expect(store.detailEvictionCount, before);
      expect(store.detailFor('active'), isNotNull);
      expect(store.detailFor('old'), isNotNull);

      store.enforceCachePressure(activeChatId: 'recent', highPressure: true);

      expect(store.detailEvictionCount, greaterThan(before));
      expect(store.detailFor('old'), isNull);
      expect(store.detailFor('active'), isNotNull);
      expect(store.summaryFor('old'), isNotNull);
      expect(store.summaryFor('old')!.hydrated, isFalse);
    });
  });

  group('ChatPerformanceProbe', () {
    test('disabled probe ignores counters and snapshots', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: false,
        logSink: logs.add,
      );

      probe.recordHomeBuild();
      probe.recordConversationSurfaceBuild(messageCount: 3);
      probe.recordMessageBuild(role: MessageRole.user, index: 0, visible: true);
      probe.recordActiveConversationRevision();
      probe.recordStreamTextFlush(
        const ChatPerformanceSnapshot.empty(activeChatId: 'chat-1'),
      );
      probe.recordScrollToBottom(immediate: true, scheduledAlready: false);
      probe.recordInactiveStreamTextRetention(
        receivedChars: 24,
        retainedChars: 0,
      );
      probe.recordHydrationBufferedEvent(
        chatId: 'chat-1',
        eventType: 'text',
        seq: 4,
        bufferedCount: 1,
      );
      probe.recordHydrationReplay(
        chatId: 'chat-1',
        loadedThroughSeq: 3,
        bufferedCount: 1,
        replayedCount: 1,
        skippedCount: 0,
      );
      probe.emitCheckpoint(
        'manual',
        const ChatPerformanceSnapshot.empty(activeChatId: 'chat-1'),
      );

      expect(probe.counters.homeBuilds, 0);
      expect(probe.counters.conversationSurfaceBuilds, 0);
      expect(probe.counters.messageBuilds, 0);
      expect(probe.counters.inactiveStreamTextCharsReceived, 0);
      expect(probe.lastSnapshot, isNull);
      expect(logs, isEmpty);
    });

    test('enabled probe counts events and emits throttled logs', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: true,
        logSink: logs.add,
        logEvery: 2,
      );
      const snapshot = ChatPerformanceSnapshot.empty(activeChatId: 'chat-1');

      probe.recordHomeBuild();
      probe.recordConversationSurfaceBuild(messageCount: 4);
      probe.recordMessageBuild(
          role: MessageRole.assistant, index: 1, visible: true);
      probe.recordActiveConversationRevision();
      probe.recordStreamTextFlush(snapshot);
      probe.recordScrollToBottom(immediate: false, scheduledAlready: false);
      probe.recordScrollToBottom(immediate: true, scheduledAlready: true);
      probe.recordInactiveStreamTextRetention(
        receivedChars: 30,
        retainedChars: 0,
      );
      probe.emitCheckpoint('manual', snapshot);

      expect(probe.counters.homeBuilds, 1);
      expect(probe.counters.conversationSurfaceBuilds, 1);
      expect(probe.counters.messageBuilds, 1);
      expect(probe.counters.activeConversationRevisions, 1);
      expect(probe.counters.streamTextFlushes, 1);
      expect(probe.counters.scrollToBottomRequests, 2);
      expect(probe.counters.skippedScrollToBottomRequests, 1);
      expect(probe.counters.inactiveStreamTextCharsReceived, 30);
      expect(probe.counters.inactiveStreamTextCharsRetained, 0);
      expect(probe.counters.hydrationBufferedEvents, 0);
      expect(probe.counters.hydrationReplayedEvents, 0);
      expect(probe.counters.hydrationSkippedEvents, 0);
      expect(probe.lastSnapshot, snapshot);
      expect(logs, hasLength(9));
      expect(logs.join('\n'), contains('homeBuild'));
      expect(logs.join('\n'), contains('conversationSurfaceBuild'));
      expect(logs.join('\n'), contains('messageBuild role=assistant index=1'));
      expect(logs.join('\n'), contains('activeConversationRevision'));
      expect(logs.join('\n'), contains('streamTextFlush'));
      expect(logs.join('\n'), contains('scrollToBottom'));
      expect(logs.join('\n'), contains('inactiveStreamTextRetention'));
      expect(logs.join('\n'), contains('checkpoint:manual'));
      expect(logs.join('\n'), isNot(contains('secret')));
    });

    test('message build logs include role and index but not message text', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: true,
        logSink: logs.add,
        logEvery: 1,
      );

      probe.recordMessageBuild(
        role: MessageRole.user,
        index: 42,
        visible: true,
      );

      expect(probe.counters.messageBuilds, 1);
      expect(logs.single, contains('role=user'));
      expect(logs.single, contains('index=42'));
      expect(logs.single, isNot(contains('secret')));
    });

    test('enabled probe records active inactive and panel pressure counters',
        () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: true,
        logSink: logs.add,
        logEvery: 1,
      );
      const snapshot = ChatPerformanceSnapshot.empty(activeChatId: 'chat-1');

      probe.recordChatEvent(chatId: 'chat-1', active: true, eventType: 'text');
      probe.recordChatEvent(chatId: 'chat-2', active: false, eventType: 'tool');
      probe.recordSummaryRevision(reason: 'status');
      probe.recordSidebarBuild(projectCount: 2, historyCount: 10);
      probe.recordRightPanelBuild(tabCount: 4, selectedMode: 'review');
      probe.recordMarkdownPressure(
        chatId: 'chat-1',
        textLength: 5000,
        blockCount: 12,
        cacheHit: false,
      );
      probe.recordHistoryHydration(
        chatId: 'chat-1',
        messageCount: 25,
        retainedTextChars: 12000,
        duration: const Duration(milliseconds: 240),
      );
      probe.recordScrollToBottom(
        immediate: true,
        scheduledAlready: true,
        throttled: true,
      );
      probe.recordStreamTextFlush(snapshot, active: false, chatId: 'chat-2');

      expect(probe.counters.activeChatEvents, 1);
      expect(probe.counters.inactiveChatEvents, 1);
      expect(probe.counters.summaryRevisions, 1);
      expect(probe.counters.sidebarBuilds, 1);
      expect(probe.counters.rightPanelBuilds, 1);
      expect(probe.counters.markdownPressureSamples, 1);
      expect(probe.counters.historyHydrations, 1);
      expect(probe.counters.throttledScrollToBottomRequests, 1);
      expect(probe.counters.inactiveStreamTextFlushes, 1);
      expect(logs.join('\\n'), contains('chatEvent active=true type=text'));
      expect(logs.join('\\n'), contains('historyHydration'));
      expect(logs.join('\\n'), isNot(contains('secret')));
    });

    test('records hydration buffer and replay boundaries without content', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: true,
        logSink: logs.add,
        logEvery: 1,
      );

      probe.recordHydrationBufferedEvent(
        chatId: 'chat-1',
        eventType: 'text',
        seq: 10,
        bufferedCount: 1,
      );
      probe.recordHydrationBufferedEvent(
        chatId: 'chat-1',
        eventType: 'done',
        seq: 11,
        bufferedCount: 2,
      );
      probe.recordHydrationReplay(
        chatId: 'chat-1',
        loadedThroughSeq: 10,
        bufferedCount: 2,
        replayedCount: 1,
        skippedCount: 1,
      );

      expect(probe.counters.hydrationBufferedEvents, 2);
      expect(probe.counters.hydrationReplayedEvents, 1);
      expect(probe.counters.hydrationSkippedEvents, 1);
      expect(logs.join('\n'), contains('hydrationBufferedEvent'));
      expect(logs.join('\n'), contains('hydrationReplay'));
      expect(logs.join('\n'), contains('loadedThroughSeq=10'));
      expect(logs.join('\n'), isNot(contains('secret')));
    });

    test('records policy decisions without content', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: true,
        logSink: logs.add,
        logEvery: 1,
      );
      const decision = ChatPerformanceDecision(
        pressure: ChatPerformancePressure.streamingHighPressure,
        deferLatestAssistantRichContent: true,
        relaxStreamFlushCadence: true,
        evictInactiveDetails: false,
        streamFlushDelay: Duration(milliseconds: 96),
      );

      probe.recordPolicyDecision(decision);

      expect(probe.counters.policyDecisions, 1);
      expect(probe.counters.cheapStreamingRenderActivations, 1);
      expect(logs.single, contains('policyDecision'));
      expect(logs.single, contains('pressure=streamingHighPressure'));
      expect(logs.single, isNot(contains('secret')));
    });

    test('stream flush records active and inactive separately', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: true,
        logSink: logs.add,
        logEvery: 1,
      );
      const snapshot =
          ChatPerformanceSnapshot.empty(activeChatId: 'chat-active');

      probe.recordStreamTextFlush(snapshot,
          active: true, chatId: 'chat-active');
      probe.recordStreamTextFlush(
        snapshot,
        active: false,
        chatId: 'chat-inactive',
      );

      expect(probe.counters.streamTextFlushes, 2);
      expect(probe.counters.activeStreamTextFlushes, 1);
      expect(probe.counters.inactiveStreamTextFlushes, 1);
      expect(logs.join('\n'), contains('active=true'));
      expect(logs.join('\n'), contains('active=false'));
    });
  });

  group('ChatMessage live preview render throttling', () {
    test('compacted raw appends do not report visible render changes', () {
      final assistant = ChatMessage.assistant('', turnDone: false);
      final firstChunk = 'a' * (kChatLiveTextPreviewMaxChars + 1);

      expect(assistant.appendLiveTextPreviewBounded(firstChunk), isTrue);
      expect(assistant.liveTextPreviewCompacted, isTrue);
      final compactedRevision = assistant.renderRevision;
      final compactedVisibleText = assistant.displayElements
          .where((element) => element.kind == ConversationElementKind.text)
          .map((element) => element.text)
          .join();

      expect(
          assistant.appendLiveTextPreviewBounded('small raw chunk'), isFalse);
      expect(assistant.renderRevision, compactedRevision);
      expect(
        assistant.displayElements
            .where((element) => element.kind == ConversationElementKind.text)
            .map((element) => element.text)
            .join(),
        compactedVisibleText,
      );

      expect(
        assistant.appendLiveTextPreviewBounded(
          'forced visible refresh',
          forcePreviewRefresh: true,
        ),
        isTrue,
      );
      expect(assistant.renderRevision, greaterThan(compactedRevision));
    });
  });
}
