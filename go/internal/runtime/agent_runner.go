package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/runtime/modelrouting"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist/configured"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
	"github.com/autobytaste-lab/tastecode-go/internal/workledger"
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
		WithSystemPrompt(strings.Join(job.SystemPrompt, "\n\n")),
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
	logger.Default().Debug("runtime agent wrote result", "agent_id", job.Manifest.AgentID, "output_file", job.Manifest.OutputFile, "result_chars", len(result))
	return nil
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

// logRuntimeAgentProgressEvent implements the log runtime agent progress event operation.
func logRuntimeAgentProgressEvent(agentID string, event types.AssistantEvent, streamedChars int) {
	switch event.Type {
	case types.EventMessageStart, types.EventPromptProcessing, types.EventPromptProcessingDone, types.EventToolUse, types.EventToolResult, types.EventMessageStop, types.EventAutoCompaction, "error":
	default:
		if !event.IsText() {
			return
		}
	}
	args := []any{
		"agent_id", agentID,
		"event_type", event.Type,
		"streamed_chars", streamedChars,
	}
	if strings.TrimSpace(event.ToolName) != "" {
		args = append(args, "tool_name", event.ToolName)
	}
	if event.IsError {
		args = append(args, "is_error", true)
	}
	if event.IsText() {
		args = append(args, "text_delta_chars", len(event.TextDelta))
	}
	logger.Default().Debug("runtime agent progress event", args...)
}

// updateAgentUsageFromEvent accumulates provider token usage for this child-agent
// run and persists the latest total into the manifest for live team status.
func updateAgentUsageFromEvent(manifest *tools.AgentOutput, total *types.TokenUsage, event types.AssistantEvent) {
	if manifest == nil || total == nil || event.Type != types.EventUsage || event.Usage == nil {
		return
	}
	usage := *event.Usage
	total.InputTokens += usage.InputTokens
	total.OutputTokens += usage.OutputTokens
	total.CacheReadInput += usage.CacheReadInput
	total.CacheCreation += usage.CacheCreation
	if usage.TotalTokens > 0 {
		total.TotalTokens += usage.TotalTokens
	} else {
		total.TotalTokens += usage.InputTokens + usage.OutputTokens + usage.CacheReadInput + usage.CacheCreation
	}
	persistAgentUsage(manifest, *total)
}

func persistAgentUsage(manifest *tools.AgentOutput, usage types.TokenUsage) {
	if manifest == nil {
		return
	}
	latest := latestAgentManifestForUpdate(manifest)
	latest.Usage = &usage
	manifest.Usage = &usage
	manifest.HeartbeatAt = latest.HeartbeatAt
	manifest.LaneEvents = append([]tools.LaneEvent(nil), latest.LaneEvents...)
	if err := tools.SaveAgentManifest(latest); err != nil {
		logger.Default().Debug("runtime agent usage save failed",
			"agent_id", latest.AgentID,
			"manifest_file", latest.ManifestFile,
			"error", err.Error(),
		)
	}
}

// updateAgentActivityFromEvent implements the update agent activity from event operation.
func updateAgentActivityFromEvent(manifest *tools.AgentOutput, event types.AssistantEvent) {
	if manifest == nil {
		return
	}
	switch event.Type {
	case types.EventMessageStart:
		updateAgentCurrentActivity(manifest, "thinking")
	case types.EventPromptProcessing:
		updateAgentCurrentActivity(manifest, "provider processing prompt")
	case types.EventPromptProcessingDone:
		updateAgentCurrentActivity(manifest, "reading provider response")
	case types.EventReasoningDelta:
		updateAgentCurrentActivity(manifest, "reasoning")
	case types.EventTextDelta:
		updateAgentCurrentActivity(manifest, "writing response")
	case types.EventToolUse:
		toolName := strings.TrimSpace(event.ToolName)
		if toolName == "" {
			toolName = "tool"
		}
		updateAgentCurrentActivity(manifest, "using "+toolName)
	case types.EventToolResult:
		toolName := strings.TrimSpace(event.ToolName)
		if toolName == "" {
			toolName = "tool"
		}
		if event.IsError {
			updateAgentCurrentActivity(manifest, "tool failed: "+toolName)
		} else {
			updateAgentCurrentActivity(manifest, "finished "+toolName)
		}
	case types.EventMessageStop:
		updateAgentCurrentActivity(manifest, "finishing")
	case types.EventAutoCompaction:
		updateAgentCurrentActivity(manifest, "compacting context")
	case "error":
		updateAgentCurrentActivity(manifest, "provider error")
	}
}

// recordAgentLaneEventFromAssistantEvent persists high-signal child-agent runtime
// activity into the agent manifest so live team_status polling can display tool calls
// even when the session JSONL has not flushed a complete message yet.
func recordAgentLaneEventFromAssistantEvent(manifest *tools.AgentOutput, event types.AssistantEvent) {
	if manifest == nil {
		return
	}
	var laneEvent tools.LaneEvent
	switch event.Type {
	case types.EventToolUse:
		toolName := strings.TrimSpace(event.ToolName)
		if toolName == "" {
			toolName = "tool"
		}
		detail := strings.TrimSpace(event.ToolInput)
		laneEvent = tools.LaneEvent{
			Name:   "tool_use",
			At:     time.Now().UTC().Format(time.RFC3339),
			Detail: optionalStringPtr(truncateTeamStatusText(detail, defaultTeamStatusMaxEventTextChars)),
			Data: map[string]interface{}{
				"tool":          toolName,
				"tool_name":     toolName,
				"tool_use_id":   event.ToolUseID,
				"input":         detail,
				"input_summary": compactAgentConversationText(detail),
			},
		}
	case types.EventToolResult:
		toolName := strings.TrimSpace(event.ToolName)
		if toolName == "" {
			toolName = "tool"
		}
		detail := strings.TrimSpace(event.ToolOutput)
		name := "tool_result"
		if event.IsError {
			name = "tool_error"
		}
		laneEvent = tools.LaneEvent{
			Name:   name,
			At:     time.Now().UTC().Format(time.RFC3339),
			Detail: optionalStringPtr(truncateTeamStatusText(detail, defaultTeamStatusMaxEventTextChars)),
			Data: map[string]interface{}{
				"tool":           toolName,
				"tool_name":      toolName,
				"tool_use_id":    event.ToolUseID,
				"output":         detail,
				"output_summary": compactAgentConversationText(detail),
				"is_error":       event.IsError,
			},
		}
	default:
		return
	}
	recordAgentLaneEvent(manifest, laneEvent)
}

func recordAgentLaneEvent(manifest *tools.AgentOutput, event tools.LaneEvent) {
	if manifest == nil || strings.TrimSpace(event.Name) == "" {
		return
	}
	if strings.TrimSpace(event.At) == "" {
		event.At = time.Now().UTC().Format(time.RFC3339)
	}
	publisher := manifest.LaneEventPublisher
	latest := latestAgentManifestForUpdate(manifest)
	latest.LaneEvents = append(latest.LaneEvents, event)
	const maxPersistedLaneEvents = 200
	if len(latest.LaneEvents) > maxPersistedLaneEvents {
		latest.LaneEvents = latest.LaneEvents[len(latest.LaneEvents)-maxPersistedLaneEvents:]
	}
	manifest.LaneEvents = append([]tools.LaneEvent(nil), latest.LaneEvents...)
	if err := tools.SaveAgentManifest(latest); err != nil {
		logger.Default().Debug("runtime agent lane event save failed",
			"agent_id", latest.AgentID,
			"event", event.Name,
			"manifest_file", latest.ManifestFile,
			"error", err.Error(),
		)
		return
	}
	publishRuntimeAgentLaneEvent(latest, publisher, event)
}

func optionalStringPtr(text string) *string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	return &text
}

func agentToolUsePreviewText(event types.AssistantEvent) string {
	toolName := strings.TrimSpace(event.ToolName)
	if toolName == "" {
		toolName = "tool"
	}
	detail := compactAgentConversationText(event.ToolInput)
	if detail == "" {
		return "Using tool: " + toolName
	}
	return "Using tool: " + toolName + " — " + detail
}

func agentToolResultPreviewText(event types.AssistantEvent) string {
	toolName := strings.TrimSpace(event.ToolName)
	if toolName == "" {
		toolName = "tool"
	}
	label := "Tool finished"
	if event.IsError {
		label = "Tool failed"
	}
	detail := compactAgentConversationText(event.ToolOutput)
	if detail == "" {
		return label + ": " + toolName
	}
	return label + ": " + toolName + " — " + detail
}

// updateAgentCurrentActivity implements the update agent current activity operation.
func updateAgentCurrentActivity(manifest *tools.AgentOutput, activity string) {
	if manifest == nil {
		return
	}
	activity = strings.TrimSpace(activity)
	if activity == "" || manifest.CurrentActivity == activity {
		return
	}
	publisher := manifest.LaneEventPublisher
	latest := latestAgentManifestForUpdate(manifest)
	previous := latest.CurrentActivity
	if previous == activity {
		manifest.CurrentActivity = activity
		return
	}
	latest.CurrentActivity = activity
	manifest.CurrentActivity = activity
	manifest.HeartbeatAt = latest.HeartbeatAt
	manifest.LaneEvents = append([]tools.LaneEvent(nil), latest.LaneEvents...)
	if err := tools.SaveAgentManifest(latest); err != nil {
		logger.Default().Debug("runtime agent activity save failed",
			"agent_id", latest.AgentID,
			"previous_activity", previous,
			"current_activity", activity,
			"manifest_file", latest.ManifestFile,
			"error", err.Error(),
		)
		return
	}
	logger.Default().Debug("runtime agent activity updated",
		"agent_id", latest.AgentID,
		"previous_activity", previous,
		"current_activity", activity,
		"manifest_file", latest.ManifestFile,
	)
	publishRuntimeAgentLaneEvent(latest, publisher, tools.LaneEvent{
		Name:   "activity_changed",
		At:     time.Now().UTC().Format(time.RFC3339),
		Detail: optionalStringPtr(activity),
		Data: map[string]interface{}{
			"activity": activity,
		},
	})
}

func publishRuntimeAgentLaneEvent(manifest *tools.AgentOutput, publisher tools.LaneEventPublisher, event tools.LaneEvent) {
	if manifest == nil || publisher == nil || strings.TrimSpace(event.Name) == "" {
		return
	}
	copy := *manifest
	copy.LaneEventPublisher = publisher
	publisher(copy, event)
}

// latestAgentManifestForUpdate returns the freshest manifest from disk before applying
// an incremental runner update. Agent runners update activity/lane-events while a
// heartbeat goroutine also reloads and saves the same manifest; saving the runner's
// older in-memory copy can otherwise clobber fields that changed milliseconds ago
// and make the UI appear permanently stuck on the initial queued activity.
func latestAgentManifestForUpdate(manifest *tools.AgentOutput) *tools.AgentOutput {
	if manifest == nil {
		return nil
	}
	path := strings.TrimSpace(manifest.ManifestFile)
	if path == "" {
		return manifest
	}
	latest, err := tools.LoadAgentManifestFile(path)
	if err != nil || latest == nil {
		return manifest
	}
	return latest
}

// markRuntimeAgentFailed implements the mark runtime agent failed operation.
func markRuntimeAgentFailed(manifest *tools.AgentOutput, cause error) {
	if manifest == nil {
		return
	}
	message := "runtime error"
	if cause != nil && strings.TrimSpace(cause.Error()) != "" {
		message = cause.Error()
	}
	now := time.Now().UTC().Format(time.RFC3339)
	blocker := tools.ClassifyLaneBlockerForRuntime(message)
	latest := latestAgentManifestForUpdate(manifest)
	latest.Status = "failed"
	latest.DerivedState = "failed"
	latest.CompletedAt = &now
	latest.CurrentActivity = "failed: " + blocker.Class
	latest.CurrentBlocker = &blocker
	latest.Error = &message
	latest.LaneEvents = append(latest.LaneEvents,
		tools.LaneEvent{Name: "blocked", At: now, Detail: &blocker.Message},
		tools.LaneEvent{Name: "failed", At: now, Detail: &blocker.Message},
	)
	*manifest = *latest
	if err := tools.SaveAgentManifest(latest); err != nil {
		logger.Default().Debug("runtime agent failure save failed",
			"agent_id", latest.AgentID,
			"manifest_file", latest.ManifestFile,
			"error", err.Error(),
			"cause", message,
		)
		return
	}
	logger.Default().Debug("runtime agent marked failed",
		"agent_id", latest.AgentID,
		"manifest_file", latest.ManifestFile,
		"blocker_class", blocker.Class,
		"error", message,
	)
	_, _ = workledger.Append(workledger.Event{
		Type:          "lane.failed",
		WorkspaceRoot: manifest.WorkspaceDir,
		AgentID:       manifest.AgentID,
		Status:        "failed",
		Message:       message,
		Data: map[string]any{
			"name":           manifest.Name,
			"blocker_class":  blocker.Class,
			"workspace_mode": manifest.WorkspaceMode,
			"manifest_file":  manifest.ManifestFile,
		},
	})
}

type agentRunAttempt struct {
	ModelEntryID   string
	Provider       string
	Model          string
	BaseURL        string
	OpenAIAPI      string
	Auth           string
	OAuthProvider  string
	OAuthTokenEnv  string
	OAuthTokenPath string
	Required       []string
	Preferred      []string
	Capabilities   []string
}

// agentRunAttempts implements the agent run attempts operation.
func agentRunAttempts(cfg *config.RuntimeConfig, manifest tools.AgentOutput) []agentRunAttempt {
	manifestModel := stringPtrTrim(manifest.Model)
	primary := agentRunAttempt{
		ModelEntryID:   stringPtrTrim(manifest.ModelEntryID),
		Provider:       stringPtrTrim(manifest.Provider),
		Model:          manifestModel,
		BaseURL:        stringPtrTrim(manifest.BaseURL),
		OpenAIAPI:      firstNonEmpty(stringPtrTrim(manifest.OpenAIAPI), strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.OpenAIAPI }))),
		Auth:           firstNonEmpty(stringPtrTrim(manifest.Auth), strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.Auth }))),
		OAuthProvider:  firstNonEmpty(stringPtrTrim(manifest.OAuthProvider), strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.OAuthProvider }))),
		OAuthTokenEnv:  firstNonEmpty(stringPtrTrim(manifest.OAuthTokenEnv), strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.OAuthTokenEnv }))),
		OAuthTokenPath: firstNonEmpty(stringPtrTrim(manifest.OAuthTokenPath), strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.OAuthTokenPath }))),
		Required:       append([]string(nil), manifest.RequiredCapabilities...),
		Preferred:      append([]string(nil), manifest.PreferredCapabilities...),
		Capabilities:   append([]string(nil), manifest.Capabilities...),
	}
	if primary.Model == "" && cfg != nil && cfg.FeatureConfig.Model != nil {
		primary.Model = strings.TrimSpace(*cfg.FeatureConfig.Model)
	}
	if primary.Provider == "" && manifestModel == "" && cfg != nil && cfg.FeatureConfig.DefaultProvider != nil {
		primary.Provider = strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider)
	}
	if primary.BaseURL == "" && cfg != nil && cfg.FeatureConfig.BaseURL != nil {
		primary.BaseURL = strings.TrimSpace(*cfg.FeatureConfig.BaseURL)
	}
	reg, _ := modelrouting.LoadRegistry(cfg)
	if strings.TrimSpace(primary.ModelEntryID) != "" {
		if entry, ok := reg.Models[strings.TrimSpace(primary.ModelEntryID)]; ok {
			if provider, ok := reg.Providers[entry.ProviderID]; ok {
				primary = applyProviderEndpointToAttempt(primary, provider)
			}
		}
	}
	attempts := []agentRunAttempt{primary}
	if len(manifest.FallbackChain) == 0 {
		return append(attempts, implicitAgentFallbackAttempts(reg, manifest, primary)...)
	}
	seen := map[string]bool{primary.ModelEntryID: true}
	for _, id := range manifest.FallbackChain {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		entry, ok := reg.Models[id]
		if !ok || !entry.Enabled {
			continue
		}
		provider, ok := reg.Providers[entry.ProviderID]
		if !ok || !provider.Enabled {
			continue
		}
		attempts = append(attempts, agentRunAttempt{
			ModelEntryID:   entry.ID,
			Provider:       modelrouting.ProviderConfigName(provider),
			Model:          entry.Model,
			BaseURL:        provider.BaseURL,
			OpenAIAPI:      provider.OpenAIAPI,
			Auth:           provider.Auth,
			OAuthProvider:  provider.OAuthProvider,
			OAuthTokenEnv:  provider.OAuthTokenEnv,
			OAuthTokenPath: provider.OAuthTokenPath,
			Required:       append([]string(nil), manifest.RequiredCapabilities...),
			Preferred:      append([]string(nil), manifest.PreferredCapabilities...),
			Capabilities:   capabilityStrings(entry.Capabilities),
		})
		seen[id] = true
	}
	return attempts
}

// implicitAgentFallbackAttempts implements the implicit agent fallback attempts operation.
func implicitAgentFallbackAttempts(reg modelrouting.Registry, manifest tools.AgentOutput, primary agentRunAttempt) []agentRunAttempt {
	if strings.EqualFold(stringPtrTrim(manifest.SelectedBy), "explicit") {
		return nil
	}
	if !reg.Policy.Enabled || strings.EqualFold(strings.TrimSpace(reg.Policy.FallbackPolicy), "none") {
		return nil
	}
	maxFallbacks := reg.Policy.MaxFallbacks
	if maxFallbacks == 0 {
		maxFallbacks = 2
	}
	if maxFallbacks < 0 {
		return nil
	}
	required := parseRouteCapabilities(manifest.RequiredCapabilities)
	privacy := modelrouting.NormalizePrivacyHint(stringPtrTrim(manifest.Privacy))
	primaryKey := agentAttemptKey(primary)
	ids := make([]string, 0, len(reg.Models))
	for id := range reg.Models {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	attempts := make([]agentRunAttempt, 0, maxFallbacks)
	for _, id := range ids {
		entry := reg.Models[id]
		if !entry.Enabled || strings.TrimSpace(entry.Model) == "" {
			continue
		}
		provider, ok := reg.Providers[entry.ProviderID]
		if !ok || !provider.Enabled {
			continue
		}
		if privacy == modelrouting.PrivacyLocalOnly && !provider.Local {
			continue
		}
		if len(missingEntryCapabilities(entry.Capabilities, required)) > 0 {
			continue
		}
		attempt := agentRunAttempt{
			ModelEntryID:   entry.ID,
			Provider:       modelrouting.ProviderConfigName(provider),
			Model:          entry.Model,
			BaseURL:        provider.BaseURL,
			OpenAIAPI:      provider.OpenAIAPI,
			Auth:           provider.Auth,
			OAuthProvider:  provider.OAuthProvider,
			OAuthTokenEnv:  provider.OAuthTokenEnv,
			OAuthTokenPath: provider.OAuthTokenPath,
			Required:       append([]string(nil), manifest.RequiredCapabilities...),
			Preferred:      append([]string(nil), manifest.PreferredCapabilities...),
			Capabilities:   capabilityStrings(entry.Capabilities),
		}
		if agentAttemptKey(attempt) == primaryKey {
			continue
		}
		attempts = append(attempts, attempt)
		if len(attempts) >= maxFallbacks {
			break
		}
	}
	return attempts
}

// missingEntryCapabilities implements the missing entry capabilities operation.
func missingEntryCapabilities(have []api.ModelCapability, required []api.ModelCapability) []api.ModelCapability {
	if len(required) == 0 {
		return nil
	}
	missing := []api.ModelCapability{}
	for _, requiredCap := range required {
		found := false
		for _, cap := range have {
			if cap == requiredCap {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, requiredCap)
		}
	}
	return missing
}

// agentAttemptKey implements the agent attempt key operation.
func agentAttemptKey(attempt agentRunAttempt) string {
	return strings.Join([]string{
		strings.ToLower(strings.TrimSpace(attempt.Provider)),
		strings.ToLower(strings.TrimSpace(attempt.Model)),
		strings.TrimRight(strings.TrimSpace(attempt.BaseURL), "/"),
	}, "\x00")
}

// agentModelSwitchGuidance implements the agent model switch guidance operation.
func agentModelSwitchGuidance(cfg *config.RuntimeConfig, manifest tools.AgentOutput, attempts []agentRunAttempt) string {
	reg, _ := modelrouting.LoadRegistry(cfg)
	models := availableAgentModelChoices(reg, manifest, attempts)
	if len(models) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nNo automatic agent model fallback succeeded. Ask the user to confirm switching this agent to one of the configured available models:")
	for _, model := range models {
		b.WriteString("\n  - ")
		b.WriteString(model)
	}
	return b.String()
}

// availableAgentModelChoices implements the available agent model choices operation.
func availableAgentModelChoices(reg modelrouting.Registry, manifest tools.AgentOutput, attempts []agentRunAttempt) []string {
	attempted := map[string]bool{}
	for _, attempt := range attempts {
		attempted[agentAttemptKey(attempt)] = true
	}
	required := parseRouteCapabilities(manifest.RequiredCapabilities)
	privacy := modelrouting.NormalizePrivacyHint(stringPtrTrim(manifest.Privacy))
	ids := make([]string, 0, len(reg.Models))
	for id := range reg.Models {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	choices := []string{}
	for _, id := range ids {
		entry := reg.Models[id]
		provider, ok := reg.Providers[entry.ProviderID]
		if !ok || !entry.Enabled || !provider.Enabled {
			continue
		}
		if privacy == modelrouting.PrivacyLocalOnly && !provider.Local {
			continue
		}
		if len(missingEntryCapabilities(entry.Capabilities, required)) > 0 {
			continue
		}
		attempt := agentRunAttempt{
			ModelEntryID: entry.ID,
			Provider:     modelrouting.ProviderConfigName(provider),
			Model:        entry.Model,
			BaseURL:      provider.BaseURL,
		}
		if attempted[agentAttemptKey(attempt)] {
			continue
		}
		label := fmt.Sprintf("%s (%s/%s)", entry.ID, provider.Provider.String(), entry.Model)
		if strings.TrimSpace(provider.BaseURL) != "" {
			label += " at " + strings.TrimSpace(provider.BaseURL)
		}
		choices = append(choices, label)
		if len(choices) >= 8 {
			break
		}
	}
	return choices
}

// applyProviderEndpointToAttempt implements the apply provider endpoint to attempt operation.
func applyProviderEndpointToAttempt(attempt agentRunAttempt, provider modelrouting.ProviderEndpoint) agentRunAttempt {
	routeProvider := modelrouting.ProviderConfigName(provider)
	if attempt.Provider == "" || (strings.EqualFold(strings.TrimSpace(attempt.Provider), provider.Provider.String()) && !strings.EqualFold(routeProvider, provider.Provider.String())) {
		attempt.Provider = routeProvider
	}
	if attempt.BaseURL == "" {
		attempt.BaseURL = provider.BaseURL
	}
	attempt.OpenAIAPI = provider.OpenAIAPI
	attempt.Auth = provider.Auth
	attempt.OAuthProvider = provider.OAuthProvider
	attempt.OAuthTokenEnv = provider.OAuthTokenEnv
	attempt.OAuthTokenPath = provider.OAuthTokenPath
	return attempt
}

// applyAgentRunAttempt implements the apply agent run attempt operation.
func applyAgentRunAttempt(cfg *config.RuntimeConfig, attempt agentRunAttempt) *config.RuntimeConfig {
	if cfg == nil {
		cfg = &config.RuntimeConfig{}
	}
	copyCfg := *cfg
	copyFeature := cfg.FeatureConfig
	if strings.TrimSpace(attempt.Model) != "" {
		model := strings.TrimSpace(attempt.Model)
		copyFeature.Model = &model
	}
	if strings.TrimSpace(attempt.Provider) != "" {
		provider := strings.TrimSpace(attempt.Provider)
		copyFeature.DefaultProvider = &provider
	} else if strings.TrimSpace(attempt.Model) != "" {
		if meta := api.MetadataForModel(strings.TrimSpace(attempt.Model)); meta != nil {
			provider := meta.Provider.String()
			copyFeature.DefaultProvider = &provider
		}
	}
	if strings.TrimSpace(attempt.BaseURL) != "" {
		baseURL := strings.TrimSpace(attempt.BaseURL)
		copyFeature.BaseURL = &baseURL
	}
	copyFeature.OpenAIAPI = strings.TrimSpace(attempt.OpenAIAPI)
	copyFeature.Auth = strings.TrimSpace(attempt.Auth)
	copyFeature.OAuthProvider = strings.TrimSpace(attempt.OAuthProvider)
	copyFeature.OAuthTokenEnv = strings.TrimSpace(attempt.OAuthTokenEnv)
	copyFeature.OAuthTokenPath = strings.TrimSpace(attempt.OAuthTokenPath)
	copyCfg.FeatureConfig = copyFeature
	return &copyCfg
}

// missingAgentRequiredCapabilities implements the missing agent required capabilities operation.
func missingAgentRequiredCapabilities(client *api.Client, attempt agentRunAttempt) []string {
	required := parseRouteCapabilities(attempt.Required)
	if len(required) == 0 {
		return nil
	}
	available := parseRouteCapabilities(attempt.Capabilities)
	if len(available) == 0 && client != nil {
		available = client.Capabilities().Capabilities
	}
	missing := []string{}
	for _, requiredCap := range required {
		found := false
		for _, cap := range available {
			if cap == requiredCap {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, string(requiredCap))
		}
	}
	sort.Strings(missing)
	return missing
}

// recordAgentFallbackAttempt implements the record agent fallback attempt operation.
func recordAgentFallbackAttempt(manifest *tools.AgentOutput, attempt agentRunAttempt, cause error) {
	if manifest == nil {
		return
	}
	reason := "unknown error"
	if cause != nil {
		reason = cause.Error()
	}
	latest := latestAgentManifestForUpdate(manifest)
	latest.FallbackAttempts = append(latest.FallbackAttempts, tools.AgentFallbackAttempt{
		ModelEntryID: attempt.ModelEntryID,
		Provider:     attempt.Provider,
		Model:        attempt.Model,
		BaseURL:      attempt.BaseURL,
		Reason:       reason,
		At:           time.Now().UTC().Format(time.RFC3339),
	})
	manifest.FallbackAttempts = append([]tools.AgentFallbackAttempt(nil), latest.FallbackAttempts...)
	manifest.HeartbeatAt = latest.HeartbeatAt
	manifest.CurrentActivity = latest.CurrentActivity
	manifest.LaneEvents = append([]tools.LaneEvent(nil), latest.LaneEvents...)
	logger.Default().Debug("runtime agent fallback recorded",
		"agent_id", latest.AgentID,
		"model_entry_id", attempt.ModelEntryID,
		"provider", attempt.Provider,
		"model", attempt.Model,
		"base_url", attempt.BaseURL,
		"reason", reason,
	)
	_ = tools.SaveAgentManifest(latest)
}

// stringPtrTrim implements the string ptr trim operation.
func stringPtrTrim(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

// cfgValue implements the cfg value operation.
func cfgValue(cfg *config.RuntimeConfig, pick func(config.RuntimeFeatureConfig) string) string {
	if cfg == nil {
		return ""
	}
	return pick(cfg.FeatureConfig)
}

type agentRunTracker struct {
	mu              sync.Mutex
	assistantEvent  bool
	mutatingToolRun bool
}

// agentRunTracker.observeEvent implements the observe event operation for the agentRunTracker
// receiver.
func (t *agentRunTracker) observeEvent(event types.AssistantEvent) {
	if t == nil {
		return
	}
	switch event.Type {
	case "", types.EventMessageStart, types.EventUsage, types.EventPromptCache, types.EventPromptProcessing, types.EventPromptProcessingDone, types.EventAutoCompaction:
		return
	}
	t.mu.Lock()
	t.assistantEvent = true
	t.mu.Unlock()
}

// agentRunTracker.markTool implements the mark tool operation for the agentRunTracker receiver.
func (t *agentRunTracker) markTool(toolName string) {
	if t == nil {
		return
	}
	if isParallelReadOnlyTool(toolName) {
		return
	}
	t.mu.Lock()
	t.mutatingToolRun = true
	t.assistantEvent = true
	t.mu.Unlock()
}

// agentRunTracker.canFallback implements the can fallback operation for the agentRunTracker receiver.
func (t *agentRunTracker) canFallback() bool {
	if t == nil {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.assistantEvent && !t.mutatingToolRun
}

type mutationTrackingToolExecutor struct {
	inner   ToolExecutor
	tracker *agentRunTracker
}

// mutationTrackingToolExecutor.Execute implements the execute operation for the
// mutationTrackingToolExecutor receiver.
func (e *mutationTrackingToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	if e != nil && e.tracker != nil {
		e.tracker.markTool(toolName)
	}
	if e == nil || e.inner == nil {
		return "", fmt.Errorf("tool executor is not configured")
	}
	return e.inner.Execute(ctx, toolName, input)
}

// allowedToolNamesForAgentJob implements the allowed tool names for agent job operation.
func allowedToolNamesForAgentJob(allowed map[string]struct{}) []string {
	if len(allowed) == 0 {
		return nil
	}
	names := make([]string, 0, len(allowed))
	seen := make(map[string]struct{}, len(allowed))
	for name := range allowed {
		canonical := canonicalExecutorToolName(name)
		if _, ok := seen[canonical]; ok {
			continue
		}
		seen[canonical] = struct{}{}
		names = append(names, canonical)
	}
	sort.Strings(names)
	return names
}

// turnSummaryText implements the turn summary text operation.
func turnSummaryText(summary *types.TurnSummary) string {
	if summary == nil {
		return ""
	}
	var b strings.Builder
	for _, msg := range summary.AssistantMessages {
		text := strings.TrimSpace(msg.TextContent())
		if text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(text)
	}
	return b.String()
}

// appendAgentResult implements the append agent result operation.
func appendAgentResult(outputFile, result string) error {
	if strings.TrimSpace(outputFile) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(outputFile), 0755); err != nil {
		return fmt.Errorf("create agent output dir: %w", err)
	}
	f, err := os.OpenFile(outputFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("open agent output file: %w", err)
	}
	defer f.Close()

	if _, err := fmt.Fprintf(f, "\n\n## Result\n\n%s\n", result); err != nil {
		return fmt.Errorf("write agent result: %w", err)
	}
	return nil
}
