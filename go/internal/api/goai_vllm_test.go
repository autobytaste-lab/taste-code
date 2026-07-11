package api

import (
	"context"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
	"github.com/zendev-sh/goai/provider"
)

func TestForwardGoAIVLLMStreamConvertsCumulativeTextToDeltas(t *testing.T) {
	chunks := make(chan provider.StreamChunk, 5)
	out := make(chan types.AssistantEvent, 8)
	chunks <- provider.StreamChunk{Type: provider.ChunkText, Text: "Hello"}
	chunks <- provider.StreamChunk{Type: provider.ChunkText, Text: "Hello world"}
	chunks <- provider.StreamChunk{Type: provider.ChunkReasoning, Text: "Plan"}
	chunks <- provider.StreamChunk{Type: provider.ChunkReasoning, Text: "Plan carefully"}
	chunks <- provider.StreamChunk{Type: provider.ChunkFinish}
	close(chunks)

	var client Client
	client.forwardGoAIVLLMStream(context.Background(), chunks, out)

	var text, reasoning string
	var stopped bool
	for event := range out {
		switch event.Type {
		case types.EventTextDelta:
			text += event.TextDelta
		case types.EventReasoningDelta:
			reasoning += event.TextDelta
		case types.EventMessageStop:
			stopped = true
		}
	}
	if text != "Hello world" {
		t.Fatalf("forwarded text = %q, want %q", text, "Hello world")
	}
	if reasoning != "Plan carefully" {
		t.Fatalf("forwarded reasoning = %q, want %q", reasoning, "Plan carefully")
	}
	if !stopped {
		t.Fatalf("expected message stop event")
	}
}

func TestForwardGoAIVLLMStreamPreservesPlainTextDeltas(t *testing.T) {
	chunks := make(chan provider.StreamChunk, 3)
	out := make(chan types.AssistantEvent, 8)
	chunks <- provider.StreamChunk{Type: provider.ChunkText, Text: "go"}
	chunks <- provider.StreamChunk{Type: provider.ChunkText, Text: "go"}
	chunks <- provider.StreamChunk{Type: provider.ChunkText, Text: "pher"}
	close(chunks)

	var client Client
	client.forwardGoAIVLLMStream(context.Background(), chunks, out)

	var text string
	for event := range out {
		if event.Type == types.EventTextDelta {
			text += event.TextDelta
		}
	}
	if text != "gogopher" {
		t.Fatalf("forwarded text = %q, want %q", text, "gogopher")
	}
}
