// LSPClient dispatches requests to a language server via stdio JSON-RPC for symbols/references/diagnostics/hover/definition queries, enabling IDE-level code intelligence during tool execution.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

// LSPAction represents an LSP client operation.
type LSPAction string

const (
	ActionSymbols   LSPAction = "symbols"
	ActionReferences LSPAction = "references"
	ActionDiagnostics LSPAction = "diagnostics"
	ActionDefinition LSPAction = "definition"
	ActionHover     LSPAction = "hover"
)

// LSPClient dispatches requests to a language server via stdio.
type LSPClient struct {
	serverName string // e.g., "gopls", "typescript-language-server"
	cmdPath    string
}

// NewLSPClient creates an LSP client for the given language server.
func NewLSPClient(serverName, cmdPath string) *LSPClient {
	return &LSPClient{
		serverName: serverName,
		cmdPath:    cmdPath,
	}
}

// Symbols returns symbols in a file matching a query.
func (c *LSPClient) Symbols(ctx context.Context, filePath, query string) ([]map[string]interface{}, error) {
	return c.dispatch(ctx, "textDocument/documentSymbol", map[string]interface{}{
		"textDocument": map[string]string{"uri": toURI(filePath)},
		"query":        query,
	})
}

// References returns references to a symbol at the given position.
func (c *LSPClient) References(ctx context.Context, filePath string, line int, character int) ([]map[string]interface{}, error) {
	return c.dispatch(ctx, "textDocument/references", map[string]interface{}{
		"textDocument": map[string]string{"uri": toURI(filePath)},
		"position":     map[string]int{"line": line - 1, "character": character},
		"context":      map[string]bool{"includeDeclaration": true},
	})
}

// Diagnostics returns diagnostics for a file.
func (c *LSPClient) Diagnostics(ctx context.Context, filePath string) ([]map[string]interface{}, error) {
	return c.dispatch(ctx, "textDocument/diagnostic", map[string]interface{}{
		"textDocument": map[string]string{"uri": toURI(filePath)},
	})
}

// Definition returns the definition location for a symbol at the given position.
func (c *LSPClient) Definition(ctx context.Context, filePath string, line int, character int) ([]map[string]interface{}, error) {
	return c.dispatch(ctx, "textDocument/definition", map[string]interface{}{
		"textDocument": map[string]string{"uri": toURI(filePath)},
		"position":     map[string]int{"line": line - 1, "character": character},
	})
}

// Hover returns hover information for a symbol at the given position.
func (c *LSPClient) Hover(ctx context.Context, filePath string, line int, character int) (map[string]interface{}, error) {
	result, err := c.dispatch(ctx, "textDocument/hover", map[string]interface{}{
		"textDocument": map[string]string{"uri": toURI(filePath)},
		"position":     map[string]int{"line": line - 1, "character": character},
	})
	if err != nil {
		return nil, err
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no hover information available")
	}
	return result[0], nil
}

// dispatch sends a JSON-RPC request to the language server and returns the result.
func (c *LSPClient) dispatch(ctx context.Context, method string, params map[string]interface{}) ([]map[string]interface{}, error) {
	if c.cmdPath == "" {
		return nil, fmt.Errorf("language server command path not configured")
	}

	cmd := exec.CommandContext(ctx, c.cmdPath, "--stdio")

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start language server: %w", err)
	}

	defer func() {
		stdin.Close()
		cmd.Wait()
	}()

	// Send initialize request first
	initReq := buildJSONRPCRequest(1, "initialize", map[string]interface{}{
		"protocolVersion": 2024,
		"capabilities":    map[string]interface{}{},
	})
	if _, err := stdin.Write(initReq); err != nil {
		return nil, fmt.Errorf("send initialize: %w", err)
	}

	// Send the actual request
	req := buildJSONRPCRequest(2, method, params)
	if _, err := stdin.Write(req); err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}

	// Read response (simplified — reads first available line)
	var response map[string]interface{}
	if err := json.NewDecoder(stdout).Decode(&response); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	resultRaw, ok := response["result"]
	if !ok {
		if errMsg, hasError := response["error"]; hasError {
			errBytes, _ := json.Marshal(errMsg)
			return nil, fmt.Errorf("server error: %s", string(errBytes))
		}
		return nil, fmt.Errorf("no result in response")
	}

	// Convert to []map[string]interface{}
	resultBytes, _ := json.Marshal(resultRaw)
	var results []map[string]interface{}
	if err := json.Unmarshal(resultBytes, &results); err != nil {
		// Single result — wrap in slice
		results = append(results, resultRaw.(map[string]interface{}))
	}

	return results, nil
}

// buildJSONRPCRequest creates a JSON-RPC 2.0 request.
func buildJSONRPCRequest(id int, method string, params map[string]interface{}) []byte {
	req := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}

	data, _ := json.Marshal(req)
	return append(data, '\n')
}

// toURI converts a file path to a URI string for LSP.
func toURI(path string) string {
	if strings.HasPrefix(path, "file://") {
		return path
	}
	return "file://" + path
}
