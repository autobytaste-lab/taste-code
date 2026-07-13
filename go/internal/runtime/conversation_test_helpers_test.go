// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Shared conversation runtime test clients, repositories, executors, and assertions.
package runtime

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// newConversationTestClient implements the new conversation test client operation.
func newConversationTestClient(t *testing.T, baseURL string) *api.Client {
	t.Helper()

	model := "claude-sonnet-4-20250514"
	provider := config.ProviderAnthropic.String()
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

// newConversationTestClientWithCompactWindow implements the new conversation test client with
// compact window operation.
func newConversationTestClientWithCompactWindow(t *testing.T, baseURL string, compactWindow uint32) *api.Client {
	t.Helper()

	model := "claude-sonnet-4-20250514"
	provider := config.ProviderAnthropic.String()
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
					CompactContextWindow: compactWindow,
				},
			},
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	return client
}

// newLocalResponsesConversationTestClient implements the new local responses conversation test
// client operation.
func newLocalResponsesConversationTestClient(t *testing.T, baseURL string) *api.Client {
	t.Helper()
	t.Setenv("OPENAI_BASE_URL", "")

	model := "qwopus3.6-35b-a3b-v1"
	provider := "local"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			Providers: map[string]config.ProviderEndpointConfig{
				provider: {
					Type:      "openai-compatible",
					BaseURL:   baseURL,
					Auth:      "none",
					Local:     true,
					OpenAIAPI: "responses",
				},
			},
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	return client
}

// newOpenAIResponsesConversationTestClient implements the new open ai responses conversation
// test client operation.
func newOpenAIResponsesConversationTestClient(t *testing.T, baseURL string) *api.Client {
	t.Helper()
	t.Setenv("OPENAI_API_KEY", "sk-test")
	t.Setenv("OPENAI_BASE_URL", "")

	model := "gpt-4.1"
	provider := config.ProviderOpenAI.String()
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
			OpenAIAPI:       "responses",
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	return client
}

// newOpenAICompatibleChatConversationTestClient implements the new open ai compatible chat
// conversation test client operation.
func newOpenAICompatibleChatConversationTestClient(t *testing.T, baseURL string) *api.Client {
	t.Helper()
	t.Setenv("OPENAI_API_KEY", "sk-test")
	t.Setenv("OPENAI_BASE_URL", "")

	model := "gpt-4o"
	provider := config.ProviderOpenAI.String()
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
			OpenAIAPI:       "chat_completions",
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	return client
}

// newLocalOpenAICompatibleChatConversationTestClient implements the new local open ai
// compatible chat conversation test client operation.
func newLocalOpenAICompatibleChatConversationTestClient(t *testing.T, baseURL string) *api.Client {
	t.Helper()
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")

	model := "local-chat-model"
	provider := "lmstudio"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			Providers: map[string]config.ProviderEndpointConfig{
				provider: {
					Type:      "openai-compatible",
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
	return client
}

func newVLLMChatConversationTestClientWithCompactWindow(t *testing.T, baseURL string, compactWindow uint32) *api.Client {
	t.Helper()
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")

	model := "local"
	provider := "vllm"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			Providers: map[string]config.ProviderEndpointConfig{
				provider: {
					Type:      "vllm",
					BaseURL:   strings.TrimRight(baseURL, "/") + "/v1",
					Auth:      "none",
					Local:     true,
					OpenAIAPI: "chat_completions",
				},
			},
			Models: map[string]config.ModelRegistryEntryConfig{
				model: {
					Model:                model,
					Provider:             provider,
					ContextWindow:        200_000,
					CompactContextWindow: compactWindow,
				},
			},
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	return client
}

// writeSSE implements the write sse operation.
func writeSSE(t *testing.T, w http.ResponseWriter, events ...string) {
	t.Helper()

	w.Header().Set("Content-Type", "text/event-stream")
	for _, event := range events {
		if _, err := fmt.Fprintf(w, "data: %s\n\n", event); err != nil {
			t.Fatalf("write SSE event: %v", err)
		}
	}
}

type recordingSessionRepository struct {
	appended         []types.ConversationMessage
	snapshots        int
	snapshotMessages [][]types.ConversationMessage
}

// recordingSessionRepository.Create creates create for the recordingSessionRepository receiver.
func (r *recordingSessionRepository) Create(context.Context, persist.CreateSessionRequest) (persist.LoadedSession, error) {
	return persist.LoadedSession{}, nil
}

// recordingSessionRepository.Load loads data for load for the recordingSessionRepository receiver.
func (r *recordingSessionRepository) Load(context.Context, persist.SessionRef) (persist.LoadedSession, error) {
	return persist.LoadedSession{}, nil
}

// recordingSessionRepository.List lists list for the recordingSessionRepository receiver.
func (r *recordingSessionRepository) List(context.Context, persist.ListSessionsQuery) ([]persist.SessionSummary, error) {
	return nil, nil
}

// recordingSessionRepository.SaveSnapshot persists data for snapshot for the
// recordingSessionRepository receiver.
func (r *recordingSessionRepository) SaveSnapshot(_ context.Context, _ persist.SessionHandle, sess *session.Session) error {
	r.snapshots++
	r.snapshotMessages = append(r.snapshotMessages, cloneTestMessages(sess.Messages))
	return nil
}

// recordingSessionRepository.AppendMessage appends message for the recordingSessionRepository
// receiver.
func (r *recordingSessionRepository) AppendMessage(_ context.Context, _ persist.SessionHandle, msg types.ConversationMessage) error {
	r.appended = append(r.appended, msg)
	return nil
}

// recordingSessionRepository.AppendPrompt appends prompt for the recordingSessionRepository receiver.
func (r *recordingSessionRepository) AppendPrompt(context.Context, persist.SessionHandle, session.SessionPromptEntry) error {
	return nil
}

// recordingSessionRepository.Fork implements the fork operation for the
// recordingSessionRepository receiver.
func (r *recordingSessionRepository) Fork(context.Context, persist.SessionHandle, persist.ForkSessionRequest) (persist.LoadedSession, error) {
	return persist.LoadedSession{}, nil
}

// recordingSessionRepository.Archive implements the archive operation for the
// recordingSessionRepository receiver.
func (r *recordingSessionRepository) Archive(context.Context, persist.SessionHandle) error {
	return nil
}

// recordingSessionRepository.Delete deletes delete for the recordingSessionRepository receiver.
func (r *recordingSessionRepository) Delete(context.Context, persist.SessionHandle) error {
	return nil
}

// recordingSessionRepository.Prune implements the prune operation for the
// recordingSessionRepository receiver.
func (r *recordingSessionRepository) Prune(context.Context, persist.PruneSessionsQuery) error {
	return nil
}

func cloneTestMessages(messages []types.ConversationMessage) []types.ConversationMessage {
	if len(messages) == 0 {
		return nil
	}
	cloned := make([]types.ConversationMessage, len(messages))
	for i, msg := range messages {
		cloned[i] = msg
		if len(msg.Blocks) > 0 {
			cloned[i].Blocks = append([]types.ContentBlock(nil), msg.Blocks...)
		}
	}
	return cloned
}

// appendCompactableConversation implements the append compactable conversation operation.
func appendCompactableConversation(sess *session.Session, pairs int) {
	body := strings.Repeat("compactable conversation history ", 20)
	for i := 0; i < pairs; i++ {
		_ = sess.PushUserText(fmt.Sprintf("user %d %s", i, body))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("assistant %d %s", i, body))}))
	}
}

type staticPromptContextProvider struct {
	branch      string
	status      string
	info        string
	taskContext string
}

// staticPromptContextProvider.GetGitBranch returns git branch for the
// staticPromptContextProvider receiver.
func (p staticPromptContextProvider) GetGitBranch() (string, error) {
	return p.branch, nil
}

// staticPromptContextProvider.GetGitStatus returns git status for the
// staticPromptContextProvider receiver.
func (p staticPromptContextProvider) GetGitStatus() (string, error) {
	return p.status, nil
}

// staticPromptContextProvider.GetFileTree returns file tree for the
// staticPromptContextProvider receiver.
func (p staticPromptContextProvider) GetFileTree(root string) (string, error) {
	return "", nil
}

// staticPromptContextProvider.GetRecentFiles returns recent files for the
// staticPromptContextProvider receiver.
func (p staticPromptContextProvider) GetRecentFiles(limit int) ([]string, error) {
	return nil, nil
}

// staticPromptContextProvider.GetWorkspaceInfo returns workspace info for the
// staticPromptContextProvider receiver.
func (p staticPromptContextProvider) GetWorkspaceInfo() (string, error) {
	return p.info, nil
}

// staticPromptContextProvider.GetTaskContext returns task context for the
// staticPromptContextProvider receiver.
func (p staticPromptContextProvider) GetTaskContext(query string) (string, error) {
	return p.taskContext, nil
}

type invalidatingPromptContextProvider struct {
	staticPromptContextProvider
	invalidations int32
}

// invalidatingPromptContextProvider.Invalidate implements the invalidate operation for the
// invalidatingPromptContextProvider receiver.
func (p *invalidatingPromptContextProvider) Invalidate() {
	atomic.AddInt32(&p.invalidations, 1)
}

type fakeToolExecutor struct {
	output string
	err    error
}

// fakeToolExecutor.Execute implements the execute operation for the fakeToolExecutor receiver.
func (e fakeToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	return e.output, e.err
}

type refreshingRuntimeDefinitionToolExecutor struct {
	fakeToolExecutor
	definitions [][]RuntimeToolDefinition
	index       atomic.Int32
}

func (e *refreshingRuntimeDefinitionToolExecutor) RuntimeToolDefinitions(ctx context.Context) ([]RuntimeToolDefinition, error) {
	i := int(e.index.Add(1)) - 1
	if i < 0 {
		i = 0
	}
	if i >= len(e.definitions) {
		i = len(e.definitions) - 1
	}
	if i < 0 {
		return nil, nil
	}
	return e.definitions[i], nil
}

type sequenceToolExecutor struct {
	outputs []string
	err     error
	index   atomic.Int32
}

func (e *sequenceToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	if e.err != nil {
		return "", e.err
	}
	i := int(e.index.Add(1)) - 1
	if i < 0 || i >= len(e.outputs) {
		return "", fmt.Errorf("unexpected tool execution %d for %s", i+1, toolName)
	}
	return e.outputs[i], nil
}

type blockingToolExecutor struct {
	started chan<- string
	release <-chan struct{}
}

// blockingToolExecutor.Execute implements the execute operation for the blockingToolExecutor receiver.
func (e blockingToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	select {
	case e.started <- toolName:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	select {
	case <-e.release:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	return "ok " + toolName, nil
}

type releaseByToolExecutor struct {
	started  chan<- string
	releases map[string]<-chan struct{}
}

// releaseByToolExecutor.Execute implements the execute operation for the releaseByToolExecutor
// receiver.
func (e releaseByToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	select {
	case e.started <- toolName:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if release := e.releases[toolName]; release != nil {
		select {
		case <-release:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return "ok " + toolName, nil
}

type failingToolDiagnosticsRecorder struct{}

// failingToolDiagnosticsRecorder.RecordToolFailure implements the record tool failure
// operation for the failingToolDiagnosticsRecorder receiver.
func (f failingToolDiagnosticsRecorder) RecordToolFailure(ToolErrorDiagnosticEvent) error {
	return fmt.Errorf("diagnostics write failed")
}

type staticHookRunner struct {
	pre *HookResult
}

// staticHookRunner.RunPreToolUse runs pre tool use for the staticHookRunner receiver.
func (h staticHookRunner) RunPreToolUse(toolName, input string, abortSignal *HookAbortSignal) *HookResult {
	if h.pre == nil {
		return &HookResult{}
	}
	return h.pre
}

// staticHookRunner.RunPostToolUse runs post tool use for the staticHookRunner receiver.
func (h staticHookRunner) RunPostToolUse(toolName, input, output string, abortSignal *HookAbortSignal) *HookResult {
	return &HookResult{}
}

// staticHookRunner.RunPostToolUseFailure runs post tool use failure for the staticHookRunner receiver.
func (h staticHookRunner) RunPostToolUseFailure(toolName, input, errorOutput string, abortSignal *HookAbortSignal) *HookResult {
	return &HookResult{}
}

// staticHookRunner.RunPreToolUseWithContext runs pre tool use with context for the
// staticHookRunner receiver.
func (h staticHookRunner) RunPreToolUseWithContext(toolName, input string, abortSignal *HookAbortSignal, reporter HookProgressReporter) *HookResult {
	return h.RunPreToolUse(toolName, input, abortSignal)
}

// staticHookRunner.RunPostToolUseWithContext runs post tool use with context for the
// staticHookRunner receiver.
func (h staticHookRunner) RunPostToolUseWithContext(toolName, input, output string, abortSignal *HookAbortSignal, reporter HookProgressReporter) *HookResult {
	return h.RunPostToolUse(toolName, input, output, abortSignal)
}

// staticHookRunner.RunPostToolUseFailureWithContext runs post tool use failure with context
// for the staticHookRunner receiver.
func (h staticHookRunner) RunPostToolUseFailureWithContext(toolName, input, errorOutput string, abortSignal *HookAbortSignal, reporter HookProgressReporter) *HookResult {
	return h.RunPostToolUseFailure(toolName, input, errorOutput, abortSignal)
}

// diagnosticsIssuesPath implements the diagnostics issues path operation.
func diagnosticsIssuesPath(root, sessionID string) string {
	return filepath.Join(root, ".tastecode", "doctor", sessionID, "issues.json")
}

// assertNoDiagnosticsSummary implements the assert no diagnostics summary operation.
func assertNoDiagnosticsSummary(t *testing.T, root, sessionID string) {
	t.Helper()
	path := diagnosticsIssuesPath(root, sessionID)
	if _, err := os.Stat(path); err == nil {
		t.Fatalf("diagnostics summary exists at %s", path)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat diagnostics summary: %v", err)
	}
}

// waitForToolStart implements the wait for tool start operation.
func waitForToolStart(t *testing.T, started <-chan string) {
	t.Helper()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for parallel tool start")
	}
}

// waitForToolResult implements the wait for tool result operation.
func waitForToolResult(t *testing.T, results <-chan string) string {
	t.Helper()
	select {
	case result := <-results:
		return result
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for streamed tool result")
		return ""
	}
}

func traceHasFeatureAction(events []TelemetryEvent, namespace string, action string) bool {
	return findTraceFeatureAction(events, namespace, action) != nil
}

func findSessionTraceRecord(events []TelemetryEvent, name string) *SessionTraceRecord {
	for _, event := range events {
		record := event.SessionTraceRecord
		if record != nil && record.Name == name {
			return record
		}
	}
	return nil
}

func findTraceFeatureAction(events []TelemetryEvent, namespace string, action string) *SessionTraceRecord {
	for _, event := range events {
		record := event.SessionTraceRecord
		if record == nil || record.Name != "feature_event" {
			continue
		}
		if record.Attributes["namespace"] == namespace && record.Attributes["action"] == action {
			return record
		}
	}
	return nil
}

// providerRequestMessagesText implements the provider request messages text operation.
func providerRequestMessagesText(messages []interface{}) string {
	var out strings.Builder
	for _, raw := range messages {
		msg, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		switch content := msg["content"].(type) {
		case string:
			out.WriteString(content)
			out.WriteByte('\n')
		case []interface{}:
			for _, rawBlock := range content {
				block, ok := rawBlock.(map[string]interface{})
				if !ok {
					continue
				}
				if text, _ := block["text"].(string); text != "" {
					out.WriteString(text)
					out.WriteByte('\n')
				}
			}
		}
	}
	return out.String()
}
