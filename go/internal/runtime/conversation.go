// ConversationRuntime is the central struct: RunTurn orchestrates LLM requests, tool-use iteration, auto-compaction triggers, stream event dispatching, and token usage tracking per turn.
package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	promptpkg "github.com/autobytaste-lab/tastecode-go/internal/prompt"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const (
	defaultAutoCompactionInputTokensThreshold = 100_000
	defaultMaxOutputTokens                    = 64000
	UnlimitedAutoCompactionThreshold          = ^uint32(0)
	autoCompactionThresholdEnvVar             = "TASTECODE_AUTO_COMPACT_INPUT_TOKENS"
	providerNoContentTimeoutEnvVar            = "TASTECODE_PROVIDER_NO_CONTENT_TIMEOUT_SECONDS"
	maxEmptyStreamRetries                     = 10
	emptyStreamRetryDelay                     = time.Second
	defaultProviderNoContentTimeout           = 0
	defaultAgentProviderNoContentTimeout      = 2 * time.Minute
	maxProgressOnlyAutoContinuations          = 2
	progressOnlyContinuationPrompt            = "Continue the task. Your previous response only described intended work and did not call a tool. If work remains, call the next appropriate tool now. Only provide the final answer after the requested work is complete."
)

var defaultProviderContextToolNames = []string{
	"bash",
	"read_file",
	"write_file",
	"edit_file",
	"glob_search",
	"grep_search",
	"rg",
	"todo_write",
	"tool_search",
	"mcp",
	"list_mcp_resources",
	"read_mcp_resource",
	"mcp_auth",
	"codebase_explore",
	"powershell",
	"cmd",
	"windows_status",
	"autonomous",
	"team_create",
	"team_get",
	"team_list",
	"team_orchestrate",
	"team_cleanup",
	"team_delete",
}

// DefaultMaxIterations returns the unbounded-by-policy runtime iteration cap.
func DefaultMaxIterations() int {
	return int(^uint(0) >> 1)
}

// DefaultAutoCompactionThreshold returns the default input-token threshold used
// before automatic session compaction is attempted.
func DefaultAutoCompactionThreshold() uint32 {
	return defaultAutoCompactionInputTokensThreshold
}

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
	promptContextProvider    promptpkg.ContextProvider
	temperature              *float64
	reasoningEffort          string
	maxTokens                int
	stopSequences            []string
	allowedTools             []string
	pluginTools              []PluginTool
	pluginToolProvider       func() []PluginTool
	hookRunner               HookRunner
	hookProgressReporter     HookProgressReporter // optional progress reporter for long-running hooks
	hookAbortSignal          *HookAbortSignal     // created once per runtime, shared across turns
	parallelism              ParallelismConfig
	usageTracker             UsageTracker
	cumulativeUsage          types.CumulativeUsage
	mu                       sync.Mutex
	emptyStreamRetries       int
	providerNoContentTimeout time.Duration
	currentIteration         int
	preflightAutoCompaction  *types.AutoCompactionEvent
	sessionTracer            *SessionTracer // optional telemetry tracer
	toolErrorDiagnostics     ToolErrorDiagnostics
	logger                   *logger.Logger
	toolDefinitionCacheKey   string
	toolDefinitionCache      []api.ToolDef
	sessionRepo              persist.Repository
	sessionHandle            persist.SessionHandle
	turnEconomyPolicy        TurnEconomyPolicy
	teamMonitorPublisher     TeamMonitorPublisher
	streamedToolUseIDs       map[string]struct{}
	streamedToolUseKeys      map[string]struct{}
}

type ToolErrorDiagnostics interface {
	RecordToolFailure(ToolErrorDiagnosticEvent) error
}

type toolExecutionMetadata struct {
	PluginTool bool
}

type promptContextInvalidator interface {
	Invalidate()
}

type promptTaskContextProvider interface {
	GetTaskContext(query string) (string, error)
}

// Option configures a ConversationRuntime.
type Option func(*ConversationRuntime)

// WithMaxIterations sets the maximum number of tool-use iterations per turn.
func WithMaxIterations(n int) Option {
	return func(r *ConversationRuntime) {
		if n <= 0 {
			r.maxIterations = DefaultMaxIterations()
			return
		}
		r.maxIterations = n
	}
}

// WithAutoCompactionThreshold sets the input token threshold for auto-compaction.
func WithAutoCompactionThreshold(t uint32) Option {
	return func(r *ConversationRuntime) {
		if t == 0 {
			r.autoCompactionThreshold = defaultAutoCompactionInputTokensThreshold
			return
		}
		r.autoCompactionThreshold = t
	}
}

// WithProviderNoContentTimeout sets a watchdog for provider streams that open but
// do not produce assistant-visible text, reasoning, or tool-use events. A zero or
// negative timeout disables the watchdog for interactive callers that want to wait.
func WithProviderNoContentTimeout(timeout time.Duration) Option {
	return func(r *ConversationRuntime) {
		if timeout <= 0 {
			r.providerNoContentTimeout = 0
			return
		}
		r.providerNoContentTimeout = timeout
	}
}

// WithReasoningEffort sets provider reasoning effort for models that support it.
func WithReasoningEffort(effort string) Option {
	return func(r *ConversationRuntime) {
		r.reasoningEffort = strings.TrimSpace(effort)
	}
}

// AutoCompactionThreshold returns the active input-token threshold.
func (r *ConversationRuntime) AutoCompactionThreshold() uint32 {
	if r == nil {
		return defaultAutoCompactionInputTokensThreshold
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.autoCompactionThreshold
}

// SetAutoCompactionThreshold updates the input-token threshold for future turns.
func (r *ConversationRuntime) SetAutoCompactionThreshold(t uint32) {
	if r == nil {
		return
	}
	if t == 0 {
		t = defaultAutoCompactionInputTokensThreshold
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.autoCompactionThreshold = t
}

// WithParallelismConfig sets bounded parallelism for safe runtime operations.
func WithParallelismConfig(cfg ParallelismConfig) Option {
	return func(r *ConversationRuntime) {
		r.parallelism = normalizeParallelismConfig(cfg)
		r.applyParallelismToToolExecutor()
	}
}

// WithTurnEconomyConfig sets the interactive chat turn economy policy.
func WithTurnEconomyConfig(cfg config.TurnEconomyConfig) Option {
	return func(r *ConversationRuntime) {
		r.turnEconomyPolicy = NewTurnEconomyPolicy(cfg)
	}
}

// SetTurnEconomyConfig updates the interactive chat turn economy policy.
func (r *ConversationRuntime) SetTurnEconomyConfig(cfg config.TurnEconomyConfig) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.turnEconomyPolicy = NewTurnEconomyPolicy(cfg)
}

func (r *ConversationRuntime) currentTurnEconomyPolicy() TurnEconomyPolicy {
	if r == nil {
		return NewTurnEconomyPolicy(config.TurnEconomyConfig{})
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.turnEconomyPolicy
}

// WithTeamMonitorPublisher sets the live team monitor event publisher used by team tools.
func WithTeamMonitorPublisher(publisher TeamMonitorPublisher) Option {
	return func(r *ConversationRuntime) {
		r.teamMonitorPublisher = publisher
		r.applyTeamMonitorPublisherToToolExecutor()
	}
}

// SetTeamMonitorPublisher updates the live team monitor publisher for future team tool calls.
func (r *ConversationRuntime) SetTeamMonitorPublisher(publisher TeamMonitorPublisher) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.teamMonitorPublisher = publisher
	r.applyTeamMonitorPublisherToToolExecutor()
}

// WithPermissionPolicy sets the permission policy for tool execution.
func WithPermissionPolicy(p PermissionPolicy) Option {
	return func(r *ConversationRuntime) { r.permissionPolicy = p }
}

// SetPermissionPolicy replaces the active permission policy for future tool calls.
func (r *ConversationRuntime) SetPermissionPolicy(p PermissionPolicy) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.permissionPolicy = p
}

// WithPrompter sets the prompter for interactive permission approval.
func WithPrompter(p Prompter) Option {
	return func(r *ConversationRuntime) { r.prompter = p }
}

// WithHookRunner sets the hook runner for pre/post tool-use hooks.
func WithHookRunner(h HookRunner) Option {
	return func(r *ConversationRuntime) { r.hookRunner = h }
}

// WithHookProgressReporter sets an optional progress reporter for long-running hooks.
func WithHookProgressReporter(rp HookProgressReporter) Option {
	return func(r *ConversationRuntime) { r.hookProgressReporter = rp }
}

// WithPermissionPrompter sets a structured permission prompter.
func WithPermissionPrompter(p PermissionPrompter) Option {
	return func(r *ConversationRuntime) { r.permissionPrompter = p }
}

// WithSessionTracer sets an optional session tracer for telemetry.
func WithSessionTracer(t *SessionTracer) Option {
	return func(r *ConversationRuntime) { r.sessionTracer = t }
}

// WithSessionRepository persists turn snapshots through a backend-neutral
// repository instead of the legacy direct session path.
func WithSessionRepository(repo persist.Repository, handle persist.SessionHandle) Option {
	return func(r *ConversationRuntime) {
		r.sessionRepo = repo
		r.sessionHandle = handle
	}
}

// WithToolErrorDiagnostics sets an optional best-effort recorder for failed tool executions.
func WithToolErrorDiagnostics(recorder ToolErrorDiagnostics) Option {
	return func(r *ConversationRuntime) { r.toolErrorDiagnostics = recorder }
}

// WithLogger sets an optional operational logger for monitoring and tracing.
func WithLogger(l *logger.Logger) Option {
	return func(r *ConversationRuntime) { r.logger = l }
}

// WithToolExecutor overrides the default tool executor.
func WithToolExecutor(exec ToolExecutor) Option {
	return func(r *ConversationRuntime) {
		r.toolExecutor = exec
		r.applyParallelismToToolExecutor()
		r.applyTeamMonitorPublisherToToolExecutor()
	}
}

// WithAllowedTools restricts which tools are advertised to the model.
func WithAllowedTools(tools []string) Option {
	return func(r *ConversationRuntime) {
		if len(tools) == 0 {
			r.allowedTools = nil
			return
		}
		r.allowedTools = append([]string(nil), tools...)
	}
}

// WithPluginTools adds plugin-provided tools to model advertisement and execution.
func WithPluginTools(tools []PluginTool) Option {
	return func(r *ConversationRuntime) {
		if len(tools) == 0 {
			r.pluginTools = nil
			return
		}
		r.pluginTools = append([]PluginTool(nil), tools...)
	}
}

// WithPluginToolProvider adds lazily resolved plugin tools for runtime-managed plugin state.
func WithPluginToolProvider(provider func() []PluginTool) Option {
	return func(r *ConversationRuntime) {
		r.pluginToolProvider = provider
	}
}

// WithPromptContextProvider enriches system prompts with bounded workspace context.
func WithPromptContextProvider(provider promptpkg.ContextProvider) Option {
	return func(r *ConversationRuntime) {
		r.promptContextProvider = provider
	}
}

// WithProjectContext enriches system prompts from a precomputed project context.
func WithProjectContext(pc *ProjectContext) Option {
	return WithPromptContextProvider(staticProjectContextProvider{pc: pc})
}

// WithWorkspacePromptContext enriches system prompts with git and workspace context.
func WithWorkspacePromptContext(rootDir string) Option {
	return WithPromptContextProvider(promptpkg.NewExplorerContextProvider(rootDir))
}

// New creates a new ConversationRuntime with the given session and API client.
func New(sess *session.Session, apiClient *api.Client, opts ...Option) *ConversationRuntime {
	threshold := autoCompactionThresholdFromEnv()
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}

	usageTracker := reconstructUsageTracker(sess)
	r := &ConversationRuntime{
		session:                  sess,
		apiClient:                apiClient,
		toolExecutor:             NewToolExecutor(cwd),
		maxIterations:            DefaultMaxIterations(),
		maxTokens:                runtimeMaxTokensForClient(apiClient),
		autoCompactionThreshold:  threshold,
		emptyStreamRetries:       maxEmptyStreamRetries,
		providerNoContentTimeout: providerNoContentTimeoutFromEnv(),
		parallelism:              DetectParallelism(),
		usageTracker:             *usageTracker,
		cumulativeUsage:          usageTracker.CumulativeUsage(),
		logger:                   logger.Default(),
		turnEconomyPolicy:        NewTurnEconomyPolicy(config.TurnEconomyConfig{}),
	}

	for _, opt := range opts {
		opt(r)
	}
	r.bindSessionTodoStore()

	return r
}

// ConversationRuntime.currentPluginTools implements the current plugin tools operation for the
// ConversationRuntime receiver.
func (r *ConversationRuntime) currentPluginTools() []PluginTool {
	if r.pluginToolProvider == nil {
		return r.pluginTools
	}
	return r.pluginToolProvider()
}

// ConversationRuntime.pushSessionMessage implements the push session message operation for the
// ConversationRuntime receiver.
func (r *ConversationRuntime) pushSessionMessage(ctx context.Context, msg types.ConversationMessage) error {
	if r == nil || r.session == nil {
		return fmt.Errorf("session is nil")
	}
	before := len(r.session.Messages)
	if err := r.session.PushMessage(msg); err != nil {
		return err
	}
	if r.sessionRepo == nil {
		return nil
	}
	if err := r.sessionRepo.AppendMessage(ctx, r.repositorySessionHandle(), msg); err != nil {
		if len(r.session.Messages) == before+1 {
			r.session.Messages = r.session.Messages[:before]
		}
		return err
	}
	return nil
}

// ConversationRuntime.repositorySessionHandle implements the repository session handle
// operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) repositorySessionHandle() persist.SessionHandle {
	handle := r.sessionHandle
	if r == nil || r.session == nil {
		return handle
	}
	if handle.ID == "" {
		handle.ID = r.session.SessionID
	}
	if handle.WorkspaceRoot == "" {
		handle.WorkspaceRoot = r.session.WorkspaceRoot()
	}
	return handle
}

// runtimeMaxTokensForClient implements the runtime max tokens for client operation.
func runtimeMaxTokensForClient(apiClient *api.Client) int {
	if apiClient == nil {
		return defaultMaxOutputTokens
	}
	maxTokens := api.MaxTokensForModel(apiClient.Model())
	if maxTokens == 0 {
		maxTokens = defaultMaxOutputTokens
	}
	return clampMaxOutputTokensForContextWindow(
		int(maxTokens),
		int(apiClient.EffectiveContextWindow()),
	)
}

// clampMaxOutputTokensForContextWindow keeps the requested output budget inside
// the configured effective context window, leaving room for at least half of the
// window to be used by input plus the same safety reserve used by compaction.
func clampMaxOutputTokensForContextWindow(maxTokens int, contextWindow int) int {
	if maxTokens <= 0 {
		maxTokens = defaultMaxOutputTokens
	}
	if contextWindow <= 0 {
		return maxTokens
	}
	maxAllowed := contextWindow/2 - providerContextSafetyReserve(contextWindow)
	minAllowed := contextWindow / 4
	if minAllowed < 1 {
		minAllowed = 1
	}
	if minAllowed > 1024 {
		minAllowed = 1024
	}
	if maxAllowed < minAllowed {
		maxAllowed = minAllowed
	}
	if maxTokens > maxAllowed {
		return maxAllowed
	}
	return maxTokens
}

func appendTurnScopeInstructions(systemPrompt string, instructions string) string {
	trimmed := strings.TrimSpace(instructions)
	if trimmed == "" {
		return systemPrompt
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(systemPrompt, "\n"))
	if b.Len() > 0 {
		b.WriteString("\n\n")
	}
	b.WriteString("## Turn-Scoped Instructions\n")
	b.WriteString("The following user-provided instructions apply only to this turn. Follow them unless they conflict with higher-priority system or safety instructions. Do not persist them as permanent preferences.\n\n")
	b.WriteString(trimmed)
	return b.String()
}

// RunOption holds options for a single run turn.
type RunOption func(*RunConfig)

// ProviderNoContentRecoveryRequest describes a provider stream that stayed open
// without producing assistant-visible content.
type ProviderNoContentRecoveryRequest struct {
	Timeout time.Duration
	Attempt int
	Err     error
}

// ProviderNoContentRecoveryHandler lets interactive callers decide whether a
// stalled provider stream should keep waiting after an explicitly configured
// no-content timeout.
type ProviderNoContentRecoveryHandler func(context.Context, ProviderNoContentRecoveryRequest) (bool, error)

// RunConfig holds the configuration for a single run turn.
type RunConfig struct {
	SystemPrompt                     string
	TurnScopeInstructions            string
	StreamCallback                   func(types.AssistantEvent)
	ProviderNoContentRecoveryHandler ProviderNoContentRecoveryHandler
}

// applyRunOptions implements the apply run options operation.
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

// WithTurnScopeInstructions adds per-turn instructions to the system prompt for this turn only.
func WithTurnScopeInstructions(instructions string) RunOption {
	return func(c *RunConfig) { c.TurnScopeInstructions = instructions }
}

// WithStreamCallback observes assistant stream events as they arrive.
func WithStreamCallback(callback func(types.AssistantEvent)) RunOption {
	return func(c *RunConfig) { c.StreamCallback = callback }
}

// WithProviderNoContentRecoveryHandler lets a caller prompt the user before
// ending a turn whose provider stream produced no assistant content.
func WithProviderNoContentRecoveryHandler(handler ProviderNoContentRecoveryHandler) RunOption {
	return func(c *RunConfig) { c.ProviderNoContentRecoveryHandler = handler }
}

// RunTurn executes a single conversation turn: sends user input to the LLM,
// streams the response, executes any tool calls, and handles compaction.
func (r *ConversationRuntime) RunTurn(ctx context.Context, userInput string, opts ...RunOption) (*types.TurnSummary, error) {
	recordRuntimeTurnStarted()
	defer recordRuntimeTurnFinished()

	runOpts := applyRunOptions(opts...)
	runOpts.SystemPrompt = appendTurnScopeInstructions(runOpts.SystemPrompt, runOpts.TurnScopeInstructions)
	lastRoleBeforeRepair := types.MessageRole("")
	if lastMsg := r.session.LastMessage(); lastMsg != nil {
		lastRoleBeforeRepair = lastMsg.Role
	}
	sessionHistoryBackfilled := r.repairSessionMessagesForProviderReplay()
	if sessionHistoryBackfilled {
		if err := r.saveSessionSnapshot(ctx); err != nil {
			return nil, err
		}
	}

	// Record turn started telemetry
	if r.sessionTracer != nil {
		r.sessionTracer.RecordTurnStarted(userInput)
	}
	r.logInfo("turn.started",
		"session_id", r.session.SessionID,
		"input_chars", len(userInput),
		"estimated_tokens", r.EstimatedTokens(),
		"message_count", len(r.session.Messages),
	)
	r.mu.Lock()
	r.preflightAutoCompaction = nil
	r.mu.Unlock()

	// Session-health canary: probe if context was compacted
	turnHadAutoCompaction := r.session.Compaction != nil
	if r.session.Compaction != nil {
		if err := r.runSessionHealthProbe(); err != nil {
			r.logError("turn.session_health_probe_failed", err,
				"session_id", r.session.SessionID,
				"message_count", len(r.session.Messages),
			)
		}
	}

	// Skip pushing a new user message only when replaying genuinely pending
	// provider work from a prior failed turn. A fresh non-empty prompt must
	// always be appended, even if a prior compaction preserved an older user
	// message at the tail; otherwise local chat-template providers can receive
	// only a continuation summary/old tail and fail with "No user query found in
	// messages" for the user's next prompt.
	sessionHasPendingWork := false
	if strings.TrimSpace(userInput) == "" {
		if lastMsg := r.session.LastMessage(); lastMsg != nil {
			sessionHasPendingWork = lastMsg.Role == types.MessageRoleTool ||
				(lastMsg.Role == types.MessageRoleUser && lastRoleBeforeRepair == types.MessageRoleUser)
		}
	}

	if !sessionHasPendingWork {
		r.InferAutoByTasteFromUserText(userInput)
		if err := r.pushSessionMessage(ctx, types.NewUserText(userInput)); err != nil {
			return nil, fmt.Errorf("push user text: %w", err)
		}
	}

	// Pre-flight checks:
	// 1. Handle oversized single user input (e.g., pasting entire files)
	// 2. Compact if session exceeds token threshold

	// Check for oversized first user input that could exceed model limits
	oversizedSingleMessageThreshold := r.effectiveAutoCompactionThreshold()
	if oversizedSingleMessageThreshold <= 0 {
		oversizedSingleMessageThreshold = defaultAutoCompactionInputTokensThreshold
	}
	if oversizedTokens, ok := session.CheckForOversizedFirstInput(
		r.session, oversizedSingleMessageThreshold/4, // Lower threshold for single messages
	); ok {
		fmt.Printf("⚠️  Detected oversized user input (~%d tokens). Truncating to fit context window...\n", oversizedTokens)

		config := session.AggressiveCompactionConfig{
			MaxTokensToPreserve: oversizedSingleMessageThreshold / 4,
			MinCharsAtStart:     500,
			MinCharsAtEnd:       300,
		}
		session.HandleOversizedFirstInput(r.session, config)
	}

	// Proactive pre-flight: forecast the next task's context demand and compact
	// unrelated or reserve-heavy history before waiting for the fixed threshold.
	// The hard threshold below remains the provider safety net.
	if r.maybeProactiveContextCompaction(ctx, userInput) {
		turnHadAutoCompaction = true
		r.logInfo("turn.proactive_context_compacted",
			"session_id", r.session.SessionID,
			"estimated_tokens", r.EstimatedTokens(),
			"message_count", len(r.session.Messages),
		)
	} else {
		beforeTokens := r.EstimatedTokens()
		if r.maybeRelevanceCompaction(userInput) {
			turnHadAutoCompaction = true
			afterTokens := r.EstimatedTokens()
			removed := 0
			if r.session.Compaction != nil {
				removed = r.session.Compaction.RemovedMessageCount
			}
			r.recordPreflightCompactionEvent(&types.AutoCompactionEvent{
				RemovedMessageCount: removed,
				Reason:              string(ContextCompactionRelevance),
				BeforeTokens:        beforeTokens,
				AfterTokens:         afterTokens,
			})
			r.logInfo("turn.relevance_compacted",
				"session_id", r.session.SessionID,
				"estimated_tokens", r.EstimatedTokens(),
				"message_count", len(r.session.Messages),
			)
		}
	}

	// Pre-flight: compact if the estimated session token count already
	// exceeds the autocompact threshold, before the request is built.
	// This prevents oversized contexts from being sent when the session
	// grows during tool-use iterations within a single turn.
	if threshold := r.effectiveAutoCompactionThreshold(); threshold > 0 && r.apiClient.EstimateTokens(r.session.Messages) >= threshold {
		beforeTokens := r.apiClient.EstimateTokens(r.session.Messages)
		r.logDebug("turn.initial_compaction_needed",
			"session_id", r.session.SessionID,
			"estimated_tokens", beforeTokens,
			"threshold", threshold,
			"message_count", r.session.MessageCount(),
		)
		result, err := session.CompactSession(r.session, session.CompactionConfig{
			PreserveRecentMessages: 4,
			MaxEstimatedTokens:     0, // aggressive — compact as much as possible (matching Rust)
		})
		if err == nil && result.RemovedMessageCount > 0 {
			r.recordPreflightCompactionEvent(&types.AutoCompactionEvent{
				RemovedMessageCount: result.RemovedMessageCount,
				Reason:              string(ContextCompactionEmergency),
				BeforeTokens:        beforeTokens,
				AfterTokens:         r.apiClient.EstimateTokens(r.session.Messages),
			})
			turnHadAutoCompaction = true
			// CompactSession mutates the active session and records compaction
			// metadata; the request will be built from the reduced transcript.
		} else if err != nil {
			r.logError("turn.initial_compaction_failed", err,
				"session_id", r.session.SessionID,
				"estimated_tokens", beforeTokens,
				"threshold", threshold,
			)
		} else {
			r.logDebug("turn.initial_compaction_noop",
				"session_id", r.session.SessionID,
				"estimated_tokens", beforeTokens,
				"threshold", threshold,
				"message_count", r.session.MessageCount(),
			)
		}
	}

	r.mu.Lock()
	r.currentIteration = 0
	r.mu.Unlock()

	var summary types.TurnSummary
	turnEconomyState := NewTurnEconomyTurnState()
	initialUserInput := userInput
	turnEconomyPolicy := r.currentTurnEconomyPolicy()
	r.logInfo("turn.economy_mode_selected",
		"session_id", r.session.SessionID,
		"mode", string(turnEconomyPolicy.Mode()),
		"enabled", turnEconomyPolicy.Enabled(),
	)
	if r.sessionTracer != nil {
		r.sessionTracer.RecordFeatureEvent("turn_economy", "mode_selected", map[string]interface{}{
			"mode":    string(turnEconomyPolicy.Mode()),
			"enabled": turnEconomyPolicy.Enabled(),
		})
	}
	baseRunSystemPrompt := runOpts.SystemPrompt
	runOpts.SystemPrompt = appendTurnEconomyPrompt(baseRunSystemPrompt, turnEconomyPolicy.InitialGuidance())
	attachCurrentAutoCompaction := func() {
		r.mu.Lock()
		preflight := cloneAutoCompactionEvent(r.preflightAutoCompaction)
		r.mu.Unlock()
		if preflight != nil {
			summary.AutoCompaction = mergeAutoCompactionEvents(summary.AutoCompaction, preflight)
		}
	}
	streamedAutoCompactions := make(map[string]struct{})
	streamAutoCompaction := func(event *types.AutoCompactionEvent) {
		if runOpts.StreamCallback == nil || event == nil {
			return
		}
		if event.RemovedMessageCount == 0 && strings.TrimSpace(event.BackupPath) == "" {
			return
		}
		key := autoCompactionStreamKey(event)
		if _, ok := streamedAutoCompactions[key]; ok {
			return
		}
		streamedAutoCompactions[key] = struct{}{}
		runOpts.StreamCallback(types.NewAutoCompactionEvent(*event))
	}
	streamCurrentPreflightAutoCompaction := func() {
		r.mu.Lock()
		preflight := cloneAutoCompactionEvent(r.preflightAutoCompaction)
		r.mu.Unlock()
		streamAutoCompaction(preflight)
	}
	streamCurrentPreflightAutoCompaction()
	pendingToolUses := make([]types.AssistantEvent, 0)
	var transientProviderMessages []types.ConversationMessage
	forceRequiredToolChoice := false
	progressOnlyContinuations := 0

	// Create an abort signal for this turn's hook execution
	abortSignal := NewHookAbortSignal()

	for r.currentIteration < r.maxIterations {
		select {
		case <-ctx.Done():
			turnEconomyState.TerminalOutcome = "cancel"
			return nil, ctx.Err()
		default:
		}

		r.mu.Lock()
		r.currentIteration++
		r.mu.Unlock()
		r.recordTurnLoopTrace("model_request_start", map[string]interface{}{
			"iteration":                   r.currentIteration,
			"message_count":               r.session.MessageCount(),
			"last_message_role":           lastSessionMessageRole(r.session),
			"transient_message_count":     len(transientProviderMessages),
			"force_required_tool_choice":  forceRequiredToolChoice,
			"turn_had_auto_compaction":    turnHadAutoCompaction,
			"progress_only_continuations": progressOnlyContinuations,
		})

		// Pre-flight: compact before sending the request when possible.
		// If no more messages can be removed, continue with the remaining
		// transcript instead of ending the turn before the provider request.
		if r.maybePreflightCompaction(ctx) {
			r.recordTurnLoopTrace("preflight_compaction_blocked_request", map[string]interface{}{
				"iteration":        r.currentIteration,
				"message_count":    r.session.MessageCount(),
				"estimated_tokens": r.EstimatedTokens(),
			})
			break
		}
		r.mu.Lock()
		turnHadAutoCompaction = turnHadAutoCompaction || r.preflightAutoCompaction != nil
		r.mu.Unlock()
		streamCurrentPreflightAutoCompaction()

		// Send message and stream response
		turnEconomyState.RecordModelRequest()
		eventsChan, err := r.sendStreamMessage(ctx, runOpts.SystemPrompt, runOpts.StreamCallback, transientProviderMessages, forceRequiredToolChoice, runOpts.ProviderNoContentRecoveryHandler)
		transientProviderMessages = nil
		forceRequiredToolChoice = false
		if err != nil {
			errMsg := fmt.Sprintf("send stream message: %s", err)
			r.recordTurnFailed("send_stream", r.currentIteration, errMsg)
			r.logError("turn.send_stream_failed", err,
				"session_id", r.session.SessionID,
				"iteration", r.currentIteration,
			)
			turnEconomyState.TerminalOutcome = "error"
			attachCurrentAutoCompaction()
			return &summary, fmt.Errorf("send stream message: %w", err)
		}

		// Process streamed events
		assistantMsg, usage, promptCacheEvents, err := r.buildAssistantMessage(eventsChan, runOpts.StreamCallback)
		if err != nil {
			errMsg := fmt.Sprintf("build assistant message: %s", err)
			r.recordTurnFailed("build_assistant", r.currentIteration, errMsg)
			r.logError("turn.build_assistant_failed", err,
				"session_id", r.session.SessionID,
				"iteration", r.currentIteration,
			)
			turnEconomyState.TerminalOutcome = "error"
			attachCurrentAutoCompaction()
			return &summary, fmt.Errorf("build assistant message: %w", err)
		}

		if usage != nil {
			r.cumulativeUsage.Add(*usage)
			r.usageTracker.Record(*usage)
			summary.Usage = *usage
			if r.sessionTracer != nil {
				r.sessionTracer.RecordLLMUsage(r.currentIteration, r.apiClient.Provider().String(), r.apiClient.Model(), *usage)
			}
		}
		summary.PromptCacheEvents = append(summary.PromptCacheEvents, promptCacheEvents...)

		if len(assistantMsg.Blocks) > 0 {
			assistantMsg.Role = types.MessageRoleAssistant
			pendingToolUses = collectToolUses(assistantMsg)
			for _, pending := range pendingToolUses {
				r.recordRuntimeToolTrace("assistant_pending_tool", map[string]interface{}{
					"tool_use_id":       pending.ToolUseID,
					"tool_name":         pending.ToolName,
					"input_bytes":       len(pending.ToolInput),
					"input_fingerprint": runtimeToolInputFingerprint(pending.ToolName, pending.ToolInput),
				})
			}
			summary.AssistantMessages = append(summary.AssistantMessages, assistantMsg)
			sessionAssistantMsg, sessionToolInputsCompacted := compactAssistantToolUseInputsForSession(assistantMsg)
			r.recordTurnLoopTrace("assistant_message_built", map[string]interface{}{
				"iteration":                     r.currentIteration,
				"block_count":                   len(assistantMsg.Blocks),
				"text_chars":                    len(assistantMsg.TextContent()),
				"text_preview":                  traceTextPreview(assistantMsg.TextContent(), 240),
				"pending_tool_uses":             len(pendingToolUses),
				"pending_tool_names":            assistantEventToolNames(pendingToolUses),
				"session_tool_inputs_compacted": sessionToolInputsCompacted,
				"message_count_before_push":     r.session.MessageCount(),
			})

			// Push assistant message to session after each iteration (Rust does this)
			if err := r.pushSessionMessage(ctx, sessionAssistantMsg); err != nil {
				attachCurrentAutoCompaction()
				return &summary, fmt.Errorf("push assistant message: %w", err)
			}

			// Record assistant iteration telemetry
			if r.sessionTracer != nil {
				r.sessionTracer.RecordAssistantIteration(r.currentIteration, len(assistantMsg.Blocks), len(pendingToolUses))
			}
		}

		// Execute pending tool uses
		if len(pendingToolUses) == 0 {
			progressOnly := assistantTextLooksProgressOnly(assistantMsg.TextContent())
			shouldAutoContinue := r.shouldAutoContinueProgressOnlyAssistant(assistantMsg, turnHadAutoCompaction)
			r.recordTurnLoopTrace("no_pending_tools", map[string]interface{}{
				"iteration":                   r.currentIteration,
				"text_chars":                  len(assistantMsg.TextContent()),
				"text_preview":                traceTextPreview(assistantMsg.TextContent(), 240),
				"progress_only":               progressOnly,
				"auto_continue":               shouldAutoContinue,
				"turn_had_auto_compaction":    turnHadAutoCompaction,
				"uses_local_openai_compat":    r.apiClient != nil && r.apiClient.UsesLocalOpenAICompatibleAPI(),
				"progress_only_continuations": progressOnlyContinuations,
			})
			if shouldAutoContinue {
				if progressOnlyContinuations >= maxProgressOnlyAutoContinuations {
					err := fmt.Errorf("Context was compacted, but the model stopped without continuing the task after %d retry attempts. The last response only described intended work and did not call a tool or provide a final answer.", progressOnlyContinuations)
					r.recordTurnFailed("progress_only_no_tool", r.currentIteration, err.Error())
					r.logError("turn.progress_only_without_tool", err,
						"session_id", r.session.SessionID,
						"iteration", r.currentIteration,
						"continuation_attempts", progressOnlyContinuations,
					)
					turnEconomyState.TerminalOutcome = "error"
					attachCurrentAutoCompaction()
					return &summary, err
				}
				progressOnlyContinuations++
				transientProviderMessages = []types.ConversationMessage{types.NewUserText(progressOnlyContinuationPrompt)}
				forceRequiredToolChoice = true
				r.logInfo("turn.progress_only_auto_continue",
					"session_id", r.session.SessionID,
					"iteration", r.currentIteration,
					"attempt", progressOnlyContinuations,
				)
				continue
			}
			break // No more tools to execute — turn is complete
		}
		progressOnlyContinuations = 0
		pendingToolUses = r.dedupeAssistantToolUseEvents(pendingToolUses)

		r.recordTurnLoopTrace("tool_round_start", map[string]interface{}{
			"iteration":          r.currentIteration,
			"pending_tool_uses":  len(pendingToolUses),
			"pending_tool_names": assistantEventToolNames(pendingToolUses),
		})
		toolResults, err := r.executeToolUses(ctx, pendingToolUses, abortSignal, runOpts.StreamCallback)
		if err != nil {
			errMsg := fmt.Sprintf("execute tools: %s", err)
			r.recordTurnFailed("execute_tools", r.currentIteration, errMsg)
			turnEconomyState.TerminalOutcome = "error"
			attachCurrentAutoCompaction()
			return &summary, err
		}
		observations := make([]TurnEconomyToolObservation, 0, len(pendingToolUses))
		for i, toolUse := range pendingToolUses {
			hasUsefulOutput := false
			obs := TurnEconomyToolObservation{
				ToolName: toolUse.ToolName,
				Kind:     classifyTurnEconomyTool(toolUse.ToolName),
				Success:  true,
			}
			if i < len(toolResults) {
				hasUsefulOutput = toolResultHasUsefulOutput(toolUse.ToolName, toolResults[i])
				obs.Empty = !hasUsefulOutput
			}
			observations = append(observations, obs)
		}
		turnEconomyState.RecordToolRound(observations)
		providerToolResults := make([]types.ConversationMessage, 0, len(toolResults))
		for _, result := range toolResults {
			sessionResult, compacted := compactToolResultMessageForContext(result)
			providerToolResults = append(providerToolResults, sessionResult)
			r.recordToolResultContextTelemetry(result, sessionResult, compacted)
			if compacted {
				r.logInfo("tool.result_context_compacted",
					"session_id", r.session.SessionID,
					"iteration", r.currentIteration,
				)
			}
			if err := r.pushSessionMessage(ctx, sessionResult); err != nil {
				turnEconomyState.TerminalOutcome = "error"
				attachCurrentAutoCompaction()
				return &summary, fmt.Errorf("push tool result: %w", err)
			}
		}
		summary.ToolResults = append(summary.ToolResults, toolResults...)
		resultNames, resultBytes, resultErrors := toolResultTraceSummary(toolResults)
		traceAttrs := map[string]interface{}{
			"iteration":          r.currentIteration,
			"tool_results":       len(toolResults),
			"tool_names":         resultNames,
			"tool_output_bytes":  resultBytes,
			"tool_error_results": resultErrors,
			"message_count":      r.session.MessageCount(),
			"estimated_tokens":   r.EstimatedTokens(),
		}
		mergeToolResultContextAggregateTraceAttrs(traceAttrs, toolResultContextAggregate(toolResults, providerToolResults))
		r.recordTurnLoopTrace("tool_results_appended", traceAttrs)

		// Update userInput for next iteration (concatenate tool results context)
		var toolContext strings.Builder
		for _, tr := range toolResults {
			toolContext.WriteString(tr.TextContent())
			toolContext.WriteString("\n")
		}
		userInput = toolContext.String()
		if nudge := turnEconomyPolicy.FinalAnswerNudgeForPrompt(turnEconomyState, initialUserInput); nudge != "" {
			transientProviderMessages = []types.ConversationMessage{types.NewUserText(nudge)}
			r.recordTurnLoopTrace("final_answer_nudge_scheduled", map[string]interface{}{
				"iteration":      r.currentIteration,
				"nudge_chars":    len(nudge),
				"next_iteration": r.currentIteration + 1,
			})
		} else {
			transientProviderMessages = nil
		}
		r.recordTurnLoopTrace("continue_after_tool_results", map[string]interface{}{
			"iteration":               r.currentIteration,
			"next_iteration":          r.currentIteration + 1,
			"transient_message_count": len(transientProviderMessages),
			"message_count":           r.session.MessageCount(),
			"estimated_tokens":        r.EstimatedTokens(),
		})
		runOpts.SystemPrompt = appendTurnEconomyPrompt(baseRunSystemPrompt, turnEconomyPolicy.InitialGuidance())
	}

	if len(pendingToolUses) > 0 || len(transientProviderMessages) > 0 {
		err := fmt.Errorf("maximum assistant/tool iterations (%d) reached before a final assistant response", r.maxIterations)
		r.recordTurnFailed("max_iterations", r.currentIteration, err.Error())
		r.logError("turn.max_iterations_exhausted", err,
			"session_id", r.session.SessionID,
			"iteration", r.currentIteration,
			"pending_tool_uses", len(pendingToolUses),
			"pending_progress_continuation", len(transientProviderMessages) > 0,
		)
		turnEconomyState.TerminalOutcome = "error"
		attachCurrentAutoCompaction()
		return &summary, err
	}

	summary.Iterations = r.currentIteration

	// Post-turn: check if we need to compact based on cumulative input tokens
	r.mu.Lock()
	preflightAutoCompaction := cloneAutoCompactionEvent(r.preflightAutoCompaction)
	r.mu.Unlock()
	postTurnAutoCompaction := r.maybePostTurnCompaction()
	if postTurnAutoCompaction != nil {
		r.traceContextCompaction("post_turn", postTurnAutoCompaction)
		streamAutoCompaction(postTurnAutoCompaction)
	}
	autoCompaction := mergeAutoCompactionEvents(preflightAutoCompaction, postTurnAutoCompaction)
	summary.AutoCompaction = autoCompaction

	if err := r.saveSessionSnapshot(ctx); err != nil {
		return &summary, err
	}

	if turnEconomyState.TerminalOutcome == "" {
		turnEconomyState.TerminalOutcome = "answer"
	}
	diag := turnEconomyState.Diagnostics(turnEconomyPolicy.Mode())
	r.logInfo("turn.economy",
		"session_id", r.session.SessionID,
		"mode", diag.Mode,
		"model_requests", diag.ModelRequests,
		"tool_rounds", diag.ToolRounds,
		"tool_calls", diag.ToolCalls,
		"read_tool_calls", diag.ReadToolCalls,
		"write_tool_calls", diag.WriteToolCalls,
		"external_tool_calls", diag.ExternalToolCalls,
		"unknown_tool_calls", diag.UnknownToolCalls,
		"useful_evidence", diag.UsefulEvidenceObserved,
		"final_answer_nudge", diag.FinalAnswerNudgeSent,
		"terminal_outcome", diag.TerminalOutcome,
	)

	// Record turn completed telemetry
	if r.sessionTracer != nil {
		r.sessionTracer.RecordTurnCompleted(
			summary.Iterations,
			len(summary.AssistantMessages),
			len(summary.ToolResults),
			len(summary.PromptCacheEvents),
		)
	}
	r.logInfo("turn.completed",
		"session_id", r.session.SessionID,
		"iterations", summary.Iterations,
		"assistant_messages", len(summary.AssistantMessages),
		"tool_results", len(summary.ToolResults),
		"estimated_tokens", r.EstimatedTokens(),
		"usage_total_tokens", summary.Usage.TotalTokens,
	)

	return &summary, nil
}

// ConversationRuntime.repairSessionMessagesForProviderReplay implements the repair session
// messages for provider replay operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) repairSessionMessagesForProviderReplay() bool {
	if r == nil || r.session == nil || len(r.session.Messages) == 0 {
		return false
	}
	beforeMessages := len(r.session.Messages)
	beforeBlocks := countMessageBlocks(r.session.Messages)
	repaired := session.RepairMalformedMessages(r.session.Messages)
	afterMessages := len(repaired)
	afterBlocks := countMessageBlocks(repaired)
	repairedChanged := beforeMessages != afterMessages || beforeBlocks != afterBlocks
	if beforeMessages != afterMessages || beforeBlocks != afterBlocks {
		r.logInfo("turn.repaired_provider_replay_messages",
			"session_id", r.session.SessionID,
			"before_messages", beforeMessages,
			"after_messages", afterMessages,
			"before_blocks", beforeBlocks,
			"after_blocks", afterBlocks,
		)
	}
	backfilled, backfillChanged := compactPersistedSessionHistoryMessages(repaired)
	if backfillChanged {
		r.logInfo("turn.backfilled_session_history_compaction",
			"session_id", r.session.SessionID,
			"message_count", len(backfilled),
		)
	}
	r.session.Messages = backfilled
	return repairedChanged || backfillChanged
}

func (r *ConversationRuntime) saveSessionSnapshot(ctx context.Context) error {
	if r == nil || r.session == nil {
		return fmt.Errorf("session is nil")
	}
	if r.sessionRepo != nil {
		handle := r.repositorySessionHandle()
		saveURI := handle.URI
		if saveURI == "" {
			saveURI = r.session.PersistencePath()
		}
		start := time.Now()
		if err := r.sessionRepo.SaveSnapshot(ctx, handle, r.session); err != nil {
			if r.sessionTracer != nil {
				r.sessionTracer.RecordSessionSave(saveURI, durationSinceMillis(start), err.Error())
			}
			return fmt.Errorf("save session: %w", err)
		}
		if r.sessionTracer != nil {
			r.sessionTracer.RecordSessionSave(saveURI, durationSinceMillis(start), "")
		}
		return nil
	}
	if r.session.PersistencePath() == "" {
		return nil
	}
	path := r.session.PersistencePath()
	start := time.Now()
	if err := r.session.SaveToPath(path); err != nil {
		if r.sessionTracer != nil {
			r.sessionTracer.RecordSessionSave(path, durationSinceMillis(start), err.Error())
		}
		return fmt.Errorf("save session: %w", err)
	}
	if r.sessionTracer != nil {
		r.sessionTracer.RecordSessionSave(path, durationSinceMillis(start), "")
	}
	return nil
}

func compactPersistedSessionHistoryMessages(messages []types.ConversationMessage) ([]types.ConversationMessage, bool) {
	if len(messages) == 0 {
		return messages, false
	}
	var compacted []types.ConversationMessage
	changed := false
	for i, msg := range messages {
		next := msg
		var ok bool
		switch msg.Role {
		case types.MessageRoleAssistant:
			next, ok = compactAssistantToolUseInputsForSession(msg)
		case types.MessageRoleTool:
			next, ok = compactToolResultMessageForContext(msg)
		}
		if !ok {
			continue
		}
		if compacted == nil {
			compacted = append([]types.ConversationMessage(nil), messages...)
		}
		compacted[i] = next
		changed = true
	}
	if !changed {
		return messages, false
	}
	return compacted, true
}

// countMessageBlocks implements the count message blocks operation.
func countMessageBlocks(messages []types.ConversationMessage) int {
	total := 0
	for _, msg := range messages {
		total += len(msg.Blocks)
	}
	return total
}

// sendStreamMessage sends a message to the LLM and streams back events.
// It uses session.Messages directly — no need to duplicate user input
// because the user message is already pushed to the session in RunTurn.
func (r *ConversationRuntime) sendStreamMessage(ctx context.Context, systemPrompt string, streamCallback func(types.AssistantEvent), transientMessages []types.ConversationMessage, forceRequiredToolChoice bool, noContentRecovery ProviderNoContentRecoveryHandler) (<-chan types.AssistantEvent, error) {
	sessionMessages := r.session.Messages
	providerMessages := sessionMessages
	if len(transientMessages) > 0 {
		providerMessages = append(append([]types.ConversationMessage(nil), sessionMessages...), transientMessages...)
	}
	tools, err := r.apiToolDefinitionsForSend()
	if err != nil {
		return nil, err
	}

	opts := api.SendOptions{
		SystemPrompt:           r.enrichedSystemPrompt(systemPrompt, latestUserText(sessionMessages)),
		Tools:                  tools,
		Temperature:            r.temperature,
		ReasoningEffort:        r.reasoningEffort,
		MaxTokens:              r.maxTokens,
		EffectiveContextWindow: r.apiClient.EffectiveContextWindow(),
		StopSequences:          r.stopSequences,
	}
	if len(tools) > 0 {
		toolChoice := "auto"
		if forceRequiredToolChoice {
			toolChoice = "required"
		}
		opts.ToolChoice = &api.ToolChoice{Type: toolChoice}
	}
	providerBudget := r.providerWindowCompactionThreshold()
	if providerBudget > 0 {
		providerBudget -= providerRequestOverheadTokens(opts)
		if providerBudget < 1 {
			providerBudget = 1
		}
	}
	messages, contextCompacted := projectMessagesForProviderContext(providerMessages, providerBudget, r.apiClient.EstimateTokens)
	rawTokens := r.apiClient.EstimateTokens(providerMessages)
	projectedTokens := r.apiClient.EstimateTokens(messages)
	systemPromptTokens := estimateCharsAsTokens(len(opts.SystemPrompt))
	toolSchemaTokens := estimateToolSchemaTokens(tools)
	r.recordTurnLoopTrace("provider_context_attribution", map[string]interface{}{
		"iteration":                                r.currentIteration,
		"context_compacted":                        contextCompacted,
		"provider_budget":                          providerBudget,
		"raw_total_tokens":                         rawTokens,
		"projected_total_tokens":                   projectedTokens,
		"saved_tokens":                             max(0, rawTokens-projectedTokens),
		"system_prompt_tokens":                     systemPromptTokens,
		"tool_schema_tokens":                       toolSchemaTokens,
		"tool_count":                               len(tools),
		"raw_request_total_estimated_tokens":       rawTokens + systemPromptTokens + toolSchemaTokens,
		"projected_request_total_estimated_tokens": projectedTokens + systemPromptTokens + toolSchemaTokens,
		"raw":       tokenAttributionForMessages(providerMessages, rawTokens).traceAttrs(),
		"projected": tokenAttributionForMessages(messages, projectedTokens).traceAttrs(),
	})
	if contextCompacted {
		r.logInfo("turn.provider_context_compacted",
			"session_id", r.session.SessionID,
			"original_message_count", len(r.session.Messages),
			"projected_message_count", len(messages),
			"original_tokens", rawTokens,
			"projected_tokens", projectedTokens,
			"saved_tokens", max(0, rawTokens-projectedTokens),
			"provider_budget", providerBudget,
		)
		if r.sessionTracer != nil {
			r.sessionTracer.RecordProviderContextProjection(rawTokens, projectedTokens, len(providerMessages), len(messages))
		}
	}

	var lastErr error
	delayNextRetry := false // tracks whether to skip delay on next retry
	for attempt := 0; ; attempt++ {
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
			case <-time.After(emptyStreamRetryDelay):
			}
		}

		if streamCallback != nil {
			streamCallback(types.NewMessageStartEvent())
		}
		attemptNumber := uint32(attempt + 1)
		if r.sessionTracer != nil {
			r.sessionTracer.RecordHTTPRequestStarted(attemptNumber, "POST", "/provider/messages", r.providerRequestTelemetryAttrs())
		}
		requestStart := time.Now()
		attemptCtx, cancelAttempt := context.WithCancel(ctx)
		eventsChan, err := r.apiClient.SendMessage(attemptCtx, messages, opts)
		if err != nil {
			cancelAttempt()
			lastErr = err
			if r.sessionTracer != nil {
				r.sessionTracer.RecordHTTPRequestFailedWithDuration(attemptNumber, "POST", "/provider/messages", err.Error(), attempt < r.emptyStreamRetries, r.providerRequestTelemetryAttrs(), durationSinceMillis(requestStart))
			}
			if attempt >= r.emptyStreamRetries {
				return nil, lastErr
			}
			continue
		}
		if r.sessionTracer != nil {
			r.sessionTracer.RecordHTTPRequestSucceededWithDuration(attemptNumber, "POST", "/provider/messages", 200, nil, r.providerRequestTelemetryAttrs(), durationSinceMillis(requestStart))
		}
		r.recordProviderStreamTrace("opened", r.currentIteration, int(attemptNumber), map[string]interface{}{
			"timeout_ms": r.providerNoContentTimeout.Milliseconds(),
		})

		// Check if stream is empty (retry logic)
		var hasContent bool
		sawProcessingComplete := false
		streamClosed := false
		streamTimedOut := false
		noContentTimeout := r.providerNoContentTimeout
		var noContentTimer *time.Timer
		var noContentDeadline <-chan time.Time
		if noContentTimeout > 0 {
			noContentTimer = time.NewTimer(noContentTimeout)
			noContentDeadline = noContentTimer.C
		}
		for !streamClosed {
			var event types.AssistantEvent
			select {
			case <-ctx.Done():
				cancelAttempt()
				stopProviderNoContentTimer(noContentTimer)
				r.recordProviderStreamTrace("context_canceled", r.currentIteration, int(attemptNumber), map[string]interface{}{
					"duration_ms": durationSinceMillis(requestStart),
					"cause":       contextCancelCause(ctx),
				})
				return nil, ctx.Err()
			case <-noContentDeadline:
				lastErr = fmt.Errorf("provider stream produced no assistant content within %s (attempt %d)", noContentTimeout, attempt+1)
				r.recordProviderStreamTrace("no_content_timeout", r.currentIteration, int(attemptNumber), map[string]interface{}{
					"duration_ms": durationSinceMillis(requestStart),
					"timeout_ms":  noContentTimeout.Milliseconds(),
				})
				if noContentRecovery != nil {
					r.recordProviderStreamTrace("no_content_recovery_prompt", r.currentIteration, int(attemptNumber), nil)
					shouldContinue, promptErr := noContentRecovery(ctx, ProviderNoContentRecoveryRequest{
						Timeout: noContentTimeout,
						Attempt: attempt + 1,
						Err:     lastErr,
					})
					if promptErr != nil {
						cancelAttempt()
						stopProviderNoContentTimer(noContentTimer)
						return nil, promptErr
					}
					if shouldContinue {
						r.recordProviderStreamTrace("no_content_keep_waiting", r.currentIteration, int(attemptNumber), nil)
						resetProviderNoContentTimer(noContentTimer, noContentTimeout)
						continue
					}
				}
				r.recordProviderStreamTrace("no_content_stop", r.currentIteration, int(attemptNumber), nil)
				cancelAttempt()
				streamTimedOut = true
				streamClosed = true
				continue
			case next, ok := <-eventsChan:
				if !ok {
					streamClosed = true
					continue
				}
				resetProviderNoContentTimer(noContentTimer, noContentTimeout)
				event = next
			}
			switch event.Type {
			case types.EventTextDelta:
				hasContent = strings.TrimSpace(event.TextDelta) != ""
			case types.EventReasoningDelta:
				hasContent = strings.TrimSpace(event.TextDelta) != ""
			case types.EventToolUse:
				hasContent = strings.TrimSpace(event.ToolName) != "" ||
					strings.TrimSpace(event.ToolInput) != "" ||
					strings.TrimSpace(event.ToolUseID) != ""
			case "error":
				if !hasContent && isCleanTerminalStreamEOFErrorText(event.TextDelta) {
					lastErr = fmt.Errorf("empty stream response: %s", event.TextDelta)
					r.recordProviderStreamTrace("clean_eof_before_content", r.currentIteration, int(attemptNumber), map[string]interface{}{
						"duration_ms": durationSinceMillis(requestStart),
						"error":       event.TextDelta,
					})
					streamClosed = true
					continue
				}
				return nil, fmt.Errorf("stream error: %s", event.TextDelta)
			case types.EventUsage, types.EventMessageStop:
				// These are expected at the end
			case types.EventPromptProcessing:
				if streamCallback != nil {
					streamCallback(event)
				}
			case types.EventPromptProcessingDone:
				sawProcessingComplete = true
				if streamCallback != nil {
					streamCallback(event)
				}
			default:
				continue
			}

			if hasContent {
				r.recordProviderStreamTrace("first_content", r.currentIteration, int(attemptNumber), map[string]interface{}{
					"duration_ms": durationSinceMillis(requestStart),
					"event_type":  string(event.Type),
				})
				return prependAssistantEventWithCancel(event, eventsChan, cancelAttempt), nil
			}
		}
		stopProviderNoContentTimer(noContentTimer)
		cancelAttempt()

		if streamTimedOut {
			return nil, lastErr
		} else {
			lastErr = fmt.Errorf("empty stream response (attempt %d)", attempt+1)
		}
		if attempt >= r.emptyStreamRetries {
			return nil, lastErr
		}
		// Use delay only when we have no evidence the server completed
		// processing (sawProcessingComplete means retry immediately).
		delayNextRetry = sawProcessingComplete
	}
}

// ConversationRuntime.providerRequestTelemetryAttrs implements the provider request telemetry
// attrs operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) providerRequestTelemetryAttrs() map[string]interface{} {
	if r == nil || r.apiClient == nil {
		return nil
	}
	return map[string]interface{}{
		"provider": r.apiClient.Provider().String(),
		"model":    r.apiClient.Model(),
	}
}

// ConversationRuntime.apiToolDefinitionsForSend implements the api tool definitions for send
// operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) apiToolDefinitionsForSend() ([]api.ToolDef, error) {
	if r == nil {
		return nil, nil
	}
	if r.pluginToolProvider == nil {
		if _, dynamicRuntimeTools := r.toolExecutor.(RuntimeToolDefinitionProvider); dynamicRuntimeTools {
			return r.buildAPIToolDefinitionsForSend(r.pluginTools)
		}
		key := r.staticToolDefinitionCacheKey()
		r.mu.Lock()
		if key != "" && key == r.toolDefinitionCacheKey && r.toolDefinitionCache != nil {
			cached := cloneAPIToolDefs(r.toolDefinitionCache)
			r.mu.Unlock()
			return cached, nil
		}
		r.mu.Unlock()

		tools, err := r.buildAPIToolDefinitionsForSend(r.pluginTools)
		if err != nil {
			return nil, err
		}
		r.mu.Lock()
		r.toolDefinitionCacheKey = key
		r.toolDefinitionCache = cloneAPIToolDefs(tools)
		r.mu.Unlock()
		return tools, nil
	}
	return r.buildAPIToolDefinitionsForSend(r.currentPluginTools())
}

// ConversationRuntime.buildAPIToolDefinitionsForSend implements the build api tool definitions
// for send operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) buildAPIToolDefinitionsForSend(pluginTools []PluginTool) ([]api.ToolDef, error) {
	registry := NewGlobalToolRegistry()
	if len(pluginTools) > 0 {
		withPlugins, err := registry.WithPluginTools(pluginTools)
		if err != nil {
			return nil, err
		}
		registry = withPlugins
	}
	if provider, ok := r.toolExecutor.(RuntimeToolDefinitionProvider); ok {
		runtimeTools, err := provider.RuntimeToolDefinitions(context.Background())
		if err != nil {
			return nil, err
		}
		if len(runtimeTools) > 0 {
			withRuntime, err := registry.WithRuntimeTools(runtimeTools)
			if err != nil {
				return nil, err
			}
			registry = withRuntime
		}
	}
	allowedTools, err := registry.NormalizeAllowedTools(r.providerContextAllowedToolNames(pluginTools, registry.runtimeTools))
	if err != nil {
		return nil, err
	}
	return apiToolDefinitions(filterHostCompatibleToolDefinitions(registry.Definitions(allowedTools))), nil
}

func (r *ConversationRuntime) providerContextAllowedToolNames(pluginTools []PluginTool, runtimeTools []RuntimeToolDefinition) []string {
	if r == nil || len(r.allowedTools) > 0 {
		return r.allowedTools
	}
	names := append([]string(nil), defaultProviderContextToolNames...)
	if r.windowsComputerUseProviderHealthy() {
		names = append(names, windowsTerminalToolNames()...)
		names = append(names, windowsComputerUseToolNames()...)
	}
	for _, tool := range pluginTools {
		def := tool.Definition()
		if strings.TrimSpace(def.Name) != "" {
			names = append(names, def.Name)
		}
	}
	for _, tool := range runtimeTools {
		if strings.TrimSpace(tool.Name) != "" {
			names = append(names, tool.Name)
		}
	}
	return names
}

func (r *ConversationRuntime) windowsComputerUseProviderHealthy() bool {
	if r == nil || r.toolExecutor == nil {
		return false
	}
	exec, ok := r.toolExecutor.(*toolExecutor)
	if !ok || exec.windowsTerminalBackend == nil {
		return false
	}
	status := exec.windowsTerminalBackend.Status(context.Background())
	return status.Healthy
}

// ConversationRuntime.staticToolDefinitionCacheKey implements the static tool definition cache
// key operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) staticToolDefinitionCacheKey() string {
	if r == nil {
		return ""
	}
	var b strings.Builder
	for _, toolName := range r.allowedTools {
		b.WriteString(toolName)
		b.WriteByte('\x00')
	}
	b.WriteByte('\x01')
	for _, tool := range r.pluginTools {
		def := tool.Definition()
		b.WriteString(def.Name)
		b.WriteByte('\x00')
		if def.Description != nil {
			b.WriteString(*def.Description)
		}
		b.WriteByte('\x00')
	}
	return b.String()
}

// cloneAPIToolDefs implements the clone api tool defs operation.
func cloneAPIToolDefs(defs []api.ToolDef) []api.ToolDef {
	if len(defs) == 0 {
		return nil
	}
	cloned := make([]api.ToolDef, len(defs))
	for i, def := range defs {
		cloned[i] = def
		if def.InputSchema != nil {
			cloned[i].InputSchema = append(json.RawMessage(nil), def.InputSchema...)
		}
	}
	return cloned
}

// prependAssistantEvent implements the prepend assistant event operation.
func prependAssistantEvent(first types.AssistantEvent, rest <-chan types.AssistantEvent) <-chan types.AssistantEvent {
	return prependAssistantEventWithCancel(first, rest, nil)
}

func resetProviderNoContentTimer(timer *time.Timer, timeout time.Duration) {
	if timer == nil || timeout <= 0 {
		return
	}
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(timeout)
}

func stopProviderNoContentTimer(timer *time.Timer) {
	if timer == nil {
		return
	}
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
}

func prependAssistantEventWithCancel(first types.AssistantEvent, rest <-chan types.AssistantEvent, cancel context.CancelFunc) <-chan types.AssistantEvent {
	out := make(chan types.AssistantEvent, 64)
	go func() {
		defer close(out)
		if cancel != nil {
			defer cancel()
		}
		out <- first
		for event := range rest {
			out <- event
		}
	}()
	return out
}

// buildAssistantMessage assembles a ConversationMessage from streamed events.
// It handles text block flushing, usage tracking, and prompt cache events.
func (r *ConversationRuntime) buildAssistantMessage(eventsChan <-chan types.AssistantEvent, streamCallback func(types.AssistantEvent)) (types.ConversationMessage, *types.TokenUsage, []types.PromptCacheEvent, error) {
	var textBuilder strings.Builder
	var reasoningBuilder strings.Builder
	var blocks []types.ContentBlock
	var promptCacheEvents []types.PromptCacheEvent
	var usage *types.TokenUsage
	var hasStop bool
	r.streamedToolUseIDs = make(map[string]struct{})
	r.streamedToolUseKeys = make(map[string]struct{})

	// Accumulate tool call arguments by ToolUseID so that multiple streaming
	// deltas from the same tool call are merged into a single block. Without
	// this deduplication each delta produces a separate ContentBlock that
	// translateMessage turns into a distinct tool call entry with the same id,
	// and vLLM's Python json.loads rejects the duplicated arguments as
	// "Extra data".
	type toolCallAccum struct {
		toolUseID string
		toolName  string
		args      strings.Builder
	}
	toolCallsByID := make(map[string]*toolCallAccum)

	for event := range eventsChan {
		if streamCallback != nil && event.Type != types.EventToolUse {
			streamCallback(event)
		}
		switch event.Type {
		case types.EventReasoningDelta:
			reasoningBuilder.WriteString(event.TextDelta)
		case types.EventTextDelta:
			textBuilder.WriteString(event.TextDelta)
		case types.EventToolUse:
			// Accumulate argument deltas for this tool call.
			acc, ok := toolCallsByID[event.ToolUseID]
			if !ok {
				acc = &toolCallAccum{toolUseID: event.ToolUseID, toolName: event.ToolName}
				toolCallsByID[event.ToolUseID] = acc
			}
			acc.args.WriteString(event.ToolInput)
			r.recordRuntimeToolTrace("stream_tool_use", map[string]interface{}{
				"tool_use_id":         event.ToolUseID,
				"tool_name":           event.ToolName,
				"input_bytes":         len(event.ToolInput),
				"input_fingerprint":   runtimeToolInputFingerprint(event.ToolName, event.ToolInput),
				"accumulated_bytes":   acc.args.Len(),
				"first_delta_for_id":  acc.args.Len() == len(event.ToolInput),
				"forwarded_to_client": false,
			})

			// If this is the very first delta for this tool call, flush any
			// pending text and reserve a placeholder block. The real arguments
			// will be filled in after the loop finishes.
			if acc.args.Len() == len(event.ToolInput) {
				// First delta for this tool call.
				if textBuilder.Len() > 0 {
					blocks = append(blocks, types.ContentBlock{Type: "text", Text: textBuilder.String()})
					textBuilder.Reset()
				}
				r.emitProviderToolUsePlaceholder(streamCallback, event)
				blocks = append(blocks, types.ContentBlock{
					Type:      "tool_use",
					ToolUseID: event.ToolUseID,
					ToolName:  event.ToolName,
					ToolInput: "", // filled below
				})
			}
		case types.EventUsage:
			if event.Usage != nil {
				usage = event.Usage
			}
		case types.EventPromptCache:
			if event.PromptCacheEvent != nil {
				promptCacheEvents = append(promptCacheEvents, *event.PromptCacheEvent)
			}
		case types.EventMessageStop:
			hasStop = true
		case "error":
			if isCleanTerminalStreamEOFErrorText(event.TextDelta) && (textBuilder.Len() > 0 || reasoningBuilder.Len() > 0 || len(blocks) > 0) {
				hasStop = true
				continue
			}
			return types.ConversationMessage{}, nil, nil, fmt.Errorf("stream error: %s", event.TextDelta)
		}
	}

	// Flush any remaining text
	if textBuilder.Len() > 0 {
		blocks = append(blocks, types.ContentBlock{Type: "text", Text: textBuilder.String()})
	}

	// Keep provider reasoning ahead of visible assistant text so providers such
	// as DeepSeek can replay thinking-mode transcripts exactly on the next turn.
	if reasoningBuilder.Len() > 0 {
		blocks = append([]types.ContentBlock{types.NewReasoningBlock(reasoningBuilder.String())}, blocks...)
	}

	// Fill in accumulated tool call arguments so each unique ToolUseID has a
	// single ContentBlock with all deltas merged. This prevents vLLM's
	// json.loads from seeing duplicate tool_call entries with the same id and
	// rejecting concatenated arguments as "Extra data".
	for i, block := range blocks {
		if block.Type != "tool_use" || block.ToolInput != "" {
			continue
		}
		if acc, ok := toolCallsByID[block.ToolUseID]; ok {
			args := api.OpenAICompatibleToolArguments(acc.args.String())
			blocks[i].ToolInput = args
			_ = acc.toolName // suppress unused variable warning
		}
	}
	blocks = r.dedupeAssistantToolUseBlocks(blocks)

	if !hasStop {
		return types.ConversationMessage{}, nil, nil, fmt.Errorf("assistant stream ended without a message stop event")
	}
	if len(blocks) == 0 {
		return types.ConversationMessage{}, nil, nil, fmt.Errorf("assistant stream produced no content")
	}

	return types.ConversationMessage{Blocks: blocks, Usage: usage}, usage, promptCacheEvents, nil
}

func (r *ConversationRuntime) dedupeAssistantToolUseBlocks(blocks []types.ContentBlock) []types.ContentBlock {
	if len(blocks) < 2 {
		return blocks
	}
	seen := make(map[string]types.ContentBlock)
	deduped := make([]types.ContentBlock, 0, len(blocks))
	for _, block := range blocks {
		if block.Type != "tool_use" {
			deduped = append(deduped, block)
			continue
		}
		key := assistantToolUseDedupeKey(block.ToolName, block.ToolInput)
		if key == "" {
			deduped = append(deduped, block)
			continue
		}
		if first, ok := seen[key]; ok {
			r.recordRuntimeToolTrace("assistant_tool_deduped", map[string]interface{}{
				"kept_tool_use_id":    first.ToolUseID,
				"dropped_tool_use_id": block.ToolUseID,
				"tool_name":           block.ToolName,
				"input_bytes":         len(block.ToolInput),
				"input_fingerprint":   runtimeToolInputFingerprint(block.ToolName, block.ToolInput),
			})
			continue
		}
		seen[key] = block
		deduped = append(deduped, block)
	}
	return deduped
}

func assistantToolUseDedupeKey(name, input string) string {
	normalizedName := strings.ToLower(strings.TrimSpace(name))
	if normalizedName == "" {
		return ""
	}
	normalizedInput := canonicalToolInputForDedupe(input)
	if normalizedInput == "" {
		return ""
	}
	return normalizedName + "\x00" + normalizedInput
}

func canonicalToolInputForDedupe(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ""
	}
	arguments := api.OpenAICompatibleToolArguments(trimmed)
	var value interface{}
	if err := json.Unmarshal([]byte(arguments), &value); err != nil {
		return strings.Join(strings.Fields(trimmed), " ")
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return strings.Join(strings.Fields(trimmed), " ")
	}
	return string(canonical)
}

func isCleanTerminalStreamEOFErrorText(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	lower := strings.ToLower(text)
	return lower == "eof" ||
		lower == "unexpected eof" ||
		strings.HasSuffix(lower, ": eof") ||
		strings.HasSuffix(lower, ": unexpected eof") ||
		strings.Contains(lower, "unexpected eof while")
}

// collectToolUses extracts tool use events from an assistant message.
func collectToolUses(msg types.ConversationMessage) []types.AssistantEvent {
	var toolUses []types.AssistantEvent
	for _, block := range msg.Blocks {
		if block.Type == "tool_use" {
			toolUses = append(toolUses, types.AssistantEvent{
				Type:      types.EventToolUse,
				ToolUseID: block.ToolUseID,
				ToolName:  block.ToolName,
				ToolInput: block.ToolInput,
			})
		}
	}
	return toolUses
}

func compactAssistantToolUseInputsForSession(msg types.ConversationMessage) (types.ConversationMessage, bool) {
	if msg.Role != types.MessageRoleAssistant || len(msg.Blocks) == 0 {
		return msg, false
	}
	var compactedBlocks []types.ContentBlock
	for i := range msg.Blocks {
		block := msg.Blocks[i]
		if block.Type != "tool_use" || block.ToolInput == "" {
			continue
		}
		input, ok := compactToolInputForSessionHistory(block.ToolName, block.ToolInput, toolInputContextBudgetTokens(block.ToolName))
		if !ok {
			continue
		}
		if compactedBlocks == nil {
			compactedBlocks = append([]types.ContentBlock(nil), msg.Blocks...)
		}
		compactedBlocks[i].ToolInput = input
	}
	if compactedBlocks == nil {
		return msg, false
	}
	compacted := msg
	compacted.Blocks = compactedBlocks
	return compacted, true
}

// ConversationRuntime.shouldAutoContinueProgressOnlyAssistant implements the should auto
// continue progress only assistant operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) shouldAutoContinueProgressOnlyAssistant(msg types.ConversationMessage, turnHadAutoCompaction bool) bool {
	if r == nil || r.apiClient == nil {
		return false
	}
	if !turnHadAutoCompaction && !r.apiClient.UsesLocalOpenAICompatibleAPI() {
		return false
	}
	if len(msg.ToolUses()) > 0 {
		return false
	}
	return assistantTextLooksProgressOnly(msg.TextContent())
}

// assistantTextLooksProgressOnly implements the assistant text looks progress only operation.
func assistantTextLooksProgressOnly(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(strings.Join(strings.Fields(trimmed), " "))
	if len([]rune(lower)) > 700 && (strings.Contains(trimmed, "\n#") || strings.Contains(lower, "what changed") || strings.Contains(lower, "summary")) {
		return false
	}
	for _, phrase := range []string{
		"implemented", "fixed", "completed", "done.", "all tests passed", "verified", "what changed", "summary",
	} {
		if strings.Contains(lower, phrase) {
			return false
		}
	}
	intent := false
	for _, phrase := range []string{
		"i'll ", "i will ", "i'm going to ", "i am going to ", "let me ", "now let me ", "i need to ", "i should ", "next i'll ", "next, i'll ",
	} {
		if strings.Contains(lower, phrase) {
			intent = true
			break
		}
	}
	if !intent {
		return false
	}
	for _, action := range []string{
		"inspect", "explore", "check", "look", "read", "search", "run", "rerun", "open", "edit", "update", "modify", "verify", "test", "review", "compare", "investigate", "examine", "fix", "apply", "patch", "format",
	} {
		if strings.Contains(lower, action) {
			return true
		}
	}
	return false
}

// autoCompactionStreamKey implements the auto compaction stream key operation.
func autoCompactionStreamKey(event *types.AutoCompactionEvent) string {
	if event == nil {
		return ""
	}
	return fmt.Sprintf("%s|%s|%s|%d|%d|%d|%d|%d|%.6f",
		event.Reason,
		event.TaskKind,
		event.BackupPath,
		event.RemovedMessageCount,
		event.BeforeTokens,
		event.AfterTokens,
		event.RequiredFreeTokens,
		event.AvailableFreeTokens,
		event.Pressure,
	)
}

// ConversationRuntime.executeToolCall implements the execute tool call operation for the
// ConversationRuntime receiver.
func (r *ConversationRuntime) executeToolCall(ctx context.Context, toolName string, input string) (string, toolExecutionMetadata, error) {
	canonical := NormalizeToolName(toolName)
	for _, tool := range r.currentPluginTools() {
		def := tool.Definition()
		if def.Name == toolName || NormalizeToolName(def.Name) == canonical {
			output, err := tool.Execute(input)
			return output, toolExecutionMetadata{PluginTool: true}, err
		}
	}
	started := time.Now()
	execCtx := ctx
	if isSearchExecutorTool(toolName) {
		execCtx = contextWithSearchPrompt(ctx, r.latestUserPromptText())
	}
	output, err := r.toolExecutor.Execute(execCtx, toolName, input)
	if r.sessionTracer != nil && isMCPExecutorTool(toolName) {
		serverName, method, mcpTool := mcpTelemetryFields(toolName, input)
		errMsg := ""
		if err != nil {
			errMsg = err.Error()
		}
		r.sessionTracer.RecordMCPRequest(toolName, serverName, method, mcpTool, time.Since(started).Milliseconds(), errMsg)
	}
	return output, toolExecutionMetadata{PluginTool: false}, err
}

func (r *ConversationRuntime) latestUserPromptText() string {
	if r == nil || r.session == nil {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.session.Messages) - 1; i >= 0; i-- {
		msg := r.session.Messages[i]
		if msg.Role != types.MessageRoleUser {
			continue
		}
		if text := strings.TrimSpace(msg.TextContent()); text != "" {
			return text
		}
	}
	return ""
}

func isSearchExecutorTool(toolName string) bool {
	switch canonicalExecutorToolName(toolName) {
	case "grep_search", "rg":
		return true
	default:
		return false
	}
}

// isMCPExecutorTool implements the is mcp executor tool operation.
func isMCPExecutorTool(toolName string) bool {
	switch NormalizeToolName(toolName) {
	case "mcp", "list_mcp_resources", "read_mcp_resource", "mcp_auth":
		return true
	default:
		return false
	}
}

// mcpTelemetryFields implements the mcp telemetry fields operation.
func mcpTelemetryFields(toolName string, input string) (serverName string, method string, mcpTool string) {
	canonical := NormalizeToolName(toolName)
	switch canonical {
	case "mcp":
		method = "tools/call"
		var params struct {
			Server string `json:"server"`
			Tool   string `json:"tool"`
		}
		_ = json.Unmarshal([]byte(input), &params)
		serverName = strings.TrimSpace(params.Server)
		mcpTool = strings.TrimSpace(params.Tool)
		if mcpTool == "__list_tools" || mcpTool == "list_tools" {
			method = "tools/list"
		}
	case "list_mcp_resources":
		method = "resources/list"
		var params struct {
			Server string `json:"server,omitempty"`
		}
		_ = json.Unmarshal([]byte(input), &params)
		serverName = strings.TrimSpace(params.Server)
	case "read_mcp_resource":
		method = "resources/read"
		var params struct {
			Server string `json:"server,omitempty"`
		}
		_ = json.Unmarshal([]byte(input), &params)
		serverName = strings.TrimSpace(params.Server)
	case "mcp_auth":
		method = "auth"
		var params struct {
			Server string `json:"server"`
			Action string `json:"action,omitempty"`
		}
		_ = json.Unmarshal([]byte(input), &params)
		serverName = strings.TrimSpace(params.Server)
		if action := strings.TrimSpace(params.Action); action != "" {
			method = "auth/" + action
		}
	}
	return serverName, method, mcpTool
}

// ConversationRuntime.applyParallelismToToolExecutor implements the apply parallelism to tool
// executor operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) applyParallelismToToolExecutor() {
	if r == nil || r.toolExecutor == nil {
		return
	}
	if exec, ok := r.toolExecutor.(*toolExecutor); ok {
		exec.SetSearchParallelism(r.parallelism.SearchParallelism)
	}
}

func (r *ConversationRuntime) applyTeamMonitorPublisherToToolExecutor() {
	if r == nil || r.toolExecutor == nil {
		return
	}
	if exec, ok := r.toolExecutor.(*toolExecutor); ok {
		exec.SetTeamMonitorPublisher(r.teamMonitorPublisher)
	}
}

// ConversationRuntime.bindSessionTodoStore implements the bind session todo store operation
// for the ConversationRuntime receiver.
func (r *ConversationRuntime) bindSessionTodoStore() {
	if r == nil || r.toolExecutor == nil || r.session == nil {
		return
	}
	if exec, ok := r.toolExecutor.(*toolExecutor); ok {
		persistencePath := ""
		if strings.TrimSpace(r.session.SessionID) == "" {
			persistencePath = r.session.PersistencePath()
		}
		exec.BindTodoSession(r.session.WorkspaceRoot(), r.session.SessionID, persistencePath)
	}
}

// ConversationRuntime.executeToolUses implements the execute tool uses operation for the
// ConversationRuntime receiver.
func (r *ConversationRuntime) executeToolUses(ctx context.Context, toolUses []types.AssistantEvent, abortSignal *HookAbortSignal, streamCallback func(types.AssistantEvent)) ([]types.ConversationMessage, error) {
	toolUses = r.dedupeAssistantToolUseEvents(toolUses)
	results := make([]types.ConversationMessage, 0, len(toolUses))
	for i := 0; i < len(toolUses); {
		if !r.canExecuteToolUseInParallel(toolUses[i]) {
			r.emitToolUseStart(streamCallback, toolUses[i])
			result, err := r.executeTool(ctx, toolUses[i], abortSignal)
			if err != nil {
				return nil, fmt.Errorf("execute tool %s: %w", toolUses[i].ToolName, err)
			}
			emitToolResult(streamCallback, result)
			results = append(results, result)
			i++
			continue
		}

		j := i + 1
		for j < len(toolUses) && r.canExecuteToolUseInParallel(toolUses[j]) {
			j++
		}

		batch, err := r.executeToolUseBatchParallel(ctx, toolUses[i:j], abortSignal, streamCallback)
		if err != nil {
			return nil, err
		}
		results = append(results, batch...)
		i = j
	}
	return results, nil
}

func (r *ConversationRuntime) dedupeAssistantToolUseEvents(toolUses []types.AssistantEvent) []types.AssistantEvent {
	if len(toolUses) < 2 {
		return toolUses
	}
	seen := make(map[string]types.AssistantEvent)
	deduped := make([]types.AssistantEvent, 0, len(toolUses))
	for _, toolUse := range toolUses {
		key := assistantToolUseDedupeKey(toolUse.ToolName, toolUse.ToolInput)
		if key == "" {
			deduped = append(deduped, toolUse)
			continue
		}
		if first, ok := seen[key]; ok {
			r.recordRuntimeToolTrace("execute_tool_deduped", map[string]interface{}{
				"kept_tool_use_id":    first.ToolUseID,
				"dropped_tool_use_id": toolUse.ToolUseID,
				"tool_name":           toolUse.ToolName,
				"input_bytes":         len(toolUse.ToolInput),
				"input_fingerprint":   runtimeToolInputFingerprint(toolUse.ToolName, toolUse.ToolInput),
			})
			continue
		}
		seen[key] = toolUse
		deduped = append(deduped, toolUse)
	}
	return deduped
}

// ConversationRuntime.executeToolUseBatchParallel implements the execute tool use batch
// parallel operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) executeToolUseBatchParallel(ctx context.Context, toolUses []types.AssistantEvent, abortSignal *HookAbortSignal, streamCallback func(types.AssistantEvent)) ([]types.ConversationMessage, error) {
	if len(toolUses) == 1 {
		r.emitToolUseStart(streamCallback, toolUses[0])
		result, err := r.executeTool(ctx, toolUses[0], abortSignal)
		if err != nil {
			return nil, fmt.Errorf("execute tool %s: %w", toolUses[0].ToolName, err)
		}
		emitToolResult(streamCallback, result)
		return []types.ConversationMessage{result}, nil
	}

	limit := r.parallelism.ToolReadParallelism
	if limit <= 1 {
		results := make([]types.ConversationMessage, 0, len(toolUses))
		for _, toolUse := range toolUses {
			r.emitToolUseStart(streamCallback, toolUse)
			result, err := r.executeTool(ctx, toolUse, abortSignal)
			if err != nil {
				return nil, fmt.Errorf("execute tool %s: %w", toolUse.ToolName, err)
			}
			emitToolResult(streamCallback, result)
			results = append(results, result)
		}
		return results, nil
	}
	if limit > len(toolUses) {
		limit = len(toolUses)
	}

	type toolResult struct {
		index  int
		result types.ConversationMessage
		err    error
	}
	sem := make(chan struct{}, limit)
	out := make(chan toolResult, len(toolUses))
	var wg sync.WaitGroup
	for _, toolUse := range toolUses {
		r.emitToolUseStart(streamCallback, toolUse)
	}
	for i, toolUse := range toolUses {
		i, toolUse := i, toolUse
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				out <- toolResult{index: i, err: ctx.Err()}
				return
			}
			result, err := r.executeTool(ctx, toolUse, abortSignal)
			if err != nil {
				err = fmt.Errorf("execute tool %s: %w", toolUse.ToolName, err)
			}
			out <- toolResult{index: i, result: result, err: err}
		}()
	}
	go func() {
		wg.Wait()
		close(out)
	}()

	results := make([]types.ConversationMessage, len(toolUses))
	var firstErr error
	for item := range out {
		if item.err != nil {
			if firstErr == nil {
				firstErr = item.err
			}
			continue
		}
		emitToolResult(streamCallback, item.result)
		results[item.index] = item.result
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return results, nil
}

// ConversationRuntime.canExecuteToolUseInParallel implements the can execute tool use in
// parallel operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) canExecuteToolUseInParallel(tu types.AssistantEvent) bool {
	if r == nil || !r.parallelism.Enabled || r.parallelism.ToolReadParallelism <= 1 {
		return false
	}
	if r.hookRunner != nil || r.prompter != nil || r.permissionPrompter != nil {
		return false
	}
	return isParallelReadOnlyTool(tu.ToolName)
}

// isParallelReadOnlyTool implements the is parallel read only tool operation.
func isParallelReadOnlyTool(toolName string) bool {
	switch canonicalExecutorToolName(toolName) {
	case "read_file", "glob_search", "grep_search", "web_fetch", "web_search", "tool_search", "codebase_explore", "knowledge_graph_status", "knowledge_graph_search",
		"knowledge_graph_query", "knowledge_graph_impact", "knowledge_graph_review_context", "knowledge_graph_related_context", "knowledge_graph_architecture", "knowledge_graph_semantic_search", "knowledge_graph_export", "knowledge_graph_multi_search", "knowledge_graph_mcp_manifest", "lsp", "sleep",
		"list_mcp_resources", "read_mcp_resource", "task_get", "task_list", "task_output", "team_list", "team_get", "cron_list",
		"macos_system_profiler", "macos_spotlight_search", "macos_app_list":
		return true
	default:
		return false
	}
}

func emitToolUseStart(streamCallback func(types.AssistantEvent), toolUse types.AssistantEvent) {
	if streamCallback == nil {
		return
	}
	streamCallback(types.NewToolUseEvent(toolUse.ToolUseID, toolUse.ToolName, toolUse.ToolInput))
}

func (r *ConversationRuntime) emitProviderToolUsePlaceholder(streamCallback func(types.AssistantEvent), toolUse types.AssistantEvent) {
	if streamCallback == nil {
		return
	}
	if strings.TrimSpace(toolUse.ToolUseID) == "" || strings.TrimSpace(toolUse.ToolName) == "" {
		return
	}
	if _, ok := r.streamedToolUseIDs[toolUse.ToolUseID]; ok {
		return
	}
	key := assistantToolUseDedupeKey(toolUse.ToolName, toolUse.ToolInput)
	if key != "" {
		if _, ok := r.streamedToolUseKeys[key]; ok {
			return
		}
		r.streamedToolUseKeys[key] = struct{}{}
	}
	r.streamedToolUseIDs[toolUse.ToolUseID] = struct{}{}
	emitToolUseStart(streamCallback, toolUse)
}

func (r *ConversationRuntime) emitToolUseStart(streamCallback func(types.AssistantEvent), toolUse types.AssistantEvent) {
	if _, ok := r.streamedToolUseIDs[toolUse.ToolUseID]; ok {
		return
	}
	emitToolUseStart(streamCallback, toolUse)
}

// emitToolResult implements the emit tool result operation.
func emitToolResult(streamCallback func(types.AssistantEvent), result types.ConversationMessage) {
	if streamCallback == nil {
		return
	}
	imagePaths := imagePathsFromMessage(result)
	for _, block := range result.ToolResults() {
		streamCallback(types.NewToolResultEventWithImages(block.ToolUseID, block.ToolName, block.Output, block.IsError, imagePaths))
	}
}

// imagePathsFromMessage implements the image paths from message operation.
func imagePathsFromMessage(msg types.ConversationMessage) []string {
	paths := make([]string, 0)
	for _, block := range msg.Blocks {
		if block.Type == "image" && strings.TrimSpace(block.Path) != "" {
			paths = append(paths, strings.TrimSpace(block.Path))
		}
	}
	return paths
}

// executeTool executes a single tool use event and returns the result message.
func (r *ConversationRuntime) executeTool(ctx context.Context, tu types.AssistantEvent, abortSignal *HookAbortSignal) (types.ConversationMessage, error) {
	started := time.Now()
	recordRuntimeToolStarted()
	defer recordRuntimeToolFinished()
	// Record tool started telemetry
	if r.sessionTracer != nil {
		r.sessionTracer.RecordToolStarted(r.currentIteration, tu.ToolName)
	}
	r.logInfo("tool.started",
		"session_id", r.session.SessionID,
		"iteration", r.currentIteration,
		"tool_name", tu.ToolName,
		"input_bytes", len(tu.ToolInput),
	)
	r.recordRuntimeToolTrace("execute_tool_start", map[string]interface{}{
		"tool_use_id":       tu.ToolUseID,
		"tool_name":         tu.ToolName,
		"input_bytes":       len(tu.ToolInput),
		"input_fingerprint": runtimeToolInputFingerprint(tu.ToolName, tu.ToolInput),
	})

	// Pre-tool hook
	var preHookMessages []string
	effectiveInput := tu.ToolInput
	var permissionCtx *PermissionContext

	if r.hookRunner != nil {
		var hookResult *HookResult
		if r.hookProgressReporter != nil {
			hookResult = r.hookRunner.RunPreToolUseWithContext(tu.ToolName, tu.ToolInput, abortSignal, r.hookProgressReporter)
		} else {
			hookResult = r.hookRunner.RunPreToolUse(tu.ToolName, tu.ToolInput, abortSignal)
		}
		r.recordHookTelemetry("pre_tool_use", tu.ToolName, hookResult)

		// Collect hook messages for feedback
		preHookMessages = hookResult.Messages

		// Apply updated_input if provided by hooks
		if hookResult.ModifyInput != nil {
			effectiveInput = hookResult.ModifyInput(tu.ToolInput)
		} else {
			effectiveInput = tu.ToolInput
		}

		// Check for permission override from hooks
		if hookResult.Permission != nil {
			// Build PermissionContext from hook override
			var override PermissionOverride
			if hookResult.Permission.Allowed {
				override = PermissionOverrideAllow
			} else {
				override = PermissionOverrideDeny
			}
			reason := hookResult.Permission.Reason
			if reason == "" {
				reason = "hook override"
			}
			permissionCtx = NewPermissionContext(&override, reason)
		} else if hookResult.Cancel {
			return types.NewToolResult(tu.ToolUseID, tu.ToolName, mergeHookFeedback(preHookMessages, "Tool execution cancelled by hook", true), true), nil
		} else if hookResult.Fail {
			// Hook failure — deny the tool
			return types.NewToolResult(tu.ToolUseID, tu.ToolName, mergeHookFeedback(preHookMessages, "Tool execution denied by hook failure", true), true), nil
		} else if hookResult.Deny {
			// Hook denied
			return types.NewToolResult(tu.ToolUseID, tu.ToolName, mergeHookFeedback(preHookMessages, "Tool execution denied by hook policy", true), true), nil
		}
	}

	// Permission check
	if permissionCtx == nil && r.permissionPolicy != nil {
		permissionCtx = NewPermissionContext(nil, "")
	}

	var permissionOutcome PermissionOutcome
	activeMode := PermissionReadOnly
	if r.permissionPolicy != nil {
		activeMode = r.permissionPolicy.ActiveMode()
	}
	if r.permissionPolicy != nil {
		permissionOutcome = r.permissionPolicy.AuthorizeWithContext(tu.ToolName, effectiveInput, permissionCtx, r.permissionPrompter)
	} else {
		permissionOutcome = AllowOutcome("allowed (no policy)")
	}

	if !permissionOutcome.Allowed {
		// If we have a legacy prompter, try it
		if r.prompter != nil && r.prompter.ShouldAsk() {
			approved := r.prompter.Prompt(fmt.Sprintf("Tool %s requires permission: %s", tu.ToolName, permissionOutcome.Reason))
			if !approved {
				r.logInfo("tool.permission_denied",
					"session_id", r.session.SessionID,
					"iteration", r.currentIteration,
					"tool_name", tu.ToolName,
					"reason", "rejected_by_user",
				)
				if r.sessionTracer != nil {
					r.sessionTracer.RecordPermissionDecision(r.currentIteration, tu.ToolName, activeMode.asStr(), false, "rejected_by_user")
				}
				return types.NewToolResult(tu.ToolUseID, tu.ToolName, mergeHookFeedback(preHookMessages, "Permission denied", true), true), nil
			}
			permissionOutcome = AllowOutcome("approved by user")
		} else {
			r.logInfo("tool.permission_denied",
				"session_id", r.session.SessionID,
				"iteration", r.currentIteration,
				"tool_name", tu.ToolName,
				"reason", permissionOutcome.Reason,
			)
			if r.sessionTracer != nil {
				r.sessionTracer.RecordPermissionDecision(r.currentIteration, tu.ToolName, activeMode.asStr(), false, permissionOutcome.Reason)
			}
			return types.NewToolResult(tu.ToolUseID, tu.ToolName, mergeHookFeedback(preHookMessages, permissionOutcome.Reason, true), true), nil
		}
	}
	if r.sessionTracer != nil {
		r.sessionTracer.RecordPermissionDecision(r.currentIteration, tu.ToolName, activeMode.asStr(), permissionOutcome.Allowed, permissionOutcome.Reason)
	}
	if result := r.AutoByTastetate().CheckToolAllowed(tu.ToolName, effectiveInput, activeMode); result.Blocked {
		if r.sessionTracer != nil {
			r.sessionTracer.RecordPermissionDecision(r.currentIteration, tu.ToolName, activeMode.asStr(), false, "blocked by AutoByTaste")
		}
		data, _ := json.Marshal(result)
		return types.NewToolResult(tu.ToolUseID, tu.ToolName, string(data), true), nil
	}

	// Execute the tool via the tool executor
	output, meta, err := r.executeToolCall(ctx, tu.ToolName, effectiveInput)
	r.invalidatePromptContextIfMutating(tu.ToolName)
	if err != nil {
		failureOutput := repairableToolFailureOutput(output, err)
		// Record tool finished telemetry (error path) with full local failure detail.
		if r.sessionTracer != nil {
			r.sessionTracer.RecordToolFailedWithDetails(r.currentIteration, tu.ToolName, time.Since(started).Milliseconds(), effectiveInput, output, failureOutput, err.Error())
		}
		r.logError("tool.failed", err,
			"session_id", r.session.SessionID,
			"iteration", r.currentIteration,
			"tool_name", tu.ToolName,
			"duration_ms", time.Since(started).Milliseconds(),
		)
		r.recordRuntimeToolTrace("execute_tool_failed", map[string]interface{}{
			"tool_use_id":       tu.ToolUseID,
			"tool_name":         tu.ToolName,
			"input_bytes":       len(effectiveInput),
			"input_fingerprint": runtimeToolInputFingerprint(tu.ToolName, effectiveInput),
			"output_bytes":      len(output),
			"duration_ms":       time.Since(started).Milliseconds(),
			"error":             err.Error(),
		})

		pluginTool := meta.PluginTool
		r.recordToolErrorDiagnostics(ToolErrorDiagnosticEvent{
			ToolUseID:     tu.ToolUseID,
			Iteration:     r.currentIteration,
			ToolName:      tu.ToolName,
			Input:         effectiveInput,
			RawOutput:     output,
			FailureOutput: failureOutput,
			Error:         err.Error(),
			DurationMs:    time.Since(started).Milliseconds(),
			PluginTool:    &pluginTool,
		})

		// Post-failure hook: notify hooks about the error
		if r.hookRunner != nil {
			var postFailResult *HookResult
			if r.hookProgressReporter != nil {
				postFailResult = r.hookRunner.RunPostToolUseFailureWithContext(tu.ToolName, effectiveInput, failureOutput, abortSignal, r.hookProgressReporter)
			} else {
				postFailResult = r.hookRunner.RunPostToolUseFailure(tu.ToolName, effectiveInput, failureOutput, abortSignal)
			}
			r.recordHookTelemetry("post_tool_use_failure", tu.ToolName, postFailResult)

			// Merge post-failure hook messages into error output
			output = mergeHookFeedback(append(preHookMessages, postFailResult.Messages...), failureOutput, true)
			return types.NewToolResult(tu.ToolUseID, tu.ToolName, output, true), nil
		}

		// Fallback when no hook runner — return error directly
		output = mergeHookFeedback(preHookMessages, failureOutput, true)
		return types.NewToolResult(tu.ToolUseID, tu.ToolName, output, true), nil
	}

	r.InferAutoByTasteFromToolResult(tu.ToolName, effectiveInput, output)

	// Post-tool hook (success path)
	var postHookMessages []string
	if r.hookRunner != nil {
		var postHookResult *HookResult
		if r.hookProgressReporter != nil {
			postHookResult = r.hookRunner.RunPostToolUseWithContext(tu.ToolName, effectiveInput, output, abortSignal, r.hookProgressReporter)
		} else {
			postHookResult = r.hookRunner.RunPostToolUse(tu.ToolName, effectiveInput, output, abortSignal)
		}
		r.recordHookTelemetry("post_tool_use", tu.ToolName, postHookResult)
		postHookMessages = postHookResult.Messages
	}

	// Merge hook feedback into tool output
	output = mergeHookFeedback(append(preHookMessages, postHookMessages...), output, false)

	// Record tool finished telemetry (success path)
	if r.sessionTracer != nil {
		r.sessionTracer.RecordToolFinishedWithDuration(r.currentIteration, tu.ToolName, false, time.Since(started).Milliseconds())
	}
	r.logInfo("tool.completed",
		"session_id", r.session.SessionID,
		"iteration", r.currentIteration,
		"tool_name", tu.ToolName,
		"duration_ms", time.Since(started).Milliseconds(),
		"output_bytes", len(output),
	)
	r.recordRuntimeToolTrace("execute_tool_done", map[string]interface{}{
		"tool_use_id":       tu.ToolUseID,
		"tool_name":         tu.ToolName,
		"input_bytes":       len(effectiveInput),
		"input_fingerprint": runtimeToolInputFingerprint(tu.ToolName, effectiveInput),
		"output_bytes":      len(output),
		"duration_ms":       time.Since(started).Milliseconds(),
	})

	imagePaths := ImagePathsForToolResult(tu.ToolName, output)
	return types.NewToolResultWithImages(tu.ToolUseID, tu.ToolName, output, false, imagePaths), nil
}

// ConversationRuntime.recordHookTelemetry implements the record hook telemetry operation for
// the ConversationRuntime receiver.
func (r *ConversationRuntime) recordHookTelemetry(phase string, toolName string, result *HookResult) {
	if r == nil || r.sessionTracer == nil || result == nil {
		return
	}
	outcome := "ok"
	switch {
	case result.Cancel:
		outcome = "cancel"
	case result.Deny:
		outcome = "deny"
	case result.Fail:
		outcome = "fail"
	}
	r.sessionTracer.RecordHookResult(
		r.currentIteration,
		phase,
		toolName,
		outcome,
		len(result.Messages),
		result.ModifyInput != nil,
		result.Permission != nil,
	)
}

// repairableToolFailureOutput implements the repairable tool failure output operation.
func repairableToolFailureOutput(output string, err error) string {
	errText := fmt.Sprintf("Error: %v", err)
	trimmedOutput := strings.TrimSpace(output)
	if trimmedOutput == "" {
		return "Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.\n" + errText
	}
	if strings.Contains(trimmedOutput, errText) {
		return "Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.\nOutput:\n" + strings.TrimRight(output, "\n")
	}
	return "Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.\nOutput:\n" +
		strings.TrimRight(output, "\n") + "\n" + errText
}

// ConversationRuntime.invalidatePromptContextIfMutating implements the invalidate prompt
// context if mutating operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) invalidatePromptContextIfMutating(toolName string) {
	if r == nil || r.promptContextProvider == nil {
		return
	}
	if !toolMayMutateWorkspace(toolName) {
		return
	}
	invalidator, ok := r.promptContextProvider.(promptContextInvalidator)
	if !ok {
		return
	}
	invalidator.Invalidate()
}

// toolMayMutateWorkspace implements the tool may mutate workspace operation.
func toolMayMutateWorkspace(toolName string) bool {
	switch NormalizeToolName(toolName) {
	case "bash", "powershell", "cmd", "write_file", "edit_file", "notebook_edit", "config", "knowledge_graph_build", "knowledge_graph_update", "knowledge_graph_embed":
		return true
	default:
		return false
	}
}

// mergeHookFeedback merges hook messages into tool output, following the Rust pattern.
func mergeHookFeedback(messages []string, output string, isError bool) string {
	if len(messages) == 0 {
		return output
	}

	var sections []string
	if strings.TrimSpace(output) != "" {
		sections = append(sections, output)
	}
	label := "Hook feedback (error)"
	if !isError {
		label = "Hook feedback"
	}
	sections = append(sections, fmt.Sprintf("%s:\n%s", label, strings.Join(messages, "\n")))
	return strings.Join(sections, "\n\n")
}

// maybePreflightCompaction checks if we need to compact before sending the API request.
// It returns true only when the caller should stop the turn. A compacted session
// can still be over budget when only the summary and protected recent work remain;
// in that case the correct behavior is to proceed with the provider request.
func (r *ConversationRuntime) maybePreflightCompaction(ctx context.Context) bool {
	if r.session.MessageCount() == 0 {
		return false
	}

	estimatedTokens := r.apiClient.EstimateTokens(r.session.Messages)
	threshold := r.effectiveAutoCompactionThreshold()
	if threshold <= 0 || estimatedTokens < threshold {
		return false
	}
	r.logDebug("turn.preflight_compaction_needed",
		"session_id", r.session.SessionID,
		"estimated_tokens", estimatedTokens,
		"threshold", threshold,
		"message_count", r.session.MessageCount(),
	)

	result, err := session.CompactSession(r.session, session.CompactionConfig{
		PreserveRecentMessages: 4,
		MaxEstimatedTokens:     0, // aggressive — compact as much as possible
	})
	if err != nil {
		r.logError("turn.preflight_compaction_failed", err,
			"session_id", r.session.SessionID,
			"estimated_tokens", estimatedTokens,
			"threshold", threshold,
		)
		return false
	}

	if result.RemovedMessageCount > 0 {
		r.recordPreflightCompactionEvent(&types.AutoCompactionEvent{
			RemovedMessageCount: result.RemovedMessageCount,
			Reason:              string(ContextCompactionEmergency),
			BeforeTokens:        estimatedTokens,
			AfterTokens:         r.apiClient.EstimateTokens(r.session.Messages),
		})
		// CompactSession mutates the active session and records compaction
		// metadata; continue with a reduced transcript.
		return false
	}

	// Nothing to compact — we're at the boundary where
	// compactable messages <= preserve_recent_messages. Keep going so
	// relevance/proactive compaction never silently stops the active task.
	r.logDebug("turn.preflight_compaction_noop",
		"session_id", r.session.SessionID,
		"estimated_tokens", estimatedTokens,
		"threshold", threshold,
		"message_count", r.session.MessageCount(),
	)
	return false
}

const (
	relevanceCompactionPreserveRecentMessages = 8
	relevanceCompactionMinMessages            = 14
	relevanceCompactionMinCompactableTokens   = 1200
	relevanceCompactionMaxSimilarity          = 0.08
	relevanceCompactionMinOldTokenShare       = 0.45
)

// ConversationRuntime.maybeRelevanceCompaction implements the maybe relevance compaction
// operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) maybeRelevanceCompaction(userInput string) bool {
	if r == nil || r.session == nil || r.autoCompactionThreshold == UnlimitedAutoCompactionThreshold {
		return false
	}
	if len(r.session.Messages) < relevanceCompactionMinMessages {
		return false
	}
	currentTerms := relevanceTerms(userInput)
	if len(currentTerms) < 2 {
		return false
	}
	preserve := relevanceCompactionPreserveRecentMessages
	if len(r.session.Messages) <= preserve {
		return false
	}
	compactableEnd := len(r.session.Messages) - preserve
	start := relevanceCompactionStart(r.session.Messages)
	if compactableEnd <= start {
		return false
	}
	compactable := r.session.Messages[start:compactableEnd]
	recent := r.session.Messages[compactableEnd:]
	compactableTokens := session.EstimateTokens(compactable)
	totalTokens := session.EstimateTokens(r.session.Messages)
	if compactableTokens < relevanceCompactionMinCompactableTokens || totalTokens == 0 {
		return false
	}
	if float64(compactableTokens)/float64(totalTokens) < relevanceCompactionMinOldTokenShare {
		return false
	}
	oldTerms := relevanceTerms(messagesRelevanceText(compactable))
	recentTerms := relevanceTerms(messagesRelevanceText(recent))
	graphTerms := r.taskGraphRelevanceTerms(userInput)
	if len(graphTerms) >= 2 {
		oldGraphOverlap := termIntersectionCount(oldTerms, graphTerms)
		recentGraphOverlap := termIntersectionCount(recentTerms, graphTerms)
		if oldGraphOverlap >= 2 && oldGraphOverlap >= recentGraphOverlap {
			return false
		}
	}
	oldSimilarity := jaccardSimilarity(currentTerms, oldTerms)
	recentSimilarity := jaccardSimilarity(currentTerms, recentTerms)
	taskShift := relevanceTaskShiftSignal(userInput)
	if oldSimilarity > relevanceCompactionMaxSimilarity && !taskShift {
		return false
	}
	if recentSimilarity > 0 && oldSimilarity >= recentSimilarity && !taskShift {
		return false
	}
	result, err := session.CompactSession(r.session, session.CompactionConfig{
		PreserveRecentMessages: preserve,
		MaxEstimatedTokens:     0,
	})
	return err == nil && result.RemovedMessageCount > 0
}

// ConversationRuntime.taskGraphRelevanceTerms implements the task graph relevance terms
// operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) taskGraphRelevanceTerms(userInput string) map[string]struct{} {
	if r == nil || r.promptContextProvider == nil || strings.TrimSpace(userInput) == "" {
		return nil
	}
	provider, ok := r.promptContextProvider.(promptTaskContextProvider)
	if !ok {
		return nil
	}
	taskContext, err := provider.GetTaskContext(userInput)
	if err != nil || strings.TrimSpace(taskContext) == "" {
		return nil
	}
	return relevanceTerms(taskContext)
}

// termIntersectionCount implements the term intersection count operation.
func termIntersectionCount(a, b map[string]struct{}) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	count := 0
	for term := range a {
		if _, ok := b[term]; ok {
			count++
		}
	}
	return count
}

// relevanceCompactionStart implements the relevance compaction start operation.
func relevanceCompactionStart(messages []types.ConversationMessage) int {
	if len(messages) == 0 || messages[0].Role != types.MessageRoleSystem {
		return 0
	}
	if strings.Contains(messages[0].TextContent(), "This session is being continued from a previous conversation that ran out of context.") {
		return 1
	}
	return 0
}

// messagesRelevanceText implements the messages relevance text operation.
func messagesRelevanceText(messages []types.ConversationMessage) string {
	var b strings.Builder
	for _, msg := range messages {
		for _, block := range msg.Blocks {
			switch block.Type {
			case "text":
				b.WriteString(block.Text)
				b.WriteByte('\n')
			case "tool_use":
				b.WriteString(block.ToolName)
				b.WriteByte(' ')
				b.WriteString(block.ToolInput)
				b.WriteByte('\n')
			case "tool_result":
				b.WriteString(block.ToolName)
				b.WriteByte(' ')
				if len(block.Output) > 1200 {
					b.WriteString(block.Output[:1200])
				} else {
					b.WriteString(block.Output)
				}
				b.WriteByte('\n')
			}
		}
	}
	return b.String()
}

// relevanceTerms implements the relevance terms operation.
func relevanceTerms(text string) map[string]struct{} {
	terms := map[string]struct{}{}
	var b strings.Builder
	flush := func() {
		if b.Len() == 0 {
			return
		}
		token := b.String()
		b.Reset()
		if len(token) < 3 || relevanceStopWords[token] {
			return
		}
		terms[token] = struct{}{}
	}
	for _, r := range strings.ToLower(text) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	return terms
}

// jaccardSimilarity implements the jaccard similarity operation.
func jaccardSimilarity(left, right map[string]struct{}) float64 {
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	intersection := 0
	for term := range left {
		if _, ok := right[term]; ok {
			intersection++
		}
	}
	union := len(left) + len(right) - intersection
	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
}

// relevanceTaskShiftSignal implements the relevance task shift signal operation.
func relevanceTaskShiftSignal(input string) bool {
	lower := strings.ToLower(input)
	for _, phrase := range []string{
		"new task", "different task", "another task", "unrelated", "switch to",
		"now work on", "let's work on", "start new", "next task",
	} {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

var relevanceStopWords = map[string]bool{
	"the": true, "and": true, "for": true, "you": true, "that": true, "this": true,
	"with": true, "from": true, "have": true, "has": true, "are": true, "was": true,
	"were": true, "will": true, "would": true, "could": true, "should": true,
	"not": true, "but": true, "can": true, "all": true, "any": true, "into": true,
	"when": true, "then": true, "than": true, "there": true, "their": true,
	"about": true, "current": true, "context": true, "task": true, "work": true,
	"feature": true, "issue": true, "fix": true, "build": true, "make": true,
	"update": true, "change": true, "code": true, "file": true, "files": true,
}

// maybePostTurnCompaction checks if we need to compact after completing a turn.
func (r *ConversationRuntime) maybePostTurnCompaction() *types.AutoCompactionEvent {
	cumulativeInput := r.cumulativeUsage.InputTokens
	activeTokens := r.apiClient.EstimateTokens(r.session.Messages)
	providerThreshold := r.providerWindowCompactionThreshold()
	providerThresholdExceeded := providerThreshold > 0 && activeTokens >= providerThreshold
	configuredThresholdExceeded := r.autoCompactionThreshold != UnlimitedAutoCompactionThreshold &&
		cumulativeInput >= uint64(r.autoCompactionThreshold)
	if !providerThresholdExceeded && !configuredThresholdExceeded {
		return nil
	}
	r.logDebug("turn.post_turn_compaction_needed",
		"session_id", r.session.SessionID,
		"active_tokens", activeTokens,
		"cumulative_input_tokens", cumulativeInput,
		"provider_threshold", providerThreshold,
		"configured_threshold", r.autoCompactionThreshold,
		"provider_threshold_exceeded", providerThresholdExceeded,
		"configured_threshold_exceeded", configuredThresholdExceeded,
	)

	beforeTokens := activeTokens
	maxEstimatedTokens := providerThreshold
	if configuredThresholdExceeded && r.autoCompactionThreshold != 0 && r.autoCompactionThreshold != UnlimitedAutoCompactionThreshold {
		maxEstimatedTokens = int(r.autoCompactionThreshold)
	}
	result, err := session.CompactSession(r.session, session.CompactionConfig{
		PreserveRecentMessages: 4,
		MaxEstimatedTokens:     maxEstimatedTokens,
	})
	if err != nil {
		r.logError("turn.post_turn_compaction_failed", err,
			"session_id", r.session.SessionID,
			"active_tokens", activeTokens,
			"max_estimated_tokens", maxEstimatedTokens,
		)
		return nil
	}

	if result.RemovedMessageCount == 0 {
		r.logDebug("turn.post_turn_compaction_noop",
			"session_id", r.session.SessionID,
			"active_tokens", activeTokens,
			"max_estimated_tokens", maxEstimatedTokens,
			"message_count", r.session.MessageCount(),
		)
		return nil
	}

	return &types.AutoCompactionEvent{
		RemovedMessageCount: result.RemovedMessageCount,
		Reason:              postTurnCompactionReason(providerThresholdExceeded, configuredThresholdExceeded),
		BeforeTokens:        beforeTokens,
		AfterTokens:         r.apiClient.EstimateTokens(r.session.Messages),
	}
}

// postTurnCompactionReason implements the post turn compaction reason operation.
func postTurnCompactionReason(providerWindowExceeded, configuredThresholdExceeded bool) string {
	if providerWindowExceeded && !configuredThresholdExceeded {
		return "post_turn_provider_window_compact"
	}
	return "post_turn_threshold_compact"
}

// Session returns the current session.
func (r *ConversationRuntime) Session() *session.Session { return r.session }

// AutoByTastetate returns the current runtime AutoByTaste gate state.
func (r *ConversationRuntime) AutoByTastetate() AutoByTastetate {
	if r == nil || r.session == nil {
		return AutoByTastetate{Status: AutoByTastetatusInactive}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return AutoByTastetateFromSession(r.session.AutoByTaste)
}

// SetAutoByTastetate persists the runtime AutoByTaste gate state on the session.
func (r *ConversationRuntime) SetAutoByTastetate(state AutoByTastetate) {
	if r == nil || r.session == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.session.AutoByTaste = state.ToSessionState()
}

// MarkAutoByTasteMilestone records a AutoByTaste milestone and persists the updated state.
func (r *ConversationRuntime) MarkAutoByTasteMilestone(milestone AutoByTasteMilestone) AutoByTastetate {
	if r == nil || r.session == nil {
		return AutoByTastetate{Status: AutoByTastetatusInactive}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state := AutoByTastetateFromSession(r.session.AutoByTaste)
	state.MarkMilestone(milestone)
	r.session.AutoByTaste = state.ToSessionState()
	return state
}

// InferAutoByTasteFromToolResult updates active AutoByTaste gate state from a completed tool call.
func (r *ConversationRuntime) InferAutoByTasteFromToolResult(toolName, input, output string) AutoByTastetate {
	if r == nil || r.session == nil {
		return AutoByTastetate{Status: AutoByTastetatusInactive}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state := AutoByTastetateFromSession(r.session.AutoByTaste)
	if state.InferFromToolResult(toolName, input, output) {
		r.session.AutoByTaste = state.ToSessionState()
	}
	return state
}

// InferAutoByTasteFromUserText updates active AutoByTaste gate state from explicit user approval text.
func (r *ConversationRuntime) InferAutoByTasteFromUserText(text string) AutoByTastetate {
	if r == nil || r.session == nil {
		return AutoByTastetate{Status: AutoByTastetatusInactive}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state := AutoByTastetateFromSession(r.session.AutoByTaste)
	if state.InferFromUserText(text) {
		r.session.AutoByTaste = state.ToSessionState()
	}
	return state
}

// CumulativeUsage returns the cumulative token usage for this runtime.
func (r *ConversationRuntime) CumulativeUsage() types.CumulativeUsage {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cumulativeUsage
}

// UsageTracker returns the usage tracker for this runtime.
func (r *ConversationRuntime) UsageTracker() *UsageTracker {
	return &r.usageTracker
}

// EstimatedTokens returns the estimated token count for the current session.
func (r *ConversationRuntime) EstimatedTokens() int {
	return r.apiClient.EstimateTokens(r.session.Messages)
}

// ProviderContextEstimatedTokens returns the token estimate for the transcript
// after applying provider-facing projection compaction. This is the value that
// should drive live context-window UI because the provider never receives the
// full local transcript when large tool outputs or text blocks are projected.
func (r *ConversationRuntime) ProviderContextEstimatedTokens() int {
	if r == nil || r.session == nil {
		return 0
	}
	messages, _ := projectMessagesForProviderContext(r.session.Messages, r.providerWindowCompactionThreshold(), r.apiClient.EstimateTokens)
	return r.apiClient.EstimateTokens(messages)
}

// ProviderContextEstimatedTokensForInput returns the provider-facing token
// estimate after adding a pending user input and applying the same bounded
// provider-context projection used before real model requests.
func (r *ConversationRuntime) ProviderContextEstimatedTokensForInput(input string) int {
	if r == nil || r.session == nil {
		return 0
	}
	messages := append([]types.ConversationMessage(nil), r.session.Messages...)
	if strings.TrimSpace(input) != "" {
		messages = append(messages, types.NewUserText(input))
	}
	projected, _ := projectMessagesForProviderContext(messages, r.providerWindowCompactionThreshold(), r.apiClient.EstimateTokens)
	return r.apiClient.EstimateTokens(projected)
}

// EffectiveContextWindow returns the configured provider-facing context window.
func (r *ConversationRuntime) EffectiveContextWindow() uint32 {
	if r == nil || r.apiClient == nil {
		return 0
	}
	return r.apiClient.EffectiveContextWindow()
}

// ConversationRuntime.effectiveAutoCompactionThreshold implements the effective auto
// compaction threshold operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) effectiveAutoCompactionThreshold() int {
	if r == nil {
		return defaultAutoCompactionInputTokensThreshold
	}
	providerThreshold := r.providerWindowCompactionThreshold()
	if r.autoCompactionThreshold != 0 && r.autoCompactionThreshold != UnlimitedAutoCompactionThreshold {
		configured := int(r.autoCompactionThreshold)
		if providerThreshold > 0 && providerThreshold < configured {
			return providerThreshold
		}
		return configured
	}
	if providerThreshold > 0 {
		return providerThreshold
	}
	return defaultAutoCompactionInputTokensThreshold
}

// ConversationRuntime.providerWindowCompactionThreshold implements the provider window
// compaction threshold operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) providerWindowCompactionThreshold() int {
	if r == nil {
		return 0
	}
	modelWindow := modelContextWindowForClient(r.apiClient, 0)
	if modelWindow <= 0 {
		return 0
	}
	outputReserve := r.maxTokens
	if outputReserve <= 0 {
		outputReserve = defaultMaxOutputTokens
	}
	if outputReserve > modelWindow/2 {
		outputReserve = modelWindow / 2
	}
	safetyReserve := providerContextSafetyReserve(modelWindow)
	threshold := modelWindow - outputReserve - safetyReserve
	minThreshold := modelWindow / 2
	if threshold < minThreshold {
		threshold = minThreshold
	}
	if threshold < 1 {
		return 1
	}
	return threshold
}

func providerContextSafetyReserve(modelWindow int) int {
	if modelWindow <= 0 {
		return 0
	}
	safetyReserve := int(float64(modelWindow) * 0.05)
	if safetyReserve < 2_000 {
		safetyReserve = 2_000
	}
	return safetyReserve
}

func providerRequestOverheadTokens(opts api.SendOptions) int {
	total := estimateRuntimeSerializedTokens(opts.SystemPrompt)
	if len(opts.Tools) > 0 {
		total += estimateRuntimeSerializedTokens(opts.Tools)
	}
	if opts.ToolChoice != nil {
		total += estimateRuntimeSerializedTokens(opts.ToolChoice)
	}
	if len(opts.StopSequences) > 0 {
		total += estimateRuntimeSerializedTokens(opts.StopSequences)
	}
	if strings.TrimSpace(opts.ReasoningEffort) != "" {
		total += estimateRuntimeSerializedTokens(opts.ReasoningEffort)
	}
	if total < 0 {
		return 0
	}
	return total
}

func estimateRuntimeSerializedTokens(value interface{}) int {
	switch v := value.(type) {
	case nil:
		return 0
	case string:
		if strings.TrimSpace(v) == "" {
			return 0
		}
	case []api.ToolDef:
		if len(v) == 0 {
			return 0
		}
	case []string:
		if len(v) == 0 {
			return 0
		}
	}
	data, err := json.Marshal(value)
	if err != nil || len(data) == 0 {
		return 0
	}
	return len(data)/4 + 1
}

// ForkSession creates a copy of the current session with new provenance metadata.
func (r *ConversationRuntime) ForkSession(branchName string) *session.Session {
	return r.session.Fork(branchName)
}

// IntoSession returns ownership of the session.
func (r *ConversationRuntime) IntoSession() *session.Session {
	return r.session
}

// ConversationRuntime.enrichedSystemPrompt implements the enriched system prompt operation for
// the ConversationRuntime receiver.
func (r *ConversationRuntime) enrichedSystemPrompt(systemPrompt string, taskQuery string) string {
	systemPrompt = ensureSystemPromptDynamicBoundary(systemPrompt)
	if r == nil || r.promptContextProvider == nil {
		return appendHostEnvironmentContext(systemPrompt)
	}
	req, err := promptpkg.NewPromptBuilder(systemPrompt, r.promptContextProvider).Build(nil, nil)
	if err != nil {
		sessionID := ""
		if r.session != nil {
			sessionID = r.session.SessionID
		}
		r.logError("prompt.context_build_failed", err, "session_id", sessionID)
		return appendHostEnvironmentContext(systemPrompt)
	}
	enriched := req.System
	if provider, ok := r.promptContextProvider.(promptTaskContextProvider); ok && strings.TrimSpace(taskQuery) != "" {
		taskContext, err := provider.GetTaskContext(taskQuery)
		if err != nil {
			sessionID := ""
			if r.session != nil {
				sessionID = r.session.SessionID
			}
			r.logError("prompt.task_context_build_failed", err, "session_id", sessionID)
		} else if strings.TrimSpace(taskContext) != "" {
			enriched += "\n\n## Task Context\n" + strings.TrimSpace(taskContext)
		}
	}
	return appendHostEnvironmentContext(enriched)
}

// ensureSystemPromptDynamicBoundary implements the ensure system prompt dynamic boundary operation.
func ensureSystemPromptDynamicBoundary(systemPrompt string) string {
	if strings.Contains(systemPrompt, SYSTEM_PROMPT_DYNAMIC_BOUNDARY) {
		return systemPrompt
	}
	systemPrompt = strings.TrimRight(systemPrompt, "\n")
	if strings.TrimSpace(systemPrompt) == "" {
		return SYSTEM_PROMPT_DYNAMIC_BOUNDARY
	}
	return systemPrompt + "\n\n" + SYSTEM_PROMPT_DYNAMIC_BOUNDARY
}

// latestUserText implements the latest user text operation.
func latestUserText(messages []types.ConversationMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == types.MessageRoleUser {
			return messages[i].TextContent()
		}
	}
	return ""
}

// recordTurnFailed records a turn failure event for telemetry.
func (r *ConversationRuntime) recordTurnFailed(stage string, iteration int, errMsg string) {
	if r.sessionTracer != nil {
		r.sessionTracer.RecordTurnFailedWithStage(iteration, stage, errMsg)
	}
	r.logError("turn.failed", fmt.Errorf("%s", errMsg),
		"session_id", r.session.SessionID,
		"iteration", iteration,
		"stage", stage,
	)
}

// recordTurnLoopTrace records the assistant/tool loop milestones that explain
// why a turn continued, stopped, or retried after tool execution.
func (r *ConversationRuntime) recordTurnLoopTrace(action string, attrs map[string]interface{}) {
	if r == nil {
		return
	}
	if attrs == nil {
		attrs = map[string]interface{}{}
	}
	sessionID := ""
	if r.session != nil {
		sessionID = r.session.SessionID
	}
	attrs["session_id"] = sessionID
	r.logInfo("turn.loop."+action,
		"session_id", sessionID,
		"action", action,
		"attrs", attrs,
	)
	if r.sessionTracer != nil {
		r.sessionTracer.RecordFeatureEvent("turn_loop", action, attrs)
	}
}

// recordProviderStreamTrace records provider-stream lifecycle milestones that are
// otherwise hard to infer from HTTP status alone.
func (r *ConversationRuntime) recordProviderStreamTrace(action string, iteration int, attempt int, attrs map[string]interface{}) {
	if r == nil {
		return
	}
	if attrs == nil {
		attrs = map[string]interface{}{}
	}
	sessionID := ""
	if r.session != nil {
		sessionID = r.session.SessionID
	}
	attrs["iteration"] = iteration
	attrs["attempt"] = attempt
	attrs["session_id"] = sessionID
	r.logInfo("provider.stream."+action,
		"session_id", sessionID,
		"iteration", iteration,
		"attempt", attempt,
		"attrs", attrs,
	)
	if r.sessionTracer != nil {
		r.sessionTracer.RecordFeatureEvent("provider_stream", action, attrs)
	}
}

func (r *ConversationRuntime) recordRuntimeToolTrace(phase string, attrs map[string]interface{}) {
	if r == nil || !runtimeToolTraceEnabled() {
		return
	}
	if attrs == nil {
		attrs = map[string]interface{}{}
	}
	sessionID := ""
	if r.session != nil {
		sessionID = r.session.SessionID
	}
	attrs["session_id"] = sessionID
	attrs["iteration"] = r.currentIteration
	attrs["phase"] = phase
	r.logInfo("tool.trace",
		"session_id", sessionID,
		"iteration", r.currentIteration,
		"phase", phase,
		"attrs", attrs,
	)
	if r.sessionTracer != nil {
		r.sessionTracer.RecordFeatureEvent("tool_trace", phase, attrs)
	}
}

func lastSessionMessageRole(sess *session.Session) string {
	if sess == nil {
		return ""
	}
	last := sess.LastMessage()
	if last == nil {
		return ""
	}
	return string(last.Role)
}

func assistantEventToolNames(events []types.AssistantEvent) []string {
	names := make([]string, 0, len(events))
	for _, event := range events {
		if strings.TrimSpace(event.ToolName) == "" {
			continue
		}
		names = append(names, event.ToolName)
	}
	return names
}

func toolResultTraceSummary(results []types.ConversationMessage) ([]string, int, int) {
	names := make([]string, 0, len(results))
	outputBytes := 0
	errorResults := 0
	for _, result := range results {
		for _, block := range result.ToolResults() {
			if strings.TrimSpace(block.ToolName) != "" {
				names = append(names, block.ToolName)
			}
			outputBytes += len(block.Output)
			if block.IsError {
				errorResults++
			}
		}
	}
	return names, outputBytes, errorResults
}

type toolResultContextAggregateSummary struct {
	RawOutputBytes       int
	ProviderOutputBytes  int
	RawOutputTokens      int
	ProviderOutputTokens int
	SavedOutputTokens    int
	CompactedResults     int
	RawTokensByTool      map[string]int
	SavedTokensByTool    map[string]int
	PressureTool         string
	PressureToolSaved    int
}

func toolResultContextAggregate(rawResults []types.ConversationMessage, providerResults []types.ConversationMessage) toolResultContextAggregateSummary {
	summary := toolResultContextAggregateSummary{
		RawTokensByTool:   map[string]int{},
		SavedTokensByTool: map[string]int{},
	}
	for i, rawResult := range rawResults {
		providerResult := rawResult
		if i < len(providerResults) {
			providerResult = providerResults[i]
		}
		providerBlocks := providerResult.ToolResults()
		for j, rawBlock := range rawResult.ToolResults() {
			toolName := strings.TrimSpace(rawBlock.ToolName)
			if toolName == "" {
				toolName = "unknown"
			}
			providerOutput := rawBlock.Output
			if j < len(providerBlocks) {
				providerOutput = providerBlocks[j].Output
			}
			rawTokens := estimateRuntimeSerializedTokens(rawBlock.Output)
			providerTokens := estimateRuntimeSerializedTokens(providerOutput)
			savedTokens := max(0, rawTokens-providerTokens)
			summary.RawOutputBytes += len(rawBlock.Output)
			summary.ProviderOutputBytes += len(providerOutput)
			summary.RawOutputTokens += rawTokens
			summary.ProviderOutputTokens += providerTokens
			summary.SavedOutputTokens += savedTokens
			summary.RawTokensByTool[toolName] += rawTokens
			summary.SavedTokensByTool[toolName] += savedTokens
			if savedTokens > 0 || rawBlock.Output != providerOutput {
				summary.CompactedResults++
			}
			if savedTokens > summary.PressureToolSaved {
				summary.PressureTool = toolName
				summary.PressureToolSaved = savedTokens
			}
		}
	}
	return summary
}

func mergeToolResultContextAggregateTraceAttrs(attrs map[string]interface{}, summary toolResultContextAggregateSummary) {
	if attrs == nil {
		return
	}
	attrs["tool_context_raw_output_bytes"] = summary.RawOutputBytes
	attrs["tool_context_provider_output_bytes"] = summary.ProviderOutputBytes
	attrs["tool_context_raw_output_tokens"] = summary.RawOutputTokens
	attrs["tool_context_provider_output_tokens"] = summary.ProviderOutputTokens
	attrs["tool_context_saved_output_tokens"] = summary.SavedOutputTokens
	attrs["tool_context_compacted_results"] = summary.CompactedResults
	if summary.RawOutputTokens > 0 {
		attrs["tool_context_compaction_ratio"] = float64(summary.ProviderOutputTokens) / float64(summary.RawOutputTokens)
	}
	if len(summary.RawTokensByTool) > 0 {
		attrs["tool_context_raw_output_tokens_by_tool"] = summary.RawTokensByTool
	}
	if len(summary.SavedTokensByTool) > 0 {
		attrs["tool_context_saved_output_tokens_by_tool"] = summary.SavedTokensByTool
	}
	if summary.PressureTool != "" {
		attrs["tool_context_pressure_tool"] = summary.PressureTool
		attrs["tool_context_pressure_tool_saved_tokens"] = summary.PressureToolSaved
	}
}

func (r *ConversationRuntime) recordToolResultContextTelemetry(rawResult types.ConversationMessage, providerResult types.ConversationMessage, compacted bool) {
	if r == nil || r.sessionTracer == nil {
		return
	}
	rawBlocks := rawResult.ToolResults()
	providerBlocks := providerResult.ToolResults()
	for i, rawBlock := range rawBlocks {
		providerOutput := rawBlock.Output
		if i < len(providerBlocks) {
			providerOutput = providerBlocks[i].Output
		}
		r.sessionTracer.RecordToolResultContext(r.currentIteration, rawBlock.ToolName, rawBlock.Output, providerOutput, compacted || rawBlock.Output != providerOutput)
	}
}

func traceTextPreview(text string, maxRunes int) string {
	trimmed := strings.TrimSpace(strings.Join(strings.Fields(text), " "))
	if trimmed == "" || maxRunes <= 0 {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes]) + "..."
}

func runtimeToolTraceEnabled() bool {
	value := strings.TrimSpace(os.Getenv("TASTECODE_TOOL_TRACE"))
	if value == "" {
		value = strings.TrimSpace(os.Getenv("TASTECODE_VLLM_TOOL_TRACE"))
	}
	switch strings.ToLower(value) {
	case "1", "true", "yes", "on", "debug":
		return true
	default:
		return false
	}
}

func runtimeToolInputFingerprint(name, input string) string {
	normalized := strings.TrimSpace(input)
	if normalized == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(name)) + "\x00" + normalized))
	return fmt.Sprintf("%x", sum[:6])
}

func contextCancelCause(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	cause := context.Cause(ctx)
	if cause == nil {
		if err := ctx.Err(); err != nil {
			return err.Error()
		}
		return ""
	}
	return cause.Error()
}

// recordToolErrorDiagnostics records failed tool execution details on a best-effort basis.
func (r *ConversationRuntime) recordToolErrorDiagnostics(event ToolErrorDiagnosticEvent) {
	if r == nil || r.toolErrorDiagnostics == nil {
		return
	}
	if r.session != nil {
		if event.SessionID == "" {
			event.SessionID = r.session.SessionID
		}
		if event.WorkspaceRoot == "" {
			event.WorkspaceRoot = r.session.WorkspaceRoot()
		}
	}
	if err := r.toolErrorDiagnostics.RecordToolFailure(event); err != nil {
		r.logError("tool.diagnostics_record_failed", err,
			"session_id", event.SessionID,
			"tool_name", event.ToolName,
		)
	}
}

// ConversationRuntime.logInfo implements the log info operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) logInfo(msg string, args ...any) {
	if r == nil || r.logger == nil {
		return
	}
	r.logger.Info(msg, args...)
}

// ConversationRuntime.logDebug implements the log debug operation for the ConversationRuntime
// receiver.
func (r *ConversationRuntime) logDebug(msg string, args ...any) {
	if r == nil || r.logger == nil {
		return
	}
	r.logger.Debug(msg, args...)
}

// ConversationRuntime.logError implements the log error operation for the ConversationRuntime
// receiver.
func (r *ConversationRuntime) logError(msg string, err error, args ...any) {
	if r == nil || r.logger == nil {
		return
	}
	r.logger.Error(msg, err, args...)
}

// autoCompactionThresholdFromEnv reads the auto-compaction threshold from the environment.
func autoCompactionThresholdFromEnv() uint32 {
	val := os.Getenv(autoCompactionThresholdEnvVar)
	if val == "" {
		return defaultAutoCompactionInputTokensThreshold
	}
	n, err := strconv.ParseUint(val, 10, 32)
	if err != nil || n == 0 {
		return defaultAutoCompactionInputTokensThreshold
	}
	return uint32(n)
}

// providerNoContentTimeoutFromEnv reads the provider no-content timeout from the
// environment. The value is seconds. By default the runtime waits for a
// successfully opened provider stream to produce content or close; setting this
// env var to a positive value restores a bounded no-content watchdog.
func providerNoContentTimeoutFromEnv() time.Duration {
	val := strings.TrimSpace(os.Getenv(providerNoContentTimeoutEnvVar))
	if val == "" {
		return defaultProviderNoContentTimeout
	}
	n, err := strconv.ParseInt(val, 10, 64)
	if err != nil || n <= 0 {
		return defaultProviderNoContentTimeout
	}
	return time.Duration(n) * time.Second
}

// reconstructUsageTracker builds a UsageTracker from an existing session's messages.
// This is used when restoring a session from disk to preserve usage history.
func reconstructUsageTracker(sess *session.Session) *UsageTracker {
	tracker := &UsageTracker{}
	if sess == nil {
		return tracker
	}
	for _, msg := range sess.Messages {
		if msg.Usage != nil {
			tracker.Record(*msg.Usage)
		}
	}
	return tracker
}

func toolResultHasOutput(msg types.ConversationMessage) bool {
	for _, block := range msg.Blocks {
		if block.Type == "tool_result" && strings.TrimSpace(block.Output) != "" {
			return true
		}
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			return true
		}
	}
	return false
}

func toolResultHasUsefulOutput(toolName string, msg types.ConversationMessage) bool {
	if !toolResultHasOutput(msg) {
		return false
	}
	switch canonicalExecutorToolName(toolName) {
	case "grep_search", "rg", "glob_search":
		for _, block := range msg.Blocks {
			if block.Type != "tool_result" {
				continue
			}
			if searchToolResultIsZeroMatch(block.Output) {
				return false
			}
		}
	}
	return true
}

func searchToolResultIsZeroMatch(output string) bool {
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &payload); err != nil {
		return false
	}
	if content, ok := payload["content"].(string); ok && strings.TrimSpace(content) != "" {
		return false
	}
	if filenames, ok := payload["filenames"].([]interface{}); ok && len(filenames) > 0 {
		return false
	}
	numFiles, hasNumFiles := numericJSONValue(payload["numFiles"])
	numMatches, hasNumMatches := numericJSONValue(payload["numMatches"])
	numLines, hasNumLines := numericJSONValue(payload["numLines"])
	if hasNumFiles && numFiles > 0 {
		return false
	}
	if hasNumMatches && numMatches > 0 {
		return false
	}
	if hasNumLines && numLines > 0 {
		return false
	}
	return hasNumFiles || hasNumMatches || hasNumLines
}

func numericJSONValue(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint:
		return float64(v), true
	case uint64:
		return float64(v), true
	default:
		return 0, false
	}
}

func appendTurnEconomyPrompt(base, guidance string) string {
	guidance = strings.TrimSpace(guidance)
	if guidance == "" {
		return base
	}
	base = strings.TrimSpace(base)
	if base == "" {
		return guidance
	}
	return base + "\n\n" + guidance
}
