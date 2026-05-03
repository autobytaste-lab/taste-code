package runtime

import (
	"fmt"
	"os"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/runtime/modelrouting"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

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
	explicit := strings.TrimSpace(ptrValue(input.Model)) != "" ||
		strings.TrimSpace(ptrValue(input.Provider)) != "" ||
		strings.TrimSpace(firstNonEmpty(ptrValue(input.BaseURL), ptrValue(input.BaseURLCamel))) != ""
	if !cfg.FeatureConfig.AgentModelRouting.Enabled && !explicit {
		return nil
	}
	baseURL := firstNonEmpty(ptrValue(input.BaseURL), ptrValue(input.BaseURLCamel))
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
			Provider: ptrValue(input.Provider),
			Model:    ptrValue(input.Model),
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

func ptrValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}
