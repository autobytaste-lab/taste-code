package main

import (
	"fmt"
	"os"

	"github.com/autobytaste-lab/tastecode-go/plugins/mcpservers/voice"
	"github.com/mark3labs/mcp-go/server"
)

var version = "0.1.0"

func main() {
	root := os.Getenv("TASTECODE_PLUGIN_ROOT")
	s := voice.NewServer(root, version)
	if err := server.ServeStdio(s); err != nil {
		fmt.Fprintf(os.Stderr, "voice MCP server error: %v\n", err)
		os.Exit(1)
	}
}
