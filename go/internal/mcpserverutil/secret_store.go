package mcpserverutil

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const FileSecretStoreName = "plugin-mcp-secrets.json"

// SecretStorePath implements the secret store path operation.
func SecretStorePath(configHome string) string {
	configHome = strings.TrimSpace(configHome)
	if configHome == "" {
		configHome = ".tastecode"
	}
	return filepath.Join(configHome, FileSecretStoreName)
}

// LoadFileSecretStore loads data for file secret store.
func LoadFileSecretStore(path string) (map[string]string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return map[string]string{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, fmt.Errorf("read MCP secret store: %w", err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return map[string]string{}, nil
	}
	raw := map[string]string{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse MCP secret store: %w", err)
	}
	values := make(map[string]string, len(raw))
	for key, value := range raw {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		values[key] = value
	}
	return values, nil
}

// WriteFileSecretStore writes data for file secret store.
func WriteFileSecretStore(path string, values map[string]string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("MCP secret store path is required")
	}
	cleaned := make(map[string]string, len(values))
	for key, value := range values {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		cleaned[key] = value
	}
	data, err := json.MarshalIndent(cleaned, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal MCP secret store: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create MCP secret store dir: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write MCP secret store temp file: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return fmt.Errorf("chmod MCP secret store temp file: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace MCP secret store: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("chmod MCP secret store: %w", err)
	}
	return nil
}
