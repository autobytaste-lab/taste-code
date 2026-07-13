// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	vllmmonitor "github.com/autobytaste-lab/tastecode-go/internal/monitor/vllm"
)

// handleVLLMMonitorStatus returns a best-effort live metrics snapshot for the
// remote machine running the configured vLLM provider.
func (s *Server) handleVLLMMonitorStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}

	cfg := s.vllmMonitorSSHConfig(r)
	collector := vllmmonitor.NewCollector(cfg)
	metrics, err := collector.Collect(r.Context())
	status := http.StatusOK
	if err != nil {
		status = http.StatusBadGateway
	}
	writeJSON(w, status, metrics)
}

func (s *Server) vllmMonitorSSHConfig(r *http.Request) vllmmonitor.SSHConfig {
	q := r.URL.Query()
	provider := strings.TrimSpace(q.Get("provider"))
	if provider == "" {
		provider = strings.TrimSpace(os.Getenv("TASTECODE_VLLM_MONITOR_PROVIDER"))
	}
	if provider == "" {
		provider = "vllm"
	}

	host := firstNonEmpty(q.Get("host"), os.Getenv("TASTECODE_VLLM_MONITOR_HOST"))
	if host == "" {
		if p, ok := s.cfg.RuntimeConfig.FeatureConfig.Providers[provider]; ok {
			host = vllmmonitor.GuessSSHHostFromBaseURL(p.BaseURL)
		}
	}
	// The user-requested remote vLLM monitor host.
	if host == "" {
		host = "192.168.100.103"
	}

	port := 22
	if raw := firstNonEmpty(q.Get("port"), os.Getenv("TASTECODE_VLLM_MONITOR_SSH_PORT")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			port = parsed
		}
	}

	timeout := 8 * time.Second
	if raw := firstNonEmpty(q.Get("timeoutMs"), os.Getenv("TASTECODE_VLLM_MONITOR_TIMEOUT_MS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			timeout = time.Duration(parsed) * time.Millisecond
		}
	}

	return vllmmonitor.SSHConfig{
		Host:         host,
		Port:         port,
		User:         firstNonEmpty(q.Get("user"), os.Getenv("TASTECODE_VLLM_MONITOR_SSH_USER"), "dev"),
		Password:     firstNonEmpty(q.Get("password"), os.Getenv("TASTECODE_VLLM_MONITOR_SSH_PASSWORD"), "451998"),
		IdentityFile: firstNonEmpty(q.Get("identityFile"), os.Getenv("TASTECODE_VLLM_MONITOR_SSH_KEY")),
		Timeout:      timeout,
	}
}
