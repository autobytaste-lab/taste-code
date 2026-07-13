// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestParseSingleFrame verifies the behavior covered by parse single frame.
func TestParseSingleFrame(t *testing.T) {
	frame := "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"Hi\"}}\n\n"

	event, err := parseFrame(frame)
	if err != nil {
		t.Fatalf("frame should parse: %v", err)
	}
	if event == nil {
		t.Fatal("event should not be nil")
	}
	if event.Type != types.EventContentBlockStart {
		t.Errorf("event type = %s, want %s", event.Type, types.EventContentBlockStart)
	}
	if event.ContentBlockStart == nil {
		t.Fatal("ContentBlockStart should not be nil")
	}
	if event.ContentBlockStart.Index != 0 {
		t.Errorf("index = %d, want 0", event.ContentBlockStart.Index)
	}
	if event.ContentBlockStart.ContentBlock.Type != "text" {
		t.Errorf("content_block type = %s, want text", event.ContentBlockStart.ContentBlock.Type)
	}
	if event.ContentBlockStart.ContentBlock.Text != "Hi" {
		t.Errorf("content_block text = %q, want Hi", event.ContentBlockStart.ContentBlock.Text)
	}
}

// TestParseChunkedStream verifies the behavior covered by parse chunked stream.
func TestParseChunkedStream(t *testing.T) {
	parser := NewSseParser()

	first := []byte(`event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hel`)
	events, err := parser.Push(first)
	if err != nil {
		t.Fatalf("first chunk should buffer: %v", err)
	}
	if len(events) != 0 {
		t.Errorf("expected no events from first chunk, got %d", len(events))
	}

	second := []byte(`lo"}}

`)
	events, err = parser.Push(second)
	if err != nil {
		t.Fatalf("second chunk should parse: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event from second chunk, got %d", len(events))
	}

	event := events[0]
	if event.Type != types.EventContentBlockDelta {
		t.Errorf("event type = %s, want %s", event.Type, types.EventContentBlockDelta)
	}
	if event.ContentBlockDelta == nil {
		t.Fatal("ContentBlockDelta should not be nil")
	}
	if event.ContentBlockDelta.Delta.Text != "Hello" {
		t.Errorf("delta text = %q, want Hello", event.ContentBlockDelta.Delta.Text)
	}
}

// TestIgnoresPingAndDone verifies the behavior covered by ignores ping and done.
func TestIgnoresPingAndDone(t *testing.T) {
	parser := NewSseParser()
	payload := `: keepalive
event: ping
data: {"type":"ping"}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":{"input_tokens":1,"output_tokens":2}}

event: message_stop
data: {"type":"message_stop"}

data: [DONE]

`

	events, err := parser.Push([]byte(payload))
	if err != nil {
		t.Fatalf("parser should succeed: %v", err)
	}
	if len(events) != 2 {
		t.Errorf("expected 2 events (ping and [DONE] ignored), got %d", len(events))
		for i, e := range events {
			t.Logf("event[%d]: type=%s", i, e.Type)
		}
	}

	if events[0].Type != types.EventMessageDelta {
		t.Errorf("first event = %s, want message_delta", events[0].Type)
	}
	if events[1].Type != types.EventMessageStop {
		t.Errorf("second event = %s, want message_stop", events[1].Type)
	}

	// Verify usage from message_delta
	md := events[0].MessageDelta
	if md == nil {
		t.Fatal("message delta should not be nil")
	}
	if md.Usage.InputTokens != 1 {
		t.Errorf("input_tokens = %d, want 1", md.Usage.InputTokens)
	}
	if md.Usage.OutputTokens != 2 {
		t.Errorf("output_tokens = %d, want 2", md.Usage.OutputTokens)
	}
}

// TestIgnoresDataLessEventFrames verifies the behavior covered by ignores data less event frames.
func TestIgnoresDataLessEventFrames(t *testing.T) {
	frame := "event: ping\n\n"
	event, err := parseFrame(frame)
	if err != nil {
		t.Fatalf("frame should parse without error: %v", err)
	}
	if event != nil {
		t.Errorf("expected nil event for data-less frame, got type=%s", event.Type)
	}
}

// TestParseSplitJsonAcrossDataLines verifies the behavior covered by parse split json across
// data lines.
func TestParseSplitJsonAcrossDataLines(t *testing.T) {
	frame := `event: content_block_delta
data: {"type":"content_block_delta","index":0,
data: "delta":{"type":"text_delta","text":"Hello"}}

`

	event, err := parseFrame(frame)
	if err != nil {
		t.Fatalf("frame should parse: %v", err)
	}
	if event == nil {
		t.Fatal("event should not be nil")
	}
	if event.ContentBlockDelta == nil {
		t.Fatal("ContentBlockDelta should not be nil")
	}
	if event.ContentBlockDelta.Delta.Text != "Hello" {
		t.Errorf("delta text = %q, want Hello", event.ContentBlockDelta.Delta.Text)
	}
}

// TestParseThinkingContentBlockStart verifies the behavior covered by parse thinking content
// block start.
func TestParseThinkingContentBlockStart(t *testing.T) {
	frame := `event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":null}}

`

	event, err := parseFrame(frame)
	if err != nil {
		t.Fatalf("frame should parse: %v", err)
	}
	if event == nil || event.ContentBlockStart == nil {
		t.Fatal("event and ContentBlockStart should not be nil")
	}
	if event.ContentBlockStart.ContentBlock.Type != "thinking" {
		t.Errorf("content_block type = %s, want thinking", event.ContentBlockStart.ContentBlock.Type)
	}
}

// TestParseThinkingRelatedDeltas verifies the behavior covered by parse thinking related deltas.
func TestParseThinkingRelatedDeltas(t *testing.T) {
	thinking := `event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"step 1"}}

`
	signature := `event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"sig_123"}}

`

	te, err := parseFrame(thinking)
	if err != nil {
		t.Fatalf("thinking delta should parse: %v", err)
	}
	se, err := parseFrame(signature)
	if err != nil {
		t.Fatalf("signature delta should parse: %v", err)
	}

	if te == nil || se == nil {
		t.Fatal("events should not be nil")
	}

	if te.ContentBlockDelta.Delta.Type != "thinking_delta" {
		t.Errorf("thinking delta type = %s, want thinking_delta", te.ContentBlockDelta.Delta.Type)
	}
	if te.ContentBlockDelta.Delta.Thinking != "step 1" {
		t.Errorf("thinking text = %q, want step 1", te.ContentBlockDelta.Delta.Thinking)
	}

	if se.ContentBlockDelta.Delta.Type != "signature_delta" {
		t.Errorf("signature delta type = %s, want signature_delta", se.ContentBlockDelta.Delta.Type)
	}
	if se.ContentBlockDelta.Delta.Signature != "sig_123" {
		t.Errorf("signature = %q, want sig_123", se.ContentBlockDelta.Delta.Signature)
	}
}

// TestMessageDeltaEmptyUsageDefaults verifies the behavior covered by message delta empty
// usage defaults.
func TestMessageDeltaEmptyUsageDefaults(t *testing.T) {
	frame := `event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{}}

`

	event, err := parseFrame(frame)
	if err != nil {
		t.Fatalf("frame should parse: %v", err)
	}
	if event == nil || event.MessageDelta == nil {
		t.Fatal("event and MessageDelta should not be nil")
	}

	md := event.MessageDelta
	if md.Delta.StopReason == nil || *md.Delta.StopReason != "end_turn" {
		t.Errorf("stop_reason = %v, want end_turn", md.Delta.StopReason)
	}
	if !md.Usage.Default() {
		t.Errorf("usage should be all zeros for empty usage object")
	}
}

// TestSseParserWithContext verifies the behavior covered by sse parser with context.
func TestSseParserWithContext(t *testing.T) {
	parser := NewSseParser().WithContext("anthropic", "claude-sonnet-4-20250514")

	frame := `event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello"}}

`
	events, err := parser.Push([]byte(frame))
	if err != nil {
		t.Fatalf("parser should succeed: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].ContentBlockDelta.Delta.Text != "Hello" {
		t.Errorf("text = %q, want Hello", events[0].ContentBlockDelta.Delta.Text)
	}
}

// TestSseParserFinish verifies the behavior covered by sse parser finish.
func TestSseParserFinish(t *testing.T) {
	parser := NewSseParser()

	// Push partial data that doesn't form a complete frame
	partial := []byte(`event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{}}`)
	events, err := parser.Push(partial)
	if err != nil {
		t.Fatalf("partial push should succeed: %v", err)
	}
	if len(events) != 0 {
		t.Errorf("expected no events from partial data, got %d", len(events))
	}

	// Finish should process the trailing content
	events, err = parser.Finish()
	if err != nil {
		t.Fatalf("finish should succeed: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event from finish, got %d", len(events))
	}
	if events[0].Type != types.EventMessageDelta {
		t.Errorf("event type = %s, want message_delta", events[0].Type)
	}
}

// TestSseParserEmptyFinish verifies the behavior covered by sse parser empty finish.
func TestSseParserEmptyFinish(t *testing.T) {
	parser := NewSseParser()
	events, err := parser.Finish()
	if err != nil {
		t.Fatalf("empty finish should succeed: %v", err)
	}
	if events != nil && len(events) != 0 {
		t.Errorf("expected no events from empty finish, got %d", len(events))
	}
}

// TestParseMessageStart verifies the behavior covered by parse message start.
func TestParseMessageStart(t *testing.T) {
	frame := `event: message_start
data: {"type":"message_start","id":"msg_123","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":10,"output_tokens":0}}

`

	event, err := parseFrame(frame)
	if err != nil {
		t.Fatalf("frame should parse: %v", err)
	}
	if event == nil || event.MessageStart == nil {
		t.Fatal("event and MessageStart should not be nil")
	}
	if event.MessageStart.ID != "msg_123" {
		t.Errorf("id = %q, want msg_123", event.MessageStart.ID)
	}
	if event.MessageStart.Model != "claude-sonnet-4-20250514" {
		t.Errorf("model = %q, want claude-sonnet-4-20250514", event.MessageStart.Model)
	}
	if event.MessageStart.Usage.InputTokens != 10 {
		t.Errorf("input_tokens = %d, want 10", event.MessageStart.Usage.InputTokens)
	}
}

// TestParseMessageStop verifies the behavior covered by parse message stop.
func TestParseMessageStop(t *testing.T) {
	frame := `event: message_stop
data: {"type":"message_stop"}

`

	event, err := parseFrame(frame)
	if err != nil {
		t.Fatalf("frame should parse: %v", err)
	}
	if event == nil || event.MessageStop == nil {
		t.Fatal("event and MessageStop should not be nil")
	}
	if event.Type != types.EventMessageStop {
		t.Errorf("type = %s, want message_stop", event.Type)
	}
}

// TestParseContentBlockStop verifies the behavior covered by parse content block stop.
func TestParseContentBlockStop(t *testing.T) {
	frame := `event: content_block_stop
data: {"type":"content_block_stop","index":0}

`

	event, err := parseFrame(frame)
	if err != nil {
		t.Fatalf("frame should parse: %v", err)
	}
	if event == nil || event.ContentBlockStop == nil {
		t.Fatal("event and ContentBlockStop should not be nil")
	}
	if event.Type != types.EventContentBlockStop {
		t.Errorf("type = %s, want content_block_stop", event.Type)
	}
	if event.ContentBlockStop.Index != 0 {
		t.Errorf("index = %d, want 0", event.ContentBlockStop.Index)
	}
}

// TestParseEmptyFrame verifies the behavior covered by parse empty frame.
func TestParseEmptyFrame(t *testing.T) {
	event, err := parseFrame("")
	if err != nil {
		t.Fatalf("empty frame should not error: %v", err)
	}
	if event != nil {
		t.Errorf("expected nil for empty frame, got type=%s", event.Type)
	}

	event, err = parseFrame("\n\n")
	if err != nil || event != nil {
		t.Fatalf("whitespace-only frame should return nil: err=%v, event=%v", err, event)
	}
}

// TestParseCommentLines verifies the behavior covered by parse comment lines.
func TestParseCommentLines(t *testing.T) {
	frame := `: keepalive
event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"test"}}

`

	event, err := parseFrame(frame)
	if err != nil {
		t.Fatalf("frame with comment should parse: %v", err)
	}
	if event == nil || event.ContentBlockDelta == nil {
		t.Fatal("event and ContentBlockDelta should not be nil")
	}
	if event.ContentBlockDelta.Delta.Text != "test" {
		t.Errorf("text = %q, want test", event.ContentBlockDelta.Delta.Text)
	}
}

// TestParseCrlfLineEndings verifies the behavior covered by parse crlf line endings.
func TestParseCrlfLineEndings(t *testing.T) {
	frame := "event: content_block_delta\r\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"CRLF\"}}\r\n\r\n"

	event, err := parseFrame(frame)
	if err != nil {
		t.Fatalf("frame with CRLF should parse: %v", err)
	}
	if event == nil || event.ContentBlockDelta == nil {
		t.Fatal("event and ContentBlockDelta should not be nil")
	}
	if event.ContentBlockDelta.Delta.Text != "CRLF" {
		t.Errorf("text = %q, want CRLF", event.ContentBlockDelta.Delta.Text)
	}
}

// TestParseMultipleEventsInOnePush verifies the behavior covered by parse multiple events in one push.
func TestParseMultipleEventsInOnePush(t *testing.T) {
	parser := NewSseParser()
	payload := `event: message_start
data: {"type":"message_start","id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello"}}

event: message_stop
data: {"type":"message_stop"}

`

	events, err := parser.Push([]byte(payload))
	if err != nil {
		t.Fatalf("parser should succeed: %v", err)
	}
	if len(events) != 3 {
		t.Errorf("expected 3 events, got %d", len(events))
		for i, e := range events {
			t.Logf("event[%d]: type=%s", i, e.Type)
		}
	}

	if events[0].Type != types.EventMessageStart {
		t.Errorf("first event = %s, want message_start", events[0].Type)
	}
	if events[1].Type != types.EventContentBlockDelta {
		t.Errorf("second event = %s, want content_block_delta", events[1].Type)
	}
	if events[2].Type != types.EventMessageStop {
		t.Errorf("third event = %s, want message_stop", events[2].Type)
	}
}

// TestParseToolUseDelta verifies the behavior covered by parse tool use delta.
func TestParseToolUseDelta(t *testing.T) {
	frame := `event: content_block_delta
data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"name\":\"bash\"}"}}

`

	event, err := parseFrame(frame)
	if err != nil {
		t.Fatalf("frame should parse: %v", err)
	}
	if event == nil || event.ContentBlockDelta == nil {
		t.Fatal("event and ContentBlockDelta should not be nil")
	}
	if event.ContentBlockDelta.Delta.Type != "input_json_delta" {
		t.Errorf("delta type = %s, want input_json_delta", event.ContentBlockDelta.Delta.Type)
	}
	if event.ContentBlockDelta.Delta.PartialJSON != `{"name":"bash"}` {
		t.Errorf("partial_json = %q, want {\"name\":\"bash\"}", event.ContentBlockDelta.Delta.PartialJSON)
	}
}

// TestParseWithProviderContext verifies the behavior covered by parse with provider context.
func TestParseWithProviderContext(t *testing.T) {
	parser := NewSseParser().WithContext("openai", "gpt-4")

	frame := `event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"test"}}

`
	events, err := parser.Push([]byte(frame))
	if err != nil {
		t.Fatalf("parser should succeed with provider context: %v", err)
	}
	if len(events) != 1 || events[0].ContentBlockDelta.Delta.Text != "test" {
		t.Errorf("unexpected result from parsed frame")
	}
}

// TestParsePromptProcessingLifecycleEvents verifies the behavior covered by parse prompt
// processing lifecycle events.
func TestParsePromptProcessingLifecycleEvents(t *testing.T) {
	parser := NewSseParser()
	payload := `event: prompt_processing.start

event: prompt_processing.progress
data: {"progress":0.42}

event: prompt_processing.end

`

	events, err := parser.Push([]byte(payload))
	if err != nil {
		t.Fatalf("parser should succeed: %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("expected 3 prompt-processing events, got %d", len(events))
	}

	if events[0].Type != types.EventPromptProcessing || events[0].PromptProcessing == nil {
		t.Fatalf("start event should be typed prompt_processing: %+v", events[0])
	}
	if events[0].PromptProcessing.Phase != types.PromptProcessingStart {
		t.Errorf("start phase = %s, want %s", events[0].PromptProcessing.Phase, types.PromptProcessingStart)
	}

	if events[1].PromptProcessing == nil || events[1].PromptProcessing.Phase != types.PromptProcessingProgress {
		t.Fatalf("progress event mismatch: %+v", events[1])
	}
	if events[1].PromptProcessing.Progress == nil || *events[1].PromptProcessing.Progress != float32(0.42) {
		t.Errorf("progress = %v, want 0.42", events[1].PromptProcessing.Progress)
	}

	if events[2].PromptProcessing == nil || events[2].PromptProcessing.Phase != types.PromptProcessingEnd {
		t.Errorf("end event mismatch: %+v", events[2])
	}
}

// TestParseInvalidJson verifies the behavior covered by parse invalid json.
func TestParseInvalidJson(t *testing.T) {
	frame := `event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"unclosed

`
	_, err := parseFrame(frame)
	if err == nil {
		t.Error("expected error for invalid JSON frame")
	}
}
