// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// TaskPacket struct defines structured task specifications with acceptance tests, branch/commit policies, escalation policy, objective, repo path, scope, and reporting contract for background worker dispatch.
package runtime

import (
	"fmt"
	"strings"
)

// TaskScope defines the granularity of work for a task packet.
type TaskScope int

const (
	TaskScopeWorkspace TaskScope = iota
	TaskScopeModule
	TaskScopeSingleFile
	TaskScopeCustom
)

// TaskScope.String returns the string representation used for display and logging.
func (s TaskScope) String() string {
	switch s {
	case TaskScopeWorkspace:
		return "workspace"
	case TaskScopeModule:
		return "module"
	case TaskScopeSingleFile:
		return "single-file"
	case TaskScopeCustom:
		return "custom"
	default:
		return fmt.Sprintf("task_scope(%d)", s)
	}
}

// TaskPacket defines a unit of work with scope, validation rules, and policies.
type TaskPacket struct {
	Objective             string
	Scope                 TaskScope
	ScopePath             *string // Required for Module/SingleFile/Custom scopes
	Repo                  string
	Worktree              *string // Optional worktree path
	BranchPolicy          string
	AcceptanceTests       []string
	CommitPolicy          string
	ReportingContract     string
	EscalationPolicy      string
	Responsibility        string
	Privacy               string
	Complexity            string
	ModelEntryID          string
	Provider              string
	Model                 string
	BaseURL               string
	RequiredCapabilities  []string
	PreferredCapabilities []string
	Capabilities          []string
	FallbackChain         []string
}

// TaskPacketValidationError holds validation errors for a task packet.
type TaskPacketValidationError struct {
	errors []string
}

// NewTaskPacketValidationError constructs and returns task packet validation error.
func NewTaskPacketValidationError(errors []string) *TaskPacketValidationError {
	return &TaskPacketValidationError{errors: errors}
}

// TaskPacketValidationError.Errors implements the errors operation for the
// TaskPacketValidationError receiver.
func (e *TaskPacketValidationError) Errors() []string {
	return e.errors
}

// TaskPacketValidationError.Error returns the error message for this error value.
func (e *TaskPacketValidationError) Error() string {
	return strings.Join(e.errors, "; ")
}

// ValidatedPacket wraps a validated TaskPacket.
type ValidatedPacket struct {
	packet TaskPacket
}

// ValidatedPacket.Packet implements the packet operation for the ValidatedPacket receiver.
func (v *ValidatedPacket) Packet() *TaskPacket {
	return &v.packet
}

// ValidatedPacket.IntoInner implements the into inner operation for the ValidatedPacket receiver.
func (v *ValidatedPacket) IntoInner() TaskPacket {
	return v.packet
}

// ValidatePacket validates a task packet and returns an error if invalid.
func ValidatePacket(packet TaskPacket) (*ValidatedPacket, error) {
	var errors []string

	validateRequired("objective", packet.Objective, &errors)
	validateRequired("repo", packet.Repo, &errors)
	validateRequired("branch_policy", packet.BranchPolicy, &errors)
	validateRequired("commit_policy", packet.CommitPolicy, &errors)
	validateRequired("reporting_contract", packet.ReportingContract, &errors)
	validateRequired("escalation_policy", packet.EscalationPolicy, &errors)

	// Validate scope-specific requirements
	needsScopePath := packet.Scope == TaskScopeModule ||
		packet.Scope == TaskScopeSingleFile ||
		packet.Scope == TaskScopeCustom

	if needsScopePath && (packet.ScopePath == nil || strings.TrimSpace(*packet.ScopePath) == "") {
		errors = append(errors, fmt.Sprintf("scope_path is required for scope '%s'", packet.Scope))
	}

	for i, test := range packet.AcceptanceTests {
		if strings.TrimSpace(test) == "" {
			errors = append(errors, fmt.Sprintf("acceptance_tests contains an empty value at index %d", i))
		}
	}

	if len(errors) > 0 {
		return nil, NewTaskPacketValidationError(errors)
	}

	return &ValidatedPacket{packet: packet}, nil
}

// validateRequired implements the validate required operation.
func validateRequired(field, value string, errors *[]string) {
	if strings.TrimSpace(value) == "" {
		*errors = append(*errors, fmt.Sprintf("%s must not be empty", field))
	}
}
