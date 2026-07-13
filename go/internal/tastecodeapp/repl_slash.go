// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"fmt"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	commandspkg "github.com/autobytaste-lab/tastecode-go/internal/commands"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
)

// handleReplSlashCommand implements the handle repl slash command operation.
func handleReplSlashCommand(
	input string,
	store *session.SessionStore,
	sess **session.Session,
	handle *session.SessionHandle,
	repo persist.Repository,
	repoHandle *persist.SessionHandle,
	rt **runtimepkg.ConversationRuntime,
	client *api.Client,
	registry *commandspkg.CommandRegistry,
	mode config.PermissionMode,
	allowedTools []string,
	reasoningEffort string,
	maxIterations int,
	autoCompactionThreshold uint32,
	parallelism runtimepkg.ParallelismConfig,
	turnEconomy config.TurnEconomyConfig,
	processMonitor *logger.Logger,
	monitor **logger.Logger,
	askHandler runtimepkg.AskUserQuestionHandler,
	permissionPrompter runtimepkg.PermissionPrompter,
	mcpManager *mcppkg.McpServerManager,
	pluginTools []runtimepkg.PluginTool,
	pluginToolProvider func() []runtimepkg.PluginTool,
	hookConfigs []runtimepkg.HookConfig,
	telemetryOptions runtimeTelemetryOptionsProvider,
	teamMonitorPublisher runtimepkg.TeamMonitorPublisher,
) (string, bool) {
	parts := strings.Fields(input)
	command := strings.ToLower(strings.TrimPrefix(parts[0], "/"))
	args := strings.TrimSpace(strings.TrimPrefix(input, parts[0]))

	switch command {
	case "session":
		subcommand := ""
		if len(parts) > 1 {
			subcommand = strings.ToLower(parts[1])
		}
		switch subcommand {
		case "new", "n":
			if err := saveSessionWithRepository(repo, *repoHandle, *sess); err != nil {
				return fmt.Sprintf("error saving session: %v", err), true
			}
			cwd := ""
			if *sess != nil {
				cwd = (*sess).WorkspaceRoot()
			}
			if cwd == "" && store != nil {
				cwd = store.WorkspaceRoot()
			}
			title := strings.TrimSpace(strings.TrimPrefix(args, parts[1]))
			created, err := repo.Create(context.Background(), persist.CreateSessionRequest{
				WorkspaceRoot: cwd,
				Title:         title,
				Model:         client.Model(),
			})
			if err != nil {
				return fmt.Sprintf("error creating session: %v", err), true
			}
			next := created.Session
			next.Model = client.Model()
			nextRepoHandle := created.Handle
			nextHandle := legacySessionHandleFromPersist(nextRepoHandle)
			nextMonitor := logger.Default()
			if processMonitor != nil {
				if sessionMonitor, logErr := processMonitor.ForSession(next.SessionID); logErr != nil {
					processMonitor.Error("repl.session_logger_failed", logErr, "session_id", next.SessionID)
				} else {
					nextMonitor = sessionMonitor
					if monitor != nil && *monitor != nil && *monitor != processMonitor {
						_ = (*monitor).Close()
					}
					if monitor != nil {
						*monitor = sessionMonitor
					}
				}
			}
			*sess = next
			*handle = nextHandle
			*repoHandle = nextRepoHandle
			nextRuntimeOptions := replRuntimeOptions(cwd, agentDefaultRouteFromClient(client), mode, allowedTools, nextMonitor, reasoningEffort, maxIterations, autoCompactionThreshold, parallelism, turnEconomy, (*config.RuntimeFeatureConfig)(nil), askHandler, permissionPrompter, mcpManager, pluginTools, pluginToolProvider, hookConfigs)
			nextRuntimeOptions = append(nextRuntimeOptions, runtimepkg.WithTeamMonitorPublisher(teamMonitorPublisher))
			nextRuntimeOptions = append(nextRuntimeOptions, toolErrorDiagnosticsRuntimeOption(cwd, next, nextMonitor))
			nextRuntimeOptions = append(nextRuntimeOptions, telemetryOptionsForSession(telemetryOptions, next, nextMonitor, cwd)...)
			nextRuntimeOptions = appendSessionRepositoryOption(nextRuntimeOptions, repo, nextRepoHandle)
			*rt = runtimepkg.New(next, client, nextRuntimeOptions...)
			if *rt != nil {
				(*rt).RecordFeatureTelemetry("session", "started", map[string]interface{}{"title_set": title != ""})
			}
			nextMonitor.Info("repl.session_started",
				"session_id", next.SessionID,
				"model", client.Model(),
				"provider", client.Provider().String(),
				"cwd", cwd,
				"session_backend", nextRepoHandle.Backend,
				"session_uri", sessionURIForDisplay(nextRepoHandle, nextHandle.Path),
				"autosave_path", nextHandle.Path,
				"log_path", nextMonitor.Path(),
			)
			return fmt.Sprintf("Started new session: %s\nSession: %s", next.SessionID, sessionURIForDisplay(nextRepoHandle, nextHandle.Path)), true
		case "list", "l":
			persisted, err := repo.List(context.Background(), persist.ListSessionsQuery{
				WorkspaceRoot:   (*sess).WorkspaceRoot(),
				ActiveSessionID: (*sess).SessionID,
			})
			if err != nil {
				return fmt.Sprintf("session list error: %v", err), true
			}
			summaries := managedSummariesFromPersist(persisted)
			if len(summaries) == 0 {
				return "No sessions found.", true
			}
			var out strings.Builder
			out.WriteString("Sessions:\n")
			for _, summary := range summaries {
				fmt.Fprintf(&out, "  %s (%d messages)\n", summary.ID, summary.MessageCount)
			}
			return strings.TrimRight(out.String(), "\n"), true
		case "load", "resume":
			if len(parts) < 3 {
				return "Usage: /session load <session-id|recent|path>", true
			}
			output, err := registry.Execute("/resume " + strings.Join(parts[2:], " "))
			if err != nil {
				return err.Error(), true
			}
			return strings.TrimRight(output, "\n"), true
		case "fork":
			output, err := registry.Execute(input)
			if err != nil {
				return err.Error(), true
			}
			return strings.TrimRight(output, "\n"), true
		case "", "show":
			return fmt.Sprintf("Session: %s\nBackend: %s\nURI: %s\nMessages: %d", (*sess).SessionID, repoHandle.Backend, sessionURIForDisplay(*repoHandle, handle.Path), len((*sess).Messages)), true
		}
	case "compact":
		output, err := registry.Execute("/compact")
		if err != nil {
			return err.Error(), true
		}
		return strings.TrimRight(output, "\n"), true
	case "help", "h", "?":
		output, err := registry.Execute("/help" + optionalCommandArgs(args))
		if err != nil {
			return err.Error(), true
		}
		return strings.TrimRight(output, "\n"), true
	default:
		output, err := registry.Execute(input)
		if err != nil {
			return err.Error(), true
		}
		return strings.TrimRight(output, "\n"), true
	}

	return "", false
}

// optionalCommandArgs implements the optional command args operation.
func optionalCommandArgs(args string) string {
	if strings.TrimSpace(args) == "" {
		return ""
	}
	return " " + strings.TrimSpace(args)
}
