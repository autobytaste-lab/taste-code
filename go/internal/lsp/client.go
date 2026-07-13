// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// LspAction enum and Client launches a language-server subprocess (gopls, typescript-language-server) via stdio JSON-RPC to request diagnostics, hover info, definitions, references, symbols.
package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultStaleTTLSeconds is the default stale server TTL: 30 minutes.
	DefaultStaleTTLSeconds = 1800
)

// LspAction represents a supported LSP action.
type LspAction string

const (
	LspActionDiagnostics LspAction = "diagnostics"
	LspActionHover       LspAction = "hover"
	LspActionDefinition  LspAction = "definition"
	LspActionReferences  LspAction = "references"
	LspActionCompletion  LspAction = "completion"
	LspActionSymbols     LspAction = "symbols"
	LspActionFormat      LspAction = "format"
)

// LspActionFromString parses a string into an LspAction, supporting aliases.
func LspActionFromString(s string) (LspAction, bool) {
	switch s {
	case "diagnostics":
		return LspActionDiagnostics, true
	case "hover":
		return LspActionHover, true
	case "definition", "goto_definition":
		return LspActionDefinition, true
	case "references", "find_references":
		return LspActionReferences, true
	case "completion", "completions":
		return LspActionCompletion, true
	case "symbols", "document_symbols":
		return LspActionSymbols, true
	case "format", "formatting":
		return LspActionFormat, true
	default:
		return "", false
	}
}

// LspDiagnostic represents a diagnostic from an LSP server.
type LspDiagnostic struct {
	Path      string  `json:"path"`
	Line      int     `json:"line"`
	Character int     `json:"character"`
	Severity  string  `json:"severity"`
	Message   string  `json:"message"`
	Source    *string `json:"source,omitempty"`
}

// LspLocation represents a location in a file.
type LspLocation struct {
	Path         string  `json:"path"`
	Line         int     `json:"line"`
	Character    int     `json:"character"`
	EndLine      *int    `json:"end_line,omitempty"`
	EndCharacter *int    `json:"end_character,omitempty"`
	Preview      *string `json:"preview,omitempty"`
}

// LspHoverResult represents a hover result from an LSP server.
type LspHoverResult struct {
	Content  string  `json:"content"`
	Language *string `json:"language,omitempty"`
}

// LspCompletionItem represents a completion item from an LSP server.
type LspCompletionItem struct {
	Label      string  `json:"label"`
	Kind       *string `json:"kind,omitempty"`
	Detail     *string `json:"detail,omitempty"`
	InsertText *string `json:"insert_text,omitempty"`
}

// LspSymbol represents a document symbol from an LSP server.
type LspSymbol struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Character int    `json:"character"`
}

// LspServerStatus represents the status of an LSP server.
type LspServerStatus string

const (
	LspServerStatusConnected    LspServerStatus = "connected"
	LspServerStatusDisconnected LspServerStatus = "disconnected"
	LspServerStatusStarting     LspServerStatus = "starting"
	LspServerStatusError        LspServerStatus = "error"
)

// LspServerState represents the state of a registered LSP server.
type LspServerState struct {
	Language        string          `json:"language"`
	Status          LspServerStatus `json:"status"`
	RootPath        *string         `json:"root_path,omitempty"`
	CommandPath     string          `json:"command_path,omitempty"`
	CommandArgs     []string        `json:"command_args,omitempty"`
	Capabilities    []string        `json:"capabilities"`
	Diagnostics     []LspDiagnostic `json:"diagnostics"`
	RegisteredAt    int64           `json:"registered_at"`
	LastError       string          `json:"last_error,omitempty"`
	LastHealthCheck int64           `json:"last_health_check,omitempty"`
	RestartCount    int             `json:"restart_count,omitempty"`
}

// DispatchInvoker performs a live LSP request for a registered server.
type DispatchInvoker func(ctx context.Context, server LspServerState, action LspAction, path string, line *int, character *int, query *string) (map[string]interface{}, error)

// LspRegistry manages registered LSP servers and dispatches actions.
type LspRegistry struct {
	mu      sync.Mutex
	servers map[string]*LspServerState
	invoker DispatchInvoker
}

// New creates a new LspRegistry.
func New() *LspRegistry {
	return &LspRegistry{
		servers: make(map[string]*LspServerState),
	}
}

// Register registers an LSP server for a language.
func (r *LspRegistry) Register(language string, status LspServerStatus, rootPath *string, capabilities []string) {
	r.RegisterWithCommand(language, status, rootPath, capabilities, "")
}

// RegisterWithCommand registers an LSP server with a command path for live dispatch.
func (r *LspRegistry) RegisterWithCommand(language string, status LspServerStatus, rootPath *string, capabilities []string, commandPath string) {
	r.RegisterWithCommandArgs(language, status, rootPath, capabilities, commandPath, []string{"--stdio"})
}

// RegisterWithCommandArgs registers an LSP server with explicit command arguments.
func (r *LspRegistry) RegisterWithCommandArgs(language string, status LspServerStatus, rootPath *string, capabilities []string, commandPath string, commandArgs []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := nowSeconds()
	lastHealth := int64(0)
	if status == LspServerStatusConnected {
		lastHealth = now
	}
	r.servers[language] = &LspServerState{
		Language:        language,
		Status:          status,
		RootPath:        rootPath,
		CommandPath:     commandPath,
		CommandArgs:     append([]string(nil), commandArgs...),
		Capabilities:    capabilities,
		Diagnostics:     nil,
		RegisteredAt:    now,
		LastHealthCheck: lastHealth,
	}
}

// SetInvoker installs the live dispatch function used by servers with CommandPath.
func (r *LspRegistry) SetInvoker(invoker DispatchInvoker) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.invoker = invoker
}

// EvictStale evicts servers that have been disconnected or in error state
// longer than ttlSeconds. Returns the number of servers evicted.
func (r *LspRegistry) EvictStale(ttlSeconds int64) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := nowSeconds()
	before := len(r.servers)
	for lang, server := range r.servers {
		if server.Status == LspServerStatusConnected || server.Status == LspServerStatusStarting {
			continue
		}
		if now-server.RegisteredAt < ttlSeconds {
			continue
		}
		delete(r.servers, lang)
	}
	return before - len(r.servers)
}

// EvictStaleDefault evicts servers based on the default stale TTL.
func (r *LspRegistry) EvictStaleDefault() int {
	return r.EvictStale(DefaultStaleTTLSeconds)
}

// Get returns the server state for a language, or nil if not found.
func (r *LspRegistry) Get(language string) *LspServerState {
	r.mu.Lock()
	defer r.mu.Unlock()
	server := r.servers[language]
	if server == nil {
		return nil
	}
	copied := copyServerState(server)
	return &copied
}

// FindServerForPath finds the appropriate server for a file path based on extension.
func (r *LspRegistry) FindServerForPath(path string) *LspServerState {
	ext := filepath.Ext(path)
	if ext == "" {
		return nil
	}
	ext = ext[1:] // strip leading dot

	language := extToLanguage(ext)
	if language == "" {
		return nil
	}

	return r.Get(language)
}

// ListServers returns all registered servers.
func (r *LspRegistry) ListServers() []*LspServerState {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]*LspServerState, 0, len(r.servers))
	for _, s := range r.servers {
		copied := copyServerState(s)
		result = append(result, &copied)
	}
	return result
}

// MarkHealthy updates live health metadata for a server.
func (r *LspRegistry) MarkHealthy(language string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	server, ok := r.servers[language]
	if !ok {
		return fmt.Errorf("LSP server not found for language: %s", language)
	}
	server.Status = LspServerStatusConnected
	server.LastError = ""
	server.LastHealthCheck = nowSeconds()
	return nil
}

// MarkError records the latest server error and marks the server unhealthy.
func (r *LspRegistry) MarkError(language string, err error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	server, ok := r.servers[language]
	if !ok {
		return fmt.Errorf("LSP server not found for language: %s", language)
	}
	server.Status = LspServerStatusError
	if err != nil {
		server.LastError = err.Error()
	}
	return nil
}

// MarkRestarted records a restart/reset event for a server.
func (r *LspRegistry) MarkRestarted(language string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	server, ok := r.servers[language]
	if !ok {
		return fmt.Errorf("LSP server not found for language: %s", language)
	}
	server.Status = LspServerStatusConnected
	server.Diagnostics = nil
	server.LastError = ""
	server.LastHealthCheck = nowSeconds()
	server.RestartCount++
	return nil
}

// AddDiagnostics adds diagnostics to a server.
func (r *LspRegistry) AddDiagnostics(language string, diagnostics []LspDiagnostic) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	server, ok := r.servers[language]
	if !ok {
		return fmt.Errorf("LSP server not found for language: %s", language)
	}
	server.Diagnostics = append(server.Diagnostics, diagnostics...)
	return nil
}

// ReplaceDiagnostics replaces diagnostics for a single path on a server.
func (r *LspRegistry) ReplaceDiagnostics(language string, path string, diagnostics []LspDiagnostic) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	server, ok := r.servers[language]
	if !ok {
		return fmt.Errorf("LSP server not found for language: %s", language)
	}
	filtered := server.Diagnostics[:0]
	for _, d := range server.Diagnostics {
		if d.Path != path {
			filtered = append(filtered, d)
		}
	}
	server.Diagnostics = append(filtered, diagnostics...)
	return nil
}

// GetDiagnostics returns diagnostics for a specific file path across all servers.
func (r *LspRegistry) GetDiagnostics(path string) []LspDiagnostic {
	r.mu.Lock()
	defer r.mu.Unlock()
	var result []LspDiagnostic
	for _, server := range r.servers {
		for _, d := range server.Diagnostics {
			if d.Path == path {
				result = append(result, d)
			}
		}
	}
	return result
}

// ClearDiagnostics clears diagnostics for a language server.
func (r *LspRegistry) ClearDiagnostics(language string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	server, ok := r.servers[language]
	if !ok {
		return fmt.Errorf("LSP server not found for language: %s", language)
	}
	server.Diagnostics = nil
	return nil
}

// Disconnect removes a server from the registry and returns its state.
func (r *LspRegistry) Disconnect(language string) *LspServerState {
	r.mu.Lock()
	defer r.mu.Unlock()
	server := r.servers[language]
	if server != nil {
		delete(r.servers, language)
	}
	return server
}

// Len returns the number of registered servers.
func (r *LspRegistry) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.servers)
}

// IsEmpty returns true if no servers are registered.
func (r *LspRegistry) IsEmpty() bool {
	return r.Len() == 0
}

// Dispatch dispatches an LSP action and returns a structured result.
func (r *LspRegistry) Dispatch(action string, path *string, line *int, character *int, query *string) (map[string]interface{}, error) {
	lspAction, ok := LspActionFromString(action)
	if !ok {
		return nil, fmt.Errorf("unknown LSP action: %s", action)
	}

	// For diagnostics, we can check existing cached diagnostics
	if lspAction == LspActionDiagnostics {
		if path != nil {
			server := r.FindServerForPath(*path)
			if server != nil && server.Status == LspServerStatusConnected && server.CommandPath != "" {
				r.mu.Lock()
				invoker := r.invoker
				r.mu.Unlock()
				if invoker != nil {
					return invoker(context.Background(), *server, lspAction, *path, line, character, query)
				}
			}
			diags := r.GetDiagnostics(*path)
			return map[string]interface{}{
				"action":      "diagnostics",
				"path":        *path,
				"diagnostics": diags,
				"count":       len(diags),
			}, nil
		}
		// All diagnostics across all servers
		var allDiags []LspDiagnostic
		r.mu.Lock()
		for _, server := range r.servers {
			allDiags = append(allDiags, server.Diagnostics...)
		}
		r.mu.Unlock()
		return map[string]interface{}{
			"action":      "diagnostics",
			"diagnostics": allDiags,
			"count":       len(allDiags),
		}, nil
	}

	// For other actions, we need a connected server for the given file
	if path == nil {
		return nil, fmt.Errorf("path is required for this LSP action")
	}

	server := r.FindServerForPath(*path)
	if server == nil {
		return nil, fmt.Errorf("no LSP server available for path: %s", *path)
	}

	if server.Status != LspServerStatusConnected {
		return nil, fmt.Errorf("LSP server for '%s' is not connected (status: %s)", server.Language, server.Status)
	}

	r.mu.Lock()
	invoker := r.invoker
	r.mu.Unlock()
	if server.CommandPath != "" && invoker != nil {
		return invoker(context.Background(), *server, lspAction, *path, line, character, query)
	}

	// Compatibility fallback for tests or manually registered servers that only
	// track cached state and do not have a command configured.
	result := map[string]interface{}{
		"action":   action,
		"path":     *path,
		"language": server.Language,
		"status":   "dispatched",
		"message":  fmt.Sprintf("LSP %s dispatched to %s server", action, server.Language),
	}
	if line != nil {
		result["line"] = *line
	}
	if character != nil {
		result["character"] = *character
	}

	return result, nil
}

// extToLanguage maps a file extension to an LSP language identifier.
func extToLanguage(ext string) string {
	switch ext {
	case "rs":
		return "rust"
	case "ts", "tsx":
		return "typescript"
	case "js", "jsx":
		return "javascript"
	case "py":
		return "python"
	case "go":
		return "go"
	case "java":
		return "java"
	case "c", "h":
		return "c"
	case "cpp", "hpp", "cc":
		return "cpp"
	case "rb":
		return "ruby"
	case "lua":
		return "lua"
	default:
		return ""
	}
}

// DiagnosticsFromPublishParams converts a textDocument/publishDiagnostics payload
// into registry diagnostics.
func DiagnosticsFromPublishParams(params interface{}) (string, []LspDiagnostic, error) {
	data, err := json.Marshal(params)
	if err != nil {
		return "", nil, fmt.Errorf("marshal diagnostics params: %w", err)
	}
	var payload struct {
		URI         string `json:"uri"`
		Diagnostics []struct {
			Range struct {
				Start struct {
					Line      int `json:"line"`
					Character int `json:"character"`
				} `json:"start"`
			} `json:"range"`
			Severity int    `json:"severity"`
			Message  string `json:"message"`
			Source   string `json:"source"`
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", nil, fmt.Errorf("decode diagnostics params: %w", err)
	}
	path := pathFromURI(payload.URI)
	if path == "" {
		return "", nil, fmt.Errorf("diagnostics payload missing file URI")
	}
	diagnostics := make([]LspDiagnostic, 0, len(payload.Diagnostics))
	for _, item := range payload.Diagnostics {
		var source *string
		if item.Source != "" {
			value := item.Source
			source = &value
		}
		diagnostics = append(diagnostics, LspDiagnostic{
			Path:      path,
			Line:      item.Range.Start.Line + 1,
			Character: item.Range.Start.Character,
			Severity:  severityName(item.Severity),
			Message:   item.Message,
			Source:    source,
		})
	}
	return path, diagnostics, nil
}

// pathFromURI implements the path from uri operation.
func pathFromURI(uri string) string {
	if uri == "" {
		return ""
	}
	parsed, err := url.Parse(uri)
	if err != nil || parsed.Scheme != "file" {
		return uri
	}
	path, err := url.PathUnescape(parsed.Path)
	if err != nil {
		path = parsed.Path
	}
	if parsed.Host != "" && !strings.HasPrefix(path, string(filepath.Separator)) {
		return parsed.Host + string(filepath.Separator) + path
	}
	return filepath.FromSlash(path)
}

// severityName implements the severity name operation.
func severityName(severity int) string {
	switch severity {
	case 1:
		return "error"
	case 2:
		return "warning"
	case 3:
		return "info"
	case 4:
		return "hint"
	default:
		return "unknown"
	}
}

// nowSeconds implements the now seconds operation.
func nowSeconds() int64 {
	return time.Now().Unix()
}

// copyServerState implements the copy server state operation.
func copyServerState(server *LspServerState) LspServerState {
	copied := *server
	if server.Capabilities != nil {
		copied.Capabilities = append([]string(nil), server.Capabilities...)
	}
	if server.CommandArgs != nil {
		copied.CommandArgs = append([]string(nil), server.CommandArgs...)
	}
	if server.Diagnostics != nil {
		copied.Diagnostics = append([]LspDiagnostic(nil), server.Diagnostics...)
	}
	return copied
}

// String returns the string representation of LspServerStatus.
func (s LspServerStatus) String() string {
	return string(s)
}
