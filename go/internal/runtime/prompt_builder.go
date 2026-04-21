package runtime

import (
	"fmt"
	"strings"
)

// ContextWindow represents a bounded context window for LLM conversations.
type ContextWindow struct {
	maxTokens int
	current   int
	priority  []ContextSlot // ordered by priority for eviction
}

// ContextSlot is an entry in the context window with priority info.
type ContextSlot struct {
	ID        string
	Content   string
	Tokens    int
	Priority  int // higher = keep longer
	CreatedAt int64
}

// NewContextWindow creates a new bounded context window.
func NewContextWindow(maxTokens int) *ContextWindow {
	return &ContextWindow{
		maxTokens: maxTokens,
		priority:  make([]ContextSlot, 0),
	}
}

// Add inserts content into the window, evicting lowest priority if needed.
func (cw *ContextWindow) Add(slot ContextSlot) error {
	cw.priority = append(cw.priority, slot)
	cw.current += slot.Tokens

	// Evict lowest priority slots until we fit
	for cw.current > cw.maxTokens && len(cw.priority) > 1 {
		// Find lowest priority slot (not the system prompt at index 0 if it exists)
		minIdx := -1
		minPri := int(^uint(0) >> 1) // max int
		for i, s := range cw.priority {
			if s.Priority < minPri {
				minPri = s.Priority
				minIdx = i
			}
		}

		if minIdx >= 0 {
			cw.current -= cw.priority[minIdx].Tokens
			cw.priority = append(cw.priority[:minIdx], cw.priority[minIdx+1:]...)
		} else {
			break // Can't evict further
		}
	}

	return nil
}

// GetContent returns all content in priority order.
func (cw *ContextWindow) GetContent() string {
	var sb strings.Builder
	for _, slot := range cw.priority {
		sb.WriteString(slot.Content)
		sb.WriteString("\n---\n")
	}
	return sb.String()
}

// RemainingTokens returns how many tokens are still available.
func (cw *ContextWindow) RemainingTokens() int {
	if cw.maxTokens < cw.current {
		return 0
	}
	return cw.maxTokens - cw.current
}

// Size returns the current token count.
func (cw *ContextWindow) Size() int {
	return cw.current
}

// MaxSize returns the maximum capacity.
func (cw *ContextWindow) MaxSize() int {
	return cw.maxTokens
}

// PromptBuilder constructs LLM prompts with system instructions, context, and conversation history.
type PromptBuilder struct {
	systemPrompt string
	model        string
	temperature  float64
	maxTokens    int
	context      *ContextWindow
	metadata     map[string]string
}

// NewPromptBuilder creates a new prompt builder.
func NewPromptBuilder(systemPrompt string) *PromptBuilder {
	return &PromptBuilder{
		systemPrompt: systemPrompt,
		context:      NewContextWindow(128000), // default 128k context
		metadata:     make(map[string]string),
	}
}

// SetModel sets the target model.
func (pb *PromptBuilder) SetModel(model string) {
	pb.model = model
}

// SetTemperature sets the sampling temperature.
func (pb *PromptBuilder) SetTemperature(temp float64) {
	pb.temperature = temp
}

// SetMaxTokens sets the maximum output tokens.
func (pb *PromptBuilder) SetMaxTokens(n int) {
	pb.maxTokens = n
}

// AddContext adds a context slot with priority.
func (pb *PromptBuilder) AddContext(content string, priority int) error {
	tokens := estimateTokens(content)
	return pb.context.Add(ContextSlot{
		ID:       fmt.Sprintf("ctx-%d", len(pb.context.priority)),
		Content:  content,
		Tokens:   tokens,
		Priority: priority,
		CreatedAt: nowUnix(),
	})
}

// AddMessage adds a conversation message.
func (pb *PromptBuilder) AddMessage(role string, content string) {
	pb.metadata[fmt.Sprintf("msg-%s-%d", role, len(pb.metadata))] = content
}

// Build constructs the final prompt payload.
func (pb *PromptBuilder) Build() map[string]interface{} {
	payload := map[string]interface{}{
		"model":       pb.model,
		"temperature": pb.temperature,
		"max_tokens":  pb.maxTokens,
	}

	if pb.systemPrompt != "" {
		payload["system"] = pb.systemPrompt
	}

	contextContent := pb.context.GetContent()
	if contextContent != "" {
		payload["context"] = contextContent
	}

	return payload
}

// estimateTokens approximates token count (rough heuristic).
func estimateTokens(text string) int {
	// Rough estimate: ~4 chars per token for English text
	n := len(text) / 4
	if n == 0 && len(text) > 0 {
		n = 1
	}
	return n
}

// nowUnix returns current Unix timestamp.
func nowUnix() int64 {
	return 0 // placeholder — use time.Now().Unix() in production
}
