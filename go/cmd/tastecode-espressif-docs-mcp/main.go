package main

import (
	"fmt"
	"os"

	"github.com/autobytaste-lab/tastecode-go/internal/mcpservers/espressif"
	"github.com/mark3labs/mcp-go/server"
)

var version = "dev"

func main() {
	s := espressif.NewServer(os.Getenv("ESPRESSIF_DB_PATH"), version)
	if err := server.ServeStdio(s); err != nil {
		fmt.Fprintf(os.Stderr, "espressif docs MCP server error: %v\n", err)
		os.Exit(1)
	}
}
