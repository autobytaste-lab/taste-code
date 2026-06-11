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
		fmt.Fprintf(os.Stderr, "pronunciation MCP server config error: %v\n", err)
		os.Exit(1)
	}
	if err := mcpserver.ServeStdio(runtime.NewServer()); err != nil {
		fmt.Fprintf(os.Stderr, "pronunciation MCP server error: %v\n", err)
		os.Exit(1)
	}
}
