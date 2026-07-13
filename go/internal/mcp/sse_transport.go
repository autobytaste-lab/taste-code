// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// SSETransportConfig / SSETransport connects to remote MCP servers via Server-Sent Events over HTTP with configurable headers, message endpoint overrides, and shared HTTP client pool.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// sharedHTTPClient is a shared HTTP client for MCP transport connections.
var sharedHTTPClient = &http.Client{
	Timeout: 5 * time.Minute,
	Transport: &http.Transport{
		MaxIdleConns:        10,
		MaxIdleConnsPerHost: 5,
		IdleConnTimeout:     90 * time.Second,
	},
}

// SSETransportConfig holds configuration for connecting to an MCP server via Server-Sent Events.
type SSETransportConfig struct {
	URL             string            // The SSE endpoint URL (e.g., http://localhost:3001/mcp/sse)
	Headers         map[string]string // Optional HTTP headers for authentication, etc.
	MessageEndpoint string            // Optional message endpoint override (defaults to /mcp/message from base URL)
	Timeout         time.Duration     // Request timeout (default 30s)
	RetryInterval   time.Duration     // Retry interval for SSE reconnection (default 5s)
	MaxRetries      int               // Max retry attempts for connection (default 3)
}

// DefaultSSETransportConfig returns sensible defaults for SSE transport.
func DefaultSSETransportConfig() SSETransportConfig {
	return SSETransportConfig{
		MessageEndpoint: "/mcp/message",
		Timeout:         30 * time.Second,
		RetryInterval:   5 * time.Second,
		MaxRetries:      3,
	}
}

// SSEClient implements MCP communication over Server-Sent Events.
type SSEClient struct {
	config     SSETransportConfig
	httpClient *http.Client
	baseURL    string // Resolved base URL from initial connection

	mu          sync.Mutex
	state       State
	messageID   int
	respCh      chan Message
	done        chan struct{}
	sseCancel   context.CancelFunc
	sseCtx      context.Context
	sseCancelMu sync.RWMutex

	// Request tracking for matching responses to requests
	pendingRequests map[int]chan Message
}

// NewSSEClient creates a new SSE transport client.
func NewSSEClient(config SSETransportConfig) *SSEClient {
	return &SSEClient{
		config:          config,
		httpClient:      sharedHTTPClient,
		respCh:          make(chan Message, 32),
		done:            make(chan struct{}),
		pendingRequests: make(map[int]chan Message),
	}
}

// Start establishes the SSE connection and begins listening for events.
func (c *SSEClient) Start(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.state == StateRunning || c.state == StateDegraded {
		return nil // already running
	}

	c.state = StateStarting

	// Create a cancellable context for SSE connection
	sseCtx, sseCancel := context.WithCancel(context.Background())
	c.sseCtx = sseCtx
	c.sseCancel = sseCancel

	// Connect to SSE endpoint and get message URL
	if err := c.connectSSE(sseCtx); err != nil {
		c.state = StateStopped
		return fmt.Errorf("connect SSE: %w", err)
	}

	c.state = StateRunning
	go c.readSSEEvents(sseCtx)

	return nil
}

// Stop gracefully shuts down the SSE connection.
func (c *SSEClient) Stop() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.state == StateStopped || c.state == StateNew {
		return nil
	}

	c.state = StateStopping

	// Cancel SSE context to stop event reader
	c.sseCancelMu.Lock()
	if c.sseCancel != nil {
		c.sseCancel()
	}
	c.sseCancelMu.Unlock()

	close(c.done)
	c.state = StateStopped

	return nil
}

// connectSSE establishes the initial SSE connection and extracts the message endpoint URL.
func (c *SSEClient) connectSSE(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "GET", c.config.URL, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	for k, v := range c.config.Headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("SSE connection failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	// Parse SSE events to find the message endpoint URL
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(line, "event: ") {
			continue // skip event type lines
		}

		if strings.HasPrefix(line, "url: ") {
			c.baseURL = strings.TrimSpace(strings.TrimPrefix(line, "url: "))
			break
		}
	}

	if c.baseURL == "" {
		resp.Body.Close()
		return fmt.Errorf("no message endpoint URL found in SSE stream")
	}

	// Keep the response body open for reading events
	go func() {
		defer resp.Body.Close()
		io.Copy(io.Discard, resp.Body) // drain to prevent resource leak
	}()

	return nil
}

// readSSEEvents reads and dispatches SSE events from the server.
func (c *SSEClient) readSSEEvents(ctx context.Context) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.config.URL, nil)
	if err != nil {
		return
	}

	for k, v := range c.config.Headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		c.mu.Lock()
		c.state = StateDegraded
		c.mu.Unlock()
		return
	}
	defer resp.Body.Close()

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)

	var eventBuffer bytes.Buffer
	for scanner.Scan() {
		line := scanner.Text()

		if line == "" {
			// Empty line signals end of an event
			if eventBuffer.Len() > 0 {
				c.dispatchSSEEvent(eventBuffer.String())
				eventBuffer.Reset()
			}
			continue
		}

		eventBuffer.WriteString(line)
		eventBuffer.WriteString("\n")
	}
}

// dispatchSSEEvent processes a complete SSE event.
func (c *SSEClient) dispatchSSEEvent(eventData string) {
	var msg Message
	if err := json.Unmarshal([]byte(eventData), &msg); err != nil {
		return // skip malformed messages
	}

	select {
	case c.respCh <- msg:
	case <-c.done:
	}
}

// Call sends a JSON-RPC request to the server via HTTP POST and returns the response.
func (c *SSEClient) Call(ctx context.Context, method string, params json.RawMessage) (*Message, error) {
	c.mu.Lock()
	state := c.state
	c.mu.Unlock()

	if state != StateRunning && state != StateDegraded {
		return nil, fmt.Errorf("server is not running (state: %s)", c.state.String())
	}

	c.mu.Lock()
	c.messageID++
	id := c.messageID
	c.mu.Unlock()

	requestBody := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}

	msgBytes, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	// Determine message endpoint URL
	messageURL := c.getMessageEndpoint()

	// Create HTTP request with timeout
	reqCtx, cancel := context.WithTimeout(ctx, c.config.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, "POST", messageURL, bytes.NewReader(msgBytes))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	for k, v := range c.config.Headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	var result Message
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	if result.Error != nil {
		return nil, fmt.Errorf("server error (%d): %s", result.Error.Code, result.Error.Message)
	}

	return &result, nil
}

// Notify sends a JSON-RPC notification to the server via the message endpoint.
func (c *SSEClient) Notify(ctx context.Context, method string, params json.RawMessage) error {
	c.mu.Lock()
	state := c.state
	c.mu.Unlock()

	if state != StateRunning && state != StateDegraded {
		return fmt.Errorf("server is not running (state: %s)", c.state.String())
	}
	requestBody := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	}
	msgBytes, err := json.Marshal(requestBody)
	if err != nil {
		return fmt.Errorf("marshal notification: %w", err)
	}
	reqCtx, cancel := context.WithTimeout(ctx, c.config.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, "POST", c.getMessageEndpoint(), bytes.NewReader(msgBytes))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	for k, v := range c.config.Headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("HTTP notification failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// getMessageEndpoint returns the full message endpoint URL.
func (c *SSEClient) getMessageEndpoint() string {
	if c.baseURL != "" && !strings.HasPrefix(c.baseURL, "http") {
		// baseURL is a relative path from SSE connection
		return strings.TrimRight(c.config.URL, "/") + "/" + strings.TrimLeft(c.baseURL, "/")
	}
	if c.baseURL != "" {
		return c.baseURL
	}
	// Fallback to configured message endpoint
	base := strings.TrimRight(c.config.URL, "/")
	return base + c.config.MessageEndpoint
}

// State returns the current lifecycle state.
func (c *SSEClient) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

// Name returns the server name.
func (c *SSEClient) Name() string {
	return "sse"
}

// IsRunning returns true if the client is in running or degraded state.
func (c *SSEClient) IsRunning() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state == StateRunning || c.state == StateDegraded
}
