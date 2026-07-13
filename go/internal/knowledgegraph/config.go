// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package knowledgegraph

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Enabled          bool
	AutoBuild        bool
	AutoUpdate       bool
	StorageDir       string
	MaxImpactDepth   int
	MaxContextFiles  int
	MaxContextTokens int
	Languages        []string
	Embeddings       EmbeddingConfig
}

type EmbeddingConfig struct {
	Enabled    bool
	Provider   string
	Model      string
	BaseURL    string
	Dimensions int
}

// ConfigForRoot implements the config for root operation.
func ConfigForRoot(root string) Config {
	cfg := Config{Enabled: true}
	root, err := ResolveRoot(root)
	if err != nil {
		return cfg
	}
	for _, path := range configPathsForRoot(root) {
		data, err := os.ReadFile(path)
		if err != nil || strings.TrimSpace(string(data)) == "" {
			continue
		}
		var raw map[string]interface{}
		if err := json.Unmarshal(data, &raw); err != nil {
			continue
		}
		kg, ok := raw["knowledgeGraph"].(map[string]interface{})
		if !ok {
			continue
		}
		applyKnowledgeGraphConfigMap(&cfg, kg)
	}
	return cfg
}

// configPathsForRoot implements the config paths for root operation.
func configPathsForRoot(root string) []string {
	paths := []string{}
	if configHome := defaultConfigHome(); configHome != "" {
		paths = append(paths,
			filepath.Join(filepath.Dir(configHome), ".tastecode.json"),
			filepath.Join(configHome, "settings.json"),
		)
	}
	paths = append(paths,
		filepath.Join(root, ".tastecode.json"),
		goRuntimeConfigPath(root),
		filepath.Join(root, ".tastecode", "settings.json"),
		filepath.Join(root, ".tastecode", "settings.local.json"),
	)
	return paths
}

func goRuntimeConfigPath(root string) string {
	if filepath.Base(root) == "go" {
		return filepath.Join(root, "config.json")
	}
	return filepath.Join(root, "go", "config.json")
}

// defaultConfigHome implements the default config home operation.
func defaultConfigHome() string {
	if home := strings.TrimSpace(os.Getenv("TASTECODE_CONFIG_HOME")); home != "" {
		return home
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, ".tastecode")
	}
	return ""
}

// applyKnowledgeGraphConfigMap implements the apply knowledge graph config map operation.
func applyKnowledgeGraphConfigMap(cfg *Config, kg map[string]interface{}) {
	if enabled, ok := kg["enabled"].(bool); ok {
		cfg.Enabled = enabled
	}
	if autoBuild, ok := kg["autoBuild"].(bool); ok {
		cfg.AutoBuild = autoBuild
	}
	if autoUpdate, ok := kg["autoUpdate"].(bool); ok {
		cfg.AutoUpdate = autoUpdate
	}
	if storageDir, ok := kg["storageDir"].(string); ok {
		cfg.StorageDir = strings.TrimSpace(storageDir)
	}
	if n, ok := intFromJSONValue(kg["maxImpactDepth"]); ok {
		cfg.MaxImpactDepth = n
	}
	if n, ok := intFromJSONValue(kg["maxContextFiles"]); ok {
		cfg.MaxContextFiles = n
	}
	if n, ok := intFromJSONValue(kg["maxContextTokens"]); ok {
		cfg.MaxContextTokens = n
	}
	if raw, ok := kg["languages"].([]interface{}); ok {
		cfg.Languages = cleanLanguages(interfaceStringSlice(raw))
	}
	if embeddings, ok := kg["embeddings"].(map[string]interface{}); ok {
		applyEmbeddingConfigMap(&cfg.Embeddings, embeddings)
	}
}

// applyEmbeddingConfigMap implements the apply embedding config map operation.
func applyEmbeddingConfigMap(cfg *EmbeddingConfig, embeddings map[string]interface{}) {
	if enabled, ok := embeddings["enabled"].(bool); ok {
		cfg.Enabled = enabled
	}
	if provider, ok := embeddings["provider"].(string); ok {
		cfg.Provider = strings.TrimSpace(provider)
	}
	if model, ok := embeddings["model"].(string); ok {
		cfg.Model = strings.TrimSpace(model)
	}
	if baseURL := firstStringValue(embeddings, "baseUrl", "baseURL", "base_url"); baseURL != "" {
		cfg.BaseURL = baseURL
	}
	if n, ok := intFromJSONValue(embeddings["dimensions"]); ok {
		cfg.Dimensions = n
	}
}

// GraphEnabled implements the graph enabled operation.
func GraphEnabled(root string) bool {
	return ConfigForRoot(root).Enabled
}

// configuredGraphDir implements the configured graph dir operation.
func configuredGraphDir(root string) string {
	cfg := ConfigForRoot(root)
	if strings.TrimSpace(cfg.StorageDir) == "" {
		return ""
	}
	if filepath.IsAbs(cfg.StorageDir) {
		return filepath.Clean(cfg.StorageDir)
	}
	return filepath.Join(root, cfg.StorageDir)
}

// allowedLanguageSet implements the allowed language set operation.
func allowedLanguageSet(root string) map[string]bool {
	languages := ConfigForRoot(root).Languages
	if len(languages) == 0 {
		return nil
	}
	allowed := make(map[string]bool, len(languages))
	for _, language := range languages {
		if language != "" {
			allowed[language] = true
		}
	}
	return allowed
}

// cleanLanguages implements the clean languages operation.
func cleanLanguages(values []string) []string {
	seen := map[string]bool{}
	var cleaned []string
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		cleaned = append(cleaned, value)
	}
	return cleaned
}

// interfaceStringSlice implements the interface string slice operation.
func interfaceStringSlice(values []interface{}) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if text, ok := value.(string); ok {
			result = append(result, text)
		}
	}
	return result
}

// firstStringValue implements the first string value operation.
func firstStringValue(values map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key].(string); ok {
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

// intFromJSONValue implements the int from json value operation.
func intFromJSONValue(value interface{}) (int, bool) {
	switch n := value.(type) {
	case int:
		return n, true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

// firstNonEmpty implements the first non empty operation.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
