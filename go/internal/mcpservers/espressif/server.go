package espressif

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/autobytaste-lab/tastecode-go/internal/mcpserverutil"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func NewServer(dbPath, version string) *server.MCPServer {
	store := NewStore(dbPath)
	s := server.NewMCPServer(
		ServerName,
		version,
		server.WithToolCapabilities(false),
		server.WithRecovery(),
	)

	s.AddTool(mcp.NewTool(
		"espressif_search_docs",
		mcp.WithDescription("Search the local Espressif/ESP32 technical document database."),
		mcp.WithString("query", mcp.Required(), mcp.Description("Search query.")),
		mcp.WithNumber("limit", mcp.Description("Maximum number of results, 1-100.")),
	), searchHandler(store))

	s.AddTool(mcp.NewTool(
		"espressif_get_doc",
		mcp.WithDescription("Fetch one Espressif document row by local database id."),
		mcp.WithNumber("id", mcp.Required(), mcp.Description("Local database document id.")),
	), getHandler(store))

	s.AddTool(mcp.NewTool(
		"espressif_stats",
		mcp.WithDescription("Return counts and category summaries for the local Espressif document database."),
	), statsHandler(store))

	s.AddTool(mcp.NewTool(
		"espressif_status",
		mcp.WithDescription("Inspect Espressif docs MCP database readiness."),
	), statusHandler(store))

	s.AddResource(mcp.NewResource(
		StatsResource,
		"Espressif document database stats",
		mcp.WithMIMEType("application/json"),
		mcp.WithResourceDescription("Counts and category summaries for the local Espressif document database."),
	), statsResourceHandler(store))

	return s
}

func searchHandler(store Store) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		query, err := req.RequireString("query")
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		results, err := store.Search(query, int(req.GetFloat("limit", 10)))
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "query": query, "db_path": store.DBPath, "results": results})
	}
}

func getHandler(store Store) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		doc, err := store.Get(int64(req.GetFloat("id", 0)))
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "db_path": store.DBPath, "document": doc})
	}
}

func statsHandler(store Store) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		stats, err := store.Stats()
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "stats": stats})
	}
}

func statusHandler(store Store) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "status": store.Status()})
	}
}

func statsResourceHandler(store Store) server.ResourceHandlerFunc {
	return func(ctx context.Context, req mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		if req.Params.URI != StatsResource {
			return nil, fmt.Errorf("unknown resource: %s", req.Params.URI)
		}
		stats, err := store.Stats()
		if err != nil {
			return nil, err
		}
		body, err := json.MarshalIndent(map[string]any{"ok": true, "stats": stats}, "", "  ")
		if err != nil {
			return nil, err
		}
		return []mcp.ResourceContents{mcp.TextResourceContents{URI: StatsResource, MIMEType: "application/json", Text: mcpserverutil.RedactSecrets(string(body))}}, nil
	}
}
