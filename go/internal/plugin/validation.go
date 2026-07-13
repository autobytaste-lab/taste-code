// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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
	manifestPath := filepath.Join(root, "plugin.json")
	if version == ManifestVersionLegacy {
		result.add(DiagnosticWarning, "manifest_legacy_v1", "manifestVersion is missing; treating plugin manifest as v1", manifestPath)
	} else if version != ManifestVersionV2 {
		result.add(DiagnosticError, "manifest_version_unsupported", fmt.Sprintf("manifestVersion %d is not supported", version), manifestPath)
	}
	if strings.TrimSpace(manifest.Name) == "" {
		result.add(DiagnosticError, "manifest_name_required", "name is required", manifestPath)
	} else if !safePluginNamePattern.MatchString(manifest.Name) || strings.Contains(manifest.Name, "..") {
		result.add(DiagnosticError, "manifest_name_invalid", "name must contain only letters, numbers, dots, underscores, and hyphens", manifestPath)
	}
	if version == ManifestVersionV2 {
		if strings.TrimSpace(manifest.Version) == "" {
			result.add(DiagnosticError, "manifest_version_required", "version is required for manifest v2", manifestPath)
		}
		if strings.TrimSpace(manifest.Description) == "" {
			result.add(DiagnosticError, "manifest_description_required", "description is required for manifest v2", manifestPath)
		}
	}
	validatePermissionDeclarations(result, root, manifest.Permissions)
	validateCommandDeclarations(result, root, "hook", append(append([]string{}, manifest.Hooks.PreToolUse...), append(manifest.Hooks.PostToolUse, manifest.Hooks.PostToolUseFailure...)...))
	validateCommandDeclarations(result, root, "lifecycle command", append(append([]string{}, manifest.Lifecycle.Init...), manifest.Lifecycle.Shutdown...))
	validateToolDeclarations(result, root, manifest.Tools)
	validateMCPDeclarations(result, root, manifest.McpServers)
	validateUIReferences(result, manifest)
}

func validatePermissionDeclarations(result *ValidationResult, root string, permissions []string) {
	seen := map[string]struct{}{}
	for _, permission := range permissions {
		permission = strings.TrimSpace(permission)
		if permission == "" {
			result.add(DiagnosticError, "permission_empty", "permission must not be empty", filepath.Join(root, "plugin.json"))
			continue
		}
		if _, ok := seen[permission]; ok {
			result.add(DiagnosticError, "permission_duplicate", fmt.Sprintf("permission %q is duplicated", permission), filepath.Join(root, "plugin.json"))
		}
		seen[permission] = struct{}{}
		switch permission {
		case "read", "write", "execute":
		default:
			result.add(DiagnosticError, "permission_invalid", fmt.Sprintf("permission %q must be one of read, write, or execute", permission), filepath.Join(root, "plugin.json"))
		}
	}
}

func validateCommandDeclarations(result *ValidationResult, root, kind string, commands []string) {
	for _, command := range commands {
		if err := validateCommandPath(root, command, true); err != nil {
			result.add(DiagnosticError, diagnosticCodeForCommandError(err), err.Error(), command)
		}
	}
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
		if name != "" {
			seen[name] = struct{}{}
		}
		if err := validateCommandPath(root, tool.Command, true); err != nil {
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
	command = ExpandPluginCommandPlaceholders(strings.TrimSpace(command))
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
			return commandPathError{code: "command_missing", msg: fmt.Sprintf("command %q does not exist", command)}
		}
		return err
	}
	if info.IsDir() {
		return commandPathError{code: "command_not_file", msg: fmt.Sprintf("command %q must point to a file", command)}
	}
	return nil
}
