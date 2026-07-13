// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	gatewaypkg "github.com/autobytaste-lab/tastecode-go/internal/gateway"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	"github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
	monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/runtimestore"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist/configured"
	tailnetpkg "github.com/autobytaste-lab/tastecode-go/internal/tailnet"
)

type replSessionSetup struct {
	Store      *session.SessionStore
	Resolver   *configured.Resolver
	Repository persist.Repository
	Session    *session.Session
	RepoHandle persist.SessionHandle
	Handle     session.SessionHandle
}

type replConfigClientSetup struct {
	CWD                 string
	Config              *config.RuntimeConfig
	Client              *api.Client
	Mode                config.PermissionMode
	Model               string
	InitialLocalBaseURL string
	InitialLocalModel   string
}

// newReplConfigClientSetup implements the new repl config client setup operation.
func newReplConfigClientSetup(model string, mode config.PermissionMode) (replConfigClientSetup, string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return replConfigClientSetup{}, "working directory error", err
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		return replConfigClientSetup{}, "config error", err
	}
	if cfg.FeatureConfig.PlanMode.Enabled {
		mode = config.PermissionReadOnly
	} else if cfg.FeatureConfig.PermissionMode != nil {
		mode = *cfg.FeatureConfig.PermissionMode
	}
	if model != "" {
		cfg.FeatureConfig.Model = &model
	}
	if cfg.FeatureConfig.Model != nil {
		model = *cfg.FeatureConfig.Model
	}
	initialLocalBaseURL := preferredLocalBaseURL(os.Getenv("OPENAI_BASE_URL"), stringPtrValue(cfg.FeatureConfig.BaseURL), "http://localhost:1234/v1")
	initialLocalModel := preferredLocalModel(model)
	client, err := api.NewClient(cfg)
	if err != nil {
		return replConfigClientSetup{}, "api client error", err
	}
	return replConfigClientSetup{
		CWD:                 cwd,
		Config:              cfg,
		Client:              client,
		Mode:                mode,
		Model:               model,
		InitialLocalBaseURL: initialLocalBaseURL,
		InitialLocalModel:   initialLocalModel,
	}, "", nil
}

// newReplSessionSetup implements the new repl session setup operation.
func newReplSessionSetup(ctx context.Context, cwd string, cfg *config.RuntimeConfig, client *api.Client) (replSessionSetup, string, error) {
	store, err := session.FromCwd(cwd)
	if err != nil {
		return replSessionSetup{}, "session store error", err
	}
	sessionResolver := configured.NewResolver(cfg.FeatureConfig.SessionPersistence, cwd)
	sessionRepo, err := sessionResolver.Repository(ctx, cwd)
	if err != nil {
		_ = sessionResolver.Close()
		return replSessionSetup{}, "session persistence error", err
	}
	createdSession, err := sessionRepo.Create(ctx, persist.CreateSessionRequest{
		WorkspaceRoot: cwd,
		Model:         client.Model(),
	})
	if err != nil {
		_ = sessionResolver.Close()
		return replSessionSetup{}, "session create error", err
	}
	sess := createdSession.Session
	if sess == nil {
		_ = sessionResolver.Close()
		return replSessionSetup{}, "session create error", fmt.Errorf("repository returned nil session")
	}
	sess.Model = client.Model()
	sessionHandle := createdSession.Handle
	return replSessionSetup{
		Store:      store,
		Resolver:   sessionResolver,
		Repository: sessionRepo,
		Session:    sess,
		RepoHandle: sessionHandle,
		Handle:     legacySessionHandleFromPersist(sessionHandle),
	}, "", nil
}

// startReplSessionLogger implements the start repl session logger operation.
func startReplSessionLogger(cwd string, client *api.Client, sess *session.Session, sessionHandle persist.SessionHandle, handle session.SessionHandle) (*logger.Logger, *logger.Logger, func()) {
	processMonitor := logger.Default()
	monitor := processMonitor
	if sessionMonitor, logErr := processMonitor.ForSession(sess.SessionID); logErr != nil {
		processMonitor.Error("repl.session_logger_failed", logErr, "session_id", sess.SessionID)
	} else {
		monitor = sessionMonitor
	}
	monitor.Info("repl.session_started",
		"session_id", sess.SessionID,
		"model", client.Model(),
		"provider", client.Provider().String(),
		"cwd", cwd,
		"session_backend", sessionHandle.Backend,
		"session_uri", sessionURIForDisplay(sessionHandle, handle.Path),
		"autosave_path", handle.Path,
		"log_path", monitor.Path(),
	)
	cleanup := func() {
		if monitor != nil && monitor != processMonitor {
			_ = monitor.Close()
		}
	}
	return processMonitor, monitor, cleanup
}

// startReplMonitorAgent implements the start repl monitor agent operation.
func startReplMonitorAgent(cfg *config.RuntimeConfig, cwd string, client *api.Client, monitor *logger.Logger, sess *session.Session) (*monitorpkg.Agent, func()) {
	if cfg == nil || client == nil || monitor == nil || sess == nil {
		return nil, func() {}
	}
	agentCfg, ok := monitorAgentConfigFromFeature(cfg.FeatureConfig, cwd, client.Provider().String(), client.Model())
	if !ok {
		return nil, func() {}
	}
	agentCfg.SnapshotProvider = func(snapshot monitorpkg.RuntimeSnapshotPayload) monitorpkg.RuntimeSnapshotPayload {
		counters := runtimepkg.RuntimeMonitorCounters()
		snapshot.ActiveTurns = counters.ActiveTurns
		snapshot.ActiveTools = counters.ActiveTools
		if counters.ActiveTurns > 0 {
			snapshot.ActiveSessions = 1
		}
		return snapshot
	}
	monitorAgent := monitorpkg.NewAgent(agentCfg)
	monitorCtx, monitorCancel := context.WithCancel(context.Background())
	go monitorAgent.Run(monitorCtx)
	monitor.Info("monitor.agent_started", "session_id", sess.SessionID, "runtime_id", agentCfg.RuntimeID, "coordinator_url", agentCfg.CoordinatorURL)
	return monitorAgent, monitorCancel
}

// startReplTailnet implements the start repl tailnet operation.
func startReplTailnet(cfg *config.RuntimeConfig, cwd string, monitor *logger.Logger) (*tailnetpkg.RuntimeNode, func(context.Context) (net.Listener, error), tailnetpkg.AdminReader, func()) {
	cleanup := func() {}
	var tailnetNode *tailnetpkg.RuntimeNode
	var tailnetListen func(context.Context) (net.Listener, error)
	if cfg != nil {
		if tailnetCfg, ok := tailnetRuntimeConfigFromFeature(cfg.FeatureConfig.Tailscale, cwd); ok {
			tailnetNode = tailnetpkg.NewRuntimeNode(tailnetCfg)
			if tailnetCfg.ServeRuntimeAPI {
				tailnetListen = func(ctx context.Context) (net.Listener, error) {
					return tailnetNode.ListenHTTP(ctx)
				}
			}
			tailnetCtx, tailnetCancel := context.WithCancel(context.Background())
			cleanup = func() {
				tailnetCancel()
				if err := tailnetNode.Close(); err != nil && monitor != nil {
					monitor.Error("tailnet.close_failed", err)
				}
			}
			go func() {
				if err := tailnetNode.Start(tailnetCtx); err != nil {
					if monitor != nil {
						monitor.Error("tailnet.start_failed", err, "hostname", tailnetCfg.Hostname)
					}
					return
				}
				if monitor != nil {
					monitor.Info("tailnet.started", "hostname", tailnetCfg.Hostname, "state_dir", tailnetCfg.StateDir)
				}
			}()
		}
	}
	return tailnetNode, tailnetListen, newReplTailnetAdmin(cfg, monitor), cleanup
}

// newReplTailnetAdmin implements the new repl tailnet admin operation.
func newReplTailnetAdmin(cfg *config.RuntimeConfig, monitor *logger.Logger) tailnetpkg.AdminReader {
	if cfg == nil {
		return nil
	}
	adminCfg, ok := tailnetAdminConfigFromFeature(cfg.FeatureConfig.Tailscale)
	if !ok {
		return nil
	}
	adminCfg.AuditSink = func(_ context.Context, event tailnetpkg.AdminAuditEvent) {
		if monitor == nil {
			return
		}
		monitor.Info("tailnet.admin_mutation",
			"action", event.Action,
			"target_id", event.TargetID,
			"metadata", event.Metadata,
		)
	}
	adminClient, err := tailnetpkg.NewAdminClient(adminCfg)
	if err != nil {
		if monitor != nil {
			monitor.Error("tailnet.admin_client_unavailable", err)
		}
		return nil
	}
	return tailnetpkg.NewCachingAdminReader(adminClient, tailnetpkg.DefaultAdminCacheTTL)
}

type replWebResources struct {
	RuntimeStore      *runtimestore.Store
	GatewayRepository *gatewaypkg.SQLiteRepository
	GatewayAuth       *gatewaypkg.AuthService
}

// openReplWebResources implements the open repl web resources operation.
func openReplWebResources(ctx context.Context, cwd string, webMode bool, monitor *logger.Logger) (replWebResources, func()) {
	if !webMode {
		return replWebResources{}, func() {}
	}
	var resources replWebResources
	cleanup := func() {
		if resources.GatewayRepository != nil {
			_ = resources.GatewayRepository.Close()
		}
		if resources.RuntimeStore != nil {
			_ = resources.RuntimeStore.Close()
		}
	}
	if runtimeStore, runtimeStoreErr := runtimestore.Open(runtimestore.DefaultPath(cwd)); runtimeStoreErr != nil {
		if monitor != nil {
			monitor.Error("webui.runtime_sqlite_open_failed", runtimeStoreErr, "cwd", cwd)
		}
	} else {
		resources.RuntimeStore = runtimeStore
	}
	if gatewayRepo, gatewayRepoErr := gatewaypkg.OpenSQLiteRepository(filepath.Join(cwd, ".tastecode", "gateway.sqlite")); gatewayRepoErr != nil {
		if monitor != nil {
			monitor.Error("webui.gateway_sqlite_open_failed", gatewayRepoErr, "cwd", cwd)
		}
	} else {
		resources.GatewayRepository = gatewayRepo
		resources.GatewayAuth = gatewaypkg.NewAuthService(resources.GatewayRepository, time.Now)
		if _, bootstrapErr := resources.GatewayAuth.BootstrapOwner(ctx); bootstrapErr != nil && monitor != nil {
			monitor.Error("webui.gateway_auth_bootstrap_failed", bootstrapErr, "cwd", cwd)
		}
	}
	return resources, cleanup
}

type replRuntimeIntegrations struct {
	MCPManager         *mcppkg.McpServerManager
	PluginManager      *pluginpkg.PluginManager
	PluginTools        []runtimepkg.PluginTool
	PluginToolProvider func() []runtimepkg.PluginTool
	MCPConnectService  *mcpconnect.Service
	HookConfigs        []runtimepkg.HookConfig
}

func importPluginMCPDescriptors(registry *mcpconnect.Registry, manager *pluginpkg.PluginManager, monitor *logger.Logger, sess *session.Session) []mcpconnect.ClientEntry {
	if registry == nil || manager == nil {
		return nil
	}
	pluginImports := manager.MCPDescriptorImports()
	imports := make([]mcpconnect.PluginMCPImport, 0, len(pluginImports))
	for _, in := range pluginImports {
		imports = append(imports, mcpconnect.PluginMCPImport{
			PluginID:     in.PluginID,
			PluginName:   in.PluginName,
			DeclaredName: in.DeclaredName,
			ModuleRoot:   in.ModuleRoot,
			SourceURL:    in.SourceURL,
			ServerConfig: in.ServerConfig,
			AuthStatus:   in.AuthStatus,
			Active:       in.Active,
		})
	}
	entries, err := mcpconnect.ImportPluginMCPServers(registry, imports)
	if err != nil {
		if monitor != nil && sess != nil {
			monitor.Error("mcpconnect.plugin_import_failed", err, "session_id", sess.SessionID)
		}
		return nil
	}
	return entries
}

// startReplRuntimeIntegrations implements the start repl runtime integrations operation.
func startReplRuntimeIntegrations(cwd string, cfg *config.RuntimeConfig, monitor *logger.Logger, sess *session.Session) (replRuntimeIntegrations, func()) {
	var integrations replRuntimeIntegrations
	var cleanups []func()
	configHome := findConfigDir()
	registryPath := filepath.Join(configHome, "mcp-connect-clients.json")
	mcpConnectRegistry := mcpconnect.NewRegistry(registryPath)
	pluginManager, pluginFailures := pluginManagerFromConfig(cfg.FeatureConfig.Plugins, configHome, cwd)
	if pluginManager != nil {
		pluginManager.SetMCPConnectRegistry(mcpConnectRegistry)
	}
	integrations.PluginManager = pluginManager
	mcpConnectEntries := importPluginMCPDescriptors(mcpConnectRegistry, pluginManager, monitor, sess)
	mcpConfigs, unsupportedMCP := mcpServerConfigsFromRuntimeConfig(cfg.FeatureConfig.Mcp, mcpConnectEntries, cfg.FeatureConfig.MCPProviders)
	integrations.MCPManager = mcpServerManagerFromConfigs(mcpConfigs, unsupportedMCP, configHome)
	if integrations.MCPManager != nil {
		cleanups = append(cleanups, func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), defaultMCPShutdownTimeout)
			defer cancel()
			if err := integrations.MCPManager.Shutdown(shutdownCtx); err != nil && monitor != nil && sess != nil {
				monitor.Error("mcp.shutdown_failed", err, "session_id", sess.SessionID)
			}
		})
		if monitor != nil && sess != nil {
			monitor.Info("mcp.configured", "session_id", sess.SessionID, "servers", strings.Join(integrations.MCPManager.ServerNames(), ","))
		}
	}
	configuredLspLanguages := configuredLspLanguageSet(cfg.FeatureConfig.Lsp)
	lspServers := registerLspServersFromConfig(cfg.FeatureConfig.Lsp, cwd)
	lspServers = append(lspServers, registerDefaultLspServers(cwd, configuredLspLanguages, exec.LookPath)...)
	if len(lspServers) > 0 {
		cleanups = append(cleanups, runtimepkg.CloseLiveLSPClients)
		if monitor != nil && sess != nil {
			monitor.Info("lsp.configured", "session_id", sess.SessionID, "servers", strings.Join(lspServers, ","))
		}
	}
	integrations.MCPConnectService = mcpconnect.NewService(mcpconnect.ServiceConfig{
		SettingsPath: filepath.Join(configHome, "settings.json"),
		RegistryPath: registryPath,
		Registry:     mcpConnectRegistry,
		Tester:       mcpconnect.NewManagerTester(integrations.MCPManager),
	})
	if pluginManager != nil {
		cleanups = append(cleanups, func() {
			if err := pluginManager.Cleanup(); err != nil && monitor != nil && sess != nil {
				monitor.Error("plugins.cleanup_failed", err, "session_id", sess.SessionID)
			}
		})
		for _, failure := range pluginFailures {
			if monitor != nil && sess != nil {
				monitor.Error("plugins.discovery_failed", failure.Err, "session_id", sess.SessionID, "plugin_root", failure.PluginRoot, "kind", failure.Kind.String())
			}
		}
		if err := initializeRegisteredPlugins(pluginManager); err != nil {
			if monitor != nil && sess != nil {
				monitor.Error("plugins.initialize_failed", err, "session_id", sess.SessionID)
			}
		}
		if monitor != nil && sess != nil {
			monitor.Info("plugins.configured", "session_id", sess.SessionID, "plugins", len(pluginManager.Summaries()), "enabled_tools", len(pluginManager.EnabledTools()))
		}
	}
	integrations.PluginTools = runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(pluginManager), cwd)
	integrations.PluginToolProvider = func() []runtimepkg.PluginTool {
		return runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(pluginManager), cwd)
	}
	integrations.HookConfigs = hookConfigsFromFeatureConfig(cfg.FeatureConfig.Hooks, pluginManager)
	cleanup := func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			if cleanups[i] != nil {
				cleanups[i]()
			}
		}
	}
	return integrations, cleanup
}
