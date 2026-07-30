// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	gatewaypkg "github.com/autobytaste-lab/tastecode-go/internal/gateway"
)

// classifyGatewayCommandForTest implements the classify gateway command for test operation.
func classifyGatewayCommandForTest(args []string) (string, string) {
	if len(args) < 2 || args[1] != "gateway" {
		return "", ""
	}
	addr := "0.0.0.0:8766"
	for i := 2; i+1 < len(args); i++ {
		if args[i] == "--addr" {
			addr = args[i+1]
		}
	}
	return "gateway", addr
}

// runGatewayServer implements the run gateway server operation.
func runGatewayServer(ctx context.Context, addr string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	storePath := filepath.Join(cwd, ".tastecode", "gateway.sqlite")
	repo, err := gatewaypkg.OpenSQLiteRepository(storePath)
	if err != nil {
		return err
	}
	defer repo.Close()
	auth := gatewaypkg.NewAuthService(repo, time.Now)
	if _, err := auth.BootstrapOwner(ctx); err != nil {
		return err
	}
	audit := gatewaypkg.NewAuditService(repo, time.Now, 7*24*time.Hour)
	AutoByTaste := newGatewayAutoByTasteervice(repo, audit, time.Now)

	// Load tastecode config once and build the ConversationRuntimeBridge so the
	// /sessions/* surface is backed by ConversationRuntime.RunTurn instead of
	// returning 503 runtime_unavailable (design §12 Phase 3). If config loading
	// fails, the gateway still starts with a nil runtime — the AutoByTaste
	// state machine + file APIs remain usable.
	var runtimeBridge *gatewaypkg.ConversationRuntimeBridge
	if cfg, cfgErr := loadGatewayConfig(cwd); cfgErr == nil {
		runtimeBridge = gatewaypkg.NewConversationRuntimeBridge(cfg, repo, time.Now)
	} else {
		fmt.Fprintf(os.Stderr, "tastecode gateway: runtime bridge disabled (config load failed: %v); /sessions/* will return 503\n", cfgErr)
	}

	server := gatewaypkg.NewServer(gatewaypkg.ServerConfig{
		Repository:          repo,
		Auth:                auth,
		Audit:               audit,
		Projects:            gatewaypkg.NewProjectService(repo, time.Now),
		Workers:             gatewaypkg.NewWorkerManager(repo, time.Now),
		Sandbox:             gatewaypkg.NewDefaultSandboxAdapter(),
		AutoByTaste:         AutoByTaste,
		Runtime:             runtimeBridge, // nil if config failed → handlers still 503 gracefully
		GoogleTokenVerifier: googleTokenVerifierFromEnv(),
		BindAddress:         addr,
		Version:             "0.1.2",
	})
	httpServer := &http.Server{Addr: addr, Handler: server, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = httpServer.Shutdown(context.Background())
	}()
	fmt.Printf("TasteCode gateway\n  URL http://%s/api/gateway/health\n", addr)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// loadGatewayConfig loads the tastecode RuntimeConfig from the given workspace
// root. Returns an error if config loading fails (the gateway then starts
// without a runtime bridge — see runGatewayServer).
func loadGatewayConfig(workspaceRoot string) (*config.RuntimeConfig, error) {
	return config.LoadFromDir(workspaceRoot)
}

func googleTokenVerifierFromEnv() gatewaypkg.GoogleTokenVerifier {
	if os.Getenv("TASTECODE_GOOGLE_AUTH") != "1" {
		return nil
	}
	return gatewaypkg.GoogleHTTPTokenVerifier{Audience: os.Getenv("TASTECODE_GOOGLE_CLIENT_ID")}
}

// newGatewayAutoByTasteervice implements the new gateway AutoByTaste service operation.
func newGatewayAutoByTasteervice(repo gatewaypkg.Repository, audit *gatewaypkg.AuditService, clock gatewaypkg.Clock) *gatewaypkg.AutoByTasteervice {
	return gatewaypkg.NewAutoByTasteervice(repo, gatewaypkg.NewBundledAutoByTasteCatalog(), audit, clock)
}
