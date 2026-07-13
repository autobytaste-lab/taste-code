// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package realtimevoice

import (
	"context"
	"testing"
	"time"
)

func TestSessionStateStringsAreStable(t *testing.T) {
	cases := map[SessionState]string{
		SessionStateIdle:               "idle",
		SessionStateListening:          "listening",
		SessionStateUserSpeaking:       "user_speaking",
		SessionStateCommittingUserTurn: "committing_user_turn",
		SessionStateAssistantThinking:  "assistant_thinking",
		SessionStateAssistantSpeaking:  "assistant_speaking",
		SessionStateInterrupted:        "interrupted",
		SessionStateStopping:           "stopping",
		SessionStateError:              "error",
	}
	for state, want := range cases {
		if got := state.String(); got != want {
			t.Fatalf("%v.String() = %q, want %q", state, got, want)
		}
	}
}

func TestSessionAudioCommitAndAssistantSpeech(t *testing.T) {
	engine := NewFakeEngine("hello taste code")
	responder := AssistantResponderFunc(func(transcript string) (<-chan string, error) {
		if transcript != "hello taste code" {
			t.Fatalf("transcript = %q", transcript)
		}
		ch := make(chan string, 2)
		ch <- "Hi there."
		ch <- " I can help."
		close(ch)
		return ch, nil
	})
	session, err := NewSession(SessionOptions{ID: "voice-1", Engine: engine, Responder: responder})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := session.Handle(ctx, ClientMessage{Kind: ClientMessageStart}); err != nil {
		t.Fatal(err)
	}
	if err := session.Handle(ctx, ClientMessage{Kind: ClientMessageAudio, Audio: []byte{1, 2, 3}}); err != nil {
		t.Fatal(err)
	}
	if err := session.Handle(ctx, ClientMessage{Kind: ClientMessageCommit}); err != nil {
		t.Fatal(err)
	}

	var sawPartial, sawCommit, sawAudio bool
	for !sawAudio {
		select {
		case event := <-session.Events():
			switch event.Kind {
			case EventUserTranscriptDelta:
				sawPartial = event.Text == "hello taste code"
			case EventUserTranscriptCommit:
				sawCommit = event.Text == "hello taste code"
			case EventAssistantAudio:
				sawAudio = event.Text == "Hi there." && len(event.Audio) > 0
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for assistant audio; partial=%v commit=%v", sawPartial, sawCommit)
		}
	}
	if !sawPartial || !sawCommit || !sawAudio {
		t.Fatalf("missing events: partial=%v commit=%v audio=%v", sawPartial, sawCommit, sawAudio)
	}
}

func TestSessionInterruptStopsAssistantAudio(t *testing.T) {
	engine := NewFakeEngine("talk")
	chunks := make(chan string)
	responder := AssistantResponderFunc(func(transcript string) (<-chan string, error) { return chunks, nil })
	session, err := NewSession(SessionOptions{ID: "voice-2", Engine: engine, Responder: responder})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := session.Handle(ctx, ClientMessage{Kind: ClientMessageStart}); err != nil {
		t.Fatal(err)
	}
	if err := session.Handle(ctx, ClientMessage{Kind: ClientMessageCommit}); err != nil {
		t.Fatal(err)
	}
	if err := session.Handle(ctx, ClientMessage{Kind: ClientMessageInterrupt}); err != nil {
		t.Fatal(err)
	}
	chunks <- "This sentence should not speak."
	close(chunks)
	deadline := time.After(60 * time.Millisecond)
	for {
		select {
		case event := <-session.Events():
			if event.Kind == EventAssistantAudio {
				t.Fatalf("unexpected assistant audio after interrupt: %q", event.Text)
			}
		case <-deadline:
			if !engine.Interrupted {
				t.Fatal("engine was not interrupted")
			}
			return
		}
	}
}
