// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestBuildContextTaskSignalClassifiesAutomationAndMentions verifies the behavior covered by
// build context task signal classifies automation and mentions.
func TestBuildContextTaskSignalClassifiesAutomationAndMentions(t *testing.T) {
	signal := BuildContextTaskSignal(`/gsd autonomous_start fully build internal/runtime/context_planner.go with RunTurn`)

	if signal.TaskKind != ContextTaskAutomation {
		t.Fatalf("TaskKind = %q, want %q", signal.TaskKind, ContextTaskAutomation)
	}
	if signal.Complexity != ContextTaskComplexityHigh {
		t.Fatalf("Complexity = %q, want high", signal.Complexity)
	}
	if !signal.ToolLikely {
		t.Fatal("ToolLikely = false, want true")
	}
	if !stringSliceContains(signal.Files, "internal/runtime/context_planner.go") {
		t.Fatalf("Files = %#v, want planner path", signal.Files)
	}
	if !stringSliceContains(signal.Symbols, "RunTurn") {
		t.Fatalf("Symbols = %#v, want RunTurn", signal.Symbols)
	}
}

// TestForecastContextBudgetReservesMoreForDebugThanSummary verifies the behavior covered by
// forecast context budget reserves more for debug than summary.
func TestForecastContextBudgetReservesMoreForDebugThanSummary(t *testing.T) {
	debugSignal := BuildContextTaskSignal("debug root cause 404 in routes.ts and run tests")
	summarySignal := BuildContextTaskSignal("summarize current handoff")

	debugForecast := ForecastContextBudget(debugSignal, 100_000, 256_000, 16_000)
	summaryForecast := ForecastContextBudget(summarySignal, 100_000, 256_000, 16_000)

	if debugForecast.RequiredFreeTokens <= summaryForecast.RequiredFreeTokens {
		t.Fatalf("debug required free = %d, summary required free = %d; want debug larger", debugForecast.RequiredFreeTokens, summaryForecast.RequiredFreeTokens)
	}
	if debugForecast.ReservedToolTokens <= summaryForecast.ReservedToolTokens {
		t.Fatalf("debug tool reserve = %d, summary tool reserve = %d; want debug larger", debugForecast.ReservedToolTokens, summaryForecast.ReservedToolTokens)
	}
}

func TestBuildContextTaskSignalClassifiesActionShortcutsAsImplement(t *testing.T) {
	for _, prompt := range []string{"let do it", "let's do it", "go ahead", "apply the change"} {
		signal := BuildContextTaskSignal(prompt)
		if signal.TaskKind != ContextTaskImplement {
			t.Fatalf("prompt %q TaskKind = %q, want %q", prompt, signal.TaskKind, ContextTaskImplement)
		}
	}
}

// TestDecideProactiveCompactionTriggersReserveBeforeThreshold verifies the behavior covered by
// decide proactive compaction triggers reserve before threshold.
func TestDecideProactiveCompactionTriggersReserveBeforeThreshold(t *testing.T) {
	signal := BuildContextTaskSignal("build the next implementation step")
	forecast := ForecastContextBudget(signal, 210_000, 256_000, 16_000)

	decision := DecideProactiveCompaction(signal, forecast, 90_000, 220_000, 0.3, 0.1, false)

	if decision.Kind != ContextCompactionReserve {
		t.Fatalf("decision = %q, want reserve compaction; forecast=%+v", decision.Kind, forecast)
	}
	if !decision.ShouldBackup {
		t.Fatal("ShouldBackup = false, want true")
	}
}

// TestDecideProactiveCompactionKeepsRelevantHistoryWithEnoughBudget verifies the behavior
// covered by decide proactive compaction keeps relevant history with enough budget.
func TestDecideProactiveCompactionKeepsRelevantHistoryWithEnoughBudget(t *testing.T) {
	signal := BuildContextTaskSignal("continue TypeScript LSP diagnostics hover implementation")
	forecast := ForecastContextBudget(signal, 80_000, 256_000, 16_000)

	decision := DecideProactiveCompaction(signal, forecast, 50_000, 100_000, 0.35, 0.2, false)

	if decision.Kind != ContextCompactionNoOp {
		t.Fatalf("decision = %q, want no-op", decision.Kind)
	}
}

// TestDecideProactiveCompactionTaskShift verifies the behavior covered by decide proactive
// compaction task shift.
func TestDecideProactiveCompactionTaskShift(t *testing.T) {
	signal := BuildContextTaskSignal("new task: debug TypeScript LSP diagnostics")
	forecast := ForecastContextBudget(signal, 120_000, 256_000, 16_000)

	decision := DecideProactiveCompaction(signal, forecast, 70_000, 130_000, 0.01, 0.08, true)

	if decision.Kind != ContextCompactionTaskShift {
		t.Fatalf("decision = %q, want task-shift compaction", decision.Kind)
	}
}

// TestScoreContextRangesPreservesFileAndGraphMatches verifies the behavior covered by score
// context ranges preserves file and graph matches.
func TestScoreContextRangesPreservesFileAndGraphMatches(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText("legacy checkout billing"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("legacy answer")}),
		types.NewUserText("important internal/runtime/context_planner.go Service.Run evidence"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("keep this planner decision")}),
	}
	signal := BuildContextTaskSignal("debug internal/runtime/context_planner.go Service.Run")
	signal.GraphTerms = relevanceTerms("Service Run internal runtime context planner")
	scores := ScoreContextRanges(messages, 0, len(messages), signal, relevanceTerms(signal.Query))
	preserved := selectContextPreserveRanges(scores, session.EstimateTokens(messages))

	if len(preserved) == 0 {
		t.Fatalf("expected at least one preserved range, scores=%+v", scores)
	}
	found := false
	for _, r := range preserved {
		if r.Start <= 2 && r.End >= 4 {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected relevant file/graph range to be preserved, got %#v scores=%+v", preserved, scores)
	}
}

// TestContextLedgerSelectsAcrossImportantZones verifies the behavior covered by context ledger
// selects across important zones.
func TestContextLedgerSelectsAcrossImportantZones(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText(strings.Repeat("legacy checkout billing ", 200)),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock(strings.Repeat("legacy answer ", 200))}),
		types.NewUserText("decision: must keep retry behavior and pending auth constraint"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("open question remains around auth fallback")}),
		types.NewUserText("debug internal/runtime/context_planner.go Service.Run"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("planner file evidence")}),
		types.NewToolResult("tool-1", "bash", "go test failed with panic stack trace", true),
	}
	signal := BuildContextTaskSignal("debug internal/runtime/context_planner.go Service.Run")
	forecast := ForecastContextBudget(signal, 210_000, 256_000, 16_000)
	scores := []ContextRangeScore{
		{Start: 0, End: 2, Tokens: 6_000, LexicalScore: 0.2, TotalScore: 0.3, Preserve: true},
		{Start: 2, End: 4, Tokens: 1_000, TotalScore: 0.05},
		{Start: 4, End: 6, Tokens: 1_000, FileMentionScore: 1, TotalScore: 2, Preserve: true},
		{Start: 6, End: 7, Tokens: 1_000, ToolEvidenceScore: 0.3, TotalScore: 0.3, Preserve: true},
	}

	ledger := BuildContextLedger(messages, scores, signal, 12_000, forecast)
	preserved, ledger := SelectContextLedgerPreserveRanges(ledger)

	if len(preserved) != 3 {
		t.Fatalf("preserved ranges = %#v, want active code, evidence, and decision ranges", preserved)
	}
	if !ledgerRangeSelected(ledger, 2, 4) {
		t.Fatalf("decision memory range was not selected: %#v", ledger)
	}
	if !ledgerRangeSelected(ledger, 4, 6) {
		t.Fatalf("active code range was not selected: %#v", ledger)
	}
	if !ledgerRangeSelected(ledger, 6, 7) {
		t.Fatalf("recent evidence range was not selected: %#v", ledger)
	}
	if ledgerRangeSelected(ledger, 0, 2) {
		t.Fatalf("large background/task-state range should not consume the preserve budget: %#v", ledger)
	}
	if summary := ledger.Summary(); !strings.Contains(summary, "active_code=") || !strings.Contains(summary, "decision_memory=") || !strings.Contains(summary, "recent_evidence=") {
		t.Fatalf("ledger summary missing selected zones: %q", summary)
	}
}

// TestMaybeProactiveContextCompactionWritesBackup verifies the behavior covered by maybe
// proactive context compaction writes backup.
func TestMaybeProactiveContextCompactionWritesBackup(t *testing.T) {
	baseDir := t.TempDir()
	sess := session.New().WithWorkspaceRoot(baseDir)
	oldBody := strings.Repeat("stripe checkout payment webhook invoice subscription billing ", 180)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("payment task %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("payment answer %d %s", i, oldBody))}))
	}
	recentBody := strings.Repeat("router route handler status page frontend ", 4)
	for i := 0; i < proactivePreserveRecentMessages(ContextTaskSignal{TaskKind: ContextTaskDebug})/2; i++ {
		_ = sess.PushUserText(fmt.Sprintf("recent route %d %s", i, recentBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("recent route answer %d %s", i, recentBody))}))
	}

	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"))
	before := sess.MessageCount()

	if !rt.maybeProactiveContextCompaction(context.Background(), "debug root cause why home page route returns 404") {
		t.Fatal("expected proactive compaction")
	}
	if sess.MessageCount() >= before {
		t.Fatalf("message count = %d, want less than %d", sess.MessageCount(), before)
	}
	if rt.preflightAutoCompaction == nil || rt.preflightAutoCompaction.RemovedMessageCount == 0 {
		t.Fatalf("missing preflight compaction event: %#v", rt.preflightAutoCompaction)
	}
	if rt.preflightAutoCompaction.TaskKind != string(ContextTaskDebug) {
		t.Fatalf("TaskKind = %q, want debug", rt.preflightAutoCompaction.TaskKind)
	}
	if rt.preflightAutoCompaction.BackupPath == "" {
		t.Fatal("BackupPath empty")
	}
	if _, err := os.Stat(rt.preflightAutoCompaction.BackupPath); err != nil {
		t.Fatalf("backup not written: %v", err)
	}

	data, err := os.ReadFile(rt.preflightAutoCompaction.BackupPath)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	var snapshot session.ContextBackupSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		t.Fatalf("decode backup: %v", err)
	}
	if snapshot.TaskKind != string(ContextTaskDebug) || snapshot.MessageCount != before {
		t.Fatalf("snapshot = %+v, want debug with %d messages", snapshot, before)
	}
	if sess.Compaction == nil || !strings.Contains(sess.Compaction.Summary, "Context capsule:") || !strings.Contains(sess.Compaction.Summary, "home page route returns 404") {
		t.Fatalf("compaction summary missing task-aware capsule: %#v", sess.Compaction)
	}
	if !strings.Contains(sess.Compaction.Summary, "Context ledger:") {
		t.Fatalf("compaction summary missing context ledger: %#v", sess.Compaction)
	}
}

// TestGenerateLLMContextCapsuleUsesNonStreamingNoToolRequest verifies the behavior covered by
// generate llm context capsule uses non streaming no tool request.
func TestGenerateLLMContextCapsuleUsesNonStreamingNoToolRequest(t *testing.T) {
	t.Setenv(llmContextCapsulesEnvVar, "1")
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		var payload map[string]interface{}
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode request: %v\n%s", err, string(body))
		}
		if stream, _ := payload["stream"].(bool); stream {
			t.Fatalf("capsule request should be non-streaming: %s", string(body))
		}
		if _, ok := payload["tools"]; ok {
			t.Fatalf("capsule request should not include tools: %s", string(body))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"id":    "msg_capsule",
			"type":  "message",
			"role":  "assistant",
			"model": "claude-sonnet-4-20250514",
			"content": []map[string]string{{
				"type": "text",
				"text": "Context capsule:\n" +
					"- Active task: debug route failure.\n" +
					"- User constraints: keep runtime fallback safe.\n" +
					"- Decisions made: use optional LLM capsule.\n" +
					"- Current implementation state: planner is compacting old ranges.\n" +
					"- Files and symbols: internal/runtime/context_planner.go.\n" +
					"- Tool evidence: go test failed earlier.\n" +
					"- Failed attempts: none recorded.\n" +
					"- Pending work: continue implementation.\n" +
					"- Risks: avoid hallucinated facts.",
			}},
			"usage": map[string]int{"input_tokens": 10, "output_tokens": 20},
		})
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL))
	capsule := rt.generateLLMContextCapsule(context.Background(),
		BuildContextTaskSignal("debug internal/runtime/context_planner.go route failure"),
		ContextCompactionDecision{Reason: "test", TaskKind: ContextTaskDebug},
		"budget=1000, preserved=200",
		[]types.ConversationMessage{types.NewUserText("debug route failure evidence")},
	)

	if requests != 1 {
		t.Fatalf("requests = %d, want 1", requests)
	}
	if !strings.Contains(capsule, "Context capsule:") || !strings.Contains(capsule, "optional LLM capsule") {
		t.Fatalf("unexpected capsule: %q", capsule)
	}
}

// TestMaybeProactiveContextCompactionUsesLLMCapsuleWhenEnabled verifies the behavior covered
// by maybe proactive context compaction uses llm capsule when enabled.
func TestMaybeProactiveContextCompactionUsesLLMCapsuleWhenEnabled(t *testing.T) {
	t.Setenv(llmContextCapsulesEnvVar, "1")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"id":    "msg_capsule",
			"type":  "message",
			"role":  "assistant",
			"model": "claude-sonnet-4-20250514",
			"content": []map[string]string{{
				"type": "text",
				"text": "Context capsule:\n" +
					"- Active task: debug home page route failure.\n" +
					"- User constraints: preserve backup and fallback behavior.\n" +
					"- Decisions made: LLM-CAPSULE-MARKER should be used.\n" +
					"- Current implementation state: proactive compaction is active.\n" +
					"- Files and symbols: route handler.\n" +
					"- Tool evidence: old billing output is unrelated.\n" +
					"- Failed attempts: none recorded.\n" +
					"- Pending work: inspect router.\n" +
					"- Risks: do not lose recent route context.",
			}},
			"usage": map[string]int{"input_tokens": 10, "output_tokens": 20},
		})
	}))
	defer server.Close()

	baseDir := t.TempDir()
	sess := session.New().WithWorkspaceRoot(baseDir)
	oldBody := strings.Repeat("stripe checkout payment webhook invoice subscription billing ", 180)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("payment task %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("payment answer %d %s", i, oldBody))}))
	}
	recentBody := strings.Repeat("router route handler status page frontend ", 4)
	for i := 0; i < proactivePreserveRecentMessages(ContextTaskSignal{TaskKind: ContextTaskDebug})/2; i++ {
		_ = sess.PushUserText(fmt.Sprintf("recent route %d %s", i, recentBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("recent route answer %d %s", i, recentBody))}))
	}

	rt := New(sess, newConversationTestClient(t, server.URL))
	if !rt.maybeProactiveContextCompaction(context.Background(), "debug root cause why home page route returns 404") {
		t.Fatal("expected proactive compaction")
	}
	if sess.Compaction == nil || !strings.Contains(sess.Compaction.Summary, "LLM-CAPSULE-MARKER") {
		t.Fatalf("compaction summary did not use LLM capsule: %#v", sess.Compaction)
	}
}

// TestMaybeProactiveContextCompactionPreservesScoredOldRange verifies the behavior covered by
// maybe proactive context compaction preserves scored old range.
func TestMaybeProactiveContextCompactionPreservesScoredOldRange(t *testing.T) {
	baseDir := t.TempDir()
	sess := session.New().WithWorkspaceRoot(baseDir)
	oldBody := strings.Repeat("stripe checkout payment webhook invoice subscription billing ", 180)
	for i := 0; i < 4; i++ {
		_ = sess.PushUserText(fmt.Sprintf("payment task %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("payment answer %d %s", i, oldBody))}))
	}
	_ = sess.PushUserText("critical internal/runtime/context_planner.go route evidence")
	_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock("critical planner evidence should survive planned compaction")}))
	for i := 0; i < 6; i++ {
		_ = sess.PushUserText(fmt.Sprintf("more payment task %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("more payment answer %d %s", i, oldBody))}))
	}
	recentBody := strings.Repeat("router route handler status page frontend ", 4)
	for i := 0; i < proactivePreserveRecentMessages(ContextTaskSignal{TaskKind: ContextTaskDebug})/2; i++ {
		_ = sess.PushUserText(fmt.Sprintf("recent route %d %s", i, recentBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("recent route answer %d %s", i, recentBody))}))
	}

	rt := New(sess, newContextPlannerTestClient(t, "local-small-context"), WithAutoCompactionThreshold(4_000))
	if !rt.maybeProactiveContextCompaction(context.Background(), "new task: debug internal/runtime/context_planner.go root cause route 404") {
		t.Fatal("expected proactive compaction")
	}
	text := messagesRelevanceText(sess.Messages[1:])
	if !strings.Contains(text, "critical planner evidence should survive planned compaction") {
		t.Fatalf("planned compaction did not preserve scored file range:\n%s", text)
	}
	if strings.Contains(text, "payment answer 0") || strings.Contains(text, "more payment answer 0") {
		t.Fatalf("unrelated low-score ranges should be compacted:\n%s", text)
	}
}

// TestMaybeProactiveContextCompactionStillUsesProviderWindowWhenThresholdUnlimited verifies
// the behavior covered by maybe proactive context compaction still uses provider window when
// threshold unlimited.
func TestMaybeProactiveContextCompactionStillUsesProviderWindowWhenThresholdUnlimited(t *testing.T) {
	baseDir := t.TempDir()
	sess := session.New().WithWorkspaceRoot(baseDir)
	oldBody := strings.Repeat("legacy payment checkout billing subscription ", 18)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("old billing %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old billing answer %d %s", i, oldBody))}))
	}
	recentBody := strings.Repeat("typescript lsp diagnostics hover ", 5)
	for i := 0; i < proactivePreserveRecentMessages(ContextTaskSignal{TaskKind: ContextTaskDebug})/2; i++ {
		_ = sess.PushUserText(fmt.Sprintf("recent lsp %d %s", i, recentBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("recent lsp answer %d %s", i, recentBody))}))
	}

	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithAutoCompactionThreshold(UnlimitedAutoCompactionThreshold))

	if !rt.maybeProactiveContextCompaction(context.Background(), "debug root cause TypeScript LSP diagnostics failure") {
		t.Fatal("proactive compaction should still protect the provider context window when threshold is unlimited")
	}
}

// TestMaybeProactiveContextCompactionUsesGraphTaskContext verifies the behavior covered by
// maybe proactive context compaction uses graph task context.
func TestMaybeProactiveContextCompactionUsesGraphTaskContext(t *testing.T) {
	sess := session.New()
	oldBody := strings.Repeat("service run main go handler orchestration graph symbol ", 18)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("old implementation %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old answer %d %s", i, oldBody))}))
	}
	recentBody := strings.Repeat("unrelated checkout payment webhook billing ", 4)
	for i := 0; i < proactivePreserveRecentMessages(ContextTaskSignal{TaskKind: ContextTaskImplement})/2; i++ {
		_ = sess.PushUserText(fmt.Sprintf("recent unrelated %d %s", i, recentBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("recent answer %d %s", i, recentBody))}))
	}
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithPromptContextProvider(staticPromptContextProvider{
		taskContext: "Knowledge graph task context\nMatched symbols:\n- Method Service.Run (main.go:5)\nGraph suggested reads:\n- main.go",
	}))

	if rt.maybeProactiveContextCompaction(context.Background(), "update Run behavior") {
		t.Fatal("graph task context should keep older related implementation context when reserve pressure is low")
	}
}

// TestModelContextWindowForClientPrefersConfiguredEffectiveWindow verifies the behavior
// covered by model context window for client prefers configured effective window.
func TestModelContextWindowForClientPrefersConfiguredEffectiveWindow(t *testing.T) {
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

	if got := modelContextWindowForClient(client, UnlimitedAutoCompactionThreshold); got != 64_000 {
		t.Fatalf("modelContextWindowForClient = %d, want configured compact window", got)
	}
}

// TestRunTurnReturnsProactiveCompactionSummary verifies the behavior covered by run turn
// returns proactive compaction summary.
func TestRunTurnReturnsProactiveCompactionSummary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"investigating"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	baseDir := t.TempDir()
	sess := session.New().WithWorkspaceRoot(baseDir)
	oldBody := strings.Repeat("billing invoice checkout webhook payment ", 20)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("old billing %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old response %d %s", i, oldBody))}))
	}
	recentBody := strings.Repeat("home route page router frontend ", 5)
	for i := 0; i < proactivePreserveRecentMessages(ContextTaskSignal{TaskKind: ContextTaskDebug})/2; i++ {
		_ = sess.PushUserText(fmt.Sprintf("recent route %d %s", i, recentBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("recent route answer %d %s", i, recentBody))}))
	}
	rt := New(sess, newConversationTestClient(t, server.URL))

	summary, err := rt.RunTurn(context.Background(), "debug root cause home page returns 404")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if summary.AutoCompaction == nil {
		t.Fatal("AutoCompaction nil, want proactive event")
	}
	if summary.AutoCompaction.RemovedMessageCount == 0 {
		t.Fatalf("RemovedMessageCount = 0, event=%+v", summary.AutoCompaction)
	}
	if summary.AutoCompaction.Reason == "" || summary.AutoCompaction.TaskKind != string(ContextTaskDebug) {
		t.Fatalf("AutoCompaction = %+v, want reason and debug task kind", summary.AutoCompaction)
	}
}

// stringSliceContains implements the string slice contains operation.
func stringSliceContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// ledgerRangeSelected implements the ledger range selected operation.
func ledgerRangeSelected(ledger ContextLedger, start, end int) bool {
	for _, entry := range ledger.Entries {
		if entry.Start == start && entry.End == end {
			return entry.Selected
		}
	}
	return false
}

// newContextPlannerTestClient implements the new context planner test client operation.
func newContextPlannerTestClient(t *testing.T, model string) *api.Client {
	t.Helper()
	provider := config.ProviderAnthropic.String()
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
	return client
}
