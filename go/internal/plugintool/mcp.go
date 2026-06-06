package plugintool

import (
	"os"
	"path/filepath"

	"github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

type MCPServerSpec struct {
	Name    string
	Command string
	Args    []string
	Tools   []string
}

type MCPConfig struct {
	MCPServers map[string]MCPServer `json:"mcpServers"`
}

type MCPServer struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

type MCPSetup struct {
	Type                    string            `json:"type"`
	Server                  string            `json:"server"`
	Transport               string            `json:"transport"`
	PluginDeclaredMCPServer bool              `json:"plugin_declared_mcp_server"`
	Config                  MCPConfig         `json:"config"`
	Status                  map[string]any    `json:"status"`
	ToolDiscovery           map[string]string `json:"tool_discovery"`
	ToolExamples            []map[string]any  `json:"tool_examples"`
	Notes                   []string          `json:"notes"`
}

func MCPConfigPayload(root string, spec MCPServerSpec) MCPConfig {
	return MCPConfig{MCPServers: map[string]MCPServer{spec.Name: {Type: "stdio", Command: commandPath(root, spec.Command), Args: spec.Args}}}
}

func MCPSetupPayload(root string, spec MCPServerSpec) MCPSetup {
	return MCPSetup{
		Type:                    spec.Name + "_setup",
		Server:                  spec.Name,
		Transport:               "stdio",
		PluginDeclaredMCPServer: true,
		Config:                  MCPConfigPayload(root, spec),
		Status: map[string]any{
			"mcp_server":         spec.Name,
			"mcp_transport":      "stdio",
			"mcp_command":        spec.Command,
			"mcp_command_path":   commandPath(root, spec.Command),
			"mcp_command_exists": isFile(commandPath(root, spec.Command)),
			"mcp_tools":          spec.Tools,
		},
		ToolDiscovery: map[string]string{"server": spec.Name, "tool": "__list_tools"},
	}
}

func commandPath(root, command string) string {
	command = plugin.ExpandPluginCommandPlaceholders(command)
	if filepath.IsAbs(command) {
		return command
	}
	return filepath.Clean(filepath.Join(root, command))
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
