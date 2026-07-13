// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpconnect

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
)

// TestClassifyGitHubRepositoryURL verifies the behavior covered by classify git hub repository url.
func TestClassifyGitHubRepositoryURL(t *testing.T) {
	proposal, err := BuildProposal(ProposalInput{
		SourceURL: "https://github.com/modelcontextprotocol/servers",
	})
	if err != nil {
		t.Fatalf("BuildProposal returned error: %v", err)
	}
	if proposal.Intent != IntentGitHubRepository {
		t.Fatalf("Intent = %q, want %q", proposal.Intent, IntentGitHubRepository)
	}
	if proposal.DisplayName != "GitHub: modelcontextprotocol/servers" {
		t.Fatalf("DisplayName = %q", proposal.DisplayName)
	}
	if proposal.PluginID != "mcp-client-github-modelcontextprotocol-servers" {
		t.Fatalf("PluginID = %q", proposal.PluginID)
	}
	if proposal.ServerKey != "github" {
		t.Fatalf("ServerKey = %q", proposal.ServerKey)
	}
	if proposal.Transport.Type != "http" {
		t.Fatalf("Transport.Type = %q", proposal.Transport.Type)
	}
	if !strings.Contains(proposal.Auth.Summary, "GITHUB_PERSONAL_ACCESS_TOKEN") {
		t.Fatalf("Auth summary should mention GITHUB_PERSONAL_ACCESS_TOKEN, got %q", proposal.Auth.Summary)
	}
	if proposal.ConfigPreview == "" || strings.Contains(proposal.ConfigPreview, "ghp_") {
		t.Fatalf("ConfigPreview should be present and redacted, got %q", proposal.ConfigPreview)
	}
}

// TestClassifyRemoteDocsURLWithExplicitEndpoint verifies the behavior covered by classify
// remote docs url with explicit endpoint.
func TestClassifyRemoteDocsURLWithExplicitEndpoint(t *testing.T) {
	proposal, err := BuildProposal(ProposalInput{
		SourceURL: "https://docs.example.com/mcp",
		PageText:  "Connect over streamable HTTP at https://mcp.example.com/mcp. OAuth metadata is at https://mcp.example.com/.well-known/oauth-authorization-server.",
	})
	if err != nil {
		t.Fatalf("BuildProposal returned error: %v", err)
	}
	if proposal.Intent != IntentRemoteDocs {
		t.Fatalf("Intent = %q", proposal.Intent)
	}
	if proposal.Transport.URL != "https://mcp.example.com/mcp" {
		t.Fatalf("Transport.URL = %q", proposal.Transport.URL)
	}
	if !proposal.Auth.OAuth {
		t.Fatalf("Auth.OAuth = false, want true")
	}
	if proposal.Status != StatusNotConnected {
		t.Fatalf("Status = %q", proposal.Status)
	}
}

// TestClassifyLocalOnlyDocsDoesNotAutoAdd verifies the behavior covered by classify local only
// docs does not auto add.
func TestClassifyLocalOnlyDocsDoesNotAutoAdd(t *testing.T) {
	_, err := BuildProposal(ProposalInput{
		SourceURL: "https://docs.example.com/local-mcp",
		PageText:  "Install with npx -y example-mcp and configure stdio in claude_desktop_config.json.",
	})
	if err == nil {
		t.Fatal("BuildProposal returned nil error for local-only docs")
	}
	if !strings.Contains(err.Error(), "local stdio setup") {
		t.Fatalf("error = %q", err.Error())
	}
}

// TestRegistryUpsertsMCPClientWithoutSecrets verifies the behavior covered by registry upserts
// mcp client without secrets.
func TestRegistryUpsertsMCPClientWithoutSecrets(t *testing.T) {
	path := t.TempDir() + "/mcp-connect-clients.json"
	registry := NewRegistry(path)
	proposal, err := BuildProposal(ProposalInput{SourceURL: "https://github.com/example/private"})
	if err != nil {
		t.Fatalf("BuildProposal: %v", err)
	}
	entry := EntryFromProposal(proposal)
	entry.LastError = "token ghp_secretvalue should not persist"
	stored, err := registry.Upsert(entry)
	if err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if stored.Status != StatusNotConnected {
		t.Fatalf("Status = %q", stored.Status)
	}
	entries, err := registry.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(entries) = %d", len(entries))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(raw), "ghp_secretvalue") {
		t.Fatalf("registry persisted a secret: %s", string(raw))
	}
	if !strings.Contains(string(raw), "<redacted>") {
		t.Fatalf("registry should preserve redacted diagnostic: %s", string(raw))
	}
	var storedEntries []ClientEntry
	if err := json.Unmarshal(raw, &storedEntries); err != nil {
		t.Fatalf("unmarshal stored registry: %v", err)
	}
	if len(storedEntries) != 1 || storedEntries[0].ServerConfig["url"] != "https://api.githubcopilot.com/mcp/" {
		t.Fatalf("registry did not persist server config: %+v", storedEntries)
	}
	if _, ok := ServerConfigFromEntry(storedEntries[0]); !ok {
		t.Fatalf("stored registry entry should produce runtime server config: %+v", storedEntries[0])
	}
}

// TestRegistryUpsertUpdatesExistingEntry verifies the behavior covered by registry upsert
// updates existing entry.
func TestRegistryUpsertUpdatesExistingEntry(t *testing.T) {
	path := t.TempDir() + "/mcp-connect-clients.json"
	registry := NewRegistry(path)
	proposal, err := BuildProposal(ProposalInput{SourceURL: "https://github.com/example/repo"})
	if err != nil {
		t.Fatalf("BuildProposal: %v", err)
	}
	entry := EntryFromProposal(proposal)
	if _, err := registry.Upsert(entry); err != nil {
		t.Fatalf("first Upsert: %v", err)
	}
	entry.Status = StatusConnected
	entry.DiscoveredToolCount = 7
	if _, err := registry.Upsert(entry); err != nil {
		t.Fatalf("second Upsert: %v", err)
	}
	entries, err := registry.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(entries) = %d", len(entries))
	}
	if entries[0].Status != StatusConnected || entries[0].DiscoveredToolCount != 7 {
		t.Fatalf("updated entry = %+v", entries[0])
	}
}

// TestServiceConfirmWritesSettingsAndCreatesNotConnectedEntry verifies the behavior covered by
// service confirm writes settings and creates not connected entry.
func TestServiceConfirmWritesSettingsAndCreatesNotConnectedEntry(t *testing.T) {
	dir := t.TempDir()
	settingsPath := dir + "/settings.json"
	registryPath := dir + "/clients.json"
	if err := os.WriteFile(settingsPath, []byte(`{"mcpServers":{}}`), 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	service := NewService(ServiceConfig{
		SettingsPath: settingsPath,
		RegistryPath: registryPath,
	})
	proposal, token, err := service.Propose(ProposalInput{SourceURL: "https://github.com/example/repo"})
	if err != nil {
		t.Fatalf("Propose: %v", err)
	}
	if token == "" {
		t.Fatal("confirmation token is empty")
	}
	entry, err := service.Confirm(token)
	if err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	if entry.ID != proposal.PluginID {
		t.Fatalf("entry.ID = %q, proposal.PluginID = %q", entry.ID, proposal.PluginID)
	}
	if entry.Status != StatusNotConnected {
		t.Fatalf("entry.Status = %q", entry.Status)
	}
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if !strings.Contains(string(raw), `"github"`) {
		t.Fatalf("settings missing github mcp server: %s", string(raw))
	}
	entries, err := NewRegistry(registryPath).List()
	if err != nil {
		t.Fatalf("registry list: %v", err)
	}
	if len(entries) != 1 || entries[0].Status != StatusNotConnected {
		t.Fatalf("entries = %+v", entries)
	}
}

// TestServerConfigFromEntryFallsBackToTransportSummary verifies the behavior covered by server
// config from entry falls back to transport summary.
func TestServerConfigFromEntryFallsBackToTransportSummary(t *testing.T) {
	cfg, ok := ServerConfigFromEntry(ClientEntry{
		ID:               "mcp-client-docs",
		ServerKey:        "remote-docs",
		TransportSummary: "streamable_http https://docs.example.test/mcp",
	})
	if !ok {
		t.Fatal("ServerConfigFromEntry returned false")
	}
	if cfg.Name != "remote-docs" || cfg.Transport != "streamable_http" || cfg.URL != "https://docs.example.test/mcp" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

// TestManagerTesterTargetsRequestedServerOnly verifies MCP Connect does not fail the requested
// provider because an unrelated configured MCP server is broken.
func TestManagerTesterTargetsRequestedServerOnly(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode MCP request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"protocolVersion": "2025-03-26",
					"capabilities":    map[string]any{},
					"serverInfo":      map[string]any{"name": "target", "version": "test"},
				},
			})
		case "notifications/initialized":
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{}})
		case "tools/list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result":  map[string]any{"tools": []map[string]any{{"name": "ok", "description": "works"}}},
			})
		case "resources/list":
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"resources": []any{}}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{}})
		}
	}))
	defer server.Close()

	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{
		{Name: "broken", Transport: "http", URL: "http://127.0.0.1:1/mcp"},
		{Name: "target", Transport: "http", URL: server.URL},
	}, 1000, 1000)

	result := NewManagerTester(manager).Test("target")
	if result.Status != StatusConnected {
		t.Fatalf("Status = %q, message = %q", result.Status, result.Message)
	}
	if result.ToolCount != 1 {
		t.Fatalf("ToolCount = %d", result.ToolCount)
	}
}

type fakeTester struct{ result ConnectionResult }

// fakeTester.Test verifies the behavior covered by test for the fakeTester receiver.
func (f fakeTester) Test(serverKey string) ConnectionResult { return f.result }

// TestServiceConnectReportsMissingCredentialsWithoutSecretLeak verifies the behavior covered
// by service connect reports missing credentials without secret leak.
func TestServiceConnectReportsMissingCredentialsWithoutSecretLeak(t *testing.T) {
	dir := t.TempDir()
	settingsPath := dir + "/settings.json"
	if err := os.WriteFile(settingsPath, []byte(`{"mcpServers":{}}`), 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	service := NewService(ServiceConfig{
		SettingsPath: settingsPath,
		RegistryPath: dir + "/clients.json",
		Tester: fakeTester{result: ConnectionResult{
			Status:     StatusMissingCredentials,
			Message:    "token ghp_secretvalue missing",
			MissingEnv: []string{"GITHUB_PERSONAL_ACCESS_TOKEN"},
		}},
	})
	_, token, err := service.Propose(ProposalInput{SourceURL: "https://github.com/example/repo"})
	if err != nil {
		t.Fatalf("Propose: %v", err)
	}
	entry, err := service.Confirm(token)
	if err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	updated, err := service.Connect(entry.ID)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if updated.Status != StatusMissingCredentials {
		t.Fatalf("Status = %q", updated.Status)
	}
	if !strings.Contains(updated.LastTestResult, "GITHUB_PERSONAL_ACCESS_TOKEN") {
		t.Fatalf("LastTestResult missing env var: %q", updated.LastTestResult)
	}
	if strings.Contains(updated.LastTestResult, "ghp_secretvalue") {
		t.Fatalf("LastTestResult leaked secret: %q", updated.LastTestResult)
	}
}
