package main

import mcpserver "github.com/mark3labs/mcp-go/server"

type Runtime struct {
	cfg Config
}

func NewRuntimeFromEnv(version string) (*Runtime, error) {
	cfg, err := NewConfigFromEnv(version)
	if err != nil {
		return nil, err
	}
	return NewRuntime(cfg), nil
}

func NewRuntime(cfg Config) *Runtime {
	return &Runtime{cfg: cfg}
}

func (r *Runtime) NewServer() *mcpserver.MCPServer {
	return mcpserver.NewMCPServer(ServerName, r.cfg.Version, mcpserver.WithToolCapabilities(false), mcpserver.WithRecovery())
}
