// PrompterAdapter bridges the legacy Prompter interface to structured PermissionPromptDecision, formatting denial reasons (hook denied, escalation required, default denied) for user-facing output.
package runtime

// prompterAdapter bridges the legacy Prompter interface to PermissionPrompter.
type prompterAdapter struct {
	legacy   Prompter
	denied   string // last denied reason from prompt
}

func newPrompterAdapter(p Prompter) *prompterAdapter {
	return &prompterAdapter{legacy: p}
}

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

func (a *prompterAdapter) GetDeniedReason() string { return a.denied }

func (a *prompterAdapter) FormatDenyReason(toolName, ruleRaw string) string {
	return formatDenyByRule(toolName, ruleRaw)
}

func (a *prompterAdapter) FormatHookDenied(toolName string) string {
	return formatHookDenied(toolName)
}

func (a *prompterAdapter) FormatHookAskReason(toolName string) string {
	return formatHookAskReason(toolName)
}

func (a *prompterAdapter) FormatAskReason(toolName, ruleRaw string) string {
	return formatAskReason(toolName, ruleRaw)
}

func (a *prompterAdapter) FormatEscalationReason(toolName, currentMode, requiredMode string) string {
	return formatEscalationReason(toolName, currentMode, requiredMode)
}

func (a *prompterAdapter) FormatDefaultDenied(toolName, requiredMode, currentMode string) string {
	return formatDefaultDenied(toolName, requiredMode, currentMode)
}

// Helper functions for formatting permission messages.
func formatDenyByRule(toolName, ruleRaw string) string {
	return "Permission to use " + toolName + " has been denied by rule '" + ruleRaw + "'"
}

func formatHookDenied(toolName string) string {
	return "tool '" + toolName + "' denied by hook"
}

func formatHookAskReason(toolName string) string {
	return "tool '" + toolName + "' requires approval due to hook guidance"
}

func formatAskReason(toolName, ruleRaw string) string {
	return "tool '" + toolName + "' requires approval due to ask rule '" + ruleRaw + "'"
}

func formatEscalationReason(toolName, currentMode, requiredMode string) string {
	return "tool '" + toolName + "' requires approval to escalate from " + currentMode + " to " + requiredMode
}

func formatDefaultDenied(toolName, requiredMode, currentMode string) string {
	return "tool '" + toolName + "' requires " + requiredMode + " permission; current mode is " + currentMode
}
