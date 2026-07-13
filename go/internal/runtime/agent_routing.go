// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"fmt"
	"os"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/modelrouting"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// routeAgentInputForWorkspace implements the route agent input for workspace operation.
func routeAgentInputForWorkspace(input *tools.AgentInput, workspaceDir string) []string {
	if input == nil {
		return nil
	}
	workspaceDir = strings.TrimSpace(firstNonEmpty(ptrValue(input.WorkspaceDir), workspaceDir))
	if workspaceDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return []string{fmt.Sprintf("agent route skipped: get cwd: %v", err)}
		}
		workspaceDir = cwd
	}
	cfg, err := config.LoadFromDir(workspaceDir)
	if err != nil {
		return []string{fmt.Sprintf("agent route skipped: load config: %v", err)}
	}
	provider := strings.TrimSpace(ptrValue(input.Provider))
	model := strings.TrimSpace(ptrValue(input.Model))
	baseURL := strings.TrimSpace(firstNonEmpty(ptrValue(input.BaseURL), ptrValue(input.BaseURLCamel)))
	provider, model, baseURL = agentExplicitRouteOverride(cfg, provider, model, baseURL)
	decision, err := modelrouting.Resolve(cfg, modelrouting.RouteRequest{
		Responsibility: modelrouting.NormalizeResponsibility(ptrValue(input.Responsibility)),
		SubagentType:   ptrValue(input.SubagentType),
		LaneName:       ptrValue(input.Name),
		Description:    input.Description,
		Prompt:         input.Prompt,
		Privacy:        modelrouting.NormalizePrivacyHint(ptrValue(input.Privacy)),
		ToolUsing:      true,
		Required:       parseRouteCapabilities(input.RequiredCapabilities),
		Preferred:      parseRouteCapabilities(input.PreferredCapabilities),
		Explicit: modelrouting.ExplicitModelOverride{
			Provider: provider,
			Model:    model,
			BaseURL:  baseURL,
		},
	})
	if err != nil {
		return []string{fmt.Sprintf("agent route skipped: %v", err)}
	}
	applyTeamRouteToAgentInput(input, decision)
	warnings := make([]string, 0, len(decision.Warnings))
	for _, warning := range decision.Warnings {
		warnings = append(warnings, "agent route warning: "+warning)
	}
	return warnings
}

// ptrValue implements the ptr value operation.
func ptrValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func agentExplicitRouteOverride(cfg *config.RuntimeConfig, provider, model, baseURL string) (string, string, string) {
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	baseURL = strings.TrimSpace(baseURL)

	defaultProvider := strings.TrimSpace(runtimeConfigString(cfg, "provider"))
	if defaultProvider == "" {
		defaultProvider = strings.TrimSpace(runtimeConfigString(cfg, "defaultProvider"))
	}
	defaultModel := strings.TrimSpace(runtimeConfigString(cfg, "model"))
	defaultBaseURL := strings.TrimSpace(runtimeConfigString(cfg, "baseURL"))

	providerMatchesDefault := provider != "" && strings.EqualFold(provider, defaultProvider)
	modelMatchesDefault := model != "" && model == defaultModel
	baseURLMatchesDefault := baseURL != "" && baseURL == defaultBaseURL

	// The direct Agent tool may be invoked by a main-agent transport that has
	// already populated provider/model/baseURL with the workspace's main-agent
	// defaults. Those values are ambient context, not an explicit sub-agent model
	// choice, and must not block agentModelRouting from selecting the configured
	// responsibility route. Preserve any real override that differs from the
	// workspace default.
	if providerMatchesDefault {
		provider = ""
	}
	if modelMatchesDefault {
		model = ""
	}
	if baseURLMatchesDefault {
		baseURL = ""
	}
	return provider, model, baseURL
}

func runtimeConfigString(cfg *config.RuntimeConfig, key string) string {
	if cfg == nil {
		return ""
	}
	value, _ := cfg.Get(key).(string)
	return value
}
