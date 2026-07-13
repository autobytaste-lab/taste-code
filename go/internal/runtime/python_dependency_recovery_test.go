// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDetectPythonDependencyIssueQuartz verifies the behavior covered by detect python
// dependency issue quartz.
func TestDetectPythonDependencyIssueQuartz(t *testing.T) {
	t.Parallel()
	stderr := "Traceback (most recent call last):\n  File \"x.py\", line 1, in <module>\nModuleNotFoundError: No module named 'Quartz'"
	issue := detectPythonDependencyIssue(stderr)
	if issue == nil {
		t.Fatal("expected dependency issue")
	}
	if issue.ModuleName != "Quartz" {
		t.Fatalf("ModuleName = %q; want Quartz", issue.ModuleName)
	}
	if len(issue.SuggestedPip) != 1 || issue.SuggestedPip[0] != "pyobjc-framework-Quartz" {
		t.Fatalf("SuggestedPip = %v; want pyobjc-framework-Quartz", issue.SuggestedPip)
	}
	if issue.Confidence != "high" {
		t.Fatalf("Confidence = %q; want high", issue.Confidence)
	}
}

// TestDetectPythonDependencyIssuePIL verifies the behavior covered by detect python dependency
// issue pil.
func TestDetectPythonDependencyIssuePIL(t *testing.T) {
	t.Parallel()
	issue := detectPythonDependencyIssue("ModuleNotFoundError: No module named 'PIL'")
	if issue == nil {
		t.Fatal("expected dependency issue")
	}
	if got := strings.Join(issue.SuggestedPip, ","); got != "Pillow" {
		t.Fatalf("SuggestedPip = %q; want Pillow", got)
	}
}

// TestDetectPythonDependencyIssueUnknown verifies the behavior covered by detect python
// dependency issue unknown.
func TestDetectPythonDependencyIssueUnknown(t *testing.T) {
	t.Parallel()
	issue := detectPythonDependencyIssue("ImportError: No module named example_missing_pkg")
	if issue == nil {
		t.Fatal("expected dependency issue")
	}
	if issue.ModuleName != "example_missing_pkg" || issue.SuggestedPip[0] != "example_missing_pkg" {
		t.Fatalf("unexpected issue: %+v", issue)
	}
	if issue.Confidence != "low" {
		t.Fatalf("Confidence = %q; want low", issue.Confidence)
	}
}

// TestDetectPythonDependencyIssueNonDependencyError verifies the behavior covered by detect
// python dependency issue non dependency error.
func TestDetectPythonDependencyIssueNonDependencyError(t *testing.T) {
	t.Parallel()
	if issue := detectPythonDependencyIssue("ValueError: nope"); issue != nil {
		t.Fatalf("issue = %+v; want nil", issue)
	}
}

// TestBuildPythonSandboxPlanUsesWorkspaceLocalEnv verifies the behavior covered by build
// python sandbox plan uses workspace local env.
func TestBuildPythonSandboxPlanUsesWorkspaceLocalEnv(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	plan, err := buildPythonSandboxPlan(root, "runtime-tools", []string{"Pillow", "Pillow"})
	if err != nil {
		t.Fatalf("buildPythonSandboxPlan: %v", err)
	}
	wantEnv := filepath.Join(root, ".tastecode", "python-envs", "runtime-tools")
	if plan.EnvDir != wantEnv {
		t.Fatalf("EnvDir = %q; want %q", plan.EnvDir, wantEnv)
	}
	if len(plan.Packages) != 1 || plan.Packages[0] != "Pillow" {
		t.Fatalf("Packages = %v; want [Pillow]", plan.Packages)
	}
	if !strings.Contains(plan.CommandPreview, "pip install Pillow") {
		t.Fatalf("CommandPreview = %q; expected pip install Pillow", plan.CommandPreview)
	}
}

// TestBuildPythonSandboxPlanRejectsUnsafePackage verifies the behavior covered by build python
// sandbox plan rejects unsafe package.
func TestBuildPythonSandboxPlanRejectsUnsafePackage(t *testing.T) {
	t.Parallel()
	_, err := buildPythonSandboxPlan(t.TempDir(), "runtime-tools", []string{"good;rm -rf /"})
	if err == nil {
		t.Fatal("expected unsafe package error")
	}
}

// TestAffirmativeApproval verifies the behavior covered by affirmative approval.
func TestAffirmativeApproval(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"yes", "Approve", "allow", "ok", `{"answer":"yes"}`} {
		if !isAffirmativeApproval(value) {
			t.Fatalf("%q should be affirmative", value)
		}
	}
	for _, value := range []string{"", "no", "deny"} {
		if isAffirmativeApproval(value) {
			t.Fatalf("%q should not be affirmative", value)
		}
	}
}

// TestWritePythonSandboxMetadata verifies the behavior covered by write python sandbox metadata.
func TestWritePythonSandboxMetadata(t *testing.T) {
	t.Parallel()
	envDir := t.TempDir()
	plan := &PythonSandboxPlan{EnvDir: envDir, Packages: []string{"Pillow"}}
	if err := writePythonSandboxMetadata(plan); err != nil {
		t.Fatalf("writePythonSandboxMetadata: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(envDir, "tastecode-env.json"))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	if !strings.Contains(string(data), "Pillow") {
		t.Fatalf("metadata = %s; expected Pillow", data)
	}
}

// TestTryRecoverPythonREPLDependencyNoApprovalHandler verifies the behavior covered by try
// recover python repl dependency no approval handler.
func TestTryRecoverPythonREPLDependencyNoApprovalHandler(t *testing.T) {
	t.Parallel()
	exec := NewToolExecutor(t.TempDir()).(*toolExecutor)
	original := &ReplOutput{Language: "python", Stderr: "ModuleNotFoundError: No module named 'Quartz'", ExitCode: 1}
	payload, ok, err := exec.tryRecoverPythonREPLDependency(context.Background(), ReplInput{Language: "python", Code: "import Quartz"}, original)
	if !ok {
		t.Fatal("expected recovery path to handle issue")
	}
	if err == nil {
		t.Fatal("expected approval unavailable error")
	}
	if !strings.Contains(payload, "pyobjc-framework-Quartz") {
		t.Fatalf("payload = %s; expected package suggestion", payload)
	}
}
