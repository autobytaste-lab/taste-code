package runtime

import (
	"context"
)

// ToolExecutor handles tool execution with permission checks and hooks.
type ToolExecutor interface {
	Execute(ctx context.Context, toolName string, input string) (string, error)
}

// PermissionPolicy determines whether a tool call is allowed.
type PermissionPolicy interface {
	Check(toolName string) (allowed bool, reason string)
}

// Prompter handles interactive permission prompts.
type Prompter interface {
	ShouldAsk() bool
	Prompt(message string) bool
}

// HookResult holds the outcome of a hook execution.
type HookResult struct {
	Cancel  bool // Cancel the tool execution entirely
	Deny    bool // Deny the tool (permission denied)
	ModifyInput func(string) string // Modify the tool input before execution
	ModifyOutput func(string) string // Modify the tool output after execution
}

// HookRunner executes pre/post tool-use hooks.
type HookRunner interface {
	RunPreToolUse(toolName, input string) *HookResult
	RunPostToolUse(toolName, output string)
}
