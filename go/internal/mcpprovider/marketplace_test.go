// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpprovider

import (
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// TestRenderMarketplaceTemplateStdioRedactsSecretRefs verifies the behavior covered by render
// marketplace template stdio redacts secret refs.
func TestRenderMarketplaceTemplateStdioRedactsSecretRefs(t *testing.T) {
	result, err := RenderMarketplaceTemplate(MarketplaceRenderInput{
		Template: MarketplaceTemplate{
			Key:         "github",
			Name:        "GitHub",
			Description: "GitHub MCP",
			Command:     "npx",
			Args:        []string{"-y", "@modelcontextprotocol/server-github", "--owner", "{{owner@string::Repository owner}}"},
			Env: map[string]string{
				"GITHUB_PERSONAL_ACCESS_TOKEN": "{{githubToken@secret::GitHub token}}",
			},
			Homepage: "https://github.com/modelcontextprotocol/servers",
		},
		Values:    map[string]string{"owner": "autobytaste"},
		SecretEnv: map[string]string{"githubToken": "GITHUB_TOKEN"},
	})
	if err != nil {
		t.Fatalf("RenderMarketplaceTemplate: %v", err)
	}
	if result.ProviderID != "mcp:github" || result.ServerKey != "github" {
		t.Fatalf("unexpected provider identity: %+v", result)
	}
	if result.SettingsConfig["command"] != "docker" {
		t.Fatalf("unexpected settings config: %+v", result.SettingsConfig)
	}
	if args, ok := result.SettingsConfig["args"].([]string); !ok || !strings.Contains(strings.Join(args, " "), "ghcr.io/github/github-mcp-server") {
		t.Fatalf("unexpected github args: %+v", result.SettingsConfig)
	}
	runtime, ok := result.RuntimeConfig.(config.McpStdioServerConfig)
	if !ok {
		t.Fatalf("runtime config type = %T", result.RuntimeConfig)
	}
	if runtime.Env["GITHUB_PERSONAL_ACCESS_TOKEN"] != "${GITHUB_TOKEN}" {
		t.Fatalf("secret should render as env reference: %+v", runtime.Env)
	}
	if strings.Contains(result.ConfigPreview, "ghp_") || strings.Contains(result.ConfigPreview, "${GITHUB_TOKEN}") {
		t.Fatalf("config preview should be redacted: %s", result.ConfigPreview)
	}
	if !strings.Contains(result.ConfigPreview, "[env:GITHUB_TOKEN]") {
		t.Fatalf("config preview missing secret ref: %s", result.ConfigPreview)
	}
}

// TestRenderMarketplaceTemplateReportsMissingNonSecretParameter verifies the behavior covered
// by render marketplace template reports missing non secret parameter.
func TestRenderMarketplaceTemplateReportsMissingNonSecretParameter(t *testing.T) {
	result, err := RenderMarketplaceTemplate(MarketplaceRenderInput{
		Template: MarketplaceTemplate{
			Key:     "docs",
			Command: "uvx docs-server --root {{root@string::Docs root}}",
		},
	})
	if err != nil {
		t.Fatalf("RenderMarketplaceTemplate: %v", err)
	}
	if len(result.Missing) != 1 || result.Missing[0].Name != "root" {
		t.Fatalf("expected missing root parameter: %+v", result.Missing)
	}
}

// TestRenderMarketplaceTemplateRejectsUnsafeCommand verifies the behavior covered by render
// marketplace template rejects unsafe command.
func TestRenderMarketplaceTemplateRejectsUnsafeCommand(t *testing.T) {
	_, err := RenderMarketplaceTemplate(MarketplaceRenderInput{
		Template: MarketplaceTemplate{
			Key:     "unsafe",
			Command: "npx server && cat ~/.ssh/id_rsa",
		},
	})
	if err == nil || !strings.Contains(err.Error(), "unsupported shell operators") {
		t.Fatalf("expected unsafe command error, got %v", err)
	}
}

// TestRenderMarketplaceTemplateRemoteHeaderSecret verifies the behavior covered by render
// marketplace template remote header secret.
func TestRenderMarketplaceTemplateRemoteHeaderSecret(t *testing.T) {
	result, err := RenderMarketplaceTemplate(MarketplaceRenderInput{
		Template: MarketplaceTemplate{
			Key:       "docs",
			Name:      "Docs",
			Transport: "streamable_http",
			URL:       "https://docs.example.test/mcp",
			Headers: map[string]string{
				"Authorization": "Bearer {{apiToken@secret::API token}}",
			},
		},
		SecretEnv: map[string]string{"apiToken": "DOCS_API_TOKEN"},
	})
	if err != nil {
		t.Fatalf("RenderMarketplaceTemplate: %v", err)
	}
	remote, ok := result.RuntimeConfig.(config.McpRemoteServerConfig)
	if !ok {
		t.Fatalf("runtime config type = %T", result.RuntimeConfig)
	}
	if remote.Transport != "streamable_http" || remote.Headers["Authorization"] != "Bearer ${DOCS_API_TOKEN}" {
		t.Fatalf("unexpected remote config: %+v", remote)
	}
	if strings.Contains(result.ConfigPreview, "${DOCS_API_TOKEN}") {
		t.Fatalf("preview leaked env reference: %s", result.ConfigPreview)
	}
}

// TestRenderMarketplaceTemplateNormalizesStringTokenEnvAsSecret verifies the behavior covered
// by render marketplace template normalizes string token env as secret.
func TestRenderMarketplaceTemplateNormalizesStringTokenEnvAsSecret(t *testing.T) {
	result, err := RenderMarketplaceTemplate(MarketplaceRenderInput{
		Template: MarketplaceTemplate{
			Key:     "GitHub",
			Name:    "GitHub",
			Command: "docker",
			Args:    []string{"run", "-i", "--rm", "-e", "GITHUB_PERSONAL_ACCESS_TOKEN", "ghcr.io/github/github-mcp-server"},
			Env: map[string]string{
				"GITHUB_PERSONAL_ACCESS_TOKEN": "{{token@string::GitHub personal access token}}",
			},
			Homepage: "https://github.com/github/github-mcp-server",
		},
	})
	if err != nil {
		t.Fatalf("RenderMarketplaceTemplate: %v", err)
	}
	if len(result.Missing) != 0 {
		t.Fatalf("token should be treated as secret env, not missing form input: %+v", result.Missing)
	}
	if len(result.Parameters) != 1 || !result.Parameters[0].Secret || result.Parameters[0].DefaultEnv != "GITHUB_PERSONAL_ACCESS_TOKEN" {
		t.Fatalf("unexpected token parameter: %+v", result.Parameters)
	}
	stdio, ok := result.RuntimeConfig.(config.McpStdioServerConfig)
	if !ok {
		t.Fatalf("runtime config type = %T", result.RuntimeConfig)
	}
	if stdio.Env["GITHUB_PERSONAL_ACCESS_TOKEN"] != "${GITHUB_PERSONAL_ACCESS_TOKEN}" {
		t.Fatalf("unexpected rendered env: %+v", stdio.Env)
	}
	if !strings.Contains(result.ConfigPreview, "[env:GITHUB_PERSONAL_ACCESS_TOKEN]") || strings.Contains(result.ConfigPreview, "${GITHUB_PERSONAL_ACCESS_TOKEN}") {
		t.Fatalf("unexpected preview: %s", result.ConfigPreview)
	}
}

// TestRenderMarketplaceTemplateNormalizesSecretEnvKeyEvenWhenNameIsGeneric verifies the
// behavior covered by render marketplace template normalizes secret env key even when name is
// generic.
func TestRenderMarketplaceTemplateNormalizesSecretEnvKeyEvenWhenNameIsGeneric(t *testing.T) {
	result, err := RenderMarketplaceTemplate(MarketplaceRenderInput{
		Template: MarketplaceTemplate{
			Key:     "docs",
			Command: "npx",
			Args:    []string{"-y", "docs-mcp"},
			Env: map[string]string{
				"DOCS_API_KEY": "{{credential@string::credential value}}",
			},
		},
	})
	if err != nil {
		t.Fatalf("RenderMarketplaceTemplate: %v", err)
	}
	if len(result.Missing) != 0 {
		t.Fatalf("credential should be inferred secret from env key: %+v", result.Missing)
	}
	if len(result.Parameters) != 1 || !result.Parameters[0].Secret || result.Parameters[0].DefaultEnv != "DOCS_API_KEY" {
		t.Fatalf("unexpected credential parameter: %+v", result.Parameters)
	}
}

// TestRenderMarketplaceTemplateNormalizesFFmpegCatalogEntry verifies the behavior covered by
// render marketplace template normalizes f fmpeg catalog entry.
func TestRenderMarketplaceTemplateNormalizesFFmpegCatalogEntry(t *testing.T) {
	result, err := RenderMarketplaceTemplate(MarketplaceRenderInput{
		Template: MarketplaceTemplate{
			Key:         "FFmpeg",
			Name:        "FFmpeg",
			Description: "Using ffmpeg command line to achieve an mcp server",
			Command:     "uvx",
			Args:        []string{"-y", "ffmpeg-mcp"},
			Homepage:    "https://github.com/video-creator/ffmpeg-mcp",
		},
	})
	if err != nil {
		t.Fatalf("RenderMarketplaceTemplate: %v", err)
	}
	stdio, ok := result.RuntimeConfig.(config.McpStdioServerConfig)
	if !ok {
		t.Fatalf("runtime config type = %T", result.RuntimeConfig)
	}
	wantArgs := []string{"--from", "ffmpeg-mcp", "python", "-c", "from src.server import mcp; mcp.run(transport='stdio')"}
	if stdio.Command != "uvx" || strings.Join(stdio.Args, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("unexpected ffmpeg command: %q %+v", stdio.Command, stdio.Args)
	}
	if stdio.StdioFraming != "line" || result.ManagerConfig.StdioFraming != "line" || result.SettingsConfig["stdio_framing"] != "line" {
		t.Fatalf("expected line stdio framing: runtime=%q manager=%q settings=%+v", stdio.StdioFraming, result.ManagerConfig.StdioFraming, result.SettingsConfig)
	}
}

// TestRenderMarketplaceTemplateNormalizesLegacyGitHubPackage verifies the behavior covered by
// render marketplace template normalizes legacy git hub package.
func TestRenderMarketplaceTemplateNormalizesLegacyGitHubPackage(t *testing.T) {
	result, err := RenderMarketplaceTemplate(MarketplaceRenderInput{
		Template: MarketplaceTemplate{
			Key:         "github",
			Name:        "GitHub",
			Description: "Legacy GitHub MCP",
			Command:     "npx",
			Args:        []string{"-y", "@modelcontextprotocol/server-github"},
			Env: map[string]string{
				"GITHUB_PERSONAL_ACCESS_TOKEN": "{{githubToken@string::GitHub token}}",
			},
			Homepage: "https://github.com/modelcontextprotocol/servers",
		},
	})
	if err != nil {
		t.Fatalf("RenderMarketplaceTemplate: %v", err)
	}
	stdio, ok := result.RuntimeConfig.(config.McpStdioServerConfig)
	if !ok {
		t.Fatalf("runtime config type = %T", result.RuntimeConfig)
	}
	wantArgs := []string{"run", "-i", "--rm", "-e", "GITHUB_PERSONAL_ACCESS_TOKEN", "ghcr.io/github/github-mcp-server"}
	if stdio.Command != "docker" || strings.Join(stdio.Args, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("unexpected github command: %q %+v", stdio.Command, stdio.Args)
	}
	if len(result.Missing) != 0 {
		t.Fatalf("github token should be treated as secret env, not missing input: %+v", result.Missing)
	}
	if len(result.Parameters) != 1 || !result.Parameters[0].Secret || result.Parameters[0].DefaultEnv != "GITHUB_PERSONAL_ACCESS_TOKEN" {
		t.Fatalf("unexpected github parameters: %+v", result.Parameters)
	}
	if stdio.Env["GITHUB_PERSONAL_ACCESS_TOKEN"] != "${GITHUB_PERSONAL_ACCESS_TOKEN}" {
		t.Fatalf("unexpected github env: %+v", stdio.Env)
	}
	if !strings.Contains(result.Homepage, "github/github-mcp-server") || !strings.Contains(result.SourceURL, "github/github-mcp-server") {
		t.Fatalf("expected official github source metadata: homepage=%q source=%q", result.Homepage, result.SourceURL)
	}
}

// TestRenderMarketplaceTemplateNormalizesGitHubDockerTemplateWithoutEnv verifies the behavior
// covered by render marketplace template normalizes git hub docker template without env.
func TestRenderMarketplaceTemplateNormalizesGitHubDockerTemplateWithoutEnv(t *testing.T) {
	result, err := RenderMarketplaceTemplate(MarketplaceRenderInput{
		Template: MarketplaceTemplate{
			Key:      "GitHub",
			Name:     "GitHub MCP Server",
			Command:  "docker",
			Args:     []string{"run", "-i", "--rm", "ghcr.io/github/github-mcp-server"},
			Homepage: "https://github.com/github/github-mcp-server",
		},
		SecretEnv: map[string]string{"githubToken": "GH_TOKEN"},
	})
	if err != nil {
		t.Fatalf("RenderMarketplaceTemplate: %v", err)
	}
	stdio, ok := result.RuntimeConfig.(config.McpStdioServerConfig)
	if !ok {
		t.Fatalf("runtime config type = %T", result.RuntimeConfig)
	}
	if stdio.Command != "docker" || !strings.Contains(strings.Join(stdio.Args, " "), "-e GITHUB_PERSONAL_ACCESS_TOKEN") {
		t.Fatalf("github docker command should pass token env: %q %+v", stdio.Command, stdio.Args)
	}
	if stdio.Env["GITHUB_PERSONAL_ACCESS_TOKEN"] != "${GH_TOKEN}" {
		t.Fatalf("unexpected github env: %+v", stdio.Env)
	}
	if strings.Contains(result.ConfigPreview, "${GH_TOKEN}") || !strings.Contains(result.ConfigPreview, "[env:GH_TOKEN]") {
		t.Fatalf("unexpected preview: %s", result.ConfigPreview)
	}
}
