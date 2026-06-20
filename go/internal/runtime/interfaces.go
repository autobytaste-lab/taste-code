// ToolExecutor / PermissionPolicy / SessionStore interfaces the runtime depends on, plus PermissionPrompter interface for structured permission decision-making during tool calls.
package runtime

import (
	"context"
)

// ToolExecutor handles tool execution with permission checks and hooks.
type ToolExecutor interface {
	Execute(ctx context.Context, toolName string, input string) (string, error)
}

// RuntimeToolDefinitionProvider can be implemented by ToolExecutor implementations
// that expose dynamic tools discovered at runtime, such as configured MCP
// server tools. ConversationRuntime includes these definitions in provider tool
// manifests for each send.
type RuntimeToolDefinitionProvider interface {
	RuntimeToolDefinitions(ctx context.Context) ([]RuntimeToolDefinition, error)
}

// PermissionPolicy determines whether a tool call is allowed.
type PermissionPolicy interface {
	Check(toolName string) (allowed bool, reason string)
	AuthorizeWithContext(toolName, input string, ctx *PermissionContext, prompter PermissionPrompter) PermissionOutcome
	WithToolRequirement(toolName string, requiredMode PermissionMode) PermissionPolicy
	ActiveMode() PermissionMode
	RequiredModeFor(toolName string) PermissionMode
}

// PermissionPrompter handles interactive permission prompts with structured decisions.
type PermissionPrompter interface {
	Decide(request *PermissionRequest) PermissionPromptDecision
	GetDeniedReason() string
	FormatDenyReason(toolName, ruleRaw string) string
	FormatHookDenied(toolName string) string
	FormatHookAskReason(toolName string) string
	FormatAskReason(toolName, ruleRaw string) string
	FormatEscalationReason(toolName, currentMode, requiredMode string) string
	FormatDefaultDenied(toolName, requiredMode, currentMode string) string
}

// Prompter handles interactive permission prompts (legacy interface).
type Prompter interface {
	ShouldAsk() bool
	Prompt(message string) bool
}
