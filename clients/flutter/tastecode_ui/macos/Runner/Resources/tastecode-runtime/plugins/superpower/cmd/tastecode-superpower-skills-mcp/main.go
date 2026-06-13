package main

import (
	"log"

	"github.com/autobytaste-lab/tastecode-go/plugins/mcpservers/AutoByTaste"
	"github.com/mark3labs/mcp-go/server"
)

var version = "dev"

func main() {
	s := AutoByTaste.NewServer("", version)
	if err := server.ServeStdio(s); err != nil {
		log.Fatalf("AutoByTaste skills MCP server failed: %v", err)
	}
}
