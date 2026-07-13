// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	ServerName            = "pronunciation-mcp"
	DefaultModelURL       = "http://127.0.0.1:18765/transcribe"
	DefaultModelID        = "KoelLabs/xlsr-english-01"
	DefaultMaxAudioBytes  = int64(10 * 1024 * 1024)
	DefaultHTTPTimeoutSec = 60
	DefaultHTTPHost       = "127.0.0.1"
	DefaultHTTPPort       = int64(18766)
	DefaultHTTPUIDir      = "ui/dist"
	DefaultRatePerSecond  = 10.0
	DefaultRateBurst      = 20
	DefaultAudioRatePerSecond = 2.0
	DefaultAudioRateBurst     = 5
	AuthModeBasic       = "basic"
	AuthModeCloudflare  = "cloudflare"
	AuthModeHybrid      = "hybrid"
)

// JSONConfig mirrors the config.json structure for reading.
type JSONConfig struct {
	API      *JSONAPIConfig      `json:"api,omitempty"`
	HTTP     *JSONHTTPConfig     `json:"http,omitempty"`
	Auth     *JSONAuthConfig     `json:"auth,omitempty"`
	Models   *JSONModelsConfig   `json:"models,omitempty"`
	Learning *JSONLearningConfig `json:"learning,omitempty"`
	Provider *JSONProviderConfig `json:"provider,omitempty"`
	Server   *JSONServerConfig   `json:"server,omitempty"`
}

type JSONAPIConfig struct {
	Host                 string `json:"host,omitempty"`
	Port                 int    `json:"port,omitempty"`
	Diagnostics          *bool  `json:"diagnostics,omitempty"`
	ReadyRequiresModel   *bool  `json:"ready_requires_model,omitempty"`
	PreloadModel         *bool  `json:"preload_model,omitempty"`
	EnableWarmupEndpoint *bool  `json:"enable_warmup_endpoint,omitempty"`
}

type JSONHTTPConfig struct {
	Host              string   `json:"host,omitempty"`
	Port              int      `json:"port,omitempty"`
	ServeUI           *bool    `json:"serve_ui,omitempty"`
	UIDir             string   `json:"ui_dir,omitempty"`
	AllowedOrigins    []string `json:"allowed_origins,omitempty"`
	AllowAudioPath    *bool    `json:"allow_audio_path,omitempty"`
	RequireHTTPS      *bool    `json:"require_https,omitempty"`
	AllowedIPs        []string `json:"allowed_ips,omitempty"`
	RateLimitPerSecond *float64 `json:"rate_limit_per_second,omitempty"`
	RateLimitBurst    *int     `json:"rate_limit_burst,omitempty"`
}

type JSONAuthConfig struct {
	Username       string `json:"username,omitempty"`
	PasswordSHA256 string `json:"password_sha256,omitempty"`
	Mode           string `json:"mode,omitempty"`
	Cloudflare     *JSONCloudflareConfig `json:"cloudflare,omitempty"`
}

// JSONCloudflareConfig contains Cloudflare Zero Trust / Access settings.
type JSONCloudflareConfig struct {
	Enabled           *bool  `json:"enabled,omitempty"`
	AccessAuthDomain  string `json:"access_auth_domain,omitempty"`
	PolicyAudience    string `json:"policy_audience,omitempty"`
	ServiceTokenID    string `json:"service_token_id,omitempty"`
	ServiceTokenSecret string `json:"service_token_secret,omitempty"`
	TrustProxy        *bool  `json:"trust_proxy,omitempty"`
}

type JSONModelsConfig struct {
	ASR         *JSONModelConfig `json:"asr,omitempty"`
	Alignment   *JSONModelConfig `json:"alignment,omitempty"`
	FallbackASR *JSONModelConfig `json:"fallback_asr,omitempty"`
	LLM         *JSONModelConfig `json:"llm,omitempty"`
	VLM         *JSONModelConfig `json:"vlm,omitempty"`
	TTS         *JSONTTSConfig   `json:"tts,omitempty"`
	DownloadMode string          `json:"download_mode,omitempty"`
}

type JSONModelConfig struct {
	ModelID string `json:"model_id,omitempty"`
	ModelDir string `json:"model_dir,omitempty"`
}

type JSONTTSConfig struct {
	ModelID         string `json:"model_id,omitempty"`
	ModelDir        string `json:"model_dir,omitempty"`
	VocoderModelID  string `json:"vocoder_model_id,omitempty"`
	VocoderModelDir string `json:"vocoder_model_dir,omitempty"`
}

type JSONLearningConfig struct {
	STTProvider        string          `json:"stt_provider,omitempty"`
	STTModel           string          `json:"stt_model,omitempty"`
	STTFallback        string          `json:"stt_fallback,omitempty"`
	STTLanguage        string          `json:"stt_language,omitempty"`
	ChatBaseURL        string          `json:"chat_base_url,omitempty"`
	ChatModel          string          `json:"chat_model,omitempty"`
	HTTPTimeoutSeconds int             `json:"http_timeout_seconds,omitempty"`
	TTSModel           string          `json:"tts_model,omitempty"`
	TTSCacheEnabled    *bool           `json:"tts_cache_enabled,omitempty"`
	CORSOrigins        string          `json:"cors_origins,omitempty"`
	DFlash             *JSONDFlashConfig `json:"dflash,omitempty"`
}

type JSONDFlashConfig struct {
	AutoStart      *bool  `json:"auto_start,omitempty"`
	Root           string `json:"root,omitempty"`
	Model          string `json:"model,omitempty"`
	DraftModel     string `json:"draft_model,omitempty"`
	ServedName     string `json:"served_name,omitempty"`
	Port           int    `json:"port,omitempty"`
	Host           string `json:"host,omitempty"`
	BlockSize      int    `json:"block_size,omitempty"`
	MaxTokens      int    `json:"max_tokens,omitempty"`
	EnableThinking *bool  `json:"enable_thinking,omitempty"`
	Instances      int    `json:"instances,omitempty"`
}

type JSONProviderConfig struct {
	Pronunciation          string  `json:"pronunciation,omitempty"`
	MFACommand             string  `json:"mfa_command,omitempty"`
}

type JSONServerConfig struct {
	MaxAudioBytes      int64  `json:"max_audio_bytes,omitempty"`
	HTTPTimeoutSeconds int    `json:"http_timeout_seconds,omitempty"`
	ModelURL           string `json:"model_url,omitempty"`
	LocalAPIURL        string `json:"local_api_url,omitempty"`
	AssessmentURL      string `json:"assessment_url,omitempty"`
	FFmpegBin          string `json:"ffmpeg_bin,omitempty"`
	HFAPIToken         string `json:"hf_api_token,omitempty"`
}

type Config struct {
	Version            string
	ModelURL           string
	ModelID            string
	ModelDir           string
	LocalAPIURL        string
	HFToken            string
	MaxAudioBytes      int64
	HTTPTimeout        time.Duration
	HTTPHost           string
	HTTPPort           int64
	HTTPServeUI        bool
	HTTPUIDir          string
	HTTPAllowedOrigins []string
	HTTPAllowAudioPath bool
	HTTPRequireHTTPS   bool
	HTTPAllowedIPs     []string
	HTTPRateLimitPerSecond float64
	HTTPRateLimitBurst     int
	AssessmentURL      string
	AuthUsername       string
	AuthPasswordSHA256 string
	AuthMode           string
	CFAccessAuthDomain string
	CFPolicyAudience   string
	CFServiceTokenID   string
	CFServiceTokenSecret string
	CFTrustProxy       bool
	Workspace          string
	CWD                string
}

type HTTPConfig struct {
	Host           string
	Port           int64
	ServeUI        bool
	UIDir          string
	AllowedOrigins []string
	AllowAudioPath bool
	RequireHTTPS   bool
	AllowedIPs     []string
	RateLimitPerSecond float64
	RateLimitBurst     int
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
	PythonBin     string
	StartTimeout  time.Duration
	ReadinessURL  string
	RestartLimit  int
	RestartWindow time.Duration
	LogDir        string
}

type StandaloneConfig struct {
	BundleRoot string
	ConfigFile string
}

type SecurityConfig struct {
	AuthUsername       string
	AuthPasswordSHA256 string
	CORSOrigins        []string
}

func (c *Config) HTTP() HTTPConfig {
	return HTTPConfig{
		Host:           c.HTTPHost,
		Port:           c.HTTPPort,
		ServeUI:        c.HTTPServeUI,
		UIDir:          c.HTTPUIDir,
		AllowedOrigins: c.HTTPAllowedOrigins,
		AllowAudioPath: c.HTTPAllowAudioPath,
		RequireHTTPS:   c.HTTPRequireHTTPS,
		AllowedIPs:     c.HTTPAllowedIPs,
		RateLimitPerSecond: c.HTTPRateLimitPerSecond,
		RateLimitBurst:     c.HTTPRateLimitBurst,
	}
}

func (c *Config) PythonAPI() PythonAPIConfig {
	return PythonAPIConfig{
		ModelURL: c.ModelURL,
		ModelDir: c.ModelDir,
		LocalAPI: c.LocalAPIURL,
		HFToken:  c.HFToken,
		Timeout:  c.HTTPTimeout,
		MaxBytes: c.MaxAudioBytes,
	}
}

func (c *Config) Supervisor() SupervisorConfig {
	return SupervisorConfig{
		PythonBin:     envOrDefault("PRONUNCIATION_PYTHON_BIN", ""),
		StartTimeout:  30 * time.Second,
		ReadinessURL:  c.LocalAPIURL + "/ready",
		RestartLimit:  5,
		RestartWindow: 60 * time.Second,
		LogDir:        "runtime/logs",
	}
}

func (c *Config) Standalone() StandaloneConfig {
	return StandaloneConfig{
		BundleRoot: "",
		ConfigFile: envOrDefault("PRONUNCIATION_MCP_CONFIG_FILE", ""),
	}
}

func (c *Config) Security() SecurityConfig {
	return SecurityConfig{
		AuthUsername:       c.AuthUsername,
		AuthPasswordSHA256: c.AuthPasswordSHA256,
		CORSOrigins:        c.HTTPAllowedOrigins,
	}
}

// loadJSONConfig reads config.json from the plugin root and returns the parsed
// JSONConfig struct. Returns nil (no error) if the file does not exist.
func loadJSONConfig() *JSONConfig {
	for _, path := range candidateConfigPaths() {
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var cfg JSONConfig
		if err := json.Unmarshal(data, &cfg); err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to parse %s: %v\n", path, err)
			continue
		}
		return &cfg
	}
	return nil
}

func candidateConfigPaths() []string {
	seen := map[string]bool{}
	var paths []string
	add := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		if !seen[path] {
			seen[path] = true
			paths = append(paths, path)
		}
	}
	// Explicit env var override
	add(os.Getenv("PRONUNCIATION_MCP_CONFIG_FILE"))
	// Next to the executable
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		add(filepath.Join(dir, "config.json"))
		add(filepath.Join(filepath.Dir(dir), "config.json"))
	}
	// Current working directory
	if wd, err := os.Getwd(); err == nil {
		add(filepath.Join(wd, "config.json"))
	}
	return paths
}

// NewConfigFromEnv creates Config from environment variables with JSON config
// as the baseline and env vars as overrides.
func NewConfigFromEnv(version string) (Config, error) {
	// Load baseline from config.json
	jsonCfg := loadJSONConfig()

	// Read each field: env var > JSON config > code default
	maxBytes, err := envInt64("PRONUNCIATION_MAX_AUDIO_BYTES", jsonInt64(jsonCfg, "server.max_audio_bytes", DefaultMaxAudioBytes))
	if err != nil {
		return Config{}, err
	}
	if maxBytes <= 0 {
		return Config{}, fmt.Errorf("PRONUNCIATION_MAX_AUDIO_BYTES must be greater than zero")
	}

	timeoutSec, err := envInt64("PRONUNCIATION_HTTP_TIMEOUT_SECONDS", jsonInt64(jsonCfg, "server.http_timeout_seconds", DefaultHTTPTimeoutSec))
	if err != nil {
		return Config{}, err
	}
	if timeoutSec <= 0 {
		return Config{}, fmt.Errorf("PRONUNCIATION_HTTP_TIMEOUT_SECONDS must be greater than zero")
	}

	httpPort, err := envInt64("PRONUNCIATION_HTTP_PORT", jsonInt64(jsonCfg, "http.port", DefaultHTTPPort))
	if err != nil {
		return Config{}, err
	}
	if httpPort <= 0 || httpPort > 65535 {
		return Config{}, fmt.Errorf("PRONUNCIATION_HTTP_PORT must be between 1 and 65535")
	}

	cwd := strings.TrimSpace(os.Getenv("TASTECODE_CWD"))
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}

	// Helper: env var > JSON path > fallback
	envOrJSON := func(envKey, jsonPath, fallback string) string {
		val := strings.TrimSpace(os.Getenv(envKey))
		if val != "" {
			return val
		}
		val = jsonString(jsonCfg, jsonPath, "")
		if val != "" {
			return val
		}
		return fallback
	}

	envOrJSONPort := func(envKey string, jsonPath string, fallback int64) int64 {
		if v, err := envInt64(envKey, -1); err == nil && v >= 0 {
			return v
		}
		return jsonInt64(jsonCfg, jsonPath, fallback)
	}

	return Config{
		Version:            version,
		ModelURL:           envOrJSON("PRONUNCIATION_MODEL_URL", "server.model_url", DefaultModelURL),
		ModelID:            envOrJSON("PRONUNCIATION_MODEL_ID", "models.asr.model_id", DefaultModelID),
		ModelDir:           envOrJSON("PRONUNCIATION_MODEL_DIR", "models.asr.model_dir", ""),
		LocalAPIURL:        envOrJSON("PRONUNCIATION_LOCAL_API_URL", "server.local_api_url", DefaultModelURL),
		HFToken:            envOrJSON("HF_API_TOKEN", "server.hf_api_token", ""),
		MaxAudioBytes:      maxBytes,
		HTTPTimeout:        time.Duration(timeoutSec) * time.Second,
		HTTPHost:           envOrJSON("PRONUNCIATION_HTTP_HOST", "http.host", DefaultHTTPHost),
		HTTPPort:           envOrJSONPort("PRONUNCIATION_HTTP_PORT", "http.port", DefaultHTTPPort),
		HTTPServeUI:        envOrJSONBool("PRONUNCIATION_HTTP_SERVE_UI", jsonBool(jsonCfg, "http.serve_ui", false)),
		HTTPUIDir:          envOrJSON("PRONUNCIATION_HTTP_UI_DIR", "http.ui_dir", DefaultHTTPUIDir),
		HTTPAllowedOrigins: envCSVOrJSON(jsonCfg, "PRONUNCIATION_HTTP_ALLOWED_ORIGINS", "http.allowed_origins"),
		HTTPAllowAudioPath: envOrJSONBool("PRONUNCIATION_HTTP_ALLOW_AUDIO_PATH", jsonBool(jsonCfg, "http.allow_audio_path", false)),
		HTTPRequireHTTPS:   envOrJSONBool("PRONUNCIATION_HTTP_REQUIRE_HTTPS", jsonBool(jsonCfg, "http.require_https", false)),
		HTTPAllowedIPs:     envCSVOrJSON(jsonCfg, "PRONUNCIATION_HTTP_ALLOWED_IPS", "http.allowed_ips"),
		HTTPRateLimitPerSecond: envFloat64("PRONUNCIATION_HTTP_RATE_LIMIT_PER_SECOND", jsonFloat64(jsonCfg, "http.rate_limit_per_second", DefaultRatePerSecond)),
		HTTPRateLimitBurst:     int(envOrJSONPort("PRONUNCIATION_HTTP_RATE_LIMIT_BURST", "http.rate_limit_burst", DefaultRateBurst)),
		AssessmentURL:      envOrJSON("PRONUNCIATION_ASSESSMENT_URL", "server.assessment_url", ""),
		AuthUsername:       envOrJSON("PRONUNCIATION_AUTH_USERNAME", "auth.username", ""),
		AuthPasswordSHA256: strings.ToLower(envOrJSON("PRONUNCIATION_AUTH_PASSWORD_SHA256", "auth.password_sha256", "")),
		AuthMode:           envOrJSON("PRONUNCIATION_AUTH_MODE", "auth.mode", ""),
		CFAccessAuthDomain: envOrJSON("PRONUNCIATION_CF_ACCESS_AUTH_DOMAIN", "auth.cloudflare.access_auth_domain", ""),
		CFPolicyAudience:   envOrJSON("PRONUNCIATION_CF_POLICY_AUDIENCE", "auth.cloudflare.policy_audience", ""),
		CFServiceTokenID:   envOrJSON("PRONUNCIATION_CF_SERVICE_TOKEN_ID", "auth.cloudflare.service_token_id", ""),
		CFServiceTokenSecret: envOrJSON("PRONUNCIATION_CF_SERVICE_TOKEN_SECRET", "auth.cloudflare.service_token_secret", ""),
		CFTrustProxy:       envOrJSONBool("PRONUNCIATION_CF_TRUST_PROXY", jsonBool(jsonCfg, "auth.cloudflare.trust_proxy", false)),
		Workspace:          strings.TrimSpace(os.Getenv("TASTECODE_WORKSPACE")),
		CWD:                cwd,
	}, nil
}

// --- JSON helpers (dotted-path access) ---

func jsonString(cfg *JSONConfig, path, fallback string) string {
	if cfg == nil {
		return fallback
	}
	parts := strings.Split(path, ".")
	val := jsonLookup(cfg, parts)
	if s, ok := val.(string); ok {
		return s
	}
	return fallback
}

func jsonInt64(cfg *JSONConfig, path string, fallback int64) int64 {
	if cfg == nil {
		return fallback
	}
	parts := strings.Split(path, ".")
	val := jsonLookup(cfg, parts)
	switch v := val.(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	return fallback
}

func jsonBool(cfg *JSONConfig, path string, fallback bool) bool {
	if cfg == nil {
		return fallback
	}
	parts := strings.Split(path, ".")
	val := jsonLookup(cfg, parts)
	if b, ok := val.(bool); ok {
		return b
	}
	return fallback
}

func jsonFloat64(cfg *JSONConfig, path string, fallback float64) float64 {
	if cfg == nil {
		return fallback
	}
	parts := strings.Split(path, ".")
	val := jsonLookup(cfg, parts)
	switch v := val.(type) {
	case float64:
		return v
	case int64:
		return float64(v)
	case int:
		return float64(v)
	}
	return fallback
}

func jsonStringSlice(cfg *JSONConfig, path string) []string {
	if cfg == nil {
		return nil
	}
	parts := strings.Split(path, ".")
	val := jsonLookup(cfg, parts)
	if arr, ok := val.([]any); ok {
		var result []string
		for _, item := range arr {
			if s, ok := item.(string); ok {
				result = append(result, s)
			}
		}
		return result
	}
	return nil
}

func jsonLookup(cfg *JSONConfig, parts []string) any {
	if len(parts) == 0 || cfg == nil {
		return nil
	}
	var current any = cfg
	for _, part := range parts {
		m, ok := current.(map[string]any)
		if !ok {
			// Try the struct fields (first-level only for simplicity)
			switch v := current.(type) {
			case *JSONConfig:
				m = jsonConfigToMap(v)
			default:
				return nil
			}
		}
		current = m[part]
		if current == nil {
			return nil
		}
	}
	return current
}

func jsonConfigToMap(cfg *JSONConfig) map[string]any {
	m := make(map[string]any)
	if cfg.API != nil {
		m["api"] = cfg.API
	}
	if cfg.HTTP != nil {
		m["http"] = cfg.HTTP
	}
	if cfg.Auth != nil {
		m["auth"] = cfg.Auth
	}
	if cfg.Models != nil {
		m["models"] = cfg.Models
	}
	if cfg.Learning != nil {
		m["learning"] = cfg.Learning
	}
	if cfg.Provider != nil {
		m["provider"] = cfg.Provider
	}
	if cfg.Server != nil {
		m["server"] = cfg.Server
	}
	return m
}

// --- Env helper wrappers that prefer env vars over JSON ---

func envOrJSONBool(envKey string, jsonFallback bool) bool {
	val := strings.ToLower(strings.TrimSpace(os.Getenv(envKey)))
	if val == "" {
		return jsonFallback
	}
	switch val {
	case "1", "true", "yes", "y", "on":
		return true
	case "0", "false", "no", "n", "off":
		return false
	default:
		return jsonFallback
	}
}

func envCSVOrJSON(cfg *JSONConfig, envKey, jsonPath string) []string {
	val := strings.TrimSpace(os.Getenv(envKey))
	if val != "" {
		var values []string
		for _, part := range strings.Split(val, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				values = append(values, part)
			}
		}
		return values
	}
	return jsonStringSlice(cfg, jsonPath)
}

// --- Legacy env helpers (kept for compat but no longer load .env) ---

func envOrDefault(envKey, fallback string) string {
	value := strings.TrimSpace(os.Getenv(envKey))
	if value == "" {
		return fallback
	}
	return value
}

func envBool(key string, fallback bool) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if value == "" {
		return fallback
	}
	switch value {
	case "1", "true", "yes", "y", "on":
		return true
	case "0", "false", "no", "n", "off":
		return false
	default:
		return fallback
	}
}

func envCSV(key string) []string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return nil
	}
	var values []string
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			values = append(values, part)
		}
	}
	return values
}

func envInt64(key string, fallback int64) (int64, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return parsed, nil
}

func envFloat64(key string, fallback float64) float64 {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return fallback
	}
	return parsed
}
