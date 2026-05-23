package officeskills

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
		"office_skill_guide",
		mcp.WithDescription("Return the Office Skills guide and available skill summaries."),
		mcp.WithNumber("max_results", mcp.Description("Maximum results, 1-50.")),
	), guideHandler(store))

	s.AddTool(mcp.NewTool(
		"office_skill_status",
		mcp.WithDescription("Inspect vendored Office Skills availability."),
	), statusHandler(store))

	s.AddTool(mcp.NewTool(
		"office_skill_list",
		mcp.WithDescription("List vendored Office Skills."),
		mcp.WithNumber("max_results", mcp.Description("Maximum results, 1-50.")),
	), listHandler(store))

	s.AddTool(mcp.NewTool(
		"office_skill_search",
		mcp.WithDescription("Search vendored Office Skill names, descriptions, and content."),
		mcp.WithString("query", mcp.Required(), mcp.Description("Search query.")),
		mcp.WithNumber("max_results", mcp.Description("Maximum results, 1-50.")),
	), searchHandler(store))

	s.AddTool(mcp.NewTool(
		"office_skill_load",
		mcp.WithDescription("Load one vendored Office Skill by name."),
		mcp.WithString("name", mcp.Required(), mcp.Description("Skill name.")),
	), loadHandler(store))

	s.AddTool(mcp.NewTool(
		"office_skill_run",
		mcp.WithDescription("Compose a prompt using one vendored Office Skill."),
		mcp.WithString("name", mcp.Required(), mcp.Description("Skill name.")),
		mcp.WithString("args", mcp.Description("Optional task or context.")),
	), runHandler(store))

	return s
}

func guideHandler(store Store) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		guide, err := store.Guide()
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		skills, err := store.List(maxResults(req))
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "guide": guide, "skills": skills})
	}
}

func statusHandler(store Store) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		status, err := store.Status()
		if err != nil {
			return mcpserverutil.ToolErrorResult(err)
		}
		return mcpserverutil.JSONTextResult(map[string]any{"ok": true, "status": status})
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
		skill, err := store.Load(name)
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

func maxResults(req mcp.CallToolRequest) int {
	return mcpserverutil.ClampMaxResults(int(req.GetFloat("max_results", 20)), 20)
}
