// ConversationRuntime is the central struct: RunTurn orchestrates LLM requests, tool-use iteration, auto-compaction triggers, stream event dispatching, and token usage tracking per turn.
package runtime

import (
	"context"
	"fmt"
	"os"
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
	provider                 Provider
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

// New creates a ConversationRuntime with the given session and provider port.
func New(sess *session.Session, provider Provider, opts ...Option) *ConversationRuntime {
	provider = normalizeProvider(provider)
	threshold := autoCompactionThresholdFromEnv()
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}

	usageTracker := reconstructUsageTracker(sess)
	r := &ConversationRuntime{
		session:                  sess,
		provider:                 provider,
		toolExecutor:             NewToolExecutor(cwd),
		maxIterations:            DefaultMaxIterations(),
		maxTokens:                runtimeMaxTokensForProvider(provider),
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

// runtimeMaxTokensForProvider resolves the output budget exposed by a provider.
func runtimeMaxTokensForProvider(provider Provider) int {
	if provider == nil {
		return defaultMaxOutputTokens
	}
	maxTokens := api.MaxTokensForModel(provider.Model())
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
