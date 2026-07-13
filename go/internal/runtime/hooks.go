// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// HookConfig / executeHooks: pre/post tool-use shell hooks with configurable timeout and abort-on-output matching (cancelOn string). HookAbortSignal provides atomic cancellation for hook execution.
package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

// HookConfig holds configuration for a single hook.
type HookConfig struct {
	On       string // "pre_tool_use", "post_tool_use", "post_tool_use_failure"
	Command  string // shell command to execute
	Timeout  int    // seconds, default 5
	CancelOn string // if output contains this string, cancel execution
}

// HookAbortSignal provides atomic cancellation for hook execution.
type HookAbortSignal struct {
	cancelled atomic.Bool
}

// NewHookAbortSignal creates a new abort signal.
func NewHookAbortSignal() *HookAbortSignal {
	return &HookAbortSignal{}
}

// Cancel signals all waiting hooks to stop immediately.
func (s *HookAbortSignal) Cancel() {
	s.cancelled.Store(true)
}

// IsCancelled returns true if the hook execution has been cancelled.
func (s *HookAbortSignal) IsCancelled() bool {
	return s.cancelled.Load()
}

// CheckCancel checks cancellation and returns an error if aborted.
func (s *HookAbortSignal) CheckCancel(ctx context.Context) error {
	if s.IsCancelled() {
		return fmt.Errorf("hook execution cancelled")
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

// HookProgressReporter reports progress during long-running hook executions.
type HookProgressReporter interface {
	// ReportProgress is called periodically with status updates.
	ReportProgress(step string, detail string)
	// IsCancelled checks if the caller should stop reporting.
	IsCancelled() bool
}

// HookPermissionOverride represents a permission decision made by a hook.
type HookPermissionOverride struct {
	Allowed bool   // whether to allow or deny
	Reason  string // reason for the override
	Source  string // which hook produced this override
}

// HookResult holds the outcome of a hook execution.
type HookResult struct {
	Cancel        bool                    // Cancel the tool execution entirely
	Deny          bool                    // Deny the tool (permission denied)
	Fail          bool                    // Hook failed (non-zero exit, not 2)
	Messages      []string                // Accumulated messages from all hooks
	ModifyInput   func(string) string     // Modify the tool input before execution
	ModifyOutput  func(string) string     // Modify the tool output after execution
	Permission    *HookPermissionOverride // Permission override from hook
	PermissionRaw map[string]interface{}  // Raw updated_input JSON if provided
}

// HookRunner executes pre/post tool-use hooks.
type HookRunner interface {
	RunPreToolUse(toolName, input string, abortSignal *HookAbortSignal) *HookResult
	RunPostToolUse(toolName, input, output string, abortSignal *HookAbortSignal) *HookResult
	RunPostToolUseFailure(toolName, input, errorOutput string, abortSignal *HookAbortSignal) *HookResult
	// WithContext variants that accept a progress reporter.
	RunPreToolUseWithContext(toolName, input string, abortSignal *HookAbortSignal, reporter HookProgressReporter) *HookResult
	RunPostToolUseWithContext(toolName, input, output string, abortSignal *HookAbortSignal, reporter HookProgressReporter) *HookResult
	RunPostToolUseFailureWithContext(toolName, input, errorOutput string, abortSignal *HookAbortSignal, reporter HookProgressReporter) *HookResult
}

// shellHookRunner executes pre/post tool-use hooks via shell commands.
type shellHookRunner struct {
	hooks []HookConfig
}

// NewShellHookRunner creates a hook runner from the given configuration.
func NewShellHookRunner(hooks []HookConfig) *shellHookRunner {
	return &shellHookRunner{hooks: hooks}
}

var _ HookRunner = (*shellHookRunner)(nil) // compile-time interface check

// RunPreToolUseWithContext is the WithContext variant of RunPreToolUse.
func (h *shellHookRunner) RunPreToolUseWithContext(toolName, input string, abortSignal *HookAbortSignal, reporter HookProgressReporter) *HookResult {
	if reporter != nil {
		reporter.ReportProgress("pre_tool_use", toolName)
	}
	return h.RunPreToolUse(toolName, input, abortSignal)
}

// RunPostToolUseWithContext is the WithContext variant of RunPostToolUse.
func (h *shellHookRunner) RunPostToolUseWithContext(toolName, input, output string, abortSignal *HookAbortSignal, reporter HookProgressReporter) *HookResult {
	if reporter != nil {
		reporter.ReportProgress("post_tool_use", toolName)
	}
	return h.RunPostToolUse(toolName, input, output, abortSignal)
}

// RunPostToolUseFailureWithContext is the WithContext variant of RunPostToolUseFailure.
func (h *shellHookRunner) RunPostToolUseFailureWithContext(toolName, input, errorOutput string, abortSignal *HookAbortSignal, reporter HookProgressReporter) *HookResult {
	if reporter != nil {
		reporter.ReportProgress("post_tool_use_failure", toolName)
	}
	return h.RunPostToolUseFailure(toolName, input, errorOutput, abortSignal)
}

// RunPreToolUse executes pre-tool-use hooks and returns the merged result.
func (h *shellHookRunner) RunPreToolUse(toolName, input string, abortSignal *HookAbortSignal) *HookResult {
	result := &HookResult{Messages: make([]string, 0)}

	for _, hook := range h.hooks {
		if hook.On != "pre_tool_use" {
			continue
		}

		hookResult, err := h.executeHook(hook, "PreToolUse", toolName, input, "", false, abortSignal)
		if err != nil {
			result.Messages = append(result.Messages, fmt.Sprintf("hook error: %v", err))
			continue
		}

		// Merge messages from this hook into accumulated result
		result.Messages = append(result.Messages, hookResult.Messages...)

		// Stop on failure (non-zero exit code other than 2)
		if hookResult.Fail {
			result.Fail = true
			return result
		}

		// Stop on deny (exit code 2 or explicit DENY output)
		if hookResult.Deny {
			result.Deny = true
			return result
		}

		// Check for cancel signal
		if abortSignal.IsCancelled() {
			result.Cancel = true
			return result
		}

		// Merge permission override (last one wins)
		if hookResult.Permission != nil {
			result.Permission = hookResult.Permission
		}

		// Merge updated_input if provided
		if len(hookResult.PermissionRaw) > 0 && hookResult.PermissionRaw["command"] != nil {
			result.ModifyInput = func(s string) string { return s } // command update is applied by the caller after hook evaluation
		}

		// Apply ModifyOutput if set (for informational messages to prepend)
		if hookResult.ModifyOutput != nil && result.ModifyOutput == nil {
			result.ModifyOutput = hookResult.ModifyOutput
		}
	}

	return result
}

// RunPostToolUse executes post-tool-use hooks and returns the merged result.
// The caller checks deny/fail/cancel from the result and may flip is_error.
func (h *shellHookRunner) RunPostToolUse(toolName, input, output string, abortSignal *HookAbortSignal) *HookResult {
	result := &HookResult{Messages: make([]string, 0)}

	for _, hook := range h.hooks {
		if hook.On != "post_tool_use" {
			continue
		}

		hookResult, err := h.executeHook(hook, "PostToolUse", toolName, input, output, false, abortSignal)
		if err != nil {
			result.Messages = append(result.Messages, fmt.Sprintf("hook error: %v", err))
			continue
		}

		result.Messages = append(result.Messages, hookResult.Messages...)

		if hookResult.Fail {
			result.Fail = true
			return result
		}
		if hookResult.Deny {
			result.Deny = true
			return result
		}
		if abortSignal.IsCancelled() {
			result.Cancel = true
			return result
		}
	}

	return result
}

// RunPostToolUseFailure executes hooks when a tool call fails and returns the merged result.
func (h *shellHookRunner) RunPostToolUseFailure(toolName, input, errorOutput string, abortSignal *HookAbortSignal) *HookResult {
	result := &HookResult{Messages: make([]string, 0)}

	for _, hook := range h.hooks {
		if hook.On != "post_tool_use_failure" {
			continue
		}

		hookResult, err := h.executeHook(hook, "PostToolUseFailure", toolName, input, errorOutput, true, abortSignal)
		if err != nil {
			result.Messages = append(result.Messages, fmt.Sprintf("hook error: %v", err))
			continue
		}

		result.Messages = append(result.Messages, hookResult.Messages...)

		if hookResult.Fail {
			result.Fail = true
			return result
		}
		if hookResult.Deny {
			result.Deny = true
			return result
		}
		if abortSignal.IsCancelled() {
			result.Cancel = true
			return result
		}
	}

	return result
}

// shellHookRunner.executeHook implements the execute hook operation for the shellHookRunner receiver.
func (h *shellHookRunner) executeHook(hook HookConfig, event string, toolName string, toolInput string, toolOutput string, isError bool, abortSignal *HookAbortSignal) (*HookResult, error) {
	timeout := hook.Timeout
	if timeout <= 0 {
		timeout = 5
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()

	payload := hookPayloadJSON(event, toolName, toolInput, toolOutput, isError)
	cmd := exec.CommandContext(ctx, "sh", "-c", hook.Command)
	cmd.Env = append(cmd.Environ(),
		fmt.Sprintf("TOOL_NAME=%s", toolName),
		fmt.Sprintf("HOOK_PAYLOAD=%s", payload),
		fmt.Sprintf("HOOK_EVENT=%s", event),
		fmt.Sprintf("HOOK_TOOL_NAME=%s", toolName),
		fmt.Sprintf("HOOK_TOOL_INPUT=%s", toolInput),
		fmt.Sprintf("HOOK_TOOL_IS_ERROR=%s", hookErrorEnv(isError)),
	)
	if toolOutput != "" || event != "PreToolUse" {
		cmd.Env = append(cmd.Env, fmt.Sprintf("HOOK_TOOL_OUTPUT=%s", toolOutput))
	}
	cmd.Stdin = strings.NewReader(payload)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		exitErr, ok := err.(*exec.ExitError)
		statusCode := -1
		if ok {
			statusCode = exitErr.ExitCode()
		}

		result := &HookResult{}
		stdoutStr := strings.TrimSpace(stdout.String())
		stderrStr := strings.TrimSpace(stderr.String())

		switch statusCode {
		case 2:
			// Exit code 2 means explicit deny
			result.Deny = true
			if stdoutStr != "" {
				result.Messages = append(result.Messages, stdoutStr)
			} else {
				result.Messages = append(result.Messages, fmt.Sprintf("%s hook denied tool `%s`", event, toolName))
			}
		case -1:
			// Process failed to start (e.g., command not found)
			result.Fail = true
			result.Messages = append(result.Messages, fmt.Sprintf("%s hook `%s` failed to start for `%s`: %v", event, hook.Command, toolName, err))
		default:
			// Other non-zero exit codes are failures
			result.Fail = true
			msg := fmt.Sprintf("Hook `%s` exited with status %d", hook.Command, statusCode)
			if stdoutStr != "" {
				msg += ": " + stdoutStr
			} else if stderrStr != "" {
				msg += ": " + stderrStr
			}
			result.Messages = append(result.Messages, msg)
		}

		return result, nil
	}

	outputStr := strings.TrimSpace(stdout.String())

	result := &HookResult{Messages: make([]string, 0)}

	// Try to parse as JSON first (Rust-style hook output format)
	if len(outputStr) > 0 && outputStr[0] == '{' {
		var parsed map[string]interface{}
		if err := json.Unmarshal([]byte(outputStr), &parsed); err == nil {
			return h.parseJSONHookOutput(parsed, toolName, hook.Command, result), nil
		}
	}

	// Plain text output handling
	if hook.CancelOn != "" && strings.Contains(outputStr, hook.CancelOn) {
		result.Cancel = true
		return result, nil
	}

	if outputStr == "DENY" || outputStr == "deny" {
		result.Deny = true
		return result, nil
	}

	// Check for permission override format: "PERMISSION_OVERRIDE:<allowed>:<reason>"
	if strings.HasPrefix(outputStr, "PERMISSION_OVERRIDE:") {
		parts := strings.SplitN(outputStr[len("PERMISSION_OVERRIDE:"):], ":", 2)
		if len(parts) == 2 {
			allowed := parts[0] == "true" || parts[0] == "1" || parts[0] == "yes"
			result.Permission = &HookPermissionOverride{
				Allowed: allowed,
				Reason:  parts[1],
				Source:  hook.Command,
			}
			return result, nil
		}
	}

	if outputStr != "" && outputStr != "OK" && outputStr != "ok" {
		result.Messages = append(result.Messages, outputStr)
		result.ModifyOutput = func(s string) string {
			return fmt.Sprintf("%s\n---\n%s", s, outputStr)
		}
	}

	return result, nil
}

// hookErrorEnv implements the hook error env operation.
func hookErrorEnv(isError bool) string {
	if isError {
		return "1"
	}
	return "0"
}

// hookPayloadJSON implements the hook payload json operation.
func hookPayloadJSON(event string, toolName string, toolInput string, toolOutput string, isError bool) string {
	payload := map[string]interface{}{
		"hook_event_name":      event,
		"tool_name":            toolName,
		"tool_input":           parseHookToolInput(toolInput),
		"tool_input_json":      toolInput,
		"tool_result_is_error": isError,
	}
	if event == "PostToolUseFailure" {
		payload["tool_error"] = toolOutput
	} else if event != "PreToolUse" || toolOutput != "" {
		payload["tool_output"] = toolOutput
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "{}"
	}
	return string(data)
}

// parseHookToolInput implements the parse hook tool input operation.
func parseHookToolInput(input string) interface{} {
	var parsed interface{}
	if err := json.Unmarshal([]byte(input), &parsed); err == nil {
		return parsed
	}
	return map[string]interface{}{"raw": input}
}

// parseJSONHookOutput parses JSON hook output following the Rust format.
func (h *shellHookRunner) parseJSONHookOutput(parsed map[string]interface{}, toolCtx, command string, result *HookResult) *HookResult {
	// Collect messages from systemMessage and reason fields
	if msg, ok := parsed["systemMessage"].(string); ok && msg != "" {
		result.Messages = append(result.Messages, msg)
	}
	if msg, ok := parsed["reason"].(string); ok && msg != "" {
		result.Messages = append(result.Messages, msg)
	}

	// Check for deny conditions
	if cont, ok := parsed["continue"].(bool); ok && !cont {
		result.Deny = true
		return result
	}
	if decision, ok := parsed["decision"].(string); ok && decision == "block" {
		result.Deny = true
		return result
	}

	// Parse hookSpecificOutput for permission overrides and updated input
	if specific, ok := parsed["hookSpecificOutput"].(map[string]interface{}); ok {
		// additionalContext
		if ctx, ok := specific["additionalContext"].(string); ok && ctx != "" {
			result.Messages = append(result.Messages, ctx)
		}

		// permissionDecision
		if permDecision, ok := specific["permissionDecision"].(string); ok {
			switch permDecision {
			case "allow":
				result.Permission = &HookPermissionOverride{Allowed: true, Reason: "", Source: command}
			case "deny":
				result.Deny = true
				result.Permission = &HookPermissionOverride{Allowed: false, Reason: "", Source: command}
			case "ask":
				result.Permission = &HookPermissionOverride{Allowed: true, Reason: "ask", Source: command}
			}
		}

		// permissionDecisionReason
		if reason, ok := specific["permissionDecisionReason"].(string); ok && reason != "" {
			if result.Permission == nil {
				result.Permission = &HookPermissionOverride{}
			}
			result.Permission.Reason = reason
		}

		// updatedInput - store raw JSON for caller to use
		if updatedInput, ok := specific["updatedInput"]; ok && updatedInput != nil {
			rawJSON, err := json.Marshal(updatedInput)
			if err == nil {
				result.PermissionRaw = map[string]interface{}{
					"command": string(rawJSON),
				}
			}
		}
	}

	// If no messages collected, use the raw output as a message
	if len(result.Messages) == 0 && result.ModifyOutput == nil {
		result.Messages = append(result.Messages, fmt.Sprintf("%s", parsed))
	}

	return result
}

// HookConfigBuilder helps construct hook configurations from parsed config.
type HookConfigBuilder struct {
	preToolUse         []string
	postToolUse        []string
	postToolUseFailure []string
	defaultTimeout     int
}

// NewHookConfigBuilder creates a new builder with the given default timeout.
func NewHookConfigBuilder(defaultTimeout int) *HookConfigBuilder {
	return &HookConfigBuilder{
		defaultTimeout: defaultTimeout,
	}
}

// AddPreToolUse adds a pre-tool-use hook command.
func (b *HookConfigBuilder) AddPreToolUse(cmd string) *HookConfigBuilder {
	b.preToolUse = append(b.preToolUse, cmd)
	return b
}

// AddPostToolUse adds a post-tool-use hook command.
func (b *HookConfigBuilder) AddPostToolUse(cmd string) *HookConfigBuilder {
	b.postToolUse = append(b.postToolUse, cmd)
	return b
}

// AddPostToolUseFailure adds a post-failure hook command.
func (b *HookConfigBuilder) AddPostToolUseFailure(cmd string) *HookConfigBuilder {
	b.postToolUseFailure = append(b.postToolUseFailure, cmd)
	return b
}

// Build creates the HookConfig slice from accumulated commands.
func (b *HookConfigBuilder) Build() []HookConfig {
	var hooks []HookConfig

	for _, cmd := range b.preToolUse {
		hooks = append(hooks, HookConfig{
			On:      "pre_tool_use",
			Command: cmd,
			Timeout: b.defaultTimeout,
		})
	}
	for _, cmd := range b.postToolUse {
		hooks = append(hooks, HookConfig{
			On:      "post_tool_use",
			Command: cmd,
			Timeout: b.defaultTimeout,
		})
	}
	for _, cmd := range b.postToolUseFailure {
		hooks = append(hooks, HookConfig{
			On:      "post_tool_use_failure",
			Command: cmd,
			Timeout: b.defaultTimeout,
		})
	}

	return hooks
}

// MergeHookConfigs merges two hook config slices, deduplicating commands.
func MergeHookConfigs(base, overlay []HookConfig) []HookConfig {
	seen := make(map[string]bool)
	var result []HookConfig

	for _, h := range base {
		key := fmt.Sprintf("%s:%s", h.On, h.Command)
		if !seen[key] {
			seen[key] = true
			result = append(result, h)
		}
	}

	for _, h := range overlay {
		key := fmt.Sprintf("%s:%s", h.On, h.Command)
		if !seen[key] {
			seen[key] = true
			result = append(result, h)
		}
	}

	return result
}
