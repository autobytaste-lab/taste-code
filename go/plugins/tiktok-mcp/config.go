// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	ServerName              = "tiktok-mcp"
	DefaultAuthBaseURL      = "https://www.tiktok.com/v2/auth/authorize/"
	DefaultAPIBaseURL       = "https://open.tiktokapis.com"
	DefaultRedirectURI      = "http://127.0.0.1:8765/api/oauth/tiktok/callback"
	DefaultTokenDirRelative = ".config/mcp-tiktok"
)

type Config struct {
	Version      string
	ClientKey    string
	ClientSecret string
	RedirectURI  string
	AuthBaseURL  string
	APIBaseURL   string
	TokenDir     string
	HTTPTimeout  time.Duration
}

func NewConfigFromEnv(version string) (Config, error) {
	loadPluginDotEnv()
	home, _ := os.UserHomeDir()
	tokenDir := strings.TrimSpace(os.Getenv("TIKTOK_TOKEN_DIR"))
	if tokenDir == "" && home != "" {
		tokenDir = filepath.Join(home, DefaultTokenDirRelative)
	}
	return Config{
		Version:      version,
		ClientKey:    strings.TrimSpace(os.Getenv("TIKTOK_CLIENT_KEY")),
		ClientSecret: strings.TrimSpace(os.Getenv("TIKTOK_CLIENT_SECRET")),
		RedirectURI:  envOrDefault("TIKTOK_REDIRECT_URI", DefaultRedirectURI),
		AuthBaseURL:  envOrDefault("TIKTOK_AUTH_BASE", DefaultAuthBaseURL),
		APIBaseURL:   strings.TrimRight(envOrDefault("TIKTOK_API_BASE", DefaultAPIBaseURL), "/"),
		TokenDir:     tokenDir,
		HTTPTimeout:  30 * time.Second,
	}, nil
}

func envOrDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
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

	add(os.Getenv("TIKTOK_MCP_ENV_FILE"))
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
		if !ok {
			continue
		}
		if strings.TrimSpace(os.Getenv(key)) != "" {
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
