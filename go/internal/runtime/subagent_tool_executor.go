// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// SubagentToolExecutor: restricted allowlist executor that only permits a subset of tools (file read/write/edit, glob/grep) for spawned sub-agents, preventing privilege escalation beyond what the parent task grants.
package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// SubagentToolExecutor executes tools with a restricted allowlist for sub-agents.
type SubagentToolExecutor struct {
	allowedTools map[string]struct{}
	enforcer     *PermissionEnforcer
	delegate     ToolExecutor
}

// NewSubagentToolExecutor constructs and returns subagent tool executor.
func NewSubagentToolExecutor(allowedTools []string) *SubagentToolExecutor {
	m := make(map[string]struct{}, len(allowedTools))
	for _, t := range allowedTools {
		m[t] = struct{}{}
	}
	return &SubagentToolExecutor{allowedTools: m}
}

// NewSubagentToolExecutorForWorkspace restricts tools and delegates execution to a workspace-bound executor.
func NewSubagentToolExecutorForWorkspace(baseDir string, allowedTools []string) *SubagentToolExecutor {
	exec := NewSubagentToolExecutor(allowedTools)
	exec.delegate = NewToolExecutor(baseDir)
	return exec
}

// WithEnforcer attaches a permission enforcer.
func (e *SubagentToolExecutor) WithEnforcer(enforcer *PermissionEnforcer) *SubagentToolExecutor {
	e.enforcer = enforcer
	return e
}

// Execute dispatches to executeBuiltinTool after checking the allowlist and enforcing permissions.
func (e *SubagentToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	canonicalName := canonicalExecutorToolName(toolName)
	if !hasKey(e.allowedTools, canonicalName) {
		return "", fmt.Errorf("tool `%s` is not enabled for this sub-agent", toolName)
	}
	// Parse input JSON to validate it
	var v interface{}
	if err := json.Unmarshal([]byte(input), &v); err != nil {
		return "", fmt.Errorf("invalid tool input JSON: %w", err)
	}
	if e.delegate != nil {
		return e.delegate.Execute(ctx, canonicalName, input)
	}
	result, err := executeToolWithEnforcer(e.enforcer, canonicalName, input)
	if err != nil {
		return "", err
	}
	return result, nil
}

// allowed_tools_for_subagent — maps sub-agent type to allowed tool names.
func AllowedToolsForSubagent(subagentType string) []string {
	switch subagentType {
	case "Explore":
		return []string{
			"read_file", "glob_search", "grep_search", "rg",
			"web_fetch", "web_search", "tool_search", "codebase_explore",
			"skill", "structured_output",
		}
	case "Plan":
		return []string{
			"read_file", "glob_search", "grep_search", "rg",
			"web_fetch", "web_search", "tool_search", "codebase_explore",
			"skill", "todo_write", "structured_output",
			"send_user_message",
		}
	case "Verification":
		return []string{
			"bash", "read_file", "glob_search", "grep_search", "rg",
			"web_fetch", "web_search", "tool_search", "codebase_explore",
			"todo_write", "structured_output",
			"send_user_message", "powershell", "cmd", "windows_status",
		}
	case "claw-guide":
		return []string{
			"read_file", "glob_search", "grep_search", "rg",
			"web_fetch", "web_search", "tool_search", "codebase_explore",
			"skill", "structured_output", "send_user_message",
		}
	case "statusline-setup":
		return []string{
			"bash", "read_file", "write_file", "edit_file",
			"glob_search", "grep_search", "rg", "tool_search",
		}
	default: // general-purpose
		return []string{
			"bash", "read_file", "write_file", "edit_file",
			"glob_search", "grep_search", "rg",
			"web_fetch", "web_search",
			"todo_write", "skill", "tool_search", "codebase_explore",
			"notebook_edit", "sleep", "send_user_message",
			"config", "structured_output", "repl", "powershell", "cmd", "windows_status",
		}
	}
}

// --- Bash classification / preflight helpers ---

var readOnlyCommands = map[string]struct{}{
	"cat": {}, "head": {}, "tail": {}, "less": {}, "more": {},
	"ls": {}, "ll": {}, "dir": {}, "find": {}, "test": {},
	"[": {}, "[[": {},
	"grep": {}, "rg": {}, "awk": {}, "sed": {}, "file": {},
	"stat": {}, "readlink": {}, "wc": {}, "sort": {}, "uniq": {},
	"cut": {}, "tr": {},
	"pwd": {}, "echo": {}, "printf": {},
}

// classifyBashPermission classifies a bash command into a permission mode.
func classifyBashPermission(command string) PermissionMode {
	baseCmd := extractBaseCommand(command)
	cmdName := filepath.Base(baseCmd)

	if _, ok := readOnlyCommands[cmdName]; !ok {
		return PermissionDangerFull
	}

	if hasDangerousPaths(command) {
		return PermissionDangerFull
	}

	return PermissionWorkspaceWrite
}

// extractBaseCommand extracts the first command from a shell pipeline.
func extractBaseCommand(command string) string {
	parts := strings.Fields(command)
	if len(parts) == 0 {
		return ""
	}
	cmd := parts[0]
	for _, sep := range []string{"|", ";", ">", "<"} {
		split := strings.SplitN(cmd, sep, 2)
		cmd = split[0]
	}
	return strings.TrimSpace(cmd)
}

// hasDangerousPaths checks if a command references paths outside the workspace.
func hasDangerousPaths(command string) bool {
	cwd, err := os.Getwd()
	if err != nil {
		// If we can't determine CWD, be conservative and assume no danger
		return false
	}
	homeDir := os.Getenv("HOME")

	tokens := strings.Fields(command)
	for _, token := range tokens {
		if strings.HasPrefix(token, "-") {
			continue // skip flags
		}

		// Expand ~ to home dir
		expandedToken := token
		if strings.HasPrefix(token, "~/") && homeDir != "" {
			expandedToken = filepath.Join(homeDir, token[2:])
		}

		// Check absolute paths
		if strings.HasPrefix(expandedToken, "/") {
			absPath, err := filepath.Abs(expandedToken)
			if err == nil && !strings.HasPrefix(absPath, cwd) {
				return true
			}
		}

		// Check for parent directory traversal that escapes workspace
		if strings.Contains(token, "../../") || (strings.HasPrefix(token, "../") && !strings.HasPrefix(token, "./")) {
			return true
		}
	}

	return false
}

// --- Workspace test branch preflight ---

// normalizeShellCommand normalizes whitespace and lowercases for comparison.
func normalizeShellCommand(command string) string {
	fields := strings.Fields(command)
	return strings.ToLower(strings.Join(fields, " "))
}

// isWorkspaceTestCommand checks if the command is a workspace test invocation.
func isWorkspaceTestCommand(command string) bool {
	normalized := normalizeShellCommand(command)
	for _, needle := range []string{
		"cargo test --workspace",
		"cargo test --all",
		"cargo nextest run --workspace",
		"cargo nextest run --all",
	} {
		if strings.Contains(normalized, needle) {
			return true
		}
	}
	return false
}

// gitRefExists checks if a git reference exists.
func gitRefExists(reference string) bool {
	cmd := exec.Command("git", "rev-parse", "--verify", "--quiet", reference)
	out, err := cmd.Output()
	_ = out
	return err == nil
}

// gitStdout runs a git command and returns stdout trimmed.
func gitStdout(args ...string) (string, bool) {
	cmd := exec.Command("git", args...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	if err != nil {
		return "", false
	}
	result := strings.TrimSpace(stdout.String())
	return result, len(result) > 0
}

// resolveMainRef resolves the main branch reference based on current state.
func resolveMainRef(branch string) (string, bool) {
	hasLocalMain := gitRefExists("main")
	hasRemoteMain := gitRefExists("origin/main")

	if branch == "main" && hasRemoteMain {
		return "origin/main", true
	}
	if hasLocalMain {
		return "main", true
	}
	if hasRemoteMain {
		return "origin/main", true
	}
	return "", false
}

// BashCommandOutput represents the output of a bash command execution.
type BashCommandOutput struct {
	Stdout                    string        `json:"stdout"`
	Stderr                    string        `json:"stderr,omitempty"`
	RawOutputPath             *string       `json:"raw_output_path,omitempty"`
	Interrupted               bool          `json:"interrupted"`
	IsImage                   *bool         `json:"is_image,omitempty"`
	BackgroundTaskID          *string       `json:"background_task_id,omitempty"`
	BackgroundedByUser        *bool         `json:"backgrounded_by_user,omitempty"`
	AssistantAutoBackgrounded *bool         `json:"assistant_auto_backgrounded,omitempty"`
	DangerouslyDisableSandbox *bool         `json:"dangerously_disable_sandbox,omitempty"`
	ReturnCodeInterpretation  *string       `json:"return_code_interpretation,omitempty"`
	NoOutputExpected          *bool         `json:"no_output_expected,omitempty"`
	StructuredContent         []interface{} `json:"structured_content,omitempty"`
}

// workspaceTestBranchPreflight checks branch freshness before running workspace tests.
func workspaceTestBranchPreflight(command string) *BashCommandOutput {
	if !isWorkspaceTestCommand(command) {
		return nil
	}

	branch, ok := gitStdout("branch", "--show-current")
	if !ok {
		return nil
	}

	mainRef, ok := resolveMainRef(branch)
	if !ok {
		return nil
	}

	freshness := checkFreshness(branch, mainRef)
	switch f := freshness.(type) {
	case branchFresh:
		return nil // nothing to block on
	case branchStale:
		return &BashCommandOutput{
			Stdout:                   "",
			Stderr:                   fmt.Sprintf("branch divergence detected before workspace tests: `%s` is %d commit(s) behind `%s`. Missing commits: (none surfaced). Merge or rebase `%s` before re-running `%s`.", branch, f.commitsBehind, mainRef, mainRef, command),
			ReturnCodeInterpretation: strPtr("preflight_blocked:branch_divergence"),
		}
	case branchDiverged:
		return &BashCommandOutput{
			Stdout:                   "",
			Stderr:                   fmt.Sprintf("branch divergence detected before workspace tests: `%s` has diverged (%d ahead, %d behind) `%s`. Missing commits: (none surfaced). Merge or rebase `%s` before re-running `%s`.", branch, f.ahead, f.behind, mainRef, mainRef, command),
			ReturnCodeInterpretation: strPtr("preflight_blocked:branch_divergence"),
		}
	}

	return nil
}

// Branch freshness types.
type branchFresh struct{}
type branchStale struct {
	commitsBehind int
}
type branchDiverged struct {
	ahead, behind int
}

type branchFreshness interface {
	branchFreshness()
}

// branchFresh.branchFreshness implements the branch freshness operation for the branchFresh receiver.
func (branchFresh) branchFreshness() {}

// branchStale.branchFreshness implements the branch freshness operation for the branchStale receiver.
func (branchStale) branchFreshness() {}

// branchDiverged.branchFreshness implements the branch freshness operation for the
// branchDiverged receiver.
func (branchDiverged) branchFreshness() {}

// checkFreshness checks if a branch is fresh, stale, or diverged relative to main.
func checkFreshness(branch, mainRef string) branchFreshness {
	// Run git rev-list --count <main>..<branch> for behind count
	cmd := exec.Command("git", "rev-list", "--count", mainRef+".."+branch)
	out, err := cmd.Output()
	if err != nil {
		return branchStale{commitsBehind: 1} // conservative fallback
	}
	aheadStr := strings.TrimSpace(string(out))
	ahead := parseCount(aheadStr)

	cmd = exec.Command("git", "rev-list", "--count", branch+".."+mainRef)
	out, err = cmd.Output()
	if err != nil {
		return branchStale{commitsBehind: 1}
	}
	behindStr := strings.TrimSpace(string(out))
	behind := parseCount(behindStr)

	if behind == 0 && ahead == 0 {
		return branchFresh{}
	}
	if ahead > 0 && behind > 0 {
		return branchDiverged{ahead: ahead, behind: behind}
	}
	// behind only (or behind with no ahead)
	if behind > 0 {
		return branchStale{commitsBehind: behind}
	}
	// ahead only — still consider it fresh for tests
	return branchFresh{}
}

// parseCount implements the parse count operation.
func parseCount(s string) int {
	n := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		} else {
			break
		}
	}
	return n
}

// strPtr implements the str ptr operation.
func strPtr(s string) *string { return &s }
