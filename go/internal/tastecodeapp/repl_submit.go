// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	commandspkg "github.com/autobytaste-lab/tastecode-go/internal/commands"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
)

type replSubmitOptions struct {
	CWD                        string
	Config                     *config.RuntimeConfig
	Mode                       *config.PermissionMode
	AllowedTools               []string
	Store                      *session.SessionStore
	Session                    **session.Session
	Handle                     *session.SessionHandle
	SessionRepository          persist.Repository
	SessionHandle              *persist.SessionHandle
	Runtime                    **runtimepkg.ConversationRuntime
	Client                     func() *api.Client
	CommandRegistry            *commandspkg.CommandRegistry
	ProcessMonitor             *logger.Logger
	Monitor                    **logger.Logger
	AskHandler                 runtimepkg.AskUserQuestionHandler
	PermissionPrompter         runtimepkg.PermissionPrompter
	MCPManager                 *mcppkg.McpServerManager
	PluginTools                []runtimepkg.PluginTool
	PluginToolProvider         func() []runtimepkg.PluginTool
	HookConfigs                []runtimepkg.HookConfig
	SupportsInteractivePrompts bool
	ReasoningEffort            string
	RefreshTelemetry           runtimeTelemetryOptionsProvider
	TeamMonitorBroker          *runtimepkg.TeamMonitorBroker
	RunAssistantTurn           func(context.Context, string, tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error)
}

// newReplSubmitHandler implements the new repl submit handler operation.
func newReplSubmitHandler(options replSubmitOptions) func(context.Context, string, tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
	return func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		input = strings.TrimSpace(input)
		client := options.Client()
		rt := *options.Runtime
		if input == "" {
			return tui.BubbleREPLSubmitResult{ContextWindow: tuiContextWindow(rt, client.Model())}, nil
		}
		emitEstimatedContextWindow := func(extraChars int) {
			emitEstimatedTUIContextWindow(emit, *options.Runtime, client.Model(), extraChars)
		}
		if alias, ok := normalizeGSDModeShortcut(input); ok {
			input = alias
		}
		if strings.HasPrefix(input, "/") {
			emitEstimatedContextWindow(len(input))
			if output, handled := handleReplSlashCommand(input, options.Store, options.Session, options.Handle, options.SessionRepository, options.SessionHandle, options.Runtime, client, options.CommandRegistry, *options.Mode, options.AllowedTools, options.ReasoningEffort, runtimeMaxIterations(&options.Config.FeatureConfig), runtimeAutoCompactionThreshold(&options.Config.FeatureConfig), runtimeParallelismConfig(&options.Config.FeatureConfig), options.Config.FeatureConfig.Performance.TurnEconomy, options.ProcessMonitor, options.Monitor, options.AskHandler, options.PermissionPrompter, options.MCPManager, options.PluginTools, options.PluginToolProvider, options.HookConfigs, func(nextSession *session.Session, nextMonitor *logger.Logger, workspace string) []runtimepkg.Option {
				if options.RefreshTelemetry == nil {
					return nil
				}
				return options.RefreshTelemetry(nextSession, nextMonitor, workspace)
			}, options.TeamMonitorBroker); handled {
				emitEstimatedContextWindow(len(input) + len(output))
				monitor := currentSubmitMonitor(options.Monitor)
				sess := currentSubmitSession(options.Session)
				if monitor != nil && sess != nil {
					monitor.Info("repl.command_handled", "session_id", sess.SessionID, "command", slashCommandName(input))
				}
				if rt := *options.Runtime; rt != nil {
					rt.RecordFeatureTelemetry("command", "handled", map[string]interface{}{"command": slashCommandName(input)})
				}
				isGSDCommand := isGSDSlashCommand(input)
				if isGSDCommand {
					liveGSDChars := 0
					updateGSDContext := func(extraChars int) {
						liveGSDChars = max(liveGSDChars, extraChars)
						emitEstimatedContextWindow(len(input) + len(output) + liveGSDChars)
					}
					if err := runGSDInteractiveDiscovery(ctx, output, options.CommandRegistry, client, emit, updateGSDContext); err != nil {
						return tui.BubbleREPLSubmitResult{ContextWindow: estimatedTUIContextWindow(*options.Runtime, client.Model(), len(input)+len(output)+liveGSDChars)}, err
					}
					if gsdOutputHasInteractivePrompt(output) {
						return tui.BubbleREPLSubmitResult{ContextWindow: estimatedTUIContextWindow(*options.Runtime, client.Model(), len(input)+len(output)+liveGSDChars)}, nil
					}
					if shouldRunGSDImproveLive(input, output) {
						return options.RunAssistantTurn(ctx, buildGSDImproveLivePrompt(input, output), emit)
					}
					if shouldRunGSDWebsiteCopyLive(input, output) {
						return options.RunAssistantTurn(ctx, buildGSDWebsiteCopyLivePrompt(input, output), emit)
					}
					if shouldRunGSDAutonomousLive(input, output) {
						return options.RunAssistantTurn(ctx, buildGSDAutonomousLivePrompt(input, output), emit)
					}
					if shouldRunGSDDebugLive(input, output) {
						return options.RunAssistantTurn(ctx, buildGSDDebugLivePrompt(input, output), emit)
					}
					if shouldRunGSDCodebaseMapLive(input, output) {
						return options.RunAssistantTurn(ctx, buildGSDCodebaseMapLivePrompt(input, output), emit)
					}
				}
				if isAutoByTastelashCommand(input) && shouldRunAutoByTasteLive(input, output) {
					return options.RunAssistantTurn(ctx, buildAutoByTasteLivePrompt(input, output), emit)
				}
				if shouldRunDoctorLive(input, output) {
					return options.RunAssistantTurn(ctx, buildDoctorLivePrompt(input, output), emit)
				}
				if shouldSuppressGSDStaticTUIOutput(input, output, options.SupportsInteractivePrompts) {
					return tui.BubbleREPLSubmitResult{
						ContextWindow: estimatedTUIContextWindow(*options.Runtime, client.Model(), len(input)+len(output)),
						Provider:      replTUIProviderInfo(options.Config, client),
					}, nil
				}
				return tui.BubbleREPLSubmitResult{
					Output:        output,
					ContextWindow: estimatedTUIContextWindow(*options.Runtime, client.Model(), len(input)+len(output)),
					Provider:      replTUIProviderInfo(options.Config, client),
				}, nil
			}
		}
		if handled, message, err := handleDirectFileRequest(ctx, options.CWD, *options.Mode, input); handled {
			monitor := currentSubmitMonitor(options.Monitor)
			sess := currentSubmitSession(options.Session)
			if err != nil {
				if monitor != nil && sess != nil {
					monitor.Error("repl.direct_file_request_failed", err, "session_id", sess.SessionID)
				}
			} else if monitor != nil && sess != nil {
				monitor.Info("repl.direct_file_request_completed", "session_id", sess.SessionID)
			}
			return tui.BubbleREPLSubmitResult{
				Output:        message,
				ContextWindow: tuiContextWindow(*options.Runtime, client.Model()),
			}, err
		}
		return options.RunAssistantTurn(ctx, input, emit)
	}
}

// normalizeGSDModeShortcut implements the normalize gsd mode shortcut operation.
func normalizeGSDModeShortcut(input string) (string, bool) {
	fields := strings.Fields(strings.TrimSpace(input))
	if len(fields) != 2 {
		return "", false
	}
	first := strings.ToLower(fields[0])
	second := strings.ToLower(fields[1])
	if first == "mode" && second == "gsd" {
		return "/gsd start", true
	}
	if first == "gsd" && second == "mode" {
		return "/gsd start", true
	}
	return "", false
}

// currentSubmitSession implements the current submit session operation.
func currentSubmitSession(sessionRef **session.Session) *session.Session {
	if sessionRef == nil {
		return nil
	}
	return *sessionRef
}

// currentSubmitMonitor implements the current submit monitor operation.
func currentSubmitMonitor(monitorRef **logger.Logger) *logger.Logger {
	if monitorRef == nil {
		return nil
	}
	return *monitorRef
}
