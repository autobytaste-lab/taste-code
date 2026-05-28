package main

import (
	"errors"
	"io"
	"os"

	"github.com/autobytaste-lab/tastecode-go/internal/plugintool"
	"github.com/autobytaste-lab/tastecode-go/plugins/mcpservers/voice"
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
	assets, err := voice.NewStore(ctx.PluginRoot).List(1000)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"state":       "ready",
		"plugin_root": ctx.PluginRoot,
		"asset_count": len(assets),
		"tools":       []string{"voice", "voice-mcp"},
		"mcp_server":  voice.ServerName,
	}, nil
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
	assets, err := voice.NewStore(ctx.PluginRoot).List(ctx.Input.MaxResults(20))
	if err != nil {
		return nil, err
	}
	return map[string]any{"assets": assets, "count": len(assets)}, nil
}

func search(ctx plugintool.Context) (any, error) {
	query := ctx.Input.StringAlias("query", "objective")
	matches, err := voice.NewStore(ctx.PluginRoot).Search(query, ctx.Input.MaxResults(20))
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
	asset, err := voice.NewStore(ctx.PluginRoot).Load(name)
	if err != nil {
		return nil, err
	}
	return map[string]any{"asset": asset}, nil
}

func plan(ctx plugintool.Context) (any, error) {
	objective := ctx.Input.StringAlias("objective", "prompt")
	if objective == "" {
		objective = ctx.Input.String("args")
	}
	return map[string]any{
		"mode":        "plan",
		"action":      ctx.Input.String("action"),
		"objective":   objective,
		"input_path":  ctx.Input.String("input_path"),
		"output_path": ctx.Input.String("output_path"),
		"engine":      ctx.Input.String("engine"),
		"message":     "Use bundled Voice guidance to plan transcription, TTS, cloning, dubbing, separation, or extraction.",
	}, nil
}

func voiceMCPServerSpec() plugintool.MCPServerSpec {
	return plugintool.MCPServerSpec{
		Name:    voice.ServerName,
		Command: voice.ServerCommand,
		Args:    []string{},
		Tools:   voice.MCPToolNames,
	}
}
