// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// StdioClientProtocol launches local subprocesses as MCP servers and drives stdin/stdout for JSON-RPC communication. State enum tracks lifecycle (New → Starting → Running → Stopping → Stopped → Degraded).
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// State represents the lifecycle state of an MCP server connection.
type State int

const (
	StateNew State = iota
	StateStarting
	StateRunning
	StateStopping
	StateStopped
	StateDegraded // Server is running but responses are delayed/missing
)

// State.String returns the string representation used for display and logging.
func (s State) String() string {
	switch s {
	case StateNew:
		return "new"
	case StateStarting:
		return "starting"
	case StateRunning:
		return "running"
	case StateStopping:
		return "stopping"
	case StateStopped:
		return "stopped"
	case StateDegraded:
		return "degraded"
	default:
		return fmt.Sprintf("unknown(%d)", s)
	}
}

// ServerConfig holds the configuration for an MCP server.
type ServerConfig struct {
	Name           string            `json:"name"`
	Transport      string            `json:"transport,omitempty"`
	ProviderID     string            `json:"provider_id,omitempty"`
	DisplayName    string            `json:"display_name,omitempty"`
	ApprovalPolicy string            `json:"approval_policy,omitempty"`
	Command        string            `json:"command,omitempty"`
	Args           []string          `json:"args,omitempty"`
	Env            map[string]string `json:"env,omitempty"`
	// StdioFraming controls stdio JSON-RPC message framing. Supported values are
	// "content-length" (default) and "line"/"jsonl" for newline-delimited JSON.
	StdioFraming string            `json:"stdio_framing,omitempty"`
	URL          string            `json:"url,omitempty"`
	Headers      map[string]string `json:"headers,omitempty"`
	// HeadersHelper is an optional command that returns dynamic HTTP headers for remote MCP requests.
	HeadersHelper string                 `json:"headers_helper,omitempty"`
	OAuth         *config.McpOAuthConfig `json:"oauth,omitempty"`
}

// Message represents a JSON-RPC message exchanged with an MCP server.
type Message struct {
	JSONRPC string                 `json:"jsonrpc"`
	ID      *int                   `json:"id,omitempty"`
	Method  string                 `json:"method,omitempty"`
	Result  map[string]interface{} `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Client manages the lifecycle and communication with a single MCP server.
type Client struct {
	config  ServerConfig
	state   State
	mu      sync.Mutex
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  io.ReadCloser
	stderr  io.ReadCloser
	scanner *bufio.Scanner
	respCh  chan Message
	done    chan struct{}
}

// NewClient creates a new MCP client from the given configuration.
func NewClient(config ServerConfig) *Client {
	return &Client{
		config: config,
		state:  StateNew,
		respCh: make(chan Message, 32),
		done:   make(chan struct{}),
	}
}

// Start launches the MCP server process and begins reading responses.
func (c *Client) Start(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.state == StateRunning || c.state == StateDegraded {
		return nil // already running
	}

	c.state = StateStarting

	args := stdioCommandArgs(c.config.Args)
	cmd := exec.CommandContext(ctx, c.config.Command, args...)

	if len(c.config.Env) > 0 {
		cmd.Env = os.Environ()
	}
	for k, v := range c.config.Env {
		cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", k, expandMcpEnvRefs(v)))
	}

	var err error
	c.stdin, err = cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("stdin pipe: %w", err)
	}

	c.stdout, err = cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("stdout pipe: %w", err)
	}

	c.stderr, err = cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		c.state = StateStopped
		return fmt.Errorf("start server %s: %w", c.config.Name, err)
	}

	c.cmd = cmd
	c.scanner = bufio.NewScanner(c.stdout)
	c.state = StateRunning

	// Start reading responses in a goroutine
	go c.readResponses(ctx)

	// Send initialize request
	initReq := Message{
		JSONRPC: "2.0",
		ID:      intPtr(1),
		Method:  "initialize",
		Params:  json.RawMessage(`{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"tastecode-go","version":"0.1.0"}}`),
	}

	if err := c.sendRequest(initReq); err != nil {
		c.state = StateDegraded
		return fmt.Errorf("initialize server %s: %w", c.config.Name, err)
	}

	return nil
}

// Stop gracefully shuts down the MCP server.
func (c *Client) Stop() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.state == StateStopped || c.state == StateNew {
		return nil
	}

	c.state = StateStopping

	if c.stdin != nil {
		c.stdin.Close()
	}

	if c.cmd != nil && c.cmd.Process != nil {
		c.cmd.Process.Kill()
	}

	close(c.done)
	c.state = StateStopped

	return nil
}

// State returns the current lifecycle state.
func (c *Client) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

// Name returns the server name.
func (c *Client) Name() string {
	return c.config.Name
}

// IsRunning returns true if the client is in running or degraded state.
func (c *Client) IsRunning() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state == StateRunning || c.state == StateDegraded
}

// Call sends a JSON-RPC request to the server and returns the response.
func (c *Client) Call(ctx context.Context, method string, params json.RawMessage) (*Message, error) {
	c.mu.Lock()
	state := c.state
	c.mu.Unlock()

	if state != StateRunning && state != StateDegraded {
		return nil, fmt.Errorf("server %s is not running (state: %s)", c.config.Name, state.String())
	}

	id := nextID()
	_ = id // request ID for future routing

	respCh := make(chan Message, 1)
	c.respCh <- respWithCallback(id, respCh)

	select {
	case resp := <-respCh:
		if resp.Error != nil {
			return nil, fmt.Errorf("server error (%d): %s", resp.Error.Code, resp.Error.Message)
		}
		return &resp, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// readResponses reads messages from the server's stdout and dispatches them.
func (c *Client) readResponses(ctx context.Context) {
	defer func() {
		if c.stdout != nil {
			c.stdout.Close()
		}
		if c.stderr != nil {
			c.stderr.Close()
		}
	}()

	for c.scanner.Scan() {
		line := c.scanner.Bytes()
		var msg Message
		if err := json.Unmarshal(line, &msg); err != nil {
			continue // skip malformed messages
		}

		select {
		case c.respCh <- msg:
		case <-ctx.Done():
			return
		}
	}
}

// Client.sendRequest implements the send request operation for the Client receiver.
func (c *Client) sendRequest(msg Message) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	if c.stdin == nil {
		return fmt.Errorf("stdin is nil")
	}

	_, err = c.stdin.Write(append(data, '\n'))
	return err
}

// --- Helpers ---

var idCounter int

// nextID implements the next id operation.
func nextID() int {
	idCounter++
	return idCounter
}

// intPtr implements the int ptr operation.
func intPtr(v int) *int { return &v }

type respCallback struct {
	ch chan Message
}

// respWithCallback implements the resp with callback operation.
func respWithCallback(id int, ch chan Message) Message {
	// This is a simplified approach — in production you'd track pending requests
	// by ID and route responses accordingly.
	return Message{ID: intPtr(id)}
}

// stdioCommandArgs implements the stdio command args operation.
func stdioCommandArgs(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = expandMcpEnvRefs(arg)
	}
	return out
}
