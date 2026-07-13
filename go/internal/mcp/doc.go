// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package mcp implements the Model Context Protocol (MCP) client, server,
// transport layers, and lifecycle management. It supports stdio, SSE, and HTTP
// transports for connecting to external MCP servers that expose tools and resources.
//
// # File layout
//
//	bridge.go               — McpBridge: state registry tracking connection status per server/tool
//	client.go               — ToolDefinition, ResourceDefinition, CallToolResult: high-level MCP client protocol types
//	client_bootstrap.go     — McpClientTransport, StdioTransport, RemoteTransport: transport config parsing from settings.json
//	helpers.go              — normalizeNameForMCP: sanitizes server/tool names for safe MCP identifiers
//	lifecycle.go            — McpLifecyclePhase enum and phase progression tracking for MCP boot sequences
//	manager.go              — ServerManager: spawns and manages multiple MCP server connections concurrently
//	server.go               — JsonRpcId, protocol-level JSON-RPC types for MCP wire format
//	sse_transport.go        — SSETransportConfig / SSETransport: connects to remote MCP servers via SSE over HTTP
//	stdio.go                — StdioClientProtocol: launches local subprocesses as MCP servers and drives stdin/stdout
//	stdio_manager.go        — McpInitializeParams, Initialize handshake and lifecycle state machine for stdio connections
//	tool_bridge.go          — McpToolBridge: bridges the state registry with ServerManager to invoke tools on remote servers
//	util.go                 — NormalizeNameForMcp, UnwrapCcrProxyURL, McpServerSignature: exported helpers for name normalization
package mcp
