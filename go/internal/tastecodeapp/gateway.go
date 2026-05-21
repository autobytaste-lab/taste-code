package tastecodeapp

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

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
	superpower := newGatewaySuperpowerService(repo, audit, time.Now)
	server := gatewaypkg.NewServer(gatewaypkg.ServerConfig{
		Repository:  repo,
		Auth:        auth,
		Audit:       audit,
		Projects:    gatewaypkg.NewProjectService(repo, time.Now),
		Workers:     gatewaypkg.NewWorkerManager(repo, time.Now),
		Sandbox:     gatewaypkg.NewDefaultSandboxAdapter(),
		Superpower:  superpower,
		BindAddress: addr,
		Version:     "0.1.0",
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

// newGatewaySuperpowerService implements the new gateway superpower service operation.
func newGatewaySuperpowerService(repo gatewaypkg.Repository, audit *gatewaypkg.AuditService, clock gatewaypkg.Clock) *gatewaypkg.SuperpowerService {
	return gatewaypkg.NewSuperpowerService(repo, gatewaypkg.NewBundledSuperpowerCatalog(), audit, clock)
}
