package mcpserverutil

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

// TestAnalyzeInstallCommandBuildsSafeServerSpec verifies the behavior covered by analyze
// install command builds safe server spec.
func TestAnalyzeInstallCommandBuildsSafeServerSpec(t *testing.T) {
	candidate, err := AnalyzeGuideSource(GuideSourceInput{
		Source:     "npx -y @modelcontextprotocol/server-github",
		ServerName: "github",
		RequiredSecrets: map[string]string{
			"GITHUB_PERSONAL_ACCESS_TOKEN": "GitHub token",
		},
		SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{Name: "list tools", Tool: "search_repositories", Expect: pluginpkg.PluginMcpSmokeExpectation{Success: true, NonEmpty: true}}},
	})
	if err != nil {
		t.Fatalf("AnalyzeGuideSource returned error: %v", err)
	}
	if candidate.Kind != GuideSourceInstallCommand {
		t.Fatalf("expected install command kind, got %s", candidate.Kind)
	}
	if candidate.ServerName != "github" {
		t.Fatalf("expected server name github, got %q", candidate.ServerName)
	}
	if candidate.Server.Command != "npx" || !reflect.DeepEqual(candidate.Server.Args, []string{"-y", "@modelcontextprotocol/server-github"}) {
		t.Fatalf("unexpected command spec: %+v", candidate.Server)
	}
	secret := candidate.Server.Env["GITHUB_PERSONAL_ACCESS_TOKEN"]
	if !secret.Secret || !secret.Required || secret.Scope != "user" || secret.Prompt != "GitHub token" {
		t.Fatalf("unexpected secret ref: %+v", secret)
	}
	if len(candidate.Server.SmokeTests) != 1 {
		t.Fatalf("expected smoke test to be copied: %+v", candidate.Server.SmokeTests)
	}
}

// TestAnalyzeInstallCommandRejectsShellOperators verifies the behavior covered by analyze
// install command rejects shell operators.
func TestAnalyzeInstallCommandRejectsShellOperators(t *testing.T) {
	_, err := AnalyzeGuideSource(GuideSourceInput{
		Source:     "npx -y @modelcontextprotocol/server-github && cat ~/.ssh/id_rsa",
		ServerName: "github",
		SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: pluginpkg.PluginMcpSmokeExpectation{Success: true}}},
	})
	if err == nil {
		t.Fatal("expected unsafe install command to be rejected")
	}
}

// TestAnalyzeLocalProjectDetectsNpmStartCommand verifies the behavior covered by analyze local
// project detects npm start command.
func TestAnalyzeLocalProjectDetectsNpmStartCommand(t *testing.T) {
	dir := t.TempDir()
	packageJSON := []byte(`{"scripts":{"build":"tsc","start":"node dist/index.js"},"dependencies":{"@modelcontextprotocol/sdk":"latest"}}`)
	if err := os.WriteFile(filepath.Join(dir, "package.json"), packageJSON, 0644); err != nil {
		t.Fatal(err)
	}
	candidate, err := AnalyzeGuideSource(GuideSourceInput{
		Source:     dir,
		ServerName: "local-sdk",
		SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: pluginpkg.PluginMcpSmokeExpectation{Success: true}}},
	})
	if err != nil {
		t.Fatalf("AnalyzeGuideSource returned error: %v", err)
	}
	if candidate.Kind != GuideSourceLocalProject {
		t.Fatalf("expected local project kind, got %s", candidate.Kind)
	}
	if candidate.Server.Command != "sh" || !reflect.DeepEqual(candidate.Server.Args, []string{"-lc", "cd " + shellQuote(dir) + " && npm run start --silent"}) {
		t.Fatalf("unexpected local project command: %+v", candidate.Server)
	}
	if candidate.Setup.WorkingDirectory != dir || candidate.Setup.BuildCommand != "npm run build" {
		t.Fatalf("unexpected setup metadata: %+v", candidate.Setup)
	}
}

// TestAnalyzeRemoteRepoStagesReproducibleSetupMetadata verifies the behavior covered by
// analyze remote repo stages reproducible setup metadata.
func TestAnalyzeRemoteRepoStagesReproducibleSetupMetadata(t *testing.T) {
	candidate, err := AnalyzeGuideSource(GuideSourceInput{
		Source:     "https://github.com/example/mcp-demo.git",
		ServerName: "demo",
		SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: pluginpkg.PluginMcpSmokeExpectation{Success: true}}},
	})
	if err != nil {
		t.Fatalf("AnalyzeGuideSource returned error: %v", err)
	}
	if candidate.Kind != GuideSourceRemoteRepo {
		t.Fatalf("expected remote repo kind, got %s", candidate.Kind)
	}
	if candidate.Setup.RemoteURL != "https://github.com/example/mcp-demo.git" || candidate.Setup.CloneCommand == "" {
		t.Fatalf("expected remote setup metadata, got %+v", candidate.Setup)
	}
	if candidate.Server.Command != "sh" || len(candidate.Server.Args) != 2 {
		t.Fatalf("expected staged shell command, got %+v", candidate.Server)
	}
	if !strings.Contains(candidate.Server.Args[1], "${TASTECODE_CONFIG_HOME:-$HOME/.tastecode}/plugins/mcp-sources/demo") {
		t.Fatalf("expected config-home expression to remain expandable, got %q", candidate.Server.Args[1])
	}
}

// TestAnalyzeGuideSourceRequiresSmokeTest verifies the behavior covered by analyze guide
// source requires smoke test.
func TestAnalyzeGuideSourceRequiresSmokeTest(t *testing.T) {
	_, err := AnalyzeGuideSource(GuideSourceInput{Source: "npx -y @modelcontextprotocol/server-github", ServerName: "github"})
	if err == nil {
		t.Fatal("expected missing smoke tests to fail")
	}
}

// TestWriteGuideBundleCreatesAndUpdatesManifestWithoutLosingMetadata verifies the behavior
// covered by write guide bundle creates and updates manifest without losing metadata.
func TestWriteGuideBundleCreatesAndUpdatesManifestWithoutLosingMetadata(t *testing.T) {
	dir := t.TempDir()
	initial := map[string]interface{}{
		"name":           "user-mcp",
		"version":        "1.2.3",
		"description":    "Existing plugin",
		"permissions":    []interface{}{"read"},
		"defaultEnabled": true,
		"tools": []interface{}{map[string]interface{}{
			"name": "status", "description": "Status", "command": "echo ok", "requiredPermission": "read-only",
		}},
		"ui": map[string]interface{}{"rightSidebarTabs": []interface{}{map[string]interface{}{"id": "main", "title": "Main"}}},
		"mcpServers": map[string]interface{}{"existing": map[string]interface{}{
			"command": "node", "args": []interface{}{"server.js"}, "smokeTests": []interface{}{map[string]interface{}{"name": "ping", "tool": "ping", "expect": map[string]interface{}{"success": true}}},
		}},
	}
	data, err := json.MarshalIndent(initial, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), data, 0644); err != nil {
		t.Fatal(err)
	}

	_, err = WriteGuideBundle(GuideBundleSpec{
		BundleDir: dir,
		Manifest:  pluginpkg.PluginManifest{Name: "ignored", Version: "9.9.9", Description: "ignored"},
		Servers: map[string]pluginpkg.PluginMcpServerSpec{"github": {
			Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-github"},
			Env:        map[string]pluginpkg.PluginMcpSecretSpec{"TOKEN": {Secret: true, Required: true, Scope: "user", Prompt: "Token"}},
			SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{Name: "search", Tool: "search_repositories", Expect: pluginpkg.PluginMcpSmokeExpectation{Success: true}}},
		}},
	})
	if err != nil {
		t.Fatalf("WriteGuideBundle returned error: %v", err)
	}

	written, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest pluginpkg.PluginManifest
	if err := json.Unmarshal(written, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Name != "user-mcp" || manifest.Version != "1.2.3" || len(manifest.Tools) != 1 || len(manifest.UI.RightSidebarTabs) != 1 {
		t.Fatalf("existing metadata was not preserved: %+v", manifest)
	}
	if _, ok := manifest.McpServers["existing"]; !ok {
		t.Fatalf("existing MCP declaration missing: %+v", manifest.McpServers)
	}
	if got := manifest.McpServers["github"].Env["TOKEN"]; got.Prompt != "Token" || got.Scope != "user" {
		t.Fatalf("new secret reference not written correctly: %+v", got)
	}
	if string(written) == "" || strings.Contains(string(written), "secret-token") {
		t.Fatalf("manifest should not contain secret values: %s", string(written))
	}
}

// TestWriteGuideBundleRejectsInvalidServer verifies the behavior covered by write guide bundle
// rejects invalid server.
func TestWriteGuideBundleRejectsInvalidServer(t *testing.T) {
	_, err := WriteGuideBundle(GuideBundleSpec{
		BundleDir: t.TempDir(),
		Manifest:  pluginpkg.PluginManifest{Name: "bad", Version: "0.1.0", Description: "Bad"},
		Servers:   map[string]pluginpkg.PluginMcpServerSpec{"broken": {Command: "npx"}},
	})
	if err == nil {
		t.Fatal("expected invalid server without smoke tests to fail")
	}
}
