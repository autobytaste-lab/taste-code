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
	"strconv"
	"strings"
	"sync"
	"time"

	"tailscale.com/tsnet"
)

const DefaultFunnelPort = 443

type RuntimeConfig struct {
	Enabled         bool
	Hostname        string
	StateDir        string
	AuthKey         string
	ClientID        string
	ClientSecret    string
	Ephemeral       bool
	Tags            []string
	ServeRuntimeAPI bool
	ServeMonitor    bool
	ListenPort      int
	AllowFunnel     bool
}

type embeddedServer interface {
	Start() error
	Close() error
	Listen(network, addr string) (net.Listener, error)
	ListenFunnel(network, addr string) (net.Listener, error)
	HTTPClient() *http.Client
	TailscaleIPs() (netip.Addr, netip.Addr)
	BackendStatus(context.Context) (backendStatus, error)
}

type backendStatus struct {
	State        string
	AuthURL      string
	TailscaleIPs []netip.Addr
	DNSName      string
	CertDomains  []string
}

type RuntimeNode struct {
	cfg    RuntimeConfig
	server embeddedServer

	startMu   sync.Mutex
	ready     chan struct{}
	readyOnce sync.Once

	mu     sync.RWMutex
	status Status
}

// NewRuntimeNode constructs and returns runtime node.
func NewRuntimeNode(cfg RuntimeConfig) *RuntimeNode {
	return newRuntimeNodeWithServer(cfg, newTSNetServer(cfg))
}

// newRuntimeNodeWithServer implements the new runtime node with server operation.
func newRuntimeNodeWithServer(cfg RuntimeConfig, server embeddedServer) *RuntimeNode {
	status := Status{
		Enabled:         cfg.Enabled,
		State:           StateNotStarted,
		Hostname:        cfg.Hostname,
		AuthMode:        authMode(cfg),
		Tags:            append([]string{}, cfg.Tags...),
		ServeRuntimeAPI: cfg.ServeRuntimeAPI,
		ServeMonitor:    cfg.ServeMonitor,
		AllowFunnel:     cfg.AllowFunnel,
	}
	if !cfg.Enabled {
		status.State = StateDisabled
	}
	return &RuntimeNode{cfg: cfg, server: server, ready: make(chan struct{}), status: status}
}

// newTSNetServer implements the new ts net server operation.
func newTSNetServer(cfg RuntimeConfig) embeddedServer {
	if !cfg.Enabled {
		return nil
	}
	return &tsnetEmbeddedServer{
		server: &tsnet.Server{
			Dir:           strings.TrimSpace(cfg.StateDir),
			Hostname:      strings.TrimSpace(cfg.Hostname),
			AuthKey:       cfg.AuthKey,
			ClientID:      cfg.ClientID,
			ClientSecret:  cfg.ClientSecret,
			Ephemeral:     cfg.Ephemeral,
			AdvertiseTags: append([]string{}, cfg.Tags...),
		},
	}
}

type tsnetEmbeddedServer struct {
	server *tsnet.Server
}

// tsnetEmbeddedServer.Start starts start for the tsnetEmbeddedServer receiver.
func (s *tsnetEmbeddedServer) Start() error {
	return s.server.Start()
}

// tsnetEmbeddedServer.Close closes resources used by close for the tsnetEmbeddedServer receiver.
func (s *tsnetEmbeddedServer) Close() error {
	return s.server.Close()
}

// tsnetEmbeddedServer.Listen lists en for the tsnetEmbeddedServer receiver.
func (s *tsnetEmbeddedServer) Listen(network, addr string) (net.Listener, error) {
	return s.server.Listen(network, addr)
}

// tsnetEmbeddedServer.ListenFunnel lists en funnel for the tsnetEmbeddedServer receiver.
func (s *tsnetEmbeddedServer) ListenFunnel(network, addr string) (net.Listener, error) {
	return s.server.ListenFunnel(network, addr)
}

// tsnetEmbeddedServer.HTTPClient implements the http client operation for the
// tsnetEmbeddedServer receiver.
func (s *tsnetEmbeddedServer) HTTPClient() *http.Client {
	return s.server.HTTPClient()
}

// tsnetEmbeddedServer.TailscaleIPs implements the tailscale i ps operation for the
// tsnetEmbeddedServer receiver.
func (s *tsnetEmbeddedServer) TailscaleIPs() (netip.Addr, netip.Addr) {
	return s.server.TailscaleIPs()
}

// tsnetEmbeddedServer.BackendStatus implements the backend status operation for the
// tsnetEmbeddedServer receiver.
func (s *tsnetEmbeddedServer) BackendStatus(ctx context.Context) (backendStatus, error) {
	lc, err := s.server.LocalClient()
	if err != nil {
		return backendStatus{}, err
	}
	status, err := lc.Status(ctx)
	if err != nil {
		return backendStatus{}, err
	}
	backend := backendStatus{
		State:        status.BackendState,
		AuthURL:      status.AuthURL,
		TailscaleIPs: append([]netip.Addr{}, status.TailscaleIPs...),
		CertDomains:  append([]string{}, status.CertDomains...),
	}
	if status.Self != nil {
		backend.DNSName = strings.TrimSuffix(strings.TrimSpace(status.Self.DNSName), ".")
	}
	return backend, nil
}

// RuntimeNode.Start starts start for the RuntimeNode receiver.
func (n *RuntimeNode) Start(ctx context.Context) error {
	if n == nil {
		return fmt.Errorf("tailnet runtime node is nil")
	}
	n.startMu.Lock()
	defer n.startMu.Unlock()
	defer n.readyOnce.Do(func() { close(n.ready) })
	if !n.cfg.Enabled {
		n.setStatus(StateDisabled, "")
		return nil
	}
	if n.server == nil {
		err := fmt.Errorf("tailnet runtime node has no embedded server")
		n.setStatus(StateFailed, err.Error())
		return err
	}
	n.setStatus(StateStarting, "")
	select {
	case <-ctx.Done():
		n.setStatus(StateFailed, ctx.Err().Error())
		return ctx.Err()
	default:
	}
	if err := n.server.Start(); err != nil {
		n.setStatus(StateFailed, err.Error())
		return err
	}
	n.setStatus(StateConnecting, "")
	backend, err := n.server.BackendStatus(ctx)
	if err == nil {
		n.applyBackendStatus(backend)
		return nil
	}
	n.setStatus(StateConnecting, err.Error())
	return nil
}

// RuntimeNode.Close closes resources used by close for the RuntimeNode receiver.
func (n *RuntimeNode) Close() error {
	if n == nil || n.server == nil {
		return nil
	}
	return n.server.Close()
}

// RuntimeNode.ListenHTTP lists en http for the RuntimeNode receiver.
func (n *RuntimeNode) ListenHTTP(ctx context.Context) (net.Listener, error) {
	if n == nil || n.server == nil {
		return nil, fmt.Errorf("tailnet runtime node is not started")
	}
	select {
	case <-n.ready:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	status := n.Status()
	if status.State != StateOnline {
		if status.LastError != "" {
			return nil, fmt.Errorf("tailnet runtime node is not online: %s", status.LastError)
		}
		return nil, fmt.Errorf("tailnet runtime node is not online: %s", status.State)
	}
	port := n.cfg.ListenPort
	if port <= 0 {
		return nil, fmt.Errorf("tailnet listen port is not configured")
	}
	if n.cfg.AllowFunnel {
		return n.server.ListenFunnel("tcp", ":"+strconv.Itoa(port))
	}
	return n.server.Listen("tcp", ":"+strconv.Itoa(port))
}

// RuntimeNode.HTTPClient implements the http client operation for the RuntimeNode receiver.
func (n *RuntimeNode) HTTPClient() (*http.Client, error) {
	if n == nil || n.server == nil {
		return nil, fmt.Errorf("tailnet runtime node is not started")
	}
	return n.server.HTTPClient(), nil
}

// RuntimeNode.Status implements the status operation for the RuntimeNode receiver.
func (n *RuntimeNode) Status() Status {
	if n == nil {
		return DisabledStatus()
	}
	select {
	case <-n.ready:
		n.refreshBackendStatus()
	default:
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	out := n.status
	out.Tags = append([]string{}, n.status.Tags...)
	return out
}

// RuntimeNode.refreshBackendStatus implements the refresh backend status operation for the
// RuntimeNode receiver.
func (n *RuntimeNode) refreshBackendStatus() {
	if n == nil || n.server == nil || !n.cfg.Enabled {
		return
	}
	n.mu.RLock()
	currentState := n.status.State
	n.mu.RUnlock()
	if currentState == StateFailed || currentState == StateDisabled || currentState == StateNotStarted {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 750*time.Millisecond)
	defer cancel()
	backend, err := n.server.BackendStatus(ctx)
	if err != nil {
		return
	}
	n.applyBackendStatus(backend)
}

// RuntimeNode.setStatus implements the set status operation for the RuntimeNode receiver.
func (n *RuntimeNode) setStatus(state, lastError string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.status.State = state
	n.status.LastError = lastError
}

// RuntimeNode.applyBackendStatus implements the apply backend status operation for the
// RuntimeNode receiver.
func (n *RuntimeNode) applyBackendStatus(backend backendStatus) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.status.State = stateFromBackendStatus(backend.State)
	n.status.AuthURL = strings.TrimSpace(backend.AuthURL)
	n.status.LastError = ""
	n.status.TailscaleIPv4 = ""
	n.status.TailscaleIPv6 = ""
	for _, ip := range backend.TailscaleIPs {
		if !ip.IsValid() {
			continue
		}
		if ip.Is4() && n.status.TailscaleIPv4 == "" {
			n.status.TailscaleIPv4 = ip.String()
		}
		if ip.Is6() && n.status.TailscaleIPv6 == "" {
			n.status.TailscaleIPv6 = ip.String()
		}
	}
	if len(backend.TailscaleIPs) == 0 {
		ip4, ip6 := n.server.TailscaleIPs()
		if ip4.IsValid() {
			n.status.TailscaleIPv4 = ip4.String()
		}
		if ip6.IsValid() {
			n.status.TailscaleIPv6 = ip6.String()
		}
	}
	n.status.RemoteURL = ""
	n.status.FunnelURL = ""
	if n.status.State == StateOnline && n.cfg.ServeRuntimeAPI && n.cfg.ListenPort > 0 {
		if n.cfg.AllowFunnel {
			if host := funnelHost(backend); host != "" {
				n.status.FunnelURL = httpsURL(host, n.cfg.ListenPort)
				n.status.RemoteURL = n.status.FunnelURL
			}
		} else {
			host := n.status.Hostname
			if n.status.TailscaleIPv4 != "" {
				host = n.status.TailscaleIPv4
			}
			if strings.TrimSpace(host) != "" {
				n.status.RemoteURL = "http://" + net.JoinHostPort(host, strconv.Itoa(n.cfg.ListenPort))
			}
		}
	}
}

// funnelHost implements the funnel host operation.
func funnelHost(backend backendStatus) string {
	for _, domain := range backend.CertDomains {
		if domain = strings.Trim(strings.TrimSpace(domain), "."); domain != "" {
			return domain
		}
	}
	return strings.Trim(strings.TrimSpace(backend.DNSName), ".")
}

// httpsURL implements the https url operation.
func httpsURL(host string, port int) string {
	host = strings.Trim(strings.TrimSpace(host), ".")
	if host == "" {
		return ""
	}
	if port == 443 {
		return "https://" + host
	}
	return "https://" + net.JoinHostPort(host, strconv.Itoa(port))
}

// stateFromBackendStatus implements the state from backend status operation.
func stateFromBackendStatus(state string) string {
	switch strings.TrimSpace(state) {
	case "Running":
		return StateOnline
	case "NeedsLogin", "NeedsMachineAuth":
		return StateWaitingForAuth
	case "NoState", "Stopped", "Starting", "":
		return StateConnecting
	default:
		return StateConnecting
	}
}

// authMode implements the auth mode operation.
func authMode(cfg RuntimeConfig) string {
	switch {
	case strings.TrimSpace(cfg.AuthKey) != "":
		return "auth_key"
	case strings.TrimSpace(cfg.ClientSecret) != "":
		return "oauth_client"
	case strings.TrimSpace(cfg.ClientID) != "":
		return "workload_identity"
	default:
		return ""
	}
}
