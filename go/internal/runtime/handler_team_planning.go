// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Team roadmap planning, provider inheritance, and model-routing helpers.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/modelrouting"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

type planningRoadmapPhase struct {
	Number string
	Title  string
	Body   string
}

// resolvePlanningDir implements the resolve planning dir operation.
func resolvePlanningDir(cwd, planningDir string) (string, string, error) {
	workspaceDir := strings.TrimSpace(cwd)
	if workspaceDir == "" {
		var err error
		workspaceDir, err = os.Getwd()
		if err != nil {
			return "", "", fmt.Errorf("team_create planning failed: get cwd: %w", err)
		}
	}
	if !filepath.IsAbs(workspaceDir) {
		abs, err := filepath.Abs(workspaceDir)
		if err == nil {
			workspaceDir = abs
		}
	}
	resolved := strings.TrimSpace(planningDir)
	if resolved == "" {
		resolved = filepath.Join(workspaceDir, ".planning")
	} else if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(workspaceDir, resolved)
	}
	st, err := os.Stat(resolved)
	if err != nil || !st.IsDir() {
		return "", workspaceDir, fmt.Errorf("team_create planning requires readable planning_dir (default .planning): %s", resolved)
	}
	return resolved, workspaceDir, nil
}

// parsePlanningRoadmapPhases implements the parse planning roadmap phases operation.
func parsePlanningRoadmapPhases(roadmap, phaseFilter string) []planningRoadmapPhase {
	lines := strings.Split(roadmap, "\n")
	var phases []planningRoadmapPhase
	var current *planningRoadmapPhase
	flush := func() {
		if current == nil {
			return
		}
		current.Body = strings.TrimSpace(current.Body)
		if phaseFilter == "" || strings.EqualFold(current.Number, phaseFilter) || strings.Contains(strings.ToLower(current.Title), strings.ToLower(phaseFilter)) {
			phases = append(phases, *current)
		}
		current = nil
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## Phase ") {
			flush()
			title := strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			number := ""
			rest := strings.TrimSpace(strings.TrimPrefix(title, "Phase "))
			for _, r := range rest {
				if r < '0' || r > '9' {
					break
				}
				number += string(r)
			}
			current = &planningRoadmapPhase{Number: number, Title: title}
			continue
		}
		if current != nil {
			if strings.HasPrefix(trimmed, "## ") {
				flush()
				continue
			}
			current.Body += line + "\n"
		}
	}
	flush()
	return phases
}

// planningPhasePrompt implements the planning phase prompt operation.
func planningPhasePrompt(planningDir, workspaceDir, roadmapPath string, phase planningRoadmapPhase) string {
	body := strings.TrimSpace(phase.Body)
	if body == "" {
		body = "Follow the phase objective from the roadmap and update implementation, tests, and docs as needed."
	}
	return fmt.Sprintf(`Execute this task from the workspace planning artifacts.

Workspace root: %s
Planning directory: %s
Roadmap: %s
Task: %s

Roadmap task details:
%s

Instructions:
- Read the relevant files in .planning before editing.
- Use absolute paths under the workspace root for file and directory operations.
- Implement the task end to end where possible.
- Run targeted verification when practical.
- Report changed files, commands run, and any blockers.`, workspaceDir, planningDir, roadmapPath, phase.Title, body)
}

// buildFallbackPlanningLaunch implements the build fallback planning launch operation.
func buildFallbackPlanningLaunch(planningDir, workspaceDir string, roadmapErr error) ([]teamAgentLaunch, []string, error) {
	entries, err := os.ReadDir(planningDir)
	if err != nil {
		return nil, nil, fmt.Errorf("team_create planning failed: read planning_dir: %w", err)
	}
	var docs []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			continue
		}
		docs = append(docs, filepath.Join(planningDir, entry.Name()))
	}
	if len(docs) == 0 {
		return nil, nil, fmt.Errorf("team_create planning found no ROADMAP.md or markdown tasks in %s", planningDir)
	}
	warnings := []string{}
	if roadmapErr != nil {
		warnings = append(warnings, fmt.Sprintf("ROADMAP.md unavailable; created a general .planning task: %v", roadmapErr))
	}
	prompt := fmt.Sprintf(`Execute the work described by the planning artifacts.

Workspace root: %s
Planning directory: %s
Planning documents:
- %s

Instructions:
- Read the listed .planning documents before editing.
- Identify the next concrete implementation task and complete it end to end where possible.
- Use absolute paths under the workspace root for file and directory operations.
- Run targeted verification when practical.
- Report changed files, commands run, and any blockers.`, workspaceDir, planningDir, strings.Join(docs, "\n- "))
	return []teamAgentLaunch{{
		Prompt:         prompt,
		Description:    "Execute .planning task",
		Name:           "planning task",
		Responsibility: "implement",
		WorkspaceDir:   workspaceDir,
		Isolate:        boolPtr(true),
	}}, warnings, nil
}

// compactTeamName implements the compact team name operation.
func compactTeamName(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	words := strings.Fields(value)
	if len(words) > 6 {
		words = words[:6]
	}
	name := strings.Join(words, " ")
	if len(name) > 48 {
		name = strings.TrimSpace(name[:48])
	}
	if name == "" {
		return ""
	}
	return name
}

// teamLaunchResponsibility implements the team launch responsibility operation.
func teamLaunchResponsibility(launch teamAgentLaunch) string {
	if responsibility := modelrouting.NormalizeResponsibility(launch.Responsibility); responsibility != "" {
		return string(responsibility)
	}
	return string(modelrouting.ClassifyResponsibility(modelrouting.ResponsibilityInput{
		SubagentType: launch.SubagentType,
		LaneName:     launch.Name,
		Description:  launch.Description,
		Prompt:       launch.Prompt,
		ToolUsing:    true,
	}))
}

// teamLaunchMergePolicy implements the team launch merge policy operation.
func teamLaunchMergePolicy(launch teamAgentLaunch) string {
	if policy := normalizeTeamMergePolicy(launch.MergePolicy); policy != "" {
		return policy
	}
	return "auto"
}

// normalizeTeamMergePolicy implements the normalize team merge policy operation.
func normalizeTeamMergePolicy(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	normalized = strings.ReplaceAll(normalized, "-", "_")
	normalized = strings.ReplaceAll(normalized, " ", "_")
	switch normalized {
	case "none", "no_merge", "readonly", "read_only", "summary_only":
		return "none"
	case "auto", "automatic":
		return "auto"
	case "required", "require", "must_merge", "merge":
		return "required"
	default:
		return ""
	}
}

// inheritTeamLaunchDefaultProvider implements the inherit team launch default provider operation.
func inheritTeamLaunchDefaultProvider(launch teamAgentLaunch, defaults AgentDefaultRoute) (teamAgentLaunch, []string) {
	defaults = trimAgentDefaultRoute(defaults)
	defaultProvider := strings.TrimSpace(defaults.Provider)
	launchProvider := strings.TrimSpace(launch.Provider)
	if defaultProvider != "" {
		// The active chat/Agent Brain route is the safest default for child lanes.
		// Tool calls often contain a generic provider such as "openai" because many
		// OpenAI-compatible providers use that API shape. If the parent selected a
		// concrete provider (for example DeepSeek), keep children on that route
		// unless they have supplied a non-generic provider themselves.
		if launchProvider == "" || shouldPreferAgentDefaultProvider(launchProvider, defaultProvider) {
			launch.Provider = defaultProvider
			launchProvider = defaultProvider
		}
		if providerMatchesDefaultRoute(launchProvider, defaultProvider) {
			inheritTeamLaunchDefaultModelEndpoint(&launch, defaults)
			inheritTeamLaunchDefaultAuth(&launch, defaults)
			return launch, nil
		}
		return launch, nil
	}
	if launchProvider != "" {
		return launch, nil
	}
	workspaceDir := strings.TrimSpace(launch.WorkspaceDir)
	if workspaceDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return launch, []string{fmt.Sprintf("task %s provider inheritance skipped: get cwd: %v", launch.TaskID, err)}
		}
		workspaceDir = cwd
	}
	cfg, err := config.LoadFromDir(workspaceDir)
	if err != nil {
		return launch, []string{fmt.Sprintf("task %s provider inheritance skipped: load config: %v", launch.TaskID, err)}
	}
	if cfg.FeatureConfig.AgentModelRouting.Enabled {
		return launch, nil
	}
	provider := teamExplicitDefaultProvider(cfg)
	if provider == "" {
		return launch, nil
	}
	launch.Provider = provider
	if cfg.FeatureConfig.Model != nil {
		if model := strings.TrimSpace(*cfg.FeatureConfig.Model); model != "" {
			launch.Model = model
		}
	}
	if cfg.FeatureConfig.BaseURL != nil {
		if baseURL := strings.TrimSpace(*cfg.FeatureConfig.BaseURL); baseURL != "" {
			launch.BaseURL = baseURL
		}
	}
	launch.OpenAIAPI = strings.TrimSpace(cfg.FeatureConfig.OpenAIAPI)
	launch.Auth = strings.TrimSpace(cfg.FeatureConfig.Auth)
	launch.OAuthProvider = strings.TrimSpace(cfg.FeatureConfig.OAuthProvider)
	launch.OAuthTokenEnv = strings.TrimSpace(cfg.FeatureConfig.OAuthTokenEnv)
	launch.OAuthTokenPath = strings.TrimSpace(cfg.FeatureConfig.OAuthTokenPath)
	return launch, nil
}

// shouldPreferAgentDefaultProvider returns true when a child lane supplied a
// generic OpenAI-compatible provider but the parent turn has a concrete route.
func shouldPreferAgentDefaultProvider(launchProvider, defaultProvider string) bool {
	launchProvider = strings.ToLower(strings.TrimSpace(launchProvider))
	defaultProvider = strings.ToLower(strings.TrimSpace(defaultProvider))
	if launchProvider == "" || defaultProvider == "" || launchProvider == defaultProvider {
		return false
	}
	return launchProvider == "openai"
}

func providerMatchesDefaultRoute(launchProvider, defaultProvider string) bool {
	launchProvider = strings.TrimSpace(launchProvider)
	defaultProvider = strings.TrimSpace(defaultProvider)
	return launchProvider == "" || strings.EqualFold(launchProvider, defaultProvider)
}

func inheritTeamLaunchDefaultModelEndpoint(launch *teamAgentLaunch, defaults AgentDefaultRoute) {
	if launch == nil {
		return
	}
	if model := strings.TrimSpace(defaults.Model); model != "" && strings.TrimSpace(launch.Model) == "" {
		launch.Model = model
	}
	if baseURL := strings.TrimSpace(defaults.BaseURL); baseURL != "" && strings.TrimSpace(launch.BaseURL) == "" {
		launch.BaseURL = baseURL
	}
}

// inheritTeamLaunchDefaultAuth copies auth metadata from the active chat route
// into inherited lanes. This is necessary for OpenAI-compatible aliases such as
// DeepSeek: provider/model/base_url alone can accidentally select Codex OAuth in
// a child process, while the parent route knows the API mode and key env.
func inheritTeamLaunchDefaultAuth(launch *teamAgentLaunch, defaults AgentDefaultRoute) {
	if launch == nil {
		return
	}
	if openAIAPI := strings.TrimSpace(defaults.OpenAIAPI); openAIAPI != "" && strings.TrimSpace(launch.OpenAIAPI) == "" {
		launch.OpenAIAPI = openAIAPI
	}
	if auth := strings.TrimSpace(defaults.Auth); auth != "" && strings.TrimSpace(launch.Auth) == "" {
		launch.Auth = auth
	}
	if oauthProvider := strings.TrimSpace(defaults.OAuthProvider); oauthProvider != "" && strings.TrimSpace(launch.OAuthProvider) == "" {
		launch.OAuthProvider = oauthProvider
	}
	if oauthTokenEnv := strings.TrimSpace(defaults.OAuthTokenEnv); oauthTokenEnv != "" && strings.TrimSpace(launch.OAuthTokenEnv) == "" {
		launch.OAuthTokenEnv = oauthTokenEnv
	}
	if oauthTokenPath := strings.TrimSpace(defaults.OAuthTokenPath); oauthTokenPath != "" && strings.TrimSpace(launch.OAuthTokenPath) == "" {
		launch.OAuthTokenPath = oauthTokenPath
	}
}

// teamExplicitDefaultProvider implements the team explicit default provider operation.
func teamExplicitDefaultProvider(cfg *config.RuntimeConfig) string {
	if cfg == nil {
		return ""
	}
	for i := len(cfg.LoadedEntries) - 1; i >= 0; i-- {
		entry := cfg.LoadedEntries[i]
		data, err := os.ReadFile(entry.Path)
		if err != nil || strings.TrimSpace(string(data)) == "" {
			continue
		}
		var doc map[string]interface{}
		if err := json.Unmarshal(data, &doc); err != nil {
			continue
		}
		raw, ok := doc["defaultProvider"].(string)
		if !ok {
			continue
		}
		provider := strings.TrimSpace(raw)
		if provider == "" || teamSettingsDocumentIsGeneratedDefault(doc) {
			continue
		}
		return provider
	}
	return ""
}

// teamSettingsDocumentIsGeneratedDefault implements the team settings document is generated
// default operation.
func teamSettingsDocumentIsGeneratedDefault(doc map[string]interface{}) bool {
	var defaults map[string]interface{}
	if err := json.Unmarshal([]byte(config.DefaultSettingsJSON), &defaults); err != nil {
		return false
	}
	docData, err := json.Marshal(doc)
	if err != nil {
		return false
	}
	defaultData, err := json.Marshal(defaults)
	if err != nil {
		return false
	}
	return string(docData) == string(defaultData)
}

// resolveTeamAgentRoute implements the resolve team agent route operation.
func resolveTeamAgentRoute(launch teamAgentLaunch, inheritedLaunch ...teamAgentLaunch) (*modelrouting.RouteDecision, []string) {
	workspaceDir := strings.TrimSpace(launch.WorkspaceDir)
	if workspaceDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, []string{fmt.Sprintf("task %s route skipped: get cwd: %v", launch.TaskID, err)}
		}
		workspaceDir = cwd
	}
	cfg, err := config.LoadFromDir(workspaceDir)
	if err != nil {
		return nil, []string{fmt.Sprintf("task %s route skipped: load config: %v", launch.TaskID, err)}
	}
	if !cfg.FeatureConfig.AgentModelRouting.Enabled && len(inheritedLaunch) > 0 {
		launch = inheritedLaunch[0]
	}
	toolUsing := true
	if launch.ToolUsing != nil {
		toolUsing = *launch.ToolUsing
	}
	provider := strings.TrimSpace(launch.Provider)
	model := strings.TrimSpace(launch.Model)
	baseURL := strings.TrimSpace(launch.BaseURL)
	provider, model, baseURL = agentExplicitRouteOverride(cfg, provider, model, baseURL)
	decision, err := modelrouting.Resolve(cfg, modelrouting.RouteRequest{
		Responsibility: modelrouting.NormalizeResponsibility(launch.Responsibility),
		SubagentType:   launch.SubagentType,
		LaneName:       launch.Name,
		Description:    launch.Description,
		Prompt:         launch.Prompt,
		Complexity:     launch.Complexity,
		Privacy:        modelrouting.NormalizePrivacyHint(launch.Privacy),
		ToolUsing:      toolUsing,
		HasImageInput:  launch.HasImageInput,
		OutputKind:     launch.OutputKind,
		Required:       parseRouteCapabilities(launch.RequiredCapabilities),
		Preferred:      parseRouteCapabilities(launch.PreferredCapabilities),
		Explicit: modelrouting.ExplicitModelOverride{
			Provider: provider,
			Model:    model,
			BaseURL:  baseURL,
		},
	})
	if err != nil {
		return nil, []string{fmt.Sprintf("task %s route skipped: %v", launch.TaskID, err)}
	}
	warnings := make([]string, 0, len(decision.Warnings))
	for _, warning := range decision.Warnings {
		warnings = append(warnings, fmt.Sprintf("task %s route warning: %s", launch.TaskID, warning))
	}
	return &decision, warnings
}

// applyTeamRouteToAgentInput implements the apply team route to agent input operation.
func applyTeamRouteToAgentInput(input *tools.AgentInput, decision modelrouting.RouteDecision) {
	if input == nil {
		return
	}
	if model := strings.TrimSpace(decision.Model); model != "" {
		input.Model = &model
	}
	if provider := strings.TrimSpace(decision.Provider); provider != "" {
		input.Provider = &provider
	}
	if baseURL := strings.TrimSpace(decision.BaseURL); baseURL != "" {
		input.BaseURL = &baseURL
	}
	if responsibility := strings.TrimSpace(string(decision.Responsibility)); responsibility != "" {
		input.Responsibility = &responsibility
	}
	if privacy := strings.TrimSpace(string(decision.Privacy)); privacy != "" {
		input.Privacy = &privacy
	}
	if modelEntryID := strings.TrimSpace(decision.ModelEntryID); modelEntryID != "" {
		input.ModelEntryID = &modelEntryID
	}
	if openAIAPI := strings.TrimSpace(decision.OpenAIAPI); openAIAPI != "" {
		input.OpenAIAPI = &openAIAPI
	}
	if auth := strings.TrimSpace(decision.Auth); auth != "" {
		input.Auth = &auth
	}
	if oauthProvider := strings.TrimSpace(decision.OAuthProvider); oauthProvider != "" {
		input.OAuthProvider = &oauthProvider
	}
	if oauthTokenEnv := strings.TrimSpace(decision.OAuthTokenEnv); oauthTokenEnv != "" {
		input.OAuthTokenEnv = &oauthTokenEnv
	}
	if oauthTokenPath := strings.TrimSpace(decision.OAuthTokenPath); oauthTokenPath != "" {
		input.OAuthTokenPath = &oauthTokenPath
	}
	if selectedBy := strings.TrimSpace(decision.SelectedBy); selectedBy != "" {
		input.SelectedBy = &selectedBy
	}
	if reason := strings.TrimSpace(decision.SelectionReason); reason != "" {
		input.SelectionReason = &reason
	}
	input.RequiredCapabilities = capabilityStrings(decision.RequiredCapabilities)
	input.PreferredCapabilities = capabilityStrings(decision.PreferredCapabilities)
	input.Capabilities = capabilityStrings(decision.Capabilities)
	input.FallbackChain = append([]string(nil), decision.FallbackChain...)
}

// parseRawStringList implements the parse raw string list operation.
func parseRawStringList(value interface{}) []string {
	seen := map[string]bool{}
	var values []string
	add := func(raw string) {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" || seen[part] {
				continue
			}
			seen[part] = true
			values = append(values, part)
		}
	}
	switch typed := value.(type) {
	case []interface{}:
		for _, item := range typed {
			if s, ok := item.(string); ok {
				add(s)
			}
		}
	case []string:
		for _, item := range typed {
			add(item)
		}
	case string:
		add(typed)
	}
	return values
}

// optionalBool implements the optional bool operation.
func optionalBool(value interface{}) *bool {
	if typed, ok := value.(bool); ok {
		return &typed
	}
	return nil
}

// boolValue implements the bool value operation.
func boolValue(value interface{}) bool {
	if typed, ok := value.(bool); ok {
		return typed
	}
	return false
}

// firstOptionalBool implements the first optional bool operation.
func firstOptionalBool(values ...interface{}) *bool {
	for _, value := range values {
		if typed, ok := value.(bool); ok {
			return &typed
		}
	}
	return nil
}

// firstOptionalInt implements the first optional int operation.
func firstOptionalInt(values ...interface{}) *int {
	for _, value := range values {
		switch typed := value.(type) {
		case int:
			result := typed
			return &result
		case int64:
			result := int(typed)
			return &result
		case float64:
			result := int(typed)
			if float64(result) == typed {
				return &result
			}
		case string:
			trimmed := strings.TrimSpace(typed)
			if trimmed == "" {
				continue
			}
			if parsed, err := strconv.Atoi(trimmed); err == nil {
				result := parsed
				return &result
			}
		}
	}
	return nil
}

// sortInts implements the sort ints operation.
func sortInts(values []int) {
	for i := 1; i < len(values); i++ {
		current := values[i]
		j := i - 1
		for j >= 0 && values[j] > current {
			values[j+1] = values[j]
			j--
		}
		values[j+1] = current
	}
}

// parseRouteCapabilities implements the parse route capabilities operation.
func parseRouteCapabilities(values []string) []api.ModelCapability {
	caps := make([]api.ModelCapability, 0, len(values))
	for _, value := range values {
		if cap, ok := api.ParseModelCapability(value); ok {
			caps = append(caps, cap)
		}
	}
	return caps
}

// capabilityStrings implements the capability strings operation.
func capabilityStrings(values []api.ModelCapability) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			out = append(out, string(value))
		}
	}
	return out
}
