// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Incremental SSE parser: buffers incoming bytes, splits frames on double-newline boundaries, and parses each frame into typed StreamEvent values. Handles both text/event-stream and data: prefixes.
package api

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// SseParser handles chunked Server-Sent Events from LLM API streams.
// It buffers incoming bytes, splits them into frames on double-newline boundaries,
// and parses each frame into typed StreamEvent values.
type SseParser struct {
	buffer   []byte
	provider string
	model    string
}

// NewSseParser creates a new SSE parser with default settings.
func NewSseParser() *SseParser {
	return &SseParser{
		buffer: make([]byte, 0, 4096),
	}
}

// WithContext attaches provider name and model to this parser so that JSON
// deserialization failures within streamed frames carry enough context
// for callers to understand which upstream produced the unparseable payload.
func (p *SseParser) WithContext(provider, model string) *SseParser {
	p.provider = provider
	p.model = model
	return p
}

// Push feeds a chunk of bytes into the parser's buffer and returns any
// fully-formed events that can be extracted from it. The caller should call
// this repeatedly as more data arrives until the stream ends.
func (p *SseParser) Push(chunk []byte) ([]types.StreamEvent, error) {
	p.buffer = append(p.buffer, chunk...)
	var events []types.StreamEvent

	for {
		frame := p.nextFrame()
		if frame == "" {
			break // no complete frame yet
		}
		event, err := parseFrameWithProvider(frame, p.provider, p.model)
		if err != nil {
			return events, err
		}
		if event != nil {
			events = append(events, *event)
		}
	}

	return events, nil
}

// Finish processes any remaining buffered data as a final frame. This should be
// called after the stream ends to handle trailing content that may not have been
// terminated by a double-newline.
func (p *SseParser) Finish() ([]types.StreamEvent, error) {
	if len(p.buffer) == 0 {
		return nil, nil
	}

	trailing := p.buffer
	p.buffer = nil // clear buffer after consuming

	event, err := parseFrameWithProvider(string(trailing), p.provider, p.model)
	if err != nil {
		return nil, err
	}
	if event == nil {
		return nil, nil
	}
	return []types.StreamEvent{*event}, nil
}

// nextFrame extracts the next complete SSE frame from the buffer.
// Frames are delimited by "\n\n" or "\r\n\r\n". Returns empty string if no
// complete frame is available yet (caller should wait for more data).
func (p *SseParser) nextFrame() string {
	// Try \n\n first (most common)
	pos := bytesIndex(p.buffer, []byte("\n\n"))
	if pos >= 0 {
		frame := p.extractFrame(pos, 2)
		return frame
	}

	// Fall back to \r\n\r\n
	pos = bytesIndex(p.buffer, []byte("\r\n\r\n"))
	if pos >= 0 {
		frame := p.extractFrame(pos, 4)
		return frame
	}

	return ""
}

// SseParser.extractFrame implements the extract frame operation for the SseParser receiver.
func (p *SseParser) extractFrame(pos, sepLen int) string {
	frameBytes := make([]byte, len(p.buffer[:pos]))
	copy(frameBytes, p.buffer[:pos])
	p.buffer = append(make([]byte, 0), p.buffer[pos+sepLen:]...)
	return string(frameBytes)
}

// parseFrame parses a single SSE frame into a StreamEvent.
func parseFrame(frame string) (*types.StreamEvent, error) {
	return parseFrameWithProvider(frame, "unknown", "unknown")
}

// parseFrameWithProvider parses an SSE frame with provider context for error messages.
func parseFrameWithProvider(frame, provider, model string) (*types.StreamEvent, error) {
	trimmed := strings.TrimSpace(frame)
	if trimmed == "" {
		return nil, nil
	}

	var dataLines []string
	var eventNames []string

	for _, line := range strings.Split(trimmed, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == ':' {
			continue // skip empty lines and comment lines
		}
		if strings.HasPrefix(line, "event:") {
			eventNames = append(eventNames, strings.TrimSpace(strings.TrimPrefix(line, "event:")))
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}

	// Check for ping events — ignore them
	for _, name := range eventNames {
		if name == "ping" {
			return nil, nil
		}
	}

	if event := parsePromptProcessingEvent(eventNames, dataLines); event != nil {
		return event, nil
	}

	if len(dataLines) == 0 {
		return nil, nil
	}

	payload := strings.Join(dataLines, "\n")
	if payload == "[DONE]" {
		return nil, nil
	}

	event, err := parseEventJSON(payload)
	if err != nil {
		return nil, fmt.Errorf("sse: failed to parse %s/%s event: %w", provider, model, err)
	}
	return event, nil
}

// parsePromptProcessingEvent implements the parse prompt processing event operation.
func parsePromptProcessingEvent(eventNames, dataLines []string) *types.StreamEvent {
	if len(eventNames) == 0 {
		return nil
	}

	var phase types.PromptProcessingPhase
	switch eventNames[len(eventNames)-1] {
	case "prompt_processing.start":
		phase = types.PromptProcessingStart
	case "prompt_processing.progress":
		phase = types.PromptProcessingProgress
	case "prompt_processing.end":
		phase = types.PromptProcessingEnd
	default:
		return nil
	}

	event := &types.PromptProcessingEvent{Phase: phase}
	if phase == types.PromptProcessingProgress {
		event.Progress = parsePromptProcessingProgress(dataLines)
	}
	return &types.StreamEvent{
		Type:             types.EventPromptProcessing,
		PromptProcessing: event,
	}
}

// parsePromptProcessingProgress implements the parse prompt processing progress operation.
func parsePromptProcessingProgress(dataLines []string) *float32 {
	if len(dataLines) == 0 {
		return nil
	}

	payload := strings.Join(dataLines, "\n")
	var raw struct {
		Progress *float64 `json:"progress"`
	}
	if err := json.Unmarshal([]byte(payload), &raw); err == nil && raw.Progress != nil {
		progress := float32(*raw.Progress)
		return &progress
	}

	if f, err := strconv.ParseFloat(strings.TrimSpace(payload), 32); err == nil {
		progress := float32(f)
		return &progress
	}

	return nil
}

// parseEventJSON deserializes a JSON payload into the appropriate StreamEvent type.
func parseEventJSON(payload string) (*types.StreamEvent, error) {
	var raw map[string]interface{}
	if err := json.Unmarshal([]byte(payload), &raw); err != nil {
		return nil, fmt.Errorf("json: %w", err)
	}

	eventType, _ := raw["type"].(string)
	switch eventType {
	case "message_start":
		var evt types.MessageStartEvent
		if err := json.Unmarshal([]byte(payload), &evt); err != nil {
			return nil, fmt.Errorf("message_start: %w", err)
		}
		e := types.StreamEvent{Type: types.EventMessageStart}
		e.MessageStart = &evt
		return &e, nil

	case "content_block_start":
		var evt types.ContentBlockStartEvent
		if err := json.Unmarshal([]byte(payload), &evt); err != nil {
			return nil, fmt.Errorf("content_block_start: %w", err)
		}
		e := types.StreamEvent{Type: types.EventContentBlockStart}
		e.ContentBlockStart = &evt
		return &e, nil

	case "content_block_delta":
		var evt types.ContentBlockDeltaEvent
		if err := json.Unmarshal([]byte(payload), &evt); err != nil {
			return nil, fmt.Errorf("content_block_delta: %w", err)
		}
		e := types.StreamEvent{Type: types.EventContentBlockDelta}
		e.ContentBlockDelta = &evt
		return &e, nil

	case "content_block_stop":
		var evt types.ContentBlockStopEvent
		if err := json.Unmarshal([]byte(payload), &evt); err != nil {
			return nil, fmt.Errorf("content_block_stop: %w", err)
		}
		e := types.StreamEvent{Type: types.EventContentBlockStop}
		e.ContentBlockStop = &evt
		return &e, nil

	case "message_delta":
		var evt types.MessageDeltaEvent
		if err := json.Unmarshal([]byte(payload), &evt); err != nil {
			return nil, fmt.Errorf("message_delta: %w", err)
		}
		e := types.StreamEvent{Type: types.EventMessageDelta}
		e.MessageDelta = &evt
		return &e, nil

	case "message_stop":
		var evt types.MessageStopEvent
		if err := json.Unmarshal([]byte(payload), &evt); err != nil {
			return nil, fmt.Errorf("message_stop: %w", err)
		}
		e := types.StreamEvent{Type: types.EventMessageStop}
		e.MessageStop = &evt
		return &e, nil

	default:
		// Unknown event type — try to parse as generic JSON and return with raw data
		var evt types.GenericEvent
		if err := json.Unmarshal([]byte(payload), &evt); err != nil {
			return nil, fmt.Errorf("unknown event type %q: %w", eventType, err)
		}
		e := types.StreamEvent{Type: types.EventType(eventType)}
		e.Raw = payload
		return &e, nil
	}
}

// bytesIndex finds the first occurrence of sep in data, returning the index or -1.
func bytesIndex(data, sep []byte) int {
	if len(sep) == 0 || len(sep) > len(data) {
		return -1
	}
	for i := 0; i <= len(data)-len(sep); i++ {
		match := true
		for j := range sep {
			if data[i+j] != sep[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
