// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"fmt"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	commandspkg "github.com/autobytaste-lab/tastecode-go/internal/commands"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	"github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
)

type rootCommandRegistryOptions struct {
	CWD                 string
	Config              *config.RuntimeConfig
	Mode                *config.PermissionMode
	AllowedTools        []string
	Session             **session.Session
	Handle              *session.SessionHandle
	SessionRepository   persist.Repository
	SessionHandle       *persist.SessionHandle
	Runtime             **runtimepkg.ConversationRuntime
	Client              func() *api.Client
	ProcessMonitor      *logger.Logger
	Monitor             **logger.Logger
	AskHandler          runtimepkg.AskUserQuestionHandler
	PermissionPrompter  runtimepkg.PermissionPrompter
	MCPManager          *mcppkg.McpServerManager
	MCPConnectService   *mcpconnect.Service
	PluginManager       *pluginpkg.PluginManager
	PluginTools         []runtimepkg.PluginTool
	PluginToolProvider  func() []runtimepkg.PluginTool
	HookConfigs         []runtimepkg.HookConfig
	RefreshTelemetry    runtimeTelemetryOptionsProvider
	ReasoningEffort     string
	InitialLocalBaseURL string
	InitialLocalModel   string
	SwitchProvider      func(commandspkg.ProviderSwitchRequest) (commandspkg.ProviderSwitchResult, error)
	TeamMonitorBroker   *runtimepkg.TeamMonitorBroker
}

// newRootCommandRegistry implements the new root command registry operation.
func newRootCommandRegistry(options rootCommandRegistryOptions) *commandspkg.CommandRegistry {
	return commandspkg.NewCommandRegistry(&commandspkg.CommandContext{
		PermissionMode:      runtimePermissionMode(options.currentMode()),
		Config:              &options.Config.FeatureConfig,
		CWD:                 options.CWD,
		Version:             "0.1.2",
		ModelName:           options.currentClient().Model(),
		ProviderName:        firstNonEmptyString(providerLabelFromFeature(options.Config.FeatureConfig), options.currentClient().Provider().String()),
		ContextWindowTokens: contextWindowMaxForClient(options.currentClient()),
		ActiveSession: func() *session.Session {
			return options.currentSession()
		},
		ActiveRuntime: func() *runtimepkg.ConversationRuntime {
			return options.currentRuntime()
		},
		MCPManager:        options.MCPManager,
		MCPConnectService: options.MCPConnectService,
		PluginManager:     options.PluginManager,
		PersistPluginState: func(pluginID string, enabled bool) error {
			return config.SetPluginStateInSettings(findConfigDir(), pluginID, enabled)
		},
		SetPlanMode: func(enabled bool, current runtimepkg.PermissionMode) (*config.PlanModeSettingsState, error) {
			state, err := config.SetPlanModeInSettings(findConfigDir(), enabled, configPermissionModeFromRuntime(current))
			if err != nil {
				return nil, err
			}
			*options.Mode = state.ActivePermissionMode
			options.Config.FeatureConfig.PlanMode.Enabled = state.Enabled
			options.Config.FeatureConfig.PlanMode.PreviousPermissionMode = state.PreviousPermissionMode
			active := state.ActivePermissionMode
			options.Config.FeatureConfig.PermissionMode = &active
			if rt := options.currentRuntime(); rt != nil {
				rt.SetPermissionPolicy(replPermissionPolicy(options.currentMode(), options.AllowedTools, options.PluginTools))
			}
			return state, nil
		},
		SessionPath: func() string {
			return options.Handle.Path
		},
		SaveSession: func() error {
			return saveSessionWithRepository(options.SessionRepository, *options.SessionHandle, options.currentSession())
		},
		LoadSession: func(reference string) (*session.Session, string, error) {
			return options.loadSession(reference)
		},
		ListSessions: func() ([]session.ManagedSessionSummary, error) {
			summaries, err := options.SessionRepository.List(context.Background(), persist.ListSessionsQuery{
				WorkspaceRoot:   options.CWD,
				ActiveSessionID: options.currentSession().SessionID,
			})
			if err != nil {
				return nil, err
			}
			return managedSummariesFromPersist(summaries), nil
		},
		ForkSession: func(branchName string) (*session.Session, string, error) {
			return options.forkSession(branchName)
		},
		ListProviders: func() []commandspkg.ProviderChoice {
			return replProviderChoices(options.Config, options.currentClient(), options.InitialLocalBaseURL, options.InitialLocalModel)
		},
		SwitchProvider: options.SwitchProvider,
		SetTurnEconomyMode: func(mode string) error {
			mode = normalizeTurnEconomyModeForREPL(mode)
			options.Config.FeatureConfig.Performance.TurnEconomy.Mode = mode
			if rt := options.currentRuntime(); rt != nil {
				rt.SetTurnEconomyConfig(config.TurnEconomyConfig{Mode: mode})
			}
			return nil
		},
	})
}

// rootCommandRegistryOptions.loadSession implements the load session operation for the
// rootCommandRegistryOptions receiver.
func (o rootCommandRegistryOptions) loadSession(reference string) (*session.Session, string, error) {
	if err := saveSessionWithRepository(o.SessionRepository, *o.SessionHandle, o.currentSession()); err != nil {
		return nil, "", fmt.Errorf("save current session: %w", err)
	}
	loaded, err := o.SessionRepository.Load(context.Background(), sessionRefFromReference(reference, o.SessionHandle.Backend))
	if err != nil {
		return nil, "", err
	}
	loaded.Session.WithWorkspaceRoot(o.CWD)
	if loaded.Session.Model == "" {
		loaded.Session.Model = o.currentClient().Model()
	}

	nextMonitor := o.currentMonitor()
	if nextMonitor == nil {
		nextMonitor = logger.Default()
	}
	if o.ProcessMonitor != nil {
		if sessionMonitor, logErr := o.ProcessMonitor.ForSession(loaded.Session.SessionID); logErr != nil {
			o.ProcessMonitor.Error("repl.session_logger_failed", logErr, "session_id", loaded.Session.SessionID)
		} else {
			if current := o.currentMonitor(); current != nil && current != o.ProcessMonitor {
				_ = current.Close()
			}
			*o.Monitor = sessionMonitor
			nextMonitor = sessionMonitor
		}
	}
	*o.Session = loaded.Session
	*o.SessionHandle = loaded.Handle
	*o.Handle = legacySessionHandleFromPersist(*o.SessionHandle)
	loadedRuntimeOptions := replRuntimeOptions(o.CWD, agentDefaultRouteFromClient(o.currentClient()), o.currentMode(), o.AllowedTools, nextMonitor, o.ReasoningEffort, runtimeMaxIterations(&o.Config.FeatureConfig), runtimeAutoCompactionThreshold(&o.Config.FeatureConfig), runtimeParallelismConfig(&o.Config.FeatureConfig), o.Config.FeatureConfig.Performance.TurnEconomy, &o.Config.FeatureConfig, o.AskHandler, o.PermissionPrompter, o.MCPManager, o.PluginTools, o.PluginToolProvider, o.HookConfigs)
	loadedRuntimeOptions = append(loadedRuntimeOptions, runtimepkg.WithTeamMonitorPublisher(o.TeamMonitorBroker))
	loadedRuntimeOptions = append(loadedRuntimeOptions, toolErrorDiagnosticsRuntimeOption(o.CWD, o.currentSession(), nextMonitor))
	loadedRuntimeOptions = append(loadedRuntimeOptions, o.refreshTelemetry(o.currentSession(), nextMonitor)...)
	loadedRuntimeOptions = appendSessionRepositoryOption(loadedRuntimeOptions, o.SessionRepository, *o.SessionHandle)
	*o.Runtime = runtimepkg.New(o.currentSession(), o.currentClient(), loadedRuntimeOptions...)
	if rt := o.currentRuntime(); rt != nil {
		rt.RecordFeatureTelemetry("session", "loaded", map[string]interface{}{"message_count": o.currentSession().MessageCount()})
	}
	nextMonitor.Info("repl.session_loaded",
		"session_id", o.currentSession().SessionID,
		"model", o.currentClient().Model(),
		"provider", o.currentClient().Provider().String(),
		"cwd", o.CWD,
		"session_backend", o.SessionHandle.Backend,
		"session_uri", sessionURIForDisplay(*o.SessionHandle, o.Handle.Path),
		"autosave_path", o.Handle.Path,
		"log_path", nextMonitor.Path(),
	)
	return o.currentSession(), sessionURIForDisplay(*o.SessionHandle, o.Handle.Path), nil
}

// rootCommandRegistryOptions.forkSession implements the fork session operation for the
// rootCommandRegistryOptions receiver.
func (o rootCommandRegistryOptions) forkSession(branchName string) (*session.Session, string, error) {
	if err := saveSessionWithRepository(o.SessionRepository, *o.SessionHandle, o.currentSession()); err != nil {
		return nil, "", fmt.Errorf("save current session: %w", err)
	}
	forked, err := o.SessionRepository.Fork(context.Background(), *o.SessionHandle, persist.ForkSessionRequest{BranchName: branchName})
	if err != nil {
		return nil, "", err
	}
	if current := o.currentMonitor(); current != nil && current != o.ProcessMonitor {
		_ = current.Close()
	}
	nextMonitor := logger.Default()
	if o.ProcessMonitor != nil {
		if sessionMonitor, logErr := o.ProcessMonitor.ForSession(forked.Session.SessionID); logErr != nil {
			o.ProcessMonitor.Error("repl.session_logger_failed", logErr, "session_id", forked.Session.SessionID)
		} else {
			nextMonitor = sessionMonitor
			*o.Monitor = sessionMonitor
		}
	}
	forked.Session.Model = o.currentClient().Model()
	forked.Session.WithWorkspaceRoot(o.CWD)
	*o.Session = forked.Session
	*o.SessionHandle = forked.Handle
	*o.Handle = legacySessionHandleFromPersist(*o.SessionHandle)
	forkRuntimeOptions := replRuntimeOptions(o.CWD, agentDefaultRouteFromClient(o.currentClient()), o.currentMode(), o.AllowedTools, nextMonitor, o.ReasoningEffort, runtimeMaxIterations(&o.Config.FeatureConfig), runtimeAutoCompactionThreshold(&o.Config.FeatureConfig), runtimeParallelismConfig(&o.Config.FeatureConfig), o.Config.FeatureConfig.Performance.TurnEconomy, &o.Config.FeatureConfig, o.AskHandler, o.PermissionPrompter, o.MCPManager, o.PluginTools, o.PluginToolProvider, o.HookConfigs)
	forkRuntimeOptions = append(forkRuntimeOptions, runtimepkg.WithTeamMonitorPublisher(o.TeamMonitorBroker))
	forkRuntimeOptions = append(forkRuntimeOptions, toolErrorDiagnosticsRuntimeOption(o.CWD, o.currentSession(), nextMonitor))
	forkRuntimeOptions = append(forkRuntimeOptions, o.refreshTelemetry(o.currentSession(), nextMonitor)...)
	forkRuntimeOptions = appendSessionRepositoryOption(forkRuntimeOptions, o.SessionRepository, *o.SessionHandle)
	*o.Runtime = runtimepkg.New(o.currentSession(), o.currentClient(), forkRuntimeOptions...)
	if rt := o.currentRuntime(); rt != nil {
		rt.RecordFeatureTelemetry("session", "forked", map[string]interface{}{"parent_session_id": sessionForkParentID(forked.Session)})
	}
	nextMonitor.Info("repl.session_forked",
		"session_id", o.currentSession().SessionID,
		"parent_session_id", sessionForkParentID(forked.Session),
		"model", o.currentClient().Model(),
		"provider", o.currentClient().Provider().String(),
		"cwd", o.CWD,
		"session_backend", o.SessionHandle.Backend,
		"session_uri", sessionURIForDisplay(*o.SessionHandle, o.Handle.Path),
		"autosave_path", o.Handle.Path,
		"log_path", nextMonitor.Path(),
	)
	return o.currentSession(), sessionURIForDisplay(*o.SessionHandle, o.Handle.Path), nil
}

// rootCommandRegistryOptions.currentClient implements the current client operation for the
// rootCommandRegistryOptions receiver.
func (o rootCommandRegistryOptions) currentClient() *api.Client {
	if o.Client == nil {
		return nil
	}
	return o.Client()
}

// rootCommandRegistryOptions.currentSession implements the current session operation for the
// rootCommandRegistryOptions receiver.
func (o rootCommandRegistryOptions) currentSession() *session.Session {
	if o.Session == nil {
		return nil
	}
	return *o.Session
}

// rootCommandRegistryOptions.currentRuntime implements the current runtime operation for the
// rootCommandRegistryOptions receiver.
func (o rootCommandRegistryOptions) currentRuntime() *runtimepkg.ConversationRuntime {
	if o.Runtime == nil {
		return nil
	}
	return *o.Runtime
}

// rootCommandRegistryOptions.currentMode implements the current mode operation for the
// rootCommandRegistryOptions receiver.
func (o rootCommandRegistryOptions) currentMode() config.PermissionMode {
	if o.Mode == nil {
		return config.PermissionDangerFullAccess
	}
	return *o.Mode
}

// rootCommandRegistryOptions.currentMonitor implements the current monitor operation for the
// rootCommandRegistryOptions receiver.
func (o rootCommandRegistryOptions) currentMonitor() *logger.Logger {
	if o.Monitor == nil {
		return nil
	}
	return *o.Monitor
}

// rootCommandRegistryOptions.refreshTelemetry implements the refresh telemetry operation for
// the rootCommandRegistryOptions receiver.
func (o rootCommandRegistryOptions) refreshTelemetry(sess *session.Session, monitor *logger.Logger) []runtimepkg.Option {
	if o.RefreshTelemetry == nil {
		return nil
	}
	return o.RefreshTelemetry(sess, monitor, o.CWD)
}

// normalizeTurnEconomyModeForREPL normalizes live REPL turn-economy mode values.
func normalizeTurnEconomyModeForREPL(mode string) string {
	switch mode {
	case "off", "conservative", "balanced", "aggressive":
		return mode
	default:
		return "balanced"
	}
}
