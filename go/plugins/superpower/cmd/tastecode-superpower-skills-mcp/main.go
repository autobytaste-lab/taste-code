// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"log"

	"github.com/autobytaste-lab/tastecode-go/plugins/mcpservers/superpower"
	"github.com/mark3labs/mcp-go/server"
)

var version = "dev"

func main() {
	s := AutoByTaste.NewServer("", version)
	if err := server.ServeStdio(s); err != nil {
		log.Fatalf("AutoByTaste skills MCP server failed: %v", err)
	}
}
