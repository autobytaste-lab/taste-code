package superpower

import (
	"context"
	"encoding/json"

	"github.com/autobytaste-lab/tastecode-go/plugins/superpower/superpowertool"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func NewServer(root, version string) *server.MCPServer {
	if version == "" {
		version = "0.1.0"
	}
	r := superpowertool.NewRunner(version)
	if root != "" {
		r.PluginRoot = root
	}
	s := server.NewMCPServer("superpower-skills-mcp", version, server.WithToolCapabilities(false), server.WithRecovery())
	add := func(name, desc string, opts ...mcp.ToolOption) {
		toolOpts := append([]mcp.ToolOption{mcp.WithDescription(desc)}, opts...)
		s.AddTool(mcp.NewTool(name, toolOpts...), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			res := r.Handle(requestFor(name, req))
			data, err := json.MarshalIndent(res, "", "  ")
			if err != nil {
				return nil, err
			}
			return mcp.NewToolResultText(string(data)), nil
		})
	}
	add("superpower_guide", "Load the default Superpower guide.")
	add("superpower_status", "Inspect Superpower skill readiness.")
	add("superpower_list", "List bundled Superpower skills.", mcp.WithNumber("max_results"))
	add("superpower_search", "Search bundled Superpower skills.", mcp.WithString("query", mcp.Required()), mcp.WithNumber("max_results"))
	add("superpower_load", "Load a bundled Superpower skill.", mcp.WithString("name", mcp.Required()))
	add("superpower_run", "Compose a task prompt with a bundled Superpower skill.", mcp.WithString("name"), mcp.WithString("args"), mcp.WithString("objective"))
	add("superpower_bootstrap", "Bootstrap Superpower guidance.", mcp.WithString("args"), mcp.WithString("objective"))
	add("superpower_transformer", "Start Transformer workflow guidance.", mcp.WithString("requirement"), mcp.WithString("objective"), mcp.WithString("args"))
	return s
}

func requestFor(tool string, req mcp.CallToolRequest) superpowertool.Request {
	r := superpowertool.Request{Name: req.GetString("name", ""), Query: req.GetString("query", "")}
	switch tool {
	case "superpower_status":
		r.Action = "status"
	case "superpower_list":
		r.Action = "list"
	case "superpower_search":
		r.Action = "search"
	case "superpower_load":
		r.Action = "load"
	case "superpower_run":
		r.Action = "run"
		r.Prompt = first(req.GetString("args", ""), req.GetString("objective", ""))
	case "superpower_bootstrap":
		r.Action = "bootstrap"
		r.Prompt = first(req.GetString("args", ""), req.GetString("objective", ""))
	case "superpower_transformer":
		r.Action = "transformer"
		r.Prompt = first(req.GetString("requirement", ""), req.GetString("objective", ""), req.GetString("args", ""))
	default:
		r.Action = "guide"
	}
	return r
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
