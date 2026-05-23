package mcpserverutil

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

type GuideSourceKind string

const (
	GuideSourceInstallCommand GuideSourceKind = "install_command"
	GuideSourceLocalProject   GuideSourceKind = "local_project"
	GuideSourceRemoteRepo     GuideSourceKind = "remote_repo"
)

type GuideSourceInput struct {
	Source          string
	ServerName      string
	RequiredSecrets map[string]string
	SmokeTests      []pluginpkg.PluginMcpSmokeTestSpec
}

type GuideSetupMetadata struct {
	WorkingDirectory string `json:"workingDirectory,omitempty"`
	BuildCommand     string `json:"buildCommand,omitempty"`
	RunCommand       string `json:"runCommand,omitempty"`
	RemoteURL        string `json:"remoteUrl,omitempty"`
	CloneCommand     string `json:"cloneCommand,omitempty"`
}

type GuideServerCandidate struct {
	Kind       GuideSourceKind
	ServerName string
	Server     pluginpkg.PluginMcpServerSpec
	Setup      GuideSetupMetadata
}

type GuideBundleSpec struct {
	BundleDir string
	Manifest  pluginpkg.PluginManifest
	Servers   map[string]pluginpkg.PluginMcpServerSpec
}

type GuideBundleResult struct {
	ManifestPath string
	Manifest     pluginpkg.PluginManifest
}

// AnalyzeGuideSource implements the analyze guide source operation.
func AnalyzeGuideSource(input GuideSourceInput) (GuideServerCandidate, error) {
	source := strings.TrimSpace(input.Source)
	if source == "" {
		return GuideServerCandidate{}, fmt.Errorf("MCP source is required")
	}
	serverName := sanitizeGuideServerName(input.ServerName)
	if serverName == "" {
		serverName = inferServerNameFromSource(source)
	}
	if serverName == "" {
		return GuideServerCandidate{}, fmt.Errorf("MCP server name is required")
	}
	if len(input.SmokeTests) == 0 {
		return GuideServerCandidate{}, fmt.Errorf("at least one smoke test is required")
	}
	if isRemoteRepo(source) {
		return analyzeRemoteRepo(source, serverName, input)
	}
	if info, err := os.Stat(source); err == nil && info.IsDir() {
		return analyzeLocalProject(source, serverName, input)
	}
	return analyzeInstallCommand(source, serverName, input)
}

// analyzeInstallCommand implements the analyze install command operation.
func analyzeInstallCommand(source, serverName string, input GuideSourceInput) (GuideServerCandidate, error) {
	parts, err := splitSafeCommand(source)
	if err != nil {
		return GuideServerCandidate{}, err
	}
	if len(parts) == 0 {
		return GuideServerCandidate{}, fmt.Errorf("install command is required")
	}
	server := pluginpkg.PluginMcpServerSpec{
		Transport:  "stdio",
		Command:    parts[0],
		Args:       append([]string{}, parts[1:]...),
		Env:        secretRefs(input.RequiredSecrets),
		SmokeTests: append([]pluginpkg.PluginMcpSmokeTestSpec{}, input.SmokeTests...),
	}
	if err := pluginpkg.ValidatePluginMcpServers("guide", map[string]pluginpkg.PluginMcpServerSpec{serverName: server}); err != nil {
		return GuideServerCandidate{}, err
	}
	return GuideServerCandidate{Kind: GuideSourceInstallCommand, ServerName: serverName, Server: server}, nil
}

// analyzeLocalProject implements the analyze local project operation.
func analyzeLocalProject(source, serverName string, input GuideSourceInput) (GuideServerCandidate, error) {
	abs, err := filepath.Abs(source)
	if err != nil {
		return GuideServerCandidate{}, fmt.Errorf("resolve local MCP project: %w", err)
	}
	setup := detectLocalProjectSetup(abs)
	if setup.RunCommand == "" {
		return GuideServerCandidate{}, fmt.Errorf("local MCP project %s does not include a detectable run command", abs)
	}
	server := pluginpkg.PluginMcpServerSpec{
		Transport:  "stdio",
		Command:    "sh",
		Args:       []string{"-lc", "cd " + shellQuote(abs) + " && " + setup.RunCommand + " --silent"},
		Env:        secretRefs(input.RequiredSecrets),
		SmokeTests: append([]pluginpkg.PluginMcpSmokeTestSpec{}, input.SmokeTests...),
	}
	if err := pluginpkg.ValidatePluginMcpServers("guide", map[string]pluginpkg.PluginMcpServerSpec{serverName: server}); err != nil {
		return GuideServerCandidate{}, err
	}
	return GuideServerCandidate{Kind: GuideSourceLocalProject, ServerName: serverName, Server: server, Setup: setup}, nil
}

// analyzeRemoteRepo implements the analyze remote repo operation.
func analyzeRemoteRepo(source, serverName string, input GuideSourceInput) (GuideServerCandidate, error) {
	stageDir := "${TASTECODE_CONFIG_HOME:-$HOME/.tastecode}/plugins/mcp-sources/" + serverName
	clone := "git clone " + shellQuote(source) + " " + stageDir
	setup := GuideSetupMetadata{RemoteURL: source, WorkingDirectory: stageDir, CloneCommand: clone, BuildCommand: "npm install && npm run build", RunCommand: "npm run start"}
	server := pluginpkg.PluginMcpServerSpec{
		Transport:  "stdio",
		Command:    "sh",
		Args:       []string{"-lc", "cd " + stageDir + " && npm run start --silent"},
		Env:        secretRefs(input.RequiredSecrets),
		SmokeTests: append([]pluginpkg.PluginMcpSmokeTestSpec{}, input.SmokeTests...),
	}
	if err := pluginpkg.ValidatePluginMcpServers("guide", map[string]pluginpkg.PluginMcpServerSpec{serverName: server}); err != nil {
		return GuideServerCandidate{}, err
	}
	return GuideServerCandidate{Kind: GuideSourceRemoteRepo, ServerName: serverName, Server: server, Setup: setup}, nil
}

// WriteGuideBundle writes data for guide bundle.
func WriteGuideBundle(spec GuideBundleSpec) (GuideBundleResult, error) {
	bundleDir := strings.TrimSpace(spec.BundleDir)
	if bundleDir == "" {
		return GuideBundleResult{}, fmt.Errorf("bundle directory is required")
	}
	manifestPath := filepath.Join(bundleDir, "plugin.json")
	manifest := spec.Manifest
	if data, err := os.ReadFile(manifestPath); err == nil {
		if err := json.Unmarshal(data, &manifest); err != nil {
			return GuideBundleResult{}, fmt.Errorf("parse existing plugin manifest: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return GuideBundleResult{}, fmt.Errorf("read plugin manifest: %w", err)
	}
	applyManifestDefaults(&manifest)
	if manifest.McpServers == nil {
		manifest.McpServers = map[string]pluginpkg.PluginMcpServerSpec{}
	}
	names := make([]string, 0, len(spec.Servers))
	for name := range spec.Servers {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		clean := sanitizeGuideServerName(name)
		if clean == "" {
			return GuideBundleResult{}, fmt.Errorf("MCP server name is required")
		}
		manifest.McpServers[clean] = spec.Servers[name]
	}
	if err := pluginpkg.ValidatePluginMcpServers(manifest.Name, manifest.McpServers); err != nil {
		return GuideBundleResult{}, err
	}
	if err := os.MkdirAll(bundleDir, 0755); err != nil {
		return GuideBundleResult{}, fmt.Errorf("create plugin bundle directory: %w", err)
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return GuideBundleResult{}, err
	}
	data = append(data, '\n')
	if err := os.WriteFile(manifestPath, data, 0644); err != nil {
		return GuideBundleResult{}, fmt.Errorf("write plugin manifest: %w", err)
	}
	return GuideBundleResult{ManifestPath: manifestPath, Manifest: manifest}, nil
}

// applyManifestDefaults implements the apply manifest defaults operation.
func applyManifestDefaults(manifest *pluginpkg.PluginManifest) {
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

// secretRefs implements the secret refs operation.
func secretRefs(required map[string]string) map[string]pluginpkg.PluginMcpSecretSpec {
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

// splitSafeCommand implements the split safe command operation.
func splitSafeCommand(command string) ([]string, error) {
	if strings.ContainsAny(command, "\n\r") || strings.Contains(command, "&&") || strings.Contains(command, "||") || strings.ContainsAny(command, ";|<>") {
		return nil, fmt.Errorf("install command contains unsupported shell operators")
	}
	return splitFieldsWithQuotes(command)
}

// splitFieldsWithQuotes implements the split fields with quotes operation.
func splitFieldsWithQuotes(value string) ([]string, error) {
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

// detectLocalProjectSetup implements the detect local project setup operation.
func detectLocalProjectSetup(dir string) GuideSetupMetadata {
	setup := GuideSetupMetadata{WorkingDirectory: dir}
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

// isRemoteRepo implements the is remote repo operation.
func isRemoteRepo(source string) bool {
	parsed, err := url.Parse(source)
	if err != nil {
		return false
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" && parsed.Scheme != "ssh" {
		return false
	}
	return strings.HasSuffix(parsed.Path, ".git") || strings.Contains(parsed.Host, "github.com") || strings.Contains(parsed.Host, "gitlab.com")
}

// inferServerNameFromSource implements the infer server name from source operation.
func inferServerNameFromSource(source string) string {
	if isRemoteRepo(source) {
		parsed, _ := url.Parse(source)
		return sanitizeGuideServerName(strings.TrimSuffix(filepath.Base(parsed.Path), ".git"))
	}
	if info, err := os.Stat(source); err == nil && info.IsDir() {
		return sanitizeGuideServerName(filepath.Base(source))
	}
	parts, err := splitSafeCommand(source)
	if err != nil || len(parts) == 0 {
		return ""
	}
	return sanitizeGuideServerName(filepath.Base(parts[len(parts)-1]))
}

var guideServerNameInvalid = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// sanitizeGuideServerName implements the sanitize guide server name operation.
func sanitizeGuideServerName(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(filepath.Base(value), ".git")
	value = guideServerNameInvalid.ReplaceAllString(value, "-")
	value = strings.Trim(value, "-")
	return value
}

// shellQuote implements the shell quote operation.
func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
