// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Config struct: loads settings from disk (.tastecode/settings.json, .tastecode.json), merges layers (global → project-local → local overrides), applies env var overrides, and produces the final RuntimeConfig used by all downstream packages.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Config holds all application configuration settings.
type Config struct {
	Model       string                 `json:"model"`
	Provider    string                 `json:"provider"`
	APIKey      string                 `json:"api_key,omitempty"`
	BaseURL     string                 `json:"base_url,omitempty"`
	MaxTokens   int                    `json:"max_tokens"`
	Temperature float64                `json:"temperature"`
	Theme       string                 `json:"theme"` // "dark", "light", "auto"
	Lang        string                 `json:"lang"`  // language for responses
	Tools       ToolConfig             `json:"tools"`
	MCP         MCPConfig              `json:"mcp"`
	Git         GitConfig              `json:"git"`
	Policy      PolicyConfig           `json:"policy"`
	Plugins     []string               `json:"plugins"`
	Custom      map[string]interface{} `json:"custom,omitempty"`
}

// ToolConfig holds tool-specific settings.
type ToolConfig struct {
	BashEnabled     bool   `json:"bash_enabled"`
	FileOpsEnabled  bool   `json:"file_ops_enabled"`
	WebFetchEnabled bool   `json:"web_fetch_enabled"`
	SandboxMode     string // "off", "sandboxed", "strict"
}

// MCPConfig holds MCP server configuration.
type MCPConfig struct {
	StdioServers []MCPServerConfig `json:"stdio_servers,omitempty"`
	HTTPServers  []string          `json:"http_servers,omitempty"`
	MaxRetries   int               `json:"max_retries"`
	Timeout      int               `json:"timeout_ms"`
}

// MCPServerConfig defines a single MCP server.
type MCPServerConfig struct {
	Name    string            `json:"name"`
	Command string            `json:"command"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

// GitConfig holds git workflow settings.
type GitConfig struct {
	AutoCommit   bool   `json:"auto_commit"`
	BranchPrefix string `json:"branch_prefix"` // e.g., "tastecode/"
	CommitMsg    string `json:"commit_msg"`
	PRAutoCreate bool   `json:"pr_auto_create"`
}

// PolicyConfig holds policy engine settings.
type PolicyConfig struct {
	Mode            string   // "enforce", "audit", "off"
	MaxToolCalls    int      `json:"max_tool_calls_per_turn"`
	BlockedCommands []string `json:"blocked_commands,omitempty"`
	AllowedPaths    []string `json:"allowed_paths,omitempty"`
}

// Manager handles loading, saving, and accessing configuration.
type Manager struct {
	mu     sync.RWMutex
	config *Config
	path   string
	dirty  bool
	hooks  []func(*Config)
}

// NewManager creates a config manager that loads from the given path.
func NewManager(path string) (*Manager, error) {
	m := &Manager{
		path:   path,
		config: defaultConfig(),
	}

	if err := m.load(); err != nil {
		// If file doesn't exist, use defaults and save
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("load config: %w", err)
		}
		if err := m.save(); err != nil {
			return nil, fmt.Errorf("save default config: %w", err)
		}
	}

	return m, nil
}

// Get returns the current configuration.
func (m *Manager) Get() *Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.config
}

// Set updates a specific config field.
func (m *Manager) Set(key string, value interface{}) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	switch key {
	case "model":
		if s, ok := value.(string); ok {
			m.config.Model = s
		}
	case "provider":
		if s, ok := value.(string); ok {
			m.config.Provider = s
		}
	case "api_key":
		if s, ok := value.(string); ok {
			m.config.APIKey = s
		}
	case "base_url":
		if s, ok := value.(string); ok {
			m.config.BaseURL = s
		}
	case "max_tokens":
		if n, ok := value.(int); ok {
			m.config.MaxTokens = n
		}
	case "temperature":
		if f, ok := value.(float64); ok {
			m.config.Temperature = f
		}
	case "theme":
		if s, ok := value.(string); ok {
			m.config.Theme = s
		}
	case "lang":
		if s, ok := value.(string); ok {
			m.config.Lang = s
		}
	default:
		if m.config.Custom == nil {
			m.config.Custom = make(map[string]interface{})
		}
		m.config.Custom[key] = value
	}

	m.dirty = true
	m.fireHooks()
	return m.saveLocked()
}

// Reset restores default configuration.
func (m *Manager) Reset() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.config = defaultConfig()
	m.dirty = true
	return m.saveLocked()
}

// OnChange registers a callback that fires when config changes.
func (m *Manager) OnChange(fn func(*Config)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hooks = append(m.hooks, fn)
}

// load reads configuration from disk.
func (m *Manager) load() error {
	data, err := os.ReadFile(m.path)
	if err != nil {
		return err
	}

	defaults := defaultConfig()
	if err := json.Unmarshal(data, &defaults); err != nil {
		return fmt.Errorf("parse config: %w", err)
	}

	m.mu.Lock()
	m.config = defaults
	m.dirty = false
	m.mu.Unlock()

	return nil
}

// save writes configuration to disk.
func (m *Manager) save() error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.saveLocked()
}

// saveLocked writes the config without acquiring the lock (caller must hold it).
func (m *Manager) saveLocked() error {
	if !m.dirty {
		return nil
	}

	data, err := json.MarshalIndent(m.config, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	dir := filepath.Dir(m.path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	if err := os.WriteFile(m.path, data, 0644); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	m.dirty = false
	return nil
}

// fireHooks notifies all registered change listeners.
func (m *Manager) fireHooks() {
	configCopy := *m.config
	for _, fn := range m.hooks {
		fn(&configCopy)
	}
}

// defaultConfig returns the application defaults.
func defaultConfig() *Config {
	return &Config{
		Model:       "claude-sonnet-4-20250514",
		Provider:    "anthropic",
		MaxTokens:   8192,
		Temperature: 0.7,
		Theme:       "auto",
		Lang:        "en",
		Tools: ToolConfig{
			BashEnabled:     true,
			FileOpsEnabled:  true,
			WebFetchEnabled: false,
			SandboxMode:     "off",
		},
		MCP: MCPConfig{
			MaxRetries: 3,
			Timeout:    30000,
		},
		Git: GitConfig{
			AutoCommit:   true,
			BranchPrefix: "tastecode/",
			CommitMsg:    "tastecode: auto-commit",
			PRAutoCreate: false,
		},
		Policy: PolicyConfig{
			Mode:            "enforce",
			MaxToolCalls:    10,
			BlockedCommands: []string{"rm -rf /", "sudo", "mkfs"},
		},
	}
}
