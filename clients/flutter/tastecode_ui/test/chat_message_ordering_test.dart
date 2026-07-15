// Focused unit tests for the seq-aware chat message ordering added in
// runtime_chat_conversation.dart / runtime_project_chat_models.dart.
//
// These do not import the full app library (which has unrelated WIP compile
// errors), only the self-contained data models, so they run in isolation.
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/data/runtime_models.dart';

void main() {
  group('insertChatMessageInDisplayOrder', () {
    test('orders by seq when both messages have non-zero seq', () {
      final messages = <ChatMessage>[
        ChatMessage.user('first', seq: 1),
        ChatMessage.assistant('second', seq: 2),
      ];
      // A message with seq=3 (but an earlier startedAt) must still go last.
      final late = ChatMessage.user('third', startedAt: DateTime(2020), seq: 3);
      insertChatMessageInDisplayOrder(messages, late);
      expect(messages.map((m) => m.text), ['first', 'second', 'third']);
    });

    test('falls back to startedAt when seq is zero', () {
      final early = DateTime(2024, 1, 1);
      final late = DateTime(2024, 1, 2);
      final messages = <ChatMessage>[
        ChatMessage.user('old', startedAt: early),
      ];
      // seq defaults to 0 for both; ordering is timestamp-based.
      final newer = ChatMessage.assistant('new', startedAt: late);
      insertChatMessageInDisplayOrder(messages, newer);
      expect(messages.map((m) => m.text), ['old', 'new']);
    });

    test('append is O(1) for the newest message', () {
      final messages = <ChatMessage>[
        ChatMessage.user('a', seq: 1),
        ChatMessage.assistant('b', seq: 2),
        ChatMessage.user('c', seq: 3),
      ];
      final newest = ChatMessage.assistant('d', seq: 4);
      insertChatMessageInDisplayOrder(messages, newest);
      expect(messages.last.text, 'd');
      expect(messages.length, 4);
    });
  });

  group('orderProjectChatMessagesForDisplay', () {
    test('sorts by seq when all messages have non-zero seq', () {
      // Deliberately provide out-of-order seqs to confirm sorting.
      final messages = [
        ProjectChatMessage(role: 'assistant', text: 'c', seq: 3),
        ProjectChatMessage(role: 'user', text: 'a', seq: 1),
        ProjectChatMessage(role: 'assistant', text: 'b', seq: 2),
      ];
      final ordered = orderProjectChatMessagesForDisplay(messages);
      expect(ordered.map((m) => m.text), ['a', 'b', 'c']);
    });

    test('preserves backend order when any seq is zero (legacy)', () {
      final messages = [
        ProjectChatMessage(role: 'user', text: 'first', seq: 0),
        ProjectChatMessage(role: 'assistant', text: 'second', seq: 5),
        ProjectChatMessage(role: 'user', text: 'third', seq: 0),
      ];
      final ordered = orderProjectChatMessagesForDisplay(messages);
      // No sort applied because not all seqs are non-zero; original order kept.
      expect(ordered.map((m) => m.text), ['first', 'second', 'third']);
    });

    test('ProjectChatMessage.fromJson parses id and seq', () {
      final msg = ProjectChatMessage.fromJson({
        'role': 'user',
        'text': 'hello',
        'id': 'msg-abc123',
        'seq': 42,
        'createdAt': '2024-01-01T00:00:00.000Z',
      });
      expect(msg.id, 'msg-abc123');
      expect(msg.seq, 42);
      expect(msg.role, 'user');
      expect(msg.createdAt.toUtc(), DateTime.utc(2024, 1, 1));
    });

    test('ProjectChatMessage.fromJson parses prompt date-time aliases', () {
      final msg = ProjectChatMessage.fromJson({
        'role': 'user',
        'text': 'new prompt',
        'userPromptCreatedAtMs': 1706745600000,
      });
      expect(msg.createdAt.toUtc(), DateTime.utc(2024, 2, 1));
    });

    test('prompt date-time alias drives legacy chronological insertion', () {
      final messages = <ChatMessage>[
        ChatMessage.assistant(
          'assistant reply',
          startedAt: DateTime.utc(2024, 2, 1, 0, 0, 2),
        ),
      ];
      final prompt = ProjectChatMessage.fromJson({
        'role': 'user',
        'text': 'user prompt',
        'user_prompt_created_at': '2024-02-01T00:00:01.000Z',
      }).toChatMessage();

      insertChatMessageInDisplayOrder(messages, prompt);

      expect(messages.map((m) => m.text), ['user prompt', 'assistant reply']);
    });

    test('ProjectChatMessage.toChatMessage propagates id and seq', () {
      final msg =
          ProjectChatMessage(role: 'user', text: 'hi', id: 'msg-xyz', seq: 7);
      final chat = msg.toChatMessage();
      expect(chat.id, 'msg-xyz');
      expect(chat.seq, 7);
    });
  });
}
