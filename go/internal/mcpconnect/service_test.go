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
