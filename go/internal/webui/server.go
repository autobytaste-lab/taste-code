// Package webui exposes the TasteCode interactive runtime through HTTP APIs for external clients.
package webui

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	httppprof "net/http/pprof"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	apipkg "github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	gatewaypkg "github.com/autobytaste-lab/tastecode-go/internal/gateway"
	gitpkg "github.com/autobytaste-lab/tastecode-go/internal/git"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	"github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
	mcpproviderpkg "github.com/autobytaste-lab/tastecode-go/internal/mcpprovider"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	pluginmcppkg "github.com/autobytaste-lab/tastecode-go/internal/pluginmcp"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist/configured"
	jsonlsession "github.com/autobytaste-lab/tastecode-go/internal/session/persist/jsonl"
	sqlitesession "github.com/autobytaste-lab/tastecode-go/internal/session/persist/sqlite"
	tailnetpkg "github.com/autobytaste-lab/tastecode-go/internal/tailnet"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
	ptypkg "github.com/creack/pty"
	"github.com/gorilla/websocket"
)

const DefaultAddr = config.DefaultWebUIHost + ":8765"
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

var terminalWSUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

// ChatSubmit runs one turn against a chat-scoped runtime.
type ChatSubmit func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error)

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
	SuperpowerStatus        func() runtimepkg.SuperpowerPublicStatus
	SetSuperpower           func(runtimepkg.SuperpowerState)
	SuperpowerStatusForChat func(chatID string, workspaceRoot string) runtimepkg.SuperpowerPublicStatus
	SetSuperpowerForChat    func(chatID string, workspaceRoot string, state runtimepkg.SuperpowerState)
	Addr                    string
	Stdout                  io.Writer
	OpenURL                 func(string) error
	Settings                config.WebUIConfig
	PluginConfig            config.RuntimePluginConfig
	ConfigHome              string
	LogPaths                []string
	SetPermissionMode       func(config.PermissionMode) error
	TodoStorePath           func(chatID string, workspaceRoot string) (string, error)
	LogSessionForChat       func(chatID string, workspaceRoot string) (string, error)
	RuntimeStore            *runtimepkg.RuntimeSQLiteStore
	MCPManager              *mcppkg.McpServerManager
	ProviderChoices         func() []ProviderChoice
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
	TailnetStatus           func() tailnetpkg.Status
	TailnetListen           func(context.Context) (net.Listener, error)
	TailnetAdmin            tailnetpkg.AdminReader
	TailnetPolicyTags       []string
	TailnetPolicyPreview    tailnetpkg.PolicyPreviewOptions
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
	var runtimeStoreToClose *runtimepkg.RuntimeSQLiteStore
	if cfg.RuntimeStore == nil && strings.TrimSpace(cfg.CWD) != "" {
		store, storeErr := runtimepkg.OpenRuntimeSQLiteStore(runtimepkg.DefaultRuntimeSQLitePath(cfg.CWD))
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
	healthURL := strings.TrimRight(url, "/") + "/api/health"
	fmt.Fprintf(out, "TasteCode runtime API\n  Base URL %s\n  Health %s\n  Session %s\n", url, healthURL, cfg.SessionID)
	if cfg.OpenURL != nil {
		if err := cfg.OpenURL(healthURL); err != nil {
			fmt.Fprintf(out, "  Browser open failed: %v\n", err)
		}
	}

	done := make(chan error, 1)
	go func() {
		done <- server.Serve(listener)
	}()
	tailnetShutdown := startTailnetRuntimeAPIServer(ctx, cfg, settings, out)

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if tailnetShutdown != nil {
			_ = tailnetShutdown(shutdownCtx)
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
	server := &Server{
		cfg:              cfg,
		asks:             make(map[string]pendingAsk),
		activeTurns:      make(map[string]activeTurn),
		terminals:        make(map[string]*terminalSession),
		pairedTokens:     make(map[string]time.Time),
		pluginMCPSecrets: loadPluginMCPSecrets(cfg.ConfigHome),
		runtimeStore:     cfg.RuntimeStore,
		pushRelay:        noopPushRelay{},
		pushStatus:       pushStatus{Enabled: true},
	}
	server.workforceHub = newWorkforcePubSub(server.currentWorkforceForWorkspace)
	server.superpowerHub = newSuperpowerPubSub()
	server.rotatePairingLocked(time.Now())
	server.createTerminalLocked("Terminal 1", cfg.CWD)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", server.handleHealth)
	mux.HandleFunc("/api/auth/providers", server.handleAuthProviders)
	mux.HandleFunc("/api/auth/me", server.handleAuthMe)
	mux.HandleFunc("/api/auth/logout", server.handleAuthLogout)
	mux.HandleFunc("/api/auth/tailscale/login", server.handleTailscaleLogin)
	mux.HandleFunc("/api/auth/clerk/exchange", server.handleClerkExchange)
	mux.HandleFunc("/api/auth/dev/login", server.handleDevLogin)
	mux.HandleFunc("/callback", server.handleMcpOAuthCallback)
	mux.HandleFunc("/api/gateway/status", server.handleGatewayStatus)
	mux.HandleFunc("/api/gateway/projects/", server.handleGatewayProjectAction)
	mux.HandleFunc("/api/session", server.handleSession)
	mux.HandleFunc("/api/pairing", server.handlePairing)
	mux.HandleFunc("/api/pairing/verify", server.handlePairingVerify)
	mux.HandleFunc("/api/mobile/push/register", server.handlePushRegister)
	mux.HandleFunc("/api/mobile/push/status", server.handlePushStatus)
	mux.HandleFunc("/api/settings", server.handleSettings)
	mux.HandleFunc("/api/settings/validate", server.handleSettingsValidate)
	mux.HandleFunc("/api/settings/reset", server.handleSettingsReset)
	mux.HandleFunc("/api/session-persistence", server.handleSessionPersistence)
	mux.HandleFunc("/api/tailscale/status", server.handleTailnetStatus)
	mux.HandleFunc("/api/tailscale/devices", server.handleTailnetDevices)
	mux.HandleFunc("/api/tailscale/devices/", server.handleTailnetDevice)
	mux.HandleFunc("/api/tailscale/users", server.handleTailnetUsers)
	mux.HandleFunc("/api/tailscale/users/", server.handleTailnetUser)
	mux.HandleFunc("/api/tailscale/keys", server.handleTailnetKeys)
	mux.HandleFunc("/api/tailscale/keys/", server.handleTailnetKey)
	mux.HandleFunc("/api/tailscale/policy", server.handleTailnetPolicy)
	mux.HandleFunc("/api/tailscale/policy/preview", server.handleTailnetPolicyPreview)
	mux.HandleFunc("/api/tailscale/settings", server.handleTailnetSettings)
	mux.HandleFunc("/api/workspaces", server.handleWorkspaces)
	mux.HandleFunc("/api/providers/model-profiles", server.handleProviderModelProfiles)
	mux.HandleFunc("/api/providers/model-profiles/", server.handleProviderModelProfile)
	mux.HandleFunc("/api/providers", server.handleProviders)
	mux.HandleFunc("/api/providers/models", server.handleProviderModels)
	mux.HandleFunc("/api/providers/switch", server.handleProviderSwitch)
	mux.HandleFunc("/api/providers/codex/oauth/login", server.handleCodexOAuthLogin)
	mux.HandleFunc("/api/files", server.handleFiles)
	mux.HandleFunc("/api/file", server.handleFileContent)
	mux.HandleFunc("/api/image", server.handleImageAsset)
	mux.HandleFunc("/api/todos", server.handleTodos)
	mux.HandleFunc("/api/skills", server.handleSkills)
	mux.HandleFunc("/api/skills/doctor", server.handleSkillsDoctor)
	mux.HandleFunc("/api/skills/", server.handleSkillAction)
	mux.HandleFunc("/api/plugins", server.handlePlugins)
	mux.HandleFunc("/api/plugins/mcp-guide", server.handlePluginMCPGuide)
	mux.HandleFunc("/api/plugins/", server.handlePluginAction)
	mux.HandleFunc("/api/mcp/providers/catalog", server.handleMCPProviderCatalog)
	mux.HandleFunc("/api/mcp/providers/install-template", server.handleMCPProviderInstallTemplate)
	mux.HandleFunc("/api/mcp/providers/install-deeplink", server.handleMCPProviderInstallDeepLink)
	mux.HandleFunc("/api/mcp/providers", server.handleMCPProviders)
	mux.HandleFunc("/api/mcp/providers/", server.handleMCPProviderAction)
	mux.HandleFunc("/api/chat-history", server.handleChatHistory)
	mux.HandleFunc("/api/chat-history/", server.handleChatHistoryItem)
	mux.HandleFunc("/api/sessions", server.handleSessions)
	mux.HandleFunc("/api/diff", server.handleDiff)
	mux.HandleFunc("/api/git/status", server.handleGitStatus)
	mux.HandleFunc("/api/git/checkout", server.handleGitCheckout)
	mux.HandleFunc("/api/git/action", server.handleGitAction)
	mux.HandleFunc("/api/git/apply-patch", server.handleGitApplyPatch)
	mux.HandleFunc("/api/git/comments", server.handleGitComments)
	mux.HandleFunc("/api/logs", server.handleLogs)
	mux.HandleFunc("/api/ui/errors", server.handleUIErrors)
	mux.HandleFunc("/api/turn", server.handleTurn)
	mux.HandleFunc("/api/turn/stop", server.handleTurnStop)
	mux.HandleFunc("/api/workforce", server.handleWorkforce)
	mux.HandleFunc("/api/workforce/events", server.handleWorkforceEvents)
	mux.HandleFunc("/api/ask/", server.handleAsk)
	mux.HandleFunc("/api/terminals", server.handleTerminals)
	mux.HandleFunc("/api/terminals/", server.handleTerminalAction)
	if strings.TrimSpace(cfg.RuntimePprofToken) != "" {
		mux.HandleFunc("/admin/runtime/debug/pprof", server.handleRuntimePprof)
		mux.HandleFunc("/admin/runtime/debug/pprof/", server.handleRuntimePprof)
	}
	return withRuntimeAPICORS(server.withPairingAuth(mux))
}

func newServer(cfg Config) *Server {
	server := &Server{
		cfg:              cfg,
		asks:             make(map[string]pendingAsk),
		activeTurns:      make(map[string]activeTurn),
		terminals:        make(map[string]*terminalSession),
		pairedTokens:     make(map[string]time.Time),
		pluginMCPSecrets: loadPluginMCPSecrets(cfg.ConfigHome),
		runtimeStore:     cfg.RuntimeStore,
		pushRelay:        noopPushRelay{},
		pushStatus:       pushStatus{Enabled: true},
	}
	server.workforceHub = newWorkforcePubSub(server.currentWorkforceForWorkspace)
	server.superpowerHub = newSuperpowerPubSub()
	server.rotatePairingLocked(time.Now())
	return server
}

type Server struct {
	cfg       Config
	turnMu    sync.Mutex
	askMu     sync.Mutex
	nextAskID uint64
	asks      map[string]pendingAsk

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

	runtimeStore  *runtimepkg.RuntimeSQLiteStore
	uiErrorMu     sync.Mutex
	nextUIErrorID uint64
	uiErrors      []uiErrorDTO

	workforceHub  *workforcePubSub
	superpowerHub *superpowerPubSub
}

type pendingAsk struct {
	Reply chan<- string
}

type activeTurn struct {
	ID     uint64
	Cancel context.CancelFunc
	Hub    *turnEventHub
}

type turnEventHub struct {
	mu          sync.Mutex
	nextSeq     int64
	history     []streamEvent
	subscribers map[chan streamEvent]struct{}
	closed      bool
}

func newTurnEventHub() *turnEventHub {
	return &turnEventHub{
		subscribers: make(map[chan streamEvent]struct{}),
	}
}

func (h *turnEventHub) Publish(event streamEvent) {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.nextSeq++
	event.Seq = h.nextSeq
	h.history = append(h.history, event)
	subscribers := make([]chan streamEvent, 0, len(h.subscribers))
	for subscriber := range h.subscribers {
		subscribers = append(subscribers, subscriber)
	}
	h.mu.Unlock()
	for _, subscriber := range subscribers {
		sendTurnEventToSubscriber(subscriber, event)
	}
}

func sendTurnEventToSubscriber(subscriber chan streamEvent, event streamEvent) {
	defer func() {
		_ = recover()
	}()
	subscriber <- event
}

func (h *turnEventHub) Subscribe(afterSeq int64) (<-chan streamEvent, func()) {
	if h == nil {
		ch := make(chan streamEvent)
		close(ch)
		return ch, func() {}
	}
	h.mu.Lock()
	replay := make([]streamEvent, 0, len(h.history))
	for _, event := range h.history {
		if event.Seq > afterSeq {
			replay = append(replay, event)
		}
	}
	ch := make(chan streamEvent, len(replay)+256)
	for _, event := range replay {
		ch <- event
	}
	if h.closed {
		close(ch)
		h.mu.Unlock()
		return ch, func() {}
	}
	h.subscribers[ch] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.subscribers, ch)
			h.mu.Unlock()
		})
	}
	return ch, unsubscribe
}

func (h *turnEventHub) Close() {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	subscribers := make([]chan streamEvent, 0, len(h.subscribers))
	for subscriber := range h.subscribers {
		subscribers = append(subscribers, subscriber)
		delete(h.subscribers, subscriber)
	}
	h.mu.Unlock()
	for _, subscriber := range subscribers {
		close(subscriber)
	}
}

func (h *turnEventHub) Closed() bool {
	if h == nil {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closed
}

type terminalSession struct {
	ID          string
	Name        string
	CWD         string
	History     []terminalEventDTO
	Output      []byte
	Closed      bool
	ExitCode    int
	ptyFile     *os.File
	cmd         *exec.Cmd
	subscribers map[chan terminalWSMessage]struct{}
}

type sessionResponse struct {
	Model           string                            `json:"model"`
	Provider        string                            `json:"provider"`
	ProviderHealth  string                            `json:"providerHealth,omitempty"`
	ProviderError   string                            `json:"providerError,omitempty"`
	SessionID       string                            `json:"sessionId"`
	SessionBackend  string                            `json:"sessionBackend,omitempty"`
	SessionURI      string                            `json:"sessionUri,omitempty"`
	AutosavePath    string                            `json:"autosavePath,omitempty"`
	PermissionMode  string                            `json:"permissionMode,omitempty"`
	Theme           string                            `json:"theme,omitempty"`
	CWD             string                            `json:"cwd,omitempty"`
	BaseCommit      string                            `json:"baseCommit,omitempty"`
	ReasoningEffort string                            `json:"reasoningEffort,omitempty"`
	BroadCWDAllowed bool                              `json:"broadCwdAllowed,omitempty"`
	ContextUsed     uint32                            `json:"contextUsed"`
	ContextMax      uint32                            `json:"contextMax"`
	Superpower      runtimepkg.SuperpowerPublicStatus `json:"superpower"`
}

type healthResponse struct {
	OK             bool   `json:"ok"`
	Status         string `json:"status"`
	RuntimeReady   bool   `json:"runtimeReady"`
	SessionID      string `json:"sessionId,omitempty"`
	Provider       string `json:"provider,omitempty"`
	ProviderHealth string `json:"providerHealth,omitempty"`
	ProviderError  string `json:"providerError,omitempty"`
	CWD            string `json:"cwd,omitempty"`
	Timestamp      string `json:"timestamp"`
}

type gatewayStatusResponse struct {
	OK                  bool     `json:"ok"`
	Status              string   `json:"status"`
	RuntimeReady        bool     `json:"runtimeReady"`
	SessionID           string   `json:"sessionId,omitempty"`
	BaseURL             string   `json:"baseUrl"`
	PublicURL           string   `json:"publicUrl,omitempty"`
	LANURLs             []string `json:"lanUrls"`
	PairingAvailable    bool     `json:"pairingAvailable"`
	PairingCodeExpires  string   `json:"pairingCodeExpires,omitempty"`
	PairingAuthRequired bool     `json:"pairingAuthRequired"`
	CloudflareRequest   bool     `json:"cloudflareRequest"`
	TunnelConfigured    bool     `json:"tunnelConfigured"`
	TunnelHint          string   `json:"tunnelHint,omitempty"`
	PermissionMode      string   `json:"permissionMode,omitempty"`
	CWD                 string   `json:"cwd,omitempty"`
	Message             string   `json:"message"`
}

type pairingResponse struct {
	Code      string   `json:"code"`
	Token     string   `json:"token,omitempty"`
	ExpiresAt string   `json:"expiresAt"`
	BaseURL   string   `json:"baseUrl"`
	PublicURL string   `json:"publicUrl,omitempty"`
	LANURLs   []string `json:"lanUrls"`
	Message   string   `json:"message"`
}

type pairingVerifyRequest struct {
	Code string `json:"code"`
}

type turnRequest struct {
	Input                     string         `json:"input"`
	ChatID                    string         `json:"chatId,omitempty"`
	WorkspaceRoot             string         `json:"workspaceRoot,omitempty"`
	ModelRoute                ChatModelRoute `json:"modelRoute,omitempty"`
	DangerouslyDisableSandbox bool           `json:"dangerouslyDisableSandbox,omitempty"`
	Resume                    bool           `json:"resume,omitempty"`
	AfterSeq                  int64          `json:"afterSeq,omitempty"`
}

type turnStopRequest struct {
	ChatID        string `json:"chatId,omitempty"`
	WorkspaceRoot string `json:"workspaceRoot,omitempty"`
}

type uiErrorRequest struct {
	Kind      string `json:"kind,omitempty"`
	Message   string `json:"message"`
	Stack     string `json:"stack,omitempty"`
	Library   string `json:"library,omitempty"`
	Context   string `json:"context,omitempty"`
	ChatID    string `json:"chatId,omitempty"`
	Route     string `json:"route,omitempty"`
	UserAgent string `json:"userAgent,omitempty"`
	Timestamp string `json:"timestamp,omitempty"`
}

type askRequest struct {
	Answer string `json:"answer"`
}

type workspacesResponse struct {
	Workspace  WorkspaceEntry   `json:"workspace,omitempty"`
	Workspaces []WorkspaceEntry `json:"workspaces"`
}

type workspaceRequest struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type settingsResponse struct {
	WebUI               config.WebUIConfig               `json:"webUI"`
	PermissionMode      string                           `json:"permissionMode"`
	SettingsPath        string                           `json:"settingsPath,omitempty"`
	RawJSON             string                           `json:"rawJson,omitempty"`
	ProjectSettingsPath string                           `json:"projectSettingsPath,omitempty"`
	ProjectRawJSON      string                           `json:"projectRawJson,omitempty"`
	UserSettingsPath    string                           `json:"userSettingsPath,omitempty"`
	UserRawJSON         string                           `json:"userRawJson,omitempty"`
	ValidationErrors    []config.SettingsValidationError `json:"validationErrors,omitempty"`
	Settings            config.WorkspaceSettingsBody     `json:"settings"`
	Secrets             map[string]config.SecretState    `json:"secrets"`
	RestartRequired     bool                             `json:"restartRequired"`
	SchemaVersion       int                              `json:"schemaVersion"`
	ParseError          string                           `json:"parseError,omitempty"`
}

type settingsRequest struct {
	WebUI          *config.WebUIConfig           `json:"webUI,omitempty"`
	PermissionMode *string                       `json:"permissionMode,omitempty"`
	RawJSON        *string                       `json:"rawJson,omitempty"`
	Settings       *config.WorkspaceSettingsBody `json:"settings,omitempty"`
	SettingsScope  string                        `json:"settingsScope,omitempty"`
}

type settingsValidationResponse struct {
	OK     bool                             `json:"ok"`
	Errors []config.SettingsValidationError `json:"errors"`
}

type sessionPersistenceStatusResponse struct {
	Backend            string `json:"backend"`
	WorkspaceRoot      string `json:"workspaceRoot"`
	SQLitePath         string `json:"sqlitePath"`
	PostgresDsnEnv     string `json:"postgresDsnEnv"`
	PostgresConfigured bool   `json:"postgresConfigured"`
	ActiveSessions     int    `json:"activeSessions"`
	JSONLSessions      int    `json:"jsonlSessions"`
	SQLiteSessions     int    `json:"sqliteSessions"`
	ActiveError        string `json:"activeError,omitempty"`
	JSONLError         string `json:"jsonlError,omitempty"`
	SQLiteError        string `json:"sqliteError,omitempty"`
}

type sessionPersistenceActionRequest struct {
	Action     string `json:"action"`
	SQLitePath string `json:"sqlitePath,omitempty"`
}

type sessionPersistenceActionResponse struct {
	Kind          string                           `json:"kind"`
	Action        string                           `json:"action"`
	WorkspaceRoot string                           `json:"workspaceRoot"`
	From          string                           `json:"from"`
	To            string                           `json:"to"`
	SQLitePath    string                           `json:"sqlitePath,omitempty"`
	Imported      int                              `json:"imported"`
	Skipped       int                              `json:"skipped"`
	Sources       int                              `json:"sources,omitempty"`
	Status        sessionPersistenceStatusResponse `json:"status"`
}

// ProviderChoice describes one selectable LLM provider profile for web clients.
type ProviderChoice struct {
	ID                  string `json:"id"`
	Label               string `json:"label"`
	Type                string `json:"type,omitempty"`
	Provider            string `json:"provider,omitempty"`
	Model               string `json:"model,omitempty"`
	BaseURL             string `json:"baseUrl,omitempty"`
	OpenAIAPI           string `json:"openAIAPI,omitempty"`
	Auth                string `json:"auth,omitempty"`
	Local               bool   `json:"local,omitempty"`
	ConversationDisplay string `json:"conversationDisplay,omitempty"`
	Available           bool   `json:"available"`
	Active              bool   `json:"active"`
	Detail              string `json:"detail,omitempty"`
}

// ProviderSwitchRequest asks the runtime to switch the active LLM provider.
type ProviderSwitchRequest struct {
	ID      string `json:"id"`
	Model   string `json:"model,omitempty"`
	BaseURL string `json:"baseUrl,omitempty"`
}

// ProviderSwitchResult reports the active LLM provider after a switch.
type ProviderSwitchResult struct {
	ID                  string `json:"id"`
	Label               string `json:"label,omitempty"`
	Type                string `json:"type,omitempty"`
	Provider            string `json:"provider,omitempty"`
	Model               string `json:"model,omitempty"`
	BaseURL             string `json:"baseUrl,omitempty"`
	OpenAIAPI           string `json:"openAIAPI,omitempty"`
	Auth                string `json:"auth,omitempty"`
	Local               bool   `json:"local,omitempty"`
	ConversationDisplay string `json:"conversationDisplay,omitempty"`
	SettingsPath        string `json:"settingsPath,omitempty"`
	ContextMax          uint32 `json:"contextMax,omitempty"`
}

type ProviderAuthResult struct {
	Provider  string    `json:"provider"`
	Status    string    `json:"status"`
	Path      string    `json:"path,omitempty"`
	AccountID string    `json:"accountId,omitempty"`
	ExpiresAt time.Time `json:"expiresAt,omitempty"`
}

type providersResponse struct {
	Providers []ProviderChoice     `json:"providers"`
	Active    ProviderSwitchResult `json:"active"`
}

type providerModelsResponse struct {
	Models []string `json:"models"`
	Error  string   `json:"error,omitempty"`
}

type providerModelsRequest struct {
	ID             string `json:"id,omitempty"`
	Type           string `json:"type,omitempty"`
	BaseURL        string `json:"baseUrl,omitempty"`
	Auth           string `json:"auth,omitempty"`
	APIKeyEnv      string `json:"apiKeyEnv,omitempty"`
	OpenAIAPI      string `json:"openAIAPI,omitempty"`
	OAuthProvider  string `json:"oauthProvider,omitempty"`
	OAuthTokenEnv  string `json:"oauthTokenEnv,omitempty"`
	OAuthTokenPath string `json:"oauthTokenPath,omitempty"`
	Model          string `json:"model,omitempty"`
}

type providerModelProfileDTO struct {
	ID                   string   `json:"id"`
	Provider             string   `json:"provider"`
	Model                string   `json:"model"`
	Capabilities         []string `json:"capabilities,omitempty"`
	Responsibilities     []string `json:"responsibilities,omitempty"`
	Quality              int      `json:"quality,omitempty"`
	Speed                int      `json:"speed,omitempty"`
	Cost                 int      `json:"cost,omitempty"`
	ContextWindow        uint32   `json:"contextWindow,omitempty"`
	CompactContextWindow uint32   `json:"compactContextWindow,omitempty"`
	MaxOutputTokens      uint32   `json:"maxOutputTokens,omitempty"`
	Enabled              *bool    `json:"enabled,omitempty"`
}

type providerModelProfilesResponse struct {
	Models []providerModelProfileDTO `json:"models"`
}

type fileTreeResponse struct {
	CWD  string       `json:"cwd"`
	Root fileEntryDTO `json:"root"`
}

type fileContentResponse struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type todosResponse struct {
	Todos   []todoDTO `json:"todos"`
	Source  string    `json:"source,omitempty"`
	Updated string    `json:"updated,omitempty"`
	Error   string    `json:"error,omitempty"`
}

type todoDTO struct {
	Content    string `json:"content"`
	ActiveForm string `json:"activeForm,omitempty"`
	Status     string `json:"status,omitempty"`
}

type pluginsResponse struct {
	Plugins  []pluginDTO  `json:"plugins"`
	Failures []failureDTO `json:"failures,omitempty"`
}

type pluginDTO struct {
	ID          string                      `json:"id"`
	Name        string                      `json:"name"`
	Version     string                      `json:"version,omitempty"`
	Description string                      `json:"description,omitempty"`
	Kind        string                      `json:"kind,omitempty"`
	Enabled     bool                        `json:"enabled"`
	State       string                      `json:"state,omitempty"`
	LastError   string                      `json:"lastError,omitempty"`
	ToolCount   int                         `json:"toolCount,omitempty"`
	Root        string                      `json:"root,omitempty"`
	UI          *pluginpkg.PluginUIManifest `json:"ui,omitempty"`
	MCP         pluginMCPSummaryDTO         `json:"mcp"`
	MCPClient   pluginMCPClientDTO          `json:"mcpClient,omitempty"`
}

type pluginMCPClientDTO struct {
	ClientKind              string `json:"clientKind,omitempty"`
	SourceURL               string `json:"sourceUrl,omitempty"`
	Intent                  string `json:"intent,omitempty"`
	ServerKey               string `json:"serverKey,omitempty"`
	TransportSummary        string `json:"transportSummary,omitempty"`
	AuthStatus              string `json:"authStatus,omitempty"`
	Status                  string `json:"status,omitempty"`
	LastTestResult          string `json:"lastTestResult,omitempty"`
	DiscoveredToolCount     int    `json:"discoveredToolCount,omitempty"`
	DiscoveredResourceCount int    `json:"discoveredResourceCount,omitempty"`
}

type pluginMCPSummaryDTO struct {
	DeclaredCount int                  `json:"declaredCount"`
	ReadyCount    int                  `json:"readyCount"`
	BlockedCount  int                  `json:"blockedCount"`
	FailedCount   int                  `json:"failedCount"`
	ToolCount     int                  `json:"toolCount,omitempty"`
	ToolNames     []string             `json:"toolNames,omitempty"`
	Tools         []pluginMCPToolDTO   `json:"tools,omitempty"`
	Servers       []pluginMCPServerDTO `json:"servers,omitempty"`
}

type pluginMCPToolDTO struct {
	Name        string `json:"name"`
	ServerName  string `json:"serverName,omitempty"`
	Description string `json:"description,omitempty"`
}

type pluginMCPStatusResponse struct {
	PluginID string               `json:"pluginId"`
	Servers  []pluginMCPServerDTO `json:"servers"`
	Summary  pluginMCPSummaryDTO  `json:"summary"`
}

type mcpProviderDetailResponse struct {
	Provider mcpproviderpkg.Provider `json:"provider"`
}

type mcpProviderApprovalRequest struct {
	ApprovalPolicy string `json:"approvalPolicy"`
}

type mcpProviderInstallTemplateRequest struct {
	Template    mcpproviderpkg.MarketplaceTemplate `json:"template"`
	Values      map[string]string                  `json:"values,omitempty"`
	SecretEnv   map[string]string                  `json:"secretEnv,omitempty"`
	Enabled     *bool                              `json:"enabled,omitempty"`
	PreviewOnly bool                               `json:"previewOnly,omitempty"`
}

type mcpProviderInstallTemplateResponse struct {
	ProviderID    string                                `json:"providerId,omitempty"`
	ServerKey     string                                `json:"serverKey,omitempty"`
	DisplayName   string                                `json:"displayName,omitempty"`
	ConfigPreview string                                `json:"configPreview,omitempty"`
	Parameters    []mcpproviderpkg.MarketplaceParameter `json:"parameters,omitempty"`
	Missing       []mcpproviderpkg.MarketplaceParameter `json:"missing,omitempty"`
	Providers     mcpproviderpkg.Response               `json:"providers,omitempty"`
}

type mcpProviderInstallDeepLinkRequest struct {
	Link string `json:"link"`
}

type mcpProviderInstallDeepLinkResponse struct {
	Template      mcpproviderpkg.MarketplaceTemplate    `json:"template"`
	ConfigPreview string                                `json:"configPreview,omitempty"`
	Parameters    []mcpproviderpkg.MarketplaceParameter `json:"parameters,omitempty"`
	Missing       []mcpproviderpkg.MarketplaceParameter `json:"missing,omitempty"`
}

type pluginMCPServerDTO struct {
	DeclaredName    string                      `json:"declaredName"`
	RuntimeName     string                      `json:"runtimeName"`
	ConnectServer   string                      `json:"connectServer,omitempty"`
	Transport       string                      `json:"transport,omitempty"`
	URL             string                      `json:"url,omitempty"`
	AuthType        string                      `json:"authType,omitempty"`
	AuthRequired    bool                        `json:"authRequired,omitempty"`
	OAuthStatus     string                      `json:"oauthStatus,omitempty"`
	CanOAuthConnect bool                        `json:"canOAuthConnect,omitempty"`
	State           string                      `json:"state"`
	Phase           string                      `json:"phase,omitempty"`
	ToolCount       int                         `json:"toolCount,omitempty"`
	ResourceCount   int                         `json:"resourceCount,omitempty"`
	MissingSecrets  []pluginMCPMissingSecretDTO `json:"missingSecrets,omitempty"`
	SmokeTests      []pluginMCPSmokeDTO         `json:"smokeTests,omitempty"`
	Toolsets        []pluginMCPToolsetDTO       `json:"toolsets,omitempty"`
	DefaultToolsets []string                    `json:"defaultToolsets,omitempty"`
	ToolsetsSource  string                      `json:"toolsetsSource,omitempty"`
	ToolsetsHeader  string                      `json:"toolsetsHeader,omitempty"`
	ToolsHeader     string                      `json:"toolsHeader,omitempty"`
	ReadOnlyHeader  string                      `json:"readOnlyHeader,omitempty"`
	LockdownHeader  string                      `json:"lockdownHeader,omitempty"`
	InsidersHeader  string                      `json:"insidersHeader,omitempty"`
	Error           string                      `json:"error,omitempty"`
}

type pluginMCPToolsetDTO struct {
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	Availability string `json:"availability,omitempty"`
	URL          string `json:"url,omitempty"`
	ReadOnlyURL  string `json:"readOnlyUrl,omitempty"`
	Default      bool   `json:"default,omitempty"`
	Special      bool   `json:"special,omitempty"`
}

type pluginMCPMissingSecretDTO struct {
	Key    string `json:"key"`
	Prompt string `json:"prompt,omitempty"`
	Scope  string `json:"scope"`
}

type pluginMCPSmokeDTO struct {
	Name  string `json:"name"`
	Tool  string `json:"tool"`
	State string `json:"state"`
	Error string `json:"error,omitempty"`
}

type pluginMCPSecretRequest struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type pluginMCPOAuthBeginResponse struct {
	PluginID         string                 `json:"pluginId"`
	Server           string                 `json:"serverName"`
	ConnectServer    string                 `json:"connectServer"`
	Status           string                 `json:"status,omitempty"`
	AuthorizationURL string                 `json:"authorizationUrl,omitempty"`
	RedirectURI      string                 `json:"redirectUri,omitempty"`
	Message          string                 `json:"message,omitempty"`
	Opened           bool                   `json:"opened"`
	Auth             map[string]interface{} `json:"auth,omitempty"`
}

type pluginMCPGuideRequest struct {
	Source          string                             `json:"source"`
	ServerName      string                             `json:"serverName,omitempty"`
	RequiredSecrets map[string]string                  `json:"requiredSecrets,omitempty"`
	SmokeTests      []pluginpkg.PluginMcpSmokeTestSpec `json:"smokeTests,omitempty"`
	BundleName      string                             `json:"bundleName,omitempty"`
	Manifest        pluginpkg.PluginManifest           `json:"manifest,omitempty"`
}

type pluginMCPGuideResponse struct {
	PluginID     string                          `json:"pluginId"`
	ManifestPath string                          `json:"manifestPath"`
	SourceKind   string                          `json:"sourceKind"`
	ServerName   string                          `json:"serverName"`
	Setup        pluginmcppkg.GuideSetupMetadata `json:"setup,omitempty"`
	Plugins      pluginsResponse                 `json:"plugins"`
}

type failureDTO struct {
	PluginRoot string `json:"pluginRoot,omitempty"`
	Kind       string `json:"kind,omitempty"`
	Source     string `json:"source,omitempty"`
	Error      string `json:"error,omitempty"`
}

type pluginEnabledRequest struct {
	Enabled bool `json:"enabled"`
}

type chatHistoryMutationRequest struct {
	Action string `json:"action"`
}

type fileEntryDTO struct {
	Name     string         `json:"name"`
	Path     string         `json:"path"`
	IsDir    bool           `json:"isDir"`
	Size     int64          `json:"size,omitempty"`
	Modified string         `json:"modified,omitempty"`
	Children []fileEntryDTO `json:"children,omitempty"`
}

type sessionListResponse struct {
	Sessions []sessionDTO `json:"sessions"`
}

type sessionDTO struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Backend  string `json:"backend,omitempty"`
	URI      string `json:"uri,omitempty"`
	Status   string `json:"status,omitempty"`
	Active   bool   `json:"active"`
	Size     int64  `json:"size,omitempty"`
	Modified string `json:"modified,omitempty"`
}

type chatHistoryResponse struct {
	History []chatHistoryDTO `json:"history"`
}

type chatHistoryMutationResponse struct {
	Archived int              `json:"archived,omitempty"`
	Removed  int              `json:"removed,omitempty"`
	History  []chatHistoryDTO `json:"history,omitempty"`
}

type chatHistoryDTO struct {
	ChatID         string         `json:"chatId,omitempty"`
	Title          string         `json:"title"`
	Preview        string         `json:"preview,omitempty"`
	CreatedAt      string         `json:"createdAt,omitempty"`
	Updated        string         `json:"updated,omitempty"`
	TurnCount      int            `json:"turnCount,omitempty"`
	UserCount      int            `json:"userCount,omitempty"`
	AssistantCount int            `json:"assistantCount,omitempty"`
	MessageCount   int            `json:"messageCount,omitempty"`
	Active         bool           `json:"active,omitempty"`
	Running        bool           `json:"running"`
	Status         string         `json:"status"`
	ModelRoute     ChatModelRoute `json:"modelRoute,omitempty"`
}

type chatConversationResponse struct {
	ChatID        string           `json:"chatId"`
	Title         string           `json:"title"`
	Messages      []chatMessageDTO `json:"messages"`
	ModelRoute    ChatModelRoute   `json:"modelRoute,omitempty"`
	LoadedThrough string           `json:"loadedThrough,omitempty"`
	Error         string           `json:"error,omitempty"`
}

type chatMessageDTO struct {
	Role      string `json:"role"`
	Text      string `json:"text"`
	CreatedAt string `json:"createdAt,omitempty"`
}

type diffResponse struct {
	Diff          string `json:"diff"`
	HasChanges    bool   `json:"hasChanges"`
	Truncated     bool   `json:"truncated,omitempty"`
	BaseRef       string `json:"baseRef,omitempty"`
	HeadRef       string `json:"headRef,omitempty"`
	DefaultBranch string `json:"defaultBranch,omitempty"`
	Warning       string `json:"warning,omitempty"`
	Error         string `json:"error,omitempty"`
}

type gitStatusResponse struct {
	Root           string             `json:"root,omitempty"`
	CurrentBranch  string             `json:"currentBranch,omitempty"`
	Head           string             `json:"head,omitempty"`
	Upstream       string             `json:"upstream,omitempty"`
	Ahead          int                `json:"ahead,omitempty"`
	Behind         int                `json:"behind,omitempty"`
	Dirty          bool               `json:"dirty"`
	ChangedFiles   int                `json:"changedFiles,omitempty"`
	Added          int                `json:"added,omitempty"`
	Removed        int                `json:"removed,omitempty"`
	Branches       []gitBranchDTO     `json:"branches"`
	ReviewComments []gitReviewComment `json:"reviewComments,omitempty"`
	Error          string             `json:"error,omitempty"`
}

type gitBranchDTO struct {
	Name       string `json:"name"`
	Current    bool   `json:"current,omitempty"`
	Remote     bool   `json:"remote,omitempty"`
	Upstream   string `json:"upstream,omitempty"`
	Commit     string `json:"commit,omitempty"`
	Subject    string `json:"subject,omitempty"`
	Ahead      int    `json:"ahead,omitempty"`
	Behind     int    `json:"behind,omitempty"`
	LastCommit string `json:"lastCommit,omitempty"`
}

type gitCheckoutRequest struct {
	Branch string `json:"branch"`
}

type gitActionRequest struct {
	Action  string `json:"action"`
	Message string `json:"message,omitempty"`
	Target  string `json:"target,omitempty"`
	Tag     string `json:"tag,omitempty"`
}

type gitApplyPatchRequest struct {
	Patch   string `json:"patch"`
	Reverse bool   `json:"reverse,omitempty"`
}

type gitActionResponse struct {
	Action  string            `json:"action"`
	Message string            `json:"message,omitempty"`
	Output  string            `json:"output,omitempty"`
	Status  gitStatusResponse `json:"status"`
}

type gitReviewComment struct {
	ID        string `json:"id"`
	File      string `json:"file,omitempty"`
	Line      int    `json:"line,omitempty"`
	Body      string `json:"body"`
	Author    string `json:"author,omitempty"`
	State     string `json:"state,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
}

type gitReviewCommentRequest struct {
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Body   string `json:"body"`
	Author string `json:"author,omitempty"`
}

type logsResponse struct {
	Sources []logSourceDTO `json:"sources"`
	Lines   []logLineDTO   `json:"lines"`
	Error   string         `json:"error,omitempty"`
	Scope   logScopeDTO    `json:"scope,omitempty"`
}

type logScopeDTO struct {
	ChatID    string `json:"chatId,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
	Workspace string `json:"workspace,omitempty"`
}

type logSourceDTO struct {
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	Size     int64  `json:"size,omitempty"`
	Modified string `json:"modified,omitempty"`
	Error    string `json:"error,omitempty"`
}

type logLineDTO struct {
	Kind      string            `json:"kind"`
	Source    string            `json:"source"`
	Timestamp string            `json:"timestamp,omitempty"`
	Level     string            `json:"level,omitempty"`
	Message   string            `json:"message,omitempty"`
	ChatID    string            `json:"chatId,omitempty"`
	SessionID string            `json:"sessionId,omitempty"`
	Error     string            `json:"error,omitempty"`
	Fields    map[string]string `json:"fields,omitempty"`
	Line      string            `json:"line"`
}

type terminalListResponse struct {
	Terminals []terminalDTO `json:"terminals"`
}

type terminalDTO struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	CWD      string             `json:"cwd"`
	History  []terminalEventDTO `json:"history,omitempty"`
	Running  bool               `json:"running"`
	ExitCode int                `json:"exitCode,omitempty"`
}

type terminalCreateRequest struct {
	Name string `json:"name"`
	CWD  string `json:"cwd"`
}

type terminalRunRequest struct {
	Command string `json:"command"`
}

type terminalEventDTO struct {
	Command    string `json:"command"`
	Output     string `json:"output"`
	ExitCode   int    `json:"exitCode"`
	DurationMS int64  `json:"durationMs"`
	StartedAt  string `json:"startedAt"`
	Error      string `json:"error,omitempty"`
}

type terminalWSMessage struct {
	Type     string `json:"type"`
	Data     string `json:"data,omitempty"`
	Cols     int    `json:"cols,omitempty"`
	Rows     int    `json:"rows,omitempty"`
	ExitCode int    `json:"exitCode,omitempty"`
	Error    string `json:"error,omitempty"`
}

type streamEvent struct {
	Seq          int64                              `json:"seq,omitempty"`
	Type         string                             `json:"type"`
	Text         string                             `json:"text,omitempty"`
	Reasoning    string                             `json:"reasoning,omitempty"`
	FinishReason string                             `json:"finishReason,omitempty"`
	Tool         *toolDTO                           `json:"tool,omitempty"`
	Ask          *askDTO                            `json:"ask,omitempty"`
	Context      *contextDTO                        `json:"context,omitempty"`
	TokenSpeed   *tokenSpeedDTO                     `json:"tokenSpeed,omitempty"`
	Compaction   *compactionDTO                     `json:"compaction,omitempty"`
	Workforce    *workforceDTO                      `json:"workforce,omitempty"`
	Provider     *providerDTO                       `json:"provider,omitempty"`
	Superpower   *runtimepkg.SuperpowerPublicStatus `json:"superpower,omitempty"`
	UIErrors     *uiErrorSummaryDTO                 `json:"uiErrors,omitempty"`
	Result       *submitResultDTO                   `json:"result,omitempty"`
	Error        string                             `json:"error,omitempty"`
	DurationMS   int64                              `json:"durationMs,omitempty"`
}

type toolDTO struct {
	ID         string   `json:"id,omitempty"`
	Name       string   `json:"name"`
	Input      string   `json:"input,omitempty"`
	Output     string   `json:"output,omitempty"`
	ImagePaths []string `json:"imagePaths,omitempty"`
	ImageURLs  []string `json:"imageUrls,omitempty"`
	IsError    bool     `json:"isError,omitempty"`
	Running    bool     `json:"running,omitempty"`
}

type askDTO struct {
	ID       string   `json:"id"`
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
	Multiple bool     `json:"multiple,omitempty"`
}

type contextDTO struct {
	Used      uint32 `json:"used"`
	Max       uint32 `json:"max"`
	RawUsed   uint32 `json:"rawUsed,omitempty"`
	OverLimit bool   `json:"overLimit,omitempty"`
}

type tokenSpeedDTO struct {
	OutputTokens       uint32  `json:"outputTokens"`
	TokensPerSecond    float64 `json:"tokensPerSecond"`
	PromptProcessingMS int64   `json:"promptProcessingMs"`
	TimeToFirstTokenMS int64   `json:"timeToFirstTokenMs"`
	DecodeMS           int64   `json:"decodeMs"`
}

type compactionDTO struct {
	Reason              string `json:"reason,omitempty"`
	TaskKind            string `json:"taskKind,omitempty"`
	BackupID            string `json:"backupId,omitempty"`
	RemovedMessageCount int    `json:"removedMessageCount,omitempty"`
	BeforeTokens        int    `json:"beforeTokens,omitempty"`
	AfterTokens         int    `json:"afterTokens,omitempty"`
}

type workforceDTO struct {
	Source string                      `json:"source,omitempty"`
	Teams  []tui.BubbleREPLTeamStatus  `json:"teams,omitempty"`
	Agents []tui.BubbleREPLAgentStatus `json:"agents,omitempty"`
}

type workforcePubSub struct {
	mu       sync.Mutex
	provider func(workspaceRoot string) *tui.BubbleREPLWorkforceEvent
	topics   map[string]*workforceTopic
}

type workforceTopic struct {
	workspaceRoot string
	subscribers   map[chan streamEvent]struct{}
	cancel        context.CancelFunc
	lastKey       string
}

type superpowerPubSub struct {
	mu          sync.Mutex
	subscribers map[string]map[chan superpowerProjectEvent]struct{}
}

type superpowerProjectEvent struct {
	Type      string         `json:"type"`
	ProjectID string         `json:"project_id"`
	State     map[string]any `json:"state"`
}

func newSuperpowerPubSub() *superpowerPubSub {
	return &superpowerPubSub{
		subscribers: make(map[string]map[chan superpowerProjectEvent]struct{}),
	}
}

func (h *superpowerPubSub) Subscribe(projectID string) (<-chan superpowerProjectEvent, func()) {
	if h == nil {
		ch := make(chan superpowerProjectEvent)
		close(ch)
		return ch, func() {}
	}
	key := strings.TrimSpace(projectID)
	ch := make(chan superpowerProjectEvent, 16)
	h.mu.Lock()
	if h.subscribers[key] == nil {
		h.subscribers[key] = make(map[chan superpowerProjectEvent]struct{})
	}
	h.subscribers[key][ch] = struct{}{}
	h.mu.Unlock()
	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			h.mu.Lock()
			if subscribers := h.subscribers[key]; subscribers != nil {
				delete(subscribers, ch)
				if len(subscribers) == 0 {
					delete(h.subscribers, key)
				}
			}
			close(ch)
			h.mu.Unlock()
		})
	}
	return ch, unsubscribe
}

func (h *superpowerPubSub) Publish(projectID string, state map[string]any) {
	if h == nil {
		return
	}
	key := strings.TrimSpace(projectID)
	event := superpowerProjectEvent{
		Type:      "superpower_state_changed",
		ProjectID: key,
		State:     state,
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subscribers[key] {
		select {
		case ch <- event:
		default:
		}
	}
}

func (h *superpowerPubSub) PublishAll(stateForProject func(projectID string) map[string]any) {
	if h == nil || stateForProject == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for projectID, subscribers := range h.subscribers {
		event := superpowerProjectEvent{
			Type:      "superpower_state_changed",
			ProjectID: projectID,
			State:     stateForProject(projectID),
		}
		for ch := range subscribers {
			select {
			case ch <- event:
			default:
			}
		}
	}
}

func newWorkforcePubSub(provider func(workspaceRoot string) *tui.BubbleREPLWorkforceEvent) *workforcePubSub {
	return &workforcePubSub{
		provider: provider,
		topics:   make(map[string]*workforceTopic),
	}
}

type providerDTO struct {
	Model          string `json:"model,omitempty"`
	Provider       string `json:"provider,omitempty"`
	ProviderHealth string `json:"providerHealth,omitempty"`
	ProviderError  string `json:"providerError,omitempty"`
	ContextMax     uint32 `json:"contextMax,omitempty"`
}

type uiErrorDTO struct {
	ID        string `json:"id"`
	Kind      string `json:"kind,omitempty"`
	Message   string `json:"message"`
	Stack     string `json:"stack,omitempty"`
	Library   string `json:"library,omitempty"`
	Context   string `json:"context,omitempty"`
	ChatID    string `json:"chatId,omitempty"`
	Route     string `json:"route,omitempty"`
	UserAgent string `json:"userAgent,omitempty"`
	Timestamp string `json:"timestamp"`
}

type uiErrorSummaryDTO struct {
	Count           int          `json:"count"`
	Errors          []uiErrorDTO `json:"errors"`
	Summary         string       `json:"summary"`
	SuggestedPrompt string       `json:"suggestedPrompt"`
}

type uiErrorListResponse struct {
	Errors []uiErrorDTO `json:"errors"`
}

type submitResultDTO struct {
	Output      string          `json:"output,omitempty"`
	Tools       []toolDTO       `json:"tools,omitempty"`
	Context     contextDTO      `json:"context"`
	Provider    *providerDTO    `json:"provider,omitempty"`
	TurnSummary *turnSummaryDTO `json:"turnSummary,omitempty"`
}

type turnSummaryDTO struct {
	ChangedFiles []turnChangedFileDTO `json:"changedFiles,omitempty"`
	GitDiff      string               `json:"gitDiff,omitempty"`
	Truncated    bool                 `json:"truncated,omitempty"`
	Error        string               `json:"error,omitempty"`
}

type turnChangedFileDTO struct {
	Path    string `json:"path"`
	Status  string `json:"status,omitempty"`
	Added   int    `json:"added,omitempty"`
	Removed int    `json:"removed,omitempty"`
}

func (s *Server) handleRuntimePprof(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(s.cfg.RuntimePprofToken) == "" || bearerToken(r) != strings.TrimSpace(s.cfg.RuntimePprofToken) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	suffix := strings.TrimPrefix(r.URL.Path, "/admin/runtime/debug/pprof")
	switch suffix {
	case "", "/":
		httppprof.Index(w, r)
	case "/cmdline":
		httppprof.Cmdline(w, r)
	case "/profile":
		httppprof.Profile(w, r)
	case "/symbol":
		httppprof.Symbol(w, r)
	case "/trace":
		httppprof.Trace(w, r)
	default:
		httppprof.Handler(strings.TrimPrefix(suffix, "/")).ServeHTTP(w, r)
	}
}

func withRuntimeAPICORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-TasteCode-Confirm")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Vary", "Origin")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withPairingAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || r.Method == http.MethodOptions || isPairingPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if !s.requiresPairingAuth(r) {
			next.ServeHTTP(w, r)
			return
		}
		if !s.validPairingToken(bearerToken(r)) && !s.validRuntimeAuthToken(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "runtime pairing token or signed-in session required"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isPairingPath(path string) bool {
	return path == "/api/pairing" || path == "/api/pairing/verify" || path == "/api/health" || path == "/api/gateway/status" || strings.HasPrefix(path, "/api/auth/")
}

func (s *Server) requiresPairingAuth(r *http.Request) bool {
	if s.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Required {
		return true
	}
	if s.cfg.RequirePairingAuth {
		return true
	}
	if envBool("TASTECODE_REQUIRE_PAIRING_AUTH") {
		return true
	}
	publicURL := strings.TrimSpace(firstNonEmpty(s.cfg.PublicBaseURL, os.Getenv("TASTECODE_PUBLIC_BASE_URL"), os.Getenv("TASTECODE_CLOUDFLARE_URL")))
	if publicURL != "" && sameRequestHost(r, publicURL) {
		return true
	}
	return isCloudflareForwardedRequest(r)
}

func bearerToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) < len("Bearer ") || !strings.EqualFold(auth[:len("Bearer ")], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(auth[len("Bearer "):])
}

func (s *Server) validPairingToken(token string) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}
	s.pairingMu.Lock()
	defer s.pairingMu.Unlock()
	now := time.Now()
	for existing, expires := range s.pairedTokens {
		if now.After(expires) {
			delete(s.pairedTokens, existing)
			continue
		}
		if existing == token {
			return true
		}
	}
	return token == s.pairingToken && now.Before(s.pairingExpires)
}

func (s *Server) handleWorkspaces(w http.ResponseWriter, r *http.Request) {
	registry := newWorkspaceRegistry(s.userSettingsDir())
	switch r.Method {
	case http.MethodGet:
		workspaces, err := registry.List()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, workspacesResponse{Workspaces: workspaces})
	case http.MethodPost:
		var req workspaceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		entry, workspaces, err := registry.Upsert(req.Name, req.Path)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, workspacesResponse{Workspace: entry, Workspaces: workspaces})
	case http.MethodDelete:
		var req workspaceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		entry, workspaces, removed, err := registry.Remove(req.Path)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if !removed {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "workspace not found"})
			return
		}
		writeJSON(w, http.StatusOK, workspacesResponse{Workspace: entry, Workspaces: workspaces})
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost+", "+http.MethodDelete)
	}
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.settingsResponse())
	case http.MethodPost, http.MethodPut:
		var req settingsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		if req.WebUI == nil && req.PermissionMode == nil && req.RawJSON == nil && req.Settings == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "webUI settings, permissionMode, rawJson, or settings is required"})
			return
		}
		if req.RawJSON != nil {
			if err := s.saveRawSettings(*req.RawJSON, req.SettingsScope); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, s.settingsResponse())
			return
		}
		if req.Settings != nil {
			view, err := config.SaveWorkspaceSettingsPatch(s.cfg.CWD, config.WorkspaceSettingsPatch{Settings: *req.Settings})
			if err != nil {
				if validation, ok := err.(*config.WorkspaceSettingsValidationError); ok {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": validation.Error(), "fields": validation.Fields})
					return
				}
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, s.settingsResponseFromWorkspaceView(view))
			return
		}
		if req.WebUI != nil {
			next := normalizeWebUISettings(*req.WebUI)
			if err := config.SetWebUIInSettings(s.cfg.CWD, next); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			s.cfg.Settings = next
		}
		if req.PermissionMode != nil {
			next, err := config.ParsePermissionMode(strings.TrimSpace(*req.PermissionMode))
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if err := config.SetPermissionModeInSettings(s.cfg.CWD, next); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			if s.cfg.SetPermissionMode != nil {
				if err := s.cfg.SetPermissionMode(next); err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
					return
				}
			}
			s.cfg.PermissionMode = next.String()
		}
		writeJSON(w, http.StatusOK, s.settingsResponse())
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost+", "+http.MethodPut)
	}
}

func (s *Server) handleSessionPersistence(w http.ResponseWriter, r *http.Request) {
	workspaceRoot, workspaceOK := s.requestChatHistoryWorkspaceRoot(r)
	if !workspaceOK {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspace root is invalid"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.sessionPersistenceStatus(r.Context(), workspaceRoot))
	case http.MethodPost:
		var req sessionPersistenceActionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		resp, err := s.runSessionPersistenceAction(r.Context(), workspaceRoot, req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, resp)
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
	}
}

func (s *Server) handleTailnetStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	status := tailnetpkg.DisabledStatus()
	if s.cfg.TailnetStatus != nil {
		status = s.cfg.TailnetStatus()
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleTailnetDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	admin, ok := s.tailnetAdminOrUnavailable(w)
	if !ok {
		return
	}
	devices, err := admin.ListDeviceViews(r.Context())
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

func (s *Server) handleTailnetDevice(w http.ResponseWriter, r *http.Request) {
	parts := splitTailnetPath(strings.TrimPrefix(r.URL.Path, "/api/tailscale/devices/"))
	if len(parts) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "device ID is required"})
		return
	}
	deviceID := parts[0]
	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			admin, ok := s.tailnetAdminOrUnavailable(w)
			if !ok {
				return
			}
			device, err := admin.GetDeviceView(r.Context(), deviceID)
			if err != nil {
				writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
				return
			}
			writeJSON(w, http.StatusOK, device)
		case http.MethodDelete:
			s.handleTailnetDeleteDevice(w, r, deviceID)
		default:
			methodNotAllowed(w, http.MethodGet+", "+http.MethodDelete)
		}
		return
	}
	if len(parts) != 2 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "tailscale device action not found"})
		return
	}
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		methodNotAllowed(w, http.MethodPost+", "+http.MethodPut)
		return
	}
	switch parts[1] {
	case "authorized":
		s.handleTailnetSetDeviceAuthorized(w, r, deviceID)
	case "name":
		s.handleTailnetRenameDevice(w, r, deviceID)
	case "tags":
		s.handleTailnetSetDeviceTags(w, r, deviceID)
	case "key":
		s.handleTailnetSetDeviceKey(w, r, deviceID)
	case "routes":
		s.handleTailnetSetDeviceRoutes(w, r, deviceID)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "tailscale device action not found"})
	}
}

func (s *Server) handleTailnetSetDeviceAuthorized(w http.ResponseWriter, r *http.Request, deviceID string) {
	var req tailnetDeviceAuthorizedRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if req.Authorized == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "authorized is required"})
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:set-device-authorized") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.SetDeviceAuthorized(r.Context(), deviceID, *req.Authorized); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleTailnetDeleteDevice(w http.ResponseWriter, r *http.Request, deviceID string) {
	req := tailnetConfirmationRequest{}
	if !decodeOptionalTailnetJSON(w, r, &req) {
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:delete-device") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.DeleteDevice(r.Context(), deviceID); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleTailnetRenameDevice(w http.ResponseWriter, r *http.Request, deviceID string) {
	var req tailnetRenameDeviceRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:rename-device") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.RenameDevice(r.Context(), deviceID, req.Name); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleTailnetSetDeviceTags(w http.ResponseWriter, r *http.Request, deviceID string) {
	var req tailnetSetDeviceTagsRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if req.Tags == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tags is required"})
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:set-device-tags") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.SetDeviceTags(r.Context(), deviceID, *req.Tags); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleTailnetSetDeviceKey(w http.ResponseWriter, r *http.Request, deviceID string) {
	var req tailnetSetDeviceKeyRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if req.KeyExpiryDisabled == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "keyExpiryDisabled is required"})
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:set-device-key") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.SetDeviceKeyExpiryDisabled(r.Context(), deviceID, *req.KeyExpiryDisabled); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleTailnetSetDeviceRoutes(w http.ResponseWriter, r *http.Request, deviceID string) {
	var req tailnetSetDeviceRoutesRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if req.Routes == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "routes is required"})
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:set-device-routes") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.SetDeviceSubnetRoutes(r.Context(), deviceID, *req.Routes); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleTailnetUsers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	admin, ok := s.tailnetAdminOrUnavailable(w)
	if !ok {
		return
	}
	users, err := admin.ListUserViews(r.Context())
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) handleTailnetUser(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	admin, ok := s.tailnetAdminOrUnavailable(w)
	if !ok {
		return
	}
	userID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/tailscale/users/"), "/")
	if userID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user ID is required"})
		return
	}
	user, err := admin.GetUserView(r.Context(), userID)
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) handleTailnetKeys(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		admin, ok := s.tailnetAdminOrUnavailable(w)
		if !ok {
			return
		}
		all := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("all")), "true") || r.URL.Query().Get("all") == "1"
		keys, err := admin.ListKeyViews(r.Context(), all)
		if err != nil {
			writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
	case http.MethodPost:
		s.handleTailnetCreateAuthKey(w, r)
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
		return
	}
}

func (s *Server) handleTailnetKey(w http.ResponseWriter, r *http.Request) {
	keyID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/tailscale/keys/"), "/")
	if keyID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "key ID is required"})
		return
	}
	if r.Method != http.MethodDelete {
		methodNotAllowed(w, http.MethodDelete)
		return
	}
	req := tailnetConfirmationRequest{}
	if !decodeOptionalTailnetJSON(w, r, &req) {
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:delete-auth-key") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.DeleteKey(r.Context(), keyID); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleTailnetCreateAuthKey(w http.ResponseWriter, r *http.Request) {
	var req tailnetCreateAuthKeyRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:create-auth-key") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	key, err := writer.CreateAuthKeyView(r.Context(), tailnetpkg.AuthKeyCreateRequest{
		Description:   req.Description,
		ExpirySeconds: req.ExpirySeconds,
		Reusable:      req.Reusable,
		Ephemeral:     req.Ephemeral,
		Preauthorized: req.Preauthorized,
		Tags:          req.Tags,
	})
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, key)
}

func (s *Server) handleTailnetPolicy(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		admin, ok := s.tailnetAdminOrUnavailable(w)
		if !ok {
			return
		}
		policy, err := admin.GetRawPolicy(r.Context())
		if err != nil {
			writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
			return
		}
		writeJSON(w, http.StatusOK, policy)
	case http.MethodPut:
		s.handleTailnetSetPolicy(w, r)
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPut)
		return
	}
}

func (s *Server) handleTailnetSetPolicy(w http.ResponseWriter, r *http.Request) {
	var req tailnetSetPolicyRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:set-policy") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.SetRawPolicy(r.Context(), req.HuJSON, req.ETag); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleTailnetPolicyPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	admin, ok := s.tailnetAdminOrUnavailable(w)
	if !ok {
		return
	}
	policy, err := admin.GetRawPolicy(r.Context())
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	devices, err := admin.ListDeviceViews(r.Context())
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	options := s.cfg.TailnetPolicyPreview
	if len(options.RequiredTags) == 0 {
		options.RequiredTags = s.cfg.TailnetPolicyTags
	}
	preview := tailnetpkg.PreviewPolicyWithOptions(policy, devices, options)
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handleTailnetSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	admin, ok := s.tailnetAdminOrUnavailable(w)
	if !ok {
		return
	}
	settings, err := admin.GetTailnetSettings(r.Context())
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) tailnetAdminOrUnavailable(w http.ResponseWriter) (tailnetpkg.AdminReader, bool) {
	if s.cfg.TailnetAdmin == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "tailscale admin API is not configured"})
		return nil, false
	}
	return s.cfg.TailnetAdmin, true
}

func (s *Server) tailnetAdminWriterOrUnavailable(w http.ResponseWriter) (tailnetpkg.AdminWriter, bool) {
	if s.cfg.TailnetAdmin == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "tailscale admin API is not configured"})
		return nil, false
	}
	writer, ok := s.cfg.TailnetAdmin.(tailnetpkg.AdminWriter)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "tailscale admin API write mode is not configured"})
		return nil, false
	}
	return writer, true
}

func safeTailnetError(err error) string {
	if err == nil {
		return ""
	}
	return tailnetpkg.SafeAdminErrorMessage(err)
}

func tailnetErrorHTTPStatus(err error) int {
	status := tailnetpkg.AdminErrorHTTPStatus(err)
	if status == http.StatusOK {
		return http.StatusOK
	}
	if status >= http.StatusBadRequest && status < http.StatusInternalServerError {
		return status
	}
	return http.StatusBadGateway
}

const tailnetConfirmationHeader = "X-TasteCode-Confirm"

type tailnetConfirmationRequest struct {
	Confirm      string `json:"confirm,omitempty"`
	Confirmation string `json:"confirmation,omitempty"`
}

func (r tailnetConfirmationRequest) confirmation() string {
	if strings.TrimSpace(r.Confirm) != "" {
		return r.Confirm
	}
	return r.Confirmation
}

type tailnetDeviceAuthorizedRequest struct {
	tailnetConfirmationRequest
	Authorized *bool `json:"authorized"`
}

type tailnetRenameDeviceRequest struct {
	tailnetConfirmationRequest
	Name string `json:"name"`
}

type tailnetSetDeviceTagsRequest struct {
	tailnetConfirmationRequest
	Tags *[]string `json:"tags"`
}

type tailnetSetDeviceKeyRequest struct {
	tailnetConfirmationRequest
	KeyExpiryDisabled *bool `json:"keyExpiryDisabled"`
}

type tailnetSetDeviceRoutesRequest struct {
	tailnetConfirmationRequest
	Routes *[]string `json:"routes"`
}

type tailnetCreateAuthKeyRequest struct {
	tailnetConfirmationRequest
	Description   string   `json:"description"`
	ExpirySeconds int64    `json:"expirySeconds"`
	Reusable      bool     `json:"reusable"`
	Ephemeral     bool     `json:"ephemeral"`
	Preauthorized bool     `json:"preauthorized"`
	Tags          []string `json:"tags"`
}

type tailnetSetPolicyRequest struct {
	tailnetConfirmationRequest
	HuJSON string `json:"hujson"`
	ETag   string `json:"etag"`
}

func decodeTailnetJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	if err := json.NewDecoder(r.Body).Decode(out); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return false
	}
	return true
}

func decodeOptionalTailnetJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	if r.Body == nil {
		return true
	}
	err := json.NewDecoder(r.Body).Decode(out)
	if err == nil || err == io.EOF {
		return true
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
	return false
}

func requireTailnetConfirmation(w http.ResponseWriter, r *http.Request, bodyConfirmation string, expected string) bool {
	confirmation := strings.TrimSpace(r.Header.Get(tailnetConfirmationHeader))
	if confirmation == "" {
		confirmation = strings.TrimSpace(bodyConfirmation)
	}
	if confirmation == expected {
		return true
	}
	writeJSON(w, http.StatusPreconditionRequired, map[string]string{
		"error":        "explicit tailscale mutation confirmation is required",
		"confirmation": expected,
	})
	return false
}

func splitTailnetPath(path string) []string {
	raw := strings.Split(strings.Trim(path, "/"), "/")
	parts := make([]string, 0, len(raw))
	for _, part := range raw {
		part = strings.TrimSpace(part)
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func (s *Server) handleSettingsValidate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req settingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	raw := ""
	if req.RawJSON != nil {
		raw = *req.RawJSON
	} else {
		settings := map[string]interface{}{}
		if req.WebUI != nil {
			settings["webUI"] = req.WebUI
		}
		if req.PermissionMode != nil {
			settings["permissionMode"] = *req.PermissionMode
		}
		data, err := json.Marshal(settings)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		raw = string(data)
	}
	errors := config.ValidateSettingsJSON(raw)
	writeJSON(w, http.StatusOK, settingsValidationResponse{OK: len(errors) == 0, Errors: errors})
}

func (s *Server) handleSettingsReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req settingsRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	targetDir, err := s.settingsDirForScope(req.SettingsScope)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if _, _, err := config.WriteSettingsJSON(targetDir, config.DefaultSettingsJSON); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.cfg.Settings = config.DefaultWebUIConfig()
	s.cfg.PermissionMode = config.PermissionDangerFullAccess.String()
	if s.cfg.SetPermissionMode != nil {
		if err := s.cfg.SetPermissionMode(config.PermissionDangerFullAccess); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, s.settingsResponse())
}

func (s *Server) settingsResponse() settingsResponse {
	var view *config.WorkspaceSettingsView
	if loaded, err := config.LoadWorkspaceSettingsView(s.cfg.CWD); err == nil {
		view = loaded
	}
	return s.settingsResponseFromWorkspaceView(view)
}

func (s *Server) settingsResponseFromWorkspaceView(view *config.WorkspaceSettingsView) settingsResponse {
	resp := settingsResponse{
		WebUI:          normalizeWebUISettings(s.cfg.Settings),
		PermissionMode: s.currentPermissionMode(),
		Secrets:        map[string]config.SecretState{},
		SchemaVersion:  config.WorkspaceSettingsSchemaVersion,
	}
	if view != nil {
		resp.Settings = view.Settings
		resp.Secrets = view.Secrets
		resp.RestartRequired = view.RestartRequired
		resp.SchemaVersion = view.SchemaVersion
		resp.ParseError = view.ParseError
	}
	if path, raw, err := config.ReadSettingsJSON(s.cfg.CWD); err == nil {
		resp.ProjectSettingsPath = filepath.ToSlash(path)
		redactedRaw := config.RedactWorkspaceSettingsJSON(raw)
		resp.ProjectRawJSON = redactedRaw
		resp.SettingsPath = resp.ProjectSettingsPath
		resp.RawJSON = redactedRaw
		resp.ValidationErrors = config.ValidateSettingsJSON(raw)
	} else if view != nil {
		resp.SettingsPath = filepath.ToSlash(view.SettingsPath)
		resp.RawJSON = config.RedactWorkspaceSettingsJSON(view.RawJSON)
	}
	if path, raw, err := config.ReadSettingsJSON(s.userSettingsDir()); err == nil {
		resp.UserSettingsPath = filepath.ToSlash(path)
		resp.UserRawJSON = config.RedactWorkspaceSettingsJSON(raw)
	}
	return resp
}

func (s *Server) saveRawSettings(raw string, scope string) error {
	var settings map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return fmt.Errorf("parse settings: %w", err)
	}
	targetDir, err := s.settingsDirForScope(scope)
	if err != nil {
		return err
	}
	nextSettings := s.cfg.Settings
	if webRaw, ok := settings["webUI"]; ok {
		var web config.WebUIConfig
		data, _ := json.Marshal(webRaw)
		if err := json.Unmarshal(data, &web); err != nil {
			return fmt.Errorf("parse webUI settings: %w", err)
		}
		nextSettings = normalizeWebUISettings(web)
	}
	var nextMode *config.PermissionMode
	if rawMode, ok := settings["permissionMode"]; ok {
		modeText, ok := rawMode.(string)
		if !ok {
			return fmt.Errorf("permissionMode must be a string")
		}
		next, err := config.ParsePermissionMode(modeText)
		if err != nil {
			return err
		}
		nextMode = &next
	}
	if errors := config.ValidateSettingsMap(settings); len(errors) > 0 {
		return fmt.Errorf("settings validation failed: %s", formatSettingsValidationErrors(errors))
	}
	if _, _, err := config.WriteSettingsJSON(targetDir, raw); err != nil {
		return err
	}
	s.cfg.Settings = nextSettings
	if nextMode != nil {
		if s.cfg.SetPermissionMode != nil {
			if err := s.cfg.SetPermissionMode(*nextMode); err != nil {
				return err
			}
		}
		s.cfg.PermissionMode = nextMode.String()
	}
	return nil
}

func formatSettingsValidationErrors(errors []config.SettingsValidationError) string {
	parts := make([]string, 0, len(errors))
	for _, err := range errors {
		if strings.TrimSpace(err.Field) == "" {
			parts = append(parts, err.Message)
			continue
		}
		parts = append(parts, err.Field+": "+err.Message)
	}
	return strings.Join(parts, "; ")
}

func (s *Server) settingsDirForScope(scope string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "", "project", "workspace":
		return strings.TrimSpace(s.cfg.CWD), nil
	case "user", "global":
		return s.userSettingsDir(), nil
	default:
		return "", fmt.Errorf("unknown settings scope: %s", scope)
	}
}

func (s *Server) userSettingsDir() string {
	return webUIConfigHome(s.cfg.ConfigHome)
}

func (s *Server) currentPermissionMode() string {
	mode, err := config.ParsePermissionMode(s.cfg.PermissionMode)
	if err != nil {
		return config.PermissionDangerFullAccess.String()
	}
	return mode.String()
}

func (s *Server) sessionPersistenceConfig(workspaceRoot string) config.SessionPersistenceConfig {
	cfg := config.DefaultSessionPersistenceConfig()
	loader := config.NewConfigLoader(workspaceRoot, s.userSettingsDir())
	if loaded, err := loader.Load(); err == nil {
		cfg = loaded.FeatureConfig.SessionPersistence
	}
	if strings.TrimSpace(cfg.Backend) == "" {
		cfg.Backend = config.DefaultSessionPersistenceBackend
	}
	if strings.TrimSpace(cfg.SQLitePath) == "" {
		cfg.SQLitePath = config.DefaultSessionPersistenceSQLitePath
	}
	if strings.TrimSpace(cfg.PostgresDsnEnv) == "" {
		cfg.PostgresDsnEnv = config.DefaultSessionPersistencePostgresDsnEnv
	}
	return cfg
}

func (s *Server) sessionPersistenceStatus(ctx context.Context, workspaceRoot string) sessionPersistenceStatusResponse {
	return s.sessionPersistenceStatusForSQLitePath(ctx, workspaceRoot, "")
}

func (s *Server) sessionPersistenceStatusForSQLitePath(ctx context.Context, workspaceRoot string, sqlitePath string) sessionPersistenceStatusResponse {
	cfg := s.sessionPersistenceConfig(workspaceRoot)
	resolver := configured.NewResolver(cfg, workspaceRoot)
	if strings.TrimSpace(sqlitePath) == "" {
		sqlitePath = resolver.SQLitePath(workspaceRoot)
	}
	resp := sessionPersistenceStatusResponse{
		Backend:            cfg.NormalizedBackend(),
		WorkspaceRoot:      filepath.ToSlash(workspaceRoot),
		SQLitePath:         filepath.ToSlash(sqlitePath),
		PostgresDsnEnv:     strings.TrimSpace(cfg.PostgresDsnEnv),
		PostgresConfigured: strings.TrimSpace(os.Getenv(strings.TrimSpace(cfg.PostgresDsnEnv))) != "",
	}
	resp.JSONLSessions, resp.JSONLError = countSessionRepository(ctx, func() (persist.Repository, func(), error) {
		repo, err := jsonlsession.FromCwd(workspaceRoot)
		return repo, nil, err
	}, workspaceRoot)
	if sqlitePath == ":memory:" {
		resp.SQLiteError = "sqlite status is unavailable for :memory:"
	} else if _, err := os.Stat(sqlitePath); err == nil {
		resp.SQLiteSessions, resp.SQLiteError = countSessionRepository(ctx, func() (persist.Repository, func(), error) {
			repo, err := sqlitesession.Open(sqlitePath, workspaceRoot)
			if err != nil {
				return nil, nil, err
			}
			return repo, func() { _ = repo.Close() }, nil
		}, workspaceRoot)
	} else if err != nil && !os.IsNotExist(err) {
		resp.SQLiteError = err.Error()
	}
	switch resp.Backend {
	case persist.BackendJSONL:
		resp.ActiveSessions = resp.JSONLSessions
		resp.ActiveError = resp.JSONLError
	case persist.BackendSQLite:
		resp.ActiveSessions = resp.SQLiteSessions
		resp.ActiveError = resp.SQLiteError
	case persist.BackendPostgres:
		if !resp.PostgresConfigured {
			resp.ActiveError = fmt.Sprintf("%s is not set", resp.PostgresDsnEnv)
		}
	default:
		resp.ActiveError = fmt.Sprintf("unsupported session persistence backend %q", resp.Backend)
	}
	return resp
}

func countSessionRepository(ctx context.Context, open func() (persist.Repository, func(), error), workspaceRoot string) (int, string) {
	repo, closeRepo, err := open()
	if closeRepo != nil {
		defer closeRepo()
	}
	if err != nil {
		return 0, err.Error()
	}
	summaries, err := repo.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: workspaceRoot})
	if err != nil {
		return 0, err.Error()
	}
	return len(summaries), ""
}

func (s *Server) runSessionPersistenceAction(ctx context.Context, workspaceRoot string, req sessionPersistenceActionRequest) (sessionPersistenceActionResponse, error) {
	cfg := s.sessionPersistenceConfig(workspaceRoot)
	sqlitePath := sessionPersistenceSQLitePath(workspaceRoot, cfg, req.SQLitePath)
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "migrate", "migrate-jsonl-to-sqlite", "jsonl-to-sqlite":
		jsonlRepo, err := jsonlsession.FromCwd(workspaceRoot)
		if err != nil {
			return sessionPersistenceActionResponse{}, err
		}
		sqliteRepo, err := sqlitesession.Open(sqlitePath, workspaceRoot)
		if err != nil {
			return sessionPersistenceActionResponse{}, err
		}
		defer sqliteRepo.Close()
		result, err := sqliteRepo.ImportFrom(ctx, jsonlRepo, workspaceRoot)
		if err != nil {
			return sessionPersistenceActionResponse{}, err
		}
		return sessionPersistenceActionResponse{
			Kind:          "session_migration",
			Action:        "migrate-jsonl-to-sqlite",
			WorkspaceRoot: filepath.ToSlash(workspaceRoot),
			From:          persist.BackendJSONL,
			To:            persist.BackendSQLite,
			SQLitePath:    filepath.ToSlash(sqlitePath),
			Imported:      result.Imported,
			Skipped:       result.Skipped,
			Sources:       result.Sources,
			Status:        s.sessionPersistenceStatusForSQLitePath(ctx, workspaceRoot, sqlitePath),
		}, nil
	case "restore", "restore-jsonl", "restore-sqlite-to-jsonl", "sqlite-to-jsonl":
		sqliteRepo, err := sqlitesession.Open(sqlitePath, workspaceRoot)
		if err != nil {
			return sessionPersistenceActionResponse{}, err
		}
		defer sqliteRepo.Close()
		jsonlRepo, err := jsonlsession.FromCwd(workspaceRoot)
		if err != nil {
			return sessionPersistenceActionResponse{}, err
		}
		result, err := persist.CopySnapshots(ctx, sqliteRepo, jsonlRepo, workspaceRoot, persist.BackendJSONL)
		if err != nil {
			return sessionPersistenceActionResponse{}, err
		}
		return sessionPersistenceActionResponse{
			Kind:          "session_restore_jsonl",
			Action:        "restore-sqlite-to-jsonl",
			WorkspaceRoot: filepath.ToSlash(workspaceRoot),
			From:          persist.BackendSQLite,
			To:            persist.BackendJSONL,
			SQLitePath:    filepath.ToSlash(sqlitePath),
			Imported:      result.Imported,
			Skipped:       result.Skipped,
			Status:        s.sessionPersistenceStatusForSQLitePath(ctx, workspaceRoot, sqlitePath),
		}, nil
	default:
		return sessionPersistenceActionResponse{}, fmt.Errorf("action must be migrate-jsonl-to-sqlite or restore-sqlite-to-jsonl")
	}
}

func sessionPersistenceSQLitePath(workspaceRoot string, cfg config.SessionPersistenceConfig, override string) string {
	override = strings.TrimSpace(override)
	if override != "" {
		return resolveWebUIPath(workspaceRoot, override)
	}
	return configured.NewResolver(cfg, workspaceRoot).SQLitePath(workspaceRoot)
}

func (s *Server) requestWorkspaceRoot(r *http.Request) string {
	root := ""
	if r != nil {
		root = firstNonEmpty(
			r.URL.Query().Get("workspaceRoot"),
			r.URL.Query().Get("cwd"),
		)
	}
	root = firstNonEmpty(root, strings.TrimSpace(s.cfg.CWD))
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	if info, err := os.Stat(root); err == nil && info.IsDir() {
		return filepath.Clean(root)
	}
	return strings.TrimSpace(s.cfg.CWD)
}

func (s *Server) requestChatHistoryWorkspaceRoot(r *http.Request) (string, bool) {
	root := ""
	explicit := false
	if r != nil {
		root = firstNonEmpty(
			r.URL.Query().Get("workspaceRoot"),
			r.URL.Query().Get("cwd"),
		)
		explicit = strings.TrimSpace(root) != ""
	}
	root = firstNonEmpty(root, strings.TrimSpace(s.cfg.CWD))
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	if info, err := os.Stat(root); err == nil && info.IsDir() {
		return filepath.Clean(root), true
	}
	if explicit {
		return filepath.Clean(root), false
	}
	return strings.TrimSpace(s.cfg.CWD), false
}

func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, s.providersResponse())
}

func (s *Server) handleProviderModelProfiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	workspaceRoot := s.requestWorkspaceRoot(r)
	settings, err := loadProviderModelSettings(workspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	profiles := make([]providerModelProfileDTO, 0, len(settings))
	for id, raw := range settings {
		profile := providerModelProfileFromSettings(id, raw)
		if profile.ID != "" {
			profiles = append(profiles, profile)
		}
	}
	sort.Slice(profiles, func(i, j int) bool { return profiles[i].ID < profiles[j].ID })
	writeJSON(w, http.StatusOK, providerModelProfilesResponse{Models: profiles})
}

func (s *Server) handleProviderModelProfile(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/providers/model-profiles/")
	id = strings.Trim(strings.TrimSpace(id), "/")
	if unescaped, err := url.PathUnescape(id); err == nil {
		id = strings.TrimSpace(unescaped)
	}
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model profile id is required"})
		return
	}
	switch r.Method {
	case http.MethodPut:
		s.handleProviderModelProfilePut(w, r, id)
	case http.MethodDelete:
		s.handleProviderModelProfileDelete(w, r, id)
	default:
		methodNotAllowed(w, http.MethodPut+", "+http.MethodDelete)
	}
}

func (s *Server) handleProviderModelProfilePut(w http.ResponseWriter, r *http.Request, id string) {
	var req providerModelProfileDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	req.ID = id
	req.Provider = strings.TrimSpace(req.Provider)
	req.Model = strings.TrimSpace(req.Model)
	if req.Provider == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider is required"})
		return
	}
	if req.Model == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model is required"})
		return
	}
	if req.CompactContextWindow > 0 && req.ContextWindow > 0 && req.CompactContextWindow > req.ContextWindow {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "compactContextWindow must be less than or equal to contextWindow"})
		return
	}
	workspaceRoot := s.requestWorkspaceRoot(r)
	settings, err := readWorkspaceSettingsMap(workspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	models, _ := settings["models"].(map[string]interface{})
	if models == nil {
		models = map[string]interface{}{}
		settings["models"] = models
	}
	models[id] = providerModelProfileSettingsMap(req)
	if err := writeWorkspaceSettingsMap(workspaceRoot, settings); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, req)
}

func (s *Server) handleProviderModelProfileDelete(w http.ResponseWriter, r *http.Request, id string) {
	workspaceRoot := s.requestWorkspaceRoot(r)
	settings, err := readWorkspaceSettingsMap(workspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	models, _ := settings["models"].(map[string]interface{})
	if models != nil {
		delete(models, id)
	}
	if err := writeWorkspaceSettingsMap(workspaceRoot, settings); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

func loadProviderModelSettings(workspaceRoot string) (map[string]interface{}, error) {
	settings, err := readWorkspaceSettingsMap(workspaceRoot)
	if err != nil {
		return nil, err
	}
	models, _ := settings["models"].(map[string]interface{})
	if models == nil {
		models = map[string]interface{}{}
	}
	return models, nil
}

func readWorkspaceSettingsMap(workspaceRoot string) (map[string]interface{}, error) {
	configDir := filepath.Join(workspaceRoot, ".tastecode")
	settingsPath := filepath.Join(configDir, "settings.json")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return nil, fmt.Errorf("create settings dir: %w", err)
	}
	settings := map[string]interface{}{}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return settings, nil
		}
		return nil, fmt.Errorf("read settings: %w", err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return settings, nil
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return nil, fmt.Errorf("parse settings: %w", err)
	}
	return settings, nil
}

func writeWorkspaceSettingsMap(workspaceRoot string, settings map[string]interface{}) error {
	configDir := filepath.Join(workspaceRoot, ".tastecode")
	settingsPath := filepath.Join(configDir, "settings.json")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return fmt.Errorf("create settings dir: %w", err)
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(settingsPath, data, 0644); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}
	return nil
}

func providerModelProfileFromSettings(id string, raw interface{}) providerModelProfileDTO {
	obj, ok := raw.(map[string]interface{})
	if !ok {
		return providerModelProfileDTO{}
	}
	profile := providerModelProfileDTO{ID: strings.TrimSpace(id)}
	profile.Provider = stringFromMap(obj, "provider")
	profile.Model = stringFromMap(obj, "model")
	profile.Capabilities = stringsFromMap(obj, "capabilities")
	profile.Responsibilities = stringsFromMap(obj, "responsibilities")
	profile.Quality = intFromMap(obj, "quality")
	profile.Speed = intFromMap(obj, "speed")
	profile.Cost = intFromMap(obj, "cost")
	profile.ContextWindow = uint32FromMap(obj, "contextWindow", "context_window")
	profile.CompactContextWindow = uint32FromMap(obj, "compactContextWindow", "compact_context_window")
	profile.MaxOutputTokens = uint32FromMap(obj, "maxOutputTokens", "max_output_tokens")
	if enabled, ok := obj["enabled"].(bool); ok {
		profile.Enabled = &enabled
	}
	return profile
}

func providerModelProfileSettingsMap(profile providerModelProfileDTO) map[string]interface{} {
	out := map[string]interface{}{
		"provider": profile.Provider,
		"model":    profile.Model,
	}
	if len(profile.Capabilities) > 0 {
		out["capabilities"] = trimNonEmptyStrings(profile.Capabilities)
	}
	if len(profile.Responsibilities) > 0 {
		out["responsibilities"] = trimNonEmptyStrings(profile.Responsibilities)
	}
	if profile.Quality != 0 {
		out["quality"] = profile.Quality
	}
	if profile.Speed != 0 {
		out["speed"] = profile.Speed
	}
	if profile.Cost != 0 {
		out["cost"] = profile.Cost
	}
	if profile.ContextWindow != 0 {
		out["contextWindow"] = profile.ContextWindow
	}
	if profile.CompactContextWindow != 0 {
		out["compactContextWindow"] = profile.CompactContextWindow
	}
	if profile.MaxOutputTokens != 0 {
		out["maxOutputTokens"] = profile.MaxOutputTokens
	}
	if profile.Enabled != nil {
		out["enabled"] = *profile.Enabled
	}
	return out
}

func stringFromMap(obj map[string]interface{}, key string) string {
	if value, ok := obj[key].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func stringsFromMap(obj map[string]interface{}, key string) []string {
	values, ok := obj[key].([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if s, ok := value.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func trimNonEmptyStrings(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func intFromMap(obj map[string]interface{}, key string) int {
	switch value := obj[key].(type) {
	case float64:
		return int(value)
	case json.Number:
		if n, err := value.Int64(); err == nil {
			return int(n)
		}
	}
	return 0
}

func uint32FromMap(obj map[string]interface{}, keys ...string) uint32 {
	for _, key := range keys {
		switch value := obj[key].(type) {
		case float64:
			if value > 0 {
				return uint32(value)
			}
		case json.Number:
			if n, err := value.Int64(); err == nil && n > 0 {
				return uint32(n)
			}
		}
	}
	return 0
}

func (s *Server) handleProviderModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
		return
	}
	if r.Method == http.MethodPost {
		s.handleProviderModelsForConfig(w, r)
		return
	}
	if s.cfg.ProviderModels == nil {
		writeJSON(w, http.StatusOK, providerModelsResponse{Models: []string{}, Error: "provider model listing is not configured"})
		return
	}
	models, err := s.cfg.ProviderModels(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, providerModelsResponse{Models: []string{}, Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, providerModelsResponse{Models: uniqueSortedStrings(models)})
}

func (s *Server) handleProviderModelsForConfig(w http.ResponseWriter, r *http.Request) {
	var req providerModelsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, providerModelsResponse{Models: []string{}, Error: fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	req.Type = strings.TrimSpace(req.Type)
	req.BaseURL = strings.TrimSpace(req.BaseURL)
	req.Auth = strings.TrimSpace(req.Auth)
	req.APIKeyEnv = strings.TrimSpace(req.APIKeyEnv)
	req.OpenAIAPI = strings.TrimSpace(req.OpenAIAPI)
	req.OAuthProvider = strings.TrimSpace(req.OAuthProvider)
	req.OAuthTokenEnv = strings.TrimSpace(req.OAuthTokenEnv)
	req.OAuthTokenPath = strings.TrimSpace(req.OAuthTokenPath)
	req.Model = strings.TrimSpace(req.Model)
	if req.BaseURL == "" {
		writeJSON(w, http.StatusBadRequest, providerModelsResponse{Models: []string{}, Error: "provider baseUrl is required"})
		return
	}
	if req.Type == "" {
		req.Type = "openai-compatible"
	}
	endpoint := config.ProviderEndpointConfig{
		Type:           req.Type,
		BaseURL:        req.BaseURL,
		Auth:           req.Auth,
		APIKeyEnv:      req.APIKeyEnv,
		OpenAIAPI:      req.OpenAIAPI,
		OAuthProvider:  req.OAuthProvider,
		OAuthTokenEnv:  req.OAuthTokenEnv,
		OAuthTokenPath: req.OAuthTokenPath,
	}
	timeoutMS := s.cfg.RuntimeConfig.FeatureConfig.HTTPClient.TimeoutMS
	if timeoutMS <= 0 {
		timeoutMS = 8000
	}
	models, err := apipkg.FetchProviderModelsForEndpoint(
		r.Context(),
		endpoint,
		time.Duration(timeoutMS)*time.Millisecond,
	)
	if err != nil {
		writeJSON(w, http.StatusOK, providerModelsResponse{Models: []string{}, Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, providerModelsResponse{Models: uniqueSortedStrings(models)})
}

func (s *Server) handleProviderSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.cfg.SwitchProvider == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider switching is not configured"})
		return
	}
	var req ProviderSwitchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	req.Model = strings.TrimSpace(req.Model)
	req.BaseURL = strings.TrimSpace(req.BaseURL)
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider id is required"})
		return
	}
	result, err := s.cfg.SwitchProvider(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.applyProviderResult(result)
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleCodexOAuthLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.cfg.CodexOAuthLogin == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Codex OAuth login is not configured"})
		return
	}
	result, err := s.cfg.CodexOAuthLogin(r.Context())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) providersResponse() providersResponse {
	choices := []ProviderChoice{}
	if s.cfg.ProviderChoices != nil {
		choices = s.cfg.ProviderChoices()
	}
	active := s.currentProviderResult(choices)
	if len(choices) == 0 && (active.Model != "" || active.Provider != "") {
		choices = append(choices, ProviderChoice{
			ID:                  firstNonEmpty(active.ID, active.Provider, "active"),
			Label:               firstNonEmpty(active.Label, active.Provider, active.ID, "active"),
			Type:                active.Type,
			Provider:            active.Provider,
			Model:               active.Model,
			BaseURL:             active.BaseURL,
			OpenAIAPI:           active.OpenAIAPI,
			Auth:                active.Auth,
			Local:               active.Local,
			ConversationDisplay: active.ConversationDisplay,
			Available:           true,
			Active:              true,
		})
	}
	return providersResponse{
		Providers: choices,
		Active:    active,
	}
}

func (s *Server) currentProviderResult(choices []ProviderChoice) ProviderSwitchResult {
	provider := strings.TrimSpace(s.cfg.Provider)
	model := strings.TrimSpace(s.cfg.Model)
	id := provider
	for _, choice := range choices {
		if choice.Active {
			id = firstNonEmpty(choice.ID, id)
			provider = firstNonEmpty(choice.Provider, provider)
			model = firstNonEmpty(choice.Model, model)
			return ProviderSwitchResult{
				ID:                  id,
				Label:               firstNonEmpty(choice.Label, id),
				Provider:            provider,
				Model:               model,
				BaseURL:             choice.BaseURL,
				OpenAIAPI:           choice.OpenAIAPI,
				Auth:                choice.Auth,
				Local:               choice.Local,
				ConversationDisplay: choice.ConversationDisplay,
			}
		}
	}
	return ProviderSwitchResult{
		ID:       id,
		Label:    provider,
		Provider: provider,
		Model:    model,
	}
}

func (s *Server) applyProviderResult(result ProviderSwitchResult) {
	if model := strings.TrimSpace(result.Model); model != "" {
		s.cfg.Model = model
	}
	if provider := strings.TrimSpace(firstNonEmpty(result.Provider, result.ID, result.Label)); provider != "" {
		s.cfg.Provider = provider
	}
	if result.ContextMax > 0 {
		s.cfg.ContextMax = result.ContextMax
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	status := "ready"
	if strings.TrimSpace(s.cfg.ProviderError) != "" {
		status = "degraded"
	}
	writeJSON(w, http.StatusOK, healthResponse{
		OK:             true,
		Status:         status,
		RuntimeReady:   s.cfg.Submit != nil,
		SessionID:      s.cfg.SessionID,
		Provider:       s.cfg.Provider,
		ProviderHealth: s.cfg.ProviderHealth,
		ProviderError:  s.cfg.ProviderError,
		CWD:            s.cfg.CWD,
		Timestamp:      time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleGatewayStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, s.currentGatewayStatus(r))
}

func (s *Server) handleGatewayProjectAction(w http.ResponseWriter, r *http.Request) {
	projectID, suffix, ok := parseGatewayProjectPath(r.URL.Path)
	if !ok || !strings.HasPrefix(suffix, "superpower") {
		http.NotFound(w, r)
		return
	}
	switch suffix {
	case "superpower":
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		chatID, workspaceRoot := superpowerRequestScope(r, "", "")
		writeJSON(w, http.StatusOK, s.currentProjectSuperpowerState(projectID, chatID, workspaceRoot))
	case "superpower/start":
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		s.handleGatewaySuperpowerStart(w, r, projectID)
	case "superpower/events":
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		s.handleGatewaySuperpowerEvents(w, r, projectID)
	default:
		http.NotFound(w, r)
	}
}

func parseGatewayProjectPath(path string) (string, string, bool) {
	trimmed := strings.TrimPrefix(path, "/api/gateway/projects/")
	parts := strings.SplitN(trimmed, "/", 2)
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return "", "", false
	}
	projectID, err := url.PathUnescape(parts[0])
	if err != nil {
		projectID = parts[0]
	}
	return projectID, strings.Trim(parts[1], "/"), true
}

type gatewaySuperpowerStartRequest struct {
	Skill         string `json:"skill"`
	Args          string `json:"args,omitempty"`
	Mode          string `json:"mode,omitempty"`
	ChatID        string `json:"chatId,omitempty"`
	WorkspaceRoot string `json:"workspaceRoot,omitempty"`
}

func firstNonEmptySuperpowerScope(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func superpowerRequestScope(r *http.Request, bodyChatID, bodyWorkspaceRoot string) (string, string) {
	query := r.URL.Query()
	chatID := strings.TrimSpace(firstNonEmptySuperpowerScope(bodyChatID, query.Get("chatId"), query.Get("chat_id"), r.Header.Get("X-TasteCode-Chat-ID")))
	workspaceRoot := strings.TrimSpace(firstNonEmptySuperpowerScope(bodyWorkspaceRoot, query.Get("workspaceRoot"), query.Get("workspace_root"), r.Header.Get("X-TasteCode-Workspace-Root")))
	return chatID, workspaceRoot
}

func (s *Server) superpowerStatusForScope(chatID, workspaceRoot string) runtimepkg.SuperpowerPublicStatus {
	if s.cfg.SuperpowerStatusForChat != nil {
		return s.cfg.SuperpowerStatusForChat(chatID, workspaceRoot)
	}
	if s.cfg.SuperpowerStatus != nil {
		return s.cfg.SuperpowerStatus()
	}
	return runtimepkg.SuperpowerState{}.PublicStatus()
}

func (s *Server) setSuperpowerForScope(chatID, workspaceRoot string, state runtimepkg.SuperpowerState) bool {
	if s.cfg.SetSuperpowerForChat != nil {
		s.cfg.SetSuperpowerForChat(chatID, workspaceRoot, state)
		return true
	}
	if s.cfg.SetSuperpower != nil {
		s.cfg.SetSuperpower(state)
		return true
	}
	return false
}

func (s *Server) handleGatewaySuperpowerStart(w http.ResponseWriter, r *http.Request, projectID string) {
	if s.cfg.SetSuperpower == nil && s.cfg.SetSuperpowerForChat == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"code":       "superpower_unavailable",
			"message":    "Superpower runtime state is not writable in this server",
			"request_id": r.Header.Get("X-Request-ID"),
		})
		return
	}
	var input gatewaySuperpowerStartRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"code":       "bad_json",
			"message":    "request body must be valid JSON",
			"request_id": r.Header.Get("X-Request-ID"),
		})
		return
	}
	mode := strings.ToLower(strings.TrimSpace(input.Mode))
	skill := strings.ToLower(strings.TrimSpace(input.Skill))
	if skill == "" {
		skill = "brainstorming"
	}
	if skill == "transformer" || skill == "transform" || skill == "auto" || mode == "transform" || mode == "auto" {
		mode = string(runtimepkg.SuperpowerModeTransformer)
		skill = "brainstorming"
	}
	var state runtimepkg.SuperpowerState
	switch {
	case mode == string(runtimepkg.SuperpowerModeTransformer):
		state = runtimepkg.NewTransformerSuperpowerState(input.Args)
	case skill == "brainstorming":
		state = runtimepkg.NewBundledBrainstormingSuperpowerState()
		state.Requirement = strings.TrimSpace(input.Args)
	default:
		writeJSON(w, http.StatusConflict, map[string]any{
			"code":       "superpower_skill_unsupported",
			"message":    "requested Superpower skill is not bundled or supported in v1",
			"request_id": r.Header.Get("X-Request-ID"),
		})
		return
	}
	chatID, workspaceRoot := superpowerRequestScope(r, input.ChatID, input.WorkspaceRoot)
	s.setSuperpowerForScope(chatID, workspaceRoot, state)
	s.publishProjectSuperpowerStatus(projectID, state.PublicStatus())
	writeJSON(w, http.StatusCreated, projectSuperpowerResponse(projectID, state.PublicStatus()))
}

func (s *Server) handleGatewaySuperpowerEvents(w http.ResponseWriter, r *http.Request, projectID string) {
	if _, ok := w.(http.Flusher); !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming is not supported"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Accel-Buffering", "no")

	updates, unsubscribe := s.superpowerHub.Subscribe(projectID)
	defer unsubscribe()
	writeSSEEvent(w, "ready", map[string]any{"project_id": projectID})
	for {
		select {
		case event, ok := <-updates:
			if !ok {
				return
			}
			writeSSEEvent(w, event.Type, event)
		case <-r.Context().Done():
			return
		}
	}
}

func (s *Server) currentProjectSuperpowerState(projectID string, chatID string, workspaceRoot string) map[string]any {
	state := s.superpowerStatusForScope(chatID, workspaceRoot)
	return projectSuperpowerResponse(projectID, state)
}

func projectSuperpowerResponse(projectID string, state runtimepkg.SuperpowerPublicStatus) map[string]any {
	body := map[string]any{}
	data, err := json.Marshal(state)
	if err == nil {
		_ = json.Unmarshal(data, &body)
	}
	body["project_id"] = projectID
	if _, ok := body["status"]; !ok || strings.TrimSpace(fmt.Sprint(body["status"])) == "" {
		body["status"] = string(runtimepkg.SuperpowerStatusInactive)
	}
	if _, ok := body["milestones"]; !ok || body["milestones"] == nil {
		body["milestones"] = map[string]bool{}
	}
	if _, ok := body["available_actions"]; !ok || body["available_actions"] == nil {
		body["available_actions"] = []any{}
	}
	return body
}

func (s *Server) publishProjectSuperpowerStatus(projectID string, state runtimepkg.SuperpowerPublicStatus) {
	if s.superpowerHub == nil {
		return
	}
	s.superpowerHub.Publish(projectID, projectSuperpowerResponse(projectID, state))
}

func (s *Server) publishSuperpowerStatusToSubscribers(state runtimepkg.SuperpowerPublicStatus) {
	if s.superpowerHub == nil {
		return
	}
	s.superpowerHub.PublishAll(func(projectID string) map[string]any {
		return projectSuperpowerResponse(projectID, state)
	})
}

func (s *Server) currentGatewayStatus(r *http.Request) gatewayStatusResponse {
	pairing := s.currentPairingResponse(r, false)
	publicURL := strings.TrimSpace(pairing.PublicURL)
	tunnelConfigured := publicURL != "" || strings.TrimSpace(os.Getenv("TASTECODE_CLOUDFLARE_URL")) != "" || strings.TrimSpace(os.Getenv("TASTECODE_PUBLIC_BASE_URL")) != ""
	status := "ready"
	message := "TasteCode desktop gateway is running on this Mac. Pair the mobile app with the current code to connect."
	if strings.TrimSpace(s.cfg.ProviderError) != "" {
		status = "degraded"
		message = "TasteCode desktop gateway is running, but the selected model provider reported a problem."
	}
	tunnelHint := ""
	if tunnelConfigured {
		tunnelHint = "Public tunnel detected; mobile clients can use the public URL after pairing."
	} else {
		tunnelHint = "No public tunnel detected; use a LAN URL or start with --cloudflare-tunnel for remote access."
	}
	return gatewayStatusResponse{
		OK:                  true,
		Status:              status,
		RuntimeReady:        s.cfg.Submit != nil,
		SessionID:           s.cfg.SessionID,
		BaseURL:             pairing.BaseURL,
		PublicURL:           publicURL,
		LANURLs:             pairing.LANURLs,
		PairingAvailable:    pairing.Code != "",
		PairingCodeExpires:  pairing.ExpiresAt,
		PairingAuthRequired: s.requiresPairingAuth(r),
		CloudflareRequest:   isCloudflareForwardedRequest(r),
		TunnelConfigured:    tunnelConfigured,
		TunnelHint:          tunnelHint,
		PermissionMode:      s.currentPermissionMode(),
		CWD:                 s.cfg.CWD,
		Message:             message,
	}
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	superpower := runtimepkg.SuperpowerState{}.PublicStatus()
	if s.cfg.SuperpowerStatus != nil {
		superpower = s.cfg.SuperpowerStatus()
	}
	writeJSON(w, http.StatusOK, sessionResponse{
		Model:           s.cfg.Model,
		Provider:        s.cfg.Provider,
		ProviderHealth:  s.cfg.ProviderHealth,
		ProviderError:   s.cfg.ProviderError,
		SessionID:       s.cfg.SessionID,
		SessionBackend:  firstNonEmpty(s.cfg.SessionBackend, defaultSessionBackend(s.cfg.AutosavePath)),
		SessionURI:      firstNonEmpty(s.cfg.SessionURI, s.cfg.AutosavePath),
		AutosavePath:    s.cfg.AutosavePath,
		PermissionMode:  s.currentPermissionMode(),
		Theme:           s.cfg.Theme,
		CWD:             s.cfg.CWD,
		BaseCommit:      s.cfg.BaseCommit,
		ReasoningEffort: s.cfg.ReasoningEffort,
		BroadCWDAllowed: s.cfg.BroadCWDAllowed,
		ContextUsed:     s.cfg.ContextUsed,
		ContextMax:      s.cfg.ContextMax,
		Superpower:      superpower,
	})
}

func (s *Server) emitPushEvent(ctx context.Context, event pushEvent) {
	s.pushMu.Lock()
	registered := s.pushStatus.Registered && strings.TrimSpace(s.pushDeviceToken) != ""
	s.pushMu.Unlock()
	if !registered {
		return
	}
	if event.RuntimeID == "" {
		event.RuntimeID = s.cfg.SessionID
	}
	if event.SessionID == "" {
		event.SessionID = s.cfg.SessionID
	}
	if event.ProjectID == "" {
		event.ProjectID = s.cfg.CWD
	}
	if err := s.pushRelay.SendEvent(ctx, event); err != nil {
		s.setPushError(err)
		return
	}
	s.pushMu.Lock()
	s.pushStatus.LastError = ""
	s.pushStatus.LastEvent = string(event.Type)
	s.pushMu.Unlock()
}

func (s *Server) handlePushRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req pushDeviceRegistration
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid push registration request"})
		return
	}
	req.DeviceToken = strings.TrimSpace(req.DeviceToken)
	req.Platform = strings.ToLower(strings.TrimSpace(req.Platform))
	if req.DeviceToken == "" || req.Platform != "ios" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ios deviceToken is required"})
		return
	}
	if err := s.pushRelay.RegisterDevice(r.Context(), req); err != nil {
		s.setPushError(err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	s.pushMu.Lock()
	s.pushDeviceToken = req.DeviceToken
	s.pushStatus.Enabled = true
	s.pushStatus.Registered = true
	s.pushStatus.LastError = ""
	s.pushStatus.RegisteredAt = time.Now().UTC().Format(time.RFC3339)
	status := s.pushStatus
	s.pushMu.Unlock()
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handlePushStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	s.pushMu.Lock()
	status := s.pushStatus
	s.pushMu.Unlock()
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) setPushError(err error) {
	s.pushMu.Lock()
	defer s.pushMu.Unlock()
	s.pushStatus.Enabled = true
	s.pushStatus.LastError = err.Error()
}

func (s *Server) handleAuthProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	providers := []map[string]any{
		{"id": gatewaypkg.AuthProviderTailscale, "label": "Tailscale", "type": "header", "loginUrl": "/api/auth/tailscale/login", "enabled": s.cfg.GatewayAuth != nil},
		{"id": gatewaypkg.AuthProviderGoogle, "label": "Google", "type": "oidc", "enabled": false},
		{"id": gatewaypkg.AuthProviderApple, "label": "Apple", "type": "oidc", "enabled": false},
		{"id": gatewaypkg.AuthProviderMicrosoft, "label": "Microsoft", "type": "oidc", "enabled": false},
		{"id": gatewaypkg.AuthProviderGitHub, "label": "GitHub", "type": "oauth", "enabled": false},
	}
	clerk := s.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Providers.Clerk
	if clerk.Enabled {
		providers = append(providers, map[string]any{
			"id":              gatewaypkg.AuthProviderClerk,
			"label":           "Clerk",
			"type":            "managed_auth",
			"loginUrl":        "/api/auth/clerk/exchange",
			"enabled":         s.cfg.GatewayAuth != nil,
			"required":        s.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Required,
			"nativeProviders": []string{"google", "apple", "microsoft", "github"},
		})
	}
	if os.Getenv("TASTECODE_DEV_AUTH") == "1" {
		providers = append(providers, map[string]any{"id": gatewaypkg.AuthProviderDev, "label": "Development", "type": "local", "loginUrl": "/api/auth/dev/login", "enabled": s.cfg.GatewayAuth != nil})
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": providers})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	session, ok, err := s.validateRuntimeAuthRequest(r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session validation failed"})
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	var user any
	var identity any
	if s.cfg.GatewayRepository != nil {
		if u, userOK, err := s.cfg.GatewayRepository.GetRuntimeUser(r.Context(), session.UserID); err == nil && userOK {
			user = u
		}
		if i, identityOK, err := s.cfg.GatewayRepository.GetRuntimeIdentity(r.Context(), session.IdentityID); err == nil && identityOK {
			identity = i
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "session": session, "user": user, "identity": identity})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if token := runtimeAuthToken(r); token != "" && s.cfg.GatewayAuth != nil {
		if err := s.cfg.GatewayAuth.RevokeRuntimeAuthSession(r.Context(), token); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session could not be revoked"})
			return
		}
	}
	clearRuntimeSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleClerkExchange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.cfg.GatewayAuth == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "runtime auth is not configured"})
		return
	}
	clerkCfg := s.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Providers.Clerk
	if !clerkCfg.Enabled {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "clerk auth is disabled"})
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if strings.TrimSpace(req.Token) == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "clerk token is required"})
		return
	}
	verifier := gatewaypkg.NewClerkVerifier(gatewaypkg.ClerkVerifierConfig{
		Issuer:           clerkCfg.Issuer,
		JWKSURL:          clerkCfg.JWKSURL,
		Audience:         clerkCfg.Audience,
		ClientIDs:        clerkCfg.ClientIDs,
		KeyCacheTTL:      time.Duration(clerkCfg.KeyCacheTTLSeconds) * time.Second,
		AllowedClockSkew: time.Duration(clerkCfg.AllowedClockSkewSeconds) * time.Second,
	}, nil, time.Now)
	claims, err := verifier.Verify(r.Context(), req.Token)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "clerk token is invalid"})
		return
	}
	s.issueRuntimeLogin(w, r, gatewaypkg.ExternalIdentityInput{
		Provider:        gatewaypkg.AuthProviderClerk,
		ProviderSubject: claims.Subject,
		Email:           claims.Email,
		EmailVerified:   claims.EmailVerified,
		DisplayName:     claims.DisplayName,
		AvatarURL:       claims.AvatarURL,
		Groups:          claims.Groups,
	})
}

func (s *Server) handleTailscaleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	input := webTailscaleIdentityFromRequest(r)
	if input.ProviderSubject == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Tailscale identity headers were not present"})
		return
	}
	s.issueRuntimeLogin(w, r, input)
}

func (s *Server) handleDevLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if os.Getenv("TASTECODE_DEV_AUTH") != "1" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	var req struct {
		Email       string `json:"email"`
		Name        string `json:"name"`
		Subject     string `json:"subject"`
		DisplayName string `json:"display_name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" {
		email = "dev@localhost"
	}
	name := firstNonEmpty(req.DisplayName, req.Name, "TasteCode Developer")
	subject := firstNonEmpty(req.Subject, email)
	s.issueRuntimeLogin(w, r, gatewaypkg.ExternalIdentityInput{Provider: gatewaypkg.AuthProviderDev, ProviderSubject: subject, Email: email, EmailVerified: true, DisplayName: name})
}

func (s *Server) issueRuntimeLogin(w http.ResponseWriter, r *http.Request, input gatewaypkg.ExternalIdentityInput) {
	if s.cfg.GatewayAuth == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "runtime auth is not configured"})
		return
	}
	user, identity, err := s.cfg.GatewayAuth.UpsertExternalIdentity(r.Context(), input)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	result, err := s.cfg.GatewayAuth.CreateRuntimeAuthSession(r.Context(), user, identity, r.UserAgent(), r.RemoteAddr, pairedRuntimeTokenTTL)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session could not be created"})
		return
	}
	setRuntimeSessionCookie(w, result.Token, result.Session.ExpiresAt)
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) validateRuntimeAuthRequest(r *http.Request) (gatewaypkg.RuntimeAuthSession, bool, error) {
	if s.cfg.GatewayAuth == nil {
		return gatewaypkg.RuntimeAuthSession{}, false, nil
	}
	token := runtimeAuthToken(r)
	if token == "" {
		return gatewaypkg.RuntimeAuthSession{}, false, nil
	}
	return s.cfg.GatewayAuth.ValidateRuntimeAuthSession(r.Context(), token)
}

func (s *Server) validRuntimeAuthToken(r *http.Request) bool {
	_, ok, err := s.validateRuntimeAuthRequest(r)
	return err == nil && ok
}

func runtimeAuthToken(r *http.Request) string {
	if token := bearerToken(r); strings.HasPrefix(token, "tcsess_") {
		return token
	}
	if cookie, err := r.Cookie("tastecode_session"); err == nil {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}

func setRuntimeSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: "tastecode_session", Value: token, Path: "/", Expires: expires, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func clearRuntimeSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: "tastecode_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func webTailscaleIdentityFromRequest(r *http.Request) gatewaypkg.ExternalIdentityInput {
	loginName := firstHeader(r, "Tailscale-User-Login", "X-Tailscale-User-Login", "Tailscale-Login", "X-Webauth-User")
	name := firstHeader(r, "Tailscale-User-Name", "X-Tailscale-User-Name", "Tailscale-Name", "X-Webauth-Name")
	email := firstHeader(r, "Tailscale-User-Email", "X-Tailscale-User-Email", "Tailscale-Email", "X-Webauth-Email")
	nodeID := firstHeader(r, "Tailscale-Node-ID", "X-Tailscale-Node-ID")
	device := firstHeader(r, "Tailscale-Device-Name", "X-Tailscale-Device-Name", "Tailscale-Hostname", "X-Tailscale-Hostname")
	if email == "" && strings.Contains(loginName, "@") {
		email = loginName
	}
	subject := firstNonEmpty(nodeID, loginName, email, device)
	return gatewaypkg.ExternalIdentityInput{Provider: gatewaypkg.AuthProviderTailscale, ProviderSubject: subject, Email: strings.ToLower(strings.TrimSpace(email)), EmailVerified: email != "", DisplayName: firstNonEmpty(name, loginName, email, device), TailnetUser: loginName, TailnetDevice: device, TailnetNodeID: nodeID}
}

func firstHeader(r *http.Request, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(r.Header.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

func (s *Server) handlePairing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, s.currentPairingResponse(r, false))
}

func (s *Server) handlePairingVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req pairingVerifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid pairing request"})
		return
	}
	s.pairingMu.Lock()
	defer s.pairingMu.Unlock()
	now := time.Now()
	if now.After(s.pairingExpires) {
		s.rotatePairingLocked(now)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "pairing code expired"})
		return
	}
	if strings.TrimSpace(req.Code) != s.pairingCode {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid pairing code"})
		return
	}
	s.pairedTokens[s.pairingToken] = now.Add(pairedRuntimeTokenTTL)
	writeJSON(w, http.StatusOK, s.pairingResponseLocked(r, true))
}

func (s *Server) currentPairingResponse(r *http.Request, includeToken bool) pairingResponse {
	s.pairingMu.Lock()
	defer s.pairingMu.Unlock()
	now := time.Now()
	if s.pairingCode == "" || now.After(s.pairingExpires) {
		s.rotatePairingLocked(now)
	}
	return s.pairingResponseLocked(r, includeToken)
}

func (s *Server) pairingResponseLocked(r *http.Request, includeToken bool) pairingResponse {
	token := ""
	if includeToken {
		token = s.pairingToken
	}
	baseURL := requestBaseURL(r)
	publicURL := strings.TrimSpace(firstNonEmpty(s.cfg.PublicBaseURL, os.Getenv("TASTECODE_PUBLIC_BASE_URL"), os.Getenv("TASTECODE_CLOUDFLARE_URL")))
	if publicURL == "" && isCloudflareForwardedRequest(r) {
		publicURL = requestForwardedBaseURL(r)
	}
	publicURL = strings.TrimRight(publicURL, "/")
	lanURLs := prioritizedNetworkURLs(baseURL, localNetworkURLs(r))
	return pairingResponse{
		Code:      s.pairingCode,
		Token:     token,
		ExpiresAt: s.pairingExpires.UTC().Format(time.RFC3339),
		BaseURL:   baseURL,
		PublicURL: publicURL,
		LANURLs:   lanURLs,
		Message:   "Enter this code in the TasteCode mobile app to pair with this Mac runtime.",
	}
}

func (s *Server) rotatePairingLocked(now time.Time) {
	s.pairingCode = randomDigits(6)
	s.pairingToken = randomURLToken(24)
	s.pairingExpires = now.Add(10 * time.Minute)
}

func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if forwardedProto := firstForwardedValue(r.Header.Get("X-Forwarded-Proto")); forwardedProto == "https" || forwardedProto == "http" {
		scheme = forwardedProto
	}
	host := r.Host
	if host == "" {
		host = r.URL.Host
	}
	return scheme + "://" + host
}

func requestForwardedBaseURL(r *http.Request) string {
	scheme := firstForwardedValue(r.Header.Get("X-Forwarded-Proto"))
	if scheme == "" {
		scheme = "https"
	}
	host := firstForwardedValue(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = r.Host
	}
	if host == "" {
		host = r.URL.Host
	}
	return strings.TrimRight(scheme+"://"+host, "/")
}

func firstForwardedValue(value string) string {
	if idx := strings.Index(value, ","); idx >= 0 {
		value = value[:idx]
	}
	return strings.ToLower(strings.TrimSpace(value))
}

func sameRequestHost(r *http.Request, rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(stripPort(firstNonEmpty(r.Host, r.URL.Host)))
	target := strings.ToLower(stripPort(parsed.Host))
	return host != "" && target != "" && host == target
}

func stripPort(host string) string {
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") {
		if parsed, _, err := net.SplitHostPort(host); err == nil {
			return strings.Trim(parsed, "[]")
		}
		return strings.Trim(host, "[]")
	}
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		return parsed
	}
	if idx := strings.LastIndex(host, ":"); idx > -1 && strings.Count(host, ":") == 1 {
		return host[:idx]
	}
	return host
}

func isCloudflareForwardedRequest(r *http.Request) bool {
	return strings.TrimSpace(r.Header.Get("CF-Ray")) != "" ||
		strings.TrimSpace(r.Header.Get("CF-Connecting-IP")) != "" ||
		strings.TrimSpace(r.Header.Get("CF-Visitor")) != ""
}

func envBool(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func localNetworkURLs(r *http.Request) []string {
	_, port, err := net.SplitHostPort(r.Host)
	if err != nil || port == "" {
		port = "8765"
	}
	urls := make([]string, 0)
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ip, _, err := net.ParseCIDR(addr.String())
			if err != nil || ip == nil || ip.To4() == nil {
				continue
			}
			urls = append(urls, "http://"+net.JoinHostPort(ip.String(), port))
		}
	}
	sort.Strings(urls)
	return urls
}

func prioritizedNetworkURLs(primary string, urls []string) []string {
	primary = strings.TrimSpace(primary)
	seen := make(map[string]bool, len(urls)+1)
	ordered := make([]string, 0, len(urls)+1)
	if primary != "" {
		seen[primary] = true
		ordered = append(ordered, primary)
	}
	for _, url := range urls {
		url = strings.TrimSpace(url)
		if url == "" || seen[url] {
			continue
		}
		seen[url] = true
		ordered = append(ordered, url)
	}
	return ordered
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	settings := normalizeWebUISettings(s.cfg.Settings)
	depth := settings.FileTreeDefaultDepth
	if raw := strings.TrimSpace(r.URL.Query().Get("depth")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "depth must be a non-negative integer"})
			return
		}
		depth = min(parsed, settings.FileTreeMaxDepth)
	}
	root := s.requestWorkspaceRoot(r)
	if root == "" {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "workspace cwd is not configured"})
		return
	}
	entry, err := buildFileEntryTree(root, "", depth)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, fileTreeResponse{CWD: root, Root: entry})
}

func (s *Server) handleFileContent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	root := s.requestWorkspaceRoot(r)
	if root == "" {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "workspace cwd is not configured"})
		return
	}
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if rawPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path is required"})
		return
	}
	path := rawPath
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !pathWithinRoot(path, root) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "path is outside workspace root"})
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	if info.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path is a directory"})
		return
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	if !pathWithinRoot(realPath, realRoot) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "path is outside workspace root"})
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, fileContentResponse{
		Path:    filepath.ToSlash(path),
		Content: string(data),
	})
}

func (s *Server) handleImageAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	root := s.requestWorkspaceRoot(r)
	if root == "" {
		http.Error(w, "workspace cwd is not configured", http.StatusInternalServerError)
		return
	}
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if rawPath == "" {
		http.Error(w, "path is required", http.StatusBadRequest)
		return
	}
	path := rawPath
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !pathWithinRoot(absPath, root) {
		http.Error(w, "path is outside workspace root", http.StatusForbidden)
		return
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	realPath, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if !pathWithinRoot(realPath, realRoot) {
		http.Error(w, "path is outside workspace root", http.StatusForbidden)
		return
	}
	info, err := os.Stat(realPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if info.IsDir() {
		http.Error(w, "path is a directory", http.StatusBadRequest)
		return
	}
	ext := strings.ToLower(filepath.Ext(realPath))
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" && ext != ".gif" && ext != ".webp" {
		http.Error(w, "unsupported image type", http.StatusUnsupportedMediaType)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, realPath)
}

func imageAssetURLs(paths []string) []string {
	urls := make([]string, 0, len(paths))
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path != "" {
			urls = append(urls, "/api/image?path="+url.QueryEscape(path))
		}
	}
	return urls
}

func pathWithinRoot(path string, root string) bool {
	path = filepath.Clean(path)
	root = filepath.Clean(root)
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func (s *Server) handleTodos(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	path, err := s.todoStorePath(
		strings.TrimSpace(r.URL.Query().Get("chatId")),
		s.requestWorkspaceRoot(r),
	)
	if err != nil {
		writeJSON(w, http.StatusOK, todosResponse{Todos: []todoDTO{}, Error: err.Error()})
		return
	}
	todos, updated, err := readTodoStore(path)
	resp := todosResponse{
		Todos:   todos,
		Source:  filepath.ToSlash(path),
		Updated: updated,
	}
	if err != nil {
		resp.Error = err.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleUIErrors(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, uiErrorListResponse{Errors: s.peekUIErrors()})
	case http.MethodPost:
		var req uiErrorRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		message := strings.TrimSpace(req.Message)
		if message == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "message is required"})
			return
		}
		entry, err := s.recordUIError(req)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, entry)
	default:
		w.Header().Set("Allow", http.MethodGet+", "+http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) recordUIError(req uiErrorRequest) (uiErrorDTO, error) {
	timestamp := strings.TrimSpace(req.Timestamp)
	if timestamp == "" {
		timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	entry := uiErrorDTO{
		Kind:      truncateUIErrorField(req.Kind, 80),
		Message:   truncateUIErrorField(req.Message, 800),
		Stack:     truncateUIErrorField(req.Stack, 4000),
		Library:   truncateUIErrorField(req.Library, 160),
		Context:   truncateUIErrorField(req.Context, 240),
		ChatID:    truncateUIErrorField(req.ChatID, 120),
		Route:     truncateUIErrorField(req.Route, 240),
		UserAgent: truncateUIErrorField(req.UserAgent, 240),
		Timestamp: timestamp,
	}
	if s.runtimeStore != nil {
		persisted, err := s.runtimeStore.InsertUIError(runtimeUIErrorFromDTO(entry))
		if err != nil {
			return uiErrorDTO{}, err
		}
		entry = uiErrorDTOFromRuntime(persisted)
	} else {
		s.uiErrorMu.Lock()
		s.nextUIErrorID++
		entry.ID = fmt.Sprintf("ui-error-%d", s.nextUIErrorID)
		s.uiErrors = append(s.uiErrors, entry)
		if len(s.uiErrors) > 50 {
			s.uiErrors = append([]uiErrorDTO(nil), s.uiErrors[len(s.uiErrors)-50:]...)
		}
		s.uiErrorMu.Unlock()
	}
	logger.Default().Info("webui client error reported",
		"id", entry.ID,
		"kind", entry.Kind,
		"message", entry.Message,
		"context", entry.Context,
	)
	s.recordUIErrorDiagnostics(entry)
	return entry, nil
}

func (s *Server) uiErrorDiagnosticsSessionID(chatID string) string {
	if s == nil {
		return "tastecode_ui"
	}
	if sessionID := strings.TrimSpace(s.cfg.SessionID); sessionID != "" {
		return sessionID
	}
	if sessionID := strings.TrimSpace(chatID); sessionID != "" {
		return sessionID
	}
	return "tastecode_ui"
}

func (s *Server) recordUIErrorDiagnostics(entry uiErrorDTO) {
	if s == nil || strings.TrimSpace(entry.Message) == "" {
		return
	}
	workspaceRoot := strings.TrimSpace(s.cfg.CWD)
	if workspaceRoot == "" {
		return
	}
	sessionID := s.uiErrorDiagnosticsSessionID(entry.ChatID)
	metadata, _ := json.Marshal(map[string]string{
		"id":         entry.ID,
		"kind":       entry.Kind,
		"library":    entry.Library,
		"context":    entry.Context,
		"chat_id":    entry.ChatID,
		"route":      entry.Route,
		"user_agent": entry.UserAgent,
	})
	recorder := runtimepkg.NewToolErrorDiagnosticsRecorder(runtimepkg.ToolErrorDiagnosticsOptions{
		WorkspaceRoot:   workspaceRoot,
		SessionID:       sessionID,
		DiagnosticsRoot: filepath.Join(workspaceRoot, ".tastecode", "diagnostics"),
		Logger:          logger.Default(),
	})
	if err := recorder.RecordToolFailure(runtimepkg.ToolErrorDiagnosticEvent{
		Source:            "tastecode_ui.app_error",
		ToolName:          "tastecode_ui",
		CanonicalToolName: "tastecode_ui",
		Input:             string(metadata),
		RawOutput:         entry.Stack,
		FailureOutput:     entry.Message,
		Error:             entry.Message,
		ErrorCategory:     "app_error",
	}); err != nil {
		logger.Default().Error("webui.ui_error_diagnostics_record_failed", err, "session_id", sessionID, "message", entry.Message)
	}
}

func (s *Server) peekUIErrors() []uiErrorDTO {
	if errors, _ := s.peekUIErrorsFromDiagnostics(50); len(errors) > 0 {
		return errors
	}
	if s.runtimeStore != nil {
		records, err := s.runtimeStore.ListUIErrors(50)
		if err != nil {
			logger.Default().Error("webui.ui_errors_list_failed", err)
			return []uiErrorDTO{}
		}
		return uiErrorDTOsFromRuntime(records)
	}
	s.uiErrorMu.Lock()
	defer s.uiErrorMu.Unlock()
	return append([]uiErrorDTO(nil), s.uiErrors...)
}

func (s *Server) peekUIErrorsFromDiagnostics(limit int) ([]uiErrorDTO, uint64) {
	if s == nil || limit == 0 {
		return nil, 0
	}
	workspaceRoot := strings.TrimSpace(s.cfg.CWD)
	if workspaceRoot == "" {
		return nil, 0
	}
	sessionID := s.uiErrorDiagnosticsSessionID("")
	dir := filepath.Join(workspaceRoot, ".tastecode", "diagnostics", sessionID)
	drainedThrough, hasDrainMarker := readUIErrorDiagnosticsDrainedThrough(dir)
	eventsPath := filepath.Join(dir, "events.jsonl")
	data, err := os.ReadFile(eventsPath)
	if err != nil {
		if !os.IsNotExist(err) {
			logger.Default().Error("webui.ui_error_diagnostics_read_failed", err, "session_id", sessionID)
		}
		return nil, drainedThrough
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 1 && strings.TrimSpace(lines[0]) == "" {
		return nil, drainedThrough
	}
	errors := make([]uiErrorDTO, 0, len(lines))
	maxSequence := drainedThrough
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var event runtimepkg.ToolErrorDiagnosticEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			logger.Default().Error("webui.ui_error_diagnostics_decode_failed", err, "session_id", sessionID)
			continue
		}
		if event.Source != "tastecode_ui.app_error" || event.CanonicalToolName != "tastecode_ui" {
			continue
		}
		if hasDrainMarker && event.Sequence <= drainedThrough {
			continue
		}
		if event.Sequence > maxSequence {
			maxSequence = event.Sequence
		}
		errors = append(errors, uiErrorDTOFromDiagnosticEvent(event))
	}
	if limit > 0 && len(errors) > limit {
		errors = errors[len(errors)-limit:]
	}
	return errors, maxSequence
}

func readUIErrorDiagnosticsDrainedThrough(dir string) (uint64, bool) {
	data, err := os.ReadFile(filepath.Join(dir, "ui_errors_drained_through"))
	if err != nil {
		return 0, false
	}
	value, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

func writeUIErrorDiagnosticsDrainedThrough(dir string, sequence uint64) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		logger.Default().Error("webui.ui_error_diagnostics_drain_marker_dir_failed", err, "dir", dir)
		return
	}
	if err := os.WriteFile(filepath.Join(dir, "ui_errors_drained_through"), []byte(strconv.FormatUint(sequence, 10)), 0644); err != nil {
		logger.Default().Error("webui.ui_error_diagnostics_drain_marker_write_failed", err, "dir", dir)
	}
}

func uiErrorDTOFromDiagnosticEvent(event runtimepkg.ToolErrorDiagnosticEvent) uiErrorDTO {
	metadata := map[string]string{}
	_ = json.Unmarshal([]byte(event.Input), &metadata)
	message := strings.TrimSpace(event.Error)
	if message == "" {
		message = event.FailureOutput
	}
	return uiErrorDTO{
		ID:        firstNonEmpty(metadata["id"], fmt.Sprintf("diagnostic-%d", event.Sequence)),
		Kind:      metadata["kind"],
		Message:   message,
		Stack:     event.RawOutput,
		Library:   metadata["library"],
		Context:   metadata["context"],
		ChatID:    metadata["chat_id"],
		Route:     metadata["route"],
		UserAgent: metadata["user_agent"],
		Timestamp: event.Timestamp,
	}
}

func (s *Server) drainUIErrorSummary() *uiErrorSummaryDTO {
	if errors, maxSequence := s.peekUIErrorsFromDiagnostics(50); len(errors) > 0 {
		workspaceRoot := strings.TrimSpace(s.cfg.CWD)
		sessionID := s.uiErrorDiagnosticsSessionID("")
		writeUIErrorDiagnosticsDrainedThrough(filepath.Join(workspaceRoot, ".tastecode", "diagnostics", sessionID), maxSequence)
		s.discardLegacyUIErrors()
		return summarizeUIErrors(errors)
	}
	if s.runtimeStore != nil {
		records, err := s.runtimeStore.DrainUIErrors(50)
		if err != nil {
			logger.Default().Error("webui.ui_errors_drain_failed", err)
			return nil
		}
		errors := uiErrorDTOsFromRuntime(records)
		if len(errors) == 0 {
			return nil
		}
		return summarizeUIErrors(errors)
	}
	s.uiErrorMu.Lock()
	errors := append([]uiErrorDTO(nil), s.uiErrors...)
	s.uiErrors = nil
	s.uiErrorMu.Unlock()
	if len(errors) == 0 {
		return nil
	}
	return summarizeUIErrors(errors)
}

func (s *Server) discardLegacyUIErrors() {
	if s == nil {
		return
	}
	if s.runtimeStore != nil {
		if _, err := s.runtimeStore.DrainUIErrors(50); err != nil {
			logger.Default().Error("webui.ui_errors_legacy_discard_failed", err)
		}
		return
	}
	s.uiErrorMu.Lock()
	s.uiErrors = nil
	s.uiErrorMu.Unlock()
}

func runtimeUIErrorFromDTO(entry uiErrorDTO) runtimepkg.RuntimeUIErrorRecord {
	return runtimepkg.RuntimeUIErrorRecord{
		ID:        entry.ID,
		Kind:      entry.Kind,
		Message:   entry.Message,
		Stack:     entry.Stack,
		Library:   entry.Library,
		Context:   entry.Context,
		ChatID:    entry.ChatID,
		Route:     entry.Route,
		UserAgent: entry.UserAgent,
		Timestamp: entry.Timestamp,
	}
}

func uiErrorDTOFromRuntime(record runtimepkg.RuntimeUIErrorRecord) uiErrorDTO {
	return uiErrorDTO{
		ID:        record.ID,
		Kind:      record.Kind,
		Message:   record.Message,
		Stack:     record.Stack,
		Library:   record.Library,
		Context:   record.Context,
		ChatID:    record.ChatID,
		Route:     record.Route,
		UserAgent: record.UserAgent,
		Timestamp: record.Timestamp,
	}
}

func uiErrorDTOsFromRuntime(records []runtimepkg.RuntimeUIErrorRecord) []uiErrorDTO {
	errors := make([]uiErrorDTO, 0, len(records))
	for _, record := range records {
		errors = append(errors, uiErrorDTOFromRuntime(record))
	}
	return errors
}

func summarizeUIErrors(errors []uiErrorDTO) *uiErrorSummaryDTO {
	count := len(errors)
	first := errors[0]
	summary := fmt.Sprintf("%d TasteCode UI error%s captured after this turn. First: %s", count, plural(count), first.Message)
	prompt := fmt.Sprintf("Investigate the captured TasteCode UI error telemetry from the last conversation turn, then write a concrete plan to improve, fix, and optimize tastecode_ui. Include likely root cause, affected UI surface, files to inspect, tests to add, and implementation steps. First error: %s", first.Message)
	return &uiErrorSummaryDTO{
		Count:           count,
		Errors:          errors,
		Summary:         summary,
		SuggestedPrompt: prompt,
	}
}

func plural(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}

func truncateUIErrorField(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 || len(value) <= limit {
		return value
	}
	return value[:limit] + "..."
}

func (s *Server) todoStorePath(chatID string, workspaceRoot string) (string, error) {
	if s.cfg.TodoStorePath != nil {
		return s.cfg.TodoStorePath(chatID, workspaceRoot)
	}
	root := firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	sessionID := strings.TrimSpace(chatID)
	if sessionID == "" {
		sessionID = strings.TrimSpace(s.cfg.SessionID)
	}
	persistencePath := ""
	if sessionID == "" {
		persistencePath = strings.TrimSpace(s.cfg.AutosavePath)
	}
	return todoStorePath(root, sessionID, persistencePath)
}

func (s *Server) handlePlugins(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, s.pluginsResponse())
}

func (s *Server) handleMCPProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, s.mcpProvidersResponse())
}

func (s *Server) handleMCPProviderCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	catalog, err := mcpproviderpkg.FetchMarketplaceCatalog(ctx, mcpproviderpkg.MarketplaceCatalogOptions{
		URL:       r.URL.Query().Get("url"),
		CachePath: filepath.Join(webUIConfigHome(s.cfg.ConfigHome), "mcp-marketplace-catalog.json"),
		TTL:       time.Hour,
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, catalog)
}

func (s *Server) handleMCPProviderInstallTemplate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req mcpProviderInstallTemplateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	result, err := mcpproviderpkg.RenderMarketplaceTemplate(mcpproviderpkg.MarketplaceRenderInput{
		Template:  req.Template,
		Values:    req.Values,
		SecretEnv: req.SecretEnv,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if len(result.Missing) > 0 || req.PreviewOnly {
		status := http.StatusOK
		if len(result.Missing) > 0 && !req.PreviewOnly {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, mcpProviderInstallTemplateResponse{
			Parameters: result.Parameters,
			Missing:    result.Missing,
		})
		return
	}
	enabled := false
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if _, err := config.UpsertGlobalMCPServer(webUISettingsPath(s.cfg.CWD), result.ServerKey, result.SettingsConfig); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	metadata := config.RuntimeMCPInstalledProvider{
		Origin:      string(mcpproviderpkg.OriginMarketplace),
		DisplayName: result.DisplayName,
		Description: result.Description,
		SourceURL:   result.SourceURL,
		Homepage:    result.Homepage,
		ServerKey:   result.ServerKey,
	}
	if err := config.SetMCPInstalledProviderInSettings(s.cfg.CWD, result.ProviderID, metadata); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := config.SetMCPProviderStateInSettings(s.cfg.CWD, result.ProviderID, enabled); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.cfg.RuntimeConfig.FeatureConfig.MCPProviders.SetInstalledProvider(result.ProviderID, metadata)
	s.cfg.RuntimeConfig.FeatureConfig.MCPProviders.SetProviderState(result.ProviderID, enabled)
	if s.cfg.RuntimeConfig.FeatureConfig.Mcp.Servers == nil {
		s.cfg.RuntimeConfig.FeatureConfig.Mcp.Servers = map[string]config.ScopedMcpServerConfig{}
	}
	s.cfg.RuntimeConfig.FeatureConfig.Mcp.Servers[result.ServerKey] = config.ScopedMcpServerConfig{
		Scope:  config.ConfigSourceUser,
		Config: result.RuntimeConfig,
	}
	if enabled {
		provider, ok := s.findMCPProvider(result.ProviderID)
		if !ok {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "installed provider could not be resolved"})
			return
		}
		if err := s.applyMCPProviderRuntimeState(provider, true); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusCreated, mcpProviderInstallTemplateResponse{
		ProviderID:    result.ProviderID,
		ServerKey:     result.ServerKey,
		DisplayName:   result.DisplayName,
		ConfigPreview: result.ConfigPreview,
		Parameters:    result.Parameters,
		Providers:     s.mcpProvidersResponse(),
	})
}

func (s *Server) handleMCPProviderInstallDeepLink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req mcpProviderInstallDeepLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	template, err := decodeMCPProviderInstallDeepLink(req.Link)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	result, err := mcpproviderpkg.RenderMarketplaceTemplate(mcpproviderpkg.MarketplaceRenderInput{Template: template})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, mcpProviderInstallDeepLinkResponse{
		Template:      template,
		ConfigPreview: result.ConfigPreview,
		Parameters:    result.Parameters,
		Missing:       result.Missing,
	})
}

func (s *Server) handleMCPProviderAction(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/mcp/providers/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) < 1 || len(parts) > 2 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id, err := urlPathUnescape(parts[0])
	if err != nil || strings.TrimSpace(id) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider id is required"})
		return
	}
	if len(parts) == 1 {
		s.handleMCPProviderDetail(w, r, id)
		return
	}
	switch parts[1] {
	case "enabled":
		s.handleMCPProviderEnabledAction(w, r, id)
	case "approval":
		s.handleMCPProviderApprovalAction(w, r, id)
	case "secret":
		s.handleMCPProviderSecretAction(w, r, id)
	case "retry":
		s.handleMCPProviderRetryAction(w, r, id)
	case "oauth":
		s.handleMCPProviderOAuthBeginAction(w, r, id)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleMCPProviderDetail(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	provider, ok := s.findMCPProvider(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	writeJSON(w, http.StatusOK, mcpProviderDetailResponse{Provider: provider})
}

func (s *Server) handleMCPProviderEnabledAction(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req pluginEnabledRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	provider, ok := s.findMCPProvider(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	if strings.TrimSpace(provider.PluginID) == "" || strings.TrimSpace(provider.DeclaredName) == "" {
		if err := config.SetMCPProviderStateInSettings(s.cfg.CWD, provider.ID, req.Enabled); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		s.cfg.RuntimeConfig.FeatureConfig.MCPProviders.SetProviderState(provider.ID, req.Enabled)
	} else {
		if err := config.SetPluginStateInSettings(s.cfg.CWD, provider.PluginID, req.Enabled); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		s.cfg.PluginConfig.SetPluginState(provider.PluginID, req.Enabled)
	}
	if err := s.applyMCPProviderRuntimeState(provider, req.Enabled); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.mcpProvidersResponse())
}

func (s *Server) handleMCPProviderApprovalAction(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req mcpProviderApprovalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	provider, ok := s.findMCPProvider(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	policy := config.NormalizeMCPProviderApprovalPolicy(req.ApprovalPolicy)
	if err := config.SetMCPProviderApprovalPolicyInSettings(s.cfg.CWD, provider.ID, policy); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.cfg.RuntimeConfig.FeatureConfig.MCPProviders.SetApprovalPolicy(provider.ID, policy)
	provider.ApprovalPolicy = policy
	if s.cfg.MCPManager != nil && strings.TrimSpace(provider.RuntimeName) != "" {
		s.cfg.MCPManager.SetManagedServerApproval(provider.RuntimeName, provider.ID, provider.DisplayName, policy)
	}
	writeJSON(w, http.StatusOK, s.mcpProvidersResponse())
}

func (s *Server) handleMCPProviderSecretAction(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	provider, ok := s.findMCPProvider(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	registered, spec, ok := s.pluginBackedMCPProvider(provider)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only plugin-backed MCP providers support secrets"})
		return
	}
	var req pluginMCPSecretRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	key := strings.TrimSpace(req.Key)
	if key == "" || strings.TrimSpace(req.Value) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "secret key and value are required"})
		return
	}
	if !pluginMCPSecretKeyDeclared(spec, key) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "secret key is not declared by this provider"})
		return
	}
	if err := s.setPluginMCPSecret(registered.Metadata.ID, provider.DeclaredName, key, req.Value); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if provider.Active {
		updated, _ := s.findMCPProvider(id)
		if err := s.applyMCPProviderRuntimeState(updated, true); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, s.mcpProvidersResponse())
}

func (s *Server) handleMCPProviderRetryAction(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	provider, ok := s.findMCPProvider(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, err := s.mcpProviderLifecycleManager().Retry(ctx, provider); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.mcpProvidersResponse())
}

func (s *Server) handleMCPProviderOAuthBeginAction(w http.ResponseWriter, r *http.Request, id string) {
	provider, ok := s.findMCPProvider(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	if _, _, ok := s.pluginBackedMCPProvider(provider); !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only plugin-backed MCP providers support OAuth through this endpoint"})
		return
	}
	s.handlePluginMCPOAuthBegin(w, r, provider.PluginID, provider.DeclaredName)
}

func (s *Server) handlePluginMCPGuide(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req pluginMCPGuideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	candidate, err := pluginmcppkg.AnalyzeGuideSource(pluginmcppkg.GuideSourceInput{
		Source:          req.Source,
		ServerName:      req.ServerName,
		RequiredSecrets: req.RequiredSecrets,
		SmokeTests:      req.SmokeTests,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	manifest := req.Manifest
	if strings.TrimSpace(manifest.Name) == "" {
		manifest.Name = firstNonEmpty(req.BundleName, "user-mcp")
	}
	bundleDir := s.pluginMCPGuideBundleDir(manifest.Name)
	result, err := pluginmcppkg.WriteGuideBundle(pluginmcppkg.GuideBundleSpec{
		BundleDir: bundleDir,
		Manifest:  manifest,
		Servers:   map[string]pluginpkg.PluginMcpServerSpec{candidate.ServerName: candidate.Server},
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	pluginID := fmt.Sprintf("%s@%s", result.Manifest.Name, pluginpkg.External)
	if err := config.SetPluginStateInSettings(s.cfg.CWD, pluginID, true); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.cfg.PluginConfig.SetPluginState(pluginID, true)
	writeJSON(w, http.StatusCreated, pluginMCPGuideResponse{
		PluginID:     pluginID,
		ManifestPath: filepath.ToSlash(result.ManifestPath),
		SourceKind:   string(candidate.Kind),
		ServerName:   candidate.ServerName,
		Setup:        candidate.Setup,
		Plugins:      s.pluginsResponse(),
	})
}

func (s *Server) handlePluginAction(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/plugins/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) < 2 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id, err := urlPathUnescape(parts[0])
	if err != nil || strings.TrimSpace(id) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "plugin id is required"})
		return
	}
	switch {
	case len(parts) == 2 && parts[1] == "enabled":
		s.handlePluginEnabledAction(w, r, id)
	case len(parts) == 2 && parts[1] == "mcp":
		s.handlePluginMCPStatus(w, r, id)
	case len(parts) == 3 && parts[1] == "mcp" && parts[2] == "retry":
		s.handlePluginMCPRetry(w, r, id)
	case len(parts) == 4 && parts[1] == "mcp" && parts[3] == "oauth":
		serverName, err := urlPathUnescape(parts[2])
		if err != nil || strings.TrimSpace(serverName) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mcp server name is required"})
			return
		}
		s.handlePluginMCPOAuthBegin(w, r, id, serverName)
	case len(parts) == 4 && parts[1] == "mcp" && parts[3] == "secret":
		serverName, err := urlPathUnescape(parts[2])
		if err != nil || strings.TrimSpace(serverName) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mcp server name is required"})
			return
		}
		s.handlePluginMCPSecret(w, r, id, serverName)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handlePluginEnabledAction(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req pluginEnabledRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	if err := config.SetPluginStateInSettings(s.cfg.CWD, id, req.Enabled); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.cfg.PluginConfig.SetPluginState(id, req.Enabled)
	writeJSON(w, http.StatusOK, s.pluginsResponse())
}

func (s *Server) handlePluginMCPStatus(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	registered, ok := s.findRegisteredPlugin(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "plugin not found"})
		return
	}
	writeJSON(w, http.StatusOK, s.pluginMCPStatusResponse(registered))
}

func (s *Server) handlePluginMCPRetry(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	registered, ok := s.findRegisteredPlugin(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "plugin not found"})
		return
	}
	writeJSON(w, http.StatusOK, s.pluginMCPStatusResponse(registered))
}

func (s *Server) handlePluginMCPSecret(w http.ResponseWriter, r *http.Request, id string, serverName string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	registered, ok := s.findRegisteredPlugin(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "plugin not found"})
		return
	}
	spec, ok := registered.McpServers[serverName]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mcp server not found"})
		return
	}
	var req pluginMCPSecretRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	key := strings.TrimSpace(req.Key)
	if key == "" || strings.TrimSpace(req.Value) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "secret key and value are required"})
		return
	}
	if !pluginMCPSecretKeyDeclared(spec, key) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "secret key is not declared by this provider"})
		return
	}
	if err := s.setPluginMCPSecret(id, serverName, key, req.Value); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.pluginMCPStatusResponse(registered))
}

func (s *Server) handlePluginMCPOAuthBegin(w http.ResponseWriter, r *http.Request, id string, serverName string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	registered, ok := s.findRegisteredPlugin(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "plugin not found"})
		return
	}
	spec, ok := registered.McpServers[serverName]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mcp server not found"})
		return
	}
	if spec.OAuth == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mcp server does not declare OAuth"})
		return
	}
	manager := s.cfg.MCPManager
	if manager == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MCP manager is not configured"})
		return
	}
	runtimeName := pluginpkg.PluginMcpRuntimeServerName(registered.Metadata.ID, serverName)
	connectServer := s.resolvePluginMCPOAuthServer(serverName, runtimeName)
	if connectServer == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "OAuth MCP server is not configured in the active runtime"})
		return
	}
	result, err := manager.Auth(r.Context(), mcppkg.McpOAuthRequest{Server: connectServer, Action: "begin"})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	authURL := _stringFromAny(result["authorization_url"])
	opened := false
	if authURL != "" && s.cfg.OpenURL != nil {
		if err := s.cfg.OpenURL(authURL); err == nil {
			opened = true
		}
	}
	writeJSON(w, http.StatusOK, pluginMCPOAuthBeginResponse{
		PluginID:         registered.Metadata.ID,
		Server:           serverName,
		ConnectServer:    connectServer,
		Status:           _stringFromAny(result["status"]),
		AuthorizationURL: authURL,
		RedirectURI:      _stringFromAny(result["redirect_uri"]),
		Message:          _stringFromAny(result["message"]),
		Opened:           opened,
		Auth:             result,
	})
}

func (s *Server) handleMcpOAuthCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	manager := s.cfg.MCPManager
	if manager == nil {
		writeMcpOAuthCallbackHTML(w, http.StatusServiceUnavailable, "OAuth unavailable", "MCP manager is not configured.")
		return
	}
	query := r.URL.Query()
	if oauthError := strings.TrimSpace(query.Get("error")); oauthError != "" {
		description := strings.TrimSpace(query.Get("error_description"))
		if description == "" {
			description = oauthError
		}
		writeMcpOAuthCallbackHTML(w, http.StatusBadRequest, "OAuth authorization failed", description)
		return
	}
	code := strings.TrimSpace(query.Get("code"))
	state := strings.TrimSpace(query.Get("state"))
	if code == "" {
		writeMcpOAuthCallbackHTML(w, http.StatusBadRequest, "OAuth authorization failed", "The authorization callback did not include a code.")
		return
	}
	if state == "" {
		writeMcpOAuthCallbackHTML(w, http.StatusBadRequest, "OAuth authorization failed", "The authorization callback did not include state.")
		return
	}
	result, err := manager.Auth(r.Context(), mcppkg.McpOAuthRequest{
		Action: "exchange",
		Code:   code,
		State:  state,
	})
	if err != nil {
		writeMcpOAuthCallbackHTML(w, http.StatusBadRequest, "OAuth authorization failed", err.Error())
		return
	}
	status := _stringFromAny(result["status"])
	if status != "authenticated" {
		message := _stringFromAny(result["message"])
		if message == "" {
			message = fmt.Sprintf("OAuth completed with status %q.", status)
		}
		writeMcpOAuthCallbackHTML(w, http.StatusBadRequest, "OAuth authorization incomplete", message)
		return
	}
	serverName := _stringFromAny(result["server"])
	if serverName != "" {
		go s.reconnectMcpServerAfterOAuth(serverName)
	}
	writeMcpOAuthCallbackHTML(w, http.StatusOK, "OAuth complete", "You can return to TasteCode. The MCP server will reconnect automatically.")
}

func (s *Server) reconnectMcpServerAfterOAuth(serverName string) {
	if s == nil || s.cfg.MCPManager == nil || strings.TrimSpace(serverName) == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := s.cfg.MCPManager.RestartServer(ctx, serverName); err != nil {
		logger.Default().Error("webui.mcp_oauth_reconnect_failed", err, "server", serverName)
	}
}

func writeMcpOAuthCallbackHTML(w http.ResponseWriter, status int, title string, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	title = html.EscapeString(strings.TrimSpace(title))
	message = html.EscapeString(strings.TrimSpace(message))
	if title == "" {
		title = "OAuth"
	}
	if message == "" {
		message = "You can return to TasteCode."
	}
	fmt.Fprintf(w, `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title>
<style>
body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;background:#101114;color:#f1f1f1;margin:0;min-height:100vh;display:grid;place-items:center}
main{max-width:520px;padding:32px;text-align:center}
h1{font-size:24px;margin:0 0 12px}
p{color:#b9bec8;line-height:1.5;margin:0}
</style>
</head>
<body><main><h1>%s</h1><p>%s</p></main></body>
</html>`, title, title, message)
}

func (s *Server) handleChatHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodDelete && r.Method != http.MethodPost {
		methodNotAllowed(w, "GET, DELETE, POST")
		return
	}
	workspaceRoot, workspaceOK := s.requestChatHistoryWorkspaceRoot(r)
	if !workspaceOK {
		if r.Method == http.MethodGet {
			writeJSON(w, http.StatusOK, chatHistoryResponse{History: []chatHistoryDTO{}})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspace root is invalid"})
		return
	}
	if r.Method == http.MethodDelete || r.Method == http.MethodPost {
		if r.Method == http.MethodPost {
			action, err := parseChatHistoryMutationAction(r)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
				return
			}
			if action != "clear" && action != "delete" && action != "archive" && action != "archive_all" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "action must be archive"})
				return
			}
		}
		archived, err := s.archiveProjectChatHistory(workspaceRoot)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, chatHistoryMutationResponse{Archived: archived, Removed: archived})
		return
	}
	history, err := s.chatHistorySummaries(r.Context(), workspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if limit := normalizeWebUISettings(s.cfg.Settings).ChatHistoryLimit; limit > 0 && len(history) > limit {
		history = history[:limit]
	}
	writeJSON(w, http.StatusOK, chatHistoryResponse{History: history})
}

func (s *Server) handleChatHistoryItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodDelete && r.Method != http.MethodPost {
		methodNotAllowed(w, "GET, DELETE, POST")
		return
	}
	rawID := strings.TrimPrefix(r.URL.Path, "/api/chat-history/")
	if strings.TrimSpace(rawID) == "" || strings.Contains(rawID, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "chat id is required"})
		return
	}
	chatID, err := urlPathUnescape(rawID)
	if err != nil || strings.TrimSpace(chatID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid chat id"})
		return
	}
	workspaceRoot, workspaceOK := s.requestChatHistoryWorkspaceRoot(r)
	if !workspaceOK {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "chat history not found"})
		return
	}
	if r.Method == http.MethodGet {
		conversation, ok, err := s.loadChatHistoryConversation(chatID, workspaceRoot)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "chat history not found"})
			return
		}
		writeJSON(w, http.StatusOK, conversation)
		return
	}
	handle, ok, err := s.resolveChatHistoryHandle(r.Context(), chatID, workspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "chat history not found"})
		return
	}
	if r.Method == http.MethodDelete || r.Method == http.MethodPost {
		if r.Method == http.MethodPost {
			action, err := parseChatHistoryMutationAction(r)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
				return
			}
			if action != "delete" && action != "remove" && action != "archive" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "action must be archive"})
				return
			}
		}
		repo, err := s.chatHistoryRepository(r.Context(), workspaceRoot)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if err := repo.Archive(r.Context(), handle); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, chatHistoryMutationResponse{Archived: 1, Removed: 1})
		return
	}
}

func parseChatHistoryMutationAction(r *http.Request) (string, error) {
	action := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("action")))
	if action != "" || r.Body == nil {
		return action, nil
	}
	var req chatHistoryMutationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		if err == io.EOF {
			return "", nil
		}
		return "", err
	}
	return strings.ToLower(strings.TrimSpace(req.Action)), nil
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	workspaceRoot, workspaceOK := s.requestChatHistoryWorkspaceRoot(r)
	if !workspaceOK {
		writeJSON(w, http.StatusOK, sessionListResponse{Sessions: []sessionDTO{}})
		return
	}
	repo, err := s.chatHistoryRepository(r.Context(), workspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	summaries, err := repo.List(r.Context(), persist.ListSessionsQuery{
		WorkspaceRoot:   workspaceRoot,
		ActiveSessionID: s.activeChatHistorySessionID(workspaceRoot),
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	sessions := make([]sessionDTO, 0, len(summaries))
	for _, summary := range summaries {
		var handle persist.SessionHandle
		if loaded, loadErr := repo.Load(r.Context(), persist.SessionRef{ID: summary.ID}); loadErr == nil {
			handle = loaded.Handle
		}
		sessions = append(sessions, sessionDTOFromSummary(workspaceRoot, summary, handle))
	}
	sort.SliceStable(sessions, func(i, j int) bool {
		if sessions[i].Active != sessions[j].Active {
			return sessions[i].Active
		}
		return sessions[i].Modified > sessions[j].Modified
	})
	writeJSON(w, http.StatusOK, sessionListResponse{Sessions: sessions})
}

func sessionDTOFromSummary(workspaceRoot string, summary persist.SessionSummary, handle persist.SessionHandle) sessionDTO {
	backend := strings.TrimSpace(handle.Backend)
	uri := strings.TrimSpace(handle.URI)
	dto := sessionDTO{
		ID:       summary.ID,
		Backend:  backend,
		URI:      uri,
		Status:   summary.Status,
		Active:   summary.Active,
		Modified: timestampMSRFC3339(firstNonZeroUint64(summary.ModifiedEpochMillis, summary.UpdatedAtMS)),
	}
	if backend == persist.BackendJSONL {
		path := localSessionURIPath(uri)
		if path == "" {
			return dto
		}
		if rel, err := filepath.Rel(strings.TrimSpace(workspaceRoot), path); err == nil && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
			dto.Path = filepath.ToSlash(rel)
		} else {
			dto.Path = filepath.ToSlash(path)
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			dto.Size = info.Size()
			dto.Modified = info.ModTime().Format(time.RFC3339)
		}
	}
	return dto
}

func localSessionURIPath(uri string) string {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return ""
	}
	if filepath.IsAbs(uri) {
		return filepath.Clean(uri)
	}
	if strings.HasPrefix(uri, "file://") {
		if parsed, err := url.Parse(uri); err == nil {
			return filepath.Clean(parsed.Path)
		}
	}
	return ""
}

func firstNonZeroUint64(values ...uint64) uint64 {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}
	return 0
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	workspaceRoot := s.requestWorkspaceRoot(r)
	summary, diff, truncated, err := workspaceGitDiff(r.Context(), workspaceRoot)
	resp := diffResponse{
		Diff:          diff,
		HasChanges:    strings.TrimSpace(diff) != "" || len(summary.Files) > 0,
		Truncated:     truncated,
		BaseRef:       summary.BaseRef,
		HeadRef:       summary.HeadRef,
		DefaultBranch: summary.DefaultBranch,
		Warning:       summary.Warning,
	}
	if err != nil {
		resp.Error = err.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleGitStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	status, err := workspaceGitStatus(r.Context(), s.requestWorkspaceRoot(r))
	if err != nil {
		status.Error = err.Error()
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleGitCheckout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req gitCheckoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	branch := strings.TrimSpace(req.Branch)
	workspaceRoot := s.requestWorkspaceRoot(r)
	if err := validateGitBranchName(r.Context(), workspaceRoot, branch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := checkoutGitBranch(r.Context(), workspaceRoot, branch); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	status, err := workspaceGitStatus(r.Context(), workspaceRoot)
	if err != nil {
		status.Error = err.Error()
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleGitAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req gitActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	workspaceRoot := s.requestWorkspaceRoot(r)
	message, output, err := runWorkspaceGitAction(r.Context(), workspaceRoot, req)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	status, statusErr := workspaceGitStatus(r.Context(), workspaceRoot)
	if statusErr != nil {
		status.Error = statusErr.Error()
	}
	writeJSON(w, http.StatusOK, gitActionResponse{
		Action:  strings.TrimSpace(req.Action),
		Message: message,
		Output:  output,
		Status:  status,
	})
}

func (s *Server) handleGitApplyPatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req gitApplyPatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	workspaceRoot := s.requestWorkspaceRoot(r)
	output, err := applyWorkspaceGitPatch(r.Context(), workspaceRoot, req.Patch, req.Reverse)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "output": output})
		return
	}
	status, statusErr := workspaceGitStatus(r.Context(), workspaceRoot)
	if statusErr != nil {
		status.Error = statusErr.Error()
	}
	action := "reapply_turn"
	message := "Latest turn changes reapplied"
	if req.Reverse {
		action = "undo_turn"
		message = "Latest turn changes undone"
	}
	writeJSON(w, http.StatusOK, gitActionResponse{
		Action:  action,
		Message: message,
		Output:  output,
		Status:  status,
	})
}

func (s *Server) handleGitComments(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		comments, err := readGitReviewComments(s.requestWorkspaceRoot(r))
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]interface{}{"comments": []gitReviewComment{}, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"comments": comments})
	case http.MethodPost:
		var req gitReviewCommentRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		comment := gitReviewComment{
			ID:        fmt.Sprintf("comment-%d", time.Now().UnixNano()),
			File:      strings.TrimSpace(req.File),
			Line:      max(0, req.Line),
			Body:      strings.TrimSpace(req.Body),
			Author:    strings.TrimSpace(req.Author),
			State:     "open",
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
		}
		if comment.Body == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "comment body is required"})
			return
		}
		comments, err := appendGitReviewComment(s.requestWorkspaceRoot(r), comment)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]interface{}{"comments": comments})
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
	}
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	limit := 300
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "limit must be a positive integer"})
			return
		}
		limit = min(parsed, 2000)
	}
	scope := s.logRequestScope(r)
	sources := candidateLogSources(s.cfg, scope.sessionIDs())
	resp := logsResponse{
		Sources: make([]logSourceDTO, 0, len(sources)),
		Lines:   make([]logLineDTO, 0, limit),
		Scope: logScopeDTO{
			ChatID:    scope.chatID,
			SessionID: scope.primarySessionID(),
			Workspace: filepath.ToSlash(scope.workspaceRoot),
		},
	}
	perSource := max(20, limit/max(1, len(sources)))
	for _, source := range sources {
		info, err := os.Stat(source.Path)
		dto := logSourceDTO{Kind: source.Kind, Path: filepath.ToSlash(source.Path)}
		if err != nil {
			if !os.IsNotExist(err) {
				dto.Error = err.Error()
			}
			resp.Sources = append(resp.Sources, dto)
			continue
		}
		if info.IsDir() {
			dto.Error = "source is a directory"
			resp.Sources = append(resp.Sources, dto)
			continue
		}
		dto.Exists = true
		dto.Size = info.Size()
		dto.Modified = info.ModTime().Format(time.RFC3339)
		lines, readErr := tailLogLines(source.Path, perSource, 2*1024*1024)
		if readErr != nil {
			dto.Error = readErr.Error()
			resp.Sources = append(resp.Sources, dto)
			continue
		}
		resp.Sources = append(resp.Sources, dto)
		for _, line := range lines {
			if strings.TrimSpace(line) == "" {
				continue
			}
			parsed := parseLogLineDTO(source, line)
			if !scope.matches(parsed, source) {
				continue
			}
			resp.Lines = append(resp.Lines, parsed)
		}
	}
	sort.SliceStable(resp.Lines, func(i, j int) bool {
		left, leftErr := time.Parse(time.RFC3339Nano, resp.Lines[i].Timestamp)
		right, rightErr := time.Parse(time.RFC3339Nano, resp.Lines[j].Timestamp)
		if leftErr == nil && rightErr == nil && !left.Equal(right) {
			return left.Before(right)
		}
		return resp.Lines[i].Source < resp.Lines[j].Source
	})
	if len(resp.Lines) > limit {
		resp.Lines = resp.Lines[len(resp.Lines)-limit:]
	}
	writeJSON(w, http.StatusOK, resp)
}

type logRequestScope struct {
	chatID        string
	workspaceRoot string
	sessionID     string
	agentIDs      map[string]bool
}

func (s *Server) logRequestScope(r *http.Request) logRequestScope {
	scope := logRequestScope{agentIDs: map[string]bool{}}
	if r != nil {
		scope.chatID = strings.TrimSpace(r.URL.Query().Get("chatId"))
		scope.sessionID = strings.TrimSpace(firstNonEmpty(
			r.URL.Query().Get("sessionId"),
			r.URL.Query().Get("sessionID"),
		))
	}
	scope.workspaceRoot = s.requestWorkspaceRoot(r)
	if scope.sessionID == "" && scope.chatID != "" && s.cfg.LogSessionForChat != nil {
		if sessionID, err := s.cfg.LogSessionForChat(scope.chatID, scope.workspaceRoot); err == nil {
			scope.sessionID = strings.TrimSpace(sessionID)
		}
	}
	if workforce := s.currentWorkforce(r); workforce != nil {
		for _, team := range workforce.Teams {
			for _, agent := range team.Agents {
				if id := strings.TrimSpace(agent.AgentID); id != "" {
					scope.agentIDs[id] = true
				}
			}
		}
		for _, agent := range workforce.Agents {
			if id := strings.TrimSpace(agent.AgentID); id != "" {
				scope.agentIDs[id] = true
			}
		}
	}
	return scope
}

func (s logRequestScope) active() bool {
	return s.chatID != "" || s.sessionID != ""
}

func (s logRequestScope) primarySessionID() string {
	return strings.TrimSpace(s.sessionID)
}

func (s logRequestScope) sessionIDs() []string {
	if strings.TrimSpace(s.sessionID) == "" {
		return nil
	}
	return []string{strings.TrimSpace(s.sessionID)}
}

func (s logRequestScope) matches(line logLineDTO, source logSource) bool {
	if !s.active() {
		return true
	}
	if s.chatID != "" && strings.TrimSpace(line.ChatID) == s.chatID {
		return true
	}
	if s.sessionID != "" {
		if strings.TrimSpace(line.SessionID) == s.sessionID {
			return true
		}
		if strings.TrimSpace(source.SessionID) == s.sessionID {
			return true
		}
	}
	if len(s.agentIDs) > 0 {
		for _, key := range []string{"agent_id", "agentId", "agent"} {
			if s.agentIDs[strings.TrimSpace(line.Fields[key])] {
				return true
			}
		}
	}
	return false
}

type logSource struct {
	Kind      string
	Path      string
	SessionID string
}

func candidateLogSources(cfg Config, scopedSessionIDs []string) []logSource {
	seen := map[string]bool{}
	sources := make([]logSource, 0, 6)
	add := func(kind string, path string, sessionID string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		key := filepath.Clean(path)
		if seen[key] {
			return
		}
		seen[key] = true
		sources = append(sources, logSource{Kind: kind, Path: key, SessionID: strings.TrimSpace(sessionID)})
	}
	for _, path := range cfg.LogPaths {
		add("custom", path, "")
	}
	active := logger.Default()
	add("process", active.Path(), "")
	add("process", logger.DefaultLogPath(), "")
	sessionIDs := uniqueSortedStrings(scopedSessionIDs)
	if len(sessionIDs) == 0 && strings.TrimSpace(cfg.SessionID) != "" {
		sessionIDs = []string{strings.TrimSpace(cfg.SessionID)}
	}
	for _, sessionID := range sessionIDs {
		add("session", active.SessionLogPath(sessionID), sessionID)
		add("session", logger.DefaultSessionLogPath(sessionID), sessionID)
		add("trace", active.TracePath(sessionID), sessionID)
		add("trace", logger.DefaultTracePath(sessionID), sessionID)
	}
	return sources
}

func tailLogLines(path string, maxLines int, maxBytes int64) ([]string, error) {
	if maxLines <= 0 {
		return nil, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	size := info.Size()
	start := int64(0)
	if maxBytes > 0 && size > maxBytes {
		start = size - maxBytes
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if start > 0 {
		if _, err := file.Seek(start, io.SeekStart); err != nil {
			return nil, err
		}
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	text := strings.TrimRight(string(data), "\n")
	if start > 0 {
		if idx := strings.IndexByte(text, '\n'); idx >= 0 {
			text = text[idx+1:]
		}
	}
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	lines := strings.Split(text, "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return lines, nil
}

func parseLogLineDTO(source logSource, line string) logLineDTO {
	dto := logLineDTO{
		Kind:      source.Kind,
		Source:    filepath.ToSlash(source.Path),
		SessionID: strings.TrimSpace(source.SessionID),
		Line:      line,
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(line), &parsed); err != nil {
		dto.Message = previewLogMessage(line)
		return dto
	}
	dto.Timestamp = firstLogString(parsed, "time", "timestamp", "ts")
	dto.Level = strings.ToUpper(firstLogString(parsed, "level", "severity", "type"))
	dto.Message = firstLogString(parsed, "msg", "message", "name", "event")
	dto.ChatID = firstLogString(parsed, "chat_id", "chatId", "chat")
	if sessionID := firstLogString(parsed, "session_id", "sessionId", "session"); sessionID != "" {
		dto.SessionID = sessionID
	}
	dto.Error = firstLogString(parsed, "error", "err", "exception", "panic")
	dto.Fields = compactLogFields(parsed)
	if dto.Message == "" {
		dto.Message = previewLogMessage(line)
	}
	return dto
}

func compactLogFields(parsed map[string]interface{}) map[string]string {
	keys := []string{
		"tool", "tool_name", "toolName", "command", "path", "file", "cwd",
		"workspace", "workspaceRoot", "provider", "model", "status", "duration_ms",
		"exit_code", "operation", "phase", "turn_id", "request_id",
		"agent_id", "agentId", "agent", "name", "activity", "event", "derived_state",
		"manifest_file", "output_file", "workspace_mode",
	}
	fields := map[string]string{}
	for _, key := range keys {
		if value, ok := parsed[key]; ok {
			text := strings.TrimSpace(fmt.Sprint(value))
			if text != "" && text != "<nil>" {
				fields[key] = text
			}
		}
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

func firstLogString(parsed map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value, ok := parsed[key]; ok {
			text := strings.TrimSpace(fmt.Sprint(value))
			if text != "" && text != "<nil>" {
				return text
			}
		}
	}
	return ""
}

func previewLogMessage(line string) string {
	line = strings.TrimSpace(line)
	if len(line) > 160 {
		return line[:160] + "..."
	}
	return line
}

func (s *Server) handleTurn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.cfg.Submit == nil && s.cfg.SubmitChat == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "submit handler is not configured"})
		return
	}

	var req turnRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	if strings.TrimSpace(req.Input) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "input is required"})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming is not supported"})
		return
	}

	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Accel-Buffering", "no")

	start := time.Now()
	encoder := json.NewEncoder(w)
	writer := &streamWriter{encoder: encoder, flusher: flusher}
	workspaceRoot := firstNonEmpty(strings.TrimSpace(req.WorkspaceRoot), s.requestWorkspaceRoot(r))
	if s.cfg.SubmitChat != nil {
		s.handleChatTurnStream(r, req, writer, workspaceRoot, start)
		return
	}

	writer.Write(streamEvent{Type: "start"})
	stopHeartbeat := startTurnStreamHeartbeat(r.Context(), writer, start)
	defer stopHeartbeat()
	turnGit := captureTurnGitSnapshot(r.Context(), workspaceRoot)

	emit := func(event tui.BubbleREPLStreamEvent) {
		for _, outbound := range s.convertStreamEvent(event) {
			writer.Write(outbound)
		}
	}
	var result tui.BubbleREPLSubmitResult
	var err error
	if !s.turnMu.TryLock() {
		writer.Write(streamEvent{Type: "queued"})
		s.turnMu.Lock()
	}
	defer s.turnMu.Unlock()
	turnCtx := r.Context()
	if req.DangerouslyDisableSandbox {
		turnCtx = runtimepkg.ContextWithDangerouslyDisableSandbox(turnCtx)
	}
	result, err = s.cfg.Submit(turnCtx, req.Input, emit)
	turnSummary := finishTurnGitSnapshot(r.Context(), turnGit)
	if err != nil {
		stopHeartbeat()
		writer.Flush()
		if summary := s.drainUIErrorSummary(); summary != nil {
			writer.Write(streamEvent{Type: "ui_error_summary", UIErrors: summary})
		}
		writer.Write(streamEvent{
			Type:       "error",
			Error:      err.Error(),
			Result:     submitResultFromTUI(result, turnSummary),
			DurationMS: time.Since(start).Milliseconds(),
		})
		return
	}
	stopHeartbeat()
	writer.Flush()
	if summary := s.drainUIErrorSummary(); summary != nil {
		writer.Write(streamEvent{Type: "ui_error_summary", UIErrors: summary})
	}
	writer.Write(streamEvent{
		Type:       "done",
		Result:     submitResultFromTUI(result, turnSummary),
		DurationMS: time.Since(start).Milliseconds(),
	})
}

func (s *Server) handleChatTurnStream(r *http.Request, req turnRequest, writer *streamWriter, workspaceRoot string, start time.Time) {
	chatID := strings.TrimSpace(req.ChatID)
	if chatID == "" {
		chatID = "default"
	}
	hub, started := s.chatTurnHub(chatID, req, workspaceRoot, start)
	if hub == nil {
		writer.Write(streamEvent{
			Type:  "error",
			Error: "chat turn is not available to resume; retry without resume to start a new turn",
		})
		return
	}
	if req.Resume && !started {
		writer.Write(streamEvent{Type: "heartbeat", DurationMS: time.Since(start).Milliseconds()})
	}
	events, unsubscribe := hub.Subscribe(req.AfterSeq)
	defer unsubscribe()
	for {
		select {
		case event, ok := <-events:
			if !ok {
				writer.Flush()
				return
			}
			writer.Write(event)
		case <-r.Context().Done():
			return
		}
	}
}

func (s *Server) chatTurnHub(chatID string, req turnRequest, workspaceRoot string, start time.Time) (*turnEventHub, bool) {
	key := turnContextKey(chatID)
	s.turnCancelMu.Lock()
	if current, ok := s.activeTurns[key]; ok && current.Hub != nil {
		if !current.Hub.Closed() || req.Resume {
			hub := current.Hub
			s.turnCancelMu.Unlock()
			return hub, false
		}
	}
	if req.Resume {
		s.turnCancelMu.Unlock()
		return nil, false
	}

	s.nextTurnID++
	turnID := s.nextTurnID
	hub := newTurnEventHub()
	turnCtx, cancel := context.WithCancel(context.Background())
	s.activeTurns[key] = activeTurn{ID: turnID, Cancel: cancel, Hub: hub}
	s.turnCancelMu.Unlock()

	go s.runChatTurn(turnCtx, cancel, turnID, chatID, workspaceRoot, req, hub, start)
	return hub, true
}

func (s *Server) runChatTurn(ctx context.Context, cancel context.CancelFunc, turnID uint64, chatID string, workspaceRoot string, req turnRequest, hub *turnEventHub, start time.Time) {
	defer cancel()
	defer hub.Close()
	defer s.finishChatTurn(chatID, turnID)

	hub.Publish(streamEvent{Type: "start"})
	stopHeartbeat := startTurnHubHeartbeat(ctx, hub, start)
	defer stopHeartbeat()
	turnGit := captureTurnGitSnapshot(context.Background(), workspaceRoot)
	emit := func(event tui.BubbleREPLStreamEvent) {
		for _, outbound := range s.convertStreamEvent(event) {
			hub.Publish(outbound)
		}
	}
	turnCtx := ctx
	if req.DangerouslyDisableSandbox {
		turnCtx = runtimepkg.ContextWithDangerouslyDisableSandbox(turnCtx)
	}
	result, err := s.cfg.SubmitChat(turnCtx, chatID, strings.TrimSpace(req.WorkspaceRoot), req.Input, req.ModelRoute, emit)
	turnSummary := finishTurnGitSnapshot(context.Background(), turnGit)
	if err != nil {
		stopHeartbeat()
		if summary := s.drainUIErrorSummary(); summary != nil {
			hub.Publish(streamEvent{Type: "ui_error_summary", UIErrors: summary})
		}
		hub.Publish(streamEvent{
			Type:       "error",
			Error:      err.Error(),
			Result:     submitResultFromTUI(result, turnSummary),
			DurationMS: time.Since(start).Milliseconds(),
		})
		return
	}
	stopHeartbeat()
	if summary := s.drainUIErrorSummary(); summary != nil {
		hub.Publish(streamEvent{Type: "ui_error_summary", UIErrors: summary})
	}
	hub.Publish(streamEvent{
		Type:       "done",
		Result:     submitResultFromTUI(result, turnSummary),
		DurationMS: time.Since(start).Milliseconds(),
	})
}

func (s *Server) handleWorkforce(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	workforce := s.currentWorkforce(r)
	if workforce == nil {
		writeJSON(w, http.StatusOK, workforceDTO{})
		return
	}
	writeJSON(w, http.StatusOK, workforceFromTUI(*workforce))
}

func (s *Server) currentWorkforce(r *http.Request) *tui.BubbleREPLWorkforceEvent {
	return s.currentWorkforceForWorkspace(s.requestWorkspaceRoot(r))
}

func (s *Server) currentWorkforceForWorkspace(workspaceRoot string) *tui.BubbleREPLWorkforceEvent {
	if s.cfg.WorkforceStatus != nil {
		if workforce := s.cfg.WorkforceStatus(); workforce != nil {
			if len(workforce.Teams) > 0 || len(workforce.Agents) > 0 {
				return workforce
			}
		}
	}
	return s.workforceFromTeamListRoot(workspaceRoot)
}

func (s *Server) workforceFromTeamList(r *http.Request) *tui.BubbleREPLWorkforceEvent {
	return s.workforceFromTeamListRoot(s.requestWorkspaceRoot(r))
}

func (s *Server) workforceFromTeamListRoot(workspaceRoot string) *tui.BubbleREPLWorkforceEvent {
	if strings.TrimSpace(workspaceRoot) == "" {
		return nil
	}
	event, err := webUITeamListWorkforce(context.Background(), workspaceRoot)
	if err != nil {
		logger.Default().Debug("webui workforce team_list fallback failed",
			"workspace_root", workspaceRoot,
			"error", err.Error(),
		)
		return nil
	}
	return event
}

func (s *Server) handleWorkforceEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if _, ok := w.(http.Flusher); !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming is not supported"})
		return
	}
	workspaceRoot := s.requestWorkspaceRoot(r)
	if strings.TrimSpace(workspaceRoot) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspaceRoot is required"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Accel-Buffering", "no")

	updates, unsubscribe := s.workforceHub.Subscribe(workspaceRoot)
	defer unsubscribe()
	writeSSEEvent(w, "ready", streamEvent{Type: "ready"})
	for {
		select {
		case event, ok := <-updates:
			if !ok {
				return
			}
			writeSSEEvent(w, event.Type, event)
		case <-r.Context().Done():
			return
		}
	}
}

func (h *workforcePubSub) Subscribe(workspaceRoot string) (<-chan streamEvent, func()) {
	if h == nil {
		ch := make(chan streamEvent)
		close(ch)
		return ch, func() {}
	}
	key := filepath.Clean(strings.TrimSpace(workspaceRoot))
	ch := make(chan streamEvent, 16)
	h.mu.Lock()
	topic := h.topics[key]
	if topic == nil {
		topic = &workforceTopic{
			workspaceRoot: key,
			subscribers:   make(map[chan streamEvent]struct{}),
		}
		h.topics[key] = topic
	}
	topic.subscribers[ch] = struct{}{}
	if topic.cancel == nil {
		ctx, cancel := context.WithCancel(context.Background())
		topic.cancel = cancel
		go h.runTopic(ctx, key)
	}
	h.mu.Unlock()
	unsubscribe := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		topic := h.topics[key]
		if topic == nil {
			return
		}
		delete(topic.subscribers, ch)
		if len(topic.subscribers) == 0 {
			if topic.cancel != nil {
				topic.cancel()
			}
			delete(h.topics, key)
		}
	}
	return ch, unsubscribe
}

func (h *workforcePubSub) runTopic(ctx context.Context, key string) {
	h.publishCurrent(key)
	interval := workforcePubSubInterval
	if interval <= 0 {
		interval = 2 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			h.publishCurrent(key)
		case <-ctx.Done():
			return
		}
	}
}

func (h *workforcePubSub) publishCurrent(key string) {
	h.mu.Lock()
	topic := h.topics[key]
	h.mu.Unlock()
	if topic == nil || h.provider == nil {
		return
	}
	workforce := h.provider(topic.workspaceRoot)
	if workforce == nil || (len(workforce.Teams) == 0 && len(workforce.Agents) == 0) {
		return
	}
	dto := workforceFromTUI(*workforce)
	payload, err := json.Marshal(dto)
	if err != nil {
		return
	}
	fingerprint := string(payload)
	h.mu.Lock()
	topic = h.topics[key]
	if topic == nil || topic.lastKey == fingerprint {
		h.mu.Unlock()
		return
	}
	topic.lastKey = fingerprint
	subscribers := make([]chan streamEvent, 0, len(topic.subscribers))
	for ch := range topic.subscribers {
		subscribers = append(subscribers, ch)
	}
	h.mu.Unlock()
	event := streamEvent{Type: "workforce", Workforce: dto}
	for _, ch := range subscribers {
		select {
		case ch <- event:
		default:
		}
	}
}

func (s *Server) handleTurnStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req turnStopRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	chatID := strings.TrimSpace(req.ChatID)
	if chatID == "" {
		chatID = "default"
	}
	if s.cancelTurn(chatID) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "stopping"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "not_running"})
}

func (s *Server) beginTurnContext(parent context.Context, chatID string) (context.Context, func()) {
	key := turnContextKey(chatID)
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)

	s.turnCancelMu.Lock()
	s.nextTurnID++
	turnID := s.nextTurnID
	s.activeTurns[key] = activeTurn{ID: turnID, Cancel: cancel}
	s.turnCancelMu.Unlock()

	finish := func() {
		cancel()
		s.turnCancelMu.Lock()
		if current, ok := s.activeTurns[key]; ok && current.ID == turnID {
			delete(s.activeTurns, key)
		}
		s.turnCancelMu.Unlock()
	}
	return ctx, finish
}

func (s *Server) finishChatTurn(chatID string, turnID uint64) {
	key := turnContextKey(chatID)
	s.turnCancelMu.Lock()
	if current, ok := s.activeTurns[key]; ok && current.ID == turnID {
		current.Cancel = nil
		s.activeTurns[key] = current
	}
	s.turnCancelMu.Unlock()

	retention := turnStreamReplayRetention
	if retention <= 0 {
		return
	}
	time.AfterFunc(retention, func() {
		s.turnCancelMu.Lock()
		if current, ok := s.activeTurns[key]; ok && current.ID == turnID && current.Cancel == nil {
			delete(s.activeTurns, key)
		}
		s.turnCancelMu.Unlock()
	})
}

func (s *Server) cancelTurn(chatID string) bool {
	key := turnContextKey(chatID)
	s.turnCancelMu.Lock()
	turn, ok := s.activeTurns[key]
	if ok && turn.Cancel != nil {
		delete(s.activeTurns, key)
	}
	s.turnCancelMu.Unlock()
	if !ok || turn.Cancel == nil {
		return false
	}
	turn.Cancel()
	return true
}

func turnContextKey(chatID string) string {
	key := strings.TrimSpace(chatID)
	if key == "" {
		return "default"
	}
	return key
}

func startTurnStreamHeartbeat(ctx context.Context, writer *streamWriter, started time.Time) func() {
	interval := turnStreamHeartbeatInterval
	if interval <= 0 {
		return func() {}
	}
	done := make(chan struct{})
	var once sync.Once
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				writer.Write(streamEvent{
					Type:       "heartbeat",
					DurationMS: time.Since(started).Milliseconds(),
				})
			case <-done:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	return func() {
		once.Do(func() {
			close(done)
		})
	}
}

func startTurnHubHeartbeat(ctx context.Context, hub *turnEventHub, started time.Time) func() {
	interval := turnStreamHeartbeatInterval
	if interval <= 0 || hub == nil {
		return func() {}
	}
	done := make(chan struct{})
	var once sync.Once
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				hub.Publish(streamEvent{
					Type:       "heartbeat",
					DurationMS: time.Since(started).Milliseconds(),
				})
			case <-done:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	return func() {
		once.Do(func() {
			close(done)
		})
	}
}

func (s *Server) handleAsk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/ask/")
	if strings.TrimSpace(id) == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ask id is required"})
		return
	}
	var req askRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}

	s.askMu.Lock()
	pending, ok := s.asks[id]
	if ok {
		delete(s.asks, id)
	}
	s.askMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "ask prompt is no longer pending"})
		return
	}

	select {
	case pending.Reply <- req.Answer:
		writeJSON(w, http.StatusOK, map[string]string{"status": "answered"})
	case <-time.After(5 * time.Second):
		writeJSON(w, http.StatusGatewayTimeout, map[string]string{"error": "timed out sending answer"})
	}
}

func (s *Server) handleTerminals(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, terminalListResponse{Terminals: s.terminalDTOs()})
	case http.MethodPost:
		var req terminalCreateRequest
		if r.Body != nil {
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
				return
			}
		}
		s.terminalMu.Lock()
		terminal := s.createTerminalLocked(req.Name, req.CWD)
		dto := terminalToDTO(terminal)
		s.terminalMu.Unlock()
		writeJSON(w, http.StatusCreated, dto)
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
	}
}

func (s *Server) handleTerminalAction(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/terminals/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 2 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id := parts[0]
	switch parts[1] {
	case "ws":
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		s.handleTerminalWebSocket(w, r, id)
	case "run":
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		s.handleTerminalRun(w, r, id)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleTerminalRun(w http.ResponseWriter, r *http.Request, id string) {
	var req terminalRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	command := strings.TrimSpace(req.Command)
	if command == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "command is required"})
		return
	}

	s.terminalMu.Lock()
	terminal, ok := s.terminals[id]
	s.terminalMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "terminal not found"})
		return
	}
	event := runTerminalCommand(r.Context(), terminal.CWD, command)
	s.terminalMu.Lock()
	terminal.History = append(terminal.History, event)
	if len(terminal.History) > 200 {
		terminal.History = append([]terminalEventDTO(nil), terminal.History[len(terminal.History)-200:]...)
	}
	s.terminalMu.Unlock()
	writeJSON(w, http.StatusOK, event)
}

func (s *Server) handleTerminalWebSocket(w http.ResponseWriter, r *http.Request, id string) {
	terminal, ok := s.terminalByID(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "terminal not found"})
		return
	}
	if err := s.ensureTerminalPTY(terminal); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fmt.Sprintf("start terminal: %v", err)})
		return
	}
	conn, err := terminalWSUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	backlog, closed, exitCode, updates := s.subscribeTerminal(terminal)
	unsubscribed := false
	defer func() {
		if !unsubscribed {
			s.unsubscribeTerminal(terminal, updates)
		}
	}()
	if len(backlog) > 0 {
		if err := conn.WriteJSON(terminalWSMessage{Type: "output", Data: string(backlog)}); err != nil {
			return
		}
	}
	if closed {
		_ = conn.WriteJSON(terminalWSMessage{Type: "exit", ExitCode: exitCode})
		return
	}

	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		for msg := range updates {
			if err := conn.WriteJSON(msg); err != nil {
				return
			}
		}
	}()

	for {
		var msg terminalWSMessage
		if err := conn.ReadJSON(&msg); err != nil {
			break
		}
		switch msg.Type {
		case "input":
			if msg.Data != "" {
				if err := s.writeTerminalInput(terminal, msg.Data); err != nil {
					return
				}
			}
		case "resize":
			if msg.Cols > 0 && msg.Rows > 0 {
				if err := s.resizeTerminal(terminal, msg.Cols, msg.Rows); err != nil {
					return
				}
			}
		}
	}
	s.unsubscribeTerminal(terminal, updates)
	unsubscribed = true
	<-writeDone
}

func (s *Server) terminalByID(id string) (*terminalSession, bool) {
	s.terminalMu.Lock()
	defer s.terminalMu.Unlock()
	terminal, ok := s.terminals[id]
	return terminal, ok
}

func (s *Server) terminalDTOs() []terminalDTO {
	s.terminalMu.Lock()
	defer s.terminalMu.Unlock()
	terminals := make([]terminalDTO, 0, len(s.terminals))
	for _, terminal := range s.terminals {
		terminals = append(terminals, terminalToDTO(terminal))
	}
	sort.SliceStable(terminals, func(i, j int) bool {
		return terminals[i].ID < terminals[j].ID
	})
	return terminals
}

func (s *Server) createTerminalLocked(name string, cwd string) *terminalSession {
	s.nextTerminalID++
	id := fmt.Sprintf("term-%d", s.nextTerminalID)
	name = strings.TrimSpace(name)
	if name == "" {
		name = fmt.Sprintf("Terminal %d", s.nextTerminalID)
	}
	resolvedCWD := safeTerminalCWD(s.cfg.CWD, cwd)
	terminal := &terminalSession{
		ID:          id,
		Name:        name,
		CWD:         resolvedCWD,
		subscribers: make(map[chan terminalWSMessage]struct{}),
	}
	s.terminals[id] = terminal
	return terminal
}

func (s *Server) convertStreamEvent(event tui.BubbleREPLStreamEvent) []streamEvent {
	events := make([]streamEvent, 0, 8)
	if event.Text != "" {
		events = append(events, streamEvent{Type: "text", Text: event.Text})
	}
	if event.Reasoning != "" {
		events = append(events, streamEvent{Type: "reasoning", Reasoning: event.Reasoning})
	}
	if event.FinishReason != "" {
		events = append(events, streamEvent{Type: "finish", FinishReason: event.FinishReason})
	}
	if event.Tool != nil {
		events = append(events, streamEvent{Type: "tool", Tool: toolFromTUI(*event.Tool)})
	}
	if event.Ask != nil {
		askID := s.registerAsk(event.Ask.Reply)
		events = append(events, streamEvent{Type: "ask", Ask: &askDTO{
			ID:       askID,
			Question: event.Ask.Question,
			Options:  append([]string(nil), event.Ask.Options...),
			Multiple: event.Ask.Multiple,
		}})
	}
	if event.ContextWindow != nil {
		context := contextFromTUI(*event.ContextWindow)
		events = append(events, streamEvent{Type: "context", Context: &context})
	}
	if event.TokenSpeed != nil {
		events = append(events, streamEvent{Type: "token_speed", TokenSpeed: tokenSpeedFromTUI(*event.TokenSpeed)})
	}
	if event.Compaction != nil {
		events = append(events, streamEvent{Type: "compaction", Compaction: compactionFromTUI(*event.Compaction)})
	}
	if event.Workforce != nil {
		events = append(events, streamEvent{Type: "workforce", Workforce: workforceFromTUI(*event.Workforce)})
	}
	if event.Provider != nil {
		events = append(events, streamEvent{Type: "provider", Provider: providerFromTUI(event.Provider)})
	}
	if event.Superpower != nil {
		s.publishSuperpowerStatusToSubscribers(*event.Superpower)
		events = append(events, streamEvent{Type: "superpower_state_changed", Superpower: event.Superpower})
	}
	return events
}

func (s *Server) registerAsk(reply chan<- string) string {
	s.askMu.Lock()
	defer s.askMu.Unlock()
	s.nextAskID++
	id := fmt.Sprintf("ask-%d", s.nextAskID)
	s.asks[id] = pendingAsk{Reply: reply}
	return id
}

type streamWriter struct {
	mu            sync.Mutex
	encoder       *json.Encoder
	flusher       http.Flusher
	flushInterval time.Duration
	lastFlush     time.Time
	pendingFlush  bool
}

func (w *streamWriter) Write(event streamEvent) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.encoder.Encode(event); err != nil {
		return
	}
	if w.shouldFlushLocked(event) {
		w.flushLocked()
	}
}

func (w *streamWriter) shouldFlushLocked(event streamEvent) bool {
	if w.flusher == nil {
		return false
	}
	if streamEventFlushesImmediately(event) {
		return true
	}
	interval := w.flushInterval
	if interval == 0 {
		interval = turnStreamFlushInterval
	}
	if interval <= 0 {
		return true
	}
	now := time.Now()
	if w.lastFlush.IsZero() || now.Sub(w.lastFlush) >= interval {
		return true
	}
	w.pendingFlush = true
	return false
}

func (w *streamWriter) flushLocked() {
	w.flusher.Flush()
	w.lastFlush = time.Now()
	w.pendingFlush = false
}

func (w *streamWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.flusher == nil || !w.pendingFlush {
		return
	}
	w.flushLocked()
}

func streamEventFlushesImmediately(event streamEvent) bool {
	switch event.Type {
	case "text", "thinking", "reasoning":
		return false
	default:
		return true
	}
}

func submitResultFromTUI(result tui.BubbleREPLSubmitResult, turnSummary *turnSummaryDTO) *submitResultDTO {
	tools := make([]toolDTO, 0, len(result.Tools))
	for _, tool := range result.Tools {
		tools = append(tools, *toolFromTUI(tool))
	}
	return &submitResultDTO{
		Output:      result.Output,
		Tools:       tools,
		Context:     contextFromTUI(result.ContextWindow),
		Provider:    providerFromTUI(result.Provider),
		TurnSummary: turnSummary,
	}
}

func contextFromTUI(contextWindow tui.BubbleREPLContextWindow) contextDTO {
	used := contextWindow.Used
	rawUsed := uint32(0)
	overLimit := contextWindow.Max > 0 && contextWindow.Used > contextWindow.Max
	if overLimit {
		rawUsed = contextWindow.Used
		used = contextWindow.Max
	}
	return contextDTO{
		Used:      used,
		Max:       contextWindow.Max,
		RawUsed:   rawUsed,
		OverLimit: overLimit,
	}
}

func toolFromTUI(tool tui.BubbleREPLToolBlock) *toolDTO {
	name := strings.TrimSpace(tool.Name)
	if name == "" {
		name = "tool"
	}
	return &toolDTO{
		ID:         tool.ToolUseID,
		Name:       name,
		Input:      tool.Input,
		Output:     tool.Output,
		ImagePaths: append([]string(nil), tool.ImagePaths...),
		ImageURLs:  imageAssetURLs(tool.ImagePaths),
		IsError:    tool.IsError,
		Running:    tool.Running,
	}
}

func tokenSpeedFromTUI(speed tui.BubbleREPLTokenSpeed) *tokenSpeedDTO {
	return &tokenSpeedDTO{
		OutputTokens:       speed.OutputTokens,
		TokensPerSecond:    speed.TokensPerSecond,
		PromptProcessingMS: speed.PromptProcessingTime.Milliseconds(),
		TimeToFirstTokenMS: speed.TimeToFirstToken.Milliseconds(),
		DecodeMS:           speed.DecodeTime.Milliseconds(),
	}
}

func compactionFromTUI(event tui.BubbleREPLCompactionEvent) *compactionDTO {
	return &compactionDTO{
		Reason:              event.Reason,
		TaskKind:            event.TaskKind,
		BackupID:            event.BackupID,
		RemovedMessageCount: event.RemovedMessageCount,
		BeforeTokens:        event.BeforeTokens,
		AfterTokens:         event.AfterTokens,
	}
}

func workforceFromTUI(event tui.BubbleREPLWorkforceEvent) *workforceDTO {
	return &workforceDTO{
		Source: event.Source,
		Teams:  append([]tui.BubbleREPLTeamStatus(nil), event.Teams...),
		Agents: append([]tui.BubbleREPLAgentStatus(nil), event.Agents...),
	}
}

func providerFromTUI(provider *tui.BubbleREPLProviderInfo) *providerDTO {
	if provider == nil {
		return nil
	}
	return &providerDTO{
		Model:          provider.Model,
		Provider:       provider.Provider,
		ProviderHealth: provider.ProviderHealth,
		ProviderError:  provider.ProviderError,
		ContextMax:     provider.ContextMax,
	}
}

func (s *Server) pluginsResponse() pluginsResponse {
	manager, failures := s.pluginManager()
	items := make([]pluginDTO, 0)
	for _, summary := range manager.Summaries() {
		dto := pluginDTO{
			ID:          summary.ID,
			Name:        summary.Name,
			Description: summary.Description,
			Version:     summary.Version,
			Kind:        summary.Kind.String(),
			Enabled:     summary.Enabled,
			State:       summary.State.String(),
			LastError:   summary.LastError,
			ToolCount:   summary.ToolCount,
			Root:        filepath.ToSlash(summary.Root),
			MCPClient:   pluginMCPClientDTOFromSummary(summary.MCPClient),
		}
		if dto.ID == "" {
			dto.ID = summary.Metadata.ID
		}
		if dto.Name == "" {
			dto.Name = summary.Metadata.Name
		}
		if !summary.UI.IsEmpty() {
			ui := summary.UI
			dto.UI = &ui
		}
		if registered, err := manager.Get(summary.ID); err == nil {
			if rp, ok := registered.(*pluginpkg.RegisteredPlugin); ok {
				dto.MCP = s.pluginMCPSummary(rp)
			}
		}
		items = append(items, dto)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Enabled != items[j].Enabled {
			return items[i].Enabled
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
	failureDTOs := make([]failureDTO, 0, len(failures))
	for _, failure := range failures {
		item := failureDTO{
			PluginRoot: filepath.ToSlash(failure.PluginRoot),
			Kind:       failure.Kind.String(),
			Source:     filepath.ToSlash(failure.Source),
		}
		if failure.Err != nil {
			item.Error = failure.Err.Error()
		}
		failureDTOs = append(failureDTOs, item)
	}
	return pluginsResponse{Plugins: items, Failures: failureDTOs}
}

func (s *Server) mcpProvidersResponse() mcpproviderpkg.Response {
	manager, failures := s.pluginManager()
	return mcpproviderpkg.Compile(mcpproviderpkg.CompileInput{
		PluginManager:  manager,
		PluginFailures: failures,
		RuntimeConfig:  s.cfg.RuntimeConfig,
		MCPManager:     s.cfg.MCPManager,
		SecretPresent:  s.hasPluginMCPSecret,
	})
}

func (s *Server) findMCPProvider(id string) (mcpproviderpkg.Provider, bool) {
	response := s.mcpProvidersResponse()
	for _, provider := range response.Providers {
		if provider.ID == id || provider.RuntimeName == id {
			return provider, true
		}
	}
	return mcpproviderpkg.Provider{}, false
}

func (s *Server) pluginBackedMCPProvider(provider mcpproviderpkg.Provider) (*pluginpkg.RegisteredPlugin, pluginpkg.PluginMcpServerSpec, bool) {
	if strings.TrimSpace(provider.PluginID) == "" || strings.TrimSpace(provider.DeclaredName) == "" {
		return nil, pluginpkg.PluginMcpServerSpec{}, false
	}
	registered, ok := s.findRegisteredPlugin(provider.PluginID)
	if !ok {
		return nil, pluginpkg.PluginMcpServerSpec{}, false
	}
	spec, ok := registered.McpServers[provider.DeclaredName]
	if !ok {
		return nil, pluginpkg.PluginMcpServerSpec{}, false
	}
	return registered, spec, true
}

func pluginMCPSecretKeyDeclared(spec pluginpkg.PluginMcpServerSpec, key string) bool {
	key = strings.TrimSpace(key)
	if key == "" {
		return false
	}
	if secret, ok := spec.Env[key]; ok && secret.Secret {
		return true
	}
	if secret, ok := spec.Headers[key]; ok && secret.Secret {
		return true
	}
	return false
}

func (s *Server) mcpProviderLifecycleManager() mcpproviderpkg.LifecycleManager {
	return mcpproviderpkg.LifecycleManager{
		MCPManager:          s.cfg.MCPManager,
		ResolveServerConfig: s.mcpServerConfigForProvider,
	}
}

func (s *Server) applyMCPProviderRuntimeState(provider mcpproviderpkg.Provider, enabled bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := s.mcpProviderLifecycleManager().ApplyState(ctx, provider, enabled)
	return err
}

func (s *Server) mcpServerConfigForProvider(provider mcpproviderpkg.Provider) (mcppkg.ServerConfig, bool) {
	runtimeName := strings.TrimSpace(provider.RuntimeName)
	if runtimeName == "" {
		return mcppkg.ServerConfig{}, false
	}
	if _, spec, ok := s.pluginBackedMCPProvider(provider); ok {
		cfg := pluginpkg.MCPServerConfigFromPluginSpec(runtimeName, spec)
		s.applyPluginMCPSecretsToServerConfig(provider.PluginID, provider.DeclaredName, spec, &cfg)
		applyMCPProviderMetadataToServerConfig(&cfg, provider)
		return cfg, true
	}
	scoped := s.cfg.RuntimeConfig.FeatureConfig.Mcp.Get(runtimeName)
	if scoped != nil {
		cfg, ok := mcpServerConfigFromRuntimeConfig(runtimeName, scoped.Config)
		if ok {
			applyMCPProviderMetadataToServerConfig(&cfg, provider)
			return cfg, true
		}
	}
	if provider.Origin == mcpproviderpkg.OriginMCPConnect {
		entry, ok := s.mcpConnectRegistryEntry(provider)
		if !ok {
			return mcppkg.ServerConfig{}, false
		}
		cfg, ok := mcpconnect.ServerConfigFromEntry(entry)
		if !ok {
			return mcppkg.ServerConfig{}, false
		}
		if strings.TrimSpace(cfg.Name) == "" {
			cfg.Name = runtimeName
		}
		applyMCPProviderMetadataToServerConfig(&cfg, provider)
		return cfg, true
	}
	return mcppkg.ServerConfig{}, false
}

func applyMCPProviderMetadataToServerConfig(cfg *mcppkg.ServerConfig, provider mcpproviderpkg.Provider) {
	if cfg == nil {
		return
	}
	cfg.ProviderID = strings.TrimSpace(provider.ID)
	cfg.DisplayName = strings.TrimSpace(provider.DisplayName)
	cfg.ApprovalPolicy = config.NormalizeMCPProviderApprovalPolicy(provider.ApprovalPolicy)
}

func (s *Server) mcpConnectRegistryEntry(provider mcpproviderpkg.Provider) (mcpconnect.ClientEntry, bool) {
	registry := mcpconnect.NewRegistry(filepath.Join(webUIConfigHome(s.cfg.ConfigHome), "mcp-connect-clients.json"))
	entry, ok, err := registry.Get(firstNonEmpty(provider.ID, provider.RuntimeName))
	if err != nil || !ok {
		return mcpconnect.ClientEntry{}, false
	}
	return entry, true
}

func mcpServerConfigFromRuntimeConfig(name string, cfg config.McpServerConfig) (mcppkg.ServerConfig, bool) {
	switch c := cfg.(type) {
	case config.McpStdioServerConfig:
		return mcppkg.ServerConfig{Name: name, Transport: "stdio", Command: c.Command, Args: append([]string(nil), c.Args...), Env: webCloneStringMap(c.Env), StdioFraming: c.StdioFraming}, true
	case *config.McpStdioServerConfig:
		if c == nil {
			return mcppkg.ServerConfig{}, false
		}
		return mcpServerConfigFromRuntimeConfig(name, *c)
	case config.McpRemoteServerConfig:
		return mcppkg.ServerConfig{Name: name, Transport: webMCPRemoteTransport(c.Transport), URL: c.URL, Headers: webCloneStringMap(c.Headers), HeadersHelper: webStringPtrValue(c.HeadersHelper), OAuth: c.OAuth}, true
	case *config.McpRemoteServerConfig:
		if c == nil {
			return mcppkg.ServerConfig{}, false
		}
		return mcpServerConfigFromRuntimeConfig(name, *c)
	case config.McpWebSocketServerConfig:
		return mcppkg.ServerConfig{Name: name, Transport: "websocket", URL: c.URL, Headers: webCloneStringMap(c.Headers), HeadersHelper: webStringPtrValue(c.HeadersHelper)}, true
	case *config.McpWebSocketServerConfig:
		if c == nil {
			return mcppkg.ServerConfig{}, false
		}
		return mcpServerConfigFromRuntimeConfig(name, *c)
	case config.McpManagedProxyServerConfig:
		headers := map[string]string{}
		if strings.TrimSpace(c.ID) != "" {
			headers["X-TasteCode-MCP-Proxy-ID"] = strings.TrimSpace(c.ID)
		}
		return mcppkg.ServerConfig{Name: name, Transport: "managed_proxy", URL: c.URL, Headers: headers}, true
	case *config.McpManagedProxyServerConfig:
		if c == nil {
			return mcppkg.ServerConfig{}, false
		}
		return mcpServerConfigFromRuntimeConfig(name, *c)
	default:
		return mcppkg.ServerConfig{}, false
	}
}

func webMCPRemoteTransport(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "sse":
		return "sse"
	case "streamable_http":
		return "streamable_http"
	default:
		return "http"
	}
}

func webCloneStringMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	copied := make(map[string]string, len(values))
	for key, value := range values {
		copied[key] = value
	}
	return copied
}

func webStringPtrValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func (s *Server) applyPluginMCPSecretsToServerConfig(pluginID, serverName string, spec pluginpkg.PluginMcpServerSpec, cfg *mcppkg.ServerConfig) {
	if cfg == nil {
		return
	}
	for key, secret := range spec.Env {
		if !secret.Secret {
			continue
		}
		if value, ok := s.pluginMCPSecret(pluginID, serverName, key); ok {
			if cfg.Env == nil {
				cfg.Env = map[string]string{}
			}
			cfg.Env[key] = value
		}
	}
	for key, secret := range spec.Headers {
		if !secret.Secret {
			continue
		}
		if value, ok := s.pluginMCPSecret(pluginID, serverName, key); ok {
			if cfg.Headers == nil {
				cfg.Headers = map[string]string{}
			}
			cfg.Headers[key] = value
		}
	}
}

func (s *Server) pluginMCPSecret(pluginID, serverName, key string) (string, bool) {
	s.pluginMCPMu.RLock()
	defer s.pluginMCPMu.RUnlock()
	value, ok := s.pluginMCPSecrets[pluginmcppkg.MissingSecretStorageKey(pluginID, serverName, key)]
	return value, ok
}

func (s *Server) setPluginMCPSecret(pluginID, serverName, key, value string) error {
	storageKey := pluginmcppkg.MissingSecretStorageKey(pluginID, serverName, key)
	s.pluginMCPMu.Lock()
	defer s.pluginMCPMu.Unlock()
	if s.pluginMCPSecrets == nil {
		s.pluginMCPSecrets = map[string]string{}
	}
	next := make(map[string]string, len(s.pluginMCPSecrets)+1)
	for existingKey, existingValue := range s.pluginMCPSecrets {
		next[existingKey] = existingValue
	}
	next[storageKey] = value
	if err := pluginmcppkg.WriteFileSecretStore(pluginMCPSecretStorePath(s.cfg.ConfigHome), next); err != nil {
		return err
	}
	s.pluginMCPSecrets = next
	return nil
}

func (s *Server) hasPluginMCPSecret(pluginID, serverName, key string) bool {
	_, ok := s.pluginMCPSecret(pluginID, serverName, key)
	return ok
}

func (s *Server) findRegisteredPlugin(id string) (*pluginpkg.RegisteredPlugin, bool) {
	manager, _ := s.pluginManager()
	for _, item := range manager.List() {
		registered, ok := item.(*pluginpkg.RegisteredPlugin)
		if !ok {
			continue
		}
		if registered.Metadata.ID == id || registered.Name() == id {
			return registered, true
		}
	}
	return nil, false
}

func (s *Server) pluginMCPSummary(plugin *pluginpkg.RegisteredPlugin) pluginMCPSummaryDTO {
	status := s.pluginMCPStatusResponse(plugin)
	return status.Summary
}

func pluginMCPClientDTOFromSummary(summary pluginpkg.PluginMCPClientSummary) pluginMCPClientDTO {
	return pluginMCPClientDTO{
		ClientKind:              summary.ClientKind,
		SourceURL:               summary.SourceURL,
		Intent:                  summary.Intent,
		ServerKey:               summary.ServerKey,
		TransportSummary:        summary.TransportSummary,
		AuthStatus:              summary.AuthStatus,
		Status:                  summary.Status,
		LastTestResult:          summary.LastTestResult,
		DiscoveredToolCount:     summary.DiscoveredToolCount,
		DiscoveredResourceCount: summary.DiscoveredResourceCount,
	}
}

func (s *Server) pluginMCPStatusResponse(plugin *pluginpkg.RegisteredPlugin) pluginMCPStatusResponse {
	if plugin == nil {
		return pluginMCPStatusResponse{Servers: []pluginMCPServerDTO{}}
	}
	servers := make([]pluginMCPServerDTO, 0, len(plugin.McpServers))
	names := make([]string, 0, len(plugin.McpServers))
	for name := range plugin.McpServers {
		names = append(names, name)
	}
	sort.Strings(names)
	summary := pluginMCPSummaryDTO{DeclaredCount: len(names)}
	toolNameSet := map[string]struct{}{}
	toolSet := map[string]struct{}{}
	addTool := func(serverName, toolName, description string) {
		toolName = strings.TrimSpace(toolName)
		if toolName == "" || toolName == "__list_tools" || toolName == "list_tools" {
			return
		}
		toolNameSet[toolName] = struct{}{}
		toolKey := serverName + "\x00" + toolName
		if _, ok := toolSet[toolKey]; ok {
			return
		}
		toolSet[toolKey] = struct{}{}
		summary.Tools = append(summary.Tools, pluginMCPToolDTO{
			Name:        toolName,
			ServerName:  serverName,
			Description: strings.TrimSpace(description),
		})
	}
	for _, name := range names {
		spec := plugin.McpServers[name]
		runtimeName := pluginpkg.PluginMcpRuntimeServerName(plugin.Metadata.ID, name)
		server := pluginMCPServerDTO{
			DeclaredName:    name,
			RuntimeName:     runtimeName,
			Transport:       pluginMCPServerTransport(spec),
			URL:             strings.TrimSpace(spec.URL),
			AuthType:        pluginMCPServerAuthType(spec),
			AuthRequired:    pluginMCPServerAuthRequired(spec),
			State:           string(pluginmcppkg.StateReady),
			Phase:           "declared",
			SmokeTests:      make([]pluginMCPSmokeDTO, 0, len(spec.SmokeTests)),
			Toolsets:        pluginMCPToolsetsDTO(spec.Toolsets),
			DefaultToolsets: append([]string(nil), spec.DefaultToolsets...),
			ToolsetsSource:  strings.TrimSpace(spec.ToolsetsSource),
			ToolsetsHeader:  strings.TrimSpace(spec.ToolsetsHeader),
			ToolsHeader:     strings.TrimSpace(spec.ToolsHeader),
			ReadOnlyHeader:  strings.TrimSpace(spec.ReadOnlyHeader),
			LockdownHeader:  strings.TrimSpace(spec.LockdownHeader),
			InsidersHeader:  strings.TrimSpace(spec.InsidersHeader),
		}
		if spec.OAuth != nil {
			server.ConnectServer = s.resolvePluginMCPOAuthServer(name, runtimeName)
			server.CanOAuthConnect = server.ConnectServer != ""
			server.OAuthStatus = s.pluginMCPOAuthStatus(server.ConnectServer)
		}
		cachedTools := s.cachedPluginMCPTools(name, runtimeName)
		if len(cachedTools) > 0 {
			server.ToolCount = len(cachedTools)
			for _, tool := range cachedTools {
				addTool(name, tool.RawName, tool.Tool.Description)
			}
		}
		for _, smoke := range spec.SmokeTests {
			if len(cachedTools) == 0 {
				addTool(name, smoke.Tool, smoke.Name)
			}
			server.SmokeTests = append(server.SmokeTests, pluginMCPSmokeDTO{Name: smoke.Name, Tool: smoke.Tool, State: string(pluginmcppkg.StateReady)})
		}
		missing := s.pluginMCPMissingSecrets(plugin.Metadata.ID, name, spec)
		if len(missing) > 0 {
			server.State = string(pluginmcppkg.StateBlockedMissingSecret)
			server.MissingSecrets = missing
			summary.BlockedCount++
		} else {
			summary.ReadyCount++
		}
		servers = append(servers, server)
	}
	toolNames := make([]string, 0, len(toolNameSet))
	for toolName := range toolNameSet {
		toolNames = append(toolNames, toolName)
	}
	sort.Strings(toolNames)
	summary.ToolNames = toolNames
	summary.ToolCount = len(toolNames)
	sort.Slice(summary.Tools, func(i, j int) bool {
		if summary.Tools[i].ServerName != summary.Tools[j].ServerName {
			return summary.Tools[i].ServerName < summary.Tools[j].ServerName
		}
		return summary.Tools[i].Name < summary.Tools[j].Name
	})
	summary.Servers = servers
	return pluginMCPStatusResponse{PluginID: plugin.Metadata.ID, Servers: servers, Summary: summary}
}

func pluginMCPToolsetsDTO(toolsets []pluginpkg.PluginMcpToolsetSpec) []pluginMCPToolsetDTO {
	if len(toolsets) == 0 {
		return nil
	}
	out := make([]pluginMCPToolsetDTO, 0, len(toolsets))
	for _, toolset := range toolsets {
		name := strings.TrimSpace(toolset.Name)
		if name == "" {
			continue
		}
		out = append(out, pluginMCPToolsetDTO{
			Name:         name,
			Description:  strings.TrimSpace(toolset.Description),
			Availability: strings.TrimSpace(toolset.Availability),
			URL:          strings.TrimSpace(toolset.URL),
			ReadOnlyURL:  strings.TrimSpace(toolset.ReadOnlyURL),
			Default:      toolset.Default,
			Special:      toolset.Special,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func pluginMCPServerTransport(spec pluginpkg.PluginMcpServerSpec) string {
	transport := strings.TrimSpace(spec.Transport)
	if transport == "" {
		return "stdio"
	}
	return transport
}

func pluginMCPServerAuthType(spec pluginpkg.PluginMcpServerSpec) string {
	if spec.OAuth != nil {
		return "oauth"
	}
	if strings.TrimSpace(spec.HeadersHelper) != "" || len(spec.Headers) > 0 {
		return "headers"
	}
	if len(spec.Env) > 0 {
		return "env"
	}
	return "none"
}

func pluginMCPServerAuthRequired(spec pluginpkg.PluginMcpServerSpec) bool {
	if spec.OAuth != nil || strings.TrimSpace(spec.HeadersHelper) != "" {
		return true
	}
	for _, secret := range spec.Env {
		if secret.Required {
			return true
		}
	}
	for _, secret := range spec.Headers {
		if secret.Required {
			return true
		}
	}
	return false
}

func (s *Server) resolvePluginMCPOAuthServer(declaredName string, runtimeName string) string {
	if s == nil || s.cfg.MCPManager == nil {
		return ""
	}
	if resolved, ok := s.cfg.MCPManager.ResolveServerName(runtimeName); ok {
		return resolved
	}
	if resolved, ok := s.cfg.MCPManager.ResolveServerName(declaredName); ok {
		return resolved
	}
	return ""
}

func (s *Server) cachedPluginMCPTools(declaredName string, runtimeName string) []mcppkg.ManagedMcpTool {
	if s == nil || s.cfg.MCPManager == nil {
		return nil
	}
	if tools := s.cfg.MCPManager.CachedToolsForServer(runtimeName); len(tools) > 0 {
		return tools
	}
	return s.cfg.MCPManager.CachedToolsForServer(declaredName)
}

func (s *Server) pluginMCPOAuthStatus(connectServer string) string {
	if strings.TrimSpace(connectServer) == "" || s == nil || s.cfg.MCPManager == nil {
		return "not_configured"
	}
	result, err := s.cfg.MCPManager.Auth(context.Background(), mcppkg.McpOAuthRequest{Server: connectServer, Action: "status"})
	if err != nil {
		return "error"
	}
	status := _stringFromAny(result["status"])
	if status == "" {
		return "unknown"
	}
	return status
}

func (s *Server) pluginMCPMissingSecrets(pluginID, serverName string, spec pluginpkg.PluginMcpServerSpec) []pluginMCPMissingSecretDTO {
	missing := []pluginMCPMissingSecretDTO{}
	addMissing := func(key string, secret pluginpkg.PluginMcpSecretSpec) {
		if !secret.Required {
			return
		}
		storageKey := pluginmcppkg.MissingSecretStorageKey(pluginID, serverName, key)
		s.pluginMCPMu.RLock()
		_, ok := s.pluginMCPSecrets[storageKey]
		s.pluginMCPMu.RUnlock()
		if !ok {
			scope := strings.TrimSpace(secret.Scope)
			if scope == "" {
				scope = "user"
			}
			missing = append(missing, pluginMCPMissingSecretDTO{Key: key, Prompt: secret.Prompt, Scope: scope})
		}
	}
	for key, secret := range spec.Env {
		addMissing(key, secret)
	}
	for key, secret := range spec.Headers {
		addMissing(key, secret)
	}
	sort.SliceStable(missing, func(i, j int) bool { return missing[i].Key < missing[j].Key })
	return missing
}

func (s *Server) pluginMCPGuideBundleDir(bundleName string) string {
	configHome := webUIConfigHome(s.cfg.ConfigHome)
	installRoot := filepath.Join(configHome, "plugins", "installed")
	if s.cfg.PluginConfig.InstallRoot != nil && strings.TrimSpace(*s.cfg.PluginConfig.InstallRoot) != "" {
		installRoot = resolveWebUIPath(configHome, strings.TrimSpace(*s.cfg.PluginConfig.InstallRoot))
	}
	name := strings.TrimSpace(bundleName)
	if name == "" {
		name = "user-mcp"
	}
	name = strings.Trim(filepath.Base(name), ". ")
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "user-mcp"
	}
	return filepath.Join(installRoot, name)
}

func (s *Server) pluginManager() (*pluginpkg.PluginManager, []pluginpkg.PluginLoadFailure) {
	configHome := webUIConfigHome(s.cfg.ConfigHome)
	managerConfig := pluginpkg.NewManagerConfig(configHome)
	managerConfig.EnabledPlugins = copyPluginEnabledMap(s.cfg.PluginConfig.EnabledPlugins)
	managerConfig.ExternalDirs = resolveWebUIPluginDirs(s.cfg.CWD, s.cfg.PluginConfig.ExternalDirectories)
	if s.cfg.PluginConfig.InstallRoot != nil && strings.TrimSpace(*s.cfg.PluginConfig.InstallRoot) != "" {
		managerConfig.InstallRoot = resolveWebUIPath(configHome, strings.TrimSpace(*s.cfg.PluginConfig.InstallRoot))
	}
	if s.cfg.PluginConfig.RegistryPath != nil && strings.TrimSpace(*s.cfg.PluginConfig.RegistryPath) != "" {
		managerConfig.RegistryPath = resolveWebUIPath(configHome, strings.TrimSpace(*s.cfg.PluginConfig.RegistryPath))
	}
	if s.cfg.PluginConfig.BundledRoot != nil && strings.TrimSpace(*s.cfg.PluginConfig.BundledRoot) != "" {
		managerConfig.BundledRoot = resolveWebUIPath(configHome, strings.TrimSpace(*s.cfg.PluginConfig.BundledRoot))
	} else {
		managerConfig.BundledRoot = findWebUIBundledPluginsRoot(s.cfg.CWD, configHome)
	}
	manager := pluginpkg.NewPluginManagerWithConfig(managerConfig)
	manager.SetMCPConnectRegistry(mcpconnect.NewRegistry(filepath.Join(configHome, "mcp-connect-clients.json")))
	_, failures := manager.DiscoverConfigured()
	return manager, failures
}

func webUIConfigHome(configHome string) string {
	configHome = strings.TrimSpace(configHome)
	if configHome == "" {
		if home, err := os.UserHomeDir(); err == nil {
			configHome = filepath.Join(home, ".tastecode")
		} else {
			configHome = ".tastecode"
		}
	}
	if filepath.Base(configHome) != ".tastecode" {
		configHome = filepath.Join(configHome, ".tastecode")
	}
	return filepath.Clean(configHome)
}

func pluginMCPSecretStorePath(configHome string) string {
	return pluginmcppkg.SecretStorePath(webUIConfigHome(configHome))
}

func loadPluginMCPSecrets(configHome string) map[string]string {
	values, err := pluginmcppkg.LoadFileSecretStore(pluginMCPSecretStorePath(configHome))
	if err != nil || values == nil {
		return map[string]string{}
	}
	return values
}

func webUISettingsPath(configDir string) string {
	configDir = strings.TrimSpace(configDir)
	if configDir == "" {
		configDir = ".tastecode"
	}
	if filepath.Base(configDir) != ".tastecode" {
		configDir = filepath.Join(configDir, ".tastecode")
	}
	return filepath.Join(configDir, "settings.json")
}

func decodeMCPProviderInstallDeepLink(raw string) (mcpproviderpkg.MarketplaceTemplate, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return mcpproviderpkg.MarketplaceTemplate{}, fmt.Errorf("install link is required")
	}
	payload := raw
	if parsed, err := url.Parse(raw); err == nil && parsed.Scheme != "" {
		if parsed.Scheme != "tastecode" || parsed.Host != "install-mcp" {
			return mcpproviderpkg.MarketplaceTemplate{}, fmt.Errorf("unsupported MCP install link")
		}
		payload = strings.TrimPrefix(parsed.Fragment, "#")
		if payload == "" && parsed.Opaque != "" {
			payload = strings.TrimPrefix(parsed.Opaque, "install-mcp#")
		}
	}
	payload = strings.TrimSpace(payload)
	if payload == "" {
		return mcpproviderpkg.MarketplaceTemplate{}, fmt.Errorf("install link payload is required")
	}
	var decoded []byte
	var decodeErr error
	for _, encoding := range []*base64.Encoding{base64.RawURLEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.StdEncoding} {
		decoded, decodeErr = encoding.DecodeString(payload)
		if decodeErr == nil {
			break
		}
	}
	if decodeErr != nil {
		return mcpproviderpkg.MarketplaceTemplate{}, fmt.Errorf("decode install link payload: %w", decodeErr)
	}
	var template mcpproviderpkg.MarketplaceTemplate
	if err := json.Unmarshal(decoded, &template); err != nil {
		return mcpproviderpkg.MarketplaceTemplate{}, fmt.Errorf("parse install template: %w", err)
	}
	return template, nil
}

func copyPluginEnabledMap(values map[string]bool) map[string]bool {
	copied := make(map[string]bool, len(values))
	for key, value := range values {
		copied[key] = value
	}
	return copied
}

func resolveWebUIPluginDirs(base string, dirs []string) []string {
	resolved := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		resolved = append(resolved, resolveWebUIPath(base, dir))
	}
	return resolved
}

func resolveWebUIPath(base string, value string) string {
	value = strings.TrimSpace(value)
	if value == "" || filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	if strings.TrimSpace(base) == "" {
		return filepath.Clean(value)
	}
	return filepath.Clean(filepath.Join(base, value))
}

func findWebUIBundledPluginsRoot(cwd string, configHome string) string {
	candidates := []string{}
	if strings.TrimSpace(configHome) != "" {
		candidates = append(candidates, filepath.Join(configHome, "plugins", "bundled"))
	}
	if strings.TrimSpace(cwd) != "" {
		abs, err := filepath.Abs(cwd)
		if err != nil {
			abs = cwd
		}
		for {
			candidates = append(candidates,
				filepath.Join(abs, "plugins"),
				filepath.Join(abs, "go", "plugins"),
			)
			parent := filepath.Dir(abs)
			if parent == abs {
				break
			}
			abs = parent
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return ""
}

func projectChatHistoryFromFile(path string) (chatHistoryDTO, bool) {
	data, err := os.Open(path)
	if err != nil {
		return chatHistoryDTO{}, false
	}
	defer data.Close()

	decoder := json.NewDecoder(data)
	title := ""
	preview := ""
	createdAt := ""
	updatedAt := ""
	userCount := 0
	assistantCount := 0
	for {
		var row map[string]interface{}
		if err := decoder.Decode(&row); err == io.EOF {
			break
		} else if err != nil {
			break
		}
		rowType := _stringFromAny(row["type"])
		if rowType == "session_meta" || rowType == "" {
			if createdAt == "" {
				createdAt = timestampAnyToRFC3339(row["created_at_ms"])
			}
			if updatedAt == "" {
				updatedAt = timestampAnyToRFC3339(row["updated_at_ms"])
			}
		}
		if rowType != "message" {
			continue
		}
		message, ok := row["message"].(map[string]interface{})
		if !ok {
			continue
		}
		role := _stringFromAny(message["role"])
		text := strings.TrimSpace(messageTextContent(message))
		if role == "" {
			continue
		}
		switch role {
		case "user":
			userCount++
			if text != "" {
				if title == "" {
					title = compactHistoryText(text, 72)
				}
				preview = compactHistoryText(text, 140)
			}
		case "assistant":
			assistantCount++
			if text != "" {
				preview = compactHistoryText(text, 140)
			}
		}
		if userCount+assistantCount >= 400 {
			break
		}
	}
	if title == "" {
		return chatHistoryDTO{}, false
	}
	chatID := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return chatHistoryDTO{
		ChatID:         chatID,
		Title:          title,
		Preview:        preview,
		CreatedAt:      createdAt,
		Updated:        updatedAt,
		TurnCount:      userCount,
		UserCount:      userCount,
		AssistantCount: assistantCount,
		MessageCount:   userCount + assistantCount,
	}, true
}

func (s *Server) loadChatHistoryConversation(chatID string, workspaceRoot string) (chatConversationResponse, bool, error) {
	logicalID := canonicalChatHistoryID(chatID)
	if logicalID == "" {
		return chatConversationResponse{}, false, nil
	}
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	repo, err := s.chatHistoryRepository(context.Background(), workspaceRoot)
	if err != nil {
		return chatConversationResponse{}, false, err
	}
	sessions, err := repo.List(context.Background(), persist.ListSessionsQuery{WorkspaceRoot: workspaceRoot})
	if err != nil {
		return chatConversationResponse{}, false, err
	}
	var summary *persist.SessionSummary
	for i := range sessions {
		if sessions[i].ID == logicalID {
			summary = &sessions[i]
			break
		}
	}
	if summary == nil {
		return chatConversationResponse{}, false, nil
	}
	loaded, err := repo.Load(context.Background(), persist.SessionRef{ID: summary.ID})
	if err != nil {
		return chatConversationResponse{}, false, err
	}
	loadedThrough := ""
	if summary.ModifiedEpochMillis > 0 {
		loadedThrough = time.UnixMilli(int64(summary.ModifiedEpochMillis)).UTC().Format(time.RFC3339Nano)
	} else if info, statErr := os.Stat(loaded.Handle.URI); statErr == nil {
		loadedThrough = info.ModTime().UTC().Format(time.RFC3339Nano)
	}
	title := chatHistoryTitleFromSession(loaded.Session, summary.ID, "")
	if title == "" {
		title = "Chat history"
	}
	return chatConversationResponse{
		ChatID:        summary.ID,
		Title:         title,
		Messages:      chatMessagesFromSession(loaded.Session),
		ModelRoute:    chatModelRouteFromSession(loaded.Session),
		LoadedThrough: loadedThrough,
	}, true, nil
}

func chatModelRouteFromSession(sess *sessionpkg.Session) ChatModelRoute {
	if sess == nil {
		return ChatModelRoute{}
	}
	model := strings.TrimSpace(sess.Model)
	if model == "" {
		return ChatModelRoute{}
	}
	return ChatModelRoute{Model: model}
}

func canonicalChatHistoryID(chatID string) string {
	id := strings.TrimSpace(chatID)
	for _, ext := range []string{".jsonl", ".json"} {
		if strings.HasSuffix(id, ext) {
			id = strings.TrimSuffix(id, ext)
			break
		}
	}
	const marker = ".rot-"
	idx := strings.LastIndex(id, marker)
	if idx > 0 && idx+len(marker) < len(id) {
		suffix := id[idx+len(marker):]
		allDigits := true
		for _, r := range suffix {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			id = id[:idx]
		}
	}
	return strings.TrimSpace(id)
}

func chatHistoryTitleFromSession(sess *sessionpkg.Session, sessionID string, fallback string) string {
	if sess == nil {
		return strings.TrimSpace(fallback)
	}
	if title := chatHistorySummaryTitle(sess.Title, sessionID); title != "" {
		return title
	}
	firstMessage := ""
	for _, message := range sess.Messages {
		text := strings.TrimSpace(message.TextContent())
		if text == "" {
			continue
		}
		if firstMessage == "" {
			firstMessage = text
		}
		if message.Role == types.MessageRoleUser {
			return compactHistoryText(text, 72)
		}
	}
	if firstMessage != "" {
		return compactHistoryText(firstMessage, 72)
	}
	return strings.TrimSpace(fallback)
}

func (s *Server) chatHistoryRepository(ctx context.Context, workspaceRoot string) (persist.Repository, error) {
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	if s.cfg.SessionRepository != nil {
		return s.cfg.SessionRepository(ctx, workspaceRoot)
	}
	return jsonlsession.FromCwd(workspaceRoot)
}

func (s *Server) chatHistorySummaries(ctx context.Context, workspaceRoot string) ([]chatHistoryDTO, error) {
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	repo, err := s.chatHistoryRepository(ctx, workspaceRoot)
	if err != nil {
		return nil, err
	}
	summaries, err := repo.List(ctx, persist.ListSessionsQuery{
		WorkspaceRoot:   workspaceRoot,
		ActiveSessionID: s.activeChatHistorySessionID(workspaceRoot),
	})
	if err != nil {
		return nil, err
	}
	history := make([]chatHistoryDTO, 0, len(summaries))
	for _, summary := range summaries {
		loaded, loadErr := repo.Load(ctx, persist.SessionRef{ID: summary.ID})
		if loadErr != nil {
			continue
		}
		item, ok := chatHistoryDTOFromSession(summary, loaded.Session)
		if !ok {
			continue
		}
		history = append(history, item)
	}
	sort.SliceStable(history, func(i, j int) bool {
		left := strings.TrimSpace(history[i].CreatedAt)
		right := strings.TrimSpace(history[j].CreatedAt)
		if left != right {
			return left > right
		}
		return history[i].ChatID > history[j].ChatID
	})
	return history, nil
}

func (s *Server) activeChatHistorySessionID(workspaceRoot string) string {
	if filepath.Clean(workspaceRoot) != filepath.Clean(strings.TrimSpace(s.cfg.CWD)) {
		return ""
	}
	if id := strings.TrimSpace(s.cfg.SessionID); id != "" {
		return id
	}
	return sessionIDFromPath(strings.TrimSpace(s.cfg.AutosavePath))
}

func chatHistoryDTOFromSession(summary persist.SessionSummary, sess *sessionpkg.Session) (chatHistoryDTO, bool) {
	title := chatHistorySummaryTitle(summary.Title, summary.ID)
	preview := strings.TrimSpace(summary.Preview)
	createdAt := ""
	updatedAt := ""
	userCount := 0
	assistantCount := 0
	firstMessage := ""
	if sess != nil {
		if title == "" {
			title = chatHistorySummaryTitle(sess.Title, summary.ID)
		}
		createdAt = timestampMSRFC3339(sess.CreatedAtMS)
		updatedAt = timestampMSRFC3339(sess.UpdatedAtMS)
		for _, message := range sess.Messages {
			text := strings.TrimSpace(message.TextContent())
			if text != "" && firstMessage == "" {
				firstMessage = text
			}
			switch message.Role {
			case types.MessageRoleUser:
				userCount++
				if text != "" {
					if title == "" {
						title = compactHistoryText(text, 72)
					}
					preview = compactHistoryText(text, 140)
				}
			case types.MessageRoleAssistant:
				assistantCount++
				if text != "" {
					preview = compactHistoryText(text, 140)
				}
			}
		}
	}
	if title == "" && firstMessage != "" {
		title = compactHistoryText(firstMessage, 72)
	}
	if title == "" && preview != "" {
		title = compactHistoryText(preview, 72)
	}
	if updatedAt == "" && summary.UpdatedAtMS > 0 {
		updatedAt = timestampMSRFC3339(summary.UpdatedAtMS)
	}
	if updatedAt == "" && summary.ModifiedEpochMillis > 0 {
		updatedAt = time.UnixMilli(int64(summary.ModifiedEpochMillis)).Format(time.RFC3339)
	}
	if createdAt == "" {
		createdAt = updatedAt
	}
	if title == "" {
		return chatHistoryDTO{}, false
	}
	status := strings.TrimSpace(summary.Status)
	if status == "" {
		status = "saved"
	}
	return chatHistoryDTO{
		ChatID:         summary.ID,
		Title:          title,
		Preview:        preview,
		CreatedAt:      createdAt,
		Updated:        updatedAt,
		TurnCount:      userCount,
		UserCount:      userCount,
		AssistantCount: assistantCount,
		MessageCount:   userCount + assistantCount,
		Active:         summary.Active,
		Running:        summary.Active,
		Status:         status,
	}, true
}

func chatHistorySummaryTitle(title string, sessionID string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return ""
	}
	if strings.TrimSpace(sessionID) != "" && title == strings.TrimSpace(sessionID) {
		return ""
	}
	return title
}

func timestampMSRFC3339(ms uint64) string {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(int64(ms)).Format(time.RFC3339)
}

func (s *Server) resolveChatHistoryHandle(ctx context.Context, chatID string, workspaceRoot string) (persist.SessionHandle, bool, error) {
	logicalID := canonicalChatHistoryID(chatID)
	if logicalID == "" {
		return persist.SessionHandle{}, false, nil
	}
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	repo, err := s.chatHistoryRepository(ctx, workspaceRoot)
	if err != nil {
		return persist.SessionHandle{}, false, err
	}
	summaries, err := repo.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: workspaceRoot})
	if err != nil {
		return persist.SessionHandle{}, false, err
	}
	for _, summary := range summaries {
		if summary.ID == logicalID {
			loaded, err := repo.Load(ctx, persist.SessionRef{ID: summary.ID})
			if err != nil {
				return persist.SessionHandle{}, false, err
			}
			return loaded.Handle, true, nil
		}
	}
	return persist.SessionHandle{}, false, nil
}

func (s *Server) archiveProjectChatHistory(workspaceRoot string) (int, error) {
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	repo, err := s.chatHistoryRepository(context.Background(), workspaceRoot)
	if err != nil {
		return 0, err
	}
	summaries, err := repo.List(context.Background(), persist.ListSessionsQuery{WorkspaceRoot: workspaceRoot})
	if err != nil {
		return 0, err
	}
	archived := 0
	for _, summary := range summaries {
		handle := persist.SessionHandle{ID: summary.ID, WorkspaceRoot: workspaceRoot, Backend: strings.TrimSpace(s.cfg.SessionBackend)}
		if archiveErr := repo.Archive(context.Background(), handle); archiveErr != nil {
			return archived, archiveErr
		}
		archived++
	}
	return archived, nil
}

func (s *Server) archiveChatHistoryPath(workspaceRoot string, path string) (string, error) {
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	root := filepath.Join(workspaceRoot, ".tastecode", "sessions")
	rel, err := filepath.Rel(root, path)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		rel = filepath.Base(path)
	}
	target := filepath.Join(workspaceRoot, ".tastecode", "archive", "sessions", rel)
	return archiveFile(path, target)
}

func archiveFile(source string, target string) (string, error) {
	target = uniqueArchivePath(target)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(source, target); err == nil {
		return target, nil
	}
	if err := copyFile(source, target); err != nil {
		return "", err
	}
	if err := os.Remove(source); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return target, nil
}

func uniqueArchivePath(path string) string {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return path
	}
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	suffix := strconv.FormatInt(time.Now().UnixNano(), 10)
	for i := 0; ; i++ {
		candidate := fmt.Sprintf("%s-%s%s", stem, suffix, ext)
		if i > 0 {
			candidate = fmt.Sprintf("%s-%s-%d%s", stem, suffix, i, ext)
		}
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}

func copyFile(source string, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(target)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(target)
		return closeErr
	}
	return nil
}

func sessionIDFromPath(path string) string {
	base := filepath.Base(strings.TrimSpace(path))
	ext := filepath.Ext(base)
	if ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	return strings.TrimSpace(base)
}

func chatMessagesFromSession(sess *sessionpkg.Session) []chatMessageDTO {
	if sess == nil {
		return []chatMessageDTO{}
	}
	messages := make([]chatMessageDTO, 0, len(sess.Messages))
	for _, message := range sess.Messages {
		role := string(message.Role)
		if role != "user" && role != "assistant" {
			continue
		}
		text := strings.TrimSpace(message.TextContent())
		if text == "" {
			continue
		}
		messages = append(messages, chatMessageDTO{
			Role: role,
			Text: text,
		})
	}
	return messages
}

func timestampAnyToRFC3339(value interface{}) string {
	millis := uint64(0)
	switch typed := value.(type) {
	case uint64:
		millis = typed
	case uint32:
		millis = uint64(typed)
	case int64:
		if typed > 0 {
			millis = uint64(typed)
		}
	case int:
		if typed > 0 {
			millis = uint64(typed)
		}
	case float64:
		if typed > 0 {
			millis = uint64(typed)
		}
	case json.Number:
		if parsed, err := typed.Int64(); err == nil && parsed > 0 {
			millis = uint64(parsed)
		}
	case string:
		if parsed, err := strconv.ParseUint(strings.TrimSpace(typed), 10, 64); err == nil {
			millis = parsed
		}
	}
	if millis == 0 {
		return ""
	}
	return time.UnixMilli(int64(millis)).UTC().Format(time.RFC3339Nano)
}

func messageTextContent(message map[string]interface{}) string {
	blocks, ok := message["blocks"].([]interface{})
	if !ok {
		return ""
	}
	var out strings.Builder
	for _, raw := range blocks {
		block, ok := raw.(map[string]interface{})
		if !ok || _stringFromAny(block["type"]) != "text" {
			continue
		}
		text := _stringFromAny(block["text"])
		if strings.TrimSpace(text) == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString(text)
	}
	return out.String()
}

func compactHistoryText(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if limit <= 0 || len(text) <= limit {
		return text
	}
	if limit <= 3 {
		return text[:limit]
	}
	return strings.TrimSpace(text[:limit-3]) + "..."
}

func _stringFromAny(value interface{}) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

func urlPathUnescape(value string) (string, error) {
	return url.PathUnescape(value)
}

func todoStorePath(baseDir, sessionID, persistencePath string) (string, error) {
	return sessionpkg.TodoStorePath(baseDir, sessionID, persistencePath)
}

func readTodoStore(path string) ([]todoDTO, string, error) {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []todoDTO{}, "", nil
		}
		return []todoDTO{}, "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return []todoDTO{}, info.ModTime().Format(time.RFC3339), err
	}
	todos, err := parseTodoStore(data)
	if err != nil {
		return []todoDTO{}, info.ModTime().Format(time.RFC3339), err
	}
	return todos, info.ModTime().Format(time.RFC3339), nil
}

func parseTodoStore(data []byte) ([]todoDTO, error) {
	var decoded interface{}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, err
	}
	return collectTodoDTOs(decoded), nil
}

func collectTodoDTOs(value interface{}) []todoDTO {
	switch typed := value.(type) {
	case []interface{}:
		todos := make([]todoDTO, 0, len(typed))
		for _, item := range typed {
			todos = append(todos, collectTodoDTOs(item)...)
		}
		return todos
	case map[string]interface{}:
		if nested := firstListValue(typed, "todos", "tasks", "items", "plan"); nested != nil {
			return collectTodoDTOs(nested)
		}
		content := firstStringValue(typed, "content", "task", "title", "text", "step")
		if strings.TrimSpace(content) == "" {
			return nil
		}
		return []todoDTO{{
			Content:    strings.TrimSpace(content),
			ActiveForm: strings.TrimSpace(firstStringValue(typed, "activeForm", "active_form", "active")),
			Status:     normalizeTodoStatus(firstStringValue(typed, "status", "state")),
		}}
	case string:
		content := strings.TrimSpace(typed)
		if content == "" {
			return nil
		}
		return []todoDTO{{Content: content, Status: "pending"}}
	default:
		return nil
	}
}

func firstListValue(values map[string]interface{}, keys ...string) interface{} {
	for _, key := range keys {
		if list, ok := values[key].([]interface{}); ok {
			return list
		}
	}
	return nil
}

func firstStringValue(values map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key]; ok && value != nil {
			text := strings.TrimSpace(fmt.Sprint(value))
			if text != "" {
				return text
			}
		}
	}
	return ""
}

func normalizeTodoStatus(status string) string {
	status = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(status, "-", "_")))
	switch {
	case status == "done" || status == "complete" || status == "completed":
		return "completed"
	case status == "active" || status == "running" || status == "in_progress":
		return "in_progress"
	default:
		return "pending"
	}
}

func buildFileEntryTree(root string, rel string, depth int) (fileEntryDTO, error) {
	root = filepath.Clean(root)
	path := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Stat(path)
	if err != nil {
		return fileEntryDTO{}, err
	}
	name := info.Name()
	if rel == "" {
		name = filepath.Base(root)
	}
	entry := fileEntryDTO{
		Name:     name,
		Path:     filepath.ToSlash(rel),
		IsDir:    info.IsDir(),
		Size:     info.Size(),
		Modified: info.ModTime().Format(time.RFC3339),
	}
	if !info.IsDir() || depth <= 0 {
		return entry, nil
	}
	children, err := os.ReadDir(path)
	if err != nil {
		return entry, nil
	}
	sort.SliceStable(children, func(i, j int) bool {
		if children[i].IsDir() != children[j].IsDir() {
			return children[i].IsDir()
		}
		return strings.ToLower(children[i].Name()) < strings.ToLower(children[j].Name())
	})
	for _, child := range children {
		if shouldSkipFileTreeEntry(child.Name()) {
			continue
		}
		childRel := child.Name()
		if rel != "" {
			childRel = filepath.ToSlash(filepath.Join(filepath.FromSlash(rel), child.Name()))
		}
		childEntry, childErr := buildFileEntryTree(root, childRel, depth-1)
		if childErr != nil {
			continue
		}
		entry.Children = append(entry.Children, childEntry)
		if len(entry.Children) >= 200 {
			break
		}
	}
	return entry, nil
}

func shouldSkipFileTreeEntry(name string) bool {
	switch name {
	case ".git", ".dart_tool", "build", "node_modules", "target", ".idea", ".vscode", ".DS_Store":
		return true
	default:
		return false
	}
}

type turnGitSnapshot struct {
	CWD                string
	StartRef           string
	PreTurnWorkingTree []gitpkg.ChangedFile
}

func captureTurnGitSnapshot(ctx context.Context, cwd string) turnGitSnapshot {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return turnGitSnapshot{}
	}
	startRef, err := gitpkg.HeadRef(ctx, cwd)
	if err != nil {
		return turnGitSnapshot{}
	}
	preTurnWorkingTree, _ := gitpkg.WorkingTreeSummary(ctx, cwd)
	return turnGitSnapshot{
		CWD:                cwd,
		StartRef:           startRef,
		PreTurnWorkingTree: preTurnWorkingTree,
	}
}

func finishTurnGitSnapshot(ctx context.Context, snapshot turnGitSnapshot) *turnSummaryDTO {
	if strings.TrimSpace(snapshot.CWD) == "" || strings.TrimSpace(snapshot.StartRef) == "" {
		return nil
	}
	summary, diff, truncated, err := workspaceTurnGitDiff(ctx, snapshot.CWD, snapshot.StartRef, snapshot.PreTurnWorkingTree)
	if err != nil && len(summary.Files) == 0 && strings.TrimSpace(diff) == "" {
		return nil
	}
	if len(summary.Files) == 0 && strings.TrimSpace(diff) == "" {
		return nil
	}
	dto := turnSummaryFromGit(summary, diff, truncated)
	if err != nil {
		dto.Error = err.Error()
	}
	return dto
}

func turnSummaryFromGit(summary gitpkg.DiffSummary, diff string, truncated bool) *turnSummaryDTO {
	files := make([]turnChangedFileDTO, 0, len(summary.Files))
	for _, file := range summary.Files {
		path := strings.TrimSpace(file.Path)
		if path == "" {
			continue
		}
		files = append(files, turnChangedFileDTO{
			Path:    path,
			Status:  file.Status,
			Added:   file.Added,
			Removed: file.Removed,
		})
	}
	return &turnSummaryDTO{
		ChangedFiles: files,
		GitDiff:      diff,
		Truncated:    truncated,
	}
}

func workspaceTurnGitDiff(ctx context.Context, cwd string, startRef string, preTurnWorkingTree []gitpkg.ChangedFile) (gitpkg.DiffSummary, string, bool, error) {
	if strings.TrimSpace(cwd) == "" || strings.TrimSpace(startRef) == "" {
		return gitpkg.DiffSummary{}, "", false, fmt.Errorf("turn git snapshot is not configured")
	}
	endRef, err := gitpkg.HeadRef(ctx, cwd)
	if err != nil {
		return gitpkg.DiffSummary{}, "", false, err
	}
	summary, err := gitpkg.TurnDiffSummarySince(ctx, cwd, startRef, endRef, preTurnWorkingTree)
	if err != nil {
		return summary, "", false, err
	}
	root := summary.RepoRoot
	if strings.TrimSpace(root) == "" {
		root = cwd
	}
	paths := trackedTurnDiffPaths(summary.Files)
	var out strings.Builder
	var firstErr error
	parts := []struct {
		Title string
		Args  []string
		Paths []string
	}{
		{Title: "Committed changes", Args: []string{"diff", "--no-ext-diff", startRef, endRef, "--"}},
		{Title: "Unstaged changes", Args: []string{"diff", "--no-ext-diff", endRef, "--"}, Paths: paths},
		{Title: "Staged changes", Args: []string{"diff", "--cached", "--no-ext-diff", endRef, "--"}, Paths: paths},
	}
	for _, part := range parts {
		if len(part.Paths) == 0 && part.Title != "Committed changes" {
			continue
		}
		args := append([]string(nil), part.Args...)
		args = append(args, part.Paths...)
		data, err := gitCombinedOutput(ctx, root, args...)
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", part.Title, err)
		}
		if strings.TrimSpace(string(data)) == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString("## ")
		out.WriteString(part.Title)
		out.WriteString("\n")
		out.Write(data)
	}
	untracked := gitUntrackedDiffSection(ctx, root, summary.Files)
	if untracked != "" {
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString(untracked)
	}
	diff := out.String()
	const maxDiffBytes = 512 * 1024
	if len(diff) > maxDiffBytes {
		return summary, diff[:maxDiffBytes] + "\n\n[diff truncated]\n", true, firstErr
	}
	return summary, diff, false, firstErr
}

func trackedTurnDiffPaths(files []gitpkg.ChangedFile) []string {
	seen := map[string]bool{}
	var paths []string
	for _, file := range files {
		if file.Status == "untracked" {
			continue
		}
		path := strings.TrimSpace(file.Path)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func gitCombinedOutput(ctx context.Context, cwd string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = cwd
	return cmd.CombinedOutput()
}

func workspaceGitDiff(ctx context.Context, cwd string) (gitpkg.DiffSummary, string, bool, error) {
	if strings.TrimSpace(cwd) == "" {
		return gitpkg.DiffSummary{}, "", false, fmt.Errorf("workspace cwd is not configured")
	}
	summary, err := gitpkg.ReviewDiffSummary(ctx, cwd)
	if err != nil {
		return summary, "", false, err
	}
	root := summary.RepoRoot
	base := summary.BaseRef
	if strings.TrimSpace(base) == "" {
		base = "HEAD"
	}
	var out strings.Builder
	var firstErr error
	parts := []struct {
		Title string
		Args  []string
	}{
		{Title: "Branch changes", Args: []string{"diff", "--no-ext-diff", base, "HEAD", "--"}},
		{Title: "Unstaged changes", Args: []string{"diff", "--no-ext-diff", "HEAD", "--"}},
		{Title: "Staged changes", Args: []string{"diff", "--cached", "--no-ext-diff", "HEAD", "--"}},
	}
	if summary.Warning != "" {
		parts = parts[1:]
	}
	for _, part := range parts {
		cmd := exec.CommandContext(ctx, "git", part.Args...)
		cmd.Dir = root
		data, err := cmd.CombinedOutput()
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", part.Title, err)
		}
		if strings.TrimSpace(string(data)) == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString("## ")
		out.WriteString(part.Title)
		out.WriteString("\n")
		out.Write(data)
	}
	untracked := gitUntrackedDiffSection(ctx, root, summary.Files)
	if untracked != "" {
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString(untracked)
	}
	diff := out.String()
	const maxDiffBytes = 512 * 1024
	if len(diff) > maxDiffBytes {
		return summary, diff[:maxDiffBytes] + "\n\n[diff truncated]\n", true, firstErr
	}
	return summary, diff, false, firstErr
}

func gitUntrackedDiffSection(ctx context.Context, root string, files []gitpkg.ChangedFile) string {
	var paths []string
	for _, file := range files {
		if file.Status == "untracked" && strings.TrimSpace(file.Path) != "" {
			paths = append(paths, file.Path)
		}
	}
	if len(paths) == 0 {
		return ""
	}
	sort.Strings(paths)
	var out strings.Builder
	out.WriteString("## Untracked files\n")
	for _, path := range paths {
		out.WriteString("diff --git a/")
		out.WriteString(path)
		out.WriteString(" b/")
		out.WriteString(path)
		out.WriteString("\n")
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			out.WriteString("[untracked file unavailable]\n")
			continue
		}
		out.WriteString("--- /dev/null\n")
		out.WriteString("+++ b/")
		out.WriteString(path)
		out.WriteString("\n")
		lines := strings.Split(string(data), "\n")
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		if len(lines) == 0 {
			continue
		}
		out.WriteString(fmt.Sprintf("@@ -0,0 +1,%d @@\n", len(lines)))
		for _, line := range lines {
			out.WriteString("+")
			out.WriteString(line)
			out.WriteString("\n")
		}
	}
	return out.String()
}

func workspaceGitStatus(ctx context.Context, cwd string) (gitStatusResponse, error) {
	root, err := gitOutput(ctx, cwd, "rev-parse", "--show-toplevel")
	resp := gitStatusResponse{Branches: []gitBranchDTO{}}
	if err != nil {
		return resp, fmt.Errorf("git repository not found: %w", err)
	}
	root = strings.TrimSpace(root)
	resp.Root = filepath.ToSlash(root)
	resp.CurrentBranch = strings.TrimSpace(gitOutputString(ctx, root, "branch", "--show-current"))
	resp.Head = strings.TrimSpace(gitOutputString(ctx, root, "rev-parse", "--short", "HEAD"))
	resp.Upstream = strings.TrimSpace(gitOutputString(ctx, root, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"))
	resp.Ahead, resp.Behind = gitAheadBehind(ctx, root, resp.Upstream)
	resp.Branches = gitBranchList(ctx, root, resp.CurrentBranch)
	resp.Dirty, resp.ChangedFiles, resp.Added, resp.Removed = gitReviewChangeStats(ctx, root)
	comments, commentErr := readGitReviewComments(root)
	if commentErr == nil {
		resp.ReviewComments = comments
	} else if resp.Error == "" {
		resp.Error = commentErr.Error()
	}
	return resp, nil
}

func gitOutput(ctx context.Context, cwd string, args ...string) (string, error) {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return "", fmt.Errorf("workspace cwd is not configured")
	}
	runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "git", args...)
	cmd.Dir = cwd
	data, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(data))
	if runCtx.Err() == context.DeadlineExceeded {
		return text, fmt.Errorf("git %s timed out", strings.Join(args, " "))
	}
	if err != nil {
		if text != "" {
			return text, fmt.Errorf("%s", text)
		}
		return text, err
	}
	return text, nil
}

func gitOutputString(ctx context.Context, cwd string, args ...string) string {
	out, err := gitOutput(ctx, cwd, args...)
	if err != nil {
		return ""
	}
	return out
}

func validateGitBranchName(ctx context.Context, cwd string, branch string) error {
	if branch == "" {
		return fmt.Errorf("branch is required")
	}
	if strings.HasPrefix(branch, "-") || strings.ContainsAny(branch, "\x00\r\n") {
		return fmt.Errorf("invalid branch name")
	}
	if _, err := gitOutput(ctx, cwd, "check-ref-format", "--branch", branch); err != nil {
		return fmt.Errorf("invalid branch name: %w", err)
	}
	return nil
}

func checkoutGitBranch(ctx context.Context, cwd string, branch string) error {
	branch = strings.TrimSpace(branch)
	if gitRefExists(ctx, cwd, "refs/heads/"+branch) {
		_, err := gitOutput(ctx, cwd, "switch", branch)
		return err
	}
	if gitRefExists(ctx, cwd, "refs/remotes/"+branch) {
		local := remoteTrackingLocalName(branch)
		if local == "" {
			return fmt.Errorf("cannot derive local branch name for remote branch %q", branch)
		}
		if gitRefExists(ctx, cwd, "refs/heads/"+local) {
			_, err := gitOutput(ctx, cwd, "switch", local)
			return err
		}
		_, err := gitOutput(ctx, cwd, "switch", "--track", branch)
		return err
	}
	_, err := gitOutput(ctx, cwd, "switch", branch)
	return err
}

func runWorkspaceGitAction(ctx context.Context, cwd string, req gitActionRequest) (string, string, error) {
	root, err := gitOutput(ctx, cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", fmt.Errorf("git repository not found: %w", err)
	}
	root = strings.TrimSpace(root)
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "commit", "auto_commit":
		return commitWorkspaceChanges(ctx, root, strings.TrimSpace(req.Message))
	case "push":
		return pushWorkspaceBranch(ctx, root)
	case "merge_default":
		return mergeWorkspaceDefaultBranch(ctx, root, strings.TrimSpace(req.Target))
	case "tag", "create_tag":
		return createWorkspaceTag(ctx, root, strings.TrimSpace(req.Tag), strings.TrimSpace(req.Message))
	default:
		return "", "", fmt.Errorf("unsupported git action %q", req.Action)
	}
}

func applyWorkspaceGitPatch(ctx context.Context, cwd string, patch string, reverse bool) (string, error) {
	if strings.TrimSpace(patch) == "" {
		return "", fmt.Errorf("patch is required")
	}
	root, err := gitOutput(ctx, cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("git repository not found: %w", err)
	}
	root = strings.TrimSpace(root)
	args := []string{"apply", "--whitespace=nowarn"}
	if reverse {
		args = append(args, "--reverse")
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(patch)
	data, err := cmd.CombinedOutput()
	output := strings.TrimSpace(string(data))
	if err != nil {
		if output != "" {
			return output, fmt.Errorf("git apply failed: %s", output)
		}
		return output, fmt.Errorf("git apply failed: %w", err)
	}
	return output, nil
}

func commitWorkspaceChanges(ctx context.Context, root string, message string) (string, string, error) {
	if strings.TrimSpace(gitOutputString(ctx, root, "status", "--porcelain=v1")) == "" {
		return "", "Working tree clean", nil
	}
	if message == "" {
		message = generateWorkspaceCommitMessage(ctx, root)
	}
	if message == "" {
		message = "chore: update workspace"
	}
	if _, err := gitOutput(ctx, root, "add", "-A"); err != nil {
		return message, "", fmt.Errorf("git add failed: %w", err)
	}
	out, err := gitOutput(ctx, root, "commit", "-m", message)
	if err != nil {
		return message, out, fmt.Errorf("git commit failed: %w", err)
	}
	return message, out, nil
}

func pushWorkspaceBranch(ctx context.Context, root string) (string, string, error) {
	branch := strings.TrimSpace(gitOutputString(ctx, root, "branch", "--show-current"))
	if branch == "" {
		return "", "", fmt.Errorf("cannot push detached HEAD")
	}
	upstream := strings.TrimSpace(gitOutputString(ctx, root, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"))
	args := []string{"push"}
	if upstream == "" {
		args = append(args, "-u", "origin", branch)
	}
	out, err := gitOutput(ctx, root, args...)
	if err != nil {
		return "", out, fmt.Errorf("git push failed: %w", err)
	}
	return "", out, nil
}

func mergeWorkspaceDefaultBranch(ctx context.Context, root string, target string) (string, string, error) {
	if target == "" {
		target = workspaceDefaultBranchRef(ctx, root)
	}
	if target == "" {
		return "", "", fmt.Errorf("default branch not found")
	}
	if strings.HasPrefix(target, "-") || strings.ContainsAny(target, "\x00\r\n") {
		return "", "", fmt.Errorf("invalid merge target")
	}
	if _, err := gitOutput(ctx, root, "fetch", "--all", "--prune"); err != nil {
		// Keep merge usable offline or with remotes that cannot be fetched.
		logger.Default().Debug("webui.git_fetch_before_merge_failed", "error", err.Error(), "target", target)
	}
	out, err := gitOutput(ctx, root, "merge", "--no-edit", target)
	if err != nil {
		return "", out, fmt.Errorf("git merge %s failed: %w", target, err)
	}
	return "", out, nil
}

func createWorkspaceTag(ctx context.Context, root string, tag string, message string) (string, string, error) {
	if tag == "" {
		tag = time.Now().Format("v2006.01.02-150405")
	}
	if strings.HasPrefix(tag, "-") || strings.ContainsAny(tag, "\x00\r\n") {
		return "", "", fmt.Errorf("invalid tag name")
	}
	if _, err := gitOutput(ctx, root, "check-ref-format", "refs/tags/"+tag); err != nil {
		return "", "", fmt.Errorf("invalid tag name: %w", err)
	}
	if message == "" {
		message = "Release " + tag
	}
	out, err := gitOutput(ctx, root, "tag", "-a", tag, "-m", message)
	if err != nil {
		return message, out, fmt.Errorf("git tag failed: %w", err)
	}
	return message, out, nil
}

func generateWorkspaceCommitMessage(ctx context.Context, root string) string {
	out := strings.TrimSpace(gitOutputString(ctx, root, "diff", "--cached", "--name-only"))
	if out == "" {
		out = strings.TrimSpace(gitOutputString(ctx, root, "diff", "--name-only"))
	}
	if out == "" {
		out = strings.TrimSpace(gitOutputString(ctx, root, "status", "--porcelain=v1"))
	}
	files := strings.Fields(out)
	if len(files) == 0 {
		return "chore: update workspace"
	}
	area := commitAreaFromPath(files[0])
	if len(files) == 1 {
		return fmt.Sprintf("chore: update %s", area)
	}
	return fmt.Sprintf("chore: update %s and related files", area)
}

func commitAreaFromPath(path string) string {
	path = strings.Trim(filepath.ToSlash(path), "/")
	if path == "" {
		return "workspace"
	}
	parts := strings.Split(path, "/")
	if len(parts) >= 2 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

func workspaceDefaultBranchRef(ctx context.Context, root string) string {
	for _, ref := range []string{"origin/HEAD", "refs/remotes/origin/HEAD"} {
		out := strings.TrimSpace(gitOutputString(ctx, root, "symbolic-ref", "--short", ref))
		if out != "" && !strings.HasSuffix(out, "/HEAD") {
			return out
		}
	}
	for _, candidate := range []string{"origin/main", "origin/master", "main", "master"} {
		if gitRefExists(ctx, root, "refs/remotes/"+candidate) || gitRefExists(ctx, root, "refs/heads/"+candidate) {
			return candidate
		}
	}
	return ""
}

func gitRefExists(ctx context.Context, cwd string, ref string) bool {
	if strings.TrimSpace(ref) == "" {
		return false
	}
	_, err := gitOutput(ctx, cwd, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

func remoteTrackingLocalName(branch string) string {
	branch = strings.TrimSpace(branch)
	remote, local, ok := strings.Cut(branch, "/")
	if !ok || strings.TrimSpace(remote) == "" {
		return ""
	}
	local = strings.TrimSpace(local)
	if local == "" || local == "HEAD" || strings.HasSuffix(local, "/HEAD") {
		return ""
	}
	return local
}

func gitBranchList(ctx context.Context, cwd string, current string) []gitBranchDTO {
	format := "%(refname:short)%09%(refname)%09%(HEAD)%09%(upstream:short)%09%(objectname:short)%09%(subject)%09%(committerdate:relative)"
	out := gitOutputString(ctx, cwd, "for-each-ref", "--sort=-committerdate", "--format="+format, "refs/heads", "refs/remotes")
	if strings.TrimSpace(out) == "" {
		return []gitBranchDTO{}
	}
	branches := make([]gitBranchDTO, 0)
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		parts := strings.SplitN(line, "\t", 7)
		if len(parts) < 1 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		if name == "" || strings.HasSuffix(name, "/HEAD") || seen[name] {
			continue
		}
		seen[name] = true
		refname := ""
		if len(parts) > 1 {
			refname = strings.TrimSpace(parts[1])
		}
		item := gitBranchDTO{Name: name, Current: name == current, Remote: strings.HasPrefix(refname, "refs/remotes/")}
		if len(parts) > 2 && strings.TrimSpace(parts[2]) == "*" {
			item.Current = true
		}
		if len(parts) > 3 {
			item.Upstream = strings.TrimSpace(parts[3])
		}
		if len(parts) > 4 {
			item.Commit = strings.TrimSpace(parts[4])
		}
		if len(parts) > 5 {
			item.Subject = strings.TrimSpace(parts[5])
		}
		if len(parts) > 6 {
			item.LastCommit = strings.TrimSpace(parts[6])
		}
		item.Ahead, item.Behind = gitAheadBehind(ctx, cwd, item.Upstream)
		branches = append(branches, item)
	}
	sort.SliceStable(branches, func(i, j int) bool {
		if branches[i].Current != branches[j].Current {
			return branches[i].Current
		}
		if branches[i].Remote != branches[j].Remote {
			return !branches[i].Remote
		}
		return strings.ToLower(branches[i].Name) < strings.ToLower(branches[j].Name)
	})
	return branches
}

func gitAheadBehind(ctx context.Context, cwd string, upstream string) (int, int) {
	upstream = strings.TrimSpace(upstream)
	if upstream == "" {
		return 0, 0
	}
	out := gitOutputString(ctx, cwd, "rev-list", "--left-right", "--count", upstream+"...HEAD")
	fields := strings.Fields(out)
	if len(fields) < 2 {
		return 0, 0
	}
	behind, _ := strconv.Atoi(fields[0])
	ahead, _ := strconv.Atoi(fields[1])
	return ahead, behind
}

func gitWorkspaceChangeStats(ctx context.Context, cwd string) (bool, int, int, int) {
	status := gitOutputString(ctx, cwd, "status", "--porcelain=v1")
	changed := map[string]bool{}
	for _, line := range strings.Split(status, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(line) < 3 {
			continue
		}
		path := strings.TrimSpace(line[2:])
		if idx := strings.Index(path, " -> "); idx >= 0 {
			path = strings.TrimSpace(path[idx+4:])
		}
		if path != "" {
			changed[path] = true
		}
	}
	added, removed := 0, 0
	for _, args := range [][]string{
		{"diff", "--numstat", "--"},
		{"diff", "--cached", "--numstat", "--"},
	} {
		out := gitOutputString(ctx, cwd, args...)
		for _, line := range strings.Split(out, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 3 {
				continue
			}
			if value, err := strconv.Atoi(fields[0]); err == nil {
				added += value
			}
			if value, err := strconv.Atoi(fields[1]); err == nil {
				removed += value
			}
			changed[strings.Join(fields[2:], " ")] = true
		}
	}
	return strings.TrimSpace(status) != "", len(changed), added, removed
}

func gitReviewChangeStats(ctx context.Context, cwd string) (bool, int, int, int) {
	summary, err := gitpkg.ReviewDiffSummary(ctx, cwd)
	if err != nil {
		return gitWorkspaceChangeStats(ctx, cwd)
	}
	added, removed := 0, 0
	for _, file := range summary.Files {
		added += file.Added
		removed += file.Removed
	}
	if added == 0 && removed == 0 {
		_, _, added, removed = gitWorkspaceChangeStats(ctx, cwd)
	}
	return len(summary.Files) > 0, len(summary.Files), added, removed
}

func gitReviewCommentsPath(cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return filepath.Join(".tastecode", "review-comments.json")
	}
	return filepath.Join(cwd, ".tastecode", "review-comments.json")
}

func readGitReviewComments(cwd string) ([]gitReviewComment, error) {
	path := gitReviewCommentsPath(cwd)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []gitReviewComment{}, nil
		}
		return []gitReviewComment{}, err
	}
	var comments []gitReviewComment
	if err := json.Unmarshal(data, &comments); err == nil {
		return normalizeGitReviewComments(comments), nil
	}
	var wrapped struct {
		Comments []gitReviewComment `json:"comments"`
	}
	if err := json.Unmarshal(data, &wrapped); err != nil {
		return []gitReviewComment{}, err
	}
	return normalizeGitReviewComments(wrapped.Comments), nil
}

func appendGitReviewComment(cwd string, comment gitReviewComment) ([]gitReviewComment, error) {
	comments, err := readGitReviewComments(cwd)
	if err != nil {
		return nil, err
	}
	comments = append(comments, comment)
	path := gitReviewCommentsPath(cwd)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(comments, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return nil, err
	}
	return comments, nil
}

func normalizeGitReviewComments(comments []gitReviewComment) []gitReviewComment {
	out := make([]gitReviewComment, 0, len(comments))
	for _, comment := range comments {
		comment.Body = strings.TrimSpace(comment.Body)
		if comment.Body == "" {
			continue
		}
		if comment.ID == "" {
			comment.ID = fmt.Sprintf("comment-%d", len(out)+1)
		}
		if comment.State == "" {
			comment.State = "open"
		}
		out = append(out, comment)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt > out[j].CreatedAt
	})
	return out
}

func (s *Server) ensureTerminalPTY(terminal *terminalSession) error {
	s.terminalMu.Lock()
	if terminal.ptyFile != nil || terminal.Closed {
		s.terminalMu.Unlock()
		return nil
	}
	cwd := terminal.CWD
	s.terminalMu.Unlock()

	cmd, ptyFile, err := startTerminalPTY(cwd)
	if err != nil {
		return err
	}

	s.terminalMu.Lock()
	if terminal.ptyFile != nil || terminal.Closed {
		s.terminalMu.Unlock()
		_ = ptyFile.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return nil
	}
	terminal.cmd = cmd
	terminal.ptyFile = ptyFile
	if terminal.subscribers == nil {
		terminal.subscribers = make(map[chan terminalWSMessage]struct{})
	}
	s.terminalMu.Unlock()

	go s.readTerminalOutput(terminal)
	return nil
}

func startTerminalPTY(cwd string) (*exec.Cmd, *os.File, error) {
	shell := terminalShellExecutable()
	cmd := exec.Command(shell, terminalShellArguments(shell)...)
	cmd.Dir = cwd
	cmd.Env = terminalEnvironment(cwd)
	ptyFile, err := ptypkg.StartWithSize(cmd, &ptypkg.Winsize{
		Rows: 24,
		Cols: 80,
	})
	if err != nil {
		return nil, nil, err
	}
	return cmd, ptyFile, nil
}

func (s *Server) readTerminalOutput(terminal *terminalSession) {
	buf := make([]byte, 4096)
	for {
		s.terminalMu.Lock()
		ptyFile := terminal.ptyFile
		s.terminalMu.Unlock()
		if ptyFile == nil {
			return
		}
		n, err := ptyFile.Read(buf)
		if n > 0 {
			chunk := append([]byte(nil), buf[:n]...)
			s.publishTerminalMessage(terminal, terminalWSMessage{Type: "output", Data: string(chunk)}, chunk)
		}
		if err != nil {
			break
		}
	}

	exitCode := 0
	s.terminalMu.Lock()
	cmd := terminal.cmd
	ptyFile := terminal.ptyFile
	s.terminalMu.Unlock()
	if cmd != nil {
		if err := cmd.Wait(); err != nil {
			exitCode = 1
			if exitErr, ok := err.(*exec.ExitError); ok {
				exitCode = exitErr.ExitCode()
			}
		}
	}
	if ptyFile != nil {
		_ = ptyFile.Close()
	}
	s.closeTerminal(terminal, exitCode)
}

func (s *Server) publishTerminalMessage(terminal *terminalSession, msg terminalWSMessage, output []byte) {
	s.terminalMu.Lock()
	if len(output) > 0 {
		terminal.Output = append(terminal.Output, output...)
		if len(terminal.Output) > maxTerminalBacklogBytes {
			terminal.Output = append([]byte(nil), terminal.Output[len(terminal.Output)-maxTerminalBacklogBytes:]...)
		}
	}
	subscribers := make([]chan terminalWSMessage, 0, len(terminal.subscribers))
	for ch := range terminal.subscribers {
		subscribers = append(subscribers, ch)
	}
	s.terminalMu.Unlock()

	for _, ch := range subscribers {
		select {
		case ch <- msg:
		default:
		}
	}
}

func (s *Server) closeTerminal(terminal *terminalSession, exitCode int) {
	s.terminalMu.Lock()
	if terminal.Closed {
		s.terminalMu.Unlock()
		return
	}
	terminal.Closed = true
	terminal.ExitCode = exitCode
	terminal.ptyFile = nil
	terminal.cmd = nil
	subscribers := make([]chan terminalWSMessage, 0, len(terminal.subscribers))
	for ch := range terminal.subscribers {
		subscribers = append(subscribers, ch)
		delete(terminal.subscribers, ch)
	}
	s.terminalMu.Unlock()

	for _, ch := range subscribers {
		select {
		case ch <- terminalWSMessage{Type: "exit", ExitCode: exitCode}:
		default:
		}
		close(ch)
	}
}

func (s *Server) subscribeTerminal(terminal *terminalSession) ([]byte, bool, int, chan terminalWSMessage) {
	s.terminalMu.Lock()
	defer s.terminalMu.Unlock()
	backlog := append([]byte(nil), terminal.Output...)
	updates := make(chan terminalWSMessage, 64)
	if !terminal.Closed {
		if terminal.subscribers == nil {
			terminal.subscribers = make(map[chan terminalWSMessage]struct{})
		}
		terminal.subscribers[updates] = struct{}{}
	}
	return backlog, terminal.Closed, terminal.ExitCode, updates
}

func (s *Server) unsubscribeTerminal(terminal *terminalSession, updates chan terminalWSMessage) {
	s.terminalMu.Lock()
	if _, ok := terminal.subscribers[updates]; ok {
		delete(terminal.subscribers, updates)
		close(updates)
	}
	s.terminalMu.Unlock()
}

func (s *Server) writeTerminalInput(terminal *terminalSession, data string) error {
	s.terminalMu.Lock()
	ptyFile := terminal.ptyFile
	closed := terminal.Closed
	s.terminalMu.Unlock()
	if closed || ptyFile == nil {
		return fmt.Errorf("terminal is not running")
	}
	_, err := ptyFile.Write([]byte(data))
	return err
}

func (s *Server) resizeTerminal(terminal *terminalSession, cols int, rows int) error {
	s.terminalMu.Lock()
	ptyFile := terminal.ptyFile
	closed := terminal.Closed
	s.terminalMu.Unlock()
	if closed || ptyFile == nil {
		return nil
	}
	return ptypkg.Setsize(ptyFile, &ptypkg.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
}

func terminalShellExecutable() string {
	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell != "" {
		return shell
	}
	if _, err := os.Stat("/bin/zsh"); err == nil {
		return "/bin/zsh"
	}
	return "/bin/sh"
}

func terminalShellArguments(shell string) []string {
	switch strings.ToLower(filepath.Base(shell)) {
	case "zsh", "bash", "sh", "ksh":
		return []string{"-l"}
	case "fish":
		return []string{"--login"}
	default:
		return nil
	}
}

func terminalEnvironment(cwd string) []string {
	overrides := map[string]string{
		"TERM":            "xterm-256color",
		"COLORTERM":       "truecolor",
		"TERM_PROGRAM":    "TasteCode",
		"PWD":             cwd,
		"CLICOLOR":        "1",
		"CLICOLOR_FORCE":  "1",
		"FORCE_COLOR":     "1",
		"TASTECODE_COLOR": "1",
	}
	skip := map[string]struct{}{
		"NO_COLOR":        {},
		"CLICOLOR":        {},
		"CLICOLOR_FORCE":  {},
		"COLORTERM":       {},
		"FORCE_COLOR":     {},
		"PWD":             {},
		"TASTECODE_COLOR": {},
		"TERM":            {},
		"TERM_PROGRAM":    {},
	}
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, item := range os.Environ() {
		key, _, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		if _, blocked := skip[key]; blocked {
			continue
		}
		env = append(env, item)
	}
	env = append(env,
		"TERM="+overrides["TERM"],
		"COLORTERM="+overrides["COLORTERM"],
		"TERM_PROGRAM="+overrides["TERM_PROGRAM"],
		"PWD="+overrides["PWD"],
		"CLICOLOR="+overrides["CLICOLOR"],
		"CLICOLOR_FORCE="+overrides["CLICOLOR_FORCE"],
		"FORCE_COLOR="+overrides["FORCE_COLOR"],
		"TASTECODE_COLOR="+overrides["TASTECODE_COLOR"],
	)
	return env
}

func terminalToDTO(terminal *terminalSession) terminalDTO {
	if terminal == nil {
		return terminalDTO{}
	}
	history := append([]terminalEventDTO(nil), terminal.History...)
	return terminalDTO{
		ID:       terminal.ID,
		Name:     terminal.Name,
		CWD:      terminal.CWD,
		History:  history,
		Running:  terminal.ptyFile != nil && !terminal.Closed,
		ExitCode: terminal.ExitCode,
	}
}

func safeTerminalCWD(root string, requested string) string {
	root = filepath.Clean(strings.TrimSpace(root))
	if root == "." || root == "" {
		if cwd, err := os.Getwd(); err == nil {
			root = cwd
		}
	}
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return root
	}
	if !filepath.IsAbs(requested) {
		requested = filepath.Join(root, requested)
	}
	requested = filepath.Clean(requested)
	rel, err := filepath.Rel(root, requested)
	if err != nil || strings.HasPrefix(rel, "..") || rel == ".." {
		return root
	}
	if info, err := os.Stat(requested); err == nil && info.IsDir() {
		return requested
	}
	return root
}

func runTerminalCommand(ctx context.Context, cwd string, command string) terminalEventDTO {
	started := time.Now()
	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell == "" {
		shell = "/bin/sh"
	}
	// Do not impose a fixed wall-clock deadline here. The runtime terminal API is
	// commonly used for builds, tests, installs, and other long-running commands
	// that should run until the process exits naturally. CommandContext still
	// honors user/request cancellation (for example closing/interruption from the
	// client), which is the only automatic stop condition for foreground runs.
	cmd := exec.CommandContext(ctx, shell, "-lc", command)
	cmd.Dir = cwd
	output, err := cmd.CombinedOutput()
	exitCode := 0
	errText := ""
	if err != nil {
		exitCode = 1
		errText = err.Error()
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
	}
	if ctx.Err() != nil {
		errText = "command cancelled"
		exitCode = 130
	}
	text := string(output)
	const maxTerminalOutputBytes = 256 * 1024
	if len(text) > maxTerminalOutputBytes {
		text = text[len(text)-maxTerminalOutputBytes:] + "\n[output truncated]\n"
	}
	return terminalEventDTO{
		Command:    command,
		Output:     text,
		ExitCode:   exitCode,
		DurationMS: time.Since(started).Milliseconds(),
		StartedAt:  started.Format(time.RFC3339),
		Error:      errText,
	}
}

func methodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
}

func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeSSEEvent(w http.ResponseWriter, event string, value interface{}) {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	data, err := json.Marshal(value)
	if err != nil {
		data = []byte(`{}`)
	}
	fmt.Fprintf(w, "event: %s\n", event)
	fmt.Fprintf(w, "data: %s\n\n", data)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}

func randomDigits(n int) string {
	if n <= 0 {
		return ""
	}
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return strings.Repeat("0", n)
	}
	var out strings.Builder
	for _, b := range buf {
		out.WriteByte('0' + (b % 10))
	}
	return out.String()
}

func randomURLToken(n int) string {
	if n <= 0 {
		return ""
	}
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return strings.TrimRight(base64.URLEncoding.EncodeToString(buf), "=")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func defaultSessionBackend(autosavePath string) string {
	if strings.TrimSpace(autosavePath) == "" {
		return ""
	}
	return "jsonl"
}

func uniqueSortedStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}
