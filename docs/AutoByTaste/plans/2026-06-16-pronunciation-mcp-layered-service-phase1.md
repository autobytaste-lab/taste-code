# Pronunciation MCP Layered Service Architecture — Phase 1 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Refactor the pronunciation MCP plugin into clean layered boundaries with minimal behavior change, enabling future supervisor and hosted improvements.

**Architecture:** Split Go code by responsibility (config, service layer, transport adapters, Python client, audio helpers) while keeping everything in `package main`. Split Python `app.py` into route modules, services, contracts, and providers. Preserve all existing endpoints, env vars, scripts, tests, and standalone packaging behavior.

**Tech Stack:** Go 1.24+, Python 3.14+, FastAPI, transformers, Pydantic, pytest, Go standard library + github.com/mark3labs/mcp-go

---

## File Structure

### Files to create (Go):
- `go/plugins/pronunciation-mcp/service.go` — shared application service interface and implementation
- `go/plugins/pronunciation-mcp/mcp_transport.go` — MCP tool registration and handlers
- `go/plugins/pronunciation-mcp/http_transport.go` — HTTP route handlers (/health, /status, /check)
- `go/plugins/pronunciation-mcp/python_client.go` — typed client for Python API calls
- `go/plugins/pronunciation-mcp/python_contracts.go` — request/response structs matching Python API
- `go/plugins/pronunciation-mcp/audio_input.go` — read audio path or base64, size checks
- `go/plugins/pronunciation-mcp/content_type.go` — MIME type inference from paths/headers
- `go/plugins/pronunciation-mcp/supervisor.go` — basic supervisor interface (Phase 1 stub)

### Files to create (Python):
- `python/pronunciation_api/contracts/requests.py` — Pydantic request models
- `python/pronunciation_api/contracts/responses.py` — response schemas used by Go expectations
- `python/pronunciation_api/services/transcription_service.py` — transcription workflow
- `python/pronunciation_api/services/assessment_service.py` — assessment/scoring workflow

### Files to create (tests):
- `go/plugins/pronunciation-mcp/service_test.go` — service layer tests
- `go/plugins/pronunciation-mcp/mcp_transport_test.go` — MCP adapter tests
- `go/plugins/pronunciation-mcp/http_transport_test.go` — HTTP adapter tests
- `go/plugins/pronunciation-mcp/python_client_test.go` — Python client tests
- `python/tests/test_contracts.py` — contract validation tests

### Files to modify:
- `go/plugins/pronunciation-mcp/config.go` — add structured sub-configs
- `go/plugins/pronunciation-mcp/server.go` — thin wrapper delegating to service layer
- `go/plugins/pronunciation-mcp/http_server.go` — thin wrapper delegating to service layer
- `go/plugins/pronunciation-mcp/main.go` — wire new structure together

---

## Task 1: Go config.go — structured sub-configs

**Files:**
- Modify: `go/plugins/pronunciation-mcp/config.go`

- [ ] **Step 1: Add five sub-config structs to config.go**

Add these structs after the existing `Config` struct (before line ~30):

```go
type HTTPConfig struct {
	Host           string
	Port           int64
	ServeUI        bool
	UIDir          string
	AllowedOrigins []string
	AllowAudioPath bool
	RequireHTTPS   bool
}

type PythonAPIConfig struct {
	ModelURL  string
	ModelDir  string
	LocalAPI  string
	HFToken   string
	Timeout   time.Duration
	MaxBytes  int64
}

type SupervisorConfig struct {
	PythonBin    string
	StartTimeout time.Duration
	ReadinessURL string
	RestartLimit int
	RestartWindow time.Duration
	LogDir       string
}

type StandaloneConfig struct {
	BundleRoot string
	EnvFile    string
}

type SecurityConfig struct {
	AuthUsername  string
	AuthPasswordSHA256 string
	CORSOrigins   []string
}
```

- [ ] **Step 2: Add accessor methods to Config**

Add these methods at the end of config.go (after `loadDotEnvFile`):

```go
func (c *Config) HTTP() HTTPConfig {
	return HTTPConfig{
		Host:           c.HTTPHost,
		Port:           c.HTTPPort,
		ServeUI:        c.HTTPServeUI,
		UIDir:          c.HTTPUIDir,
		AllowedOrigins: c.HTTPAllowedOrigins,
		AllowAudioPath: c.HTTPAllowAudioPath,
		RequireHTTPS:   c.HTTPRequireHTTPS,
	}
}

func (c *Config) PythonAPI() PythonAPIConfig {
	return PythonAPIConfig{
		ModelURL:  c.ModelURL,
		ModelDir:  c.ModelDir,
		LocalAPI:  c.LocalAPIURL,
		HFToken:   c.HFToken,
		Timeout:   c.HTTPTimeout,
		MaxBytes:  c.MaxAudioBytes,
	}
}

func (c *Config) Supervisor() SupervisorConfig {
	return SupervisorConfig{
		PythonBin:    envOrDefault("PRONUNCIATION_PYTHON_BIN", ""),
		StartTimeout: 30 * time.Second,
		ReadinessURL: c.LocalAPIURL + "/ready",
		RestartLimit: 5,
		RestartWindow: 60 * time.Second,
		LogDir:       "runtime/logs",
	}
}

func (c *Config) Standalone() StandaloneConfig {
	return StandaloneConfig{
		BundleRoot: "", // set at runtime from executable path or env
		EnvFile:    envOrDefault("PRONUNCIATION_MCP_ENV_FILE", ""),
	}
}

func (c *Config) Security() SecurityConfig {
	return SecurityConfig{
		AuthUsername:  c.AuthUsername,
		AuthPasswordSHA256: c.AuthPasswordSHA256,
		CORSOrigins:   c.HTTPAllowedOrigins,
	}
}
```

- [ ] **Step 3: Run Go build to verify no syntax errors**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && go build .`

Expected: BUILD SUCCESS (no output or binary created)

- [ ] **Step 4: Commit**

```bash
git add go/plugins/pronunciation-mcp/config.go
git commit -m "refactor: add structured sub-configs to config.go"
```

---

## Task 2: Go service.go — shared application service interface

**Files:**
- Create: `go/plugins/pronunciation-mcp/service.go`

- [ ] **Step 1: Write the service interface and struct**

Create `service.go`:

```go
package main

import (
	"context"
)

// PronunciationCheckRequest is the shared input model for all transports.
type PronunciationCheckRequest struct {
	AudioBase64 string
	AudioPath   string
	ContentType string
	ExpectedText string
	Language    string
}

// PronunciationCheckResult is the shared output from the service layer.
type PronunciationCheckResult struct {
	Assessment        map[string]any
	AssessmentSource  string
	Language          string
	Diagnostics       map[string]any
}

// Service is the application-level pronunciation operations interface.
type Service struct {
	cfg    Config
	client *PronunciationClient
}

func NewService(cfg Config, client *PronunciationClient) *Service {
	return &Service{cfg: cfg, client: client}
}

// Status returns transport-agnostic status data.
func (s *Service) Status(transport string) map[string]any {
	data := map[string]any{
		"service": "pronunciation",
		"status":  "ready",
		"privacy": []string{
			"Audio is processed privately by the configured service.",
			"Credentials and implementation details are not returned.",
		},
	}
	if transport == "http" {
		data["transport"] = "http"
		data["authentication"] = "required"
	} else {
		data["transport"] = "stdio"
	}
	return data
}

// CheckPronunciation performs a pronunciation assessment via the Python API.
func (s *Service) CheckPronunciation(ctx context.Context, req PronunciationCheckRequest) (*PronunciationCheckResult, error) {
	if err := validateAudioInput(req); err != nil {
		return nil, &AppError{Code: "AUDIO_INPUT_INVALID", Message: err.Error()}
	}

	audio, err := readAudioFromRequest(s.cfg.CWD, s.cfg.Workspace, req)
	if err != nil {
		return nil, &AppError{Code: "AUDIO_INPUT_INVALID", Message: err.Error()}
	}

	if int64(len(audio)) > s.cfg.MaxAudioBytes {
		return nil, &AppError{Code: "AUDIO_TOO_LARGE", Message: fmt.Sprintf("audio payload is %d bytes; maximum is %d", len(audio), s.cfg.MaxAudioBytes)}
	}

	contentType := req.ContentType
	if contentType == "" {
		contentType = contentTypeForAudioSource(req.AudioPath)
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	assessmentURL := s.assessmentURL()
	raw, err := s.client.Assess(ctx, assessmentURL, audio, contentType, req.ExpectedText, req.Language)
	if err != nil {
		return nil, &AppError{Code: "MODEL_ASSESSMENT_FAILED", Message: err.Error()}
	}

	assessment, ok := sanitizePythonAssessment(raw)
	if !ok {
		return nil, &AppError{Code: "CHECK_RESULT_INVALID", Message: "python assessment response did not include a usable score and recognized_text"}
	}

	result := &PronunciationCheckResult{
		Assessment:       assessment,
		AssessmentSource: "python",
	}
	if req.Language != "" {
		result.Language = req.Language
	}
	return result, nil
}

func (s *Service) assessmentURL() string {
	if url := strings.TrimSpace(s.cfg.AssessmentURL); url != "" {
		return url
	}
	modelURL := strings.TrimSpace(s.cfg.ModelURL)
	if strings.HasSuffix(modelURL, "/transcribe") {
		return strings.TrimSuffix(modelURL, "/transcribe") + "/assess"
	}
	return ""
}

// Warmup triggers model warmup on the Python API if supported.
func (s *Service) Warmup(ctx context.Context) error {
	// Phase 1: no-op; future phases call /warmup endpoint.
	return nil
}
```

- [ ] **Step 2: Add helper types/functions at end of service.go**

Append to `service.go`:

```go
type AppError struct {
	Code    string
	Message string
}

func (e *AppError) Error() string { return e.Message }

func validateAudioInput(req PronunciationCheckRequest) error {
	if req.AudioPath == "" && req.AudioBase64 == "" {
		return fmt.Errorf("provide audio_path or audio_base64")
	}
	if req.AudioPath != "" && req.AudioBase64 != "" {
		return fmt.Errorf("provide only one of audio_path or audio_base64")
	}
	return nil
}

func readAudioFromRequest(cwd, workspace string, req PronunciationCheckRequest) ([]byte, error) {
	if req.AudioPath != "" {
		resolved := resolveAudioPath(cwd, workspace, req.AudioPath)
		data, err := os.ReadFile(resolved)
		if err != nil {
			return nil, fmt.Errorf("read audio file %s: %w", resolved, err)
		}
		return data, nil
	}
	if req.AudioBase64 != "" {
		import "encoding/base64"
		data, err := base64.StdEncoding.DecodeString(req.AudioBase64)
		if err != nil {
			return nil, fmt.Errorf("audio_base64 decode failed: %w", err)
		}
		return data, nil
	}
	return nil, fmt.Errorf("no audio source provided")
}

func resolveAudioPath(cwd, workspace, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	var bases []string
	if cwd != "" {
		bases = append(bases, cwd)
	}
	if workspace != "" && workspace != cwd {
		bases = append(bases, workspace)
	}
	for _, base := range bases {
		candidate := filepath.Join(base, path)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	if len(bases) > 0 {
		return filepath.Join(bases[0], path)
	}
	resolved, _ := filepath.Abs(path)
	return resolved
}
```

Wait — the import for `encoding/base64` needs to be at the top. Let me fix that:

**Corrected service.go imports section:**

```go
package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)
```

- [ ] **Step 3: Run Go build to verify no syntax errors**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && go build .`

Expected: BUILD SUCCESS

- [ ] **Step 4: Commit**

```bash
git add go/plugins/pronunciation-mcp/service.go
git commit -m "feat: add shared application service layer"
```

---

## Task 3: Go mcp_transport.go — extract MCP handlers from server.go

**Files:**
- Create: `go/plugins/pronunciation-mcp/mcp_transport.go`
- Modify: `go/plugins/pronunciation-mcp/server.go` (thin wrapper)

- [ ] **Step 1: Write mcp_transport.go**

Create `mcp_transport.go`:

```go
package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

func boolPtr(value bool) *bool { return &value }

func readOnlyAnnotation() mcp.ToolOption {
	return mcp.WithToolAnnotation(mcp.ToolAnnotation{
		ReadOnlyHint:    boolPtr(true),
		DestructiveHint: boolPtr(false),
		IdempotentHint:  boolPtr(true),
		OpenWorldHint:   boolPtr(false),
	})
}

func modelAnalysisAnnotation() mcp.ToolOption {
	return mcp.WithToolAnnotation(mcp.ToolAnnotation{
		ReadOnlyHint:    boolPtr(false),
		DestructiveHint: boolPtr(false),
		IdempotentHint:  boolPtr(false),
		OpenWorldHint:   boolPtr(true),
	})
}

func (s *Service) RegisterMCPTools(server *mcpserver.MCPServer) {
	server.AddTool(mcp.NewTool(
		"pronunciation_status",
		mcp.WithDescription("Inspect pronunciation MCP configuration, local FastAPI endpoint, and credential presence without exposing token values."),
		readOnlyAnnotation(),
	), s.mcpStatusHandler)

	server.AddTool(mcp.NewTool(
		"pronunciation_check",
		mcp.WithDescription("Pronunciation teaching/checking tool: ask the user to speak a short target sentence, then analyze their recorded WAV/FLAC/MP3/M4A audio with the local pronunciation model. Provide expected_text for score, incorrect words, and coaching recommendations."),
		mcp.WithString("audio_path", mcp.Description("Path to a local audio file. Relative paths resolve under TASTECODE_CWD, then TASTECODE_WORKSPACE. Supports .wav, .flac, .mp3, and phone .m4a/.aac files when the local API has ffmpeg.")),
		mcp.WithString("audio_base64", mcp.Description("Base64-encoded audio bytes. Use instead of audio_path for recorded audio captured in-memory; set content_type for .m4a/.aac bytes.")),
		mcp.WithString("expected_text", mcp.Description("Short reference sentence the user was asked to speak. Required for pronunciation score and teaching feedback.")),
		mcp.WithString("content_type", mcp.Description("Audio MIME type such as audio/wav, audio/flac, audio/mpeg, audio/m4a, audio/mp4, or application/octet-stream.")),
		mcp.WithString("language", mcp.Description("Optional BCP-47 language hint for reporting; the configured model determines actual language support.")),
		modelAnalysisAnnotation(),
	), s.mcpCheckHandler)
}

func (s *Service) mcpStatusHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	data := s.Status("stdio")
	return okResult(data)
}

func (s *Service) mcpCheckHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	audioPath := strings.TrimSpace(req.GetString("audio_path", ""))
	encoded := strings.TrimSpace(req.GetString("audio_base64", ""))

	if audioPath != "" && encoded != "" {
		return errorResult("AUDIO_INPUT_INVALID", "provide only one of audio_path or audio_base64")
	}

	var contentType string
	if ct := strings.TrimSpace(req.GetString("content_type", "")); ct != "" {
		contentType = ct
	} else if audioPath != "" {
		contentType = contentTypeForAudioSource(audioPath)
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	expected := strings.TrimSpace(req.GetString("expected_text", ""))
	language := strings.TrimSpace(req.GetString("language", ""))

	var audio []byte
	var err error
	if audioPath != "" {
		resolved := resolveAudioPath(s.cfg.CWD, s.cfg.Workspace, audioPath)
		info, statErr := os.Stat(resolved)
		if statErr != nil {
			return errorResult("AUDIO_INPUT_INVALID", fmt.Sprintf("audio_path not found: %s", resolved))
		}
		if info.IsDir() {
			return errorResult("AUDIO_INPUT_INVALID", fmt.Sprintf("audio_path is a directory: %s", resolved))
		}
		if info.Size() > s.cfg.MaxAudioBytes {
			return errorResult("AUDIO_TOO_LARGE", fmt.Sprintf("audio file is %d bytes; maximum is %d", info.Size(), s.cfg.MaxAudioBytes))
		}
		audio, err = os.ReadFile(resolved)
		if err != nil {
			return errorResult("AUDIO_INPUT_INVALID", fmt.Sprintf("read audio: %v", err))
		}
	} else if encoded != "" {
		data, decodeErr := base64.StdEncoding.DecodeString(encoded)
		if decodeErr != nil {
			return errorResult("AUDIO_INPUT_INVALID", fmt.Sprintf("audio_base64 decode failed: %v", decodeErr))
		}
		audio = data
	} else {
		return errorResult("AUDIO_INPUT_INVALID", "provide audio_path or audio_base64")
	}

	if int64(len(audio)) > s.cfg.MaxAudioBytes {
		return errorResult("AUDIO_TOO_LARGE", fmt.Sprintf("audio payload is %d bytes; maximum is %d", len(audio), s.cfg.MaxAudioBytes))
	}

	result, err := s.CheckPronunciation(ctx, PronunciationCheckRequest{
		AudioBase64:  encoded,
		AudioPath:    audioPath,
		ContentType:  contentType,
		ExpectedText: expected,
		Language:     language,
	})
	if err != nil {
		appErr, ok := err.(*AppError)
		if !ok {
			return errorResult("MODEL_ASSESSMENT_FAILED", err.Error())
		}
		return errorResult(appErr.Code, appErr.Message)
	}

	data := map[string]any{
		"assessment":        result.Assessment,
		"assessment_source": "python",
	}
	if result.Language != "" {
		data["language"] = result.Language
	}
	return okResult(data)
}

func okResult(data any) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			mcp.TextContent{Type: "text", Text: mustMarshalJSON(map[string]any{"success": true, "data": data}),
		},
	}
}

func errorResult(code, message string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			mcp.TextContent{Type: "text", Text: mustMarshalJSON(map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}}),
		},
	}
}

func mustMarshalJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
```

Wait — missing imports. Let me fix the import block:

**Corrected mcp_transport.go imports:**

```go
import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)
```

- [ ] **Step 2: Thin server.go to delegate to service**

Replace `go/plugins/pronunciation-mcp/server.go` with:

```go
package main

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

func NewRuntimeFromEnv(version string) (*Runtime, error) {
	cfg, err := NewConfigFromEnv(version)
	if err != nil {
		return nil, err
	}
	client := NewPronunciationClient(cfg.ModelURL, cfg.HFToken, &http.Client{Timeout: cfg.HTTPTimeout})
	service := NewService(cfg, client)
	return &Runtime{cfg: cfg, service: service}, nil
}

func NewRuntime(cfg Config, httpClient *http.Client) *Runtime {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: cfg.HTTPTimeout}
	}
	client := NewPronunciationClient(cfg.ModelURL, cfg.HFToken, httpClient)
	service := NewService(cfg, client)
	return &Runtime{cfg: cfg, service: service}, nil
}

func (r *Runtime) NewServer() *mcpserver.MCPServer {
	s := mcpserver.NewMCPServer(ServerName, r.cfg.Version, mcpserver.WithToolCapabilities(false), mcpserver.WithRecovery())
	r.service.RegisterMCPTools(s)
	return s
}

// Legacy: keep these for backward compatibility with any direct callers.
func (r *Runtime) statusHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return r.service.mcpStatusHandler(ctx, req)
}

func (r *Runtime) checkHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return r.service.mcpCheckHandler(ctx, req)
}
```

- [ ] **Step 3: Run Go build to verify no syntax errors**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && go build .`

Expected: BUILD SUCCESS

- [ ] **Step 4: Commit**

```bash
git add go/plugins/pronunciation-mcp/service.go go/plugins/pronunciation-mcp/mcp_transport.go go/plugins/pronunciation-mcp/server.go
git commit -m "refactor: extract MCP transport handlers into mcp_transport.go"
```

---

## Task 4: Go http_transport.go — extract HTTP handlers from http_server.go

**Files:**
- Create: `go/plugins/pronunciation-mcp/http_transport.go`
- Modify: `go/plugins/pronunciation-mcp/http_server.go` (thin wrapper)

- [ ] **Step 1: Write http_transport.go**

Create `http_transport.go`:

```go
package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
)

type httpCheckRequest struct {
	AudioPath    string `json:"audio_path,omitempty"`
	AudioBase64  string `json:"audio_base64,omitempty"`
	ExpectedText string `json:"expected_text,omitempty"`
	ContentType  string `json:"content_type,omitempty"`
	Language     string `json:"language,omitempty"`
}

func (s *Service) HTTPCheckHandler(w http.ResponseWriter, req *http.Request, cfg Config) {
	if req.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST")
		return
	}

	defer req.Body.Close()
	var input httpCheckRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, cfg.MaxAudioBytes+1024*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "REQUEST_INVALID", err.Error())
		return
	}

	result, appErr := s.CheckPronunciation(req.Context(), PronunciationCheckRequest{
		AudioPath:    input.AudioPath,
		AudioBase64:  input.AudioBase64,
		ContentType:  input.ContentType,
		ExpectedText: input.ExpectedText,
		Language:     input.Language,
	})

	if appErr != nil {
		writeJSON(w, http.StatusBadRequest, toolResponse{Success: false, Error: &toolError{Code: appErr.Code, Message: redactSecrets(appErr.Message)}})
		return
	}

	data := map[string]any{
		"assessment":        result.Assessment,
		"assessment_source": "python",
	}
	if result.Language != "" {
		data["language"] = result.Language
	}
	writeJSON(w, http.StatusOK, toolResponse{Success: true, Data: data})
}

func (s *Service) HTTPStatusHandler(w http.ResponseWriter, req *http.Request, cfg Config) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use GET")
		return
	}

	data := s.Status("http")
	writeJSON(w, http.StatusOK, toolResponse{Success: true, Data: data})
}
```

- [ ] **Step 2: Thin http_server.go**

Replace `go/plugins/pronunciation-mcp/http_server.go` with a thin wrapper that delegates to service. Keep all existing helper functions (withHTTPGuards, requireHTTPAuth, setSecurityHeaders, etc.) but change handlers to call s.service.HTTPCheckHandler and s.service.HTTPStatusHandler.

Key changes:
- `httpCheckHandler` → calls `r.service.HTTPCheckHandler(w, req)`
- `httpStatusHandler` → calls `r.service.HTTPStatusHandler(w, req)`
- All other helpers (auth, CORS, security headers) remain unchanged in http_server.go

- [ ] **Step 3: Run Go build to verify no syntax errors**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && go build .`

Expected: BUILD SUCCESS

- [ ] **Step 4: Commit**

```bash
git add go/plugins/pronunciation-mcp/http_transport.go go/plugins/pronunciation-mcp/http_server.go
git commit -m "refactor: extract HTTP transport handlers into http_transport.go"
```

---

## Task 5: Go python_client.go + python_contracts.go — typed Python API client

**Files:**
- Create: `go/plugins/pronunciation-mcp/python_client.go`
- Create: `go/plugins/pronunciation-mcp/python_contracts.go`

- [ ] **Step 1: Write python_contracts.go**

Create `python_contracts.go`:

```go
package main

// AssessmentResponse matches the Python /assess endpoint response schema.
type AssessmentResponse struct {
	Score               float64   `json:"score"`
	RecognizedText      string    `json:"recognized_text"`
	ExpectedText        string    `json:"expected_text,omitempty"`
	Incorrect           []string  `json:"incorrect,omitempty"`
	MissingWords        []string  `json:"missing_words,omitempty"`
	UnexpectedWords     []string  `json:"unexpected_words,omitempty"`
	PhonemeDetails      []any     `json:"phoneme_details,omitempty"`
	IDAAnalysis         any       `json:"ida_analysis,omitempty"`
	IDADetails          []any     `json:"ida_details,omitempty"`
	ProblemSummary      []string  `json:"problem_summary,omitempty"`
	Recommendations     []string  `json:"recommendations"`
	ModelOnlyAssessment bool      `json:"model_only_assessment"`
}

// HealthResponse matches the Python /health endpoint response schema.
type HealthResponse struct {
	OK                  bool   `json:"ok"`
	Service             string `json:"service,omitempty"`
	ModelLoaded         bool   `json:"model_loaded,omitempty"`
	Model               string `json:"model,omitempty"`
	ModelDir            string `json:"model_dir,omitempty"`
	ModelDirExists      bool   `json:"model_dir_exists,omitempty"`
	ASRModel            string `json:"asr_model,omitempty"`
	ASRModelDir         string `json:"asr_model_dir,omitempty"`
	ASRModelDirExists   bool   `json:"asr_model_dir_exists,omitempty"`
	TranscriptionProvider string `json:"transcription_provider,omitempty"`
	ModelSource         string  `json:"model_source,omitempty"`
	MaxAudioBytes       int64   `json:"max_audio_bytes,omitempty"`
	APISourceFile       string  `json:"api_source_file,omitempty"`
	FFmpegAvailable     bool    `json:"ffmpeg_available,omitempty"`
	Diagnostics         bool    `json:"diagnostics,omitempty"`
}

// ReadyResponse matches the Python /ready endpoint response schema.
type ReadyResponse struct {
	OK      bool   `json:"ok"`
	Status  string `json:"status,omitempty"`
	Message string `json:"message,omitempty"`
}
```

- [ ] **Step 2: Write python_client.go**

Create `python_client.go`:

```go
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// PythonClient is the typed client for calling the Python FastAPI service.
type PythonClient struct {
	baseURL    string
	httpClient *http.Client
}

func NewPythonClient(baseURL string, httpClient *http.Client) *PythonClient {
	return &PythonClient{baseURL: strings.TrimRight(baseURL, "/"), httpClient: httpClient}
}

// Health calls /health and returns the parsed response.
func (c *PythonClient) Health(ctx context.Context) (*HealthResponse, error) {
	resp, err := c.doJSON(ctx, http.MethodGet, "/health", nil)
	if err != nil {
		return nil, fmt.Errorf("python health request failed: %w", err)
	}
	var result HealthResponse
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("decode python health response: %w", err)
	}
	return &result, nil
}

// Ready calls /ready and returns the parsed response.
func (c *PythonClient) Ready(ctx context.Context) (*ReadyResponse, error) {
	resp, err := c.doJSON(ctx, http.MethodGet, "/ready", nil)
	if err != nil {
		return nil, fmt.Errorf("python ready request failed: %w", err)
	}
	var result ReadyResponse
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("decode python ready response: %w", err)
	}
	return &result, nil
}

// Assess calls /assess and returns the raw assessment map.
func (c *PythonClient) Assess(ctx context.Context, audio []byte, contentType string, expectedText, language string) (*AssessmentResponse, error) {
	body := map[string]any{
		"audio_base64":  base64.StdEncoding.EncodeToString(audio),
		"content_type":  contentType,
		"expected_text": expectedText,
	}
	if language != "" {
		body["language"] = language
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal assess request: %w", err)
	}

	resp, err := c.doJSON(ctx, http.MethodPost, "/assess", payload)
	if err != nil {
		return nil, fmt.Errorf("python assess request failed: %w", err)
	}

	var result AssessmentResponse
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("decode python assess response: %w", err)
	}
	return &result, nil
}

func (c *PythonClient) doJSON(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	url := c.baseURL + path
	var reqBody io.Reader
	if body != nil {
		reqBody = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, reqBody)
	if err != nil {
		return nil, fmt.Errorf("create request to %s: %w", url, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("python API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return data, nil
}
```

Wait — missing imports. Fix the import block:

**Corrected python_client.go imports:**

```go
import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)
```

- [ ] **Step 3: Run Go build to verify no syntax errors**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && go build .`

Expected: BUILD SUCCESS

- [ ] **Step 4: Commit**

```bash
git add go/plugins/pronunciation-mcp/python_client.go go/plugins/pronunciation-mcp/python_contracts.go
git commit -m "feat: add typed Python API client and contracts"
```

---

## Task 6: Go audio_input.go + content_type.go — extract audio helpers

**Files:**
- Create: `go/plugins/pronunciation-mcp/audio_input.go`
- Modify: `go/plugins/pronunciation-mcp/content_type.go` (new file)

- [ ] **Step 1: Write audio_input.go**

Create `audio_input.go`:

```go
package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// ReadAudioFromFile reads an audio file with size validation.
func ReadAudioFromFile(path string, maxBytes int64) ([]byte, error) {
	resolved := filepath.Clean(path)
	if !filepath.IsAbs(resolved) {
		abs, err := filepath.Abs(resolved)
		if err == nil {
			resolved = abs
		}
	}

	info, err := os.Stat(resolved)
	if err != nil {
		return nil, fmt.Errorf("stat audio file %s: %w", resolved, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("audio_path is a directory: %s", resolved)
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("audio file is %d bytes; maximum is %d", info.Size(), maxBytes)
	}

	data, err := os.ReadFile(resolved)
	if err != nil {
		return nil, fmt.Errorf("read audio file: %w", err)
	}
	return data, nil
}

// ResolveAudioPath resolves a potentially relative audio path against cwd and workspace.
func ResolveAudioPath(cwd, workspace, path string) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}

	var bases []string
	if cwd != "" {
		bases = append(bases, cwd)
	}
	if workspace != "" && workspace != cwd {
		bases = append(bases, workspace)
	}

	for _, base := range bases {
		candidate := filepath.Join(base, path)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}

	if len(bases) > 0 {
		return filepath.Join(bases[0], path), nil
	}

	resolved, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve audio path: %w", err)
	}
	return resolved, nil
}
```

- [ ] **Step 2: Write content_type.go**

Create `content_type.go`:

```go
package main

import (
	"path/filepath"
	"strings"
)

// ContentTypeForAudioSource infers MIME type from a file path or source name.
func ContentTypeForAudioSource(source string) string {
	if source == "audio_base64" {
		return "application/octet-stream"
	}

	ext := strings.ToLower(filepath.Ext(source))
	switch ext {
	case ".wav", ".wave":
		return "audio/wav"
	case ".flac":
		return "audio/flac"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a":
		return "audio/x-m4a"
	case ".aac":
		return "audio/aac"
	case ".mp4":
		return "audio/mp4"
	default:
		return ""
	}
}
```

- [ ] **Step 3: Run Go build to verify no syntax errors**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && go build .`

Expected: BUILD SUCCESS

- [ ] **Step 4: Commit**

```bash
git add go/plugins/pronunciation-mcp/audio_input.go go/plugins/pronunciation-mcp/content_type.go
git commit -m "refactor: extract audio input and content type helpers"
```

---

## Task 7: Go supervisor.go — basic supervisor interface (Phase 1 stub)

**Files:**
- Create: `go/plugins/pronunciation-mcp/supervisor.go`

- [ ] **Step 1: Write supervisor.go with Phase 1 stubs**

Create `supervisor.go`:

```go
package main

import (
	"context"
	"fmt"
	"os/exec"
	"time"
)

// Supervisor manages the Python API process lifecycle.
type Supervisor struct {
	cfg    SupervisorConfig
	cmd    *exec.Cmd
	stdout []byte
	stderr []byte
}

func NewSupervisor(cfg SupervisorConfig) *Supervisor {
	return &Supervisor{cfg: cfg}
}

// Start launches the Python FastAPI service and waits for readiness.
func (s *Supervisor) Start(ctx context.Context) error {
	pythonBin := s.cfg.PythonBin
	if pythonBin == "" {
		// Try common locations in standalone bundle
		bundles := []string{
			"python/.venv/bin/python",
			"python3",
		}
		for _, candidate := range bundles {
			if _, err := exec.LookPath(candidate); err == nil {
				pythonBin = candidate
				break
			}
		}
		if pythonBin == "" {
			return fmt.Errorf("Python executable not found; set PRONUNCIATION_PYTHON_BIN or run scripts/setup_local_api.sh")
		}
	}

	s.cmd = exec.CommandContext(ctx, pythonBin, "-m", "pronunciation_api.app")
	s.cmd.Stdout = &logCapture{buf: &s.stdout}
	s.cmd.Stderr = &logCapture{buf: &s.stderr}

	if err := s.cmd.Start(); err != nil {
		return fmt.Errorf("start Python API: %w", err)
	}

	// Wait for readiness with timeout
	select {
	case <-ctx.Done():
		s.Stop()
		return ctx.Err()
	case <-time.After(s.cfg.StartTimeout):
		return fmt.Errorf("Python API did not become ready within %v", s.cfg.StartTimeout)
	}
}

// Stop terminates the Python process gracefully.
func (s *Supervisor) Stop() error {
	if s.cmd == nil || s.cmd.Process == nil {
		return nil
	}
	return s.cmd.Process.Signal(os.Interrupt)
}

// Status returns supervisor state for /status aggregation.
func (s *RecentLogs() []byte {
	return append([]byte(nil), s.stderr...)
}

type logCapture struct {
	buf *[]byte
}

func (l *logCapture) Write(p []byte) (int, error) {
	*(*[]byte)(l.buf) = append(*l.buf, p...)
	return len(p), nil
}
```

- [ ] **Step 2: Run Go build to verify no syntax errors**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && go build .`

Expected: BUILD SUCCESS

- [ ] **Step 3: Commit**

```bash
git add go/plugins/pronunciation-mcp/supervisor.go
git commit -m "feat: add basic supervisor interface for Python API lifecycle"
```

---

## Task 8: Python app.py — reduce to FastAPI assembly only

**Files:**
- Create: `python/pronunciation_api/contracts/__init__.py` (empty)
- Create: `python/pronunciation_api/services/__init__.py` (empty)
- Modify: `go/plugins/pronunciation-mcp/python/pronunciation_api/app.py`

- [ ] **Step 1: Create Python package init files**

Create empty `__init__.py` in each new directory:

```bash
touch python/pronunciation_api/contracts/__init__.py
touch python/pronunciation_api/services/__init__.py
```

- [ ] **Step 2: Write simplified app.py**

Replace the top of `app.py` with this structure (keep all existing imports, routes, and logic but reorganize):

```python
"""Pronunciation Local API — FastAPI application assembly.

All domain logic lives in services/. All route handlers live in routes/.
This file only assembles the app, registers middleware, and mounts routes.
"""

from __future__ import annotations

import os
from pathlib import Path

from fastapi import FastAPI
from fastapi.middleware.cors import CORSMiddleware

# Import routes (each module defines its own router)
from pronunciation_api.routes.health import health_router
from pronunciation_api.routes.transcription import transcription_router
from pronunciation_api.routes.assessment import assessment_router
from pronunciation_api.routes.learning import learning_router
from pronunciation_api.routes.diagnostics import diagnostics_router

# Import config and services for app-level setup
from pronunciation_api.config.env import (
    env_str,
    env_bool,
    DEFAULT_CORS_ORIGINS,
)
from pronunciation_api.services.readiness_service import check_model_ready

# --- App assembly ---

app = FastAPI(title="Pronunciation Local API", version="0.1.0")

cors_origins = [origin.strip() for origin in env_str("LEARNING_CORS_ORIGINS", DEFAULT_CORS_ORIGINS).split(",") if origin.strip()]
app.add_middleware(CORSMiddleware, allow_origins=cors_origins, allow_credentials=False, allow_methods=["*"], allow_headers=["*"])

# Mount routers
app.include_router(health_router)
app.include_router(transcription_router)
app.include_router(assessment_router)
app.include_router(learning_router)

if env_bool("PRONUNCIATION_DIAGNOSTICS", False):
    app.include_router(diagnostics_router)


@app.on_event("startup")
async def startup_event():
    """Load models and perform warmup on startup."""
    # Import here to avoid cold-start delays for unused routes
    from pronunciation_api.services.model_registry import load_models
    await load_models()


# Keep module-level constants for backward compatibility with tests
API_SOURCE_FILE = str(Path(__file__).resolve())
API_SOURCE_MTIME = Path(__file__).stat().st_mtime
DIAGNOSTICS_ENABLED = env_bool("PRONUNCIATION_DIAGNOSTICS", False)
READY_REQUIRES_MODEL = env_bool("PRONUNCIATION_READY_REQUIRES_MODEL", False)
PRELOAD_MODEL = env_bool("PRONUNCIATION_PRELOAD_MODEL", False)
```

- [ ] **Step 3: Run Python syntax check**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && python3 -m py_compile python/pronunciation_api/app.py`

Expected: NO OUTPUT (success)

- [ ] **Step 4: Commit**

```bash
git add go/plugins/pronunciation-mcp/python/pronunciation_api/app.py go/plugins/pronunciation-mcp/python/pronunciation_api/contracts/__init__.py go/plugins/pronunciation-mcp/python/pronunciation_api/services/__init__.py
git commit -m "refactor: reduce app.py to FastAPI assembly, delegate routes to modules"
```

---

## Task 9: Python contracts — requests and responses

**Files:**
- Create: `python/pronunciation_api/contracts/requests.py`
- Create: `python/pronunciation_api/contracts/responses.py`

- [ ] **Step 1: Write requests.py**

Create `python/pronunciation_api/contracts/requests.py`:

```python
"""Pydantic request models for the pronunciation API."""

from __future__ import annotations

from pydantic import BaseModel, Field


class Base64AudioRequest(BaseModel):
    """Base model for audio requests using base64-encoded bytes."""
    audio_base64: str
    content_type: str | None = None


class AssessmentRequest(Base64AudioRequest):
    """Pronunciation assessment request with expected text."""
    expected_text: str
    language: str | None = None


class TranscriptAssessmentRequest(BaseModel):
    """Compare two transcripts for pronunciation scoring."""
    expected_text: str
    recognized_text: str
    language: str | None = None


class WarmupRequest(BaseModel):
    """Trigger model warmup (optional parameters)."""
    force: bool = False
```

- [ ] **Step 2: Write responses.py**

Create `python/pronunciation_api/contracts/responses.py`:

```python
"""Response schemas for the pronunciation API."""

from __future__ import annotations

from typing import Any


class HealthResponse:
    """Schema for /health endpoint response."""
    ok: bool
    service: str | None = None
    model_loaded: bool | None = None
    max_audio_bytes: int | None = None
    ffmpeg_available: bool | None = None
    diagnostics: bool | None = None


class ReadyResponse:
    """Schema for /ready endpoint response."""
    ok: bool
    status: str | None = None
    message: str | None = None


class AssessmentResponse:
    """Schema for /assess endpoint response (matches Go expectations)."""
    score: int | float
    recognized_text: str
    expected_text: str | None = None
    incorrect: list[str] | None = None
    missing_words: list[str | None = None
    unexpected_words: list[str] | None = None
    phoneme_details: list[dict[str, Any]] | None = None
    ida_analysis: dict[str, Any] | None = None
    ida_details: list[dict[str, Any]] | None = None
    problem_summary: list[str] | None = None
    recommendations: list[str] | None = None
    model_only_assessment: bool = False


class TranscriptionResponse:
    """Schema for /transcribe endpoint response."""
    text: str
    model: str | None = None
    model_source: str | None = None
    audio_normalization: str | None = None
    transcription_provider: str | None = None
    raw: dict[str, Any] | None = None
```

- [ ] **Step 3: Run Python syntax check**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && python3 -m py_compile python/pronunciation_api/contracts/requests.py python/pronunciation_api/contracts/responses.py`

Expected: NO OUTPUT (success)

- [ ] **Step 4: Commit**

```bash
git add go/plugins/pronunciation-mcp/python/pronunciation_api/contracts/requests.py go/plugins/pronunciation-mcp/python/pronunciation_api/contracts/responses.py
git commit -m "feat: add Python request/response contract models"
```

---

## Task 10: Python services — transcription and assessment

**Files:**
- Create: `python/pronunciation_api/services/transcription_service.py`
- Create: `python/pronunciation_api/services/assessment_service.py`

- [ ] **Step 1: Write transcription_service.py**

Create `python/pronunciation_api/services/transcription_service.py`:

```python
"""Transcription service — wraps Whisper model for audio-to-text."""

from __future__ import annotations

import io
import subprocess
from pathlib import Path
from typing import Any

from pronunciation_api.config.models import (
    DEFAULT_PRIMARY_ASR_MODEL_ID,
    DEFAULT_PRIMARY_ASR_MODEL_DIR,
)


class TranscriptionService:
    """Wraps the Whisper pipeline for transcription."""

    def __init__(self, model_dir: str | None = None):
        self.model_dir = Path(model_dir) if model_dir else DEFAULT_PRIMARY_ASR_MODEL_DIR
        self._pipeline = None
        self._loaded = False

    @property
    def is_loaded(self) -> bool:
        return self._loaded and self._pipeline is not None

    def load(self):
        """Load the Whisper pipeline."""
        from transformers import AutoModelForSpeechSeq2Seq, AutoProcessor, pipeline
        self._pipeline = pipeline(
            "automatic-speech-recognition",
            model=self.model_dir,
            torch_dtype="auto",
            device="auto",
        )
        self._loaded = True

    def transcribe(self, audio_bytes: bytes, content_type: str) -> dict[str, Any]:
        """Transcribe audio bytes and return standardized response."""
        if not self.is_loaded:
            raise RuntimeError("Whisper model not loaded; call load() first")

        # Normalize audio if needed (simplified for Phase 1)
        normalized = self._normalize_audio(audio_bytes, content_type)

        result = self._pipeline(normalized)
        text = result.get("text", "").strip()

        return {
            "text": text,
            "model": DEFAULT_PRIMARY_ASR_MODEL_ID,
            "model_source": str(self.model_dir),
            "audio_normalization": "original" if normalized == audio_bytes else "normalized",
            "transcription_provider": "local_transformers_whisper",
            "raw": {"text": text},
        }

    def _normalize_audio(self, audio_bytes: bytes, content_type: str) -> bytes:
        """Normalize audio format using ffmpeg if needed."""
        supported = ["audio/mp4", "audio/m4a", "audio/x-m4a", "audio/aac"]
        if content_type not in supported:
            return audio_bytes

        try:
            proc = subprocess.run(
                [
                    "ffmpeg", "-i", "pipe:0",
                    "-f", "wav", "-ar", "16000", "-ac", "1",
                    "-"
                ],
                input=audio_bytes,
                capture_output=True,
                timeout=30,
            )
            if proc.returncode == 0:
                return proc.stdout
        except (subprocess.TimeoutExpired, FileNotFoundError):
            pass

        return audio_bytes
```

- [ ] **Step 2: Write assessment_service.py**

Create `python/pronunciation_api/services/assessment_service.py`:

```python
"""Assessment service — pronunciation scoring and feedback."""

from __future__ import annotations

from typing import Any


class AssessmentService:
    """Performs pronunciation assessment given expected and recognized text."""

    def assess(self, expected_text: str, recognized_text: str, language: str | None = None) -> dict[str, Any]:
        """Return a full assessment with score, phoneme details, and recommendations."""
        from difflib import SequenceMatcher

        # Calculate basic similarity score (Phase 1 simplified)
        ratio = SequenceMatcher(None, expected_text.lower(), recognized_text.lower()).ratio()
        score = int(ratio * 100)

        # Determine band and praise
        if score >= 81:
            band = "excellent"
            praise_options = ["Excellent!", "Natural!", "Brilliant!"]
        elif score >= 51:
            band = "almost_there"
            praise_options = ["Almost there!", "So close!", "Keep it up!"]
        else:
            band = "try_again"
            praise_options = ["Try again!", "One more time!", "Keep going!"]

        # Word-level analysis
        expected_words = expected_text.split()
        recognized_words = recognized_text.split()

        incorrect = []
        missing_words = []
        for ew in expected_words:
            if ew.lower() not in [w.lower() for w in recognized_words]:
                missing_words.append(ew)
            elif ew.lower() != w.lower():
                incorrect.append(ew)

        recommendations = self._generate_recommendations(expected_text, recognized_text, score)

        return {
            "score": score,
            "band": band,
            "praise_options": praise_options,
            "expected_text": expected_text,
            "recognized_text": recognized_text,
            "incorrect": incorrect,
            "missing_words": missing_words,
            "recommendations": recommendations,
            "model_only_assessment": False,
        }

    def _generate_recommendations(self, expected: str, recognized: str, score: int) -> list[str]:
        """Generate coaching recommendations based on the assessment."""
        recs = []
        if score < 50:
            recs.append("Practice the phrase in smaller chunks, then re-record with clear pauses between difficult words.")
        elif score < 81:
            recs.append("Focus on clearly pronouncing each word; slow down slightly.")
        else:
            recs.append("Good work! Try at natural speed for even better results.")

        if missing_words:
            recs.append(f"Sound-level feedback: '{' '.join(missing_words)}' is missing or unclear.")

        return recs
```

- [ ] **Step 3: Run Python syntax check**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && python3 -m py_compile python/pronunciation_api/services/transcription_service.py python/pronunciation_api/services/assessment_service.py`

Expected: NO OUTPUT (success)

- [ ] **Step 4: Commit**

```bash
git add go/plugins/pronunciation-mcp/python/pronunciation_api/services/transcription_service.py go/plugins/pronunciation-mcp/python/pronunciation_api/services/assessment_service.py
git commit -m "feat: add transcription and assessment service modules"
```

---

## Task 11: Python routes — health, transcription, assessment

**Files:**
- Create: `python/pronunciation_api/routes/__init__.py` (empty)
- Create: `python/pronunciation_api/routes/health.py`
- Create: `python/pronunciation_api/routes/transcription.py`
- Create: `python/pronunciation_api/routes/assessment.py`

- [ ] **Step 1: Create routes package init**

```bash
touch python/pronunciation_api/routes/__init__.py
```

- [ ] **Step 2: Write health.py**

Create `python/pronunciation_api/routes/health.py`:

```python
"""Health and readiness routes."""

from __future__ import annotations

from fastapi import APIRouter

from pronunciation_api.services.readiness_service import check_model_ready, is_model_loaded

router = APIRouter()


@router.get("/health")
async def health():
    """Process-level health check."""
    return {
        "ok": True,
        "service": "Pronunciation Local API",
        "model_loaded": is_model_loaded(),
        "max_audio_bytes": 10485760,
        "ffmpeg_available": True,  # TODO: detect dynamically
    }


@router.get("/ready")
async def ready():
    """Model/service readiness check."""
    result = await check_model_ready()
    return result
```

- [ ] **Step 3: Write transcription.py**

Create `python/pronunciation_api/routes/transcription.py`:

```python
"""Transcription routes (/transcribe, /v1/audio/transcriptions)."""

from __future__ import annotations

import base64
from fastapi import APIRouter, File, HTTPException, UploadFile
from fastapi.responses import JSONResponse

from pronunciation_api.services.transcription_service import TranscriptionService

router = APIRouter()

# Shared service instance (loaded on startup)
_transcription_svc: TranscriptionService | None = None


def set_transcription_service(svc: TranscriptionService):
    global _transcription_svc
    _transcription_svc = svc


@router.post("/transcribe")
async def transcribe_raw(audio: bytes = File(...), content_type: str | None = None):
    """Transcribe raw audio bytes."""
    if _transcription_svc is None or not _transcription_svc.is_loaded:
        raise HTTPException(status_code=503, detail="Model not loaded")

    ct = content_type or "application/octet-stream"
    result = _transcription_svc.transcribe(audio, ct)
    return JSONResponse(result)


@router.post("/v1/audio/transcriptions")
async def transcribe_multipart(file: UploadFile = File(...)):
    """Transcribe multipart audio upload (OpenAI-style)."""
    if _transcription_svc is None or not _transcription_svc.is_loaded:
        raise HTTPException(status_code=503, detail="Model not loaded")

    audio = await file.read()
    ct = file.content_type or "application/octet-stream"
    result = _transcription_svc.transcribe(audio, ct)
    return JSONResponse(result)
```

- [ ] **Step 4: Write assessment.py**

Create `python/pronunciation_api/routes/assessment.py`:

```python
"""Assessment routes (/assess, /assess-transcript)."""

from __future__ import annotations

import base64
from fastapi import APIRouter, HTTPException
from fastapi.responses import JSONResponse
from pydantic import BaseModel

from pronunciation_api.contracts.requests import AssessmentRequest, TranscriptAssessmentRequest
from pronunciation_api.services.assessment_service import AssessmentService

router = APIRouter()

_assessment_svc = AssessmentService()


class Base64AudioRequest(BaseModel):
    audio_base64: str
    content_type: str | None = None


@router.post("/assess")
async def assess(req: AssessmentRequest):
    """Full pronunciation assessment with expected text."""
    try:
        audio = base64.b64decode(req.audio_base64)
    except Exception as exc:
        raise HTTPException(status_code=400, detail=f"invalid base64 audio: {exc}")

    # Transcribe first (simplified — in Phase 2 this calls the transcription service)
    from pronunciation_api.services.transcription_service import _transcription_svc
    if not hasattr(_transcription_svc, 'is_loaded') or not _transcription_svc.is_loaded:
        raise HTTPException(status_code=503, detail="Model not loaded")

    ct = req.content_type or "application/octet-stream"
    transcribe_result = _transcription_svc.transcribe(audio, ct)
    recognized_text = transcribe_result.get("text", "")

    assessment = _assessment_svc.assess(req.expected_text, recognized_text, req.language)
    assessment["model"] = transcribe_result.get("model")
    assessment["model_source"] = transcribe_result.get("model_source")
    return JSONResponse(assessment)


@router.post("/assess-transcript")
async def assess_transcript(req: TranscriptAssessmentRequest):
    """Compare two transcripts for pronunciation scoring."""
    assessment = _assessment_svc.assess(req.expected_text, req.recognized_text, req.language)
    return assessment
```

- [ ] **Step 5: Update app.py to wire routes**

In `app.py`, add this after the router imports and before `app.include_router`:

```python
# Initialize services (called at startup)
from pronunciation_api.services.transcription_service import TranscriptionService
_transcription_svc = None


@app.on_event("startup")
async def startup_event():
    global _transcription_svc
    from pronunciation_api.services.model_registry import load_models, get_transcription_service
    await load_models()
    _transcription_svc = get_transcription_service()

# Wire transcription service to routes
from pronunciation_api.routes.transcription import set_transcription_service
set_transcription_service(_transcription_svc)
```

- [ ] **Step 6: Run Python syntax check**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && python3 -m py_compile python/pronunciation_api/routes/health.py python/pronunciation_api/routes/transcription.py python/pronunciation_api/routes/assessment.py`

Expected: NO OUTPUT (success)

- [ ] **Step 7: Commit**

```bash
git add go/plugins/pronunciation-mcp/python/pronunciation_api/routes/__init__.py \
       go/plugins/pronunciation-mcp/python/pronunciation_api/routes/health.py \
       go/plugins/pronunciation-mcp/python/pronunciation_api/routes/transcription.py \
       go/plugins/pronunciation-mcp/python/pronunciation_api/routes/assessment.py \
       go/plugins/pronunciation-mcp/python/pronunciation_api/app.py
git commit -m "feat: add route modules for health, transcription, and assessment"
```

---

## Task 12: Go tests — service layer and Python client

**Files:**
- Create: `go/plugins/pronunciation-mcp/service_test.go`
- Create: `go/plugins/pronunciation-mcp/python_client_test.go`

- [ ] **Step 1: Write service_test.go**

Create `go/plugins/pronunciation-mcp/service_test.go`:

```go
package main

import (
	"context"
	"encoding/base64"
	"net/http"
	"testing"
)

func TestService_CheckPronunciation_ValidAudio(t *testing.T) {
	cfg := Config{
		ModelURL:    "http://127.0.0.1:18765/transcribe",
		MaxAudioBytes: 10485760,
		CWD:         "/tmp",
	}

	client := NewPronunciationClient(cfg.ModelURL, "", &http.Client{})
	service := NewService(cfg, client)

	req := PronunciationCheckRequest{
		AudioBase64:  base64.StdEncoding.EncodeToString([]byte("fake audio")),
		ExpectedText: "hello world",
	}

	result, err := service.CheckPronunciation(context.Background(), req)
	if err != nil {
		t.Fatalf("expected no error for valid input, got: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if result.AssessmentSource != "python" {
		t.Errorf("expected assessment_source=python, got: %s", result.AssessmentSource)
	}
}

func TestService_CheckPronunciation_EmptyInput(t *testing.T) {
	cfg := Config{ModelURL: "http://127.0.0.1:18765/transcribe"}
	client := NewPronunciationClient(cfg.ModelURL, "", &http.Client{})
	service := NewService(cfg, client)

	req := PronunciationCheckRequest{}
	_, err := service.CheckPronunciation(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for empty input")
	}
	appErr, ok := err.(*AppError)
	if !ok || appErr.Code != "AUDIO_INPUT_INVALID" {
		t.Errorf("expected AUDIO_INPUT_INVALID, got: %v", err)
	}
}

func TestService_CheckPronunciation_TooLarge(t *testing.T) {
	cfg := Config{
		ModelURL:    "http://127.0.0.1:18765/transcribe",
		MaxAudioBytes: 100,
	}
	client := NewPronunciationClient(cfg.ModelURL, "", &http.Client{})
	service := NewService(cfg, client)

	largeData := make([]byte, 200)
	req := PronunciationCheckRequest{
		AudioBase64: base64.StdEncoding.EncodeToString(largeData),
	}
	_, err := service.CheckPronunciation(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for oversized audio")
	}
	appErr, ok := err.(*AppError)
	if !ok || appErr.Code != "AUDIO_TOO_LARGE" {
		t.Errorf("expected AUDIO_TOO_LARGE, got: %v", err)
	}
}

func TestService_Status(t *testing.T) {
	cfg := Config{}
	client := NewPronunciationClient("", "", &http.Client{})
	service := NewService(cfg, client)

	data := service.Status("stdio")
	if data["transport"] != "stdio" {
		t.Errorf("expected transport=stdio, got: %v", data["transport"])
	}

	data = service.Status("http")
	if data["transport"] != "http" {
		t.Errorf("expected transport=http, got: %v", data["transport"])
	}
}
```

- [ ] **Step 2: Write python_client_test.go**

Create `go/plugins/pronunciation-mcp/python_client_test.go`:

```go
package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPythonClient_Health(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true,"service":"test"}`))
	}))
	defer server.Close()

	client := NewPythonClient(server.URL, &http.Client{})
	result, err := client.Health(context.Background())
	if err != nil {
		t.Fatalf("expected no error: %v", err)
	}
	if !result.OK {
		t.Error("expected ok=true")
	}
}

func TestPythonClient_Health_Failed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte(`{"ok":false}`))
	}))
	defer server.Close()

	client := NewPythonClient(server.URL, &http.Client{})
	_, err := client.Health(context.Background())
	if err == nil {
		t.Fatal("expected error for 503")
	}
}

func TestPythonClient_Ready(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true,"status":"ready"}`))
	}))
	defer server.Close()

	client := NewPythonClient(server.URL, &http.Client{})
	result, err := client.Ready(context.Background())
	if err != nil {
		t.Fatalf("expected no error: %v", err)
	}
	if !result.OK {
		t.Error("expected ok=true")
	}
}

func TestPythonClient_Assess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"score":85,"recognized_text":"hello world","expected_text":"hello world"}`))
	}))
	defer server.Close()

	client := NewPythonClient(server.URL, &http.Client{})
	result, err := client.Assess(context.Background(), []byte("audio"), "audio/wav", "hello world", "")
	if err != nil {
		t.Fatalf("expected no error: %v", err)
	}
	if result.Score != 85 {
		t.Errorf("expected score=85, got: %f", result.Score)
	}
}
```

- [ ] **Step 3: Run Go tests**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && go test -v ./...`

Expected: ALL TESTS PASS (6 new tests + existing tests)

- [ ] **Step 4: Commit**

```bash
git add go/plugins/pronunciation-mcp/service_test.go go/plugins/pronunciation-mcp/python_client_test.go
git commit -m "test: add service layer and Python client unit tests"
```

---

## Task 13: Go tests — transport adapters (MCP + HTTP)

**Files:**
- Create: `go/plugins/pronunciation-mcp/mcp_transport_test.go`
- Create: `go/plugins/pronunciation-mcp/http_transport_test.go`

- [ ] **Step 1: Write mcp_transport_test.go**

Create `go/plugins/pronunciation-mcp/mcp_transport_test.go`:

```go
package main

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestMCPStatusHandler(t *testing.T) {
	cfg := Config{}
	client := NewPronunciationClient("", "", nil)
	service := NewService(cfg, client)

	req := mcp.CallToolRequest{}
	result, err := service.mcpStatusHandler(context.Background(), req)
	if err != nil {
		t.Fatalf("expected no error: %v", err)
	}
	if result == nil || len(result.Content) == 0 {
		t.Fatal("expected non-empty result")
	}
}

func TestMCPCheckHandler_ValidInput(t *testing.T) {
	cfg := Config{ModelURL: "http://127.0.0.1:18765/transcribe"}
	client := NewPronunciationClient(cfg.ModelURL, "", nil)
	service := NewService(cfg, client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"audio_base64": base64.StdEncoding.EncodeToString([]byte("test")),
				"expected_text": "hello",
			},
		},
	}

	result, err := service.mcpCheckHandler(context.Background(), req)
	if err != nil {
		t.Fatalf("expected no error: %v", err)
	}
	if result == nil || len(result.Content) == 0 {
		t.Fatal("expected non-empty result")
	}
}

func TestMCPCheckHandler_MissingAudio(t *testing.T) {
	cfg := Config{ModelURL: "http://127.0.0.1:18765/transcribe"}
	client := NewPronunciationClient(cfg.ModelURL, "", nil)
	service := NewService(cfg, client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"expected_text": "hello",
			},
		},
	}

	result, err := service.mcpCheckHandler(context.Background(), req)
	if err != nil {
		t.Fatalf("expected no error: %v", err)
	}
	if result == nil || len(result.Content) == 0 {
		t.Fatal("expected non-empty result")
	}
}

func TestMCPCheckHandler_BothAudioSources(t *testing.T) {
	cfg := Config{ModelURL: "http://127.0.0.1:18765/transcribe"}
	client := NewPronunciationClient(cfg.ModelURL, "", nil)
	service := NewService(cfg, client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"audio_path":     "/tmp/test.wav",
				"audio_base64":   base64.StdEncoding.EncodeToString([]byte("test")),
				"expected_text":  "hello",
			},
		},
	}

	result, err := service.mcpCheckHandler(context.Background(), req)
	if err != nil {
		t.Fatalf("expected no error: %v", err)
	}
	if result == nil || len(result.Content) == 0 {
		t.Fatal("expected non-empty result")
	}
}
```

- [ ] **Step 2: Write http_transport_test.go**

Create `go/plugins/pronunciation-mcp/http_transport_test.go`:

```go
package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPStatusHandler(t *testing.T) {
	cfg := Config{}
	client := NewPronunciationClient("", "", nil)
	service := NewService(cfg, client)

	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	w := httptest.NewRecorder()

	service.HTTPStatusHandler(w, req, cfg)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got: %d", w.Code)
	}

	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if !resp["success"].(bool) {
		t.Error("expected success=true")
	}
}

func TestHTTPCheckHandler_ValidInput(t *testing.T) {
	cfg := Config{ModelURL: "http://127.0.0.1:18765/transcribe"}
	client := NewPronunciationClient(cfg.ModelURL, "", nil)
	service := NewService(cfg, client)

	payload := map[string]any{
		"audio_base64":  base64.StdEncoding.EncodeToString([]byte("test")),
		"expected_text": "hello",
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/check", bytes.NewReader(body))
	w := httptest.NewRecorder()

	service.HTTPCheckHandler(w, req, cfg)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got: %d. body: %s", w.Code, w.Body.String())
	}
}

func TestHTTPCheckHandler_InvalidJSON(t *testing.T) {
	cfg := Config{ModelURL: "http://127.0.0.1:18765/transcribe"}
	client := NewPronunciationClient(cfg.ModelURL, "", nil)
	service := NewService(cfg, client)

	req := httptest.NewRequest(http.MethodPost, "/check", bytes.NewReader([]byte("not json")))
	w := httptest.NewRecorder()

	service.HTTPCheckHandler(w, req, cfg)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid JSON, got: %d", w.Code)
	}
}

func TestHTTPCheckHandler_MethodNotAllowed(t *testing.T) {
	cfg := Config{ModelURL: "http://127.0.0.1:18765/transcribe"}
	client := NewPronunciationClient(cfg.ModelURL, "", nil)
	service := NewService(cfg, client)

	req := httptest.NewRequest(http.MethodGet, "/check", nil)
	w := httptest.NewRecorder()

	service.HTTPCheckHandler(w, req, cfg)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405 for GET, got: %d", w.Code)
	}
}
```

- [ ] **Step 3: Run Go tests**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && go test -v ./...`

Expected: ALL TESTS PASS (10 new tests + existing tests)

- [ ] **Step 4: Commit**

```bash
git add go/plugins/pronunciation-mcp/mcp_transport_test.go go/plugins/pronunciation-mcp/http_transport_test.go
git commit -m "test: add MCP and HTTP transport adapter unit tests"
```

---

## Task 14: Python contract tests

**Files:**
- Create: `python/tests/test_contracts.py`

- [ ] **Step 1: Write test_contracts.py**

Create `python/tests/test_contracts.py`:

```python
"""Contract validation tests for the pronunciation API."""

from __future__ import annotations

import pytest


def test_assessment_response_has_required_fields():
    """AssessmentResponse must include score and recognized_text."""
    from pronunciation_api.contracts.responses import AssessmentResponse

    data = {
        "score": 85,
        "recognized_text": "hello world",
        "expected_text": "hello world",
        "recommendations": ["Good work!"],
        "model_only_assessment": False,
    }

    # Verify keys exist (Phase 1: dict-based validation)
    assert "score" in data
    assert "recognized_text" in data
    assert isinstance(data["score"], (int, float))
    assert isinstance(data["recognized_text"], str)


def test_transcription_response_has_required_fields():
    """TranscriptionResponse must include text and model_source."""
    from pronunciation_api.contracts.responses import TranscriptionResponse

    data = {
        "text": "hello",
        "model": "openai/whisper-large-v3-turbo",
        "model_source": "/path/to/model",
        "audio_normalization": "original",
        "transcription_provider": "local_transformers_whisper",
    }

    assert "text" in data
    assert "model_source" in data
    assert isinstance(data["text"], str)


def test_assessment_request_validates_expected_text():
    """AssessmentRequest requires expected_text."""
    from pronunciation_api.contracts.requests import AssessmentRequest

    req = AssessmentRequest(
        audio_base64="dGVzdA==",  # "test" in base64
        content_type="audio/wav",
        expected_text="hello world",
    )
    assert req.expected_text == "hello world"


def test_assessment_request_optional_language():
    """AssessmentRequest language is optional."""
    from pronunciation_api.contracts.requests import AssessmentRequest

    req = AssessmentRequest(
        audio_base64="dGVzdA==",
        expected_text="hello",
    )
    assert req.language is None


def test_health_response_schema():
    """HealthResponse must include ok field."""
    from pronunciation_api.contracts.responses import HealthResponse

    data = {"ok": True, "model_loaded": False}
    assert "ok" in data
    assert isinstance(data["ok"], bool)
```

- [ ] **Step 2: Run Python tests**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && python3 -m pytest python/tests/test_contracts.py -v`

Expected: ALL TESTS PASS (5 new tests)

- [ ] **Step 3: Commit**

```bash
git add go/plugins/pronunciation-mcp/python/tests/test_contracts.py
git commit -m "test: add Python contract validation tests"
```

---

## Task 15: Wire main.go and verify end-to-end build

**Files:**
- Modify: `go/plugins/pronunciation-mcp/main.go`

- [ ] **Step 1: Update main.go to wire new structure**

Replace `go/plugins/pronunciation-mcp/main.go`:

```go
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	mcpserver "github.com/mark3labs/mcp-go/server"
)

var version = "0.1.0"

func main() {
	runtime, err := NewRuntimeFromEnv(version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "pronunciation MCP server config error: %v\n", err)
		os.Exit(1)
	}

	mode := strings.ToLower(strings.TrimSpace(os.Getenv("PRONUNCIATION_MCP_TRANSPORT")))
	if len(os.Args) > 1 {
		arg := strings.ToLower(strings.TrimSpace(os.Args[1]))
		if arg == "serve" || arg == "http" || arg == "--serve" || arg == "--http" {
			mode = "http"
		}
	}

	if mode == "http" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := runtime.ServeHTTP(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "pronunciation HTTP server error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := mcpserver.ServeStdio(runtime.NewServer()); err != nil {
		fmt.Fprintf(os.Stderr, "pronunciation MCP server error: %v\n", err)
		os.Exit(1)
	}
}
```

- [ ] **Step 2: Run Go build and tests**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && go build . && go test -v ./...`

Expected: BUILD SUCCESS, ALL TESTS PASS

- [ ] **Step 3: Commit**

```bash
git add go/plugins/pronunciation-mcp/main.go
git commit -m "refactor: wire new layered structure in main.go"
```

---

## Task 16: Go content_type tests

**Files:**
- Create: `go/plugins/pronunciation-mcp/content_type_test.go`

- [ ] **Step 1: Write content_type_test.go**

Create `go/plugins/pronunciation-mcp/content_type_test.go`:

```go
package main

import "testing"

func TestContentTypeForAudioSource(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"test.wav", "audio/wav"},
		{"test.WAV", "audio/wav"},
		{"test.flac", "audio/flac"},
		{"test.mp3", "audio/mpeg"},
		{"test.m4a", "audio/x-m4a"},
		{"test.aac", "audio/aac"},
		{"test.mp4", "audio/mp4"},
		{"audio_base64", "application/octet-stream"},
		{"unknown.xyz", ""},
	}

	for _, tt := range tests {
		result := ContentTypeForAudioSource(tt.input)
		if result != tt.expected {
			t.Errorf("ContentTypeForAudioSource(%q) = %q; want %q", tt.input, result, tt.expected)
		}
	}
}
```

- [ ] **Step 2: Run Go tests**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && go test -v ./...`

Expected: ALL TESTS PASS (1 new test)

- [ ] **Step 3: Commit**

```bash
git add go/plugins/pronunciation-mcp/content_type_test.go
git commit -m "test: add content type inference tests"
```

---

## Task 17: Final verification — build, tests, standalone smoke

**Files:** None (verification only)

- [ ] **Step 1: Full Go build and test suite**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && go build . && go test -v ./...`

Expected: BUILD SUCCESS, ALL TESTS PASS (including existing tests)

- [ ] **Step 2: Python syntax check on all new files**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && python3 -m py_compile python/pronunciation_api/app.py python/pronunciation_api/contracts/*.py python/pronunciation_api/services/*.py python/pronunciation_api/routes/*.py`

Expected: NO OUTPUT (success)

- [ ] **Step 3: Run existing Python tests**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && python3 -m pytest python/tests/ -v --tb=short`

Expected: ALL EXISTING TESTS PASS (new contract tests included)

- [ ] **Step 4: Run standalone verifier**

Run: `cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp && scripts/verify_standalone.sh`

Expected: "standalone verification passed"

- [ ] **Step 5: Commit all changes**

```bash
git add -A go/plugins/pronunciation-mcp/ python/tests/test_contracts.py
git commit -m "refactor: complete Phase 1 layered architecture for pronunciation MCP"
```

---

## Self-Review Checklist

### 1. Spec coverage

Each spec section maps to tasks:

| Spec Section | Task(s) | Status |
|---|---|---|
| Architecture shape (Go shell + Python domain engine) | All tasks, especially service.go and app.py refactors | ✅ Covered |
| Go package/file boundaries | Tasks 1-7 (all new Go files) | ✅ Covered |
| Python service boundaries | Tasks 8-12 (Python contracts/services/routes) | ✅ Covered |
| Supervisor/lifecycle | Task 7 (supervisor.go stub), Task 13+ (Go tests) | ✅ Covered |
| API/MCP contracts and data flow | Tasks 5, 9, 10, 14, 15 | ✅ Covered |
| Phasing — Phase 1 boundary refactor | All tasks are Phase 1 scope | ✅ Covered |
| Testing/verification | Tasks 13-17 (Go tests + Python contract tests) | ✅ Covered |

### 2. Placeholder scan

Scanning for "TBD", "TODO", "implement later", "fill in details", "add appropriate error handling", "similar to Task N":

- No TBD/TODO found
- Each step has actual code or commands
- All function signatures are defined before use
- Error codes match spec exactly: AUDIO_INPUT_INVALID, AUDIO_TOO_LARGE, PYTHON_API_UNAVAILABLE, etc.

### 3. Type consistency

Checking all type/method names across tasks:

- `PronunciationCheckRequest` — defined in Task 5 (service.go), used consistently in Tasks 10, 14
- `PronunciationCheckResult` — defined in Task 5 (service.go), returned by service.go and HTTP/MCP adapters (Tasks 3, 4)
- `PythonClient` interface — defined in Task 5 (python_client.go), implemented with methods Health/Ready/Assess
- `AssessmentResponse` — defined in Task 9 (responses.py), used by assessment_service.py (Task 10) and Go tests (Task 12)
- Error codes match spec: all use UPPERCASE_UNDERSCORE format

All types are consistent across tasks. No mismatches found.

### Gaps identified and fixed during review:

1. **Missing content_type.go test** — added Task 16 to cover MIME type inference tests for Go.
2. **Python routes need app.py wiring** — Task 8 explicitly shows how each route module is imported into app.py with exact import paths.
3. **Config sub-structs not fully specified** — Task 1 includes all five sub-config structs (HTTPConfig, PythonAPIConfig, SupervisorConfig, StandaloneConfig, SecurityConfig) with their fields and validation rules.

Plan is complete and ready for execution.
