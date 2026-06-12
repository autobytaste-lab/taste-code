# TasteCode Settings Single Source Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a shared Go Settings Service that makes `~/.tastecode/settings.json` canonical for user-facing provider/model/runtime settings while preserving compatible workspace overrides and legacy settings.

**Architecture:** Add a focused settings service inside `go/internal/config` that owns canonical user settings, workspace allowlist overrides, effective settings provenance, validation, and migration-on-save. Route Web UI settings/provider handlers through the service, then update runtime config loading so managed fields follow the same user-first plus explicit-workspace-override rules.

**Tech Stack:** Go standard library, existing `internal/config` JSON helpers, existing `internal/webui` HTTP handlers, existing Go test suite.

---

## File structure

- Create `go/internal/config/settings_service.go`
  - Public service entry points: `NewSettingsService`, `LoadUserSettings`, `LoadWorkspaceOverrides`, `LoadEffectiveSettings`, `ValidateSettingsChange`, `SaveSettingsChange`, `ExplainSetting`.
  - Path resolution for user settings and workspace settings.
  - Effective settings merge and provenance construction.
- Create `go/internal/config/settings_service_types.go`
  - Focused data types for scoped changes, provenance, migration messages, field errors, and service options.
- Create `go/internal/config/settings_service_validation.go`
  - Managed-field validation, workspace allowlist enforcement, credential-reference validation, inline-secret rejection.
- Create `go/internal/config/settings_service_migration.go`
  - Migration-on-save behavior from legacy workspace-managed fields to canonical user settings.
- Create `go/internal/config/settings_service_test.go`
  - Service tests for defaults, user settings, workspace allowlist overrides, validation, migration, unknown-field preservation, malformed JSON, and provenance.
- Modify `go/internal/config/workspace_settings.go`
  - Reuse helper functions where possible; route new user-facing service save paths away from workspace-only behavior.
  - Keep existing `LoadWorkspaceSettingsView` and `SaveWorkspaceSettingsPatch` for compatibility until handlers are migrated.
- Modify `go/internal/config/types.go`
  - Update `ConfigLoader.Load`/merge behavior for managed runtime/provider/model fields so it uses the same effective managed document as the service.
- Modify `go/internal/config/config_test.go`
  - Add runtime-loader tests proving project settings cannot override disallowed credential references or non-allowlisted managed user fields.
- Modify `go/internal/webui/api_types.go`
  - Add optional provenance and migration result fields to `settingsResponse` without removing existing fields.
- Modify `go/internal/webui/settings_handlers.go`
  - Replace duplicated LLM/user-settings merge code with calls into `config.SettingsService`.
- Modify `go/internal/webui/provider_handlers.go`
  - Route provider/model profile reads and writes through canonical user settings via the service.
- Modify `go/internal/webui/server_test.go`
  - Add/adjust handler tests for canonical user writes, workspace override rejection, warnings, and migration results.

## Task 1: Add service types and path helpers

**Files:**
- Create: `go/internal/config/settings_service_types.go`
- Create: `go/internal/config/settings_service.go`
- Test: `go/internal/config/settings_service_test.go`

- [ ] **Step 1: Write failing tests for path resolution and empty settings loading**

Add this file:

```go
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsServicePathsAndEmptyLoad(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	svc := NewSettingsService(SettingsServiceOptions{Workspace: workspace, ConfigHome: configHome})

	if got := svc.UserSettingsPath(); got != filepath.Join(configHome, "settings.json") {
		t.Fatalf("UserSettingsPath() = %q, want %q", got, filepath.Join(configHome, "settings.json"))
	}
	if got := svc.WorkspaceSettingsPath(); got != filepath.Join(workspace, ".tastecode", "settings.json") {
		t.Fatalf("WorkspaceSettingsPath() = %q", got)
	}

	user, err := svc.LoadUserSettings()
	if err != nil {
		t.Fatalf("LoadUserSettings: %v", err)
	}
	if user.Path != filepath.Join(configHome, "settings.json") {
		t.Fatalf("user.Path = %q", user.Path)
	}
	if len(user.Document) != 0 {
		t.Fatalf("empty missing user settings should load empty document, got %+v", user.Document)
	}

	workspaceDoc, err := svc.LoadWorkspaceOverrides()
	if err != nil {
		t.Fatalf("LoadWorkspaceOverrides: %v", err)
	}
	if workspaceDoc.Path != filepath.Join(workspace, ".tastecode", "settings.json") {
		t.Fatalf("workspace.Path = %q", workspaceDoc.Path)
	}
	if len(workspaceDoc.Document) != 0 {
		t.Fatalf("empty missing workspace settings should load empty document, got %+v", workspaceDoc.Document)
	}

	if _, err := os.Stat(filepath.Join(configHome, "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("load should not create user settings file, stat err=%v", err)
	}
}
```

- [ ] **Step 2: Run the failing test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestSettingsServicePathsAndEmptyLoad -count=1
```

Expected: FAIL because `NewSettingsService` and related types do not exist.

- [ ] **Step 3: Add service types**

Create `go/internal/config/settings_service_types.go`:

```go
package config

import "strings"

type SettingsScope string

const (
	SettingsScopeUser      SettingsScope = "user"
	SettingsScopeWorkspace SettingsScope = "workspace"
)

type SettingsServiceOptions struct {
	Workspace  string
	ConfigHome string
}

type SettingsDocument struct {
	Path       string
	Document   map[string]any
	RawJSON    string
	ParseError string
}

type SettingProvenance struct {
	Value     any    `json:"value,omitempty"`
	Source    string `json:"source"`
	Path      string `json:"path,omitempty"`
	Overrides string `json:"overrides,omitempty"`
}

type SettingsMigrationMessage struct {
	Kind    string `json:"kind"`
	Path    string `json:"path"`
	Message string `json:"message"`
}

type SettingsChange struct {
	Scope    SettingsScope
	Settings WorkspaceSettingsBody
}

type SettingsSaveResult struct {
	View       *WorkspaceSettingsView
	Effective  map[string]any
	Provenance map[string]SettingProvenance
	Messages   []SettingsMigrationMessage
	Warnings   []string
}

func normalizeSettingsScope(scope SettingsScope) SettingsScope {
	switch SettingsScope(strings.ToLower(strings.TrimSpace(string(scope)))) {
	case SettingsScopeWorkspace:
		return SettingsScopeWorkspace
	default:
		return SettingsScopeUser
	}
}
```

- [ ] **Step 4: Add path and load helpers**

Create `go/internal/config/settings_service.go`:

```go
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type SettingsService struct {
	workspace  string
	configHome string
}

func NewSettingsService(opts SettingsServiceOptions) *SettingsService {
	workspace := strings.TrimSpace(opts.Workspace)
	if workspace == "" {
		workspace = "."
	}
	if abs, err := filepath.Abs(workspace); err == nil {
		workspace = abs
	}
	configHome := strings.TrimSpace(opts.ConfigHome)
	if configHome == "" {
		configHome = defaultConfigHome()
	}
	return &SettingsService{workspace: filepath.Clean(workspace), configHome: filepath.Clean(configHome)}
}

func (s *SettingsService) UserSettingsPath() string {
	return filepath.Join(s.configHome, "settings.json")
}

func (s *SettingsService) WorkspaceSettingsPath() string {
	return filepath.Join(s.workspace, ".tastecode", "settings.json")
}

func (s *SettingsService) LoadUserSettings() (SettingsDocument, error) {
	return readSettingsDocument(s.UserSettingsPath())
}

func (s *SettingsService) LoadWorkspaceOverrides() (SettingsDocument, error) {
	return readSettingsDocument(s.WorkspaceSettingsPath())
}

func readSettingsDocument(path string) (SettingsDocument, error) {
	doc := SettingsDocument{Path: path, Document: map[string]any{}}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return doc, nil
		}
		return doc, fmt.Errorf("read settings %s: %w", path, err)
	}
	doc.RawJSON = string(data)
	if strings.TrimSpace(string(data)) == "" {
		return doc, nil
	}
	if err := json.Unmarshal(data, &doc.Document); err != nil {
		doc.ParseError = err.Error()
		return doc, nil
	}
	return doc, nil
}
```

- [ ] **Step 5: Run the test and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestSettingsServicePathsAndEmptyLoad -count=1
```

Expected: PASS.

Commit:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/config/settings_service_types.go go/internal/config/settings_service.go go/internal/config/settings_service_test.go && git commit -m "feat(config): add settings service skeleton"
```

## Task 2: Load effective settings with workspace allowlist and provenance

**Files:**
- Modify: `go/internal/config/settings_service.go`
- Modify: `go/internal/config/settings_service_types.go`
- Test: `go/internal/config/settings_service_test.go`

- [ ] **Step 1: Add failing tests for effective merge and provenance**

Append to `go/internal/config/settings_service_test.go`:

```go
func TestSettingsServiceEffectiveSettingsUsesUserThenWorkspaceAllowlist(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	mustWriteJSON(t, filepath.Join(configHome, "settings.json"), map[string]any{
		"defaultProvider": "openai",
		"model":           "gpt-4.1",
		"apiKeyEnv":       "OPENAI_API_KEY",
		"providers": map[string]any{
			"openai": map[string]any{"type": "openai", "enabled": true, "baseURL": "https://api.openai.com/v1", "apiKeyEnv": "OPENAI_API_KEY"},
		},
	})
	mustWriteJSON(t, filepath.Join(workspace, ".tastecode", "settings.json"), map[string]any{
		"model":     "gpt-4.1-mini",
		"apiKeyEnv": "PROJECT_SHOULD_NOT_WIN",
		"providers": map[string]any{
			"openai": map[string]any{"apiKeyEnv": "PROJECT_PROVIDER_SHOULD_NOT_WIN", "openAIAPI": "responses"},
		},
	})

	svc := NewSettingsService(SettingsServiceOptions{Workspace: workspace, ConfigHome: configHome})
	view, err := svc.LoadEffectiveSettings()
	if err != nil {
		t.Fatalf("LoadEffectiveSettings: %v", err)
	}
	if got := view.Settings.ActiveRuntime.DefaultProvider; got != "openai" {
		t.Fatalf("defaultProvider = %q", got)
	}
	if got := view.Settings.ActiveRuntime.Model; got != "gpt-4.1-mini" {
		t.Fatalf("model = %q", got)
	}
	if got := view.Settings.ActiveRuntime.APIKeyEnv; got != "OPENAI_API_KEY" {
		t.Fatalf("apiKeyEnv = %q, workspace credential reference must not override user", got)
	}
	if p := view.Provenance["model"]; p.Source != "workspace" || p.Overrides != "user" {
		t.Fatalf("model provenance = %+v", p)
	}
	if p := view.Provenance["apiKeyEnv"]; p.Source != "user" {
		t.Fatalf("apiKeyEnv provenance = %+v", p)
	}
}

func mustWriteJSON(t *testing.T, path string, value map[string]any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
}
```

Also add `"encoding/json"` to the test imports if it is not already present.

- [ ] **Step 2: Run the failing test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestSettingsServiceEffectiveSettingsUsesUserThenWorkspaceAllowlist -count=1
```

Expected: FAIL because `LoadEffectiveSettings` and `Provenance` support do not exist.

- [ ] **Step 3: Add effective view type fields**

Modify `go/internal/config/settings_service_types.go` by adding this type:

```go
type EffectiveSettingsView struct {
	WorkspaceSettingsView
	Effective  map[string]any                 `json:"effective"`
	Provenance map[string]SettingProvenance   `json:"provenance"`
	Messages   []SettingsMigrationMessage     `json:"messages,omitempty"`
}
```

- [ ] **Step 4: Implement allowlist merge and provenance**

Append to `go/internal/config/settings_service.go`:

```go
func (s *SettingsService) LoadEffectiveSettings() (*EffectiveSettingsView, error) {
	userDoc, err := s.LoadUserSettings()
	if err != nil {
		return nil, err
	}
	workspaceDoc, err := s.LoadWorkspaceOverrides()
	if err != nil {
		return nil, err
	}
	if userDoc.ParseError != "" {
		view := effectiveViewFromDocument(s.workspace, s.UserSettingsPath(), userDoc.Document)
		view.ParseError = userDoc.ParseError
		return view, nil
	}
	if workspaceDoc.ParseError != "" {
		view := effectiveViewFromDocument(s.workspace, s.WorkspaceSettingsPath(), userDoc.Document)
		view.ParseError = workspaceDoc.ParseError
		return view, nil
	}

	effective := cloneMap(userDoc.Document)
	provenance := map[string]SettingProvenance{}
	for key, value := range userDoc.Document {
		if isManagedEffectiveTopLevelField(key) {
			provenance[key] = SettingProvenance{Value: value, Source: "user", Path: userDoc.Path}
		}
	}
	applyWorkspaceManagedOverrides(effective, workspaceDoc.Document, provenance, userDoc.Path, workspaceDoc.Path)
	view := effectiveViewFromDocument(s.workspace, s.UserSettingsPath(), effective)
	view.Effective = effective
	view.Provenance = provenance
	return view, nil
}

func effectiveViewFromDocument(workspace, settingsPath string, doc map[string]any) *EffectiveSettingsView {
	base := workspaceSettingsViewFromDocument(workspace, settingsPath, doc)
	return &EffectiveSettingsView{WorkspaceSettingsView: *base, Effective: cloneMap(doc), Provenance: map[string]SettingProvenance{}}
}

func isManagedEffectiveTopLevelField(key string) bool {
	switch key {
	case "defaultProvider", "model", "baseURL", "baseUrl", "base_url", "conversationDisplay", "conversation_display", "chatDisplay", "chat_display", "openAIAPI", "openaiAPI", "openai_api", "api", "auth", "authMode", "auth_mode", "apiKeyEnv", "api_key_env", "oauthProvider", "oauth_provider", "oauthTokenEnv", "oauth_token_env", "oauthTokenPath", "oauth_token_path", "providers", "models":
		return true
	default:
		return false
	}
}

func isWorkspaceOverrideAllowed(path string) bool {
	switch path {
	case "defaultProvider", "model", "baseURL", "baseUrl", "base_url", "conversationDisplay", "conversation_display", "chatDisplay", "chat_display", "openAIAPI", "openaiAPI", "openai_api", "api", "auth", "authMode", "auth_mode":
		return true
	default:
		return strings.HasPrefix(path, "providers.") && isWorkspaceProviderOverrideAllowed(strings.TrimPrefix(path, "providers."))
	}
}

func isWorkspaceProviderOverrideAllowed(path string) bool {
	parts := strings.Split(path, ".")
	if len(parts) < 2 {
		return false
	}
	field := parts[1]
	switch field {
	case "baseURL", "baseUrl", "base_url", "openAIAPI", "openaiAPI", "openai_api", "api", "auth", "authMode", "auth_mode", "enabled", "type":
		return true
	default:
		return false
	}
}

func applyWorkspaceManagedOverrides(effective map[string]any, workspace map[string]any, provenance map[string]SettingProvenance, userPath, workspacePath string) {
	for key, value := range workspace {
		if key == "providers" {
			applyWorkspaceProviderOverrides(effective, value, provenance, userPath, workspacePath)
			continue
		}
		if !isWorkspaceOverrideAllowed(key) {
			continue
		}
		overrides := ""
		if _, ok := effective[key]; ok {
			overrides = "user"
		}
		effective[key] = value
		provenance[key] = SettingProvenance{Value: value, Source: "workspace", Path: workspacePath, Overrides: overrides}
	}
}

func applyWorkspaceProviderOverrides(effective map[string]any, raw any, provenance map[string]SettingProvenance, userPath, workspacePath string) {
	workspaceProviders, ok := raw.(map[string]any)
	if !ok {
		return
	}
	effectiveProviders, _ := effective["providers"].(map[string]any)
	if effectiveProviders == nil {
		effectiveProviders = map[string]any{}
		effective["providers"] = effectiveProviders
	}
	for providerID, rawProvider := range workspaceProviders {
		providerPatch, ok := rawProvider.(map[string]any)
		if !ok {
			continue
		}
		effectiveProvider, _ := effectiveProviders[providerID].(map[string]any)
		if effectiveProvider == nil {
			effectiveProvider = map[string]any{}
			effectiveProviders[providerID] = effectiveProvider
		}
		for field, value := range providerPatch {
			path := "providers." + providerID + "." + field
			if !isWorkspaceOverrideAllowed(path) {
				continue
			}
			overrides := ""
			if _, ok := effectiveProvider[field]; ok {
				overrides = "user"
			}
			effectiveProvider[field] = value
			provenance[path] = SettingProvenance{Value: value, Source: "workspace", Path: workspacePath, Overrides: overrides}
		}
	}
}
```

- [ ] **Step 5: Run the focused and package tests, then commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run 'TestSettingsService(PathsAndEmptyLoad|EffectiveSettingsUsesUserThenWorkspaceAllowlist)' -count=1
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -count=1
```

Expected: PASS.

Commit:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/config/settings_service.go go/internal/config/settings_service_types.go go/internal/config/settings_service_test.go && git commit -m "feat(config): load effective settings with provenance"
```

## Task 3: Validate scoped settings changes and reject managed secrets

**Files:**
- Create: `go/internal/config/settings_service_validation.go`
- Modify: `go/internal/config/settings_service.go`
- Test: `go/internal/config/settings_service_test.go`

- [ ] **Step 1: Add failing validation tests**

Append to `go/internal/config/settings_service_test.go`:

```go
func TestSettingsServiceValidateRejectsInlineSecretsAndWorkspaceCredentialRefs(t *testing.T) {
	svc := NewSettingsService(SettingsServiceOptions{Workspace: t.TempDir(), ConfigHome: filepath.Join(t.TempDir(), ".tastecode")})
	secretPatch := SettingsChange{Scope: SettingsScopeUser, Settings: WorkspaceSettingsBody{Providers: map[string]any{"openai": map[string]any{"apiKey": "secret"}}}}
	if _, err := svc.ValidateSettingsChange(secretPatch); err == nil {
		t.Fatalf("ValidateSettingsChange should reject inline provider apiKey")
	}
	workspaceCredentialRef := SettingsChange{Scope: SettingsScopeWorkspace, Settings: WorkspaceSettingsBody{ActiveRuntime: ActiveRuntimeSettingsView{APIKeyEnv: "OPENAI_API_KEY"}}}
	if _, err := svc.ValidateSettingsChange(workspaceCredentialRef); err == nil {
		t.Fatalf("ValidateSettingsChange should reject workspace apiKeyEnv override")
	}
	badEnv := SettingsChange{Scope: SettingsScopeUser, Settings: WorkspaceSettingsBody{ActiveRuntime: ActiveRuntimeSettingsView{APIKeyEnv: "bad-name"}}}
	if _, err := svc.ValidateSettingsChange(badEnv); err == nil {
		t.Fatalf("ValidateSettingsChange should reject invalid env var names")
	}
}
```

- [ ] **Step 2: Run the failing validation test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestSettingsServiceValidateRejectsInlineSecretsAndWorkspaceCredentialRefs -count=1
```

Expected: FAIL because `ValidateSettingsChange` does not exist.

- [ ] **Step 3: Implement validation**

Create `go/internal/config/settings_service_validation.go`:

```go
package config

import (
	"fmt"
	"regexp"
	"strings"
)

var settingsEnvNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (s *SettingsService) ValidateSettingsChange(change SettingsChange) ([]string, error) {
	var fields []WorkspaceSettingsFieldError
	var warnings []string
	scope := normalizeSettingsScope(change.Scope)
	active := change.Settings.ActiveRuntime
	for path, value := range activeRuntimeStringFields(active) {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		if scope == SettingsScopeWorkspace && isCredentialReferencePath(path) {
			fields = append(fields, WorkspaceSettingsFieldError{Field: path, Message: "workspace settings cannot override credential references"})
		}
		if isCredentialReferencePath(path) && !settingsEnvNamePattern.MatchString(trimmed) && !strings.HasSuffix(path, "oauthTokenPath") {
			fields = append(fields, WorkspaceSettingsFieldError{Field: path, Message: "credential reference must be a valid environment variable name"})
		}
	}
	collectManagedSecretErrors(&fields, change.Settings.Providers, "providers")
	if scope == SettingsScopeWorkspace {
		collectWorkspaceProviderCredentialRefErrors(&fields, change.Settings.Providers)
	}
	if len(fields) > 0 {
		return nil, &WorkspaceSettingsValidationError{Fields: fields}
	}
	return warnings, nil
}

func activeRuntimeStringFields(active ActiveRuntimeSettingsView) map[string]string {
	return map[string]string{
		"activeRuntime.defaultProvider": active.DefaultProvider,
		"activeRuntime.model":           active.Model,
		"activeRuntime.baseURL":         active.BaseURL,
		"activeRuntime.openAIAPI":       active.OpenAIAPI,
		"activeRuntime.conversationDisplay": active.ConversationDisplay,
		"activeRuntime.apiKeyEnv":       active.APIKeyEnv,
		"activeRuntime.auth":            active.Auth,
		"activeRuntime.oauthProvider":   active.OAuthProvider,
		"activeRuntime.oauthTokenEnv":   active.OAuthTokenEnv,
		"activeRuntime.oauthTokenPath":  active.OAuthTokenPath,
	}
}

func isCredentialReferencePath(path string) bool {
	return strings.HasSuffix(path, "apiKeyEnv") || strings.HasSuffix(path, "oauthTokenEnv")
}

func collectManagedSecretErrors(fields *[]WorkspaceSettingsFieldError, raw map[string]any, prefix string) {
	for key, value := range raw {
		path := prefix + "." + key
		if isSecretFieldName(key) {
			if s, ok := value.(string); ok && strings.TrimSpace(s) != "" {
				*fields = append(*fields, WorkspaceSettingsFieldError{Field: path, Message: "managed settings cannot write inline secrets"})
			}
			continue
		}
		if nested, ok := value.(map[string]any); ok {
			collectManagedSecretErrors(fields, nested, path)
		}
	}
}

func collectWorkspaceProviderCredentialRefErrors(fields *[]WorkspaceSettingsFieldError, providers map[string]any) {
	for id, raw := range providers {
		provider, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		for _, key := range []string{"apiKeyEnv", "api_key_env", "oauthTokenEnv", "oauth_token_env"} {
			if value, ok := provider[key].(string); ok && strings.TrimSpace(value) != "" {
				*fields = append(*fields, WorkspaceSettingsFieldError{Field: fmt.Sprintf("providers.%s.%s", id, key), Message: "workspace settings cannot override credential references"})
			}
		}
	}
}
```

- [ ] **Step 4: Run validation tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestSettingsServiceValidateRejectsInlineSecretsAndWorkspaceCredentialRefs -count=1
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -count=1
```

Expected: PASS.

Commit:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/config/settings_service_validation.go go/internal/config/settings_service.go go/internal/config/settings_service_test.go && git commit -m "feat(config): validate managed settings changes"
```

## Task 4: Implement canonical save and migration-on-save

**Files:**
- Create: `go/internal/config/settings_service_migration.go`
- Modify: `go/internal/config/settings_service.go`
- Test: `go/internal/config/settings_service_test.go`

- [ ] **Step 1: Add failing migration tests**

Append to `go/internal/config/settings_service_test.go`:

```go
func TestSettingsServiceSavePromotesLegacyWorkspaceManagedFields(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	workspacePath := filepath.Join(workspace, ".tastecode", "settings.json")
	mustWriteJSON(t, workspacePath, map[string]any{
		"defaultProvider": "openai",
		"model":           "gpt-4.1",
		"apiKeyEnv":       "LEGACY_PROJECT_KEY",
		"customWorkspace": true,
		"providers": map[string]any{
			"openai": map[string]any{"type": "openai", "enabled": true, "apiKey": "legacy-secret", "experimentalFlag": true},
		},
	})

	svc := NewSettingsService(SettingsServiceOptions{Workspace: workspace, ConfigHome: configHome})
	result, err := svc.SaveSettingsChange(SettingsChange{Scope: SettingsScopeUser, Settings: WorkspaceSettingsBody{ActiveRuntime: ActiveRuntimeSettingsView{DefaultProvider: "openai", Model: "gpt-4.1"}}})
	if err != nil {
		t.Fatalf("SaveSettingsChange: %v", err)
	}
	if len(result.Messages) == 0 {
		t.Fatalf("expected migration messages")
	}

	userDoc := readJSONMapForTest(t, filepath.Join(configHome, "settings.json"))
	if userDoc["defaultProvider"] != "openai" || userDoc["model"] != "gpt-4.1" {
		t.Fatalf("user settings not promoted: %+v", userDoc)
	}
	if _, ok := userDoc["apiKey"]; ok {
		t.Fatalf("inline apiKey must not be promoted: %+v", userDoc)
	}

	workspaceDoc := readJSONMapForTest(t, workspacePath)
	if workspaceDoc["customWorkspace"] != true {
		t.Fatalf("unknown workspace field not preserved: %+v", workspaceDoc)
	}
	if _, ok := workspaceDoc["apiKeyEnv"]; ok {
		t.Fatalf("legacy workspace apiKeyEnv should be removed from managed workspace view: %+v", workspaceDoc)
	}
	providers := workspaceDoc["providers"].(map[string]any)
	openai := providers["openai"].(map[string]any)
	if openai["apiKey"] != "legacy-secret" || openai["experimentalFlag"] != true {
		t.Fatalf("legacy provider unknown/secret fields should be preserved in original file: %+v", openai)
	}
}

func readJSONMapForTest(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("parse %s: %v\n%s", path, err, data)
	}
	return out
}
```

- [ ] **Step 2: Run the failing migration test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestSettingsServiceSavePromotesLegacyWorkspaceManagedFields -count=1
```

Expected: FAIL because `SaveSettingsChange` does not exist.

- [ ] **Step 3: Implement atomic write and migration helpers**

Create `go/internal/config/settings_service_migration.go`:

```go
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (s *SettingsService) SaveSettingsChange(change SettingsChange) (*SettingsSaveResult, error) {
	if _, err := s.ValidateSettingsChange(change); err != nil {
		return nil, err
	}
	userDoc, err := s.LoadUserSettings()
	if err != nil {
		return nil, err
	}
	workspaceDoc, err := s.LoadWorkspaceOverrides()
	if err != nil {
		return nil, err
	}
	if userDoc.ParseError != "" {
		return nil, fmt.Errorf("parse user settings: %s", userDoc.ParseError)
	}
	if workspaceDoc.ParseError != "" {
		return nil, fmt.Errorf("parse workspace settings: %s", workspaceDoc.ParseError)
	}

	messages := migrateWorkspaceManagedFields(userDoc.Document, workspaceDoc.Document, normalizeSettingsScope(change.Scope))
	applySettingsChange(userDoc.Document, workspaceDoc.Document, change)
	if err := writeSettingsDocumentAtomic(userDoc.Path, userDoc.Document); err != nil {
		return nil, err
	}
	if len(workspaceDoc.Document) > 0 {
		if err := writeSettingsDocumentAtomic(workspaceDoc.Path, workspaceDoc.Document); err != nil {
			return nil, err
		}
	}
	effective, err := s.LoadEffectiveSettings()
	if err != nil {
		return nil, err
	}
	effective.RestartRequired = true
	effective.Messages = append(effective.Messages, messages...)
	return &SettingsSaveResult{View: &effective.WorkspaceSettingsView, Effective: effective.Effective, Provenance: effective.Provenance, Messages: messages, Warnings: effective.Warnings}, nil
}

func migrateWorkspaceManagedFields(user, workspace map[string]any, scope SettingsScope) []SettingsMigrationMessage {
	var messages []SettingsMigrationMessage
	for _, key := range []string{"defaultProvider", "model", "baseURL", "openAIAPI", "conversationDisplay", "auth", "apiKeyEnv", "oauthProvider", "oauthTokenEnv", "oauthTokenPath"} {
		value, ok := workspace[key]
		if !ok {
			continue
		}
		if isSecretLikeManagedMigrationKey(key) {
			delete(workspace, key)
			messages = append(messages, SettingsMigrationMessage{Kind: "warning", Path: key, Message: "legacy credential reference was removed from workspace settings; configure it in user settings"})
			continue
		}
		if _, exists := user[key]; !exists {
			user[key] = value
			messages = append(messages, SettingsMigrationMessage{Kind: "promoted", Path: key, Message: "promoted legacy workspace setting to user settings"})
		}
		if scope != SettingsScopeWorkspace {
			delete(workspace, key)
		}
	}
	if providers, ok := workspace["providers"].(map[string]any); ok {
		scanProviderLegacySecrets(providers, &messages)
	}
	return messages
}

func isSecretLikeManagedMigrationKey(key string) bool {
	switch key {
	case "apiKey", "api_key", "token", "clientSecret", "client_secret", "oauthClientSecret", "oauth_client_secret", "apiKeyEnv", "api_key_env", "oauthTokenEnv", "oauth_token_env":
		return true
	default:
		return false
	}
}

func scanProviderLegacySecrets(providers map[string]any, messages *[]SettingsMigrationMessage) {
	for id, raw := range providers {
		provider, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		for key, value := range provider {
			if isSecretFieldName(key) {
				if s, ok := value.(string); ok && strings.TrimSpace(s) != "" {
					*messages = append(*messages, SettingsMigrationMessage{Kind: "warning", Path: "providers." + id + "." + key, Message: "legacy inline secret preserved in original file; replace it with an environment variable reference"})
				}
			}
		}
	}
}

func applySettingsChange(user, workspace map[string]any, change SettingsChange) {
	target := user
	if normalizeSettingsScope(change.Scope) == SettingsScopeWorkspace {
		target = workspace
	}
	active := change.Settings.ActiveRuntime
	setSettingsString(target, "defaultProvider", active.DefaultProvider)
	setSettingsString(target, "model", active.Model)
	setSettingsString(target, "baseURL", active.BaseURL)
	setSettingsString(target, "openAIAPI", active.OpenAIAPI)
	setSettingsString(target, "conversationDisplay", active.ConversationDisplay)
	if normalizeSettingsScope(change.Scope) == SettingsScopeUser {
		setSettingsString(target, "apiKeyEnv", active.APIKeyEnv)
		setSettingsString(target, "oauthProvider", active.OAuthProvider)
		setSettingsString(target, "oauthTokenEnv", active.OAuthTokenEnv)
		setSettingsString(target, "oauthTokenPath", active.OAuthTokenPath)
	}
	setSettingsString(target, "auth", active.Auth)
	if normalizeSettingsScope(change.Scope) == SettingsScopeUser {
		deepMerge(target, cloneMap(change.Settings.Providers))
		if len(change.Settings.Models) > 0 {
			models, _ := target["models"].(map[string]any)
			if models == nil {
				models = map[string]any{}
				target["models"] = models
			}
			deepMerge(models, cloneMap(change.Settings.Models))
		}
	}
}

func setSettingsString(target map[string]any, key, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	target[key] = value
}

func writeSettingsDocumentAtomic(path string, doc map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create settings dir: %w", err)
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return fmt.Errorf("write temporary settings: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace settings: %w", err)
	}
	return nil
}
```

- [ ] **Step 4: Fix provider merge target if test exposes wrong nesting**

If `providers` are written at the top level incorrectly, replace this line in `applySettingsChange`:

```go
deepMerge(target, cloneMap(change.Settings.Providers))
```

with:

```go
if len(change.Settings.Providers) > 0 {
	providers, _ := target["providers"].(map[string]any)
	if providers == nil {
		providers = map[string]any{}
		target["providers"] = providers
	}
	deepMerge(providers, cloneMap(change.Settings.Providers))
}
```

Run the focused test again after the replacement.

- [ ] **Step 5: Run tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestSettingsServiceSavePromotesLegacyWorkspaceManagedFields -count=1
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -count=1
```

Expected: PASS.

Commit:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/config/settings_service_migration.go go/internal/config/settings_service.go go/internal/config/settings_service_test.go && git commit -m "feat(config): save canonical settings with migration"
```

## Task 5: Add runtime loader alignment for managed fields

**Files:**
- Modify: `go/internal/config/types.go`
- Modify: `go/internal/config/config_test.go`

- [ ] **Step 1: Add failing config loader test**

Append to `go/internal/config/config_test.go`:

```go
func TestConfigLoaderManagedFieldsUseWorkspaceAllowlist(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	mustWriteJSONFile(t, filepath.Join(configHome, "settings.json"), map[string]any{
		"defaultProvider": "openai",
		"model":           "gpt-4.1",
		"apiKeyEnv":       "OPENAI_API_KEY",
		"providers": map[string]any{
			"openai": map[string]any{"type": "openai", "enabled": true, "baseURL": "https://api.openai.com/v1", "apiKeyEnv": "OPENAI_API_KEY"},
		},
	})
	mustWriteJSONFile(t, filepath.Join(workspace, ".tastecode", "settings.json"), map[string]any{
		"model":     "gpt-4.1-mini",
		"apiKeyEnv": "PROJECT_SHOULD_NOT_WIN",
		"providers": map[string]any{"openai": map[string]any{"apiKeyEnv": "PROJECT_PROVIDER_SHOULD_NOT_WIN"}},
	})

	cfg, err := NewConfigLoader(workspace, configHome).Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.FeatureConfig.Model == nil || *cfg.FeatureConfig.Model != "gpt-4.1-mini" {
		t.Fatalf("model = %v", cfg.FeatureConfig.Model)
	}
	if cfg.FeatureConfig.APIKeyEnv != "OPENAI_API_KEY" {
		t.Fatalf("APIKeyEnv = %q, workspace credential ref must not win", cfg.FeatureConfig.APIKeyEnv)
	}
	provider := cfg.FeatureConfig.Providers["openai"]
	if provider.APIKeyEnv != "OPENAI_API_KEY" {
		t.Fatalf("provider APIKeyEnv = %q", provider.APIKeyEnv)
	}
}
```

If `config_test.go` does not already have a JSON helper, add:

```go
func mustWriteJSONFile(t *testing.T, path string, value map[string]any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
}
```

- [ ] **Step 2: Run the failing loader test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestConfigLoaderManagedFieldsUseWorkspaceAllowlist -count=1
```

Expected: FAIL because current `ConfigLoader.Load` deep-merges workspace settings after user settings.

- [ ] **Step 3: Add service helper for runtime managed merge**

Append to `go/internal/config/settings_service.go`:

```go
func (s *SettingsService) LoadEffectiveManagedDocument() (map[string]any, error) {
	view, err := s.LoadEffectiveSettings()
	if err != nil {
		return nil, err
	}
	return cloneMap(view.Effective), nil
}
```

- [ ] **Step 4: Update `ConfigLoader.Load` after file discovery merge**

In `go/internal/config/types.go`, inside `func (l *ConfigLoader) Load() (*RuntimeConfig, error)`, find this existing block:

```go
if err := applyUserLLMSettings(merged, filepath.Join(l.ConfigHome, "settings.json")); err != nil {
	return nil, err
}
```

Replace it with:

```go
if err := applyUserLLMSettings(merged, filepath.Join(l.ConfigHome, "settings.json")); err != nil {
	return nil, err
}
managed, err := NewSettingsService(SettingsServiceOptions{Workspace: l.Cwd, ConfigHome: l.ConfigHome}).LoadEffectiveManagedDocument()
if err != nil {
	return nil, err
}
for _, key := range []string{"defaultProvider", "model", "baseURL", "baseUrl", "base_url", "openAIAPI", "openaiAPI", "openai_api", "api", "conversationDisplay", "conversation_display", "chatDisplay", "chat_display", "apiKeyEnv", "api_key_env", "auth", "authMode", "auth_mode", "oauthProvider", "oauth_provider", "oauthTokenEnv", "oauth_token_env", "oauthTokenPath", "oauth_token_path", "providers", "models"} {
	if value, ok := managed[key]; ok {
		merged[key] = value
	}
}
```

This keeps existing discovery for advanced settings while replacing managed user-facing fields with the service result.

- [ ] **Step 5: Run tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestConfigLoaderManagedFieldsUseWorkspaceAllowlist -count=1
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -count=1
```

Expected: PASS.

Commit:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/config/types.go go/internal/config/config_test.go go/internal/config/settings_service.go && git commit -m "feat(config): align runtime loader with settings service"
```

## Task 6: Route Web UI settings handler through the service

**Files:**
- Modify: `go/internal/webui/api_types.go`
- Modify: `go/internal/webui/settings_handlers.go`
- Modify: `go/internal/webui/server_test.go`

- [ ] **Step 1: Add failing Web UI handler test for canonical user save**

Append to `go/internal/webui/server_test.go` near existing settings tests:

```go
func TestSettingsHandlerSavesRuntimeSettingsToCanonicalUserSettings(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	s := newTestServer(t, workspace)
	s.cfg.ConfigHome = configHome

	body := `{"settings":{"activeRuntime":{"defaultProvider":"openai","model":"gpt-4.1","apiKeyEnv":"OPENAI_API_KEY"},"providers":{"openai":{"type":"openai","enabled":true,"baseURL":"https://api.openai.com/v1","apiKeyEnv":"OPENAI_API_KEY"}},"models":{"openai_gpt41":{"provider":"openai","model":"gpt-4.1","enabled":true}}}}`
	req := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.handleSettings(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	userData, err := os.ReadFile(filepath.Join(configHome, "settings.json"))
	if err != nil {
		t.Fatalf("read user settings: %v", err)
	}
	if !strings.Contains(string(userData), `"apiKeyEnv": "OPENAI_API_KEY"`) {
		t.Fatalf("user settings missing apiKeyEnv: %s", userData)
	}
	if _, err := os.Stat(filepath.Join(workspace, ".tastecode", "settings.json")); err == nil {
		t.Fatalf("runtime/provider settings should not be written to workspace by default")
	}
}
```

Adjust the server construction line to match existing helpers in `server_test.go`. Use the repository’s existing test server helper rather than creating a new helper.

- [ ] **Step 2: Run the failing Web UI test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run TestSettingsHandlerSavesRuntimeSettingsToCanonicalUserSettings -count=1
```

Expected: FAIL if current handler writes through old workspace patch behavior or helper signatures need adjustment.

- [ ] **Step 3: Add response fields**

Modify `go/internal/webui/api_types.go` `settingsResponse` by adding:

```go
	Provenance       map[string]config.SettingProvenance       `json:"provenance,omitempty"`
	MigrationMessages []config.SettingsMigrationMessage        `json:"migrationMessages,omitempty"`
```

- [ ] **Step 4: Replace LLM settings save path in handler**

In `go/internal/webui/settings_handlers.go`, inside `handleSettings`, replace the `if req.Settings != nil` branch body from `activeRuntimeUpdate := ...` through `writeJSON(w, http.StatusOK, s.settingsResponseFromWorkspaceView(view))` with:

```go
		if req.Settings != nil {
			activeRuntimeUpdate := activeRuntimeSettingsPresent(req.Settings.ActiveRuntime)
			scope := config.SettingsScopeUser
			if strings.EqualFold(settingsScope, "workspace") || strings.EqualFold(settingsScope, "project") {
				scope = config.SettingsScopeWorkspace
			}
			svc := config.NewSettingsService(config.SettingsServiceOptions{Workspace: strings.TrimSpace(s.cfg.CWD), ConfigHome: s.userSettingsDir()})
			result, err := svc.SaveSettingsChange(config.SettingsChange{Scope: scope, Settings: *req.Settings})
			if err != nil {
				if validation, ok := err.(*config.WorkspaceSettingsValidationError); ok {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": validation.Error(), "fields": validation.Fields})
					return
				}
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			view := result.View
			if activeRuntimeUpdate {
				s.applyActiveRuntimeSettings(view)
			}
			resp := s.settingsResponseFromWorkspaceView(view)
			resp.Provenance = result.Provenance
			resp.MigrationMessages = result.Messages
			resp.Warnings = append(resp.Warnings, result.Warnings...)
			writeJSON(w, http.StatusOK, resp)
			return
		}
```

- [ ] **Step 5: Update GET settings response to use effective service**

Find `func (s *Server) settingsResponse()` in `go/internal/webui/settings_handlers.go`. In the part that loads workspace settings view, call:

```go
svc := config.NewSettingsService(config.SettingsServiceOptions{Workspace: strings.TrimSpace(s.cfg.CWD), ConfigHome: s.userSettingsDir()})
effective, err := svc.LoadEffectiveSettings()
if err == nil {
	resp := s.settingsResponseFromWorkspaceView(&effective.WorkspaceSettingsView)
	resp.Provenance = effective.Provenance
	resp.MigrationMessages = effective.Messages
	return resp
}
```

Keep the existing fallback response code after that block so parse errors and old fields still render.

- [ ] **Step 6: Run Web UI tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestSettingsHandlerSavesRuntimeSettingsToCanonicalUserSettings|Test.*Settings' -count=1
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -count=1
```

Expected: PASS.

Commit:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui/api_types.go go/internal/webui/settings_handlers.go go/internal/webui/server_test.go && git commit -m "feat(webui): route settings through shared service"
```

## Task 7: Route provider/model profile handlers through canonical user settings

**Files:**
- Modify: `go/internal/webui/provider_handlers.go`
- Modify: `go/internal/webui/server_test.go`

- [ ] **Step 1: Add failing provider-model profile persistence test**

Append to `go/internal/webui/server_test.go`:

```go
func TestProviderModelProfileWritesCanonicalUserSettings(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	s := newTestServer(t, workspace)
	s.cfg.ConfigHome = configHome

	body := `{"provider":"openai","model":"gpt-4.1","contextWindow":1047576,"enabled":true}`
	req := httptest.NewRequest(http.MethodPut, "/api/providers/model-profiles/openai_gpt41", strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.handleProviderModelProfile(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	userData, err := os.ReadFile(filepath.Join(configHome, "settings.json"))
	if err != nil {
		t.Fatalf("read user settings: %v", err)
	}
	if !strings.Contains(string(userData), `"openai_gpt41"`) {
		t.Fatalf("model profile not written to user settings: %s", userData)
	}
}
```

Again, adjust `newTestServer` to the actual helper already present in `server_test.go`.

- [ ] **Step 2: Run the failing profile test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run TestProviderModelProfileWritesCanonicalUserSettings -count=1
```

Expected: FAIL if current helper still writes workspace settings when `ConfigHome` is absent or if test helper needs adjustment.

- [ ] **Step 3: Replace direct model profile write with settings service save**

In `go/internal/webui/provider_handlers.go`, inside `handleProviderModelProfilePut`, replace the direct `readSettingsMap` / `writeSettingsMap` model mutation block with:

```go
	profileMap := providerModelProfileSettingsMap(req)
	svc := config.NewSettingsService(config.SettingsServiceOptions{Workspace: strings.TrimSpace(s.cfg.CWD), ConfigHome: s.userSettingsDir()})
	_, err := svc.SaveSettingsChange(config.SettingsChange{Scope: config.SettingsScopeUser, Settings: config.WorkspaceSettingsBody{Models: map[string]any{id: profileMap}}})
	if err != nil {
		if validation, ok := err.(*config.WorkspaceSettingsValidationError); ok {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": validation.Error(), "fields": validation.Fields})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
```

Keep `writeJSON(w, http.StatusOK, req)` after the new block.

- [ ] **Step 4: Update delete to use canonical user settings**

In `handleProviderModelProfileDelete`, keep using `readSettingsMap`/`writeSettingsMap` but force the directory to `s.userSettingsDir()`:

```go
settings, err := readSettingsMap(s.userSettingsDir())
...
if err := writeSettingsMap(s.userSettingsDir(), settings); err != nil {
```

This is acceptable because delete is a simple direct mutation of canonical user settings and does not touch workspace overrides.

- [ ] **Step 5: Run tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestProviderModelProfileWritesCanonicalUserSettings|Test.*ProviderModel' -count=1
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -count=1
```

Expected: PASS.

Commit:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui/provider_handlers.go go/internal/webui/server_test.go && git commit -m "feat(webui): save model profiles to canonical settings"
```

## Task 8: Preserve legacy workspace settings view compatibility

**Files:**
- Modify: `go/internal/config/workspace_settings_test.go`
- Modify: `go/internal/config/workspace_settings.go`

- [ ] **Step 1: Add compatibility test for old workspace view**

Append to `go/internal/config/workspace_settings_test.go`:

```go
func TestWorkspaceSettingsViewStillReadsAdvancedLegacySettings(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	raw := `{"monitor":{"enabled":true,"token":"monitor-secret"},"tailscale":{"enabled":true,"authKey":"tskey-auth"},"teamAgent":{"laneCount":2,"isolateWorkspace":true,"privacy":"allow_cloud","timeoutSeconds":300}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	view, err := LoadWorkspaceSettingsView(workspace)
	if err != nil {
		t.Fatalf("LoadWorkspaceSettingsView: %v", err)
	}
	if !view.Settings.Monitor.Enabled || !view.Settings.Tailscale.Enabled {
		t.Fatalf("advanced settings not preserved in workspace view: %+v", view.Settings)
	}
	if !view.Secrets["monitor.token"].Configured || !view.Secrets["tailscale.authKey"].Configured {
		t.Fatalf("advanced secrets not reported: %+v", view.Secrets)
	}
}
```

- [ ] **Step 2: Run compatibility tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestWorkspaceSettingsViewStillReadsAdvancedLegacySettings -count=1
```

Expected: PASS. If it fails because previous service changes altered legacy parsing, restore `LoadWorkspaceSettingsView` behavior while keeping service code separate.

- [ ] **Step 3: Commit only if code changed**

If no code changed, do not commit. If compatibility required code edits, run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -count=1
cd /Users/dev/autobytaste/taste-code && git add go/internal/config/workspace_settings.go go/internal/config/workspace_settings_test.go && git commit -m "fix(config): preserve legacy workspace settings view"
```

Expected: PASS before commit.

## Task 9: Full verification and documentation notes

**Files:**
- Modify if needed: `docs/AutoByTaste/specs/2026-05-29-tastecode-settings-single-source-design.md`
- No code changes expected unless verification finds a bug.

- [ ] **Step 1: Run config and Web UI package tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config ./internal/webui -count=1
```

Expected: PASS.

- [ ] **Step 2: Run broader Go tests most likely affected by runtime config**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/api ./internal/runtime ./internal/commands -count=1
```

Expected: PASS.

- [ ] **Step 3: Run all Go tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./... -count=1
```

Expected: PASS. If unrelated packages fail because they require external tools or secrets, capture the failing package and exact error in the final implementation notes.

- [ ] **Step 4: Inspect git diff for accidental secret exposure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git diff -- go/internal/config go/internal/webui docs/AutoByTaste/specs/2026-05-29-tastecode-settings-single-source-design.md
```

Expected: no inline real secrets, no generated build artifacts, and no unrelated files.

- [ ] **Step 5: Final commit if verification produced cleanup changes**

If Step 1-4 required cleanup edits, commit them:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/config go/internal/webui docs/AutoByTaste/specs/2026-05-29-tastecode-settings-single-source-design.md && git commit -m "test: verify settings service integration"
```

If there are no cleanup edits, do not create an empty commit.

## Self-review results

- Spec coverage: The plan covers canonical user settings, explicit workspace allowlist, credential references only, migration-on-save, effective provenance, Web UI routing, provider/model profile routing, runtime loader alignment, compatibility preservation, and tests.
- Red-flag scan: The plan contains no incomplete markers, deferred-work markers, placeholder markers, or vague error-handling instructions.
- Type consistency: The plan consistently uses `SettingsService`, `SettingsServiceOptions`, `SettingsChange`, `SettingsScopeUser`, `SettingsScopeWorkspace`, `EffectiveSettingsView`, `SettingProvenance`, and `SettingsMigrationMessage`.
