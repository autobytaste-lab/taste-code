// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"sort"
	"strings"
	"sync"
)

// ModelCapability identifies a model feature that affects request routing,
// tool advertising, or future multimodal tool selection.
type ModelCapability string

const (
	CapabilityTextInput   ModelCapability = "text_input"
	CapabilityTextOutput  ModelCapability = "text_output"
	CapabilityToolCall    ModelCapability = "tool_call"
	CapabilityReasoning   ModelCapability = "reasoning"
	CapabilityVision      ModelCapability = "vision"
	CapabilityImageInput  ModelCapability = "image_input"
	CapabilityImageOutput ModelCapability = "image_output"
	CapabilityImageToText ModelCapability = "image_to_text"
	CapabilityTextToImage ModelCapability = "text_to_image"
	CapabilityVideoInput  ModelCapability = "video_input"
	CapabilityVideoOutput ModelCapability = "video_output"
	CapabilityVideoToText ModelCapability = "video_to_text"
	CapabilityTextToVideo ModelCapability = "text_to_video"
	CapabilityLongContext ModelCapability = "long_context"
	CapabilityAudioInput  ModelCapability = "audio_input"
	CapabilityAudioOutput ModelCapability = "audio_output"
	CapabilityAudioToText ModelCapability = "audio_to_text"
	CapabilityTextToAudio ModelCapability = "text_to_audio"
)

// ModelCapabilities is the resolved capability profile for a model.
type ModelCapabilities struct {
	Model        string            `json:"model"`
	Canonical    string            `json:"canonical"`
	Provider     ProviderKind      `json:"provider"`
	Capabilities []ModelCapability `json:"capabilities"`
}

// ModelCapabilityRegistration is an exact-model capability override.
type ModelCapabilityRegistration struct {
	Provider     ProviderKind
	Capabilities []ModelCapability
}

var registeredModelCapabilities = struct {
	sync.RWMutex
	entries map[string]ModelCapabilityRegistration
}{
	entries: map[string]ModelCapabilityRegistration{},
}

// RegisterModelCapabilities registers or replaces an exact custom model
// capability profile. The returned restore function is useful in tests and
// temporary provider integrations.
func RegisterModelCapabilities(model string, provider ProviderKind, capabilities ...ModelCapability) func() {
	key := modelCapabilityKey(model)
	if key == "" {
		return func() {}
	}
	registration := ModelCapabilityRegistration{
		Provider:     provider,
		Capabilities: normalizeCapabilities(capabilities),
	}

	registeredModelCapabilities.Lock()
	previous, hadPrevious := registeredModelCapabilities.entries[key]
	registeredModelCapabilities.entries[key] = registration
	registeredModelCapabilities.Unlock()

	return func() {
		registeredModelCapabilities.Lock()
		defer registeredModelCapabilities.Unlock()
		if hadPrevious {
			registeredModelCapabilities.entries[key] = previous
		} else {
			delete(registeredModelCapabilities.entries, key)
		}
	}
}

// CapabilitiesForModel returns the built-in plus registered capability profile
// for a model.
func CapabilitiesForModel(model string) ModelCapabilities {
	caps := inferModelCapabilities(model)
	if reg, ok := lookupRegisteredModelCapabilities(model); ok {
		applyCapabilityRegistration(&caps, reg)
	}
	return finalizeModelCapabilities(caps)
}

// CapabilitiesForModelWithOverrides returns capabilities with per-runtime
// config overrides merged after global registrations.
func CapabilitiesForModelWithOverrides(model string, overrides map[string]ModelCapabilityRegistration) ModelCapabilities {
	caps := CapabilitiesForModel(model)
	if reg, ok := lookupModelCapabilityRegistration(overrides, model); ok {
		applyCapabilityRegistration(&caps, reg)
	}
	return finalizeModelCapabilities(caps)
}

// ModelSupportsCapability reports whether the resolved model profile includes a capability.
func ModelSupportsCapability(model string, capability ModelCapability) bool {
	return CapabilitiesForModel(model).Has(capability)
}

// Has reports whether the profile includes a capability. Common aliases are
// accepted for caller convenience.
func (c ModelCapabilities) Has(capability ModelCapability) bool {
	normalized, ok := ParseModelCapability(string(capability))
	if !ok {
		normalized = capability
	}
	for _, cap := range c.Capabilities {
		if cap == normalized {
			return true
		}
	}
	return false
}

// CapabilityNames returns stable string names for display or JSON-ish outputs.
func (c ModelCapabilities) CapabilityNames() []string {
	names := make([]string, 0, len(c.Capabilities))
	for _, cap := range c.Capabilities {
		names = append(names, string(cap))
	}
	sort.Strings(names)
	return names
}

// ParseModelCapability normalizes config/user-facing capability names.
func ParseModelCapability(value string) (ModelCapability, bool) {
	key := strings.ToLower(strings.TrimSpace(value))
	key = strings.ReplaceAll(key, "-", "_")
	key = strings.ReplaceAll(key, " ", "_")
	switch key {
	case "text", "text_in", "text_input":
		return CapabilityTextInput, true
	case "text_out", "text_output":
		return CapabilityTextOutput, true
	case "tool", "tools", "tool_use", "tool_call", "tool_calls", "function_call", "function_calling", "tool_all":
		return CapabilityToolCall, true
	case "reason", "reasoning", "thinking":
		return CapabilityReasoning, true
	case "vision", "image_understanding":
		return CapabilityVision, true
	case "image", "image_input", "image_in":
		return CapabilityImageInput, true
	case "image_output", "image_out":
		return CapabilityImageOutput, true
	case "image_to_text", "image_text", "captioning", "ocr":
		return CapabilityImageToText, true
	case "text_to_image", "image_generation", "generate_image":
		return CapabilityTextToImage, true
	case "video", "video_input", "video_in":
		return CapabilityVideoInput, true
	case "video_output", "video_out":
		return CapabilityVideoOutput, true
	case "video_to_text", "video_text", "video_understanding":
		return CapabilityVideoToText, true
	case "text_to_video", "video_generation", "generate_video":
		return CapabilityTextToVideo, true
	case "long_context", "longctx", "large_context", "262k", "context_262k":
		return CapabilityLongContext, true
	case "audio", "audio_input", "audio_in":
		return CapabilityAudioInput, true
	case "audio_output", "audio_out":
		return CapabilityAudioOutput, true
	case "audio_to_text", "speech_to_text", "transcription", "transcribe":
		return CapabilityAudioToText, true
	case "text_to_audio", "text_to_speech", "tts", "speech_generation":
		return CapabilityTextToAudio, true
	default:
		return "", false
	}
}

// inferModelCapabilities implements the infer model capabilities operation.
func inferModelCapabilities(model string) ModelCapabilities {
	canonical := ResolveModelAlias(model)
	stripped := StripRoutingPrefix(canonical)
	lower := strings.ToLower(stripped)
	provider := ProviderUnknown
	if meta := MetadataForModel(model); meta != nil {
		provider = meta.Provider
	}

	caps := ModelCapabilities{
		Model:     strings.TrimSpace(model),
		Canonical: stripped,
		Provider:  provider,
		Capabilities: []ModelCapability{
			CapabilityTextInput,
			CapabilityTextOutput,
		},
	}

	switch {
	case isTextToImageModel(lower):
		addCapabilities(&caps, CapabilityTextToImage)
	case isTextToVideoModel(lower):
		addCapabilities(&caps, CapabilityTextToVideo)
	case isAudioToTextModel(lower):
		addCapabilities(&caps, CapabilityAudioToText)
	case isTextToAudioModel(lower):
		addCapabilities(&caps, CapabilityTextToAudio)
	default:
		inferChatCapabilities(&caps, lower)
	}

	if modelNameHasReasoningCapability(lower) {
		addCapabilities(&caps, CapabilityReasoning)
	}

	return finalizeModelCapabilities(caps)
}

// inferChatCapabilities implements the infer chat capabilities operation.
func inferChatCapabilities(caps *ModelCapabilities, lower string) {
	switch {
	case strings.HasPrefix(lower, "claude"):
		addCapabilities(caps, CapabilityToolCall, CapabilityVision)
	case strings.HasPrefix(lower, "gpt-"), strings.HasPrefix(lower, "o1"), strings.HasPrefix(lower, "o3"), strings.HasPrefix(lower, "o4"):
		addCapabilities(caps, CapabilityToolCall)
		if strings.HasPrefix(lower, "gpt-4") || strings.HasPrefix(lower, "gpt-5") || strings.HasPrefix(lower, "o") {
			addCapabilities(caps, CapabilityVision)
		}
	case strings.HasPrefix(lower, "grok"):
		addCapabilities(caps, CapabilityToolCall)
		if strings.Contains(lower, "vision") {
			addCapabilities(caps, CapabilityVision)
		}
	case strings.HasPrefix(lower, "qwen"), strings.HasPrefix(lower, "qwq"), strings.HasPrefix(lower, "kimi"), strings.HasPrefix(lower, "qwopus"), strings.HasPrefix(lower, "deepseek"):
		addCapabilities(caps, CapabilityToolCall)
	}
}

// applyCapabilityRegistration implements the apply capability registration operation.
func applyCapabilityRegistration(caps *ModelCapabilities, registration ModelCapabilityRegistration) {
	if registration.Provider != ProviderUnknown {
		caps.Provider = registration.Provider
	}
	addCapabilities(caps, registration.Capabilities...)
}

// addCapabilities implements the add capabilities operation.
func addCapabilities(caps *ModelCapabilities, capabilities ...ModelCapability) {
	for _, cap := range normalizeCapabilities(capabilities) {
		caps.Capabilities = append(caps.Capabilities, cap)
		switch cap {
		case CapabilityVision:
			caps.Capabilities = append(caps.Capabilities, CapabilityImageInput, CapabilityImageToText)
		case CapabilityImageToText:
			caps.Capabilities = append(caps.Capabilities, CapabilityVision, CapabilityImageInput)
		case CapabilityTextToImage:
			caps.Capabilities = append(caps.Capabilities, CapabilityImageOutput)
		case CapabilityTextToVideo:
			caps.Capabilities = append(caps.Capabilities, CapabilityVideoOutput)
		case CapabilityVideoToText:
			caps.Capabilities = append(caps.Capabilities, CapabilityVideoInput)
		case CapabilityTextToAudio:
			caps.Capabilities = append(caps.Capabilities, CapabilityAudioOutput)
		case CapabilityAudioToText:
			caps.Capabilities = append(caps.Capabilities, CapabilityAudioInput)
		}
	}
}

// normalizeCapabilities implements the normalize capabilities operation.
func normalizeCapabilities(capabilities []ModelCapability) []ModelCapability {
	var normalized []ModelCapability
	for _, cap := range capabilities {
		if parsed, ok := ParseModelCapability(string(cap)); ok {
			normalized = append(normalized, parsed)
		}
	}
	return normalized
}

// finalizeModelCapabilities implements the finalize model capabilities operation.
func finalizeModelCapabilities(caps ModelCapabilities) ModelCapabilities {
	seen := map[ModelCapability]bool{}
	unique := make([]ModelCapability, 0, len(caps.Capabilities))
	for _, cap := range caps.Capabilities {
		if cap == "" || seen[cap] {
			continue
		}
		seen[cap] = true
		unique = append(unique, cap)
	}
	sort.Slice(unique, func(i, j int) bool {
		return unique[i] < unique[j]
	})
	caps.Capabilities = unique
	return caps
}

// lookupRegisteredModelCapabilities implements the lookup registered model capabilities operation.
func lookupRegisteredModelCapabilities(model string) (ModelCapabilityRegistration, bool) {
	registeredModelCapabilities.RLock()
	defer registeredModelCapabilities.RUnlock()
	return lookupModelCapabilityRegistration(registeredModelCapabilities.entries, model)
}

// lookupModelCapabilityRegistration implements the lookup model capability registration operation.
func lookupModelCapabilityRegistration(registrations map[string]ModelCapabilityRegistration, model string) (ModelCapabilityRegistration, bool) {
	if len(registrations) == 0 {
		return ModelCapabilityRegistration{}, false
	}
	for _, key := range modelCapabilityKeys(model) {
		if reg, ok := registrations[key]; ok {
			return reg, true
		}
	}
	return ModelCapabilityRegistration{}, false
}

// modelCapabilityKeys implements the model capability keys operation.
func modelCapabilityKeys(model string) []string {
	canonical := ResolveModelAlias(model)
	stripped := StripRoutingPrefix(canonical)
	keys := []string{
		modelCapabilityKey(model),
		modelCapabilityKey(canonical),
		modelCapabilityKey(stripped),
	}
	seen := map[string]bool{}
	var result []string
	for _, key := range keys {
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, key)
	}
	return result
}

// modelCapabilityKey implements the model capability key operation.
func modelCapabilityKey(model string) string {
	return strings.ToLower(strings.TrimSpace(model))
}

// modelNameHasReasoningCapability implements the model name has reasoning capability operation.
func modelNameHasReasoningCapability(lower string) bool {
	if strings.HasPrefix(lower, "o1") ||
		strings.HasPrefix(lower, "o3") ||
		strings.HasPrefix(lower, "o4") ||
		strings.HasPrefix(lower, "gpt-5") {
		return true
	}
	if lower == "grok-3-mini" || lower == "deepseek-reasoner" || lower == "deepseek-chat" {
		return true
	}
	return strings.HasPrefix(lower, "qwen-qwq") ||
		strings.HasPrefix(lower, "qwq") ||
		strings.Contains(lower, "qwen3") ||
		strings.Contains(lower, "qwen-3") ||
		strings.Contains(lower, "qwopus3") ||
		strings.Contains(lower, "qwopus-3") ||
		strings.Contains(lower, "thinking") ||
		strings.Contains(lower, "reasoning")
}

// isTextToImageModel implements the is text to image model operation.
func isTextToImageModel(lower string) bool {
	return strings.HasPrefix(lower, "gpt-image") ||
		strings.HasPrefix(lower, "dall-e") ||
		strings.Contains(lower, "imagen")
}

// isTextToVideoModel implements the is text to video model operation.
func isTextToVideoModel(lower string) bool {
	return strings.HasPrefix(lower, "sora") ||
		strings.Contains(lower, "text-to-video") ||
		strings.HasPrefix(lower, "veo")
}

// isTextToAudioModel implements the is text to audio model operation.
func isTextToAudioModel(lower string) bool {
	return strings.HasPrefix(lower, "tts") ||
		strings.Contains(lower, "text-to-speech") ||
		strings.Contains(lower, "audio")
}

// isAudioToTextModel implements the is audio to text model operation.
func isAudioToTextModel(lower string) bool {
	return strings.HasPrefix(lower, "whisper") ||
		strings.Contains(lower, "transcribe") ||
		strings.Contains(lower, "speech-to-text")
}
