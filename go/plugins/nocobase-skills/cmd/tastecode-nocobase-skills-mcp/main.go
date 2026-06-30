package main

import (
	"log"

	"github.com/autobytaste-lab/tastecode-go/plugins/mcpservers/nocobaseskills"
	"github.com/mark3labs/mcp-go/server"
)

var version = "dev"

func main() {
	s := nocobaseskills.NewServer("", version)
	if err := server.ServeStdio(s); err != nil {
		log.Fatalf("NocoBase skills MCP server failed: %v", err)
	}
}
