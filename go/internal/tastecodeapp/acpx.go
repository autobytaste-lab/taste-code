// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	acpxpkg "github.com/autobytaste-lab/tastecode-go/internal/acpx"
	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
)

// runAcpxCommand implements the run acpx command operation.
func runAcpxCommand(args []string, format cli.OutputFormat) error {
	if len(args) == 0 || isAcpxHelpArg(args[0]) {
		if format == cli.OutputJSON {
			payload := map[string]interface{}{
				"kind":      "acpx",
				"status":    "available",
				"reference": "https://github.com/openclaw/acpx",
				"usage":     "tastecode acpx [doctor|install-skill|repl|run] [acpx args...]",
			}
			data, err := json.Marshal(payload)
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		}
		fmt.Println(acpxpkg.Help())
		return nil
	}
	switch args[0] {
	case "doctor":
		report := acpxpkg.BuildDoctorReport(context.Background(), acpxpkg.DoctorOptions{})
		if format == cli.OutputJSON {
			rendered, err := acpxpkg.RenderJSON(report)
			if err != nil {
				return err
			}
			fmt.Println(rendered)
			return nil
		}
		fmt.Println(acpxpkg.RenderText(report))
		return nil
	case "install-skill":
		args = acpxpkg.InstallSkillArgs()
	case "repl":
		return runAcpxRepl(args[1:], format)
	case "run":
		args = args[1:]
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	return acpxpkg.Run(context.Background(), acpxpkg.RunOptions{
		Args:   args,
		Cwd:    cwd,
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	})
}

// isAcpxHelpArg implements the is acpx help arg operation.
func isAcpxHelpArg(arg string) bool {
	switch arg {
	case "help", "--help", "-h":
		return true
	default:
		return false
	}
}

// runAcpxRepl implements the run acpx repl operation.
func runAcpxRepl(args []string, format cli.OutputFormat) error {
	if len(args) > 0 && isAcpxHelpArg(args[0]) {
		plan, _ := acpxpkg.BuildReplPlan(nil)
		if format == cli.OutputJSON {
			payload := map[string]interface{}{
				"kind":     "acpx_repl",
				"usage":    "tastecode acpx repl [agent] [-s name] [acpx global flags...]",
				"commands": []string{"/help", "/status", "/sessions", "/cancel", "/exit"},
			}
			data, err := json.Marshal(payload)
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		}
		fmt.Println(acpxpkg.ReplHelp(plan))
		return nil
	}
	if format == cli.OutputJSON {
		return fmt.Errorf("tastecode acpx repl requires text output")
	}
	if !isInteractiveTerminal(os.Stdin) || !canOpenControllingTTY() {
		return fmt.Errorf("tastecode acpx repl requires an interactive terminal")
	}
	plan, err := acpxpkg.BuildReplPlan(args)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	ensureCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	_, err = acpxpkg.RunCapture(ensureCtx, acpxpkg.CaptureOptions{
		Args: plan.EnsureArgs(),
		Cwd:  cwd,
	})
	cancel()
	if err != nil {
		return fmt.Errorf("ensure acpx session: %w", err)
	}
	submit := func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		input = strings.TrimSpace(input)
		if input == "" {
			return tui.BubbleREPLSubmitResult{Provider: acpxTUIProviderInfo(plan)}, nil
		}
		if input == "/help" {
			return tui.BubbleREPLSubmitResult{Output: acpxpkg.ReplHelp(plan), Provider: acpxTUIProviderInfo(plan)}, nil
		}
		commandArgs, handled := acpxReplSlashArgs(plan, input)
		if !handled {
			commandArgs = plan.PromptArgs(input)
		}
		streamed := false
		result, err := acpxpkg.RunCapture(ctx, acpxpkg.CaptureOptions{
			Args: commandArgs,
			Cwd:  cwd,
			Stream: func(chunk string) {
				if chunk == "" {
					return
				}
				streamed = true
				emit(tui.BubbleREPLStreamEvent{Text: chunk})
			},
		})
		output := strings.TrimRight(result.Stdout, "\n")
		if err != nil {
			if strings.TrimSpace(result.Stderr) != "" {
				return tui.BubbleREPLSubmitResult{Output: strings.TrimRight(result.Stderr, "\n"), Provider: acpxTUIProviderInfo(plan)}, err
			}
			return tui.BubbleREPLSubmitResult{Output: output, Provider: acpxTUIProviderInfo(plan)}, err
		}
		if streamed {
			output = ""
		}
		return tui.BubbleREPLSubmitResult{
			Output:   output,
			Provider: acpxTUIProviderInfo(plan),
		}, nil
	}
	return tui.RunBubbleREPL(context.Background(), tui.BubbleREPLConfig{
		Model:          plan.AgentLabel,
		Provider:       "acpx/acp",
		ProviderHealth: "connected",
		SessionID:      plan.DisplaySessionID(),
		PermissionMode: "acpx-managed",
		CWD:            cwd,
	}, submit)
}

// acpxReplSlashArgs implements the acpx repl slash args operation.
func acpxReplSlashArgs(plan acpxpkg.ReplPlan, input string) ([]string, bool) {
	switch strings.TrimSpace(input) {
	case "/status":
		return plan.StatusArgs(), true
	case "/cancel":
		return plan.CancelArgs(), true
	case "/sessions":
		return plan.SessionsArgs(), true
	default:
		return nil, false
	}
}

// acpxTUIProviderInfo implements the acpx tui provider info operation.
func acpxTUIProviderInfo(plan acpxpkg.ReplPlan) *tui.BubbleREPLProviderInfo {
	return &tui.BubbleREPLProviderInfo{
		Model:          plan.AgentLabel,
		Provider:       "acpx/acp",
		ProviderHealth: "connected",
	}
}
