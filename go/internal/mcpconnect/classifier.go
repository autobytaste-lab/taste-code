// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpconnect

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// BuildProposal builds the data needed by proposal.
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

// isGitHubRepoURL implements the is git hub repo url operation.
func isGitHubRepoURL(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	if host != "github.com" {
		return false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	return len(parts) >= 2 && parts[0] != "" && parts[1] != ""
}

// githubProposal implements the github proposal operation.
func githubProposal(source string, u *url.URL) Proposal {
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	repo := parts[0] + "/" + strings.TrimSuffix(parts[1], "/Users/dev/autobytaste/taste-code/.git")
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

// docsProposal implements the docs proposal operation.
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

// findRemoteMCPEndpoint implements the find remote mcp endpoint operation.
func findRemoteMCPEndpoint(text string) string {
	re := regexp.MustCompile(`https://[^\s"'<>]+/(?:mcp|sse)(?:/)?`)
	return strings.TrimRight(re.FindString(text), "`.,)")
}

// looksLocalOnly implements the looks local only operation.
func looksLocalOnly(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "npx ") || strings.Contains(lower, "uvx ") || strings.Contains(lower, "docker run") || strings.Contains(lower, "stdio")
}

// authFromDocs implements the auth from docs operation.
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

// displayNameForEndpoint implements the display name for endpoint operation.
func displayNameForEndpoint(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Hostname() == "" {
		return "MCP: remote endpoint"
	}
	return "MCP: " + parsed.Hostname()
}
