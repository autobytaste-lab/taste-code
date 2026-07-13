// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package nocobaseskills

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func NewServer(root, version string) *server.MCPServer {
	if version == "" {
		version = "0.1.0"
	}
	store := NewStore(root)
	s := server.NewMCPServer(ServerName, version, server.WithToolCapabilities(false), server.WithRecovery())
	s.AddTool(mcp.NewTool("nocobase_skill_guide", mcp.WithDescription("Guide for using bundled NocoBase skills."), mcp.WithNumber("max_results")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		guide, err := store.Guide()
		if err != nil {
			return nil, err
		}
		skills, err := store.List(req.GetInt("max_results", 20))
		if err != nil {
			return nil, err
		}
		return jsonResult(map[string]any{"guide": guide, "skills": skills})
	})
	s.AddTool(mcp.NewTool("nocobase_skill_status", mcp.WithDescription("Inspect NocoBase Skills MCP readiness.")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		res, err := store.Status()
		if err != nil {
			return nil, err
		}
		return jsonResult(res)
	})
	s.AddTool(mcp.NewTool("nocobase_skill_list", mcp.WithDescription("List bundled NocoBase skills."), mcp.WithNumber("max_results")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		skills, err := store.List(req.GetInt("max_results", 20))
		if err != nil {
			return nil, err
		}
		return jsonResult(map[string]any{"skills": skills, "count": len(skills)})
	})
	s.AddTool(mcp.NewTool("nocobase_skill_search", mcp.WithDescription("Search bundled NocoBase skills."), mcp.WithString("query", mcp.Required()), mcp.WithNumber("max_results")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		matches, err := store.Search(req.GetString("query", ""), req.GetInt("max_results", 20))
		if err != nil {
			return nil, err
		}
		return jsonResult(map[string]any{"matches": matches, "count": len(matches)})
	})
	s.AddTool(mcp.NewTool("nocobase_skill_load", mcp.WithDescription("Load a bundled NocoBase skill."), mcp.WithString("name", mcp.Required())), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		skill, err := store.Load(req.GetString("name", ""))
		if err != nil {
			return nil, err
		}
		return jsonResult(map[string]any{"skill": skill, "content": skill.Content})
	})
	s.AddTool(mcp.NewTool("nocobase_skill_run", mcp.WithDescription("Compose a task prompt using a bundled NocoBase skill."), mcp.WithString("name", mcp.Required()), mcp.WithString("args"), mcp.WithString("objective")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetString("args", "")
		if args == "" {
			args = req.GetString("objective", "")
		}
		res, err := store.Run(req.GetString("name", ""), args)
		if err != nil {
			return nil, err
		}
		return jsonResult(res)
	})
	return s
}
