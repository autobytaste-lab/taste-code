// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Conversation compaction, token accounting, and context-window tests.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestConversationRuntimeDefaultMaxIterationsIsMaximum verifies the behavior covered by
// conversation runtime default max iterations is maximum.
func TestConversationRuntimeDefaultMaxIterationsIsMaximum(t *testing.T) {
	sess := session.New()
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"))
	if rt.maxIterations != DefaultMaxIterations() {
		t.Fatalf("maxIterations = %d, want %d", rt.maxIterations, DefaultMaxIterations())
	}

	rt = New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithMaxIterations(0))
	if rt.maxIterations != DefaultMaxIterations() {
		t.Fatalf("zero maxIterations = %d, want %d", rt.maxIterations, DefaultMaxIterations())
	}
}

// TestConversationRuntimeAutoCompactionThresholdOption verifies the behavior covered by
// conversation runtime auto compaction threshold option.
func TestConversationRuntimeAutoCompactionThresholdOption(t *testing.T) {
	rt := New(session.New(), newConversationTestClient(t, "http://127.0.0.1"), WithAutoCompactionThreshold(42))
	if rt.autoCompactionThreshold != 42 {
		t.Fatalf("autoCompactionThreshold = %d, want 42", rt.autoCompactionThreshold)
	}

	rt = New(session.New(), newConversationTestClient(t, "http://127.0.0.1"), WithAutoCompactionThreshold(0))
	if rt.autoCompactionThreshold != DefaultAutoCompactionThreshold() {
		t.Fatalf("zero autoCompactionThreshold = %d, want %d", rt.autoCompactionThreshold, DefaultAutoCompactionThreshold())
	}

	rt.SetAutoCompactionThreshold(UnlimitedAutoCompactionThreshold)
	if got := rt.AutoCompactionThreshold(); got != UnlimitedAutoCompactionThreshold {
		t.Fatalf("AutoCompactionThreshold = %d, want %d", got, UnlimitedAutoCompactionThreshold)
	}

	rt.SetAutoCompactionThreshold(0)
	if got := rt.AutoCompactionThreshold(); got != DefaultAutoCompactionThreshold() {
		t.Fatalf("zero SetAutoCompactionThreshold = %d, want %d", got, DefaultAutoCompactionThreshold())
	}
}

// TestMaybePreflightCompactionCompactsBeforeRequest verifies the behavior covered by maybe
// preflight compaction compacts before request.
func TestMaybePreflightCompactionCompactsBeforeRequest(t *testing.T) {
	sess := session.New()
	appendCompactableConversation(sess, 10)
	before := len(sess.Messages)

	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithAutoCompactionThreshold(50))
	if shouldBreak := rt.maybePreflightCompaction(context.Background()); shouldBreak {
		t.Fatal("maybePreflightCompaction returned break=true for compactable session")
	}
	if len(sess.Messages) >= before {
		t.Fatalf("message count = %d, want fewer than %d after compaction", len(sess.Messages), before)
	}
	if sess.Compaction == nil || sess.Compaction.RemovedMessageCount == 0 {
		t.Fatalf("session compaction metadata missing after preflight compaction: %#v", sess.Compaction)
	}
}

// TestMaybePreflightCompactionProtectsProviderWindowWhenThresholdUnlimited verifies the
// behavior covered by maybe preflight compaction protects provider window when threshold
// unlimited.
func TestMaybePreflightCompactionProtectsProviderWindowWhenThresholdUnlimited(t *testing.T) {
	sess := session.New()
	body := strings.Repeat("provider window pressure compactable history ", 8000)
	for i := 0; i < 8; i++ {
		_ = sess.PushUserText(fmt.Sprintf("old context %d %s", i, body))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old answer %d %s", i, body))}))
	}
	before := len(sess.Messages)

	model := "qwopus3.6-27b-v1-preview"
	provider := config.ProviderOpenAI.String()
	baseURL := "http://127.0.0.1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	rt := New(sess, client, WithAutoCompactionThreshold(UnlimitedAutoCompactionThreshold))
	if threshold := rt.effectiveAutoCompactionThreshold(); threshold <= 0 || rt.EstimatedTokens() < threshold {
		t.Fatalf("test setup did not exceed provider safety threshold: estimated=%d threshold=%d", rt.EstimatedTokens(), threshold)
	}

	if shouldBreak := rt.maybePreflightCompaction(context.Background()); shouldBreak {
		t.Fatal("maybePreflightCompaction returned break=true for provider-window compaction")
	}
	if len(sess.Messages) >= before {
		t.Fatalf("message count = %d, want fewer than %d after provider-window compaction", len(sess.Messages), before)
	}
	if sess.Compaction == nil || sess.Compaction.RemovedMessageCount == 0 {
		t.Fatalf("session compaction metadata missing after provider-window compaction: %#v", sess.Compaction)
	}
}

// TestProviderContextEstimatedTokensUsesProviderProjection verifies the behavior covered by
// provider context estimated tokens uses provider projection.
func TestProviderContextEstimatedTokensUsesProviderProjection(t *testing.T) {
	sess := session.New()
	largeOutput := strings.Repeat("large tool output line\n", 80_000)
	_ = sess.PushMessage(types.NewToolResult("toolu_big", "grep_search", largeOutput, false))
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"))

	stored := rt.EstimatedTokens()
	projected := rt.ProviderContextEstimatedTokens()
	if projected <= 0 {
		t.Fatalf("projected tokens = %d, want > 0", projected)
	}
	if projected >= stored {
		t.Fatalf("provider context estimate should use compacted projection, stored=%d projected=%d", stored, projected)
	}
}

// TestProviderContextEstimatedTokensForInputProjectsPendingInput verifies pending composer
// input is estimated after provider-context projection, not added raw on top of an already
// projected transcript.
func TestProviderContextEstimatedTokensForInputProjectsPendingInput(t *testing.T) {
	sess := session.New()
	body := strings.Repeat("provider preview context pressure ", 3000)
	for i := 0; i < 12; i++ {
		_ = sess.PushUserText(fmt.Sprintf("old request %d %s", i, body))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{
			types.NewTextBlock(fmt.Sprintf("old answer %d %s", i, body)),
		}))
	}
	before := sess.MessageCount()
	rt := New(
		sess,
		newConversationTestClientWithCompactWindow(t, "http://127.0.0.1", 64_000),
	)

	got := rt.ProviderContextEstimatedTokensForInput("latest composer request")
	threshold := rt.providerWindowCompactionThreshold()
	if got > threshold {
		t.Fatalf("preview provider estimate = %d, want <= provider threshold %d", got, threshold)
	}
	if sess.MessageCount() != before {
		t.Fatalf("preview estimate mutated session messages: got %d want %d", sess.MessageCount(), before)
	}
}

func TestTokenAttributionForMessagesBreaksDownRolesBlocksAndTools(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText(strings.Repeat("u", 80)),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_1", "write_file", `{"content":"`+strings.Repeat("x", 400)+`"}`)}),
		types.NewToolResult("toolu_1", "write_file", strings.Repeat("result", 200), false),
	}
	attribution := tokenAttributionForMessages(messages, providerContextTestEstimate(messages))

	if attribution.TotalTokens <= 0 {
		t.Fatalf("TotalTokens = %d, want > 0", attribution.TotalTokens)
	}
	if attribution.ByRole[string(types.MessageRoleUser)] <= 0 || attribution.ByRole[string(types.MessageRoleAssistant)] <= 0 || attribution.ByRole[string(types.MessageRoleTool)] <= 0 {
		t.Fatalf("missing role attribution: %#v", attribution.ByRole)
	}
	if attribution.ByBlockType["text"] <= 0 || attribution.ByBlockType["tool_use"] <= 0 || attribution.ByBlockType["tool_result"] <= 0 {
		t.Fatalf("missing block attribution: %#v", attribution.ByBlockType)
	}
	if attribution.ToolUseTokensByTool["write_file"] <= 0 || attribution.ToolResultTokensByTool["write_file"] <= 0 {
		t.Fatalf("missing tool attribution: uses=%#v results=%#v", attribution.ToolUseTokensByTool, attribution.ToolResultTokensByTool)
	}
	if len(attribution.TopBlocks) == 0 || len(attribution.TopBlocks) > maxTokenAttributionTopBlocks {
		t.Fatalf("top blocks length = %d", len(attribution.TopBlocks))
	}
	if attribution.TopBlocks[0].Tokens < attribution.TopBlocks[len(attribution.TopBlocks)-1].Tokens {
		t.Fatalf("top blocks are not sorted descending: %#v", attribution.TopBlocks)
	}
}

// TestRunTurnContinuesAfterRelevanceCompactedContextCannotShrinkFurther verifies the behavior
// covered by run turn continues after relevance compacted context cannot shrink further.
func TestRunTurnContinuesAfterRelevanceCompactedContextCannotShrinkFurther(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":0,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"continuing task"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New().WithWorkspaceRoot(t.TempDir())
	appendCompactableConversation(sess, 6)
	result, err := session.CompactSession(sess, session.CompactionConfig{
		PreserveRecentMessages: 3,
		MaxEstimatedTokens:     0,
		Reason:                 string(ContextCompactionRelevance),
		CurrentTask:            "continue compacted task",
	})
	if err != nil {
		t.Fatalf("CompactSession: %v", err)
	}
	if result.RemovedMessageCount == 0 || sess.Compaction == nil {
		t.Fatalf("expected prepared compacted session, result=%+v compaction=%+v", result, sess.Compaction)
	}

	rt := New(sess, newConversationTestClient(t, server.URL),
		WithToolExecutor(NewToolExecutor(sess.WorkspaceRoot())),
		WithAutoCompactionThreshold(1),
	)
	summary, err := rt.RunTurn(context.Background(), "continue the compacted task")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if requests.Load() != 1 {
		t.Fatalf("provider requests = %d, want 1; relevance-compacted context must not stop the turn", requests.Load())
	}
	if len(summary.AssistantMessages) != 1 || summary.AssistantMessages[0].TextContent() != "continuing task" {
		t.Fatalf("assistant messages = %+v, want continuing task", summary.AssistantMessages)
	}
}

// TestRunTurnContinuesWhenCompactionHealthProbeFails verifies the behavior covered by run turn
// continues when compaction health probe fails.
func TestRunTurnContinuesWhenCompactionHealthProbeFails(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":0,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"still running"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock("previous compacted answer")}))
	sess.RecordCompaction("summary", 3)
	rt := New(sess, newConversationTestClient(t, server.URL),
		WithToolExecutor(fakeToolExecutor{err: fmt.Errorf("glob unavailable")}),
	)

	summary, err := rt.RunTurn(context.Background(), "continue after compaction")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if requests.Load() != 1 {
		t.Fatalf("provider requests = %d, want 1; health probe failure must not stop the turn", requests.Load())
	}
	if len(summary.AssistantMessages) != 1 || summary.AssistantMessages[0].TextContent() != "still running" {
		t.Fatalf("assistant messages = %+v, want still running", summary.AssistantMessages)
	}
}

// TestMaybePostTurnCompactionRecordsSingleAutoEvent verifies the behavior covered by maybe
// post turn compaction records single auto event.
func TestMaybePostTurnCompactionRecordsSingleAutoEvent(t *testing.T) {
	sess := session.New()
	appendCompactableConversation(sess, 10)
	before := len(sess.Messages)

	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithAutoCompactionThreshold(50))
	rt.cumulativeUsage = types.CumulativeUsage{InputTokens: 50, TotalTokens: 50, TurnCount: 1}

	event := rt.maybePostTurnCompaction()
	if event == nil {
		t.Fatal("maybePostTurnCompaction returned nil, want auto compaction event")
	}
	if event.RemovedMessageCount == 0 {
		t.Fatalf("removed message count = %d, want > 0", event.RemovedMessageCount)
	}
	if len(sess.Messages) >= before {
		t.Fatalf("message count = %d, want fewer than %d after compaction", len(sess.Messages), before)
	}
	if sess.Compaction == nil {
		t.Fatal("session compaction metadata missing")
	}
	if sess.Compaction.Count != 1 {
		t.Fatalf("compaction count = %d, want exactly 1 record", sess.Compaction.Count)
	}
	if sess.Compaction.RemovedMessageCount != event.RemovedMessageCount {
		t.Fatalf("metadata removed = %d, event removed = %d", sess.Compaction.RemovedMessageCount, event.RemovedMessageCount)
	}
}

// TestMaybePostTurnCompactionBelowThresholdNoops verifies the behavior covered by maybe post
// turn compaction below threshold noops.
func TestMaybePostTurnCompactionBelowThresholdNoops(t *testing.T) {
	sess := session.New()
	appendCompactableConversation(sess, 10)
	before := len(sess.Messages)

	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithAutoCompactionThreshold(1_000))
	rt.cumulativeUsage = types.CumulativeUsage{InputTokens: 999, TotalTokens: 999, TurnCount: 1}

	if event := rt.maybePostTurnCompaction(); event != nil {
		t.Fatalf("maybePostTurnCompaction event = %#v, want nil below threshold", event)
	}
	if len(sess.Messages) != before {
		t.Fatalf("message count changed below threshold: got %d, want %d", len(sess.Messages), before)
	}
	if sess.Compaction != nil {
		t.Fatalf("unexpected compaction metadata below threshold: %#v", sess.Compaction)
	}
}

// TestMaybeRelevanceCompactionCompactsUnrelatedOldContext verifies the behavior covered by
// maybe relevance compaction compacts unrelated old context.
func TestMaybeRelevanceCompactionCompactsUnrelatedOldContext(t *testing.T) {
	sess := session.New()
	oldBody := strings.Repeat("stripe checkout payment webhook invoice subscription billing ", 18)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("payment task %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("payment answer %d %s", i, oldBody))}))
	}
	recentBody := strings.Repeat("lsp typescript diagnostics language server hover symbols ", 4)
	for i := 0; i < relevanceCompactionPreserveRecentMessages/2; i++ {
		_ = sess.PushUserText(fmt.Sprintf("typescript recent %d %s", i, recentBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("typescript response %d %s", i, recentBody))}))
	}
	before := sess.MessageCount()
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"))

	if !rt.maybeRelevanceCompaction("continue the TypeScript LSP diagnostics and hover symbol work") {
		t.Fatal("expected relevance compaction for unrelated old payment context")
	}
	if sess.MessageCount() >= before {
		t.Fatalf("message count = %d, want less than %d", sess.MessageCount(), before)
	}
	if sess.Compaction == nil || sess.Compaction.RemovedMessageCount == 0 {
		t.Fatalf("missing compaction metadata: %#v", sess.Compaction)
	}
}

// TestMaybeRelevanceCompactionKeepsRelatedOldContext verifies the behavior covered by maybe
// relevance compaction keeps related old context.
func TestMaybeRelevanceCompactionKeepsRelatedOldContext(t *testing.T) {
	sess := session.New()
	body := strings.Repeat("typescript lsp diagnostics language server hover symbols ", 18)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("lsp task %d %s", i, body))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("lsp answer %d %s", i, body))}))
	}
	recentBody := strings.Repeat("typescript diagnostics hover ", 4)
	for i := 0; i < relevanceCompactionPreserveRecentMessages/2; i++ {
		_ = sess.PushUserText(fmt.Sprintf("recent lsp %d %s", i, recentBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("recent answer %d %s", i, recentBody))}))
	}
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"))

	if rt.maybeRelevanceCompaction("continue TypeScript LSP diagnostics hover symbol implementation") {
		t.Fatal("did not expect relevance compaction for related old context")
	}
	if sess.Compaction != nil {
		t.Fatalf("unexpected compaction metadata: %#v", sess.Compaction)
	}
}

// TestMaybeRelevanceCompactionUsesGraphTaskContext verifies the behavior covered by maybe
// relevance compaction uses graph task context.
func TestMaybeRelevanceCompactionUsesGraphTaskContext(t *testing.T) {
	sess := session.New()
	oldBody := strings.Repeat("service run main go handler orchestration graph symbol ", 18)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("old implementation %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old answer %d %s", i, oldBody))}))
	}
	recentBody := strings.Repeat("unrelated checkout payment webhook billing ", 4)
	for i := 0; i < relevanceCompactionPreserveRecentMessages/2; i++ {
		_ = sess.PushUserText(fmt.Sprintf("recent unrelated %d %s", i, recentBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("recent answer %d %s", i, recentBody))}))
	}
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithPromptContextProvider(staticPromptContextProvider{
		taskContext: "Knowledge graph task context\nMatched symbols:\n- Method Service.Run (main.go:5)\nGraph suggested reads:\n- main.go",
	}))

	if rt.maybeRelevanceCompaction("update Run behavior") {
		t.Fatal("graph task context should keep older related implementation context")
	}
	if sess.Compaction != nil {
		t.Fatalf("unexpected compaction metadata: %#v", sess.Compaction)
	}
}

// TestMaybeRelevanceCompactionDisabledForUnlimitedThreshold verifies the behavior covered by
// maybe relevance compaction disabled for unlimited threshold.
func TestMaybeRelevanceCompactionDisabledForUnlimitedThreshold(t *testing.T) {
	sess := session.New()
	oldBody := strings.Repeat("legacy payment checkout billing ", 18)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("old %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old answer %d %s", i, oldBody))}))
	}
	for i := 0; i < relevanceCompactionPreserveRecentMessages/2; i++ {
		_ = sess.PushUserText("recent lsp diagnostics")
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock("recent lsp diagnostics")}))
	}
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithAutoCompactionThreshold(UnlimitedAutoCompactionThreshold))

	if rt.maybeRelevanceCompaction("new task: improve TypeScript LSP diagnostics") {
		t.Fatal("relevance compaction should be disabled for unlimited threshold")
	}
}

// TestConversationRuntimeMaxTokensUsesProviderRouting verifies the behavior covered by
// conversation runtime max tokens uses provider routing.
func TestConversationRuntimeMaxTokensUsesProviderRouting(t *testing.T) {
	qwopus := "qwopus3.6-27b-v1-preview"
	provider := config.ProviderOpenAI.String()
	baseURL := "http://127.0.0.1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &qwopus,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}

	rt := New(session.New(), client)
	if rt.maxTokens != 16_000 {
		t.Fatalf("maxTokens = %d, want 16000 for qwopus", rt.maxTokens)
	}
}

// TestConversationRuntimeMaxTokensUnknownLocalModelUsesConservativeFallback verifies the
// behavior covered by conversation runtime max tokens unknown local model uses conservative
// fallback.
func TestConversationRuntimeMaxTokensUnknownLocalModelUsesConservativeFallback(t *testing.T) {
	model := "custom-local-vllm-model"
	provider := "vllm"
	baseURL := "http://127.0.0.1:8000/v1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			Providers: map[string]config.ProviderEndpointConfig{
				provider: {
					Type:      "vllm",
					BaseURL:   baseURL,
					Auth:      "none",
					Local:     true,
					OpenAIAPI: "chat_completions",
				},
			},
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}

	rt := New(session.New(), client)
	if rt.maxTokens != 16_000 {
		t.Fatalf("maxTokens = %d, want conservative local fallback 16000", rt.maxTokens)
	}
}

// TestConversationRuntimeMaxTokensUnknownCloudModelUsesProviderFallback verifies the behavior
// covered by conversation runtime max tokens unknown cloud model uses provider fallback.
func TestConversationRuntimeMaxTokensUnknownCloudModelUsesProviderFallback(t *testing.T) {
	model := "custom-openai-model"
	provider := config.ProviderOpenAI.String()
	baseURL := "https://api.openai.com/v1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}

	rt := New(session.New(), client)
	if rt.maxTokens != int(api.MaxTokensForModel(model)) {
		t.Fatalf("maxTokens = %d, want provider fallback %d", rt.maxTokens, api.MaxTokensForModel(model))
	}
}

func TestConversationRuntimeMaxTokensClampedToCompactContextWindow(t *testing.T) {
	model := "claude-sonnet-4-20250514"
	provider := config.ProviderAnthropic.String()
	baseURL := "http://127.0.0.1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
			Models: map[string]config.ModelRegistryEntryConfig{
				model: {
					Model:                model,
					Provider:             provider,
					ContextWindow:        200_000,
					CompactContextWindow: 64_000,
				},
			},
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}

	rt := New(session.New(), client)
	if rt.maxTokens != 28_800 {
		t.Fatalf("maxTokens = %d, want compact-window-safe 28800", rt.maxTokens)
	}
	threshold := rt.providerWindowCompactionThreshold()
	if threshold <= 0 {
		t.Fatalf("providerWindowCompactionThreshold = %d, want positive", threshold)
	}
	if total := threshold + rt.maxTokens; total >= int(client.EffectiveContextWindow()) {
		t.Fatalf("threshold + maxTokens = %d, want below effective context window %d", total, client.EffectiveContextWindow())
	}
}

func TestClampMaxOutputTokensForSmallContextWindow(t *testing.T) {
	if got := clampMaxOutputTokensForContextWindow(64_000, 8_192); got != 2_096 {
		t.Fatalf("clamped small-window maxTokens = %d, want 2096", got)
	}
	if got := clampMaxOutputTokensForContextWindow(16_000, 256_000); got != 16_000 {
		t.Fatalf("large-window maxTokens = %d, want unchanged 16000", got)
	}
}

func TestProviderRequestOverheadTokensCountsSystemAndTools(t *testing.T) {
	description := strings.Repeat("tool schema overhead ", 200)
	overhead := providerRequestOverheadTokens(api.SendOptions{
		SystemPrompt: strings.Repeat("system overhead ", 200),
		Tools: []api.ToolDef{{
			Name:        "large_tool",
			Description: &description,
			InputSchema: json.RawMessage(
				`{"type":"object","properties":{"path":{"type":"string"}}}`,
			),
		}},
		ToolChoice:      &api.ToolChoice{Type: "auto"},
		ReasoningEffort: "medium",
	})
	if overhead <= 0 {
		t.Fatalf("provider request overhead = %d, want positive", overhead)
	}
	if providerRequestOverheadTokens(api.SendOptions{}) != 0 {
		t.Fatal("empty send options should have no overhead")
	}
}

// TestConversationRuntimeReconstructsCumulativeUsageFromSession verifies the behavior covered
// by conversation runtime reconstructs cumulative usage from session.
func TestConversationRuntimeReconstructsCumulativeUsageFromSession(t *testing.T) {
	sess := session.New()
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("first"),
		types.NewAssistantWithUsage(
			[]types.ContentBlock{types.NewTextBlock("first response")},
			&types.TokenUsage{InputTokens: 100, OutputTokens: 40, TotalTokens: 140},
		),
		types.NewUserText("second"),
		types.NewAssistantWithUsage(
			[]types.ContentBlock{types.NewTextBlock("second response")},
			&types.TokenUsage{InputTokens: 50, OutputTokens: 25},
		),
	}

	rt := New(sess, nil)
	cumulative := rt.CumulativeUsage()
	if cumulative.InputTokens != 150 {
		t.Fatalf("input tokens = %d, want 150", cumulative.InputTokens)
	}
	if cumulative.OutputTokens != 65 {
		t.Fatalf("output tokens = %d, want 65", cumulative.OutputTokens)
	}
	if cumulative.TotalTokens != 215 {
		t.Fatalf("total tokens = %d, want 215", cumulative.TotalTokens)
	}
	if cumulative.TurnCount != 2 {
		t.Fatalf("turn count = %d, want 2", cumulative.TurnCount)
	}
	if rt.UsageTracker().Turns() != 2 {
		t.Fatalf("tracker turns = %d, want 2", rt.UsageTracker().Turns())
	}
}
