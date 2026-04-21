package lsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sync"
)

// Client is an LSP client that communicates with language servers via stdio.
type Client struct {
	serverCmd  *exec.Cmd
	stdin      interface{}
	stdout     interface{}
	mu         sync.Mutex
	requestID  int
	inFlight   map[int]*Request
	capabilities ServerCapabilities
}

// Request tracks an in-flight LSP request.
type Request struct {
	ID       int
	Method   string
	Params   json.RawMessage
	Response chan Response
	Error    chan error
}

// Response is the result of an LSP request.
type Response struct {
	Result json.RawMessage `json:"result"`
	Error  *LSPError       `json:"error,omitempty"`
}

// LSPError represents an error from the language server.
type LSPError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// ServerCapabilities describes what features the language server supports.
type ServerCapabilities struct {
	DefinitionProvider      bool `json:"definition_provider"`
	ReferencesProvider      bool `json:"references_provider"`
	DiagnosticsProvider     bool `json:"diagnostics_provider"`
	SymbolProvider          bool `json:"symbol_provider"`
	CompletionProvider      bool `json:"completion_provider"`
	HoverProvider           bool `json:"hover_provider"`
}

// Position represents a location in a text document.
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// Location represents a file and position range.
type Location struct {
	URI       string    `json:"uri"`
	Range     Range     `json:"range"`
}

// Range represents a span of text in a document.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// SymbolKind represents the kind of a symbol (function, class, etc.).
type SymbolKind int

const (
	SymbolFile SymbolKind = iota + 1
	SymbolNamespace
	SymbolPackage
	SymbolClass
	SymbolMethod
	SymbolProperty
	SymbolField
	SymbolConstructor
	SymbolEnum
	SymbolInterface
	SymbolFunction
	SymbolVariable
	SymbolConstant
	SymbolString
	SymbolNumber
	SymbolBoolean
	SymbolArray
)

// DocumentSymbol represents a symbol in a document.
type DocumentSymbol struct {
	Name           string      `json:"name"`
	Kind           SymbolKind  `json:"kind"`
	Range          Range       `json:"range"`
	SelectionRange Range       `json:"selectionRange"`
	Children       []DocumentSymbol `json:"children,omitempty"`
}

// Diagnostic represents a code issue (error, warning, etc.).
type Diagnostic struct {
	Range     Range      `json:"range"`
	Severity  int        `json:"severity"`
	Code      string     `json:"code,omitempty"`
	Source    string     `json:"source,omitempty"`
	Message   string     `json:"message"`
}

// CompletionItem represents a single completion suggestion.
type CompletionItem struct {
	Label       string     `json:"label"`
	Kind        int        `json:"kind"` // CompletionItemKind
	Detail      string     `json:"detail,omitempty"`
	Documentation string   `json:"documentation,omitempty"`
	SortText    string     `json:"sortText,omitempty"`
}

// Hover represents hover information for a symbol.
type Hover struct {
	Contents  interface{} `json:"contents"` // MarkdownString | MarkedString[] | string
	Range     *Range      `json:"range,omitempty"`
}

// NewClient creates an LSP client connected to the given language server command.
func NewCommand(serverCmd string, args ...string) (*Client, error) {
	cmd := exec.Command(serverCmd, args...)

	_, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start server: %w", err)
	}

	client := &Client{
		serverCmd:  cmd,
		inFlight:   make(map[int]*Request),
		requestID:  0,
	}

	go client.readResponses(stdoutPipe)

	return client, nil
}

// Initialize sends the LSP initialize request and returns server capabilities.
func (c *Client) Initialize() (*ServerCapabilities, error) {
	params := map[string]interface{}{
		"processId":    os.Getpid(),
		"clientInfo":   map[string]string{"name": "tastecode-lsp", "version": "1.0.0"},
		"rootUri":      nil,
		"capabilities": map[string]interface{}{},
	}

	resp, err := c.SendRequest("initialize", params)
	if err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
	}

	var result struct {
		Capabilities ServerCapabilities `json:"capabilities"`
	}
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return nil, fmt.Errorf("parse initialize response: %w", err)
	}

	c.capabilities = result.Capabilities

	// Send initialized notification (no response expected)
	c.SendNotification("initialized", map[string]interface{}{})

	return &c.capabilities, nil
}

// Shutdown gracefully shuts down the language server.
func (c *Client) Shutdown() error {
	_, err := c.SendRequest("shutdown", nil)
	if err != nil {
		return fmt.Errorf("shutdown request: %w", err)
	}

	c.SendNotification("exit", nil)
	c.serverCmd.Process.Kill()
	return nil
}

// Definition finds the definition location for a symbol at the given position.
func (c *Client) Definition(uri string, pos Position) ([]Location, error) {
	if !c.capabilities.DefinitionProvider {
		return nil, fmt.Errorf("server does not support go-to-definition")
	}

	params := map[string]interface{}{
		"textDocument": map[string]string{"uri": uri},
		"position":     pos,
	}

	resp, err := c.SendRequest("textDocument/definition", params)
	if err != nil {
		return nil, fmt.Errorf("definition: %w", err)
	}

	var locations []Location
	if err := json.Unmarshal(resp.Result, &locations); err != nil {
		return nil, fmt.Errorf("parse definition response: %w", err)
	}

	return locations, nil
}

// References finds all references to a symbol at the given position.
func (c *Client) References(uri string, pos Position) ([]Location, error) {
	if !c.capabilities.ReferencesProvider {
		return nil, fmt.Errorf("server does not support find-references")
	}

	params := map[string]interface{}{
		"textDocument": map[string]string{"uri": uri},
		"position":     pos,
		"context":      map[string]bool{"includeDeclaration": true},
	}

	resp, err := c.SendRequest("textDocument/references", params)
	if err != nil {
		return nil, fmt.Errorf("references: %w", err)
	}

	var locations []Location
	if err := json.Unmarshal(resp.Result, &locations); err != nil {
		return nil, fmt.Errorf("parse references response: %w", err)
	}

	return locations, nil
}

// Diagnostics retrieves diagnostics for a document.
func (c *Client) Diagnostics(uri string) ([]Diagnostic, error) {
	if !c.capabilities.DiagnosticsProvider {
		return nil, fmt.Errorf("server does not support diagnostics")
	}

	params := map[string]interface{}{
		"textDocument": map[string]string{"uri": uri},
	}

	resp, err := c.SendRequest("textDocument/diagnostic", params)
	if err != nil {
		return nil, fmt.Errorf("diagnostics: %w", err)
	}

	var diagnostics []Diagnostic
	if err := json.Unmarshal(resp.Result, &diagnostics); err != nil {
		return nil, fmt.Errorf("parse diagnostics response: %w", err)
	}

	return diagnostics, nil
}

// Symbols retrieves all symbols in a document.
func (c *Client) Symbols(uri string) ([]DocumentSymbol, error) {
	if !c.capabilities.SymbolProvider {
		return nil, fmt.Errorf("server does not support symbol lookup")
	}

	params := map[string]interface{}{
		"textDocument": map[string]string{"uri": uri},
	}

	resp, err := c.SendRequest("textDocument/documentSymbol", params)
	if err != nil {
		return nil, fmt.Errorf("symbols: %w", err)
	}

	var symbols []DocumentSymbol
	if err := json.Unmarshal(resp.Result, &symbols); err != nil {
		return nil, fmt.Errorf("parse symbols response: %w", err)
	}

	return symbols, nil
}

// Completion retrieves completion suggestions at the given position.
func (c *Client) Completion(uri string, pos Position) ([]CompletionItem, error) {
	if !c.capabilities.CompletionProvider {
		return nil, fmt.Errorf("server does not support completions")
	}

	params := map[string]interface{}{
		"textDocument": map[string]string{"uri": uri},
		"position":     pos,
	}

	resp, err := c.SendRequest("textDocument/completion", params)
	if err != nil {
		return nil, fmt.Errorf("completion: %w", err)
	}

	var items []CompletionItem
	if err := json.Unmarshal(resp.Result, &items); err != nil {
		return nil, fmt.Errorf("parse completion response: %w", err)
	}

	return items, nil
}

// Hover retrieves hover information for a symbol at the given position.
func (c *Client) Hover(uri string, pos Position) (*Hover, error) {
	if !c.capabilities.HoverProvider {
		return nil, fmt.Errorf("server does not support hover")
	}

	params := map[string]interface{}{
		"textDocument": map[string]string{"uri": uri},
		"position":     pos,
	}

	resp, err := c.SendRequest("textDocument/hover", params)
	if err != nil {
		return nil, fmt.Errorf("hover: %w", err)
	}

	var hover Hover
	if err := json.Unmarshal(resp.Result, &hover); err != nil {
		return nil, fmt.Errorf("parse hover response: %w", err)
	}

	return &hover, nil
}

// SendRequest sends a request to the language server and waits for the response.
func (c *Client) SendRequest(method string, params interface{}) (*Response, error) {
	c.mu.Lock()
	c.requestID++
	id := c.requestID
	req := &Request{
		ID:       id,
		Method:   method,
		Response: make(chan Response, 1),
		Error:    make(chan error, 1),
	}
	c.inFlight[id] = req
	c.mu.Unlock()

	payload, err := json.Marshal(map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		c.mu.Lock()
		delete(c.inFlight, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	message := formatMessage(payload)
	// In production, write to _
	_ = message

	resp := <-req.Response
	if resp.Error != nil {
		return nil, fmt.Errorf("server error [%d]: %s", resp.Error.Code, resp.Error.Message)
	}

	return &resp, nil
}

// SendNotification sends a notification (no response expected).
func (c *Client) SendNotification(method string, params interface{}) {
	payload, err := json.Marshal(map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return
	}

	message := formatMessage(payload)
	// In production, write to _
	_ = message
}

// readResponses reads and dispatches responses from the server.
func (c *Client) readResponses(stdout interface{}) {
	scanner := bufio.NewScanner(stdout.(interface{ Read([]byte) (int, error) }))
	for scanner.Scan() {
		line := scanner.Bytes()
		c.handleMessage(line)
	}
}

// handleMessage processes a single message from the server.
func (c *Client) handleMessage(data []byte) {
	var envelope struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int    `json:"id,omitempty"`
		Method  string `json:"method,omitempty"`
		Result  json.RawMessage `json:"result,omitempty"`
		Error   *LSPError       `json:"error,omitempty"`
	}

	if err := json.Unmarshal(data, &envelope); err != nil {
		return // skip malformed messages
	}

	if envelope.ID > 0 {
		c.mu.Lock()
		req, ok := c.inFlight[envelope.ID]
		delete(c.inFlight, envelope.ID)
		c.mu.Unlock()

		if !ok {
			return
		}

		resp := Response{Result: envelope.Result, Error: envelope.Error}
		select {
		case req.Response <- resp:
		default:
		}
	}
}

// formatMessage formats a JSON payload as an LSP message with Content-Length header.
func formatMessage(payload []byte) []byte {
	var buf bytes.Buffer
	buf.WriteString("Content-Length: ")
	buf.WriteString(fmt.Sprintf("%d\r\n", len(payload)))
	buf.WriteString("\r\n")
	buf.Write(payload)
	return buf.Bytes()
}
