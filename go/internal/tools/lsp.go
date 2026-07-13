// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// LSPClient dispatches requests to a language server via stdio JSON-RPC for symbols/references/diagnostics/hover/definition queries, enabling IDE-level code intelligence during tool execution.
package tools

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// LSPAction represents an LSP client operation.
type LSPAction string

const (
	ActionSymbols     LSPAction = "symbols"
	ActionReferences  LSPAction = "references"
	ActionDiagnostics LSPAction = "diagnostics"
	ActionDefinition  LSPAction = "definition"
	ActionHover       LSPAction = "hover"
)

// LSPClient dispatches requests to a language server via stdio.
type LSPClient struct {
	serverName string // e.g., "gopls", "typescript-language-server"
	cmdPath    string
	args       []string

	persistent     bool
	mu             sync.Mutex
	cmd            *exec.Cmd
	stdin          io.WriteCloser
	reader         *bufio.Reader
	stderr         bytes.Buffer
	nextID         int
	initialized    bool
	rootURI        interface{}
	onNotification LSPNotificationHandler
}

// LSPNotificationHandler receives server notifications observed while waiting
// for request responses.
type LSPNotificationHandler func(method string, params interface{})

type lspJSONRPCMessage struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      interface{}      `json:"id,omitempty"`
	Method  string           `json:"method,omitempty"`
	Params  interface{}      `json:"params,omitempty"`
	Result  json.RawMessage  `json:"result,omitempty"`
	Error   *lspJSONRPCError `json:"error,omitempty"`
}

type lspJSONRPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// NewLSPClient creates an LSP client for the given language server.
func NewLSPClient(serverName, cmdPath string) *LSPClient {
	return NewLSPClientWithArgs(serverName, cmdPath, []string{"--stdio"})
}

// NewLSPClientWithArgs creates an LSP client with explicit command arguments.
func NewLSPClientWithArgs(serverName, cmdPath string, args []string) *LSPClient {
	copiedArgs := append([]string(nil), args...)
	return &LSPClient{
		serverName: serverName,
		cmdPath:    cmdPath,
		args:       copiedArgs,
	}
}

// NewPersistentLSPClientWithArgs creates a client that reuses one language
// server process across requests until Close is called.
func NewPersistentLSPClientWithArgs(serverName, cmdPath string, args []string) *LSPClient {
	client := NewLSPClientWithArgs(serverName, cmdPath, args)
	client.persistent = true
	client.nextID = 1
	return client
}

// SetNotificationHandler installs a callback for LSP server notifications.
func (c *LSPClient) SetNotificationHandler(handler LSPNotificationHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onNotification = handler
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

// Completion returns completion items at the given position.
func (c *LSPClient) Completion(ctx context.Context, filePath string, line int, character int) ([]map[string]interface{}, error) {
	return c.dispatch(ctx, "textDocument/completion", map[string]interface{}{
		"textDocument": map[string]string{"uri": toURI(filePath)},
		"position":     map[string]int{"line": line - 1, "character": character},
	})
}

// Definition returns the definition location for a symbol at the given position.
func (c *LSPClient) Definition(ctx context.Context, filePath string, line int, character int) ([]map[string]interface{}, error) {
	return c.dispatch(ctx, "textDocument/definition", map[string]interface{}{
		"textDocument": map[string]string{"uri": toURI(filePath)},
		"position":     map[string]int{"line": line - 1, "character": character},
	})
}

// Format returns text edits for formatting a file.
func (c *LSPClient) Format(ctx context.Context, filePath string) ([]map[string]interface{}, error) {
	return c.dispatch(ctx, "textDocument/formatting", map[string]interface{}{
		"textDocument": map[string]string{"uri": toURI(filePath)},
		"options": map[string]interface{}{
			"tabSize":      4,
			"insertSpaces": true,
		},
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
	if c.persistent {
		return c.dispatchPersistent(ctx, method, params)
	}
	return c.dispatchOneShot(ctx, method, params)
}

// LSPClient.dispatchOneShot implements the dispatch one shot operation for the LSPClient receiver.
func (c *LSPClient) dispatchOneShot(ctx context.Context, method string, params map[string]interface{}) ([]map[string]interface{}, error) {
	if c.cmdPath == "" {
		return nil, fmt.Errorf("language server command path not configured")
	}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
	}

	cmd := exec.Command(c.cmdPath, c.args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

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
		_ = stdin.Close()
		waitForLanguageServerExit(cmd, time.Second)
	}()

	reader := bufio.NewReader(stdout)
	rootURI := rootURIFromParams(params)

	if err := writeLSPMessage(stdin, lspJSONRPCMessage{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]interface{}{
			"processId": os.Getpid(),
			"rootUri":   rootURI,
			"capabilities": map[string]interface{}{
				"textDocument": map[string]interface{}{},
				"workspace":    map[string]interface{}{},
			},
		},
	}); err != nil {
		return nil, fmt.Errorf("send initialize: %w", err)
	}

	initResponse, err := readLSPResponse(ctx, reader, 1)
	if err != nil {
		return nil, fmt.Errorf("initialize language server: %w%s", err, stderrSuffix(stderr.String()))
	}
	if initResponse.Error != nil {
		return nil, fmt.Errorf("initialize language server: server error %d: %s", initResponse.Error.Code, initResponse.Error.Message)
	}

	if err := writeLSPMessage(stdin, lspJSONRPCMessage{
		JSONRPC: "2.0",
		Method:  "initialized",
		Params:  map[string]interface{}{},
	}); err != nil {
		return nil, fmt.Errorf("send initialized: %w", err)
	}

	if err := writeLSPMessage(stdin, lspJSONRPCMessage{
		JSONRPC: "2.0",
		ID:      2,
		Method:  method,
		Params:  params,
	}); err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}

	response, err := readLSPResponse(ctx, reader, 2)
	if err != nil {
		return nil, fmt.Errorf("read %s response: %w%s", method, err, stderrSuffix(stderr.String()))
	}

	if response.Error != nil {
		return nil, fmt.Errorf("server error %d: %s", response.Error.Code, response.Error.Message)
	}

	results, err := lspResultToMaps(response.Result)
	if err != nil {
		return nil, err
	}

	_ = writeLSPMessage(stdin, lspJSONRPCMessage{JSONRPC: "2.0", ID: 3, Method: "shutdown"})
	_ = writeLSPMessage(stdin, lspJSONRPCMessage{JSONRPC: "2.0", Method: "exit"})

	return results, nil
}

// LSPClient.dispatchPersistent implements the dispatch persistent operation for the LSPClient
// receiver.
func (c *LSPClient) dispatchPersistent(ctx context.Context, method string, params map[string]interface{}) ([]map[string]interface{}, error) {
	if c.cmdPath == "" {
		return nil, fmt.Errorf("language server command path not configured")
	}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.ensurePersistentStartedLocked(ctx, params); err != nil {
		_ = c.closeLocked()
		return nil, err
	}

	id := c.nextRequestIDLocked()
	if err := writeLSPMessage(c.stdin, lspJSONRPCMessage{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}); err != nil {
		_ = c.closeLocked()
		return nil, fmt.Errorf("send request: %w", err)
	}

	response, err := readLSPResponseWithHandler(ctx, c.reader, id, c.onNotification)
	if err != nil {
		_ = c.closeLocked()
		return nil, fmt.Errorf("read %s response: %w%s", method, err, stderrSuffix(c.stderr.String()))
	}

	if response.Error != nil {
		return nil, fmt.Errorf("server error %d: %s", response.Error.Code, response.Error.Message)
	}

	return lspResultToMaps(response.Result)
}

// LSPClient.ensurePersistentStartedLocked implements the ensure persistent started locked
// operation for the LSPClient receiver.
func (c *LSPClient) ensurePersistentStartedLocked(ctx context.Context, params map[string]interface{}) error {
	if c.initialized && c.cmd != nil && c.stdin != nil && c.reader != nil {
		return nil
	}

	c.stderr.Reset()
	cmd := exec.CommandContext(ctx, c.cmdPath, c.args...)
	cmd.Stderr = &c.stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start language server: %w", err)
	}

	c.cmd = cmd
	c.stdin = stdin
	c.reader = bufio.NewReader(stdout)
	c.rootURI = rootURIFromParams(params)

	id := c.nextRequestIDLocked()
	if err := writeLSPMessage(c.stdin, lspJSONRPCMessage{
		JSONRPC: "2.0",
		ID:      id,
		Method:  "initialize",
		Params: map[string]interface{}{
			"processId": os.Getpid(),
			"rootUri":   c.rootURI,
			"capabilities": map[string]interface{}{
				"textDocument": map[string]interface{}{},
				"workspace":    map[string]interface{}{},
			},
		},
	}); err != nil {
		return fmt.Errorf("send initialize: %w", err)
	}

	initResponse, err := readLSPResponseWithHandler(ctx, c.reader, id, c.onNotification)
	if err != nil {
		return fmt.Errorf("initialize language server: %w%s", err, stderrSuffix(c.stderr.String()))
	}
	if initResponse.Error != nil {
		return fmt.Errorf("initialize language server: server error %d: %s", initResponse.Error.Code, initResponse.Error.Message)
	}

	if err := writeLSPMessage(c.stdin, lspJSONRPCMessage{
		JSONRPC: "2.0",
		Method:  "initialized",
		Params:  map[string]interface{}{},
	}); err != nil {
		return fmt.Errorf("send initialized: %w", err)
	}
	c.initialized = true
	return nil
}

// LSPClient.nextRequestIDLocked implements the next request id locked operation for the
// LSPClient receiver.
func (c *LSPClient) nextRequestIDLocked() int {
	if c.nextID <= 0 {
		c.nextID = 1
	}
	id := c.nextID
	c.nextID++
	return id
}

// Close shuts down a persistent language server process.
func (c *LSPClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closeLocked()
}

// LSPClient.closeLocked implements the close locked operation for the LSPClient receiver.
func (c *LSPClient) closeLocked() error {
	if c.stdin != nil && c.initialized {
		id := c.nextRequestIDLocked()
		_ = writeLSPMessage(c.stdin, lspJSONRPCMessage{JSONRPC: "2.0", ID: id, Method: "shutdown"})
		_ = writeLSPMessage(c.stdin, lspJSONRPCMessage{JSONRPC: "2.0", Method: "exit"})
	}
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	if c.cmd != nil {
		waitForLanguageServerExit(c.cmd, time.Second)
	}
	c.cmd = nil
	c.stdin = nil
	c.reader = nil
	c.initialized = false
	c.rootURI = nil
	return nil
}

// writeLSPMessage implements the write lsp message operation.
func writeLSPMessage(w io.Writer, msg lspJSONRPCMessage) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal json-rpc message: %w", err)
	}
	if _, err := fmt.Fprintf(w, "Content-Length: %d\r\n\r\n", len(data)); err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// readLSPResponse implements the read lsp response operation.
func readLSPResponse(ctx context.Context, reader *bufio.Reader, id int) (*lspJSONRPCMessage, error) {
	return readLSPResponseWithHandler(ctx, reader, id, nil)
}

// readLSPResponseWithHandler implements the read lsp response with handler operation.
func readLSPResponseWithHandler(ctx context.Context, reader *bufio.Reader, id int, handler LSPNotificationHandler) (*lspJSONRPCMessage, error) {
	for {
		msg, err := readLSPMessage(ctx, reader)
		if err != nil {
			return nil, err
		}
		if messageIDMatches(msg.ID, id) {
			return msg, nil
		}
		if msg.Method != "" && handler != nil {
			handler(msg.Method, msg.Params)
		}
	}
}

// readLSPMessage implements the read lsp message operation.
func readLSPMessage(ctx context.Context, reader *bufio.Reader) (*lspJSONRPCMessage, error) {
	type result struct {
		msg *lspJSONRPCMessage
		err error
	}
	ch := make(chan result, 1)
	go func() {
		msg, err := readLSPMessageBlocking(reader)
		ch <- result{msg: msg, err: err}
	}()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		return res.msg, res.err
	}
}

// readLSPMessageBlocking implements the read lsp message blocking operation.
func readLSPMessageBlocking(reader *bufio.Reader) (*lspJSONRPCMessage, error) {
	contentLength := -1
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return nil, fmt.Errorf("invalid Content-Length %q: %w", value, err)
			}
			contentLength = n
		}
	}
	if contentLength < 0 {
		return nil, fmt.Errorf("missing Content-Length header")
	}

	body := make([]byte, contentLength)
	if _, err := io.ReadFull(reader, body); err != nil {
		return nil, err
	}

	var msg lspJSONRPCMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		return nil, fmt.Errorf("decode json-rpc message: %w", err)
	}
	return &msg, nil
}

// messageIDMatches implements the message id matches operation.
func messageIDMatches(got interface{}, expected int) bool {
	switch v := got.(type) {
	case float64:
		return int(v) == expected
	case int:
		return v == expected
	case json.Number:
		n, err := v.Int64()
		return err == nil && int(n) == expected
	case string:
		n, err := strconv.Atoi(v)
		return err == nil && n == expected
	default:
		return false
	}
}

// lspResultToMaps implements the lsp result to maps operation.
func lspResultToMaps(raw json.RawMessage) ([]map[string]interface{}, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}

	var list []map[string]interface{}
	if err := json.Unmarshal(raw, &list); err == nil {
		return list, nil
	}

	var single map[string]interface{}
	if err := json.Unmarshal(raw, &single); err == nil {
		return []map[string]interface{}{single}, nil
	}

	var genericList []interface{}
	if err := json.Unmarshal(raw, &genericList); err == nil {
		results := make([]map[string]interface{}, 0, len(genericList))
		for _, item := range genericList {
			itemBytes, err := json.Marshal(item)
			if err != nil {
				return nil, fmt.Errorf("marshal LSP result item: %w", err)
			}
			var itemMap map[string]interface{}
			if err := json.Unmarshal(itemBytes, &itemMap); err != nil {
				return nil, fmt.Errorf("unexpected LSP result item shape: %w", err)
			}
			results = append(results, itemMap)
		}
		return results, nil
	}

	return nil, fmt.Errorf("unexpected LSP result shape")
}

// rootURIFromParams implements the root uri from params operation.
func rootURIFromParams(params map[string]interface{}) interface{} {
	textDocument, ok := params["textDocument"].(map[string]string)
	if !ok {
		return nil
	}
	uri := textDocument["uri"]
	if uri == "" {
		return nil
	}
	parsed, err := url.Parse(uri)
	if err != nil || parsed.Scheme != "file" {
		return nil
	}
	dir := filepath.Dir(parsed.Path)
	if dir == "." || dir == "/" {
		return uri
	}
	root := url.URL{Scheme: "file", Path: filepath.ToSlash(dir)}
	return root.String()
}

// stderrSuffix implements the stderr suffix operation.
func stderrSuffix(stderr string) string {
	stderr = strings.TrimSpace(stderr)
	if stderr == "" {
		return ""
	}
	return ": " + stderr
}

// waitForLanguageServerExit implements the wait for language server exit operation.
func waitForLanguageServerExit(cmd *exec.Cmd, timeout time.Duration) {
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(timeout):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-done
	}
}

// toURI converts a file path to a URI string for LSP.
func toURI(path string) string {
	if strings.HasPrefix(path, "file://") {
		return path
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	return uri.String()
}
