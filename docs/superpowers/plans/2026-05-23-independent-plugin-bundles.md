# Independent Plugin Bundles Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement a contract-first plugin host so TasteCode can validate, install, manage, and run independent local directory plugin bundles without linking plugin implementation code into the Go runtime.

**Architecture:** Keep host responsibilities in `go/internal/plugin`, add focused manifest validation and diagnostics, and wire CLI management through `go/internal/cli` and `go/internal/tastecodeapp`. Plugins remain opaque directories with `plugin.json` and executables; runtime integration continues to expose only enabled manifest-declared tools and MCP server configs.

**Tech Stack:** Go standard library, existing TasteCode CLI/config/plugin packages, table-driven Go tests, local filesystem fixture bundles.

---

## File structure

- `go/internal/plugin/manifest_version.go`
  - New manifest-version and host-compatibility types.
  - Adds `ManifestVersion`, `TasteCodeCompatibility`, and helper methods.

- `go/internal/plugin/validation.go`
  - New static bundle validator.
  - Defines diagnostics (`ValidationDiagnostic`, `ValidationResult`, `DiagnosticSeverity`) and `ValidateBundle(dir string)`.
  - Performs non-executing checks for v1/v2 manifests, required fields, safe names, commands, MCP specs, secrets, and UI tool references.

- `go/internal/plugin/validation_test.go`
  - Unit tests for v1 compatibility, v2 required fields, path escape rejection, command existence, UI references, secret validation, and warning behavior.

- `go/internal/plugin/testdata/plugins/...`
  - Tiny fixture bundles used only by host tests.
  - Includes valid and invalid bundles plus simple shell tools.

- `go/internal/plugin/manager.go`
  - Modify existing manifest load/install paths to use `ValidateBundle` for static validation before load/install.
  - Keep existing runtime behavior stable while returning better validation errors.

- `go/internal/plugin/plugin.go`
  - Add manifest v2 fields to `PluginManifest` without breaking v1 unmarshal.
  - Add `PluginStateDisabled` if needed for explicit summaries while preserving existing `stopped` behavior.

- `go/internal/cli/args.go`
  - Add `PluginCommand` CLI action and parse `tastecode plugin ...`.

- `go/internal/cli/args_test.go`
  - Tests for parsing `plugin validate`, `install`, `list`, `enable`, `disable`, and `uninstall`.

- `go/internal/cli/help.go`
  - Add top-level and topic help for `tastecode plugin`.

- `go/internal/tastecodeapp/plugin_command.go`
  - New command runner for plugin CLI actions.
  - Creates configured `plugin.PluginManager`, runs requested action, and prints text or JSON output.

- `go/internal/tastecodeapp/plugin_command_test.go`
  - Tests for CLI command behavior using temp HOME/config roots and fixture bundles.

- `go/internal/tastecodeapp/main.go`
  - Add dispatch case for `*cli.PluginCommand`.

- `go/README.md`
  - Document the independent plugin bundle workflow and supported CLI commands.

---

### Task 1: Add manifest v2 model fields without changing behavior

**Files:**
- Modify: `go/internal/plugin/plugin.go`
- Create: `go/internal/plugin/manifest_version.go`
- Test: `go/internal/plugin/validation_test.go`

- [ ] **Step 1: Write failing tests for v1 default and v2 parsing**

Create `go/internal/plugin/validation_test.go` with:

```go
package plugin

import (
	"encoding/json"
	"testing"
)

func TestPluginManifestMissingManifestVersionIsV1(t *testing.T) {
	var manifest PluginManifest
	if err := json.Unmarshal([]byte(`{"name":"legacy","version":"1.0.0","description":"legacy plugin"}`), &manifest); err != nil {
		t.Fatal(err)
	}
	if got := manifest.EffectiveManifestVersion(); got != 1 {
		t.Fatalf("expected missing manifestVersion to behave as v1, got %d", got)
	}
}

func TestPluginManifestParsesV2Compatibility(t *testing.T) {
	var manifest PluginManifest
	input := `{"manifestVersion":2,"name":"demo","version":"1.0.0","description":"demo plugin","tastecode":{"minVersion":"2026.05.0"}}`
	if err := json.Unmarshal([]byte(input), &manifest); err != nil {
		t.Fatal(err)
	}
	if got := manifest.EffectiveManifestVersion(); got != 2 {
		t.Fatalf("expected manifestVersion 2, got %d", got)
	}
	if manifest.TasteCode.MinVersion != "2026.05.0" {
		t.Fatalf("expected minVersion to parse, got %q", manifest.TasteCode.MinVersion)
	}
}
```

- [ ] **Step 2: Run tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/plugin -run 'TestPluginManifest(MissingManifestVersionIsV1|ParsesV2Compatibility)' -count=1
```

Expected: FAIL because `EffectiveManifestVersion`, `ManifestVersion`, and `TasteCode` do not exist.

- [ ] **Step 3: Add manifest v2 fields**

Create `go/internal/plugin/manifest_version.go`:

```go
package plugin

const (
	ManifestVersionLegacy = 1
	ManifestVersionV2     = 2
)

type TasteCodeCompatibility struct {
	MinVersion string `json:"minVersion,omitempty"`
	MaxVersion string `json:"maxVersion,omitempty"`
}

func (m PluginManifest) EffectiveManifestVersion() int {
	if m.ManifestVersion == 0 {
		return ManifestVersionLegacy
	}
	return m.ManifestVersion
}
```

Modify `PluginManifest` in `go/internal/plugin/plugin.go` to include these fields near the top:

```go
type PluginManifest struct {
	ManifestVersion int                    `json:"manifestVersion,omitempty"`
	Name            string                 `json:"name"`
	DisplayName     string                 `json:"displayName,omitempty"`
	Version         string                 `json:"version"`
	Description     string                 `json:"description"`
	TasteCode       TasteCodeCompatibility `json:"tastecode,omitempty"`
	Permissions     []string               `json:"permissions"`
	DefaultEnabled  bool                   `json:"defaultEnabled"`
	Hooks           PluginHooks            `json:"hooks"`
	Lifecycle       PluginLifecycle        `json:"lifecycle"`
	Tools           []PluginToolManifest   `json:"tools"`
	UI              PluginUIManifest       `json:"ui"`
	McpServers      map[string]PluginMcpServerSpec `json:"mcpServers,omitempty"`
}
```

Keep the existing `PluginManifest.UnmarshalJSON` logic and alias pattern intact.

- [ ] **Step 4: Run tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/plugin -run 'TestPluginManifest(MissingManifestVersionIsV1|ParsesV2Compatibility)' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add /Users/dev/autobytaste/taste-code/go/internal/plugin/plugin.go go/internal/plugin/manifest_version.go go/internal/plugin/validation_test.go && git commit -m "feat(plugin): parse manifest v2 metadata"
```

---

### Task 2: Add static validation diagnostics and bundle fixtures

**Files:**
- Create: `go/internal/plugin/validation.go`
- Modify: `go/internal/plugin/validation_test.go`
- Create: `go/internal/plugin/testdata/plugins/valid-v2-direct-tool/plugin.json`
- Create: `go/internal/plugin/testdata/plugins/valid-v2-direct-tool/bin/demo-tool`
- Create: `go/internal/plugin/testdata/plugins/legacy-v1-plugin/plugin.json`
- Create: `go/internal/plugin/testdata/plugins/invalid-missing-command/plugin.json`
- Create: `go/internal/plugin/testdata/plugins/invalid-path-escape/plugin.json`
- Create: `go/internal/plugin/testdata/plugins/invalid-secret-value/plugin.json`
- Create: `go/internal/plugin/testdata/plugins/invalid-ui-tool-reference/plugin.json`

- [ ] **Step 1: Add failing validator tests**

Append to `go/internal/plugin/validation_test.go`:

```go
func TestValidateBundleAcceptsValidV2DirectTool(t *testing.T) {
	result := ValidateBundle("testdata/plugins/valid-v2-direct-tool")
	if result.HasErrors() {
		t.Fatalf("expected no errors, got %#v", result.Diagnostics)
	}
	if result.Manifest.Name != "valid-v2-direct-tool" {
		t.Fatalf("expected manifest to be populated, got %#v", result.Manifest)
	}
}

func TestValidateBundleWarnsForLegacyV1Manifest(t *testing.T) {
	result := ValidateBundle("testdata/plugins/legacy-v1-plugin")
	if result.HasErrors() {
		t.Fatalf("expected legacy v1 to load with warning, got %#v", result.Diagnostics)
	}
	if !result.HasWarningCode("manifest_legacy_v1") {
		t.Fatalf("expected manifest_legacy_v1 warning, got %#v", result.Diagnostics)
	}
}

func TestValidateBundleRejectsMissingCommand(t *testing.T) {
	result := ValidateBundle("testdata/plugins/invalid-missing-command")
	if !result.HasErrorCode("command_missing") {
		t.Fatalf("expected command_missing error, got %#v", result.Diagnostics)
	}
}

func TestValidateBundleRejectsPathEscape(t *testing.T) {
	result := ValidateBundle("testdata/plugins/invalid-path-escape")
	if !result.HasErrorCode("command_path_escape") {
		t.Fatalf("expected command_path_escape error, got %#v", result.Diagnostics)
	}
}

func TestValidateBundleRejectsSecretValues(t *testing.T) {
	result := ValidateBundle("testdata/plugins/invalid-secret-value")
	if !result.HasErrorCode("secret_value_forbidden") {
		t.Fatalf("expected secret_value_forbidden error, got %#v", result.Diagnostics)
	}
}

func TestValidateBundleRejectsUnknownUIToolReference(t *testing.T) {
	result := ValidateBundle("testdata/plugins/invalid-ui-tool-reference")
	if !result.HasErrorCode("ui_tool_unknown") {
		t.Fatalf("expected ui_tool_unknown error, got %#v", result.Diagnostics)
	}
}
```

- [ ] **Step 2: Create fixture bundles**

Create `go/internal/plugin/testdata/plugins/valid-v2-direct-tool/plugin.json`:

```json
{
  "manifestVersion": 2,
  "name": "valid-v2-direct-tool",
  "displayName": "Valid V2 Direct Tool",
  "version": "1.0.0",
  "description": "Valid fixture plugin with a direct tool.",
  "permissions": ["read"],
  "defaultEnabled": false,
  "tools": [
    {
      "name": "valid_fixture_tool",
      "description": "Echo fixture input.",
      "inputSchema": {"type":"object","additionalProperties":true},
      "command": "./bin/demo-tool",
      "requiredPermission": "read-only"
    }
  ],
  "ui": {
    "rightSidebarTabs": [
      {
        "id": "valid-fixture",
        "title": "Valid Fixture",
        "tool": "valid_fixture_tool"
      }
    ]
  }
}
```

Create executable `go/internal/plugin/testdata/plugins/valid-v2-direct-tool/bin/demo-tool`:

```sh
#!/bin/sh
cat
```

Run:

```bash
chmod +x /Users/dev/autobytaste/taste-code/go/internal/plugin/testdata/plugins/valid-v2-direct-tool/bin/demo-tool
```

Create `go/internal/plugin/testdata/plugins/legacy-v1-plugin/plugin.json`:

```json
{
  "name": "legacy-v1-plugin",
  "version": "1.0.0",
  "description": "Legacy fixture plugin.",
  "permissions": ["read"],
  "tools": []
}
```

Create `go/internal/plugin/testdata/plugins/invalid-missing-command/plugin.json`:

```json
{
  "manifestVersion": 2,
  "name": "invalid-missing-command",
  "version": "1.0.0",
  "description": "Invalid fixture with missing command.",
  "tools": [
    {
      "name": "missing_command_tool",
      "description": "Missing command.",
      "command": "./bin/missing",
      "requiredPermission": "read-only"
    }
  ]
}
```

Create `go/internal/plugin/testdata/plugins/invalid-path-escape/plugin.json`:

```json
{
  "manifestVersion": 2,
  "name": "invalid-path-escape",
  "version": "1.0.0",
  "description": "Invalid fixture with escaping command path.",
  "tools": [
    {
      "name": "escape_tool",
      "description": "Escapes bundle root.",
      "command": "../outside-tool",
      "requiredPermission": "read-only"
    }
  ]
}
```

Create `go/internal/plugin/testdata/plugins/invalid-secret-value/plugin.json`:

```json
{
  "manifestVersion": 2,
  "name": "invalid-secret-value",
  "version": "1.0.0",
  "description": "Invalid fixture with secret value.",
  "mcpServers": {
    "demo": {
      "transport": "stdio",
      "command": "npx",
      "env": {
        "DEMO_TOKEN": {
          "secret": true,
          "required": true,
          "scope": "user",
          "value": "must-not-be-here"
        }
      },
      "smokeTests": [{"name":"status","tool":"demo_status","expect":{"success":true}}]
    }
  }
}
```

Create `go/internal/plugin/testdata/plugins/invalid-ui-tool-reference/plugin.json`:

```json
{
  "manifestVersion": 2,
  "name": "invalid-ui-tool-reference",
  "version": "1.0.0",
  "description": "Invalid fixture with unknown UI tool.",
  "tools": [],
  "ui": {
    "rightSidebarTabs": [
      {"id":"bad","title":"Bad","tool":"missing_tool"}
    ]
  }
}
```

- [ ] **Step 3: Run tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/plugin -run 'TestValidateBundle' -count=1
```

Expected: FAIL because `ValidateBundle` and diagnostic helpers do not exist.

- [ ] **Step 4: Implement validation diagnostics**

Create `go/internal/plugin/validation.go`:

```go
package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type DiagnosticSeverity string

const (
	DiagnosticError   DiagnosticSeverity = "error"
	DiagnosticWarning DiagnosticSeverity = "warning"
	DiagnosticInfo    DiagnosticSeverity = "info"
)

type ValidationDiagnostic struct {
	Severity DiagnosticSeverity `json:"severity"`
	Code     string             `json:"code"`
	Message  string             `json:"message"`
	Path     string             `json:"path,omitempty"`
}

type ValidationResult struct {
	BundleRoot  string                 `json:"bundleRoot"`
	Manifest    PluginManifest         `json:"manifest"`
	Diagnostics []ValidationDiagnostic `json:"diagnostics"`
}

func (r ValidationResult) HasErrors() bool {
	for _, diagnostic := range r.Diagnostics {
		if diagnostic.Severity == DiagnosticError {
			return true
		}
	}
	return false
}

func (r ValidationResult) HasErrorCode(code string) bool {
	for _, diagnostic := range r.Diagnostics {
		if diagnostic.Severity == DiagnosticError && diagnostic.Code == code {
			return true
		}
	}
	return false
}

func (r ValidationResult) HasWarningCode(code string) bool {
	for _, diagnostic := range r.Diagnostics {
		if diagnostic.Severity == DiagnosticWarning && diagnostic.Code == code {
			return true
		}
	}
	return false
}

func ValidateBundle(dir string) ValidationResult {
	root, err := filepath.Abs(strings.TrimSpace(dir))
	if err != nil {
		return ValidationResult{BundleRoot: dir, Diagnostics: []ValidationDiagnostic{{Severity: DiagnosticError, Code: "bundle_path_invalid", Message: err.Error()}}}
	}
	result := ValidationResult{BundleRoot: root}
	info, err := os.Stat(root)
	if err != nil {
		result.add(DiagnosticError, "bundle_not_found", fmt.Sprintf("plugin bundle %s was not found", root), root)
		return result
	}
	if !info.IsDir() {
		result.add(DiagnosticError, "bundle_not_directory", fmt.Sprintf("plugin bundle %s is not a directory", root), root)
		return result
	}
	manifestPath := findManifestPath(root)
	if manifestPath == "" {
		result.add(DiagnosticError, "manifest_missing", "plugin.json was not found", root)
		return result
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		result.add(DiagnosticError, "manifest_read_failed", err.Error(), manifestPath)
		return result
	}
	var manifest PluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		result.add(DiagnosticError, "manifest_invalid_json", err.Error(), manifestPath)
		return result
	}
	result.Manifest = manifest
	validateManifestFields(&result, root, manifest)
	return result
}

func (r *ValidationResult) add(severity DiagnosticSeverity, code, message, path string) {
	r.Diagnostics = append(r.Diagnostics, ValidationDiagnostic{Severity: severity, Code: code, Message: message, Path: path})
}

var safePluginNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func validateManifestFields(result *ValidationResult, root string, manifest PluginManifest) {
	version := manifest.EffectiveManifestVersion()
	if version == ManifestVersionLegacy {
		result.add(DiagnosticWarning, "manifest_legacy_v1", "manifestVersion is missing; treating plugin manifest as v1", filepath.Join(root, "plugin.json"))
	} else if version != ManifestVersionV2 {
		result.add(DiagnosticError, "manifest_version_unsupported", fmt.Sprintf("manifestVersion %d is not supported", version), filepath.Join(root, "plugin.json"))
	}
	if strings.TrimSpace(manifest.Name) == "" {
		result.add(DiagnosticError, "manifest_name_required", "name is required", filepath.Join(root, "plugin.json"))
	} else if !safePluginNamePattern.MatchString(manifest.Name) || strings.Contains(manifest.Name, "..") {
		result.add(DiagnosticError, "manifest_name_invalid", "name must contain only letters, numbers, dots, underscores, and hyphens", filepath.Join(root, "plugin.json"))
	}
	if version == ManifestVersionV2 {
		if strings.TrimSpace(manifest.Version) == "" {
			result.add(DiagnosticError, "manifest_version_required", "version is required for manifest v2", filepath.Join(root, "plugin.json"))
		}
		if strings.TrimSpace(manifest.Description) == "" {
			result.add(DiagnosticError, "manifest_description_required", "description is required for manifest v2", filepath.Join(root, "plugin.json"))
		}
	}
	validateToolDeclarations(result, root, manifest.Tools)
	validateMCPDeclarations(result, root, manifest.McpServers)
	validateUIReferences(result, manifest)
}

func validateToolDeclarations(result *ValidationResult, root string, tools []PluginToolManifest) {
	seen := map[string]struct{}{}
	for _, tool := range tools {
		name := strings.TrimSpace(tool.Name)
		if name == "" {
			result.add(DiagnosticError, "tool_name_required", "tool name is required", filepath.Join(root, "plugin.json"))
		} else if _, ok := seen[name]; ok {
			result.add(DiagnosticError, "tool_name_duplicate", fmt.Sprintf("tool %s is duplicated", name), filepath.Join(root, "plugin.json"))
		}
		seen[name] = struct{}{}
		if err := validateCommandPath(root, tool.Command, false); err != nil {
			result.add(DiagnosticError, diagnosticCodeForCommandError(err), err.Error(), tool.Command)
		}
		if tool.RequiredPermission != "" {
			switch tool.RequiredPermission {
			case ReadOnly, WorkspaceWrite, DangerFullAccess:
			default:
				result.add(DiagnosticError, "tool_permission_invalid", fmt.Sprintf("tool %s requiredPermission %q is invalid", name, tool.RequiredPermission), filepath.Join(root, "plugin.json"))
			}
		}
	}
}

func validateMCPDeclarations(result *ValidationResult, root string, servers map[string]PluginMcpServerSpec) {
	for name, server := range servers {
		transport := strings.ToLower(strings.TrimSpace(server.Transport))
		if transport == "" || transport == "stdio" {
			if err := validateCommandPath(root, server.Command, true); err != nil {
				result.add(DiagnosticError, diagnosticCodeForCommandError(err), err.Error(), server.Command)
			}
		}
		if err := validatePluginMcpSecretsForDiagnostics(name, "env", server.Env); err != nil {
			result.add(DiagnosticError, "secret_value_forbidden", err.Error(), filepath.Join(root, "plugin.json"))
		}
		if err := validatePluginMcpSecretsForDiagnostics(name, "headers", server.Headers); err != nil {
			result.add(DiagnosticError, "secret_value_forbidden", err.Error(), filepath.Join(root, "plugin.json"))
		}
		if err := ValidatePluginMcpServers(result.Manifest.Name, map[string]PluginMcpServerSpec{name: server}); err != nil {
			code := "mcp_server_invalid"
			if strings.Contains(err.Error(), "secret entries must not include values") {
				code = "secret_value_forbidden"
			}
			result.add(DiagnosticError, code, err.Error(), filepath.Join(root, "plugin.json"))
		}
	}
}

func validatePluginMcpSecretsForDiagnostics(serverName, location string, values map[string]PluginMcpSecretSpec) error {
	for key, spec := range values {
		if spec.Secret && strings.TrimSpace(spec.Value) != "" {
			return fmt.Errorf("mcp server %s %s %s is secret and must not include a value", serverName, location, key)
		}
	}
	return nil
}

func validateUIReferences(result *ValidationResult, manifest PluginManifest) {
	toolNames := map[string]struct{}{}
	for _, tool := range manifest.Tools {
		if strings.TrimSpace(tool.Name) != "" {
			toolNames[tool.Name] = struct{}{}
		}
	}
	for _, tab := range manifest.UI.RightSidebarTabs {
		if tab.Tool != "" {
			if _, ok := toolNames[tab.Tool]; !ok {
				result.add(DiagnosticError, "ui_tool_unknown", fmt.Sprintf("ui tab %s references unknown tool %s", tab.ID, tab.Tool), "plugin.json")
			}
		}
		for _, action := range tab.Actions {
			if action.Tool != "" {
				if _, ok := toolNames[action.Tool]; !ok {
					result.add(DiagnosticError, "ui_tool_unknown", fmt.Sprintf("ui action %s references unknown tool %s", action.ID, action.Tool), "plugin.json")
				}
			}
		}
	}
}

type commandPathError struct {
	code string
	msg  string
}

func (e commandPathError) Error() string { return e.msg }

func diagnosticCodeForCommandError(err error) string {
	if typed, ok := err.(commandPathError); ok {
		return typed.code
	}
	return "command_invalid"
}

func validateCommandPath(root, command string, allowLiteral bool) error {
	command = strings.TrimSpace(command)
	if command == "" {
		return commandPathError{code: "command_required", msg: "command is required"}
	}
	if isLiteralPluginCommand(command) {
		if allowLiteral {
			return nil
		}
		return commandPathError{code: "command_literal_forbidden", msg: fmt.Sprintf("command %q must be a relative bundle path", command)}
	}
	if filepath.IsAbs(command) {
		return commandPathError{code: "command_path_escape", msg: fmt.Sprintf("command %q must not be absolute", command)}
	}
	cleaned := filepath.Clean(command)
	candidate := filepath.Join(root, cleaned)
	if !pathWithin(root, candidate) {
		return commandPathError{code: "command_path_escape", msg: fmt.Sprintf("command %q escapes plugin bundle root", command)}
	}
	info, err := os.Stat(candidate)
	if err != nil {
		if os.IsNotExist(err) {
			return commandPathError{code: "command_missing", msg: fmt.Sprintf("command path %q does not exist", command)}
		}
		return commandPathError{code: "command_stat_failed", msg: err.Error()}
	}
	if info.IsDir() {
		return commandPathError{code: "command_not_file", msg: fmt.Sprintf("command path %q is a directory", command)}
	}
	return nil
}
```

- [ ] **Step 5: Run validation tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/plugin -run 'TestValidateBundle|TestPluginManifest' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/plugin/validation.go go/internal/plugin/validation_test.go go/internal/plugin/testdata/plugins && git commit -m "feat(plugin): validate local bundle manifests"
```

---

### Task 3: Route plugin loading and installation through static validation

**Files:**
- Modify: `go/internal/plugin/manager.go`
- Modify: `go/internal/plugin/validation_test.go`
- Test: `go/internal/plugin/plugin_test.go`

- [ ] **Step 1: Add failing tests for install rejection and valid install**

Append to `go/internal/plugin/validation_test.go`:

```go
func TestPluginManagerInstallFromPathRejectsInvalidBundle(t *testing.T) {
	installRoot := filepath.Join(t.TempDir(), "installed")
	pm := NewPluginManagerWithConfig(&ManagerConfig{InstallRoot: installRoot})
	_, err := pm.InstallFromPath("testdata/plugins/invalid-missing-command")
	if err == nil {
		t.Fatal("expected invalid bundle install to fail")
	}
	if !strings.Contains(err.Error(), "command_missing") {
		t.Fatalf("expected validation code in error, got %v", err)
	}
}

func TestPluginManagerInstallFromPathAcceptsValidV2Bundle(t *testing.T) {
	installRoot := filepath.Join(t.TempDir(), "installed")
	pm := NewPluginManagerWithConfig(&ManagerConfig{InstallRoot: installRoot})
	installed, err := pm.InstallFromPath("testdata/plugins/valid-v2-direct-tool")
	if err != nil {
		t.Fatalf("expected valid install: %v", err)
	}
	if installed.Metadata.ID != "valid-v2-direct-tool@external" {
		t.Fatalf("unexpected plugin id %q", installed.Metadata.ID)
	}
	if _, err := os.Stat(filepath.Join(installRoot, "valid-v2-direct-tool", "plugin.json")); err != nil {
		t.Fatalf("expected copied plugin.json: %v", err)
	}
}
```

Add these imports to `go/internal/plugin/validation_test.go` if not already present:

```go
import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)
```

- [ ] **Step 2: Run tests and verify the invalid install does not yet fail with diagnostics**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/plugin -run 'TestPluginManagerInstallFromPath' -count=1
```

Expected: FAIL or wrong error content because `InstallFromPath` does not use `ValidateBundle` diagnostics yet.

- [ ] **Step 3: Add validation error formatting and use it from manifest reads/installs**

Modify `go/internal/plugin/validation.go` to add:

```go
func (r ValidationResult) Error() error {
	if !r.HasErrors() {
		return nil
	}
	var parts []string
	for _, diagnostic := range r.Diagnostics {
		if diagnostic.Severity == DiagnosticError {
			parts = append(parts, fmt.Sprintf("%s: %s", diagnostic.Code, diagnostic.Message))
		}
	}
	return fmt.Errorf("plugin bundle validation failed for %s: %s", r.BundleRoot, strings.Join(parts, "; "))
}
```

Modify `readPluginManifest` in `go/internal/plugin/manager.go` to replace direct read/validate with:

```go
func readPluginManifest(dir string) (PluginManifest, error) {
	result := ValidateBundle(dir)
	if err := result.Error(); err != nil {
		return PluginManifest{}, err
	}
	return result.Manifest, nil
}
```

Leave `validatePluginManifest` in place for now if existing tests use it, but new load paths should go through `ValidateBundle`.

- [ ] **Step 4: Run targeted plugin tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/plugin -run 'TestPluginManagerInstallFromPath|TestValidateBundle|TestPluginManifest' -count=1
```

Expected: PASS.

- [ ] **Step 5: Run all plugin package tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/plugin -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add /Users/dev/autobytaste/taste-code/go/internal/plugin/manager.go go/internal/plugin/validation.go go/internal/plugin/validation_test.go && git commit -m "feat(plugin): enforce bundle validation on install"
```

---

### Task 4: Add CLI parsing and help for `tastecode plugin`

**Files:**
- Modify: `go/internal/cli/args.go`
- Modify: `go/internal/cli/args_test.go`
- Modify: `go/internal/cli/help.go`

- [ ] **Step 1: Add failing parser tests**

Append to `go/internal/cli/args_test.go`:

```go
func TestParseArgsPluginValidate(t *testing.T) {
	action, err := ParseArgs([]string{"plugin", "validate", "./dist/demo"})
	if err != nil {
		t.Fatal(err)
	}
	pluginAction, ok := action.(*PluginCommand)
	if !ok {
		t.Fatalf("expected *PluginCommand, got %T", action)
	}
	if pluginAction.Command != "validate" || len(pluginAction.Args) != 1 || pluginAction.Args[0] != "./dist/demo" {
		t.Fatalf("unexpected plugin action: %#v", pluginAction)
	}
}

func TestParseArgsPluginJSONList(t *testing.T) {
	action, err := ParseArgs([]string{"--output-format", "json", "plugin", "list"})
	if err != nil {
		t.Fatal(err)
	}
	pluginAction, ok := action.(*PluginCommand)
	if !ok {
		t.Fatalf("expected *PluginCommand, got %T", action)
	}
	if pluginAction.OutputFormat != OutputJSON {
		t.Fatalf("expected JSON output, got %v", pluginAction.OutputFormat)
	}
	if pluginAction.Command != "list" {
		t.Fatalf("expected list command, got %q", pluginAction.Command)
	}
}

func TestParseArgsPluginRequiresCommand(t *testing.T) {
	_, err := ParseArgs([]string{"plugin"})
	if err == nil || !strings.Contains(err.Error(), "plugin command is required") {
		t.Fatalf("expected helpful plugin command error, got %v", err)
	}
}
```

Ensure `strings` is imported in `go/internal/cli/args_test.go`.

- [ ] **Step 2: Run parser tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/cli -run 'TestParseArgsPlugin' -count=1
```

Expected: FAIL because `PluginCommand` and parsing do not exist.

- [ ] **Step 3: Add `PluginCommand` type**

Modify `go/internal/cli/args.go` near other command structs:

```go
// PluginCommand manages local plugin bundles.
type PluginCommand struct {
	Command      string
	Args         []string
	OutputFormat OutputFormat
}

// PluginCommand.isCliAction implements the is cli action operation for the PluginCommand receiver.
func (*PluginCommand) isCliAction() {}
```

- [ ] **Step 4: Add parse branch**

In `ParseArgs`, in the section that switches on local subcommands after global flags are parsed, add a branch equivalent to:

```go
case "plugin", "plugins":
	if len(rest) < 2 || rest[1] == "--help" || rest[1] == "help" {
		if len(rest) < 2 {
			return nil, fmt.Errorf("plugin command is required: list, validate, install, enable, disable, or uninstall")
		}
		return &HelpTopic{Topic: "plugin"}, nil
	}
	return &PluginCommand{Command: rest[1], Args: append([]string(nil), rest[2:]...), OutputFormat: outputFormat}, nil
```

Use the exact local dispatch structure already present in `args.go`; do not duplicate unrelated parsing logic.

- [ ] **Step 5: Add help text**

Modify `go/internal/cli/help.go`:

Add to `RenderHelp()` usage area:

```go
b.WriteString("  tastecode plugin [list|validate <dir>|install <dir>|enable <id>|disable <id>|uninstall <id>]\n")
b.WriteString("      Validate, install, and manage local plugin directory bundles\n")
```

Add `RenderHelpTopic` case:

```go
case "plugin", "plugins":
	return `Plugin Bundles
  Usage            tastecode plugin list
                   tastecode plugin validate <dir>
                   tastecode plugin install <dir>
                   tastecode plugin enable <id>
                   tastecode plugin disable <id>
                   tastecode plugin uninstall <id>
  Purpose          validate, install, and manage local directory plugin bundles
  Contract         plugin.json plus executable files declared by the manifest
  Validation       static only; install does not execute plugin code
  Related          /plugin · docs/AutoByTaste/specs/2026-05-23-independent-plugin-bundles-design.md`
```

- [ ] **Step 6: Run CLI tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/cli -run 'TestParseArgsPlugin|TestRenderHelp' -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add /Users/dev/autobytaste/taste-code/go/internal/cli/args.go /Users/dev/autobytaste/taste-code/go/internal/cli/args_test.go /Users/dev/autobytaste/taste-code/go/internal/cli/help.go && git commit -m "feat(cli): parse plugin bundle commands"
```

---

### Task 5: Implement plugin CLI command runner

**Files:**
- Create: `go/internal/tastecodeapp/plugin_command.go`
- Create: `go/internal/tastecodeapp/plugin_command_test.go`
- Modify: `go/internal/tastecodeapp/main.go`

- [ ] **Step 1: Add failing command runner tests**

Create `go/internal/tastecodeapp/plugin_command_test.go`:

```go
package tastecodeapp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/cli"
)

func TestRunPluginCommandValidateJSON(t *testing.T) {
	var stdout bytes.Buffer
	err := runPluginCommandWithIO(cli.PluginCommand{Command: "validate", Args: []string{"../plugin/testdata/plugins/valid-v2-direct-tool"}, OutputFormat: cli.OutputJSON}, &stdout, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("expected JSON output: %v\n%s", err, stdout.String())
	}
	if payload["ok"] != true {
		t.Fatalf("expected ok true, got %#v", payload)
	}
}

func TestRunPluginCommandValidateInvalidReturnsError(t *testing.T) {
	var stdout bytes.Buffer
	err := runPluginCommandWithIO(cli.PluginCommand{Command: "validate", Args: []string{"../plugin/testdata/plugins/invalid-missing-command"}, OutputFormat: cli.OutputText}, &stdout, &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(stdout.String(), "command_missing") {
		t.Fatalf("expected command_missing diagnostic, got %s", stdout.String())
	}
}

func TestRunPluginCommandInstallAndList(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	workspace := t.TempDir()
	if err := os.Chdir(workspace); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	fixture, err := filepath.Abs(filepath.Join(origWd, "../plugin/testdata/plugins/valid-v2-direct-tool"))
	if err != nil {
		t.Fatal(err)
	}
	var installOut bytes.Buffer
	if err := runPluginCommandWithIO(cli.PluginCommand{Command: "install", Args: []string{fixture}, OutputFormat: cli.OutputJSON}, &installOut, &bytes.Buffer{}); err != nil {
		t.Fatalf("install failed: %v\n%s", err, installOut.String())
	}
	if !strings.Contains(installOut.String(), "valid-v2-direct-tool@external") {
		t.Fatalf("expected installed plugin id, got %s", installOut.String())
	}

	var listOut bytes.Buffer
	if err := runPluginCommandWithIO(cli.PluginCommand{Command: "list", OutputFormat: cli.OutputJSON}, &listOut, &bytes.Buffer{}); err != nil {
		t.Fatalf("list failed: %v\n%s", err, listOut.String())
	}
	if !strings.Contains(listOut.String(), "valid-v2-direct-tool@external") {
		t.Fatalf("expected listed plugin id, got %s", listOut.String())
	}
}
```

- [ ] **Step 2: Run tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/tastecodeapp -run 'TestRunPluginCommand' -count=1
```

Expected: FAIL because `runPluginCommandWithIO` does not exist.

- [ ] **Step 3: Implement command runner**

Create `go/internal/tastecodeapp/plugin_command.go`:

```go
package tastecodeapp

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	"github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

func runPluginCommand(action *cli.PluginCommand) error {
	return runPluginCommandWithIO(*action, os.Stdout, os.Stderr)
}

func runPluginCommandWithIO(action cli.PluginCommand, stdout io.Writer, stderr io.Writer) error {
	manager := plugin.NewPluginManagerWithConfig(defaultPluginManagerConfig())
	discovered, failures := manager.DiscoverConfigured()
	for _, discoveredPlugin := range discovered {
		_ = manager.Register(discoveredPlugin)
	}
	for _, failure := range failures {
		fmt.Fprintf(stderr, "plugin load warning: %v\n", failure.Err)
	}

	switch action.Command {
	case "list":
		return writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": true, "plugins": manager.Summaries()})
	case "validate":
		if len(action.Args) != 1 {
			return fmt.Errorf("usage: tastecode plugin validate <dir>")
		}
		result := plugin.ValidateBundle(action.Args[0])
		_ = writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": !result.HasErrors(), "result": result})
		return result.Error()
	case "install":
		if len(action.Args) != 1 {
			return fmt.Errorf("usage: tastecode plugin install <dir>")
		}
		installed, err := manager.InstallFromPath(action.Args[0])
		if err != nil {
			_ = writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": false, "error": err.Error()})
			return err
		}
		return writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": true, "plugin": installed.Summary()})
	case "enable":
		return runPluginEnableDisable(manager, stdout, action, true)
	case "disable":
		return runPluginEnableDisable(manager, stdout, action, false)
	case "uninstall":
		if len(action.Args) != 1 {
			return fmt.Errorf("usage: tastecode plugin uninstall <id>")
		}
		removed, err := manager.Uninstall(action.Args[0])
		if err != nil {
			_ = writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": false, "error": err.Error()})
			return err
		}
		return writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": true, "plugin": removed.Summary()})
	default:
		return fmt.Errorf("unknown plugin command %q", action.Command)
	}
}

func runPluginEnableDisable(manager *plugin.PluginManager, stdout io.Writer, action cli.PluginCommand, enabled bool) error {
	if len(action.Args) != 1 {
		if enabled {
			return fmt.Errorf("usage: tastecode plugin enable <id>")
		}
		return fmt.Errorf("usage: tastecode plugin disable <id>")
	}
	var updated *plugin.RegisteredPlugin
	var err error
	if enabled {
		updated, err = manager.Enable(action.Args[0])
	} else {
		updated, err = manager.Disable(action.Args[0])
	}
	if err != nil {
		_ = writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": false, "error": err.Error()})
		return err
	}
	return writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": true, "plugin": updated.Summary()})
}

func defaultPluginManagerConfig() *plugin.ManagerConfig {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	configHome := filepath.Join(cwd, "/Users/dev/autobytaste/taste-code/.tastecode")
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		configHome = filepath.Join(home, "/Users/dev/autobytaste/taste-code/.tastecode")
	}
	return &plugin.ManagerConfig{
		ConfigHome:  configHome,
		InstallRoot: filepath.Join(configHome, "plugins", "installed"),
	}
}

func writePluginOutput(stdout io.Writer, format cli.OutputFormat, payload map[string]any) error {
	if format == cli.OutputJSON {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(payload)
	}
	if ok, _ := payload["ok"].(bool); !ok {
		if errText, _ := payload["error"].(string); errText != "" {
			_, err := fmt.Fprintf(stdout, "error: %s\n", errText)
			return err
		}
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, string(data))
	return err
}
```

- [ ] **Step 4: Wire main dispatch**

Modify `go/internal/tastecodeapp/main.go` switch to add after `case *cli.Skills:` or nearby:

```go
case *cli.PluginCommand:
	if err := runPluginCommand(a); err != nil {
		fmt.Fprintf(os.Stderr, "plugin error: %v\n", err)
		os.Exit(1)
	}
```

- [ ] **Step 5: Run command runner tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/tastecodeapp -run 'TestRunPluginCommand' -count=1
```

Expected: PASS.

- [ ] **Step 6: Run CLI and plugin package tests together**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/cli ./internal/plugin ./internal/tastecodeapp -run 'Test(ParseArgsPlugin|ValidateBundle|PluginManagerInstallFromPath|RunPluginCommand)' -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add /Users/dev/autobytaste/taste-code/go/internal/tastecodeapp/main.go go/internal/tastecodeapp/plugin_command.go go/internal/tastecodeapp/plugin_command_test.go && git commit -m "feat(plugin): add local bundle CLI management"
```

---

### Task 6: Document independent bundle workflow and run final checks

**Files:**
- Modify: `go/README.md`
- Test: no new test file; run existing relevant package tests.

- [ ] **Step 1: Add README section**

Modify `go/README.md` near the plugin architecture section or repository layout section with:

```markdown
## Independent Plugin Bundles

TasteCode plugins are local directory bundles consumed through `plugin.json` plus executable artifacts. Plugin implementation code is not imported into the TasteCode Go runtime. A plugin team can build a bundle in a separate repository and use TasteCode to validate and install it:

```sh
tastecode plugin validate ./dist/my-plugin
tastecode plugin install ./dist/my-plugin
tastecode plugin list
tastecode plugin enable my-plugin@external
tastecode plugin disable my-plugin@external
tastecode plugin uninstall my-plugin@external
```

A v2 manifest declares `manifestVersion: 2`, package identity, compatibility metadata, direct tools, MCP servers, and host-rendered UI metadata. Manifests without `manifestVersion` are treated as v1 for compatibility. Basic validation and install are static and do not execute plugin code; plugin direct tools and stdio MCP servers run later as child processes when enabled and invoked.
```

- [ ] **Step 2: Run gofmt**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && gofmt -w internal/plugin/manifest_version.go internal/plugin/validation.go internal/plugin/validation_test.go internal/cli/args.go internal/cli/args_test.go internal/cli/help.go internal/tastecodeapp/main.go internal/tastecodeapp/plugin_command.go internal/tastecodeapp/plugin_command_test.go
```

Expected: no output.

- [ ] **Step 3: Run relevant package tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/plugin ./internal/cli ./internal/tastecodeapp -count=1
```

Expected: PASS.

- [ ] **Step 4: Run full Go test suite if time allows**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./... -count=1
```

Expected: PASS. If unrelated pre-existing failures occur, record the failing package/test and continue only after confirming plugin-related tests pass.

- [ ] **Step 5: Check status and commit docs/final formatting**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git status --short
```

Expected: only files changed by this plan are shown.

Commit:

```bash
cd /Users/dev/autobytaste/taste-code && git add /Users/dev/autobytaste/taste-code/go/README.md /Users/dev/autobytaste/taste-code/go/internal/plugin /Users/dev/autobytaste/taste-code/go/internal/cli /Users/dev/autobytaste/taste-code/go/internal/tastecodeapp && git commit -m "docs(plugin): document independent bundle workflow"
```

---

## Self-review checklist

- Spec coverage:
  - Independent repos/modules: covered by bundle-only contract and README workflow.
  - Manifest + executable only: covered by validation, no SDK, subprocess runtime.
  - Local directory install: covered by `InstallFromPath` validation and CLI install.
  - Process isolation only: preserved by existing `PluginTool.ExecuteJSONWithWorkspace` and MCP subprocess configs.
  - Compatible v2 with v1 fallback: covered by manifest fields and validation warnings.
  - Fail closed per plugin: covered by validation rejection and per-command CLI errors; existing runtime state remains per plugin.
  - CLI commands: covered for list, validate, install, enable, disable, uninstall.
- Placeholders: none; each task has exact files, code, commands, and expected outcomes.
- Type consistency: `PluginManifest`, `ValidationResult`, `PluginCommand`, and helper names are consistent across tasks.
