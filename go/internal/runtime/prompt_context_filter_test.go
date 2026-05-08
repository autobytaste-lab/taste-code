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

func TestPromptContextFilterContract_FiltersUnrelatedGitStatus(t *testing.T) {
	src := readRuntimeSourceForPromptFilterContract(t)
	assertContainsAll(t, src, []string{
		"filterGitStatusByTask",
		"GitStatus",
		"RelevantPaths",
	}, "first PR must filter git status lines by task-relevant paths and track relevant paths")
}

func TestPromptContextFilterContract_FiltersGitDiffByRelevantPath(t *testing.T) {
	src := readRuntimeSourceForPromptFilterContract(t)
	assertContainsAll(t, src, []string{
		"readTaskScopedGitDiff",
		"--",
		"git diff",
	}, "first PR must scope git diff commands to relevant paths instead of always injecting global diff")
}

func TestPromptContextFilterContract_FallsBackSafelyWithNoTaskSignals(t *testing.T) {
	src := readRuntimeSourceForPromptFilterContract(t)
	assertContainsAll(t, src, []string{
		"TaskContextProfile",
		"Paths",
		"fallback",
	}, "filter must detect weak/no task signals and fall back to a safe broader summary/context mode")
}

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

func readRuntimeSourceForPromptFilterContract(t *testing.T) string {
	t.Helper()
	path := filepath.Join(runtimeDir(t), "prompt_context_filter.go")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s is missing; implement Phase 9 first-PR filter API and behavior: %v", path, err)
	}
	return string(data)
}

func runtimeDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get wd: %v", err)
	}
	return wd
}

func assertContainsAll(t *testing.T, haystack string, needles []string, context string) {
	t.Helper()
	for _, needle := range needles {
		if !strings.Contains(haystack, needle) {
			t.Fatalf("%s: missing %q", context, needle)
		}
	}
}
