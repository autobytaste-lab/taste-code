package tastecodeapp

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"

	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
)

type tuiPermissionPrompter struct {
	mu     sync.Mutex
	denied string
	emit   func() tui.BubbleREPLEmit
}

func (p *tuiPermissionPrompter) Decide(req *runtimepkg.PermissionRequest) runtimepkg.PermissionPromptDecision {
	if p == nil || req == nil {
		return runtimepkg.PromptDeny
	}
	emit := tui.BubbleREPLEmit(nil)
	if p.emit != nil {
		emit = p.emit()
	}
	if emit == nil {
		p.setDenied("permission escalation requires interactive approval, but the TUI prompt is not available")
		return runtimepkg.PromptDeny
	}

	reply := make(chan string, 1)
	emit(tui.BubbleREPLStreamEvent{Ask: &tui.BubbleREPLAskPrompt{
		Question: permissionPromptQuestion(req),
		Options:  []string{"Allow", "Deny"},
		Reply:    reply,
	}})
	answer := strings.ToLower(strings.TrimSpace(<-reply))
	switch answer {
	case "1", "allow", "allowed", "approve", "approved", "yes", "y":
		p.setDenied("")
		return runtimepkg.PromptAllow
	default:
		p.setDenied("permission denied by user")
		return runtimepkg.PromptDeny
	}
}
func (p *tuiPermissionPrompter) GetDeniedReason() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.denied
}
func (p *tuiPermissionPrompter) setDenied(reason string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.denied = reason
}
func (p *tuiPermissionPrompter) FormatDenyReason(toolName, ruleRaw string) string {
	return "Permission to use " + toolName + " has been denied by rule '" + ruleRaw + "'"
}
func (p *tuiPermissionPrompter) FormatHookDenied(toolName string) string {
	return "tool '" + toolName + "' denied by hook"
}
func (p *tuiPermissionPrompter) FormatHookAskReason(toolName string) string {
	return "tool '" + toolName + "' requires approval due to hook guidance"
}
func (p *tuiPermissionPrompter) FormatAskReason(toolName, ruleRaw string) string {
	return "tool '" + toolName + "' requires approval due to ask rule '" + ruleRaw + "'"
}
func (p *tuiPermissionPrompter) FormatEscalationReason(toolName, currentMode, requiredMode string) string {
	return "tool '" + toolName + "' requires approval to escalate from " + currentMode + " to " + requiredMode
}
func (p *tuiPermissionPrompter) FormatDefaultDenied(toolName, requiredMode, currentMode string) string {
	return "tool '" + toolName + "' requires " + requiredMode + " permission; current mode is " + currentMode
}
func permissionPromptQuestion(req *runtimepkg.PermissionRequest) string {
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "This tool requires approval."
	}
	return fmt.Sprintf("%s\n\nTool: %s\nCurrent mode: %s\nRequired mode: %s",
		reason,
		req.ToolName,
		runtimePermissionModeLabel(req.CurrentMode),
		runtimePermissionModeLabel(req.RequiredMode),
	)
}
func runtimePermissionModeLabel(mode runtimepkg.PermissionMode) string {
	switch mode {
	case runtimepkg.PermissionReadOnly:
		return "read-only"
	case runtimepkg.PermissionWorkspaceWrite:
		return "workspace-write"
	case runtimepkg.PermissionDangerFull:
		return "danger-full-access"
	case runtimepkg.PermissionPrompt:
		return "prompt"
	case runtimepkg.PermissionAllow:
		return "allow"
	default:
		return string(mode)
	}
}

type askUserQuestionParams struct {
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
}

func parseAskUserQuestionInput(input string) (askUserQuestionParams, error) {
	var params askUserQuestionParams
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Question = strings.TrimSpace(input)
	}
	if strings.TrimSpace(params.Question) == "" {
		return askUserQuestionParams{}, fmt.Errorf("ask_user_question requires a question")
	}
	return params, nil
}
func resolveAskUserQuestionAnswer(answer string, options []string) string {
	answer = strings.TrimSpace(answer)
	if len(options) == 0 {
		return answer
	}
	if strings.ContainsAny(answer, ",;") {
		parts := strings.FieldsFunc(answer, func(r rune) bool {
			return r == ',' || r == ';'
		})
		resolved := make([]string, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			resolved = append(resolved, resolveAskUserQuestionAnswer(part, options))
		}
		if len(resolved) > 0 {
			return strings.Join(resolved, "; ")
		}
	}
	if idx, err := strconv.Atoi(answer); err == nil && idx >= 1 && idx <= len(options) {
		return options[idx-1]
	}
	return answer
}
func toJSONString(value interface{}) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
