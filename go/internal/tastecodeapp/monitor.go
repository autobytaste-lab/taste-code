// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
	tailnetpkg "github.com/autobytaste-lab/tastecode-go/internal/tailnet"
)

// runMonitor implements the run monitor operation.
func runMonitor(ctx context.Context, action *cli.Monitor) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		return err
	}
	storePath := strings.TrimSpace(action.StorePath)
	if storePath == "" {
		storePath = monitorpkg.DefaultStorePath(cwd)
	}
	store, err := monitorpkg.OpenStore(storePath)
	if err != nil {
		return err
	}
	defer store.Close()
	coord := monitorpkg.NewCoordinator(monitorpkg.CoordinatorConfig{Store: store, AdminToken: action.Token, MaxPayloadBytes: 1024 * 1024, EnablePprof: action.Pprof})
	addr := net.JoinHostPort(action.Host, strconv.Itoa(action.Port))
	httpServer := &http.Server{Addr: addr, Handler: coord, ReadHeaderTimeout: 5 * time.Second}
	var tailnetNode *tailnetpkg.RuntimeNode
	var tailnetCancel context.CancelFunc
	var tailnetShutdown func(context.Context) error
	if tailnetCfg, ok := tailnetRuntimeConfigFromFeature(cfg.FeatureConfig.Tailscale, cwd); ok && tailnetCfg.ServeMonitor {
		tailnetNode = tailnetpkg.NewRuntimeNode(tailnetCfg)
		tailnetCtx, cancel := context.WithCancel(ctx)
		tailnetCancel = cancel
		defer tailnetCancel()
		defer func() {
			if err := tailnetNode.Close(); err != nil {
				logger.Default().Error("tailnet.monitor_close_failed", err)
			}
		}()
		go func() {
			if err := tailnetNode.Start(tailnetCtx); err != nil {
				logger.Default().Error("tailnet.monitor_start_failed", err, "hostname", tailnetCfg.Hostname)
				return
			}
			logger.Default().Info("tailnet.monitor_started", "hostname", tailnetCfg.Hostname, "state_dir", tailnetCfg.StateDir)
		}()
		tailnetShutdown = startTailnetMonitorServer(ctx, coord, func() tailnetpkg.Status {
			return tailnetNode.Status()
		}, func(ctx context.Context) (net.Listener, error) {
			return tailnetNode.ListenHTTP(ctx)
		}, os.Stdout)
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = tailnetShutdown(shutdownCtx)
		}()
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if tailnetShutdown != nil {
			_ = tailnetShutdown(shutdownCtx)
		}
		if tailnetCancel != nil {
			tailnetCancel()
		}
		_ = httpServer.Shutdown(shutdownCtx)
	}()
	fmt.Printf("TasteCode runtime monitor\n  URL http://%s/admin/monitor\n", addr)
	if action.RetentionDays > 0 {
		_, _ = store.CleanupBefore(time.Now().UTC().Add(-time.Duration(action.RetentionDays) * 24 * time.Hour))
	}
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// startTailnetMonitorServer implements the start tailnet monitor server operation.
func startTailnetMonitorServer(ctx context.Context, handler http.Handler, status func() tailnetpkg.Status, listen func(context.Context) (net.Listener, error), out io.Writer) func(context.Context) error {
	if handler == nil || listen == nil {
		return nil
	}
	var mu sync.Mutex
	var srv *http.Server
	var listener net.Listener
	go func() {
		ln, err := listen(ctx)
		if err != nil {
			if ctx.Err() == nil {
				logger.Default().Error("tailnet.monitor_listen_failed", err)
				if out != nil {
					fmt.Fprintf(out, "  Tailnet monitor unavailable: %v\n", err)
				}
			}
			return
		}
		if ctx.Err() != nil {
			_ = ln.Close()
			return
		}
		server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
		mu.Lock()
		listener = ln
		srv = server
		mu.Unlock()
		if out != nil && status != nil {
			if current := status(); strings.TrimSpace(current.RemoteURL) != "" {
				fmt.Fprintf(out, "  Tailnet monitor URL %s/admin/monitor\n", strings.TrimRight(current.RemoteURL, "/"))
			}
		}
		if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
			logger.Default().Error("tailnet.monitor_server_failed", err)
		}
	}()
	return func(shutdownCtx context.Context) error {
		mu.Lock()
		localServer := srv
		localListener := listener
		mu.Unlock()
		if localServer != nil {
			return localServer.Shutdown(shutdownCtx)
		}
		if localListener != nil {
			return localListener.Close()
		}
		return nil
	}
}

// monitorAgentConfigFromFeature implements the monitor agent config from feature operation.
func monitorAgentConfigFromFeature(feature config.RuntimeFeatureConfig, cwd, provider, model string) (monitorpkg.AgentConfig, bool) {
	mon := feature.Monitor
	if !mon.Enabled || strings.TrimSpace(mon.CoordinatorURL) == "" || strings.TrimSpace(mon.Token) == "" {
		return monitorpkg.AgentConfig{}, false
	}
	interval := time.Duration(mon.SnapshotIntervalMS) * time.Millisecond
	if interval <= 0 {
		interval = 5 * time.Second
	}
	version := strings.TrimSpace(os.Getenv("TASTECODE_VERSION"))
	if version == "" {
		version = "0.1.2"
	}
	return monitorpkg.AgentConfig{
		CoordinatorURL:   strings.TrimSpace(mon.CoordinatorURL),
		Token:            mon.Token,
		RuntimeID:        mon.RuntimeID,
		Name:             mon.Name,
		Version:          version,
		Workspace:        cwd,
		Labels:           mon.Labels,
		Provider:         provider,
		Model:            model,
		SnapshotInterval: interval,
		QueueSize:        mon.QueueSize,
	}, true
}

// runtimePprofTokenFromFeature implements the runtime pprof token from feature operation.
func runtimePprofTokenFromFeature(feature config.RuntimeFeatureConfig) string {
	mon := feature.Monitor
	if !mon.Enabled {
		return ""
	}
	return strings.TrimSpace(mon.Token)
}

// tailnetRuntimeConfigFromFeature implements the tailnet runtime config from feature operation.
func tailnetRuntimeConfigFromFeature(tailnet config.TailscaleConfig, cwd string) (tailnetpkg.RuntimeConfig, bool) {
	if !tailnet.Enabled {
		return tailnetpkg.RuntimeConfig{}, false
	}
	hostname := strings.TrimSpace(tailnet.Hostname)
	if hostname == "" {
		hostname = defaultTailnetHostname()
	}
	stateDir := strings.TrimSpace(tailnet.StateDir)
	if stateDir == "" {
		stateDir = filepath.Join(cwd, ".tastecode", "tailscale", hostname)
	}
	listenPort := tailnet.ListenPort
	if tailnet.AllowFunnel && listenPort == config.DefaultTailscaleListenPort {
		listenPort = tailnetpkg.DefaultFunnelPort
	}
	return tailnetpkg.RuntimeConfig{
		Enabled:         true,
		Hostname:        hostname,
		StateDir:        stateDir,
		AuthKey:         tailnet.AuthKey,
		ClientID:        tailnet.ClientID,
		ClientSecret:    tailnet.ClientSecret,
		Ephemeral:       tailnet.Ephemeral,
		Tags:            append([]string{}, tailnet.Tags...),
		ServeRuntimeAPI: tailnet.ServeRuntimeAPI,
		ServeMonitor:    tailnet.ServeMonitor,
		ListenPort:      listenPort,
		AllowFunnel:     tailnet.AllowFunnel,
	}, true
}

// tailnetAdminConfigFromFeature implements the tailnet admin config from feature operation.
func tailnetAdminConfigFromFeature(tailnet config.TailscaleConfig) (tailnetpkg.AdminConfig, bool) {
	admin := tailnet.AdminAPI
	if !admin.Enabled {
		return tailnetpkg.AdminConfig{}, false
	}
	return tailnetpkg.AdminConfig{
		Enabled:           true,
		Tailnet:           admin.Tailnet,
		OAuthClientID:     admin.OAuthClientID,
		OAuthClientSecret: admin.OAuthClientSecret,
		APIKey:            admin.APIKey,
		Scopes:            append([]string{}, admin.Scopes...),
	}, true
}

// defaultTailnetHostname implements the default tailnet hostname operation.
func defaultTailnetHostname() string {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "runtime"
	}
	return "tastecode-" + sanitizeTailnetHostname(host)
}

// sanitizeTailnetHostname implements the sanitize tailnet hostname operation.
func sanitizeTailnetHostname(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		valid := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if valid {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "runtime"
	}
	if len(out) > 50 {
		out = strings.Trim(out[:50], "-")
	}
	return out
}
