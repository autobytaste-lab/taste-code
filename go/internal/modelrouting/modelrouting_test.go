// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package modelrouting

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// TestLoadRegistryIncludesImplicitAndConfiguredModels verifies the behavior covered by load
// registry includes implicit and configured models.
func TestLoadRegistryIncludesImplicitAndConfiguredModels(t *testing.T) {
	cfg := routingTestConfig()
	reg, diagnostics := LoadRegistry(cfg)
	if diagnostics.HasErrors() {
		t.Fatalf("LoadRegistry diagnostics = %+v", diagnostics)
	}
	if _, ok := reg.Providers["default"]; !ok {
		t.Fatal("expected implicit default provider")
	}
	if _, ok := reg.Models["default"]; !ok {
		t.Fatal("expected implicit default model")
	}
	local := reg.Models["local-qwopus"]
	if local.ProviderID != "local-lmstudio" || local.Model != "qwopus3.6-27b-v1-preview" {
		t.Fatalf("unexpected local model entry: %+v", local)
	}
	for _, want := range []api.ModelCapability{api.CapabilityTextInput, api.CapabilityTextOutput, api.CapabilityToolCall, api.CapabilityReasoning, api.CapabilityVision, api.CapabilityImageInput, api.CapabilityImageToText} {
		if !hasCapability(local.Capabilities, want) {
			t.Fatalf("local-qwopus missing capability %s: %+v", want, local.Capabilities)
		}
	}
	if reg.Policy.Responsibilities[ResponsibilityImplement][0] != "local-qwopus" {
		t.Fatalf("unexpected implement policy: %+v", reg.Policy.Responsibilities[ResponsibilityImplement])
	}
}

func TestLoadRegistrySupportsVLLMProviderTypes(t *testing.T) {
	enabled := true
	defaultProvider := "vllm-goai"
	cfg := &config.RuntimeConfig{
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &defaultProvider,
			Providers: map[string]config.ProviderEndpointConfig{
				"vllm": {Type: "vllm", BaseURL: "http://localhost:8000/v1", Enabled: &enabled, Local: true},
				"goai": {Type: "goai-vllm", BaseURL: "http://localhost:8001/v1", Enabled: &enabled, Local: true},
			},
			Models: map[string]config.ModelRegistryEntryConfig{
				"vllm-local": {Provider: "vllm", Model: "local", Enabled: &enabled},
				"goai-local": {Provider: "goai", Model: "local", Enabled: &enabled},
			},
		},
	}
	reg, diagnostics := LoadRegistry(cfg)
	for _, diagnostic := range diagnostics {
		if diagnostic.Kind == "error" {
			t.Fatalf("unexpected diagnostic: %+v", diagnostics)
		}
	}
	if reg.Providers["vllm"].Type != "vllm" || reg.Providers["goai"].Type != "vllm-goai" {
		t.Fatalf("unexpected vLLM provider types: %#v", reg.Providers)
	}
	if _, ok := reg.Models["vllm-local"]; !ok {
		t.Fatalf("vllm-local model missing: %#v", reg.Models)
	}
	if _, ok := reg.Models["goai-local"]; !ok {
		t.Fatalf("goai-local model missing: %#v", reg.Models)
	}
}

func TestLoadRegistryTreatsProviderDefaultProfileAsLegacyNoop(t *testing.T) {
	cfg := routingTestConfig()
	cfg.FeatureConfig.Providers["codex"] = config.ProviderEndpointConfig{
		Type:    "openai",
		BaseURL: "https://chatgpt.com/backend-api/codex",
		Auth:    "oauth",
	}
	cfg.FeatureConfig.AgentModelRouting.DefaultProfile = "codex"

	reg, diagnostics := LoadRegistry(cfg)
	if reg.DefaultID != "default" {
		t.Fatalf("DefaultID = %q, want implicit default", reg.DefaultID)
	}
	for _, diagnostic := range diagnostics {
		if diagnostic.Field == "agentModelRouting.defaultProfile" {
			t.Fatalf("unexpected defaultProfile diagnostic for provider id: %+v", diagnostic)
		}
	}
}

// TestResolveRoutesResponsibilitiesToConfiguredModels verifies the behavior covered by resolve
// routes responsibilities to configured models.
func TestResolveRoutesResponsibilitiesToConfiguredModels(t *testing.T) {
	cfg := routingTestConfig()
	tests := []struct {
		name           string
		req            RouteRequest
		wantModelEntry string
	}{
		{
			name:           "planning uses high quality reasoning model",
			req:            RouteRequest{Responsibility: ResponsibilityPlan, ToolUsing: true, Prompt: "plan the migration"},
			wantModelEntry: "planner-opus",
		},
		{
			name:           "architecture uses configured architecture order",
			req:            RouteRequest{Responsibility: ResponsibilityArchitecture, ToolUsing: true, Prompt: "design the system architecture"},
			wantModelEntry: "planner-opus",
		},
		{
			name:           "implementation uses local coding model",
			req:            RouteRequest{Responsibility: ResponsibilityImplement, ToolUsing: true, Prompt: "implement the parser"},
			wantModelEntry: "local-qwopus",
		},
		{
			name:           "qa uses local verifier model",
			req:            RouteRequest{Responsibility: ResponsibilityQA, ToolUsing: true, Prompt: "run focused tests"},
			wantModelEntry: "local-qwopus",
		},
		{
			name:           "review uses reviewer preference",
			req:            RouteRequest{Responsibility: ResponsibilityReview, ToolUsing: true, Prompt: "review the diff"},
			wantModelEntry: "planner-opus",
		},
		{
			name:           "debug uses local debugger model",
			req:            RouteRequest{Responsibility: ResponsibilityDebug, ToolUsing: true, Prompt: "find root cause"},
			wantModelEntry: "local-qwopus",
		},
		{
			name:           "summary uses fast cheap model",
			req:            RouteRequest{Responsibility: ResponsibilitySummary, Prompt: "summarize this session"},
			wantModelEntry: "summary-fast",
		},
		{
			name:           "docs uses summary lane",
			req:            RouteRequest{Responsibility: ResponsibilityDocs, ToolUsing: true, Prompt: "update README"},
			wantModelEntry: "summary-fast",
		},
		{
			name:           "image generation requires image model",
			req:            RouteRequest{Responsibility: ResponsibilityMultimodal, OutputKind: "image", Prompt: "generate image"},
			wantModelEntry: "image-gen",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decision, err := Resolve(cfg, tt.req)
			if err != nil {
				t.Fatalf("Resolve failed: %v", err)
			}
			if decision.ModelEntryID != tt.wantModelEntry {
				t.Fatalf("ModelEntryID = %q, want %q; decision=%+v", decision.ModelEntryID, tt.wantModelEntry, decision)
			}
			if decision.SelectedBy != "model_router" {
				t.Fatalf("SelectedBy = %q, want model_router", decision.SelectedBy)
			}
		})
	}
}

// TestLoadRegistryComputesEffectiveContextWindow verifies the behavior covered by load
// registry computes effective context window.
func TestLoadRegistryComputesEffectiveContextWindow(t *testing.T) {
	cfg := routingTestConfig()
	model := cfg.FeatureConfig.Models["local-qwopus"]
	model.CompactContextWindow = 32768
	cfg.FeatureConfig.Models["local-qwopus"] = model

	reg, diagnostics := LoadRegistry(cfg)
	if diagnostics.HasErrors() {
		t.Fatalf("LoadRegistry diagnostics = %+v", diagnostics)
	}
	entry := reg.Models["local-qwopus"]
	if entry.ContextWindow != 256000 {
		t.Fatalf("ContextWindow = %d, want 256000", entry.ContextWindow)
	}
	if entry.CompactContextWindow != 32768 {
		t.Fatalf("CompactContextWindow = %d, want 32768", entry.CompactContextWindow)
	}
	if entry.EffectiveContextWindow != 32768 {
		t.Fatalf("EffectiveContextWindow = %d, want 32768", entry.EffectiveContextWindow)
	}
}

// TestResolveIncludesCompactAndEffectiveContextWindow verifies the behavior covered by resolve
// includes compact and effective context window.
func TestResolveIncludesCompactAndEffectiveContextWindow(t *testing.T) {
	cfg := routingTestConfig()
	model := cfg.FeatureConfig.Models["local-qwopus"]
	model.CompactContextWindow = 32768
	cfg.FeatureConfig.Models["local-qwopus"] = model

	decision, err := Resolve(cfg, RouteRequest{Responsibility: ResponsibilityImplement, ToolUsing: true, Prompt: "implement the parser"})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.ModelEntryID != "local-qwopus" {
		t.Fatalf("ModelEntryID = %q, want local-qwopus; decision=%+v", decision.ModelEntryID, decision)
	}
	if decision.ContextWindow != 256000 {
		t.Fatalf("ContextWindow = %d, want 256000", decision.ContextWindow)
	}
	if decision.CompactContextWindow != 32768 {
		t.Fatalf("CompactContextWindow = %d, want 32768", decision.CompactContextWindow)
	}
	if decision.EffectiveContextWindow != 32768 {
		t.Fatalf("EffectiveContextWindow = %d, want 32768", decision.EffectiveContextWindow)
	}
}

func TestRoutedConfigPropagatesModelProfileToAPIClient(t *testing.T) {
	cfg := routingTestConfig()
	decision, err := Resolve(cfg, RouteRequest{Responsibility: ResponsibilityImplement, ToolUsing: true, Prompt: "implement the parser"})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.ModelEntryID != "local-qwopus" {
		t.Fatalf("ModelEntryID = %q, want local-qwopus; decision=%+v", decision.ModelEntryID, decision)
	}

	routed := ApplyRouteToConfig(cfg, decision)
	if routed == cfg {
		t.Fatal("ApplyDecision returned original config pointer")
	}
	entry, ok := routed.FeatureConfig.Models["qwopus3.6-27b-v1-preview"]
	if !ok {
		t.Fatalf("routed config missing selected model alias; models=%v", sortedMapKeys(routed.FeatureConfig.Models))
	}
	if entry.ContextWindow != 256000 {
		t.Fatalf("routed alias ContextWindow = %d, want 256000", entry.ContextWindow)
	}

	client, err := api.NewClient(routed)
	if err != nil {
		t.Fatalf("api.NewClient failed: %v", err)
	}
	if client.Model() != "qwopus3.6-27b-v1-preview" {
		t.Fatalf("client Model = %q, want qwopus3.6-27b-v1-preview", client.Model())
	}
	if client.EffectiveContextWindow() != 256000 {
		t.Fatalf("client EffectiveContextWindow = %d, want 256000", client.EffectiveContextWindow())
	}
}

// TestResolveEffectiveContextWindowFallsBackToContextWindow verifies the behavior covered by
// resolve effective context window falls back to context window.
func TestResolveEffectiveContextWindowFallsBackToContextWindow(t *testing.T) {
	cfg := routingTestConfig()
	decision, err := Resolve(cfg, RouteRequest{Responsibility: ResponsibilitySummary, Prompt: "summarize this session"})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.ModelEntryID != "summary-fast" {
		t.Fatalf("ModelEntryID = %q, want summary-fast; decision=%+v", decision.ModelEntryID, decision)
	}
	if decision.CompactContextWindow != 0 {
		t.Fatalf("CompactContextWindow = %d, want 0", decision.CompactContextWindow)
	}
	if decision.EffectiveContextWindow != decision.ContextWindow {
		t.Fatalf("EffectiveContextWindow = %d, want ContextWindow %d", decision.EffectiveContextWindow, decision.ContextWindow)
	}
}

// TestResolveReplacesProviderIncompatibleExplicitModelWithDefault verifies the behavior
// covered by resolve replaces provider incompatible explicit model with default.
func TestResolveReplacesProviderIncompatibleExplicitModelWithDefault(t *testing.T) {
	cfg := routingTestConfig()
	defaultProvider := "codex"
	defaultModel := "gpt-5.5"
	defaultBaseURL := "https://chatgpt.com/backend-api/codex"
	openAIAPI := "responses"
	auth := "oauth"
	oauthProvider := "codex"
	cfg.FeatureConfig.DefaultProvider = &defaultProvider
	cfg.FeatureConfig.Model = &defaultModel
	cfg.FeatureConfig.BaseURL = &defaultBaseURL
	cfg.FeatureConfig.OpenAIAPI = openAIAPI
	cfg.FeatureConfig.Auth = auth
	cfg.FeatureConfig.OAuthProvider = oauthProvider
	cfg.FeatureConfig.Providers = map[string]config.ProviderEndpointConfig{
		"codex": {
			Type:          "codex",
			BaseURL:       defaultBaseURL,
			OpenAIAPI:     openAIAPI,
			Auth:          auth,
			OAuthProvider: oauthProvider,
		},
	}
	cfg.FeatureConfig.Models = nil
	cfg.FeatureConfig.AgentModelRouting.Enabled = false

	decision, err := Resolve(cfg, RouteRequest{
		Responsibility: ResponsibilityImplement,
		ToolUsing:      true,
		Explicit: ExplicitModelOverride{
			Model: "claude-sonnet-4-20250514",
		},
	})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.Model != "gpt-5.5" || decision.Provider != "codex" || decision.BaseURL != defaultBaseURL || decision.OpenAIAPI != "responses" || decision.Auth != "oauth" || decision.OAuthProvider != "codex" {
		t.Fatalf("explicit Claude should be replaced with Codex default: %+v", decision)
	}
	if decision.SelectedBy != "default" || !strings.Contains(decision.SelectionReason, "Explicit model") {
		t.Fatalf("decision should explain replacement: %+v", decision)
	}
	if len(decision.Warnings) == 0 || !strings.Contains(decision.Warnings[0], "replaced") {
		t.Fatalf("decision should warn about replacement: %+v", decision.Warnings)
	}
}

// TestResolveSkipsModelsMissingRequiredToolCapability verifies the behavior covered by resolve
// skips models missing required tool capability.
func TestResolveSkipsModelsMissingRequiredToolCapability(t *testing.T) {
	cfg := routingTestConfig()
	enabled := true
	cfg.FeatureConfig.Models["no-tools"] = config.ModelRegistryEntryConfig{
		Provider:         "openai-main",
		Model:            "plain-chat",
		Capabilities:     []string{"text_input", "text_output"},
		Responsibilities: []string{"implement"},
		Quality:          10,
		Speed:            10,
		Cost:             1,
		Enabled:          &enabled,
	}
	cfg.FeatureConfig.AgentModelRouting.Responsibilities["implement"] = []string{"no-tools", "local-qwopus"}

	decision, err := Resolve(cfg, RouteRequest{Responsibility: ResponsibilityImplement, ToolUsing: true, Prompt: "edit files"})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.ModelEntryID != "local-qwopus" {
		t.Fatalf("ModelEntryID = %q, want local-qwopus; decision=%+v", decision.ModelEntryID, decision)
	}
}

// TestResolveSkipsDisabledProvider verifies the behavior covered by resolve skips disabled provider.
func TestResolveSkipsDisabledProvider(t *testing.T) {
	cfg := routingTestConfig()
	disabled := false
	local := cfg.FeatureConfig.Providers["local-lmstudio"]
	local.Enabled = &disabled
	cfg.FeatureConfig.Providers["local-lmstudio"] = local

	decision, err := Resolve(cfg, RouteRequest{Responsibility: ResponsibilityImplement, ToolUsing: true, Prompt: "edit files"})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.ModelEntryID != "planner-opus" {
		t.Fatalf("ModelEntryID = %q, want planner-opus when local provider is disabled; decision=%+v", decision.ModelEntryID, decision)
	}
}

// TestResolveExplicitOverrideBypassesRouter verifies the behavior covered by resolve explicit
// override bypasses router.
func TestResolveExplicitOverrideBypassesRouter(t *testing.T) {
	cfg := routingTestConfig()
	decision, err := Resolve(cfg, RouteRequest{
		Responsibility: ResponsibilityImplement,
		ToolUsing:      true,
		Explicit: ExplicitModelOverride{
			Provider: "local-lmstudio",
			Model:    "manual-model",
		},
	})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.SelectedBy != "explicit" || decision.Model != "manual-model" || decision.Provider != "local-lmstudio" || decision.BaseURL != "http://127.0.0.1:1234/v1" {
		t.Fatalf("unexpected explicit decision: %+v", decision)
	}
}

// TestResolveProviderOnlyExplicitOverrideUsesConfiguredDefaultModel verifies that inheriting only
// the Agent Brain provider does not erase the configured model and fall back to a client default.
func TestResolveProviderOnlyExplicitOverrideUsesConfiguredDefaultModel(t *testing.T) {
	cfg := routingTestConfig()
	defaultProvider := "codex"
	defaultModel := "gpt-5.5"
	defaultBaseURL := "https://chatgpt.com/backend-api/codex"
	openAIAPI := "responses"
	auth := "oauth"
	oauthProvider := "codex"
	cfg.FeatureConfig.DefaultProvider = &defaultProvider
	cfg.FeatureConfig.Model = &defaultModel
	cfg.FeatureConfig.BaseURL = &defaultBaseURL
	cfg.FeatureConfig.OpenAIAPI = openAIAPI
	cfg.FeatureConfig.Auth = auth
	cfg.FeatureConfig.OAuthProvider = oauthProvider
	cfg.FeatureConfig.Providers = map[string]config.ProviderEndpointConfig{
		"codex": {
			Type:          "codex",
			BaseURL:       defaultBaseURL,
			OpenAIAPI:     openAIAPI,
			Auth:          auth,
			OAuthProvider: oauthProvider,
		},
	}
	cfg.FeatureConfig.Models = nil
	cfg.FeatureConfig.AgentModelRouting.Enabled = false

	decision, err := Resolve(cfg, RouteRequest{
		Responsibility: ResponsibilityImplement,
		ToolUsing:      true,
		Explicit: ExplicitModelOverride{
			Provider: "codex",
		},
	})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.SelectedBy != "explicit" || decision.Model != "gpt-5.5" || decision.Provider != "codex" || decision.BaseURL != defaultBaseURL || decision.OpenAIAPI != "responses" || decision.Auth != "oauth" || decision.OAuthProvider != "codex" {
		t.Fatalf("provider-only explicit override should keep configured default model/auth: %+v", decision)
	}
}

// TestNormalizeResponsibilityIncludesGSDProductionRoles verifies the behavior covered by
// normalize responsibility includes gsd production roles.
func TestNormalizeResponsibilityIncludesGSDProductionRoles(t *testing.T) {
	tests := map[string]AgentResponsibility{
		"gsd-qa-engineer":     ResponsibilityQA,
		"gsd-code-reviewer":   ResponsibilityReview,
		"gsd-code-fixer":      ResponsibilityImplement,
		"gsd-system-engineer": ResponsibilityArchitecture,
	}
	for input, want := range tests {
		if got := NormalizeResponsibility(input); got != want {
			t.Fatalf("NormalizeResponsibility(%q) = %q, want %q", input, got, want)
		}
	}
}

// TestResolveLocalFirstPrefersLocalCloseCandidate verifies the behavior covered by resolve
// local first prefers local close candidate.
func TestResolveLocalFirstPrefersLocalCloseCandidate(t *testing.T) {
	cfg := routingTestConfig()
	cfg.FeatureConfig.AgentModelRouting.LocalFirst = true
	cfg.FeatureConfig.AgentModelRouting.Responsibilities["implement"] = []string{"planner-opus", "local-qwopus"}

	decision, err := Resolve(cfg, RouteRequest{Responsibility: ResponsibilityImplement, ToolUsing: true, Prompt: "implement local code change"})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.ModelEntryID != "local-qwopus" {
		t.Fatalf("ModelEntryID = %q, want local-qwopus with localFirst; decision=%+v", decision.ModelEntryID, decision)
	}
}

// TestResolveConcurrentDeterministic verifies the behavior covered by resolve concurrent
// deterministic.
func TestResolveConcurrentDeterministic(t *testing.T) {
	cfg := routingTestConfig()
	const workers = 32
	results := make(chan string, workers)
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		go func() {
			decision, err := Resolve(cfg, RouteRequest{Responsibility: ResponsibilityReview, ToolUsing: true, Prompt: "review provider routing"})
			if err != nil {
				errs <- err
				return
			}
			results <- decision.ModelEntryID
		}()
	}
	for i := 0; i < workers; i++ {
		select {
		case err := <-errs:
			t.Fatalf("Resolve failed: %v", err)
		case got := <-results:
			if got != "planner-opus" {
				t.Fatalf("ModelEntryID = %q, want planner-opus", got)
			}
		}
	}
}

// TestResolveRoutingDisabledUsesDefaultModel verifies the behavior covered by resolve routing
// disabled uses default model.
func TestResolveRoutingDisabledUsesDefaultModel(t *testing.T) {
	cfg := routingTestConfig()
	cfg.FeatureConfig.AgentModelRouting.Enabled = false

	decision, err := Resolve(cfg, RouteRequest{Responsibility: ResponsibilityImplement, ToolUsing: true})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.SelectedBy != "default" || decision.ModelEntryID != "default" || decision.Model != "gpt-4o" {
		t.Fatalf("unexpected disabled routing decision: %+v", decision)
	}
	if !strings.Contains(decision.SelectionReason, "routing disabled") {
		t.Fatalf("expected routing disabled reason, got %q", decision.SelectionReason)
	}
}

// TestResolvePrivacyLocalOnlyFiltersCloudModels verifies the behavior covered by resolve
// privacy local only filters cloud models.
func TestResolvePrivacyLocalOnlyFiltersCloudModels(t *testing.T) {
	cfg := routingTestConfig()
	decision, err := Resolve(cfg, RouteRequest{
		Responsibility: ResponsibilityPlan,
		Privacy:        PrivacyLocalOnly,
		ToolUsing:      true,
		Prompt:         "plan private customer credential migration",
	})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.ModelEntryID != "local-qwopus" || decision.Privacy != PrivacyLocalOnly {
		t.Fatalf("local_only should route to local model, got %+v", decision)
	}
	if containsModelID(decision.FallbackChain, "default") {
		t.Fatalf("local_only route should not include cloud default fallback: %+v", decision.FallbackChain)
	}
}

// TestResolveInfersPrivacyLocalOnlyFromSensitivePrompt verifies the behavior covered by
// resolve infers privacy local only from sensitive prompt.
func TestResolveInfersPrivacyLocalOnlyFromSensitivePrompt(t *testing.T) {
	cfg := routingTestConfig()
	decision, err := Resolve(cfg, RouteRequest{
		Responsibility: ResponsibilityReview,
		ToolUsing:      true,
		Prompt:         "review .env API key handling",
	})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.ModelEntryID != "local-qwopus" || decision.Privacy != PrivacyLocalOnly {
		t.Fatalf("sensitive prompt should infer local_only route, got %+v", decision)
	}
	if containsModelID(decision.FallbackChain, "default") {
		t.Fatalf("sensitive local_only route should not include cloud default fallback: %+v", decision.FallbackChain)
	}
}

// TestResolveCloudPreferredCanOverrideLocalResponsibilityOrder verifies the behavior covered
// by resolve cloud preferred can override local responsibility order.
func TestResolveCloudPreferredCanOverrideLocalResponsibilityOrder(t *testing.T) {
	cfg := routingTestConfig()
	decision, err := Resolve(cfg, RouteRequest{
		Responsibility: ResponsibilityImplement,
		Privacy:        PrivacyCloudPreferred,
		ToolUsing:      true,
		Prompt:         "implement non-sensitive formatting cleanup",
	})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.ModelEntryID != "planner-opus" || decision.Privacy != PrivacyCloudPreferred {
		t.Fatalf("cloud_preferred should prefer cloud planner, got %+v", decision)
	}
}

// TestResolveFallbackPolicyNone verifies the behavior covered by resolve fallback policy none.
func TestResolveFallbackPolicyNone(t *testing.T) {
	cfg := routingTestConfig()
	cfg.FeatureConfig.AgentModelRouting.FallbackPolicy = "none"
	decision, err := Resolve(cfg, RouteRequest{Responsibility: ResponsibilityImplement, ToolUsing: true, Prompt: "edit files"})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if len(decision.FallbackChain) != 0 {
		t.Fatalf("fallback policy none should produce no fallbacks, got %+v", decision.FallbackChain)
	}
}

// TestResolveFallbackPolicyConfiguredOnly verifies the behavior covered by resolve fallback
// policy configured only.
func TestResolveFallbackPolicyConfiguredOnly(t *testing.T) {
	cfg := routingTestConfig()
	cfg.FeatureConfig.AgentModelRouting.FallbackPolicy = "configured_only"
	cfg.FeatureConfig.AgentModelRouting.Responsibilities["implement"] = []string{"local-qwopus"}
	decision, err := Resolve(cfg, RouteRequest{Responsibility: ResponsibilityImplement, ToolUsing: true, Prompt: "edit files"})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if len(decision.FallbackChain) != 0 {
		t.Fatalf("configured_only should not append unconfigured defaults, got %+v", decision.FallbackChain)
	}
}

// TestResolveFallbackPolicyLocalThenCloud verifies the behavior covered by resolve fallback
// policy local then cloud.
func TestResolveFallbackPolicyLocalThenCloud(t *testing.T) {
	cfg := routingTestConfig()
	cfg.FeatureConfig.AgentModelRouting.FallbackPolicy = "local_then_cloud"
	cfg.FeatureConfig.AgentModelRouting.Responsibilities["plan"] = []string{"planner-opus", "local-qwopus"}
	decision, err := Resolve(cfg, RouteRequest{Responsibility: ResponsibilityPlan, ToolUsing: true, Prompt: "plan the build"})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if decision.ModelEntryID != "local-qwopus" {
		t.Fatalf("local_then_cloud should prefer local first, got %+v", decision)
	}
}

// TestResolveLargeConfigStress verifies the behavior covered by resolve large config stress.
func TestResolveLargeConfigStress(t *testing.T) {
	cfg := largeRoutingTestConfig(48, 384)
	reg, diagnostics := LoadRegistry(cfg)
	if diagnostics.HasErrors() {
		t.Fatalf("large registry diagnostics = %+v", diagnostics)
	}
	if got := len(reg.Providers); got < 49 {
		t.Fatalf("providers = %d, want implicit default plus configured providers", got)
	}
	if got := len(reg.Models); got < 385 {
		t.Fatalf("models = %d, want implicit default plus configured models", got)
	}

	for i := 0; i < 80; i++ {
		decision, err := ResolveWithRegistry(reg, reg.Policy, RouteRequest{
			Responsibility: ResponsibilityImplement,
			ToolUsing:      true,
			Complexity:     "high",
			Prompt:         fmt.Sprintf("implement route stress task %d", i),
		})
		if err != nil {
			t.Fatalf("large config resolve failed at %d: %v", i, err)
		}
		if decision.ModelEntryID != "large-best-local" {
			t.Fatalf("large config selected %q, want large-best-local; decision=%+v", decision.ModelEntryID, decision)
		}
	}
}

// TestResolveLargeConfigConcurrentStress verifies the behavior covered by resolve large config
// concurrent stress.
func TestResolveLargeConfigConcurrentStress(t *testing.T) {
	cfg := largeRoutingTestConfig(24, 240)
	reg, diagnostics := LoadRegistry(cfg)
	if diagnostics.HasErrors() {
		t.Fatalf("large registry diagnostics = %+v", diagnostics)
	}

	const workers = 32
	const iterations = 20
	var wg sync.WaitGroup
	errs := make(chan error, workers*iterations)
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				decision, err := ResolveWithRegistry(reg, reg.Policy, RouteRequest{
					Responsibility: ResponsibilityImplement,
					ToolUsing:      true,
					Prompt:         fmt.Sprintf("worker %d iteration %d", worker, i),
				})
				if err != nil {
					errs <- err
					return
				}
				if decision.ModelEntryID != "large-best-local" {
					errs <- fmt.Errorf("selected %q, want large-best-local", decision.ModelEntryID)
					return
				}
			}
		}(worker)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}

// routingTestConfig implements the routing test config operation.
func routingTestConfig() *config.RuntimeConfig {
	defaultProvider := "openai"
	defaultModel := "gpt-4o"
	defaultBaseURL := "https://api.openai.com/v1"
	enabled := true
	return &config.RuntimeConfig{
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &defaultProvider,
			Model:           &defaultModel,
			BaseURL:         &defaultBaseURL,
			Providers: map[string]config.ProviderEndpointConfig{
				"local-lmstudio": {
					Type:     "openai-compatible",
					BaseURL:  "http://127.0.0.1:1234/v1",
					Enabled:  &enabled,
					Priority: 80,
					Local:    true,
				},
				"openai-main": {
					Type:     "openai",
					BaseURL:  "https://api.openai.com/v1",
					Enabled:  &enabled,
					Priority: 60,
				},
				"anthropic-main": {
					Type:     "anthropic",
					BaseURL:  "https://api.anthropic.com",
					Enabled:  &enabled,
					Priority: 50,
				},
			},
			Models: map[string]config.ModelRegistryEntryConfig{
				"local-qwopus": {
					Provider:         "local-lmstudio",
					Model:            "qwopus3.6-27b-v1-preview",
					Capabilities:     []string{"tool_call", "reasoning", "vision"},
					Responsibilities: []string{"implement", "qa", "debug", "architecture"},
					Quality:          8,
					Speed:            6,
					Cost:             1,
					ContextWindow:    256000,
					MaxOutputTokens:  16000,
					Enabled:          &enabled,
				},
				"planner-opus": {
					Provider:         "anthropic-main",
					Model:            "claude-opus-4-6",
					Capabilities:     []string{"tool_call", "reasoning", "vision"},
					Responsibilities: []string{"research", "business_analysis", "plan", "architecture", "review"},
					Quality:          10,
					Speed:            4,
					Cost:             9,
					ContextWindow:    200000,
					MaxOutputTokens:  32000,
					Enabled:          &enabled,
				},
				"summary-fast": {
					Provider:         "openai-main",
					Model:            "gpt-4.1-mini",
					Capabilities:     []string{"tool_call"},
					Responsibilities: []string{"summary", "docs", "classification"},
					Quality:          6,
					Speed:            9,
					Cost:             2,
					ContextWindow:    128000,
					MaxOutputTokens:  16000,
					Enabled:          &enabled,
				},
				"image-gen": {
					Provider:         "openai-main",
					Model:            "gpt-image-1",
					Capabilities:     []string{"text_to_image"},
					Responsibilities: []string{"multimodal"},
					Quality:          7,
					Speed:            5,
					Cost:             5,
					ContextWindow:    32000,
					MaxOutputTokens:  4096,
					Enabled:          &enabled,
				},
			},
			AgentModelRouting: config.AgentModelRoutingConfig{
				Enabled:        true,
				DefaultProfile: "balanced",
				MaxFallbacks:   2,
				Responsibilities: map[string][]string{
					"research":       {"planner-opus", "local-qwopus", "summary-fast"},
					"business":       {"planner-opus", "local-qwopus"},
					"plan":           {"planner-opus", "local-qwopus"},
					"architecture":   {"planner-opus", "local-qwopus"},
					"implement":      {"local-qwopus", "planner-opus"},
					"qa":             {"local-qwopus", "planner-opus"},
					"review":         {"planner-opus", "local-qwopus"},
					"debug":          {"local-qwopus", "planner-opus"},
					"summary":        {"summary-fast", "local-qwopus"},
					"docs":           {"summary-fast", "local-qwopus"},
					"classification": {"summary-fast", "local-qwopus"},
					"multimodal":     {"image-gen", "local-qwopus"},
				},
			},
		},
	}
}

// largeRoutingTestConfig implements the large routing test config operation.
func largeRoutingTestConfig(providerCount, modelCount int) *config.RuntimeConfig {
	defaultProvider := "openai"
	defaultModel := "gpt-4o"
	defaultBaseURL := "https://api.openai.com/v1"
	enabled := true
	cfg := &config.RuntimeConfig{
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &defaultProvider,
			Model:           &defaultModel,
			BaseURL:         &defaultBaseURL,
			Providers:       map[string]config.ProviderEndpointConfig{},
			Models:          map[string]config.ModelRegistryEntryConfig{},
			AgentModelRouting: config.AgentModelRoutingConfig{
				Enabled:        true,
				LocalFirst:     true,
				FallbackPolicy: "configured_only",
				MaxFallbacks:   3,
				Responsibilities: map[string][]string{
					"implement": {"large-best-local", "large-cloud-000", "large-local-001"},
					"review":    {"large-review-cloud", "large-best-local"},
				},
			},
		},
	}
	for i := 0; i < providerCount; i++ {
		id := fmt.Sprintf("large-provider-%03d", i)
		cfg.FeatureConfig.Providers[id] = config.ProviderEndpointConfig{
			Type:     "openai-compatible",
			BaseURL:  fmt.Sprintf("http://127.0.0.1:%d/v1", 12000+i),
			Enabled:  &enabled,
			Priority: 40 + i%30,
			Local:    i%2 == 1,
		}
	}
	cfg.FeatureConfig.Providers["large-provider-best"] = config.ProviderEndpointConfig{
		Type:     "openai-compatible",
		BaseURL:  "http://127.0.0.1:1234/v1",
		Enabled:  &enabled,
		Priority: 95,
		Local:    true,
	}
	cfg.FeatureConfig.Providers["large-provider-review"] = config.ProviderEndpointConfig{
		Type:     "anthropic",
		BaseURL:  "https://api.anthropic.com",
		Enabled:  &enabled,
		Priority: 80,
	}
	for i := 0; i < modelCount; i++ {
		providerID := fmt.Sprintf("large-provider-%03d", i%providerCount)
		id := fmt.Sprintf("large-model-%03d", i)
		responsibility := "implement"
		if i%5 == 0 {
			responsibility = "review"
		}
		cfg.FeatureConfig.Models[id] = config.ModelRegistryEntryConfig{
			Provider:         providerID,
			Model:            fmt.Sprintf("large-model-%03d", i),
			Capabilities:     []string{"tool_call", "reasoning"},
			Responsibilities: []string{responsibility},
			Quality:          4 + i%5,
			Speed:            4 + i%4,
			Cost:             2 + i%5,
			ContextWindow:    uint32(64000 + (i%8)*16000),
			MaxOutputTokens:  4096 + uint32(i%4)*1024,
			Enabled:          &enabled,
		}
	}
	cfg.FeatureConfig.Models["large-best-local"] = config.ModelRegistryEntryConfig{
		Provider:         "large-provider-best",
		Model:            "qwopus3.6-27b-v1-preview",
		Capabilities:     []string{"tool_call", "reasoning", "vision"},
		Responsibilities: []string{"implement", "qa", "debug"},
		Quality:          10,
		Speed:            8,
		Cost:             1,
		ContextWindow:    256000,
		MaxOutputTokens:  16000,
		Enabled:          &enabled,
	}
	cfg.FeatureConfig.Models["large-cloud-000"] = config.ModelRegistryEntryConfig{
		Provider:         "large-provider-review",
		Model:            "claude-opus-4-6",
		Capabilities:     []string{"tool_call", "reasoning"},
		Responsibilities: []string{"implement", "review"},
		Quality:          8,
		Speed:            4,
		Cost:             9,
		ContextWindow:    200000,
		MaxOutputTokens:  32000,
		Enabled:          &enabled,
	}
	cfg.FeatureConfig.Models["large-local-001"] = config.ModelRegistryEntryConfig{
		Provider:         "large-provider-best",
		Model:            "local-fallback",
		Capabilities:     []string{"tool_call", "reasoning"},
		Responsibilities: []string{"implement"},
		Quality:          7,
		Speed:            7,
		Cost:             1,
		ContextWindow:    128000,
		MaxOutputTokens:  12000,
		Enabled:          &enabled,
	}
	cfg.FeatureConfig.Models["large-review-cloud"] = config.ModelRegistryEntryConfig{
		Provider:         "large-provider-review",
		Model:            "review-cloud",
		Capabilities:     []string{"tool_call", "reasoning"},
		Responsibilities: []string{"review"},
		Quality:          10,
		Speed:            4,
		Cost:             8,
		ContextWindow:    200000,
		MaxOutputTokens:  32000,
		Enabled:          &enabled,
	}
	return cfg
}

func sortedMapKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
