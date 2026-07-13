// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

// tuiPermissionPrompter.Decide implements the decide operation for the tuiPermissionPrompter receiver.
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

// tuiPermissionPrompter.GetDeniedReason returns denied reason for the tuiPermissionPrompter receiver.
func (p *tuiPermissionPrompter) GetDeniedReason() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.denied
}

// tuiPermissionPrompter.setDenied implements the set denied operation for the
// tuiPermissionPrompter receiver.
func (p *tuiPermissionPrompter) setDenied(reason string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.denied = reason
}

// tuiPermissionPrompter.FormatDenyReason formats deny reason for the tuiPermissionPrompter receiver.
func (p *tuiPermissionPrompter) FormatDenyReason(toolName, ruleRaw string) string {
	return "Permission to use " + toolName + " has been denied by rule '" + ruleRaw + "'"
}

// tuiPermissionPrompter.FormatHookDenied formats hook denied for the tuiPermissionPrompter receiver.
func (p *tuiPermissionPrompter) FormatHookDenied(toolName string) string {
	return "tool '" + toolName + "' denied by hook"
}

// tuiPermissionPrompter.FormatHookAskReason formats hook ask reason for the
// tuiPermissionPrompter receiver.
func (p *tuiPermissionPrompter) FormatHookAskReason(toolName string) string {
	return "tool '" + toolName + "' requires approval due to hook guidance"
}

// tuiPermissionPrompter.FormatAskReason formats ask reason for the tuiPermissionPrompter receiver.
func (p *tuiPermissionPrompter) FormatAskReason(toolName, ruleRaw string) string {
	return "tool '" + toolName + "' requires approval due to ask rule '" + ruleRaw + "'"
}

// tuiPermissionPrompter.FormatEscalationReason formats escalation reason for the
// tuiPermissionPrompter receiver.
func (p *tuiPermissionPrompter) FormatEscalationReason(toolName, currentMode, requiredMode string) string {
	return "tool '" + toolName + "' requires approval to escalate from " + currentMode + " to " + requiredMode
}

// tuiPermissionPrompter.FormatDefaultDenied formats default denied for the
// tuiPermissionPrompter receiver.
func (p *tuiPermissionPrompter) FormatDefaultDenied(toolName, requiredMode, currentMode string) string {
	return "tool '" + toolName + "' requires " + requiredMode + " permission; current mode is " + currentMode
}

// permissionPromptQuestion implements the permission prompt question operation.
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

// runtimePermissionModeLabel implements the runtime permission mode label operation.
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

// parseAskUserQuestionInput implements the parse ask user question input operation.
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

// resolveAskUserQuestionAnswer implements the resolve ask user question answer operation.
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

// toJSONString implements the to json string operation.
func toJSONString(value interface{}) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
