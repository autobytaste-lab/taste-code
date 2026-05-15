import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('classifyChatUpdate', () {
    test('classifies active text as active visible', () {
      expect(
        classifyChatUpdate(
          active: true,
          eventType: 'text',
          summaryChanged: true,
        ),
        ChatUpdateClass.activeVisible,
      );
    });

    test('classifies inactive text as inactive chat update', () {
      expect(
        classifyChatUpdate(
          active: false,
          eventType: 'text',
          summaryChanged: false,
        ),
        ChatUpdateClass.inactiveChat,
      );
    });

    test('classifies done and error as terminal updates', () {
      for (final type in ['done', 'error']) {
        expect(
          classifyChatUpdate(
            active: false,
            eventType: type,
            summaryChanged: true,
          ),
          ChatUpdateClass.terminal,
        );
      }
    });

    test('classifies inactive summary status changes as global summary', () {
      expect(
        classifyChatUpdate(
          active: false,
          eventType: 'tool',
          summaryChanged: true,
        ),
        ChatUpdateClass.globalSummary,
      );
    });
  });

  group('summary fields', () {
    test('detects meaningful summary changes only', () {
      const before = ChatSummarySignal(
        preview: 'same',
        status: 'running',
        running: true,
        waiting: false,
        toolCount: 2,
      );
      const afterSame = ChatSummarySignal(
        preview: 'same',
        status: 'running',
        running: true,
        waiting: false,
        toolCount: 2,
      );
      const afterDifferent = ChatSummarySignal(
        preview: 'new',
        status: 'running',
        running: true,
        waiting: false,
        toolCount: 2,
      );

      expect(chatSummaryChanged(before, afterSame), isFalse);
      expect(chatSummaryChanged(before, afterDifferent), isTrue);
    });
  });
}
