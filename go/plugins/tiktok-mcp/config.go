package main

import (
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
