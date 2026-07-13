// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// main.go is the CLI dispatch hub. It parses args via cli.ParseArgs,
// then routes to sub-commands: REPL (interactive), prompt (single-shot), status, doctor,
// init, session resume, and export. The central type is ConversationRuntime from runtime.
package tastecodeapp

import (
	"context"
	"fmt"
	"os"

	acpxpkg "github.com/autobytaste-lab/tastecode-go/internal/acpx"
	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
)

// Main implements the main operation.
func Main(args []string) {
	loadDotenvForProcess()

	monitor, logErr := logger.InitFromEnv()
	if logErr != nil {
		fmt.Fprintf(os.Stderr, "logger warning: %v\n", logErr)
	} else {
		defer monitor.Close()
		monitor.Info("process.started", "arg_count", max(0, len(args)-1))
	}

	if len(args) < 2 {
		fmt.Println(cli.RenderHelp())
		os.Exit(1)
	}

	if mode, addr := classifyGatewayCommandForTest(args); mode == "gateway" {
		if err := runGatewayServer(context.Background(), addr); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	action, err := cli.ParseArgs(args[1:])
	if err != nil {
		logger.Default().Error("cli.parse_failed", err)
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	logger.Default().Info("cli.action", "action", fmt.Sprintf("%T", action))

	switch a := action.(type) {
	case *cli.Help:
		fmt.Println(cli.RenderHelp())

	case *cli.Version:
		printVersion(a.OutputFormat)

	case *cli.Status:
		printStatus(a.Model, a.PermissionMode, a.OutputFormat)

	case *cli.Sandbox:
		printSandboxStatus(a.OutputFormat)

	case *cli.Doctor:
		runDoctorWithReport(a.SessionID, a.AgentMode, a.FixMode, a.ReportMode, a.OutputFormat)

	case *cli.Auth:
		if err := runAuthCommand(a.Args, a.OutputFormat); err != nil {
			fmt.Fprintf(os.Stderr, "auth error: %v\n", err)
			os.Exit(1)
		}

	case *cli.Acp:
		printAcpStatus(a.OutputFormat)

	case *cli.Acpx:
		if err := runAcpxCommand(a.Args, a.OutputFormat); err != nil {
			fmt.Fprintf(os.Stderr, "acpx error: %v\n", err)
			os.Exit(acpxpkg.ExitCode(err))
		}

	case *cli.State:
		if errMsg := runWorkerState(a.OutputFormat); errMsg != "" {
			fmt.Fprintf(os.Stderr, "%s\n", errMsg)
			os.Exit(1)
		}

	case *cli.Init:
		handleInitCommand()

	case *cli.Repl:
		runRepl(a.Model, a.AllowedTools, a.PermissionMode, a.BaseCommit, a.ReasoningEffort, a.AllowBroadCwd, a.Theme)

	case *cli.Web:
		runWeb(a)

	case *cli.Monitor:
		if err := runMonitor(context.Background(), a); err != nil {
			fmt.Fprintf(os.Stderr, "monitor error: %v\n", err)
			os.Exit(1)
		}

	case *cli.Prompt:
		runPrompt(a)

	case *cli.ResumeSession:
		resumeSession(a.SessionPath, a.Commands, a.OutputFormat)

	case *cli.Export:
		exportSession(a.SessionReference, a.OutputPath, a.OutputFormat)

	case *cli.SessionPersistenceCommand:
		if err := runSessionPersistenceCommand(a.Args, a.OutputFormat); err != nil {
			fmt.Fprintf(os.Stderr, "session error: %v\n", err)
			os.Exit(1)
		}

	case *cli.HelpTopic:
		fmt.Println(cli.RenderHelpTopic(a.Topic))

	case *cli.Skills:
		if err := runSkillsCommand(a.Args, a.OutputFormat); err != nil {
			fmt.Fprintf(os.Stderr, "skills error: %v\n", err)
			os.Exit(1)
		}

	case *cli.PluginCommand:
		if err := runPluginCommand(a); err != nil {
			fmt.Fprintf(os.Stderr, "plugin error: %v\n", err)
			os.Exit(1)
		}

	case *cli.ChatAction:
		runChat()

	default:
		fmt.Fprintf(os.Stderr, "unknown action type: %T\n", action)
		os.Exit(1)
	}
}
