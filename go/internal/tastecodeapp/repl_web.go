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
	"strconv"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/gateway"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/runtimestore"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist/configured"
	tailnetpkg "github.com/autobytaste-lab/tastecode-go/internal/tailnet"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/webui"
)

type replWebUIOptions struct {
	WebOptions            *replWebOptions
	UIConfig              tui.BubbleREPLConfig
	RuntimeConfig         *config.RuntimeConfig
	SessionResolver       *configured.Resolver
	WebChatManager        *webChatManager
	RuntimeStore          *runtimestore.Store
	MCPManager            *mcppkg.McpServerManager
	PluginManager         *pluginpkg.PluginManager
	GatewayRepository     *gateway.SQLiteRepository
	GatewayAuth           *gateway.AuthService
	TailnetNode           *tailnetpkg.RuntimeNode
	TailnetListen         func(context.Context) (net.Listener, error)
	TailnetAdmin          tailnetpkg.AdminReader
	Submit                func(context.Context, string, tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error)
	SubmitChat            func(context.Context, string, string, string, webui.ChatModelRoute, []webui.ChatAttachment, string, tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error)
	AutoByTastetatus      func() runtimepkg.AutoByTastePublicStatus
	SetAutoByTaste        func(runtimepkg.AutoByTastetate)
	ProviderChoices       func() []webui.ProviderChoice
	MonitorStore          *lazyReadOnlyMonitorStore
	ProviderUsage         *liveProviderUsageAggregator
	ProviderModels        func(context.Context) ([]string, error)
	CodexOAuthLogin       func(context.Context) (webui.ProviderAuthResult, error)
	SwitchProvider        func(webui.ProviderSwitchRequest) (webui.ProviderSwitchResult, error)
	SetPermissionMode     func(config.PermissionMode) error
	StartCloudflareTunnel func(context.Context, string, *os.File) (string, func(), error)
	TeamMonitorBroker     *runtimepkg.TeamMonitorBroker
}

// runWebUI implements the run web ui operation.
func runWebUI(ctx context.Context, options replWebUIOptions) error {
	cfg := options.RuntimeConfig
	if cfg == nil {
		return fmt.Errorf("runtime config is required")
	}
	if options.WebOptions == nil {
		return fmt.Errorf("web options are required")
	}
	webSettings := cfg.FeatureConfig.WebUI
	if webSettings.AutoStartFirecrawlLocal {
		startFirecrawlLocalService(ctx, options.UIConfig.CWD)
	}
	host := options.WebOptions.Host
	if strings.TrimSpace(host) == "" {
		host = webSettings.Host
	}
	port := options.WebOptions.Port
	if port <= 0 {
		port = webSettings.Port
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	grpcAddr := net.JoinHostPort(host, strconv.Itoa(port+1))
	var openURL func(string) error
	if options.WebOptions.Open {
		openURL = openBrowserURL
	}
	publicBaseURL := strings.TrimRight(strings.TrimSpace(options.WebOptions.PublicURL), "/")
	startPublicTunnel := replPublicTunnelStarter(options.WebOptions, options.StartCloudflareTunnel)

	// Build the license manager before constructing the webui config so it is
	// available to every handler. A nil result means enforcement is disabled
	// (development builds, or TASTECODE_LICENSE_DISABLED=1).
	licenseManager, licenseErr := buildLicenseManager(ctx, options.UIConfig.CWD)
	if licenseErr != nil {
		// License init failures are logged but non-fatal: we proceed with
		// enforcement disabled rather than bricking the runtime on a
		// keychain glitch.
		fmt.Fprintf(os.Stderr, "tastecode: license manager init failed (enforcement disabled): %v\n", licenseErr)
		licenseManager = nil
	}
	tailnetPolicyPreview := tailnetpkg.DefaultPolicyPreviewOptions(
		cfg.FeatureConfig.Tailscale.Tags,
		cfg.FeatureConfig.Tailscale.ListenPort,
		cfg.FeatureConfig.Tailscale.ServeRuntimeAPI,
		cfg.FeatureConfig.Tailscale.ServeMonitor,
	)
	tailnetPolicyPreview.RuntimeLabels = cfg.FeatureConfig.Monitor.Labels
	return webui.Serve(ctx, webui.Config{
		Submit:         options.Submit,
		SubmitChat:     options.SubmitChat,
		Model:          options.UIConfig.Model,
		Provider:       options.UIConfig.Provider,
		ProviderHealth: options.UIConfig.ProviderHealth,
		ProviderError:  options.UIConfig.ProviderError,
		SessionID:      options.UIConfig.SessionID,
		AutosavePath:   options.UIConfig.AutosavePath,
		SessionBackend: options.UIConfig.SessionBackend,
		SessionURI:     options.UIConfig.SessionURI,
		SessionRepository: func(ctx context.Context, workspaceRoot string) (persist.Repository, error) {
			return options.SessionResolver.Repository(ctx, options.WebChatManager.ResolveWorkspaceRoot(workspaceRoot))
		},
		PermissionMode:          options.UIConfig.PermissionMode,
		Theme:                   options.UIConfig.Theme,
		CWD:                     options.UIConfig.CWD,
		BaseCommit:              options.UIConfig.BaseCommit,
		ReasoningEffort:         options.UIConfig.ReasoningEffort,
		BroadCWDAllowed:         options.UIConfig.BroadCWDAllowed,
		ContextUsed:             options.UIConfig.ContextUsed,
		ContextMax:              options.UIConfig.ContextMax,
		WorkforceStatus:         options.UIConfig.WorkforceStatus,
		WorkforceTeamCompleted:  options.WebChatManager.PersistWorkforceTeamCompletion,
		TeamMonitorBroker:       options.TeamMonitorBroker,
		AutoByTastetatus:        options.AutoByTastetatus,
		SetAutoByTaste:          options.SetAutoByTaste,
		AutoByTastetatusForChat: options.WebChatManager.AutoByTastetatusForChat,
		SetAutoByTasteForChat:   options.WebChatManager.SetAutoByTasteForChat,

		Addr:              addr,
		GRPCAddr:          grpcAddr,
		Stdout:            os.Stdout,
		OpenURL:           openURL,
		Settings:          webSettings,
		PluginConfig:      cfg.FeatureConfig.Plugins,
		ConfigHome:        findUserConfigDir(),
		TodoStorePath:     options.WebChatManager.TodoStorePath,
		LogSessionForChat: options.WebChatManager.LogSessionForChat,
		RuntimeStore:      options.RuntimeStore,
		MCPManager:        options.MCPManager,
		PluginManager:     options.PluginManager,
		RuntimePprofToken: runtimePprofTokenFromFeature(cfg.FeatureConfig),
		RuntimeConfig:     *cfg,
		GatewayRepository: options.GatewayRepository,
		GatewayAuth:       options.GatewayAuth,
		GoogleTokenVerifier: googleTokenVerifierFromEnv(),
		LicenseManager:    licenseManager,
		TailnetStatus: func() tailnetpkg.Status {
			if options.TailnetNode == nil {
				return tailnetpkg.DisabledStatus()
			}
			return options.TailnetNode.Status()
		},
		TailnetListen:        options.TailnetListen,
		TailnetAdmin:         options.TailnetAdmin,
		TailnetPolicyTags:    append([]string{}, cfg.FeatureConfig.Tailscale.Tags...),
		TailnetPolicyPreview: tailnetPolicyPreview,

		ProviderChoices:    options.ProviderChoices,
		ProviderUsage:      providerUsageCallback(options.MonitorStore, options.ProviderUsage, nil),
		ProviderModels:     options.ProviderModels,
		CodexOAuthLogin:    options.CodexOAuthLogin,
		SwitchProvider:     options.SwitchProvider,
		SetPermissionMode:  options.SetPermissionMode,
		PublicBaseURL:      publicBaseURL,
		StartPublicTunnel:  startPublicTunnel,
		FlutterWebBuildDir: filepath.Join(options.UIConfig.CWD, "clients", "flutter", "tastecode_ui", "build", "web"),
	})
}

// replPublicTunnelStarter implements the repl public tunnel starter operation.
func replPublicTunnelStarter(webOptions *replWebOptions, startCloudflareTunnel func(context.Context, string, *os.File) (string, func(), error)) func(string) (string, func(), error) {
	if webOptions == nil || (!webOptions.CloudflareTunnel && !webOptions.AutoTunnel) {
		return nil
	}
	if startCloudflareTunnel == nil {
		startCloudflareTunnel = startCloudflareQuickTunnel
	}
	return func(localURL string) (string, func(), error) {
		if webOptions.AutoTunnel {
			if _, err := exec.LookPath("cloudflared"); err != nil {
				fmt.Fprintln(os.Stdout, "cloudflared not found; continuing with localhost + LAN only. Install it with: brew install cloudflared")
				return "", nil, nil
			}
		}
		tunnelURL, cleanup, tunnelErr := startCloudflareTunnel(context.Background(), localURL, os.Stdout)
		if tunnelErr != nil {
			if webOptions.AutoTunnel {
				fmt.Fprintf(os.Stdout, "Cloudflare tunnel failed; continuing with localhost + LAN only: %v\n", tunnelErr)
				return "", nil, nil
			}
			return "", nil, fmt.Errorf("Cloudflare tunnel failed: %w", tunnelErr)
		}
		return tunnelURL, cleanup, nil
	}
}

// webProviderChoices implements the web provider choices operation.
func webProviderChoices(cfg *config.RuntimeConfig, client *api.Client, initialLocalBaseURL string, initialLocalModel string) []webui.ProviderChoice {
	choices := replProviderChoices(cfg, client, initialLocalBaseURL, initialLocalModel)
	out := make([]webui.ProviderChoice, 0, len(choices))
	for _, choice := range choices {
		out = append(out, webui.ProviderChoice{
			ID:                  choice.ID,
			Label:               choice.Label,
			Type:                choice.Type,
			Provider:            choice.Provider,
			Model:               choice.Model,
			BaseURL:             choice.BaseURL,
			OpenAIAPI:           choice.OpenAIAPI,
			Auth:                choice.Auth,
			Local:               choice.Local,
			ConversationDisplay: choice.ConversationDisplay,
			Enabled:             choice.Enabled || choice.Available,
			Available:           choice.Available,
			Active:              choice.Active,
			Detail:              choice.Detail,
		})
	}
	return out
}

// codexOAuthLoginForWeb implements the codex o auth login for web operation.
func codexOAuthLoginForWeb(ctx context.Context) (webui.ProviderAuthResult, error) {
	result, err := api.LoginCodexOAuth(ctx, api.CodexOAuthLoginOptions{
		Originator:          "tastecode-ui",
		ManualFallbackDelay: 5 * time.Minute,
		OpenURL:             openBrowserURL,
	})
	if err != nil {
		return webui.ProviderAuthResult{}, err
	}
	return webui.ProviderAuthResult{
		Provider:  "codex",
		Status:    "ok",
		Path:      result.TokenPath,
		AccountID: result.AccountID,
		ExpiresAt: result.ExpiresAt,
	}, nil
}

// startFirecrawlLocalService implements the start firecrawl local service operation.
func startFirecrawlLocalService(ctx context.Context, cwd string) {
	if strings.TrimSpace(cwd) == "" {
		if current, err := os.Getwd(); err == nil {
			cwd = current
		}
	}
	helper := filepath.Join(cwd, ".tastecode", "firecrawl-local.sh")
	if _, err := os.Stat(helper); err != nil {
		fmt.Fprintf(os.Stderr, "TasteCode: Firecrawl auto-start skipped; helper not found at %s\n", helper)
		return
	}
	cmd := exec.CommandContext(ctx, helper, "start")
	cmd.Dir = cwd
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "TasteCode: Firecrawl auto-start failed: %v\n", err)
		return
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			fmt.Fprintf(os.Stderr, "TasteCode: Firecrawl local service exited: %v\n", err)
		}
	}()
}
