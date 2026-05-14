package types

import (
	"encoding/json"
	"testing"
)

func TestNewTextDeltaEvent(t *testing.T) {
	e := NewTextDeltaEvent("hello world")
	if e.Type != EventTextDelta {
		t.Errorf("expected type %q, got %q", EventTextDelta, e.Type)
	}
	if e.TextDelta != "hello world" {
		t.Errorf("expected text %q, got %q", "hello world", e.TextDelta)
	}
	if !e.IsText() {
		t.Error("IsText should return true")
	}
	if e.IsToolUse() || e.IsStop() {
		t.Error("IsToolUse and IsStop should return false")
	}
}

func TestNewReasoningDeltaEvent(t *testing.T) {
	e := NewReasoningDeltaEvent("thinking")
	if e.Type != EventReasoningDelta {
		t.Errorf("expected type %q, got %q", EventReasoningDelta, e.Type)
	}
	if e.TextDelta != "thinking" {
		t.Errorf("expected reasoning %q, got %q", "thinking", e.TextDelta)
	}
	if e.IsText() || e.IsToolUse() || e.IsStop() {
		t.Error("reasoning should not be text, tool use, or stop")
	}
}

func TestNewToolUseEvent(t *testing.T) {
	e := NewToolUseEvent("tool-1", "bash", "ls -la")
	if e.Type != EventToolUse {
		t.Errorf("expected type %q, got %q", EventToolUse, e.Type)
	}
	if e.ToolUseID != "tool-1" {
		t.Errorf("expected tool_use_id %q, got %q", "tool-1", e.ToolUseID)
	}
	if e.ToolName != "bash" {
		t.Errorf("expected tool_name %q, got %q", "bash", e.ToolName)
	}
	if e.ToolInput != "ls -la" {
		t.Errorf("expected tool_input %q, got %q", "ls -la", e.ToolInput)
	}
	if !e.IsToolUse() {
		t.Error("IsToolUse should return true")
	}
}

func TestNewUsageEvent(t *testing.T) {
	usage := TokenUsage{InputTokens: 100, OutputTokens: 50, TotalTokens: 150}
	e := NewUsageEvent(usage)
	if e.Type != EventUsage {
		t.Errorf("expected type %q, got %q", EventUsage, e.Type)
	}
	if e.Usage == nil {
		t.Fatal("Usage should not be nil")
	}
	if e.Usage.InputTokens != 100 || e.Usage.OutputTokens != 50 {
		t.Errorf("unexpected usage values: %+v", *e.Usage)
	}
}

func TestNewPromptCacheEvent(t *testing.T) {
	pce := PromptCacheEvent{Unexpected: false, Reason: "normal"}
	e := NewPromptCacheEvent(pce)
	if e.Type != EventPromptCache {
		t.Errorf("expected type %q, got %q", EventPromptCache, e.Type)
	}
	if e.PromptCacheEvent == nil {
		t.Fatal("PromptCacheEvent should not be nil")
	}
	if e.PromptCacheEvent.Unexpected || e.PromptCacheEvent.Reason != "normal" {
		t.Errorf("unexpected prompt cache event: %+v", *e.PromptCacheEvent)
	}
}

func TestNewAutoCompactionEvent(t *testing.T) {
	compaction := AutoCompactionEvent{RemovedMessageCount: 3, Reason: "emergency"}
	e := NewAutoCompactionEvent(compaction)
	if e.Type != EventAutoCompaction {
		t.Errorf("expected type %q, got %q", EventAutoCompaction, e.Type)
	}
	if e.AutoCompaction == nil {
		t.Fatal("AutoCompaction should not be nil")
	}
	if e.AutoCompaction.RemovedMessageCount != 3 || e.AutoCompaction.Reason != "emergency" {
		t.Errorf("unexpected auto compaction event: %+v", *e.AutoCompaction)
	}
}

func TestNewMessageStopEvent(t *testing.T) {
	e := NewMessageStopEvent()
	if e.Type != EventMessageStop {
		t.Errorf("expected type %q, got %q", EventMessageStop, e.Type)
	}
	if !e.IsStop() {
		t.Error("IsStop should return true")
	}
}

func TestEventTypeConstants(t *testing.T) {
	expected := []EventType{
		EventTextDelta, EventReasoningDelta, EventToolUse, EventUsage,
		EventPromptCache, EventMessageStop, EventPromptProcessingDone,
		EventAutoCompaction,
	}
	for _, et := range expected {
		if et == "" {
			t.Errorf("EventType %q should not be empty", et)
		}
	}
}

func TestAutoCompactionEvent(t *testing.T) {
	ace := AutoCompactionEvent{RemovedMessageCount: 5}
	if ace.RemovedMessageCount != 5 {
		t.Errorf("expected count 5, got %d", ace.RemovedMessageCount)
	}
}

func TestTurnSummary(t *testing.T) {
	usage := TokenUsage{InputTokens: 200, OutputTokens: 100, TotalTokens: 300}
	ace := &AutoCompactionEvent{RemovedMessageCount: 3}
	summary := TurnSummary{
		Iterations:        4,
		Usage:             usage,
		AutoCompaction:    ace,
		PromptCacheEvents: []PromptCacheEvent{{Unexpected: false}},
	}
	if summary.Iterations != 4 {
		t.Errorf("expected iterations 4, got %d", summary.Iterations)
	}
	if summary.Usage.TotalTokens != 300 {
		t.Errorf("expected total tokens 300, got %d", summary.Usage.TotalTokens)
	}
	if summary.AutoCompaction == nil || summary.AutoCompaction.RemovedMessageCount != 3 {
		t.Error("auto compaction event mismatch")
	}
	if len(summary.PromptCacheEvents) != 1 {
		t.Errorf("expected 1 prompt cache event, got %d", len(summary.PromptCacheEvents))
	}
}

func TestAssistantEvent_JSONRoundTrip(t *testing.T) {
	e := NewToolUseEvent("t-1", "read_file", `{"path":"test.go"}`)
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded AssistantEvent
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.ToolUseID != "t-1" || decoded.ToolName != "read_file" {
		t.Errorf("round-trip failed: %+v", decoded)
	}
}

func TestAssistantEvent_JSONRoundTrip_Usage(t *testing.T) {
	usage := TokenUsage{InputTokens: 50, OutputTokens: 25, CacheReadInput: 10}
	e := NewUsageEvent(usage)
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded AssistantEvent
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Usage == nil || decoded.Usage.InputTokens != 50 {
		t.Errorf("round-trip failed: %+v", decoded)
	}
}
