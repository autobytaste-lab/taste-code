// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package modelrouting selects provider and model routes from runtime
// configuration, task responsibility, capabilities, and privacy policy.
package modelrouting

import (
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
)

// InferCapabilities infers capabilities.
func InferCapabilities(req RouteRequest) CapabilityPlan {
	required := []api.ModelCapability{api.CapabilityTextInput, api.CapabilityTextOutput}
	preferred := []api.ModelCapability{}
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
	if req.ToolUsing || responsibilityUsesToolsByDefault(responsibility) {
		required = append(required, api.CapabilityToolCall)
	}
	if req.HasImageInput || promptLooksLikeImageInput(req.Prompt) {
		required = append(required, api.CapabilityVision)
	}
	outputKind := strings.ToLower(strings.TrimSpace(req.OutputKind))
	prompt := strings.ToLower(req.Prompt)
	switch {
	case outputKind == "image" || containsAny(prompt, "text to image", "generate image", "image generation"):
		required = append(required, api.CapabilityTextToImage)
	case outputKind == "video" || containsAny(prompt, "text to video", "generate video", "video generation"):
		required = append(required, api.CapabilityTextToVideo)
	case outputKind == "audio" || containsAny(prompt, "text to audio", "text to speech", "generate audio"):
		required = append(required, api.CapabilityTextToAudio)
	}
	switch responsibility {
	case ResponsibilityPlan, ResponsibilityArchitecture, ResponsibilityQA, ResponsibilityReview, ResponsibilityDebug, ResponsibilityBusinessAnalysis:
		preferred = append(preferred, api.CapabilityReasoning)
	case ResponsibilityResearch:
		preferred = append(preferred, api.CapabilityReasoning)
	}
	preferred = append(preferred, req.Preferred...)
	required = append(required, req.Required...)
	return CapabilityPlan{
		Required:  sortedModelCapabilities(required),
		Preferred: sortedModelCapabilities(preferred),
	}
}

// responsibilityUsesToolsByDefault implements the responsibility uses tools by default operation.
func responsibilityUsesToolsByDefault(responsibility AgentResponsibility) bool {
	switch responsibility {
	case ResponsibilityResearch, ResponsibilityPlan, ResponsibilityArchitecture, ResponsibilityImplement, ResponsibilityQA, ResponsibilityReview, ResponsibilityDebug, ResponsibilityDocs:
		return true
	default:
		return false
	}
}

// promptLooksLikeImageInput implements the prompt looks like image input operation.
func promptLooksLikeImageInput(prompt string) bool {
	lower := strings.ToLower(prompt)
	return containsAny(lower, "screenshot", "attached image", "image input", "vision", "look at image")
}

// InferPrivacy infers privacy.
func InferPrivacy(req RouteRequest) PrivacyHint {
	if hint := NormalizePrivacyHint(string(req.Privacy)); hint != PrivacyInferred {
		return hint
	}
	text := strings.ToLower(strings.Join([]string{req.Description, req.Prompt, req.LaneName, req.SubagentType}, " "))
	switch {
	case containsAny(text, ".env", "local only", "local-only", "no cloud", "offline only", "private code", "proprietary", "credential", "credentials", "secret", "secrets", "api key", "apikey", "auth token", "bearer token", "oauth", "password", "security token", "sensitive", "private data", "customer data", "pii"):
		return PrivacyLocalOnly
	case containsAny(text, "cloud preferred", "prefer cloud", "use cloud"):
		return PrivacyCloudPreferred
	default:
		return PrivacyAllowCloud
	}
}

// NormalizePrivacyHint normalizes privacy hint.
func NormalizePrivacyHint(value string) PrivacyHint {
	key := strings.ToLower(strings.TrimSpace(value))
	key = strings.ReplaceAll(key, "-", "_")
	key = strings.ReplaceAll(key, " ", "_")
	switch key {
	case "", "infer", "inferred", "auto":
		return PrivacyInferred
	case "local_only", "local", "no_cloud", "private", "privacy", "sensitive", "confidential", "offline":
		return PrivacyLocalOnly
	case "allow_cloud", "cloud_allowed", "cloud_ok", "default":
		return PrivacyAllowCloud
	case "cloud_preferred", "prefer_cloud", "cloud", "cloud_first":
		return PrivacyCloudPreferred
	default:
		return PrivacyInferred
	}
}
