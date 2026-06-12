# Team Agent Default Provider Inheritance Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make blank `team_create`, roadmap team, autonomous, and automation agent lanes inherit the workspace `defaultProvider` before model routing while preserving explicit lane providers.

**Architecture:** Add one focused helper in the team launch path that loads workspace config, copies `FeatureConfig.DefaultProvider` into `teamAgentLaunch.Provider` only when the lane has no provider, and returns non-fatal warnings. Call it immediately before `resolveTeamAgentRoute` so the model router sees the inherited provider as an explicit provider constraint; autonomous and automation inherit this through their existing delegation to `team_create`.

**Tech Stack:** Go runtime builtins, `internal/config`, `internal/runtime/modelrouting`, `internal/tools` agent manifests, standard `testing` package.

---

## File Structure

- Modify `go/internal/runtime/handler_builtins.go`
  - Owns `teamAgentLaunch`, `handleTeamCreateBuiltin`, `resolveTeamAgentRoute`, and route application.
  - Add `inheritTeamLaunchDefaultProvider(launch teamAgentLaunch) (teamAgentLaunch, []string)` near `resolveTeamAgentRoute`.
  - Call the helper inside the launch loop immediately before constructing `tools.AgentInput` and calling `resolveTeamAgentRoute`.
- Modify `go/internal/runtime/team_status_test.go`
  - Add direct `team_create` tests for blank-provider inheritance, explicit-provider precedence, no-default current behavior, and roadmap-derived workspace inheritance.
  - Reuse `tools.InstallAgentJobRunner` to capture manifests without network calls.
- Modify `go/internal/runtime/autonomous_test.go`
  - Add autonomous inheritance tests for blank lanes and top-level provider precedence.
  - Reuse the existing autonomous test style and deterministic agent job runner hook.
- Modify `go/internal/runtime/automation_test.go`
  - Add automation inheritance coverage only if direct team and autonomous tests do not exercise roadmap delegation enough after implementation. The direct roadmap-derived `team_create` test can satisfy the automation-through-team-create requirement because automation builds task maps that ultimately use the same `team_create` path.

---

### Task 1: Direct Team Create Inheritance Test

**Files:**
- Modify: `go/internal/runtime/team_status_test.go`

- [ ] **Step 1: Add test helper functions**

Add these helpers near the existing test helpers in `go/internal/runtime/team_status_test.go`, after `writeAgentManifestForTeamTest`:

```go
func writeTeamProviderSettings(t *testing.T, workspaceDir, provider string) {
	t.Helper()
	settingsDir := filepath.Join(workspaceDir, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := fmt.Sprintf(`{"defaultProvider":%q}`, provider)
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
}

func resetTeamCreateTestRegistries(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
}
```

These helpers rely on imports already present in `team_status_test.go`: `fmt`, `os`, `path/filepath`, `testing`, `taskregistry`, and `tools`.

- [ ] **Step 2: Add a failing blank-provider inheritance test**

Add this test to `go/internal/runtime/team_status_test.go` after `TestTeamListReturnsAggregatedTeamSnapshots`:

```go
func TestTeamCreateBlankLaneInheritsWorkspaceDefaultProvider(t *testing.T) {
	resetTeamCreateTestRegistries(t)
	workspaceDir := t.TempDir()
	writeTeamProviderSettings(t, workspaceDir, "openai")
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleTeamCreateBuiltin(fmt.Sprintf(`{
		"name":"default provider team",
		"tasks":[{
			"name":"blank-lane",
			"prompt":"inspect provider inheritance",
			"workspace_dir":%q,
			"isolate_workspace":false
		}]
	}`, workspaceDir))
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	if !strings.Contains(raw, `"provider":"openai"`) {
		t.Fatalf("team_create output should include inherited provider openai: %s", raw)
	}
	select {
	case manifest := <-seen:
		if manifest.Provider == nil || *manifest.Provider != "openai" {
			t.Fatalf("manifest provider = %v, want openai", manifest.Provider)
		}
		if manifest.Model != nil {
			t.Fatalf("provider inheritance must not copy default model, got %q", *manifest.Model)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for team lane launch")
	}
}
```

Add `time` to the import list if it is not already present in `team_status_test.go`:

```go
import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)
```

- [ ] **Step 3: Run the failing test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run TestTeamCreateBlankLaneInheritsWorkspaceDefaultProvider -count=1
```

Expected before implementation: FAIL because the captured manifest provider is nil or the output lacks `"provider":"openai"`.

- [ ] **Step 4: Commit the failing test**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/runtime/team_status_test.go && git commit -m "test: cover team default provider inheritance"
```

---

### Task 2: Implement Provider Inheritance Helper

**Files:**
- Modify: `go/internal/runtime/handler_builtins.go`

- [ ] **Step 1: Add `inheritTeamLaunchDefaultProvider` helper**

Add this function in `go/internal/runtime/handler_builtins.go` immediately before `resolveTeamAgentRoute`:

```go
func inheritTeamLaunchDefaultProvider(launch teamAgentLaunch) (teamAgentLaunch, []string) {
	if strings.TrimSpace(launch.Provider) != "" {
		return launch, nil
	}
	workspaceDir := strings.TrimSpace(launch.WorkspaceDir)
	if workspaceDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return launch, []string{fmt.Sprintf("task %s provider inheritance skipped: get cwd: %v", launch.TaskID, err)}
		}
		workspaceDir = cwd
	}
	cfg, err := config.LoadFromDir(workspaceDir)
	if err != nil {
		return launch, []string{fmt.Sprintf("task %s provider inheritance skipped: load config: %v", launch.TaskID, err)}
	}
	if cfg == nil || cfg.FeatureConfig.DefaultProvider == nil {
		return launch, nil
	}
	provider := strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider)
	if provider == "" {
		return launch, nil
	}
	launch.Provider = provider
	return launch, nil
}
```

The helper uses packages already imported by `handler_builtins.go`: `fmt`, `os`, `strings`, and `internal/config`.

- [ ] **Step 2: Call the helper before agent input and route resolution**

In `handleTeamCreateBuiltin`, locate this loop:

```go
for _, launch := range launches {
	description := strings.TrimSpace(launch.Description)
	if description == "" {
		description = launch.Prompt
	}
```

Replace it with:

```go
for _, launch := range launches {
	var inheritanceWarnings []string
	launch, inheritanceWarnings = inheritTeamLaunchDefaultProvider(launch)
	warnings = append(warnings, inheritanceWarnings...)
	description := strings.TrimSpace(launch.Description)
	if description == "" {
		description = launch.Prompt
	}
```

This placement ensures:
- `agentInput.Provider` is set for inherited providers before `tools.ExecuteAgent`.
- `resolveTeamAgentRoute(launch)` sees the inherited provider as `Explicit.Provider`.
- Warnings are included in the existing `warnings` response field.

- [ ] **Step 3: Run the direct inheritance test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run TestTeamCreateBlankLaneInheritsWorkspaceDefaultProvider -count=1
```

Expected: PASS.

- [ ] **Step 4: Commit implementation**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/runtime/handler_builtins.go && git commit -m "feat: inherit default provider for team lanes"
```

---

### Task 3: Team Provider Precedence and No-Default Tests

**Files:**
- Modify: `go/internal/runtime/team_status_test.go`

- [ ] **Step 1: Add explicit-provider precedence test**

Add this test after `TestTeamCreateBlankLaneInheritsWorkspaceDefaultProvider`:

```go
func TestTeamCreateExplicitLaneProviderWinsOverWorkspaceDefault(t *testing.T) {
	resetTeamCreateTestRegistries(t)
	workspaceDir := t.TempDir()
	writeTeamProviderSettings(t, workspaceDir, "openai")
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleTeamCreateBuiltin(fmt.Sprintf(`{
		"name":"explicit provider team",
		"tasks":[{
			"name":"explicit-lane",
			"prompt":"inspect explicit provider precedence",
			"workspace_dir":%q,
			"provider":"anthropic",
			"isolate_workspace":false
		}]
	}`, workspaceDir))
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	if !strings.Contains(raw, `"provider":"anthropic"`) {
		t.Fatalf("team_create output should preserve explicit provider anthropic: %s", raw)
	}
	select {
	case manifest := <-seen:
		if manifest.Provider == nil || *manifest.Provider != "anthropic" {
			t.Fatalf("manifest provider = %v, want anthropic", manifest.Provider)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for team lane launch")
	}
}
```

- [ ] **Step 2: Add no-default-provider behavior test**

Add this test after the explicit-provider test:

```go
func TestTeamCreateWithoutWorkspaceDefaultProviderKeepsBlankProvider(t *testing.T) {
	resetTeamCreateTestRegistries(t)
	workspaceDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspaceDir, ".tastecode"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspaceDir, ".tastecode", "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleTeamCreateBuiltin(fmt.Sprintf(`{
		"name":"blank provider team",
		"tasks":[{
			"name":"blank-lane",
			"prompt":"inspect no default provider behavior",
			"workspace_dir":%q,
			"isolate_workspace":false
		}]
	}`, workspaceDir))
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	if strings.Contains(raw, `"provider":"`) {
		t.Fatalf("team_create output should not inject provider when no defaultProvider exists: %s", raw)
	}
	select {
	case manifest := <-seen:
		if manifest.Provider != nil {
			t.Fatalf("manifest provider = %q, want nil", *manifest.Provider)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for team lane launch")
	}
}
```

- [ ] **Step 3: Run focused team tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestTeamCreate(BlankLaneInheritsWorkspaceDefaultProvider|ExplicitLaneProviderWinsOverWorkspaceDefault|WithoutWorkspaceDefaultProviderKeepsBlankProvider)' -count=1
```

Expected: PASS.

- [ ] **Step 4: Commit precedence tests**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/runtime/team_status_test.go && git commit -m "test: cover team provider inheritance precedence"
```

---

### Task 4: Roadmap-Derived Team Inheritance Test

**Files:**
- Modify: `go/internal/runtime/team_status_test.go`

- [ ] **Step 1: Add roadmap-derived team test**

Add this test after `TestTeamCreateWithoutWorkspaceDefaultProviderKeepsBlankProvider`:

```go
func TestTeamCreatePlanningLaunchInheritsWorkspaceDefaultProvider(t *testing.T) {
	resetTeamCreateTestRegistries(t)
	workspaceDir := t.TempDir()
	writeTeamProviderSettings(t, workspaceDir, "openai")
	planningDir := filepath.Join(workspaceDir, ".planning")
	if err := os.MkdirAll(planningDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(planningDir, "ROADMAP.md"), []byte(`# Roadmap

## Phase 1: Implement provider inheritance

Build the lane provider inheritance feature.
`), 0o644); err != nil {
		t.Fatal(err)
	}
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleTeamCreateBuiltin(fmt.Sprintf(`{"cwd":%q,"phase":"1"}`, workspaceDir))
	if err != nil {
		t.Fatalf("team_create planning failed: %v", err)
	}
	if !strings.Contains(raw, `"provider":"openai"`) {
		t.Fatalf("planning team_create output should include inherited provider openai: %s", raw)
	}
	select {
	case manifest := <-seen:
		if manifest.Provider == nil || *manifest.Provider != "openai" {
			t.Fatalf("manifest provider = %v, want openai", manifest.Provider)
		}
		if manifest.WorkspaceDir == nil || *manifest.WorkspaceDir != workspaceDir {
			t.Fatalf("manifest workspace_dir = %v, want %s", manifest.WorkspaceDir, workspaceDir)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for planning team lane launch")
	}
}
```

- [ ] **Step 2: Run the roadmap-derived test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run TestTeamCreatePlanningLaunchInheritsWorkspaceDefaultProvider -count=1
```

Expected: PASS.

- [ ] **Step 3: Commit roadmap test**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/runtime/team_status_test.go && git commit -m "test: cover planning team provider inheritance"
```

---

### Task 5: Autonomous Inheritance and Top-Level Provider Precedence Tests

**Files:**
- Modify: `go/internal/runtime/autonomous_test.go`

- [ ] **Step 1: Add imports for filesystem helpers**

Update the import block in `go/internal/runtime/autonomous_test.go` to include `fmt`, `os`, and `path/filepath`:

```go
import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)
```

- [ ] **Step 2: Add autonomous provider settings helper**

Add this helper after imports in `go/internal/runtime/autonomous_test.go`:

```go
func writeAutonomousProviderSettings(t *testing.T, workspaceDir, provider string) {
	t.Helper()
	settingsDir := filepath.Join(workspaceDir, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := fmt.Sprintf(`{"defaultProvider":%q}`, provider)
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
}
```

- [ ] **Step 3: Add blank autonomous lane inheritance test**

Add this test after `TestAutonomousLanesCarryProviderRouting`:

```go
func TestAutonomousBlankLaneInheritsWorkspaceDefaultProvider(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	workspaceDir := t.TempDir()
	writeAutonomousProviderSettings(t, workspaceDir, "openai")
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleAutonomousBuiltin(fmt.Sprintf(`{
		"objective":"ship inherited provider lane",
		"cwd":%q,
		"lanes":[{"name":"blank-provider-lane","prompt":"inspect provider inheritance"}]
	}`, workspaceDir))
	if err != nil {
		t.Fatalf("start autonomous: %v", err)
	}
	if !strings.Contains(raw, `"provider":"openai"`) {
		t.Fatalf("autonomous output should expose inherited provider: %s", raw)
	}
	select {
	case manifest := <-seen:
		if manifest.Provider == nil || *manifest.Provider != "openai" {
			t.Fatalf("provider = %v, want openai", manifest.Provider)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for autonomous lane launch")
	}
}
```

- [ ] **Step 4: Add top-level autonomous provider precedence test**

Add this test after the blank-lane autonomous test:

```go
func TestAutonomousTopLevelProviderWinsOverWorkspaceDefault(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	workspaceDir := t.TempDir()
	writeAutonomousProviderSettings(t, workspaceDir, "openai")
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleAutonomousBuiltin(fmt.Sprintf(`{
		"objective":"ship top-level provider lane",
		"cwd":%q,
		"provider":"anthropic",
		"lanes":[{"name":"top-level-provider-lane","prompt":"inspect provider precedence"}]
	}`, workspaceDir))
	if err != nil {
		t.Fatalf("start autonomous: %v", err)
	}
	if !strings.Contains(raw, `"provider":"anthropic"`) {
		t.Fatalf("autonomous output should expose top-level provider: %s", raw)
	}
	select {
	case manifest := <-seen:
		if manifest.Provider == nil || *manifest.Provider != "anthropic" {
			t.Fatalf("provider = %v, want anthropic", manifest.Provider)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for autonomous lane launch")
	}
}
```

- [ ] **Step 5: Run autonomous provider tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestAutonomous(BlankLaneInheritsWorkspaceDefaultProvider|TopLevelProviderWinsOverWorkspaceDefault|LanesCarryProviderRouting)' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit autonomous tests**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/runtime/autonomous_test.go && git commit -m "test: cover autonomous provider inheritance"
```

---

### Task 6: Full Runtime Verification and Cleanup

**Files:**
- Verify: `go/internal/runtime/handler_builtins.go`
- Verify: `go/internal/runtime/team_status_test.go`
- Verify: `go/internal/runtime/autonomous_test.go`

- [ ] **Step 1: Run focused runtime tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'Test(TeamCreate|Autonomous)' -count=1
```

Expected: PASS for all `TestTeamCreate...` and `TestAutonomous...` tests.

- [ ] **Step 2: Run broader runtime tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -count=1
```

Expected: PASS.

- [ ] **Step 3: Format changed Go files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && gofmt -w internal/runtime/handler_builtins.go internal/runtime/team_status_test.go internal/runtime/autonomous_test.go
```

Expected: command exits with status 0 and no output.

- [ ] **Step 4: Inspect final diff**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git diff -- go/internal/runtime/handler_builtins.go go/internal/runtime/team_status_test.go go/internal/runtime/autonomous_test.go
```

Expected diff checklist:
- `inheritTeamLaunchDefaultProvider` only fills `launch.Provider` when blank.
- The helper reads only `FeatureConfig.DefaultProvider`; it does not copy model or base URL.
- `handleTeamCreateBuiltin` calls the helper before `resolveTeamAgentRoute`.
- Explicit provider tests assert `anthropic` wins over workspace `openai`.
- No-default test asserts provider remains nil.
- Roadmap and autonomous tests assert inherited provider appears in output and manifest.

- [ ] **Step 5: Commit final cleanup if needed**

If `gofmt` or cleanup changed files after the previous commits, run:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/runtime/handler_builtins.go go/internal/runtime/team_status_test.go go/internal/runtime/autonomous_test.go && git commit -m "chore: format provider inheritance tests"
```

If `git diff --stat` shows no changes, do not create an empty commit.

---

## Acceptance Criteria

- Blank `team_create` lanes with `workspace_dir` pointing at a workspace containing `.tastecode/settings.json` with `defaultProvider` produce agent manifests with that provider.
- Explicit lane `provider` values are preserved and not overwritten by workspace defaults.
- Workspaces without `defaultProvider` keep previous blank-provider behavior.
- Roadmap-derived team lanes inherit from the resolved planning workspace.
- Autonomous blank lanes inherit through `team_create`.
- Top-level autonomous `provider` remains explicit and wins over workspace default provider.
- No implementation copies default model or base URL as part of this inheritance feature.
- `cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -count=1` passes.

---

## Self-Review Notes

- Spec coverage: Tasks 1-4 cover `team_create`, explicit precedence, no-default behavior, and roadmap-derived teams. Task 5 covers autonomous inheritance and top-level autonomous precedence. Automation delegation is covered by the shared `team_create` path and roadmap-derived team coverage, matching the design choice to centralize behavior in `team_create`.
- Placeholder scan: This plan uses concrete file paths, concrete code snippets, exact commands, and expected outputs.
- Type consistency: The plan uses existing types and fields: `teamAgentLaunch.Provider`, `teamAgentLaunch.WorkspaceDir`, `config.LoadFromDir`, `FeatureConfig.DefaultProvider`, `tools.AgentOutput.Provider`, `tools.AgentJob`, `tools.InstallAgentJobRunner`, and `handleTeamCreateBuiltin`.
