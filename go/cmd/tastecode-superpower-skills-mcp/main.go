package main

import (
	"log"

	"github.com/autobytaste-lab/tastecode-go/internal/mcpservers/superpower"
	"github.com/mark3labs/mcp-go/server"
)

var version = "dev"

func main() {
	s := superpower.NewServer("", version)
	if err := server.ServeStdio(s); err != nil {
		log.Fatalf("superpower skills MCP server failed: %v", err)
	}
}
