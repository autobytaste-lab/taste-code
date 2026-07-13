// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

const (
	pluginMCPStateBlockedMissingSecret = "blocked_missing_secret"
	pluginMCPStateReady                = "ready"

	pluginMCPGuideSourceInstallCommand = "install_command"
	pluginMCPGuideSourceLocalProject   = "local_project"
	pluginMCPGuideSourceRemoteRepo     = "remote_repo"

	pluginMCPFileSecretStoreName = "plugin-mcp-secrets.json"
)

type pluginMCPGuideSourceInput struct {
	Source          string
	ServerName      string
	RequiredSecrets map[string]string
	SmokeTests      []pluginpkg.PluginMcpSmokeTestSpec
}

type pluginMCPGuideSetupMetadata struct {
	WorkingDirectory string `json:"workingDirectory,omitempty"`
	BuildCommand     string `json:"buildCommand,omitempty"`
	RunCommand       string `json:"runCommand,omitempty"`
	RemoteURL        string `json:"remoteUrl,omitempty"`
	CloneCommand     string `json:"cloneCommand,omitempty"`
}

type pluginMCPGuideServerCandidate struct {
	Kind       string
	ServerName string
	Server     pluginpkg.PluginMcpServerSpec
	Setup      pluginMCPGuideSetupMetadata
}

type pluginMCPGuideBundleSpec struct {
	BundleDir string
	Manifest  pluginpkg.PluginManifest
	Servers   map[string]pluginpkg.PluginMcpServerSpec
}

type pluginMCPGuideBundleResult struct {
	ManifestPath string
	Manifest     pluginpkg.PluginManifest
}

func analyzePluginMCPGuideSource(input pluginMCPGuideSourceInput) (pluginMCPGuideServerCandidate, error) {
	source := strings.TrimSpace(input.Source)
	if source == "" {
		return pluginMCPGuideServerCandidate{}, fmt.Errorf("MCP source is required")
	}
	serverName := sanitizePluginMCPGuideServerName(input.ServerName)
	if serverName == "" {
		serverName = inferPluginMCPGuideServerNameFromSource(source)
	}
	if serverName == "" {
		return pluginMCPGuideServerCandidate{}, fmt.Errorf("MCP server name is required")
	}
	if len(input.SmokeTests) == 0 {
		return pluginMCPGuideServerCandidate{}, fmt.Errorf("at least one smoke test is required")
	}
	if isPluginMCPRemoteRepo(source) {
		return analyzePluginMCPRemoteRepo(source, serverName, input)
	}
	if info, err := os.Stat(source); err == nil && info.IsDir() {
		return analyzePluginMCPLocalProject(source, serverName, input)
	}
	return analyzePluginMCPInstallCommand(source, serverName, input)
}

func analyzePluginMCPInstallCommand(source, serverName string, input pluginMCPGuideSourceInput) (pluginMCPGuideServerCandidate, error) {
	parts, err := splitPluginMCPSafeCommand(source)
	if err != nil {
		return pluginMCPGuideServerCandidate{}, err
	}
	if len(parts) == 0 {
		return pluginMCPGuideServerCandidate{}, fmt.Errorf("install command is required")
	}
	server := pluginpkg.PluginMcpServerSpec{
		Transport:  "stdio",
		Command:    parts[0],
		Args:       append([]string{}, parts[1:]...),
		Env:        pluginMCPSecretRefs(input.RequiredSecrets),
		SmokeTests: append([]pluginpkg.PluginMcpSmokeTestSpec{}, input.SmokeTests...),
	}
	if err := pluginpkg.ValidatePluginMcpServers("guide", map[string]pluginpkg.PluginMcpServerSpec{serverName: server}); err != nil {
		return pluginMCPGuideServerCandidate{}, err
	}
	return pluginMCPGuideServerCandidate{Kind: pluginMCPGuideSourceInstallCommand, ServerName: serverName, Server: server}, nil
}

func analyzePluginMCPLocalProject(source, serverName string, input pluginMCPGuideSourceInput) (pluginMCPGuideServerCandidate, error) {
	abs, err := filepath.Abs(source)
	if err != nil {
		return pluginMCPGuideServerCandidate{}, fmt.Errorf("resolve local MCP project: %w", err)
	}
	setup := detectPluginMCPLocalProjectSetup(abs)
	if setup.RunCommand == "" {
		return pluginMCPGuideServerCandidate{}, fmt.Errorf("local MCP project %s does not include a detectable run command", abs)
	}
	server := pluginpkg.PluginMcpServerSpec{
		Transport:  "stdio",
		Command:    "sh",
		Args:       []string{"-lc", "cd " + shellQuotePluginMCP(abs) + " && " + setup.RunCommand + " --silent"},
		Env:        pluginMCPSecretRefs(input.RequiredSecrets),
		SmokeTests: append([]pluginpkg.PluginMcpSmokeTestSpec{}, input.SmokeTests...),
	}
	if err := pluginpkg.ValidatePluginMcpServers("guide", map[string]pluginpkg.PluginMcpServerSpec{serverName: server}); err != nil {
		return pluginMCPGuideServerCandidate{}, err
	}
	return pluginMCPGuideServerCandidate{Kind: pluginMCPGuideSourceLocalProject, ServerName: serverName, Server: server, Setup: setup}, nil
}

func analyzePluginMCPRemoteRepo(source, serverName string, input pluginMCPGuideSourceInput) (pluginMCPGuideServerCandidate, error) {
	stageDir := "${TASTECODE_CONFIG_HOME:-$HOME/.tastecode}/plugins/mcp-sources/" + serverName
	clone := "git clone " + shellQuotePluginMCP(source) + " " + stageDir
	setup := pluginMCPGuideSetupMetadata{RemoteURL: source, WorkingDirectory: stageDir, CloneCommand: clone, BuildCommand: "npm install && npm run build", RunCommand: "npm run start"}
	server := pluginpkg.PluginMcpServerSpec{
		Transport:  "stdio",
		Command:    "sh",
		Args:       []string{"-lc", "cd " + stageDir + " && npm run start --silent"},
		Env:        pluginMCPSecretRefs(input.RequiredSecrets),
		SmokeTests: append([]pluginpkg.PluginMcpSmokeTestSpec{}, input.SmokeTests...),
	}
	if err := pluginpkg.ValidatePluginMcpServers("guide", map[string]pluginpkg.PluginMcpServerSpec{serverName: server}); err != nil {
		return pluginMCPGuideServerCandidate{}, err
	}
	return pluginMCPGuideServerCandidate{Kind: pluginMCPGuideSourceRemoteRepo, ServerName: serverName, Server: server, Setup: setup}, nil
}

func writePluginMCPGuideBundle(spec pluginMCPGuideBundleSpec) (pluginMCPGuideBundleResult, error) {
	bundleDir := strings.TrimSpace(spec.BundleDir)
	if bundleDir == "" {
		return pluginMCPGuideBundleResult{}, fmt.Errorf("bundle directory is required")
	}
	manifestPath := filepath.Join(bundleDir, "plugin.json")
	manifest := spec.Manifest
	if data, err := os.ReadFile(manifestPath); err == nil {
		if err := json.Unmarshal(data, &manifest); err != nil {
			return pluginMCPGuideBundleResult{}, fmt.Errorf("parse existing plugin manifest: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return pluginMCPGuideBundleResult{}, fmt.Errorf("read plugin manifest: %w", err)
	}
	applyPluginMCPGuideManifestDefaults(&manifest)
	if manifest.McpServers == nil {
		manifest.McpServers = map[string]pluginpkg.PluginMcpServerSpec{}
	}
	names := make([]string, 0, len(spec.Servers))
	for name := range spec.Servers {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		clean := sanitizePluginMCPGuideServerName(name)
		if clean == "" {
			return pluginMCPGuideBundleResult{}, fmt.Errorf("MCP server name is required")
		}
		manifest.McpServers[clean] = spec.Servers[name]
	}
	if err := pluginpkg.ValidatePluginMcpServers(manifest.Name, manifest.McpServers); err != nil {
		return pluginMCPGuideBundleResult{}, err
	}
	if err := os.MkdirAll(bundleDir, 0755); err != nil {
		return pluginMCPGuideBundleResult{}, fmt.Errorf("create plugin bundle directory: %w", err)
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return pluginMCPGuideBundleResult{}, err
	}
	data = append(data, '\n')
	if err := os.WriteFile(manifestPath, data, 0644); err != nil {
		return pluginMCPGuideBundleResult{}, fmt.Errorf("write plugin manifest: %w", err)
	}
	return pluginMCPGuideBundleResult{ManifestPath: manifestPath, Manifest: manifest}, nil
}

func applyPluginMCPGuideManifestDefaults(manifest *pluginpkg.PluginManifest) {
	if strings.TrimSpace(manifest.Name) == "" {
		manifest.Name = "user-mcp"
	}
	if strings.TrimSpace(manifest.Version) == "" {
		manifest.Version = "0.1.0"
	}
	if strings.TrimSpace(manifest.Description) == "" {
		manifest.Description = "User MCP server bundle"
	}
	if manifest.Permissions == nil {
		manifest.Permissions = []string{}
	}
	if manifest.Tools == nil {
		manifest.Tools = []pluginpkg.PluginToolManifest{}
	}
}

func pluginMCPSecretRefs(required map[string]string) map[string]pluginpkg.PluginMcpSecretSpec {
	if len(required) == 0 {
		return nil
	}
	refs := make(map[string]pluginpkg.PluginMcpSecretSpec, len(required))
	for key, prompt := range required {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		refs[key] = pluginpkg.PluginMcpSecretSpec{Secret: true, Required: true, Scope: "user", Prompt: strings.TrimSpace(prompt)}
	}
	return refs
}

func splitPluginMCPSafeCommand(command string) ([]string, error) {
	if strings.ContainsAny(command, "\n\r") || strings.Contains(command, "&&") || strings.Contains(command, "||") || strings.ContainsAny(command, ";|<>") {
		return nil, fmt.Errorf("install command contains unsupported shell operators")
	}
	return splitPluginMCPFieldsWithQuotes(command)
}

func splitPluginMCPFieldsWithQuotes(value string) ([]string, error) {
	var fields []string
	var current strings.Builder
	var quote rune
	escaped := false
	for _, r := range value {
		if escaped {
			current.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r == ' ' || r == '\t' {
			if current.Len() > 0 {
				fields = append(fields, current.String())
				current.Reset()
			}
			continue
		}
		current.WriteRune(r)
	}
	if escaped || quote != 0 {
		return nil, fmt.Errorf("install command has unterminated quote or escape")
	}
	if current.Len() > 0 {
		fields = append(fields, current.String())
	}
	return fields, nil
}

func detectPluginMCPLocalProjectSetup(dir string) pluginMCPGuideSetupMetadata {
	setup := pluginMCPGuideSetupMetadata{WorkingDirectory: dir}
	packagePath := filepath.Join(dir, "package.json")
	data, err := os.ReadFile(packagePath)
	if err != nil {
		return setup
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return setup
	}
	if _, ok := pkg.Scripts["build"]; ok {
		setup.BuildCommand = "npm run build"
	}
	if _, ok := pkg.Scripts["start"]; ok {
		setup.RunCommand = "npm run start"
		return setup
	}
	for _, script := range []string{"dev", "serve"} {
		if _, ok := pkg.Scripts[script]; ok {
			setup.RunCommand = "npm run " + script
			return setup
		}
	}
	if _, ok := pkg.Scripts["mcp"]; ok {
		setup.RunCommand = "npm run mcp"
	}
	return setup
}

func isPluginMCPRemoteRepo(source string) bool {
	parsed, err := url.Parse(source)
	if err != nil {
		return false
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" && parsed.Scheme != "ssh" {
		return false
	}
	return strings.HasSuffix(parsed.Path, ".git") || strings.Contains(parsed.Host, "github.com") || strings.Contains(parsed.Host, "gitlab.com")
}

func inferPluginMCPGuideServerNameFromSource(source string) string {
	if isPluginMCPRemoteRepo(source) {
		parsed, _ := url.Parse(source)
		return sanitizePluginMCPGuideServerName(strings.TrimSuffix(filepath.Base(parsed.Path), ".git"))
	}
	if info, err := os.Stat(source); err == nil && info.IsDir() {
		return sanitizePluginMCPGuideServerName(filepath.Base(source))
	}
	parts, err := splitPluginMCPSafeCommand(source)
	if err != nil || len(parts) == 0 {
		return ""
	}
	return sanitizePluginMCPGuideServerName(filepath.Base(parts[len(parts)-1]))
}

var pluginMCPGuideServerNameInvalid = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

func sanitizePluginMCPGuideServerName(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(filepath.Base(value), ".git")
	value = pluginMCPGuideServerNameInvalid.ReplaceAllString(value, "-")
	value = strings.Trim(value, "-")
	return value
}

func shellQuotePluginMCP(value string) string {
	if value == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func pluginMCPSecretStorageKey(pluginID, serverName, key string) string {
	return fmt.Sprintf("plugin-mcp/%s/%s/%s", pluginID, serverName, key)
}

func pluginMCPFileSecretStorePath(configHome string) string {
	configHome = strings.TrimSpace(configHome)
	if configHome == "" {
		configHome = ".tastecode"
	}
	return filepath.Join(configHome, pluginMCPFileSecretStoreName)
}

func loadPluginMCPFileSecretStore(path string) (map[string]string, error) {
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

func writePluginMCPFileSecretStore(path string, values map[string]string) error {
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
