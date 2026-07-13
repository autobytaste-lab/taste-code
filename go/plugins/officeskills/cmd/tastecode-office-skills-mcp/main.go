// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"fmt"
	"os"

	"github.com/autobytaste-lab/tastecode-go/plugins/mcpservers/officeskills"
	"github.com/mark3labs/mcp-go/server"
)

func main() {
	root := os.Getenv("TASTECODE_PLUGIN_ROOT")
	if root == "" {
		root = officeskills.DiscoverPluginRoot()
	}
	s := officeskills.NewServer(root, "0.1.0")
	if err := server.ServeStdio(s); err != nil {
		fmt.Fprintf(os.Stderr, "office-skills MCP server error: %v\n", err)
		os.Exit(1)
	}
}
