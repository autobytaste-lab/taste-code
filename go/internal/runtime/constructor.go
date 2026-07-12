package runtime

import (
	"os"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
)

// ConversationRuntimeDependencies contains the application ports and context
// required to assemble a ConversationRuntime without consulting process-wide
// workspace, executor, or logging defaults.
//
// ToolExecutor and Logger are used exactly as supplied. WorkspaceRoot, when
// non-empty, binds Session to the workspace; callers are responsible for
// rooting their ToolExecutor at the same workspace.
type ConversationRuntimeDependencies struct {
	Session       *session.Session
	Provider      Provider
	ToolExecutor  ToolExecutor
	Logger        OperationalLogger
	WorkspaceRoot string
}

// NewWithDependencies creates a ConversationRuntime from explicit application
// dependencies. It does not call os.Getwd, logger.Default, or NewToolExecutor.
func NewWithDependencies(deps ConversationRuntimeDependencies, opts ...Option) *ConversationRuntime {
	provider := normalizeProvider(deps.Provider)
	if deps.Session != nil && deps.WorkspaceRoot != "" {
		deps.Session.WithWorkspaceRoot(deps.WorkspaceRoot)
	}

	usageTracker := reconstructUsageTracker(deps.Session)
	r := &ConversationRuntime{
		session:                  deps.Session,
		provider:                 provider,
		toolExecutor:             deps.ToolExecutor,
		maxIterations:            DefaultMaxIterations(),
		maxTokens:                runtimeMaxTokensForProvider(provider),
		autoCompactionThreshold:  autoCompactionThresholdFromEnv(),
		emptyStreamRetries:       maxEmptyStreamRetries,
		providerNoContentTimeout: providerNoContentTimeoutFromEnv(),
		parallelism:              DetectParallelism(),
		usageTracker:             *usageTracker,
		cumulativeUsage:          usageTracker.CumulativeUsage(),
		logger:                   deps.Logger,
		turnEconomyPolicy:        NewTurnEconomyPolicy(config.TurnEconomyConfig{}),
	}

	for _, opt := range opts {
		opt(r)
	}
	r.bindSessionTodoStore()

	return r
}

// New creates a ConversationRuntime with the legacy process defaults. Existing
// callers retain cwd-rooted tools and the process-wide logger; composition roots
// should prefer NewWithDependencies.
func New(sess *session.Session, provider Provider, opts ...Option) *ConversationRuntime {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	return NewWithDependencies(ConversationRuntimeDependencies{
		Session:      sess,
		Provider:     provider,
		ToolExecutor: NewToolExecutor(cwd),
		Logger:       logger.Default(),
	}, opts...)
}
