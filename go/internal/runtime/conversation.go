// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ConversationRuntime is the central struct: RunTurn orchestrates LLM requests, tool-use iteration, auto-compaction triggers, stream event dispatching, and token usage tracking per turn.
package runtime

import (
	"context"
	"fmt"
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
	progressOnlyContinuationPrompt            = "Continue the task. Your previous response only described intended work and did not call a tool. Do not answer with planning language such as \"I'll inspect\", \"I'll check\", or \"I will run\". If work remains, call exactly one next appropriate tool now. For vLLM/Qwen XML tool calling, emit only one tool call in this exact shape and no prose: <tool_call><function=TOOL_NAME><parameter=ARG_NAME>ARG_VALUE</parameter></function></tool_call>. If the requested work is already complete, provide the final answer now instead of describing future work."
	progressOnlyFinalAnswerPrompt             = "You have already been asked to continue by calling a tool, but your responses still only described intended future work. Stop planning. If you can call the needed tool, emit exactly one tool call now and no prose. Otherwise provide the best final answer possible now, explicitly noting any work you could not verify."
)

var defaultProviderContextToolNames = []string{
	"bash",
	"read_file",
	"write_file",
	"edit_file",
	"glob_search",
	"grep_search",
	"rg",
	"web_fetch",
	"web_search",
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
	session                 *session.Session
	provider                Provider
	toolExecutor            ToolExecutor
	permissionPolicy        PermissionPolicy
	prompter                Prompter
	permissionPrompter      PermissionPrompter // structured permission prompter (optional)
	maxIterations           int
	autoCompactionThreshold uint32
	systemPrompt            string
	promptContextProvider   promptpkg.ContextProvider
	temperature             *float64
	topP                    *float64
	frequencyPenalty        *float64
	presencePenalty         *float64
	reasoningEffort         string
	maxTokens               int
	stopSequences           []string
	// Per-iteration overrides used by the loop breaker to nudge sampling
	// parameters when the agent is stuck repeating an action. When non-nil
	// these take precedence over the configured defaults above. They are
	// cleared at the start of each iteration by the turn loop.
	tempOverride *float64
	topPOverride *float64
	// loopBreaker, when non-nil, guards the agent loop against repeated
	// actions/thoughts. It is attached by default (see NewWithDependencies) so
	// every entry point — gateway/Flutter, TUI, sub-agent — is protected.
	// loopBreakerDisabled records an explicit opt-out (WithLoopBreakerConfig
	// with Enabled: false) so the default-on behaviour can be suppressed.
	loopBreaker              *LoopBreaker
	loopBreakerDisabled      bool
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
	logger                   OperationalLogger
	toolDefinitionCacheKey   string
	toolDefinitionCache      []api.ToolDef
	sessionRepo              persist.Repository
	sessionHandle            persist.SessionHandle
	turnEconomyPolicy        TurnEconomyPolicy
	teamMonitorPublisher     TeamMonitorPublisher
	streamedToolUseIDs       map[string]struct{}
	streamedToolUseKeys      map[string]struct{}
	pendingTurnInjections    []types.ConversationMessage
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

// WithTemperature sets the sampling temperature sent to the provider.
func WithTemperature(t *float64) Option {
	return func(r *ConversationRuntime) {
		r.temperature = t
	}
}

// WithTopP sets the nucleus sampling probability sent to the provider.
func WithTopP(p *float64) Option {
	return func(r *ConversationRuntime) {
		r.topP = p
	}
}

// WithFrequencyPenalty sets the frequency penalty used to discourage the model
// from repeating tokens it has already produced. Values typically range from
// 0.0 to 2.0; 0.1–0.6 is a useful range for reducing repetition.
func WithFrequencyPenalty(p *float64) Option {
	return func(r *ConversationRuntime) {
		r.frequencyPenalty = p
	}
}

// WithPresencePenalty sets the presence penalty used to encourage the model to
// emit tokens that have not yet appeared. Values typically range from 0.0 to
// 2.0; 0.1–0.6 is a useful range for reducing repetition.
func WithPresencePenalty(p *float64) Option {
	return func(r *ConversationRuntime) {
		r.presencePenalty = p
	}
}

// WithStopSequences configures hard stop sequences forwarded to the provider
// API. The model stops generating as soon as any sequence is produced.
func WithStopSequences(seqs []string) Option {
	return func(r *ConversationRuntime) {
		if len(seqs) == 0 {
			r.stopSequences = nil
			return
		}
		r.stopSequences = append([]string(nil), seqs...)
	}
}

// WithLoopBreakerConfig configures the agent-loop circuit breaker that detects
// when the agent repeats the same action or reasoning across iterations and
// intervenes by injecting a steering prompt and temporarily nudging sampling
// parameters. Passing Enabled=false explicitly disables the breaker, including
// the default-on behaviour applied by NewWithDependencies.
func WithLoopBreakerConfig(cfg LoopBreakerConfig) Option {
	return func(r *ConversationRuntime) {
		cfg = cfg.withDefaults()
		if !cfg.Enabled {
			r.loopBreaker = nil
			r.loopBreakerDisabled = true
			return
		}
		r.loopBreaker = NewLoopBreaker(cfg, r.temperature, r.topP)
		r.loopBreakerDisabled = false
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

// effectiveTemperature returns the temperature to send to the provider for the
// current iteration: the per-iteration override if set (used by the loop
// breaker), otherwise the configured default.
func (r *ConversationRuntime) effectiveTemperature() *float64 {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tempOverride != nil {
		return r.tempOverride
	}
	return r.temperature
}

// effectiveTopP returns the top_p to send to the provider for the current
// iteration: the per-iteration override if set, otherwise the configured default.
func (r *ConversationRuntime) effectiveTopP() *float64 {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.topPOverride != nil {
		return r.topPOverride
	}
	return r.topP
}

// setSamplingOverrides sets the per-iteration temperature/top_p overrides used
// to nudge the model out of a repetition loop. A nil argument clears the
// corresponding override so the configured default is used again.
func (r *ConversationRuntime) setSamplingOverrides(temp, topP *float64) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tempOverride = temp
	r.topPOverride = topP
}

// clearSamplingOverrides resets per-iteration sampling overrides back to the
// configured defaults. Called by the turn loop after each provider request.
func (r *ConversationRuntime) clearSamplingOverrides() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tempOverride = nil
	r.topPOverride = nil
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

// WithOperationalLogger overrides the observability port with a custom adapter.
// WithLogger remains available for source compatibility with the concrete logger.
func WithOperationalLogger(l OperationalLogger) Option {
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
//
// This is the single append funnel for the runtime: every message that enters the session and the
// persistence layer goes through here. It is therefore the authoritative place to ensure each
// message carries a stable ID, a real creation timestamp, and a monotonic Seq derived from its
// position in the session message list (which matches the `ordinal` column in SQL backends).
func (r *ConversationRuntime) pushSessionMessage(ctx context.Context, msg types.ConversationMessage) error {
	if r == nil || r.session == nil {
		return fmt.Errorf("session is nil")
	}
	// Backfill identity for messages constructed without it (e.g. raw struct literals) so
	// every persisted message is uniquely identifiable and timestamped.
	if msg.ID == "" {
		msg.ID = types.NewMessageID()
	}
	if msg.CreatedAt == 0 {
		msg.CreatedAt = time.Now().UTC().UnixMilli()
	}
	// Seq is 1-based and position-derived: it equals the ordinal the message will
	// occupy once appended. This keeps the in-memory list, the JSONL file, and the
	// SQL `ordinal` column in lockstep, and avoids `omitempty` dropping the first
	// message's sequence from JSON DTOs.
	msg.Seq = int64(len(r.session.Messages) + 1)
	before := len(r.session.Messages)
	logger.FromContext(ctx).Debug("runtime.message_pushed",
		"session_id", r.session.SessionID,
		"message_id", msg.ID,
		"seq", msg.Seq,
		"role", string(msg.Role),
		"blocks", len(msg.Blocks),
		"created_at_ms", msg.CreatedAt,
	)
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

// runtimeMaxTokensForProvider resolves the output budget exposed by a provider.
func runtimeMaxTokensForProvider(provider Provider) int {
	if provider == nil {
		return defaultMaxOutputTokens
	}
	maxTokens := api.MaxTokensForModel(provider.Model())
	if api.GetModelTokenLimit(provider.Model()) == nil && provider.UsesLocalOpenAICompatibleAPI() {
		maxTokens = 16000
	}
	if maxTokens == 0 {
		maxTokens = defaultMaxOutputTokens
	}
	return clampMaxOutputTokensForContextWindow(
		int(maxTokens),
		int(provider.EffectiveContextWindow()),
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
