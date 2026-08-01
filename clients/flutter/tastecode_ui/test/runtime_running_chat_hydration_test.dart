import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('running chat hydration boundary helpers', () {
    test('hydrated detail merge keeps one active assistant row', () {
      final existing = ChatConversation(id: 'chat-1', title: 'Chat history')
        ..busy = true
        ..runningFromBackend = true
        ..loadedThroughSeq = 11
        ..activeTurnStartSeq = 10;
      final liveAssistant = ChatMessage.assistant(
        'live text',
        id: 'assistant-10',
        seq: 11,
        turnDone: false,
      );
      existing.messages.addAll([
        ChatMessage.user('Prompt', id: 'user-10', seq: 10),
        liveAssistant,
      ]);
      existing.activeAssistant = liveAssistant;

      final hydrated = ChatConversation(id: 'chat-1', title: 'Chat history')
        ..runningFromBackend = true
        ..loadedThroughSeq = 11
        ..activeTurnStartSeq = 10;
      hydrated.messages.addAll([
        ChatMessage.user('Prompt', id: 'user-10', seq: 10),
        ChatMessage.assistant('persisted partial', id: 'assistant-10', seq: 11),
      ]);

      final merged = mergeHydratedHistoryWithLiveSuffix(existing, hydrated);

      expect(
        merged.messages.where((message) => message.id == 'assistant-10'),
        hasLength(1),
      );
      expect(merged.activeAssistant, same(liveAssistant));
      expect(merged.messages.last.text, 'live text');
    });

    test('refresh keeps distinct same-seq assistant blocks instead of merging',
        () {
      final existing = ChatConversation(id: 'chat-1', title: 'Chat history')
        ..hasMoreBefore = true
        ..totalBackendMessages = 6;
      existing.messages.addAll([
        ChatMessage.user('Original prompt', id: 'user-1', seq: 1),
        ChatMessage.assistant('Old assistant answer', seq: 2, turnDone: true),
        ChatMessage.user('Follow up', id: 'user-2', seq: 3),
      ]);

      final refreshed = ChatConversation(id: 'chat-1', title: 'Chat history')
        ..busy = true
        ..runningFromBackend = true
        ..hasMoreBefore = true
        ..totalBackendMessages = 6;
      final activeAssistant = ChatMessage.assistant(
        'Current assistant answer',
        seq: 2,
        turnDone: false,
      );
      refreshed.messages.addAll([
        ChatMessage.assistant('Old assistant answer', seq: 2, turnDone: true),
        activeAssistant,
      ]);
      refreshed.activeAssistant = activeAssistant;

      final resolved = reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      final assistantTexts = resolved.messages
          .where((message) => message.role == MessageRole.assistant)
          .map((message) => message.text)
          .toList();
      expect(assistantTexts, contains('Old assistant answer'));
      expect(assistantTexts, contains('Current assistant answer'));
      expect(
        assistantTexts.where((text) => text == 'Old assistant answer'),
        hasLength(1),
      );
      expect(
        assistantTexts.where((text) => text == 'Current assistant answer'),
        hasLength(1),
      );
    });

    test('feed controller does not collapse same-seq assistant text blocks',
        () {
      final first = ChatMessage.assistant(
        'First assistant block',
        seq: 7,
        turnDone: true,
      );
      final second = ChatMessage.assistant(
        'Second assistant block',
        seq: 7,
        turnDone: false,
      );
      final controller = ConversationFeedController(conversationId: 'chat-1');

      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [first, second],
      ));

      expect(controller.visibleMessages, hasLength(2));
      expect(
        controller.visibleMessages.map((message) => message.text),
        ['First assistant block', 'Second assistant block'],
      );
    });
  });
}
