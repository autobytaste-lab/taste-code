// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"errors"
	"io"
	"os"

	"github.com/autobytaste-lab/tastecode-go/internal/plugintool"
	"github.com/autobytaste-lab/tastecode-go/plugins/mcpservers/officeskills"
)

const pluginName = "officeskills"

func main() {
	os.Exit(run(os.Stdin, os.Stdout, os.Stderr))
}

func run(stdin io.Reader, stdout io.Writer, stderr io.Writer) int {
	runner := plugintool.NewRunner(plugintool.Config{Plugin: pluginName, Actions: actions()})
	return runner.Run(stdin, stdout, stderr)
}

func actions() map[string]plugintool.Handler {
	return map[string]plugintool.Handler{
		"guide":      guide,
		"status":     status,
		"mcp_config": mcpConfig,
		"mcp_setup":  mcpSetup,
		"list":       list,
		"search":     search,
		"load":       load,
		"run":        runSkill,
	}
}

func guide(ctx plugintool.Context) (any, error) {
	store := officeskills.NewStore(ctx.PluginRoot)
	guide, err := store.Guide()
	if err != nil {
		return nil, err
	}
	skills, err := store.List(ctx.Input.MaxResults(20))
	if err != nil {
		return nil, err
	}
	return map[string]any{"guide": guide, "skills": skills}, nil
}

func status(ctx plugintool.Context) (any, error) {
	return officeskills.NewStore(ctx.PluginRoot).Status()
}

func mcpConfig(ctx plugintool.Context) (any, error) {
	return plugintool.MCPConfigPayload(ctx.PluginRoot, officeMCPServerSpec()), nil
}

func mcpSetup(ctx plugintool.Context) (any, error) {
	payload := plugintool.MCPSetupPayload(ctx.PluginRoot, officeMCPServerSpec())
	payload.Type = "office_skills_mcp_setup"
	payload.ToolExamples = []map[string]any{
		{"tool": "office_skill_list", "arguments": map[string]any{"max_results": 10}},
		{"tool": "office_skill_search", "arguments": map[string]any{"query": "docx", "max_results": 5}},
		{"tool": "office_skill_load", "arguments": map[string]any{"name": "documents"}},
		{"tool": "office_skill_run", "arguments": map[string]any{"name": "spreadsheets", "args": "analyze this workbook"}},
	}
	payload.Notes = []string{
		"When installed as a plugin, TasteCode starts this declared MCP server and exposes its tools through the MCP client.",
		"The direct office_skill_tool remains available for setup/status and vendored skill helpers.",
	}
	return payload, nil
}

func list(ctx plugintool.Context) (any, error) {
	skills, err := officeskills.NewStore(ctx.PluginRoot).List(ctx.Input.MaxResults(20))
	if err != nil {
		return nil, err
	}
	return map[string]any{"skills": skills}, nil
}

func search(ctx plugintool.Context) (any, error) {
	query := ctx.Input.StringAlias("query", "objective")
	matches, err := officeskills.NewStore(ctx.PluginRoot).Search(query, ctx.Input.MaxResults(20))
	if err != nil {
		return nil, err
	}
	return map[string]any{"matches": matches}, nil
}

func load(ctx plugintool.Context) (any, error) {
	name := ctx.Input.String("name")
	if name == "" {
		return nil, errors.New("name is required")
	}
	skill, err := officeskills.NewStore(ctx.PluginRoot).Load(name)
	if err != nil {
		return nil, err
	}
	return map[string]any{"skill": skill}, nil
}

func runSkill(ctx plugintool.Context) (any, error) {
	name := ctx.Input.String("name")
	if name == "" {
		return nil, errors.New("name is required")
	}
	args := ctx.Input.StringAlias("args", "objective")
	skill, err := officeskills.NewStore(ctx.PluginRoot).Run(name, args)
	if err != nil {
		return nil, err
	}
	return map[string]any{"skill": skill}, nil
}

func officeMCPServerSpec() plugintool.MCPServerSpec {
	return plugintool.MCPServerSpec{
		Name:    officeskills.ServerName,
		Command: officeskills.ServerCommand,
		Args:    []string{},
		Tools:   officeskills.MCPToolNames,
	}
}
