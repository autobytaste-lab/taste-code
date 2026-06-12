import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/data/realtime_voice_models.dart';

void main() {
  test('maps stable wire names to realtime voice enums', () {
    expect(
      RealtimeVoiceSessionState.fromWire('assistant_speaking'),
      RealtimeVoiceSessionState.assistantSpeaking,
    );
    expect(
      RealtimeVoiceEventKind.fromWire('user_transcript_commit'),
      RealtimeVoiceEventKind.userTranscriptCommit,
    );
  });

  test('normalizes audio format defaults', () {
    final format = RealtimeVoiceAudioFormat.fromJson({
      'encoding': '',
      'sample_rate': 0,
      'channels': -1,
    });

    expect(format.encoding, 'pcm16');
    expect(format.sampleRate, 16000);
    expect(format.channels, 1);
  });

  test('snapshot applies transcript and assistant events', () {
    var snapshot = const RealtimeVoiceSnapshot(enabled: true);
    snapshot = snapshot.apply(RealtimeVoiceEvent.fromJson({
      'kind': 'session_started',
      'session_id': 'voice-1',
      'state': 'listening',
    }));
    snapshot = snapshot.apply(RealtimeVoiceEvent.fromJson({
      'kind': 'user_transcript_delta',
      'text': 'hel',
    }));
    snapshot = snapshot.apply(RealtimeVoiceEvent.fromJson({
      'kind': 'user_transcript_commit',
      'text': 'hello',
      'final': true,
    }));
    snapshot = snapshot.apply(RealtimeVoiceEvent.fromJson({
      'kind': 'assistant_text_delta',
      'text': 'Hi.',
    }));

    expect(snapshot.active, isTrue);
    expect(snapshot.sessionId, 'voice-1');
    expect(snapshot.partialTranscript, isEmpty);
    expect(snapshot.committedTranscript, 'hello');
    expect(snapshot.assistantText, 'Hi.');
  });
}
