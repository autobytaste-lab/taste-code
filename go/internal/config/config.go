package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Provider identifies an LLM backend.
type Provider string

const (
	ProviderAnthropic Provider = "anthropic"
	ProviderOpenAI    Provider = "openai"
	ProviderXAI       Provider = "xai"
	ProviderDashScope Provider = "dashscope"
)

func (p Provider) String() string { return string(p) }

// Model represents an LLM model identifier.
type Model struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name,omitempty"`
}

func (m Model) String() string { return m.Name }

// APIConfig holds credentials and endpoint settings for a single provider.
type APIConfig struct {
	Provider Provider  `json:"provider"`
	Model    *Model    `json:"model,omitempty"`
	BaseURL  *string   `json:"base_url,omitempty"`
	APIKey   string    `json:"-"` // never serialized
}

// CompactionConfig controls automatic session compaction behavior.
type CompactionConfig struct {
	InputTokenThreshold uint32 `json:"input_token_threshold"`
	MaxTokens           uint32 `json:"max_tokens,omitempty"`
	MinTokens           uint32 `json:"min_tokens,omitempty"`
}

// MCPConfig configures MCP server connections.
type MCPConfig struct {
	ServerName string            `json:"server_name"`
	Command    string            `json:"command"`
	Args       []string          `json:"args,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
}

// GitConfig holds git-related settings for the runtime.
type GitConfig struct {
	BranchPrefix   string `json:"branch_prefix"`
	AutoCreateRepo bool   `json:"auto_create_repo"`
}

// RuntimeConfig is the top-level configuration for the tastecode runtime.
type RuntimeConfig struct {
	APIKey          string            `json:"-"`
	DefaultProvider Provider          `json:"default_provider,omitempty"`
	Model           *Model            `json:"model,omitempty"`
	BaseURL         *string           `json:"base_url,omitempty"`
	Compaction      CompactionConfig  `json:"compaction,omitempty"`
	MCP             []MCPConfig       `json:"mcp_servers,omitempty"`
	Git             GitConfig         `json:"git,omitempty"`
	SystemPrompt    string            `json:"system_prompt,omitempty"`
	Temperature     *float64          `json:"temperature,omitempty"`
	MaxTokens       *int              `json:"max_tokens,omitempty"`
}

// DefaultRuntimeConfig returns a RuntimeConfig with sensible defaults.
func DefaultRuntimeConfig() *RuntimeConfig {
	return &RuntimeConfig{
		DefaultProvider: ProviderAnthropic,
		Model:           nil, // resolved at runtime from provider config
		Compaction: CompactionConfig{
			InputTokenThreshold: 120_000,
			MaxTokens:           8000,
			MinTokens:           500,
		},
		Git: GitConfig{
			BranchPrefix:   "claude/",
			AutoCreateRepo: true,
		},
	}
}

// LoadFromEnv reads configuration from environment variables.
func LoadFromEnv() *RuntimeConfig {
	cfg := DefaultRuntimeConfig()

	if apiKey := os.Getenv("TASTECODE_API_KEY"); apiKey != "" {
		cfg.APIKey = apiKey
	} else if anthropicKey := os.Getenv("ANTHROPIC_API_KEY"); anthropicKey != "" {
		cfg.APIKey = anthropicKey
	}

	if provider := os.Getenv("TASTECODE_PROVIDER"); provider != "" {
		cfg.DefaultProvider = Provider(provider)
	}

	if model := os.Getenv("TASTECODE_MODEL"); model != "" {
		cfg.Model = &Model{Name: model, DisplayName: model}
	}

	if baseURL := os.Getenv("TASTECODE_BASE_URL"); baseURL != "" {
		cfg.BaseURL = &baseURL
	}

	if thresholdStr := os.Getenv("TASTECODE_COMPACTION_THRESHOLD"); thresholdStr != "" {
		var threshold uint32
		fmt.Sscanf(thresholdStr, "%d", &threshold)
		if threshold > 0 {
			cfg.Compaction.InputTokenThreshold = threshold
		}
	}

	if tempStr := os.Getenv("TASTECODE_TEMPERATURE"); tempStr != "" {
		var temp float64
		fmt.Sscanf(tempStr, "%f", &temp)
		cfg.Temperature = &temp
	}

	return cfg
}

// LoadFromFile reads configuration from a JSON file.
func LoadFromFile(path string) (*RuntimeConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file %s: %w", path, err)
	}

	cfg := DefaultRuntimeConfig()
	if err := jsonUnmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config file %s: %w", path, err)
	}

	return cfg, nil
}

// LoadFromDir reads configuration from a directory containing tastecode config files.
func LoadFromDir(dir string) (*RuntimeConfig, error) {
	cfg := DefaultRuntimeConfig()

	// Try main config file first
	configPath := filepath.Join(dir, "tastecode.json")
	if data, err := os.ReadFile(configPath); err == nil {
		if err := jsonUnmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse %s: %w", configPath, err)
		}
	}

	// Merge environment variables (env takes precedence)
	envCfg := LoadFromEnv()
	if envCfg.APIKey != "" && cfg.APIKey == "" {
		cfg.APIKey = envCfg.APIKey
	}
	if envCfg.DefaultProvider != ProviderAnthropic || os.Getenv("TASTECODE_PROVIDER") != "" {
		cfg.DefaultProvider = envCfg.DefaultProvider
	}

	return cfg, nil
}

// Merge applies non-zero fields from other onto this config.
func (c *RuntimeConfig) Merge(other *RuntimeConfig) {
	if other == nil {
		return
	}
	if other.APIKey != "" && c.APIKey == "" {
		c.APIKey = other.APIKey
	}
	if other.DefaultProvider != "" {
		c.DefaultProvider = other.DefaultProvider
	}
	if other.Model != nil {
		c.Model = other.Model
	}
	if other.BaseURL != nil {
		c.BaseURL = other.BaseURL
	}
	if other.Compaction.InputTokenThreshold > 0 {
		c.Compaction.InputTokenThreshold = other.Compaction.InputTokenThreshold
	}
	if len(other.MCP) > 0 {
		c.MCP = append(c.MCP, other.MCP...)
	}
	if other.SystemPrompt != "" {
		c.SystemPrompt = other.SystemPrompt
	}
	if other.Temperature != nil {
		c.Temperature = other.Temperature
	}
	if other.MaxTokens != nil {
		c.MaxTokens = other.MaxTokens
	}
}

// Validate checks that the config is usable.
func (c *RuntimeConfig) Validate() error {
	if c.APIKey == "" {
		return fmt.Errorf("API key not configured: set TASTECODE_API_KEY or ANTHROPIC_API_KEY, or provide in tastecode.json")
	}

	switch c.DefaultProvider {
	case ProviderAnthropic, ProviderOpenAI, ProviderXAI, ProviderDashScope:
	default:
		return fmt.Errorf("unknown provider %q", c.DefaultProvider)
	}

	if c.Compaction.InputTokenThreshold == 0 {
		c.Compaction.InputTokenThreshold = 120_000
	}

	return nil
}

// --- JSON helpers (avoid import cycle with types package) ---

func jsonUnmarshal(data []byte, v interface{}) error {
	return unmarshalJSON(data, v)
}
