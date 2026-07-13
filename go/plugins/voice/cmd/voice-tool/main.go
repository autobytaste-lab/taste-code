// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"io"
	"os"

	"github.com/autobytaste-lab/tastecode-go/internal/plugintool"
	"github.com/autobytaste-lab/tastecode-go/plugins/voice"
)

const pluginName = "voice"

func main() {
	os.Exit(run(os.Stdin, os.Stdout, os.Stderr))
}

func run(stdin io.Reader, stdout io.Writer, stderr io.Writer) int {
	runner := plugintool.NewRunner(plugintool.Config{Plugin: pluginName, Actions: actions()})
	return runner.Run(stdin, stdout, stderr)
}

func actions() map[string]plugintool.Handler {
	return map[string]plugintool.Handler{
		"list":          list,
		"load":          load,
		"search":        search,
		"run":           plan,
		"new":           plan,
		"plan":          plan,
		"status":        status,
		"scaffold":      plan,
		"build":         plan,
		"doctor":        doctor,
		"stt":           plan,
		"transcribe":    plan,
		"translate":     plan,
		"tts":           plan,
		"voice_clone":   plan,
		"clone":         plan,
		"dub":           plan,
		"dubbing":       plan,
		"isolate":       plan,
		"separate":      plan,
		"youtube":       plan,
		"download":      plan,
		"extract_audio": plan,
		"extract":       plan,
		"extract-audio": plan,
		"batch":         plan,
		"mcp_config":    mcpConfig,
		"mcp_setup":     mcpSetup,
	}
}

func status(ctx plugintool.Context) (any, error) {
	return voice.Handle(map[string]any(ctx.Input), ctx.PluginRoot)
}

func doctor(ctx plugintool.Context) (any, error) {
	status, err := status(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"status": status,
		"checks": []string{
			"Go voice planning tool is available.",
			"Voice MCP server is declared for stdio content-length framing.",
			"Optional local audio engines remain external services and are not required for planning actions.",
		},
	}, nil
}

func mcpConfig(ctx plugintool.Context) (any, error) {
	return plugintool.MCPConfigPayload(ctx.PluginRoot, voiceMCPServerSpec()), nil
}

func mcpSetup(ctx plugintool.Context) (any, error) {
	payload := plugintool.MCPSetupPayload(ctx.PluginRoot, voiceMCPServerSpec())
	payload.Type = "voice_mcp_setup"
	payload.ToolExamples = []map[string]any{
		{"tool": "voice_list", "arguments": map[string]any{"max_results": 10}},
		{"tool": "voice_search", "arguments": map[string]any{"query": "dubbing", "max_results": 5}},
		{"tool": "voice_load", "arguments": map[string]any{"name": "dub-video"}},
		{"tool": "voice_plan", "arguments": map[string]any{"objective": "dub this demo video from Korean to English"}},
	}
	payload.Notes = []string{
		"When installed as a plugin, TasteCode starts this declared Go MCP server and exposes its tools through the MCP client.",
		"The direct voice Go tool remains available for setup/status and workflow planning helpers.",
	}
	return payload, nil
}

func list(ctx plugintool.Context) (any, error) {
	return voice.Handle(map[string]any(ctx.Input), ctx.PluginRoot)
}

func search(ctx plugintool.Context) (any, error) {
	return voice.Handle(map[string]any(ctx.Input), ctx.PluginRoot)
}

func load(ctx plugintool.Context) (any, error) {
	return voice.Handle(map[string]any(ctx.Input), ctx.PluginRoot)
}

func plan(ctx plugintool.Context) (any, error) {
	return voice.Handle(map[string]any(ctx.Input), ctx.PluginRoot)
}

func voiceMCPServerSpec() plugintool.MCPServerSpec {
	return plugintool.MCPServerSpec{
		Name:    voice.ServerName,
		Command: voice.ServerCommand,
		Args:    []string{},
		Tools:   voice.MCPToolNames,
	}
}
