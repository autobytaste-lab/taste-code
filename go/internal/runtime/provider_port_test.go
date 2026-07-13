// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

type providerPortStub struct{}

func (*providerPortStub) SendMessage(context.Context, []types.ConversationMessage, api.SendOptions) (<-chan types.AssistantEvent, error) {
	events := make(chan types.AssistantEvent, 2)
	events <- types.NewTextDeltaEvent("done")
	events <- types.NewMessageStopEvent()
	close(events)
	return events, nil
}

func (*providerPortStub) GenerateText(context.Context, []types.ConversationMessage, api.SendOptions) (string, error) {
	return "", nil
}

func (*providerPortStub) EstimateTokens(messages []types.ConversationMessage) int {
	return len(messages)
}

func (*providerPortStub) Provider() config.Provider          { return config.ProviderAnthropic }
func (*providerPortStub) Model() string                      { return "test-model" }
func (*providerPortStub) EffectiveContextWindow() uint32     { return 200_000 }
func (*providerPortStub) UsesLocalOpenAICompatibleAPI() bool { return false }

func TestConversationRuntimeAcceptsProviderPort(t *testing.T) {
	runtime := New(session.New(), &providerPortStub{}, WithAllowedTools([]string{"read_file"}))
	summary, err := runtime.RunTurn(context.Background(), "hello")
	if err != nil {
		t.Fatalf("RunTurn() error = %v", err)
	}
	if len(summary.AssistantMessages) != 1 || summary.AssistantMessages[0].TextContent() != "done" {
		t.Fatalf("assistant messages = %#v", summary.AssistantMessages)
	}
}

func TestConversationRuntimeNormalizesTypedNilProvider(t *testing.T) {
	var provider *api.Client
	runtime := New(session.New(), provider)
	if runtime.provider != nil {
		t.Fatalf("provider = %#v, want nil", runtime.provider)
	}
}

type cancelObservingProvider struct {
	providerPortStub
	canceled chan struct{}
}

func (p *cancelObservingProvider) SendMessage(ctx context.Context, _ []types.ConversationMessage, _ api.SendOptions) (<-chan types.AssistantEvent, error) {
	go func() {
		<-ctx.Done()
		close(p.canceled)
	}()
	events := make(chan types.AssistantEvent, 1)
	events <- types.AssistantEvent{Type: types.EventType("error"), TextDelta: "provider failed"}
	close(events)
	return events, nil
}

func TestSendStreamMessageCancelsFailedProviderAttempt(t *testing.T) {
	provider := &cancelObservingProvider{canceled: make(chan struct{})}
	runtime := New(session.New(), provider, WithAllowedTools([]string{"read_file"}))
	if _, err := runtime.sendStreamMessage(context.Background(), "", nil, nil, false, nil); err == nil {
		t.Fatal("sendStreamMessage() error = nil, want provider stream failure")
	}
	select {
	case <-provider.canceled:
	case <-time.After(time.Second):
		t.Fatal("provider attempt context was not canceled")
	}
}
