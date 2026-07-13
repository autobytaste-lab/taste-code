// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// mvpToolSpecs returns all built-in MVP tool definitions (bash, read/write/edit file, glob/grep search, web_fetch/search, agent, skill, etc.) as SearchableToolSpec entries for registration in the GlobalToolRegistry.
package runtime

import "sync"

var mvpToolSpecCache struct {
	once   sync.Once
	byName map[string]ToolSpec
}

// mvpToolSpecs returns all built-in MVP tool specifications.
func mvpToolSpecs() []ToolSpec {
	catalogs := [][]ToolSpec{
		mvpPlatformPrimaryToolSpecs(),
		mvpCoreIOSearchToolSpecs(),
		mvpAutomationRoutingToolSpecs(),
		mvpKnowledgeGraphToolSpecs(),
		mvpInteractionPrimaryToolSpecs(),
		mvpPlatformSecondaryToolSpecs(),
		mvpInteractionQuestionToolSpecs(),
		mvpTaskWorkerToolSpecs(),
		mvpTeamIntegrationToolSpecs(),
	}
	total := 0
	for _, catalog := range catalogs {
		total += len(catalog)
	}
	specs := make([]ToolSpec, 0, total)
	for _, catalog := range catalogs {
		specs = append(specs, catalog...)
	}
	return specs
}

// mvpToolSpecsByName returns a map of tool name to spec for fast lookup.
func mvpToolSpecsByName() map[string]ToolSpec {
	ensureMVPToolSpecCache()
	m := make(map[string]ToolSpec, len(mvpToolSpecCache.byName))
	for name, spec := range mvpToolSpecCache.byName {
		m[name] = spec
	}
	return m
}

// isMVPToolName implements the is mvp tool name operation.
func isMVPToolName(name string) bool {
	ensureMVPToolSpecCache()
	_, ok := mvpToolSpecCache.byName[name]
	return ok
}

// ensureMVPToolSpecCache implements the ensure mvp tool spec cache operation.
func ensureMVPToolSpecCache() {
	mvpToolSpecCache.once.Do(func() {
		specs := mvpToolSpecs()
		byName := make(map[string]ToolSpec, len(specs))
		for _, spec := range specs {
			byName[spec.Name] = spec
		}
		mvpToolSpecCache.byName = byName
	})
}
