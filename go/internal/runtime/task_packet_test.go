// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"testing"
)

// TestTaskScopeString verifies the behavior covered by task scope string.
func TestTaskScopeString(t *testing.T) {
	tests := []struct {
		scope    TaskScope
		expected string
	}{
		{TaskScopeWorkspace, "workspace"},
		{TaskScopeModule, "module"},
		{TaskScopeSingleFile, "single-file"},
		{TaskScopeCustom, "custom"},
		{TaskScope(99), "task_scope(99)"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			if got := tt.scope.String(); got != tt.expected {
				t.Errorf("TaskScope.String() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestValidatePacket_ValidPasses verifies the behavior covered by validate packet valid passes.
func TestValidatePacket_ValidPasses(t *testing.T) {
	scopePath := "runtime/task system"
	worktree := "/tmp/wt-1"
	packet := TaskPacket{
		Objective:         "Implement typed task packet format",
		Scope:             TaskScopeModule,
		ScopePath:         &scopePath,
		Repo:              "tastecode-parity",
		Worktree:          &worktree,
		BranchPolicy:      "origin/main only",
		AcceptanceTests:   []string{"cargo build --workspace", "cargo test --workspace"},
		CommitPolicy:      "single verified commit",
		ReportingContract: "print build result, test result, commit sha",
		EscalationPolicy:  "stop only on destructive ambiguity",
	}

	validated, err := ValidatePacket(packet)
	if err != nil {
		t.Fatalf("packet should validate: %v", err)
	}

	if validated.Packet() == nil {
		t.Fatal("validated packet is nil")
	}

	inner := validated.IntoInner()
	if inner.Objective != "Implement typed task packet format" {
		t.Errorf("Expected objective 'Implement typed task packet format', got %s", inner.Objective)
	}
}

// TestValidatePacket_AccumulatesErrors verifies the behavior covered by validate packet
// accumulates errors.
func TestValidatePacket_AccumulatesErrors(t *testing.T) {
	packet := TaskPacket{
		Objective:         " ", // whitespace only
		Scope:             TaskScopeWorkspace,
		ScopePath:         nil,
		Repo:              "",
		BranchPolicy:      "\t",                // tab only
		AcceptanceTests:   []string{"ok", " "}, // second is whitespace-only
		CommitPolicy:      "",
		ReportingContract: "",
		EscalationPolicy:  "",
	}

	_, err := ValidatePacket(packet)
	if err == nil {
		t.Fatal("packet should be rejected")
	}

	validationErr, ok := err.(*TaskPacketValidationError)
	if !ok {
		t.Fatalf("expected *TaskPacketValidationError, got %T", err)
	}

	errors := validationErr.Errors()
	if len(errors) < 7 {
		t.Errorf("Expected at least 7 errors, got %d: %v", len(errors), errors)
	}

	hasObjective := false
	hasRepo := false
	hasAcceptanceTest := false
	for _, e := range errors {
		if e == "objective must not be empty" {
			hasObjective = true
		}
		if e == "repo must not be empty" {
			hasRepo = true
		}
		if e == "acceptance_tests contains an empty value at index 1" {
			hasAcceptanceTest = true
		}
	}

	if !hasObjective {
		t.Error("Expected 'objective must not be empty' error")
	}
	if !hasRepo {
		t.Error("Expected 'repo must not be empty' error")
	}
	if !hasAcceptanceTest {
		t.Error("Expected acceptance_tests empty value error at index 1")
	}

	// Verify Error() format joins with "; "
	errStr := validationErr.Error()
	if errStr == "" {
		t.Error("Error() should not be empty")
	}
}

// TestValidatePacket_ScopePathRequiredForModule verifies the behavior covered by validate
// packet scope path required for module.
func TestValidatePacket_ScopePathRequiredForModule(t *testing.T) {
	scopePath := "" // empty string
	packet := TaskPacket{
		Objective:         "Test",
		Scope:             TaskScopeModule,
		ScopePath:         &scopePath,
		Repo:              "test-repo",
		BranchPolicy:      "main",
		AcceptanceTests:   []string{"make test"},
		CommitPolicy:      "signed commit",
		ReportingContract: "json output",
		EscalationPolicy:  "notify owner",
	}

	_, err := ValidatePacket(packet)
	if err == nil {
		t.Error("Expected error for empty scope_path with Module scope")
	} else {
		validationErr, ok := err.(*TaskPacketValidationError)
		if !ok {
			t.Fatalf("expected *TaskPacketValidationError, got %T", err)
		}
		errors := validationErr.Errors()
		found := false
		for _, e := range errors {
			if e == "scope_path is required for scope 'module'" {
				found = true
			}
		}
		if !found {
			t.Errorf("Expected scope_path error, got: %v", errors)
		}
	}
}

// TestValidatePacket_ScopePathRequiredForSingleFile verifies the behavior covered by validate
// packet scope path required for single file.
func TestValidatePacket_ScopePathRequiredForSingleFile(t *testing.T) {
	scopePath := "  " // whitespace only
	packet := TaskPacket{
		Objective:         "Test",
		Scope:             TaskScopeSingleFile,
		ScopePath:         &scopePath,
		Repo:              "test-repo",
		BranchPolicy:      "main",
		AcceptanceTests:   []string{"make test"},
		CommitPolicy:      "signed commit",
		ReportingContract: "json output",
		EscalationPolicy:  "notify owner",
	}

	_, err := ValidatePacket(packet)
	if err == nil {
		t.Error("Expected error for whitespace-only scope_path with SingleFile scope")
	} else {
		validationErr, ok := err.(*TaskPacketValidationError)
		if !ok {
			t.Fatalf("expected *TaskPacketValidationError, got %T", err)
		}
		errors := validationErr.Errors()
		found := false
		for _, e := range errors {
			if e == "scope_path is required for scope 'single-file'" {
				found = true
			}
		}
		if !found {
			t.Errorf("Expected scope_path error, got: %v", errors)
		}
	}
}

// TestValidatePacket_ScopePathRequiredForCustom verifies the behavior covered by validate
// packet scope path required for custom.
func TestValidatePacket_ScopePathRequiredForCustom(t *testing.T) {
	packet := TaskPacket{
		Objective:         "Test",
		Scope:             TaskScopeCustom,
		ScopePath:         nil, // no scope path at all
		Repo:              "test-repo",
		BranchPolicy:      "main",
		AcceptanceTests:   []string{"make test"},
		CommitPolicy:      "signed commit",
		ReportingContract: "json output",
		EscalationPolicy:  "notify owner",
	}

	_, err := ValidatePacket(packet)
	if err == nil {
		t.Error("Expected error for nil scope_path with Custom scope")
	} else {
		validationErr, ok := err.(*TaskPacketValidationError)
		if !ok {
			t.Fatalf("expected *TaskPacketValidationError, got %T", err)
		}
		errors := validationErr.Errors()
		found := false
		for _, e := range errors {
			if e == "scope_path is required for scope 'custom'" {
				found = true
			}
		}
		if !found {
			t.Errorf("Expected scope_path error, got: %v", errors)
		}
	}
}

// TestValidatePacket_NoScopePathRequiredForWorkspace verifies the behavior covered by validate
// packet no scope path required for workspace.
func TestValidatePacket_NoScopePathRequiredForWorkspace(t *testing.T) {
	packet := TaskPacket{
		Objective:         "Test workspace scope",
		Scope:             TaskScopeWorkspace,
		ScopePath:         nil, // no scope path needed for Workspace
		Repo:              "test-repo",
		BranchPolicy:      "main",
		AcceptanceTests:   []string{"make test"},
		CommitPolicy:      "signed commit",
		ReportingContract: "json output",
		EscalationPolicy:  "notify owner",
	}

	_, err := ValidatePacket(packet)
	if err != nil {
		t.Errorf("Expected no error for Workspace scope without scope_path, got: %v", err)
	}
}

// TestValidatePacket_EmptyAcceptanceTestAtIndex verifies the behavior covered by validate
// packet empty acceptance test at index.
func TestValidatePacket_EmptyAcceptanceTestAtIndex(t *testing.T) {
	packet := TaskPacket{
		Objective:         "Test",
		Scope:             TaskScopeWorkspace,
		Repo:              "test-repo",
		BranchPolicy:      "main",
		AcceptanceTests:   []string{"make build", "", "make test"}, // empty at index 1
		CommitPolicy:      "signed commit",
		ReportingContract: "json output",
		EscalationPolicy:  "notify owner",
	}

	_, err := ValidatePacket(packet)
	if err == nil {
		t.Fatal("Expected error for empty acceptance test")
	}

	validationErr, ok := err.(*TaskPacketValidationError)
	if !ok {
		t.Fatalf("expected *TaskPacketValidationError, got %T", err)
	}

	errors := validationErr.Errors()
	found := false
	for _, e := range errors {
		if e == "acceptance_tests contains an empty value at index 1" {
			found = true
		}
	}
	if !found {
		t.Errorf("Expected acceptance test error at index 1, got: %v", errors)
	}
}

// TestValidatePacket_WhitespaceAcceptanceTestAtIndex verifies the behavior covered by validate
// packet whitespace acceptance test at index.
func TestValidatePacket_WhitespaceAcceptanceTestAtIndex(t *testing.T) {
	packet := TaskPacket{
		Objective:         "Test",
		Scope:             TaskScopeWorkspace,
		Repo:              "test-repo",
		BranchPolicy:      "main",
		AcceptanceTests:   []string{"make build", "  ", "make test"}, // whitespace at index 1
		CommitPolicy:      "signed commit",
		ReportingContract: "json output",
		EscalationPolicy:  "notify owner",
	}

	_, err := ValidatePacket(packet)
	if err == nil {
		t.Fatal("Expected error for whitespace-only acceptance test")
	}

	validationErr, ok := err.(*TaskPacketValidationError)
	if !ok {
		t.Fatalf("expected *TaskPacketValidationError, got %T", err)
	}

	errors := validationErr.Errors()
	found := false
	for _, e := range errors {
		if e == "acceptance_tests contains an empty value at index 1" {
			found = true
		}
	}
	if !found {
		t.Errorf("Expected acceptance test error at index 1, got: %v", errors)
	}
}

// TestValidatePacket_AllRequiredFieldsWhitespace verifies the behavior covered by validate
// packet all required fields whitespace.
func TestValidatePacket_AllRequiredFieldsWhitespace(t *testing.T) {
	packet := TaskPacket{
		Objective:         "   ",
		Scope:             TaskScopeWorkspace,
		Repo:              "\t\n",
		BranchPolicy:      "  ",
		AcceptanceTests:   []string{"ok"},
		CommitPolicy:      "",
		ReportingContract: "",
		EscalationPolicy:  "",
	}

	_, err := ValidatePacket(packet)
	if err == nil {
		t.Fatal("Expected errors for all whitespace/empty fields")
	}

	validationErr, ok := err.(*TaskPacketValidationError)
	if !ok {
		t.Fatalf("expected *TaskPacketValidationError, got %T", err)
	}

	errors := validationErr.Errors()
	if len(errors) < 6 {
		t.Errorf("Expected at least 6 errors for all whitespace fields, got %d: %v", len(errors), errors)
	}
}

// TestNewTaskPacketValidationError verifies the behavior covered by new task packet validation error.
func TestNewTaskPacketValidationError(t *testing.T) {
	errs := []string{"error1", "error2", "error3"}
	validationErr := NewTaskPacketValidationError(errs)

	if validationErr == nil {
		t.Fatal("Expected non-nil error")
	}

	gotErrors := validationErr.Errors()
	if len(gotErrors) != 3 {
		t.Errorf("Expected 3 errors, got %d", len(gotErrors))
	}

	for i, expected := range errs {
		if gotErrors[i] != expected {
			t.Errorf("Error[%d] = %v, want %v", i, gotErrors[i], expected)
		}
	}
}

// TestTaskPacketValidationError_ErrorFormat verifies the behavior covered by task packet
// validation error error format.
func TestTaskPacketValidationError_ErrorFormat(t *testing.T) {
	errs := []string{"error1", "error2"}
	validationErr := NewTaskPacketValidationError(errs)

	errStr := validationErr.Error()
	expected := "error1; error2"
	if errStr != expected {
		t.Errorf("Error() = %v, want %v", errStr, expected)
	}
}

// TestValidatedPacket_PacketReturnsPointer verifies the behavior covered by validated packet
// packet returns pointer.
func TestValidatedPacket_PacketReturnsPointer(t *testing.T) {
	scopePath := "/test/path"
	packet := TaskPacket{
		Objective:         "Test",
		Scope:             TaskScopeModule,
		ScopePath:         &scopePath,
		Repo:              "test-repo",
		BranchPolicy:      "main",
		AcceptanceTests:   []string{"make test"},
		CommitPolicy:      "signed commit",
		ReportingContract: "json output",
		EscalationPolicy:  "notify owner",
	}

	validated, err := ValidatePacket(packet)
	if err != nil {
		t.Fatalf("packet should validate: %v", err)
	}

	pkt := validated.Packet()
	if pkt == nil {
		t.Fatal("Packet() returned nil")
	}

	if pkt.Objective != "Test" {
		t.Errorf("Expected Objective 'Test', got %s", pkt.Objective)
	}
}

// TestValidatedPacket_IntoInnerReturnsValue verifies the behavior covered by validated packet
// into inner returns value.
func TestValidatedPacket_IntoInnerReturnsValue(t *testing.T) {
	scopePath := "/test/path"
	packet := TaskPacket{
		Objective:         "Test into_inner",
		Scope:             TaskScopeModule,
		ScopePath:         &scopePath,
		Repo:              "test-repo",
		BranchPolicy:      "main",
		AcceptanceTests:   []string{"make test"},
		CommitPolicy:      "signed commit",
		ReportingContract: "json output",
		EscalationPolicy:  "notify owner",
	}

	validated, err := ValidatePacket(packet)
	if err != nil {
		t.Fatalf("packet should validate: %v", err)
	}

	inner := validated.IntoInner()
	if inner.Objective != "Test into_inner" {
		t.Errorf("Expected Objective 'Test into_inner', got %s", inner.Objective)
	}
}

// TestValidatePacket_WhitespaceObjective verifies the behavior covered by validate packet
// whitespace objective.
func TestValidatePacket_WhitespaceObjective(t *testing.T) {
	packet := TaskPacket{
		Objective:         "   ", // whitespace only, not empty string
		Scope:             TaskScopeWorkspace,
		Repo:              "test-repo",
		BranchPolicy:      "main",
		AcceptanceTests:   []string{"make test"},
		CommitPolicy:      "signed commit",
		ReportingContract: "json output",
		EscalationPolicy:  "notify owner",
	}

	_, err := ValidatePacket(packet)
	if err == nil {
		t.Error("Expected error for whitespace-only objective")
	} else {
		validationErr, ok := err.(*TaskPacketValidationError)
		if !ok {
			t.Fatalf("expected *TaskPacketValidationError, got %T", err)
		}
		errors := validationErr.Errors()
		found := false
		for _, e := range errors {
			if e == "objective must not be empty" {
				found = true
			}
		}
		if !found {
			t.Errorf("Expected 'objective must not be empty' error, got: %v", errors)
		}
	}
}

// TestValidatePacket_WhitespaceBranchPolicy verifies the behavior covered by validate packet
// whitespace branch policy.
func TestValidatePacket_WhitespaceBranchPolicy(t *testing.T) {
	packet := TaskPacket{
		Objective:         "Test",
		Scope:             TaskScopeWorkspace,
		Repo:              "test-repo",
		BranchPolicy:      "\t\n  ", // whitespace only
		AcceptanceTests:   []string{"make test"},
		CommitPolicy:      "signed commit",
		ReportingContract: "json output",
		EscalationPolicy:  "notify owner",
	}

	_, err := ValidatePacket(packet)
	if err == nil {
		t.Error("Expected error for whitespace-only branch_policy")
	} else {
		validationErr, ok := err.(*TaskPacketValidationError)
		if !ok {
			t.Fatalf("expected *TaskPacketValidationError, got %T", err)
		}
		errors := validationErr.Errors()
		found := false
		for _, e := range errors {
			if e == "branch_policy must not be empty" {
				found = true
			}
		}
		if !found {
			t.Errorf("Expected 'branch_policy must not be empty' error, got: %v", errors)
		}
	}
}

// TestValidatePacket_WhitespaceCommitPolicy verifies the behavior covered by validate packet
// whitespace commit policy.
func TestValidatePacket_WhitespaceCommitPolicy(t *testing.T) {
	packet := TaskPacket{
		Objective:         "Test",
		Scope:             TaskScopeWorkspace,
		Repo:              "test-repo",
		BranchPolicy:      "main",
		AcceptanceTests:   []string{"make test"},
		CommitPolicy:      "\t\n  ", // whitespace only
		ReportingContract: "json output",
		EscalationPolicy:  "notify owner",
	}

	_, err := ValidatePacket(packet)
	if err == nil {
		t.Error("Expected error for whitespace-only commit_policy")
	} else {
		validationErr, ok := err.(*TaskPacketValidationError)
		if !ok {
			t.Fatalf("expected *TaskPacketValidationError, got %T", err)
		}
		errors := validationErr.Errors()
		found := false
		for _, e := range errors {
			if e == "commit_policy must not be empty" {
				found = true
			}
		}
		if !found {
			t.Errorf("Expected 'commit_policy must not be empty' error, got: %v", errors)
		}
	}
}

// TestValidatePacket_WhitespaceReportingContract verifies the behavior covered by validate
// packet whitespace reporting contract.
func TestValidatePacket_WhitespaceReportingContract(t *testing.T) {
	packet := TaskPacket{
		Objective:         "Test",
		Scope:             TaskScopeWorkspace,
		Repo:              "test-repo",
		BranchPolicy:      "main",
		AcceptanceTests:   []string{"make test"},
		CommitPolicy:      "signed commit",
		ReportingContract: "\t\n  ", // whitespace only
		EscalationPolicy:  "notify owner",
	}

	_, err := ValidatePacket(packet)
	if err == nil {
		t.Error("Expected error for whitespace-only reporting_contract")
	} else {
		validationErr, ok := err.(*TaskPacketValidationError)
		if !ok {
			t.Fatalf("expected *TaskPacketValidationError, got %T", err)
		}
		errors := validationErr.Errors()
		found := false
		for _, e := range errors {
			if e == "reporting_contract must not be empty" {
				found = true
			}
		}
		if !found {
			t.Errorf("Expected 'reporting_contract must not be empty' error, got: %v", errors)
		}
	}
}

// TestValidatePacket_WhitespaceEscalationPolicy verifies the behavior covered by validate
// packet whitespace escalation policy.
func TestValidatePacket_WhitespaceEscalationPolicy(t *testing.T) {
	packet := TaskPacket{
		Objective:         "Test",
		Scope:             TaskScopeWorkspace,
		Repo:              "test-repo",
		BranchPolicy:      "main",
		AcceptanceTests:   []string{"make test"},
		CommitPolicy:      "signed commit",
		ReportingContract: "json output",
		EscalationPolicy:  "\t\n  ", // whitespace only
	}

	_, err := ValidatePacket(packet)
	if err == nil {
		t.Error("Expected error for whitespace-only escalation_policy")
	} else {
		validationErr, ok := err.(*TaskPacketValidationError)
		if !ok {
			t.Fatalf("expected *TaskPacketValidationError, got %T", err)
		}
		errors := validationErr.Errors()
		found := false
		for _, e := range errors {
			if e == "escalation_policy must not be empty" {
				found = true
			}
		}
		if !found {
			t.Errorf("Expected 'escalation_policy must not be empty' error, got: %v", errors)
		}
	}
}
