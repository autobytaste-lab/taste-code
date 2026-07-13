// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpconnect

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
)

type ServiceConfig struct {
	SettingsPath string
	RegistryPath string
	Registry     *Registry
	Tester       ConnectionTester
}

type Service struct {
	mu        sync.Mutex
	settings  string
	registry  *Registry
	tester    ConnectionTester
	proposals map[string]Proposal
}

type ConnectionTester interface {
	Test(serverKey string) ConnectionResult
}

type ConnectionResult struct {
	Status        ClientStatus
	Message       string
	ToolCount     int
	ResourceCount int
	MissingEnv    []string
}

type ManagerTester struct {
	manager *mcppkg.McpServerManager
}

// NewManagerTester constructs and returns manager tester.
func NewManagerTester(manager *mcppkg.McpServerManager) *ManagerTester {
	return &ManagerTester{manager: manager}
}

// ManagerTester.Test verifies the behavior covered by test for the ManagerTester receiver.
func (t *ManagerTester) Test(serverKey string) ConnectionResult {
	if t == nil || t.manager == nil {
		return ConnectionResult{Status: StatusFailed, Message: "MCP manager is not configured"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resolved, ok := t.manager.ResolveServerName(serverKey)
	if !ok {
		return ConnectionResult{Status: StatusFailed, Message: "MCP server is not configured: " + serverKey}
	}
	tools, err := t.manager.DiscoverToolsForServer(ctx, resolved)
	if err != nil {
		missing := missingEnvVarsFromError(err.Error())
		if len(missing) > 0 {
			return ConnectionResult{Status: StatusMissingCredentials, Message: err.Error(), MissingEnv: missing}
		}
		if strings.Contains(strings.ToLower(err.Error()), "oauth") {
			return ConnectionResult{Status: StatusNeedsAuth, Message: err.Error()}
		}
		return ConnectionResult{Status: StatusFailed, Message: err.Error()}
	}
	toolCount := 0
	for _, tool := range tools {
		if tool.ServerName == resolved {
			toolCount++
		}
	}
	resourceCount := 0
	if resources, err := t.manager.ListResources(ctx, resolved); err == nil && resources != nil {
		resourceCount = len(resources.Resources)
	}
	return ConnectionResult{Status: StatusConnected, Message: "connected", ToolCount: toolCount, ResourceCount: resourceCount}
}

// missingEnvVarsFromError implements the missing env vars from error operation.
func missingEnvVarsFromError(message string) []string {
	re := regexp.MustCompile(`\$\{?([A-Z][A-Z0-9_]{2,})\}?`)
	seen := map[string]bool{}
	var out []string
	for _, match := range re.FindAllStringSubmatch(message, -1) {
		if len(match) < 2 || seen[match[1]] {
			continue
		}
		seen[match[1]] = true
		out = append(out, match[1])
	}
	return out
}

// NewService constructs and returns service.
func NewService(cfg ServiceConfig) *Service {
	registry := cfg.Registry
	if registry == nil {
		registry = NewRegistry(cfg.RegistryPath)
	}
	return &Service{
		settings:  cfg.SettingsPath,
		registry:  registry,
		tester:    cfg.Tester,
		proposals: map[string]Proposal{},
	}
}

// Service.Propose implements the propose operation for the Service receiver.
func (s *Service) Propose(input ProposalInput) (Proposal, string, error) {
	proposal, err := BuildProposal(input)
	if err != nil {
		return Proposal{}, "", err
	}
	token := randomToken()
	s.mu.Lock()
	s.proposals[token] = proposal
	s.mu.Unlock()
	return proposal, token, nil
}

// Service.Confirm implements the confirm operation for the Service receiver.
func (s *Service) Confirm(token string) (ClientEntry, error) {
	s.mu.Lock()
	proposal, ok := s.proposals[token]
	if ok {
		delete(s.proposals, token)
	}
	s.mu.Unlock()
	if !ok {
		return ClientEntry{}, fmt.Errorf("unknown or expired MCP Connect confirmation token")
	}
	if _, err := config.UpsertGlobalMCPServer(s.settings, proposal.ServerKey, proposal.serverConfigMap()); err != nil {
		return ClientEntry{}, err
	}
	return s.registry.Upsert(EntryFromProposal(proposal))
}

// Service.Connect implements the connect operation for the Service receiver.
func (s *Service) Connect(id string) (ClientEntry, error) {
	entry, ok, err := s.registry.Get(id)
	if err != nil {
		return ClientEntry{}, err
	}
	if !ok {
		return ClientEntry{}, fmt.Errorf("unknown MCP client %q", id)
	}
	entry.Status = StatusConnecting
	if _, err := s.registry.Upsert(entry); err != nil {
		return ClientEntry{}, err
	}
	result := ConnectionResult{Status: StatusFailed, Message: "no connection tester configured"}
	if s.tester != nil {
		result = s.tester.Test(entry.ServerKey)
	}
	message := result.Message
	if len(result.MissingEnv) > 0 {
		message = "Missing credentials: " + strings.Join(result.MissingEnv, ", ")
		result.Status = StatusMissingCredentials
	}
	return s.registry.MarkTested(entry.ID, result.Status, message, result.ToolCount, result.ResourceCount)
}

// ServerConfigFromEntry implements the server config from entry operation.
func ServerConfigFromEntry(entry ClientEntry) (mcppkg.ServerConfig, bool) {
	serverKey := strings.TrimSpace(entry.ServerKey)
	if serverKey == "" {
		return mcppkg.ServerConfig{}, false
	}
	if len(entry.ServerConfig) > 0 {
		cfg := mcppkg.ServerConfig{Name: serverKey}
		cfg.Transport = firstEntryString(entry.ServerConfig, "type", "transport")
		cfg.Command = firstEntryString(entry.ServerConfig, "command")
		cfg.Args = entryStringSlice(entry.ServerConfig["args"])
		cfg.Env = entryStringMap(entry.ServerConfig["env"])
		cfg.StdioFraming = firstEntryString(entry.ServerConfig, "stdio_framing", "stdioFraming")
		cfg.URL = firstEntryString(entry.ServerConfig, "url")
		cfg.Headers = entryStringMap(entry.ServerConfig["headers"])
		cfg.HeadersHelper = firstEntryString(entry.ServerConfig, "headers_helper", "headersHelper")
		if strings.TrimSpace(cfg.Transport) == "" {
			if strings.TrimSpace(cfg.URL) != "" {
				cfg.Transport = "http"
			} else {
				cfg.Transport = "stdio"
			}
		}
		return cfg, true
	}
	if cfg, ok := serverConfigFromTransportSummary(serverKey, entry.TransportSummary); ok {
		return cfg, true
	}
	return mcppkg.ServerConfig{}, false
}

// Proposal.serverConfigMap implements the server config map operation for the Proposal receiver.
func (p Proposal) serverConfigMap() map[string]any {
	out := map[string]any{"type": p.Transport.Type}
	if p.Transport.URL != "" {
		out["url"] = p.Transport.URL
	}
	if p.Transport.Command != "" {
		out["command"] = p.Transport.Command
	}
	if len(p.Transport.Args) > 0 {
		out["args"] = p.Transport.Args
	}
	if p.Transport.HeadersHelper != "" {
		out["headers_helper"] = p.Transport.HeadersHelper
	}
	if len(p.Transport.Headers) > 0 {
		out["headers"] = p.Transport.Headers
	}
	return out
}

// serverConfigFromTransportSummary implements the server config from transport summary operation.
func serverConfigFromTransportSummary(serverKey, summary string) (mcppkg.ServerConfig, bool) {
	fields := strings.Fields(strings.TrimSpace(summary))
	if len(fields) == 0 {
		return mcppkg.ServerConfig{}, false
	}
	transport := strings.ToLower(strings.TrimSpace(fields[0]))
	if transport == "" {
		return mcppkg.ServerConfig{}, false
	}
	cfg := mcppkg.ServerConfig{Name: serverKey, Transport: transport}
	switch transport {
	case "http", "sse", "streamable_http", "websocket", "ws":
		if len(fields) < 2 || strings.TrimSpace(fields[1]) == "" {
			return mcppkg.ServerConfig{}, false
		}
		cfg.URL = strings.TrimSpace(fields[1])
		if transport == "ws" {
			cfg.Transport = "websocket"
		}
	case "stdio":
		if len(fields) < 2 || strings.TrimSpace(fields[1]) == "" {
			return mcppkg.ServerConfig{}, false
		}
		cfg.Command = strings.TrimSpace(fields[1])
		if len(fields) > 2 {
			cfg.Args = append([]string(nil), fields[2:]...)
		}
	default:
		return mcppkg.ServerConfig{}, false
	}
	return cfg, true
}

// firstEntryString implements the first entry string operation.
func firstEntryString(values map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key]; ok {
			if text, ok := value.(string); ok {
				return strings.TrimSpace(text)
			}
		}
	}
	return ""
}

// entryStringSlice implements the entry string slice operation.
func entryStringSlice(value any) []string {
	switch v := value.(type) {
	case []string:
		return append([]string(nil), v...)
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			text, ok := item.(string)
			if !ok {
				continue
			}
			out = append(out, text)
		}
		return out
	default:
		return nil
	}
}

// entryStringMap implements the entry string map operation.
func entryStringMap(value any) map[string]string {
	switch v := value.(type) {
	case map[string]string:
		out := make(map[string]string, len(v))
		for key, item := range v {
			if strings.TrimSpace(key) != "" {
				out[key] = item
			}
		}
		return out
	case map[string]any:
		out := make(map[string]string, len(v))
		for key, item := range v {
			text, ok := item.(string)
			if !ok || strings.TrimSpace(key) == "" {
				continue
			}
			out[key] = text
		}
		return out
	default:
		return nil
	}
}

// randomToken implements the random token operation.
func randomToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return stableID("token-", fmt.Sprint(len(b)))
	}
	return hex.EncodeToString(b[:])
}
