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
  });
}
