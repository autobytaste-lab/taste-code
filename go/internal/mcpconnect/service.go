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

func NewManagerTester(manager *mcppkg.McpServerManager) *ManagerTester {
	return &ManagerTester{manager: manager}
}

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
	tools, err := t.manager.DiscoverTools(ctx)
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

func randomToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return stableID("token-", fmt.Sprint(len(b)))
	}
	return hex.EncodeToString(b[:])
}
