// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ToolExecutor / PermissionPolicy / SessionStore interfaces the runtime depends on, plus PermissionPrompter interface for structured permission decision-making during tool calls.
package runtime

import (
	"context"
	"reflect"

	"github.com/autobytaste-lab/tastecode-go/internal/runtime/ports"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// Provider is the model-provider port consumed by ConversationRuntime.
type Provider = ports.Provider

func normalizeProvider(provider Provider) Provider {
	if provider == nil {
		return nil
	}
	value := reflect.ValueOf(provider)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		if value.IsNil() {
			return nil
		}
	}
	return provider
}

// ToolExecutor handles tool execution with permission checks and hooks.
type ToolExecutor = ports.ToolExecutor

// OperationalLogger is the narrow observability port consumed by the runtime.
type OperationalLogger = ports.OperationalLogger

// TurnRunner is the inbound application contract used by adapters that only
// need to submit turns and observe their results.
type TurnRunner interface {
	RunTurn(ctx context.Context, userInput string, opts ...RunOption) (*types.TurnSummary, error)
}

// TurnMessageInjector can be implemented by turn runners that accept a user
// instruction/message while a turn is already inside its tool loop. The injected
// message is transient: it is sent with the next provider request in the active
// turn and is not persisted as a new historical user turn.
type TurnMessageInjector interface {
	InjectTurnMessage(message string) bool
}

var _ TurnRunner = (*ConversationRuntime)(nil)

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
