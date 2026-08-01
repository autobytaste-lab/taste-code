// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	commandspkg "github.com/autobytaste-lab/tastecode-go/internal/commands"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/runtimestore"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist/configured"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
	"github.com/autobytaste-lab/tastecode-go/internal/webui"
)

type webChatRuntime struct {
	chatID          string
	mu              sync.Mutex
	emitMu          sync.Mutex
	currentEmit     tui.BubbleREPLEmit
	session         *session.Session
	handle          session.SessionHandle
	repoHandle      persist.SessionHandle
	repo            persist.Repository
	runtime         *runtimepkg.ConversationRuntime
	client          *api.Client
	modelRoute      webui.ChatModelRoute
	monitor         *logger.Logger
	telemetry       runtimeTelemetryHandle
	store           *session.SessionStore
	commandRegistry *commandspkg.CommandRegistry
	askHandler      runtimepkg.AskUserQuestionHandler
	prompter        runtimepkg.PermissionPrompter
}

type webChatManagerOptions struct {
	BaseCWD                    string
	RootStore                  *session.SessionStore
	RootSessionID              func() string
	RuntimeStore               *runtimestore.Store
	SessionResolver            *configured.Resolver
	FallbackRepository         persist.Repository
	Config                     *config.RuntimeConfig
	Mode                       *config.PermissionMode
	AllowedTools               []string
	ProcessMonitor             *logger.Logger
	MainMonitor                func() *logger.Logger
	MonitorAgent               *monitorpkg.Agent
	ProviderUsage              *liveProviderUsageAggregator
	Client                     func() *api.Client
	RootRuntime                func() *runtimepkg.ConversationRuntime
	MCPManager                 *mcppkg.McpServerManager
	PluginManager              *pluginpkg.PluginManager
	HookConfigs                []runtimepkg.HookConfig
	RootPluginTools            func() []runtimepkg.PluginTool
	RootPluginToolProvider     func() []runtimepkg.PluginTool
	ReasoningEffort            string
	InitialLocalBaseURL        string
	InitialLocalModel          string
	SwitchProvider             func(commandspkg.ProviderSwitchRequest) (commandspkg.ProviderSwitchResult, error)
	TeamMonitorBroker          *runtimepkg.TeamMonitorBroker
	AssistantTurnOptions       replAssistantTurnOptions
	SupportsInteractivePrompts bool
}

type webChatManager struct {
	webChatManagerOptions
	mu    sync.Mutex
	chats map[string]*webChatRuntime
}

// newWebChatManager implements the new web chat manager operation.
func newWebChatManager(options webChatManagerOptions) *webChatManager {
	return &webChatManager{
		webChatManagerOptions: options,
		chats:                 map[string]*webChatRuntime{},
	}
}

// webChatManager.Close closes resources used by close for the webChatManager receiver.
func (m *webChatManager) Close() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, state := range m.chats {
		if state == nil {
			continue
		}
		state.telemetry.Close()
		if state.monitor != nil && state.monitor != m.ProcessMonitor {
			_ = state.monitor.Close()
		}
	}
}

// webChatManager.ResolveWorkspaceRoot resolves workspace root for the webChatManager receiver.
func (m *webChatManager) ResolveWorkspaceRoot(requested string) string {
	if m == nil {
		return ""
	}
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return m.BaseCWD
	}
	if abs, err := filepath.Abs(requested); err == nil {
		requested = abs
	}
	info, err := os.Stat(requested)
	if err != nil || !info.IsDir() {
		return m.BaseCWD
	}
	return filepath.Clean(requested)
}

// webChatManager.TodoStorePath implements the todo store path operation for the webChatManager
// receiver.
func (m *webChatManager) TodoStorePath(chatID string, workspaceRoot string) (string, error) {
	chatID = strings.TrimSpace(chatID)
	workspaceRoot = m.ResolveWorkspaceRoot(workspaceRoot)
	if chatID == "" || chatID == "default" {
		if workspaceRoot == m.BaseCWD {
			return session.TodoStorePath(m.BaseCWD, m.rootSessionID(), "")
		}
		return session.TodoStorePath(workspaceRoot, chatID, "")
	}
	state := m.getExisting(chatID, workspaceRoot)
	if state == nil || state.session == nil {
		return session.TodoStorePath(workspaceRoot, chatID, "")
	}
	return session.TodoStorePath(workspaceRoot, state.session.SessionID, "")
}

// webChatManager.LogSessionForChat implements the log session for chat operation for the
// webChatManager receiver.
func (m *webChatManager) LogSessionForChat(chatID string, workspaceRoot string) (string, error) {
	chatID = strings.TrimSpace(chatID)
	workspaceRoot = m.ResolveWorkspaceRoot(workspaceRoot)
	if chatID == "" || chatID == "default" {
		if workspaceRoot == m.BaseCWD {
			return m.rootSessionID(), nil
		}
		return "", nil
	}
	state := m.getExisting(chatID, workspaceRoot)
	if state == nil || state.session == nil {
		return "", nil
	}
	return state.session.SessionID, nil
}

// webChatManager.PersistWorkforceTeamCompletion implements the persist workforce team
// completion operation for the webChatManager receiver.
func (m *webChatManager) PersistWorkforceTeamCompletion(workspaceRoot string, team tui.BubbleREPLTeamStatus) {
	if m == nil {
		return
	}
	workspaceRoot = m.ResolveWorkspaceRoot(workspaceRoot)
	messageText := formatWorkforceTeamCompletionMessage(team)
	if messageText == "" {
		return
	}
	m.mu.Lock()
	states := make([]*webChatRuntime, 0, len(m.chats))
	for key, state := range m.chats {
		if strings.HasPrefix(key, filepath.Clean(workspaceRoot)+"\x00") && state != nil {
			states = append(states, state)
		}
	}
	m.mu.Unlock()
	for _, state := range states {
		m.persistWorkforceTeamCompletionForState(state, team.TeamID, messageText)
	}
}

// webChatManager.persistWorkforceTeamCompletionForState implements the persist workforce team
// completion for state operation for the webChatManager receiver.
func (m *webChatManager) persistWorkforceTeamCompletionForState(state *webChatRuntime, teamID string, messageText string) {
	if state == nil || state.session == nil {
		return
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.session == nil {
		return
	}
	marker := workforceTeamCompletionMarker(teamID)
	if marker == "" {
		return
	}
	changed := false
	for i := len(state.session.Messages) - 1; i >= 0; i-- {
		msg := state.session.Messages[i]
		if msg.Role != types.MessageRoleAssistant || !strings.Contains(msg.TextContent(), marker) {
			continue
		}
		nextText := messageText + "\n\n" + marker
		if msg.TextContent() == nextText {
			return
		}
		state.session.Messages[i] = types.ConversationMessage{
			ID:        types.NewMessageID(),
			CreatedAt: time.Now().UTC().UnixMilli(),
			Seq:       state.session.Messages[i].Seq,
			Role:      types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{
				types.NewTextBlock(nextText),
			},
		}
		changed = true
		break
	}
	if !changed {
		state.session.Messages = append(state.session.Messages, types.ConversationMessage{
			ID:        types.NewMessageID(),
			CreatedAt: time.Now().UTC().UnixMilli(),
			Seq:       int64(len(state.session.Messages)),
			Role:      types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{
				types.NewTextBlock(messageText + "\n\n" + marker),
			},
		})
		changed = true
	}
	if !changed {
		return
	}
	state.session.UpdatedAtMS = uint64(time.Now().UnixMilli())
	if err := saveSessionWithRepository(state.repo, state.repoHandle, state.session); err != nil {
		if state.monitor != nil {
			state.monitor.Error("webui.chat_workforce_summary_save_failed", err, "chat_id", state.chatID, "session_id", state.session.SessionID, "team_id", teamID)
		} else {
			m.log().Error("webui.chat_workforce_summary_save_failed", err, "chat_id", state.chatID, "session_id", state.session.SessionID, "team_id", teamID)
		}
	}
}

func workforceTeamCompletionMarker(teamID string) string {
	teamID = strings.TrimSpace(teamID)
	if teamID == "" {
		return ""
	}
	return "<!-- tastecode:workforce-team-completed:" + teamID + " -->"
}

// formatWorkforceTeamCompletionMessage implements the format workforce team completion message
// operation.
func formatWorkforceTeamCompletionMessage(team tui.BubbleREPLTeamStatus) string {
	teamID := strings.TrimSpace(team.TeamID)
	if teamID == "" {
		return ""
	}
	label := strings.TrimSpace(team.Name)
	if label == "" {
		label = teamID
	}
	status := strings.TrimSpace(team.Status)
	if status == "" {
		status = "completed"
	}
	var lines []string
	lines = append(lines, fmt.Sprintf("Agent team `%s` finished with status `%s`.", label, status))
	if team.Summary.Completed > 0 || team.Summary.Failed > 0 || team.Summary.Running > 0 || team.Summary.Unknown > 0 {
		lines = append(lines, fmt.Sprintf("Summary: %d completed, %d failed, %d running, %d unknown.", team.Summary.Completed, team.Summary.Failed, team.Summary.Running, team.Summary.Unknown))
	}
	orchestrationStatus := strings.TrimSpace(team.Orchestration.Status)
	orchestrationSummary := strings.TrimSpace(team.Orchestration.ResultSummary)
	orchestrationActivity := strings.TrimSpace(team.Orchestration.CurrentActivity)
	orchestrationError := strings.TrimSpace(team.Orchestration.Error)
	if orchestrationStatus != "" || orchestrationSummary != "" || orchestrationActivity != "" || orchestrationError != "" {
		if orchestrationStatus == "" {
			orchestrationStatus = "completed"
		}
		lines = append(lines, fmt.Sprintf("Orchestrator: %s", orchestrationStatus))
		if orchestrationSummary != "" {
			lines = append(lines, orchestrationSummary)
		} else if orchestrationActivity != "" {
			lines = append(lines, orchestrationActivity)
		}
		if orchestrationError != "" {
			lines = append(lines, "Orchestrator error: "+orchestrationError)
		}
	}
	for _, agent := range team.Agents {
		agentLabel := firstNonEmptyString(strings.TrimSpace(agent.Name), strings.TrimSpace(agent.Responsibility), strings.TrimSpace(agent.AgentID), "agent")
		agentStatus := firstNonEmptyString(strings.TrimSpace(agent.Status), "unknown")
		line := fmt.Sprintf("- %s: %s", agentLabel, agentStatus)
		if strings.TrimSpace(agent.ResultSummary) != "" {
			line += " — " + strings.TrimSpace(agent.ResultSummary)
		}
		var artifacts []string
		if strings.TrimSpace(agent.OutputFile) != "" {
			artifacts = append(artifacts, "output: "+strings.TrimSpace(agent.OutputFile))
		}
		if strings.TrimSpace(agent.ManifestFile) != "" {
			artifacts = append(artifacts, "manifest: "+strings.TrimSpace(agent.ManifestFile))
		}
		if len(artifacts) > 0 {
			line += " (" + strings.Join(artifacts, "; ") + ")"
		}
		if strings.TrimSpace(agent.Error) != "" {
			line += " Error: " + strings.TrimSpace(agent.Error)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// webChatManager.AutoByTastetatusForChat implements the AutoByTaste status for chat operation
// for the webChatManager receiver.
func (m *webChatManager) AutoByTastetatusForChat(chatID string, workspaceRoot string) runtimepkg.AutoByTastePublicStatus {
	state := m.Get(chatID, workspaceRoot)
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.runtime == nil {
		return runtimepkg.AutoByTastetate{}.PublicStatus()
	}
	return state.runtime.AutoByTastetate().PublicStatus()
}

// webChatManager.SetAutoByTasteForChat sets AutoByTaste for chat for the webChatManager receiver.
func (m *webChatManager) SetAutoByTasteForChat(chatID string, workspaceRoot string, AutoByTastetate runtimepkg.AutoByTastetate) {
	state := m.Get(chatID, workspaceRoot)
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.runtime != nil {
		state.runtime.SetAutoByTastetate(AutoByTastetate)
	}
}

// webChatManager.Submit implements the submit operation for the webChatManager receiver.
func (m *webChatManager) Submit(ctx context.Context, chatID string, workspaceRoot string, input string, route webui.ChatModelRoute, attachments []webui.ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
	input = strings.TrimSpace(input)
	workspaceRoot = m.ResolveWorkspaceRoot(workspaceRoot)
	state := m.GetWithRoute(chatID, workspaceRoot, route)
	m.refreshChatRoute(state, route)
	state.mu.Lock()
	defer state.mu.Unlock()
	state.emitMu.Lock()
	state.currentEmit = emit
	state.emitMu.Unlock()
	defer func() {
		state.emitMu.Lock()
		state.currentEmit = nil
		state.emitMu.Unlock()
	}()
	client := state.client
	if client == nil {
		client = m.currentClient()
	}
	if client != nil {
		ctx = runtimepkg.ContextWithAgentDefaultRoute(ctx, agentDefaultRouteFromClientAndRoute(client, state.modelRoute))
	}
	emit(tui.BubbleREPLStreamEvent{ChatID: state.session.SessionID})
	if input == "" {
		steerPrompt = strings.TrimSpace(steerPrompt)
		model := ""
		if client != nil {
			model = client.Model()
		}
		if steerPrompt != "" && state.runtime != nil && state.runtime.InjectTurnMessage(steerPrompt) {
			if state.monitor != nil {
				state.monitor.Info("webui.chat_steer_injected", "chat_id", chatID, "session_id", state.session.SessionID, "chars", len(steerPrompt))
			}
			return tui.BubbleREPLSubmitResult{ChatID: state.session.SessionID, ContextWindow: tuiContextWindow(state.runtime, model)}, nil
		}
		return tui.BubbleREPLSubmitResult{ChatID: state.session.SessionID, ContextWindow: tuiContextWindow(state.runtime, model)}, nil
	}
	if mode := webui.TurnEconomyModeFromContext(ctx); mode != "" && state.runtime != nil {
		state.runtime.SetTurnEconomyConfig(config.TurnEconomyConfig{Mode: mode})
	}
	if strings.HasPrefix(input, "/") {
		emitEstimatedContextWindow := func(extraChars int) {
			emitEstimatedTUIContextWindow(emit, state.runtime, client.Model(), extraChars)
		}
		emitEstimatedContextWindow(len(input))
		webPluginTools := runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(m.PluginManager), workspaceRoot)
		webPluginToolProvider := func() []runtimepkg.PluginTool {
			return runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(m.PluginManager), workspaceRoot)
		}
		if output, handled := handleReplSlashCommand(input, state.store, &state.session, &state.handle, state.repo, &state.repoHandle, &state.runtime, client, state.commandRegistry, m.currentMode(), m.AllowedTools, m.ReasoningEffort, runtimeMaxIterations(&m.Config.FeatureConfig), runtimeAutoCompactionThreshold(&m.Config.FeatureConfig), runtimeParallelismConfig(&m.Config.FeatureConfig), m.Config.FeatureConfig.Performance.TurnEconomy, m.ProcessMonitor, &state.monitor, state.askHandler, state.prompter, m.MCPManager, webPluginTools, webPluginToolProvider, m.HookConfigs, func(nextSession *session.Session, nextMonitor *logger.Logger, workspace string) []runtimepkg.Option {
			state.telemetry.Close()
			state.telemetry = newRuntimeTelemetryHandle(nextSession, nextMonitor, m.MonitorAgent, workspace, m.ProviderUsage)
			return state.telemetry.Options()
		}, m.TeamMonitorBroker); handled {
			emitEstimatedContextWindow(len(input) + len(output))
			if state.monitor != nil {
				state.monitor.Info("webui.command_handled", "chat_id", chatID, "session_id", state.session.SessionID, "command", slashCommandName(input), "cwd", workspaceRoot)
			}
			if state.runtime != nil {
				state.runtime.RecordFeatureTelemetry("command", "handled", map[string]interface{}{"command": slashCommandName(input), "chat_id": chatID})
			}
			isGSDCommand := isGSDSlashCommand(input)
			if isGSDCommand {
				liveGSDChars := 0
				updateGSDContext := func(extraChars int) {
					liveGSDChars = max(liveGSDChars, extraChars)
					emitEstimatedContextWindow(len(input) + len(output) + liveGSDChars)
				}
				if err := runGSDInteractiveDiscovery(ctx, output, state.commandRegistry, client, emit, updateGSDContext); err != nil {
					return tui.BubbleREPLSubmitResult{ChatID: state.session.SessionID, ContextWindow: estimatedTUIContextWindow(state.runtime, client.Model(), len(input)+len(output)+liveGSDChars)}, err
				}
				if gsdOutputHasInteractivePrompt(output) {
					return tui.BubbleREPLSubmitResult{ChatID: state.session.SessionID, ContextWindow: estimatedTUIContextWindow(state.runtime, client.Model(), len(input)+len(output)+liveGSDChars)}, nil
				}
				if shouldRunGSDImproveLive(input, output) {
					return runAssistantTurnFor(ctx, buildGSDImproveLivePrompt(input, output), emit, state.runtime, state.monitor, state.session, m.AssistantTurnOptions)
				}
				if shouldRunGSDWebsiteCopyLive(input, output) {
					return runAssistantTurnFor(ctx, buildGSDWebsiteCopyLivePrompt(input, output), emit, state.runtime, state.monitor, state.session, m.AssistantTurnOptions)
				}
				if shouldRunGSDAutonomousLive(input, output) {
					return runAssistantTurnFor(ctx, buildGSDAutonomousLivePrompt(input, output), emit, state.runtime, state.monitor, state.session, m.AssistantTurnOptions)
				}
				if shouldRunGSDDebugLive(input, output) {
					return runAssistantTurnFor(ctx, buildGSDDebugLivePrompt(input, output), emit, state.runtime, state.monitor, state.session, m.AssistantTurnOptions)
				}
				if shouldRunGSDCodebaseMapLive(input, output) {
					return runAssistantTurnFor(ctx, buildGSDCodebaseMapLivePrompt(input, output), emit, state.runtime, state.monitor, state.session, m.AssistantTurnOptions)
				}
			}
			if isAutoByTastelashCommand(input) && shouldRunAutoByTasteLive(input, output) {
				return runAssistantTurnFor(ctx, buildAutoByTasteLivePrompt(input, output), emit, state.runtime, state.monitor, state.session, m.AssistantTurnOptions)
			}
			if shouldRunDoctorLive(input, output) {
				return runAssistantTurnFor(ctx, buildDoctorLivePrompt(input, output), emit, state.runtime, state.monitor, state.session, m.AssistantTurnOptions)
			}
			if shouldSuppressGSDStaticTUIOutput(input, output, m.SupportsInteractivePrompts) {
				return tui.BubbleREPLSubmitResult{
					ChatID:        state.session.SessionID,
					ContextWindow: estimatedTUIContextWindow(state.runtime, client.Model(), len(input)+len(output)),
					Provider:      replTUIProviderInfo(m.Config, client),
				}, nil
			}
			return tui.BubbleREPLSubmitResult{
				ChatID:        state.session.SessionID,
				Output:        output,
				ContextWindow: estimatedTUIContextWindow(state.runtime, client.Model(), len(input)+len(output)),
				Provider:      replTUIProviderInfo(m.Config, client),
			}, nil
		}
	}
	turnMode := webui.TurnModeFromContext(ctx)
	if handled, message, err := handleDirectFileRequest(ctx, workspaceRoot, m.currentMode(), input); handled {
		if err != nil && state.monitor != nil {
			state.monitor.Error("webui.chat_direct_file_request_failed", err, "chat_id", chatID, "session_id", state.session.SessionID)
		}
		return tui.BubbleREPLSubmitResult{
			ChatID:        state.session.SessionID,
			Output:        message,
			ContextWindow: tuiContextWindow(state.runtime, client.Model()),
		}, err
	}
	assistantOptions := m.AssistantTurnOptions
	assistantOptions.TurnScopeInstructions = strings.TrimSpace(steerPrompt)
	assistantOptions.UserContentBlocks = webChatUserContentBlocks(input, attachments)
	if isPlanTurnMode(turnMode) {
		assistantOptions = assistantOptions.withAdditionalSystemPrompt(planTurnModeSystemPrompt)
	}
	result, err := runAssistantTurnFor(ctx, input, emit, state.runtime, state.monitor, state.session, assistantOptions)
	result.ChatID = state.session.SessionID
	if persistDisplayMetadataOnLatestUserMessage(state.session, attachments, steerPrompt) {
		if saveErr := saveSessionWithRepository(state.repo, state.repoHandle, state.session); saveErr != nil && state.monitor != nil {
			state.monitor.Error("webui.chat_user_metadata_save_failed", saveErr, "chat_id", chatID, "session_id", state.session.SessionID)
		}
	}
	return result, err
}

// persistPluginAttachmentsOnLatestUserMessage implements the persist plugin attachments on
// latest user message operation.

func isPlanTurnMode(mode string) bool {
	mode = strings.TrimSpace(strings.ToLower(mode))
	return mode == "plan" || mode == "planmode" || mode == "plan_mode"
}

const planTurnModeSystemPrompt = `

# Plan mode
The current UI turn is in Plan mode. Use available read-only/search/context tools to inspect the codebase and gather relevant details before answering. Do not modify files, run write operations, apply patches, create commits, or start implementation work in this turn. Produce a concise, actionable implementation plan with the evidence you found, risks, and suggested verification steps. If the user explicitly asks you to implement while Plan mode is active, explain that this turn is planning-only and provide the plan instead.`

func (options replAssistantTurnOptions) withAdditionalSystemPrompt(extra string) replAssistantTurnOptions {
	extra = strings.TrimSpace(extra)
	if extra == "" {
		return options
	}
	baseProvider := options.SystemPrompt
	options.SystemPrompt = func() string {
		base := ""
		if baseProvider != nil {
			base = strings.TrimSpace(baseProvider())
		}
		if base == "" {
			return extra
		}
		return base + "\n\n" + extra
	}
	return options
}

func webChatUserContentBlocks(input string, attachments []webui.ChatAttachment) []types.ContentBlock {
	blocks := []types.ContentBlock{types.NewTextBlock(input)}
	for _, attachment := range attachments {
		if strings.TrimSpace(attachment.Type) == "plugin" {
			continue
		}
		path := strings.TrimSpace(attachment.Path)
		if path == "" {
			continue
		}
		fileName := strings.TrimSpace(attachment.Name)
		if fileName == "" {
			fileName = filepath.Base(path)
		}
		blockType := "file"
		attachmentType := strings.ToLower(strings.TrimSpace(attachment.Type))
		if attachment.IsImage || attachmentType == "image" {
			blockType = "image"
		}
		blocks = append(blocks, types.ContentBlock{
			Type:     blockType,
			Path:     path,
			FileName: fileName,
		})
	}
	return blocks
}

func persistDisplayMetadataOnLatestUserMessage(sess *session.Session, attachments []webui.ChatAttachment, steerPrompt string) bool {
	changed := persistPluginAttachmentsOnLatestUserMessage(sess, attachments)
	steerPrompt = strings.TrimSpace(steerPrompt)
	if sess == nil || steerPrompt == "" {
		return changed
	}
	for i := len(sess.Messages) - 1; i >= 0; i-- {
		if sess.Messages[i].Role != types.MessageRoleUser {
			continue
		}
		for _, block := range sess.Messages[i].Blocks {
			if block.Type == "steer_prompt" && strings.TrimSpace(block.Text) == steerPrompt {
				return changed
			}
		}
		sess.Messages[i].Blocks = append(sess.Messages[i].Blocks, types.ContentBlock{Type: "steer_prompt", Text: steerPrompt})
		return true
	}
	return changed
}

func persistPluginAttachmentsOnLatestUserMessage(sess *session.Session, attachments []webui.ChatAttachment) bool {
	if sess == nil || len(attachments) == 0 {
		return false
	}
	blocks := pluginAttachmentBlocks(attachments)
	if len(blocks) == 0 {
		return false
	}
	for i := len(sess.Messages) - 1; i >= 0; i-- {
		if sess.Messages[i].Role != types.MessageRoleUser {
			continue
		}
		existing := map[string]struct{}{}
		for _, block := range sess.Messages[i].Blocks {
			if block.Type == "plugin" && strings.TrimSpace(block.ID) != "" {
				existing[strings.TrimSpace(block.ID)] = struct{}{}
			}
		}
		for _, block := range blocks {
			if block.ID != "" {
				if _, ok := existing[block.ID]; ok {
					continue
				}
				existing[block.ID] = struct{}{}
			}
			sess.Messages[i].Blocks = append(sess.Messages[i].Blocks, block)
		}
		return true
	}
	return false
}

// pluginAttachmentBlocks implements the plugin attachment blocks operation.
func pluginAttachmentBlocks(attachments []webui.ChatAttachment) []types.ContentBlock {
	blocks := make([]types.ContentBlock, 0, len(attachments))
	for _, attachment := range attachments {
		if strings.TrimSpace(attachment.Type) != "plugin" {
			continue
		}
		id := strings.TrimSpace(attachment.ID)
		if id == "" {
			continue
		}
		blocks = append(blocks, types.ContentBlock{
			Type:        "plugin",
			ID:          id,
			Name:        strings.TrimSpace(attachment.Name),
			Version:     strings.TrimSpace(attachment.Version),
			Kind:        strings.TrimSpace(attachment.Kind),
			Description: strings.TrimSpace(attachment.Description),
			Icon:        strings.TrimSpace(attachment.Icon),
			Enabled:     attachment.Enabled,
		})
	}
	return blocks
}

// webChatManager.refreshChatRoute implements the refresh chat route operation for the
// webChatManager receiver.
func (m *webChatManager) refreshChatRoute(state *webChatRuntime, route webui.ChatModelRoute) {
	if m == nil || state == nil || state.session == nil {
		return
	}
	client, normalizedRoute := m.clientForRoute(route)
	if client == nil {
		return
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	state.client = client
	state.modelRoute = normalizedRoute
	state.session.Model = client.Model()
	workspaceRoot := m.ResolveWorkspaceRoot(state.session.WorkspaceRoot())
	chatMonitor := state.monitor
	if chatMonitor == nil {
		chatMonitor = m.mainMonitor()
	}
	if chatMonitor == nil {
		chatMonitor = logger.Default()
	}
	chatAskHandler := m.askHandlerForState(state)
	chatPermissionPrompter := m.prompterForState(state)
	state.askHandler = chatAskHandler
	state.prompter = chatPermissionPrompter
	webPluginTools := runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(m.PluginManager), workspaceRoot)
	webPluginToolProvider := func() []runtimepkg.PluginTool {
		return runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(m.PluginManager), workspaceRoot)
	}
	chatRuntimeOptions := replRuntimeOptions(workspaceRoot, agentDefaultRouteFromClientAndRoute(client, normalizedRoute), m.currentMode(), m.AllowedTools, chatMonitor, m.ReasoningEffort, runtimeMaxIterations(&m.Config.FeatureConfig), runtimeAutoCompactionThreshold(&m.Config.FeatureConfig), runtimeParallelismConfig(&m.Config.FeatureConfig), m.Config.FeatureConfig.Performance.TurnEconomy, &m.Config.FeatureConfig, chatAskHandler, chatPermissionPrompter, m.MCPManager, webPluginTools, webPluginToolProvider, m.HookConfigs)
	chatRuntimeOptions = append(chatRuntimeOptions, runtimepkg.WithTeamMonitorPublisher(m.TeamMonitorBroker))
	chatRuntimeOptions = append(chatRuntimeOptions, toolErrorDiagnosticsRuntimeOption(workspaceRoot, state.session, chatMonitor))
	chatRuntimeOptions = append(chatRuntimeOptions, state.telemetry.Options()...)
	chatRuntimeOptions = appendSessionRepositoryOption(chatRuntimeOptions, state.repo, state.repoHandle)
	state.runtime = runtimepkg.New(state.session, client, chatRuntimeOptions...)
	state.commandRegistry = m.newCommandRegistry(state, workspaceRoot, webPluginTools, chatAskHandler, chatPermissionPrompter)
}

// webChatManager.RefreshProviderForChats implements the refresh provider for chats operation
// for the webChatManager receiver.
func (m *webChatManager) RefreshProviderForChats(result commandspkg.ProviderSwitchResult) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, state := range m.chats {
		if state == nil || state.session == nil {
			continue
		}
		state.mu.Lock()
		client := m.currentClient()
		state.client = client
		state.modelRoute = webui.ChatModelRoute{
			ProviderID:    firstNonEmptyString(result.ID, result.Provider),
			ProviderLabel: firstNonEmptyString(result.Label, result.Provider),
			Model:         firstNonEmptyString(result.Model, client.Model()),
			BaseURL:       firstNonEmptyString(result.BaseURL, client.BaseURL()),
		}
		state.session.Model = client.Model()
		chatMonitor := state.monitor
		if chatMonitor == nil {
			chatMonitor = m.mainMonitor()
		}
		if chatMonitor == nil {
			chatMonitor = logger.Default()
		}
		workspaceRoot := m.ResolveWorkspaceRoot(state.session.WorkspaceRoot())
		chatAskHandler := m.askHandlerForState(state)
		chatPermissionPrompter := m.prompterForState(state)
		switchedRuntimeOptions := replRuntimeOptions(workspaceRoot, agentDefaultRouteFromClientAndRoute(client, state.modelRoute), m.currentMode(), m.AllowedTools, chatMonitor, m.ReasoningEffort, runtimeMaxIterations(&m.Config.FeatureConfig), runtimeAutoCompactionThreshold(&m.Config.FeatureConfig), runtimeParallelismConfig(&m.Config.FeatureConfig), m.Config.FeatureConfig.Performance.TurnEconomy, &m.Config.FeatureConfig, chatAskHandler, chatPermissionPrompter, m.MCPManager, m.rootPluginTools(), m.rootPluginToolProvider(), m.HookConfigs)
		switchedRuntimeOptions = append(switchedRuntimeOptions, runtimepkg.WithTeamMonitorPublisher(m.TeamMonitorBroker))
		switchedRuntimeOptions = append(switchedRuntimeOptions, toolErrorDiagnosticsRuntimeOption(workspaceRoot, state.session, chatMonitor))
		switchedRuntimeOptions = append(switchedRuntimeOptions, state.telemetry.Options()...)
		switchedRuntimeOptions = appendSessionRepositoryOption(switchedRuntimeOptions, state.repo, state.repoHandle)
		state.runtime = runtimepkg.New(state.session, client, switchedRuntimeOptions...)
		state.runtime.RecordFeatureTelemetry("provider", "switched", map[string]interface{}{
			"provider": result.Provider,
			"model":    result.Model,
			"chat_id":  state.chatID,
		})
		state.mu.Unlock()
	}
}

// webChatManager.RefreshPermissionPolicy implements the refresh permission policy operation
// for the webChatManager receiver.
func (m *webChatManager) RefreshPermissionPolicy() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, state := range m.chats {
		if state != nil && state.runtime != nil {
			state.runtime.SetPermissionPolicy(replPermissionPolicy(m.currentMode(), m.AllowedTools, m.rootPluginTools()))
		}
	}
}

// webChatManager.Get returns get for the webChatManager receiver.
func (m *webChatManager) Get(chatID string, workspaceRoot string) *webChatRuntime {
	return m.GetWithRoute(chatID, workspaceRoot, webui.ChatModelRoute{})
}

// webChatManager.GetWithRoute returns with route for the webChatManager receiver.
func (m *webChatManager) GetWithRoute(chatID string, workspaceRoot string, route webui.ChatModelRoute) *webChatRuntime {
	chatID = normalizeWebChatID(chatID)
	workspaceRoot = m.ResolveWorkspaceRoot(workspaceRoot)
	chatStore, err := session.FromCwd(workspaceRoot)
	if err != nil {
		workspaceRoot = m.BaseCWD
		chatStore = m.RootStore
	}
	key := m.chatKey(chatID, workspaceRoot)
	m.mu.Lock()
	defer m.mu.Unlock()
	if state := m.chats[key]; state != nil {
		return state
	}
	chatRepo, repoErr := m.SessionResolver.Repository(context.Background(), workspaceRoot)
	if repoErr != nil {
		m.log().Error("webui.chat_repository_failed", repoErr, "chat_id", chatID, "cwd", workspaceRoot)
		chatRepo = m.FallbackRepository
	}
	var loaded *persist.LoadedSession
	if loadedSession, err := chatRepo.Load(context.Background(), sessionRefFromReference(chatID, m.SessionResolver.Backend())); err == nil {
		loaded = &loadedSession
	} else if persistedReference := m.loadPersistedReference(chatID, workspaceRoot); persistedReference != "" {
		if loadedSession, err := chatRepo.Load(context.Background(), sessionRefFromReference(persistedReference, m.SessionResolver.Backend())); err == nil {
			loaded = &loadedSession
		} else {
			m.log().Error("webui.chat_session_mapping_resolve_failed", err, "chat_id", chatID, "session_reference", persistedReference, "cwd", workspaceRoot)
		}
	}
	state := m.newRuntime(chatID, workspaceRoot, chatStore, chatRepo, loaded, route)
	m.persistReference(chatID, workspaceRoot, state)
	m.chats[key] = state
	return state
}

// webChatManager.getExisting implements the get existing operation for the webChatManager receiver.
func (m *webChatManager) getExisting(chatID string, workspaceRoot string) *webChatRuntime {
	if m == nil {
		return nil
	}
	key := m.chatKey(chatID, workspaceRoot)
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.chats[key]
}

// webChatManager.newRuntime implements the new runtime operation for the webChatManager receiver.
func (m *webChatManager) newRuntime(chatID string, workspaceRoot string, chatStore *session.SessionStore, chatRepo persist.Repository, loaded *persist.LoadedSession, route webui.ChatModelRoute) *webChatRuntime {
	client, normalizedRoute := m.clientForRoute(route)
	var chatSession *session.Session
	var chatHandle session.SessionHandle
	var chatRepoHandle persist.SessionHandle
	if loaded != nil && loaded.Session != nil {
		chatSession = loaded.Session
		chatRepoHandle = loaded.Handle
		chatHandle = legacySessionHandleFromPersist(chatRepoHandle)
		chatSession.WithWorkspaceRoot(workspaceRoot)
	} else {
		created, createErr := chatRepo.Create(context.Background(), persist.CreateSessionRequest{
			WorkspaceRoot: workspaceRoot,
			Model:         client.Model(),
		})
		if createErr != nil {
			m.log().Error("webui.chat_session_create_failed", createErr, "chat_id", chatID, "cwd", workspaceRoot)
			chatSession = session.New().WithWorkspaceRoot(workspaceRoot)
			chatRepoHandle = persist.SessionHandle{ID: chatSession.SessionID, WorkspaceRoot: workspaceRoot, Backend: m.SessionResolver.Backend()}
		} else {
			chatSession = created.Session
			chatRepoHandle = created.Handle
		}
		chatHandle = legacySessionHandleFromPersist(chatRepoHandle)
	}
	chatSession.Model = client.Model()
	chatMonitor := m.log()
	if sessionMonitor, logErr := m.log().ForSession(chatSession.SessionID); logErr != nil {
		m.log().Error("webui.chat_logger_failed", logErr, "chat_id", chatID, "session_id", chatSession.SessionID)
	} else {
		chatMonitor = sessionMonitor
	}
	state := &webChatRuntime{
		chatID:     chatID,
		session:    chatSession,
		client:     client,
		modelRoute: normalizedRoute,
		handle:     chatHandle,
		repoHandle: chatRepoHandle,
		repo:       chatRepo,
		monitor:    chatMonitor,
		store:      chatStore,
	}
	chatAskHandler := m.askHandlerForState(state)
	chatPermissionPrompter := m.prompterForState(state)
	state.askHandler = chatAskHandler
	state.prompter = chatPermissionPrompter
	webPluginTools := runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(m.PluginManager), workspaceRoot)
	webPluginToolProvider := func() []runtimepkg.PluginTool {
		return runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(m.PluginManager), workspaceRoot)
	}
	state.telemetry = newRuntimeTelemetryHandle(chatSession, chatMonitor, m.MonitorAgent, workspaceRoot, m.ProviderUsage)
	chatRuntimeOptions := replRuntimeOptions(workspaceRoot, agentDefaultRouteFromClientAndRoute(client, normalizedRoute), m.currentMode(), m.AllowedTools, chatMonitor, m.ReasoningEffort, runtimeMaxIterations(&m.Config.FeatureConfig), runtimeAutoCompactionThreshold(&m.Config.FeatureConfig), runtimeParallelismConfig(&m.Config.FeatureConfig), m.Config.FeatureConfig.Performance.TurnEconomy, &m.Config.FeatureConfig, chatAskHandler, chatPermissionPrompter, m.MCPManager, webPluginTools, webPluginToolProvider, m.HookConfigs)
	chatRuntimeOptions = append(chatRuntimeOptions, runtimepkg.WithTeamMonitorPublisher(m.TeamMonitorBroker))
	chatRuntimeOptions = append(chatRuntimeOptions, toolErrorDiagnosticsRuntimeOption(workspaceRoot, chatSession, chatMonitor))
	chatRuntimeOptions = append(chatRuntimeOptions, state.telemetry.Options()...)
	chatRuntimeOptions = appendSessionRepositoryOption(chatRuntimeOptions, chatRepo, chatRepoHandle)
	state.runtime = runtimepkg.New(chatSession, client, chatRuntimeOptions...)
	state.runtime.RecordFeatureTelemetry("web_chat", "started", map[string]interface{}{"chat_id": chatID})
	state.commandRegistry = m.newCommandRegistry(state, workspaceRoot, webPluginTools, chatAskHandler, chatPermissionPrompter)
	chatMonitor.Info("webui.chat_started",
		"chat_id", chatID,
		"session_id", chatSession.SessionID,
		"model", client.Model(),
		"provider", client.Provider().String(),
		"cwd", workspaceRoot,
		"session_backend", chatRepoHandle.Backend,
		"session_uri", sessionURIForDisplay(chatRepoHandle, chatHandle.Path),
		"autosave_path", chatHandle.Path,
	)
	return state
}

// webChatManager.newCommandRegistry implements the new command registry operation for the
// webChatManager receiver.
func (m *webChatManager) newCommandRegistry(state *webChatRuntime, workspaceRoot string, webPluginTools []runtimepkg.PluginTool, chatAskHandler runtimepkg.AskUserQuestionHandler, chatPermissionPrompter runtimepkg.PermissionPrompter) *commandspkg.CommandRegistry {
	client := state.client
	if client == nil {
		client = m.currentClient()
	}
	return commandspkg.NewCommandRegistry(&commandspkg.CommandContext{
		PermissionMode:      runtimePermissionMode(m.currentMode()),
		Config:              &m.Config.FeatureConfig,
		CWD:                 workspaceRoot,
		Version:             "0.1.2",
		ModelName:           client.Model(),
		ProviderName:        firstNonEmptyString(providerLabelFromFeature(m.Config.FeatureConfig), client.Provider().String()),
		ContextWindowTokens: contextWindowMaxForClient(client),
		ActiveSession: func() *session.Session {
			return state.session
		},
		ActiveRuntime: func() *runtimepkg.ConversationRuntime {
			return state.runtime
		},
		MCPManager:    m.MCPManager,
		PluginManager: m.PluginManager,
		PersistPluginState: func(pluginID string, enabled bool) error {
			return config.SetPluginStateInSettings(findConfigDir(), pluginID, enabled)
		},
		SetPlanMode: func(enabled bool, current runtimepkg.PermissionMode) (*config.PlanModeSettingsState, error) {
			planState, err := config.SetPlanModeInSettings(findConfigDir(), enabled, configPermissionModeFromRuntime(current))
			if err != nil {
				return nil, err
			}
			*m.Mode = planState.ActivePermissionMode
			m.Config.FeatureConfig.PlanMode.Enabled = planState.Enabled
			m.Config.FeatureConfig.PlanMode.PreviousPermissionMode = planState.PreviousPermissionMode
			active := planState.ActivePermissionMode
			m.Config.FeatureConfig.PermissionMode = &active
			if rt := m.RootRuntime(); rt != nil {
				rt.SetPermissionPolicy(replPermissionPolicy(m.currentMode(), m.AllowedTools, m.rootPluginTools()))
			}
			if state.runtime != nil {
				state.runtime.SetPermissionPolicy(replPermissionPolicy(m.currentMode(), m.AllowedTools, webPluginTools))
			}
			return planState, nil
		},
		SessionPath: func() string {
			return state.handle.Path
		},
		SaveSession: func() error {
			return saveSessionWithRepository(state.repo, state.repoHandle, state.session)
		},
		LoadSession: func(reference string) (*session.Session, string, error) {
			if err := saveSessionWithRepository(state.repo, state.repoHandle, state.session); err != nil {
				return nil, "", fmt.Errorf("save current session: %w", err)
			}
			loaded, err := state.repo.Load(context.Background(), sessionRefFromReference(reference, state.repoHandle.Backend))
			if err != nil {
				return nil, "", err
			}
			loaded.Session.WithWorkspaceRoot(workspaceRoot)
			if state.modelRoute.Model != "" {
				loaded.Session.Model = state.modelRoute.Model
			} else if loaded.Session.Model == "" {
				loaded.Session.Model = client.Model()
			}
			nextMonitor := state.monitor
			if nextMonitor == nil {
				nextMonitor = m.log()
			}
			if m.ProcessMonitor != nil {
				if sessionMonitor, logErr := m.ProcessMonitor.ForSession(loaded.Session.SessionID); logErr != nil {
					m.ProcessMonitor.Error("webui.chat_logger_failed", logErr, "chat_id", state.chatID, "session_id", loaded.Session.SessionID)
				} else {
					if state.monitor != nil && state.monitor != m.ProcessMonitor {
						_ = state.monitor.Close()
					}
					state.monitor = sessionMonitor
					nextMonitor = sessionMonitor
				}
			}
			state.session = loaded.Session
			state.repoHandle = loaded.Handle
			state.handle = legacySessionHandleFromPersist(state.repoHandle)
			m.persistReference(state.chatID, workspaceRoot, state)
			state.telemetry.Close()
			state.telemetry = newRuntimeTelemetryHandle(state.session, nextMonitor, m.MonitorAgent, workspaceRoot, m.ProviderUsage)
			loadedRuntimeOptions := replRuntimeOptions(workspaceRoot, agentDefaultRouteFromClientAndRoute(client, state.modelRoute), m.currentMode(), m.AllowedTools, nextMonitor, m.ReasoningEffort, runtimeMaxIterations(&m.Config.FeatureConfig), runtimeAutoCompactionThreshold(&m.Config.FeatureConfig), runtimeParallelismConfig(&m.Config.FeatureConfig), m.Config.FeatureConfig.Performance.TurnEconomy, &m.Config.FeatureConfig, chatAskHandler, chatPermissionPrompter, m.MCPManager, webPluginTools, func() []runtimepkg.PluginTool {
				return runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(m.PluginManager), workspaceRoot)
			}, m.HookConfigs)
			loadedRuntimeOptions = append(loadedRuntimeOptions, runtimepkg.WithTeamMonitorPublisher(m.TeamMonitorBroker))
			loadedRuntimeOptions = append(loadedRuntimeOptions, toolErrorDiagnosticsRuntimeOption(workspaceRoot, state.session, nextMonitor))
			loadedRuntimeOptions = append(loadedRuntimeOptions, state.telemetry.Options()...)
			loadedRuntimeOptions = appendSessionRepositoryOption(loadedRuntimeOptions, state.repo, state.repoHandle)
			state.runtime = runtimepkg.New(state.session, client, loadedRuntimeOptions...)
			state.runtime.RecordFeatureTelemetry("session", "loaded", map[string]interface{}{"chat_id": state.chatID, "message_count": state.session.MessageCount()})
			return state.session, sessionURIForDisplay(state.repoHandle, state.handle.Path), nil
		},
		ListSessions: func() ([]session.ManagedSessionSummary, error) {
			summaries, err := state.repo.List(context.Background(), persist.ListSessionsQuery{
				WorkspaceRoot:   workspaceRoot,
				ActiveSessionID: state.session.SessionID,
			})
			if err != nil {
				return nil, err
			}
			return managedSummariesFromPersist(summaries), nil
		},
		ForkSession: func(branchName string) (*session.Session, string, error) {
			if err := saveSessionWithRepository(state.repo, state.repoHandle, state.session); err != nil {
				return nil, "", fmt.Errorf("save current session: %w", err)
			}
			forked, err := state.repo.Fork(context.Background(), state.repoHandle, persist.ForkSessionRequest{BranchName: branchName})
			if err != nil {
				return nil, "", err
			}
			nextMonitor := state.monitor
			if nextMonitor == nil {
				nextMonitor = m.log()
			}
			if m.ProcessMonitor != nil {
				if sessionMonitor, logErr := m.ProcessMonitor.ForSession(forked.Session.SessionID); logErr != nil {
					m.ProcessMonitor.Error("webui.chat_logger_failed", logErr, "chat_id", state.chatID, "session_id", forked.Session.SessionID)
				} else {
					if state.monitor != nil && state.monitor != m.ProcessMonitor {
						_ = state.monitor.Close()
					}
					state.monitor = sessionMonitor
					nextMonitor = sessionMonitor
				}
			}
			forked.Session.Model = firstNonEmptyString(state.modelRoute.Model, client.Model())
			forked.Session.WithWorkspaceRoot(workspaceRoot)
			state.session = forked.Session
			state.repoHandle = forked.Handle
			state.handle = legacySessionHandleFromPersist(state.repoHandle)
			m.persistReference(state.chatID, workspaceRoot, state)
			state.telemetry.Close()
			state.telemetry = newRuntimeTelemetryHandle(state.session, nextMonitor, m.MonitorAgent, workspaceRoot, m.ProviderUsage)
			forkRuntimeOptions := replRuntimeOptions(workspaceRoot, agentDefaultRouteFromClientAndRoute(client, state.modelRoute), m.currentMode(), m.AllowedTools, nextMonitor, m.ReasoningEffort, runtimeMaxIterations(&m.Config.FeatureConfig), runtimeAutoCompactionThreshold(&m.Config.FeatureConfig), runtimeParallelismConfig(&m.Config.FeatureConfig), m.Config.FeatureConfig.Performance.TurnEconomy, &m.Config.FeatureConfig, chatAskHandler, chatPermissionPrompter, m.MCPManager, webPluginTools, func() []runtimepkg.PluginTool {
				return runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(m.PluginManager), workspaceRoot)
			}, m.HookConfigs)
			forkRuntimeOptions = append(forkRuntimeOptions, runtimepkg.WithTeamMonitorPublisher(m.TeamMonitorBroker))
			forkRuntimeOptions = append(forkRuntimeOptions, toolErrorDiagnosticsRuntimeOption(workspaceRoot, state.session, nextMonitor))
			forkRuntimeOptions = append(forkRuntimeOptions, state.telemetry.Options()...)
			forkRuntimeOptions = appendSessionRepositoryOption(forkRuntimeOptions, state.repo, state.repoHandle)
			state.runtime = runtimepkg.New(state.session, client, forkRuntimeOptions...)
			state.runtime.RecordFeatureTelemetry("session", "forked", map[string]interface{}{"chat_id": state.chatID, "parent_session_id": sessionForkParentID(forked.Session)})
			return state.session, sessionURIForDisplay(state.repoHandle, state.handle.Path), nil
		},
		ListProviders: func() []commandspkg.ProviderChoice {
			return replProviderChoices(m.Config, m.currentClient(), m.InitialLocalBaseURL, m.InitialLocalModel)
		},
		SwitchProvider: m.SwitchProvider,
	})
}

// webChatManager.askHandlerForState implements the ask handler for state operation for the
// webChatManager receiver.
func (m *webChatManager) askHandlerForState(state *webChatRuntime) runtimepkg.AskUserQuestionHandler {
	return runtimepkg.AskUserQuestionHandler(func(ctx context.Context, input string) (string, error) {
		state.emitMu.Lock()
		chatEmit := state.currentEmit
		state.emitMu.Unlock()
		if chatEmit == nil {
			return "", fmt.Errorf("ask_user_question UI prompt is not available for chat %s", state.chatID)
		}
		return askUserQuestionViaTUI(ctx, input, chatEmit)
	})
}

// webChatManager.prompterForState implements the prompter for state operation for the
// webChatManager receiver.
func (m *webChatManager) prompterForState(state *webChatRuntime) *tuiPermissionPrompter {
	return &tuiPermissionPrompter{
		emit: func() tui.BubbleREPLEmit {
			state.emitMu.Lock()
			defer state.emitMu.Unlock()
			return state.currentEmit
		},
	}
}

// webChatManager.loadPersistedReference implements the load persisted reference operation for
// the webChatManager receiver.
func (m *webChatManager) loadPersistedReference(chatID string, workspaceRoot string) string {
	if m.RuntimeStore == nil {
		return ""
	}
	reference, ok, err := m.RuntimeStore.GetValue("web_chat_sessions", m.sessionMapKey(chatID, workspaceRoot))
	if err != nil {
		m.log().Error("webui.chat_session_mapping_load_failed", err, "chat_id", chatID, "cwd", workspaceRoot)
		return ""
	}
	if !ok {
		return ""
	}
	return strings.TrimSpace(reference)
}

// webChatManager.persistReference implements the persist reference operation for the
// webChatManager receiver.
func (m *webChatManager) persistReference(chatID string, workspaceRoot string, state *webChatRuntime) {
	if m.RuntimeStore == nil || state == nil || state.session == nil {
		return
	}
	reference := strings.TrimSpace(state.session.SessionID)
	if reference == "" && state.repoHandle.ID != "" {
		reference = strings.TrimSpace(state.repoHandle.ID)
	}
	if reference == "" {
		reference = strings.TrimSpace(state.handle.ID)
	}
	if reference == "" || reference == strings.TrimSpace(chatID) {
		return
	}
	if err := m.RuntimeStore.PutValue("web_chat_sessions", m.sessionMapKey(chatID, workspaceRoot), reference); err != nil {
		m.log().Error("webui.chat_session_mapping_save_failed", err, "chat_id", chatID, "session_id", reference, "cwd", workspaceRoot)
	}
}

// webChatManager.chatKey implements the chat key operation for the webChatManager receiver.
func (m *webChatManager) chatKey(chatID string, workspaceRoot string) string {
	return filepath.Clean(workspaceRoot) + "\x00" + normalizeWebChatID(chatID)
}

// webChatManager.sessionMapKey implements the session map key operation for the webChatManager
// receiver.
func (m *webChatManager) sessionMapKey(chatID string, workspaceRoot string) string {
	return filepath.Clean(workspaceRoot) + "\x00" + normalizeWebChatID(chatID)
}

// webChatManager.rootSessionID implements the root session id operation for the webChatManager
// receiver.
func (m *webChatManager) rootSessionID() string {
	if m.RootSessionID == nil {
		return ""
	}
	return strings.TrimSpace(m.RootSessionID())
}

// webChatManager.currentClient implements the current client operation for the webChatManager
// receiver.
func (m *webChatManager) currentClient() *api.Client {
	if m.Client == nil {
		return nil
	}
	return m.Client()
}

// webChatManager.clientForRoute implements the client for route operation for the
// webChatManager receiver.
func (m *webChatManager) clientForRoute(route webui.ChatModelRoute) (*api.Client, webui.ChatModelRoute) {
	if m == nil {
		return nil, normalizeChatModelRoute(route)
	}
	fallback := m.currentClient()
	if fallback == nil || m.Config == nil {
		return fallback, normalizeChatModelRoute(route)
	}
	route = normalizeChatModelRoute(route)
	if chatModelRouteIsEmpty(route) {
		return fallback, webui.ChatModelRoute{
			ProviderID:    firstNonEmptyString(providerLabelFromFeature(m.Config.FeatureConfig), fallback.Provider().String()),
			ProviderLabel: firstNonEmptyString(providerLabelFromFeature(m.Config.FeatureConfig), fallback.Provider().String()),
			Model:         fallback.Model(),
			BaseURL:       fallback.BaseURL(),
		}
	}

	nextCfg := *m.Config
	nextFeature := nextCfg.FeatureConfig
	nextFeature.Providers = cloneProviderEndpointConfigMap(nextFeature.Providers)
	providerID := normalizeProviderChoiceID(firstNonEmptyString(route.ProviderID, route.ProviderLabel))
	if providerID != "" {
		nextFeature.DefaultProvider = &providerID
		endpoint, hasEndpoint := nextFeature.Providers[providerID]
		if !hasEndpoint {
			endpoint = defaultEndpointForProviderRoute(providerID, route)
		}
		if route.BaseURL != "" {
			endpoint.BaseURL = route.BaseURL
		}
		if endpoint.OpenAIAPI != "" {
			nextFeature.OpenAIAPI = endpoint.OpenAIAPI
		}
		if endpoint.Auth != "" {
			nextFeature.Auth = endpoint.Auth
		}
		if endpoint.OAuthProvider != "" {
			nextFeature.OAuthProvider = endpoint.OAuthProvider
		}
		if endpoint.OAuthTokenEnv != "" {
			nextFeature.OAuthTokenEnv = endpoint.OAuthTokenEnv
		}
		if endpoint.OAuthTokenPath != "" {
			nextFeature.OAuthTokenPath = endpoint.OAuthTokenPath
		}
		if endpoint.ConversationDisplay != "" {
			nextFeature.ConversationDisplay = normalizeProviderConversationDisplay(endpoint.ConversationDisplay)
		}
		endpoint.Enabled = boolPtr(true)
		nextFeature.Providers[providerID] = endpoint
	}
	if route.Model != "" {
		nextFeature.Model = &route.Model
	}
	if route.BaseURL != "" {
		nextFeature.BaseURL = &route.BaseURL
	}
	nextCfg.FeatureConfig = nextFeature
	client, err := api.NewClient(&nextCfg)
	if err != nil {
		m.log().Error("webui.chat_route_client_failed", err, "provider_id", route.ProviderID, "model", route.Model, "base_url", route.BaseURL)
		return fallback, route
	}
	if route.ProviderID == "" {
		route.ProviderID = firstNonEmptyString(providerLabelFromFeature(nextFeature), client.Provider().String())
	}
	if route.ProviderLabel == "" {
		route.ProviderLabel = firstNonEmptyString(providerLabelFromFeature(nextFeature), route.ProviderID)
	}
	if route.Model == "" {
		route.Model = client.Model()
	}
	if route.BaseURL == "" {
		route.BaseURL = client.BaseURL()
	}
	return client, route
}

// normalizeChatModelRoute implements the normalize chat model route operation.
func normalizeChatModelRoute(route webui.ChatModelRoute) webui.ChatModelRoute {
	return webui.ChatModelRoute{
		ProviderID:     strings.TrimSpace(route.ProviderID),
		ProviderLabel:  strings.TrimSpace(route.ProviderLabel),
		Model:          strings.TrimSpace(route.Model),
		BaseURL:        strings.TrimSpace(route.BaseURL),
		ModelProfileID: strings.TrimSpace(route.ModelProfileID),
	}
}

// chatModelRouteIsEmpty implements the chat model route is empty operation.
func chatModelRouteIsEmpty(route webui.ChatModelRoute) bool {
	return route.ProviderID == "" && route.ProviderLabel == "" && route.Model == "" && route.BaseURL == "" && route.ModelProfileID == ""
}

// defaultEndpointForProviderRoute implements the default endpoint for provider route operation.
func defaultEndpointForProviderRoute(providerID string, route webui.ChatModelRoute) config.ProviderEndpointConfig {
	switch normalizeProviderChoiceID(providerID) {
	case "codex":
		return config.ProviderEndpointConfig{Type: "codex", BaseURL: firstNonEmptyString(route.BaseURL, api.CodexBackendBaseURL()), OpenAIAPI: "responses", Auth: "oauth", OAuthProvider: "codex", ConversationDisplay: "codex", Enabled: boolPtr(true)}
	case "local":
		return config.ProviderEndpointConfig{Type: "openai-compatible", BaseURL: firstNonEmptyString(route.BaseURL, "http://localhost:1234/v1"), OpenAIAPI: "responses", Auth: "none", Local: true, ConversationDisplay: "lmstudio", Enabled: boolPtr(true)}
	case "vmlx":
		return config.ProviderEndpointConfig{Type: "vmlx", BaseURL: firstNonEmptyString(route.BaseURL, api.DefaultVMLXBaseURL), OpenAIAPI: "chat_completions", Auth: "none", Local: true, ConversationDisplay: "lmstudio", Enabled: boolPtr(true)}
	case "vllm":
		return config.ProviderEndpointConfig{
			Type:                "vllm",
			BaseURL:             firstNonEmptyString(route.BaseURL, "http://127.0.0.1:8000/v1"),
			OpenAIAPI:           "chat_completions",
			Auth:                "none",
			Local:               true,
			ToolCallParser:      "qwen3_xml",
			ChatTemplateKwargs:  map[string]interface{}{"enable_thinking": false},
			ConversationDisplay: "lmstudio",
			Enabled:             boolPtr(true),
		}
	case "openai":
		return config.ProviderEndpointConfig{Type: "openai", BaseURL: firstNonEmptyString(route.BaseURL, "https://api.openai.com/v1"), OpenAIAPI: "responses", Auth: "api_key", ConversationDisplay: "codex", Enabled: boolPtr(true)}
	default:
		return config.ProviderEndpointConfig{Type: providerID, BaseURL: route.BaseURL, Enabled: boolPtr(true)}
	}
}

// webChatManager.currentMode implements the current mode operation for the webChatManager receiver.
func (m *webChatManager) currentMode() config.PermissionMode {
	if m.Mode == nil {
		return config.PermissionDangerFullAccess
	}
	return *m.Mode
}

// webChatManager.mainMonitor implements the main monitor operation for the webChatManager receiver.
func (m *webChatManager) mainMonitor() *logger.Logger {
	if m.MainMonitor == nil {
		return nil
	}
	return m.MainMonitor()
}

// webChatManager.log implements the log operation for the webChatManager receiver.
func (m *webChatManager) log() *logger.Logger {
	if m.ProcessMonitor != nil {
		return m.ProcessMonitor
	}
	return logger.Default()
}

// webChatManager.rootPluginTools implements the root plugin tools operation for the
// webChatManager receiver.
func (m *webChatManager) rootPluginTools() []runtimepkg.PluginTool {
	if m.RootPluginTools == nil {
		return nil
	}
	return m.RootPluginTools()
}

// webChatManager.rootPluginToolProvider implements the root plugin tool provider operation for
// the webChatManager receiver.
func (m *webChatManager) rootPluginToolProvider() func() []runtimepkg.PluginTool {
	if m.RootPluginToolProvider != nil {
		return m.RootPluginToolProvider
	}
	return m.rootPluginTools
}

// normalizeWebChatID implements the normalize web chat id operation.
func normalizeWebChatID(chatID string) string {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return "default"
	}
	return chatID
}
