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
	permissionPrompter       PermissionPrompter // structured permission prompter (optional)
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
	sessionTracer            *SessionTracer // optional telemetry tracer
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

// WithPermissionPrompter sets a structured permission prompter.
func WithPermissionPrompter(p PermissionPrompter) Option {
	return func(r *ConversationRuntime) { r.permissionPrompter = p }
}

// WithSessionTracer sets an optional session tracer for telemetry.
func WithSessionTracer(t *SessionTracer) Option {
	return func(r *ConversationRuntime) { r.sessionTracer = t }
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

	// Record turn started telemetry
	if r.sessionTracer != nil {
		r.sessionTracer.RecordTurnStarted(userInput)
	}

	// Session-health canary: probe if context was compacted
	if r.session.Compaction != nil {
		if err := r.runSessionHealthProbe(); err != nil {
			return nil, fmt.Errorf("session health probe failed after compaction: %s. The session may be in an inconsistent state. Consider starting a fresh session with /session new.", err)
		}
	}

	// Skip pushing a new user message when the session already ends with a
	// non-assistant message (e.g. a preserved user message or tool results from
	// a prior turn that failed mid-stream). In that case the session still has
	// all the context and we just need to retry the assistant call.
	sessionHasPendingWork := false
	if lastMsg := r.session.LastMessage(); lastMsg != nil {
		sessionHasPendingWork = lastMsg.Role == types.MessageRoleUser || lastMsg.Role == types.MessageRoleTool
	}

	if !sessionHasPendingWork {
		if err := r.session.PushUserText(userInput); err != nil {
			return nil, fmt.Errorf("push user text: %w", err)
		}
	}

	// Pre-flight checks:
	// 1. Handle oversized single user input (e.g., pasting entire files)
	// 2. Compact if session exceeds token threshold

	// Check for oversized first user input that could exceed model limits
	if oversizedTokens, ok := session.CheckForOversizedFirstInput(
		r.session, int(r.autoCompactionThreshold)/4, // Lower threshold for single messages
	); ok {
		fmt.Printf("⚠️  Detected oversized user input (~%d tokens). Truncating to fit context window...\n", oversizedTokens)

		config := session.AggressiveCompactionConfig{
			MaxTokensToPreserve: int(r.autoCompactionThreshold) / 4,
			MinCharsAtStart:     500,
			MinCharsAtEnd:       300,
		}
		session.HandleOversizedFirstInput(r.session, config)
	}

	// Pre-flight: compact if the estimated session token count already
	// exceeds the autocompact threshold, before the request is built.
	// This prevents oversized contexts from being sent when the session
	// grows during tool-use iterations within a single turn.
	if r.apiClient.EstimateTokens(r.session.Messages) >= int(r.autoCompactionThreshold) {
		result, err := session.CompactSession(r.session, session.CompactionConfig{
			InputTokenThreshold: r.autoCompactionThreshold,
		})
		if err == nil && result.RemovedMessageCount > 0 {
			r.mu.Lock()
			r.session.RecordCompaction(result.Summary, result.RemovedMessageCount)
			r.mu.Unlock()
		} else if err != nil {
			// Nothing to compact — we're at the boundary where
			// compactable messages <= preserve_recent_messages.
			// Proceed with whatever context remains instead of failing.
		}
	}

	r.mu.Lock()
	r.currentIteration = 0
	r.mu.Unlock()

	var summary types.TurnSummary
	pendingToolUses := make([]types.AssistantEvent, 0)

	// Create an abort signal for this turn's hook execution
	abortSignal := NewHookAbortSignal()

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

			// Record assistant iteration telemetry
			if r.sessionTracer != nil {
				r.sessionTracer.RecordAssistantIteration(r.currentIteration, len(assistantMsg.Blocks), len(pendingToolUses))
			}
		}

		// Execute pending tool uses
		if len(pendingToolUses) == 0 {
			break // No more tools to execute — turn is complete
		}

		var toolResults []types.ConversationMessage
		for _, tu := range pendingToolUses {
			result, err := r.executeTool(ctx, tu, abortSignal)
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

	// Record turn completed telemetry
	if r.sessionTracer != nil {
		r.sessionTracer.RecordTurnCompleted(
			summary.Iterations,
			len(summary.AssistantMessages),
			len(summary.ToolResults),
			0, // promptCacheEventCount - not tracked in this version
		)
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
	delayNextRetry := false // tracks whether to skip delay on next retry
	for attempt := 0; attempt <= r.emptyStreamRetries; attempt++ {
		if attempt > 0 && delayNextRetry {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			default:
				// Server confirmed prompt processing completed — retry immediately
				delayNextRetry = false
			}
		} else if attempt > 0 {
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
		sawProcessingComplete := false
		for event := range eventsChan {
			switch event.Type {
			case types.EventTextDelta:
				hasContent = true
			case types.EventToolUse:
				hasContent = true
			case types.EventUsage, types.EventMessageStop:
				// These are expected at the end
			case types.EventPromptProcessingDone:
				sawProcessingComplete = true
			default:
				continue
			}

			if hasContent {
				return eventsChan, nil // Re-open channel with buffered content
			}
		}

		lastErr = fmt.Errorf("empty stream response (attempt %d)", attempt+1)
		// Use delay only when we have no evidence the server completed
		// processing (sawProcessingComplete means retry immediately).
		delayNextRetry = !sawProcessingComplete
	}

	return nil, lastErr
}

// executeTool executes a single tool use event and returns the result message.
func (r *ConversationRuntime) executeTool(ctx context.Context, tu types.AssistantEvent, abortSignal *HookAbortSignal) (types.ConversationMessage, error) {
	// Record tool started telemetry
	if r.sessionTracer != nil {
		r.sessionTracer.RecordToolStarted(r.currentIteration, tu.ToolName)
	}

	// Pre-tool hook
	if r.hookRunner != nil {
		hookResult := r.hookRunner.RunPreToolUse(tu.ToolName, tu.ToolInput, abortSignal)

		// Check for permission override from hooks
		if hookResult.Permission != nil {
			if !hookResult.Permission.Allowed {
				return types.NewToolResult(tu.ToolUseID, tu.ToolName, fmt.Sprintf("Permission denied by hook: %s", hookResult.Permission.Reason), false), nil
			}
			// Hook allowed it — skip permission policy check
		} else {
			if hookResult.Cancel {
				return types.NewToolResult(tu.ToolUseID, tu.ToolName, "Tool execution cancelled by hook", false), nil
			}
			if hookResult.Deny {
				return types.NewToolResult(tu.ToolUseID, tu.ToolName, "Tool execution denied by policy", false), nil
			}

			// Permission check (only if no override from hooks)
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
		}
	}

	// Execute the tool via the tool executor
	output, err := r.toolExecutor.Execute(ctx, tu.ToolName, tu.ToolInput)
	if err != nil {
		// Record tool finished telemetry (error path)
		if r.sessionTracer != nil {
			r.sessionTracer.RecordToolFinished(r.currentIteration, tu.ToolName, true)
		}
		// Post-failure hook: notify hooks about the error
		if r.hookRunner != nil {
			r.hookRunner.RunPostToolUseFailure(tu.ToolName, fmt.Sprintf("Error executing tool %s: %v", tu.ToolName, err), abortSignal)
		}
		return types.NewToolResult(tu.ToolUseID, tu.ToolName, fmt.Sprintf("Error: %v", err), true), nil
	}

	// Post-tool hook (success path)
	if r.hookRunner != nil {
		r.hookRunner.RunPostToolUse(tu.ToolName, output, abortSignal)
	}

	// Record tool finished telemetry (success path)
	if r.sessionTracer != nil {
		r.sessionTracer.RecordToolFinished(r.currentIteration, tu.ToolName, false)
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
