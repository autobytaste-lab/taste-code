# Optimize Prompt Builder Preprocessing Plan

## Goal

Reduce prompt/context-window usage by filtering unrelated context before building prompts for each task or sub-agent, while preserving task quality by keeping mandatory instructions, relevant workspace state, relevant files, and enough discovery guidance.

## Current Observations

Relevant implementation points:

- `go/internal/runtime/prompt_builder.go`
  - Builds global runtime system prompt.
  - Injects environment context, project context, git status, git diff snapshot, recent commits, instruction files, and config JSON.
  - Has simple hard truncation constants: `maxInstructionFileChars`, `maxTotalInstructionChars`, and `maxGitDiffChars`.
- `go/internal/tools/agent.go`
  - `ExecuteAgent` creates `AgentJob`.
  - `buildAgentSystemPrompt` currently loads `.tastecode/instructions.md` and generic sub-agent instructions.
  - Sub-agent prompt receives the full delegated `input.Prompt`.
  - No task-specific context pruning is applied before launching the sub-agent.
- `go/internal/runtime/agent_runner.go`
  - Runs sub-agent with `job.Prompt`, `job.SystemPrompt`, and `WithWorkspacePromptContext(workspaceDir)`.
  - This is a good integration point for task-scoped prompt context.

## Phase 1: Define Context Types and Safety Rules

Introduce a structured context preprocessing layer before rendering prompt text.

Suggested file:

```text
go/internal/runtime/prompt_context_filter.go
```

Define context categories:

```go
type PromptContextKind string

const (
    ContextMandatoryInstruction PromptContextKind = "mandatory_instruction"
    ContextTaskInstruction      PromptContextKind = "task_instruction"
    ContextWorkspaceInfo        PromptContextKind = "workspace_info"
    ContextGitStatus            PromptContextKind = "git_status"
    ContextGitDiff              PromptContextKind = "git_diff"
    ContextRecentCommits        PromptContextKind = "recent_commits"
    ContextConfig               PromptContextKind = "config"
    ContextFileTree             PromptContextKind = "file_tree"
    ContextRecentFiles          PromptContextKind = "recent_files"
)
```

Define filtering policy:

```go
type PromptContextFilterPolicy struct {
    Mode string // "off", "conservative", "balanced", "aggressive"

    MaxTotalChars       int
    MaxInstructionChars int
    MaxGitDiffChars     int
    MaxGitStatusChars   int
    MaxConfigChars      int

    KeepMandatoryInstructions bool
    KeepSecurityInstructions  bool
    KeepPathGuidance          bool
    KeepRelevantGitDiffOnly   bool
    KeepRelevantStatusOnly    bool
}
```

Default should be conservative.

Safety rule: always keep system safety/tool-use instructions, user/developer instruction hierarchy, workspace path guidance, explicit task prompt, relevant durable project instructions, relevant changed files for implementation/debug tasks, and enough discovery guidance when relevance is uncertain.

## Phase 2: Extract Task Signals

Add a task analysis step that detects what the current task is about.

```go
type TaskContextProfile struct {
    RawPrompt       string
    Description     string
    Responsibility  string
    SubagentType    string

    Keywords        []string
    Paths           []string
    Extensions      []string
    Packages        []string
    Symbols         []string
    TaskKind        string // "plan", "implement", "debug", "review", "test", "docs", "research"
}
```

Signal extraction should use deterministic parsing first:

- Extract file paths such as `go/internal/runtime/prompt_builder.go`, `clients/flutter/...`, and `.planning/...`.
- Extract extensions such as `.go`, `.dart`, `.py`, and `.md`.
- Extract package/folder hints such as `runtime`, `tools`, `prompt`, `agent`, and `tui`.
- Extract task kind from `Responsibility`, `SubagentType`, and prompt verbs like `fix`, `debug`, `implement`, `test`, `plan`, `review`, and `document`.

Example for this task:

```text
optimize prompt builder pre processing remove unrelated context each task reduce context window
```

Expected profile:

```text
TaskKind: plan/architecture
Keywords: prompt, builder, preprocessing, context, task, context window
Relevant dirs:
- go/internal/runtime
- go/internal/prompt
- go/internal/tools
Relevant files:
- go/internal/runtime/prompt_builder.go
- go/internal/prompt/builder.go
- go/internal/tools/agent.go
- go/internal/runtime/agent_runner.go
```

## Phase 3: Filter Git Status and Git Diff by Relevance

Current `readGitDiff` includes staged and unstaged changes globally, capped by raw character count. This may include unrelated changes.

Add relevant-path filtering:

```go
func filterGitStatusByTask(status string, profile TaskContextProfile) string
```

Keep lines if they mention a relevant path, mention a directory matching task keywords, the task profile has no path hints and status is small, or the file is currently modified and likely related to prompt/runtime code.

Add git diff filtering. Instead of always running full diff commands, prefer path-scoped diff when profile contains relevant paths:

```bash
git diff -- go/internal/runtime go/internal/prompt go/internal/tools
git diff --cached -- go/internal/runtime go/internal/prompt go/internal/tools
```

If no path signal exists:

1. Include diff stat only.
2. Include full diff only when small.
3. Otherwise include changed file list and ask the model to inspect relevant files.

New function:

```go
func readTaskScopedGitDiff(cwd string, profile TaskContextProfile, policy PromptContextFilterPolicy) *string
```

Quality preservation rule:

- For `review`, `debug`, or `implement`, include relevant diff hunks.
- For `plan`, include diff stat, changed file names, and maybe short snippets only for files matching profile.

## Phase 4: Filter Instruction Files Intelligently

Current behavior dedupes and truncates instruction files, but does not filter them by task.

Add instruction section scoring by mandatory keywords, task keyword overlap, directory scope overlap, and specific model/tool guidance.

Always include:

- Root `CLAUDE.md` or `.tastecode/instructions.md` summary.
- Any lines containing mandatory language.
- Any section matching task keywords.

Omit or summarize:

- Unrelated frontend guidance for backend-only task.
- Deployment instructions for local code changes.
- Long historical notes.
- Large examples not referenced by the task.

Suggested filtered file type:

```go
type FilteredContextFile struct {
    Path          string
    IncludedText  string
    OmittedReason string
    OriginalChars int
    IncludedChars int
}
```

Prompt output should include an audit line:

```text
Instruction context filtered: 4 files scanned, 2 included, 7,900 chars removed.
```

## Phase 5: Add Task-Scoped Prompt Builder API

Avoid breaking current behavior. Add optional APIs:

```go
func DiscoverProjectContextForTask(
    cwd string,
    currentDate string,
    profile TaskContextProfile,
    policy PromptContextFilterPolicy,
) *ProjectContext
```

or preferably:

```go
func FilterProjectContext(
    pc *ProjectContext,
    profile TaskContextProfile,
    policy PromptContextFilterPolicy,
) *ProjectContext
```

Preferred approach:

1. Keep discovery unchanged.
2. Add filtering as a separate step.

```go
pc := DiscoverProjectContext(cwd, currentDate)
pc = FilterProjectContext(pc, profile, policy)
```

This is easier to test and safer.

## Phase 6: Integrate with Agent Tasks

Sub-agents are the main place where unrelated context can be removed per task.

Integration point:

```go
runRuntimeBackedAgentWithClient(...)
```

Before constructing the runtime, build task-scoped context:

```go
profile := BuildTaskContextProfile(
    job.Prompt,
    job.Manifest.Description,
    ptrValue(job.Manifest.Responsibility),
    ptrValue(job.Manifest.SubagentType),
)

policy := PromptContextFilterPolicyFromConfig(cfg)

filteredContext := DiscoverProjectContextForTask(
    workspaceDir,
    currentDate,
    profile,
    policy,
)
```

Then use a task-scoped system prompt instead of generic full context.

Avoid double-injecting context through `WithWorkspacePromptContext(workspaceDir)`. If it always loads global context, either add `WithProjectContext(filteredContext)`, add `WithWorkspacePromptContextPolicy(...)`, or disable global context for sub-agents and pass filtered system prompt explicitly.

## Phase 7: Config Flags

Add runtime config options, for example:

```json
{
  "feature": {
    "prompt_context_filter": {
      "enabled": true,
      "mode": "balanced",
      "max_total_chars": 18000,
      "max_git_diff_chars": 5000,
      "max_instruction_chars": 8000,
      "include_filter_stats": true
    }
  }
}
```

Default behavior:

- Main interactive assistant: conservative filtering or off.
- Sub-agents: balanced filtering on.
- Planning/research agents: smaller diff budget.
- Implementation/debug agents: larger relevant diff budget.

## Phase 8: Add Context Budgeting

Move from scattered constants to a unified budget.

```go
type PromptContextBudget struct {
    TotalChars       int
    MandatoryChars   int
    InstructionChars int
    GitChars         int
    WorkspaceChars   int
    ConfigChars      int
}
```

Suggested default sub-agent budget:

- Mandatory/system instructions: unlimited/minimally compressed.
- Task prompt: always included.
- Project instructions: 6k chars.
- Git status/diff: 5k chars.
- Workspace metadata: 2k chars.
- Config: 2k chars.
- Filter stats: 500 chars.

Priority order:

1. Mandatory system instructions.
2. User task prompt.
3. Relevant instruction excerpts.
4. Relevant changed files/status.
5. Relevant diff hunks.
6. Workspace path guidance.
7. Config excerpt.
8. Recent commits only if useful.
9. Broad recent files/tree only if task has weak signals.

## Phase 9: Add Tests

Add:

```text
go/internal/runtime/prompt_context_filter_test.go
```

Test cases:

1. Keeps mandatory instructions.
2. Filters unrelated git status.
3. Filters git diff by relevant path.
4. Falls back safely when no task signals.
5. Extracts relevant instruction file sections.
6. Applies agent-specific filtering.
7. Reports accurate stats.

Existing tests likely to update:

```text
go/internal/runtime/prompt_builder_test.go
go/internal/tools/agent_test.go
go/internal/runtime/agent_runner_test.go
go/internal/prompt/builder_test.go
```

## Phase 10: Add Observability

Add prompt filtering stats to logs or manifest.

```go
type PromptContextFilterStats struct {
    OriginalChars       int
    FilteredChars       int
    RemovedChars        int
    IncludedSections    []string
    OmittedSections     []string
    RelevantPaths       []string
    Mode                string
}
```

Sub-agent manifest addition:

```go
PromptContextStats *PromptContextFilterStats `json:"prompt_context_stats,omitempty"`
```

This helps diagnose if a sub-agent failed because too much context was removed.

## Recommended Initial Rollout

1. Conservative filtering only for sub-agents.
2. Filter git diff/status by task path.
3. Add instruction section extraction after git filtering is stable.
4. Enable config flag.
5. Measure quality with prompt size before/after, omitted sections, task success rate, test pass rate, and fallback/tool-read frequency.

## Acceptance Criteria

The implementation is successful if:

1. Sub-agent prompt context size is reduced by at least 30–60% on large repos.
2. Mandatory instructions are never removed.
3. Task-relevant git changes are preserved.
4. Unrelated modified files are omitted or summarized.
5. Existing prompt builder tests continue passing.
6. New filtering tests verify no loss of critical context.
7. Prompt filtering can be disabled by config.
8. Filter stats make it clear what was removed.

## Suggested File Changes

```text
go/internal/runtime/prompt_context_filter.go          # new
go/internal/runtime/prompt_context_filter_test.go     # new
go/internal/runtime/prompt_builder.go                 # integrate filtered ProjectContext
go/internal/runtime/agent_runner.go                   # use task-scoped context for sub-agents
go/internal/tools/agent.go                            # optional manifest stats field
go/internal/config/types.go                           # optional config settings
go/internal/config/config_test.go                     # config tests
```

## High-Level Algorithm

```go
func BuildTaskScopedPromptContext(cwd string, task string, metadata AgentMetadata) *ProjectContext {
    profile := AnalyzeTask(task, metadata)

    pc := DiscoverProjectContext(cwd, currentDate)

    policy := LoadPromptContextFilterPolicy(cwd)

    filtered := FilterProjectContext(pc, profile, policy)

    return filtered
}
```

Filtering logic:

```go
func FilterProjectContext(
    pc *ProjectContext,
    profile TaskContextProfile,
    policy PromptContextFilterPolicy,
) *ProjectContext {
    keep mandatory instructions
    extract relevant instruction sections
    filter git status by relevant paths
    filter git diff by relevant paths
    summarize recent commits unless task asks about history
    trim config to relevant keys
    include stats
    return filtered context
}
```

## Main Risk

The main risk is removing context that appears unrelated but contains hidden requirements.

Mitigation:

- Use conservative filtering first.
- Never drop mandatory instruction lines.
- Prefer summarization over deletion.
- Keep filter stats visible.
- Fall back to broader context when relevance confidence is low.
- Allow disabling with config/env var:

```bash
TASTECODE_PROMPT_CONTEXT_FILTER=off
```

## Recommended First PR Scope

For the first implementation, keep it small:

1. Add task profile extraction.
2. Add git status/diff path filtering.
3. Add filter stats.
4. Apply only to sub-agents.
5. Add unit tests.

Defer instruction section extraction and config filtering to a second PR.
