package main

import (
	"bufio"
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
)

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
	AssessmentURL      string
	AuthUsername       string
	AuthPasswordSHA256 string
	Workspace          string
	CWD                string
}

// Sub-config structs for layered architecture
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
	PythonBin     string
	StartTimeout  time.Duration
	ReadinessURL  string
	RestartLimit  int
	RestartWindow time.Duration
	LogDir        string
}

type StandaloneConfig struct {
	BundleRoot string
	EnvFile    string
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
		EnvFile:    envOrDefault("PRONUNCIATION_MCP_ENV_FILE", ""),
	}
}

func (c *Config) Security() SecurityConfig {
	return SecurityConfig{
		AuthUsername:       c.AuthUsername,
		AuthPasswordSHA256: c.AuthPasswordSHA256,
		CORSOrigins:        c.HTTPAllowedOrigins,
	}
}

func NewConfigFromEnv(version string) (Config, error) {
	loadPluginDotEnv()
	maxBytes, err := envInt64("PRONUNCIATION_MAX_AUDIO_BYTES", DefaultMaxAudioBytes)
	if err != nil {
		return Config{}, err
	}
	if maxBytes <= 0 {
		return Config{}, fmt.Errorf("PRONUNCIATION_MAX_AUDIO_BYTES must be greater than zero")
	}
	timeoutSec, err := envInt64("PRONUNCIATION_HTTP_TIMEOUT_SECONDS", DefaultHTTPTimeoutSec)
	if err != nil {
		return Config{}, err
	}
	if timeoutSec <= 0 {
		return Config{}, fmt.Errorf("PRONUNCIATION_HTTP_TIMEOUT_SECONDS must be greater than zero")
	}
	httpPort, err := envInt64("PRONUNCIATION_HTTP_PORT", DefaultHTTPPort)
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
	return Config{
		Version:            version,
		ModelURL:           strings.TrimSpace(envOrDefault("PRONUNCIATION_MODEL_URL", DefaultModelURL)),
		ModelID:            strings.TrimSpace(envOrDefault("PRONUNCIATION_MODEL_ID", DefaultModelID)),
		ModelDir:           strings.TrimSpace(os.Getenv("PRONUNCIATION_MODEL_DIR")),
		LocalAPIURL:        strings.TrimSpace(envOrDefault("PRONUNCIATION_LOCAL_API_URL", DefaultModelURL)),
		HFToken:            strings.TrimSpace(os.Getenv("HF_API_TOKEN")),
		MaxAudioBytes:      maxBytes,
		HTTPTimeout:        time.Duration(timeoutSec) * time.Second,
		HTTPHost:           strings.TrimSpace(envOrDefault("PRONUNCIATION_HTTP_HOST", DefaultHTTPHost)),
		HTTPPort:           httpPort,
		HTTPServeUI:        envBool("PRONUNCIATION_HTTP_SERVE_UI", false),
		HTTPUIDir:          strings.TrimSpace(envOrDefault("PRONUNCIATION_HTTP_UI_DIR", DefaultHTTPUIDir)),
		HTTPAllowedOrigins: envCSV("PRONUNCIATION_HTTP_ALLOWED_ORIGINS"),
		HTTPAllowAudioPath: envBool("PRONUNCIATION_HTTP_ALLOW_AUDIO_PATH", false),
		HTTPRequireHTTPS:   envBool("PRONUNCIATION_HTTP_REQUIRE_HTTPS", false),
		AssessmentURL:      strings.TrimSpace(os.Getenv("PRONUNCIATION_ASSESSMENT_URL")),
		AuthUsername:       strings.TrimSpace(os.Getenv("PRONUNCIATION_AUTH_USERNAME")),
		AuthPasswordSHA256: strings.ToLower(strings.TrimSpace(os.Getenv("PRONUNCIATION_AUTH_PASSWORD_SHA256"))),
		Workspace:          strings.TrimSpace(os.Getenv("TASTECODE_WORKSPACE")),
		CWD:                cwd,
	}, nil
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

func envOrDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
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

func loadPluginDotEnv() {
	for _, path := range candidateDotEnvPaths() {
		if path == "" {
			continue
		}
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			continue
		}
		loadDotEnvFile(path)
		return
	}
}

func candidateDotEnvPaths() []string {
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
	add(os.Getenv("PRONUNCIATION_MCP_ENV_FILE"))
	if wd, err := os.Getwd(); err == nil {
		add(filepath.Join(wd, ".env"))
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		add(filepath.Join(dir, ".env"))
		add(filepath.Join(filepath.Dir(dir), ".env"))
	}
	return paths
}

func loadDotEnvFile(path string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		key, value, ok := parseDotEnvLine(scanner.Text())
		if !ok || strings.TrimSpace(os.Getenv(key)) != "" {
			continue
		}
		_ = os.Setenv(key, value)
	}
}

func parseDotEnvLine(line string) (string, string, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	line = strings.TrimPrefix(line, "export ")
	key, value, ok := strings.Cut(line, "=")
	if !ok {
		return "", "", false
	}
	key = strings.TrimSpace(key)
	if key == "" || strings.ContainsAny(key, " \t") {
		return "", "", false
	}
	value = strings.TrimSpace(value)
	if len(value) >= 2 {
		quote := value[0]
		if (quote == '\'' || quote == '"') && value[len(value)-1] == quote {
			value = value[1 : len(value)-1]
		}
	}
	return key, value, true
}
