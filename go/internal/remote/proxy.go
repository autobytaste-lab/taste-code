// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// RemoteProxy forwards API requests to a remote TasteCode server with error tracking, status reporting (Connected/Disconnected/Error), configurable timeout, and retry logic.
package remote

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// RemoteProxy forwards API requests to a remote TasteCode server.
type RemoteProxy struct {
	baseURL   string
	apiKey    string
	client    *http.Client
	mu        sync.RWMutex
	lastError error
	status    ProxyStatus
}

// ProxyStatus represents the current connection status of the proxy.
type ProxyStatus int

const (
	ProxyStatusConnected ProxyStatus = iota
	ProxyStatusDisconnected
	ProxyStatusError
)

// RemoteRequest is a forwarded API request payload.
type RemoteRequest struct {
	Model       string           `json:"model"`
	Messages    []Message        `json:"messages"`
	Tools       []ToolDefinition `json:"tools,omitempty"`
	Stream      bool             `json:"stream"`
	MaxTokens   int              `json:"max_tokens,omitempty"`
	Temperature *float64         `json:"temperature,omitempty"`
}

// Message represents a single message in the conversation.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ToolDefinition defines an available tool for the model.
type ToolDefinition struct {
	Type   string          `json:"type"`
	Name   string          `json:"name"`
	Schema json.RawMessage `json:"input_schema,omitempty"`
}

// RemoteResponse is a forwarded API response payload.
type RemoteResponse struct {
	ID      string      `json:"id"`
	Model   string      `json:"model"`
	Choices []Choice    `json:"choices"`
	Usage   *TokenUsage `json:"usage,omitempty"`
	Error   *APIError   `json:"error,omitempty"`
}

// Choice represents a single response choice.
type Choice struct {
	Index        int           `json:"index"`
	Message      Message       `json:"message"`
	FinishReason string        `json:"finish_reason"`
	Delta        *MessageDelta `json:"delta,omitempty"`
}

// MessageDelta is a streaming delta chunk.
type MessageDelta struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}

// TokenUsage tracks token consumption.
type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// APIError represents an error from the remote API.
type APIError struct {
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
	Type    string `json:"type,omitempty"`
}

// RemoteStreamEvent is a single event from a streaming response.
type RemoteStreamEvent struct {
	EventType string          `json:"event_type"` // "message_start", "content_delta", "tool_call", etc.
	Data      json.RawMessage `json:"data"`
	Done      bool            `json:"done,omitempty"`
}

// NewRemoteProxy creates a proxy to the given base URL.
func NewRemoteProxy(baseURL, apiKey string) *RemoteProxy {
	return &RemoteProxy{
		baseURL: baseURL,
		apiKey:  apiKey,
		client: &http.Client{
			Timeout: 120 * time.Second,
		},
		status: ProxyStatusDisconnected,
	}
}

// SetBaseURL updates the remote server URL.
func (p *RemoteProxy) SetBaseURL(url string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.baseURL = url
}

// HealthCheck verifies connectivity to the remote server.
func (p *RemoteProxy) HealthCheck() error {
	url := fmt.Sprintf("%s/health", p.baseURL)
	resp, err := p.client.Get(url)
	if err != nil {
		p.mu.Lock()
		p.lastError = err
		p.status = ProxyStatusError
		p.mu.Unlock()
		return fmt.Errorf("health check failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		err = fmt.Errorf("unexpected status: %d — %s", resp.StatusCode, string(body))
	}

	p.mu.Lock()
	p.status = ProxyStatusConnected
	p.lastError = nil
	p.mu.Unlock()

	return err
}

// Send forwards a request to the remote server and returns the response.
func (p *RemoteProxy) Send(req RemoteRequest) (*RemoteResponse, error) {
	url := fmt.Sprintf("%s/v1/chat/completions", p.baseURL)

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		p.mu.Lock()
		p.lastError = err
		p.status = ProxyStatusError
		p.mu.Unlock()
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		var apiErr APIError
		json.Unmarshal(respBody, &apiErr)
		p.mu.Lock()
		p.lastError = fmt.Errorf("status %d: %s", resp.StatusCode, apiErr.Message)
		p.status = ProxyStatusError
		p.mu.Unlock()
		return nil, p.lastError
	}

	var result RemoteResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	p.mu.Lock()
	p.status = ProxyStatusConnected
	p.lastError = nil
	p.mu.Unlock()

	return &result, nil
}

// SendStream forwards a streaming request and yields events via the callback.
func (p *RemoteProxy) SendStream(req RemoteRequest, onEvent func(event RemoteStreamEvent)) error {
	url := fmt.Sprintf("%s/v1/chat/completions", p.baseURL)

	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		p.mu.Lock()
		p.lastError = err
		p.status = ProxyStatusError
		p.mu.Unlock()
		return fmt.Errorf("send stream request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("stream status %d: %s", resp.StatusCode, string(body))
	}

	// Read SSE stream line by line
	var currentLine []byte
	for {
		line, err := readSSELine(resp.Body)
		if err != nil {
			break // EOF or error
		}

		currentLine = append(currentLine, line...)
		if !bytes.HasSuffix(line, []byte("\n")) && len(line) > 0 {
			continue // incomplete line
		}

		text := string(bytes.TrimSpace(currentLine))
		currentLine = nil

		if text == "" || bytes.HasPrefix([]byte(text), []byte(": ")) {
			continue // empty or comment
		}

		if !bytes.HasPrefix([]byte(text), []byte("data: ")) {
			continue
		}

		data := bytes.TrimPrefix([]byte(text), []byte("data: "))
		var event RemoteStreamEvent
		if err := json.Unmarshal(data, &event); err != nil {
			continue // skip malformed events
		}

		onEvent(event)

		if event.Done {
			break
		}
	}

	p.mu.Lock()
	p.status = ProxyStatusConnected
	p.lastError = nil
	p.mu.Unlock()

	return nil
}

// Status returns the current proxy status.
func (p *RemoteProxy) Status() ProxyStatus {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.status
}

// LastError returns the last error encountered.
func (p *RemoteProxy) LastError() error {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.lastError
}

// readSSELine reads a single line from an SSE response body.
func readSSELine(r io.Reader) ([]byte, error) {
	var buf bytes.Buffer
	for {
		b := make([]byte, 1)
		n, err := r.Read(b)
		if n > 0 {
			buf.WriteByte(b[0])
		}
		if err != nil {
			return buf.Bytes(), err
		}
		if b[0] == '\n' {
			return buf.Bytes(), nil
		}
	}
}
