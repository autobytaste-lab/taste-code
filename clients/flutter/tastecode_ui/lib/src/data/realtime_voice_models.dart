// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
enum RealtimeVoiceSessionState {
  idle('idle'),
  listening('listening'),
  userSpeaking('user_speaking'),
  committingUserTurn('committing_user_turn'),
  assistantThinking('assistant_thinking'),
  assistantSpeaking('assistant_speaking'),
  interrupted('interrupted'),
  stopping('stopping'),
  error('error');

  const RealtimeVoiceSessionState(this.wireName);
  final String wireName;

  static RealtimeVoiceSessionState fromWire(String value) {
    final normalized = value.trim().toLowerCase();
    for (final state in RealtimeVoiceSessionState.values) {
      if (state.wireName == normalized) {
        return state;
      }
    }
    return RealtimeVoiceSessionState.idle;
  }
}

enum RealtimeVoiceEventKind {
  sessionStarted('session_started'),
  stateChanged('state_changed'),
  userSpeechStarted('user_speech_started'),
  userTranscriptDelta('user_transcript_delta'),
  userTranscriptCommit('user_transcript_commit'),
  assistantThinking('assistant_thinking'),
  assistantTextDelta('assistant_text_delta'),
  assistantAudio('assistant_audio'),
  assistantDone('assistant_done'),
  interrupted('interrupted'),
  stopped('stopped'),
  error('error');

  const RealtimeVoiceEventKind(this.wireName);
  final String wireName;

  static RealtimeVoiceEventKind fromWire(String value) {
    final normalized = value.trim().toLowerCase();
    for (final kind in RealtimeVoiceEventKind.values) {
      if (kind.wireName == normalized) {
        return kind;
      }
    }
    return RealtimeVoiceEventKind.error;
  }
}

class RealtimeVoiceAudioFormat {
  const RealtimeVoiceAudioFormat({
    this.encoding = 'pcm16',
    this.sampleRate = 16000,
    this.channels = 1,
  });

  final String encoding;
  final int sampleRate;
  final int channels;

  RealtimeVoiceAudioFormat normalized() => RealtimeVoiceAudioFormat(
        encoding: encoding.trim().isEmpty ? 'pcm16' : encoding.trim(),
        sampleRate: sampleRate <= 0 ? 16000 : sampleRate,
        channels: channels <= 0 ? 1 : channels,
      );

  Map<String, Object?> toJson() {
    final value = normalized();
    return {
      'encoding': value.encoding,
      'sampleRate': value.sampleRate,
      'channels': value.channels,
    };
  }

  static RealtimeVoiceAudioFormat fromJson(Map<String, Object?> json) {
    return RealtimeVoiceAudioFormat(
      encoding: json['encoding']?.toString() ?? 'pcm16',
      sampleRate: _intValue(json['sampleRate'] ?? json['sample_rate']) ?? 16000,
      channels: _intValue(json['channels']) ?? 1,
    ).normalized();
  }
}

class RealtimeVoiceEvent {
  const RealtimeVoiceEvent({
    required this.kind,
    this.sessionId = '',
    this.conversationId = '',
    this.state = RealtimeVoiceSessionState.idle,
    this.text = '',
    this.audio = const <int>[],
    this.audioFormat = const RealtimeVoiceAudioFormat(),
    this.isFinal = false,
    this.error = '',
  });

  final RealtimeVoiceEventKind kind;
  final String sessionId;
  final String conversationId;
  final RealtimeVoiceSessionState state;
  final String text;
  final List<int> audio;
  final RealtimeVoiceAudioFormat audioFormat;
  final bool isFinal;
  final String error;

  bool get hasAudio => audio.isNotEmpty;
  bool get isTranscript =>
      kind == RealtimeVoiceEventKind.userTranscriptDelta ||
      kind == RealtimeVoiceEventKind.userTranscriptCommit;

  static RealtimeVoiceEvent fromJson(Map<String, Object?> json) {
    final rawAudio = json['audio'];
    final audio = rawAudio is List
        ? rawAudio.whereType<num>().map((value) => value.toInt()).toList()
        : const <int>[];
    final rawFormat = json['audioFormat'] ?? json['audio_format'];
    return RealtimeVoiceEvent(
      kind: RealtimeVoiceEventKind.fromWire(json['kind']?.toString() ?? ''),
      sessionId:
          json['sessionId']?.toString() ?? json['session_id']?.toString() ?? '',
      conversationId: json['conversationId']?.toString() ??
          json['conversation_id']?.toString() ??
          '',
      state:
          RealtimeVoiceSessionState.fromWire(json['state']?.toString() ?? ''),
      text: json['text']?.toString() ?? '',
      audio: audio,
      audioFormat: rawFormat is Map<String, Object?>
          ? RealtimeVoiceAudioFormat.fromJson(rawFormat)
          : const RealtimeVoiceAudioFormat(),
      isFinal: json['final'] == true || json['isFinal'] == true,
      error: json['error']?.toString() ?? '',
    );
  }
}

class RealtimeVoiceSnapshot {
  const RealtimeVoiceSnapshot({
    this.enabled = false,
    this.active = false,
    this.sessionId = '',
    this.state = RealtimeVoiceSessionState.idle,
    this.partialTranscript = '',
    this.committedTranscript = '',
    this.assistantText = '',
    this.error = '',
  });

  final bool enabled;
  final bool active;
  final String sessionId;
  final RealtimeVoiceSessionState state;
  final String partialTranscript;
  final String committedTranscript;
  final String assistantText;
  final String error;

  bool get isListening => state == RealtimeVoiceSessionState.listening;
  bool get isAssistantSpeaking =>
      state == RealtimeVoiceSessionState.assistantSpeaking;

  RealtimeVoiceSnapshot apply(RealtimeVoiceEvent event) {
    switch (event.kind) {
      case RealtimeVoiceEventKind.sessionStarted:
        return copyWith(
          active: true,
          sessionId: event.sessionId,
          state: event.state == RealtimeVoiceSessionState.idle
              ? RealtimeVoiceSessionState.listening
              : event.state,
          error: '',
        );
      case RealtimeVoiceEventKind.stateChanged:
        return copyWith(state: event.state, error: '');
      case RealtimeVoiceEventKind.userTranscriptDelta:
        return copyWith(partialTranscript: event.text, error: '');
      case RealtimeVoiceEventKind.userTranscriptCommit:
        return copyWith(
          partialTranscript: '',
          committedTranscript: event.text,
          error: '',
        );
      case RealtimeVoiceEventKind.assistantThinking:
        return copyWith(state: RealtimeVoiceSessionState.assistantThinking);
      case RealtimeVoiceEventKind.assistantTextDelta:
        return copyWith(assistantText: assistantText + event.text);
      case RealtimeVoiceEventKind.assistantDone:
        return copyWith(state: RealtimeVoiceSessionState.listening);
      case RealtimeVoiceEventKind.interrupted:
        return copyWith(
          state: RealtimeVoiceSessionState.interrupted,
          assistantText: '',
        );
      case RealtimeVoiceEventKind.stopped:
        return copyWith(active: false, state: RealtimeVoiceSessionState.idle);
      case RealtimeVoiceEventKind.error:
        return copyWith(
          state: RealtimeVoiceSessionState.error,
          error: event.error.isEmpty ? event.text : event.error,
        );
      case RealtimeVoiceEventKind.userSpeechStarted:
        return copyWith(state: RealtimeVoiceSessionState.userSpeaking);
      case RealtimeVoiceEventKind.assistantAudio:
        return copyWith(state: RealtimeVoiceSessionState.assistantSpeaking);
    }
  }

  RealtimeVoiceSnapshot copyWith({
    bool? enabled,
    bool? active,
    String? sessionId,
    RealtimeVoiceSessionState? state,
    String? partialTranscript,
    String? committedTranscript,
    String? assistantText,
    String? error,
  }) {
    return RealtimeVoiceSnapshot(
      enabled: enabled ?? this.enabled,
      active: active ?? this.active,
      sessionId: sessionId ?? this.sessionId,
      state: state ?? this.state,
      partialTranscript: partialTranscript ?? this.partialTranscript,
      committedTranscript: committedTranscript ?? this.committedTranscript,
      assistantText: assistantText ?? this.assistantText,
      error: error ?? this.error,
    );
  }
}

int? _intValue(Object? value) {
  if (value is int) return value;
  if (value is num) return value.toInt();
  if (value is String) return int.tryParse(value);
  return null;
}
