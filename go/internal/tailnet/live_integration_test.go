// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tailnet

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestLiveTailscaleRuntimeAndAdminIntegration verifies the behavior covered by live tailscale
// runtime and admin integration.
func TestLiveTailscaleRuntimeAndAdminIntegration(t *testing.T) {
	if strings.TrimSpace(os.Getenv("TASTECODE_TAILSCALE_LIVE")) != "1" {
		t.Skip("set TASTECODE_TAILSCALE_LIVE=1 to run live Tailscale integration test")
	}
	required := []string{
		"TASTECODE_TAILSCALE_TAILNET",
		"TASTECODE_TAILSCALE_AUTHKEY",
		"TASTECODE_TAILSCALE_OAUTH_CLIENT_ID",
		"TASTECODE_TAILSCALE_OAUTH_CLIENT_SECRET",
	}
	for _, key := range required {
		if strings.TrimSpace(os.Getenv(key)) == "" {
			t.Skipf("%s is required for live Tailscale integration test", key)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	node := NewRuntimeNode(RuntimeConfig{
		Enabled:         true,
		Hostname:        "tastecode-live-test-" + strconv.FormatInt(time.Now().Unix(), 10),
		StateDir:        t.TempDir(),
		AuthKey:         os.Getenv("TASTECODE_TAILSCALE_AUTHKEY"),
		Ephemeral:       true,
		Tags:            []string{"tag:tastecode-runtime"},
		ServeRuntimeAPI: true,
		ListenPort:      8765,
	})
	defer node.Close()
	if err := node.Start(ctx); err != nil {
		t.Fatalf("runtime node start failed: %v", err)
	}
	status := node.Status()
	if status.State == StateFailed {
		t.Fatalf("runtime node failed: %s", status.LastError)
	}
	if status.AuthMode != "auth_key" {
		t.Fatalf("auth mode = %q, want auth_key", status.AuthMode)
	}

	admin, err := NewAdminClient(AdminConfig{
		Enabled:           true,
		Tailnet:           os.Getenv("TASTECODE_TAILSCALE_TAILNET"),
		OAuthClientID:     os.Getenv("TASTECODE_TAILSCALE_OAUTH_CLIENT_ID"),
		OAuthClientSecret: os.Getenv("TASTECODE_TAILSCALE_OAUTH_CLIENT_SECRET"),
		Scopes:            []string{"all:read"},
	})
	if err != nil {
		t.Fatalf("admin client: %v", err)
	}
	if _, err := admin.ListDeviceViews(ctx); err != nil {
		t.Fatalf("list live devices: %v", err)
	}
	if _, err := admin.ListUserViews(ctx); err != nil {
		t.Fatalf("list live users: %v", err)
	}
}
