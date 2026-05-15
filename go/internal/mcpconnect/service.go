package mcpconnect

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

type ServiceConfig struct {
	SettingsPath string
	RegistryPath string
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

func NewService(cfg ServiceConfig) *Service {
	return &Service{
		settings:  cfg.SettingsPath,
		registry:  NewRegistry(cfg.RegistryPath),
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
