package mcpprovider

import (
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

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
	if result.SettingsConfig["command"] != "npx" {
		t.Fatalf("unexpected settings config: %+v", result.SettingsConfig)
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
