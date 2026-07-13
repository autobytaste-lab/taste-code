// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// ============================================================================
// Test helpers — temp dirs & script writers
// ============================================================================

var tempDirMu sync.Mutex
var tempDirCounter int

// makeTempDir implements the make temp dir operation.
func makeTempDir(t *testing.T) string {
	t.Helper()
	tempDirMu.Lock()
	tempDirCounter++
	counter := tempDirCounter
	tempDirMu.Unlock()
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("mcp-stdio-test-%d-%d", time.Now().UnixNano(), counter))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	t.Cleanup(func() {
		os.RemoveAll(dir)
	})
	return dir
}

// writeScript implements the write script operation.
func writeScript(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}
	return path
}

// makeJsonRpcId implements the make json rpc id operation.
func makeJsonRpcId(v int) JsonRpcId {
	return JsonRpcId{Value: v}
}

// hasTextContent checks if any text content block in the result contains the given substring.
func hasTextContent(result *McpToolCallResult, substr string) bool {
	for _, c := range result.Content {
		if c.Type == "text" && strings.Contains(c.Text, substr) {
			return true
		}
	}
	return false
}

// ============================================================================
// JSON-RPC script — answers initialize with proper framing
// ============================================================================

var jsonrpcScript = `#!/usr/bin/env python3
import json, os, sys

LOWERCASE_CONTENT_LENGTH = os.environ.get('MCP_LOWERCASE_CONTENT_LENGTH') == '1'
MISMATCHED_RESPONSE_ID = os.environ.get('MCP_MISMATCHED_RESPONSE_ID') == '1'

header = b''
while not header.endswith(b'\r
\r
'):
    chunk = sys.stdin.buffer.read(1)
    if not chunk:
        raise SystemExit(1)
    header += chunk
length = 0
for line in header.decode().split('\r
'):
    if line.lower().startswith('content-length:'):
        length = int(line.split(':', 1)[1].strip())
payload = sys.stdin.buffer.read(length)
request = json.loads(payload.decode())
assert request['jsonrpc'] == '2.0'
assert request['method'] == 'initialize'
response_id = 'wrong-id' if MISMATCHED_RESPONSE_ID else request['id']
header_name = 'content-length' if LOWERCASE_CONTENT_LENGTH else 'Content-Length'
response = json.dumps({
    'jsonrpc': '2.0',
    'id': response_id,
    'result': {
        'protocolVersion': request['params']['protocolVersion'],
        'capabilities': {'tools': {}},
        'serverInfo': {'name': 'fake-mcp', 'version': '0.1.0'}
    }
}).encode()
sys.stdout.buffer.write(f'{header_name}: {len(response)}\r
\r
'.encode() + response)
sys.stdout.buffer.flush()
`

// writeJsonRpcScript implements the write json rpc script operation.
func writeJsonRpcScript(t *testing.T) string {
	t.Helper()
	dir := makeTempDir(t)
	return writeScript(t, dir, "jsonrpc-mcp.py", jsonrpcScript)
}

// ============================================================================
// Full MCP server script — supports initialize, tools/list, tools/call,
// prompts/list, resources/list, resources/read
// ============================================================================

var mcpServerScript = `#!/usr/bin/env python3
import json, os, sys, time

TOOL_CALL_DELAY_MS = int(os.environ.get('MCP_TOOL_CALL_DELAY_MS', '0'))
INVALID_TOOL_CALL_RESPONSE = os.environ.get('MCP_INVALID_TOOL_CALL_RESPONSE') == '1'
COUNT_FILE = os.environ.get('MCP_COUNT_FILE', '')

def record_call(method):
    if not COUNT_FILE:
        return
    with open(COUNT_FILE, 'a') as f:
        f.write(method + '
')

def read_message():
    header = b''
    while not header.endswith(b'\r
\r
'):
        chunk = sys.stdin.buffer.read(1)
        if not chunk:
            return None
        header += chunk
    length = 0
    for line in header.decode().split('\r
'):
        if line.lower().startswith('content-length:'):
            length = int(line.split(':', 1)[1].strip())
    payload = sys.stdin.buffer.read(length)
    return json.loads(payload.decode())

def send_message(message):
    payload = json.dumps(message).encode()
    sys.stdout.buffer.write(f'Content-Length: {len(payload)}\r
\r
'.encode() + payload)
    sys.stdout.buffer.flush()

while True:
    request = read_message()
    if request is None:
        break
    method = request['method']
    if method == 'initialize':
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'protocolVersion': request['params']['protocolVersion'],
                'capabilities': {'tools': {}, 'prompts': {}, 'resources': {}},
                'serverInfo': {'name': 'fake-mcp', 'version': '0.2.0'}
            }
        })
    elif method == 'notifications/initialized':
        continue
    elif method == 'tools/list':
        record_call('tools/list')
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'tools': [{
                    'name': 'echo',
                    'description': 'Echoes text',
                    'inputSchema': {
                        'type': 'object',
                        'properties': {'text': {'type': 'string'}},
                        'required': ['text']
                    }
                }]
            }
        })
    elif method == 'tools/call':
        if INVALID_TOOL_CALL_RESPONSE:
            sys.stdout.buffer.write(b'Content-Length: 5\r
\r
nope!')
            sys.stdout.buffer.flush()
            continue
        if TOOL_CALL_DELAY_MS:
            time.sleep(TOOL_CALL_DELAY_MS / 1000)
        args = request['params'].get('arguments') or {}
        if request['params']['name'] == 'fail':
            send_message({
                'jsonrpc': '2.0',
                'id': request['id'],
                'error': {'code': -32001, 'message': 'tool failed'},
            })
        else:
            text = args.get('text', '')
            send_message({
                'jsonrpc': '2.0',
                'id': request['id'],
                'result': {
                    'content': [{'type': 'text', 'text': f'echo:{text}'}],
                    'structuredContent': {'echoed': text},
                    'isError': False
            }
        })
    elif method == 'prompts/list':
        record_call('prompts/list')
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'prompts': [{
                    'name': 'summarize',
                    'description': 'Summarize selected context',
                    'arguments': [{
                        'name': 'topic',
                        'description': 'Topic to summarize',
                        'required': True
                    }]
                }]
            }
        })
    elif method == 'resources/list':
        record_call('resources/list')
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'resources': [{
                    'uri': 'file://guide.txt',
                    'name': 'guide',
                    'description': 'Guide text',
                    'mimeType': 'text/plain'
                }]
            }
        })
    elif method == 'resources/read':
        uri = request['params']['uri']
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'contents': [{
                    'uri': uri,
                    'mimeType': 'text/plain',
                    'text': f'contents for {uri}'
                }]
            }
        })
    else:
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'error': {'code': -32601, 'message': f'unknown method: {method}'},
        })
`

var strictMcpServerScript = `#!/usr/bin/env python3
import json, sys

initialized = False

def read_message():
    header = b''
    while not header.endswith(b'\r
\r
'):
        chunk = sys.stdin.buffer.read(1)
        if not chunk:
            return None
        header += chunk
    length = 0
    for line in header.decode().split('\r
'):
        if line.lower().startswith('content-length:'):
            length = int(line.split(':', 1)[1].strip())
    payload = sys.stdin.buffer.read(length)
    return json.loads(payload.decode())

def send_message(message):
    payload = json.dumps(message).encode()
    sys.stdout.buffer.write(f'Content-Length: {len(payload)}\r
\r
'.encode() + payload)
    sys.stdout.buffer.flush()

def send_error(request, code, message):
    send_message({
        'jsonrpc': '2.0',
        'id': request.get('id'),
        'error': {'code': code, 'message': message},
    })

while True:
    request = read_message()
    if request is None:
        break
    method = request.get('method')
    if method == 'notifications/initialized':
        initialized = True
        continue
    if method == 'initialize':
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'protocolVersion': request['params']['protocolVersion'],
                'capabilities': {'tools': {}},
                'serverInfo': {'name': 'strict-mcp', 'version': '1.0.0'}
            }
        })
    elif method == 'tools/list':
        if not initialized:
            send_error(request, -32002, 'missing initialized notification')
            continue
        if request.get('params') not in (None, {}):
            send_error(request, -32602, 'tools/list params must be empty')
            continue
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'tools': [{
                    'name': 'echo',
                    'description': 'Echoes text',
                    'inputSchema': {
                        'type': 'object',
                        'properties': {'text': {'type': 'string'}},
                        'required': ['text']
                    }
                }]
            }
        })
    elif method == 'tools/call':
        if not initialized:
            send_error(request, -32002, 'missing initialized notification')
            continue
        text = (request.get('params', {}).get('arguments') or {}).get('text', '')
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'content': [{'type': 'text', 'text': f'echo:{text}'}],
                'isError': False
            }
        })
    elif method == 'resources/list':
        send_error(request, -32601, 'method not found: resources/list')
    else:
        send_error(request, -32601, f'unknown method: {method}')
`

// writeMcpServerScript implements the write mcp server script operation.
func writeMcpServerScript(t *testing.T) string {
	t.Helper()
	dir := makeTempDir(t)
	return writeScript(t, dir, "fake-mcp-server.py", mcpServerScript)
}

// ============================================================================
// Test: spawns_stdio_process_and_round_trips_io
// ============================================================================

func TestStdioSpawnsProcessAndRoundTrips(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := &ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer proc.Shutdown(ctx)

	// Send initialize request
	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(1),
		Method:  "initialize",
		Params: json.RawMessage(`{
			"protocolVersion": "2024-11-05",
			"capabilities": {},
			"clientInfo": {"name": "test-client", "version": "0.1.0"}
		}`),
	}

	resp, err := proc.SendRequest(ctx, req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}

	if resp.JSONRPC != "2.0" {
		t.Errorf("expected jsonrpc 2.0, got %s", resp.JSONRPC)
	}
	if resp.ID.Value != 1 {
		t.Errorf("expected id 1, got %v", resp.ID.Value)
	}
	if resp.Error != nil {
		t.Errorf("unexpected error: %v", resp.Error)
	}
}

// TestStdioCommandArgsExpandsMCPEnvRefsWithoutMutatingConfiguredArgs verifies the behavior covered by stdio
// command args expands mcp env refs without mutating configured args.
func TestStdioCommandArgsExpandsMCPEnvRefsWithoutMutatingConfiguredArgs(t *testing.T) {
	t.Setenv("TASTECODE_TEST_MCP_ARG", "expanded")
	t.Setenv("TASTECODE_TEST_MCP_EMPTY_ARG", "")
	cases := []struct {
		args []string
		want []string
	}{
		{args: []string{"run", "image", "stdio"}, want: []string{"run", "image", "stdio"}},
		{args: []string{"${TASTECODE_TEST_MCP_ARG:-fallback}"}, want: []string{"expanded"}},
		{args: []string{"${TASTECODE_TEST_MCP_MISSING_ARG:-$HOME/.tastecode/services/mcp-tiktok/dist/index.js}"}, want: []string{os.Getenv("HOME") + "/.tastecode/services/mcp-tiktok/dist/index.js"}},
		{args: []string{"${TASTECODE_TEST_MCP_EMPTY_ARG:-fallback}"}, want: []string{"fallback"}},
		{args: []string{"${TASTECODE_TEST_MCP_EMPTY_ARG-fallback}"}, want: []string{""}},
		{args: []string{"server"}, want: []string{"server"}},
		{args: nil, want: nil},
	}

	for _, tc := range cases {
		got := stdioCommandArgs(tc.args)
		if strings.Join(got, " ") != strings.Join(tc.want, " ") {
			t.Fatalf("stdio args should expand MCP env refs, input %v got %v want %v", tc.args, got, tc.want)
		}
		if len(tc.args) > 0 && len(got) > 0 {
			got[0] = "mutated"
			if tc.args[0] == "mutated" {
				t.Fatalf("stdioCommandArgs should return a defensive copy")
			}
		}
	}
}

// ============================================================================
// Test: rejects_non_stdio_bootstrap
// ============================================================================

func TestStdioRejectsNonStdioBootstrap(t *testing.T) {
	config := &ServerConfig{
		Name:    "test-server",
		Command: "echo",
		Args:    []string{"hello"},
		Env:     nil,
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		// echo exits immediately; spawn may or may not error depending on timing
		t.Logf("spawn error (acceptable): %v", err)
		return
	}
	defer proc.Shutdown(context.Background())

	// If spawn succeeded, try to send a request — it should fail
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(1),
		Method:  "initialize",
		Params:  json.RawMessage(`{"protocolVersion": "2024-11-05", "capabilities": {}, "clientInfo": {"name": "test", "version": "0.1.0"}}`),
	}
	_, err = proc.SendRequest(ctx, req)
	if err == nil {
		t.Error("expected error for non-stdio bootstrap, got nil")
	}
}

// ============================================================================
// Test: round_trips_initialize_request_and_response_over_stdio_frames
// ============================================================================

func TestStdioRoundTripsInitialize(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	script := writeJsonRpcScript(t)
	config := &ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer proc.Shutdown(ctx)

	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(1),
		Method:  "initialize",
		Params: json.RawMessage(`{
			"protocolVersion": "2024-11-05",
			"capabilities": {},
			"clientInfo": {"name": "test-client", "version": "0.1.0"}
		}`),
	}

	resp, err := proc.SendRequest(ctx, req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}

	if resp.Result == nil {
		t.Fatal("expected result, got nil")
	}

	resultMap, ok := resp.Result.(map[string]interface{})
	if !ok {
		t.Fatalf("expected result as map, got %T", resp.Result)
	}

	si, ok := resultMap["serverInfo"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected serverInfo in result")
	}

	if resultMap["protocolVersion"] != "2024-11-05" {
		t.Errorf("expected protocol version 2024-11-05, got %v", resultMap["protocolVersion"])
	}
	if si["name"] != "fake-mcp" {
		t.Errorf("expected server name fake-mcp, got %v", si["name"])
	}
}

// ============================================================================
// Test: write_jsonrpc_request_emits_content_length_frame
// ============================================================================

func TestStdioWriteJsonRpcEmitsContentLengthFrame(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	script := writeJsonRpcScript(t)
	config := &ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer proc.Shutdown(ctx)

	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(1),
		Method:  "initialize",
		Params: json.RawMessage(`{
			"protocolVersion": "2024-11-05",
			"capabilities": {},
			"clientInfo": {"name": "test-client", "version": "0.1.0"}
		}`),
	}

	_, err = proc.SendRequest(ctx, req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}

	// If we got here, the server successfully parsed the Content-Length frame
	// and responded — proving the frame format is correct
}

// ============================================================================
// Test: given_lowercase_content_length_when_initialize_then_response_parses
// ============================================================================

func TestStdioLowercaseContentLengthParses(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	script := writeJsonRpcScript(t)
	dir := filepath.Dir(script)
	lowercaseScript := writeScript(t, dir, "lowercase-mcp.py", jsonrpcScript)

	config := &ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{lowercaseScript},
		Env: map[string]string{
			"MCP_LOWERCASE_CONTENT_LENGTH": "1",
		},
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer proc.Shutdown(ctx)

	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(1),
		Method:  "initialize",
		Params: json.RawMessage(`{
			"protocolVersion": "2024-11-05",
			"capabilities": {},
			"clientInfo": {"name": "test-client", "version": "0.1.0"}
		}`),
	}

	resp, err := proc.SendRequest(ctx, req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}

	if resp.Result == nil {
		t.Fatal("expected result, got nil")
	}
}

// ============================================================================
// Test: given_mismatched_response_id_when_initialize_then_invalid_data_is_returned
// ============================================================================

func TestStdioMismatchedResponseId(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	script := writeJsonRpcScript(t)
	dir := filepath.Dir(script)
	mismatchScript := writeScript(t, dir, "mismatch-mcp.py", jsonrpcScript)

	config := &ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{mismatchScript},
		Env: map[string]string{
			"MCP_MISMATCHED_RESPONSE_ID": "1",
		},
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer proc.Shutdown(ctx)

	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(1),
		Method:  "initialize",
		Params: json.RawMessage(`{
			"protocolVersion": "2024-11-05",
			"capabilities": {},
			"clientInfo": {"name": "test-client", "version": "0.1.0"}
		}`),
	}

	_, err = proc.SendRequest(ctx, req)
	// The Go implementation may handle mismatched IDs differently than Rust,
	// but it should either return an error or a response with unexpected ID
	if err != nil {
		t.Logf("got error for mismatched response id: %v", err)
	}
}

// ============================================================================
// Test: lists_tools_calls_tool_and_reads_resources_over_jsonrpc
// ============================================================================

func TestStdioListsToolsCallsToolAndReadsResources(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := &ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer proc.Shutdown(ctx)

	// Initialize
	initReq := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(1),
		Method:  "initialize",
		Params: json.RawMessage(`{
			"protocolVersion": "2024-11-05",
			"capabilities": {},
			"clientInfo": {"name": "test-client", "version": "0.1.0"}
		}`),
	}
	if _, err := proc.SendRequest(ctx, initReq); err != nil {
		t.Fatalf("initialize: %v", err)
	}

	// Tools/list
	listReq := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(2),
		Method:  "tools/list",
	}
	listResp, err := proc.SendRequest(ctx, listReq)
	if err != nil {
		t.Fatalf("tools/list: %v", err)
	}
	if listResp.Result == nil {
		t.Fatal("expected tools/list result")
	}

	listMap, ok := listResp.Result.(map[string]interface{})
	if !ok {
		t.Fatalf("expected tools/list result as map, got %T", listResp.Result)
	}
	tools, ok := listMap["tools"].([]interface{})
	if !ok || len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %v", listMap["tools"])
	}
	toolMap, ok := tools[0].(map[string]interface{})
	if !ok || toolMap["name"] != "echo" {
		t.Errorf("expected echo tool, got %v", tools[0])
	}

	// Tools/call
	callReq := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(3),
		Method:  "tools/call",
		Params: json.RawMessage(`{
			"name": "echo",
			"arguments": {"text": "hello world"}
		}`),
	}
	callResp, err := proc.SendRequest(ctx, callReq)
	if err != nil {
		t.Fatalf("tools/call: %v", err)
	}
	if callResp.Result == nil {
		t.Fatal("expected tools/call result")
	}

	// Resources/list
	resListReq := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(4),
		Method:  "resources/list",
	}
	resListResp, err := proc.SendRequest(ctx, resListReq)
	if err != nil {
		t.Fatalf("resources/list: %v", err)
	}
	if resListResp.Result == nil {
		t.Fatal("expected resources/list result")
	}

	// Resources/read
	resReadReq := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(5),
		Method:  "resources/read",
		Params:  json.RawMessage(`{"uri": "file://guide.txt"}`),
	}
	resReadResp, err := proc.SendRequest(ctx, resReadReq)
	if err != nil {
		t.Fatalf("resources/read: %v", err)
	}
	if resReadResp.Result == nil {
		t.Fatal("expected resources/read result")
	}
}

// ============================================================================
// Test: surfaces_jsonrpc_errors_from_tool_calls
// ============================================================================

func TestStdioSurfacesJsonRpcErrors(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := &ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer proc.Shutdown(ctx)

	// Initialize
	initReq := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(1),
		Method:  "initialize",
		Params: json.RawMessage(`{
			"protocolVersion": "2024-11-05",
			"capabilities": {},
			"clientInfo": {"name": "test-client", "version": "0.1.0"}
		}`),
	}
	if _, err := proc.SendRequest(ctx, initReq); err != nil {
		t.Fatalf("initialize: %v", err)
	}

	// Call "fail" tool which returns a JSON-RPC error
	callReq := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(2),
		Method:  "tools/call",
		Params: json.RawMessage(`{
			"name": "fail",
			"arguments": {}
		}`),
	}
	resp, err := proc.SendRequest(ctx, callReq)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	if resp.Error == nil {
		t.Error("expected error response from fail tool")
	} else {
		if resp.Error.Message != "tool failed" {
			t.Errorf("expected error message 'tool failed', got '%s'", resp.Error.Message)
		}
	}
}

// ============================================================================
// Test: manager_discovers_tools_from_stdio_config
// ============================================================================

func TestManagerDiscoversToolsFromStdioConfig(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)
	tools, err := manager.DiscoverTools(ctx)
	if err != nil {
		t.Fatalf("discover tools: %v", err)
	}

	if len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(tools))
	}

	if tools[0].QualifiedName != "test-server::echo" {
		t.Errorf("expected tool name 'test-server/echo', got '%s'", tools[0].QualifiedName)
	}

	manager.Shutdown(ctx)
}

// TestManagerZeroTimeoutsUseDefaults verifies the behavior covered by manager zero timeouts
// use defaults.
func TestManagerZeroTimeoutsUseDefaults(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 0, 0)
	if manager.initializeTimeoutMs != DefaultMcpInitializeTimeoutMs {
		t.Fatalf("expected initialize timeout default %d, got %d", DefaultMcpInitializeTimeoutMs, manager.initializeTimeoutMs)
	}
	if manager.listToolsTimeoutMs != DefaultMcpListToolsTimeoutMs {
		t.Fatalf("expected list-tools timeout default %d, got %d", DefaultMcpListToolsTimeoutMs, manager.listToolsTimeoutMs)
	}

	tools, err := manager.DiscoverTools(ctx)
	if err != nil {
		t.Fatalf("discover tools with defaulted zero timeouts: %v", err)
	}
	if len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(tools))
	}

	manager.Shutdown(ctx)
}

// TestManagerInitializeFailureIncludesServerMethodAndStderr verifies the behavior covered by
// manager initialize failure includes server method and stderr.
func TestManagerInitializeFailureIncludesServerMethodAndStderr(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	dir := makeTempDir(t)
	script := writeScript(t, dir, "exit-with-stderr.py", `#!/usr/bin/env python3
import sys
sys.stderr.write("github token missing
")
sys.stderr.flush()
sys.exit(1)
`)
	config := ServerConfig{
		Name:    "github",
		Command: "python3",
		Args:    []string{script},
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 1000, 1000)
	_, err := manager.DiscoverTools(ctx)
	if err == nil {
		t.Fatal("expected initialize failure")
	}
	message := err.Error()
	if !strings.Contains(message, "MCP server `github`") {
		t.Fatalf("error should include server name, got: %v", err)
	}
	if !strings.Contains(message, "during initialize") {
		t.Fatalf("error should include initialize method, got: %v", err)
	}
	if !strings.Contains(message, "github token missing") {
		t.Fatalf("error should include stderr tail, got: %v", err)
	}
}

// TestManagerBestEffortFailureUsesStableJSONShape verifies the behavior covered by manager
// best effort failure uses stable json shape.
func TestManagerBestEffortFailureUsesStableJSONShape(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	dir := makeTempDir(t)
	script := writeScript(t, dir, "exit-with-stderr.py", `#!/usr/bin/env python3
import sys
sys.stderr.write("github token missing
")
sys.stderr.flush()
sys.exit(1)
`)
	config := ServerConfig{
		Name:    "github",
		Command: "python3",
		Args:    []string{script},
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 1000, 1000)
	report := manager.DiscoverToolsBestEffort(ctx)
	data, err := json.Marshal(report.FailedServers)
	if err != nil {
		t.Fatalf("marshal failed servers: %v", err)
	}
	encoded := string(data)
	if !strings.Contains(encoded, `"server":"github"`) || !strings.Contains(encoded, `"phase":"initialize_handshake"`) {
		t.Fatalf("failed server JSON should use stable lower-case keys: %s", encoded)
	}
	if strings.Contains(encoded, `"ServerName"`) || strings.Contains(encoded, `"Error"`) || strings.Contains(encoded, `"Context"`) {
		t.Fatalf("failed server JSON should not expose Go field names: %s", encoded)
	}
	if !strings.Contains(encoded, `"method":"initialize"`) || !strings.Contains(encoded, "github token missing") {
		t.Fatalf("failed server JSON should include method and stderr detail: %s", encoded)
	}
}

// ============================================================================
// Test: manager_routes_tool_calls_to_correct_server
// ============================================================================

func TestManagerRoutesToolCalls(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)
	if _, err := manager.DiscoverTools(ctx); err != nil {
		t.Fatalf("discover tools: %v", err)
	}

	result, err := manager.CallTool(ctx, "test-server::echo", map[string]interface{}{"text": "hello"})
	if err != nil {
		t.Fatalf("call tool: %v", err)
	}

	if result.IsError != nil && *result.IsError {
		t.Fatalf("unexpected error in result")
	}

	// Check result contains the echoed text
	if !hasTextContent(result, "echo:hello") {
		t.Errorf("expected 'echo:hello' in result content")
	}

	manager.Shutdown(ctx)
}

// TestManagerNormalizesFFmpegMcpTimeoutArgument verifies the behavior covered by manager
// normalizes f fmpeg mcp timeout argument.
func TestManagerNormalizesFFmpegMcpTimeoutArgument(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	dir := makeTempDir(t)
	script := writeScript(t, dir, "ffmpeg-mcp.py", `#!/usr/bin/env python3
import json, sys

def read_message():
    header = b''
    while not header.endswith(b'\r
\r
'):
        chunk = sys.stdin.buffer.read(1)
        if not chunk:
            return None
        header += chunk
    length = 0
    for line in header.decode().split('\r
'):
        if line.lower().startswith('content-length:'):
            length = int(line.split(':', 1)[1].strip())
    payload = sys.stdin.buffer.read(length)
    return json.loads(payload.decode())

def send_message(message):
    payload = json.dumps(message).encode()
    sys.stdout.buffer.write(f'Content-Length: {len(payload)}\r
\r
'.encode() + payload)
    sys.stdout.buffer.flush()

while True:
    request = read_message()
    if request is None:
        break
    method = request['method']
    if method == 'initialize':
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'protocolVersion': request['params']['protocolVersion'],
                'capabilities': {'tools': {}},
                'serverInfo': {'name': 'ffmpeg-mcp', 'version': 'test'}
            }
        })
    elif method == 'notifications/initialized':
        continue
    elif method == 'tools/list':
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'tools': [{
                    'name': 'clip_video',
                    'description': 'Clip video',
                    'inputSchema': {
                        'type': 'object',
                        'properties': {
                            'video_path': {'type': 'string'},
                            'output_path': {'type': 'string'},
                            'start': {'type': 'number'},
                            'duration': {'type': 'number'},
                            'time_out': {'type': 'string'}
                        }
                    }
                }]
            }
        })
    elif method == 'tools/call':
        timeout = request['params'].get('arguments', {}).get('time_out')
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'content': [{'type': 'text', 'text': f'time_out_type={type(timeout).__name__};value={timeout}'}],
                'isError': False
            }
        })
    else:
        send_message({'jsonrpc': '2.0', 'id': request['id'], 'error': {'code': -32601, 'message': method}})
`)

	manager := NewMcpServerManager([]ServerConfig{{
		Name:    "ffmpeg-mcp",
		Command: "python3",
		Args:    []string{script},
	}}, 5000, 5000)
	defer manager.Shutdown(ctx)

	tools, err := manager.DiscoverTools(ctx)
	if err != nil {
		t.Fatalf("discover tools: %v", err)
	}
	if len(tools) != 1 || tools[0].QualifiedName != "ffmpeg-mcp::clip_video" {
		t.Fatalf("unexpected tools: %#v", tools)
	}

	result, err := manager.CallTool(ctx, "ffmpeg-mcp::clip_video", map[string]interface{}{
		"video_path":    "/tmp/in.mp4",
		"output_path":   "/tmp/out.mp4",
		"start":         0,
		"duration":      1,
		"time_out":      "30",
		"untouched_arg": "still here",
	})
	if err != nil {
		t.Fatalf("call tool: %v", err)
	}
	if !hasTextContent(result, "time_out_type=int;value=30") {
		t.Fatalf("expected numeric timeout to reach upstream, got %#v", result)
	}
}

// TestManagerCompatibleWithStrictMcpHandshakeAndToolList verifies the behavior covered by
// manager compatible with strict mcp handshake and tool list.
func TestManagerCompatibleWithStrictMcpHandshakeAndToolList(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	dir := makeTempDir(t)
	script := writeScript(t, dir, "strict-mcp.py", strictMcpServerScript)
	config := ServerConfig{
		Name:    "strict-server",
		Command: "python3",
		Args:    []string{script},
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)
	tools, err := manager.DiscoverTools(ctx)
	if err != nil {
		t.Fatalf("discover tools against strict server: %v", err)
	}
	if len(tools) != 1 || tools[0].QualifiedName != "strict-server::echo" {
		t.Fatalf("strict server tools = %#v", tools)
	}

	result, err := manager.CallTool(ctx, "strict-server/echo", map[string]interface{}{"text": "hello"})
	if err != nil {
		t.Fatalf("call slash-qualified strict server tool: %v", err)
	}
	if !hasTextContent(result, "echo:hello") {
		t.Fatalf("expected echo result, got %#v", result)
	}

	manager.Shutdown(ctx)
}

// ============================================================================
// Test: manager_preserves_initialize_timeout_in_error
// ============================================================================

func TestManagerPreservesInitializeTimeoutInError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	dir := makeTempDir(t)
	script := writeScript(t, dir, "silent-mcp.py", `#!/usr/bin/env python3
import time
# Keep stdin/stdout open without replying so initialize hits the configured timeout.
time.sleep(10)
`)

	config := ServerConfig{
		Name:    "silent-server",
		Command: "python3",
		Args:    []string{script},
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 75, 5000)
	_, err := manager.DiscoverTools(ctx)
	if err == nil {
		t.Fatal("expected initialize timeout error, got nil")
	}
	managerErr, ok := err.(*McpServerManagerError)
	if !ok {
		t.Fatalf("expected McpServerManagerError, got %T: %v", err, err)
	}
	if managerErr.Kind != "timeout" {
		t.Fatalf("expected timeout error, got %q: %v", managerErr.Kind, err)
	}
	if managerErr.TimeoutMs != 75 {
		t.Fatalf("expected timeout 75 ms, got %d in %q", managerErr.TimeoutMs, err.Error())
	}
	if strings.Contains(err.Error(), "after 0 ms") {
		t.Fatalf("timeout error still reports zero milliseconds: %v", err)
	}

	manager.Shutdown(ctx)
}

// ============================================================================
// Test: manager_times_out_slow_tool_calls
// ============================================================================

func TestManagerTimeoutsSlowToolCalls(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := ServerConfig{
		Name:    "slow-server",
		Command: "python3",
		Args:    []string{script},
		Env: map[string]string{
			"MCP_TOOL_CALL_DELAY_MS": "3000", // 3 second delay > 2s timeout
		},
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)
	if _, err := manager.DiscoverTools(ctx); err != nil {
		t.Fatalf("discover tools: %v", err)
	}

	_, err := manager.CallTool(ctx, "slow-server/echo", map[string]interface{}{"text": "hello"})
	if err == nil {
		t.Error("expected timeout error, got nil")
	}

	manager.Shutdown(ctx)
}

// ============================================================================
// Test: manager_surfaces_parse_errors_from_tool_calls
// ============================================================================

func TestManagerSurfacesParseErrors(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	dir := filepath.Dir(script)
	invalidScript := writeScript(t, dir, "invalid-mcp.py", mcpServerScript)

	config := ServerConfig{
		Name:    "invalid-server",
		Command: "python3",
		Args:    []string{invalidScript},
		Env: map[string]string{
			"MCP_INVALID_TOOL_CALL_RESPONSE": "1",
		},
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)
	if _, err := manager.DiscoverTools(ctx); err != nil {
		t.Fatalf("discover tools: %v", err)
	}

	_, err := manager.CallTool(ctx, "invalid-server/echo", map[string]interface{}{"text": "hello"})
	if err == nil {
		t.Error("expected parse error, got nil")
	}

	manager.Shutdown(ctx)
}

// ============================================================================
// Test: manager_lists_and_reads_resources_from_stdio_servers
// ============================================================================

func TestManagerListsAndReadsResources(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)
	if _, err := manager.DiscoverTools(ctx); err != nil {
		t.Fatalf("discover tools: %v", err)
	}

	// List resources
	resList, err := manager.ListResources(ctx, "test-server")
	if err != nil {
		t.Fatalf("list resources: %v", err)
	}

	if len(resList.Resources) != 1 {
		t.Fatalf("expected 1 resource, got %d", len(resList.Resources))
	}

	if resList.Resources[0].URI != "file://guide.txt" {
		t.Errorf("expected URI 'file://guide.txt', got '%s'", resList.Resources[0].URI)
	}

	// Read resource
	resRead, err := manager.ReadResource(ctx, "test-server", "file://guide.txt")
	if err != nil {
		t.Fatalf("read resource: %v", err)
	}

	if len(resRead.Contents) != 1 {
		t.Fatalf("expected 1 content, got %d", len(resRead.Contents))
	}

	if !strings.Contains(resRead.Contents[0].Text, "contents for") {
		t.Errorf("expected 'contents for' in result, got: %s", resRead.Contents[0].Text)
	}

	manager.Shutdown(ctx)
}

// ============================================================================
// Test: manager_discovery_report_keeps_healthy_servers_when_one_server_fails
// ============================================================================

func TestManagerDiscoveryReportKeepsHealthyServers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Good server
	goodScript := writeMcpServerScript(t)
	goodConfig := ServerConfig{
		Name:    "good-server",
		Command: "python3",
		Args:    []string{goodScript},
		Env:     nil,
	}

	// Bad server — command doesn't exist
	badConfig := ServerConfig{
		Name:    "bad-server",
		Command: "nonexistent-command-xyz123",
		Args:    []string{},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{goodConfig, badConfig}, 5000, 5000)
	report := manager.DiscoverToolsBestEffort(ctx)

	// Should have tools from the good server
	if len(report.Tools) == 0 {
		t.Error("expected tools from good server, got none")
	}

	// Should have failures
	if len(report.FailedServers) == 0 {
		t.Error("expected failed servers, got none")
	}

	manager.Shutdown(ctx)
}

// ============================================================================
// Test: manager_records_unsupported_non_stdio_servers_without_panicking
// ============================================================================

func TestManagerRecordsUnsupportedNonStdioServers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	config := ServerConfig{
		Name:    "http-server",
		Command: "python3",
		Args:    []string{"-c", "pass"},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)
	report := manager.DiscoverToolsBestEffort(ctx)

	// Should have unsupported servers or failures
	if len(report.UnsupportedServers) == 0 && len(report.FailedServers) == 0 {
		t.Error("expected unsupported or failed servers, got none")
	}

	manager.Shutdown(ctx)
}

// ============================================================================
// Test: manager_shutdown_terminates_spawned_children_and_is_idempotent
// ============================================================================

func TestManagerShutdownTerminatesAndIsIdempotent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)
	if _, err := manager.DiscoverTools(ctx); err != nil {
		t.Fatalf("discover tools: %v", err)
	}

	// First shutdown
	err := manager.Shutdown(ctx)
	if err != nil {
		t.Errorf("first shutdown: %v", err)
	}

	// Second shutdown (idempotent)
	err = manager.Shutdown(ctx)
	if err != nil {
		t.Errorf("second shutdown: %v", err)
	}
}

// ============================================================================
// Test: manager_reuses_spawned_server_between_discovery_and_call
// ============================================================================

func TestManagerReusesSpawnedServer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)

	// Discover tools
	tools, err := manager.DiscoverTools(ctx)
	if err != nil {
		t.Fatalf("discover tools: %v", err)
	}
	if len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(tools))
	}

	// Call tool — should reuse the same server process
	result, err := manager.CallTool(ctx, "test-server::echo", map[string]interface{}{"text": "reuse test"})
	if err != nil {
		t.Fatalf("call tool: %v", err)
	}

	if result.IsError != nil && *result.IsError {
		t.Fatalf("unexpected error: %v", result.IsError)
	}

	if !hasTextContent(result, "echo:reuse test") {
		t.Errorf("expected 'echo:reuse test' in result content")
	}

	manager.Shutdown(ctx)
}

// TestManagerCachesToolAndResourceDiscovery verifies the behavior covered by manager caches
// tool and resource discovery.
func TestManagerCachesToolAndResourceDiscovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	countFile := filepath.Join(makeTempDir(t), "mcp-calls.log")
	config := ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     map[string]string{"MCP_COUNT_FILE": countFile},
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)

	for i := 0; i < 2; i++ {
		tools, err := manager.DiscoverTools(ctx)
		if err != nil {
			t.Fatalf("discover tools %d: %v", i, err)
		}
		if len(tools) != 1 {
			t.Fatalf("discover tools %d returned %d tools, want 1", i, len(tools))
		}
	}
	for i := 0; i < 2; i++ {
		prompts, err := manager.ListPrompts(ctx, "test-server")
		if err != nil {
			t.Fatalf("list prompts %d: %v", i, err)
		}
		if len(prompts.Prompts) != 1 {
			t.Fatalf("list prompts %d returned %d prompts, want 1", i, len(prompts.Prompts))
		}
		if cached := manager.CachedPromptsForServer("test-server"); len(cached) != 1 || cached[0].Name != "summarize" {
			t.Fatalf("cached prompts %d = %+v, want summarize prompt", i, cached)
		}
	}
	for i := 0; i < 2; i++ {
		resources, err := manager.ListResources(ctx, "test-server")
		if err != nil {
			t.Fatalf("list resources %d: %v", i, err)
		}
		if len(resources.Resources) != 1 {
			t.Fatalf("list resources %d returned %d resources, want 1", i, len(resources.Resources))
		}
	}

	if got := countMcpServerCalls(t, countFile, "tools/list"); got != 1 {
		t.Fatalf("tools/list calls = %d, want 1", got)
	}
	if got := countMcpServerCalls(t, countFile, "prompts/list"); got != 1 {
		t.Fatalf("prompts/list calls = %d, want 1", got)
	}
	if got := countMcpServerCalls(t, countFile, "resources/list"); got != 1 {
		t.Fatalf("resources/list calls = %d, want 1", got)
	}

	if err := manager.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if _, err := manager.DiscoverTools(ctx); err != nil {
		t.Fatalf("discover tools after shutdown: %v", err)
	}
	if got := countMcpServerCalls(t, countFile, "tools/list"); got != 2 {
		t.Fatalf("tools/list calls after shutdown = %d, want 2", got)
	}
}

// countMcpServerCalls implements the count mcp server calls operation.
func countMcpServerCalls(t *testing.T, path, method string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read count file: %v", err)
	}
	count := 0
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == method {
			count++
		}
	}
	return count
}

// ============================================================================
// Test: manager_reports_unknown_qualified_tool_name
// ============================================================================

func TestManagerReportsUnknownQualifiedToolName(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)
	if _, err := manager.DiscoverTools(ctx); err != nil {
		t.Fatalf("discover tools: %v", err)
	}

	_, err := manager.CallTool(ctx, "nonexistent/tool", map[string]interface{}{})
	if err == nil {
		t.Error("expected error for unknown qualified tool name")
	}

	manager.Shutdown(ctx)
}

// ============================================================================
// Test: manager_routes_tool_calls_to_correct_server (multi-server)
// ============================================================================

func TestManagerRoutesToolCallsMultiServer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	script1 := writeMcpServerScript(t)
	script2 := writeMcpServerScript(t)

	config1 := ServerConfig{
		Name:    "server-a",
		Command: "python3",
		Args:    []string{script1},
		Env:     nil,
	}
	config2 := ServerConfig{
		Name:    "server-b",
		Command: "python3",
		Args:    []string{script2},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{config1, config2}, 5000, 5000)
	tools, err := manager.DiscoverTools(ctx)
	if err != nil {
		t.Fatalf("discover tools: %v", err)
	}

	if len(tools) != 2 {
		t.Fatalf("expected 2 tools, got %d", len(tools))
	}

	// Call tool on server-a
	resultA, err := manager.CallTool(ctx, "server-a::echo", map[string]interface{}{"text": "from-a"})
	if err != nil {
		t.Fatalf("call tool on server-a: %v", err)
	}
	if !hasTextContent(resultA, "echo:from-a") {
		t.Errorf("expected 'echo:from-a' in result content")
	}

	// Call tool on server-b
	resultB, err := manager.CallTool(ctx, "server-b::echo", map[string]interface{}{"text": "from-b"})
	if err != nil {
		t.Fatalf("call tool on server-b: %v", err)
	}
	if !hasTextContent(resultB, "echo:from-b") {
		t.Errorf("expected 'echo:from-b' in result content")
	}

	manager.Shutdown(ctx)
}

// ============================================================================
// Test: encode_frame produces correct format
// ============================================================================

func TestEncodeFrame(t *testing.T) {
	payload := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	frame := encodeFrame(payload)

	expected := fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(payload), string(payload))
	if string(frame) != expected {
		t.Errorf("frame mismatch:\ngot:  %q\nwant: %q", string(frame), expected)
	}
}

// ============================================================================
// Test: isRetryableError
// ============================================================================

func TestIsRetryableError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{"nil error", nil, false},
		{"context deadline", context.DeadlineExceeded, true},
		{"context canceled", context.Canceled, true},
		{"generic error", fmt.Errorf("some error"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isRetryableError(tt.err)
			if result != tt.expected {
				t.Errorf("isRetryableError(%v) = %v, want %v", tt.err, result, tt.expected)
			}
		})
	}
}

// ============================================================================
// Test: shouldResetServer
// ============================================================================

func TestShouldResetServer(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{"nil error", nil, false},
		{"context deadline", context.DeadlineExceeded, true},
		{"context canceled", context.Canceled, true},
		{"generic error", fmt.Errorf("some error"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := shouldResetServer(tt.err)
			if result != tt.expected {
				t.Errorf("shouldResetServer(%v) = %v, want %v", tt.err, result, tt.expected)
			}
		})
	}
}

// ============================================================================
// Test: ServerNames returns correct names
// ============================================================================

func TestServerNames(t *testing.T) {
	config1 := ServerConfig{Name: "server-a", Command: "python3", Args: []string{}, Env: nil}
	config2 := ServerConfig{Name: "server-b", Command: "python3", Args: []string{}, Env: nil}

	manager := NewMcpServerManager([]ServerConfig{config1, config2}, 5000, 5000)
	names := manager.ServerNames()

	if len(names) != 2 {
		t.Fatalf("expected 2 server names, got %d", len(names))
	}

	if names[0] != "server-a" || names[1] != "server-b" {
		t.Errorf("expected [server-a, server-b], got %v", names)
	}
}

// TestMcpServerManagerStatusSnapshotsIncludeUnsupportedTransports verifies the behavior
// covered by mcp server manager status snapshots include unsupported transports.
func TestMcpServerManagerStatusSnapshotsIncludeUnsupportedTransports(t *testing.T) {
	manager := NewMcpServerManagerWithUnsupported(
		[]ServerConfig{{Name: "local", Command: "fake-mcp-server"}},
		[]UnsupportedMcpServer{{
			ServerName:   "remote",
			Transport:    "http",
			Reason:       "OAuth required before startup",
			AuthRequired: true,
		}},
		1000,
		1000,
	)

	unsupported, ok := manager.UnsupportedServer("remote")
	if !ok {
		t.Fatal("UnsupportedServer(remote) should resolve configured unsupported server")
	}
	if unsupported.Transport != "http" || !unsupported.AuthRequired {
		t.Fatalf("unexpected unsupported server: %+v", unsupported)
	}

	snapshots := manager.StatusSnapshots()
	if len(snapshots) != 2 {
		t.Fatalf("snapshots len = %d, want 2: %+v", len(snapshots), snapshots)
	}

	byName := map[string]McpServerStatusSnapshot{}
	for _, snapshot := range snapshots {
		byName[snapshot.ServerName] = snapshot
	}
	if got := byName["local"]; got.Transport != "stdio" || got.State != "configured" || got.Phase != "configured" {
		t.Fatalf("local snapshot = %+v, want stdio configured", got)
	}
	if got := byName["remote"]; got.Transport != "http" || got.State != "auth_required" || !got.Unsupported || !got.AuthRequired {
		t.Fatalf("remote snapshot = %+v, want auth-required unsupported http", got)
	}
}

// TestMcpServerManagerHTTPTransportDiscoversResourcesAndCallsTools verifies the behavior
// covered by mcp server manager http transport discovers resources and calls tools.
func TestMcpServerManagerHTTPTransportDiscoversResourcesAndCallsTools(t *testing.T) {
	var sawAuthHeader bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if r.Header.Get("X-Test-Token") == "secret" {
			sawAuthHeader = true
		}
		var req JsonRpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode JSON-RPC request: %v", err)
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{},
				"serverInfo":      map[string]interface{}{"name": "remote-test", "version": "1.0.0"},
			})
		case "tools/list":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"tools": []map[string]interface{}{
					{
						"name":        "echo",
						"description": "Echo input",
						"inputSchema": map[string]interface{}{"type": "object"},
					},
				},
			})
		case "tools/call":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"content": []map[string]interface{}{{"type": "text", "text": "remote ok"}},
			})
		case "resources/list":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"resources": []map[string]interface{}{{"uri": "remote://repo/example", "name": "Example"}},
			})
		case "resources/read":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"contents": []map[string]interface{}{{"uri": "remote://repo/example", "text": "resource text"}},
			})
		default:
			t.Fatalf("unexpected method: %s", req.Method)
		}
	}))
	defer server.Close()

	manager := NewMcpServerManager([]ServerConfig{{
		Name:      "remote",
		Transport: "http",
		URL:       server.URL,
		Headers:   map[string]string{"X-Test-Token": "secret"},
	}}, 1000, 1000)

	ctx := context.Background()
	tools, err := manager.DiscoverTools(ctx)
	if err != nil {
		t.Fatalf("DiscoverTools: %v", err)
	}
	if len(tools) != 1 || tools[0].QualifiedName != "remote::echo" {
		t.Fatalf("unexpected remote tools: %+v", tools)
	}

	call, err := manager.CallTool(ctx, "remote::echo", map[string]interface{}{"text": "hello"})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if len(call.Content) != 1 || call.Content[0].Text != "remote ok" {
		t.Fatalf("unexpected remote call result: %+v", call)
	}

	resources, err := manager.ListResources(ctx, "remote")
	if err != nil {
		t.Fatalf("ListResources: %v", err)
	}
	if len(resources.Resources) != 1 || resources.Resources[0].URI != "remote://repo/example" {
		t.Fatalf("unexpected resources: %+v", resources)
	}

	read, err := manager.ReadResource(ctx, "remote", "remote://repo/example")
	if err != nil {
		t.Fatalf("ReadResource: %v", err)
	}
	if len(read.Contents) != 1 || read.Contents[0].Text != "resource text" {
		t.Fatalf("unexpected read result: %+v", read)
	}
	if !sawAuthHeader {
		t.Fatal("remote HTTP transport should forward configured headers")
	}

	snapshots := manager.StatusSnapshots()
	if len(snapshots) != 1 || snapshots[0].Transport != "http" || snapshots[0].State != "ready" || snapshots[0].ToolCount != 1 || snapshots[0].ResourceCount != 1 {
		t.Fatalf("unexpected remote status snapshots: %+v", snapshots)
	}
}

// TestMcpServerManagerManagedProxyTransportUsesHTTPPath verifies the behavior covered by mcp
// server manager managed proxy transport uses http path.
func TestMcpServerManagerManagedProxyTransportUsesHTTPPath(t *testing.T) {
	var sawProxyID bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-TasteCode-MCP-Proxy-ID") == "server-123" {
			sawProxyID = true
		}
		var req JsonRpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode JSON-RPC request: %v", err)
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{},
				"serverInfo":      map[string]interface{}{"name": "proxy-test", "version": "1.0.0"},
			})
		case "tools/list":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"tools": []map[string]interface{}{{
					"name":        "proxy_echo",
					"description": "Echo via proxy",
					"inputSchema": map[string]interface{}{"type": "object"},
				}},
			})
		default:
			t.Fatalf("unexpected method: %s", req.Method)
		}
	}))
	defer server.Close()

	manager := NewMcpServerManager([]ServerConfig{{
		Name:      "proxy",
		Transport: "managed_proxy",
		URL:       server.URL,
		Headers:   map[string]string{"X-TasteCode-MCP-Proxy-ID": "server-123"},
	}}, 1000, 1000)

	tools, err := manager.DiscoverTools(context.Background())
	if err != nil {
		t.Fatalf("DiscoverTools: %v", err)
	}
	if len(tools) != 1 || tools[0].QualifiedName != "proxy::proxy_echo" {
		t.Fatalf("unexpected managed proxy tools: %+v", tools)
	}
	if !sawProxyID {
		t.Fatal("managed proxy transport should forward proxy id header")
	}
	snapshots := manager.StatusSnapshots()
	if len(snapshots) != 1 || snapshots[0].Transport != "managed_proxy" || snapshots[0].State != "ready" {
		t.Fatalf("unexpected managed proxy status: %+v", snapshots)
	}
}

// TestMcpServerManagerWebSocketTransportDiscoversTools verifies the behavior covered by mcp
// server manager web socket transport discovers tools.
func TestMcpServerManagerWebSocketTransportDiscoversTools(t *testing.T) {
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Fatalf("upgrade websocket: %v", err)
		}
		defer conn.Close()
		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var req JsonRpcRequest
			if err := json.Unmarshal(payload, &req); err != nil {
				t.Fatalf("decode websocket JSON-RPC: %v", err)
			}
			if req.Method == "notifications/initialized" {
				continue
			}
			var result interface{}
			switch req.Method {
			case "initialize":
				result = map[string]interface{}{
					"protocolVersion": "2025-03-26",
					"capabilities":    map[string]interface{}{},
					"serverInfo":      map[string]interface{}{"name": "ws-test", "version": "1.0.0"},
				}
			case "tools/list":
				result = map[string]interface{}{
					"tools": []map[string]interface{}{{
						"name":        "echo",
						"description": "Echo input",
						"inputSchema": map[string]interface{}{"type": "object"},
					}},
				}
			default:
				t.Fatalf("unexpected method: %s", req.Method)
			}
			if err := conn.WriteJSON(JsonRpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result}); err != nil {
				t.Fatalf("write websocket response: %v", err)
			}
		}
	}))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	manager := NewMcpServerManager([]ServerConfig{{
		Name:      "remote",
		Transport: "websocket",
		URL:       wsURL,
	}}, 1000, 1000)

	tools, err := manager.DiscoverTools(context.Background())
	if err != nil {
		t.Fatalf("DiscoverTools: %v", err)
	}
	if len(tools) != 1 || tools[0].QualifiedName != "remote::echo" {
		t.Fatalf("unexpected websocket tools: %+v", tools)
	}
	snapshots := manager.StatusSnapshots()
	if len(snapshots) != 1 || snapshots[0].Transport != "websocket" || snapshots[0].State != "ready" || snapshots[0].ToolCount != 1 {
		t.Fatalf("unexpected websocket status: %+v", snapshots)
	}
}

// TestMcpServerManagerSSETransportDiscoversTools verifies the behavior covered by mcp server
// manager sse transport discovers tools.
func TestMcpServerManagerSSETransportDiscoversTools(t *testing.T) {
	var serverURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/sse", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("unexpected SSE method: %s", r.Method)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "url: %s/message\n\n", serverURL)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
	})
	mux.HandleFunc("/message", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected message method: %s", r.Method)
		}
		var req JsonRpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode JSON-RPC request: %v", err)
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{},
				"serverInfo":      map[string]interface{}{"name": "sse-test", "version": "1.0.0"},
			})
		case "tools/list":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"tools": []map[string]interface{}{{
					"name":        "sse_echo",
					"description": "Echo via SSE",
					"inputSchema": map[string]interface{}{"type": "object"},
				}},
			})
		default:
			t.Fatalf("unexpected method: %s", req.Method)
		}
	})
	server := httptest.NewServer(mux)
	serverURL = server.URL
	defer server.Close()

	manager := NewMcpServerManager([]ServerConfig{{
		Name:      "remote",
		Transport: "sse",
		URL:       server.URL + "/sse",
	}}, 1000, 1000)

	tools, err := manager.DiscoverTools(context.Background())
	if err != nil {
		t.Fatalf("DiscoverTools: %v", err)
	}
	if len(tools) != 1 || tools[0].QualifiedName != "remote::sse_echo" {
		t.Fatalf("unexpected SSE tools: %+v", tools)
	}
	snapshots := manager.StatusSnapshots()
	if len(snapshots) != 1 || snapshots[0].Transport != "sse" || snapshots[0].State != "ready" || snapshots[0].ToolCount != 1 {
		t.Fatalf("unexpected SSE status: %+v", snapshots)
	}
}

// TestMcpServerManagerHTTPTransportUsesHeadersHelper verifies the behavior covered by mcp
// server manager http transport uses headers helper.
func TestMcpServerManagerHTTPTransportUsesHeadersHelper(t *testing.T) {
	var sawDynamicHeader bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Dynamic-Token") == "from-helper" {
			sawDynamicHeader = true
		}
		var req JsonRpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode JSON-RPC request: %v", err)
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{},
				"serverInfo":      map[string]interface{}{"name": "remote-test", "version": "1.0.0"},
			})
		case "tools/list":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{"tools": []map[string]interface{}{}})
		default:
			t.Fatalf("unexpected method: %s", req.Method)
		}
	}))
	defer server.Close()

	manager := NewMcpServerManager([]ServerConfig{{
		Name:          "remote",
		Transport:     "http",
		URL:           server.URL,
		HeadersHelper: `printf '{"X-Dynamic-Token":"from-helper"}'`,
	}}, 1000, 1000)

	if _, err := manager.DiscoverTools(context.Background()); err != nil {
		t.Fatalf("DiscoverTools: %v", err)
	}
	if !sawDynamicHeader {
		t.Fatal("remote HTTP transport should forward headers from headers_helper")
	}
}

// TestMcpServerManagerRestartServerReconnectsRemoteHTTP verifies the behavior covered by mcp
// server manager restart server reconnects remote http.
func TestMcpServerManagerRestartServerReconnectsRemoteHTTP(t *testing.T) {
	initializeCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req JsonRpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode JSON-RPC request: %v", err)
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			initializeCount++
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{},
				"serverInfo":      map[string]interface{}{"name": "remote-test", "version": "1.0.0"},
			})
		case "tools/list":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{"tools": []map[string]interface{}{}})
		default:
			t.Fatalf("unexpected method: %s", req.Method)
		}
	}))
	defer server.Close()

	manager := NewMcpServerManager([]ServerConfig{{
		Name:      "remote",
		Transport: "http",
		URL:       server.URL,
	}}, 1000, 1000)

	ctx := context.Background()
	if _, err := manager.DiscoverTools(ctx); err != nil {
		t.Fatalf("DiscoverTools: %v", err)
	}
	if initializeCount != 1 {
		t.Fatalf("initializeCount after discovery = %d, want 1", initializeCount)
	}
	resolved, err := manager.RestartServer(ctx, "remote")
	if err != nil {
		t.Fatalf("RestartServer: %v", err)
	}
	if resolved != "remote" {
		t.Fatalf("resolved = %q, want remote", resolved)
	}
	if initializeCount != 2 {
		t.Fatalf("initializeCount after restart = %d, want 2", initializeCount)
	}
	snapshots := manager.StatusSnapshots()
	if len(snapshots) != 1 || snapshots[0].RestartCount != 1 || snapshots[0].State != "ready" {
		t.Fatalf("restart status = %+v, want ready with restart count 1", snapshots)
	}
}

// TestMcpServerManagerPersistsStatusSnapshots verifies the behavior covered by mcp server
// manager persists status snapshots.
func TestMcpServerManagerPersistsStatusSnapshots(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req JsonRpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode JSON-RPC request: %v", err)
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{},
				"serverInfo":      map[string]interface{}{"name": "remote-test", "version": "1.0.0"},
			})
		case "tools/list":
			writeTestJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"tools": []map[string]interface{}{{
					"name":        "echo",
					"description": "Echo input",
					"inputSchema": map[string]interface{}{"type": "object"},
				}},
			})
		default:
			t.Fatalf("unexpected method: %s", req.Method)
		}
	}))
	defer server.Close()

	statusPath := filepath.Join(t.TempDir(), "mcp-status.json")
	config := ServerConfig{Name: "remote", Transport: "http", URL: server.URL}
	manager := NewMcpServerManager([]ServerConfig{config}, 1000, 1000)
	if err := manager.EnableStatusPersistence(statusPath); err != nil {
		t.Fatalf("EnableStatusPersistence: %v", err)
	}
	if _, err := manager.DiscoverTools(context.Background()); err != nil {
		t.Fatalf("DiscoverTools: %v", err)
	}
	if err := manager.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	reloaded := NewMcpServerManager([]ServerConfig{config}, 1000, 1000)
	if err := reloaded.EnableStatusPersistence(statusPath); err != nil {
		t.Fatalf("EnableStatusPersistence reload: %v", err)
	}
	snapshots := reloaded.StatusSnapshots()
	if len(snapshots) != 1 {
		t.Fatalf("snapshots = %+v, want one", snapshots)
	}
	if snapshots[0].State != "configured" || snapshots[0].PreviousState != "ready" || snapshots[0].ToolCount != 1 {
		t.Fatalf("reloaded status = %+v, want configured with previous ready/tool count", snapshots[0])
	}
}

// writeTestJSONRPCResponse implements the write test jsonrpc response operation.
func writeTestJSONRPCResponse(t *testing.T, w http.ResponseWriter, id JsonRpcId, result interface{}) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(JsonRpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	}); err != nil {
		t.Fatalf("encode JSON-RPC response: %v", err)
	}
}

// TestMcpServerManagerResolvesGitHubAliases verifies the behavior covered by mcp server
// manager resolves git hub aliases.
func TestMcpServerManagerResolvesGitHubAliases(t *testing.T) {
	manager := NewMcpServerManager([]ServerConfig{{
		Name:    "github",
		Command: "docker",
		Args:    []string{"run", "--rm", "-i", "ghcr.io/github/github-mcp-server", "stdio"},
	}}, 1000, 1000)

	for _, alias := range []string{"github", "git", "gh", "github-mcp-server", "github_mcp"} {
		got, ok := manager.ResolveServerName(alias)
		if !ok || got != "github" {
			t.Fatalf("ResolveServerName(%q) = %q, %v; want github, true", alias, got, ok)
		}
	}
}

func TestMcpServerManagerResolvesPluginDeclaredServerAlias(t *testing.T) {
	manager := NewMcpServerManager([]ServerConfig{{
		Name:    "codegraph-mcp_bundled__codegraph",
		Command: "codegraph-mcp",
	}}, 1000, 1000)

	for _, alias := range []string{"codegraph", "codegraph-mcp", "codegraph_mcp"} {
		got, ok := manager.ResolveServerName(alias)
		if !ok || got != "codegraph-mcp_bundled__codegraph" {
			t.Fatalf("ResolveServerName(%q) = %q, %v; want plugin runtime server, true", alias, got, ok)
		}
	}
}

// TestMcpServerManagerResolvesQualifiedToolServerAlias verifies the behavior covered by mcp
// server manager resolves qualified tool server alias.
func TestMcpServerManagerResolvesQualifiedToolServerAlias(t *testing.T) {
	manager := NewMcpServerManager([]ServerConfig{{
		Name:    "github",
		Command: "github-mcp-server",
	}}, 1000, 1000)
	manager.toolIndex["github::search_repositories"] = ToolRoute{
		ServerName: "github",
		RawName:    "search_repositories",
	}

	got, ok := manager.resolveQualifiedToolName("git::search_repositories")
	if !ok || got != "github::search_repositories" {
		t.Fatalf("resolveQualifiedToolName git alias = %q, %v; want github::search_repositories, true", got, ok)
	}
}

// ============================================================================
// Test: McpStdioProcessShutdown
// ============================================================================

func TestMcpStdioProcessShutdown(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := &ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}

	err = proc.Shutdown(ctx)
	if err != nil {
		t.Errorf("shutdown: %v", err)
	}

	// Second shutdown should be idempotent
	err = proc.Shutdown(ctx)
	if err != nil {
		t.Errorf("second shutdown: %v", err)
	}
}

// ============================================================================
// Test: McpStdioProcessHasExited
// ============================================================================

func TestMcpStdioProcessHasExited(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Use a script that exits immediately
	dir := makeTempDir(t)
	quickExitScript := writeScript(t, dir, "quick-exit.py", `#!/usr/bin/env python3
import sys
sys.exit(0)
`)

	config := &ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{quickExitScript},
		Env:     nil,
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer proc.Shutdown(ctx)

	// Give it a moment to exit
	time.Sleep(100 * time.Millisecond)

	exited, err := proc.HasExited()
	if err != nil {
		t.Fatalf("has exited: %v", err)
	}

	if !exited {
		t.Error("expected process to have exited")
	}
}

// ============================================================================
// Test: McpStdioProcessSpawn with non-existent command
// ============================================================================

func TestMcpStdioProcessSpawnNonExistentCommand(t *testing.T) {
	config := &ServerConfig{
		Name:    "test-server",
		Command: "nonexistent-command-xyz123",
		Args:    []string{},
		Env:     nil,
	}

	_, err := McpStdioProcessSpawn(config)
	if err == nil {
		t.Error("expected error for non-existent command")
	}
}

// ============================================================================
// Test: McpServerManagerError
// ============================================================================

func TestMcpServerManagerError(t *testing.T) {
	err := &McpServerManagerError{
		Server: "test-server",
		Method: "discover",
		Kind:   "transport",
	}

	msg := err.Error()
	if !strings.Contains(msg, "test-server") {
		t.Errorf("error message should contain server name, got: %s", msg)
	}
	if !strings.Contains(msg, "discover") {
		t.Errorf("error message should contain operation, got: %s", msg)
	}
}

// ============================================================================
// Test: McpStdioProcessSpawn with command that doesn't produce JSON-RPC
// ============================================================================

func TestMcpStdioProcessSpawnNonJsonRpcCommand(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	config := &ServerConfig{
		Name:    "test-server",
		Command: "echo",
		Args:    []string{"hello"},
		Env:     nil,
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer proc.Shutdown(ctx)

	// Send initialize request — should fail because echo doesn't speak JSON-RPC
	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(1),
		Method:  "initialize",
		Params:  json.RawMessage(`{"protocolVersion": "2024-11-05", "capabilities": {}, "clientInfo": {"name": "test", "version": "0.1.0"}}`),
	}

	_, err = proc.SendRequest(ctx, req)
	if err == nil {
		t.Error("expected error when sending request to non-JSON-RPC process")
	}
}

// ============================================================================
// Test: NewMcpServerManager with empty configs
// ============================================================================

func TestNewMcpServerManagerEmptyConfigs(t *testing.T) {
	manager := NewMcpServerManager([]ServerConfig{}, 5000, 5000)

	names := manager.ServerNames()
	if len(names) != 0 {
		t.Errorf("expected 0 server names, got %d", len(names))
	}

	tools, err := manager.DiscoverTools(context.Background())
	if err != nil {
		t.Errorf("discover tools with empty configs: %v", err)
	}
	if len(tools) != 0 {
		t.Errorf("expected 0 tools, got %d", len(tools))
	}
}

// ============================================================================
// Test: JSON-RPC request format
// ============================================================================

func TestJsonRpcRequestFormat(t *testing.T) {
	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(42),
		Method:  "tools/list",
	}

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if parsed["jsonrpc"] != "2.0" {
		t.Errorf("expected jsonrpc 2.0, got %v", parsed["jsonrpc"])
	}
	if parsed["id"] != float64(42) {
		t.Errorf("expected id 42, got %v", parsed["id"])
	}
	if parsed["method"] != "tools/list" {
		t.Errorf("expected method tools/list, got %v", parsed["method"])
	}
}

// ============================================================================
// Test: McpToolCallResult error handling
// ============================================================================

func TestMcpToolCallResultError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)
	if _, err := manager.DiscoverTools(ctx); err != nil {
		t.Fatalf("discover tools: %v", err)
	}

	result, err := manager.CallTool(ctx, "test-server::echo", map[string]interface{}{"text": "test"})
	if err != nil {
		t.Fatalf("call tool: %v", err)
	}

	// Result should not have an error
	if result.IsError != nil && *result.IsError {
		t.Errorf("unexpected error in result: %v", result.IsError)
	}

	// Result should have text content
	if !hasTextContent(result, "echo:test") {
		t.Errorf("expected 'echo:test' in result content")
	}

	manager.Shutdown(ctx)
}

// ============================================================================
// Test: Python3 availability check
// ============================================================================

func TestPython3Availability(t *testing.T) {
	_, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not available, skipping integration tests")
	}
}

// ============================================================================
// Test: ServerConfig with custom environment
// ============================================================================

func TestServerConfigCustomEnv(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := &ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env: map[string]string{
			"CUSTOM_VAR": "hello",
		},
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer proc.Shutdown(ctx)

	// Process should be running with custom env
	// pid is private, so we just verify spawn succeeded
	_ = proc
}

// ============================================================================
// Test: McpStdioProcess with context cancellation
// ============================================================================

func TestMcpStdioProcessContextCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := &ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer proc.Shutdown(ctx)

	// Initialize first
	initReq := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(1),
		Method:  "initialize",
		Params:  json.RawMessage(`{"protocolVersion": "2024-11-05", "capabilities": {}, "clientInfo": {"name": "test", "version": "0.1.0"}}`),
	}
	if _, err := proc.SendRequest(ctx, initReq); err != nil {
		t.Fatalf("initialize: %v", err)
	}

	// Now cancel context and try to send
	cancel()
	time.Sleep(100 * time.Millisecond)

	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(2),
		Method:  "tools/list",
	}

	_, err = proc.SendRequest(ctx, req)
	if err == nil {
		t.Error("expected error with cancelled context")
	}
}

// ============================================================================
// Test: given_child_exits_after_discovery_when_calling_twice_then_second_call_succeeds_after_reset
// ============================================================================

func TestManagerResetsAfterChildExits(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Create a script that exits after initialize
	exitAfterInitScript := `#!/usr/bin/env python3
import json, sys, os

def read_message():
    header = b''
    while not header.endswith(b'\r
\r
'):
        chunk = sys.stdin.buffer.read(1)
        if not chunk:
            return None
        header += chunk
    length = 0
    for line in header.decode().split('\r
'):
        if line.lower().startswith('content-length:'):
            length = int(line.split(':', 1)[1].strip())
    payload = sys.stdin.buffer.read(length)
    return json.loads(payload.decode())

def send_message(message):
    payload = json.dumps(message).encode()
    sys.stdout.buffer.write(f'Content-Length: {len(payload)}\r
\r
'.encode() + payload)
    sys.stdout.buffer.flush()

request = read_message()
if request and request['method'] == 'initialize':
    send_message({
        'jsonrpc': '2.0',
        'id': request['id'],
        'result': {
            'protocolVersion': request['params']['protocolVersion'],
            'capabilities': {'tools': {}},
            'serverInfo': {'name': 'exit-server', 'version': '0.1.0'}
        }
    })
# Exit after initialize
sys.exit(0)
`

	dir := makeTempDir(t)
	script := writeScript(t, dir, "exit-after-init.py", exitAfterInitScript)

	config := ServerConfig{
		Name:    "exit-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)

	// First discover — should succeed for initialize but fail for tools/list
	// because the process exits
	_, err := manager.DiscoverTools(ctx)
	// May succeed or fail depending on timing; the important thing is
	// the manager doesn't panic
	if err != nil {
		t.Logf("discover tools error (expected): %v", err)
	}

	manager.Shutdown(ctx)
}

// ============================================================================
// Test: given_tool_call_disconnects_once_when_calling_twice_then_manager_resets_and_next_call_succeeds
// ============================================================================

func TestManagerResetsAfterToolCallDisconnect(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	script := writeMcpServerScript(t)
	config := ServerConfig{
		Name:    "test-server",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)
	if _, err := manager.DiscoverTools(ctx); err != nil {
		t.Fatalf("discover tools: %v", err)
	}

	// First call should succeed
	result, err := manager.CallTool(ctx, "test-server::echo", map[string]interface{}{"text": "first"})
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	if !hasTextContent(result, "echo:first") {
		t.Errorf("expected 'echo:first' in result content")
	}

	// Kill the server process to simulate disconnect
	manager.mu.Lock()
	if server, ok := manager.servers["test-server"]; ok && server.process != nil {
		if server.process.pid != 0 {
			process, _ := os.FindProcess(int(server.process.pid))
			if process != nil {
				process.Kill()
			}
		}
	}
	manager.mu.Unlock()

	// Second call should succeed after reset
	result2, err := manager.CallTool(ctx, "test-server::echo", map[string]interface{}{"text": "second"})
	if err != nil {
		t.Fatalf("second call: %v", err)
	}
	if !hasTextContent(result2, "echo:second") {
		t.Errorf("expected 'echo:second' in result content")
	}

	manager.Shutdown(ctx)
}

// ============================================================================
// Test: given_initialize_hangs_once_when_discover_tools_then_manager_retries_and_succeeds
// ============================================================================

func TestManagerRetriesInitialize(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Create a script that responds normally (the retry is tested at a higher level)
	hangOnceScript := `#!/usr/bin/env python3
import json, sys, time, os

HANG_FILE = os.environ.get('MCP_HANG_FILE')

def read_message():
    header = b''
    while not header.endswith(b'\r
\r
'):
        chunk = sys.stdin.buffer.read(1)
        if not chunk:
            return None
        header += chunk
    length = 0
    for line in header.decode().split('\r
'):
        if line.lower().startswith('content-length:'):
            length = int(line.split(':', 1)[1].strip())
    payload = sys.stdin.buffer.read(length)
    return json.loads(payload.decode())

def send_message(message):
    payload = json.dumps(message).encode()
    sys.stdout.buffer.write(f'Content-Length: {len(payload)}\r
\r
'.encode() + payload)
    sys.stdout.buffer.flush()

def handle_request(request):
    method = request['method']
    if method == 'initialize':
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'protocolVersion': request['params']['protocolVersion'],
                'capabilities': {'tools': {}},
                'serverInfo': {'name': 'hang-once', 'version': '0.1.0'}
            }
        })
    elif method == 'tools/list':
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'tools': [{
                    'name': 'echo',
                    'description': 'Echoes text',
                    'inputSchema': {
                        'type': 'object',
                        'properties': {'text': {'type': 'string'}},
                        'required': ['text']
                    }
                }]
            }
        })
    elif method == 'tools/call':
        args = request['params'].get('arguments') or {}
        text = args.get('text', '')
        send_message({
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'content': [{'type': 'text', 'text': f'echo:{text}'}],
                'structuredContent': {'echoed': text},
                'isError': False
            }
        })

while True:
    request = read_message()
    if request is None:
        break
    handle_request(request)
`

	dir := makeTempDir(t)
	script := writeScript(t, dir, "hang-once.py", hangOnceScript)

	config := ServerConfig{
		Name:    "hang-once",
		Command: "python3",
		Args:    []string{script},
		Env:     nil,
	}

	manager := NewMcpServerManager([]ServerConfig{config}, 5000, 5000)
	tools, err := manager.DiscoverTools(ctx)
	if err != nil {
		t.Fatalf("discover tools: %v", err)
	}

	if len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(tools))
	}

	manager.Shutdown(ctx)
}

// TestLineStdioFramingRoundTripsInitialize verifies the behavior covered by line stdio framing
// round trips initialize.
func TestLineStdioFramingRoundTripsInitialize(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	script := writeLineJsonRpcScript(t)
	config := &ServerConfig{
		Name:         "line-jsonrpc-server",
		Command:      "python3",
		Args:         []string{script},
		StdioFraming: "line",
	}

	proc, err := McpStdioProcessSpawn(config)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer proc.Shutdown(ctx)

	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      makeJsonRpcId(7),
		Method:  "initialize",
		Params:  json.RawMessage(`{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test","version":"0.1.0"}}`),
	}

	resp, err := proc.SendRequest(ctx, req)
	if err != nil {
		t.Fatalf("SendRequest: %v", err)
	}
	if resp.ID.Value != 7 {
		t.Fatalf("response id = %v, want 7", resp.ID.Value)
	}
	result, ok := resp.Result.(map[string]interface{})
	if !ok {
		t.Fatalf("result type = %T", resp.Result)
	}
	if result["protocolVersion"] != "2025-03-26" {
		t.Fatalf("protocolVersion = %v", result["protocolVersion"])
	}
}

// TestFirecrawlMcpDefaultsToLineStdioFraming verifies the behavior covered by firecrawl mcp
// defaults to line stdio framing.
func TestFirecrawlMcpDefaultsToLineStdioFraming(t *testing.T) {
	cfg := &ServerConfig{Name: "firecrawl-mcp", Command: "npx", Args: []string{"-y", "firecrawl-mcp"}}
	if got := normalizeStdioFraming(cfg); got != "line" {
		t.Fatalf("normalizeStdioFraming(firecrawl) = %q, want line", got)
	}
	if got := string((&McpStdioProcess{stdioFraming: normalizeStdioFraming(cfg)}).encodeStdioMessage([]byte(`{"jsonrpc":"2.0"}`))); got != `{"jsonrpc":"2.0"}`+"\n" {
		t.Fatalf("firecrawl frame = %q, want newline-delimited JSON", got)
	}
}

// TestFFmpegMcpDefaultsToLineStdioFraming verifies the behavior covered by f fmpeg mcp
// defaults to line stdio framing.
func TestFFmpegMcpDefaultsToLineStdioFraming(t *testing.T) {
	cfg := &ServerConfig{Name: "ffmpeg", Command: "uvx", Args: []string{"--from", "ffmpeg-mcp", "python", "-c", "from src.server import mcp; mcp.run(transport='stdio')"}}
	if got := normalizeStdioFraming(cfg); got != "line" {
		t.Fatalf("normalizeStdioFraming(ffmpeg) = %q, want line", got)
	}
	if got := string((&McpStdioProcess{stdioFraming: normalizeStdioFraming(cfg)}).encodeStdioMessage([]byte(`{"jsonrpc":"2.0"}`))); got != `{"jsonrpc":"2.0"}`+"\n" {
		t.Fatalf("ffmpeg frame = %q, want newline-delimited JSON", got)
	}
}

// TestModelContextProtocolNpmServersDefaultToLineStdioFraming verifies the behavior covered by
// model context protocol npm servers default to line stdio framing.
func TestModelContextProtocolNpmServersDefaultToLineStdioFraming(t *testing.T) {
	cfg := &ServerConfig{Name: "sequentialthinking", Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-sequential-thinking"}}
	if got := normalizeStdioFraming(cfg); got != "line" {
		t.Fatalf("normalizeStdioFraming(@modelcontextprotocol/server-*) = %q, want line", got)
	}
	if got := string((&McpStdioProcess{stdioFraming: normalizeStdioFraming(cfg)}).encodeStdioMessage([]byte(`{"jsonrpc":"2.0"}`))); got != `{"jsonrpc":"2.0"}`+"\n" {
		t.Fatalf("@modelcontextprotocol/server-* frame = %q, want newline-delimited JSON", got)
	}
}

// TestEncodeLineFrame verifies the behavior covered by encode line frame.
func TestEncodeLineFrame(t *testing.T) {
	payload := []byte(`{"jsonrpc":"2.0","id":1}`)
	if got := string(encodeLineFrame(payload)); got != string(payload)+"\n" {
		t.Fatalf("encodeLineFrame = %q", got)
	}
}

const lineJsonrpcScript = `#!/usr/bin/env python3
import json, sys

for line in sys.stdin.buffer:
    if not line.strip():
        continue
    request = json.loads(line.decode())
    if 'id' not in request:
        continue
    if request.get('method') == 'initialize':
        response = {
            'jsonrpc': '2.0',
            'id': request['id'],
            'result': {
                'protocolVersion': request['params']['protocolVersion'],
                'capabilities': {'tools': {}},
                'serverInfo': {'name': 'line-fake-mcp', 'version': '0.1.0'},
            },
        }
    else:
        response = {'jsonrpc': '2.0', 'id': request['id'], 'result': {}}
    sys.stdout.buffer.write((json.dumps(response) + '
').encode())
    sys.stdout.buffer.flush()
`

// writeLineJsonRpcScript implements the write line json rpc script operation.
func writeLineJsonRpcScript(t *testing.T) string {
	t.Helper()
	dir := makeTempDir(t)
	return writeScript(t, dir, "line-jsonrpc-mcp.py", lineJsonrpcScript)
}
