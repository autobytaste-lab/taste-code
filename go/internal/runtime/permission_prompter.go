// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// PrompterAdapter bridges the legacy Prompter interface to structured PermissionPromptDecision, formatting denial reasons (hook denied, escalation required, default denied) for user-facing output.
package runtime

// prompterAdapter bridges the legacy Prompter interface to PermissionPrompter.
type prompterAdapter struct {
	legacy Prompter
	denied string // last denied reason from prompt
}

// newPrompterAdapter implements the new prompter adapter operation.
func newPrompterAdapter(p Prompter) *prompterAdapter {
	return &prompterAdapter{legacy: p}
}

// prompterAdapter.Decide implements the decide operation for the prompterAdapter receiver.
func (a *prompterAdapter) Decide(request *PermissionRequest) PermissionPromptDecision {
	if !a.legacy.ShouldAsk() {
		return PromptDeny
	}
	approved := a.legacy.Prompt(request.Reason)
	if approved {
		return PromptAllow
	}
	a.denied = "permission denied by user"
	return PromptDeny
}

// prompterAdapter.GetDeniedReason returns denied reason for the prompterAdapter receiver.
func (a *prompterAdapter) GetDeniedReason() string { return a.denied }

// prompterAdapter.FormatDenyReason formats deny reason for the prompterAdapter receiver.
func (a *prompterAdapter) FormatDenyReason(toolName, ruleRaw string) string {
	return formatDenyByRule(toolName, ruleRaw)
}

// prompterAdapter.FormatHookDenied formats hook denied for the prompterAdapter receiver.
func (a *prompterAdapter) FormatHookDenied(toolName string) string {
	return formatHookDenied(toolName)
}

// prompterAdapter.FormatHookAskReason formats hook ask reason for the prompterAdapter receiver.
func (a *prompterAdapter) FormatHookAskReason(toolName string) string {
	return formatHookAskReason(toolName)
}

// prompterAdapter.FormatAskReason formats ask reason for the prompterAdapter receiver.
func (a *prompterAdapter) FormatAskReason(toolName, ruleRaw string) string {
	return formatAskReason(toolName, ruleRaw)
}

// prompterAdapter.FormatEscalationReason formats escalation reason for the prompterAdapter receiver.
func (a *prompterAdapter) FormatEscalationReason(toolName, currentMode, requiredMode string) string {
	return formatEscalationReason(toolName, currentMode, requiredMode)
}

// prompterAdapter.FormatDefaultDenied formats default denied for the prompterAdapter receiver.
func (a *prompterAdapter) FormatDefaultDenied(toolName, requiredMode, currentMode string) string {
	return formatDefaultDenied(toolName, requiredMode, currentMode)
}

// Helper functions for formatting permission messages.
func formatDenyByRule(toolName, ruleRaw string) string {
	return "Permission to use " + toolName + " has been denied by rule '" + ruleRaw + "'"
}

// formatHookDenied implements the format hook denied operation.
func formatHookDenied(toolName string) string {
	return "tool '" + toolName + "' denied by hook"
}

// formatHookAskReason implements the format hook ask reason operation.
func formatHookAskReason(toolName string) string {
	return "tool '" + toolName + "' requires approval due to hook guidance"
}

// formatAskReason implements the format ask reason operation.
func formatAskReason(toolName, ruleRaw string) string {
	return "tool '" + toolName + "' requires approval due to ask rule '" + ruleRaw + "'"
}

// formatEscalationReason implements the format escalation reason operation.
func formatEscalationReason(toolName, currentMode, requiredMode string) string {
	return "tool '" + toolName + "' requires approval to escalate from " + currentMode + " to " + requiredMode
}

// formatDefaultDenied implements the format default denied operation.
func formatDefaultDenied(toolName, requiredMode, currentMode string) string {
	return "tool '" + toolName + "' requires " + requiredMode + " permission; current mode is " + currentMode
}
