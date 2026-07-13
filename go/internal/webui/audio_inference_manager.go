// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type audioInferenceDependencyStatus struct {
	Available   bool     `json:"available"`
	Missing     []string `json:"missing,omitempty"`
	Installable bool     `json:"installable"`
	Commands    []string `json:"commands,omitempty"`
	Detail      string   `json:"detail,omitempty"`
	Retryable   bool     `json:"retryable"`
}

type audioInferenceHealthStatus struct {
	OK         bool   `json:"ok"`
	StatusCode int    `json:"statusCode,omitempty"`
	Detail     string `json:"detail,omitempty"`
}

type audioInferenceStatus struct {
	Config     audioInferenceConfig           `json:"config"`
	State      string                         `json:"state"`
	Ownership  string                         `json:"ownership"`
	PID        int                            `json:"pid,omitempty"`
	StartedAt  string                         `json:"startedAt,omitempty"`
	LastError  string                         `json:"lastError,omitempty"`
	Dependency audioInferenceDependencyStatus `json:"dependency"`
	Health     audioInferenceHealthStatus     `json:"health"`
	Logs       []string                       `json:"logs,omitempty"`
}

type AudioInferenceManager struct {
	mu            sync.Mutex
	cfg           audioInferenceConfig
	httpClient    *http.Client
	healthTimeout time.Duration
	startTimeout  time.Duration
	cmd           *exec.Cmd
	startedAt     time.Time
	lastError     string
	logs          []string
	maxLogBytes   int
}

func NewAudioInferenceManager(cfg audioInferenceConfig) *AudioInferenceManager {
	return &AudioInferenceManager{
		cfg:           cfg,
		httpClient:    &http.Client{Timeout: 750 * time.Millisecond},
		healthTimeout: 750 * time.Millisecond,
		startTimeout:  30 * time.Second,
		maxLogBytes:   16 * 1024,
	}
}

func (m *AudioInferenceManager) Config() audioInferenceConfig {
	if m == nil {
		return audioInferenceConfig{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg
}

func (m *AudioInferenceManager) Status(ctx context.Context) audioInferenceStatus {
	if m == nil {
		return audioInferenceStatus{State: "unconfigured", Dependency: audioInferenceDependencyStatus{Detail: "Audio inference manager is not configured."}}
	}
	m.mu.Lock()
	cfg := m.cfg
	pid := 0
	startedAt := ""
	ownership := "none"
	if m.cmd != nil && m.cmd.Process != nil {
		pid = m.cmd.Process.Pid
		ownership = "tastecode"
		if !m.startedAt.IsZero() {
			startedAt = m.startedAt.UTC().Format(time.RFC3339)
		}
	}
	lastError := m.lastError
	logs := append([]string(nil), m.logs...)
	m.mu.Unlock()

	status := audioInferenceStatus{Config: cfg, State: "stopped", Ownership: ownership, PID: pid, StartedAt: startedAt, LastError: lastError, Logs: logs}
	if !cfg.Enabled {
		status.State = "disabled"
		status.Dependency = audioInferenceDependencyStatus{Detail: "Audio inference management is disabled.", Retryable: false}
		return status
	}
	status.Dependency = m.detectDependencies(cfg)
	status.Health = m.probeHealth(ctx, cfg.BaseURL)
	if status.Health.OK {
		status.State = "running"
		if ownership == "none" {
			status.Ownership = "external"
		}
		status.Dependency.Available = true
		return status
	}
	if !status.Dependency.Available {
		status.State = "setup_required"
		return status
	}
	if ownership == "tastecode" {
		status.State = "unhealthy"
		return status
	}
	return status
}

func (m *AudioInferenceManager) ReadyBaseURL(ctx context.Context) (string, audioInferenceStatus, error) {
	status := m.Status(ctx)
	if status.State == "running" && status.Health.OK {
		return strings.TrimRight(status.Config.BaseURL, "/"), status, nil
	}
	if !status.Config.Enabled {
		return "", status, errors.New("audio inference disabled")
	}
	if !status.Config.AutoStart {
		return "", status, errors.New("audio inference unavailable and autostart disabled")
	}
	status = m.Start(ctx)
	if status.State == "running" && status.Health.OK {
		return strings.TrimRight(status.Config.BaseURL, "/"), status, nil
	}
	return "", status, errors.New("audio inference unavailable")
}

func (m *AudioInferenceManager) Start(ctx context.Context) audioInferenceStatus {
	if m == nil {
		return audioInferenceStatus{State: "unconfigured"}
	}
	status := m.Status(ctx)
	if status.State == "running" && status.Health.OK {
		return status
	}
	if !status.Config.Enabled || !status.Dependency.Available {
		return status
	}

	m.mu.Lock()
	if m.cmd != nil && m.cmd.Process != nil {
		m.mu.Unlock()
		return m.Status(ctx)
	}
	cfg := m.cfg
	m.lastError = ""
	m.logs = nil
	m.mu.Unlock()

	cmd := exec.CommandContext(ctx, cfg.Command[0], cfg.Command[1:]...)
	cmd.Dir = cfg.CWD
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.setLastError(err)
		return m.Status(ctx)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		m.setLastError(err)
		return m.Status(ctx)
	}
	if err := cmd.Start(); err != nil {
		m.setLastError(err)
		return m.Status(ctx)
	}

	m.mu.Lock()
	m.cmd = cmd
	m.startedAt = time.Now()
	m.mu.Unlock()
	go m.capturePipe(stdout)
	go m.capturePipe(stderr)
	go func() {
		err := cmd.Wait()
		if err != nil {
			m.setLastError(err)
		}
		m.mu.Lock()
		if m.cmd == cmd {
			m.cmd = nil
		}
		m.mu.Unlock()
	}()

	deadlineCtx, cancel := context.WithTimeout(ctx, m.startTimeout)
	defer cancel()
	for {
		select {
		case <-deadlineCtx.Done():
			m.setLastError(deadlineCtx.Err())
			return m.Status(context.Background())
		case <-time.After(100 * time.Millisecond):
			status = m.Status(ctx)
			if status.State == "running" && status.Health.OK {
				return status
			}
			m.mu.Lock()
			exited := m.cmd == nil
			m.mu.Unlock()
			if exited {
				status = m.Status(ctx)
				status.State = "exited"
				return status
			}
		}
	}
}

func (m *AudioInferenceManager) Stop(ctx context.Context) audioInferenceStatus {
	if m == nil {
		return audioInferenceStatus{State: "unconfigured"}
	}
	m.mu.Lock()
	cmd := m.cmd
	m.cmd = nil
	m.startedAt = time.Time{}
	m.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(os.Interrupt)
		done := make(chan struct{})
		go func() { _ = cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = cmd.Process.Kill()
		case <-ctx.Done():
			_ = cmd.Process.Kill()
		}
	}
	return m.Status(ctx)
}

func (m *AudioInferenceManager) capturePipe(r io.Reader) {
	buf := make([]byte, 4096)
	var pending strings.Builder
	for {
		n, err := r.Read(buf)
		if n > 0 {
			pending.Write(buf[:n])
			parts := strings.Split(pending.String(), "\n")
			pending.Reset()
			pending.WriteString(parts[len(parts)-1])
			for _, part := range parts[:len(parts)-1] {
				if strings.TrimSpace(part) != "" {
					m.appendLog(part)
				}
			}
		}
		if err != nil {
			if strings.TrimSpace(pending.String()) != "" {
				m.appendLog(pending.String())
			}
			return
		}
	}
}

func (m *AudioInferenceManager) setLastError(err error) {
	if m == nil || err == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastError = err.Error()
}

func (m *AudioInferenceManager) detectDependencies(cfg audioInferenceConfig) audioInferenceDependencyStatus {
	dep := audioInferenceDependencyStatus{Available: true, Installable: true, Commands: []string{"cd " + cfg.CWD + " && uv sync --extra audio"}, Detail: "Audio inference dependencies look usable.", Retryable: true}
	if strings.TrimSpace(cfg.CWD) == "" {
		dep.Available = false
		dep.Missing = append(dep.Missing, "cwd")
		dep.Detail = "Audio inference cwd is not configured."
		return dep
	}
	info, err := os.Stat(cfg.CWD)
	if err != nil || !info.IsDir() {
		dep.Available = false
		dep.Missing = append(dep.Missing, "cwd")
		dep.Detail = "Vendored vLLM-MLX inference directory is missing."
		return dep
	}
	if len(cfg.Command) == 0 {
		dep.Available = false
		dep.Missing = append(dep.Missing, "command")
		dep.Detail = "Audio inference launch command is empty."
		return dep
	}
	if _, err := exec.LookPath(cfg.Command[0]); err != nil {
		dep.Available = false
		dep.Missing = append(dep.Missing, cfg.Command[0])
		dep.Detail = "Audio inference executable is missing from PATH."
		return dep
	}
	return dep
}

func (m *AudioInferenceManager) probeHealth(ctx context.Context, baseURL string) audioInferenceHealthStatus {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return audioInferenceHealthStatus{Detail: "base URL is empty"}
	}
	probeCtx, cancel := context.WithTimeout(ctx, m.healthTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, baseURL+"/health", nil)
	if err != nil {
		return audioInferenceHealthStatus{Detail: err.Error()}
	}
	client := m.httpClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return audioInferenceHealthStatus{Detail: err.Error()}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return audioInferenceHealthStatus{OK: resp.StatusCode >= 200 && resp.StatusCode < 300, StatusCode: resp.StatusCode}
}

func (m *AudioInferenceManager) appendLogForTest(line string) { m.appendLog(line) }

func (m *AudioInferenceManager) appendLog(line string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.logs = append(m.logs, line)
	for totalLogBytes(m.logs) > m.maxLogBytes && len(m.logs) > 0 {
		m.logs = m.logs[1:]
	}
}

func totalLogBytes(lines []string) int {
	total := 0
	for _, line := range lines {
		total += len(line)
	}
	return total
}
