// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpconnect

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type ClientEntryOrigin string

const (
	OriginTasteCodeMCPModule ClientEntryOrigin = "tastecode_mcp_module"
)

type ClientEntry struct {
	ID                      string            `json:"id"`
	DisplayName             string            `json:"displayName"`
	SourceURL               string            `json:"sourceUrl"`
	Intent                  ProposalIntent    `json:"intent"`
	ServerKey               string            `json:"serverKey"`
	TransportSummary        string            `json:"transportSummary"`
	ServerConfig            map[string]any    `json:"serverConfig,omitempty"`
	AuthStatus              string            `json:"authStatus"`
	Status                  ClientStatus      `json:"status"`
	LastError               string            `json:"lastError,omitempty"`
	LastTestResult          string            `json:"lastTestResult,omitempty"`
	LastTestTimestamp       string            `json:"lastTestTimestamp,omitempty"`
	DiscoveredToolCount     int               `json:"discoveredToolCount"`
	DiscoveredResourceCount int               `json:"discoveredResourceCount"`
	Origin                  ClientEntryOrigin `json:"origin,omitempty"`
	PluginID                string            `json:"pluginId,omitempty"`
	PluginName              string            `json:"pluginName,omitempty"`
	DeclaredName            string            `json:"declaredName,omitempty"`
	ModuleRoot              string            `json:"moduleRoot,omitempty"`
	Active                  bool              `json:"active,omitempty"`
}

type Registry struct {
	mu   sync.Mutex
	path string
}

// NewRegistry constructs and returns registry.
func NewRegistry(path string) *Registry {
	return &Registry{path: path}
}

// EntryFromProposal implements the entry from proposal operation.
func EntryFromProposal(proposal Proposal) ClientEntry {
	return ClientEntry{
		ID:               proposal.PluginID,
		DisplayName:      proposal.DisplayName,
		SourceURL:        proposal.SourceURL,
		Intent:           proposal.Intent,
		ServerKey:        proposal.ServerKey,
		TransportSummary: proposal.TransportSummary,
		ServerConfig:     proposal.serverConfigMap(),
		AuthStatus:       proposal.Auth.Summary,
		Status:           StatusNotConnected,
	}
}

// Registry.List lists list for the Registry receiver.
func (r *Registry) List() ([]ClientEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entries, err := r.loadLocked()
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].DisplayName < entries[j].DisplayName })
	return entries, nil
}

// Registry.Get returns get for the Registry receiver.
func (r *Registry) Get(id string) (ClientEntry, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entries, err := r.loadLocked()
	if err != nil {
		return ClientEntry{}, false, err
	}
	for _, entry := range entries {
		if entry.ID == id || entry.ServerKey == id {
			return entry, true, nil
		}
	}
	return ClientEntry{}, false, nil
}

// Registry.Upsert implements the upsert operation for the Registry receiver.
func (r *Registry) Upsert(entry ClientEntry) (ClientEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if strings.TrimSpace(entry.ID) == "" {
		return ClientEntry{}, fmt.Errorf("client entry id is required")
	}
	entry.LastError = redactSecretText(entry.LastError)
	entry.LastTestResult = redactSecretText(entry.LastTestResult)
	if entry.Status == "" {
		entry.Status = StatusNotConnected
	}
	entries, err := r.loadLocked()
	if err != nil {
		return ClientEntry{}, err
	}
	replaced := false
	for i := range entries {
		if entries[i].ID == entry.ID {
			entries[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		entries = append(entries, entry)
	}
	return entry, r.saveLocked(entries)
}

// Registry.MarkTested implements the mark tested operation for the Registry receiver.
func (r *Registry) MarkTested(id string, status ClientStatus, result string, tools, resources int) (ClientEntry, error) {
	entry, ok, err := r.Get(id)
	if err != nil {
		return ClientEntry{}, err
	}
	if !ok {
		return ClientEntry{}, fmt.Errorf("unknown MCP client %q", id)
	}
	entry.Status = status
	entry.LastTestResult = redactSecretText(result)
	entry.LastTestTimestamp = time.Now().UTC().Format(time.RFC3339)
	entry.DiscoveredToolCount = tools
	entry.DiscoveredResourceCount = resources
	if status == StatusConnected {
		entry.LastError = ""
	}
	if status == StatusFailed || status == StatusMissingCredentials || status == StatusNeedsAuth {
		entry.LastError = entry.LastTestResult
	}
	return r.Upsert(entry)
}

// Registry.loadLocked implements the load locked operation for the Registry receiver.
func (r *Registry) loadLocked() ([]ClientEntry, error) {
	raw, err := os.ReadFile(r.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read mcp connect registry: %w", err)
	}
	var entries []ClientEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("parse mcp connect registry: %w", err)
	}
	return entries, nil
}

// Registry.saveLocked implements the save locked operation for the Registry receiver.
func (r *Registry) saveLocked(entries []ClientEntry) error {
	if err := os.MkdirAll(filepath.Dir(r.path), 0755); err != nil {
		return fmt.Errorf("create mcp connect registry dir: %w", err)
	}
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(entries); err != nil {
		return fmt.Errorf("marshal mcp connect registry: %w", err)
	}
	return os.WriteFile(r.path, buf.Bytes(), 0644)
}

// redactSecretText implements the redact secret text operation.
func redactSecretText(text string) string {
	if strings.TrimSpace(text) == "" {
		return text
	}
	return redactedJSON(map[string]string{"message": text})
}
