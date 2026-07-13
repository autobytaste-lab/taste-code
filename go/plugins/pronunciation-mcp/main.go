// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	mcpserver "github.com/mark3labs/mcp-go/server"
)

var version = "0.1.0"

func main() {
	runtime, err := NewRuntimeFromEnv(version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "pronunciation MCP server config error: %v\n", err)
		os.Exit(1)
	}
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("PRONUNCIATION_MCP_TRANSPORT")))
	if len(os.Args) > 1 {
		arg := strings.ToLower(strings.TrimSpace(os.Args[1]))
		if arg == "serve" || arg == "http" || arg == "--serve" || arg == "--http" {
			mode = "http"
		}
	}
	if mode == "http" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := runtime.ServeHTTP(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "pronunciation HTTP server error: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if err := mcpserver.ServeStdio(runtime.NewServer()); err != nil {
		fmt.Fprintf(os.Stderr, "pronunciation MCP server error: %v\n", err)
		os.Exit(1)
	}
}
