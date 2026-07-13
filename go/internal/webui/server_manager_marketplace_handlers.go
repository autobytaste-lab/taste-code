// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"net/http"

	mcpproviderpkg "github.com/autobytaste-lab/tastecode-go/internal/mcpprovider"
	skillspkg "github.com/autobytaste-lab/tastecode-go/internal/skills"
)

type serverManagerMarketplacesResponse struct {
	Marketplaces []serverManagerMarketplace `json:"marketplaces"`
	Skills       []skillspkg.CatalogEntry   `json:"skills"`
	MCPProviders mcpproviderpkg.Response    `json:"mcpProviders"`
	Plugins      pluginsResponse            `json:"plugins"`
}

type serverManagerMarketplace struct {
	ID             string            `json:"id"`
	Label          string            `json:"label"`
	Description    string            `json:"description"`
	InstalledCount int               `json:"installedCount"`
	EnabledCount   int               `json:"enabledCount,omitempty"`
	AvailableCount int               `json:"availableCount,omitempty"`
	Routes         map[string]string `json:"routes"`
	Actions        []string          `json:"actions"`
}

// Server.handleServerManagerMarketplaces exposes one server-manager view over the
// TasteCode plugin, MCP provider, and Agent Skill marketplaces. It intentionally
// reuses the existing dedicated marketplace APIs for mutation while giving
// server-manager clients one stable discovery endpoint for inventory, counts,
// route affordances, and supported actions.
func (s *Server) handleServerManagerMarketplaces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}

	skillEntries, err := skillspkg.NewService(s.requestWorkspaceRoot(r)).List()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	plugins := s.pluginsResponse()
	mcpProviders := mcpproviderpkg.VisibleResponse(s.mcpProvidersResponse())

	writeJSON(w, http.StatusOK, serverManagerMarketplacesResponse{
		Marketplaces: []serverManagerMarketplace{
			serverManagerSkillMarketplace(skillEntries),
			serverManagerMCPMarketplace(mcpProviders),
			serverManagerPluginMarketplace(plugins),
		},
		Skills:       skillEntries,
		MCPProviders: mcpProviders,
		Plugins:      plugins,
	})
}

// serverManagerSkillMarketplace builds the skill marketplace card for server manager clients.
func serverManagerSkillMarketplace(skills []skillspkg.CatalogEntry) serverManagerMarketplace {
	return serverManagerMarketplace{
		ID:             "skills",
		Label:          "Skill Marketplace",
		Description:    "Discover, install, create, copy, edit, and delete Agent Skills available to TasteCode.",
		InstalledCount: len(skills),
		AvailableCount: len(skills),
		Routes: map[string]string{
			"list":    "/api/skills",
			"create":  "/api/skills",
			"detail":  "/api/skills/{id}",
			"copy":    "/api/skills/{id}/copy",
			"catalog": "/api/skills/marketplace/catalog",
			"install": "/api/skills/marketplace/install",
			"doctor":  "/api/skills/doctor",
		},
		Actions: []string{"list", "catalog", "install", "create", "edit", "copy", "delete", "doctor"},
	}
}

// serverManagerMCPMarketplace builds the MCP marketplace card for server manager clients.
func serverManagerMCPMarketplace(response mcpproviderpkg.Response) serverManagerMarketplace {
	enabled := 0
	for _, provider := range response.Providers {
		if provider.Active {
			enabled++
		}
	}
	return serverManagerMarketplace{
		ID:             "mcp",
		Label:          "MCP Marketplace",
		Description:    "Browse MCP templates, install custom or marketplace providers, manage secrets, approval policy, OAuth, and runtime state.",
		InstalledCount: len(response.Providers),
		EnabledCount:   enabled,
		AvailableCount: len(response.Providers),
		Routes: map[string]string{
			"list":            "/api/mcp/providers",
			"detail":          "/api/mcp/providers/{id}",
			"catalog":         "/api/mcp/providers/catalog",
			"installTemplate": "/api/mcp/providers/install-template",
			"installCustom":   "/api/mcp/providers/install-custom",
			"installDeepLink": "/api/mcp/providers/install-deeplink",
			"enable":          "/api/mcp/providers/{id}/enabled",
			"approvalPolicy":  "/api/mcp/providers/{id}/approval-policy",
			"secret":          "/api/mcp/providers/{id}/secrets/{key}",
			"oauth":           "/api/mcp/providers/{id}/oauth/begin",
			"retry":           "/api/mcp/providers/{id}/retry",
			"doctor":          "/api/mcp/doctor",
		},
		Actions: []string{"list", "catalog", "installTemplate", "installCustom", "installDeepLink", "enable", "approvalPolicy", "secret", "oauth", "retry", "doctor"},
	}
}

// serverManagerPluginMarketplace builds the plugin marketplace card for server manager clients.
func serverManagerPluginMarketplace(response pluginsResponse) serverManagerMarketplace {
	enabled := 0
	for _, plugin := range response.Plugins {
		if plugin.Enabled {
			enabled++
		}
	}
	return serverManagerMarketplace{
		ID:             "plugins",
		Label:          "Plugins Marketplace",
		Description:    "Manage built-in, bundled, external, and generated plugin bundles, including plugin-backed MCP servers.",
		InstalledCount: len(response.Plugins),
		EnabledCount:   enabled,
		AvailableCount: len(response.Plugins),
		Routes: map[string]string{
			"list":      "/api/plugins",
			"enable":    "/api/plugins/{id}/enabled",
			"mcpStatus": "/api/plugins/{id}/mcp",
			"mcpSecret": "/api/plugins/{id}/mcp/{server}/secrets/{key}",
			"mcpOAuth":  "/api/plugins/{id}/mcp/{server}/oauth/begin",
			"mcpGuide":  "/api/plugins/mcp-guide",
		},
		Actions: []string{"list", "enable", "mcpStatus", "mcpSecret", "mcpOAuth", "mcpGuide"},
	}
}
