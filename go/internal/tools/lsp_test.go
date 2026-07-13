// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tools

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestLSPClientUsesFramedLifecycleForSymbols verifies the behavior covered by lsp client uses
// framed lifecycle for symbols.
func TestLSPClientUsesFramedLifecycleForSymbols(t *testing.T) {
	client := NewLSPClient("fake-lsp", fakeLSPWrapper(t, ""))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	results, err := client.Symbols(ctx, filepath.Join(t.TempDir(), "main.go"), "main")
	if err != nil {
		t.Fatalf("Symbols error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	if results[0]["name"] != "main" {
		t.Errorf("symbol name = %v, want main", results[0]["name"])
	}
}

// TestLSPClientHoverParsesObjectResult verifies the behavior covered by lsp client hover
// parses object result.
func TestLSPClientHoverParsesObjectResult(t *testing.T) {
	client := NewLSPClient("fake-lsp", fakeLSPWrapper(t, ""))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result, err := client.Hover(ctx, filepath.Join(t.TempDir(), "main.go"), 1, 0)
	if err != nil {
		t.Fatalf("Hover error: %v", err)
	}
	contents, ok := result["contents"].(map[string]interface{})
	if !ok {
		t.Fatalf("contents = %#v, want object", result["contents"])
	}
	if contents["value"] != "fake hover" {
		t.Errorf("hover value = %v, want fake hover", contents["value"])
	}
}

// TestLSPClientSurfacesServerError verifies the behavior covered by lsp client surfaces server error.
func TestLSPClientSurfacesServerError(t *testing.T) {
	client := NewLSPClient("fake-lsp", fakeLSPWrapper(t, "error"))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := client.Definition(ctx, filepath.Join(t.TempDir(), "main.go"), 1, 0)
	if err == nil {
		t.Fatal("Definition should surface server error")
	}
	if got := err.Error(); got != "server error -32001: fake server failure" {
		t.Errorf("error = %q, want fake server failure", got)
	}
}

// TestPersistentLSPClientReusesServerAndCapturesNotifications verifies the behavior covered by
// persistent lsp client reuses server and captures notifications.
func TestPersistentLSPClientReusesServerAndCapturesNotifications(t *testing.T) {
	client := NewPersistentLSPClientWithArgs("fake-lsp", fakeLSPWrapper(t, "diagnostics"), []string{"--stdio"})
	defer client.Close()

	var notifications []string
	client.SetNotificationHandler(func(method string, params interface{}) {
		notifications = append(notifications, method)
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := client.Symbols(ctx, filepath.Join(t.TempDir(), "main.go"), "main"); err != nil {
		t.Fatalf("Symbols error: %v", err)
	}
	if _, err := client.Hover(ctx, filepath.Join(t.TempDir(), "main.go"), 1, 0); err != nil {
		t.Fatalf("Hover error: %v", err)
	}
	if len(notifications) == 0 {
		t.Fatal("expected publishDiagnostics notification")
	}
	if notifications[0] != "textDocument/publishDiagnostics" {
		t.Fatalf("notification = %q, want textDocument/publishDiagnostics", notifications[0])
	}
}

// fakeLSPWrapper implements the fake lsp wrapper operation.
func fakeLSPWrapper(t *testing.T, mode string) string {
	t.Helper()

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	envPrefix := "TASTECODE_LSP_HELPER=1"
	if mode != "" {
		envPrefix += " TASTECODE_LSP_MODE=" + mode
	}

	path := filepath.Join(t.TempDir(), "fake-lsp")
	script := fmt.Sprintf("#!/bin/sh\n%s exec %q -test.run=TestFakeLSPServer -- \"$@\"\n", envPrefix, exe)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake LSP wrapper: %v", err)
	}
	return path
}

// TestFakeLSPServer verifies the behavior covered by fake lsp server.
func TestFakeLSPServer(t *testing.T) {
	if os.Getenv("TASTECODE_LSP_HELPER") != "1" {
		return
	}

	reader := bufio.NewReader(os.Stdin)
	initialized := false
	for {
		msg, err := readLSPMessageBlocking(reader)
		if err != nil {
			os.Exit(0)
		}

		switch msg.Method {
		case "initialize":
			_ = writeLSPMessage(os.Stdout, lspJSONRPCMessage{
				JSONRPC: "2.0",
				ID:      msg.ID,
				Result:  mustRawJSON(t, `{"capabilities":{"documentSymbolProvider":true,"hoverProvider":true,"definitionProvider":true}}`),
			})
		case "initialized":
			initialized = true
		case "shutdown":
			_ = writeLSPMessage(os.Stdout, lspJSONRPCMessage{JSONRPC: "2.0", ID: msg.ID, Result: mustRawJSON(t, `null`)})
		case "exit":
			os.Exit(0)
		default:
			if !initialized {
				_ = writeLSPMessage(os.Stdout, lspJSONRPCMessage{
					JSONRPC: "2.0",
					ID:      msg.ID,
					Error:   &lspJSONRPCError{Code: -32002, Message: "request before initialized"},
				})
				continue
			}
			if os.Getenv("TASTECODE_LSP_MODE") == "error" {
				_ = writeLSPMessage(os.Stdout, lspJSONRPCMessage{
					JSONRPC: "2.0",
					ID:      msg.ID,
					Error:   &lspJSONRPCError{Code: -32001, Message: "fake server failure"},
				})
				continue
			}
			if os.Getenv("TASTECODE_LSP_MODE") == "diagnostics" {
				_ = writeLSPMessage(os.Stdout, lspJSONRPCMessage{
					JSONRPC: "2.0",
					Method:  "textDocument/publishDiagnostics",
					Params: map[string]interface{}{
						"uri": "file:///tmp/main.go",
						"diagnostics": []map[string]interface{}{{
							"range": map[string]interface{}{
								"start": map[string]int{"line": 0, "character": 0},
							},
							"severity": 2,
							"message":  "fake warning",
							"source":   "fake-lsp",
						}},
					},
				})
			}
			switch msg.Method {
			case "textDocument/documentSymbol":
				_ = writeLSPMessage(os.Stdout, lspJSONRPCMessage{
					JSONRPC: "2.0",
					ID:      msg.ID,
					Result:  mustRawJSON(t, `[{"name":"main","kind":12,"range":{"start":{"line":0,"character":0},"end":{"line":1,"character":0}}}]`),
				})
			case "textDocument/hover":
				_ = writeLSPMessage(os.Stdout, lspJSONRPCMessage{
					JSONRPC: "2.0",
					ID:      msg.ID,
					Result:  mustRawJSON(t, `{"contents":{"kind":"markdown","value":"fake hover"}}`),
				})
			default:
				_ = writeLSPMessage(os.Stdout, lspJSONRPCMessage{
					JSONRPC: "2.0",
					ID:      msg.ID,
					Result:  mustRawJSON(t, `[]`),
				})
			}
		}
	}
}

// mustRawJSON implements the must raw json operation.
func mustRawJSON(t *testing.T, input string) []byte {
	t.Helper()
	return []byte(input)
}
