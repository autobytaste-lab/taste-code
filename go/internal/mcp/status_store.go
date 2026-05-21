package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const mcpStatusStoreVersion = 1

type mcpStatusStore struct {
	Version   int                       `json:"version"`
	UpdatedAt string                    `json:"updated_at"`
	Servers   []McpServerStatusSnapshot `json:"servers"`
}

// loadMcpStatusStore implements the load mcp status store operation.
func loadMcpStatusStore(path string) (map[string]McpServerStatusSnapshot, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read MCP status store: %w", err)
	}
	var store mcpStatusStore
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, fmt.Errorf("parse MCP status store: %w", err)
	}
	out := make(map[string]McpServerStatusSnapshot, len(store.Servers))
	for _, snapshot := range store.Servers {
		if snapshot.ServerName == "" {
			continue
		}
		out[snapshot.ServerName] = snapshot
	}
	return out, nil
}

// saveMcpStatusStore implements the save mcp status store operation.
func saveMcpStatusStore(path string, snapshots []McpServerStatusSnapshot) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create MCP status store dir: %w", err)
	}
	store := mcpStatusStore{
		Version:   mcpStatusStoreVersion,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Servers:   snapshots,
	}
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal MCP status store: %w", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write MCP status store: %w", err)
	}
	return nil
}
