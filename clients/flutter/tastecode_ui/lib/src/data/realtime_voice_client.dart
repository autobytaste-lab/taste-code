// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'dart:async';

import 'realtime_voice_models.dart';

abstract interface class RuntimeRealtimeVoiceApiClient {
  Stream<RealtimeVoiceEvent> startRealtimeVoice({
    required Stream<RealtimeVoiceClientMessage> input,
    String sessionId = '',
    String conversationId = '',
    String workspaceRoot = '',
    RealtimeVoiceAudioFormat audioFormat = const RealtimeVoiceAudioFormat(),
  });
}

class RealtimeVoiceClientMessage {
  const RealtimeVoiceClientMessage._({
    required this.kind,
    this.sessionId = '',
    this.conversationId = '',
    this.workspaceRoot = '',
    this.audio = const <int>[],
    this.audioFormat = const RealtimeVoiceAudioFormat(),
    this.text = '',
  });

  factory RealtimeVoiceClientMessage.start({
    String sessionId = '',
    String conversationId = '',
    String workspaceRoot = '',
    RealtimeVoiceAudioFormat audioFormat = const RealtimeVoiceAudioFormat(),
  }) =>
      RealtimeVoiceClientMessage._(
        kind: 'start',
        sessionId: sessionId,
        conversationId: conversationId,
        workspaceRoot: workspaceRoot,
        audioFormat: audioFormat,
      );

  factory RealtimeVoiceClientMessage.audio(List<int> audio) =>
      RealtimeVoiceClientMessage._(kind: 'audio', audio: List<int>.from(audio));

  factory RealtimeVoiceClientMessage.commit({String text = ''}) =>
      RealtimeVoiceClientMessage._(kind: 'commit', text: text);

  factory RealtimeVoiceClientMessage.interrupt() =>
      const RealtimeVoiceClientMessage._(kind: 'interrupt');

  factory RealtimeVoiceClientMessage.stop() =>
      const RealtimeVoiceClientMessage._(kind: 'stop');

  final String kind;
  final String sessionId;
  final String conversationId;
  final String workspaceRoot;
  final List<int> audio;
  final RealtimeVoiceAudioFormat audioFormat;
  final String text;

  Map<String, Object?> toJson() => {
        'kind': kind,
        'session_id': sessionId,
        'conversation_id': conversationId,
        'workspace_root': workspaceRoot,
        'audio': audio,
        'audio_format': audioFormat.toJson(),
        'text': text,
      };
}

class FakeRealtimeVoiceApiClient implements RuntimeRealtimeVoiceApiClient {
  FakeRealtimeVoiceApiClient({
    this.commitText = 'hello taste code',
    this.assistantText = 'Hi. I can help.',
  });

  final String commitText;
  final String assistantText;

  @override
  Stream<RealtimeVoiceEvent> startRealtimeVoice({
    required Stream<RealtimeVoiceClientMessage> input,
    String sessionId = '',
    String conversationId = '',
    String workspaceRoot = '',
    RealtimeVoiceAudioFormat audioFormat = const RealtimeVoiceAudioFormat(),
  }) async* {
    final resolvedSessionId =
        sessionId.trim().isEmpty ? 'fake-voice' : sessionId.trim();
    yield RealtimeVoiceEvent(
      kind: RealtimeVoiceEventKind.sessionStarted,
      sessionId: resolvedSessionId,
      conversationId: conversationId,
      state: RealtimeVoiceSessionState.listening,
      audioFormat: audioFormat.normalized(),
    );
    await for (final message in input) {
      switch (message.kind) {
        case 'audio':
          yield RealtimeVoiceEvent(
            kind: RealtimeVoiceEventKind.userTranscriptDelta,
            sessionId: resolvedSessionId,
            conversationId: conversationId,
            state: RealtimeVoiceSessionState.userSpeaking,
            text: commitText,
          );
        case 'commit':
          final text =
              message.text.trim().isEmpty ? commitText : message.text.trim();
          yield RealtimeVoiceEvent(
            kind: RealtimeVoiceEventKind.userTranscriptCommit,
            sessionId: resolvedSessionId,
            conversationId: conversationId,
            state: RealtimeVoiceSessionState.committingUserTurn,
            text: text,
            isFinal: true,
          );
          yield RealtimeVoiceEvent(
            kind: RealtimeVoiceEventKind.assistantTextDelta,
            sessionId: resolvedSessionId,
            conversationId: conversationId,
            state: RealtimeVoiceSessionState.assistantSpeaking,
            text: assistantText,
          );
          yield RealtimeVoiceEvent(
            kind: RealtimeVoiceEventKind.assistantDone,
            sessionId: resolvedSessionId,
            conversationId: conversationId,
            state: RealtimeVoiceSessionState.listening,
            isFinal: true,
          );
        case 'interrupt':
          yield RealtimeVoiceEvent(
            kind: RealtimeVoiceEventKind.interrupted,
            sessionId: resolvedSessionId,
            conversationId: conversationId,
            state: RealtimeVoiceSessionState.interrupted,
          );
        case 'stop':
          yield RealtimeVoiceEvent(
            kind: RealtimeVoiceEventKind.stopped,
            sessionId: resolvedSessionId,
            conversationId: conversationId,
            state: RealtimeVoiceSessionState.stopping,
            isFinal: true,
          );
          return;
      }
    }
  }
}
