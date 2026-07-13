// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tailnet

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"testing"
)

type fakeEmbeddedServer struct {
	startErr     error
	statusErr    error
	started      bool
	closed       bool
	funnelListen bool
	ip4          netip.Addr
	ip6          netip.Addr
	backendState string
	authURL      string
	dnsName      string
	certDomains  []string
}

// fakeEmbeddedServer.Start starts start for the fakeEmbeddedServer receiver.
func (f *fakeEmbeddedServer) Start() error {
	if f.startErr != nil {
		return f.startErr
	}
	f.started = true
	return nil
}

// fakeEmbeddedServer.Close closes resources used by close for the fakeEmbeddedServer receiver.
func (f *fakeEmbeddedServer) Close() error {
	f.closed = true
	return nil
}

// fakeEmbeddedServer.Listen lists en for the fakeEmbeddedServer receiver.
func (f *fakeEmbeddedServer) Listen(network, addr string) (net.Listener, error) {
	return net.Listen(network, "127.0.0.1:0")
}

// fakeEmbeddedServer.ListenFunnel lists en funnel for the fakeEmbeddedServer receiver.
func (f *fakeEmbeddedServer) ListenFunnel(network, addr string) (net.Listener, error) {
	f.funnelListen = true
	return net.Listen(network, "127.0.0.1:0")
}

// fakeEmbeddedServer.HTTPClient implements the http client operation for the
// fakeEmbeddedServer receiver.
func (f *fakeEmbeddedServer) HTTPClient() *http.Client {
	return http.DefaultClient
}

// fakeEmbeddedServer.TailscaleIPs implements the tailscale i ps operation for the
// fakeEmbeddedServer receiver.
func (f *fakeEmbeddedServer) TailscaleIPs() (netip.Addr, netip.Addr) {
	return f.ip4, f.ip6
}

// fakeEmbeddedServer.BackendStatus implements the backend status operation for the
// fakeEmbeddedServer receiver.
func (f *fakeEmbeddedServer) BackendStatus(context.Context) (backendStatus, error) {
	if f.statusErr != nil {
		return backendStatus{}, f.statusErr
	}
	state := f.backendState
	if state == "" {
		state = "Running"
	}
	ips := make([]netip.Addr, 0, 2)
	if f.ip4.IsValid() {
		ips = append(ips, f.ip4)
	}
	if f.ip6.IsValid() {
		ips = append(ips, f.ip6)
	}
	return backendStatus{State: state, AuthURL: f.authURL, TailscaleIPs: ips, DNSName: f.dnsName, CertDomains: f.certDomains}, nil
}

// TestRuntimeNodeDisabledDoesNotStartServer verifies the behavior covered by runtime node
// disabled does not start server.
func TestRuntimeNodeDisabledDoesNotStartServer(t *testing.T) {
	fake := &fakeEmbeddedServer{}
	node := newRuntimeNodeWithServer(RuntimeConfig{}, fake)

	if err := node.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if fake.started {
		t.Fatalf("disabled node should not start embedded server")
	}
	status := node.Status()
	if status.State != StateDisabled || status.Enabled {
		t.Fatalf("status = %+v", status)
	}
}

// TestRuntimeNodeStartOnlineStatus verifies the behavior covered by runtime node start online status.
func TestRuntimeNodeStartOnlineStatus(t *testing.T) {
	ip4 := netip.MustParseAddr("100.64.0.10")
	fake := &fakeEmbeddedServer{ip4: ip4}
	node := newRuntimeNodeWithServer(RuntimeConfig{
		Enabled:         true,
		Hostname:        "tastecode-dev",
		AuthKey:         "secret",
		Tags:            []string{"tag:tastecode-runtime"},
		ServeRuntimeAPI: true,
		ListenPort:      8765,
	}, fake)

	if err := node.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	status := node.Status()
	if !fake.started || status.State != StateOnline || status.TailscaleIPv4 != ip4.String() {
		t.Fatalf("status = %+v fake=%+v", status, fake)
	}
	if status.AuthMode != "auth_key" || status.RemoteURL != "http://100.64.0.10:8765" {
		t.Fatalf("status auth/url = %+v", status)
	}
}

// TestRuntimeNodeStartFailureStatus verifies the behavior covered by runtime node start
// failure status.
func TestRuntimeNodeStartFailureStatus(t *testing.T) {
	fake := &fakeEmbeddedServer{startErr: fmt.Errorf("boom")}
	node := newRuntimeNodeWithServer(RuntimeConfig{Enabled: true}, fake)

	if err := node.Start(context.Background()); err == nil {
		t.Fatalf("Start should fail")
	}
	status := node.Status()
	if status.State != StateFailed || status.LastError != "boom" {
		t.Fatalf("status = %+v", status)
	}
}

// TestRuntimeNodeStartWaitingForAuthStatus verifies the behavior covered by runtime node start
// waiting for auth status.
func TestRuntimeNodeStartWaitingForAuthStatus(t *testing.T) {
	fake := &fakeEmbeddedServer{
		backendState: "NeedsLogin",
		authURL:      "https://login.tailscale.com/a/abc",
	}
	node := newRuntimeNodeWithServer(RuntimeConfig{
		Enabled:         true,
		Hostname:        "tastecode-dev",
		ServeRuntimeAPI: true,
		ListenPort:      8765,
	}, fake)

	if err := node.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	status := node.Status()
	if status.State != StateWaitingForAuth || status.AuthURL != fake.authURL || status.RemoteURL != "" {
		t.Fatalf("status = %+v", status)
	}
}

// TestRuntimeNodeFunnelStatusUsesHTTPSURL verifies the behavior covered by runtime node funnel
// status uses httpsurl.
func TestRuntimeNodeFunnelStatusUsesHTTPSURL(t *testing.T) {
	fake := &fakeEmbeddedServer{
		certDomains: []string{"tastecode-dev.example.ts.net"},
	}
	node := newRuntimeNodeWithServer(RuntimeConfig{
		Enabled:         true,
		Hostname:        "tastecode-dev",
		ServeRuntimeAPI: true,
		ListenPort:      443,
		AllowFunnel:     true,
	}, fake)

	if err := node.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	status := node.Status()
	if !status.AllowFunnel || status.FunnelURL != "https://tastecode-dev.example.ts.net" || status.RemoteURL != status.FunnelURL {
		t.Fatalf("status = %+v", status)
	}
	ln, err := node.ListenHTTP(context.Background())
	if err != nil {
		t.Fatalf("ListenHTTP: %v", err)
	}
	_ = ln.Close()
	if !fake.funnelListen {
		t.Fatalf("ListenHTTP should use ListenFunnel when AllowFunnel is enabled")
	}
}

// TestRuntimeNodeStartConnectingWhenBackendStatusUnavailable verifies the behavior covered by
// runtime node start connecting when backend status unavailable.
func TestRuntimeNodeStartConnectingWhenBackendStatusUnavailable(t *testing.T) {
	fake := &fakeEmbeddedServer{statusErr: fmt.Errorf("local status unavailable")}
	node := newRuntimeNodeWithServer(RuntimeConfig{Enabled: true}, fake)

	if err := node.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	status := node.Status()
	if status.State != StateConnecting || status.LastError != "local status unavailable" {
		t.Fatalf("status = %+v", status)
	}
}
