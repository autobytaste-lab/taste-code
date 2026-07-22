// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Web, static test executor, and live LSP adapters used by toolExecutor.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/lsp"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// toolExecutor.handleWebFetch implements the handle web fetch operation for the toolExecutor receiver.
func (t *toolExecutor) handleWebFetch(ctx context.Context, input string) (string, error) {
	var params struct {
		URL    string `json:"url"`
		Prompt string `json:"prompt,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		parts := strings.SplitN(input, "\n", 2)
		params.URL = strings.TrimSpace(parts[0])
	}
	url := strings.TrimSpace(params.URL)
	if url == "" {
		return "", fmt.Errorf("web_fetch requires a URL")
	}
	result, err := tools.FetchURL(url, 30*time.Second)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// toolExecutor.handleTaskCreate implements the handle task create operation for the
// toolExecutor receiver.
func (t *toolExecutor) handleTaskCreate(input string) (string, error) {
	var pkt tools.TaskPacket
	if err := json.Unmarshal([]byte(input), &pkt); err != nil {
		return "", fmt.Errorf("invalid task packet: %w", err)
	}
	id, err := tools.NewManager("").CreateTask(pkt)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Created task: %s", id), nil
}

// toolExecutor.handleTaskGet implements the handle task get operation for the toolExecutor receiver.
func (t *toolExecutor) handleTaskGet(input string) (string, error) {
	id := strings.TrimSpace(input)
	task, err := tools.NewManager("").GetTask(id)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Task %s: status=%s", task.ID, task.Status), nil
}

// toolExecutor.handleTaskList implements the handle task list operation for the toolExecutor receiver.
func (t *toolExecutor) handleTaskList() (string, error) {
	tasks, err := tools.NewManager("").ListTasks()
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, t := range tasks {
		sb.WriteString(fmt.Sprintf("%s: %s\n", t.ID, t.Status))
	}
	return sb.String(), nil
}

// ToolHandlerFunc is a function that handles a tool call with JSON input and returns output or error.
type ToolHandlerFunc func(input string) (string, error)

// StaticToolExecutor is a test-friendly tool executor that allows registering custom handlers.
type StaticToolExecutor struct {
	handlers map[string]ToolHandlerFunc
}

// NewStaticToolExecutor creates a new empty static tool executor for testing.
func NewStaticToolExecutor() *StaticToolExecutor {
	return &StaticToolExecutor{
		handlers: make(map[string]ToolHandlerFunc),
	}
}

// Register adds a handler for the given tool name. Returns self for chaining.
func (e *StaticToolExecutor) Register(name string, handler ToolHandlerFunc) *StaticToolExecutor {
	e.handlers[name] = handler
	return e
}

// Execute dispatches to a registered handler or returns an error if unknown.
func (e *StaticToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	handler, ok := e.handlers[toolName]
	if !ok {
		return "", fmt.Errorf("unknown tool: %s", toolName)
	}
	return handler(input)
}

var _ ToolExecutor = (*StaticToolExecutor)(nil) // compile-time check

// Global LSP registry — mirrors Rust's static LspRegistry.
var lspRegistry = lsp.New()
var liveLSPClients sync.Map

// init performs package initialization before normal execution starts.
func init() {
	lspRegistry.SetInvoker(invokeLiveLSP)
}

// GetLspRegistry returns the global LSP registry for testing.
func GetLspRegistry() *lsp.LspRegistry {
	return lspRegistry
}

// invokeLiveLSP implements the invoke live lsp operation.
func invokeLiveLSP(ctx context.Context, server lsp.LspServerState, action lsp.LspAction, path string, line *int, character *int, query *string) (map[string]interface{}, error) {
	client := getLiveLSPClient(server)
	client.SetNotificationHandler(func(method string, params interface{}) {
		if method != "textDocument/publishDiagnostics" {
			return
		}
		diagPath, diagnostics, err := lsp.DiagnosticsFromPublishParams(params)
		if err != nil {
			return
		}
		_ = lspRegistry.ReplaceDiagnostics(server.Language, diagPath, diagnostics)
	})
	l := 1
	if line != nil {
		l = *line
	}
	c := 0
	if character != nil {
		c = *character
	}

	var result interface{}
	var err error
	switch action {
	case lsp.LspActionSymbols:
		q := ""
		if query != nil {
			q = *query
		}
		values, callErr := client.Symbols(ctx, path, q)
		err = callErr
		result = values
	case lsp.LspActionReferences:
		values, callErr := client.References(ctx, path, l, c)
		err = callErr
		result = values
	case lsp.LspActionDiagnostics:
		values, callErr := client.Diagnostics(ctx, path)
		err = callErr
		result = values
	case lsp.LspActionDefinition:
		values, callErr := client.Definition(ctx, path, l, c)
		err = callErr
		result = values
	case lsp.LspActionHover:
		value, callErr := client.Hover(ctx, path, l, c)
		err = callErr
		result = value
	case lsp.LspActionCompletion:
		values, callErr := client.Completion(ctx, path, l, c)
		err = callErr
		result = values
	case lsp.LspActionFormat:
		values, callErr := client.Format(ctx, path)
		err = callErr
		result = values
	default:
		return nil, fmt.Errorf("unsupported live LSP action: %s", action)
	}
	if err != nil {
		_ = lspRegistry.MarkError(server.Language, err)
		closeLiveLSPClient(server)
		return nil, err
	}
	_ = lspRegistry.MarkHealthy(server.Language)

	out := map[string]interface{}{
		"action":       string(action),
		"path":         path,
		"language":     server.Language,
		"status":       "ok",
		"command_path": server.CommandPath,
		"result":       result,
	}
	if line != nil {
		out["line"] = *line
	}
	if character != nil {
		out["character"] = *character
	}
	return out, nil
}

// getLiveLSPClient implements the get live lsp client operation.
func getLiveLSPClient(server lsp.LspServerState) *tools.LSPClient {
	key := liveLSPClientKey(server)
	if existing, ok := liveLSPClients.Load(key); ok {
		return existing.(*tools.LSPClient)
	}
	client := tools.NewPersistentLSPClientWithArgs(server.Language, server.CommandPath, server.CommandArgs)
	actual, _ := liveLSPClients.LoadOrStore(key, client)
	if actual != client {
		_ = client.Close()
	}
	return actual.(*tools.LSPClient)
}

// closeLiveLSPClient implements the close live lsp client operation.
func closeLiveLSPClient(server lsp.LspServerState) {
	key := liveLSPClientKey(server)
	if existing, ok := liveLSPClients.LoadAndDelete(key); ok {
		_ = existing.(*tools.LSPClient).Close()
	}
}

// CloseLiveLSPClients shuts down all pooled live language server clients.
func CloseLiveLSPClients() {
	liveLSPClients.Range(func(key interface{}, value interface{}) bool {
		liveLSPClients.Delete(key)
		_ = value.(*tools.LSPClient).Close()
		return true
	})
}

// LiveLSPClientCount returns the number of pooled live language server clients.
func LiveLSPClientCount() int {
	count := 0
	liveLSPClients.Range(func(key interface{}, value interface{}) bool {
		count++
		return true
	})
	return count
}

// liveLSPClientKey implements the live lsp client key operation.
func liveLSPClientKey(server lsp.LspServerState) string {
	root := ""
	if server.RootPath != nil {
		root = *server.RootPath
	}
	return strings.Join([]string{
		server.Language,
		root,
		server.CommandPath,
		strings.Join(server.CommandArgs, "\x1f"),
	}, "\x00")
}

// handleLSP dispatches an LSP tool call, matching Rust's lsp_client.rs dispatch.
func handleLSP(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid LSP input: %w", err)
	}

	action, ok := params["action"].(string)
	if !ok || action == "" {
		return "", fmt.Errorf("LSP action is required")
	}

	// Normalize alias to canonical action name, matching Rust behavior.
	if normalized, ok := lsp.LspActionFromString(action); ok {
		action = string(normalized)
	} else {
		return "", fmt.Errorf("unknown LSP action: %s", action)
	}

	var path *string
	if p, ok := params["path"].(string); ok && p != "" {
		path = &p
	}

	var line *int
	if l, ok := params["line"].(float64); ok {
		v := int(l)
		line = &v
	}

	var character *int
	if c, ok := params["character"].(float64); ok {
		v := int(c)
		character = &v
	}

	var query *string
	if q, ok := params["query"].(string); ok && q != "" {
		query = &q
	}

	result, err := lspRegistry.Dispatch(action, path, line, character, query)
	if err != nil {
		return "", err
	}

	return toJSON(result)
}

// handleWebSearch dispatches a web search request.
func (t *toolExecutor) handleWebSearch(ctx context.Context, input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid web_search input: %w", err)
	}

	query, _ := params["query"].(string)
	if query == "" {
		return "", fmt.Errorf("web_search requires a query")
	}

	var allowedDomains []string
	if ad, ok := params["allowed_domains"].([]interface{}); ok {
		for _, d := range ad {
			if s, ok := d.(string); ok {
				allowedDomains = append(allowedDomains, s)
			}
		}
	}

	var blockedDomains []string
	if bd, ok := params["blocked_domains"].([]interface{}); ok {
		for _, d := range bd {
			if s, ok := d.(string); ok {
				blockedDomains = append(blockedDomains, s)
			}
		}
	}

	output, err := tools.SearchWebOutput(tools.WebSearchInput{
		Query:          query,
		AllowedDomains: normalizeDomains(allowedDomains),
		BlockedDomains: normalizeDomains(blockedDomains),
	})
	if err != nil {
		return "", fmt.Errorf("web search failed: %w", err)
	}

	return toJSON(output)
}
