// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpconnect

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

type ProposalIntent string

const (
	IntentGitHubRepository ProposalIntent = "github_repository"
	IntentRemoteDocs       ProposalIntent = "remote_docs"
)

type ClientStatus string

const (
	StatusNotConnected       ClientStatus = "Not connected"
	StatusConnecting         ClientStatus = "Connecting"
	StatusConnected          ClientStatus = "Connected"
	StatusNeedsAuth          ClientStatus = "Needs auth"
	StatusMissingCredentials ClientStatus = "Missing credentials"
	StatusFailed             ClientStatus = "Failed"
)

type TransportConfig struct {
	Type          string            `json:"type"`
	URL           string            `json:"url,omitempty"`
	Command       string            `json:"command,omitempty"`
	Args          []string          `json:"args,omitempty"`
	Headers       map[string]string `json:"headers,omitempty"`
	HeadersHelper string            `json:"headers_helper,omitempty"`
}

type AuthRequirement struct {
	Summary     string   `json:"summary"`
	EnvVars     []string `json:"envVars,omitempty"`
	OAuth       bool     `json:"oauth,omitempty"`
	Credentials bool     `json:"credentials,omitempty"`
}

type Proposal struct {
	ID               string          `json:"id"`
	PluginID         string          `json:"pluginId"`
	DisplayName      string          `json:"displayName"`
	SourceURL        string          `json:"sourceUrl"`
	Intent           ProposalIntent  `json:"intent"`
	ServerKey        string          `json:"serverKey"`
	SettingsTarget   string          `json:"settingsTarget"`
	Transport        TransportConfig `json:"transport"`
	TransportSummary string          `json:"transportSummary"`
	Auth             AuthRequirement `json:"auth"`
	ConfigPreview    string          `json:"configPreview"`
	ActionLabel      string          `json:"actionLabel"`
	Status           ClientStatus    `json:"status"`
}

type ProposalInput struct {
	SourceURL string
	PageText  string
}

// stableID implements the stable id operation.
func stableID(prefix, value string) string {
	s := strings.ToLower(strings.TrimSpace(value))
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.Trim(s, "/")
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	clean := strings.Trim(b.String(), "-")
	if clean == "" {
		clean = "client"
	}
	return prefix + clean
}

// redactedJSON implements the redacted json operation.
func redactedJSON(value any) string {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
	out := strings.TrimRight(buf.String(), "\n")
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`gh[pousr]_[A-Za-z0-9_]+`),
		regexp.MustCompile(`Bearer\s+[A-Za-z0-9._\-]+`),
		regexp.MustCompile(`(?i)(api[_-]?key|token|secret)\s*[:=]\s*[^
,}\"]+`),
	}
	for _, pattern := range patterns {
		out = pattern.ReplaceAllString(out, `<redacted>`)
	}
	return out
}

// normalizeURL implements the normalize url operation.
func normalizeURL(raw string) (string, *url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil, fmt.Errorf("source URL is required")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", nil, fmt.Errorf("unsupported URL %q: include https://", raw)
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return "", nil, fmt.Errorf("unsupported URL scheme %q", parsed.Scheme)
	}
	parsed.Fragment = ""
	return parsed.String(), parsed, nil
}
