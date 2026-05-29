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
	add("superpower_status", "Inspect Superpower skill and Plugin MCP Builder readiness.")
	add("superpower_list", "List bundled Superpower skills.", mcp.WithNumber("max_results"))
	add("superpower_search", "Search bundled Superpower skills.", mcp.WithString("query", mcp.Required()), mcp.WithNumber("max_results"))
	add("superpower_load", "Load a bundled Superpower skill.", mcp.WithString("name", mcp.Required()))
	add("superpower_run", "Compose a task prompt with a bundled Superpower skill.", mcp.WithString("name"), mcp.WithString("args"), mcp.WithString("objective"))
	add("superpower_bootstrap", "Bootstrap Superpower guidance.", mcp.WithString("args"), mcp.WithString("objective"))
	add("superpower_transformer", "Start Transformer workflow guidance.", mcp.WithString("requirement"), mcp.WithString("objective"), mcp.WithString("args"))
	add("superpower_plugin_mcp_status", "Inspect Plugin MCP Builder runs and workspace state.")
	add("superpower_plugin_mcp_analyze_repo", "Analyze a repository and recommend a Plugin MCP or native MCP integration strategy.", mcp.WithString("repo_url", mcp.Required()), mcp.WithString("run_id"))
	add("superpower_plugin_mcp_generate_bundle", "Generate a TasteCode Plugin MCP bundle from an analysis.json artifact.", mcp.WithString("analysis_path", mcp.Required()), mcp.WithString("output_dir"))
	add("superpower_plugin_mcp_acceptance", "Run static and optional raw-protocol acceptance checks for a generated Plugin MCP bundle.", mcp.WithString("plugin_path", mcp.Required()), mcp.WithString("run_id"), mcp.WithBoolean("live"))
	add("superpower_plugin_mcp_build", "Analyze a repository and build either a Plugin MCP bundle or native MCP provider report.", mcp.WithString("repo_url", mcp.Required()), mcp.WithString("output_dir"), mcp.WithString("run_id"), mcp.WithBoolean("live"), mcp.WithBoolean("bundle"))
	return s
}

func requestFor(tool string, req mcp.CallToolRequest) superpowertool.Request {
	r := superpowertool.Request{Name: req.GetString("name", ""), Query: req.GetString("query", ""), MaxResults: req.GetInt("max_results", 20)}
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
		r.Args = req.GetString("args", "")
		r.Objective = req.GetString("objective", "")
	case "superpower_bootstrap":
		r.Action = "bootstrap"
		r.Args = req.GetString("args", "")
		r.Objective = req.GetString("objective", "")
	case "superpower_transformer":
		r.Action = "transformer"
		r.Requirement = req.GetString("requirement", "")
		r.Objective = req.GetString("objective", "")
		r.Args = req.GetString("args", "")
	case "superpower_plugin_mcp_status":
		r.Action = "plugin_mcp_status"
	case "superpower_plugin_mcp_analyze_repo":
		r.Action = "plugin_mcp_analyze_repo"
		r.RepoURL = req.GetString("repo_url", "")
		r.RunID = req.GetString("run_id", "")
	case "superpower_plugin_mcp_generate_bundle":
		r.Action = "plugin_mcp_generate_bundle"
		r.AnalysisPath = req.GetString("analysis_path", "")
		r.OutputDir = req.GetString("output_dir", "")
	case "superpower_plugin_mcp_acceptance":
		r.Action = "plugin_mcp_acceptance"
		r.PluginPath = req.GetString("plugin_path", "")
		r.RunID = req.GetString("run_id", "")
		r.Live = req.GetBool("live", false)
	case "superpower_plugin_mcp_build":
		r.Action = "plugin_mcp_build"
		r.RepoURL = req.GetString("repo_url", "")
		r.OutputDir = req.GetString("output_dir", "")
		r.RunID = req.GetString("run_id", "")
		r.Live = req.GetBool("live", false)
		r.Bundle = req.GetBool("bundle", false)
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
