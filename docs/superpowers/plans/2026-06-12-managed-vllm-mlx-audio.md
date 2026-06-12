# Managed vLLM-MLX Audio Server Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build TasteCode-managed local vLLM-MLX audio inference lifecycle APIs, preserve `/api/voice/transcribe`, and add a basic `/api/inference/audio/speech` TTS proxy.

**Architecture:** Add a focused Go manager in `go/internal/webui/audio_inference_manager.go` that resolves config, reports dependency/status guidance, probes `/health`, starts a local owned process, and stops only owned processes. Web handlers in `go/internal/webui/audio_inference_handlers.go` expose status/start/stop/speech and the existing voice transcription handler delegates readiness/proxy configuration to the manager.

**Tech Stack:** Go `net/http`, `httptest`, `os/exec`, context cancellation, multipart proxying, JSON APIs, existing FastAPI vLLM-MLX server under `go/internal/inference`.

---

## File structure

- Create `go/internal/webui/audio_inference_config.go`
  - Constants, env parsing, command parsing, route-independent config types.
  - Does not start processes or make HTTP calls.
- Create `go/internal/webui/audio_inference_manager.go`
  - `AudioInferenceManager` state machine, dependency detection, health probe, start/stop lifecycle, bounded logs.
  - Accepts injected command starter and HTTP client for tests.
- Create `go/internal/webui/audio_inference_handlers.go`
  - Runtime HTTP handlers: `GET /api/inference/audio/status`, `POST /api/inference/audio/start`, `POST /api/inference/audio/stop`, `POST /api/inference/audio/speech`.
- Modify `go/internal/webui/server.go`
  - Add `audioInference *AudioInferenceManager` field and initialize it in `newServer`.
- Modify `go/internal/webui/routes.go`
  - Register audio inference routes in `registerRuntimeRoutes`.
- Modify `go/internal/webui/voice_handlers.go`
  - Replace direct `TASTECODE_WHISPER_MLX_URL` base URL lookup with manager readiness/config lookup.
  - Add `model` field to upstream transcription multipart body.
  - Omit upstream `language` when requested value is `auto`.
- Modify `go/internal/webui/voice_handlers_test.go`
  - Update existing STT proxy test for model forwarding and `auto` language behavior.
- Create `go/internal/webui/audio_inference_config_test.go`
  - Config defaults, env overrides, legacy alias, disabled/autostart parsing, command parsing.
- Create `go/internal/webui/audio_inference_manager_test.go`
  - Lifecycle tests with fake commands and fake HTTP servers.
- Create `go/internal/webui/audio_inference_handlers_test.go`
  - Status/start/stop/speech route tests.

Implementation scope boundaries:

- Do not modify `go/internal/inference/vllm_mlx/server.py`; it already exposes `/health`, `/v1/audio/transcriptions`, and `/v1/audio/speech`.
- Do not add real MLX/model download tests.
- Do not add UI controls in this plan.
- Do not persist settings beyond env/config-derived runtime state in this first patch.

---

### Task 1: Audio inference config resolution

**Files:**
- Create: `go/internal/webui/audio_inference_config.go`
- Create: `go/internal/webui/audio_inference_config_test.go`

- [ ] **Step 1: Write failing tests for defaults, env overrides, legacy alias, booleans, and command parsing**

Create `go/internal/webui/audio_inference_config_test.go`:

```go
package webui

import (
	"reflect"
	"testing"
)

func TestAudioInferenceConfigDefaults(t *testing.T) {
	t.Setenv("TASTECODE_AUDIO_INFERENCE_ENABLED", "")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_AUTOSTART", "")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_URL", "")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_HOST", "")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_PORT", "")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_COMMAND", "")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_CWD", "")
	t.Setenv("TASTECODE_AUDIO_STT_MODEL", "")
	t.Setenv("TASTECODE_AUDIO_TTS_MODEL", "")
	t.Setenv("TASTECODE_AUDIO_TTS_VOICE", "")
	t.Setenv("TASTECODE_WHISPER_MLX_URL", "")

	cfg := resolveAudioInferenceConfig("/repo")

	if !cfg.Enabled {
		t.Fatalf("Enabled = false, want true")
	}
	if !cfg.AutoStart {
		t.Fatalf("AutoStart = false, want true")
	}
	if cfg.Host != "127.0.0.1" {
		t.Fatalf("Host = %q, want 127.0.0.1", cfg.Host)
	}
	if cfg.Port != "8766" {
		t.Fatalf("Port = %q, want 8766", cfg.Port)
	}
	if cfg.BaseURL != "http://127.0.0.1:8766" {
		t.Fatalf("BaseURL = %q", cfg.BaseURL)
	}
	if cfg.CWD != "/repo/go/internal/inference" {
		t.Fatalf("CWD = %q", cfg.CWD)
	}
	if cfg.STTModel != defaultAudioSTTModel {
		t.Fatalf("STTModel = %q", cfg.STTModel)
	}
	if cfg.TTSModel != defaultAudioTTSModel {
		t.Fatalf("TTSModel = %q", cfg.TTSModel)
	}
	if cfg.TTSVoice != defaultAudioTTSVoice {
		t.Fatalf("TTSVoice = %q", cfg.TTSVoice)
	}
	wantCommand := []string{"uv", "run", "vllm-mlx", "serve", defaultAudioServerModel, "--host", "127.0.0.1", "--port", "8766", "--lazy-load-model", "--max-audio-upload-mb", "64"}
	if !reflect.DeepEqual(cfg.Command, wantCommand) {
		t.Fatalf("Command = %#v, want %#v", cfg.Command, wantCommand)
	}
}

func TestAudioInferenceConfigEnvOverrides(t *testing.T) {
	t.Setenv("TASTECODE_AUDIO_INFERENCE_ENABLED", "false")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_AUTOSTART", "0")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_URL", "http://127.0.0.1:9999/")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_HOST", "localhost")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_PORT", "9999")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_COMMAND", "python -m vllm_mlx.server --host localhost --port 9999")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_CWD", "/tmp/inference")
	t.Setenv("TASTECODE_AUDIO_STT_MODEL", "custom-stt")
	t.Setenv("TASTECODE_AUDIO_TTS_MODEL", "custom-tts")
	t.Setenv("TASTECODE_AUDIO_TTS_VOICE", "custom-voice")

	cfg := resolveAudioInferenceConfig("/repo")

	if cfg.Enabled {
		t.Fatalf("Enabled = true, want false")
	}
	if cfg.AutoStart {
		t.Fatalf("AutoStart = true, want false")
	}
	if cfg.BaseURL != "http://127.0.0.1:9999" {
		t.Fatalf("BaseURL = %q", cfg.BaseURL)
	}
	if cfg.Host != "localhost" || cfg.Port != "9999" || cfg.CWD != "/tmp/inference" {
		t.Fatalf("host/port/cwd = %q/%q/%q", cfg.Host, cfg.Port, cfg.CWD)
	}
	wantCommand := []string{"python", "-m", "vllm_mlx.server", "--host", "localhost", "--port", "9999"}
	if !reflect.DeepEqual(cfg.Command, wantCommand) {
		t.Fatalf("Command = %#v, want %#v", cfg.Command, wantCommand)
	}
	if cfg.STTModel != "custom-stt" || cfg.TTSModel != "custom-tts" || cfg.TTSVoice != "custom-voice" {
		t.Fatalf("models/voice = %q/%q/%q", cfg.STTModel, cfg.TTSModel, cfg.TTSVoice)
	}
}

func TestAudioInferenceConfigLegacyWhisperAlias(t *testing.T) {
	t.Setenv("TASTECODE_AUDIO_INFERENCE_URL", "")
	t.Setenv("TASTECODE_WHISPER_MLX_URL", "http://127.0.0.1:7777/")

	cfg := resolveAudioInferenceConfig("/repo")

	if cfg.BaseURL != "http://127.0.0.1:7777" {
		t.Fatalf("BaseURL = %q, want legacy alias", cfg.BaseURL)
	}
}

func TestParseAudioCommandQuotes(t *testing.T) {
	got := parseAudioInferenceCommand(`python -m vllm_mlx.server --name "two words" --flag='single quoted'`)
	want := []string{"python", "-m", "vllm_mlx.server", "--name", "two words", "--flag=single quoted"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parse = %#v, want %#v", got, want)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestAudioInferenceConfig|TestParseAudioCommand' -count=1
```

Expected: FAIL with undefined names such as `resolveAudioInferenceConfig`, `defaultAudioSTTModel`, or `parseAudioInferenceCommand`.

- [ ] **Step 3: Implement config resolution**

Create `go/internal/webui/audio_inference_config.go`:

```go
package webui

import (
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultAudioInferenceHost = "127.0.0.1"
	defaultAudioInferencePort = "8766"
	defaultAudioSTTModel      = "mlx-community/whisper-large-v3-turbo"
	defaultAudioTTSModel      = "mlx-community/Kokoro-82M-bf16"
	defaultAudioTTSVoice      = "af_heart"
	defaultAudioServerModel   = "mlx-community/Llama-3.2-1B-Instruct-4bit"
)

type audioInferenceConfig struct {
	Enabled     bool     `json:"enabled"`
	AutoStart   bool     `json:"autoStart"`
	Host        string   `json:"host"`
	Port        string   `json:"port"`
	BaseURL     string   `json:"baseUrl"`
	CWD         string   `json:"cwd"`
	Command     []string `json:"command"`
	STTModel    string   `json:"sttModel"`
	TTSModel    string   `json:"ttsModel"`
	TTSVoice    string   `json:"ttsVoice"`
	MaxUploadMB int      `json:"maxAudioUploadMb"`
}

func resolveAudioInferenceConfig(workspaceRoot string) audioInferenceConfig {
	host := firstNonEmptyBundledService(getenvTrimmed("TASTECODE_AUDIO_INFERENCE_HOST"), defaultAudioInferenceHost)
	port := firstNonEmptyBundledService(getenvTrimmed("TASTECODE_AUDIO_INFERENCE_PORT"), defaultAudioInferencePort)
	baseURL := strings.TrimRight(firstNonEmptyBundledService(
		getenvTrimmed("TASTECODE_AUDIO_INFERENCE_URL"),
		getenvTrimmed("TASTECODE_WHISPER_MLX_URL"),
		"http://"+net.JoinHostPort(host, port),
	), "/")
	if parsed, err := url.Parse(baseURL); err == nil && parsed.Host != "" {
		baseURL = strings.TrimRight(parsed.String(), "/")
	}
	cwd := firstNonEmptyBundledService(getenvTrimmed("TASTECODE_AUDIO_INFERENCE_CWD"), filepath.Join(workspaceRoot, "go", "internal", "inference"))
	maxUploadMB := 64
	if raw := getenvTrimmed("TASTECODE_AUDIO_MAX_UPLOAD_MB"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			maxUploadMB = parsed
		}
	}
	cfg := audioInferenceConfig{
		Enabled:     parseAudioBoolEnv("TASTECODE_AUDIO_INFERENCE_ENABLED", true),
		AutoStart:   parseAudioBoolEnv("TASTECODE_AUDIO_INFERENCE_AUTOSTART", true),
		Host:        host,
		Port:        port,
		BaseURL:     baseURL,
		CWD:         filepath.Clean(cwd),
		STTModel:    firstNonEmptyBundledService(getenvTrimmed("TASTECODE_AUDIO_STT_MODEL"), defaultAudioSTTModel),
		TTSModel:    firstNonEmptyBundledService(getenvTrimmed("TASTECODE_AUDIO_TTS_MODEL"), defaultAudioTTSModel),
		TTSVoice:    firstNonEmptyBundledService(getenvTrimmed("TASTECODE_AUDIO_TTS_VOICE"), defaultAudioTTSVoice),
		MaxUploadMB: maxUploadMB,
	}
	if raw := getenvTrimmed("TASTECODE_AUDIO_INFERENCE_COMMAND"); raw != "" {
		cfg.Command = parseAudioInferenceCommand(raw)
	} else {
		cfg.Command = []string{"uv", "run", "vllm-mlx", "serve", defaultAudioServerModel, "--host", host, "--port", port, "--lazy-load-model", "--max-audio-upload-mb", strconv.Itoa(maxUploadMB)}
	}
	return cfg
}

func parseAudioBoolEnv(name string, fallback bool) bool {
	raw := strings.ToLower(getenvTrimmed(name))
	if raw == "" {
		return fallback
	}
	switch raw {
	case "1", "true", "yes", "on", "enabled":
		return true
	case "0", "false", "no", "off", "disabled":
		return false
	default:
		return fallback
	}
}

func getenvTrimmed(name string) string {
	return strings.TrimSpace(getenvAudio(name))
}

var getenvAudio = func(name string) string { return strings.TrimSpace(getenvDefault(name)) }

func getenvDefault(name string) string {
	return strings.TrimSpace(strings.TrimSpace(sysGetenv(name)))
}

var sysGetenv = func(name string) string { return "" }

func parseAudioInferenceCommand(raw string) []string {
	var out []string
	var current strings.Builder
	var quote rune
	escaped := false
	for _, r := range raw {
		switch {
		case escaped:
			current.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ' ' || r == '\t' || r == '\n':
			if current.Len() > 0 {
				out = append(out, current.String())
				current.Reset()
			}
		default:
			current.WriteRune(r)
		}
	}
	if escaped {
		current.WriteRune('\\')
	}
	if current.Len() > 0 {
		out = append(out, current.String())
	}
	return out
}
```

Immediately fix `sysGetenv` to use `os.Getenv` by adding `os` import and replacing the test helper indirection:

```go
import (
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var sysGetenv = os.Getenv
```

- [ ] **Step 4: Run gofmt and tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && gofmt -w internal/webui/audio_inference_config.go internal/webui/audio_inference_config_test.go && go test ./internal/webui -run 'TestAudioInferenceConfig|TestParseAudioCommand' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit config work**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui/audio_inference_config.go go/internal/webui/audio_inference_config_test.go && git commit -m "feat: resolve audio inference config"
```

---

### Task 2: Manager status, health probing, and dependency guidance

**Files:**
- Create/modify: `go/internal/webui/audio_inference_manager.go`
- Test: `go/internal/webui/audio_inference_manager_test.go`

- [ ] **Step 1: Write failing manager status tests**

Create `go/internal/webui/audio_inference_manager_test.go`:

```go
package webui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAudioInferenceStatusDisabled(t *testing.T) {
	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: false, BaseURL: "http://127.0.0.1:8766"})
	status := m.Status(context.Background())
	if status.State != "disabled" {
		t.Fatalf("State = %q, want disabled", status.State)
	}
	if status.Dependency.Detail == "" || !strings.Contains(status.Dependency.Detail, "disabled") {
		t.Fatalf("Dependency detail = %q", status.Dependency.Detail)
	}
}

func TestAudioInferenceStatusHealthyExternal(t *testing.T) {
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "healthy"})
	}))
	defer sidecar.Close()

	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, BaseURL: sidecar.URL, CWD: t.TempDir(), Command: []string{"uv"}})
	status := m.Status(context.Background())

	if status.State != "running" {
		t.Fatalf("State = %q, want running", status.State)
	}
	if status.Ownership != "external" {
		t.Fatalf("Ownership = %q, want external", status.Ownership)
	}
	if !status.Health.OK {
		t.Fatalf("Health.OK = false")
	}
}

func TestAudioInferenceStatusMissingCWD(t *testing.T) {
	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, BaseURL: "http://127.0.0.1:1", CWD: "/definitely/missing/tastecode/inference", Command: []string{"uv"}})
	status := m.Status(context.Background())
	if status.State != "setup_required" {
		t.Fatalf("State = %q, want setup_required", status.State)
	}
	if len(status.Dependency.Missing) == 0 || status.Dependency.Missing[0] != "cwd" {
		t.Fatalf("Missing = %#v", status.Dependency.Missing)
	}
	if !status.Dependency.Retryable {
		t.Fatalf("Retryable = false, want true")
	}
}

func TestAudioInferenceRecentLogsBounded(t *testing.T) {
	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, BaseURL: "http://127.0.0.1:1"})
	for i := 0; i < 200; i++ {
		m.appendLogForTest(strings.Repeat("x", 100))
	}
	status := m.Status(context.Background())
	if len(strings.Join(status.Logs, "")) > 16*1024 {
		t.Fatalf("logs not bounded: %d", len(strings.Join(status.Logs, "")))
	}
}

func TestAudioInferenceHealthTimeout(t *testing.T) {
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer sidecar.Close()

	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, BaseURL: sidecar.URL, CWD: t.TempDir(), Command: []string{"uv"}})
	m.healthTimeout = 10 * time.Millisecond
	status := m.Status(context.Background())
	if status.Health.OK {
		t.Fatalf("Health.OK = true, want false")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestAudioInference(Status|RecentLogs|Health)' -count=1
```

Expected: FAIL with undefined `NewAudioInferenceManager` and status types.

- [ ] **Step 3: Implement status types, health probe, dependency detection, and bounded logs**

Create `go/internal/webui/audio_inference_manager.go`:

```go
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
```

- [ ] **Step 4: Run gofmt and status tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && gofmt -w internal/webui/audio_inference_manager.go internal/webui/audio_inference_manager_test.go && go test ./internal/webui -run 'TestAudioInference(Status|RecentLogs|Health)' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit manager status work**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui/audio_inference_manager.go go/internal/webui/audio_inference_manager_test.go && git commit -m "feat: report audio inference status"
```

---

### Task 3: Manager process start/stop lifecycle

**Files:**
- Modify: `go/internal/webui/audio_inference_manager.go`
- Modify: `go/internal/webui/audio_inference_manager_test.go`

- [ ] **Step 1: Add failing lifecycle tests with a fake Go helper process**

Append to `go/internal/webui/audio_inference_manager_test.go`:

```go
func TestAudioInferenceStartReusesHealthyExternal(t *testing.T) {
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
	}))
	defer sidecar.Close()

	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, AutoStart: true, BaseURL: sidecar.URL, CWD: t.TempDir(), Command: []string{"definitely-not-run"}})
	status := m.Start(context.Background())
	if status.State != "running" || status.Ownership != "external" {
		t.Fatalf("status = %+v", status)
	}
	stopped := m.Stop(context.Background())
	if stopped.State != "running" || stopped.Ownership != "external" {
		t.Fatalf("external stop changed service: %+v", stopped)
	}
}

func TestAudioInferenceStartTimeoutIncludesLogs(t *testing.T) {
	cmd := []string{"go", "test", "./internal/webui", "-run", "TestAudioInferenceHelperProcess", "--", "helper-sleep"}
	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, AutoStart: true, BaseURL: "http://127.0.0.1:1", CWD: "/Users/dev/autobytaste/taste-code/go", Command: cmd})
	m.startTimeout = 150 * time.Millisecond
	status := m.Start(context.Background())
	if status.State != "unhealthy" && status.State != "exited" {
		t.Fatalf("State = %q, want unhealthy or exited; status=%+v", status.State, status)
	}
	if !strings.Contains(strings.Join(status.Logs, "\n"), "helper ready") {
		t.Fatalf("logs = %#v, want helper output", status.Logs)
	}
	_ = m.Stop(context.Background())
}

func TestAudioInferenceStopOwnedProcess(t *testing.T) {
	cmd := []string{"go", "test", "./internal/webui", "-run", "TestAudioInferenceHelperProcess", "--", "helper-sleep"}
	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, AutoStart: true, BaseURL: "http://127.0.0.1:1", CWD: "/Users/dev/autobytaste/taste-code/go", Command: cmd})
	m.startTimeout = 100 * time.Millisecond
	_ = m.Start(context.Background())
	status := m.Stop(context.Background())
	if status.Ownership == "tastecode" || status.PID != 0 {
		t.Fatalf("owned process still tracked after stop: %+v", status)
	}
}

func TestAudioInferenceHelperProcess(t *testing.T) {
	if len(os.Args) < 2 || os.Args[len(os.Args)-1] != "helper-sleep" {
		return
	}
	fmt.Println("helper ready")
	time.Sleep(30 * time.Second)
	os.Exit(0)
}
```

Add imports to the test file:

```go
import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)
```

- [ ] **Step 2: Run lifecycle tests to verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestAudioInference(Start|Stop)' -count=1
```

Expected: FAIL because `Start` and `Stop` are undefined.

- [ ] **Step 3: Implement Start, Stop, stdout/stderr capture, and wait logic**

Append/update in `go/internal/webui/audio_inference_manager.go`:

```go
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
```

- [ ] **Step 4: Run gofmt and lifecycle tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && gofmt -w internal/webui/audio_inference_manager.go internal/webui/audio_inference_manager_test.go && go test ./internal/webui -run 'TestAudioInference(Start|Stop)' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit lifecycle work**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui/audio_inference_manager.go go/internal/webui/audio_inference_manager_test.go && git commit -m "feat: manage audio inference lifecycle"
```

---

### Task 4: Wire manager into server and expose status/start/stop APIs

**Files:**
- Modify: `go/internal/webui/server.go`
- Modify: `go/internal/webui/routes.go`
- Create: `go/internal/webui/audio_inference_handlers.go`
- Create: `go/internal/webui/audio_inference_handlers_test.go`

- [ ] **Step 1: Write failing route tests**

Create `go/internal/webui/audio_inference_handlers_test.go`:

```go
package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAudioInferenceStatusRoute(t *testing.T) {
	s := &Server{audioInference: NewAudioInferenceManager(audioInferenceConfig{Enabled: false, BaseURL: "http://127.0.0.1:8766"})}
	req := httptest.NewRequest(http.MethodGet, "/api/inference/audio/status", nil)
	rr := httptest.NewRecorder()
	s.routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rr.Code, rr.Body.String())
	}
	var decoded audioInferenceStatus
	if err := json.Unmarshal(rr.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.State != "disabled" {
		t.Fatalf("State = %q", decoded.State)
	}
}

func TestAudioInferenceStartRequiresPost(t *testing.T) {
	s := &Server{audioInference: NewAudioInferenceManager(audioInferenceConfig{Enabled: true, BaseURL: "http://127.0.0.1:8766"})}
	req := httptest.NewRequest(http.MethodGet, "/api/inference/audio/start", nil)
	rr := httptest.NewRecorder()
	s.routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rr.Code)
	}
}

func TestAudioInferenceStopRequiresPost(t *testing.T) {
	s := &Server{audioInference: NewAudioInferenceManager(audioInferenceConfig{Enabled: true, BaseURL: "http://127.0.0.1:8766"})}
	req := httptest.NewRequest(http.MethodGet, "/api/inference/audio/stop", nil)
	rr := httptest.NewRecorder()
	s.routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rr.Code)
	}
}
```

- [ ] **Step 2: Run route tests to verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestAudioInference(StatusRoute|StartRequiresPost|StopRequiresPost)' -count=1
```

Expected: FAIL because `Server.audioInference` or handlers/routes do not exist.

- [ ] **Step 3: Add server field and initialization**

Modify `go/internal/webui/server.go` in `newServer` to include:

```go
	server := &Server{
		cfg:              cfg,
		...
		audioInference:   NewAudioInferenceManager(resolveAudioInferenceConfig(cfg.CWD)),
	}
```

Add to `type Server struct`:

```go
	audioInference *AudioInferenceManager
```

- [ ] **Step 4: Add handlers**

Create `go/internal/webui/audio_inference_handlers.go`:

```go
package webui

import "net/http"

func (s *Server) audioInferenceManager() *AudioInferenceManager {
	if s.audioInference == nil {
		s.audioInference = NewAudioInferenceManager(resolveAudioInferenceConfig(s.cfg.CWD))
	}
	return s.audioInference
}

func (s *Server) handleAudioInferenceStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, s.audioInferenceManager().Status(r.Context()))
}

func (s *Server) handleAudioInferenceStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	writeJSON(w, http.StatusOK, s.audioInferenceManager().Start(r.Context()))
}

func (s *Server) handleAudioInferenceStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	writeJSON(w, http.StatusOK, s.audioInferenceManager().Stop(r.Context()))
}
```

- [ ] **Step 5: Register routes**

Modify `go/internal/webui/routes.go` in `registerRuntimeRoutes` near `/api/voice/transcribe`:

```go
	mux.HandleFunc("/api/inference/audio/status", s.handleAudioInferenceStatus)
	mux.HandleFunc("/api/inference/audio/start", s.handleAudioInferenceStart)
	mux.HandleFunc("/api/inference/audio/stop", s.handleAudioInferenceStop)
```

- [ ] **Step 6: Run gofmt and route tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && gofmt -w internal/webui/server.go internal/webui/routes.go internal/webui/audio_inference_handlers.go internal/webui/audio_inference_handlers_test.go && go test ./internal/webui -run 'TestAudioInference(StatusRoute|StartRequiresPost|StopRequiresPost)' -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit API lifecycle handlers**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui/server.go go/internal/webui/routes.go go/internal/webui/audio_inference_handlers.go go/internal/webui/audio_inference_handlers_test.go && git commit -m "feat: expose audio inference lifecycle api"
```

---

### Task 5: Preserve STT route while using manager readiness and model forwarding

**Files:**
- Modify: `go/internal/webui/voice_handlers.go`
- Modify: `go/internal/webui/voice_handlers_test.go`

- [ ] **Step 1: Update failing STT proxy tests**

Modify `TestHandleVoiceTranscribeProxiesToWhisperService` in `go/internal/webui/voice_handlers_test.go` to capture `model`:

```go
	var gotModel string
```

Inside the fake sidecar after `gotLanguage = r.FormValue("language")`, add:

```go
		gotModel = r.FormValue("model")
```

After the existing language assertion, add:

```go
	if gotModel != defaultAudioSTTModel {
		t.Fatalf("model = %q, want %q", gotModel, defaultAudioSTTModel)
	}
```

Append a new test:

```go
func TestHandleVoiceTranscribeOmitsAutoLanguage(t *testing.T) {
	var gotLanguage string
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("ParseMultipartForm: %v", err)
		}
		gotLanguage = r.FormValue("language")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"text": "hello"})
	}))
	defer sidecar.Close()
	t.Setenv("TASTECODE_AUDIO_INFERENCE_URL", sidecar.URL)
	t.Setenv("TASTECODE_AUDIO_INFERENCE_AUTOSTART", "false")

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "speech.webm")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("fake audio"))
	_ = writer.WriteField("language", "auto")
	_ = writer.Close()

	s := &Server{audioInference: NewAudioInferenceManager(resolveAudioInferenceConfig("/Users/dev/autobytaste/taste-code"))}
	req := httptest.NewRequest(http.MethodPost, "/api/voice/transcribe", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rr := httptest.NewRecorder()
	s.handleVoiceTranscribe(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rr.Code, rr.Body.String())
	}
	if gotLanguage != "" {
		t.Fatalf("language = %q, want omitted", gotLanguage)
	}
}
```

- [ ] **Step 2: Run STT tests to verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestHandleVoiceTranscribe(Proxies|Omits)' -count=1
```

Expected: FAIL because the handler does not forward `model` and still sends `language=auto`.

- [ ] **Step 3: Update `handleVoiceTranscribe` to use manager readiness and forward model**

Modify `go/internal/webui/voice_handlers.go`:

1. Remove the direct base URL env lookup block:

```go
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("TASTECODE_WHISPER_MLX_URL")), "/")
	if baseURL == "" {
		baseURL = defaultWhisperMLXURL
	}
```

2. After language normalization, write only non-auto language and always write model:

```go
	language := strings.TrimSpace(r.FormValue("language"))
	if language == "" {
		language = "auto"
	}
	cfg := s.audioInferenceManager().Config()
	_ = writer.WriteField("model", cfg.STTModel)
	if !strings.EqualFold(language, "auto") {
		_ = writer.WriteField("language", language)
	}
```

3. Before creating upstream request, resolve ready base URL:

```go
	baseURL, status, readyErr := s.audioInferenceManager().ReadyBaseURL(r.Context())
	if readyErr != nil {
		writeAPIError(w, http.StatusBadGateway, APIError{
			Code:       "voice_service_unavailable",
			Message:    "MLX audio inference service is unavailable.",
			Detail:     status.LastError,
			Retryable:  true,
			Suggestion: "Check /api/inference/audio/status or start the managed audio inference service.",
		})
		return
	}
```

Keep upstream URL as:

```go
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, baseURL+"/v1/audio/transcriptions", &body)
```

4. Remove unused `os` import from `voice_handlers.go` if no longer needed elsewhere in that file.

- [ ] **Step 4: Run gofmt and STT tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && gofmt -w internal/webui/voice_handlers.go internal/webui/voice_handlers_test.go && go test ./internal/webui -run 'TestHandleVoiceTranscribe' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit STT integration**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui/voice_handlers.go go/internal/webui/voice_handlers_test.go && git commit -m "feat: route voice transcription through audio manager"
```

---

### Task 6: Add basic TTS proxy endpoint

**Files:**
- Modify: `go/internal/webui/audio_inference_handlers.go`
- Modify: `go/internal/webui/audio_inference_handlers_test.go`
- Modify: `go/internal/webui/routes.go`

- [ ] **Step 1: Write failing TTS endpoint tests**

Append to `go/internal/webui/audio_inference_handlers_test.go`:

```go
func TestAudioInferenceSpeechProxiesToUpstream(t *testing.T) {
	var got map[string]any
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/speech" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode upstream body: %v", err)
		}
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write([]byte("fake wav bytes"))
	}))
	defer sidecar.Close()

	s := &Server{audioInference: NewAudioInferenceManager(audioInferenceConfig{Enabled: true, AutoStart: false, BaseURL: sidecar.URL, CWD: t.TempDir(), Command: []string{"go"}, TTSModel: defaultAudioTTSModel, TTSVoice: defaultAudioTTSVoice})}
	req := httptest.NewRequest(http.MethodPost, "/api/inference/audio/speech", strings.NewReader(`{"input":"Hello from TasteCode","speed":1.25}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rr.Code, rr.Body.String())
	}
	if rr.Header().Get("Content-Type") != "audio/wav" {
		t.Fatalf("content-type = %q", rr.Header().Get("Content-Type"))
	}
	if rr.Body.String() != "fake wav bytes" {
		t.Fatalf("body = %q", rr.Body.String())
	}
	if got["model"] != defaultAudioTTSModel || got["voice"] != defaultAudioTTSVoice || got["input"] != "Hello from TasteCode" {
		t.Fatalf("upstream body = %#v", got)
	}
}

func TestAudioInferenceSpeechRejectsEmptyInput(t *testing.T) {
	s := &Server{audioInference: NewAudioInferenceManager(audioInferenceConfig{Enabled: true, AutoStart: false, BaseURL: "http://127.0.0.1:1"})}
	req := httptest.NewRequest(http.MethodPost, "/api/inference/audio/speech", strings.NewReader(`{"input":"   "}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rr.Code, rr.Body.String())
	}
}

func TestAudioInferenceSpeechRejectsTooLargeInput(t *testing.T) {
	s := &Server{audioInference: NewAudioInferenceManager(audioInferenceConfig{Enabled: true, AutoStart: false, BaseURL: "http://127.0.0.1:1"})}
	req := httptest.NewRequest(http.MethodPost, "/api/inference/audio/speech", strings.NewReader(`{"input":"`+strings.Repeat("x", 5000)+`"}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rr.Code, rr.Body.String())
	}
}
```

Add imports if needed:

```go
import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)
```

- [ ] **Step 2: Run TTS tests to verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestAudioInferenceSpeech' -count=1
```

Expected: FAIL because speech route/handler is missing.

- [ ] **Step 3: Implement speech handler**

Append to `go/internal/webui/audio_inference_handlers.go`:

```go
import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

type audioInferenceSpeechRequest struct {
	Input          string  `json:"input"`
	Model          string  `json:"model,omitempty"`
	Voice          string  `json:"voice,omitempty"`
	Speed          float64 `json:"speed,omitempty"`
	ResponseFormat string  `json:"response_format,omitempty"`
}

func (s *Server) handleAudioInferenceSpeech(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var input audioInferenceSpeechRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 128*1024)).Decode(&input); err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorFrom(err, "invalid_tts_request", "Speech request must be JSON."))
		return
	}
	input.Input = strings.TrimSpace(input.Input)
	if input.Input == "" {
		writeAPIError(w, http.StatusBadRequest, APIError{Code: "tts_input_required", Message: "Speech input text is required.", Field: "input"})
		return
	}
	if len(input.Input) > 4096 {
		writeAPIError(w, http.StatusBadRequest, APIError{Code: "tts_input_too_large", Message: "Speech input text must be at most 4096 characters.", Field: "input"})
		return
	}
	cfg := s.audioInferenceManager().Config()
	if strings.TrimSpace(input.Model) == "" {
		input.Model = cfg.TTSModel
	}
	if strings.TrimSpace(input.Voice) == "" {
		input.Voice = cfg.TTSVoice
	}
	if input.Speed <= 0 {
		input.Speed = 1.0
	}
	if strings.TrimSpace(input.ResponseFormat) == "" {
		input.ResponseFormat = "wav"
	}
	baseURL, status, readyErr := s.audioInferenceManager().ReadyBaseURL(r.Context())
	if readyErr != nil {
		writeAPIError(w, http.StatusBadGateway, APIError{Code: "audio_service_unavailable", Message: "MLX audio inference service is unavailable.", Detail: status.LastError, Retryable: true, Suggestion: "Check /api/inference/audio/status or start the managed audio inference service."})
		return
	}
	payload, err := json.Marshal(input)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, "tts_proxy_failed", "Failed to encode speech request."))
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, baseURL+"/v1/audio/speech", bytes.NewReader(payload))
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, "tts_proxy_failed", "Failed to create speech request."))
		return
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, APIError{Code: "tts_service_unavailable", Message: "MLX speech service is unavailable.", Detail: err.Error(), Retryable: true})
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxVoiceTranscribeBytes))
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, apiErrorFrom(err, "tts_service_failed", "Failed to read MLX speech response."))
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeAPIError(w, http.StatusBadGateway, APIError{Code: "tts_service_failed", Message: "MLX speech generation failed.", Detail: string(body), Retryable: true})
		return
	}
	contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if contentType == "" {
		contentType = "audio/wav"
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
```

When adding imports, merge them into the single import block in `audio_inference_handlers.go`; do not keep a duplicate `import "net/http"` block.

- [ ] **Step 4: Register speech route**

Modify `go/internal/webui/routes.go` near the other audio inference routes:

```go
	mux.HandleFunc("/api/inference/audio/speech", s.handleAudioInferenceSpeech)
```

- [ ] **Step 5: Run gofmt and TTS tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && gofmt -w internal/webui/audio_inference_handlers.go internal/webui/audio_inference_handlers_test.go internal/webui/routes.go && go test ./internal/webui -run 'TestAudioInferenceSpeech' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit TTS proxy**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui/audio_inference_handlers.go go/internal/webui/audio_inference_handlers_test.go go/internal/webui/routes.go && git commit -m "feat: proxy audio inference speech"
```

---

### Task 7: Error-path hardening and compatibility tests

**Files:**
- Modify: `go/internal/webui/audio_inference_manager_test.go`
- Modify: `go/internal/webui/voice_handlers_test.go`
- Modify: `go/internal/webui/audio_inference_handlers_test.go`
- Modify code files only if tests fail: `audio_inference_manager.go`, `voice_handlers.go`, `audio_inference_handlers.go`

- [ ] **Step 1: Add failing bad-upstream and invalid-response tests**

Append to `go/internal/webui/voice_handlers_test.go`:

```go
func TestHandleVoiceTranscribeInvalidJSON(t *testing.T) {
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer sidecar.Close()
	t.Setenv("TASTECODE_AUDIO_INFERENCE_URL", sidecar.URL)
	t.Setenv("TASTECODE_AUDIO_INFERENCE_AUTOSTART", "false")

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("file", "speech.webm")
	_, _ = part.Write([]byte("fake audio"))
	_ = writer.Close()

	s := &Server{audioInference: NewAudioInferenceManager(resolveAudioInferenceConfig("/Users/dev/autobytaste/taste-code"))}
	req := httptest.NewRequest(http.MethodPost, "/api/voice/transcribe", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rr := httptest.NewRecorder()
	s.handleVoiceTranscribe(rr, req)
	if rr.Code != http.StatusBadGateway || !strings.Contains(rr.Body.String(), "voice_service_invalid_response") {
		t.Fatalf("status/body = %d/%s", rr.Code, rr.Body.String())
	}
}
```

Append to `go/internal/webui/audio_inference_handlers_test.go`:

```go
func TestAudioInferenceSpeechUpstreamFailure(t *testing.T) {
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusServiceUnavailable)
	}))
	defer sidecar.Close()
	s := &Server{audioInference: NewAudioInferenceManager(audioInferenceConfig{Enabled: true, AutoStart: false, BaseURL: sidecar.URL, CWD: t.TempDir(), Command: []string{"go"}, TTSModel: defaultAudioTTSModel, TTSVoice: defaultAudioTTSVoice})}
	req := httptest.NewRequest(http.MethodPost, "/api/inference/audio/speech", strings.NewReader(`{"input":"hello"}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusBadGateway || !strings.Contains(rr.Body.String(), "tts_service_failed") {
		t.Fatalf("status/body = %d/%s", rr.Code, rr.Body.String())
	}
}
```

- [ ] **Step 2: Run focused error-path tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestHandleVoiceTranscribeInvalidJSON|TestAudioInferenceSpeechUpstreamFailure' -count=1
```

Expected: PASS if earlier implementation already matches the expected errors. If it fails, adjust only the error code/status/body handling to satisfy these tests.

- [ ] **Step 3: Add missing executable guidance test**

Append to `go/internal/webui/audio_inference_manager_test.go`:

```go
func TestAudioInferenceStatusMissingExecutableGuidance(t *testing.T) {
	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, BaseURL: "http://127.0.0.1:1", CWD: t.TempDir(), Command: []string{"definitely-missing-tastecode-audio-bin"}})
	status := m.Status(context.Background())
	if status.State != "setup_required" {
		t.Fatalf("State = %q", status.State)
	}
	if len(status.Dependency.Missing) == 0 || status.Dependency.Missing[0] != "definitely-missing-tastecode-audio-bin" {
		t.Fatalf("Missing = %#v", status.Dependency.Missing)
	}
	if len(status.Dependency.Commands) == 0 || !strings.Contains(status.Dependency.Commands[0], "uv sync") {
		t.Fatalf("Commands = %#v", status.Dependency.Commands)
	}
}
```

- [ ] **Step 4: Run missing executable test**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestAudioInferenceStatusMissingExecutableGuidance' -count=1
```

Expected: PASS. If it fails because commands are empty, keep `uv sync --extra audio` guidance in the dependency status even when the executable is missing.

- [ ] **Step 5: Run full webui tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit hardening tests/fixes**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui && git commit -m "test: cover audio inference error paths"
```

---

### Task 8: Final verification, manual notes, and full Go test sweep

**Files:**
- Modify: `docs/AutoByTaste/specs/2026-06-12-managed-vllm-mlx-audio-design.md` only if implementation discoveries require a small correction.
- No code changes expected unless verification catches a bug.

- [ ] **Step 1: Run package tests for touched areas**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui ./internal/config ./internal/runtime -count=1
```

Expected: PASS.

- [ ] **Step 2: Run all Go tests if time allows**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./... -count=1
```

Expected: PASS, or only known unrelated failures documented with exact package/test names and error snippets.

- [ ] **Step 3: Build the Go CLI/runtime package if used by local development**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/tastecodeapp -count=1
```

Expected: PASS.

- [ ] **Step 4: Manual Apple Silicon smoke test**

Run TasteCode web runtime normally, then in another shell run:

```bash
curl -s http://127.0.0.1:8765/api/inference/audio/status | python3 -m json.tool
curl -s -X POST http://127.0.0.1:8765/api/inference/audio/start | python3 -m json.tool
curl -s http://127.0.0.1:8765/api/inference/audio/status | python3 -m json.tool
curl -s -X POST http://127.0.0.1:8765/api/inference/audio/stop | python3 -m json.tool
```

Expected:

- status returns JSON with `config.baseUrl`, `dependency`, `health`, and `state`;
- start either reaches `state: running` or returns setup guidance with no crash;
- stop does not kill an externally running service.

- [ ] **Step 5: Manual STT/TTS smoke test if models are available**

```bash
curl -s -X POST http://127.0.0.1:8765/api/voice/transcribe \
  -F file=@/path/to/short.wav \
  -F language=auto | python3 -m json.tool

curl -i -X POST http://127.0.0.1:8765/api/inference/audio/speech \
  -H 'Content-Type: application/json' \
  -d '{"input":"Hello from TasteCode"}' \
  --output /tmp/tastecode-tts.wav
```

Expected:

- STT returns existing `voiceTranscribeResponse` shape with `ok: true` and `text` when model inference succeeds;
- TTS returns `200` and audio bytes with `Content-Type: audio/wav`.

- [ ] **Step 6: Check git status for intended files only**

```bash
cd /Users/dev/autobytaste/taste-code && git status --short
```

Expected: only intentional changes remain. Existing unrelated changes on the branch, such as `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`, should remain unstaged.

- [ ] **Step 7: Final commit if verification required fixes**

If the verification fixes manager code only:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui/audio_inference_config.go go/internal/webui/audio_inference_manager.go go/internal/webui/audio_inference_handlers.go go/internal/webui/server.go go/internal/webui/routes.go go/internal/webui/voice_handlers.go go/internal/webui/audio_inference_config_test.go go/internal/webui/audio_inference_manager_test.go go/internal/webui/audio_inference_handlers_test.go go/internal/webui/voice_handlers_test.go && git commit -m "fix: verify audio inference integration"
```

If verification fixes documentation only:

```bash
cd /Users/dev/autobytaste/taste-code && git add docs/AutoByTaste/specs/2026-06-12-managed-vllm-mlx-audio-design.md docs/AutoByTaste/plans/2026-06-12-managed-vllm-mlx-audio.md && git commit -m "docs: clarify audio inference verification"
```

If verification touches both code and docs, use both `git add` commands before a single commit with message `fix: verify audio inference integration`.

If Task 8 produced no changes, do not create an empty commit.

---

## Self-review checklist

Spec coverage:

- Managed local vLLM-MLX lifecycle: Tasks 2, 3, 4.
- Default vendored inference cwd and env overrides: Task 1.
- Status/start/stop APIs: Task 4.
- Auto-start on STT/TTS request: Tasks 2, 5, 6 via `ReadyBaseURL`.
- Preserve `/api/voice/transcribe`: Task 5 plus existing tests.
- Default STT model Whisper Large v3 Turbo: Task 1 and Task 5.
- Basic TTS proxy Kokoro/`af_heart`: Task 6.
- Dependency/setup guidance without CI MLX requirement: Tasks 2 and 7.
- Safety: bind default `127.0.0.1`, do not kill external services, bound logs: Tasks 1, 2, 3.
- Testing without model downloads: all Go tests use fake HTTP servers and helper processes.

Type consistency:

- Manager type is `AudioInferenceManager`.
- Config type is `audioInferenceConfig`.
- Status type is `audioInferenceStatus`.
- Ready method is `ReadyBaseURL(context.Context) (string, audioInferenceStatus, error)`.
- Routes are exactly:
  - `GET /api/inference/audio/status`
  - `POST /api/inference/audio/start`
  - `POST /api/inference/audio/stop`
  - `POST /api/inference/audio/speech`

Implementation caution:

- The sample code in Task 1 intentionally makes `getenvAudio` testable, but the final file must import `os` and set `var sysGetenv = os.Getenv` before tests pass.
- `audio_inference_handlers.go` must have one consolidated import block.
- `Stop` must tolerate an external healthy service and leave it running.
- The existing branch has unrelated unstaged changes; stage only files listed in each task.
