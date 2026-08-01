// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	commandspkg "github.com/autobytaste-lab/tastecode-go/internal/commands"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/webui"
)

type replWebOptions struct {
	Host             string
	Port             int
	Open             bool
	PublicURL        string
	CloudflareTunnel bool
	AutoTunnel       bool
}

// runRepl starts the interactive REPL with the given parameters.
func runRepl(model string, allowedTools []string, mode config.PermissionMode, baseCommit, reasoningEffort string, allowBroadCwd bool, theme string) {
	runReplFrontend(model, allowedTools, mode, baseCommit, reasoningEffort, allowBroadCwd, theme, nil)
}

// runWeb implements the run web operation.
func runWeb(action *cli.Web) {
	if action == nil {
		fmt.Fprintln(os.Stderr, "web action is required")
		os.Exit(1)
	}
	runReplFrontend(action.Model, action.AllowedTools, action.PermissionMode, action.BaseCommit, action.ReasoningEffort, action.AllowBroadCwd, action.Theme, &replWebOptions{
		Host:             action.Host,
		Port:             action.Port,
		Open:             action.Open,
		PublicURL:        action.PublicURL,
		CloudflareTunnel: action.CloudflareTunnel,
		AutoTunnel:       action.AutoTunnel,
	})
}

func configureWebModeBadgerPaths(cwd string) {
	stateDir := strings.TrimSpace(os.Getenv("TASTECODE_STATE_DIR"))
	if stateDir == "" {
		stateDir = filepath.Join(cwd, ".tastecode")
	}
	if strings.TrimSpace(os.Getenv("TASTECODE_BADGER_KV_PATH")) == "" {
		_ = os.Setenv("TASTECODE_BADGER_KV_PATH", filepath.Join(stateDir, "badger-kv-ui"))
	}
	if strings.TrimSpace(os.Getenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH")) == "" {
		_ = os.Setenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH", filepath.Join(stateDir, "badger-sessions-ui"))
	}
}

func configureReplSessionPersistenceBadgerPath(cwd string, cfg *config.SessionPersistenceConfig) {
	if cfg == nil || cfg.NormalizedBackend() != "badger" {
		return
	}
	badgerPath := strings.TrimSpace(cfg.BadgerPath)
	if badgerPath == "" {
		badgerPath = strings.TrimSpace(os.Getenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH"))
	}
	if !isRuntimeBadgerKVPath(cwd, badgerPath) {
		return
	}
	fixedPath := filepath.Join(cwd, ".tastecode", "badger-sessions")
	cfg.BadgerPath = fixedPath
	_ = os.Setenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH", fixedPath)
}

func isRuntimeBadgerKVPath(cwd, path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	path = filepath.Clean(path)
	runtimePath := filepath.Clean(filepath.Join(cwd, ".tastecode", "badger-kv"))
	return path == runtimePath || filepath.Base(path) == "badger-kv"
}

// runReplFrontend implements the run repl frontend operation.
func runReplFrontend(model string, allowedTools []string, mode config.PermissionMode, baseCommit, reasoningEffort string, allowBroadCwd bool, theme string, webOptions *replWebOptions) {
	configSetup, errLabel, err := newReplConfigClientSetup(model, mode)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", errLabel, err)
		os.Exit(1)
	}
	cwd := configSetup.CWD
	cfg := configSetup.Config
	client := configSetup.Client
	mode = configSetup.Mode
	model = configSetup.Model
	initialLocalBaseURL := configSetup.InitialLocalBaseURL
	initialLocalModel := configSetup.InitialLocalModel
	webMode := webOptions != nil
	if webMode {
		configureWebModeBadgerPaths(cwd)
	}
	configureReplSessionPersistenceBadgerPath(cwd, &cfg.FeatureConfig.SessionPersistence)

	sessionSetup, errLabel, err := newReplSessionSetup(context.Background(), cwd, cfg, client)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", errLabel, err)
		os.Exit(1)
	}
	store := sessionSetup.Store
	sessionResolver := sessionSetup.Resolver
	defer func() {
		if closeErr := sessionResolver.Close(); closeErr != nil {
			logger.Default().Error("session.persistence_close_failed", closeErr, "cwd", cwd)
		}
	}()
	sessionRepo := sessionSetup.Repository
	sess := sessionSetup.Session
	sessionHandle := sessionSetup.RepoHandle
	handle := sessionSetup.Handle
	processMonitor, monitor, closeSessionLogger := startReplSessionLogger(cwd, client, sess, sessionHandle, handle)
	defer closeSessionLogger()
	monitorAgent, stopMonitorAgent := startReplMonitorAgent(cfg, cwd, client, monitor, sess)
	defer stopMonitorAgent()
	tailnetNode, tailnetListen, tailnetAdmin, stopTailnet := startReplTailnet(cfg, cwd, monitor)
	defer stopTailnet()

	interactiveTerminal := isInteractiveTerminal(os.Stdin)
	supportsInteractivePrompts := webMode || interactiveTerminal
	webResources, closeWebResources := openReplWebResources(context.Background(), cwd, webMode, monitor)
	defer closeWebResources()
	webRuntimeStore := webResources.RuntimeStore
	webGatewayRepo := webResources.GatewayRepository
	webGatewayAuth := webResources.GatewayAuth
	// monitorStore is opened lazily so the web UI can surface aggregated LLM
	// token usage from .tastecode/monitor.sqlite even when the database is
	// created after web startup. It remains nil outside web mode.
	var webMonitorStore *lazyReadOnlyMonitorStore
	var providerUsage *liveProviderUsageAggregator
	if webMode {
		webMonitorStore = newLazyReadOnlyMonitorStore(cwd, monitor)
		providerUsage = newLiveProviderUsageAggregator()
		defer webMonitorStore.Close()
	}
	var currentEmitMu sync.Mutex
	var currentEmit tui.BubbleREPLEmit
	integrations, cleanupIntegrations := startReplRuntimeIntegrations(cwd, cfg, monitor, sess)
	defer cleanupIntegrations()
	mcpManager := integrations.MCPManager
	mcpConnectService := integrations.MCPConnectService
	pluginManager := integrations.PluginManager
	pluginTools := integrations.PluginTools
	pluginToolProvider := integrations.PluginToolProvider
	hookConfigs := integrations.HookConfigs
	var mainTelemetry runtimeTelemetryHandle
	defer mainTelemetry.Close()
	refreshMainTelemetry := func(nextSession *session.Session, nextMonitor *logger.Logger) []runtimepkg.Option {
		mainTelemetry.Close()
		mainTelemetry = newRuntimeTelemetryHandle(nextSession, nextMonitor, monitorAgent, cwd, providerUsage)
		return mainTelemetry.Options()
	}
	var askHandler runtimepkg.AskUserQuestionHandler
	var permissionPrompter runtimepkg.PermissionPrompter
	if supportsInteractivePrompts {
		askHandler = func(ctx context.Context, input string) (string, error) {
			currentEmitMu.Lock()
			emit := currentEmit
			currentEmitMu.Unlock()
			if emit == nil {
				return "", fmt.Errorf("ask_user_question TUI prompt is not available")
			}
			return askUserQuestionViaTUI(ctx, input, emit)
		}
		permissionPrompter = &tuiPermissionPrompter{
			emit: func() tui.BubbleREPLEmit {
				currentEmitMu.Lock()
				defer currentEmitMu.Unlock()
				return currentEmit
			},
		}
	}
	teamMonitorBroker := runtimepkg.NewTeamMonitorBroker(1000)
	runtimeOptions := replRuntimeOptions(cwd, agentDefaultRouteFromClient(client), mode, allowedTools, monitor, reasoningEffort, runtimeMaxIterations(&cfg.FeatureConfig), runtimeAutoCompactionThreshold(&cfg.FeatureConfig), runtimeParallelismConfig(&cfg.FeatureConfig), cfg.FeatureConfig.Performance.TurnEconomy, &cfg.FeatureConfig, askHandler, permissionPrompter, mcpManager, pluginTools, pluginToolProvider, hookConfigs)
	runtimeOptions = append(runtimeOptions, runtimepkg.WithTeamMonitorPublisher(teamMonitorBroker))
	runtimeOptions = append(runtimeOptions, toolErrorDiagnosticsRuntimeOption(cwd, sess, monitor))
	runtimeOptions = append(runtimeOptions, refreshMainTelemetry(sess, monitor)...)
	runtimeOptions = appendSessionRepositoryOption(runtimeOptions, sessionRepo, sessionHandle)
	rt := runtimepkg.New(sess, client, runtimeOptions...)
	providerSwitcher := newReplProviderSwitcher(replProviderSwitcherOptions{
		CWD:                 cwd,
		Config:              cfg,
		Client:              &client,
		Session:             &sess,
		Runtime:             &rt,
		Mode:                &mode,
		AllowedTools:        allowedTools,
		Monitor:             &monitor,
		AskHandler:          askHandler,
		PermissionPrompter:  permissionPrompter,
		MCPManager:          mcpManager,
		PluginTools:         pluginTools,
		PluginToolProvider:  pluginToolProvider,
		HookConfigs:         hookConfigs,
		SessionRepository:   sessionRepo,
		SessionHandle:       &sessionHandle,
		TelemetryOptions:    mainTelemetry.Options,
		ReasoningEffort:     reasoningEffort,
		InitialLocalBaseURL: initialLocalBaseURL,
		InitialLocalModel:   initialLocalModel,
		TeamMonitorBroker:   teamMonitorBroker,
	})
	var chatManager *webChatManager
	switchProvider := func(req commandspkg.ProviderSwitchRequest) (commandspkg.ProviderSwitchResult, error) {
		result, err := providerSwitcher.Switch(req)
		if err != nil {
			return commandspkg.ProviderSwitchResult{}, err
		}
		if chatManager != nil {
			chatManager.RefreshProviderForChats(result)
		}
		return result, nil
	}

	commandRegistry := newRootCommandRegistry(rootCommandRegistryOptions{
		CWD:                cwd,
		Config:             cfg,
		Mode:               &mode,
		AllowedTools:       allowedTools,
		Session:            &sess,
		Handle:             &handle,
		SessionRepository:  sessionRepo,
		SessionHandle:      &sessionHandle,
		Runtime:            &rt,
		Client:             func() *api.Client { return client },
		ProcessMonitor:     processMonitor,
		Monitor:            &monitor,
		AskHandler:         askHandler,
		PermissionPrompter: permissionPrompter,
		MCPManager:         mcpManager,
		MCPConnectService:  mcpConnectService,
		PluginManager:      pluginManager,
		PluginTools:        pluginTools,
		PluginToolProvider: pluginToolProvider,
		HookConfigs:        hookConfigs,
		RefreshTelemetry: func(nextSession *session.Session, nextMonitor *logger.Logger, workspace string) []runtimepkg.Option {
			return refreshMainTelemetry(nextSession, nextMonitor)
		},
		ReasoningEffort:     reasoningEffort,
		InitialLocalBaseURL: initialLocalBaseURL,
		InitialLocalModel:   initialLocalModel,
		SwitchProvider:      switchProvider,
	})

	assistantTurnOptions := replAssistantTurnOptions{
		SystemPrompt: func() string {
			if cfg.FeatureConfig.SystemPrompt == nil {
				return ""
			}
			return *cfg.FeatureConfig.SystemPrompt
		},
		Model: func() string {
			return client.Model()
		},
		ActivateEmit: func(emit tui.BubbleREPLEmit) func() {
			currentEmitMu.Lock()
			currentEmit = emit
			currentEmitMu.Unlock()
			return func() {
				currentEmitMu.Lock()
				currentEmit = nil
				currentEmitMu.Unlock()
			}
		},
	}
	runAssistantTurn := func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		return runAssistantTurnFor(ctx, input, emit, rt, monitor, sess, assistantTurnOptions)
	}

	submit := newReplSubmitHandler(replSubmitOptions{
		CWD:                        cwd,
		Config:                     cfg,
		Mode:                       &mode,
		AllowedTools:               allowedTools,
		Store:                      store,
		Session:                    &sess,
		Handle:                     &handle,
		SessionRepository:          sessionRepo,
		SessionHandle:              &sessionHandle,
		Runtime:                    &rt,
		Client:                     func() *api.Client { return client },
		CommandRegistry:            commandRegistry,
		ProcessMonitor:             processMonitor,
		Monitor:                    &monitor,
		AskHandler:                 askHandler,
		PermissionPrompter:         permissionPrompter,
		MCPManager:                 mcpManager,
		PluginTools:                pluginTools,
		PluginToolProvider:         pluginToolProvider,
		HookConfigs:                hookConfigs,
		SupportsInteractivePrompts: supportsInteractivePrompts,
		ReasoningEffort:            reasoningEffort,
		RefreshTelemetry: func(nextSession *session.Session, nextMonitor *logger.Logger, workspace string) []runtimepkg.Option {
			return refreshMainTelemetry(nextSession, nextMonitor)
		},
		TeamMonitorBroker: teamMonitorBroker,
		RunAssistantTurn:  runAssistantTurn,
	})

	chatManager = newWebChatManager(webChatManagerOptions{
		BaseCWD:                    cwd,
		RootStore:                  store,
		RootSessionID:              func() string { return sess.SessionID },
		RuntimeStore:               webRuntimeStore,
		SessionResolver:            sessionResolver,
		FallbackRepository:         sessionRepo,
		Config:                     cfg,
		Mode:                       &mode,
		AllowedTools:               allowedTools,
		ProcessMonitor:             processMonitor,
		MainMonitor:                func() *logger.Logger { return monitor },
		MonitorAgent:               monitorAgent,
		ProviderUsage:              providerUsage,
		Client:                     func() *api.Client { return client },
		RootRuntime:                func() *runtimepkg.ConversationRuntime { return rt },
		MCPManager:                 mcpManager,
		PluginManager:              pluginManager,
		HookConfigs:                hookConfigs,
		RootPluginTools:            func() []runtimepkg.PluginTool { return pluginTools },
		RootPluginToolProvider:     pluginToolProvider,
		ReasoningEffort:            reasoningEffort,
		InitialLocalBaseURL:        initialLocalBaseURL,
		InitialLocalModel:          initialLocalModel,
		SwitchProvider:             switchProvider,
		TeamMonitorBroker:          teamMonitorBroker,
		AssistantTurnOptions:       assistantTurnOptions,
		SupportsInteractivePrompts: supportsInteractivePrompts,
	})
	defer chatManager.Close()
	submitChat := chatManager.Submit

	if webMode || interactiveTerminal {
		providerHealth, providerHealthErr := checkProviderHealth(context.Background(), client)
		if providerHealthErr != "" {
			monitor.Error("repl.provider_health_failed", fmt.Errorf("%s", providerHealthErr),
				"model", client.Model(),
				"provider", client.Provider().String(),
				"base_url", client.BaseURL(),
			)
		} else {
			monitor.Info("repl.provider_health_ok",
				"model", client.Model(),
				"provider", client.Provider().String(),
				"base_url", client.BaseURL(),
			)
		}
		uiConfig := tui.BubbleREPLConfig{
			Model:           client.Model(),
			Provider:        firstNonEmptyString(providerLabelFromFeature(cfg.FeatureConfig), client.Provider().String()),
			ProviderHealth:  providerHealth,
			ProviderError:   providerHealthErr,
			SessionID:       sess.SessionID,
			AutosavePath:    handle.Path,
			SessionBackend:  sessionHandle.Backend,
			SessionURI:      sessionURIForDisplay(sessionHandle, handle.Path),
			PermissionMode:  string(runtimePermissionMode(mode)),
			Theme:           theme,
			CWD:             cwd,
			BaseCommit:      baseCommit,
			ReasoningEffort: reasoningEffort,
			BroadCWDAllowed: allowBroadCwd,
			ContextUsed:     tuiContextWindow(rt, client.Model()).Used,
			ContextMax:      tuiContextWindow(rt, client.Model()).Max,
			WorkforceStatus: tuiWorkforceStatusProvider(cwd),
		}
		if webMode {
			err = runWebUI(context.Background(), replWebUIOptions{
				WebOptions:        webOptions,
				UIConfig:          uiConfig,
				RuntimeConfig:     cfg,
				SessionResolver:   sessionResolver,
				WebChatManager:    chatManager,
				RuntimeStore:      webRuntimeStore,
				MCPManager:        mcpManager,
				PluginManager:     pluginManager,
				GatewayRepository: webGatewayRepo,
				GatewayAuth:       webGatewayAuth,
				TailnetNode:       tailnetNode,
				TailnetListen:     tailnetListen,
				TailnetAdmin:      tailnetAdmin,
				Submit:            submit,
				SubmitChat:        submitChat,
				TeamMonitorBroker: teamMonitorBroker,
				AutoByTastetatus: func() runtimepkg.AutoByTastePublicStatus {
					if rt == nil {
						return runtimepkg.AutoByTastetate{}.PublicStatus()
					}
					return rt.AutoByTastetate().PublicStatus()
				},
				SetAutoByTaste: func(state runtimepkg.AutoByTastetate) {
					if rt != nil {
						rt.SetAutoByTastetate(state)
					}
				},
				ProviderChoices: func() []webui.ProviderChoice {
					return webProviderChoices(cfg, client, initialLocalBaseURL, initialLocalModel)
				},
				MonitorStore:  webMonitorStore,
				ProviderUsage: providerUsage,
				ProviderModels: func(ctx context.Context) ([]string, error) {
					if client == nil {
						return nil, fmt.Errorf("provider client is not configured")
					}
					return client.ProviderModels(ctx)
				},
				CodexOAuthLogin: codexOAuthLoginForWeb,
				SwitchProvider: func(req webui.ProviderSwitchRequest) (webui.ProviderSwitchResult, error) {
					result, err := switchProvider(commandspkg.ProviderSwitchRequest{
						ID:       req.ID,
						Model:    req.Model,
						BaseURL:  req.BaseURL,
						Endpoint: req.Endpoint,
					})
					if err != nil {
						return webui.ProviderSwitchResult{}, err
					}
					commandRegistry.SetModelProvider(client.Model(), firstNonEmptyString(providerLabelFromFeature(cfg.FeatureConfig), client.Provider().String()))
					commandRegistry.SetContextWindowTokens(contextWindowMaxForClient(client))
					return webui.ProviderSwitchResult{
						ID:                  result.ID,
						Label:               result.Label,
						Type:                result.Type,
						Provider:            result.Provider,
						Model:               result.Model,
						BaseURL:             result.BaseURL,
						OpenAIAPI:           result.OpenAIAPI,
						Auth:                result.Auth,
						Local:               result.Local,
						ConversationDisplay: result.ConversationDisplay,
						SettingsPath:        result.SettingsPath,
						ContextMax:          contextWindowMaxForClient(client),
					}, nil
				},
				SetPermissionMode: func(next config.PermissionMode) error {
					mode = next
					active := next
					cfg.FeatureConfig.PermissionMode = &active
					if rt != nil {
						rt.SetPermissionPolicy(replPermissionPolicy(mode, allowedTools, pluginTools))
					}
					chatManager.RefreshPermissionPolicy()
					commandRegistry.SetPermissionMode(runtimePermissionMode(mode))
					return nil
				},
				StartCloudflareTunnel: startCloudflareQuickTunnel,
			})
		} else {
			err = tui.RunBubbleREPL(context.Background(), uiConfig, submit)
		}
		if err != nil {
			if webMode {
				fmt.Fprintf(os.Stderr, "web ui error: %v\n", err)
			} else {
				fmt.Fprintf(os.Stderr, "tui error: %v\n", err)
			}
		}
	} else {
		printLegacyReplBanner(client.Model(), firstNonEmptyString(providerLabelFromFeature(cfg.FeatureConfig), client.Provider().String()), sess.SessionID, handle.Path, reasoningEffort, theme, baseCommit, allowBroadCwd)
		runLegacyReplLoop(context.Background(), submit)
	}
	if saveErr := saveManagedSessionWithRetention(store, sess, handle); saveErr != nil {
		monitor.Error("repl.session_save_failed", saveErr, "session_id", sess.SessionID, "path", handle.Path)
		fmt.Fprintf(os.Stderr, "error saving session: %v\n", saveErr)
	} else {
		monitor.Info("repl.session_saved", "session_id", sess.SessionID, "path", handle.Path)
	}
}
