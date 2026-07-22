// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

package api

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"strings"
	"sync"
	"time"
)

// ============================================================================
// Loop Engineering: Adaptive vLLM Optimization System
//
// This package implements a self-adapting loop engineering framework that
// optimizes code generation quality by:
//  1. Detecting and preventing model-specific loop patterns (thinking loops,
//     repetition loops, tool-call loops, reasoning loops)
//  2. Adapting sampling parameters based on model characteristics and history
//  3. Learning from successful completions to improve future generations
//  4. Providing feedback-driven optimization for coding tasks
//
// The system is model-aware, provider-aware, and task-adaptive.
// ============================================================================

// ============================================================================
// Loop Detection Types
// ============================================================================

// LoopType identifies the kind of loop pattern detected in model output.
type LoopType string

const (
	LoopTypeThinking   LoopType = "thinking"    // Repeated thinking/reasoning content
	LoopTypeRepetition LoopType = "repetition"  // Repetitive text output
	LoopTypeToolCall   LoopType = "tool_call"   // Repeated tool call patterns
	LoopTypeReasoning  LoopType = "reasoning"   // Circular reasoning patterns
	LoopTypeCodeGen    LoopType = "code_gen"    // Stalled code generation
	LoopTypeSelfRefine LoopType = "self_refine" // Repeated self-refinement without progress
	LoopTypeMultiTurn  LoopType = "multi_turn"  // Multi-turn conversation loops
	LoopTypeUnknown    LoopType = "unknown"     // Unclassified loop pattern
)

// String returns the string representation of the loop type.
func (l LoopType) String() string {
	return string(l)
}

// ============================================================================
// Loop Configuration
// ============================================================================

// LoopConfig defines the configuration for loop detection and prevention.
type LoopConfig struct {
	// Enabled controls whether loop detection is active.
	Enabled bool

	// Model-specific override profiles.
	ModelProfiles map[string]ModelLoopProfile

	// Default thresholds used when no model-specific profile exists.
	DefaultThresholds LoopThresholds

	// FeedbackLoop enables learning from successful/failed generations.
	FeedbackLoop bool

	// AdaptiveSampling enables dynamic parameter adjustment based on loop history.
	AdaptiveSampling bool

	// Logging controls debug logging of loop detection events.
	Logging bool

	// HistorySize is the maximum number of history entries to retain.
	HistorySize int
}

// ModelLoopProfile defines loop detection parameters specific to a model.
type ModelLoopProfile struct {
	// ModelName is the model identifier (e.g., "qwen3-235b", "glm-4").
	ModelName string

	// RepeatBreakerLimit is the number of repeated chunks before triggering.
	RepeatBreakerLimit int

	// MinCharsBeforeRepeatCheck is the minimum content length before checking.
	MinCharsBeforeRepeatCheck int

	// MaxReasoningChars is the maximum allowed reasoning content length.
	MaxReasoningChars int

	// ThinkingLoopThreshold is the number of identical reasoning steps allowed.
	ThinkingLoopThreshold int

	// ToolCallRetryLimit is the max repeated tool calls before interrupt.
	ToolCallRetryLimit int

	// AdaptiveTemperatureRange is the range for temperature adaptation.
	AdaptiveTemperatureRange [2]float64

	// AdaptiveTopPRange is the range for top_p adaptation.
	AdaptiveTopPRange [2]float64

	// StopSequences are model-specific stop sequences.
	StopSequences []string

	// SamplingOverrides are model-specific sampling parameter defaults.
	SamplingOverrides ModelSamplingParams
}

// LoopThresholds defines the default thresholds for loop detection.
type LoopThresholds struct {
	// RepeatBreakerLimit is the number of repeated chunks before triggering.
	RepeatBreakerLimit int

	// MinCharsBeforeRepeatCheck is the minimum content length before checking.
	MinCharsBeforeRepeatCheck int

	// MaxReasoningChars is the maximum allowed reasoning content length.
	MaxReasoningChars int

	// ThinkingLoopThreshold is the number of identical reasoning steps allowed.
	ThinkingLoopThreshold int

	// ToolCallRetryLimit is the max repeated tool calls before interrupt.
	ToolCallRetryLimit int

	// AdaptiveTemperatureRange is the range for temperature adaptation.
	AdaptiveTemperatureRange [2]float64

	// AdaptiveTopPRange is the range for top_p adaptation.
	AdaptiveTopPRange [2]float64
}

// ModelSamplingParams defines sampling parameters for adaptive optimization.
type ModelSamplingParams struct {
	Temperature       *float64
	TopP              *float64
	FrequencyPenalty  *float64
	PresencePenalty   *float64
	MaxTokens         int
	StopSequences     []string
	RepetitionPenalty *float64
}

// ============================================================================
// Loop History and Feedback
// ============================================================================

// LoopEvent records a loop detection event for learning and analysis.
type LoopEvent struct {
	Timestamp    time.Time   `json:"timestamp"`
	LoopType     LoopType    `json:"loop_type"`
	ModelID      string      `json:"model_id"`
	DetectedAt   int         `json:"detected_at"` // Position in stream
	RepeatCount  int         `json:"repeat_count"`
	ContentHash  string      `json:"content_hash"`
	Interrupted  bool        `json:"interrupted"`
	Intervention string      `json:"intervention"`
	Success      bool        `json:"success"`  // Was the interruption successful?
	Feedback     string      `json:"feedback"` // Post-intervention feedback
	Metrics      LoopMetrics `json:"metrics"`
}

// LoopMetrics captures quantitative metrics about a loop event.
type LoopMetrics struct {
	TotalTokens    int     `json:"total_tokens"`
	RepeatTokens   int     `json:"repeat_tokens"`
	ResponseTimeMS int64   `json:"response_time_ms"`
	TokenRate      float64 `json:"token_rate"`      // tokens per second
	CompletionRate float64 `json:"completion_rate"` // 0-1 scale of completion quality
}

// LoopHistory tracks loop events for adaptive learning.
type LoopHistory struct {
	mu          sync.RWMutex
	events      []LoopEvent
	historySize int
	modelStats  map[string]*ModelLoopStats
}

// ModelLoopStats tracks loop statistics for a specific model.
type ModelLoopStats struct {
	TotalLoops         int                 `json:"total_loops"`
	LoopTypes          map[LoopType]int    `json:"loop_types"`
	SuccessRate        float64             `json:"success_rate"` // Interruption success rate
	AvgResponseTimeMS  int64               `json:"avg_response_time_ms"`
	BestSamplingParams ModelSamplingParams `json:"best_sampling_params"`
	LastImprovedAt     time.Time           `json:"last_improved_at"`
}

// ============================================================================
// Loop Engineering Engine
// ============================================================================

// LoopEngine is the main engine for adaptive loop detection and prevention.
type LoopEngine struct {
	config      LoopConfig
	history     *LoopHistory
	modelCache  map[string]*ModelLoopProfile
	adaptive    *AdaptiveOptimizer
	initialized bool
}

// NewLoopEngine creates a new loop engineering engine with the given configuration.
func NewLoopEngine(config LoopConfig) *LoopEngine {
	if config.HistorySize <= 0 {
		config.HistorySize = 100
	}
	if config.DefaultThresholds.RepeatBreakerLimit <= 0 {
		config.DefaultThresholds.RepeatBreakerLimit = vLLMRepeatBreakerLimit
	}

	engine := &LoopEngine{
		config: config,
		history: &LoopHistory{
			events:      make([]LoopEvent, 0, config.HistorySize),
			historySize: config.HistorySize,
			modelStats:  make(map[string]*ModelLoopStats),
		},
		modelCache: make(map[string]*ModelLoopProfile),
		adaptive:   NewAdaptiveOptimizer(config),
	}

	// Pre-compute model profiles for faster lookup
	engine.initializeModelProfiles()

	log.Printf("[loop-engine] initialized: enabled=%v, history_size=%d, adaptive=%v, feedback=%v",
		config.Enabled, config.HistorySize, config.AdaptiveSampling, config.FeedbackLoop)

	return engine
}

// initializeModelProfiles pre-computes and caches model-specific profiles.
func (e *LoopEngine) initializeModelProfiles() {
	for _, profile := range e.config.ModelProfiles {
		e.modelCache[profile.ModelName] = &profile
		// Also cache by normalized name
		e.modelCache[strings.ToLower(strings.TrimSpace(profile.ModelName))] = &profile
	}
}

// GetProfile returns the model-specific loop profile, or defaults if none exists.
func (e *LoopEngine) GetProfile(modelID string) *ModelLoopProfile {
	if modelID == "" {
		return nil
	}

	// Check cache first
	if profile, ok := e.modelCache[modelID]; ok {
		return profile
	}

	// Normalize and search
	normalized := strings.ToLower(strings.TrimSpace(modelID))
	for _, profile := range e.config.ModelProfiles {
		if strings.Contains(normalized, profile.ModelName) ||
			strings.Contains(profile.ModelName, normalized) {
			e.modelCache[modelID] = &profile
			return &profile
		}
	}

	// Return nil to signal use of defaults
	return nil
}

// DetectLoop analyzes streaming content for loop patterns.
func (e *LoopEngine) DetectLoop(content string, loopType LoopType, position int) *LoopEvent {
	if !e.config.Enabled || content == "" {
		return nil
	}

	profile := e.GetProfile("") // Use defaults for now
	thresholds := e.resolveThresholds(profile)

	event := &LoopEvent{
		Timestamp:   time.Now(),
		LoopType:    loopType,
		ContentHash: contentHash(content),
		DetectedAt:  position,
	}

	switch loopType {
	case LoopTypeThinking, LoopTypeReasoning:
		event.RepeatCount = detectRepetition(content, thresholds.ThinkingLoopThreshold)
		event.Interrupted = event.RepeatCount >= thresholds.ThinkingLoopThreshold
		if event.Interrupted {
			event.Intervention = "thinking-loop-interrupted"
		}

	case LoopTypeRepetition:
		event.RepeatCount = detectRepetition(content, thresholds.RepeatBreakerLimit)
		event.Interrupted = event.RepeatCount >= thresholds.RepeatBreakerLimit
		if event.Interrupted {
			event.Intervention = "repetition-interrupted"
		}

	case LoopTypeToolCall:
		// Tool call loop detection is handled separately in the tool parser
		event.Interrupted = false
	}

	if event.Interrupted {
		e.history.recordEvent(event)
		log.Printf("[loop-engine] loop detected: type=%s, model=%s, repeats=%d, position=%d",
			loopType, "", event.RepeatCount, position)
	}

	return event
}

// ResolveThresholds returns the effective thresholds for loop detection.
func (e *LoopEngine) resolveThresholds(profile *ModelLoopProfile) LoopThresholds {
	if profile == nil {
		return e.config.DefaultThresholds
	}

	return LoopThresholds{
		RepeatBreakerLimit:        profile.RepeatBreakerLimit,
		MinCharsBeforeRepeatCheck: profile.MinCharsBeforeRepeatCheck,
		MaxReasoningChars:         profile.MaxReasoningChars,
		ThinkingLoopThreshold:     profile.ThinkingLoopThreshold,
		ToolCallRetryLimit:        profile.ToolCallRetryLimit,
		AdaptiveTemperatureRange:  profile.AdaptiveTemperatureRange,
		AdaptiveTopPRange:         profile.AdaptiveTopPRange,
	}
}

// SuggestSamplingParams returns adaptive sampling parameters based on loop history.
func (e *LoopEngine) SuggestSamplingParams(modelID string, loopHistory []LoopEvent) *ModelSamplingParams {
	if !e.config.AdaptiveSampling {
		return nil
	}

	profile := e.GetProfile(modelID)
	if profile == nil || profile.SamplingOverrides.Temperature == nil {
		return nil
	}

	return e.adaptive.SuggestParams(modelID, loopHistory, profile)
}

// RecordSuccess records a successful generation for adaptive learning.
func (e *LoopEngine) RecordSuccess(modelID string, params ModelSamplingParams, completionRate float64) {
	if !e.config.FeedbackLoop {
		return
	}

	e.history.mu.Lock()
	defer e.history.mu.Unlock()

	stats := e.history.getOrCreateStats(modelID)
	stats.LastImprovedAt = time.Now()

	// Update best params if completion rate is better
	if completionRate > stats.SuccessRate {
		stats.BestSamplingParams = params
		stats.SuccessRate = completionRate
	}
}

// RecordFailure records a failed generation (loop detected) for learning.
func (e *LoopEngine) RecordFailure(modelID string, loopType LoopType, success bool) {
	if !e.config.FeedbackLoop {
		return
	}

	e.history.mu.Lock()
	defer e.history.mu.Unlock()

	stats := e.history.getOrCreateStats(modelID)
	stats.TotalLoops++

	if stats.LoopTypes == nil {
		stats.LoopTypes = make(map[LoopType]int)
	}
	stats.LoopTypes[loopType]++

	if success {
		// Success rate is inverse of loops that weren't interrupted successfully
		successCount := stats.TotalLoops - len(stats.LoopTypes)
		if stats.TotalLoops > 0 {
			stats.SuccessRate = float64(successCount) / float64(stats.TotalLoops)
		}
	}

	e.history.cleanup()
}

// GetHistory returns the loop history for analysis.
func (e *LoopEngine) GetHistory() []LoopEvent {
	e.history.mu.RLock()
	defer e.history.mu.RUnlock()

	return e.history.events
}

// GetModelStats returns statistics for a specific model.
func (e *LoopEngine) GetModelStats(modelID string) *ModelLoopStats {
	e.history.mu.RLock()
	defer e.history.mu.RUnlock()

	stats := e.history.modelStats[modelID]
	if stats == nil {
		return &ModelLoopStats{}
	}

	// Return a copy
	copied := *stats
	return &copied
}

// cleanup removes old entries from history.
func (h *LoopHistory) cleanup() {
	if len(h.events) > h.historySize {
		h.events = h.events[len(h.events)-h.historySize:]
	}
}

// getOrCreateStats returns or creates model loop statistics.
func (h *LoopHistory) getOrCreateStats(modelID string) *ModelLoopStats {
	stats, ok := h.modelStats[modelID]
	if !ok {
		stats = &ModelLoopStats{
			LoopTypes: make(map[LoopType]int),
		}
		h.modelStats[modelID] = stats
	}
	return stats
}

// recordEvent adds a loop event to history.
func (h *LoopHistory) recordEvent(event *LoopEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.events = append(h.events, *event)
	if len(h.events) > h.historySize {
		h.events = h.events[1:]
	}
}

// ============================================================================
// Adaptive Optimizer
// ============================================================================

// AdaptiveOptimizer adjusts sampling parameters based on loop history.
type AdaptiveOptimizer struct {
	config      LoopConfig
	adjustments map[string]*ParameterAdjustment
}

// ParameterAdjustment tracks how parameters have been adjusted for a model.
type ParameterAdjustment struct {
	ModelID         string    `json:"model_id"`
	Temperature     float64   `json:"temperature"`
	TopP            float64   `json:"top_p"`
	FrequencyPen    float64   `json:"frequency_penalty"`
	PresencePen     float64   `json:"presence_penalty"`
	LastAdjusted    time.Time `json:"last_adjusted"`
	AdjustmentCount int       `json:"adjustment_count"`
	SuccessCount    int       `json:"success_count"`
}

// NewAdaptiveOptimizer creates a new adaptive optimizer.
func NewAdaptiveOptimizer(config LoopConfig) *AdaptiveOptimizer {
	return &AdaptiveOptimizer{
		config:      config,
		adjustments: make(map[string]*ParameterAdjustment),
	}
}

// SuggestParams returns suggested sampling parameters based on history.
func (ao *AdaptiveOptimizer) SuggestParams(modelID string, history []LoopEvent, profile *ModelLoopProfile) *ModelSamplingParams {
	if len(history) == 0 {
		return nil
	}

	// Get or create adjustment record
	adj, ok := ao.adjustments[modelID]
	if !ok {
		baseTemp := vLLMDefaultTemperature
		if profile != nil && profile.SamplingOverrides.Temperature != nil {
			baseTemp = *profile.SamplingOverrides.Temperature
		}
		baseTopP := vLLMDefaultTopP
		if profile != nil && profile.SamplingOverrides.TopP != nil {
			baseTopP = *profile.SamplingOverrides.TopP
		}

		adj = &ParameterAdjustment{
			ModelID:      modelID,
			Temperature:  baseTemp,
			TopP:         baseTopP,
			LastAdjusted: time.Now(),
		}
		ao.adjustments[modelID] = adj
	}

	// Analyze loop history
	loopCount := 0
	successCount := 0
	for _, event := range history {
		if event.Interrupted {
			loopCount++
			if event.Success {
				successCount++
			}
		}
	}

	if loopCount == 0 {
		return nil // No loops detected, use defaults
	}

	// Adjust parameters based on loop frequency
	loopRate := float64(loopCount) / float64(len(history))
	if loopRate > 0.3 {
		// High loop rate: increase diversity
		adj.Temperature = math.Min(
			adj.Temperature+0.05,
			profile.AdaptiveTemperatureRange[1],
		)
		adj.TopP = math.Min(
			adj.TopP+0.05,
			profile.AdaptiveTopPRange[1],
		)
		adj.FrequencyPen += 0.05
		adj.PresencePen += 0.03
	} else if successCount > int(float64(loopCount)*0.5) {
		// Mostly successful: fine-tune
		if loopRate > 0.1 {
			adj.Temperature = math.Max(
				adj.Temperature-0.02,
				profile.AdaptiveTemperatureRange[0],
			)
		}
	}

	adj.LastAdjusted = time.Now()
	adj.AdjustmentCount++
	if successCount > adj.SuccessCount {
		adj.SuccessCount = successCount
	}

	return &ModelSamplingParams{
		Temperature:      &adj.Temperature,
		TopP:             &adj.TopP,
		FrequencyPenalty: &adj.FrequencyPen,
		PresencePenalty:  &adj.PresencePen,
	}
}

// ============================================================================
// Content Analysis Helpers
// ============================================================================

// detectRepetition counts the number of repeated content chunks.
func detectRepetition(content string, threshold int) int {
	if len(content) < 10 {
		return 0
	}

	// Split into chunks for comparison
	chunks := splitIntoChunks(content)
	if len(chunks) < 2 {
		return 0
	}

	repeatCount := 0
	for i := 1; i < len(chunks); i++ {
		if strings.EqualFold(chunks[i], chunks[i-1]) {
			repeatCount++
			if repeatCount >= threshold {
				return repeatCount
			}
		} else {
			repeatCount = 0 // Reset on non-repeated chunk
		}
	}

	return repeatCount
}

// splitIntoChunks splits content into comparable chunks.
func splitIntoChunks(content string) []string {
	// Split by sentences or lines
	lines := strings.Split(content, "\n")
	if len(lines) <= 1 {
		return []string{content}
	}

	// Return last 5 lines for comparison
	start := len(lines) - 5
	if start < 0 {
		start = 0
	}
	return lines[start:]
}

// contentHash generates a hash of the content for comparison.
func contentHash(content string) string {
	// Simple hash for quick comparison
	// In production, use a proper hash function like SHA256
	hash := 0
	for i := 0; i < len(content) && i < 200; i++ {
		hash = hash*31 + int(content[i])
	}
	return fmt.Sprintf("%08x", hash)
}

// ============================================================================
// Loop Intervention Messages
// ============================================================================

// GetInterventionMessage returns a user-friendly message for loop interruption.
func GetInterventionMessage(loopType LoopType, modelID string) string {
	message := ""

	switch loopType {
	case LoopTypeThinking, LoopTypeReasoning:
		message = "The model has entered a repetitive thinking loop. Switching to direct response mode."
	case LoopTypeRepetition:
		message = "The model has entered a repetitive output loop. Forcing output completion."
	case LoopTypeToolCall:
		message = "Repeated tool call pattern detected. Optimizing tool selection."
	case LoopTypeCodeGen:
		message = "Code generation stalled. Switching to alternative approach."
	case LoopTypeSelfRefine:
		message = "Self-refinement loop detected. Moving to final output."
	case LoopTypeMultiTurn:
		message = "Multi-turn conversation loop detected. Summarizing and advancing."
	default:
		message = "Loop pattern detected. Interrupting and resuming."
	}

	if modelID != "" {
		message = fmt.Sprintf("[%s] %s", modelID, message)
	}

	return message
}

// ============================================================================
// JSON Serialization
// ============================================================================

// LoopConfigToJSON serializes the loop configuration to JSON.
func LoopConfigToJSON(config LoopConfig) (string, error) {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// LoopEventToJSON serializes a loop event to JSON.
func LoopEventToJSON(event *LoopEvent) (string, error) {
	data, err := json.MarshalIndent(event, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// ============================================================================
// Model Registry
// ============================================================================

// DefaultModelRegistry returns a registry of known models with their profiles.
func DefaultModelRegistry() map[string]ModelLoopProfile {
	return map[string]ModelLoopProfile{
		"qwen3-235b": {
			ModelName:                 "qwen3-235b",
			RepeatBreakerLimit:        3,
			MinCharsBeforeRepeatCheck: 50,
			MaxReasoningChars:         8000,
			ThinkingLoopThreshold:     2,
			ToolCallRetryLimit:        3,
			AdaptiveTemperatureRange:  [2]float64{0.5, 0.9},
			AdaptiveTopPRange:         [2]float64{0.8, 0.95},
			StopSequences:             []string{"<|im_end|>", "<|endoftext|>", "<tool_call>", "\nObservation:", "\nFinal answer:"},
			SamplingOverrides: ModelSamplingParams{
				Temperature:      floatPtr(vLLMDefaultTemperature),
				TopP:             floatPtr(vLLMDefaultTopP),
				FrequencyPenalty: floatPtr(vLLMDefaultFrequencyPenalty),
				PresencePenalty:  floatPtr(vLLMDefaultPresencePenalty),
				StopSequences:    []string{"<|im_end|>", "<|endoftext|>", "<tool_call>", "\nObservation:", "\nFinal answer:"},
			},
		},
		"glm-4": {
			ModelName:                 "glm-4",
			RepeatBreakerLimit:        4,
			MinCharsBeforeRepeatCheck: 60,
			MaxReasoningChars:         6000,
			ThinkingLoopThreshold:     3,
			ToolCallRetryLimit:        4,
			AdaptiveTemperatureRange:  [2]float64{0.6, 0.85},
			AdaptiveTopPRange:         [2]float64{0.85, 0.95},
			StopSequences:             []string{"<|endoftext|>", "<|observation|>", "\nThought:"},
			SamplingOverrides: ModelSamplingParams{
				Temperature:      floatPtr(0.75),
				TopP:             floatPtr(0.92),
				FrequencyPenalty: floatPtr(0.3),
				PresencePenalty:  floatPtr(0.15),
			},
		},
		"default": {
			ModelName:                 "default",
			RepeatBreakerLimit:        vLLMRepeatBreakerLimit,
			MinCharsBeforeRepeatCheck: 40,
			MaxReasoningChars:         10000,
			ThinkingLoopThreshold:     4,
			ToolCallRetryLimit:        5,
			AdaptiveTemperatureRange:  [2]float64{0.6, 0.9},
			AdaptiveTopPRange:         [2]float64{0.85, 0.95},
			StopSequences:             []string{"<|im_end|>", "<|endoftext|>"},
			SamplingOverrides: ModelSamplingParams{
				Temperature:      floatPtr(vLLMDefaultTemperature),
				TopP:             floatPtr(vLLMDefaultTopP),
				FrequencyPenalty: floatPtr(vLLMDefaultFrequencyPenalty),
				PresencePenalty:  floatPtr(vLLMDefaultPresencePenalty),
			},
		},
	}
}

// floatPtr returns a pointer to the given float64 value.
func floatPtr(v float64) *float64 {
	return &v
}

// ============================================================================
// Integration with Existing vLLM Client
// ============================================================================

// ConfigureLoopEngine integrates the loop engine with the vLLM client.
func ConfigureLoopEngine(cfg *LoopConfig) *LoopEngine {
	// Create default config if none provided
	if cfg == nil {
		cfg = &LoopConfig{
			Enabled:          true,
			FeedbackLoop:     true,
			AdaptiveSampling: true,
			HistorySize:      100,
			DefaultThresholds: LoopThresholds{
				RepeatBreakerLimit:        vLLMRepeatBreakerLimit,
				MinCharsBeforeRepeatCheck: 40,
				MaxReasoningChars:         10000,
				ThinkingLoopThreshold:     4,
				ToolCallRetryLimit:        5,
				AdaptiveTemperatureRange:  [2]float64{0.6, 0.9},
				AdaptiveTopPRange:         [2]float64{0.85, 0.95},
			},
			ModelProfiles: DefaultModelRegistry(),
		}
	}

	return NewLoopEngine(*cfg)
}

// ApplyLoopConfigToRequest applies loop-engineer-aware parameters to a request payload.
func ApplyLoopConfigToRequest(payload map[string]interface{}, engine *LoopEngine, modelID string, opts SendOptions) {
	if engine == nil || !engine.config.AdaptiveSampling {
		return
	}

	history := engine.GetHistory()
	params := engine.SuggestSamplingParams(modelID, history)
	if params == nil {
		return
	}

	// Apply adaptive parameters
	if params.Temperature != nil {
		payload["temperature"] = *params.Temperature
	}
	if params.TopP != nil {
		payload["top_p"] = *params.TopP
	}
	if params.FrequencyPenalty != nil {
		payload["frequency_penalty"] = *params.FrequencyPenalty
	}
	if params.PresencePenalty != nil {
		payload["presence_penalty"] = *params.PresencePenalty
	}
	if len(params.StopSequences) > 0 {
		payload["stop"] = params.StopSequences
	}
}

// ============================================================================
// Utility Functions
// ============================================================================

// ParseLoopConfigFromJSON deserializes a loop configuration from JSON.
func ParseLoopConfigFromJSON(jsonData string) (*LoopConfig, error) {
	var config LoopConfig
	err := json.Unmarshal([]byte(jsonData), &config)
	if err != nil {
		return nil, err
	}

	// Set defaults if needed
	if config.HistorySize <= 0 {
		config.HistorySize = 100
	}
	if config.DefaultThresholds.RepeatBreakerLimit <= 0 {
		config.DefaultThresholds.RepeatBreakerLimit = vLLMRepeatBreakerLimit
	}

	return &config, nil
}

// ValidateLoopConfig validates a loop configuration.
func ValidateLoopConfig(config *LoopConfig) error {
	if config == nil {
		return fmt.Errorf("config cannot be nil")
	}

	if config.DefaultThresholds.RepeatBreakerLimit < 1 {
		return fmt.Errorf("repeat breaker limit must be >= 1")
	}

	if config.DefaultThresholds.MaxReasoningChars < 0 {
		return fmt.Errorf("max reasoning chars must be >= 0")
	}

	return nil
}
