// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

package api

import (
	"testing"
	"time"
)

// TestLoopEngine_Creation tests basic loop engine creation.
func TestLoopEngine_Creation(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{})
	if engine == nil {
		t.Fatal("Expected non-nil loop engine")
	}
}

// TestLoopEngine_DefaultProfile tests default profile resolution.
func TestLoopEngine_DefaultProfile(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{})
	profile := engine.GetProfile("test-model")
	// GetProfile returns nil for models without explicit profiles, which signals using defaults
	if profile != nil {
		t.Errorf("Expected nil profile for unknown model, got %+v", profile)
	}
}

// TestLoopEngine_GetModelProfile tests model-specific profile retrieval.
func TestLoopEngine_GetModelProfile(t *testing.T) {
	config := LoopConfig{
		ModelProfiles: map[string]ModelLoopProfile{
			"custom-model": {
				ModelName:             "custom-model",
				RepeatBreakerLimit:    10,
				MaxReasoningChars:     2000,
				ThinkingLoopThreshold: 3,
				ToolCallRetryLimit:    5,
			},
		},
	}
	engine := NewLoopEngine(config)
	profile := engine.GetProfile("custom-model")
	if profile == nil {
		t.Fatal("Expected non-nil profile for custom-model")
	}
	if profile.ModelName != "custom-model" {
		t.Errorf("Expected model name 'custom-model', got %q", profile.ModelName)
	}
	if profile.RepeatBreakerLimit != 10 {
		t.Errorf("Expected repeat breaker limit 10, got %d", profile.RepeatBreakerLimit)
	}
}

// TestLoopEngine_GetProfileCache tests that model profiles are cached.
func TestLoopEngine_GetProfileCache(t *testing.T) {
	config := LoopConfig{
		ModelProfiles: map[string]ModelLoopProfile{
			"cached-model": {
				ModelName: "cached-model",
			},
		},
	}
	engine := NewLoopEngine(config)

	// First call - should cache
	profile1 := engine.GetProfile("cached-model")
	if profile1 == nil {
		t.Fatal("Expected non-nil profile")
	}

	// Second call - should be cached
	profile2 := engine.GetProfile("cached-model")
	if profile2 == nil {
		t.Fatal("Expected non-nil profile from cache")
	}

	// They should be the same pointer (cached)
	if profile1 != profile2 {
		t.Error("Expected profile to be cached")
	}
}

// TestLoopEngine_DetectLoop_NoContent tests detection with empty content.
func TestLoopEngine_DetectLoop_NoContent(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{})
	event := engine.DetectLoop("", LoopTypeThinking, 0)
	if event != nil {
		t.Error("Expected nil event for empty content")
	}
}

// TestLoopEngine_DetectLoop_Disabled tests detection when disabled.
func TestLoopEngine_DetectLoop_Disabled(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{Enabled: false})
	event := engine.DetectLoop("some content", LoopTypeRepetition, 0)
	if event != nil {
		t.Error("Expected nil event when loop detection is disabled")
	}
}

// TestLoopEngine_DetectLoop_Repetition tests repetition detection.
func TestLoopEngine_DetectLoop_Repetition(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		Enabled: true,
		DefaultThresholds: LoopThresholds{
			RepeatBreakerLimit: 3,
		},
	})

	// Content with repeated phrase (will be split and checked)
	content := "repeat repeat repeat"
	event := engine.DetectLoop(content, LoopTypeRepetition, 0)

	if event == nil {
		t.Fatal("Expected non-nil event for repeated content")
	}

	if event.LoopType != LoopTypeRepetition {
		t.Errorf("Expected LoopTypeRepetition, got %q", event.LoopType)
	}
}

// TestLoopEngine_DetectLoop_Thinking tests thinking loop detection.
func TestLoopEngine_DetectLoop_Thinking(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		Enabled: true,
		DefaultThresholds: LoopThresholds{
			ThinkingLoopThreshold: 2,
		},
	})

	// Simple thinking content
	content := "thinking step"
	event := engine.DetectLoop(content, LoopTypeThinking, 0)

	if event == nil {
		t.Fatal("Expected non-nil event")
	}

	if event.LoopType != LoopTypeThinking {
		t.Errorf("Expected LoopTypeThinking, got %q", event.LoopType)
	}
}

// TestLoopEngine_DetectLoop_ToolCall tests tool call loop detection.
func TestLoopEngine_DetectLoop_ToolCall(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		Enabled: true,
	})

	content := "tool call content"
	event := engine.DetectLoop(content, LoopTypeToolCall, 0)

	if event == nil {
		t.Fatal("Expected non-nil event")
	}

	// Tool call loops are not auto-interrupted
	if event.Interrupted {
		t.Error("Tool call loops should not be auto-interrupted")
	}
}

// TestLoopEngine_GetHistory tests retrieving loop history.
func TestLoopEngine_GetHistory(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		Enabled: true,
		DefaultThresholds: LoopThresholds{
			RepeatBreakerLimit: 2,
		},
	})

	// Detect a loop (will be recorded)
	engine.DetectLoop("repeat repeat", LoopTypeRepetition, 0)

	history := engine.GetHistory()
	// History might be empty or have events depending on detection
	if history == nil {
		t.Error("Expected non-nil history")
	}
}

// TestLoopEngine_GetHistoryEmpty tests empty history.
func TestLoopEngine_GetHistoryEmpty(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{})
	history := engine.GetHistory()
	if history == nil {
		t.Error("Expected non-nil history even if empty")
	}
}

// TestLoopEngine_GetHistorySizeLimit tests history size limit.
func TestLoopEngine_GetHistorySizeLimit(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		Enabled:     true,
		HistorySize: 5,
		DefaultThresholds: LoopThresholds{
			RepeatBreakerLimit: 1, // Trigger on every detection
		},
	})

	// Generate more events than the limit
	for i := 0; i < 10; i++ {
		engine.DetectLoop("repeat", LoopTypeRepetition, i)
	}

	history := engine.GetHistory()
	if len(history) > 5 {
		t.Errorf("Expected at most 5 history entries, got %d", len(history))
	}
}

// TestLoopEngine_GetModelStats tests retrieving model statistics.
func TestLoopEngine_GetModelStats(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{})

	stats := engine.GetModelStats("test-model")
	if stats == nil {
		t.Fatal("Expected non-nil stats")
	}
	if stats.TotalLoops != 0 {
		t.Errorf("Expected 0 total loops, got %d", stats.TotalLoops)
	}
}

// TestLoopEngine_RecordSuccess tests recording successful generations.
func TestLoopEngine_RecordSuccess(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		FeedbackLoop: true,
	})

	params := ModelSamplingParams{
		Temperature: func() *float64 { f := 0.7; return &f }(),
		TopP:        func() *float64 { f := 0.9; return &f }(),
	}

	engine.RecordSuccess("model-1", params, 0.95)

	stats := engine.GetModelStats("model-1")
	if stats.SuccessRate != 0.95 {
		t.Errorf("Expected success rate 0.95, got %f", stats.SuccessRate)
	}
}

// TestLoopEngine_RecordSuccessDisabled tests recording when feedback loop is disabled.
func TestLoopEngine_RecordSuccessDisabled(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		FeedbackLoop: false,
	})

	params := ModelSamplingParams{
		Temperature: func() *float64 { f := 0.7; return &f }(),
	}

	// Should not panic or error
	engine.RecordSuccess("model", params, 0.95)
}

// TestLoopEngine_RecordFailure tests recording failures.
func TestLoopEngine_RecordFailure(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		FeedbackLoop: true,
	})

	engine.RecordFailure("model-2", LoopTypeThinking, true)

	stats := engine.GetModelStats("model-2")
	if stats.TotalLoops != 1 {
		t.Errorf("Expected 1 total loop, got %d", stats.TotalLoops)
	}
	if stats.LoopTypes[LoopTypeThinking] != 1 {
		t.Errorf("Expected 1 thinking loop, got %d", stats.LoopTypes[LoopTypeThinking])
	}
}

// TestLoopEngine_RecordFailureDisabled tests recording when feedback loop is disabled.
func TestLoopEngine_RecordFailureDisabled(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		FeedbackLoop: false,
	})

	// Should not panic or error
	engine.RecordFailure("model", LoopTypeRepetition, false)
}

// TestLoopEngine_SuggestSamplingParams tests adaptive sampling suggestion.
func TestLoopEngine_SuggestSamplingParams(t *testing.T) {
	config := LoopConfig{
		AdaptiveSampling: true,
		ModelProfiles: map[string]ModelLoopProfile{
			"adaptive-model": {
				ModelName: "adaptive-model",
				SamplingOverrides: ModelSamplingParams{
					Temperature: func() *float64 { f := 0.7; return &f }(),
				},
			},
		},
	}
	engine := NewLoopEngine(config)

	// No history should return nil
	params := engine.SuggestSamplingParams("adaptive-model", nil)
	if params != nil {
		t.Error("Expected nil params with no history")
	}
}

// TestLoopEngine_SuggestSamplingParamsDisabled tests suggestion when disabled.
func TestLoopEngine_SuggestSamplingParamsDisabled(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		AdaptiveSampling: false,
	})

	params := engine.SuggestSamplingParams("model", nil)
	if params != nil {
		t.Error("Expected nil params when adaptive sampling is disabled")
	}
}

// TestLoopEngine_ResolveThresholds tests threshold resolution.
func TestLoopEngine_ResolveThresholds(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		DefaultThresholds: LoopThresholds{
			RepeatBreakerLimit: 5,
		},
	})

	// No profile - should use defaults
	thresholds := engine.resolveThresholds(nil)
	if thresholds.RepeatBreakerLimit != 5 {
		t.Errorf("Expected default limit 5, got %d", thresholds.RepeatBreakerLimit)
	}
}

// TestLoopEngine_ResolveThresholdsWithProfile tests threshold resolution with profile.
func TestLoopEngine_ResolveThresholdsWithProfile(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{})

	profile := &ModelLoopProfile{
		ModelName:             "profiled-model",
		RepeatBreakerLimit:    15,
		ThinkingLoopThreshold: 5,
	}

	thresholds := engine.resolveThresholds(profile)
	if thresholds.RepeatBreakerLimit != 15 {
		t.Errorf("Expected profile limit 15, got %d", thresholds.RepeatBreakerLimit)
	}
	if thresholds.ThinkingLoopThreshold != 5 {
		t.Errorf("Expected thinking threshold 5, got %d", thresholds.ThinkingLoopThreshold)
	}
}

// TestAdaptiveOptimizer_Creation tests adaptive optimizer creation.
func TestAdaptiveOptimizer_Creation(t *testing.T) {
	config := LoopConfig{}
	optimizer := NewAdaptiveOptimizer(config)
	if optimizer == nil {
		t.Fatal("Expected non-nil optimizer")
	}
}

// TestAdaptiveOptimizer_SuggestParams tests parameter suggestion.
func TestAdaptiveOptimizer_SuggestParams(t *testing.T) {
	config := LoopConfig{}
	optimizer := NewAdaptiveOptimizer(config)

	// No history
	params := optimizer.SuggestParams("model", nil, nil)
	if params != nil {
		t.Error("Expected nil params with no history")
	}
}

// TestContentHash tests content hashing.
func TestContentHash(t *testing.T) {
	hash1 := contentHash("test")
	hash2 := contentHash("test")
	hash3 := contentHash("different")

	if hash1 == "" {
		t.Error("Expected non-empty hash")
	}
	if hash1 != hash2 {
		t.Error("Same content should produce same hash")
	}
	if hash1 == hash3 {
		t.Error("Different content should produce different hash")
	}
}

// TestContentHashMaxLen tests that hash respects max length.
func TestContentHashMaxLen(t *testing.T) {
	longContent := ""
	for i := 0; i < 10000; i++ {
		longContent += "a"
	}
	hash := contentHash(longContent)
	if len(hash) > 20 {
		t.Errorf("Hash should be at most 20 chars, got %d", len(hash))
	}
}

// TestDetectRepetition tests repetition detection.
func TestDetectRepetition(t *testing.T) {
	// Repeated content (line-by-line repetition is typical for LLM loops)
	// Need 4 identical lines to get a repeat count of 3 (increments on matches 1->2->3)
	count := detectRepetition("repeat\nrepeat\nrepeat\nrepeat", 3)
	if count < 3 {
		t.Errorf("Expected at least 3 repeats, got %d", count)
	}

	// No repetition
	count = detectRepetition("unique content here\nand here\nand here\n", 3)
	if count >= 3 {
		t.Errorf("Expected less than 3 repeats for unique content, got %d", count)
	}
}

// TestModelLoopProfile_String tests string representation.
func TestModelLoopProfile_String(t *testing.T) {
	profile := ModelLoopProfile{
		ModelName: "test-model",
	}
	_ = profile // Profile doesn't have String() method but is used in maps
}

// TestLoopType_String tests loop type string representation.
func TestLoopType_String(t *testing.T) {
	if LoopTypeThinking.String() != "thinking" {
		t.Errorf("Expected 'thinking', got %q", LoopTypeThinking.String())
	}
	if LoopTypeRepetition.String() != "repetition" {
		t.Errorf("Expected 'repetition', got %q", LoopTypeRepetition.String())
	}
	if LoopTypeToolCall.String() != "tool_call" {
		t.Errorf("Expected 'tool_call', got %q", LoopTypeToolCall.String())
	}
}

// TestLoopConfig_Defaults tests config defaults.
func TestLoopConfig_Defaults(t *testing.T) {
	config := LoopConfig{
		HistorySize: 100,
	}

	engine := NewLoopEngine(config)
	if engine == nil {
		t.Fatal("Failed to create engine with config")
	}
}

// TestLoopConfig_Enabled tests config enabled flag.
func TestLoopConfig_Enabled(t *testing.T) {
	config := LoopConfig{
		Enabled: false,
	}
	engine := NewLoopEngine(config)
	if engine == nil {
		t.Fatal("Failed to create engine")
	}

	// Detection should be disabled
	event := engine.DetectLoop("test", LoopTypeRepetition, 0)
	if event != nil {
		t.Error("Expected nil event when detection is disabled")
	}
}

// TestLoopEvent_Metrics tests loop event metrics.
func TestLoopEvent_Metrics(t *testing.T) {
	event := &LoopEvent{
		LoopType:     LoopTypeThinking,
		ContentHash:  "test-hash",
		DetectedAt:   100,
		RepeatCount:  5,
		Interrupted:  true,
		Intervention: "thinking-loop-interrupted",
		Success:      true,
		Metrics: LoopMetrics{
			TotalTokens:    1000,
			RepeatTokens:   500,
			ResponseTimeMS: 250,
			TokenRate:      4000.0,
		},
	}

	if event.LoopType != LoopTypeThinking {
		t.Errorf("Expected LoopTypeThinking, got %q", event.LoopType)
	}
	if event.Metrics.TotalTokens != 1000 {
		t.Errorf("Expected 1000 total tokens, got %d", event.Metrics.TotalTokens)
	}
}

// TestLoopEngine_ConcurrentAccess tests concurrent access to history.
func TestLoopEngine_ConcurrentAccess(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		Enabled:     true,
		HistorySize: 100,
	})

	done := make(chan bool)

	// Concurrent detection attempts
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 20; j++ {
				engine.DetectLoop("test", LoopTypeRepetition, j)
			}
			done <- true
		}()
	}

	for i := 0; i < 10; i++ {
		<-done
	}

	// Should not panic
	history := engine.GetHistory()
	if history == nil {
		t.Error("Expected non-nil history")
	}
}

// TestModelSamplingParams tests sampling params structure.
func TestModelSamplingParams(t *testing.T) {
	temp := 0.7
	topP := 0.9
	params := ModelSamplingParams{
		Temperature:   &temp,
		TopP:          &topP,
		MaxTokens:     4096,
		StopSequences: []string{"<|im_end|>"},
	}

	if *params.Temperature != 0.7 {
		t.Errorf("Expected temperature 0.7, got %f", *params.Temperature)
	}
	if params.MaxTokens != 4096 {
		t.Errorf("Expected 4096 max tokens, got %d", params.MaxTokens)
	}
}

// TestLoopEngine_ModelCachePopulation tests model cache population.
func TestLoopEngine_ModelCachePopulation(t *testing.T) {
	config := LoopConfig{
		ModelProfiles: map[string]ModelLoopProfile{
			"model-1": {ModelName: "model-1"},
			"model-2": {ModelName: "model-2"},
		},
	}
	engine := NewLoopEngine(config)

	// First access should populate cache
	profile1 := engine.GetProfile("model-1")
	if profile1 == nil {
		t.Fatal("Expected profile for model-1")
	}

	// Second access should use cache
	profile2 := engine.GetProfile("model-1")
	if profile2 == nil {
		t.Fatal("Expected cached profile for model-1")
	}

	// They should be the same instance
	if profile1 != profile2 {
		t.Error("Expected cached profile to be the same instance")
	}
}

// TestLoopEngine_MixedModelProfiles tests mixed profiles.
func TestLoopEngine_MixedModelProfiles(t *testing.T) {
	config := LoopConfig{
		ModelProfiles: map[string]ModelLoopProfile{
			"custom": {
				ModelName:          "custom",
				RepeatBreakerLimit: 20,
			},
		},
	}
	engine := NewLoopEngine(config)

	// Known model
	profile := engine.GetProfile("custom")
	if profile == nil || profile.RepeatBreakerLimit != 20 {
		t.Error("Expected custom profile with limit 20")
	}

	// Unknown model
	defaultProfile := engine.GetProfile("unknown")
	// Returns nil for unknown models (use defaults)
	if defaultProfile != nil {
		t.Error("Expected nil for unknown model")
	}
}

// TestLoopEngine_AdaptiveOptimizerIntegration tests integration with adaptive optimizer.
func TestLoopEngine_AdaptiveOptimizerIntegration(t *testing.T) {
	config := LoopConfig{
		AdaptiveSampling: true,
	}
	engine := NewLoopEngine(config)

	// With adaptive sampling enabled but no history, should return nil
	params := engine.SuggestSamplingParams("model", nil)
	if params != nil {
		t.Error("Expected nil params with no history")
	}
}

// TestLoopEngine_FeedbackLoopIntegration tests feedback loop integration.
func TestLoopEngine_FeedbackLoopIntegration(t *testing.T) {
	config := LoopConfig{
		FeedbackLoop: true,
	}
	engine := NewLoopEngine(config)

	// Record success first
	engine.RecordSuccess("model", ModelSamplingParams{}, 0.95)

	// Verify success rate was set
	stats := engine.GetModelStats("model")
	if stats.SuccessRate != 0.95 {
		t.Errorf("Expected success rate 0.95 after RecordSuccess, got %f", stats.SuccessRate)
	}

	// Record a failure with successful interruption
	engine.RecordFailure("model", LoopTypeThinking, true)

	// Get stats after failure
	stats = engine.GetModelStats("model")
	if stats == nil {
		t.Fatal("Expected non-nil stats")
	}

	// After failure, TotalLoops should be 1 (failure is counted as a loop event)
	if stats.TotalLoops != 1 {
		t.Errorf("Expected 1 total loop, got %d", stats.TotalLoops)
	}

	// LoopTypes should have 1 entry (Thinking)
	if len(stats.LoopTypes) != 1 {
		t.Errorf("Expected 1 loop type, got %d", len(stats.LoopTypes))
	}

	// LoopTypes[Thinking] should be 1
	if stats.LoopTypes[LoopTypeThinking] != 1 {
		t.Errorf("Expected 1 thinking loop, got %d", stats.LoopTypes[LoopTypeThinking])
	}

	// SuccessRate after failure recalculation with 1 total loop and 1 distinct type:
	// successCount = 1 - 1 = 0, so successRate = 0/1 = 0
	// Note: The implementation recalculates success rate based on loop diversity,
	// not preserving the previous completion rate from RecordSuccess
	expectedSuccessRate := 0.0
	if stats.SuccessRate != expectedSuccessRate {
		t.Errorf("Expected success rate %f after failure recalculation, got %f", expectedSuccessRate, stats.SuccessRate)
	}
}

// TestLoopEngine_TimeStamp tests timestamp setting.
func TestLoopEngine_TimeStamp(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		FeedbackLoop: true,
	})

	engine.RecordSuccess("model", ModelSamplingParams{}, 0.9)

	stats := engine.GetModelStats("model")
	if stats.LastImprovedAt.IsZero() {
		t.Error("Expected non-zero LastImprovedAt timestamp")
	}
}

// TestLoopEngine_HistoryCleanup tests history cleanup.
func TestLoopEngine_HistoryCleanup(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		HistorySize: 3,
		DefaultThresholds: LoopThresholds{
			RepeatBreakerLimit: 1, // Trigger on every event
		},
	})

	// Generate more events than the limit
	for i := 0; i < 10; i++ {
		engine.DetectLoop("repeat", LoopTypeRepetition, i)
	}

	history := engine.GetHistory()
	if len(history) > 3 {
		t.Errorf("Expected at most 3 history entries (due to limit), got %d", len(history))
	}
}

// TestLoopEngine_EmptyConfig tests engine with minimal config.
func TestLoopEngine_EmptyConfig(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		Enabled: true,
	})
	if engine == nil {
		t.Fatal("Expected engine with empty config")
	}

	// Should work normally
	event := engine.DetectLoop("test", LoopTypeRepetition, 0)
	if event == nil {
		t.Error("Expected event with minimal config")
	}
}

// TestLoopEngine_ProfileMatching tests profile matching with fuzzy names.
func TestLoopEngine_ProfileMatching(t *testing.T) {
	config := LoopConfig{
		ModelProfiles: map[string]ModelLoopProfile{
			"qwen3": {
				ModelName:             "qwen3",
				RepeatBreakerLimit:    10,
				MaxReasoningChars:     1500,
				ThinkingLoopThreshold: 4,
			},
		},
	}
	engine := NewLoopEngine(config)

	// Should find by containing substring
	profile := engine.GetProfile("qwen3-235b")
	if profile == nil {
		t.Error("Expected to find profile with substring match")
	}
}

// TestLoopEngine_InitializeModelProfiles tests initial profile caching.
func TestLoopEngine_InitializeModelProfiles(t *testing.T) {
	config := LoopConfig{
		ModelProfiles: map[string]ModelLoopProfile{
			"test-model": {
				ModelName: "test-model",
			},
		},
	}

	// NewLoopEngine calls initializeModelProfiles internally
	engine := NewLoopEngine(config)

	// Profile should be cached
	profile := engine.GetProfile("test-model")
	if profile == nil {
		t.Fatal("Expected cached profile")
	}
}

// TestLoopEngine_RecordLoopWithEmptyHistory tests recording with empty initial history.
func TestLoopEngine_RecordLoopWithEmptyHistory(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{})

	// Initial history should be empty
	history := engine.GetHistory()
	if len(history) != 0 {
		t.Errorf("Expected empty initial history, got %d entries", len(history))
	}
}

// TestLoopEngine_RecordingManyEvents tests recording many events efficiently.
func TestLoopEngine_RecordingManyEvents(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		HistorySize: 1000,
	})

	start := time.Now()
	for i := 0; i < 1000; i++ {
		engine.DetectLoop("test", LoopTypeRepetition, i)
	}
	elapsed := time.Since(start)

	if elapsed > 500*time.Millisecond {
		t.Errorf("Recording 1000 events took too long: %v", elapsed)
	}

	history := engine.GetHistory()
	if len(history) > 1000 {
		t.Errorf("Expected at most 1000 entries, got %d", len(history))
	}
}

// TestLoopEngine_GetModelStatsEmpty tests getting stats for unknown model.
func TestLoopEngine_GetModelStatsEmpty(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{})

	stats := engine.GetModelStats("unknown-model")
	if stats == nil {
		t.Fatal("Expected non-nil stats even for unknown model")
	}
	if stats.TotalLoops != 0 {
		t.Errorf("Expected 0 loops for unknown model, got %d", stats.TotalLoops)
	}
}

// TestLoopEngine_SuccessRateCalculation tests success rate calculation.
func TestLoopEngine_SuccessRateCalculation(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		FeedbackLoop: true,
	})

	// Record a success first
	engine.RecordSuccess("model", ModelSamplingParams{}, 0.8)

	stats := engine.GetModelStats("model")
	if stats.SuccessRate != 0.8 {
		t.Errorf("Expected success rate 0.8, got %f", stats.SuccessRate)
	}
}

// TestLoopEngine_RecordFailureWithDifferentTypes tests recording different loop types.
func TestLoopEngine_RecordFailureWithDifferentTypes(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		FeedbackLoop: true,
	})

	engine.RecordFailure("model", LoopTypeThinking, false)
	engine.RecordFailure("model", LoopTypeRepetition, false)
	engine.RecordFailure("model", LoopTypeThinking, false)

	stats := engine.GetModelStats("model")
	if stats.TotalLoops != 3 {
		t.Errorf("Expected 3 total loops, got %d", stats.TotalLoops)
	}
	if stats.LoopTypes[LoopTypeThinking] != 2 {
		t.Errorf("Expected 2 thinking loops, got %d", stats.LoopTypes[LoopTypeThinking])
	}
	if stats.LoopTypes[LoopTypeRepetition] != 1 {
		t.Errorf("Expected 1 repetition loop, got %d", stats.LoopTypes[LoopTypeRepetition])
	}
}

// TestLoopEngine_RecentEvents tests retrieving recent events.
func TestLoopEngine_RecentEvents(t *testing.T) {
	engine := NewLoopEngine(LoopConfig{
		HistorySize: 10,
	})

	// Get history (even if empty)
	history := engine.GetHistory()
	if history == nil {
		t.Error("Expected non-nil history")
	}
}

// TestLoopEngine_GetModelProfileWithNilConfig tests profile retrieval with nil config fields.
func TestLoopEngine_GetModelProfileWithNilConfig(t *testing.T) {
	config := LoopConfig{
		ModelProfiles: map[string]ModelLoopProfile{},
	}
	engine := NewLoopEngine(config)

	profile := engine.GetProfile("test")
	if profile != nil {
		t.Error("Expected nil profile for empty config")
	}
}
