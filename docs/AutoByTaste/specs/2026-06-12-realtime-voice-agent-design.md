# Realtime Local Voice Agent Design

Date: 2026-06-12
Status: Approved design for planning

## Summary

TasteCode should add a local-first realtime voice mode that works inside the existing chat composer and normal chat thread. The first implementation should target true duplex conversation on Apple Silicon using local MLX/runtime audio engines, while the architecture remains cross-platform through shared protocol, client, and engine-adapter boundaries.

The user starts an explicit live voice session by tapping the composer mic button and stops it by tapping again. During the session TasteCode streams microphone audio, shows partial transcripts, commits speech as normal user messages, streams assistant/tool events through the existing conversation runtime, and plays assistant responses sentence by sentence. If the user speaks while the assistant is talking, TasteCode hard-cancels the active assistant turn, stops audio immediately, discards queued TTS, and starts a new turn from the interruption.

Voice input uses the existing TasteCode permission mode exactly. If a typed request can run a tool or command in the current mode, the same spoken request can do so. Voice mode adds no extra confirmation layer.

## Goals

- Provide true duplex realtime voice interaction in the existing chat composer.
- Use local-first speech processing, with the first optimized path for Apple Silicon.
- Show partial transcripts in roughly 300-800ms.
- Start assistant voice playback roughly 1-2 seconds after user intent or a turn boundary is detected.
- Support full TasteCode tool use from spoken requests under the existing permission mode.
- Hard-cancel assistant speech and active turns when the user interrupts.
- Keep current short-recording voice behavior available as a fallback.
- Define protocol and adapter boundaries that allow future cross-platform engines.

## Non-goals

- Wake-word activation.
- Always-listening background mode.
- A separate voice-only screen or modal.
- Cloud realtime voice providers in the first implementation.
- Voice cloning or multi-voice personality systems.
- Voice-specific confirmations beyond the existing TasteCode permission system.

## Current Context

TasteCode already has several pieces this design can build on:

- Flutter composer microphone recording with permission handling, amplitude monitoring, silence auto-stop, and short-clip transcription.
- A current “live conversation” path that records a short clip, transcribes it, inserts the transcript, and sends a normal chat turn.
- Audio attachment mode for recorded voice files.
- Synthesized speech playback for assistant text/audio responses.
- A Go/plugin voice area for STT/TTS/audio workflows.
- Local inference audio code (previously under `go/internal/inference/vllm_mlx/audio`) as a candidate Apple Silicon optimized engine path; this vendored tree has been removed and any future local inference audio work will need a replacement source.
- Existing TasteCode conversation runtime ownership of chat turns, tool execution, permission mode, model routing, streaming events, cancellation, and persistence.

The new realtime voice mode should be a streaming transport around the existing conversation runtime, not a second assistant brain.

## Architecture

TasteCode should add a runtime-owned Realtime Voice Session layer. Flutter captures and plays audio. The Go runtime owns session state, speech processing, conversation-runtime integration, cancellation, and tool behavior.

### Flutter Voice Client

The Flutter client should:

- Capture microphone audio continuously while an explicit live session is active.
- Send small audio frames to the local runtime.
- Receive realtime events: partial transcripts, committed transcripts, session state, assistant/tool turn events, assistant sentence boundaries, TTS audio, cancellation, and errors.
- Play assistant audio sentence by sentence.
- Stop playback immediately on cancellation.
- Render committed user speech, assistant text, tool activity, and errors in the existing chat thread.
- Keep partial transcripts ephemeral until the runtime commits them.

Flutter should not decide tool policy, model routing, or conversation state.

### Go Realtime Voice Session Service

The Go runtime should expose a bidirectional realtime voice session API. The service should:

- Create a voice session bound to the active chat, workspace, model route, permission mode, and relevant turn settings.
- Maintain the realtime voice state machine.
- Route audio frames to STT/VAD engine adapters.
- Convert committed transcript segments into normal conversation turns.
- Forward normal TasteCode turn/tool events to the voice client.
- Segment assistant text into sentences for TTS.
- Send synthesized sentence audio to Flutter.
- Handle hard-cancel interruption by stopping TTS queues and canceling the active conversation turn.
- Clean up audio/model resources when the session ends.

### Local Realtime Voice Engine Adapters

The runtime should define a `RealtimeVoiceEngine` adapter boundary with streaming STT, VAD/interruption detection, and TTS capabilities. The first optimized adapter should target Apple Silicon local MLX/runtime components. Future adapters can support other platforms without changing the client protocol.

### Existing Conversation Runtime

The existing conversation runtime remains responsible for:

- Chat turn persistence.
- Tool execution.
- Permission mode enforcement.
- Model routing.
- Streaming assistant/tool events.
- Stop/cancel behavior.
- Session state and summaries.

Realtime voice is an input/output transport over the existing runtime.

## Session Lifecycle And State Machine

A realtime voice session is explicit:

1. User taps the existing composer mic button.
2. Composer enters Live Voice state.
3. Flutter opens a bidirectional stream to the local runtime.
4. Runtime creates a `voice_session_id` bound to the current chat/workspace/model/permission context.
5. User speaks and receives assistant text/audio in the normal chat thread.
6. User taps the mic/stop control again to end the session.
7. Runtime closes audio processing, cancels pending playback, and returns the composer to normal mode.

The session state machine should include:

- `idle`: no live stream.
- `listening`: receiving mic frames and producing partial transcript.
- `user_speaking`: VAD has detected speech.
- `committing_user_turn`: runtime has enough speech to create or send a user turn.
- `assistant_thinking`: conversation runtime is streaming text/tool events but no TTS sentence is ready yet.
- `assistant_speaking`: sentence audio is being synthesized or played.
- `interrupted`: user speech was detected while assistant was speaking; runtime hard-cancels the active assistant turn.
- `stopping`: session is closing and cleaning resources.
- `error`: a recoverable error was surfaced to the client.

Partial transcripts are UI-only until committed. Committed transcripts become normal user messages. Assistant text and tool events use existing TasteCode chat rendering. Assistant audio is derived from visible assistant text at sentence boundaries.

## Streaming Protocol

The realtime voice API should use one bidirectional stream per live session. gRPC streaming is the preferred native transport because TasteCode already has gRPC transport work. WebSocket can be a browser fallback. Message models should remain transport-neutral.

### Client To Runtime Messages

- `start_session`: chat ID, workspace root, model route, permission mode snapshot, turn settings, audio format, and client capabilities.
- `audio_frame`: sequence number, timestamp, encoding, and audio bytes.
- `playback_position`: optional acknowledgement of currently playing or finished TTS sentence/audio chunk.
- `interrupt`: explicit early client signal when local VAD detects user speech during assistant playback.
- `stop_session`: graceful session stop.
- `cancel_session`: immediate session teardown.

### Runtime To Client Events

- `session_started`: includes `voice_session_id` and resolved capabilities.
- `session_state_changed`: state machine updates.
- `partial_transcript`: unstable text for live display only.
- `committed_transcript`: final text that becomes a normal user turn.
- `turn_event`: existing TasteCode assistant/tool/runtime event mapped into the live voice stream.
- `assistant_sentence`: completed assistant sentence selected for TTS.
- `tts_audio`: playable audio for one assistant sentence.
- `assistant_audio_cancelled`: client must stop playback and clear queued audio.
- `session_error`: recoverable or terminal session error.
- `session_stopped`: normal shutdown acknowledgement.

### Event Flow

1. Flutter sends `start_session`.
2. Flutter streams mic `audio_frame` messages.
3. Runtime sends `partial_transcript` events targeting 300-800ms visible updates.
4. Runtime commits a speech segment as `committed_transcript`.
5. Runtime starts a normal conversation turn with that transcript.
6. Existing turn streaming produces assistant/tool events.
7. Runtime segments assistant text into completed sentences.
8. Each sentence is sent to local TTS.
9. Runtime sends `tts_audio` back to Flutter.
10. If the user speaks while audio is playing, Flutter and/or runtime VAD emits interruption; runtime cancels the active turn and sends `assistant_audio_cancelled`.

## Local Apple Silicon Voice Engine

The first quality target is Apple Silicon local runtime. The `RealtimeVoiceEngine` interface should provide three capabilities.

### Streaming STT

- Accept small audio frames.
- Emit partial transcripts every 300-800ms in good conditions.
- Emit committed transcript segments when speech or intent boundaries are detected.
- Support incremental decoding where the backend allows it.
- If native streaming STT is unavailable, internally use short rolling windows while preserving the external streaming API.

### Voice Activity And Interruption Detection

- Track user speech versus silence.
- Detect barge-in while assistant audio is playing.
- Stop playback quickly enough to feel immediate.
- Treat runtime VAD as authoritative.
- Allow Flutter local VAD as an early interruption hint, not as the final authority.

### Sentence-Level TTS

- Accept completed assistant sentences.
- Produce audio quickly enough for assistant speech to begin roughly 1-2 seconds after user intent or turn boundary detection.
- Allow queued audio to be discarded on hard cancel.
- Start with stable default voice settings. Custom voices can come later.

The first version should prioritize one reliable English/default model path over many model choices.

## Composer And Chat UI

Realtime voice should live inside the existing chat composer.

### Composer States

The current mic button gains live-session states:

- Idle: tap to start live voice.
- Listening: highlighted mic or stop control.
- Transcribing: partial transcript appears inline or near the composer.
- Assistant speaking: speaking/playback status is visible.
- Interrupted/canceling: brief “canceling response...” state.
- Error: short recoverable status.

The same control stops the live session. Partial transcript text should not permanently enter the input field until committed. Once committed, the transcript becomes a normal user message and the composer clears for the next utterance.

### Chat Thread Behavior

- Committed speech appears as normal user messages.
- Assistant text streams as normal assistant messages.
- Tool progress/results appear exactly like normal text-mode tool turns.
- Assistant spoken sentences correspond to visible assistant text.
- On interruption, currently playing audio stops immediately, queued TTS sentences are discarded, the active assistant turn is canceled, and new user speech starts the next turn.

### Permission Behavior

Voice mode uses existing TasteCode permission mode exactly. If the current permission mode allows command or tool execution, voice can trigger it. If normal chat blocks or prompts for an action, voice follows that same behavior.

## Error Handling And Recovery

Realtime voice should fail gracefully because local audio/model pipelines can be fragile.

### Recoverable Error Cases

- Microphone permission denied.
- Runtime voice engine not installed or unavailable.
- Unsupported platform for optimized local engine.
- STT model load failure.
- TTS model load failure.
- Stream disconnect.
- Audio format mismatch.
- Conversation turn cancellation failure.
- Tool/runtime error during a voice-triggered turn.

### User-Facing Behavior

- Composer shows short status text such as “Microphone permission needed,” “Local voice engine unavailable,” “Reconnecting voice session...,” or “Voice session stopped.”
- Chat receives an assistant/system-style message only for errors the user needs to act on.
- If STT fails, preserve any usable partial transcript as draft text when possible.
- If TTS fails, continue the text chat turn and show “Voice playback unavailable.”
- If the stream disconnects, stop mic capture immediately and clear queued playback.

### Hard-Cancel Behavior

Hard cancel is best-effort and explicit:

1. Stop local audio playback immediately.
2. Clear queued TTS audio.
3. Tell the runtime to cancel the active turn.
4. Runtime calls the existing stop/cancel path for the active conversation turn.
5. If a tool has already started and cannot be safely interrupted, runtime reports that clearly in the chat thread.
6. New user speech starts a new turn after cancellation acknowledgement or timeout.

## Testing Strategy

### Go Unit Tests

- Start/stop realtime voice session.
- Audio frame ordering and duplicate handling.
- Partial transcript to committed transcript flow.
- Assistant sentence segmentation.
- Interruption hard-cancel.
- TTS queue discard.
- Session cleanup on error.
- Fake engine partial transcript timing and failure paths.

### Flutter Tests

- Client parses voice session events.
- Client sends start/audio/interrupt/stop messages.
- Audio cancellation stops playback and clears queued audio.
- Session states map into composer UI state.
- Composer mic starts and stops live voice.
- Partial transcript appears without creating a message.
- Committed transcript creates a normal user message.
- Assistant/tool events render in the normal chat thread.
- Interruption stops playback and marks/cancels the active turn.

### Manual Apple Silicon Acceptance Test

On macOS Apple Silicon:

1. Start the local runtime with realtime voice engine available.
2. Open the TasteCode Flutter desktop app.
3. Tap mic to start live voice.
4. Say: “Explain this project.”
5. Partial transcript appears within roughly 300-800ms.
6. Assistant begins speaking within roughly 1-2 seconds after turn detection.
7. While assistant speaks, say: “Stop, run the tests instead.”
8. Assistant audio stops immediately.
9. Active assistant turn is canceled.
10. New spoken command triggers normal tool execution under the current permission mode.
11. Tool progress appears in the chat thread and assistant can summarize by voice.

## Rollout

- Gate the feature behind an experimental setting, `realtime_voice_enabled`.
- Show feature availability based on runtime voice engine health.
- Keep current short-recording voice behavior as fallback.
- Make Apple Silicon macOS the first quality target.
- Preserve cross-platform architecture through shared protocol, client, and engine boundaries.

## Open Implementation Notes

- The implementation plan should decide whether gRPC streaming is enough for all initial clients or whether WebSocket support is needed in phase one.
- The implementation plan should identify the first concrete Apple Silicon STT and TTS models after benchmarking startup time, streaming behavior, and cancellation behavior.
- The implementation plan should map active-turn cancellation to the current TasteCode runtime stop path and document how already-started tools report non-interruptible work.
