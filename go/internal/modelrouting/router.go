// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package modelrouting

import (
	"fmt"
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// Resolve resolves resolve.
func Resolve(cfg *config.RuntimeConfig, req RouteRequest) (RouteDecision, error) {
	reg, diagnostics := LoadRegistry(cfg)
	decision, err := ResolveWithRegistry(reg, reg.Policy, req)
	if err != nil {
		return decision, err
	}
	for _, diagnostic := range diagnostics {
		switch diagnostic.Kind {
		case "warning":
			decision.Warnings = append(decision.Warnings, diagnostic.Message)
		case "error":
			decision.Warnings = append(decision.Warnings, fmt.Sprintf("routing config error at %s: %s", diagnostic.Field, diagnostic.Message))
		}
	}
	return decision, nil
}

// ResolveWithRegistry resolves with registry.
func ResolveWithRegistry(reg Registry, policy RoutingPolicy, req RouteRequest) (RouteDecision, error) {
	responsibility := req.Responsibility
	if responsibility == "" {
		responsibility = ClassifyResponsibility(ResponsibilityInput{
			SubagentType: req.SubagentType,
			LaneName:     req.LaneName,
			Description:  req.Description,
			Prompt:       req.Prompt,
			ToolUsing:    req.ToolUsing,
		})
	}
	if responsibility == "" {
		responsibility = ResponsibilityImplement
	}
	req.Responsibility = responsibility
	privacy := InferPrivacy(req)
	req.Privacy = privacy
	capabilityPlan := InferCapabilities(req)
	if strings.TrimSpace(req.Explicit.Model) != "" || strings.TrimSpace(req.Explicit.Provider) != "" || strings.TrimSpace(req.Explicit.BaseURL) != "" {
		return explicitDecision(reg, req, capabilityPlan)
	}
	if !policy.Enabled {
		return defaultDecision(reg, responsibility, capabilityPlan, privacy, "routing disabled; using default model")
	}
	candidates := candidateModels(reg, responsibility, capabilityPlan, privacy)
	if len(candidates) == 0 {
		if privacy == PrivacyLocalOnly {
			return RouteDecision{}, fmt.Errorf("no local model candidates satisfy required capabilities for privacy=local_only")
		}
		return defaultDecision(reg, responsibility, capabilityPlan, privacy, "no matching routed model; using default model")
	}
	scored := scoreCandidates(reg, policy, responsibility, capabilityPlan, req, candidates)
	if len(scored) == 0 {
		return defaultDecision(reg, responsibility, capabilityPlan, privacy, "no enabled routed model; using default model")
	}
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			return tieBreak(reg, policy, responsibility, scored[i].entry, scored[j].entry)
		}
		return scored[i].score > scored[j].score
	})
	best := scored[0].entry
	decision := decisionForEntry(reg, best, responsibility, capabilityPlan)
	decision.SelectedBy = "model_router"
	decision.Privacy = privacy
	decision.FallbackChain = fallbackChain(reg, scored, best.ID, policy, responsibility, capabilityPlan, privacy)
	decision.SelectionReason = describeRoute(decision)
	return decision, nil
}

// explicitDecision implements the explicit decision operation.
func explicitDecision(reg Registry, req RouteRequest, plan CapabilityPlan) (RouteDecision, error) {
	providerValue := strings.TrimSpace(req.Explicit.Provider)
	model := strings.TrimSpace(req.Explicit.Model)
	baseURL := strings.TrimSpace(req.Explicit.BaseURL)
	if providerValue == "" && baseURL == "" {
		if decision, ok := defaultDecisionForConflictingExplicitModel(reg, req, plan, model); ok {
			return decision, nil
		}
	}
	providerID := ""
	providerDisplay := providerValue
	var providerAuth ProviderEndpoint
	if providerValue != "" {
		if provider, ok := reg.Providers[providerValue]; ok {
			providerID = provider.ID
			providerDisplay = ProviderConfigName(provider)
			providerAuth = provider
			if baseURL == "" {
				baseURL = provider.BaseURL
			}
		}
	}
	if reg.DefaultID != "" {
		if def, ok := reg.Models[reg.DefaultID]; ok {
			if model == "" {
				model = strings.TrimSpace(def.Model)
			}
			if providerDisplay == "" {
				if provider, ok := reg.Providers[def.ProviderID]; ok {
					providerID = provider.ID
					providerDisplay = ProviderConfigName(provider)
					providerAuth = provider
					if baseURL == "" {
						baseURL = provider.BaseURL
					}
				}
			}
		}
	}
	caps := sortedModelCapabilities(api.CapabilitiesForModel(model).Capabilities)
	decision := RouteDecision{
		ModelEntryID:          "explicit",
		ProviderID:            providerID,
		Provider:              providerDisplay,
		Model:                 model,
		BaseURL:               baseURL,
		OpenAIAPI:             providerAuth.OpenAIAPI,
		Auth:                  providerAuth.Auth,
		OAuthProvider:         providerAuth.OAuthProvider,
		OAuthTokenEnv:         providerAuth.OAuthTokenEnv,
		OAuthTokenPath:        providerAuth.OAuthTokenPath,
		Responsibility:        req.Responsibility,
		RequiredCapabilities:  plan.Required,
		PreferredCapabilities: plan.Preferred,
		Capabilities:          caps,
		Privacy:               req.Privacy,
		SelectedBy:            "explicit",
		SelectionReason:       "Using explicit provider/model override.",
	}
	return decision, nil
}

// defaultDecisionForConflictingExplicitModel implements the default decision for conflicting
// explicit model operation.
func defaultDecisionForConflictingExplicitModel(reg Registry, req RouteRequest, plan CapabilityPlan, model string) (RouteDecision, bool) {
	model = strings.TrimSpace(model)
	if model == "" || reg.DefaultID == "" {
		return RouteDecision{}, false
	}
	entry, ok := reg.Models[reg.DefaultID]
	if !ok {
		return RouteDecision{}, false
	}
	provider, ok := reg.Providers[entry.ProviderID]
	if !ok || !provider.Enabled {
		return RouteDecision{}, false
	}
	meta := api.MetadataForModel(model)
	if meta == nil || providerKindMatchesConfig(meta.Provider, provider.Provider) {
		return RouteDecision{}, false
	}
	decision := decisionForEntry(reg, entry, req.Responsibility, plan)
	decision.SelectedBy = "default"
	decision.Privacy = req.Privacy
	decision.SelectionReason = fmt.Sprintf("Explicit model %q targets %s but no provider was supplied; using configured default %s for provider %s.", model, providerKindLabel(meta.Provider), entry.Model, provider.ID)
	decision.Warnings = append(decision.Warnings, fmt.Sprintf("explicit model %q is incompatible with active provider %s; replaced with %s", model, provider.ID, entry.Model))
	return decision, true
}

// providerKindMatchesConfig implements the provider kind matches config operation.
func providerKindMatchesConfig(kind api.ProviderKind, provider config.Provider) bool {
	switch kind {
	case api.ProviderAnthropic:
		return provider == config.ProviderAnthropic
	case api.ProviderOpenAI:
		return provider == config.ProviderOpenAI || provider == config.ProviderDashScope
	case api.ProviderXAI:
		return provider == config.ProviderXAI
	default:
		return false
	}
}

// providerKindLabel implements the provider kind label operation.
func providerKindLabel(kind api.ProviderKind) string {
	switch kind {
	case api.ProviderAnthropic:
		return "anthropic"
	case api.ProviderOpenAI:
		return "openai"
	case api.ProviderXAI:
		return "xai"
	default:
		return "unknown"
	}
}

// defaultDecision implements the default decision operation.
func defaultDecision(reg Registry, responsibility AgentResponsibility, plan CapabilityPlan, privacy PrivacyHint, reason string) (RouteDecision, error) {
	if reg.DefaultID == "" {
		reg.DefaultID = "default"
	}
	entry, ok := reg.Models[reg.DefaultID]
	if !ok {
		ids := sortedModelIDs(reg.Models)
		if len(ids) == 0 {
			return RouteDecision{}, fmt.Errorf("no model candidates configured")
		}
		entry = reg.Models[ids[0]]
	}
	decision := decisionForEntry(reg, entry, responsibility, plan)
	if privacy == PrivacyLocalOnly {
		provider := reg.Providers[entry.ProviderID]
		if !provider.Local {
			return RouteDecision{}, fmt.Errorf("default model is not local and privacy=local_only")
		}
	}
	decision.SelectedBy = "default"
	decision.Privacy = privacy
	decision.SelectionReason = reason
	if missing := missingCapabilities(entry.Capabilities, plan.Required); len(missing) > 0 {
		decision.Warnings = append(decision.Warnings, "default model is missing required capabilities: "+strings.Join(stringList(missing), ", "))
	}
	return decision, nil
}

// decisionForEntry implements the decision for entry operation.
func decisionForEntry(reg Registry, entry ModelEntry, responsibility AgentResponsibility, plan CapabilityPlan) RouteDecision {
	provider := reg.Providers[entry.ProviderID]
	return RouteDecision{
		ModelEntryID:           entry.ID,
		ProviderID:             provider.ID,
		Provider:               ProviderConfigName(provider),
		Model:                  entry.Model,
		BaseURL:                provider.BaseURL,
		OpenAIAPI:              provider.OpenAIAPI,
		Auth:                   provider.Auth,
		OAuthProvider:          provider.OAuthProvider,
		OAuthTokenEnv:          provider.OAuthTokenEnv,
		OAuthTokenPath:         provider.OAuthTokenPath,
		Responsibility:         responsibility,
		RequiredCapabilities:   plan.Required,
		PreferredCapabilities:  plan.Preferred,
		Capabilities:           entry.Capabilities,
		ContextWindow:          entry.ContextWindow,
		CompactContextWindow:   entry.CompactContextWindow,
		EffectiveContextWindow: entry.EffectiveContextWindow,
		MaxOutputTokens:        entry.MaxOutputTokens,
	}
}

// candidateModels implements the candidate models operation.
func candidateModels(reg Registry, responsibility AgentResponsibility, plan CapabilityPlan, privacy PrivacyHint) []ModelEntry {
	ids := sortedModelIDs(reg.Models)
	candidates := make([]ModelEntry, 0, len(ids))
	for _, id := range ids {
		entry := reg.Models[id]
		provider, ok := reg.Providers[entry.ProviderID]
		if !ok || !provider.Enabled || !entry.Enabled {
			continue
		}
		if privacy == PrivacyLocalOnly && !provider.Local {
			continue
		}
		if len(missingCapabilities(entry.Capabilities, plan.Required)) > 0 {
			continue
		}
		if generationOnlyForToolLane(entry.Capabilities, responsibility) {
			continue
		}
		candidates = append(candidates, entry)
	}
	return candidates
}

// missingCapabilities implements the missing capabilities operation.
func missingCapabilities(have []api.ModelCapability, required []api.ModelCapability) []api.ModelCapability {
	missing := []api.ModelCapability{}
	for _, cap := range required {
		if !hasCapability(have, cap) {
			missing = append(missing, cap)
		}
	}
	return sortedModelCapabilities(missing)
}

// generationOnlyForToolLane implements the generation only for tool lane operation.
func generationOnlyForToolLane(caps []api.ModelCapability, responsibility AgentResponsibility) bool {
	if !responsibilityUsesToolsByDefault(responsibility) {
		return false
	}
	hasTextGeneration := hasCapability(caps, api.CapabilityTextToImage) ||
		hasCapability(caps, api.CapabilityTextToVideo) ||
		hasCapability(caps, api.CapabilityTextToAudio)
	return hasTextGeneration && !hasCapability(caps, api.CapabilityToolCall)
}

type scoredCandidate struct {
	entry ModelEntry
	score int
}

// scoreCandidates implements the score candidates operation.
func scoreCandidates(reg Registry, policy RoutingPolicy, responsibility AgentResponsibility, plan CapabilityPlan, req RouteRequest, entries []ModelEntry) []scoredCandidate {
	weights := scoreWeightsForResponsibility(responsibility, req.Complexity)
	routingOrder := routingPreferenceOrder(policy, responsibility)
	scored := make([]scoredCandidate, 0, len(entries))
	for _, entry := range entries {
		provider := reg.Providers[entry.ProviderID]
		score := entry.Quality*weights.quality + entry.Speed*weights.speed - entry.Cost*weights.cost
		score += weights.context * contextScore(entry.ContextWindow)
		score += provider.Priority / 10
		if idx, ok := routingOrder[entry.ID]; ok {
			score += 120 - idx*10
		}
		if modelSupportsResponsibility(entry, responsibility) {
			score += 30
		}
		for _, preferred := range plan.Preferred {
			if hasCapability(entry.Capabilities, preferred) {
				score += 12
			}
		}
		if policy.LocalFirst && provider.Local {
			score += 25
		}
		switch req.Privacy {
		case PrivacyLocalOnly:
			if provider.Local {
				score += 500
			}
		case PrivacyCloudPreferred:
			if !provider.Local {
				score += 80
			}
		}
		switch strings.ToLower(strings.TrimSpace(policy.FallbackPolicy)) {
		case "local_then_cloud":
			if provider.Local {
				score += 500
			}
		case "cloud_then_local":
			if !provider.Local {
				score += 500
			}
		}
		scored = append(scored, scoredCandidate{entry: entry, score: score})
	}
	return scored
}

type scoreWeights struct {
	quality int
	speed   int
	cost    int
	context int
}

// scoreWeightsForResponsibility implements the score weights for responsibility operation.
func scoreWeightsForResponsibility(responsibility AgentResponsibility, complexity string) scoreWeights {
	weights := map[AgentResponsibility]scoreWeights{
		ResponsibilityResearch:         {4, 1, 1, 3},
		ResponsibilityBusinessAnalysis: {5, 1, 1, 2},
		ResponsibilityPlan:             {5, 1, 1, 3},
		ResponsibilityArchitecture:     {5, 1, 1, 3},
		ResponsibilityImplement:        {4, 2, 1, 2},
		ResponsibilityQA:               {4, 1, 1, 2},
		ResponsibilityReview:           {5, 1, 1, 3},
		ResponsibilityDebug:            {5, 1, 1, 3},
		ResponsibilitySummary:          {2, 4, 4, 2},
		ResponsibilityDocs:             {3, 3, 3, 1},
		ResponsibilityClassification:   {1, 5, 5, 1},
		ResponsibilityMultimodal:       {5, 1, 1, 1},
	}
	weight, ok := weights[responsibility]
	if !ok {
		weight = weights[ResponsibilityImplement]
	}
	switch strings.ToLower(strings.TrimSpace(complexity)) {
	case "very_high", "very-high":
		weight.quality += 2
		weight.context += 1
	case "high":
		weight.quality += 1
	case "low", "simple":
		weight.speed += 1
		weight.cost += 1
	case "tiny":
		weight.speed += 2
		weight.cost += 2
	}
	return weight
}

// contextScore implements the context score operation.
func contextScore(window uint32) int {
	switch {
	case window >= 250000:
		return 10
	case window >= 200000:
		return 8
	case window >= 128000:
		return 6
	case window >= 64000:
		return 4
	case window > 0:
		return 2
	default:
		return 0
	}
}

// routingPreferenceOrder implements the routing preference order operation.
func routingPreferenceOrder(policy RoutingPolicy, responsibility AgentResponsibility) map[string]int {
	order := map[string]int{}
	for idx, id := range policy.Responsibilities[responsibility] {
		if strings.TrimSpace(id) != "" {
			order[strings.TrimSpace(id)] = idx
		}
	}
	return order
}

// modelSupportsResponsibility implements the model supports responsibility operation.
func modelSupportsResponsibility(entry ModelEntry, responsibility AgentResponsibility) bool {
	for _, item := range entry.Responsibilities {
		if item == responsibility {
			return true
		}
	}
	return false
}

// fallbackChain implements the fallback chain operation.
func fallbackChain(reg Registry, scored []scoredCandidate, selected string, policy RoutingPolicy, responsibility AgentResponsibility, plan CapabilityPlan, privacy PrivacyHint) []string {
	policyName := strings.ToLower(strings.TrimSpace(policy.FallbackPolicy))
	if policyName == "none" {
		return nil
	}
	maxFallbacks := policy.MaxFallbacks
	if maxFallbacks == 0 {
		maxFallbacks = 2
	}
	fallbacks := []string{}
	allowed := map[string]bool{}
	if policyName == "configured_only" {
		for _, id := range policy.Responsibilities[responsibility] {
			id = strings.TrimSpace(id)
			if id != "" {
				allowed[id] = true
			}
		}
	}
	for _, candidate := range scored {
		if candidate.entry.ID == selected {
			continue
		}
		if policyName == "configured_only" && !allowed[candidate.entry.ID] {
			continue
		}
		fallbacks = append(fallbacks, candidate.entry.ID)
		if len(fallbacks) >= maxFallbacks {
			break
		}
	}
	if policyName == "" || policyName == "same_responsibility_then_default" {
		if len(fallbacks) < maxFallbacks && reg.DefaultID != "" && reg.DefaultID != selected && !containsModelID(fallbacks, reg.DefaultID) {
			if entry, ok := reg.Models[reg.DefaultID]; ok && len(missingCapabilities(entry.Capabilities, plan.Required)) == 0 {
				provider := reg.Providers[entry.ProviderID]
				if privacy != PrivacyLocalOnly || provider.Local {
					fallbacks = append(fallbacks, reg.DefaultID)
				}
			}
		}
	}
	return fallbacks
}

// containsModelID implements the contains model id operation.
func containsModelID(values []string, id string) bool {
	for _, value := range values {
		if value == id {
			return true
		}
	}
	return false
}

// tieBreak implements the tie break operation.
func tieBreak(reg Registry, policy RoutingPolicy, responsibility AgentResponsibility, left, right ModelEntry) bool {
	order := routingPreferenceOrder(policy, responsibility)
	leftOrder, leftOK := order[left.ID]
	rightOrder, rightOK := order[right.ID]
	if leftOK != rightOK {
		return leftOK
	}
	if leftOK && rightOK && leftOrder != rightOrder {
		return leftOrder < rightOrder
	}
	leftProvider := reg.Providers[left.ProviderID]
	rightProvider := reg.Providers[right.ProviderID]
	if leftProvider.Priority != rightProvider.Priority {
		return leftProvider.Priority > rightProvider.Priority
	}
	if left.ContextWindow != right.ContextWindow {
		return left.ContextWindow > right.ContextWindow
	}
	return left.ID < right.ID
}

// sortedModelIDs implements the sorted model i ds operation.
func sortedModelIDs(models map[string]ModelEntry) []string {
	ids := make([]string, 0, len(models))
	for id := range models {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
