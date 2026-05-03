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

func ConfigForRoot(root string) Config {
	cfg := Config{Enabled: true}
	root, err := ResolveRoot(root)
	if err != nil {
		return cfg
	}
	data, err := os.ReadFile(filepath.Join(root, ".tastecode", "settings.json"))
	if err != nil {
		return cfg
	}
	var raw struct {
		KnowledgeGraph struct {
			Enabled          *bool    `json:"enabled"`
			AutoBuild        bool     `json:"autoBuild"`
			AutoUpdate       bool     `json:"autoUpdate"`
			StorageDir       string   `json:"storageDir"`
			MaxImpactDepth   int      `json:"maxImpactDepth"`
			MaxContextFiles  int      `json:"maxContextFiles"`
			MaxContextTokens int      `json:"maxContextTokens"`
			Languages        []string `json:"languages"`
			Embeddings       struct {
				Enabled    bool   `json:"enabled"`
				Provider   string `json:"provider"`
				Model      string `json:"model"`
				BaseURL    string `json:"baseUrl"`
				BaseURLAlt string `json:"baseURL"`
				Dimensions int    `json:"dimensions"`
			} `json:"embeddings"`
		} `json:"knowledgeGraph"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return cfg
	}
	kg := raw.KnowledgeGraph
	if kg.Enabled != nil {
		cfg.Enabled = *kg.Enabled
	}
	cfg.AutoBuild = kg.AutoBuild
	cfg.AutoUpdate = kg.AutoUpdate
	cfg.StorageDir = strings.TrimSpace(kg.StorageDir)
	cfg.MaxImpactDepth = kg.MaxImpactDepth
	cfg.MaxContextFiles = kg.MaxContextFiles
	cfg.MaxContextTokens = kg.MaxContextTokens
	cfg.Languages = cleanLanguages(kg.Languages)
	cfg.Embeddings = EmbeddingConfig{
		Enabled:    kg.Embeddings.Enabled,
		Provider:   strings.TrimSpace(kg.Embeddings.Provider),
		Model:      strings.TrimSpace(kg.Embeddings.Model),
		BaseURL:    firstNonEmpty(kg.Embeddings.BaseURL, kg.Embeddings.BaseURLAlt),
		Dimensions: kg.Embeddings.Dimensions,
	}
	return cfg
}

func GraphEnabled(root string) bool {
	return ConfigForRoot(root).Enabled
}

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

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
