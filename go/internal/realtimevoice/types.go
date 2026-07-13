// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package realtimevoice

import "time"

type SessionState string

const (
	SessionStateIdle               SessionState = "idle"
	SessionStateListening          SessionState = "listening"
	SessionStateUserSpeaking       SessionState = "user_speaking"
	SessionStateCommittingUserTurn SessionState = "committing_user_turn"
	SessionStateAssistantThinking  SessionState = "assistant_thinking"
	SessionStateAssistantSpeaking  SessionState = "assistant_speaking"
	SessionStateInterrupted        SessionState = "interrupted"
	SessionStateStopping           SessionState = "stopping"
	SessionStateError              SessionState = "error"
)

func (s SessionState) String() string { return string(s) }

type AudioEncoding string

const (
	AudioEncodingPCM16 AudioEncoding = "pcm16"
	AudioEncodingWAV   AudioEncoding = "wav"
)

type AudioFormat struct {
	Encoding   AudioEncoding
	SampleRate int
	Channels   int
}

func (f AudioFormat) WithDefaults() AudioFormat {
	if f.Encoding == "" {
		f.Encoding = AudioEncodingPCM16
	}
	if f.SampleRate == 0 {
		f.SampleRate = 16000
	}
	if f.Channels == 0 {
		f.Channels = 1
	}
	return f
}

type ClientMessageKind string

const (
	ClientMessageStart     ClientMessageKind = "start"
	ClientMessageAudio     ClientMessageKind = "audio"
	ClientMessageCommit    ClientMessageKind = "commit"
	ClientMessageInterrupt ClientMessageKind = "interrupt"
	ClientMessageStop      ClientMessageKind = "stop"
)

type ClientMessage struct {
	Kind           ClientMessageKind
	SessionID      string
	ConversationID string
	WorkspaceRoot  string
	Audio          []byte
	AudioFormat    AudioFormat
	Text           string
	At             time.Time
}

type EventKind string

const (
	EventSessionStarted       EventKind = "session_started"
	EventStateChanged         EventKind = "state_changed"
	EventUserSpeechStarted    EventKind = "user_speech_started"
	EventUserTranscriptDelta  EventKind = "user_transcript_delta"
	EventUserTranscriptCommit EventKind = "user_transcript_commit"
	EventAssistantThinking    EventKind = "assistant_thinking"
	EventAssistantTextDelta   EventKind = "assistant_text_delta"
	EventAssistantAudio       EventKind = "assistant_audio"
	EventAssistantDone        EventKind = "assistant_done"
	EventInterrupted          EventKind = "interrupted"
	EventStopped              EventKind = "stopped"
	EventError                EventKind = "error"
)

type Event struct {
	Kind           EventKind
	SessionID      string
	ConversationID string
	State          SessionState
	Text           string
	Audio          []byte
	AudioFormat    AudioFormat
	Final          bool
	Error          string
	At             time.Time
}

type EngineTranscript struct {
	Text  string
	Final bool
}

type RealtimeVoiceEngine interface {
	Start(format AudioFormat) error
	AcceptAudio(frame []byte) ([]EngineTranscript, error)
	Commit() (EngineTranscript, error)
	Synthesize(text string) ([]byte, AudioFormat, error)
	Interrupt() error
	Stop() error
}

type AssistantResponder interface {
	Respond(transcript string) (<-chan string, error)
}

type AssistantResponderFunc func(transcript string) (<-chan string, error)

func (f AssistantResponderFunc) Respond(transcript string) (<-chan string, error) {
	return f(transcript)
}
