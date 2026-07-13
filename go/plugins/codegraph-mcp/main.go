// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"fmt"
	"os"

	mcpserver "github.com/mark3labs/mcp-go/server"
)

var version = "0.1.0"

func main() {
	runtime, err := NewRuntimeFromEnv(version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "codegraph MCP server config error: %v\n", err)
		os.Exit(1)
	}
	if err := mcpserver.ServeStdio(runtime.NewServer()); err != nil {
		fmt.Fprintf(os.Stderr, "codegraph MCP server error: %v\n", err)
		os.Exit(1)
	}
}
