// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// IncrementalSseParser re-exports the API-layer SSE parser for runtime use during LLM response streaming. Buffers bytes and splits frames into typed StreamEvents.
package runtime

import (
	"strconv"
	"strings"
)

type SseEvent struct {
	Event *string `json:"event,omitempty"`
	Data  string  `json:"data"`
	ID    *string `json:"id,omitempty"`
	Retry *uint64 `json:"retry,omitempty"`
}

// IncrementalSseParser parses Server-Sent Events incrementally from chunks.
type IncrementalSseParser struct {
	buffer    string
	eventName *string
	dataLines []string
	id        *string
	retry     *uint64
}

// NewIncrementalSseParser constructs and returns incremental sse parser.
func NewIncrementalSseParser() *IncrementalSseParser {
	return &IncrementalSseParser{}
}

// PushChunk feeds a chunk of SSE data and returns any complete events.
func (p *IncrementalSseParser) PushChunk(chunk string) []SseEvent {
	p.buffer += chunk
	var events []SseEvent

	for i := strings.IndexByte(p.buffer, '\n'); i >= 0; i = strings.IndexByte(p.buffer, '\n') {
		line := p.buffer[:i]
		p.buffer = p.buffer[i+1:]
		// strip \r
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		p.processLine(line, &events)
	}

	return events
}

// Finish drains any remaining buffered data and returns leftover events.
func (p *IncrementalSseParser) Finish() []SseEvent {
	var events []SseEvent
	if p.buffer != "" {
		line := strings.TrimRight(p.buffer, "\r")
		p.buffer = ""
		p.processLine(line, &events)
	}
	if ev := p.takeEvent(); ev != nil {
		events = append(events, *ev)
	}
	return events
}

// IncrementalSseParser.processLine implements the process line operation for the
// IncrementalSseParser receiver.
func (p *IncrementalSseParser) processLine(line string, events *[]SseEvent) {
	// Empty line → emit current event and reset
	if line == "" {
		if ev := p.takeEvent(); ev != nil {
			*events = append(*events, *ev)
		}
		return
	}

	// Comment lines start with ':'
	if strings.HasPrefix(line, ":") {
		return
	}

	field, value, _ := strings.Cut(line, ":")
	value = strings.TrimPrefix(value, " ") // optional leading space after colon

	switch field {
	case "event":
		p.eventName = &value
	case "data":
		p.dataLines = append(p.dataLines, value)
	case "id":
		p.id = &value
	case "retry":
		if r, err := strconv.ParseUint(value, 10, 64); err == nil {
			p.retry = &r
		}
	}
}

// IncrementalSseParser.takeEvent implements the take event operation for the
// IncrementalSseParser receiver.
func (p *IncrementalSseParser) takeEvent() *SseEvent {
	if len(p.dataLines) == 0 && p.eventName == nil && p.id == nil && p.retry == nil {
		return nil
	}
	event := SseEvent{
		Data: strings.Join(p.dataLines, "\n"),
	}
	if p.eventName != nil {
		event.Event = p.eventName
		p.eventName = nil
	}
	if p.id != nil {
		event.ID = p.id
		p.id = nil
	}
	if p.retry != nil {
		event.Retry = p.retry
		p.retry = nil
	}
	p.dataLines = nil
	return &event
}
