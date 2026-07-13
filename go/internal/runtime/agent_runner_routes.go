// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Runtime-backed agent route attempts, fallback selection, and mutation tracking.
package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/modelrouting"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

type agentRunAttempt struct {
	ModelEntryID   string
	Provider       string
	Model          string
	BaseURL        string
	OpenAIAPI      string
	Auth           string
	OAuthProvider  string
	OAuthTokenEnv  string
	OAuthTokenPath string
	Required       []string
	Preferred      []string
	Capabilities   []string
}

// agentRunAttempts implements the agent run attempts operation.
func agentRunAttempts(cfg *config.RuntimeConfig, manifest tools.AgentOutput) []agentRunAttempt {
	manifestModel := stringPtrTrim(manifest.Model)
	primary := agentRunAttempt{
		ModelEntryID:   stringPtrTrim(manifest.ModelEntryID),
		Provider:       stringPtrTrim(manifest.Provider),
		Model:          manifestModel,
		BaseURL:        stringPtrTrim(manifest.BaseURL),
		OpenAIAPI:      firstNonEmpty(stringPtrTrim(manifest.OpenAIAPI), strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.OpenAIAPI }))),
		Auth:           firstNonEmpty(stringPtrTrim(manifest.Auth), strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.Auth }))),
		OAuthProvider:  firstNonEmpty(stringPtrTrim(manifest.OAuthProvider), strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.OAuthProvider }))),
		OAuthTokenEnv:  firstNonEmpty(stringPtrTrim(manifest.OAuthTokenEnv), strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.OAuthTokenEnv }))),
		OAuthTokenPath: firstNonEmpty(stringPtrTrim(manifest.OAuthTokenPath), strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.OAuthTokenPath }))),
		Required:       append([]string(nil), manifest.RequiredCapabilities...),
		Preferred:      append([]string(nil), manifest.PreferredCapabilities...),
		Capabilities:   append([]string(nil), manifest.Capabilities...),
	}
	if primary.Model == "" && cfg != nil && cfg.FeatureConfig.Model != nil {
		primary.Model = strings.TrimSpace(*cfg.FeatureConfig.Model)
	}
	if primary.Provider == "" && manifestModel == "" && cfg != nil && cfg.FeatureConfig.DefaultProvider != nil {
		primary.Provider = strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider)
	}
	if primary.BaseURL == "" && cfg != nil && cfg.FeatureConfig.BaseURL != nil {
		primary.BaseURL = strings.TrimSpace(*cfg.FeatureConfig.BaseURL)
	}
	reg, _ := modelrouting.LoadRegistry(cfg)
	if strings.TrimSpace(primary.ModelEntryID) != "" {
		if entry, ok := reg.Models[strings.TrimSpace(primary.ModelEntryID)]; ok {
			if provider, ok := reg.Providers[entry.ProviderID]; ok {
				primary = applyProviderEndpointToAttempt(primary, provider)
			}
		}
	}
	attempts := []agentRunAttempt{primary}
	if len(manifest.FallbackChain) == 0 {
		return append(attempts, implicitAgentFallbackAttempts(reg, manifest, primary)...)
	}
	seen := map[string]bool{primary.ModelEntryID: true}
	for _, id := range manifest.FallbackChain {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		entry, ok := reg.Models[id]
		if !ok || !entry.Enabled {
			continue
		}
		provider, ok := reg.Providers[entry.ProviderID]
		if !ok || !provider.Enabled {
			continue
		}
		required := parseRouteCapabilities(manifest.RequiredCapabilities)
		if len(missingEntryCapabilities(entry.Capabilities, required)) > 0 {
			continue
		}
		privacy := modelrouting.NormalizePrivacyHint(stringPtrTrim(manifest.Privacy))
		if privacy == modelrouting.PrivacyLocalOnly && !provider.Local {
			continue
		}
		attempts = append(attempts, agentRunAttempt{
			ModelEntryID:   entry.ID,
			Provider:       modelrouting.ProviderConfigName(provider),
			Model:          entry.Model,
			BaseURL:        provider.BaseURL,
			OpenAIAPI:      provider.OpenAIAPI,
			Auth:           provider.Auth,
			OAuthProvider:  provider.OAuthProvider,
			OAuthTokenEnv:  provider.OAuthTokenEnv,
			OAuthTokenPath: provider.OAuthTokenPath,
			Required:       append([]string(nil), manifest.RequiredCapabilities...),
			Preferred:      append([]string(nil), manifest.PreferredCapabilities...),
			Capabilities:   capabilityStrings(entry.Capabilities),
		})
		seen[id] = true
	}
	return attempts
}

// implicitAgentFallbackAttempts implements the implicit agent fallback attempts operation.
func implicitAgentFallbackAttempts(reg modelrouting.Registry, manifest tools.AgentOutput, primary agentRunAttempt) []agentRunAttempt {
	if strings.EqualFold(stringPtrTrim(manifest.SelectedBy), "explicit") {
		return nil
	}
	if !reg.Policy.Enabled || strings.EqualFold(strings.TrimSpace(reg.Policy.FallbackPolicy), "none") {
		return nil
	}
	maxFallbacks := reg.Policy.MaxFallbacks
	if maxFallbacks == 0 {
		maxFallbacks = 2
	}
	if maxFallbacks < 0 {
		return nil
	}
	required := parseRouteCapabilities(manifest.RequiredCapabilities)
	privacy := modelrouting.NormalizePrivacyHint(stringPtrTrim(manifest.Privacy))
	primaryKey := agentAttemptKey(primary)
	ids := make([]string, 0, len(reg.Models))
	for id := range reg.Models {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	attempts := make([]agentRunAttempt, 0, maxFallbacks)
	for _, id := range ids {
		entry := reg.Models[id]
		if id == "default" && entry.ProviderID == "default" {
			continue
		}
		if !entry.Enabled || strings.TrimSpace(entry.Model) == "" {
			continue
		}
		provider, ok := reg.Providers[entry.ProviderID]
		if !ok || !provider.Enabled {
			continue
		}
		if privacy == modelrouting.PrivacyLocalOnly && !provider.Local {
			continue
		}
		if len(missingEntryCapabilities(entry.Capabilities, required)) > 0 {
			continue
		}
		attempt := agentRunAttempt{
			ModelEntryID:   entry.ID,
			Provider:       modelrouting.ProviderConfigName(provider),
			Model:          entry.Model,
			BaseURL:        provider.BaseURL,
			OpenAIAPI:      provider.OpenAIAPI,
			Auth:           provider.Auth,
			OAuthProvider:  provider.OAuthProvider,
			OAuthTokenEnv:  provider.OAuthTokenEnv,
			OAuthTokenPath: provider.OAuthTokenPath,
			Required:       append([]string(nil), manifest.RequiredCapabilities...),
			Preferred:      append([]string(nil), manifest.PreferredCapabilities...),
			Capabilities:   capabilityStrings(entry.Capabilities),
		}
		if agentAttemptKey(attempt) == primaryKey {
			continue
		}
		attempts = append(attempts, attempt)
		if len(attempts) >= maxFallbacks {
			break
		}
	}
	return attempts
}

// missingEntryCapabilities implements the missing entry capabilities operation.
func missingEntryCapabilities(have []api.ModelCapability, required []api.ModelCapability) []api.ModelCapability {
	if len(required) == 0 {
		return nil
	}
	missing := []api.ModelCapability{}
	for _, requiredCap := range required {
		found := false
		for _, cap := range have {
			if cap == requiredCap {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, requiredCap)
		}
	}
	return missing
}

// agentAttemptKey implements the agent attempt key operation.
func agentAttemptKey(attempt agentRunAttempt) string {
	return strings.Join([]string{
		strings.ToLower(strings.TrimSpace(attempt.Provider)),
		strings.ToLower(strings.TrimSpace(attempt.Model)),
		strings.TrimRight(strings.TrimSpace(attempt.BaseURL), "/"),
	}, "\x00")
}

// agentModelSwitchGuidance implements the agent model switch guidance operation.
func agentModelSwitchGuidance(cfg *config.RuntimeConfig, manifest tools.AgentOutput, attempts []agentRunAttempt) string {
	reg, _ := modelrouting.LoadRegistry(cfg)
	models := availableAgentModelChoices(reg, manifest, attempts)
	if len(models) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nNo automatic agent model fallback succeeded. Ask the user to confirm switching this agent to one of the configured available models:")
	for _, model := range models {
		b.WriteString("\n  - ")
		b.WriteString(model)
	}
	return b.String()
}

// availableAgentModelChoices implements the available agent model choices operation.
func availableAgentModelChoices(reg modelrouting.Registry, manifest tools.AgentOutput, attempts []agentRunAttempt) []string {
	attempted := map[string]bool{}
	for _, attempt := range attempts {
		attempted[agentAttemptKey(attempt)] = true
	}
	required := parseRouteCapabilities(manifest.RequiredCapabilities)
	privacy := modelrouting.NormalizePrivacyHint(stringPtrTrim(manifest.Privacy))
	ids := make([]string, 0, len(reg.Models))
	for id := range reg.Models {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	choices := []string{}
	for _, id := range ids {
		entry := reg.Models[id]
		provider, ok := reg.Providers[entry.ProviderID]
		if !ok || !entry.Enabled || !provider.Enabled {
			continue
		}
		if privacy == modelrouting.PrivacyLocalOnly && !provider.Local {
			continue
		}
		if len(missingEntryCapabilities(entry.Capabilities, required)) > 0 {
			continue
		}
		attempt := agentRunAttempt{
			ModelEntryID: entry.ID,
			Provider:     modelrouting.ProviderConfigName(provider),
			Model:        entry.Model,
			BaseURL:      provider.BaseURL,
		}
		if attempted[agentAttemptKey(attempt)] {
			continue
		}
		label := fmt.Sprintf("%s (%s/%s)", entry.ID, provider.Provider.String(), entry.Model)
		if strings.TrimSpace(provider.BaseURL) != "" {
			label += " at " + strings.TrimSpace(provider.BaseURL)
		}
		choices = append(choices, label)
		if len(choices) >= 8 {
			break
		}
	}
	return choices
}

// applyProviderEndpointToAttempt implements the apply provider endpoint to attempt operation.
func applyProviderEndpointToAttempt(attempt agentRunAttempt, provider modelrouting.ProviderEndpoint) agentRunAttempt {
	routeProvider := modelrouting.ProviderConfigName(provider)
	if attempt.Provider == "" || (strings.EqualFold(strings.TrimSpace(attempt.Provider), provider.Provider.String()) && !strings.EqualFold(routeProvider, provider.Provider.String())) {
		attempt.Provider = routeProvider
	}
	if attempt.BaseURL == "" {
		attempt.BaseURL = provider.BaseURL
	}
	attempt.OpenAIAPI = provider.OpenAIAPI
	attempt.Auth = provider.Auth
	attempt.OAuthProvider = provider.OAuthProvider
	attempt.OAuthTokenEnv = provider.OAuthTokenEnv
	attempt.OAuthTokenPath = provider.OAuthTokenPath
	return attempt
}

// applyAgentRunAttempt implements the apply agent run attempt operation.
func applyAgentRunAttempt(cfg *config.RuntimeConfig, attempt agentRunAttempt) *config.RuntimeConfig {
	if cfg == nil {
		cfg = &config.RuntimeConfig{}
	}
	copyCfg := *cfg
	copyFeature := cfg.FeatureConfig
	if strings.TrimSpace(attempt.Model) != "" {
		model := strings.TrimSpace(attempt.Model)
		copyFeature.Model = &model
	}
	if strings.TrimSpace(attempt.Provider) != "" {
		provider := strings.TrimSpace(attempt.Provider)
		copyFeature.DefaultProvider = &provider
	} else if strings.TrimSpace(attempt.Model) != "" {
		if meta := api.MetadataForModel(strings.TrimSpace(attempt.Model)); meta != nil {
			provider := meta.Provider.String()
			copyFeature.DefaultProvider = &provider
		}
	}
	if strings.TrimSpace(attempt.BaseURL) != "" {
		baseURL := strings.TrimSpace(attempt.BaseURL)
		copyFeature.BaseURL = &baseURL
	}
	if strings.TrimSpace(attempt.Provider) != "" {
		providerID := strings.TrimSpace(attempt.Provider)
		if reg, _ := modelrouting.LoadRegistry(cfg); reg.Providers != nil {
			for id, endpoint := range reg.Providers {
				if strings.EqualFold(id, providerID) || strings.EqualFold(modelrouting.ProviderConfigName(endpoint), providerID) {
					providerID = id
					break
				}
			}
		}
		if providerCfg, ok := copyFeature.Providers[providerID]; ok {
			typeName := strings.TrimSpace(providerCfg.Type)
			if typeName == "" {
				typeName = strings.TrimSpace(attempt.Provider)
			}
			provider := strings.TrimSpace(typeName)
			copyFeature.DefaultProvider = &provider
		}
	}
	copyFeature.OpenAIAPI = strings.TrimSpace(attempt.OpenAIAPI)
	copyFeature.Auth = strings.TrimSpace(attempt.Auth)
	copyFeature.OAuthProvider = strings.TrimSpace(attempt.OAuthProvider)
	copyFeature.OAuthTokenEnv = strings.TrimSpace(attempt.OAuthTokenEnv)
	copyFeature.OAuthTokenPath = strings.TrimSpace(attempt.OAuthTokenPath)
	copyCfg.FeatureConfig = copyFeature
	return &copyCfg
}

// missingAgentRequiredCapabilities implements the missing agent required capabilities operation.
func missingAgentRequiredCapabilities(client *api.Client, attempt agentRunAttempt) []string {
	required := parseRouteCapabilities(attempt.Required)
	if len(required) == 0 {
		return nil
	}
	available := parseRouteCapabilities(attempt.Capabilities)
	if len(available) == 0 && client != nil {
		available = client.Capabilities().Capabilities
	}
	missing := []string{}
	for _, requiredCap := range required {
		found := false
		for _, cap := range available {
			if cap == requiredCap {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, string(requiredCap))
		}
	}
	sort.Strings(missing)
	return missing
}

// recordAgentFallbackAttempt implements the record agent fallback attempt operation.
func recordAgentFallbackAttempt(manifest *tools.AgentOutput, attempt agentRunAttempt, cause error) {
	if manifest == nil {
		return
	}
	reason := "unknown error"
	if cause != nil {
		reason = cause.Error()
	}
	latest := latestAgentManifestForUpdate(manifest)
	latest.FallbackAttempts = append(latest.FallbackAttempts, tools.AgentFallbackAttempt{
		ModelEntryID: attempt.ModelEntryID,
		Provider:     attempt.Provider,
		Model:        attempt.Model,
		BaseURL:      attempt.BaseURL,
		Reason:       reason,
		At:           time.Now().UTC().Format(time.RFC3339),
	})
	manifest.FallbackAttempts = append([]tools.AgentFallbackAttempt(nil), latest.FallbackAttempts...)
	manifest.HeartbeatAt = latest.HeartbeatAt
	manifest.CurrentActivity = latest.CurrentActivity
	manifest.LaneEvents = append([]tools.LaneEvent(nil), latest.LaneEvents...)
	logger.Default().Debug("runtime agent fallback recorded",
		"agent_id", latest.AgentID,
		"model_entry_id", attempt.ModelEntryID,
		"provider", attempt.Provider,
		"model", attempt.Model,
		"base_url", attempt.BaseURL,
		"reason", reason,
	)
	_ = tools.SaveAgentManifest(latest)
}

// stringPtrTrim implements the string ptr trim operation.
func stringPtrTrim(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

// cfgValue implements the cfg value operation.
func cfgValue(cfg *config.RuntimeConfig, pick func(config.RuntimeFeatureConfig) string) string {
	if cfg == nil {
		return ""
	}
	return pick(cfg.FeatureConfig)
}

type agentRunTracker struct {
	mu              sync.Mutex
	assistantEvent  bool
	mutatingToolRun bool
}

// agentRunTracker.observeEvent implements the observe event operation for the agentRunTracker
// receiver.
func (t *agentRunTracker) observeEvent(event types.AssistantEvent) {
	if t == nil {
		return
	}
	switch event.Type {
	case "", types.EventMessageStart, types.EventUsage, types.EventPromptCache, types.EventPromptProcessing, types.EventPromptProcessingDone, types.EventAutoCompaction:
		return
	}
	t.mu.Lock()
	t.assistantEvent = true
	t.mu.Unlock()
}

// agentRunTracker.markTool implements the mark tool operation for the agentRunTracker receiver.
func (t *agentRunTracker) markTool(toolName string) {
	if t == nil {
		return
	}
	if isParallelReadOnlyTool(toolName) {
		return
	}
	t.mu.Lock()
	t.mutatingToolRun = true
	t.assistantEvent = true
	t.mu.Unlock()
}

// agentRunTracker.canFallback implements the can fallback operation for the agentRunTracker receiver.
func (t *agentRunTracker) canFallback() bool {
	if t == nil {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.assistantEvent && !t.mutatingToolRun
}

type mutationTrackingToolExecutor struct {
	inner   ToolExecutor
	tracker *agentRunTracker
}

// mutationTrackingToolExecutor.Execute implements the execute operation for the
// mutationTrackingToolExecutor receiver.
func (e *mutationTrackingToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	if e != nil && e.tracker != nil {
		e.tracker.markTool(toolName)
	}
	if e == nil || e.inner == nil {
		return "", fmt.Errorf("tool executor is not configured")
	}
	return e.inner.Execute(ctx, toolName, input)
}

// allowedToolNamesForAgentJob implements the allowed tool names for agent job operation.
func allowedToolNamesForAgentJob(allowed map[string]struct{}) []string {
	if len(allowed) == 0 {
		return nil
	}
	names := make([]string, 0, len(allowed))
	seen := make(map[string]struct{}, len(allowed))
	for name := range allowed {
		canonical := canonicalExecutorToolName(name)
		if _, ok := seen[canonical]; ok {
			continue
		}
		seen[canonical] = struct{}{}
		names = append(names, canonical)
	}
	sort.Strings(names)
	return names
}

// turnSummaryText implements the turn summary text operation.
func turnSummaryText(summary *types.TurnSummary) string {
	if summary == nil {
		return ""
	}
	var b strings.Builder
	for _, msg := range summary.AssistantMessages {
		text := strings.TrimSpace(msg.TextContent())
		if text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(text)
	}
	return b.String()
}

// appendAgentResult implements the append agent result operation.
func appendAgentResult(outputFile, result string) error {
	if strings.TrimSpace(outputFile) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(outputFile), 0755); err != nil {
		return fmt.Errorf("create agent output dir: %w", err)
	}
	f, err := os.OpenFile(outputFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("open agent output file: %w", err)
	}
	defer f.Close()

	if _, err := fmt.Fprintf(f, "\n\n## Result\n\n%s\n", result); err != nil {
		return fmt.Errorf("write agent result: %w", err)
	}
	return nil
}
