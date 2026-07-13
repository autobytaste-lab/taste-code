// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Live integration tests against a vLLM server that exercise the full
// ConversationRuntime.RunTurn path (not just api.Client.SendMessage) to catch
// duplicate assistant text/reasoning deltas end-to-end.
//
// These tests reproduce the reported bug where the assistant message text and
// the thinking/reasoning block appear duplicated when using the vLLM provider.
// They stream through the real runtime layer (sendStreamMessage →
// buildAssistantMessage with a stream callback) and assert:
//
//   - The concatenated streamCallback text deltas exactly equal the final
//     persisted assistant message text (no extra/duplicated emission).
//   - The reasoning stream is not stacked cumulative snapshots.
//   - No single sentence appears more than once in either the text or
//     reasoning output (a strong duplication detector).
//
// Usage:
//
//	# Both provider paths (goai + openai-compat fallback)
//	VLLM_TEST_LIVE=1 \
//	VLLM_TEST_URL=http://192.168.100.103:8000/v1 \
//	VLLM_TEST_MODEL=nvidia/Qwen3.6-35B-A3B-NVFP4 \
//	go test -run TestVLLMDuplicateIntegration -v -count=1 ./internal/runtime/ -timeout 300s
//
// Tests are skipped unless VLLM_TEST_LIVE=1.

package runtime

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// ---------------------------------------------------------------------------
// vLLM test helpers (runtime-package copies of the api-package helpers)
// ---------------------------------------------------------------------------

func vllmDupTestURL(t *testing.T) string {
	t.Helper()
	if os.Getenv("VLLM_TEST_LIVE") != "1" {
		t.Skip("skipping live vLLM integration test; set VLLM_TEST_LIVE=1 to run")
	}
	url := os.Getenv("VLLM_TEST_URL")
	if url == "" {
		url = "http://192.168.100.103:8000/v1"
	}
	return url
}

func vllmDupTestModel(t *testing.T) string {
	t.Helper()
	if m := os.Getenv("VLLM_TEST_MODEL"); m != "" {
		return m
	}
	return "nvidia/Qwen3.6-35B-A3B-NVFP4"
}

// newVLLMDupRuntimeClient builds an api.Client configured for a live vLLM
// server with the given provider type ("vllm" for the openai-compat path, or
// "vllm-goai" for the goai library path).
func newVLLMDupRuntimeClient(t *testing.T, providerType string) *api.Client {
	t.Helper()
	baseURL := vllmDupTestURL(t)
	model := vllmDupTestModel(t)
	provider := "vllm"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				"vllm": {
					Type:      providerType,
					BaseURL:   baseURL,
					Auth:      "none",
					OpenAIAPI: "chat_completions",
				},
			},
			Models: map[string]config.ModelRegistryEntryConfig{
				model: {
					Model:         model,
					Provider:      provider,
					ContextWindow: 128_000,
				},
			},
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	if !reachable(t, baseURL+"/models") {
		t.Fatalf("vLLM server at %s is not reachable", baseURL)
	}
	return client
}

func reachable(t *testing.T, url string) bool {
	t.Helper()
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

// ---------------------------------------------------------------------------
// Duplication-detection helpers
// ---------------------------------------------------------------------------

// streamedTurn captures everything the streamCallback received during a RunTurn,
// separated by event type.
type streamedTurn struct {
	textDeltas      []string
	reasoningDeltas []string
	textEvents      int
	reasoningEvents int
	eventTypes      []types.EventType
}

func (s *streamedTurn) text() string       { return strings.Join(s.textDeltas, "") }
func (s *streamedTurn) reasoning() string  { return strings.Join(s.reasoningDeltas, "") }
func (s *streamedTurn) handle(event types.AssistantEvent) {
	s.eventTypes = append(s.eventTypes, event.Type)
	switch event.Type {
	case types.EventTextDelta:
		s.textEvents++
		s.textDeltas = append(s.textDeltas, event.TextDelta)
	case types.EventReasoningDelta:
		s.reasoningEvents++
		s.reasoningDeltas = append(s.reasoningDeltas, event.TextDelta)
	}
}

// assertNoStackedSnapshots detects the "cumulative snapshot" duplication pattern:
// each delta is a prefix/superset of the next ("Now", "Now I can", "Now I can see").
// In a healthy true-delta stream, no delta should contain the entirety of any
// later delta.
func assertNoStackedSnapshots(t *testing.T, label string, deltas []string) {
	t.Helper()
	for i := 0; i < len(deltas)-1; i++ {
		cur, next := deltas[i], deltas[i+1]
		if cur == "" || next == "" {
			continue
		}
		// If the current delta is a strict prefix of the next delta, the stream
		// is carrying cumulative snapshots, not true deltas.
		if len(next) > len(cur) && strings.HasPrefix(next, cur) {
			t.Errorf("%s stacked cumulative snapshot: delta[%d]=%q is a prefix of delta[%d]=%q",
				label, i, truncateDup(cur, 60), i+1, truncateDup(next, 60))
		}
	}
}

// assertNoDuplicatedSentences splits output into sentences and fails if any
// sentence appears more than once. This catches both double-emission (the same
// sentence repeated) and final-summary re-append. Short tokens (< 12 chars) and
// pure punctuation are skipped to avoid false positives.
func assertNoDuplicatedSentences(t *testing.T, label, output string) {
	t.Helper()
	output = strings.TrimSpace(output)
	if output == "" {
		return
	}
	seen := make(map[string]int)
	for _, raw := range strings.FieldsFunc(output, func(r rune) bool {
		return r == '.' || r == '!' || r == '?' || r == '\n' || r == '\r'
	}) {
		s := strings.TrimSpace(raw)
		s = strings.Trim(s, ".!?,;:\"'()[]{} \t")
		if len(s) < 12 {
			continue // skip short fragments / noise
		}
		key := strings.ToLower(s)
		seen[key]++
	}
	for s, count := range seen {
		if count > 1 {
			t.Errorf("%s contains duplicated sentence (%dx): %q", label, count, truncateDup(s, 100))
		}
	}
}

// assertStreamedMatchesSummary verifies the concatenated streamCallback text
// deltas exactly equal the final persisted assistant message text. A mismatch
// means the UI (which appends stream deltas) and the persisted message diverge —
// the primary symptom of duplicate display.
func assertStreamedMatchesSummary(t *testing.T, label string, streamed string, summaryMessages []types.ConversationMessage) {
	t.Helper()
	var summaryText string
	for _, msg := range summaryMessages {
		summaryText += msg.TextContent()
	}
	summaryText = strings.TrimSpace(summaryText)
	streamedTrimmed := strings.TrimSpace(streamed)
	if streamedTrimmed == "" && summaryText == "" {
		return
	}
	// The summary may legitimately contain slightly different whitespace; compare
	// on a whitespace-normalized basis.
	normalize := func(s string) string {
		return strings.Join(strings.Fields(s), " ")
	}
	if normalize(streamedTrimmed) != normalize(summaryText) {
		t.Errorf("%s streamed text != summary text\n  streamed (%d chars): %s\n  summary  (%d chars): %s",
			label, len(streamedTrimmed), truncateDup(streamedTrimmed, 200),
			len(summaryText), truncateDup(summaryText, 200))
	}
}

func truncateDup(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

// TestVLLMDuplicateIntegration_GoAIRunTurn exercises the goai vLLM provider
// path through the full ConversationRuntime.RunTurn with a stream callback.
func TestVLLMDuplicateIntegration_GoAIRunTurn(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMDupRuntimeClient(t, "vllm-goai")
	t.Logf("goai path: provider=%s baseURL=%s model=%s",
		client.Provider(), client.BaseURL(), client.Model())

	sess := session.New()
	rt := New(sess, client)
	captured := &streamedTurn{}
	summary, err := rt.RunTurn(context.Background(),
		"Reply with exactly one short sentence: 'Hello world.' Do not repeat yourself.",
		WithStreamCallback(captured.handle),
	)
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	streamedText := captured.text()
	t.Logf("goai streamed text (%d deltas, %d chars): %q",
		captured.textEvents, len(streamedText), truncateDup(streamedText, 300))
	t.Logf("goai reasoning (%d deltas, %d chars): %q",
		captured.reasoningEvents, len(captured.reasoning()), truncateDup(captured.reasoning(), 300))

	if streamedText == "" && captured.reasoning() == "" {
		t.Fatal("RunTurn produced no streamed text or reasoning")
	}

	// Core assertions: no stacked snapshots, no duplicated sentences, streamed
	// text must match the persisted summary.
	assertNoStackedSnapshots(t, "goai text", captured.textDeltas)
	assertNoStackedSnapshots(t, "goai reasoning", captured.reasoningDeltas)
	assertNoDuplicatedSentences(t, "goai text", streamedText)
	assertNoDuplicatedSentences(t, "goai reasoning", captured.reasoning())
	assertStreamedMatchesSummary(t, "goai", streamedText, summary.AssistantMessages)
}

// TestVLLMDuplicateIntegration_OpenAICompatRunTurn exercises the openai-compat
// fallback path (provider type "vllm") through RunTurn. This is the path that
// was missing reasoning-snapshot dedup and is the most likely source of the
// reported duplication.
func TestVLLMDuplicateIntegration_OpenAICompatRunTurn(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMDupRuntimeClient(t, "vllm")
	t.Logf("openai-compat path: provider=%s baseURL=%s model=%s",
		client.Provider(), client.BaseURL(), client.Model())

	sess := session.New()
	rt := New(sess, client)
	captured := &streamedTurn{}
	summary, err := rt.RunTurn(context.Background(),
		"Reply with exactly one short sentence: 'Hello world.' Do not repeat yourself.",
		WithStreamCallback(captured.handle),
	)
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	streamedText := captured.text()
	t.Logf("openai-compat streamed text (%d deltas, %d chars): %q",
		captured.textEvents, len(streamedText), truncateDup(streamedText, 300))
	t.Logf("openai-compat reasoning (%d deltas, %d chars): %q",
		captured.reasoningEvents, len(captured.reasoning()), truncateDup(captured.reasoning(), 300))

	if streamedText == "" && captured.reasoning() == "" {
		t.Fatal("RunTurn produced no streamed text or reasoning")
	}

	assertNoStackedSnapshots(t, "openai-compat text", captured.textDeltas)
	assertNoStackedSnapshots(t, "openai-compat reasoning", captured.reasoningDeltas)
	assertNoDuplicatedSentences(t, "openai-compat text", streamedText)
	assertNoDuplicatedSentences(t, "openai-compat reasoning", captured.reasoning())
	assertStreamedMatchesSummary(t, "openai-compat", streamedText, summary.AssistantMessages)
}

// TestVLLMDuplicateIntegration_MultiTurnConversation runs a two-turn
// conversation to catch duplication that only surfaces across turns (e.g. the
// previous assistant message leaking into the next turn's context and being
// re-emitted).
func TestVLLMDuplicateIntegration_MultiTurnConversation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMDupRuntimeClient(t, "vllm-goai")
	sess := session.New()
	rt := New(sess, client)

	prompts := []string{
		"Reply with exactly: 'First answer.' Nothing else.",
		"Reply with exactly: 'Second answer.' Nothing else.",
	}
	for i, prompt := range prompts {
		captured := &streamedTurn{}
		summary, err := rt.RunTurn(context.Background(), prompt,
			WithStreamCallback(captured.handle),
		)
		if err != nil {
			t.Fatalf("RunTurn turn %d: %v", i, err)
		}
		streamedText := captured.text()
		t.Logf("turn %d streamed (%d deltas): %q", i, captured.textEvents, truncateDup(streamedText, 200))

		assertNoStackedSnapshots(t, fmt.Sprintf("turn %d text", i), captured.textDeltas)
		assertNoDuplicatedSentences(t, fmt.Sprintf("turn %d text", i), streamedText)
		assertStreamedMatchesSummary(t, fmt.Sprintf("turn %d", i), streamedText, summary.AssistantMessages)

		// The streamed text should not contain content from the *other* turn.
		other := "Second answer."
		if i == 1 {
			other = "First answer."
		}
		if strings.Contains(strings.ToLower(streamedText), strings.ToLower(other)) {
			t.Errorf("turn %d streamed text leaked content from the other turn: contains %q", i, other)
		}
	}
}
