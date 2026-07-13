// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// REPL, dependency recovery, and platform shell adapters used by toolExecutor.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// handleREPL dispatches a REPL tool call.
func (t *toolExecutor) handleREPL(ctx context.Context, input string) (string, error) {
	var params struct {
		Language  string `json:"language"`
		Code      string `json:"code"`
		TimeoutMs *int64 `json:"timeout_ms,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid REPL input: %w", err)
	}

	replInput := ReplInput{
		Code:     params.Code,
		Language: params.Language,
		// Chat tool execution intentionally ignores model-supplied REPL timeouts;
		// direct ExecuteREPL callers can still pass TimeoutMs explicitly.
	}
	out, err := ExecuteREPL(ctx, replInput)
	if err != nil {
		return "", err
	}

	if isPythonREPLLanguage(params.Language) && out.ExitCode != 0 {
		if recovered, ok, recoverErr := t.tryRecoverPythonREPLDependency(ctx, replInput, out); ok || recoverErr != nil {
			if recoverErr != nil {
				return recovered, recoverErr
			}
			return recovered, nil
		}
	}

	return out.ToJSON()
}

// isPythonREPLLanguage implements the is python repl language operation.
func isPythonREPLLanguage(language string) bool {
	switch strings.TrimSpace(strings.ToLower(language)) {
	case "python", "py":
		return true
	default:
		return false
	}
}

// toolExecutor.tryRecoverPythonREPLDependency implements the try recover python repl
// dependency operation for the toolExecutor receiver.
func (t *toolExecutor) tryRecoverPythonREPLDependency(ctx context.Context, input ReplInput, original *ReplOutput) (string, bool, error) {
	if original == nil {
		return "", false, nil
	}
	issue := detectPythonDependencyIssue(original.Stderr)
	if issue == nil {
		return "", false, nil
	}
	plan, err := buildPythonSandboxPlan(t.baseDir, "runtime-tools", issue.SuggestedPip)
	if err != nil {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency recovery unavailable",
			"dependency_issue":    issue,
			"recovered_attempted": false,
			"reason":              err.Error(),
			"original":            original,
		})
		return payload, true, fmt.Errorf("python dependency recovery unavailable: %w", err)
	}
	if t.askUserQuestion == nil {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency missing: " + issue.ModuleName,
			"dependency_issue":    issue,
			"sandbox_plan":        plan,
			"recovered_attempted": false,
			"recovery":            "Install into sandbox requires user approval, but no approval handler is available.",
			"original":            original,
		})
		return payload, true, fmt.Errorf("python dependency missing: %s", issue.ModuleName)
	}
	approval, err := t.askUserQuestion(ctx, pythonDependencyApprovalPrompt(issue, plan))
	if err != nil {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency recovery approval failed",
			"dependency_issue":    issue,
			"sandbox_plan":        plan,
			"recovered_attempted": false,
			"reason":              err.Error(),
			"original":            original,
		})
		return payload, true, fmt.Errorf("python dependency recovery approval failed: %w", err)
	}
	if !isAffirmativeApproval(approval) {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency missing: " + issue.ModuleName,
			"dependency_issue":    issue,
			"sandbox_plan":        plan,
			"recovered_attempted": false,
			"recovery":            "Install into sandbox was not approved.",
			"original":            original,
		})
		return payload, true, fmt.Errorf("python dependency install was not approved")
	}

	installOutput, err := ensurePythonSandboxPackages(ctx, plan)
	if err != nil {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency install failed",
			"dependency_issue":    issue,
			"sandbox_plan":        plan,
			"recovered_attempted": true,
			"install_output":      installOutput,
			"reason":              err.Error(),
			"original":            original,
		})
		return payload, true, fmt.Errorf("python dependency install failed: %w", err)
	}

	retry, err := executeREPLWithRuntime(ctx, input, &replRuntime{program: plan.PythonPath, args: []string{"-c"}})
	if err != nil {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency retry failed",
			"dependency_issue":    issue,
			"sandbox_plan":        plan,
			"recovered_attempted": true,
			"installed_packages":  plan.Packages,
			"install_output":      installOutput,
			"reason":              err.Error(),
			"original":            original,
		})
		return payload, true, fmt.Errorf("python dependency retry failed: %w", err)
	}
	if retry.ExitCode != 0 {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency retry exited non-zero",
			"dependency_issue":    issue,
			"sandbox_plan":        plan,
			"recovered_attempted": true,
			"installed_packages":  plan.Packages,
			"install_output":      installOutput,
			"original":            original,
			"retry":               retry,
		})
		return payload, true, fmt.Errorf("python dependency retry exited with code %d", retry.ExitCode)
	}
	payload, _ := toJSON(map[string]interface{}{
		"ok":                 true,
		"recovered":          true,
		"dependency_issue":   issue,
		"installed_packages": plan.Packages,
		"python_env":         plan.EnvDir,
		"result":             retry,
	})
	return payload, true, nil
}

// handlePowerShell dispatches a PowerShell tool call.
func (t *toolExecutor) handlePowerShell(ctx context.Context, input string) (string, error) {
	var params struct {
		Command         string `json:"command"`
		Timeout         uint64 `json:"timeout,omitempty"`
		Description     string `json:"description,omitempty"`
		RunInBackground bool   `json:"run_in_background,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid PowerShell input: %w", err)
	}

	if strings.TrimSpace(params.Command) == "" {
		return "", fmt.Errorf("command must not be empty")
	}

	// Check if pwsh is available.
	program := detectFirstCommand([]string{"pwsh", "powershell"})
	if program == "" {
		return "", fmt.Errorf("PowerShell runtime not found (pwsh or powershell)")
	}

	if params.RunInBackground {
		cmd := exec.CommandContext(ctx, program, "-NoProfile", "-NonInteractive", "-Command", params.Command)
		if err := cmd.Start(); err != nil {
			return "", fmt.Errorf("start PowerShell process: %w", err)
		}
		backgroundedByUser := true
		assistantAutoBackgrounded := false
		noOutputExpected := true
		return toJSON(tools.BashCommandOutput{
			BackgroundTaskID:          stringPtr(fmt.Sprintf("%d", cmd.Process.Pid)),
			BackgroundedByUser:        &backgroundedByUser,
			AssistantAutoBackgrounded: &assistantAutoBackgrounded,
			NoOutputExpected:          &noOutputExpected,
		})
	}

	args := []string{"-NoProfile", "-NonInteractive", "-Command", params.Command}

	cmd := exec.CommandContext(ctx, program, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("create stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", fmt.Errorf("create stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start PowerShell process: %w", err)
	}

	stdoutBytes, _ := io.ReadAll(stdout)
	stderrBytes, _ := io.ReadAll(stderr)
	err = cmd.Wait()

	exitCode := 1
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
	} else {
		exitCode = 0
	}

	var returnCodeInterpretation *string
	if exitCode != 0 {
		value := fmt.Sprintf("exit_code:%d", exitCode)
		returnCodeInterpretation = &value
	}
	noOutputExpected := len(stdoutBytes) == 0 && len(stderrBytes) == 0
	output := tools.BashCommandOutput{
		Stdout:                   string(stdoutBytes),
		Stderr:                   string(stderrBytes),
		Interrupted:              false,
		ReturnCodeInterpretation: returnCodeInterpretation,
		NoOutputExpected:         &noOutputExpected,
	}
	result, jsonErr := toJSON(output)
	if jsonErr != nil {
		return "", jsonErr
	}
	if err := shellOutputFailure(output, "PowerShell command"); err != nil {
		return result, err
	}
	return result, nil
}

// handleCmd dispatches a Windows cmd.exe tool call.
func (t *toolExecutor) handleCmd(ctx context.Context, input string) (string, error) {
	var params struct {
		Command         string `json:"command"`
		Timeout         uint64 `json:"timeout,omitempty"`
		Description     string `json:"description,omitempty"`
		RunInBackground bool   `json:"run_in_background,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid cmd input: %w", err)
	}

	if strings.TrimSpace(params.Command) == "" {
		return "", fmt.Errorf("command must not be empty")
	}

	program := detectFirstCommand([]string{"cmd.exe", "cmd"})
	if program == "" {
		return "", fmt.Errorf("cmd runtime not found (cmd.exe)")
	}

	if params.RunInBackground {
		cmd := exec.CommandContext(ctx, program, "/D", "/S", "/C", params.Command)
		if err := cmd.Start(); err != nil {
			return "", fmt.Errorf("start cmd process: %w", err)
		}
		backgroundedByUser := true
		assistantAutoBackgrounded := false
		noOutputExpected := true
		return toJSON(tools.BashCommandOutput{
			BackgroundTaskID:          stringPtr(fmt.Sprintf("%d", cmd.Process.Pid)),
			BackgroundedByUser:        &backgroundedByUser,
			AssistantAutoBackgrounded: &assistantAutoBackgrounded,
			NoOutputExpected:          &noOutputExpected,
		})
	}

	cmd := exec.CommandContext(ctx, program, "/D", "/S", "/C", params.Command)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("create stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", fmt.Errorf("create stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start cmd process: %w", err)
	}

	stdoutBytes, _ := io.ReadAll(stdout)
	stderrBytes, _ := io.ReadAll(stderr)
	err = cmd.Wait()

	exitCode := 1
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
	} else {
		exitCode = 0
	}

	var returnCodeInterpretation *string
	if exitCode != 0 {
		value := fmt.Sprintf("exit_code:%d", exitCode)
		returnCodeInterpretation = &value
	}
	noOutputExpected := len(stdoutBytes) == 0 && len(stderrBytes) == 0
	output := tools.BashCommandOutput{
		Stdout:                   string(stdoutBytes),
		Stderr:                   string(stderrBytes),
		Interrupted:              false,
		ReturnCodeInterpretation: returnCodeInterpretation,
		NoOutputExpected:         &noOutputExpected,
	}
	result, jsonErr := toJSON(output)
	if jsonErr != nil {
		return "", jsonErr
	}
	if err := shellOutputFailure(output, "cmd command"); err != nil {
		return result, err
	}
	return result, nil
}

// shellOutputFailure implements the shell output failure operation.
func shellOutputFailure(output tools.BashCommandOutput, label string) error {
	if output.Interrupted {
		return fmt.Errorf("%s interrupted", label)
	}
	if output.ReturnCodeInterpretation == nil || strings.TrimSpace(*output.ReturnCodeInterpretation) == "" {
		return nil
	}
	return fmt.Errorf("%s failed with %s", label, strings.TrimSpace(*output.ReturnCodeInterpretation))
}

// detectREPLCommand returns the first runtime command found in PATH from the given list, or empty string if none found.
// Used by REPL and PowerShell handlers; delegates to repl.go's detectFirstCommand for consistency.
func detectREPLCommand(commands []string) string {
	return detectFirstCommand(commands)
}
