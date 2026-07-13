// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// McpWebSocketClient sends JSON-RPC requests to an MCP WebSocket endpoint.
type McpWebSocketClient struct {
	serverName    string
	url           string
	headers       map[string]string
	headersHelper string
	timeout       time.Duration

	mu   sync.Mutex
	conn *websocket.Conn
}

// NewMcpWebSocketClient constructs and returns mcp web socket client.
func NewMcpWebSocketClient(serverName, url string, headers map[string]string, headersHelper string, timeoutMs uint64) *McpWebSocketClient {
	timeout := time.Duration(timeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = time.Minute
	}
	copiedHeaders := make(map[string]string, len(headers))
	for key, value := range headers {
		copiedHeaders[key] = value
	}
	return &McpWebSocketClient{
		serverName:    serverName,
		url:           strings.TrimSpace(url),
		headers:       copiedHeaders,
		headersHelper: strings.TrimSpace(headersHelper),
		timeout:       timeout,
	}
}

// McpWebSocketClient.Connect implements the connect operation for the McpWebSocketClient receiver.
func (c *McpWebSocketClient) Connect(ctx context.Context) error {
	if strings.TrimSpace(c.url) == "" {
		return fmt.Errorf("remote MCP WebSocket URL is empty")
	}
	headers, err := c.resolvedHeaders(ctx)
	if err != nil {
		return err
	}
	reqHeader := http.Header{}
	for key, value := range headers {
		reqHeader.Set(key, value)
	}
	dialer := websocket.Dialer{HandshakeTimeout: c.timeout}
	conn, _, err := dialer.DialContext(ctx, c.url, reqHeader)
	if err != nil {
		return fmt.Errorf("websocket dial failed: %w", err)
	}
	c.mu.Lock()
	if c.conn != nil {
		_ = c.conn.Close()
	}
	c.conn = conn
	c.mu.Unlock()
	return nil
}

// McpWebSocketClient.Call implements the call operation for the McpWebSocketClient receiver.
func (c *McpWebSocketClient) Call(ctx context.Context, req JsonRpcRequest) (*JsonRpcResponse, error) {
	conn, err := c.connection(ctx)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(c.timeout)
	if deadlineFromCtx, ok := ctx.Deadline(); ok && deadlineFromCtx.Before(deadline) {
		deadline = deadlineFromCtx
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := conn.SetWriteDeadline(deadline); err != nil {
		return nil, fmt.Errorf("set write deadline: %w", err)
	}
	if err := conn.WriteJSON(req); err != nil {
		return nil, fmt.Errorf("write JSON-RPC request: %w", err)
	}
	for {
		if err := conn.SetReadDeadline(deadline); err != nil {
			return nil, fmt.Errorf("set read deadline: %w", err)
		}
		_, payload, err := conn.ReadMessage()
		if err != nil {
			return nil, fmt.Errorf("read JSON-RPC response: %w", err)
		}
		var response JsonRpcResponse
		if err := json.Unmarshal(payload, &response); err != nil {
			return nil, fmt.Errorf("parse JSON-RPC response: %w", err)
		}
		if response.ID.Value == req.ID.Value {
			return &response, nil
		}
	}
}

// McpWebSocketClient.Notify implements the notify operation for the McpWebSocketClient receiver.
func (c *McpWebSocketClient) Notify(ctx context.Context, notification JsonRpcNotification) error {
	conn, err := c.connection(ctx)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(c.timeout)
	if deadlineFromCtx, ok := ctx.Deadline(); ok && deadlineFromCtx.Before(deadline) {
		deadline = deadlineFromCtx
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := conn.SetWriteDeadline(deadline); err != nil {
		return fmt.Errorf("set write deadline: %w", err)
	}
	if err := conn.WriteJSON(notification); err != nil {
		return fmt.Errorf("write JSON-RPC notification: %w", err)
	}
	return nil
}

// McpWebSocketClient.Close closes resources used by close for the McpWebSocketClient receiver.
func (c *McpWebSocketClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil
	}
	err := c.conn.Close()
	c.conn = nil
	return err
}

// McpWebSocketClient.connection implements the connection operation for the McpWebSocketClient
// receiver.
func (c *McpWebSocketClient) connection(ctx context.Context) (*websocket.Conn, error) {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn != nil {
		return conn, nil
	}
	if err := c.Connect(ctx); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil, fmt.Errorf("websocket connection missing after connect")
	}
	return c.conn, nil
}

// McpWebSocketClient.resolvedHeaders implements the resolved headers operation for the
// McpWebSocketClient receiver.
func (c *McpWebSocketClient) resolvedHeaders(ctx context.Context) (map[string]string, error) {
	headers := make(map[string]string, len(c.headers))
	for key, value := range c.headers {
		headers[key] = expandMcpEnvRefs(value)
	}
	if strings.TrimSpace(c.headersHelper) == "" {
		return headers, nil
	}
	helperHeaders, err := RunHeadersHelper(ctx, c.headersHelper)
	if err != nil {
		return nil, fmt.Errorf("headers_helper failed for MCP server %q: %w", c.serverName, err)
	}
	for key, value := range helperHeaders {
		headers[key] = value
	}
	return headers, nil
}
