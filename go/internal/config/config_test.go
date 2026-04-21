package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultRuntimeConfig(t *testing.T) {
	cfg := DefaultRuntimeConfig()

	if cfg.DefaultProvider != ProviderAnthropic {
		t.Errorf("expected default provider %q, got %q", ProviderAnthropic, cfg.DefaultProvider)
	}

	if cfg.Compaction.InputTokenThreshold != 120_000 {
		t.Errorf("expected compaction threshold 120000, got %d", cfg.Compaction.InputTokenThreshold)
	}

	if cfg.Compaction.MaxTokens != 8000 {
		t.Errorf("expected max tokens 8000, got %d", cfg.Compaction.MaxTokens)
	}

	if cfg.Git.BranchPrefix != "claude/" {
		t.Errorf("expected git branch prefix %q, got %q", "claude/", cfg.Git.BranchPrefix)
	}

	if cfg.Model != nil {
		t.Error("expected default model to be nil")
	}
}

func TestProviderString(t *testing.T) {
	tests := []struct {
		provider Provider
		want     string
	}{
		{ProviderAnthropic, "anthropic"},
		{ProviderOpenAI, "openai"},
		{ProviderXAI, "xai"},
		{ProviderDashScope, "dashscope"},
	}

	for _, tt := range tests {
		if got := tt.provider.String(); got != tt.want {
			t.Errorf("Provider(%q).String() = %q, want %q", tt.provider, got, tt.want)
		}
	}
}

func TestModelString(t *testing.T) {
	m := Model{Name: "claude-sonnet-4-20250514", DisplayName: "Sonnet 4"}
	if got := m.String(); got != "claude-sonnet-4-20250514" {
		t.Errorf("Model.String() = %q, want %q", got, "claude-sonnet-4-20250514")
	}
}

func TestLoadFromEnv(t *testing.T) {
	// Save and restore original env vars
	origKey := os.Getenv("TASTECODE_API_KEY")
	origAnthropicKey := os.Getenv("ANTHROPIC_API_KEY")
	origProvider := os.Getenv("TASTECODE_PROVIDER")
	origModel := os.Getenv("TASTECODE_MODEL")
	origBaseURL := os.Getenv("TASTECODE_BASE_URL")
	origThreshold := os.Getenv("TASTECODE_COMPACTION_THRESHOLD")
	origTemp := os.Getenv("TASTECODE_TEMPERATURE")

	defer func() {
		os.Setenv("TASTECODE_API_KEY", origKey)
		os.Setenv("ANTHROPIC_API_KEY", origAnthropicKey)
		os.Setenv("TASTECODE_PROVIDER", origProvider)
		os.Setenv("TASTECODE_MODEL", origModel)
		os.Setenv("TASTECODE_BASE_URL", origBaseURL)
		os.Setenv("TASTECODE_COMPACTION_THRESHOLD", origThreshold)
		os.Setenv("TASTECODE_TEMPERATURE", origTemp)
	}()

	tests := []struct {
		name       string
		envVars    map[string]string
		wantKey    string
		wantProv   Provider
		wantModel  string
		wantURL    string
		wantThresh uint32
	}{
		{
			name:     "TASTECODE_API_KEY takes precedence",
			envVars:  map[string]string{"TASTECODE_API_KEY": "tk-test", "ANTHROPIC_API_KEY": "ak-anthropic"},
			wantKey:  "tk-test",
			wantProv: ProviderAnthropic,
		},
		{
			name:     "fallback to ANTHROPIC_API_KEY",
			envVars:  map[string]string{"ANTHROPIC_API_KEY": "ak-anthropic"},
			wantKey:  "ak-anthropic",
			wantProv: ProviderAnthropic,
		},
		{
			name:     "custom provider",
			envVars:  map[string]string{"TASTECODE_PROVIDER": "openai"},
			wantKey:  "",
			wantProv: ProviderOpenAI,
		},
		{
			name:      "custom model",
			envVars:   map[string]string{"TASTECODE_MODEL": "gpt-4o"},
			wantModel: "gpt-4o",
			wantProv:  ProviderAnthropic, // default when no provider env var set
		},
		{
			name:    "custom base URL",
			envVars: map[string]string{"TASTECODE_BASE_URL": "http://localhost:8080"},
			wantURL: "http://localhost:8080",
			wantProv: ProviderAnthropic, // default when no provider env var set
		},
		{
			name:       "compaction threshold",
			envVars:    map[string]string{"TASTECODE_COMPACTION_THRESHOLD": "200000"},
			wantThresh: 200_000,
			wantProv:   ProviderAnthropic, // default when no provider env var set
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Clear all relevant env vars first
			os.Unsetenv("TASTECODE_API_KEY")
			os.Unsetenv("ANTHROPIC_API_KEY")
			os.Unsetenv("TASTECODE_PROVIDER")
			os.Unsetenv("TASTECODE_MODEL")
			os.Unsetenv("TASTECODE_BASE_URL")
			os.Unsetenv("TASTECODE_COMPACTION_THRESHOLD")
			os.Unsetenv("TASTECODE_TEMPERATURE")

			for k, v := range tt.envVars {
				os.Setenv(k, v)
			}

			cfg := LoadFromEnv()

			if cfg.APIKey != tt.wantKey {
				t.Errorf("API key = %q, want %q", cfg.APIKey, tt.wantKey)
			}
			if cfg.DefaultProvider != tt.wantProv {
				t.Errorf("provider = %q, want %q", cfg.DefaultProvider, tt.wantProv)
			}
			if tt.wantModel != "" && (cfg.Model == nil || cfg.Model.Name != tt.wantModel) {
				t.Errorf("model name = %v, want %q", cfg.Model, tt.wantModel)
			}
			if tt.wantURL != "" {
				if cfg.BaseURL == nil || *cfg.BaseURL != tt.wantURL {
					t.Errorf("base URL = %v, want %q", cfg.BaseURL, tt.wantURL)
				}
			}
			if cfg.Compaction.InputTokenThreshold != tt.wantThresh && tt.wantThresh > 0 {
				t.Errorf("compaction threshold = %d, want %d", cfg.Compaction.InputTokenThreshold, tt.wantThresh)
			}
		})
	}
}

func TestLoadFromFile(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "tastecode.json")

	content := `{
		"default_provider": "openai",
		"model": {"name": "gpt-4o"},
		"compaction": {"input_token_threshold": 100000},
		"system_prompt": "You are a helpful assistant."
	}`

	if err := os.WriteFile(configPath, []byte(content), 0600); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	cfg, err := LoadFromFile(configPath)
	if err != nil {
		t.Fatalf("LoadFromFile error: %v", err)
	}

	if cfg.DefaultProvider != ProviderOpenAI {
		t.Errorf("provider = %q, want %q", cfg.DefaultProvider, ProviderOpenAI)
	}

	if cfg.Model == nil || cfg.Model.Name != "gpt-4o" {
		t.Errorf("model = %v, want gpt-4o", cfg.Model)
	}

	if cfg.Compaction.InputTokenThreshold != 100_000 {
		t.Errorf("threshold = %d, want 100000", cfg.Compaction.InputTokenThreshold)
	}

	if cfg.SystemPrompt != "You are a helpful assistant." {
		t.Errorf("system prompt = %q, want %q", cfg.SystemPrompt, "You are a helpful assistant.")
	}
}

func TestLoadFromFileNotFound(t *testing.T) {
	_, err := LoadFromFile("/nonexistent/path/config.json")
	if err == nil {
		t.Error("expected error for nonexistent file, got nil")
	}
}

func TestLoadFromDir(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "tastecode.json")

	content := `{
		"default_provider": "xai",
		"model": {"name": "grok-2"}
	}`

	if err := os.WriteFile(configPath, []byte(content), 0600); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir error: %v", err)
	}

	if cfg.DefaultProvider != ProviderXAI {
		t.Errorf("provider = %q, want %q", cfg.DefaultProvider, ProviderXAI)
	}
}

func TestMerge(t *testing.T) {
	base := DefaultRuntimeConfig()
	base.APIKey = "base-key"
	base.DefaultProvider = ProviderAnthropic

	override := &RuntimeConfig{
		DefaultProvider: ProviderOpenAI,
		Model:           &Model{Name: "gpt-4o"},
		SystemPrompt:    "Custom prompt",
		Temperature:     floatPtr(0.7),
	}

	base.Merge(override)

	if base.APIKey != "base-key" {
		t.Errorf("API key should not be overwritten, got %q", base.APIKey)
	}

	if base.DefaultProvider != ProviderOpenAI {
		t.Errorf("provider = %q, want %q", base.DefaultProvider, ProviderOpenAI)
	}

	if base.Model == nil || base.Model.Name != "gpt-4o" {
		t.Errorf("model = %v, want gpt-4o", base.Model)
	}

	if base.SystemPrompt != "Custom prompt" {
		t.Errorf("system prompt = %q, want %q", base.SystemPrompt, "Custom prompt")
	}

	if base.Temperature == nil || *base.Temperature != 0.7 {
		t.Errorf("temperature = %v, want 0.7", base.Temperature)
	}
}

func TestMergeNil(t *testing.T) {
	cfg := DefaultRuntimeConfig()
	cfg.Merge(nil) // should not panic
	if cfg.DefaultProvider != ProviderAnthropic {
		t.Error("merge nil should be no-op")
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		config *RuntimeConfig
		wantErr bool
	}{
		{
			name: "valid config",
			config: &RuntimeConfig{
				APIKey:          "test-key",
				DefaultProvider: ProviderAnthropic,
			},
			wantErr: false,
		},
		{
			name: "missing API key",
			config: &RuntimeConfig{
				DefaultProvider: ProviderOpenAI,
			},
			wantErr: true,
		},
		{
			name: "unknown provider",
			config: &RuntimeConfig{
				APIKey:          "test-key",
				DefaultProvider: Provider("unknown"),
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}

			// Zero threshold should be auto-fixed to default
			if !tt.wantErr && tt.config.Compaction.InputTokenThreshold == 0 {
				if tt.config.Compaction.InputTokenThreshold != 120_000 {
					t.Errorf("zero threshold should be set to 120000, got %d", tt.config.Compaction.InputTokenThreshold)
				}
			}
		})
	}
}

func TestMergeMCP(t *testing.T) {
	base := DefaultRuntimeConfig()
	base.MCP = []MCPConfig{
		{ServerName: "server-a", Command: "echo"},
	}

	override := &RuntimeConfig{
		MCP: []MCPConfig{
			{ServerName: "server-b", Command: "cat"},
		},
	}

	base.Merge(override)

	if len(base.MCP) != 2 {
		t.Errorf("expected 2 MCP servers after merge, got %d", len(base.MCP))
	}

	if base.MCP[1].ServerName != "server-b" {
		t.Errorf("second server = %q, want %q", base.MCP[1].ServerName, "server-b")
	}
}

func TestMergeMaxTokens(t *testing.T) {
	base := DefaultRuntimeConfig()
	override := &RuntimeConfig{
		MaxTokens: intPtr(4096),
	}
	base.Merge(override)

	if base.MaxTokens == nil || *base.MaxTokens != 4096 {
		t.Errorf("max tokens = %v, want 4096", base.MaxTokens)
	}
}

func floatPtr(f float64) *float64 { return &f }
func intPtr(i int) *int          { return &i }
