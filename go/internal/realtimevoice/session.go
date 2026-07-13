// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package realtimevoice

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

type Session struct {
	id             string
	conversationID string
	workspaceRoot  string
	engine         RealtimeVoiceEngine
	responder      AssistantResponder
	events         chan Event
	done           chan struct{}

	mu          sync.Mutex
	state       SessionState
	started     bool
	stopped     bool
	interrupted bool
	format      AudioFormat
}

type SessionOptions struct {
	ID             string
	ConversationID string
	WorkspaceRoot  string
	Engine         RealtimeVoiceEngine
	Responder      AssistantResponder
	EventBuffer    int
}

func NewSession(opts SessionOptions) (*Session, error) {
	if strings.TrimSpace(opts.ID) == "" {
		return nil, errors.New("session id is required")
	}
	if opts.Engine == nil {
		return nil, errors.New("realtime voice engine is required")
	}
	buffer := opts.EventBuffer
	if buffer <= 0 {
		buffer = 64
	}
	return &Session{
		id:             strings.TrimSpace(opts.ID),
		conversationID: strings.TrimSpace(opts.ConversationID),
		workspaceRoot:  strings.TrimSpace(opts.WorkspaceRoot),
		engine:         opts.Engine,
		responder:      opts.Responder,
		events:         make(chan Event, buffer),
		done:           make(chan struct{}),
		state:          SessionStateIdle,
	}, nil
}

func (s *Session) Events() <-chan Event { return s.events }
func (s *Session) State() SessionState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *Session) Handle(ctx context.Context, msg ClientMessage) error {
	s.mu.Lock()
	stopped := s.stopped
	s.mu.Unlock()
	if stopped && msg.Kind != ClientMessageStop {
		return errors.New("realtime voice session is stopped")
	}
	sessionID := strings.TrimSpace(msg.SessionID)
	if sessionID != "" && sessionID != s.id {
		return errors.New("message session id does not match realtime voice session")
	}

	switch msg.Kind {
	case ClientMessageStart:
		return s.start(msg.AudioFormat)
	case ClientMessageAudio:
		return s.acceptAudio(msg.Audio)
	case ClientMessageCommit:
		return s.commit(ctx, msg.Text)
	case ClientMessageInterrupt:
		return s.interrupt()
	case ClientMessageStop:
		return s.stop()
	default:
		return errors.New("unknown realtime voice client message kind")
	}
}

func (s *Session) start(format AudioFormat) error {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return nil
	}
	s.started = true
	s.format = format.WithDefaults()
	s.mu.Unlock()
	if err := s.engine.Start(s.format); err != nil {
		s.setState(SessionStateError)
		s.emit(Event{Kind: EventError, Error: err.Error()})
		return err
	}
	s.setState(SessionStateListening)
	s.emit(Event{Kind: EventSessionStarted, State: SessionStateListening, AudioFormat: s.format})
	return nil
}

func (s *Session) acceptAudio(audio []byte) error {
	if len(audio) == 0 {
		return nil
	}
	s.setState(SessionStateUserSpeaking)
	transcripts, err := s.engine.AcceptAudio(audio)
	if err != nil {
		s.setState(SessionStateError)
		s.emit(Event{Kind: EventError, Error: err.Error()})
		return err
	}
	for _, tr := range transcripts {
		text := strings.TrimSpace(tr.Text)
		if text == "" {
			continue
		}
		kind := EventUserTranscriptDelta
		if tr.Final {
			kind = EventUserTranscriptCommit
		}
		s.emit(Event{Kind: kind, Text: text, Final: tr.Final})
	}
	return nil
}

func (s *Session) commit(ctx context.Context, explicitText string) error {
	s.setState(SessionStateCommittingUserTurn)
	tr, err := s.engine.Commit()
	if err != nil {
		s.setState(SessionStateError)
		s.emit(Event{Kind: EventError, Error: err.Error()})
		return err
	}
	text := strings.TrimSpace(explicitText)
	if text == "" {
		text = strings.TrimSpace(tr.Text)
	}
	if text != "" {
		s.emit(Event{Kind: EventUserTranscriptCommit, Text: text, Final: true})
	}
	if s.responder == nil || text == "" {
		s.setState(SessionStateListening)
		return nil
	}
	s.setState(SessionStateAssistantThinking)
	s.emit(Event{Kind: EventAssistantThinking})
	stream, err := s.responder.Respond(text)
	if err != nil {
		s.setState(SessionStateError)
		s.emit(Event{Kind: EventError, Error: err.Error()})
		return err
	}
	go s.speakAssistant(ctx, stream)
	return nil
}

func (s *Session) speakAssistant(ctx context.Context, stream <-chan string) {
	var sentence strings.Builder
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.done:
			return
		case chunk, ok := <-stream:
			if !ok {
				s.flushSentence(sentence.String())
				s.emit(Event{Kind: EventAssistantDone, Final: true})
				s.setState(SessionStateListening)
				return
			}
			if s.isInterrupted() {
				return
			}
			s.setState(SessionStateAssistantSpeaking)
			s.emit(Event{Kind: EventAssistantTextDelta, Text: chunk})
			sentence.WriteString(chunk)
			if sentenceComplete(sentence.String()) {
				s.flushSentence(sentence.String())
				sentence.Reset()
			}
		}
	}
}

func (s *Session) flushSentence(text string) {
	text = strings.TrimSpace(text)
	if text == "" || s.isInterrupted() {
		return
	}
	audio, format, err := s.engine.Synthesize(text)
	if err != nil {
		s.setState(SessionStateError)
		s.emit(Event{Kind: EventError, Error: err.Error()})
		return
	}
	if len(audio) > 0 {
		s.emit(Event{Kind: EventAssistantAudio, Text: text, Audio: audio, AudioFormat: format.WithDefaults()})
	}
}

func (s *Session) interrupt() error {
	s.mu.Lock()
	s.interrupted = true
	s.mu.Unlock()
	if err := s.engine.Interrupt(); err != nil {
		s.setState(SessionStateError)
		s.emit(Event{Kind: EventError, Error: err.Error()})
		return err
	}
	s.setState(SessionStateInterrupted)
	s.emit(Event{Kind: EventInterrupted})
	s.setState(SessionStateListening)
	return nil
}

func (s *Session) stop() error {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return nil
	}
	s.stopped = true
	close(s.done)
	s.mu.Unlock()
	s.setState(SessionStateStopping)
	err := s.engine.Stop()
	s.emit(Event{Kind: EventStopped, Final: true})
	close(s.events)
	return err
}

func (s *Session) setState(state SessionState) {
	s.mu.Lock()
	if s.state == state {
		s.mu.Unlock()
		return
	}
	s.state = state
	s.mu.Unlock()
	s.emit(Event{Kind: EventStateChanged, State: state})
}

func (s *Session) emit(event Event) {
	s.mu.Lock()
	stopped := s.stopped
	s.mu.Unlock()
	if stopped && event.Kind != EventStopped && event.Kind != EventStateChanged {
		return
	}
	if event.SessionID == "" {
		event.SessionID = s.id
	}
	if event.ConversationID == "" {
		event.ConversationID = s.conversationID
	}
	if event.At.IsZero() {
		event.At = time.Now().UTC()
	}
	select {
	case s.events <- event:
	default:
		// Preserve live audio responsiveness; drop oldest event when the UI is not draining.
		select {
		case <-s.events:
		default:
		}
		s.events <- event
	}
}

func (s *Session) isInterrupted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.interrupted
}

func sentenceComplete(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	last := text[len(text)-1]
	return last == '.' || last == '!' || last == '?'
}
