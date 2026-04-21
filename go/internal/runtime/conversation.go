package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// ConversationRuntime is the core engine that manages conversation turns,
// tool execution, streaming responses, and automatic compaction.
type ConversationRuntime struct {
	session                  *session.Session
	apiClient                *api.Client
	toolExecutor             ToolExecutor
	permissionPolicy         PermissionPolicy
	prompter                 Prompter
	maxIterations            int
	autoCompactionThreshold  uint32
	systemPrompt             string
	temperature              *float64
	maxTokens                int
	stopSequences            []string
	hookRunner               HookRunner
	cumulativeUsage          types.CumulativeUsage
	mu                       sync.Mutex
	emptyStreamRetries       int
	currentIteration         int
}

// Option configures a ConversationRuntime.
type Option func(*ConversationRuntime)

// WithMaxIterations sets the maximum number of tool-use iterations per turn.
func WithMaxIterations(n int) Option {
	return func(r *ConversationRuntime) { r.maxIterations = n }
}

// WithAutoCompactionThreshold sets the input token threshold for auto-compaction.
func WithAutoCompactionThreshold(t uint32) Option {
	return func(r *ConversationRuntime) { r.autoCompactionThreshold = t }
}

// WithPermissionPolicy sets the permission policy for tool execution.
func WithPermissionPolicy(p PermissionPolicy) Option {
	return func(r *ConversationRuntime) { r.permissionPolicy = p }
}

// WithPrompter sets the prompter for interactive permission approval.
func WithPrompter(p Prompter) Option {
	return func(r *ConversationRuntime) { r.prompter = p }
}

// WithHookRunner sets the hook runner for pre/post tool-use hooks.
func WithHookRunner(h HookRunner) Option {
	return func(r *ConversationRuntime) { r.hookRunner = h }
}

// New creates a new ConversationRuntime with the given session and API client.
func New(sess *session.Session, apiClient *api.Client, opts ...Option) *ConversationRuntime {
	r := &ConversationRuntime{
		session:                  sess,
		apiClient:                apiClient,
		maxIterations:            20, // default max iterations per turn
		autoCompactionThreshold:  120_000,
		emptyStreamRetries:       3,
	}

	for _, opt := range opts {
		opt(r)
	}

	return r
}

// RunOption holds options for a single run turn.
type RunOption func(*RunConfig)

// RunConfig holds the configuration for a single run turn.
type RunConfig struct {
	SystemPrompt string
}

func applyRunOptions(opts ...RunOption) *RunConfig {
	cfg := &RunConfig{}
	for _, opt := range opts {
		opt(cfg)
	}
	return cfg
}

// WithSystemPrompt sets the system prompt for this turn.
func WithSystemPrompt(prompt string) RunOption {
	return func(c *RunConfig) { c.SystemPrompt = prompt }
}

// RunTurn executes a single conversation turn: sends user input to the LLM,
// streams the response, executes any tool calls, and handles compaction.
func (r *ConversationRuntime) RunTurn(ctx context.Context, userInput string, opts ...RunOption) (*types.TurnSummary, error) {
	runOpts := applyRunOptions(opts...)

	// Record user prompt in session history
	if err := r.session.PushUserText(userInput); err != nil {
		return nil, fmt.Errorf("push user text: %w", err)
	}

	r.mu.Lock()
	r.currentIteration = 0
	r.mu.Unlock()

	var summary types.TurnSummary
	pendingToolUses := make([]types.AssistantEvent, 0)

	for r.currentIteration < r.maxIterations {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		r.mu.Lock()
		r.currentIteration++
		r.mu.Unlock()

		// Pre-flight: check if we need to compact before sending the request
		if err := r.maybePreflightCompaction(ctx); err != nil {
			return &summary, fmt.Errorf("preflight compaction failed: %w", err)
		}

		// Send message and stream response
		eventsChan, err := r.sendStreamMessage(ctx, userInput, runOpts.SystemPrompt)
		if err != nil {
			return &summary, fmt.Errorf("send stream message: %w", err)
		}

		// Process streamed events
		var assistantMsg types.ConversationMessage
		var toolUses []types.AssistantEvent
		var textBuilder strings.Builder

		for event := range eventsChan {
			switch event.Type {
			case types.EventTextDelta:
				textBuilder.WriteString(event.TextDelta)
			case types.EventToolUse:
				toolUses = append(toolUses, event)
			case types.EventUsage:
				if event.Usage != nil {
					r.cumulativeUsage.Add(*event.Usage)
					summary.Usage.TotalTokens += event.Usage.TotalTokens
					summary.Usage.InputTokens += event.Usage.InputTokens
					summary.Usage.OutputTokens += event.Usage.OutputTokens
				}
			case "error":
				return &summary, fmt.Errorf("stream error: %s", event.TextDelta)
			}
		}

		// Build assistant message from collected events
		if textBuilder.Len() > 0 {
			assistantMsg.Blocks = append(assistantMsg.Blocks, types.ContentBlock{Type: "text", Text: textBuilder.String()})
		}
		for _, tu := range toolUses {
			var inputMap map[string]interface{}
			if err := json.Unmarshal([]byte(tu.ToolInput), &inputMap); err == nil {
				inputBytes, _ := json.Marshal(inputMap)
				assistantMsg.Blocks = append(assistantMsg.Blocks, types.ContentBlock{
					Type: "tool_use", ToolUseID: tu.ToolUseID, ToolName: tu.ToolName, ToolInput: string(inputBytes),
				})
			} else {
				assistantMsg.Blocks = append(assistantMsg.Blocks, types.ContentBlock{
					Type: "tool_use", ToolUseID: tu.ToolUseID, ToolName: tu.ToolName, ToolInput: tu.ToolInput,
				})
			}
		}

		if len(assistantMsg.Blocks) > 0 {
			assistantMsg.Role = types.MessageRoleAssistant
			pendingToolUses = toolUses
			summary.AssistantMessages = append(summary.AssistantMessages, assistantMsg)
		}

		// Execute pending tool uses
		if len(pendingToolUses) == 0 {
			break // No more tools to execute — turn is complete
		}

		var toolResults []types.ConversationMessage
		for _, tu := range pendingToolUses {
			result, err := r.executeTool(ctx, tu)
			if err != nil {
				return &summary, fmt.Errorf("execute tool %s: %w", tu.ToolName, err)
			}
			toolResults = append(toolResults, result)

			// Add tool results to session
			for _, tr := range toolResults {
				if err := r.session.PushMessage(tr); err != nil {
					return &summary, fmt.Errorf("push tool result: %w", err)
				}
			}
		}
		summary.ToolResults = append(summary.ToolResults, toolResults...)

		// Update userInput for next iteration (concatenate tool results context)
		var toolContext strings.Builder
		for _, tr := range toolResults {
			toolContext.WriteString(tr.TextContent())
			toolContext.WriteString("\n")
		}
		userInput = toolContext.String()
	}

	summary.Iterations = r.currentIteration

	// Post-turn: check if we need to compact based on cumulative input tokens
	if err := r.maybePostTurnCompaction(ctx); err != nil {
		return &summary, fmt.Errorf("post-turn compaction failed: %w", err)
	}

	// Save session after turn completion
	if r.session.PersistencePath() != "" {
		if err := r.session.SaveToPath(r.session.PersistencePath()); err != nil {
			return &summary, fmt.Errorf("save session: %w", err)
		}
	}

	return &summary, nil
}

// sendStreamMessage sends a message to the LLM and streams back events.
func (r *ConversationRuntime) sendStreamMessage(ctx context.Context, userInput string, systemPrompt string) (<-chan types.AssistantEvent, error) {
	var messages []types.ConversationMessage
	messages = append(messages, r.session.Messages...)

	// Add current user input if not already the last message
	if len(r.session.Messages) == 0 || !r.session.LastMessage().IsUser() {
		messages = append(messages, types.NewUserText(userInput))
	} else {
		// Replace last user message with new input
		last := r.session.LastMessage()
		last.Blocks = []types.ContentBlock{{Type: "text", Text: userInput}}
	}

	opts := api.SendOptions{
		SystemPrompt:  systemPrompt,
		Temperature:   r.temperature,
		MaxTokens:     r.maxTokens,
		StopSequences: r.stopSequences,
	}

	var lastErr error
	for attempt := 0; attempt <= r.emptyStreamRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Second):
			}
		}

		eventsChan, err := r.apiClient.SendMessage(ctx, messages, opts)
		if err != nil {
			lastErr = err
			continue
		}

		// Check if stream is empty (retry logic)
		var hasContent bool
		for event := range eventsChan {
			switch event.Type {
			case types.EventTextDelta:
				hasContent = true
			case types.EventToolUse:
				hasContent = true
			case types.EventUsage, types.EventMessageStop:
				// These are expected at the end
			default:
				continue
			}

			if hasContent {
				return eventsChan, nil // Re-open channel with buffered content
			}
		}

		lastErr = fmt.Errorf("empty stream response (attempt %d)", attempt+1)
	}

	return nil, lastErr
}

// executeTool executes a single tool use event and returns the result message.
func (r *ConversationRuntime) executeTool(ctx context.Context, tu types.AssistantEvent) (types.ConversationMessage, error) {
	// Pre-tool hook
	if r.hookRunner != nil {
		hookResult := r.hookRunner.RunPreToolUse(tu.ToolName, tu.ToolInput)
		if hookResult.Cancel {
			return types.NewToolResult(tu.ToolUseID, tu.ToolName, "Tool execution cancelled by hook", false), nil
		}
		if hookResult.Deny {
			return types.NewToolResult(tu.ToolUseID, tu.ToolName, "Tool execution denied by policy", false), nil
		}
	}

	// Permission check
	if r.permissionPolicy != nil {
		allowed, reason := r.permissionPolicy.Check(tu.ToolName)
		if !allowed {
			if r.prompter != nil && r.prompter.ShouldAsk() {
				approved := r.prompter.Prompt(fmt.Sprintf("Tool %s requires permission: %s", tu.ToolName, reason))
				if !approved {
					return types.NewToolResult(tu.ToolUseID, tu.ToolName, "Permission denied", false), nil
				}
			} else {
				return types.NewToolResult(tu.ToolUseID, tu.ToolName, fmt.Sprintf("Permission denied: %s", reason), false), nil
			}
		}
	}

	// Execute the tool via the tool executor
	output, err := r.toolExecutor.Execute(ctx, tu.ToolName, tu.ToolInput)
	if err != nil {
		return types.NewToolResult(tu.ToolUseID, tu.ToolName, fmt.Sprintf("Error: %v", err), true), nil
	}

	// Post-tool hook
	if r.hookRunner != nil {
		r.hookRunner.RunPostToolUse(tu.ToolName, output)
	}

	return types.NewToolResult(tu.ToolUseID, tu.ToolName, output, false), nil
}

// maybePreflightCompaction checks if we need to compact before sending the API request.
func (r *ConversationRuntime) maybePreflightCompaction(ctx context.Context) error {
	if r.session.MessageCount() == 0 {
		return nil
	}

	estimatedTokens := r.apiClient.EstimateTokens(r.session.Messages)
	if estimatedTokens < int(r.autoCompactionThreshold) {
		return nil
	}

	result, err := session.CompactSession(r.session, session.CompactionConfig{
		InputTokenThreshold: r.autoCompactionThreshold,
	})
	if err != nil {
		return fmt.Errorf("compaction failed: %w", err)
	}

	r.mu.Lock()
	r.session.RecordCompaction(result.Summary, result.RemovedMessageCount)
	r.mu.Unlock()

	return nil
}

// maybePostTurnCompaction checks if we need to compact after completing a turn.
func (r *ConversationRuntime) maybePostTurnCompaction(ctx context.Context) error {
	cumulativeInput := r.cumulativeUsage.InputTokens
	if cumulativeInput < uint64(r.autoCompactionThreshold) {
		return nil
	}

	result, err := session.CompactSession(r.session, session.CompactionConfig{
		InputTokenThreshold: r.autoCompactionThreshold,
	})
	if err != nil {
		return fmt.Errorf("post-turn compaction failed: %w", err)
	}

	r.mu.Lock()
	r.session.RecordCompaction(result.Summary, result.RemovedMessageCount)
	r.mu.Unlock()

	return nil
}

// Session returns the current session.
func (r *ConversationRuntime) Session() *session.Session { return r.session }

// CumulativeUsage returns the cumulative token usage for this runtime.
func (r *ConversationRuntime) CumulativeUsage() types.CumulativeUsage {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cumulativeUsage
}
