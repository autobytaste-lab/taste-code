import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('ConversationFeedController', () {
    ChatMessage user(
      String id,
      int seq,
      String text, {
      DateTime? startedAt,
    }) {
      return ChatMessage.user(
        text,
        id: id,
        seq: seq,
        startedAt: startedAt ?? DateTime.utc(2026, 1, 1, 0, 0, seq),
      );
    }

    ChatMessage assistant(
      String id,
      int seq,
      String text, {
      bool turnDone = true,
      DateTime? startedAt,
    }) {
      return ChatMessage.assistant(
        text,
        id: id,
        seq: seq,
        turnDone: turnDone,
        startedAt: startedAt ?? DateTime.utc(2026, 1, 1, 0, 0, seq),
      );
    }

    test('newest page loads into an empty chronological feed', () {
      final controller = ConversationFeedController(conversationId: 'chat-1');

      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [
          assistant('msg-4', 4, 'latest'),
          user('msg-3', 3, 'previous'),
        ],
        olderCursor: 'before-3',
        hasOlder: true,
      ));

      expect(controller.state.items.map((item) => item.id), [
        'message:user:msg-3',
        'message:assistant:msg-4',
      ]);
      expect(controller.state.hasOlder, isTrue);
      expect(controller.state.olderCursor, 'before-3');
      expect(controller.visibleMessages.map((message) => message.text), [
        'previous',
        'latest',
      ]);
    });

    test('older page prepends and keeps deterministic chronological order', () {
      final controller = ConversationFeedController(conversationId: 'chat-1');
      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [user('msg-3', 3, 'three'), assistant('msg-4', 4, 'four')],
        olderCursor: 'before-3',
        hasOlder: true,
      ));

      controller.mergeOlderPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [assistant('msg-2', 2, 'two'), user('msg-1', 1, 'one')],
        olderCursor: '',
        hasOlder: false,
      ));

      expect(controller.visibleMessages.map((message) => message.text), [
        'one',
        'two',
        'three',
        'four',
      ]);
      expect(controller.state.hasOlder, isFalse);
      expect(controller.state.olderCursor, '');
    });

    test(
        'mixed seq newest page preserves transcript order instead of row timestamps',
        () {
      final controller = ConversationFeedController(conversationId: 'chat-1');
      final base = DateTime.utc(2026, 1, 1);

      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [
          ChatMessage.user(
            'legacy prompt',
            id: 'legacy-user',
            seq: 0,
            // Storage row timestamp can be later than the assistant reply.
            startedAt: base.add(const Duration(seconds: 3)),
          ),
          ChatMessage.assistant(
            'sequenced reply',
            id: 'sequenced-assistant',
            seq: 42,
            startedAt: base.add(const Duration(seconds: 2)),
          ),
        ],
      ));

      expect(controller.visibleMessages.map((message) => message.text), [
        'legacy prompt',
        'sequenced reply',
      ]);
    });

    test(
        'mixed seq newest page repairs adjacent assistant-before-user legacy pair',
        () {
      final controller = ConversationFeedController(conversationId: 'chat-1');
      final base = DateTime.utc(2026, 1, 1);

      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [
          ChatMessage.assistant(
            'sequenced reply',
            id: 'sequenced-assistant',
            seq: 42,
            startedAt: base.add(const Duration(seconds: 2)),
          ),
          ChatMessage.user(
            'legacy prompt',
            id: 'legacy-user',
            seq: 0,
            startedAt: base.add(const Duration(seconds: 3)),
          ),
        ],
      ));

      expect(controller.visibleMessages.map((message) => message.text), [
        'legacy prompt',
        'sequenced reply',
      ]);
    });

    test('mixed seq older page prepends before current window', () {
      final controller = ConversationFeedController(conversationId: 'chat-1');
      final base = DateTime.utc(2026, 1, 1);
      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [
          ChatMessage.user(
            'new prompt',
            id: 'new-user',
            seq: 0,
            startedAt: base.add(const Duration(seconds: 5)),
          ),
          ChatMessage.assistant(
            'new reply',
            id: 'new-assistant',
            seq: 44,
            startedAt: base.add(const Duration(seconds: 6)),
          ),
        ],
        olderCursor: 'before-new',
        hasOlder: true,
      ));

      controller.mergeOlderPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [
          ChatMessage.user(
            'old prompt',
            id: 'old-user',
            seq: 0,
            // This unsafe row timestamp should not place the old prompt after
            // the newer window once mixed seq sorting is disabled.
            startedAt: base.add(const Duration(seconds: 30)),
          ),
          ChatMessage.assistant(
            'old reply',
            id: 'old-assistant',
            seq: 42,
            startedAt: base.add(const Duration(seconds: 2)),
          ),
        ],
        olderCursor: '',
        hasOlder: false,
      ));

      expect(controller.visibleMessages.map((message) => message.text), [
        'old prompt',
        'old reply',
        'new prompt',
        'new reply',
      ]);
    });

    test('live replay with the same stable id updates instead of duplicating',
        () {
      final controller = ConversationFeedController(conversationId: 'chat-1');
      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [assistant('msg-2', 2, 'partial', turnDone: false)],
      ));

      controller.mergeLiveMessage(
        assistant('msg-2', 2, 'partial plus more', turnDone: false),
      );
      controller.mergeLiveMessage(
        assistant('msg-2', 2, 'partial plus more', turnDone: false),
      );

      expect(controller.visibleMessages, hasLength(1));
      expect(controller.visibleMessages.single.text, 'partial plus more');
      expect(controller.visibleMessages.single.turnDone, isFalse);
    });

    test('final assistant message replaces matching running assistant item',
        () {
      final controller = ConversationFeedController(conversationId: 'chat-1');
      controller.mergeLiveMessage(
        assistant('live-assistant-turn-7', 7, 'streaming answer',
            turnDone: false),
      );

      controller.mergeFinalizedMessage(
        assistant('msg-final-7', 7, 'final answer', turnDone: true),
        replacesId: 'live-assistant-turn-7',
      );

      expect(controller.visibleMessages, hasLength(1));
      expect(controller.visibleMessages.single.id, 'msg-final-7');
      expect(controller.visibleMessages.single.text, 'final answer');
      expect(controller.visibleMessages.single.turnDone, isTrue);
    });

    test('equal-seq assistant activity preserves transcript order', () {
      final controller = ConversationFeedController(conversationId: 'chat-1');
      final base = DateTime.utc(2026, 1, 1);

      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [
          ChatMessage.user(
            'prompt',
            id: 'msg-user',
            seq: 1,
            startedAt: base,
          ),
          ChatMessage.assistant(
            'tool activity',
            id: 'msg-activity',
            seq: 2,
            // This timestamp is intentionally later than the final row. The
            // backend array order is authoritative for equal seq assistant
            // activity/final rows.
            startedAt: base.add(const Duration(seconds: 3)),
          ),
          ChatMessage.assistant(
            'final answer',
            id: 'msg-final',
            seq: 2,
            startedAt: base.add(const Duration(seconds: 2)),
          ),
        ],
      ));

      expect(controller.visibleMessages.map((message) => message.text), [
        'prompt',
        'tool activity',
        'final answer',
      ]);
    });

    test('same timestamp and sequence ties sort by kind then stable id', () {
      final controller = ConversationFeedController(conversationId: 'chat-1');
      final at = DateTime.utc(2026, 1, 1, 12);

      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [
          assistant('b', 0, 'assistant b', startedAt: at),
          user('a', 0, 'user a', startedAt: at),
          assistant('a', 0, 'assistant a', startedAt: at),
        ],
      ));

      expect(controller.state.items.map((item) => item.id), [
        'message:user:a',
        'message:assistant:a',
        'message:assistant:b',
      ]);
      expect(controller.visibleMessages.map((message) => message.text), [
        'user a',
        'assistant a',
        'assistant b',
      ]);
    });
  });

  group('ChatConversation canonical feed integration', () {
    test('replaceMessagesFromFeed sorts and dedupes conversation messages', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat');
      final first = ChatMessage.user(
        'first',
        id: 'msg-1',
        seq: 1,
        startedAt: DateTime.utc(2026, 1, 1, 0, 0, 1),
      );
      final second = ChatMessage.assistant(
        'second',
        id: 'msg-2',
        seq: 2,
        startedAt: DateTime.utc(2026, 1, 1, 0, 0, 2),
      );
      final secondReplay = ChatMessage.assistant(
        'second replay',
        id: 'msg-2',
        seq: 2,
        startedAt: DateTime.utc(2026, 1, 1, 0, 0, 2),
      );

      chat.replaceMessagesFromFeed(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [second, first, secondReplay],
        olderCursor: 'before-1',
        hasOlder: true,
      ));

      expect(chat.messages.map((message) => message.text), [
        'first',
        'second replay',
      ]);
      expect(chat.hasMoreBefore, isTrue);
      expect(chat.feedController.state.olderCursor, 'before-1');
    });

    test('mergeLiveMessageIntoFeed updates chat.messages without duplicates',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat');
      final live = ChatMessage.assistant(
        'working',
        id: 'msg-2',
        seq: 2,
        turnDone: false,
      );
      final replay = ChatMessage.assistant(
        'working more',
        id: 'msg-2',
        seq: 2,
        turnDone: false,
      );

      chat.mergeLiveMessageIntoFeed(live);
      chat.mergeLiveMessageIntoFeed(replay);

      expect(chat.messages, hasLength(1));
      expect(chat.messages.single.text, 'working more');
      expect(chat.messages.single.turnDone, isFalse);
    });
  });

  test('ConversationFeedPage.messages mirrors backend window metadata', () {
    final page = ConversationFeedPage.messages(
      conversationId: 'chat-1',
      messages: [
        ChatMessage.user('hello', id: 'msg-1', seq: 1),
        ChatMessage.assistant('hi', id: 'msg-2', seq: 2),
      ],
      olderCursor: 'before-1',
      hasOlder: true,
    );

    expect(page.conversationId, 'chat-1');
    expect(page.items, hasLength(2));
    expect(page.olderCursor, 'before-1');
    expect(page.hasOlder, isTrue);
  });
}
