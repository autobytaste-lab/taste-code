package runtime

import (
	"context"
	"encoding/json"
	"fmt"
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

func TestDecideProactiveCompactionKeepsRelevantHistoryWithEnoughBudget(t *testing.T) {
	signal := BuildContextTaskSignal("continue TypeScript LSP diagnostics hover implementation")
	forecast := ForecastContextBudget(signal, 80_000, 256_000, 16_000)

	decision := DecideProactiveCompaction(signal, forecast, 50_000, 100_000, 0.35, 0.2, false)

	if decision.Kind != ContextCompactionNoOp {
		t.Fatalf("decision = %q, want no-op", decision.Kind)
	}
}

func TestDecideProactiveCompactionTaskShift(t *testing.T) {
	signal := BuildContextTaskSignal("new task: debug TypeScript LSP diagnostics")
	forecast := ForecastContextBudget(signal, 120_000, 256_000, 16_000)

	decision := DecideProactiveCompaction(signal, forecast, 70_000, 130_000, 0.01, 0.08, true)

	if decision.Kind != ContextCompactionTaskShift {
		t.Fatalf("decision = %q, want task-shift compaction", decision.Kind)
	}
}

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

	if !rt.maybeProactiveContextCompaction("debug root cause why home page route returns 404") {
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
}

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
	if !rt.maybeProactiveContextCompaction("new task: debug internal/runtime/context_planner.go root cause route 404") {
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

	if !rt.maybeProactiveContextCompaction("debug root cause TypeScript LSP diagnostics failure") {
		t.Fatal("proactive compaction should still protect the provider context window when threshold is unlimited")
	}
}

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

	if rt.maybeProactiveContextCompaction("update Run behavior") {
		t.Fatal("graph task context should keep older related implementation context when reserve pressure is low")
	}
}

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

func stringSliceContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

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
