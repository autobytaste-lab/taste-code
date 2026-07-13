// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// McpHTTPClient sends JSON-RPC requests to a remote streamable HTTP/SSE MCP endpoint.
type McpHTTPClient struct {
	serverName    string
	url           string
	headers       map[string]string
	headersHelper string
	client        *http.Client
}

// NewMcpHTTPClient constructs and returns mcp http client.
func NewMcpHTTPClient(serverName, url string, headers map[string]string, timeoutMs uint64) *McpHTTPClient {
	return NewMcpHTTPClientWithHeadersHelper(serverName, url, headers, "", timeoutMs)
}

// NewMcpHTTPClientWithHeadersHelper constructs and returns mcp http client with headers helper.
func NewMcpHTTPClientWithHeadersHelper(serverName, url string, headers map[string]string, headersHelper string, timeoutMs uint64) *McpHTTPClient {
	timeout := time.Duration(timeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = time.Minute
	}
	copiedHeaders := make(map[string]string, len(headers))
	for key, value := range headers {
		copiedHeaders[key] = value
	}
	return &McpHTTPClient{
		serverName:    serverName,
		url:           strings.TrimSpace(url),
		headers:       copiedHeaders,
		headersHelper: strings.TrimSpace(headersHelper),
		client: &http.Client{
			Timeout: timeout,
		},
	}
}

// McpHTTPClient.Call implements the call operation for the McpHTTPClient receiver.
func (c *McpHTTPClient) Call(ctx context.Context, req JsonRpcRequest) (*JsonRpcResponse, error) {
	if strings.TrimSpace(c.url) == "" {
		return nil, fmt.Errorf("remote MCP URL is empty")
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}
	return c.postJSONRPC(ctx, payload)
}

// McpHTTPClient.Notify implements the notify operation for the McpHTTPClient receiver.
func (c *McpHTTPClient) Notify(ctx context.Context, notification JsonRpcNotification) error {
	if strings.TrimSpace(c.url) == "" {
		return fmt.Errorf("remote MCP URL is empty")
	}
	payload, err := json.Marshal(notification)
	if err != nil {
		return fmt.Errorf("marshal notification: %w", err)
	}
	_, err = c.postJSONRPC(ctx, payload)
	return err
}

// McpHTTPClient.postJSONRPC implements the post jsonrpc operation for the McpHTTPClient receiver.
func (c *McpHTTPClient) postJSONRPC(ctx context.Context, payload []byte) (*JsonRpcResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	headers, err := c.resolvedHeaders(ctx)
	if err != nil {
		return nil, err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return &JsonRpcResponse{JSONRPC: "2.0"}, nil
	}

	responseBytes := body
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") || looksLikeSSE(body) {
		extracted, err := firstSSEDataPayload(body)
		if err != nil {
			return nil, err
		}
		responseBytes = extracted
	}

	var response JsonRpcResponse
	if err := json.Unmarshal(responseBytes, &response); err != nil {
		return nil, fmt.Errorf("parse JSON-RPC response: %w", err)
	}
	return &response, nil
}

// McpHTTPClient.resolvedHeaders implements the resolved headers operation for the
// McpHTTPClient receiver.
func (c *McpHTTPClient) resolvedHeaders(ctx context.Context) (map[string]string, error) {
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

// looksLikeSSE implements the looks like sse operation.
func looksLikeSSE(body []byte) bool {
	trimmed := strings.TrimSpace(string(body))
	return strings.HasPrefix(trimmed, "event:") || strings.HasPrefix(trimmed, "data:")
}

// firstSSEDataPayload implements the first sse data payload operation.
func firstSSEDataPayload(body []byte) ([]byte, error) {
	events := strings.Split(string(body), "\n\n")
	for _, event := range events {
		var dataLines []string
		for _, line := range strings.Split(event, "\n") {
			line = strings.TrimRight(line, "\r")
			if strings.HasPrefix(line, "data:") {
				data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
				if data != "" && data != "[DONE]" {
					dataLines = append(dataLines, data)
				}
			}
		}
		if len(dataLines) > 0 {
			return []byte(strings.Join(dataLines, "\n")), nil
		}
	}
	return nil, fmt.Errorf("SSE response did not contain a data payload")
}
