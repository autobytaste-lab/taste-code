// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// JsonRpcId with MarshalJSON/UnmarshalJSON for protocol-level JSON-RPC types used in MCP wire format. Defines ProtocolVersion constant (2025-03-26).
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// ProtocolVersion is the MCP protocol version advertised during initialize.
const ProtocolVersion = "2025-03-26"

// JsonRpcId represents a JSON-RPC request ID (number, string, or null).
type JsonRpcId struct {
	Value interface{} // int, string, or nil for null
}

// MarshalJSON implements json.Marshaler for JsonRpcId.
func (id JsonRpcId) MarshalJSON() ([]byte, error) {
	if id.Value == nil {
		return []byte("null"), nil
	}
	return json.Marshal(id.Value)
}

// UnmarshalJSON implements json.Unmarshaler for JsonRpcId.
func (id *JsonRpcId) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		id.Value = nil
		return nil
	}
	var num int
	if err := json.Unmarshal(data, &num); err == nil {
		id.Value = num
		return nil
	}
	var str string
	if err := json.Unmarshal(data, &str); err == nil {
		id.Value = str
		return nil
	}
	return fmt.Errorf("invalid JsonRpcId: %s", data)
}

// JsonRpcError represents a JSON-RPC 2.0 error object.
type JsonRpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// JsonRpcResponse is the wire format for all JSON-RPC responses.
type JsonRpcResponse struct {
	JSONRPC string        `json:"jsonrpc"`
	ID      JsonRpcId     `json:"id"`
	Result  interface{}   `json:"result,omitempty"`
	Error   *JsonRpcError `json:"error,omitempty"`
}

// JsonRpcRequest is the wire format for incoming JSON-RPC requests.
type JsonRpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      JsonRpcId       `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// JsonRpcNotification is the wire format for JSON-RPC notifications.
type JsonRpcNotification struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// McpTool represents an MCP tool descriptor returned by tools/list.
type McpTool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	InputSchema map[string]interface{} `json:"inputSchema,omitempty"`
}

// McpInitializeServerInfo is the server info advertised during initialize.
type McpInitializeServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// McpInitializeResult is the response to an initialize request.
type McpInitializeResult struct {
	ProtocolVersion string                  `json:"protocolVersion"`
	Capabilities    map[string]interface{}  `json:"capabilities"`
	ServerInfo      McpInitializeServerInfo `json:"serverInfo"`
}

// McpListToolsResult is the response to a tools/list request.
type McpListToolsResult struct {
	Tools      []McpTool `json:"tools"`
	NextCursor *string   `json:"nextCursor,omitempty"`
}

// McpToolCallParams are the parameters for a tools/call request.
type McpToolCallParams struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments"`
}

// McpToolCallContent is a content block in a tool call result.
type McpToolCallContent struct {
	Type string                 `json:"type"` // "text" or other types
	Text string                 `json:"text,omitempty"`
	Data map[string]interface{} `json:"data,omitempty"`
}

// McpToolCallResult is the response to a tools/call request.
type McpToolCallResult struct {
	Content           []McpToolCallContent `json:"content"`
	StructuredContent interface{}          `json:"structuredContent,omitempty"`
	IsError           *bool                `json:"isError,omitempty"`
	Meta              interface{}          `json:"_meta,omitempty"`
}

// ToolCallHandler is a synchronous handler invoked for every tools/call request.
// Returning Ok(text) yields a single text content block with isError: false.
// Returning Err(message) yields a text block with isError: true.
type ToolCallHandler func(name string, arguments json.RawMessage) (string, error)

// ServerSpec configures an McpServer instance.
type ServerSpec struct {
	ServerName    string
	ServerVersion string
	Tools         []McpTool
	ToolHandler   ToolCallHandler
}

// Server is a minimal MCP stdio server that answers initialize, tools/list,
// and tools/call requests using LSP-framed JSON-RPC over stdin/stdout.
type Server struct {
	spec  ServerSpec
	stdin *bufio.Scanner
	out   io.Writer
}

// NewServer creates an MCP server with the given spec, reading from os.Stdin
// and writing to os.Stdout.
func NewServer(spec ServerSpec) *Server {
	return &Server{
		spec:  spec,
		stdin: bufio.NewScanner(os.Stdin),
		out:   os.Stdout,
	}
}

// Run runs the server until stdin is closed (EOF). Returns nil on clean shutdown.
func (s *Server) Run() error {
	for s.stdin.Scan() {
		line := s.stdin.Text()
		if line == "" {
			continue
		}

		var msg JsonRpcRequest
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			s.writeError(JsonRpcId{Value: nil}, -32700, fmt.Sprintf("parse error: %v", err))
			continue
		}

		// Notifications have no "id" field — dispatch for side effects only, send no reply.
		if msg.ID.Value == nil {
			continue
		}

		response := s.dispatch(msg)
		s.writeResponse(response)
	}

	if err := s.stdin.Err(); err != nil {
		return fmt.Errorf("stdio read error: %w", err)
	}
	return nil // clean EOF
}

// Server.dispatch implements the dispatch operation for the Server receiver.
func (s *Server) dispatch(req JsonRpcRequest) JsonRpcResponse {
	switch req.Method {
	case "initialize":
		return s.handleInitialize(req.ID)
	case "tools/list":
		return s.handleToolsList(req.ID)
	case "tools/call":
		return s.handleToolsCall(req.ID, req.Params)
	default:
		return JsonRpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &JsonRpcError{
				Code:    -32601,
				Message: fmt.Sprintf("method not found: %s", req.Method),
			},
		}
	}
}

// Server.handleInitialize implements the handle initialize operation for the Server receiver.
func (s *Server) handleInitialize(id JsonRpcId) JsonRpcResponse {
	result := McpInitializeResult{
		ProtocolVersion: ProtocolVersion,
		Capabilities:    map[string]interface{}{"tools": struct{}{}},
		ServerInfo: McpInitializeServerInfo{
			Name:    s.spec.ServerName,
			Version: s.spec.ServerVersion,
		},
	}
	return JsonRpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	}
}

// Server.handleToolsList implements the handle tools list operation for the Server receiver.
func (s *Server) handleToolsList(id JsonRpcId) JsonRpcResponse {
	result := McpListToolsResult{
		Tools: s.spec.Tools,
	}
	return JsonRpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	}
}

// Server.handleToolsCall implements the handle tools call operation for the Server receiver.
func (s *Server) handleToolsCall(id JsonRpcId, params json.RawMessage) JsonRpcResponse {
	if len(params) == 0 || string(params) == "null" {
		return s.invalidParams(id, "missing params for tools/call")
	}

	var call McpToolCallParams
	if err := json.Unmarshal(params, &call); err != nil {
		return s.invalidParams(id, fmt.Sprintf("invalid tools/call params: %v", err))
	}

	args := call.Arguments
	if args == nil {
		args = make(map[string]interface{})
	}

	text, err := s.spec.ToolHandler(call.Name, json.RawMessage(fmt.Sprintf("%v", args)))
	isError := false
	if err != nil {
		text = err.Error()
		isError = true
	}

	content := McpToolCallContent{
		Type: "text",
		Data: map[string]interface{}{"text": text},
	}

	result := McpToolCallResult{
		Content: []McpToolCallContent{content},
		IsError: &isError,
	}

	return JsonRpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	}
}

// Server.invalidParams implements the invalid params operation for the Server receiver.
func (s *Server) invalidParams(id JsonRpcId, message string) JsonRpcResponse {
	return JsonRpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: &JsonRpcError{
			Code:    -32602,
			Message: message,
		},
	}
}

// writeResponse serializes and writes a JSON-RPC response to stdout using LSP framing.
func (s *Server) writeResponse(resp JsonRpcResponse) {
	body, err := json.Marshal(resp)
	if err != nil {
		s.writeError(JsonRpcId{Value: nil}, -32603, fmt.Sprintf("internal error: %v", err))
		return
	}

	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(body))
	fmt.Fprint(s.out, header)
	fmt.Fprint(s.out, string(body))
	s.out.(interface{ Flush() error }).Flush() // best-effort flush if available
}

// writeError writes a JSON-RPC error response.
func (s *Server) writeError(id JsonRpcId, code int, message string) {
	resp := JsonRpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: &JsonRpcError{
			Code:    code,
			Message: message,
		},
	}
	s.writeResponse(resp)
}
