import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/data/realtime_voice_client.dart';
import 'package:tastecode_ui/src/data/realtime_voice_models.dart';

void main() {
  test('fake realtime voice client streams transcript and assistant events',
      () async {
    final controller = StreamController<RealtimeVoiceClientMessage>();
    final client = FakeRealtimeVoiceApiClient(
      commitText: 'hello',
      assistantText: 'Hi there.',
    );
    final events = <RealtimeVoiceEvent>[];
    final sub = client
        .startRealtimeVoice(input: controller.stream, sessionId: 'voice-test')
        .listen(events.add);

    controller.add(RealtimeVoiceClientMessage.audio([1, 2, 3]));
    controller.add(RealtimeVoiceClientMessage.commit());
    controller.add(RealtimeVoiceClientMessage.stop());
    await controller.close();
    await sub.asFuture<void>();

    expect(events.first.kind, RealtimeVoiceEventKind.sessionStarted);
    expect(
        events.any((event) =>
            event.kind == RealtimeVoiceEventKind.userTranscriptDelta &&
            event.text == 'hello'),
        isTrue);
    expect(
        events.any((event) =>
            event.kind == RealtimeVoiceEventKind.userTranscriptCommit &&
            event.text == 'hello'),
        isTrue);
    expect(
        events.any((event) =>
            event.kind == RealtimeVoiceEventKind.assistantTextDelta &&
            event.text == 'Hi there.'),
        isTrue);
    expect(events.last.kind, RealtimeVoiceEventKind.stopped);
  });
}
