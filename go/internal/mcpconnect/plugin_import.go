// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpconnect

import (
	"fmt"
	"sort"
	"strings"
)

type PluginMCPImport struct {
	PluginID     string
	PluginName   string
	DeclaredName string
	ModuleRoot   string
	SourceURL    string
	ServerConfig map[string]any
	AuthStatus   string
	Active       bool
}

func ImportPluginMCPServers(registry *Registry, imports []PluginMCPImport) ([]ClientEntry, error) {
	if registry == nil {
		return nil, fmt.Errorf("mcp connect registry is required")
	}
	imports = append([]PluginMCPImport(nil), imports...)
	sort.Slice(imports, func(i, j int) bool {
		if imports[i].PluginID == imports[j].PluginID {
			return imports[i].DeclaredName < imports[j].DeclaredName
		}
		return imports[i].PluginID < imports[j].PluginID
	})
	var entries []ClientEntry
	for _, in := range imports {
		entry, err := pluginMCPEntryFromImport(registry, in)
		if err != nil {
			return nil, err
		}
		stored, err := registry.Upsert(entry)
		if err != nil {
			return nil, err
		}
		entries = append(entries, stored)
	}
	return entries, nil
}

func pluginMCPEntryFromImport(registry *Registry, in PluginMCPImport) (ClientEntry, error) {
	pluginID := strings.TrimSpace(in.PluginID)
	declaredName := strings.TrimSpace(in.DeclaredName)
	if pluginID == "" {
		return ClientEntry{}, fmt.Errorf("plugin mcp import plugin id is required")
	}
	if declaredName == "" {
		return ClientEntry{}, fmt.Errorf("plugin mcp import declared name is required for plugin %q", pluginID)
	}
	id := pluginMCPEntryID(pluginID, declaredName)
	status := StatusNotConnected
	var lastError, lastTestResult, lastTestTimestamp string
	var tools, resources int
	if existing, ok, err := registry.Get(id); err != nil {
		return ClientEntry{}, err
	} else if ok {
		status = existing.Status
		lastError = existing.LastError
		lastTestResult = existing.LastTestResult
		lastTestTimestamp = existing.LastTestTimestamp
		tools = existing.DiscoveredToolCount
		resources = existing.DiscoveredResourceCount
	}
	pluginName := strings.TrimSpace(in.PluginName)
	return ClientEntry{
		ID:                      id,
		DisplayName:             pluginMCPDisplayName(pluginName, declaredName),
		SourceURL:               strings.TrimSpace(in.SourceURL),
		ServerKey:               id,
		TransportSummary:        pluginMCPTransportSummary(in.ServerConfig),
		ServerConfig:            copyServerConfigMap(in.ServerConfig),
		AuthStatus:              strings.TrimSpace(in.AuthStatus),
		Status:                  status,
		LastError:               lastError,
		LastTestResult:          lastTestResult,
		LastTestTimestamp:       lastTestTimestamp,
		DiscoveredToolCount:     tools,
		DiscoveredResourceCount: resources,
		Origin:                  OriginTasteCodeMCPModule,
		PluginID:                pluginID,
		PluginName:              pluginName,
		DeclaredName:            declaredName,
		ModuleRoot:              strings.TrimSpace(in.ModuleRoot),
		Active:                  in.Active,
	}, nil
}

func pluginMCPEntryID(pluginID, declaredName string) string {
	return "tastecode-plugin-" + sanitizePluginMCPIDPart(pluginMCPEntryIDPluginName(pluginID)) + "-" + sanitizePluginMCPIDPart(declaredName)
}

func pluginMCPEntryIDPluginName(pluginID string) string {
	pluginID = strings.TrimSpace(pluginID)
	if strings.HasSuffix(pluginID, "@bundled") {
		return strings.TrimSuffix(pluginID, "@bundled")
	}
	return pluginID
}

func sanitizePluginMCPIDPart(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func pluginMCPDisplayName(pluginName, declaredName string) string {
	pluginName = strings.TrimSpace(pluginName)
	declaredName = strings.TrimSpace(declaredName)
	if pluginName == "" {
		return declaredName
	}
	if declaredName == "" || strings.EqualFold(pluginName, declaredName) {
		return pluginName
	}
	return pluginName + ": " + declaredName
}

func copyServerConfigMap(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func pluginMCPTransportSummary(cfg map[string]any) string {
	if len(cfg) == 0 {
		return ""
	}
	transport := stringValue(cfg["type"])
	if transport == "" {
		transport = stringValue(cfg["transport"])
	}
	if transport == "" {
		if stringValue(cfg["url"]) != "" {
			transport = "http"
		} else if stringValue(cfg["command"]) != "" {
			transport = "stdio"
		}
	}
	url := stringValue(cfg["url"])
	if transport != "" && url != "" {
		return transport + " " + url
	}
	return transport
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	if s, ok := value.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}
