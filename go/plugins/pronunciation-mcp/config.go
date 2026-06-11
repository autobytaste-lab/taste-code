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
	DefaultModelID        = "moxeeeem/wav2vec2-finetuned-pronunciation-correction"
	DefaultMaxAudioBytes  = int64(10 * 1024 * 1024)
	DefaultHTTPTimeoutSec = 60
)

type Config struct {
	Version       string
	ModelURL      string
	ModelID       string
	ModelDir      string
	LocalAPIURL   string
	HFToken       string
	MaxAudioBytes int64
	HTTPTimeout   time.Duration
	Workspace     string
	CWD           string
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
	cwd := strings.TrimSpace(os.Getenv("TASTECODE_CWD"))
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}
	return Config{
		Version:       version,
		ModelURL:      strings.TrimSpace(envOrDefault("PRONUNCIATION_MODEL_URL", DefaultModelURL)),
		ModelID:       strings.TrimSpace(envOrDefault("PRONUNCIATION_MODEL_ID", DefaultModelID)),
		ModelDir:      strings.TrimSpace(os.Getenv("PRONUNCIATION_MODEL_DIR")),
		LocalAPIURL:   strings.TrimSpace(envOrDefault("PRONUNCIATION_LOCAL_API_URL", DefaultModelURL)),
		HFToken:       strings.TrimSpace(os.Getenv("HF_API_TOKEN")),
		MaxAudioBytes: maxBytes,
		HTTPTimeout:   time.Duration(timeoutSec) * time.Second,
		Workspace:     strings.TrimSpace(os.Getenv("TASTECODE_WORKSPACE")),
		CWD:           cwd,
	}, nil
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
