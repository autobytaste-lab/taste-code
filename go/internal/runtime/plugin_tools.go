// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"

	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

type pluginToolAdapter struct {
	tool      *pluginpkg.PluginTool
	workspace string
}

// PluginToolsFromManifests adapts discovered manifest tools for runtime advertisement and execution.
func PluginToolsFromManifests(tools []*pluginpkg.PluginTool) []PluginTool {
	return PluginToolsFromManifestsForWorkspace(tools, "")
}

// PluginToolsFromManifestsForWorkspace adapts discovered manifest tools and passes the active workspace to plugin execution.
func PluginToolsFromManifestsForWorkspace(tools []*pluginpkg.PluginTool, workspace string) []PluginTool {
	if len(tools) == 0 {
		return nil
	}
	builtinNames := mvpToolSpecsByName()
	result := make([]PluginTool, 0, len(tools))
	for _, tool := range tools {
		if tool == nil {
			continue
		}
		if _, conflicts := builtinNames[tool.Name]; conflicts {
			continue
		}
		result = append(result, pluginToolAdapter{tool: tool, workspace: workspace})
	}
	return result
}

// pluginToolAdapter.Definition implements the definition operation for the pluginToolAdapter receiver.
func (t pluginToolAdapter) Definition() ToolDefinition {
	schema := map[string]interface{}{"type": "object"}
	if len(t.tool.InputSchema) > 0 && json.Valid(t.tool.InputSchema) {
		var decoded map[string]interface{}
		if err := json.Unmarshal(t.tool.InputSchema, &decoded); err == nil && len(decoded) > 0 {
			schema = decoded
		}
	}
	desc := t.tool.Description
	return ToolDefinition{
		Name:        t.tool.Name,
		Description: &desc,
		InputSchema: schema,
	}
}

// pluginToolAdapter.Execute implements the execute operation for the pluginToolAdapter receiver.
func (t pluginToolAdapter) Execute(input string) (string, error) {
	return t.tool.ExecuteJSONWithWorkspace(input, t.workspace)
}

// pluginToolAdapter.RequiredPermission implements the required permission operation for the
// pluginToolAdapter receiver.
func (t pluginToolAdapter) RequiredPermission() string {
	if t.tool.Permission == "" {
		return "danger-full-access"
	}
	return t.tool.Permission.String()
}
