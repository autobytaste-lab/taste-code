package runtime

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// HookConfig holds configuration for a single hook.
type HookConfig struct {
	On       string // "pre_tool_use", "post_tool_use"
	Command  string // shell command to execute
	Timeout  int    // seconds, default 5
	CancelOn string // if output contains this string, cancel execution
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

// RunPreToolUse executes pre-tool-use hooks and returns the result.
func (h *shellHookRunner) RunPreToolUse(toolName, input string) *HookResult {
	for _, hook := range h.hooks {
		if hook.On != "pre_tool_use" {
			continue
		}

		result, err := h.executeHook(hook, toolName, input)
		if err != nil {
			return &HookResult{Cancel: true, Deny: false}
		}

		if result.Cancel || result.Deny {
			return result
		}
		if result.ModifyInput != nil {
			input = result.ModifyInput(input)
		}
	}

	return &HookResult{}
}

// RunPostToolUse executes post-tool-use hooks.
func (h *shellHookRunner) RunPostToolUse(toolName, output string) {
	for _, hook := range h.hooks {
		if hook.On != "post_tool_use" {
			continue
		}

		_, err := h.executeHook(hook, toolName, output)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[hook] post %s error: %v\n", toolName, err)
		}
	}
}

func (h *shellHookRunner) executeHook(hook HookConfig, toolCtx string, payload string) (*HookResult, error) {
	timeout := hook.Timeout
	if timeout <= 0 {
		timeout = 5
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "sh", "-c", hook.Command)
	cmd.Env = append(cmd.Environ(),
		fmt.Sprintf("TOOL_NAME=%s", toolCtx),
		fmt.Sprintf("HOOK_PAYLOAD=%s", payload),
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return &HookResult{Cancel: true}, nil
	}

	outputStr := strings.TrimSpace(string(output))

	result := &HookResult{}

	if hook.CancelOn != "" && strings.Contains(outputStr, hook.CancelOn) {
		result.Cancel = true
		return result, nil
	}

	if outputStr == "DENY" || outputStr == "deny" {
		result.Deny = true
		return result, nil
	}

	if outputStr != "" && outputStr != "OK" && outputStr != "ok" {
		result.ModifyOutput = func(s string) string {
			return fmt.Sprintf("%s\n---\n%s", s, outputStr)
		}
	}

	return result, nil
}
