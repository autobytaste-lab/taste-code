import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/data/runtime_models.dart';

void main() {
  group('workforce update throttling', () {
    test('ignores duplicate visible workforce snapshots', () {
      final workforce = _workforce(activity: 'Editing files', outputTokens: 12);
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')..busy = true;
      chat.messages.add(
          ChatMessage.assistant('', turnDone: false)..workforce = workforce);
      chat.activeAssistant = chat.messages.last;

      final duplicate = _workforce(activity: 'Editing files', outputTokens: 12);

      expect(
        shouldApplyWorkforceUpdateToChat(chat: chat, workforce: duplicate),
        isFalse,
      );
      expect(
        shouldApplyStreamedWorkforceToChat(chat: chat, workforce: duplicate),
        isFalse,
      );
    });

    test('applies workforce snapshots when visible activity changes', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')..busy = true;
      chat.messages.add(ChatMessage.assistant('', turnDone: false)
        ..workforce = _workforce(activity: 'Editing files', outputTokens: 12));
      chat.activeAssistant = chat.messages.last;

      final changed = _workforce(activity: 'Running tests', outputTokens: 12);

      expect(
        shouldApplyWorkforceUpdateToChat(chat: chat, workforce: changed),
        isTrue,
      );
      expect(
        shouldApplyStreamedWorkforceToChat(chat: chat, workforce: changed),
        isTrue,
      );
    });

    test('applies workforce snapshots when token usage changes', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')..busy = true;
      chat.messages.add(ChatMessage.assistant('', turnDone: false)
        ..workforce = _workforce(activity: 'Editing files', outputTokens: 12));
      chat.activeAssistant = chat.messages.last;

      final changed = _workforce(activity: 'Editing files', outputTokens: 18);

      expect(
        shouldApplyWorkforceUpdateToChat(chat: chat, workforce: changed),
        isTrue,
      );
    });
  });
}

RuntimeWorkforce _workforce({
  required String activity,
  required int outputTokens,
}) {
  return RuntimeWorkforce.fromJson({
    'source': 'team_get',
    'teams': [
      {
        'team_id': 'team-1',
        'name': 'Team 1',
        'status': 'running',
        'agents': [
          {
            'agent_id': 'agent-1',
            'team_id': 'team-1',
            'name': 'Implementer',
            'status': 'running',
            'activity': activity,
            'output_tokens': outputTokens,
          },
        ],
      },
    ],
  });
}
