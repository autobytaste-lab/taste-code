// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package webui exposes the TasteCode interactive runtime through HTTP APIs for external clients.
package webui

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	gatewaypkg "github.com/autobytaste-lab/tastecode-go/internal/gateway"
	"github.com/autobytaste-lab/tastecode-go/internal/license"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/runtimestore"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	tailnetpkg "github.com/autobytaste-lab/tastecode-go/internal/tailnet"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/turnstream"
)

const DefaultAddr = config.DefaultWebUIHost + ":8765"
const DefaultGRPCAddr = config.DefaultWebUIHost + ":8766"
const DefaultPublicBaseURL = "https://code.autobytaste.uk"
const maxTerminalBacklogBytes = 256 * 1024
const pairedRuntimeTokenTTL = 30 * 24 * time.Hour

var turnStreamHeartbeatInterval = 10 * time.Second
var turnStreamFlushInterval = 50 * time.Millisecond
var turnStreamReplayRetention = 2 * time.Minute
var workforcePubSubInterval = 2 * time.Second

var webUITeamListWorkforce = func(ctx context.Context, workspaceRoot string) (*tui.BubbleREPLWorkforceEvent, error) {
	executor := runtimepkg.NewToolExecutor(workspaceRoot)
	raw, err := executor.Execute(ctx, "team_list", `{}`)
	if err != nil {
		return nil, err
	}
	event, ok := tui.WorkforceEventFromToolResult("team_list", raw)
	if !ok || event == nil {
		return nil, nil
	}
	return event, nil
}

// ChatSubmit runs one turn against a chat-scoped runtime.
type ChatSubmit func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, attachments []ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error)

// ChatModelRoute identifies the provider/model route locked to a web chat.
type ChatModelRoute struct {
	ProviderID     string `json:"providerId,omitempty"`
	ProviderLabel  string `json:"providerLabel,omitempty"`
	Model          string `json:"model,omitempty"`
	BaseURL        string `json:"baseUrl,omitempty"`
	ModelProfileID string `json:"modelProfileId,omitempty"`
}

// Config contains the runtime bridge and static session metadata exposed by the runtime API.
type Config struct {
	Submit                  tui.BubbleREPLSubmit
	SubmitChat              ChatSubmit
	Model                   string
	Provider                string
	ProviderHealth          string
	ProviderError           string
	SessionID               string
	AutosavePath            string
	SessionBackend          string
	SessionURI              string
	SessionRepository       func(context.Context, string) (persist.Repository, error)
	PermissionMode          string
	Theme                   string
	CWD                     string
	BaseCommit              string
	ReasoningEffort         string
	BroadCWDAllowed         bool
	ContextUsed             uint32
	ContextMax              uint32
	WorkforceStatus         func() *tui.BubbleREPLWorkforceEvent
	WorkforceTeamCompleted  func(workspaceRoot string, team tui.BubbleREPLTeamStatus)
	TeamMonitorBroker       *runtimepkg.TeamMonitorBroker
	AutoByTastetatus        func() runtimepkg.AutoByTastePublicStatus
	SetAutoByTaste          func(runtimepkg.AutoByTastetate)
	AutoByTastetatusForChat func(chatID string, workspaceRoot string) runtimepkg.AutoByTastePublicStatus
	SetAutoByTasteForChat   func(chatID string, workspaceRoot string, state runtimepkg.AutoByTastetate)
	Addr                    string
	GRPCAddr                string
	Stdout                  io.Writer
	OpenURL                 func(string) error
	Settings                config.WebUIConfig
	PluginConfig            config.RuntimePluginConfig
	ConfigHome              string
	LogPaths                []string
	SetPermissionMode       func(config.PermissionMode) error
	TodoStorePath           func(chatID string, workspaceRoot string) (string, error)
	LogSessionForChat       func(chatID string, workspaceRoot string) (string, error)
	RuntimeStore            *runtimestore.Store
	MCPManager              *mcppkg.McpServerManager
	PluginManager           *pluginpkg.PluginManager
	FlutterWebBuildDir      string
	ProviderChoices         func() []ProviderChoice
	ProviderUsage           func() []ProviderUsageSummary
	ProviderModels          func(context.Context) ([]string, error)
	SwitchProvider          func(ProviderSwitchRequest) (ProviderSwitchResult, error)
	CodexOAuthLogin         func(context.Context) (ProviderAuthResult, error)
	PublicBaseURL           string
	StartPublicTunnel       func(localURL string) (string, func(), error)
	RequirePairingAuth      bool
	RuntimePprofToken       string
	RuntimeConfig           config.RuntimeConfig
	GatewayRepository       gatewaypkg.Repository
	GatewayAuth             *gatewaypkg.AuthService
	// GoogleTokenVerifier, when non-nil, enables Google OAuth login by verifying
	// the id_token/access_token posted to /api/auth/google/exchange. When nil,
	// the endpoint is hidden (404) unless TASTECODE_GOOGLE_AUTH=1 supplies the
	// audience via env. Mirrors gateway.ServerConfig.GoogleTokenVerifier.
	GoogleTokenVerifier gatewaypkg.GoogleTokenVerifier
	// LicenseManager, when non-nil, enables license enforcement. The webui
	// package does not construct it; tastecodeapp owns the lifetime and passes
	// the constructed *license.Manager in here. When nil, licensing is treated
	// as disabled (all routes allowed, gate is a no-op).
	LicenseManager       *license.Manager
	TailnetStatus        func() tailnetpkg.Status
	TailnetListen        func(context.Context) (net.Listener, error)
	TailnetAdmin         tailnetpkg.AdminReader
	TailnetPolicyTags    []string
	TailnetPolicyPreview tailnetpkg.PolicyPreviewOptions
}

// Serve starts the runtime API HTTP server and blocks until the context is cancelled
// or the HTTP server exits.
func Serve(ctx context.Context, cfg Config) error {
	if cfg.Submit == nil {
		return fmt.Errorf("runtime API requires submit handler")
	}
	addr := strings.TrimSpace(cfg.Addr)
	if addr == "" {
		addr = DefaultAddr
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()

	// Check admin password strength at startup
	MustCheckAdminPassword()
	localURL := DisplayURL(listener.Addr().String())
	if cfg.StartPublicTunnel != nil && strings.TrimSpace(cfg.PublicBaseURL) == "" {
		publicURL, cleanup, tunnelErr := cfg.StartPublicTunnel(localURL)
		if tunnelErr != nil {
			return tunnelErr
		}
		cfg.PublicBaseURL = strings.TrimRight(strings.TrimSpace(publicURL), "/")
		if cleanup != nil {
			defer cleanup()
		}
	}

	settings := normalizeWebUISettings(cfg.Settings)
	var runtimeStoreToClose *runtimestore.Store
	if cfg.RuntimeStore == nil && strings.TrimSpace(cfg.CWD) != "" {
		store, storeErr := runtimestore.Open(runtimestore.DefaultPath(cfg.CWD))
		if storeErr != nil {
			logger.Default().Error("webui.runtime_sqlite_open_failed", storeErr, "cwd", cfg.CWD)
		} else {
			cfg.RuntimeStore = store
			runtimeStoreToClose = store
		}
	}
	if runtimeStoreToClose != nil {
		defer runtimeStoreToClose.Close()
	}
	server := &http.Server{
		Handler:           NewHandler(cfg),
		ReadHeaderTimeout: time.Duration(settings.ReadHeaderTimeoutMS) * time.Millisecond,
	}
	url := localURL
	out := cfg.Stdout
	if out == nil {
		out = io.Discard
	}
	writeOut := func(format string, args ...any) {
		fmt.Fprintf(out, format, args...)
	}
	healthURL := strings.TrimRight(url, "/") + "/api/health"
	writeOut("TasteCode runtime API\n  Base URL %s\n  Health %s\n  Session %s\n", url, healthURL, cfg.SessionID)
	if cfg.OpenURL != nil {
		if err := cfg.OpenURL(healthURL); err != nil {
			writeOut("  Browser open failed: %v\n", err)
		}
	}

	done := make(chan error, 1)
	go func() {
		done <- server.Serve(listener)
	}()
	grpcShutdown := startGRPCRuntimeAPIServer(ctx, cfg, writeOut)
	tailnetShutdown := startTailnetRuntimeAPIServer(ctx, cfg, settings, out)

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if tailnetShutdown != nil {
			_ = tailnetShutdown(shutdownCtx)
		}
		if grpcShutdown != nil {
			_ = grpcShutdown(shutdownCtx)
		}
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return nil
	case err := <-done:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}

// startTailnetRuntimeAPIServer implements the start tailnet runtime api server operation.
func startTailnetRuntimeAPIServer(ctx context.Context, cfg Config, settings config.WebUIConfig, out io.Writer) func(context.Context) error {
	if cfg.TailnetListen == nil {
		return nil
	}
	var mu sync.Mutex
	var srv *http.Server
	var listener net.Listener
	go func() {
		ln, err := cfg.TailnetListen(ctx)
		if err != nil {
			if ctx.Err() == nil {
				logger.Default().Error("tailnet.runtime_api_listen_failed", err)
				if out != nil {
					fmt.Fprintf(out, "  Tailnet runtime API unavailable: %v\n", err)
				}
			}
			return
		}
		if ctx.Err() != nil {
			_ = ln.Close()
			return
		}
		tailnetCfg := cfg
		tailnetCfg.RequirePairingAuth = true
		server := &http.Server{
			Handler:           NewHandler(tailnetCfg),
			ReadHeaderTimeout: time.Duration(settings.ReadHeaderTimeoutMS) * time.Millisecond,
		}
		mu.Lock()
		listener = ln
		srv = server
		mu.Unlock()
		if out != nil && cfg.TailnetStatus != nil {
			if status := cfg.TailnetStatus(); strings.TrimSpace(status.RemoteURL) != "" {
				fmt.Fprintf(out, "  Tailnet URL %s\n", status.RemoteURL)
			}
		}
		if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
			logger.Default().Error("tailnet.runtime_api_server_failed", err)
		}
	}()
	return func(shutdownCtx context.Context) error {
		mu.Lock()
		localServer := srv
		localListener := listener
		mu.Unlock()
		var err error
		if localServer != nil {
			err = localServer.Shutdown(shutdownCtx)
		} else if localListener != nil {
			err = localListener.Close()
		}
		return err
	}
}

// DisplayURL converts a listener address into the URL users should open.
func normalizeWebUISettings(settings config.WebUIConfig) config.WebUIConfig {
	defaults := config.DefaultWebUIConfig()
	if strings.TrimSpace(settings.Host) == "" {
		settings.Host = defaults.Host
	}
	if settings.Port <= 0 {
		settings.Port = defaults.Port
	}
	if settings.ReadHeaderTimeoutMS <= 0 {
		settings.ReadHeaderTimeoutMS = defaults.ReadHeaderTimeoutMS
	}
	if settings.FileTreeDefaultDepth <= 0 {
		settings.FileTreeDefaultDepth = defaults.FileTreeDefaultDepth
	}
	if settings.FileTreeMaxDepth <= 0 {
		settings.FileTreeMaxDepth = defaults.FileTreeMaxDepth
	}
	if settings.FileTreeMaxDepth < settings.FileTreeDefaultDepth {
		settings.FileTreeMaxDepth = settings.FileTreeDefaultDepth
	}
	if settings.ChatHistoryLimit <= 0 {
		settings.ChatHistoryLimit = defaults.ChatHistoryLimit
	}
	return settings
}

// DisplayURL implements the display url operation.
func DisplayURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
			return addr
		}
		return "http://" + addr
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// NewHandler returns an HTTP handler for the runtime API.
func NewHandler(cfg Config) http.Handler {
	cfg.Settings = normalizeWebUISettings(cfg.Settings)
	server := newServer(cfg)
	server.createTerminalLocked("Terminal 1", cfg.CWD)
	server.startEnabledBundledServices(context.Background())

	// Build middleware chain from outer to inner:
	// 1. Security headers (outermost - applied to all requests)
	// 2. HTTPS redirect (if configured)
	// 3. CORS (applied to /api/ paths)
	// 4. Client signature (validates Flutter client identity; blocks non-Flutter when enforced)
	// 5. Pairing auth (applied to /api/ paths requiring auth)
	// 6. License gate (blocks premium routes when unlicensed; no-op if disabled)
	// 7. Request body size limit
	handler := server.withLicenseGate(server.routes())
	handler = server.withClientSignature(handler)
	handler = server.withPairingAuth(handler)
	handler = withRuntimeAPICORS(handler)
	handler = withSecurityHeaders(defaultSecurityConfigFromEnv())(handler)
	handler = withRequestBodyLimit(0)(handler)
	return handler
}

// newServer implements the new server operation.
func newServer(cfg Config) *Server {
	server := &Server{
		cfg:              cfg,
		asks:             make(map[string]pendingAsk),
		activeTurns:      make(map[string]activeTurn),
		terminals:        make(map[string]*terminalSession),
		pairedTokens:     loadPairedTokens(cfg.ConfigHome, time.Now()),
		pluginMCPSecrets: loadPluginMCPSecrets(cfg.ConfigHome),
		runtimeStore:     cfg.RuntimeStore,
		pushRelay:        noopPushRelay{},
		pushStatus:       pushStatus{Enabled: true},
		bundledServices:  newBundledServiceManager(),
		audioInference:   NewAudioInferenceManager(resolveAudioInferenceConfig(cfg.CWD)),
		chatSummaryCache: make(map[chatSummaryCacheKey]cachedChatSummary),
	}
	server.workforceHub = newWorkforcePubSub(server.currentWorkforceForWorkspace, cfg.WorkforceTeamCompleted)
	server.bridgeTeamMonitorToWorkforceHub()
	server.AutoByTasteHub = newAutoByTastePubSub()
	// Initialize auth security
	authCfg := AuthSecurityConfigFromEnv()
	server.authSecurity = newAuthSecurity(authCfg)

	server.rotatePairingLocked(time.Now())

	// Initialize rate limiter for /api/turn
	unauthMax, unauthRefill, authMax, authRefill := rateLimitsFromEnv()
	server.turnRateLimiter = newRateLimiterMap(unauthMax, unauthRefill, authMax, authRefill)
	return server
}

func (s *Server) bridgeTeamMonitorToWorkforceHub() {
	if s == nil || s.cfg.TeamMonitorBroker == nil || s.workforceHub == nil {
		return
	}
	events, _ := s.cfg.TeamMonitorBroker.SubscribeAll()
	go func() {
		for event := range events {
			workspaceRoot := ""
			if event.Payload != nil {
				workspaceRoot, _ = event.Payload["workspace_root"].(string)
				if strings.TrimSpace(workspaceRoot) == "" {
					workspaceRoot, _ = event.Payload["workspace_dir"].(string)
				}
			}
			if strings.TrimSpace(workspaceRoot) == "" {
				workspaceRoot = s.cfg.CWD
			}
			if strings.TrimSpace(workspaceRoot) != "" {
				s.workforceHub.Notify(workspaceRoot)
			}
		}
	}()
}

type Server struct {
	turnStreamStoreForTest *turnstream.Store
	cfg                    Config
	turnMu                 sync.Mutex
	askMu                  sync.Mutex
	nextAskID              uint64
	asks                   map[string]pendingAsk

	turnCancelMu sync.Mutex
	nextTurnID   uint64
	activeTurns  map[string]activeTurn

	terminalMu     sync.Mutex
	nextTerminalID uint64
	terminals      map[string]*terminalSession

	pairingMu      sync.Mutex
	pairingCode    string
	pairingToken   string
	pairingExpires time.Time
	pairedTokens   map[string]time.Time

	pluginMCPMu      sync.RWMutex
	pluginMCPSecrets map[string]string

	pushMu          sync.Mutex
	pushRelay       pushRelay
	pushStatus      pushStatus
	pushDeviceToken string

	runtimeStore  *runtimestore.Store
	uiErrorMu     sync.Mutex
	nextUIErrorID uint64
	uiErrors      []uiErrorDTO

	workforceHub   *workforcePubSub
	AutoByTasteHub *AutoByTastePubSub

	turnRateLimiter *rateLimiterMap
	authSecurity    *authSecurity
	bundledServices *bundledServiceManager
	audioInference  *AudioInferenceManager

	chatSummaryMu    sync.Mutex
	chatSummaryCache map[chatSummaryCacheKey]cachedChatSummary
}

type pendingAsk struct {
	Reply chan<- string
}

type activeTurn struct {
	ID        uint64
	Cancel    context.CancelCauseFunc
	Hub       *turnEventHub
	ChatID    string
	CWD       string
	StartedAt time.Time
	Projector *activeTurnDisplayProjectionCache
}
