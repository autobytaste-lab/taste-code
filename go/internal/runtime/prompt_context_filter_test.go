// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These tests are intentionally source-level contract tests for Phase 9 of
// .planning/prompt-context-filter-plan.md. They compile before the filter API
// exists, and fail with precise messages that identify the first-PR behavior
// still needing implementation. Once prompt_context_filter.go lands, replace or
// supplement these with direct unit tests of BuildTaskContextProfile,
// FilterProjectContext/readTaskScopedGitDiff, and PromptContextFilterStats.

func TestPromptContextFilterContract_KeepsMandatoryInstructions(t *testing.T) {
	src := readRuntimeSourceForPromptFilterContract(t)
	assertContainsAll(t, src, []string{
		"KeepMandatoryInstructions",
		"mandatory",
		"IMPORTANT",
	}, "filter policy/logic must explicitly preserve mandatory instructions")
}

// TestPromptContextFilterContract_FiltersUnrelatedGitStatus verifies the behavior covered by
// prompt context filter contract filters unrelated git status.
func TestPromptContextFilterContract_FiltersUnrelatedGitStatus(t *testing.T) {
	src := readRuntimeSourceForPromptFilterContract(t)
	assertContainsAll(t, src, []string{
		"filterGitStatusByTask",
		"GitStatus",
		"RelevantPaths",
	}, "first PR must filter git status lines by task-relevant paths and track relevant paths")
}

// TestPromptContextFilterContract_FiltersGitDiffByRelevantPath verifies the behavior covered
// by prompt context filter contract filters git diff by relevant path.
func TestPromptContextFilterContract_FiltersGitDiffByRelevantPath(t *testing.T) {
	src := readRuntimeSourceForPromptFilterContract(t)
	assertContainsAll(t, src, []string{
		"readTaskScopedGitDiff",
		"--",
		"git diff",
	}, "first PR must scope git diff commands to relevant paths instead of always injecting global diff")
}

// TestPromptContextFilterContract_FallsBackSafelyWithNoTaskSignals verifies the behavior
// covered by prompt context filter contract falls back safely with no task signals.
func TestPromptContextFilterContract_FallsBackSafelyWithNoTaskSignals(t *testing.T) {
	src := readRuntimeSourceForPromptFilterContract(t)
	assertContainsAll(t, src, []string{
		"TaskContextProfile",
		"Paths",
		"fallback",
	}, "filter must detect weak/no task signals and fall back to a safe broader summary/context mode")
}

// TestPromptContextFilterContract_AppliesAgentSpecificSubAgentFiltering verifies the behavior
// covered by prompt context filter contract applies agent specific sub agent filtering.
func TestPromptContextFilterContract_AppliesAgentSpecificSubAgentFiltering(t *testing.T) {
	src := readRuntimeSourceForPromptFilterContract(t)
	assertContainsAll(t, src, []string{
		"SubagentType",
		"Responsibility",
		"BuildTaskContextProfile",
	}, "task profile must include agent-specific sub-agent metadata")

	runner, err := os.ReadFile(filepath.Join(runtimeDir(t), "agent_runner.go"))
	if err != nil {
		t.Fatalf("read agent_runner.go: %v", err)
	}
	runnerSrc := string(runner)
	assertContainsAll(t, runnerSrc, []string{
		"BuildTaskContextProfile",
		"WithProjectContext",
	}, "agent runner must apply filtered ProjectContext to sub-agents and avoid unfiltered WithWorkspacePromptContext injection")
	if strings.Contains(runnerSrc, "WithWorkspacePromptContext(workspaceDir)") && !strings.Contains(runnerSrc, "WithProjectContext") {
		t.Fatalf("agent_runner.go still appears to inject unfiltered workspace context into sub-agents")
	}
}

// TestPromptContextFilterContract_ReportsAccurateStats verifies the behavior covered by prompt
// context filter contract reports accurate stats.
func TestPromptContextFilterContract_ReportsAccurateStats(t *testing.T) {
	src := readRuntimeSourceForPromptFilterContract(t)
	assertContainsAll(t, src, []string{
		"PromptContextFilterStats",
		"OriginalChars",
		"FilteredChars",
		"RemovedChars",
		"IncludedSections",
		"OmittedSections",
	}, "filter stats must report original/filtered/removed chars plus included/omitted sections")
}

// readRuntimeSourceForPromptFilterContract implements the read runtime source for prompt
// filter contract operation.
func readRuntimeSourceForPromptFilterContract(t *testing.T) string {
	t.Helper()
	path := filepath.Join(runtimeDir(t), "prompt_context_filter.go")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s is missing; implement Phase 9 first-PR filter API and behavior: %v", path, err)
	}
	return string(data)
}

// runtimeDir implements the runtime dir operation.
func runtimeDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get wd: %v", err)
	}
	return wd
}

// assertContainsAll implements the assert contains all operation.
func assertContainsAll(t *testing.T, haystack string, needles []string, context string) {
	t.Helper()
	for _, needle := range needles {
		if !strings.Contains(haystack, needle) {
			t.Fatalf("%s: missing %q", context, needle)
		}
	}
}
