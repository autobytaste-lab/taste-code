// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"errors"
	"io"
	"os"

	"github.com/autobytaste-lab/tastecode-go/internal/plugintool"
	"github.com/autobytaste-lab/tastecode-go/plugins/mcpservers/gsd"
)

const pluginName = "gsd"

func main() {
	os.Exit(run(os.Stdin, os.Stdout, os.Stderr))
}

func run(stdin io.Reader, stdout io.Writer, stderr io.Writer) int {
	runner := plugintool.NewRunner(plugintool.Config{Plugin: pluginName, Actions: actions()})
	return runner.Run(stdin, stdout, stderr)
}

func actions() map[string]plugintool.Handler {
	handlers := map[string]plugintool.Handler{
		"list":       list,
		"load":       load,
		"run":        runAsset,
		"search":     search,
		"status":     status,
		"mcp_config": mcpConfig,
		"mcp_setup":  mcpSetup,
	}
	for _, action := range []string{
		"new_project", "bootstrap", "bootstrap_project", "new_project_finalize", "new_project_answer",
		"explore", "scan", "map", "explore_codebase", "map_codebase", "codebase_explore", "codebase", "codebase_init", "init_codebase",
		"discovery_finalize", "finalize", "roadmap", "roadmap_analyze", "phase", "begin_phase", "phase_begin", "complete_phase", "phase_complete",
		"autonomous_start", "start", "improve", "autonomous_improve", "improve_project", "copy", "copy_website", "copy_site", "website_copy",
		"site_copy", "clone_website", "reference_website", "debug", "debugger",
	} {
		handlers[action] = workflowAction
	}
	for _, action := range []string{
		"new_project_status", "new_project_reset", "discovery_status", "discovery_reset", "state", "phase_status", "autonomous_status", "autonomous_next", "next",
	} {
		handlers[action] = status
	}
	return handlers
}

func status(ctx plugintool.Context) (any, error) {
	store := gsd.NewStore(ctx.PluginRoot)
	assets, err := store.List("", 1000)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"state":       "ready",
		"plugin_root": ctx.PluginRoot,
		"asset_count": len(assets),
		"tools":       []string{"gsd", "gsd-mcp"},
		"mcp_server":  gsd.ServerName,
	}, nil
}

func mcpConfig(ctx plugintool.Context) (any, error) {
	return plugintool.MCPConfigPayload(ctx.PluginRoot, gsdMCPServerSpec()), nil
}

func mcpSetup(ctx plugintool.Context) (any, error) {
	payload := plugintool.MCPSetupPayload(ctx.PluginRoot, gsdMCPServerSpec())
	payload.Type = "gsd_mcp_setup"
	payload.ToolExamples = []map[string]any{
		{"tool": "gsd_list", "arguments": map[string]any{"max_results": 10}},
		{"tool": "gsd_search", "arguments": map[string]any{"query": "autonomous", "max_results": 5}},
		{"tool": "gsd_load", "arguments": map[string]any{"name": "autonomous"}},
		{"tool": "gsd_run", "arguments": map[string]any{"name": "autonomous", "args": "ship the current phase"}},
	}
	payload.Notes = []string{
		"When installed as a plugin, TasteCode starts this declared Go MCP server and exposes its tools through the MCP client.",
		"The direct gsd Go tool remains available for setup/status and workflow asset helpers.",
	}
	return payload, nil
}

func list(ctx plugintool.Context) (any, error) {
	assets, err := gsd.NewStore(ctx.PluginRoot).List(ctx.Input.String("type"), ctx.Input.MaxResults(20))
	if err != nil {
		return nil, err
	}
	return map[string]any{"assets": assets, "count": len(assets)}, nil
}

func search(ctx plugintool.Context) (any, error) {
	query := ctx.Input.StringAlias("query", "objective")
	matches, err := gsd.NewStore(ctx.PluginRoot).Search(query, ctx.Input.MaxResults(20))
	if err != nil {
		return nil, err
	}
	return map[string]any{"matches": matches, "count": len(matches)}, nil
}

func load(ctx plugintool.Context) (any, error) {
	name := ctx.Input.String("name")
	if name == "" {
		return nil, errors.New("name is required")
	}
	asset, err := gsd.NewStore(ctx.PluginRoot).Load(name, ctx.Input.String("type"))
	if err != nil {
		return nil, err
	}
	return map[string]any{"asset": asset}, nil
}

func runAsset(ctx plugintool.Context) (any, error) {
	name := ctx.Input.String("name")
	if name == "" {
		name = "autonomous"
	}
	asset, err := gsd.NewStore(ctx.PluginRoot).Load(name, ctx.Input.String("type"))
	if err != nil {
		return nil, err
	}
	args := ctx.Input.StringAlias("args", "objective")
	return map[string]any{
		"mode":    "run",
		"asset":   asset,
		"args":    args,
		"message": "Apply the bundled GSD workflow guidance to the current task.",
	}, nil
}

func workflowAction(ctx plugintool.Context) (any, error) {
	action := ctx.Input.String("action")
	name := workflowAssetName(action)
	if requested := ctx.Input.String("name"); requested != "" {
		name = requested
	}
	asset, err := gsd.NewStore(ctx.PluginRoot).Load(name, ctx.Input.String("type"))
	if err != nil {
		asset, err = gsd.NewStore(ctx.PluginRoot).Load("autonomous", "")
		if err != nil {
			return nil, err
		}
	}
	args := ctx.Input.StringAlias("args", "objective")
	return map[string]any{
		"mode":      "workflow",
		"action":    action,
		"asset":     asset,
		"args":      args,
		"workspace": ctx.Input.StringAlias("workspace", "cwd"),
		"message":   "Apply the bundled GSD workflow guidance to the current task.",
	}, nil
}

func workflowAssetName(action string) string {
	switch action {
	case "bootstrap", "bootstrap_project", "new_project", "new_project_finalize", "new_project_answer":
		return "new-project"
	case "explore", "scan", "explore_codebase", "codebase_explore", "codebase", "codebase_init", "init_codebase":
		return "explore"
	case "map", "map_codebase":
		return "map-codebase"
	case "roadmap", "roadmap_analyze":
		return "plan-phase"
	case "phase", "begin_phase", "phase_begin", "complete_phase", "phase_complete":
		return "phase"
	case "autonomous_start", "start":
		return "autonomous"
	case "improve", "autonomous_improve", "improve_project":
		return "improve"
	case "copy", "copy_website", "copy_site", "website_copy", "site_copy", "clone_website", "reference_website":
		return "copy"
	case "debug", "debugger":
		return "debug"
	default:
		return "autonomous"
	}
}

func gsdMCPServerSpec() plugintool.MCPServerSpec {
	return plugintool.MCPServerSpec{
		Name:    gsd.ServerName,
		Command: gsd.ServerCommand,
		Args:    []string{},
		Tools:   gsd.MCPToolNames,
	}
}
