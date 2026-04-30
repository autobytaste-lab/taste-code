// LspAction enum and Client launches a language-server subprocess (gopls, typescript-language-server) via stdio JSON-RPC to request diagnostics, hover info, definitions, references, symbols.
package lsp

import (
	"context"
	"fmt"
	"path/filepath"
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
	Language     string          `json:"language"`
	Status       LspServerStatus `json:"status"`
	RootPath     *string         `json:"root_path,omitempty"`
	CommandPath  string          `json:"command_path,omitempty"`
	CommandArgs  []string        `json:"command_args,omitempty"`
	Capabilities []string        `json:"capabilities"`
	Diagnostics  []LspDiagnostic `json:"diagnostics"`
	RegisteredAt int64           `json:"registered_at"`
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
	r.servers[language] = &LspServerState{
		Language:     language,
		Status:       status,
		RootPath:     rootPath,
		CommandPath:  commandPath,
		CommandArgs:  append([]string(nil), commandArgs...),
		Capabilities: capabilities,
		Diagnostics:  nil,
		RegisteredAt: nowSeconds(),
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

func nowSeconds() int64 {
	return time.Now().Unix()
}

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
