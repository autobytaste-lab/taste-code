# MCP Connect Mode Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the MCP Connect composer mode that turns a GitHub repository URL or remote MCP documentation URL into a confirmed, plugin-visible MCP client entry backed by global `mcpServers` settings.

**Architecture:** Add a deterministic Flutter mode transform (`/mcp connect "<url>"`) and implement the backend workflow behind the existing `/mcp` slash command. The backend owns URL classification, redacted proposal rendering, confirmation-token persistence, global settings writes, generated MCP-client plugin metadata, and connection testing/status updates; Flutter only displays mode-specific UX and plugin metadata/actions surfaced by existing APIs.

**Tech Stack:** Go backend (`go/internal/commands`, `go/internal/config`, `go/internal/mcp`, `go/internal/plugin`, `go/internal/tastecodeapp`, `go/internal/webui`), Flutter/Dart UI (`clients/flutter/tastecode_ui`), Go unit tests, Flutter widget/model tests.

---

## File structure

### New backend files

- `go/internal/mcpconnect/proposal.go`
  - Data types for `Proposal`, `ProposalIntent`, `TransportConfig`, `AuthRequirement`, `ClientStatus`, and safe JSON serialization.
  - Pure helpers for URL normalization, stable server/plugin ids, redaction, and display labels.
- `go/internal/mcpconnect/classifier.go`
  - Pure URL classifier for GitHub repo URLs and documentation pages.
  - Extracts explicit remote MCP endpoint evidence from supplied page text.
- `go/internal/mcpconnect/registry.go`
  - JSON registry for generated MCP client plugin entries.
  - Stores safe metadata only; references an existing `mcpServers` key instead of duplicating secrets.
- `go/internal/mcpconnect/service.go`
  - Orchestrates proposal creation, confirmation-token storage, global settings writes, registry updates, and connect/test status updates.
- `go/internal/mcpconnect/service_test.go`
  - End-to-end backend workflow tests with temp settings/registry paths and fake connection tester.

### Modified backend files

- `go/internal/commands/slash_commands.go`
  - Add `/mcp connect`, `/mcp confirm`, and `/mcp connect-test` subcommands.
  - Add `MCPConnectService *mcpconnect.Service` to `CommandContext`.
- `go/internal/commands/slash_commands_test.go`
  - Slash-command tests for proposal rendering, confirmation, unsupported docs, and connect-test output.
- `go/internal/config/types.go`
  - Add helpers for editing the top-level `mcpServers` JSON map without exposing secret values.
- `go/internal/config/config_test.go`
  - Tests for preserving unrelated settings while upserting an MCP server.
- `go/internal/plugin/plugin.go`
  - Extend `PluginSummary`/MCP summary metadata with MCP Connect client fields: `clientKind`, `sourceURL`, `intent`, `serverKey`, `transportSummary`, `authStatus`, `lastTestResult`, `discoveredToolCount`, `discoveredResourceCount`.
- `go/internal/plugin/manager.go`
  - Merge MCP Connect registry entries into plugin summaries and allow generated entries to appear beside installed plugins.
- `go/internal/plugin/plugin_test.go`
  - Tests that registry-backed MCP clients appear as plugin summaries with `Not connected` initial state and no secrets.
- `go/internal/tastecodeapp/repl_command_registry.go`
  - Construct and inject `mcpconnect.Service` into the command context.
- `go/internal/tastecodeapp/repl_runtime.go`
  - Ensure global settings path and plugin manager are passed to the service where the runtime already wires MCP/plugin managers.
- `go/internal/webui/server.go`
  - Surface generated MCP client plugin summaries through existing plugin list endpoints and route Connect actions to the slash-command/service path if plugin action routing needs an API entry.
- `go/internal/webui/server_test.go`
  - API tests for generated client visibility and Connect action status changes.

### Modified Flutter files

- `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`
  - Add `TasteCodeUIMode.mcpConnect`, labels, icons, toggle order, placeholder/help helpers, and deterministic prompt transform.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_right_panel.dart`
  - Include MCP Connect in mode state/status handling without opening AutoByTaste panels.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`
  - Route MCP Connect mode input through `mcpConnectModePromptForInput` and display as `mcp connect: "<url>"`.
- `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
  - Add MCP Connect placeholder/help copy in the composer mode UI.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Parse extended MCP client plugin metadata and expose status helpers.
- `clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart`
  - Render generated MCP client details and a primary `Connect` action.
- `clients/flutter/tastecode_ui/lib/src/components/skills_manager_page.dart` or existing Plugins Manager component in `tastecode_ui.dart`
  - Show MCP client entries/status badges alongside installed plugins.
- `clients/flutter/tastecode_ui/test/mcp_connect_mode_test.dart`
  - Mode model and submit-transform tests.
- `clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart`
  - Plugin Manager/right-panel rendering tests for statuses and Connect action.

---

## Task 1: Add pure MCP Connect proposal and URL classification

**Files:**
- Create: `go/internal/mcpconnect/proposal.go`
- Create: `go/internal/mcpconnect/classifier.go`
- Create: `go/internal/mcpconnect/service_test.go`

- [ ] **Step 1: Write failing tests for GitHub repo classification and ids**

Add this test to `go/internal/mcpconnect/service_test.go`:

```go
package mcpconnect

import (
	"strings"
	"testing"
)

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
```

- [ ] **Step 2: Run the failing test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpconnect -run TestClassifyGitHubRepositoryURL -count=1
```

Expected: FAIL because `go/internal/mcpconnect` and `BuildProposal` do not exist.

- [ ] **Step 3: Implement proposal types and GitHub classification**

Create `go/internal/mcpconnect/proposal.go`:

```go
package mcpconnect

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

type ProposalIntent string

const (
	IntentGitHubRepository ProposalIntent = "github_repository"
	IntentRemoteDocs      ProposalIntent = "remote_docs"
)

type ClientStatus string

const (
	StatusNotConnected       ClientStatus = "Not connected"
	StatusConnecting         ClientStatus = "Connecting"
	StatusConnected          ClientStatus = "Connected"
	StatusNeedsAuth          ClientStatus = "Needs auth"
	StatusMissingCredentials ClientStatus = "Missing credentials"
	StatusFailed             ClientStatus = "Failed"
)

type TransportConfig struct {
	Type          string            `json:"type"`
	URL           string            `json:"url,omitempty"`
	Command       string            `json:"command,omitempty"`
	Args          []string          `json:"args,omitempty"`
	Headers       map[string]string `json:"headers,omitempty"`
	HeadersHelper string            `json:"headers_helper,omitempty"`
}

type AuthRequirement struct {
	Summary     string   `json:"summary"`
	EnvVars     []string `json:"envVars,omitempty"`
	OAuth       bool     `json:"oauth,omitempty"`
	Credentials bool     `json:"credentials,omitempty"`
}

type Proposal struct {
	ID               string           `json:"id"`
	PluginID         string           `json:"pluginId"`
	DisplayName      string           `json:"displayName"`
	SourceURL        string           `json:"sourceUrl"`
	Intent           ProposalIntent   `json:"intent"`
	ServerKey        string           `json:"serverKey"`
	SettingsTarget   string           `json:"settingsTarget"`
	Transport        TransportConfig  `json:"transport"`
	TransportSummary string           `json:"transportSummary"`
	Auth             AuthRequirement  `json:"auth"`
	ConfigPreview    string           `json:"configPreview"`
	ActionLabel      string           `json:"actionLabel"`
	Status           ClientStatus     `json:"status"`
}

type ProposalInput struct {
	SourceURL string
	PageText  string
}

func stableID(prefix, value string) string {
	s := strings.ToLower(strings.TrimSpace(value))
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.Trim(s, "/")
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	clean := strings.Trim(b.String(), "-")
	if clean == "" {
		clean = "client"
	}
	return prefix + clean
}

func redactedJSON(value any) string {
	raw, _ := json.MarshalIndent(value, "", "  ")
	out := string(raw)
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`gh[pousr]_[A-Za-z0-9_]+`),
		regexp.MustCompile(`Bearer\\s+[A-Za-z0-9._\\-]+`),
		regexp.MustCompile(`(?i)(api[_-]?key|token|secret)[^\\n,}\"]*[:=][^\\n,}]+`),
	}
	for _, pattern := range patterns {
		out = pattern.ReplaceAllString(out, `${1}: "<redacted>"`)
	}
	return out
}

func normalizeURL(raw string) (string, *url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil, fmt.Errorf("source URL is required")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", nil, fmt.Errorf("unsupported URL %q: include https://", raw)
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return "", nil, fmt.Errorf("unsupported URL scheme %q", parsed.Scheme)
	}
	parsed.Fragment = ""
	return parsed.String(), parsed, nil
}
```

Create `go/internal/mcpconnect/classifier.go`:

```go
package mcpconnect

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

func BuildProposal(input ProposalInput) (Proposal, error) {
	source, parsed, err := normalizeURL(input.SourceURL)
	if err != nil {
		return Proposal{}, err
	}
	if isGitHubRepoURL(parsed) {
		return githubProposal(source, parsed), nil
	}
	return docsProposal(source, input.PageText)
}

func isGitHubRepoURL(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	if host != "github.com" {
		return false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	return len(parts) >= 2 && parts[0] != "" && parts[1] != ""
}

func githubProposal(source string, u *url.URL) Proposal {
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	repo := parts[0] + "/" + strings.TrimSuffix(parts[1], ".git")
	transport := TransportConfig{
		Type:          "http",
		URL:           "https://api.githubcopilot.com/mcp/",
		HeadersHelper: `token="${GITHUB_PERSONAL_ACCESS_TOKEN:-${GITHUB_PAT_TOKEN:-}}"; toolsets="${GITHUB_TOOLSETS:-}"; if [ -n "$toolsets" ]; then printf '{"Authorization":"Bearer %s","X-MCP-Toolsets":"%s"}' "$token" "$toolsets"; else printf '{"Authorization":"Bearer %s"}' "$token"; fi`,
	}
	return Proposal{
		ID:               stableID("proposal-", source),
		PluginID:         stableID("mcp-client-github-", repo),
		DisplayName:      "GitHub: " + repo,
		SourceURL:        source,
		Intent:           IntentGitHubRepository,
		ServerKey:        "github",
		SettingsTarget:   "global TasteCode settings: mcpServers.github",
		Transport:        transport,
		TransportSummary: "http https://api.githubcopilot.com/mcp/",
		Auth: AuthRequirement{
			Summary:     "Requires GITHUB_PERSONAL_ACCESS_TOKEN or GITHUB_PAT_TOKEN for GitHub MCP.",
			EnvVars:     []string{"GITHUB_PERSONAL_ACCESS_TOKEN", "GITHUB_PAT_TOKEN"},
			Credentials: true,
		},
		ConfigPreview: redactedJSON(map[string]any{
			"type":           transport.Type,
			"url":            transport.URL,
			"headers_helper": transport.HeadersHelper,
		}),
		ActionLabel: "Add MCP Client",
		Status:      StatusNotConnected,
	}
}

func docsProposal(source, pageText string) (Proposal, error) {
	endpoint := findRemoteMCPEndpoint(pageText)
	if endpoint == "" {
		if looksLocalOnly(pageText) {
			return Proposal{}, fmt.Errorf("this page appears to document local stdio setup; MCP Connect v1 only auto-adds explicit remote MCP endpoints")
		}
		return Proposal{}, fmt.Errorf("no explicit remote MCP endpoint found in documentation")
	}
	serverKey := stableID("remote-", endpoint)
	transport := TransportConfig{Type: "http", URL: endpoint}
	return Proposal{
		ID:               stableID("proposal-", source),
		PluginID:         stableID("mcp-client-", endpoint),
		DisplayName:      displayNameForEndpoint(endpoint),
		SourceURL:        source,
		Intent:           IntentRemoteDocs,
		ServerKey:        serverKey,
		SettingsTarget:   "global TasteCode settings: mcpServers." + serverKey,
		Transport:        transport,
		TransportSummary: "http " + endpoint,
		Auth:             authFromDocs(pageText),
		ConfigPreview: redactedJSON(map[string]any{
			"type": transport.Type,
			"url":  transport.URL,
		}),
		ActionLabel: "Add MCP Client",
		Status:      StatusNotConnected,
	}, nil
}

func findRemoteMCPEndpoint(text string) string {
	re := regexp.MustCompile(`https://[^\\s\"'<>]+/(?:mcp|sse)(?:/)?`)
	return strings.TrimRight(re.FindString(text), "`.,)")
}

func looksLocalOnly(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "npx ") || strings.Contains(lower, "uvx ") || strings.Contains(lower, "docker run") || strings.Contains(lower, "stdio")
}

func authFromDocs(text string) AuthRequirement {
	lower := strings.ToLower(text)
	if strings.Contains(lower, "oauth") || strings.Contains(lower, ".well-known/oauth") {
		return AuthRequirement{Summary: "OAuth appears to be required by the remote MCP server.", OAuth: true}
	}
	if strings.Contains(lower, "authorization") || strings.Contains(lower, "bearer") || strings.Contains(lower, "api key") {
		return AuthRequirement{Summary: "Credentials appear to be required; configure the documented token/header before connecting.", Credentials: true}
	}
	return AuthRequirement{Summary: "No explicit credentials detected."}
}

func displayNameForEndpoint(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Hostname() == "" {
		return "MCP: remote endpoint"
	}
	return "MCP: " + parsed.Hostname()
}
```

- [ ] **Step 4: Run the GitHub classification test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpconnect -run TestClassifyGitHubRepositoryURL -count=1
```

Expected: PASS.

- [ ] **Step 5: Add failing tests for remote docs and local-only docs**

Append to `go/internal/mcpconnect/service_test.go`:

```go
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
```

- [ ] **Step 6: Run the docs tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpconnect -run 'TestClassify(RemoteDocs|LocalOnlyDocs)' -count=1
```

Expected: PASS because Task 1 implementation already includes docs classification.

- [ ] **Step 7: Commit Task 1**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/mcpconnect/proposal.go go/internal/mcpconnect/classifier.go go/internal/mcpconnect/service_test.go && git commit -m "feat(mcp): add mcp connect proposal classification"
```

Expected: commit succeeds.

---

## Task 2: Add MCP Connect registry and safe metadata persistence

**Files:**
- Create: `go/internal/mcpconnect/registry.go`
- Modify: `go/internal/mcpconnect/service_test.go`

- [ ] **Step 1: Write failing registry tests**

Append to `go/internal/mcpconnect/service_test.go`:

```go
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
}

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
```

Also add imports to `go/internal/mcpconnect/service_test.go`:

```go
import (
	"os"
	"strings"
	"testing"
)
```

- [ ] **Step 2: Run failing registry tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpconnect -run 'TestRegistry' -count=1
```

Expected: FAIL because `NewRegistry`, `EntryFromProposal`, and `ClientEntry` do not exist.

- [ ] **Step 3: Implement registry**

Create `go/internal/mcpconnect/registry.go`:

```go
package mcpconnect

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type ClientEntry struct {
	ID                       string         `json:"id"`
	DisplayName              string         `json:"displayName"`
	SourceURL                string         `json:"sourceUrl"`
	Intent                   ProposalIntent `json:"intent"`
	ServerKey                string         `json:"serverKey"`
	TransportSummary         string         `json:"transportSummary"`
	AuthStatus               string         `json:"authStatus"`
	Status                   ClientStatus   `json:"status"`
	LastError                string         `json:"lastError,omitempty"`
	LastTestResult           string         `json:"lastTestResult,omitempty"`
	LastTestTimestamp        string         `json:"lastTestTimestamp,omitempty"`
	DiscoveredToolCount      int            `json:"discoveredToolCount"`
	DiscoveredResourceCount  int            `json:"discoveredResourceCount"`
}

type Registry struct {
	mu   sync.Mutex
	path string
}

func NewRegistry(path string) *Registry {
	return &Registry{path: path}
}

func EntryFromProposal(proposal Proposal) ClientEntry {
	return ClientEntry{
		ID:               proposal.PluginID,
		DisplayName:      proposal.DisplayName,
		SourceURL:        proposal.SourceURL,
		Intent:           proposal.Intent,
		ServerKey:        proposal.ServerKey,
		TransportSummary: proposal.TransportSummary,
		AuthStatus:       proposal.Auth.Summary,
		Status:           StatusNotConnected,
	}
}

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

func (r *Registry) saveLocked(entries []ClientEntry) error {
	if err := os.MkdirAll(filepath.Dir(r.path), 0755); err != nil {
		return fmt.Errorf("create mcp connect registry dir: %w", err)
	}
	raw, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal mcp connect registry: %w", err)
	}
	return os.WriteFile(r.path, raw, 0644)
}

func redactSecretText(text string) string {
	if strings.TrimSpace(text) == "" {
		return text
	}
	return redactedJSON(map[string]string{"message": text})
}
```

- [ ] **Step 4: Run registry tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpconnect -run 'TestRegistry' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit Task 2**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/mcpconnect/registry.go go/internal/mcpconnect/service_test.go && git commit -m "feat(mcp): persist mcp connect client registry"
```

Expected: commit succeeds.

---

## Task 3: Implement service confirmation flow and global settings upsert

**Files:**
- Create: `go/internal/mcpconnect/service.go`
- Modify: `go/internal/mcpconnect/service_test.go`
- Modify: `go/internal/config/types.go`
- Modify: `go/internal/config/config_test.go`

- [ ] **Step 1: Write failing global settings upsert tests**

Append to `go/internal/config/config_test.go`:

```go
func TestUpsertGlobalMCPServerPreservesUnrelatedSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	initial := []byte(`{
	  "defaultProvider": "anthropic",
	  "webUI": {"port": 9999},
	  "mcpServers": {
	    "github": {"type": "http", "url": "https://old.example/mcp"}
	  }
	}`)
	if err := os.WriteFile(path, initial, 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	changed, err := UpsertGlobalMCPServer(path, "remote-example", map[string]any{
		"type": "http",
		"url":  "https://mcp.example.com/mcp",
	})
	if err != nil {
		t.Fatalf("UpsertGlobalMCPServer: %v", err)
	}
	if !changed {
		t.Fatal("changed = false, want true")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal settings: %v", err)
	}
	if decoded["defaultProvider"] != "anthropic" {
		t.Fatalf("defaultProvider not preserved: %#v", decoded["defaultProvider"])
	}
	webUI := decoded["webUI"].(map[string]any)
	if webUI["port"].(float64) != 9999 {
		t.Fatalf("webUI.port not preserved: %#v", webUI["port"])
	}
	servers := decoded["mcpServers"].(map[string]any)
	if _, ok := servers["github"]; !ok {
		t.Fatal("existing github server removed")
	}
	remote := servers["remote-example"].(map[string]any)
	if remote["url"] != "https://mcp.example.com/mcp" {
		t.Fatalf("remote url = %#v", remote["url"])
	}
}
```

Ensure `go/internal/config/config_test.go` imports these packages if missing:

```go
import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)
```

- [ ] **Step 2: Run failing config test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestUpsertGlobalMCPServerPreservesUnrelatedSettings -count=1
```

Expected: FAIL because `UpsertGlobalMCPServer` does not exist.

- [ ] **Step 3: Implement settings upsert helper**

Add to `go/internal/config/types.go` near other settings helpers:

```go
func UpsertGlobalMCPServer(settingsPath, serverKey string, serverConfig map[string]any) (bool, error) {
	serverKey = strings.TrimSpace(serverKey)
	if serverKey == "" {
		return false, fmt.Errorf("mcp server key is required")
	}
	if len(serverConfig) == 0 {
		return false, fmt.Errorf("mcp server config is required")
	}
	raw, err := os.ReadFile(settingsPath)
	if os.IsNotExist(err) {
		raw = []byte(DefaultSettingsJSON)
	} else if err != nil {
		return false, fmt.Errorf("read settings: %w", err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return false, fmt.Errorf("parse settings: %w", err)
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	previous, existed := servers[serverKey]
	servers[serverKey] = serverConfig
	root["mcpServers"] = servers
	changed := !existed || !jsonEqual(previous, serverConfig)
	if !changed {
		return false, nil
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return false, fmt.Errorf("marshal settings: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return false, fmt.Errorf("create settings dir: %w", err)
	}
	if err := os.WriteFile(settingsPath, append(out, '\n'), 0644); err != nil {
		return false, fmt.Errorf("write settings: %w", err)
	}
	return true, nil
}

func jsonEqual(a, b any) bool {
	aj, _ := json.Marshal(a)
	bj, _ := json.Marshal(b)
	return bytes.Equal(aj, bj)
}
```

`types.go` already imports `bytes`, `encoding/json`, `fmt`, `os`, `path/filepath`, and `strings`, so no new imports should be necessary.

- [ ] **Step 4: Run config test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestUpsertGlobalMCPServerPreservesUnrelatedSettings -count=1
```

Expected: PASS.

- [ ] **Step 5: Write failing service confirmation tests**

Append to `go/internal/mcpconnect/service_test.go`:

```go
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
```

- [ ] **Step 6: Run failing service confirmation test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpconnect -run TestServiceConfirmWritesSettingsAndCreatesNotConnectedEntry -count=1
```

Expected: FAIL because `Service` does not exist.

- [ ] **Step 7: Implement service proposal/confirm flow**

Create `go/internal/mcpconnect/service.go`:

```go
package mcpconnect

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

type ServiceConfig struct {
	SettingsPath string
	RegistryPath string
	Tester       ConnectionTester
}

type Service struct {
	mu        sync.Mutex
	settings  string
	registry  *Registry
	tester    ConnectionTester
	proposals map[string]Proposal
}

type ConnectionTester interface {
	Test(serverKey string) ConnectionResult
}

type ConnectionResult struct {
	Status        ClientStatus
	Message       string
	ToolCount     int
	ResourceCount int
	MissingEnv    []string
}

func NewService(cfg ServiceConfig) *Service {
	return &Service{
		settings:  cfg.SettingsPath,
		registry:  NewRegistry(cfg.RegistryPath),
		tester:    cfg.Tester,
		proposals: map[string]Proposal{},
	}
}

func (s *Service) Propose(input ProposalInput) (Proposal, string, error) {
	proposal, err := BuildProposal(input)
	if err != nil {
		return Proposal{}, "", err
	}
	token := randomToken()
	s.mu.Lock()
	s.proposals[token] = proposal
	s.mu.Unlock()
	return proposal, token, nil
}

func (s *Service) Confirm(token string) (ClientEntry, error) {
	s.mu.Lock()
	proposal, ok := s.proposals[token]
	if ok {
		delete(s.proposals, token)
	}
	s.mu.Unlock()
	if !ok {
		return ClientEntry{}, fmt.Errorf("unknown or expired MCP Connect confirmation token")
	}
	if _, err := config.UpsertGlobalMCPServer(s.settings, proposal.ServerKey, proposal.serverConfigMap()); err != nil {
		return ClientEntry{}, err
	}
	return s.registry.Upsert(EntryFromProposal(proposal))
}

func (s *Service) Connect(id string) (ClientEntry, error) {
	entry, ok, err := s.registry.Get(id)
	if err != nil {
		return ClientEntry{}, err
	}
	if !ok {
		return ClientEntry{}, fmt.Errorf("unknown MCP client %q", id)
	}
	entry.Status = StatusConnecting
	if _, err := s.registry.Upsert(entry); err != nil {
		return ClientEntry{}, err
	}
	result := ConnectionResult{Status: StatusFailed, Message: "no connection tester configured"}
	if s.tester != nil {
		result = s.tester.Test(entry.ServerKey)
	}
	message := result.Message
	if len(result.MissingEnv) > 0 {
		message = "Missing credentials: " + strings.Join(result.MissingEnv, ", ")
		result.Status = StatusMissingCredentials
	}
	return s.registry.MarkTested(entry.ID, result.Status, message, result.ToolCount, result.ResourceCount)
}

func (p Proposal) serverConfigMap() map[string]any {
	out := map[string]any{"type": p.Transport.Type}
	if p.Transport.URL != "" {
		out["url"] = p.Transport.URL
	}
	if p.Transport.Command != "" {
		out["command"] = p.Transport.Command
	}
	if len(p.Transport.Args) > 0 {
		out["args"] = p.Transport.Args
	}
	if p.Transport.HeadersHelper != "" {
		out["headers_helper"] = p.Transport.HeadersHelper
	}
	if len(p.Transport.Headers) > 0 {
		out["headers"] = p.Transport.Headers
	}
	return out
}

func randomToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return stableID("token-", fmt.Sprint(len(b)))
	}
	return hex.EncodeToString(b[:])
}
```

Add missing import to `service.go`:

```go
import "strings"
```

- [ ] **Step 8: Run service confirmation test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpconnect -run TestServiceConfirmWritesSettingsAndCreatesNotConnectedEntry -count=1
```

Expected: PASS.

- [ ] **Step 9: Commit Task 3**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/mcpconnect/service.go go/internal/mcpconnect/service_test.go go/internal/config/types.go go/internal/config/config_test.go && git commit -m "feat(mcp): confirm mcp connect global settings writes"
```

Expected: commit succeeds.

---

## Task 4: Wire `/mcp connect`, confirmation, and connection test commands

**Files:**
- Modify: `go/internal/commands/slash_commands.go`
- Modify: `go/internal/commands/slash_commands_test.go`
- Modify: `go/internal/tastecodeapp/repl_command_registry.go`
- Modify: `go/internal/tastecodeapp/repl_runtime.go`

- [ ] **Step 1: Write failing slash-command proposal test**

Append to `go/internal/commands/slash_commands_test.go`:

```go
func TestCommandRegistryMCPConnectRendersConfirmationProposal(t *testing.T) {
	dir := t.TempDir()
	service := mcpconnect.NewService(mcpconnect.ServiceConfig{
		SettingsPath: filepath.Join(dir, "settings.json"),
		RegistryPath: filepath.Join(dir, "clients.json"),
	})
	registry := NewCommandRegistry()
	out, err := registry.Execute(context.Background(), "/mcp connect \"https://github.com/example/repo\"", &CommandContext{
		MCPConnectService: service,
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for _, want := range []string{
		"MCP Connect proposal",
		"GitHub: example/repo",
		"global TasteCode settings: mcpServers.github",
		"Add MCP Client",
		"/mcp confirm",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "ghp_") {
		t.Fatalf("output leaked token-like secret:\n%s", out)
	}
}
```

Ensure imports include:

```go
import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
)
```

- [ ] **Step 2: Run failing slash proposal test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/commands -run TestCommandRegistryMCPConnectRendersConfirmationProposal -count=1
```

Expected: FAIL because `CommandContext.MCPConnectService` and `/mcp connect` handling do not exist.

- [ ] **Step 3: Modify command context and `/mcp` switch**

In `go/internal/commands/slash_commands.go`, add import:

```go
mcpconnectpkg "github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
```

Add to `CommandContext`:

```go
MCPConnectService *mcpconnectpkg.Service
```

Modify `handleMCP` switch to include these cases before `help`:

```go
case "connect", "add":
	if ctx.MCPConnectService == nil {
		return "MCP Connect\n  Error            MCP Connect service is not configured.", nil
	}
	input := strings.TrimSpace(strings.TrimPrefix(args, parts[0]))
	input = strings.Trim(input, "\"")
	proposal, token, err := ctx.MCPConnectService.Propose(mcpconnectpkg.ProposalInput{SourceURL: input})
	if err != nil {
		return fmt.Sprintf("MCP Connect\n  Unsupported      %s", err.Error()), nil
	}
	return renderMCPConnectProposal(proposal, token), nil
case "confirm":
	if ctx.MCPConnectService == nil {
		return "MCP Connect\n  Error            MCP Connect service is not configured.", nil
	}
	if len(parts) < 2 {
		return "Usage: /mcp confirm <token>", nil
	}
	entry, err := ctx.MCPConnectService.Confirm(parts[1])
	if err != nil {
		return fmt.Sprintf("MCP Connect\n  Error            %v", err), nil
	}
	return fmt.Sprintf("MCP Connect\n  Client           %s\n  Server key       %s\n  Status           %s\n  Next             Open Plugins Manager or right panel and click Connect.", entry.DisplayName, entry.ServerKey, entry.Status), nil
case "connect-test", "test-connect":
	if ctx.MCPConnectService == nil {
		return "MCP Connect\n  Error            MCP Connect service is not configured.", nil
	}
	if len(parts) < 2 {
		return "Usage: /mcp connect-test <client-id|server-key>", nil
	}
	entry, err := ctx.MCPConnectService.Connect(parts[1])
	if err != nil {
		return fmt.Sprintf("MCP Connect\n  Error            %v", err), nil
	}
	return fmt.Sprintf("MCP Connect\n  Client           %s\n  Server key       %s\n  Status           %s\n  Tools            %d\n  Resources        %d\n  Result           %s", entry.DisplayName, entry.ServerKey, entry.Status, entry.DiscoveredToolCount, entry.DiscoveredResourceCount, entry.LastTestResult), nil
```

Add helper near MCP rendering helpers:

```go
func renderMCPConnectProposal(proposal mcpconnectpkg.Proposal, token string) string {
	var sb strings.Builder
	sb.WriteString("MCP Connect proposal\n")
	sb.WriteString(fmt.Sprintf("  Client           %s\n", proposal.DisplayName))
	sb.WriteString(fmt.Sprintf("  Source URL       %s\n", proposal.SourceURL))
	sb.WriteString(fmt.Sprintf("  Intent           %s\n", proposal.Intent))
	sb.WriteString(fmt.Sprintf("  Settings target  %s\n", proposal.SettingsTarget))
	sb.WriteString(fmt.Sprintf("  Transport        %s\n", proposal.TransportSummary))
	sb.WriteString(fmt.Sprintf("  Auth             %s\n", proposal.Auth.Summary))
	sb.WriteString("  Config preview\n")
	for _, line := range strings.Split(proposal.ConfigPreview, "\n") {
		sb.WriteString("    " + line + "\n")
	}
	sb.WriteString(fmt.Sprintf("  Action           %s\n", proposal.ActionLabel))
	sb.WriteString(fmt.Sprintf("  Confirm          /mcp confirm %s", token))
	return sb.String()
}
```

- [ ] **Step 4: Run slash proposal test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/commands -run TestCommandRegistryMCPConnectRendersConfirmationProposal -count=1
```

Expected: PASS.

- [ ] **Step 5: Add slash confirm/connect-test tests**

Append to `go/internal/commands/slash_commands_test.go`:

```go
type fakeMCPConnectTester struct{ result mcpconnect.ConnectionResult }

func (f fakeMCPConnectTester) Test(serverKey string) mcpconnect.ConnectionResult { return f.result }

func TestCommandRegistryMCPConfirmAndConnectTest(t *testing.T) {
	dir := t.TempDir()
	service := mcpconnect.NewService(mcpconnect.ServiceConfig{
		SettingsPath: filepath.Join(dir, "settings.json"),
		RegistryPath: filepath.Join(dir, "clients.json"),
		Tester: fakeMCPConnectTester{result: mcpconnect.ConnectionResult{
			Status:        mcpconnect.StatusConnected,
			Message:       "connected",
			ToolCount:     3,
			ResourceCount: 2,
		}},
	})
	registry := NewCommandRegistry()
	proposalOut, err := registry.Execute(context.Background(), "/mcp connect https://github.com/example/repo", &CommandContext{MCPConnectService: service})
	if err != nil {
		t.Fatalf("proposal Execute: %v", err)
	}
	token := proposalOut[strings.LastIndex(proposalOut, "/mcp confirm ")+len("/mcp confirm "):]
	confirmOut, err := registry.Execute(context.Background(), "/mcp confirm "+strings.TrimSpace(token), &CommandContext{MCPConnectService: service})
	if err != nil {
		t.Fatalf("confirm Execute: %v", err)
	}
	if !strings.Contains(confirmOut, "Status           Not connected") {
		t.Fatalf("confirm output:\n%s", confirmOut)
	}
	testOut, err := registry.Execute(context.Background(), "/mcp connect-test mcp-client-github-example-repo", &CommandContext{MCPConnectService: service})
	if err != nil {
		t.Fatalf("connect-test Execute: %v", err)
	}
	if !strings.Contains(testOut, "Status           Connected") || !strings.Contains(testOut, "Tools            3") {
		t.Fatalf("connect-test output:\n%s", testOut)
	}
}
```

- [ ] **Step 6: Run slash confirm/connect-test tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/commands -run 'TestCommandRegistryMCP(ConfirmAndConnectTest|ConnectRendersConfirmationProposal)' -count=1
```

Expected: PASS.

- [ ] **Step 7: Wire service into REPL command context**

In `go/internal/tastecodeapp/repl_command_registry.go`, locate where `commands.CommandContext` is built and set:

```go
MCPConnectService: app.mcpConnectService,
```

In the owning app/runtime struct definition, add:

```go
mcpConnectService *mcpconnect.Service
```

In `go/internal/tastecodeapp/repl_runtime.go`, initialize it near MCP/plugin manager initialization:

```go
app.mcpConnectService = mcpconnect.NewService(mcpconnect.ServiceConfig{
	SettingsPath: app.settingsPath,
	RegistryPath: filepath.Join(app.tastecodeDir, "mcp-connect-clients.json"),
	Tester:       mcpconnect.NewManagerTester(app.mcpManager),
})
```

If the app uses different field names for settings/tastecode dirs, use the existing absolute global settings path and `.tastecode` data dir already used for session/plugin state. Add imports for `path/filepath` and `github.com/autobytaste-lab/tastecode-go/internal/mcpconnect` only where needed.

- [ ] **Step 8: Add manager-backed tester**

In `go/internal/mcpconnect/service.go`, add:

```go
type ManagerStatus interface {
	ResolveServerName(string) (string, bool)
	RefreshServer(context.Context, string) error
	ListTools(context.Context, string) ([]any, error)
}
```

If `McpServerManager` has different exact method signatures, implement `ManagerTester` against its existing methods used by `/mcp show`, `/mcp restart`, and `/mcp tools` in `slash_commands.go`. The behavior must be:

```go
type ManagerTester struct { manager *mcp.McpServerManager }

func NewManagerTester(manager *mcp.McpServerManager) *ManagerTester { return &ManagerTester{manager: manager} }

func (t *ManagerTester) Test(serverKey string) ConnectionResult {
	if t == nil || t.manager == nil {
		return ConnectionResult{Status: StatusFailed, Message: "MCP manager is not configured"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resolved, ok := t.manager.ResolveServerName(serverKey)
	if !ok {
		return ConnectionResult{Status: StatusFailed, Message: "MCP server is not configured: " + serverKey}
	}
	if err := t.manager.RefreshServer(ctx, resolved); err != nil {
		missing := missingEnvVarsFromError(err.Error())
		if len(missing) > 0 {
			return ConnectionResult{Status: StatusMissingCredentials, Message: err.Error(), MissingEnv: missing}
		}
		if strings.Contains(strings.ToLower(err.Error()), "oauth") {
			return ConnectionResult{Status: StatusNeedsAuth, Message: err.Error()}
		}
		return ConnectionResult{Status: StatusFailed, Message: err.Error()}
	}
	tools := t.manager.ToolSpecsForServer(resolved)
	resources := t.manager.ResourceCountForServer(resolved)
	return ConnectionResult{Status: StatusConnected, Message: "connected", ToolCount: len(tools), ResourceCount: resources}
}
```

If `ToolSpecsForServer` or `ResourceCountForServer` do not exist, add small adapter methods in `go/internal/mcp` that reuse the existing data paths behind `renderMcpTools` and `renderMcpResources`.

- [ ] **Step 9: Run backend command and app tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/commands ./internal/mcpconnect ./internal/tastecodeapp -count=1
```

Expected: PASS.

- [ ] **Step 10: Commit Task 4**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/commands/slash_commands.go go/internal/commands/slash_commands_test.go go/internal/tastecodeapp/repl_command_registry.go go/internal/tastecodeapp/repl_runtime.go go/internal/mcpconnect/service.go && git commit -m "feat(mcp): wire mcp connect slash workflow"
```

Expected: commit succeeds.

---

## Task 5: Merge generated MCP clients into plugin summaries

**Files:**
- Modify: `go/internal/plugin/plugin.go`
- Modify: `go/internal/plugin/manager.go`
- Modify: `go/internal/plugin/plugin_test.go`
- Modify: `go/internal/webui/server.go`
- Modify: `go/internal/webui/server_test.go`

- [ ] **Step 1: Write failing plugin summary test**

Append to `go/internal/plugin/plugin_test.go`:

```go
func TestPluginManagerSummariesIncludeMCPConnectClients(t *testing.T) {
	dir := t.TempDir()
	registry := mcpconnect.NewRegistry(filepath.Join(dir, "clients.json"))
	_, err := registry.Upsert(mcpconnect.ClientEntry{
		ID:                      "mcp-client-github-example-repo",
		DisplayName:             "GitHub: example/repo",
		SourceURL:               "https://github.com/example/repo",
		Intent:                  mcpconnect.IntentGitHubRepository,
		ServerKey:               "github",
		TransportSummary:        "http https://api.githubcopilot.com/mcp/",
		AuthStatus:              "Requires GITHUB_PERSONAL_ACCESS_TOKEN or GITHUB_PAT_TOKEN for GitHub MCP.",
		Status:                  mcpconnect.StatusNotConnected,
		DiscoveredToolCount:     0,
		DiscoveredResourceCount: 0,
	})
	if err != nil {
		t.Fatalf("registry Upsert: %v", err)
	}
	pm := NewPluginManagerWithConfig(&ManagerConfig{})
	pm.SetMCPConnectRegistry(registry)
	summaries := pm.Summaries()
	if len(summaries) != 1 {
		t.Fatalf("len(summaries) = %d", len(summaries))
	}
	got := summaries[0]
	if got.ID != "mcp-client-github-example-repo" || got.Name != "GitHub: example/repo" {
		t.Fatalf("summary identity = %+v", got)
	}
	if got.MCPClient.SourceURL != "https://github.com/example/repo" {
		t.Fatalf("MCPClient = %+v", got.MCPClient)
	}
	if got.MCPClient.Status != "Not connected" {
		t.Fatalf("status = %q", got.MCPClient.Status)
	}
	if strings.Contains(fmt.Sprintf("%+v", got), "ghp_") {
		t.Fatalf("summary leaked secret-like value: %+v", got)
	}
}
```

Ensure imports include:

```go
import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
)
```

- [ ] **Step 2: Run failing plugin summary test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/plugin -run TestPluginManagerSummariesIncludeMCPConnectClients -count=1
```

Expected: FAIL because `SetMCPConnectRegistry`, `PluginSummary.MCPClient`, and generated summaries do not exist.

- [ ] **Step 3: Extend plugin summary types**

In `go/internal/plugin/plugin.go`, add:

```go
type PluginMCPClientSummary struct {
	ClientKind              string `json:"clientKind,omitempty"`
	SourceURL               string `json:"sourceUrl,omitempty"`
	Intent                  string `json:"intent,omitempty"`
	ServerKey               string `json:"serverKey,omitempty"`
	TransportSummary        string `json:"transportSummary,omitempty"`
	AuthStatus              string `json:"authStatus,omitempty"`
	Status                  string `json:"status,omitempty"`
	LastTestResult          string `json:"lastTestResult,omitempty"`
	DiscoveredToolCount     int    `json:"discoveredToolCount,omitempty"`
	DiscoveredResourceCount int    `json:"discoveredResourceCount,omitempty"`
}
```

Add field to `PluginSummary`:

```go
MCPClient PluginMCPClientSummary `json:"mcpClient,omitempty"`
```

- [ ] **Step 4: Add registry attachment and generated summaries**

In `go/internal/plugin/manager.go`, add import:

```go
"github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
```

Add field to `PluginManager`:

```go
mcpConnectRegistry *mcpconnect.Registry
```

Add method:

```go
func (pm *PluginManager) SetMCPConnectRegistry(registry *mcpconnect.Registry) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.mcpConnectRegistry = registry
}
```

Modify `Summaries()` after registered plugin summaries are appended:

```go
if pm.mcpConnectRegistry != nil {
	entries, err := pm.mcpConnectRegistry.List()
	if err == nil {
		for _, entry := range entries {
			summaries = append(summaries, PluginSummary{
				ID:             entry.ID,
				Name:           entry.DisplayName,
				Version:        "mcp-connect",
				Description:    "MCP client generated by MCP Connect",
				Kind:           External,
				Enabled:        true,
				State:          PluginStateUnconfigured,
				LastError:      entry.LastError,
				ToolCount:      entry.DiscoveredToolCount,
				Root:           "",
				UI:             PluginUIManifest{},
				MCP:            PluginMcpSummary{},
				MCPClient: PluginMCPClientSummary{
					ClientKind:              "mcp-connect",
					SourceURL:               entry.SourceURL,
					Intent:                  string(entry.Intent),
					ServerKey:               entry.ServerKey,
					TransportSummary:        entry.TransportSummary,
					AuthStatus:              entry.AuthStatus,
					Status:                  string(entry.Status),
					LastTestResult:          entry.LastTestResult,
					DiscoveredToolCount:     entry.DiscoveredToolCount,
					DiscoveredResourceCount: entry.DiscoveredResourceCount,
				},
			})
		}
	}
}
```

Use the exact existing `PluginSummary` field names in `plugin.go`; if they differ, map the same values to the existing names and keep the `MCPClient` field exactly as above.

- [ ] **Step 5: Run plugin summary test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/plugin -run TestPluginManagerSummariesIncludeMCPConnectClients -count=1
```

Expected: PASS.

- [ ] **Step 6: Wire registry into plugin manager during app startup**

Where `mcpconnect.Service` is created in `go/internal/tastecodeapp/repl_runtime.go`, keep the registry instance in the service accessible:

```go
registry := mcpconnect.NewRegistry(filepath.Join(app.tastecodeDir, "mcp-connect-clients.json"))
app.mcpConnectService = mcpconnect.NewService(mcpconnect.ServiceConfig{
	SettingsPath: app.settingsPath,
	RegistryPath: filepath.Join(app.tastecodeDir, "mcp-connect-clients.json"),
	Registry:     registry,
	Tester:       mcpconnect.NewManagerTester(app.mcpManager),
})
app.pluginManager.SetMCPConnectRegistry(registry)
```

If `ServiceConfig` does not yet accept `Registry`, add:

```go
Registry *Registry
```

and in `NewService` use the supplied registry when non-nil:

```go
registry := cfg.Registry
if registry == nil {
	registry = NewRegistry(cfg.RegistryPath)
}
```

- [ ] **Step 7: Add web API visibility test**

In `go/internal/webui/server_test.go`, add a test that creates a server with a plugin manager containing `SetMCPConnectRegistry(registry)`, calls the existing plugin list endpoint, and asserts the JSON contains:

```json
{
  "id": "mcp-client-github-example-repo",
  "name": "GitHub: example/repo",
  "mcpClient": {
    "clientKind": "mcp-connect",
    "status": "Not connected",
    "serverKey": "github"
  }
}
```

Use the same test fixture style as existing plugin endpoint tests in `server_test.go`.

- [ ] **Step 8: Run plugin and webui tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/plugin ./internal/webui ./internal/tastecodeapp -count=1
```

Expected: PASS.

- [ ] **Step 9: Commit Task 5**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/plugin/plugin.go go/internal/plugin/manager.go go/internal/plugin/plugin_test.go go/internal/webui/server.go go/internal/webui/server_test.go go/internal/tastecodeapp/repl_runtime.go && git commit -m "feat(plugin): expose mcp connect clients in plugin summaries"
```

Expected: commit succeeds.

---

## Task 6: Add Flutter MCP Connect mode transform and composer UX

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_right_panel.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
- Create: `clients/flutter/tastecode_ui/test/mcp_connect_mode_test.dart`

- [ ] **Step 1: Write failing Dart mode helper tests**

Create `clients/flutter/tastecode_ui/test/mcp_connect_mode_test.dart`:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/domain/workflow_modes.dart';

void main() {
  test('MCP Connect mode label, icon, and toggle order are defined', () {
    expect(tasteCodeUIModeLabel(TasteCodeUIMode.mcpConnect), 'MCP Connect');
    expect(tasteCodeUIModeTooltip(TasteCodeUIMode.mcpConnect), contains('MCP Connect'));
    expect(toggledTasteCodeUIMode(TasteCodeUIMode.pluginMcp), TasteCodeUIMode.mcpConnect);
    expect(toggledTasteCodeUIMode(TasteCodeUIMode.mcpConnect), TasteCodeUIMode.design);
  });

  test('MCP Connect mode turns URL input into slash command', () {
    expect(
      mcpConnectModePromptForInput('https://github.com/example/repo'),
      '/mcp connect "https://github.com/example/repo"',
    );
    expect(
      mcpConnectModeDisplayText('https://github.com/example/repo'),
      'mcp connect: "https://github.com/example/repo"',
    );
  });

  test('MCP Connect mode preserves explicit mcp slash command', () {
    expect(
      mcpConnectModePromptForInput('/mcp list'),
      '/mcp list',
    );
    expect(
      mcpConnectModeDisplayText('/mcp list'),
      '/mcp list',
    );
  });
}
```

- [ ] **Step 2: Run failing Flutter mode tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/mcp_connect_mode_test.dart
```

Expected: FAIL because `TasteCodeUIMode.mcpConnect` and helpers do not exist.

- [ ] **Step 3: Implement mode enum, labels, icons, and helpers**

In `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`, add enum case:

```dart
mcpConnect,
```

Update `tasteCodeUIModeLabel`:

```dart
case TasteCodeUIMode.mcpConnect:
  return 'MCP Connect';
```

Update `tasteCodeUIModeIcon`:

```dart
case TasteCodeUIMode.mcpConnect:
  return Icons.hub_outlined;
```

Update `toggledTasteCodeUIMode`:

```dart
case TasteCodeUIMode.pluginMcp:
  return TasteCodeUIMode.mcpConnect;
case TasteCodeUIMode.mcpConnect:
  return TasteCodeUIMode.design;
```

Add helpers near Plugin MCP helpers:

```dart
bool isMcpSlashPrompt(String input) {
  final trimmed = input.trim().toLowerCase();
  return trimmed == '/mcp' || trimmed.startsWith('/mcp ');
}

String mcpConnectPrompt([String context = '']) {
  final trimmed = context.trim();
  if (trimmed.isEmpty) {
    return '/mcp connect';
  }
  return '/mcp connect "${gsdEscapeQuotedArgument(trimmed)}"';
}

String mcpConnectModePromptForInput(String input) {
  final trimmed = input.trim();
  if (isMcpSlashPrompt(trimmed)) {
    return trimmed;
  }
  return mcpConnectPrompt(trimmed);
}

String mcpConnectModeDisplayText(String input) {
  final trimmed = input.trim();
  if (trimmed.isEmpty || isMcpSlashPrompt(trimmed)) {
    return trimmed;
  }
  return 'mcp connect: "$trimmed"';
}
```

- [ ] **Step 4: Update `_sendCurrentInput` mode routing**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`, add:

```dart
final mcpConnectMode = _uiMode == TasteCodeUIMode.mcpConnect;
```

Replace the `modeInput` ternary with:

```dart
final modeInput = AutoByTasteMode
    ? AutoByTasteModePromptForInput(
        typedInput,
        injectBrainstorming: injectBrainstorming,
      )
    : pluginMcpMode
        ? pluginMcpModePromptForInput(
            typedInput,
            injectBuilder: injectPluginMcpBuilder,
          )
        : mcpConnectMode
            ? mcpConnectModePromptForInput(typedInput)
            : typedInput;
```

Replace the `displayText` ternary with:

```dart
displayText: AutoByTasteMode
    ? AutoByTasteModeDisplayText(
        typedInput,
        injectedBrainstorming: injectBrainstorming,
      )
    : pluginMcpMode
        ? pluginMcpModeDisplayText(
            typedInput,
            injectedBuilder: injectPluginMcpBuilder,
          )
        : mcpConnectMode
            ? mcpConnectModeDisplayText(typedInput)
            : typedInput,
```

Do not set `chat.AutoByTasteBootstrapped` for MCP Connect mode.

- [ ] **Step 5: Update right-panel mode status**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_right_panel.dart`, update `_setUIMode` status switch:

```dart
TasteCodeUIMode.mcpConnect => 'mcp connect mode',
```

Do not include `mcpConnect` in `_AutoByTasteTabAvailable` and do not auto-open the AutoByTaste tab for it. If right panel should open, open plugin panel only after a generated client exists through existing plugin selection behavior.

- [ ] **Step 6: Update composer placeholder/help copy**

In `clients/flutter/tastecode_ui/lib/src/components/composer.dart`, find the composer placeholder logic and add an MCP Connect branch with this copy:

```dart
'MCP Connect: paste a GitHub repository URL or remote MCP server docs URL'
```

Find mode helper/tooltip copy in the composer UI and add:

```dart
'Creates a confirmed MCP client proposal. Nothing is written until you confirm.'
```

- [ ] **Step 7: Run Flutter mode tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/mcp_connect_mode_test.dart
```

Expected: PASS.

- [ ] **Step 8: Run focused existing mode tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/assistant_blurry_reveal_test.dart test/mcp_connect_mode_test.dart
```

Expected: PASS. `assistant_blurry_reveal_test.dart` is included because it is already modified in the working tree and catches broad conversation rendering regressions.

- [ ] **Step 9: Commit Task 6**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_right_panel.dart clients/flutter/tastecode_ui/lib/src/components/composer.dart clients/flutter/tastecode_ui/test/mcp_connect_mode_test.dart && git commit -m "feat(ui): add mcp connect composer mode"
```

Expected: commit succeeds.

---

## Task 7: Render generated MCP client metadata and Connect action in Flutter plugin UI

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart`
- Modify: existing Plugins Manager component in `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart` or component file where plugin rows are rendered
- Create: `clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart`

- [ ] **Step 1: Write failing model parse tests**

Create `clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart`:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/data/runtime_models.dart';

void main() {
  test('PluginSummaryItem parses MCP Connect client metadata', () {
    final plugin = PluginSummaryItem.fromJson({
      'id': 'mcp-client-github-example-repo',
      'name': 'GitHub: example/repo',
      'version': 'mcp-connect',
      'description': 'MCP client generated by MCP Connect',
      'kind': 'external',
      'enabled': true,
      'state': 'unconfigured',
      'lastError': '',
      'toolCount': 0,
      'root': '',
      'ui': {'rightSidebarTabs': []},
      'mcp': {'declaredCount': 0, 'readyCount': 0, 'blockedCount': 0, 'failedCount': 0, 'toolCount': 0, 'toolNames': []},
      'mcpClient': {
        'clientKind': 'mcp-connect',
        'sourceUrl': 'https://github.com/example/repo',
        'intent': 'github_repository',
        'serverKey': 'github',
        'transportSummary': 'http https://api.githubcopilot.com/mcp/',
        'authStatus': 'Requires GITHUB_PERSONAL_ACCESS_TOKEN or GITHUB_PAT_TOKEN for GitHub MCP.',
        'status': 'Not connected',
        'discoveredToolCount': 0,
        'discoveredResourceCount': 0,
      },
    });
    expect(plugin.mcpClient.isMcpConnectClient, isTrue);
    expect(plugin.mcpClient.status, 'Not connected');
    expect(plugin.mcpClient.serverKey, 'github');
    expect(plugin.mcpClient.canConnect, isTrue);
  });
}
```

- [ ] **Step 2: Run failing model test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/mcp_connect_plugin_ui_test.dart
```

Expected: FAIL because `mcpClient` model does not exist.

- [ ] **Step 3: Implement Dart MCP client summary model**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, add class near `PluginMcpSummary`:

```dart
class PluginMcpClientSummary {
  const PluginMcpClientSummary({
    required this.clientKind,
    required this.sourceUrl,
    required this.intent,
    required this.serverKey,
    required this.transportSummary,
    required this.authStatus,
    required this.status,
    required this.lastTestResult,
    required this.discoveredToolCount,
    required this.discoveredResourceCount,
  });

  factory PluginMcpClientSummary.fromJson(Map<String, dynamic> json) =>
      PluginMcpClientSummary(
        clientKind: _string(json['clientKind']),
        sourceUrl: _string(json['sourceUrl']),
        intent: _string(json['intent']),
        serverKey: _string(json['serverKey']),
        transportSummary: _string(json['transportSummary']),
        authStatus: _string(json['authStatus']),
        status: _string(json['status']),
        lastTestResult: _string(json['lastTestResult']),
        discoveredToolCount: _int(json['discoveredToolCount']),
        discoveredResourceCount: _int(json['discoveredResourceCount']),
      );

  static const empty = PluginMcpClientSummary(
    clientKind: '',
    sourceUrl: '',
    intent: '',
    serverKey: '',
    transportSummary: '',
    authStatus: '',
    status: '',
    lastTestResult: '',
    discoveredToolCount: 0,
    discoveredResourceCount: 0,
  );

  final String clientKind;
  final String sourceUrl;
  final String intent;
  final String serverKey;
  final String transportSummary;
  final String authStatus;
  final String status;
  final String lastTestResult;
  final int discoveredToolCount;
  final int discoveredResourceCount;

  bool get isMcpConnectClient => clientKind == 'mcp-connect';
  bool get canConnect {
    final normalized = status.trim().toLowerCase();
    return isMcpConnectClient &&
        (normalized.isEmpty ||
            normalized == 'not connected' ||
            normalized == 'failed' ||
            normalized == 'needs auth' ||
            normalized == 'missing credentials');
  }
}
```

Add field to `PluginSummaryItem` constructor and class:

```dart
required this.mcpClient,
final PluginMcpClientSummary mcpClient;
```

In `PluginSummaryItem.fromJson`, parse:

```dart
mcpClient: PluginMcpClientSummary.fromJson(_jsonMap(json['mcpClient'])),
```

- [ ] **Step 4: Run model test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/mcp_connect_plugin_ui_test.dart
```

Expected: PASS.

- [ ] **Step 5: Add Connect action prompt helper**

In `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`, add:

```dart
String mcpConnectTestPrompt(String clientIdOrServerKey) {
  final target = clientIdOrServerKey.trim();
  return '/mcp connect-test ${gsdEscapeQuotedArgument(target)}';
}
```

Add a unit test to `mcp_connect_mode_test.dart`:

```dart
test('MCP Connect test prompt targets client id', () {
  expect(
    mcpConnectTestPrompt('mcp-client-github-example-repo'),
    '/mcp connect-test mcp-client-github-example-repo',
  );
});
```

- [ ] **Step 6: Render MCP Connect details in right sidebar**

In `clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart`, in `PluginWorkflowPanelState.build`, before the generic `_PluginCompactStatusCard`, add:

```dart
if (widget.item.plugin.mcpClient.isMcpConnectClient)
  _PluginMcpClientConnectPanel(
    key: ValueKey('plugin-mcp-client-connect-${widget.item.key}'),
    plugin: widget.item.plugin,
    busy: _busyActionId == 'mcp-connect-test',
    onConnect: () async {
      setState(() => _busyActionId = 'mcp-connect-test');
      try {
        await widget.onRunAction(
          widget.item.plugin,
          widget.item.tab,
          PluginRightSidebarActionItem(
            id: 'mcp-connect-test',
            label: 'Connect',
            tool: '',
            action: 'connect',
            description: 'Test this MCP client connection.',
            execution: 'chat',
            promptTemplate: mcpConnectTestPrompt(widget.item.plugin.id),
            primary: true,
          ),
          '',
        );
      } finally {
        if (mounted) {
          setState(() => _busyActionId = '');
        }
      }
    },
  ),
```

If `PluginRightSidebarActionItem` does not expose a public constructor with these fields, add a small private method `_runMcpConnectTest()` that directly calls the existing callback path used by right-panel plugin actions with a synthesized action in the same shape as parsed manifest actions.

Add widget class:

```dart
class _PluginMcpClientConnectPanel extends StatelessWidget {
  const _PluginMcpClientConnectPanel({
    super.key,
    required this.plugin,
    required this.busy,
    required this.onConnect,
  });

  final PluginSummaryItem plugin;
  final bool busy;
  final Future<void> Function() onConnect;

  @override
  Widget build(BuildContext context) {
    final client = plugin.mcpClient;
    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: tcSurface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: tcLine),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              const Icon(Icons.hub_outlined, size: 16, color: tcBlue),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  client.status.isEmpty ? 'Not connected' : client.status,
                  style: const TextStyle(color: tcText, fontWeight: tcAppFontWeight, fontSize: 13),
                ),
              ),
              if (client.canConnect)
                TextButton.icon(
                  onPressed: busy ? null : () => unawaited(onConnect()),
                  icon: busy
                      ? const SizedBox(width: 12, height: 12, child: CircularProgressIndicator(strokeWidth: 2))
                      : const Icon(Icons.play_arrow_outlined, size: 16),
                  label: Text(busy ? 'Connecting…' : 'Connect'),
                ),
            ],
          ),
          const SizedBox(height: 8),
          _PluginMcpClientField(label: 'Source', value: client.sourceUrl),
          _PluginMcpClientField(label: 'Intent', value: client.intent),
          _PluginMcpClientField(label: 'Server key', value: client.serverKey),
          _PluginMcpClientField(label: 'Transport', value: client.transportSummary),
          _PluginMcpClientField(label: 'Auth', value: client.authStatus),
          _PluginMcpClientField(label: 'Tools/resources', value: '${client.discoveredToolCount}/${client.discoveredResourceCount}'),
          if (client.lastTestResult.trim().isNotEmpty)
            _PluginMcpClientField(label: 'Last test', value: client.lastTestResult),
        ],
      ),
    );
  }
}

class _PluginMcpClientField extends StatelessWidget {
  const _PluginMcpClientField({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    if (value.trim().isEmpty) {
      return const SizedBox.shrink();
    }
    return Padding(
      padding: const EdgeInsets.only(top: 4),
      child: Text(
        '$label: $value',
        maxLines: 3,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(color: tcMuted, fontSize: 12, height: 1.25),
      ),
    );
  }
}
```

- [ ] **Step 7: Update Plugins Manager status badge text**

In the plugin row/card component, locate status calculation like `_pluginStatusText(plugin)`. Add first branch:

```dart
if (plugin.mcpClient.isMcpConnectClient) {
  return plugin.mcpClient.status.trim().isEmpty
      ? 'Not connected'
      : plugin.mcpClient.status.trim();
}
```

Update status color helper:

```dart
if (plugin.mcpClient.isMcpConnectClient) {
  switch (plugin.mcpClient.status.trim().toLowerCase()) {
    case 'connected':
      return tcGreen;
    case 'connecting':
      return tcYellow;
    case 'needs auth':
    case 'missing credentials':
      return tcYellow;
    case 'failed':
      return tcRed;
    default:
      return tcMuted;
  }
}
```

- [ ] **Step 8: Run Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/mcp_connect_mode_test.dart test/mcp_connect_plugin_ui_test.dart
```

Expected: PASS.

- [ ] **Step 9: Commit Task 7**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart clients/flutter/tastecode_ui/test/mcp_connect_mode_test.dart clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart && git commit -m "feat(ui): render mcp connect plugin clients"
```

Expected: commit succeeds.

---

## Task 8: Full workflow tests, error states, and docs cross-check

**Files:**
- Modify: `go/internal/mcpconnect/service_test.go`
- Modify: `go/internal/commands/slash_commands_test.go`
- Modify: `clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart`
- Modify: `docs/AutoByTaste/specs/2026-05-15-mcp-connect-mode-design.md` only if implementation intentionally deviates

- [ ] **Step 1: Add missing credentials connection test**

Append to `go/internal/mcpconnect/service_test.go`:

```go
type fakeTester struct{ result ConnectionResult }

func (f fakeTester) Test(serverKey string) ConnectionResult { return f.result }

func TestServiceConnectReportsMissingCredentialsWithoutSecretLeak(t *testing.T) {
	dir := t.TempDir()
	service := NewService(ServiceConfig{
		SettingsPath: dir + "/settings.json",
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
```

- [ ] **Step 2: Run missing credentials test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpconnect -run TestServiceConnectReportsMissingCredentialsWithoutSecretLeak -count=1
```

Expected: PASS. If it fails because the redaction keeps JSON wrapper text, adjust assertions to check only that `GITHUB_PERSONAL_ACCESS_TOKEN` is present and `ghp_secretvalue` is absent.

- [ ] **Step 3: Add unsupported docs slash-command test**

Append to `go/internal/commands/slash_commands_test.go`:

```go
func TestCommandRegistryMCPConnectUnsupportedDocsDoesNotWrite(t *testing.T) {
	dir := t.TempDir()
	service := mcpconnect.NewService(mcpconnect.ServiceConfig{
		SettingsPath: filepath.Join(dir, "settings.json"),
		RegistryPath: filepath.Join(dir, "clients.json"),
	})
	registry := NewCommandRegistry()
	out, err := registry.Execute(context.Background(), "/mcp connect https://docs.example.com/local-only", &CommandContext{MCPConnectService: service})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "Unsupported") {
		t.Fatalf("output should explain unsupported URL:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "clients.json")); !os.IsNotExist(err) {
		t.Fatalf("registry should not be created for unsupported docs, stat err=%v", err)
	}
}
```

Note: since slash command does not fetch docs in v1 command tests, this test should use a service test seam for page text if added. If `/mcp connect <url>` fetches docs through the service, inject a fake fetcher returning local-only text. The assertion remains: unsupported output and no registry write.

- [ ] **Step 4: Add Flutter status rendering tests**

Append to `clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart`:

```dart
test('MCP Connect status helper allows reconnect on auth and failure states', () {
  PluginMcpClientSummary client(String status) => PluginMcpClientSummary.fromJson({
        'clientKind': 'mcp-connect',
        'status': status,
      });

  expect(client('Not connected').canConnect, isTrue);
  expect(client('Missing credentials').canConnect, isTrue);
  expect(client('Needs auth').canConnect, isTrue);
  expect(client('Failed').canConnect, isTrue);
  expect(client('Connected').canConnect, isFalse);
  expect(client('Connecting').canConnect, isFalse);
});
```

- [ ] **Step 5: Run complete focused backend tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpconnect ./internal/commands ./internal/config ./internal/plugin ./internal/webui ./internal/tastecodeapp -count=1
```

Expected: PASS.

- [ ] **Step 6: Run complete focused Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/mcp_connect_mode_test.dart test/mcp_connect_plugin_ui_test.dart test/assistant_blurry_reveal_test.dart
```

Expected: PASS.

- [ ] **Step 7: Run formatting**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && gofmt -w internal/mcpconnect internal/commands/slash_commands.go internal/commands/slash_commands_test.go internal/config/types.go internal/config/config_test.go internal/plugin/plugin.go internal/plugin/manager.go internal/plugin/plugin_test.go internal/tastecodeapp/repl_command_registry.go internal/tastecodeapp/repl_runtime.go internal/webui/server.go internal/webui/server_test.go
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && dart format lib/src/domain/workflow_modes.dart lib/src/app/taste_code_home_turn_stream.dart lib/src/app/taste_code_home_right_panel.dart lib/src/components/composer.dart lib/src/data/runtime_models.dart lib/src/components/plugin_sidebar_panel.dart test/mcp_connect_mode_test.dart test/mcp_connect_plugin_ui_test.dart
```

Expected: both formatters complete without errors.

- [ ] **Step 8: Run final focused tests after formatting**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpconnect ./internal/commands ./internal/config ./internal/plugin ./internal/webui ./internal/tastecodeapp -count=1
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/mcp_connect_mode_test.dart test/mcp_connect_plugin_ui_test.dart test/assistant_blurry_reveal_test.dart
```

Expected: PASS.

- [ ] **Step 9: Self-review against acceptance criteria**

Use this checklist and update code before committing if any answer is no:

```markdown
- [ ] MCP Connect appears in the composer mode switcher.
- [ ] MCP Connect submit transforms URL to `/mcp connect "<url>"`.
- [ ] GitHub repo URLs create GitHub-context proposals using `mcpServers.github`.
- [ ] Remote docs with explicit HTTPS MCP endpoints create remote proposals.
- [ ] Local-only docs do not write settings or registry entries.
- [ ] Confirmation is required before global settings writes.
- [ ] Confirmation creates/updates a plugin-visible entry with status `Not connected`.
- [ ] Duplicate confirm/update paths do not create duplicate registry entries.
- [ ] Plugin Manager/right panel show source URL, intent, server key, transport, auth, status, and tool/resource counts.
- [ ] Connect action updates status to `Connected`, `Needs auth`, `Missing credentials`, or `Failed`.
- [ ] Missing credential messages include exact env var names and no secret values.
- [ ] Connected tool/resource counts come from existing MCP manager paths.
```

- [ ] **Step 10: Commit Task 8**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/mcpconnect go/internal/commands/slash_commands.go go/internal/commands/slash_commands_test.go go/internal/config/types.go go/internal/config/config_test.go go/internal/plugin/plugin.go go/internal/plugin/manager.go go/internal/plugin/plugin_test.go go/internal/tastecodeapp/repl_command_registry.go go/internal/tastecodeapp/repl_runtime.go go/internal/webui/server.go go/internal/webui/server_test.go clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_right_panel.dart clients/flutter/tastecode_ui/lib/src/components/composer.dart clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart clients/flutter/tastecode_ui/test/mcp_connect_mode_test.dart clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart && git commit -m "test(mcp): cover mcp connect workflow states"
```

Expected: commit succeeds.

---

## Implementation notes and guardrails

- Do not execute arbitrary repository code for GitHub URLs. Always map GitHub repo URLs to existing GitHub MCP context behavior.
- Do not persist secret values in the registry. Registry fields are display metadata only.
- Do not write global settings before `/mcp confirm <token>`.
- Do not create a registry entry when proposal generation fails.
- Prefer updating existing entries by stable id/server key rather than creating duplicates.
- If the existing `McpServerManager` cannot reload a newly written global config without restart, set the generated client status/result to explain the reload requirement. Do not silently report success.
- Keep Flutter MCP Connect mode deterministic. The UI must not parse docs or infer config.

## Self-review result

- Spec coverage: The tasks cover composer mode, deterministic command transform, URL inference, proposal confirmation, global settings writes, generated plugin registry, plugin manager/right-panel visibility, Connect testing, missing credentials, OAuth/failed states, local-only rejection, and backend/Flutter tests.
- Placeholder scan: No `TBD`, `TODO`, or unspecified test steps remain. Where existing code signatures may differ, the plan provides the exact intended adapter behavior and commands to verify it.
- Type consistency: Backend terms use `Proposal`, `ClientEntry`, `Registry`, `Service`, `StatusNotConnected`, and `MCPClient` consistently. Flutter terms use `TasteCodeUIMode.mcpConnect`, `PluginMcpClientSummary`, `mcpConnectModePromptForInput`, and `mcpConnectTestPrompt` consistently.
