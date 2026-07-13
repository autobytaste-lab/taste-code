// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"fmt"
	"os"

	"github.com/autobytaste-lab/tastecode-go/plugins/mcpservers/gsd"
	"github.com/mark3labs/mcp-go/server"
)

var version = "0.1.0"

func main() {
	root := os.Getenv("TASTECODE_PLUGIN_ROOT")
	s := gsd.NewServer(root, version)
	if err := server.ServeStdio(s); err != nil {
		fmt.Fprintf(os.Stderr, "gsd MCP server error: %v\n", err)
		os.Exit(1)
	}
}
