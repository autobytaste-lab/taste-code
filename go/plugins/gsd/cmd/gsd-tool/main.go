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
	return map[string]plugintool.Handler{
		"list":       list,
		"load":       load,
		"run":        runAsset,
		"search":     search,
		"status":     status,
		"mcp_config": mcpConfig,
		"mcp_setup":  mcpSetup,
	}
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

func gsdMCPServerSpec() plugintool.MCPServerSpec {
	return plugintool.MCPServerSpec{
		Name:    gsd.ServerName,
		Command: gsd.ServerCommand,
		Args:    []string{},
		Tools:   gsd.MCPToolNames,
	}
}
