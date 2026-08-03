// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist/configured"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const (
	agentLiveConversationPreviewMinInterval = 200 * time.Millisecond
	agentDoctorDiagnosticsSource            = "runtime.sub_agent"
	agentDoctorDiagnosticsToolName          = "agent"
)

// init performs package initialization before normal execution starts.
func init() {
	installRuntimeAgentRunner()
}

// installRuntimeAgentRunner implements the install runtime agent runner operation.
func installRuntimeAgentRunner() func() {
	return tools.InstallAgentJobRunner(runRuntimeBackedAgent)
}

// runRuntimeBackedAgent implements the run runtime backed agent operation.
func runRuntimeBackedAgent(_ *tools.AgentStore, job *tools.AgentJob) error {
	if job == nil {
		return fmt.Errorf("agent job is nil")
	}
	workspaceDir := strings.TrimSpace(job.WorkspaceDir)
	if workspaceDir == "" {
		workspaceDir = strings.TrimSpace(job.Manifest.WorkspaceDir)
	}
	if workspaceDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("get cwd: %w", err)
		}
		workspaceDir = cwd
	}
	cfg, err := config.LoadFromDir(workspaceDir)
	if err != nil {
		return failRuntimeBackedAgent(workspaceDir, job, fmt.Errorf("load config: %w", err))
	}
	applyAgentBadgerPersistencePath(cfg, job.Manifest)
	attempts := agentRunAttempts(cfg, job.Manifest)
	logger.Default().Debug("runtime agent starting",
		"agent_id", job.Manifest.AgentID,
		"name", job.Manifest.Name,
		"workspace_dir", workspaceDir,
		"badger_path", job.Manifest.BadgerPath,
		"attempt_count", len(attempts),
		"responsibility", stringPtrTrim(job.Manifest.Responsibility),
		"privacy", stringPtrTrim(job.Manifest.Privacy),
	)
	var lastErr error
	for idx, attempt := range attempts {
		logger.Default().Debug("runtime agent route attempt",
			"agent_id", job.Manifest.AgentID,
			"attempt_index", idx,
			"attempt_count", len(attempts),
			"model_entry_id", attempt.ModelEntryID,
			"provider", attempt.Provider,
			"model", attempt.Model,
			"base_url", attempt.BaseURL,
			"required_capabilities", attempt.Required,
		)
		attemptCfg := applyAgentRunAttempt(cfg, attempt)
		client, err := api.NewClient(attemptCfg)
		if err != nil {
			lastErr = fmt.Errorf("create api client: %w", err)
			if idx+1 < len(attempts) {
				recordAgentFallbackAttempt(&job.Manifest, attempt, lastErr)
				continue
			}
			finalErr := fmt.Errorf("%w%s", lastErr, agentModelSwitchGuidance(cfg, job.Manifest, attempts))
			return failRuntimeBackedAgent(workspaceDir, job, finalErr)
		}
		if missing := missingAgentRequiredCapabilities(client, attempt); len(missing) > 0 {
			lastErr = fmt.Errorf("model %s is missing required capabilities: %s", client.Model(), strings.Join(missing, ", "))
			if idx+1 < len(attempts) {
				recordAgentFallbackAttempt(&job.Manifest, attempt, lastErr)
				continue
			}
			finalErr := fmt.Errorf("%w%s", lastErr, agentModelSwitchGuidance(cfg, job.Manifest, attempts))
			return failRuntimeBackedAgent(workspaceDir, job, finalErr)
		}
		tracker := &agentRunTracker{}
		err = runRuntimeBackedAgentWithClient(workspaceDir, client, job, tracker, cfg)
		if err == nil {
			logger.Default().Debug("runtime agent attempt completed", "agent_id", job.Manifest.AgentID, "attempt_index", idx, "model", attempt.Model, "provider", attempt.Provider)
			return nil
		}
		lastErr = err
		logger.Default().Debug("runtime agent attempt failed", "agent_id", job.Manifest.AgentID, "attempt_index", idx, "model", attempt.Model, "provider", attempt.Provider, "error", err.Error(), "can_fallback", tracker.canFallback())
		if idx+1 < len(attempts) && tracker.canFallback() {
			recordAgentFallbackAttempt(&job.Manifest, attempt, err)
			continue
		}
		finalErr := fmt.Errorf("%w%s", err, agentModelSwitchGuidance(cfg, job.Manifest, attempts))
		return failRuntimeBackedAgent(workspaceDir, job, finalErr)
	}
	if lastErr != nil {
		finalErr := fmt.Errorf("%w%s", lastErr, agentModelSwitchGuidance(cfg, job.Manifest, attempts))
		return failRuntimeBackedAgent(workspaceDir, job, finalErr)
	}
	finalErr := fmt.Errorf("agent has no runnable model route%s", agentModelSwitchGuidance(cfg, job.Manifest, attempts))
	return failRuntimeBackedAgent(workspaceDir, job, finalErr)
}

// applyAgentBadgerPersistencePath routes Badger-backed session persistence for a
// team-agent lane to the per-agent directory recorded in its manifest. This
// preserves the user's selected backend while ensuring parallel lanes do not
// contend for the same Badger file lock.
func applyAgentBadgerPersistencePath(cfg *config.RuntimeConfig, manifest tools.AgentOutput) {
	if cfg == nil {
		return
	}
	path := strings.TrimSpace(manifest.BadgerPath)
	if path == "" {
		return
	}
	if !strings.EqualFold(strings.TrimSpace(cfg.FeatureConfig.SessionPersistence.Backend), "badger") {
		return
	}
	if !filepath.IsAbs(path) {
		base := strings.TrimSpace(manifest.WorkspaceDir)
		if base == "" {
			base = strings.TrimSpace(manifest.TeamWorkspaceRoot)
		}
		if base == "" {
			if cwd, err := os.Getwd(); err == nil {
				base = cwd
			}
		}
		path = filepath.Join(base, path)
	}
	cfg.FeatureConfig.SessionPersistence.BadgerPath = filepath.Clean(path)
}

// agentSessionRepositoryOption opens the configured session repository for a
// runtime-backed agent when the user selected a backend-neutral persistence
// backend. JSONL remains on the legacy per-agent session file path above.
func agentSessionRepositoryOption(ctx context.Context, cfg *config.RuntimeConfig, workspaceDir string, sess *session.Session) (Option, func() error, error) {
	if cfg == nil || sess == nil {
		return nil, nil, nil
	}
	resolver := configured.NewResolver(cfg.FeatureConfig.SessionPersistence, workspaceDir)
	backend := resolver.Backend()
	if backend == persist.BackendJSONL {
		return nil, resolver.Close, nil
	}
	repo, err := resolver.Repository(ctx, workspaceDir)
	if err != nil {
		_ = resolver.Close()
		return nil, nil, err
	}
	handle := persist.SessionHandle{
		ID:            sess.SessionID,
		WorkspaceRoot: workspaceDir,
		Backend:       backend,
	}
	return WithSessionRepository(repo, handle), resolver.Close, nil
}

// failRuntimeBackedAgent implements the fail runtime backed agent operation.
func failRuntimeBackedAgent(workspaceDir string, job *tools.AgentJob, cause error) error {
	writeAgentFailureConversationPreview(job, cause)
	if job != nil {
		markRuntimeAgentFailed(&job.Manifest, cause)
	}
	recordRuntimeAgentDoctorFailure(workspaceDir, job, cause)
	return cause
}

// runRuntimeBackedAgentWithClient implements the run runtime backed agent with client operation.
func runRuntimeBackedAgentWithClient(workspaceDir string, client *api.Client, job *tools.AgentJob, tracker *agentRunTracker, cfg *config.RuntimeConfig) error {
	updateAgentCurrentActivity(&job.Manifest, "starting runtime")
	logger.Default().Debug("runtime agent client ready",
		"agent_id", job.Manifest.AgentID,
		"workspace_dir", workspaceDir,
		"provider", client.Provider().String(),
		"model", client.Model(),
	)
	agentSession := session.New()
	if diagnosticsSessionID := agentDoctorDiagnosticsSessionID(job); diagnosticsSessionID != "" {
		agentSession.SessionID = diagnosticsSessionID
	}
	agentSession.WithWorkspaceRoot(workspaceDir)
	liveConversationPath := ""
	if job.Manifest.ManifestFile != "" {
		manifestDir := filepath.Dir(job.Manifest.ManifestFile)
		sessionPath := filepath.Join(manifestDir, job.Manifest.AgentID+".session.jsonl")
		agentSession.WithPersistencePath(sessionPath)
		liveConversationPath = filepath.Join(manifestDir, job.Manifest.AgentID+".conversation.json")
		logger.Default().Debug("runtime agent progress tracking initialized",
			"agent_id", job.Manifest.AgentID,
			"manifest_file", job.Manifest.ManifestFile,
			"session_path", sessionPath,
			"live_conversation_path", liveConversationPath,
		)
		writeAgentLiveConversationPreview(liveConversationPath, []teamAgentConversationLine{
			{Role: "user", Text: compactAgentConversationText(job.Prompt)},
			{Role: "assistant", Text: "Starting runtime agent…"},
		})
	} else {
		logger.Default().Debug("runtime agent progress tracking limited",
			"agent_id", job.Manifest.AgentID,
			"reason", "manifest_file_empty",
		)
	}

	allowedTools := allowedToolNamesForAgentJob(job.AllowedTools)
	jobSystemPrompt := agentSystemPromptForClient(job.SystemPrompt, client, allowedTools)
	subagentExecutor := NewSubagentToolExecutorForWorkspace(workspaceDir, allowedTools)
	trackingExecutor := &mutationTrackingToolExecutor{inner: subagentExecutor, tracker: tracker}
	profile := BuildTaskContextProfile(job.Prompt, stringPtrTrim(job.Manifest.SubagentType), stringPtrTrim(job.Manifest.Responsibility))
	filteredContext := filteredProjectContextForAgent(workspaceDir, profile)
	runtimeOptions := []Option{
		WithAllowedTools(allowedTools),
		WithToolExecutor(trackingExecutor),
		WithPermissionPolicy(NewPermissionPolicy(PermissionDangerFull, nil, nil, nil)),
		WithProjectContext(filteredContext.Context),
	}
	var sessionRepoCloser func() error
	if repoOption, closer, err := agentSessionRepositoryOption(context.Background(), cfg, workspaceDir, agentSession); err != nil {
		return fmt.Errorf("open agent session persistence: %w", err)
	} else {
		if repoOption != nil {
			runtimeOptions = append(runtimeOptions, repoOption)
		}
		sessionRepoCloser = closer
	}
	if sessionRepoCloser != nil {
		defer sessionRepoCloser()
	}
	if recorder := newAgentDoctorDiagnosticsRecorder(workspaceDir, job); recorder != nil {
		runtimeOptions = append(runtimeOptions, WithToolErrorDiagnostics(recorder))
	}
	rt := New(agentSession, client, runtimeOptions...)

	var streamed strings.Builder
	var usage types.TokenUsage
	var liveLines []teamAgentConversationLine
	lastPreviewWrite := time.Time{}
	appendLiveLine := func(role, text string) {
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		liveLines = append(liveLines, teamAgentConversationLine{Role: role, Text: text})
		const maxLiveLines = 80
		if len(liveLines) > maxLiveLines {
			liveLines = liveLines[len(liveLines)-maxLiveLines:]
		}
	}
	appendLiveLine("user", job.Prompt)
	writeLivePreview := func(force bool) {
		if liveConversationPath == "" {
			return
		}
		now := time.Now()
		if !force && !lastPreviewWrite.IsZero() && now.Sub(lastPreviewWrite) < agentLiveConversationPreviewMinInterval {
			return
		}
		lastPreviewWrite = now
		assistantText := streamed.String()
		if strings.TrimSpace(assistantText) == "" {
			assistantText = job.Result
		}
		if strings.TrimSpace(assistantText) == "" {
			assistantText = agentActivityPreviewText(job.Manifest.CurrentActivity)
		}
		lines := append([]teamAgentConversationLine(nil), liveLines...)
		if strings.TrimSpace(assistantText) != "" {
			if len(lines) > 0 && lines[len(lines)-1].Role == "assistant" {
				lines[len(lines)-1].Text = assistantText
			} else {
				lines = append(lines, teamAgentConversationLine{Role: "assistant", Text: assistantText})
			}
		}
		writeAgentLiveConversationPreview(liveConversationPath, lines)
	}
	runCtx := job.Context
	if runCtx == nil {
		runCtx = context.Background()
	}
	summary, err := rt.RunTurn(runCtx, job.Prompt,
		WithSystemPrompt(jobSystemPrompt),
		WithStreamCallback(func(event types.AssistantEvent) {
			updateAgentUsageFromEvent(&job.Manifest, &usage, event)
			updateAgentActivityFromEvent(&job.Manifest, event)
			recordAgentLaneEventFromAssistantEvent(&job.Manifest, event)
			if tracker != nil {
				tracker.observeEvent(event)
			}
			logRuntimeAgentProgressEvent(job.Manifest.AgentID, event, streamed.Len())
			switch event.Type {
			case types.EventToolUse:
				appendLiveLine("tool", agentToolUsePreviewText(event))
				writeLivePreview(true)
			case types.EventToolResult:
				appendLiveLine("tool", agentToolResultPreviewText(event))
				writeLivePreview(true)
			}
			if event.IsText() {
				streamed.WriteString(event.TextDelta)
				writeLivePreview(false)
			}
		}),
	)
	if err != nil {
		logger.Default().Debug("runtime agent turn failed",
			"agent_id", job.Manifest.AgentID,
			"status", job.Manifest.Status,
			"current_activity", job.Manifest.CurrentActivity,
			"manifest_file", job.Manifest.ManifestFile,
			"workspace_dir", workspaceDir,
			"streamed_chars", streamed.Len(),
			"error", err.Error(),
		)
		result := strings.TrimSpace(agentTurnSummaryAssistantText(summary))
		if result == "" {
			result = strings.TrimSpace(streamed.String())
		}
		if result == "" {
			result = fmt.Sprintf("Runtime agent stopped before a final assistant response: %s", err.Error())
		}
		job.Result = result
		writeAgentFinalConversationPreview(liveConversationPath, job, nil, result)
		updateAgentCurrentActivity(&job.Manifest, "runtime error")
		return err
	}

	result := strings.TrimSpace(streamed.String())
	if result == "" {
		result = strings.TrimSpace(agentTurnSummaryAssistantText(summary))
	}
	if result == "" {
		result = strings.TrimSpace(turnSummaryText(summary))
	}
	if result == "" {
		result = "Agent completed without text output."
	}
	job.Result = result
	writeAgentFinalConversationPreview(liveConversationPath, job, agentSession, result)
	updateAgentCurrentActivity(&job.Manifest, "writing result")
	logger.Default().Debug("runtime agent turn completed",
		"agent_id", job.Manifest.AgentID,
		"status", job.Manifest.Status,
		"current_activity", job.Manifest.CurrentActivity,
		"manifest_file", job.Manifest.ManifestFile,
		"workspace_dir", workspaceDir,
		"streamed_chars", streamed.Len(),
		"result_chars", len(result),
	)

	if job.Manifest.OutputFile != "" {
		if err := appendAgentResult(job.Manifest.OutputFile, result); err != nil {
			return err
		}
	}
	if strings.TrimSpace(agentSession.PersistencePath()) != "" {
		if data, err := agentSession.RenderJSONL(); err == nil {
			if err := os.MkdirAll(filepath.Dir(agentSession.PersistencePath()), 0o755); err == nil {
				_ = os.WriteFile(agentSession.PersistencePath(), data, 0o644)
			}
		}
	}
	logger.Default().Debug("runtime agent wrote result", "agent_id", job.Manifest.AgentID, "output_file", job.Manifest.OutputFile, "result_chars", len(result))
	return nil
}

func agentSystemPromptForClient(base []string, client *api.Client, allowedTools []string) string {
	parts := make([]string, 0, len(base)+1)
	for _, part := range base {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	if client != nil && client.UsesVLLMAPI() && agentAllowedTool(allowedTools, "bash") {
		parts = append(parts, vllmAgentDirectShellSearchGuidance())
	}
	return strings.Join(parts, "\n\n")
}

func agentAllowedTool(allowedTools []string, name string) bool {
	name = canonicalExecutorToolName(name)
	if name == "" {
		return false
	}
	if len(allowedTools) == 0 {
		return true
	}
	for _, allowed := range allowedTools {
		if canonicalExecutorToolName(allowed) == name {
			return true
		}
	}
	return false
}

func vllmAgentDirectShellSearchGuidance() string {
	return strings.TrimSpace(`## vLLM agent search guidance

This agent is running through a vLLM-compatible local provider. To avoid repeating narrow built-in search-tool loops, use the bash tool for codebase search once the task requires implementation/debugging context. Prefer direct shell commands such as rg, find, grep, sed, awk, git grep, go test, or flutter test with absolute workspace paths. Start broad enough to map candidates, then narrow in the same shell workflow. Do not repeatedly call grep_search/rg with tiny pattern variations when a single bash rg/find pipeline can answer the question.`)
}

// agentActivityPreviewText turns runtime progress/activity into a visible
// assistant placeholder so team-agent conversation panes do not look stuck on
// only the delegated user prompt while the provider is still thinking or waiting.
func agentActivityPreviewText(activity string) string {
	activity = strings.TrimSpace(activity)
	if activity == "" {
		return "Starting runtime agent…"
	}
	return "Agent is " + activity + "…"
}

// writeAgentFinalConversationPreview persists the final subagent assistant response for
// team status snapshots. Some providers can complete a turn with assistant text present
// in the persisted session/turn summary while emitting no text deltas to the stream;
// relying only on streamed text leaves team subagent details with no assistant message.
func writeAgentFinalConversationPreview(path string, job *tools.AgentJob, agentSession *session.Session, result string) {
	path = strings.TrimSpace(path)
	if path == "" || job == nil {
		return
	}
	lines := make([]teamAgentConversationLine, 0, 2)
	if prompt := strings.TrimSpace(job.Prompt); prompt != "" {
		lines = append(lines, teamAgentConversationLine{Role: "user", Text: compactAgentConversationText(prompt)})
	}
	assistantText := strings.TrimSpace(result)
	if agentSession != nil {
		for i := len(agentSession.Messages) - 1; i >= 0; i-- {
			msg := agentSession.Messages[i]
			if msg.Role != types.MessageRoleAssistant {
				continue
			}
			if text := strings.TrimSpace(msg.TextContent()); text != "" {
				assistantText = text
				break
			}
		}
	}
	if assistantText != "" {
		lines = append(lines, teamAgentConversationLine{Role: "assistant", Text: compactAgentConversationText(assistantText)})
	}
	writeAgentLiveConversationPreview(path, lines)
}

// agentTurnSummaryAssistantText returns the latest assistant text captured in a turn
// summary. It is intentionally separate from turnSummaryText, which may render a
// broader operational summary; subagent result/conversation should prefer the model's
// actual assistant response when streaming deltas were unavailable.
func agentTurnSummaryAssistantText(summary *types.TurnSummary) string {
	if summary == nil {
		return ""
	}
	for i := len(summary.AssistantMessages) - 1; i >= 0; i-- {
		if text := strings.TrimSpace(summary.AssistantMessages[i].TextContent()); text != "" {
			return text
		}
	}
	return ""
}

// writeAgentLiveConversationPreview implements the write agent live conversation preview operation.
func writeAgentLiveConversationPreview(path string, lines []teamAgentConversationLine) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	cleaned := make([]teamAgentConversationLine, 0, len(lines))
	for _, line := range lines {
		role := strings.TrimSpace(line.Role)
		text := strings.TrimSpace(line.Text)
		if text == "" {
			continue
		}
		if role == "" {
			role = "message"
		}
		cleaned = append(cleaned, teamAgentConversationLine{Role: role, Text: compactAgentConversationText(text)})
	}
	if len(cleaned) == 0 {
		logger.Default().Debug("runtime agent live conversation skipped",
			"path", path,
			"reason", "no_nonempty_lines",
			"input_lines", len(lines),
		)
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		logger.Default().Debug("runtime agent live conversation mkdir failed",
			"path", path,
			"error", err.Error(),
		)
		return
	}
	data, err := json.Marshal(cleaned)
	if err != nil {
		logger.Default().Debug("runtime agent live conversation marshal failed",
			"path", path,
			"line_count", len(cleaned),
			"error", err.Error(),
		)
		return
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		logger.Default().Debug("runtime agent live conversation write failed",
			"path", path,
			"line_count", len(cleaned),
			"error", err.Error(),
		)
		return
	}
	logger.Default().Debug("runtime agent live conversation written",
		"path", path,
		"line_count", len(cleaned),
		"bytes", len(data),
	)
}

// newAgentDoctorDiagnosticsRecorder implements the new agent doctor diagnostics recorder operation.
func newAgentDoctorDiagnosticsRecorder(workspaceDir string, job *tools.AgentJob) *ToolErrorDiagnosticsRecorder {
	sessionID := agentDoctorDiagnosticsSessionID(job)
	if sessionID == "" {
		return nil
	}
	return NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{
		WorkspaceRoot: agentDoctorDiagnosticsWorkspaceRoot(workspaceDir, job),
		SessionID:     sessionID,
		Logger:        logger.Default(),
	})
}

// recordRuntimeAgentDoctorFailure implements the record runtime agent doctor failure operation.
func recordRuntimeAgentDoctorFailure(workspaceDir string, job *tools.AgentJob, cause error) {
	if job == nil || cause == nil || strings.TrimSpace(cause.Error()) == "" {
		return
	}
	recorder := newAgentDoctorDiagnosticsRecorder(workspaceDir, job)
	if recorder == nil {
		return
	}
	err := recorder.RecordToolFailure(ToolErrorDiagnosticEvent{
		SessionID:         agentDoctorDiagnosticsSessionID(job),
		ToolUseID:         agentDoctorDiagnosticsToolUseID(job),
		Source:            agentDoctorDiagnosticsSource,
		WorkspaceRoot:     agentDoctorDiagnosticsWorkspaceRoot(workspaceDir, job),
		ToolName:          agentDoctorDiagnosticsToolName,
		CanonicalToolName: agentDoctorDiagnosticsToolName,
		Input:             agentDoctorDiagnosticsInput(workspaceDir, job),
		FailureOutput:     agentDoctorDiagnosticsOutput(job),
		Error:             cause.Error(),
	})
	if err != nil {
		logger.Default().Debug("runtime agent doctor diagnostics record failed",
			"agent_id", job.Manifest.AgentID,
			"workspace_dir", workspaceDir,
			"error", err.Error(),
			"cause", cause.Error(),
		)
	}
}

// agentDoctorDiagnosticsSessionID implements the agent doctor diagnostics session id operation.
func agentDoctorDiagnosticsSessionID(job *tools.AgentJob) string {
	if job == nil {
		return ""
	}
	return strings.TrimSpace(job.Manifest.AgentID)
}

// agentDoctorDiagnosticsToolUseID implements the agent doctor diagnostics tool use id operation.
func agentDoctorDiagnosticsToolUseID(job *tools.AgentJob) string {
	sessionID := agentDoctorDiagnosticsSessionID(job)
	if sessionID == "" {
		return agentDoctorDiagnosticsToolName
	}
	return sessionID
}

// agentDoctorDiagnosticsWorkspaceRoot implements the agent doctor diagnostics workspace root
// operation.
func agentDoctorDiagnosticsWorkspaceRoot(workspaceDir string, job *tools.AgentJob) string {
	if root := strings.TrimSpace(workspaceDir); root != "" {
		return root
	}
	if job != nil {
		if root := strings.TrimSpace(job.WorkspaceDir); root != "" {
			return root
		}
		if root := strings.TrimSpace(job.Manifest.WorkspaceDir); root != "" {
			return root
		}
	}
	return ""
}

// agentDoctorDiagnosticsInput implements the agent doctor diagnostics input operation.
func agentDoctorDiagnosticsInput(workspaceDir string, job *tools.AgentJob) string {
	if job == nil {
		return ""
	}
	payload := struct {
		AgentID         string `json:"agent_id,omitempty"`
		Name            string `json:"name,omitempty"`
		Description     string `json:"description,omitempty"`
		SubagentType    string `json:"subagent_type,omitempty"`
		Responsibility  string `json:"responsibility,omitempty"`
		Status          string `json:"status,omitempty"`
		CurrentActivity string `json:"current_activity,omitempty"`
		WorkspaceDir    string `json:"workspace_dir,omitempty"`
		ManifestFile    string `json:"manifest_file,omitempty"`
		OutputFile      string `json:"output_file,omitempty"`
	}{
		AgentID:         strings.TrimSpace(job.Manifest.AgentID),
		Name:            strings.TrimSpace(job.Manifest.Name),
		Description:     strings.TrimSpace(job.Manifest.Description),
		SubagentType:    stringPtrTrim(job.Manifest.SubagentType),
		Responsibility:  stringPtrTrim(job.Manifest.Responsibility),
		Status:          strings.TrimSpace(job.Manifest.Status),
		CurrentActivity: strings.TrimSpace(job.Manifest.CurrentActivity),
		WorkspaceDir:    agentDoctorDiagnosticsWorkspaceRoot(workspaceDir, job),
		ManifestFile:    strings.TrimSpace(job.Manifest.ManifestFile),
		OutputFile:      strings.TrimSpace(job.Manifest.OutputFile),
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return string(data)
}

// agentDoctorDiagnosticsOutput implements the agent doctor diagnostics output operation.
func agentDoctorDiagnosticsOutput(job *tools.AgentJob) string {
	if job == nil {
		return ""
	}
	var parts []string
	if blocker := job.Manifest.CurrentBlocker; blocker != nil {
		parts = append(parts, "blocker_class="+strings.TrimSpace(blocker.Class))
		if message := compactAgentConversationText(blocker.Message); message != "" {
			parts = append(parts, "blocker_message="+message)
		}
	}
	if result := compactAgentConversationText(job.Result); result != "" {
		parts = append(parts, "result="+result)
	}
	return strings.Join(parts, "\n")
}

// writeAgentFailureConversationPreview implements the write agent failure conversation preview
// operation.
func writeAgentFailureConversationPreview(job *tools.AgentJob, cause error) {
	if job == nil || strings.TrimSpace(job.Manifest.ManifestFile) == "" || strings.TrimSpace(job.Manifest.AgentID) == "" {
		return
	}
	path := filepath.Join(filepath.Dir(job.Manifest.ManifestFile), job.Manifest.AgentID+".conversation.json")
	lines := loadAgentLiveConversationPreview(&job.Manifest)
	if len(lines) == 0 {
		if prompt := strings.TrimSpace(job.Prompt); prompt != "" {
			lines = append(lines, teamAgentConversationLine{Role: "user", Text: compactAgentConversationText(prompt)})
		}
	}
	message := "Agent failed before finishing."
	if cause != nil && strings.TrimSpace(cause.Error()) != "" {
		message = "Agent failed: " + cause.Error()
	}
	if len(lines) == 0 || strings.TrimSpace(lines[len(lines)-1].Text) != compactAgentConversationText(message) {
		lines = append(lines, teamAgentConversationLine{Role: "error", Text: compactAgentConversationText(message)})
	}
	writeAgentLiveConversationPreview(path, lines)
}
