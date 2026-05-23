package superpower

import (
	"context"

	"github.com/autobytaste-lab/tastecode-go/internal/mcpserverutil"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func NewServer(root, version string) *server.MCPServer {
	store := NewStore(root)
	s := server.NewMCPServer(
		ServerName,
		version,
		server.WithToolCapabilities(false),
		server.WithRecovery(),
	)
	s.AddTool(mcp.NewTool(
		"superpower_guide",
		mcp.WithDescription("Return the Superpowers workflow guide and bootstrap skill summary."),
	), guideHandler(store))
	s.AddTool(mcp.NewTool(
		"superpower_status",
		mcp.WithDescription("Inspect bundled Superpowers skill availability."),
	), statusHandler(store))
	s.AddTool(mcp.NewTool(
		"superpower_list",
		mcp.WithDescription("List bundled Superpowers skills."),
		mcp.WithNumber("max_results", mcp.Description("Maximum results, 1-50.")),
	), listHandler(store))
	s.AddTool(mcp.NewTool(
		"superpower_search",
		mcp.WithDescription("Search bundled Superpowers skill names, descriptions, and content."),
		mcp.WithString("query", mcp.Required(), mcp.Description("Search query.")),
		mcp.WithNumber("max_results", mcp.Description("Maximum results, 1-50.")),
	), searchHandler(store))
	s.AddTool(mcp.NewTool(
		"superpower_load",
		mcp.WithDescription("Load one bundled Superpowers skill by name."),
		mcp.WithString("name", mcp.Required(), mcp.Description("Skill name.")),
	), loadHandler(store))
	s.AddTool(mcp.NewTool(
		"superpower_run",
		mcp.WithDescription("Compose a prompt using one bundled Superpowers skill."),
		mcp.WithString("name", mcp.Required(), mcp.Description("Skill name.")),
		mcp.WithString("args", mcp.Description("Optional task or context.")),
	), runHandler(store))
	s.AddTool(mcp.NewTool(
		"superpower_bootstrap",
		mcp.WithDescription("Compose a bootstrap prompt for using Superpowers."),
		mcp.WithString("args", mcp.Description("Optional task or context.")),
	), bootstrapHandler(store))
	s.AddTool(mcp.NewTool(
		"superpower_transformer",
		mcp.WithDescription("Start the Superpower Transformer workflow for a requirement."),
		mcp.WithString("requirement", mcp.Description("Implementation requirement.")),
	), transformerHandler())
	return s
}

func guideHandler(store Store) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		bootstrap, err := store.Read("using-superpowers")
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "guide": Guide(), "bootstrap_skill": bootstrap})
	}
}

func statusHandler(store Store) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "status": store.Status()})
	}
}

func listHandler(store Store) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		skills, err := store.List(maxResults(req))
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "skills": skills})
	}
}

func searchHandler(store Store) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		query, err := req.RequireString("query")
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		matches, err := store.Search(query, maxResults(req))
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "matches": matches})
	}
}

func loadHandler(store Store) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		name, err := req.RequireString("name")
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		skill, err := store.Read(name)
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "skill": skill})
	}
}

func runHandler(store Store) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		name, err := req.RequireString("name")
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		skill, err := store.Run(name, req.GetString("args", ""))
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "skill": skill})
	}
}

func bootstrapHandler(store Store) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		skill, err := store.Run("using-superpowers", req.GetString("args", ""))
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "guide": Guide(), "skill": skill})
	}
}

func transformerHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "workflow": TransformerWorkflow(req.GetString("requirement", ""))})
	}
}

func maxResults(req mcp.CallToolRequest) int {
	return mcpserverutil.ClampMaxResults(int(req.GetFloat("max_results", 20)), 20)
}
