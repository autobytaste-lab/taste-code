// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/autobytaste-lab/tastecode-go/internal/railway"
)

type railwayToolInput struct {
	Action       string                 `json:"action"`
	ClientID     string                 `json:"client_id,omitempty"`
	ClientSecret string                 `json:"client_secret,omitempty"`
	RedirectURI  string                 `json:"redirect_uri,omitempty"`
	Scopes       []string               `json:"scopes,omitempty"`
	State        string                 `json:"state,omitempty"`
	Prompt       string                 `json:"prompt,omitempty"`
	Code         string                 `json:"code,omitempty"`
	CodeVerifier string                 `json:"code_verifier,omitempty"`
	Query        string                 `json:"query,omitempty"`
	Variables    map[string]interface{} `json:"variables,omitempty"`
	ServerName   string                 `json:"server_name,omitempty"`
}

type railwayMCPConfigOutput struct {
	ServerName    string                 `json:"server_name"`
	MCPServers    map[string]interface{} `json:"mcpServers"`
	Prerequisites []string               `json:"prerequisites"`
	AuthModes     []string               `json:"auth_modes"`
	NextSteps     []string               `json:"next_steps"`
}

// handleRailwayBuiltinWithWorkspace implements the handle railway builtin with workspace operation.
func handleRailwayBuiltinWithWorkspace(input string, workspace string) (string, error) {
	var in railwayToolInput
	if input != "" {
		if err := json.Unmarshal([]byte(input), &in); err != nil {
			return "", fmt.Errorf("parse railway input: %w", err)
		}
	}
	if in.Action == "" {
		in.Action = "status"
	}
	if workspace == "" {
		workspace, _ = os.Getwd()
	}
	client := railway.NewClient(railway.DefaultStorePath(workspace))

	var out interface{}
	var err error
	switch in.Action {
	case "begin_auth", "auth_url":
		out, err = client.BeginAuth(railway.AuthStartInput{
			ClientID:    in.ClientID,
			RedirectURI: in.RedirectURI,
			Scopes:      in.Scopes,
			State:       in.State,
			Prompt:      in.Prompt,
		})
	case "exchange_code":
		out, err = client.ExchangeCode(railway.ExchangeInput{
			Code:         in.Code,
			State:        in.State,
			ClientID:     in.ClientID,
			ClientSecret: in.ClientSecret,
			RedirectURI:  in.RedirectURI,
			CodeVerifier: in.CodeVerifier,
		})
	case "refresh":
		out, err = client.Refresh(railway.RefreshInput{
			ClientID:     in.ClientID,
			ClientSecret: in.ClientSecret,
		})
	case "status":
		out = client.Status()
	case "mcp_config", "mcp_setup", "mcp":
		out = railwayMCPConfig(in.ServerName)
	case "me":
		out, err = client.Me()
	case "graphql":
		out, err = client.GraphQL(railway.GraphQLInput{
			Query:     in.Query,
			Variables: in.Variables,
		})
	case "clear_auth", "logout":
		err = client.ClearAuth()
		out = map[string]interface{}{"status": "cleared"}
	default:
		return "", fmt.Errorf("unsupported railway action %q", in.Action)
	}
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// handleRailwayBuiltin implements the handle railway builtin operation.
func handleRailwayBuiltin(input string) (string, error) {
	workspace, _ := os.Getwd()
	return handleRailwayBuiltinWithWorkspace(input, workspace)
}

// railwayMCPConfig implements the railway mcp config operation.
func railwayMCPConfig(serverName string) railwayMCPConfigOutput {
	if serverName == "" {
		serverName = "railway-mcp-server"
	}
	server := map[string]interface{}{
		"type":    "stdio",
		"command": "npx",
		"args":    []string{"-y", "@railway/mcp-server"},
	}
	return railwayMCPConfigOutput{
		ServerName: serverName,
		MCPServers: map[string]interface{}{
			serverName: server,
		},
		Prerequisites: []string{
			"Node.js and npx are available on PATH.",
			"Railway CLI is installed and authenticated with `railway login`, or a Railway API token is configured for TasteCode's direct railway tool.",
		},
		AuthModes: []string{
			"TasteCode-managed: set RAILWAY_API_TOKEN for the built-in railway GraphQL tool and non-technical publish flows.",
			"Local MCP: the official Railway MCP server shells out to the Railway CLI, so run `railway login` before using MCP tools.",
			"BYO OAuth: call railway begin_auth/exchange_code for scoped GraphQL access through the built-in railway tool.",
		},
		NextSteps: []string{
			"Ensure the default .tastecode/settings.json mcpServers entry includes this object, or add it to the active config scope.",
			"Restart the MCP client/session so list_mcp_resources and mcp tool discovery reconnect to railway-mcp-server.",
			"Use MCP tools such as check-railway-status, list-projects, deploy, generate-domain, and get-logs for interactive Railway workflows.",
		},
	}
}
