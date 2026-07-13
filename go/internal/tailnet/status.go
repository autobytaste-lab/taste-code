// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tailnet

const (
	StateDisabled       = "disabled"
	StateStarting       = "starting"
	StateConnecting     = "connecting"
	StateWaitingForAuth = "waiting_for_auth"
	StateOnline         = "online"
	StateFailed         = "failed"
	StateNotStarted     = "not_started"
)

// Status is the display-safe state exposed to runtime clients.
type Status struct {
	Enabled         bool     `json:"enabled"`
	State           string   `json:"state"`
	Hostname        string   `json:"hostname,omitempty"`
	TailscaleIPv4   string   `json:"tailscaleIPv4,omitempty"`
	TailscaleIPv6   string   `json:"tailscaleIPv6,omitempty"`
	RemoteURL       string   `json:"remoteUrl,omitempty"`
	FunnelURL       string   `json:"funnelUrl,omitempty"`
	AuthURL         string   `json:"authUrl,omitempty"`
	AuthMode        string   `json:"authMode,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	ServeRuntimeAPI bool     `json:"serveRuntimeAPI"`
	ServeMonitor    bool     `json:"serveMonitor"`
	AllowFunnel     bool     `json:"allowFunnel"`
	LastError       string   `json:"lastError,omitempty"`
}

// DisabledStatus implements the disabled status operation.
func DisabledStatus() Status {
	return Status{Enabled: false, State: StateDisabled}
}
