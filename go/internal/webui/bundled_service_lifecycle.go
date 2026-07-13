// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	pixellePluginID   = "video@bundled"
	pixellePluginName = "video"
)

type bundledServiceStatus struct {
	PluginID    string `json:"pluginId"`
	Name        string `json:"name"`
	Enabled     bool   `json:"enabled"`
	State       string `json:"state"`
	URL         string `json:"url,omitempty"`
	Port        string `json:"port,omitempty"`
	ImageAPIURL string `json:"imageApiUrl,omitempty"`
	Message     string `json:"message,omitempty"`
	StartedAt   string `json:"startedAt,omitempty"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
}

type bundledServiceManager struct {
	mu       sync.Mutex
	statuses map[string]bundledServiceStatus
}

// newBundledServiceManager implements the new bundled service manager operation.
func newBundledServiceManager() *bundledServiceManager {
	return &bundledServiceManager{statuses: map[string]bundledServiceStatus{}}
}

// bundledServiceManager.ApplyPluginState implements the apply plugin state operation for the
// bundledServiceManager receiver.
func (m *bundledServiceManager) ApplyPluginState(ctx context.Context, cfg Config, pluginID string, enabled bool) bundledServiceStatus {
	if m == nil {
		return bundledServiceStatus{}
	}
	pluginID = strings.TrimSpace(pluginID)
	if !isPixellePluginID(pluginID) {
		return bundledServiceStatus{}
	}
	if enabled {
		return m.ensurePixelle(ctx, cfg, pluginID)
	}
	return m.disablePixelle(pluginID)
}

// bundledServiceManager.Status implements the status operation for the bundledServiceManager receiver.
func (m *bundledServiceManager) Status(pluginID string) (bundledServiceStatus, bool) {
	if m == nil {
		return bundledServiceStatus{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	status, ok := m.statuses[strings.TrimSpace(pluginID)]
	return status, ok
}

// bundledServiceManager.ensurePixelle implements the ensure pixelle operation for the
// bundledServiceManager receiver.
func (m *bundledServiceManager) ensurePixelle(ctx context.Context, cfg Config, pluginID string) bundledServiceStatus {
	now := time.Now().UTC().Format(time.RFC3339)
	status := bundledServiceStatus{PluginID: pluginID, Name: "Pixelle Video", Enabled: true, State: "starting", UpdatedAt: now}
	m.setStatus(status)

	port := firstNonEmptyBundledService(os.Getenv("PIXELLE_VIDEO_PORT"), os.Getenv("PIXELLE_PORT"), "7860")
	url := strings.TrimRight(firstNonEmptyBundledService(os.Getenv("PIXELLE_VIDEO_URL"), os.Getenv("PIXELLE_BACKEND_URL")), "/")
	if url == "" {
		url = "http://127.0.0.1:" + port
	}
	imageAPIURL := strings.TrimSpace(firstNonEmptyBundledService(os.Getenv("PIXELLE_IMAGE_API_URL"), "http://localhost:4598/v1/images/generations"))
	status.URL = url
	status.Port = port
	status.ImageAPIURL = imageAPIURL

	if pixelleHTTPReady(ctx, url) || pixelleImageAPIReady(ctx, imageAPIURL) {
		status.State = "running"
		status.Message = "Pixelle service is reachable, including the image generation API when enabled."
		status.StartedAt = now
		status.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		m.setStatus(status)
		return status
	}

	serviceDir := pixelleServiceDir(cfg)
	if pixelleCheckoutState(serviceDir) != "present" {
		status.State = "setup_required"
		status.Message = fmt.Sprintf("Pixelle-Video checkout is not present at %s. Run Pixelle Setup/Generate to bootstrap checkout and config.", serviceDir)
		status.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		m.setStatus(status)
		return status
	}
	configPath := filepath.Join(serviceDir, "config.yaml")
	if _, err := os.Stat(configPath); err != nil {
		status.State = "config_required"
		status.Message = fmt.Sprintf("Pixelle config is missing at %s. Run Pixelle Setup or create config.yaml with local secrets.", configPath)
		status.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		m.setStatus(status)
		return status
	}

	// TasteCode owns the lifecycle signal here, but does not run GPU/model services
	// implicitly. The plugin tool/helper can start Pixelle after explicit local
	// confirmation; once reachable, plugin enablement reports it as running.
	status.State = "ready"
	status.Message = "Pixelle checkout and config are present; start the Pixelle service locally to accept generation jobs."
	status.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	m.setStatus(status)
	return status
}

// bundledServiceManager.disablePixelle implements the disable pixelle operation for the
// bundledServiceManager receiver.
func (m *bundledServiceManager) disablePixelle(pluginID string) bundledServiceStatus {
	status := bundledServiceStatus{
		PluginID:  pluginID,
		Name:      "Pixelle Video",
		Enabled:   false,
		State:     "stopped",
		Message:   "Pixelle service lifecycle disabled with the video plugin.",
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	m.setStatus(status)
	return status
}

// bundledServiceManager.setStatus implements the set status operation for the
// bundledServiceManager receiver.
func (m *bundledServiceManager) setStatus(status bundledServiceStatus) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.statuses == nil {
		m.statuses = map[string]bundledServiceStatus{}
	}
	m.statuses[status.PluginID] = status
}

// isPixellePluginID implements the is pixelle plugin id operation.
func isPixellePluginID(pluginID string) bool {
	pluginID = strings.TrimSpace(pluginID)
	return pluginID == pixellePluginID || pluginID == pixellePluginName
}

// pixelleHTTPReady implements the pixelle http ready operation.
func pixelleHTTPReady(ctx context.Context, baseURL string) bool {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return false
	}
	client := &http.Client{Timeout: 750 * time.Millisecond}
	paths := []string{"/", "/health", "/api/health"}
	for _, path := range paths {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
		if err != nil {
			continue
		}
		resp, err := client.Do(req)
		if err == nil && resp != nil {
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 500 {
				return true
			}
		}
	}
	return false
}

// pixelleImageAPIReady implements the pixelle image api ready operation.
func pixelleImageAPIReady(ctx context.Context, imageAPIURL string) bool {
	imageAPIURL = strings.TrimSpace(imageAPIURL)
	if imageAPIURL == "" {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodOptions, imageAPIURL, nil)
	if err != nil {
		return false
	}
	client := &http.Client{Timeout: 750 * time.Millisecond}
	resp, err := client.Do(req)
	if err == nil && resp != nil {
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 500 {
			return true
		}
	}
	return localhostPortOpen("4598")
}

// pixelleServiceDir implements the pixelle service dir operation.
func pixelleServiceDir(cfg Config) string {
	if env := strings.TrimSpace(os.Getenv("PIXELLE_VIDEO_DIR")); env != "" {
		return filepath.Clean(env)
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		home = "."
	}
	return filepath.Join(home, ".tastecode", "services", "pixelle-video")
}

// pixelleCheckoutState implements the pixelle checkout state operation.
func pixelleCheckoutState(serviceDir string) string {
	if strings.TrimSpace(serviceDir) == "" {
		return "missing"
	}
	info, err := os.Stat(serviceDir)
	if err != nil {
		return "missing"
	}
	if !info.IsDir() {
		return "invalid"
	}
	markers := []string{".git", "README.md", "pyproject.toml", "start_web.sh"}
	for _, marker := range markers {
		if _, err := os.Stat(filepath.Join(serviceDir, marker)); err == nil {
			return "present"
		}
	}
	return "invalid"
}

// localhostPortOpen implements the localhost port open operation.
func localhostPortOpen(port string) bool {
	port = strings.TrimSpace(port)
	if port == "" {
		return false
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// firstNonEmptyBundledService implements the first non empty bundled service operation.
func firstNonEmptyBundledService(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
