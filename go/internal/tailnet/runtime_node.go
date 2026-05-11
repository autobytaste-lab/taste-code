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

	"tailscale.com/tsnet"
)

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
}

type embeddedServer interface {
	Start() error
	Close() error
	Listen(network, addr string) (net.Listener, error)
	HTTPClient() *http.Client
	TailscaleIPs() (netip.Addr, netip.Addr)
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

func NewRuntimeNode(cfg RuntimeConfig) *RuntimeNode {
	return newRuntimeNodeWithServer(cfg, newTSNetServer(cfg))
}

func newRuntimeNodeWithServer(cfg RuntimeConfig, server embeddedServer) *RuntimeNode {
	status := Status{
		Enabled:         cfg.Enabled,
		State:           StateNotStarted,
		Hostname:        cfg.Hostname,
		AuthMode:        authMode(cfg),
		Tags:            append([]string{}, cfg.Tags...),
		ServeRuntimeAPI: cfg.ServeRuntimeAPI,
		ServeMonitor:    cfg.ServeMonitor,
	}
	if !cfg.Enabled {
		status.State = StateDisabled
	}
	return &RuntimeNode{cfg: cfg, server: server, ready: make(chan struct{}), status: status}
}

func newTSNetServer(cfg RuntimeConfig) embeddedServer {
	if !cfg.Enabled {
		return nil
	}
	return &tsnet.Server{
		Dir:           strings.TrimSpace(cfg.StateDir),
		Hostname:      strings.TrimSpace(cfg.Hostname),
		AuthKey:       cfg.AuthKey,
		ClientID:      cfg.ClientID,
		ClientSecret:  cfg.ClientSecret,
		Ephemeral:     cfg.Ephemeral,
		AdvertiseTags: append([]string{}, cfg.Tags...),
	}
}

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
	n.mu.Lock()
	n.status.State = StateOnline
	n.status.LastError = ""
	ip4, ip6 := n.server.TailscaleIPs()
	if ip4.IsValid() {
		n.status.TailscaleIPv4 = ip4.String()
	}
	if ip6.IsValid() {
		n.status.TailscaleIPv6 = ip6.String()
	}
	if n.cfg.ServeRuntimeAPI && n.cfg.ListenPort > 0 {
		host := n.status.Hostname
		if n.status.TailscaleIPv4 != "" {
			host = n.status.TailscaleIPv4
		}
		if strings.TrimSpace(host) != "" {
			n.status.RemoteURL = "http://" + net.JoinHostPort(host, strconv.Itoa(n.cfg.ListenPort))
		}
	}
	n.mu.Unlock()
	return nil
}

func (n *RuntimeNode) Close() error {
	if n == nil || n.server == nil {
		return nil
	}
	return n.server.Close()
}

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
	return n.server.Listen("tcp", ":"+strconv.Itoa(port))
}

func (n *RuntimeNode) HTTPClient() (*http.Client, error) {
	if n == nil || n.server == nil {
		return nil, fmt.Errorf("tailnet runtime node is not started")
	}
	return n.server.HTTPClient(), nil
}

func (n *RuntimeNode) Status() Status {
	if n == nil {
		return DisabledStatus()
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	out := n.status
	out.Tags = append([]string{}, n.status.Tags...)
	return out
}

func (n *RuntimeNode) setStatus(state, lastError string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.status.State = state
	n.status.LastError = lastError
}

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
