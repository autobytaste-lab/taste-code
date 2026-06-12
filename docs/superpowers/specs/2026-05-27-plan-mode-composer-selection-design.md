# Plan Mode Composer Selection Design

Date: 2026-05-27
Status: Approved design

## Summary

TasteCode should add **Plan Mode** as a first-class composer chat mode alongside AutoByTaste, Plugin MCP, and MCP Connect. Plan Mode is a planning-safe mode: it can inspect project context, search files, read relevant code, compact long planning context, and save Markdown planning artifacts, but it cannot change implementation files or run destructive actions.

The mode gives users a safe way to ask TasteCode to understand a codebase deeply and produce plans/specs before implementation starts.

## Goals

- Add Plan as a selectable composer mode.
- Persist Plan Mode in active chat/session state.
- Send `mode: "plan"` with chat requests.
- Enforce a runtime tool policy for planning-safe behavior.
- Allow read/search/explore tools for detailed context gathering.
- Allow narrowly scoped `.md` plan/spec artifact writes.
- Block code edits, dependency changes, destructive commands, commits, plugin generation, and unknown write-capable tools.
- Support safe context compaction for long planning sessions.
- Produce structured planning outputs with clear implementation handoff.

## Non-goals

- Plan Mode does not implement the plan.
- Plan Mode does not edit app/source/test/config files.
- Plan Mode does not auto-run implementation agents.
- Plan Mode does not grant arbitrary shell access.
- Plan Mode does not commit generated plans to git automatically.

## User Experience

Plan Mode appears in the composer mode selector with the other modes.

Suggested label and description:

- Label: `Plan`
- Description: `Read, search, and save Markdown plans without changing code`
- Composer hint: `Plan Mode can inspect your project and save Markdown plans, but it will not edit implementation files.`

When Plan Mode is active, each user message is handled as planning work. The assistant may inspect project context and produce a plan, spec outline, or clarification question. The mode remains active until the user selects another mode.

Typical assistant output should include:

- goal summary
- relevant context found
- proposed approach
- implementation steps
- risks and decisions
- test strategy
- optional saved plan/spec path
- handoff guidance, such as switching to an implementation mode to apply changes

## Architecture

Plan Mode should be a first-class mode value rather than only prompt text.

Suggested mode model:

```text
normal
AutoByTaste
pluginMcp
mcpConnect
plan
```

Flutter stores the selected mode in active chat state. Chat requests include structured metadata:

```json
{
  "mode": "plan"
}
```

The runtime handles Plan Mode with two layers.

### Instruction layer

The request builder adds planning instructions:

- gather enough context before finalizing a plan
- use search/read/explore tools when context is missing
- ask clarifying questions when requirements are ambiguous
- produce structured implementation plans/specs
- do not claim implementation changes were made
- do not edit implementation files
- only save Markdown planning artifacts in approved locations

### Tool-policy layer

The runtime enforces allowed and blocked tools independently of prompt text. This is the safety boundary. If a tool is not known to be planning-safe, Plan Mode blocks it by default.

Mode state should be preserved in chat history so reopened sessions can restore Plan Mode and prior messages can optionally indicate they were produced under Plan Mode.

## Tool Policy

Plan Mode uses an allowlist with one narrow write exception.

### Allowed read/context actions

Plan Mode may use tools that inspect existing state:

- code search: `rg`, `grep_search`, `glob_search`
- file inspection: `read_file`
- repository/context exploration: `codebase_explore`
- safe git inspection: status, diff, log, when mediated by specific safe commands
- documentation and skill lookup when read-only
- read-only MCP/search tools when their metadata explicitly declares read-only behavior

### Planning artifact write exception

Plan Mode may create or update Markdown planning artifacts only when all constraints pass.

Allowed paths should be restricted to approved planning directories, such as:

```text
docs/AutoByTaste/specs/
docs/plans/
.planning/
```

Recommended defaults:

```text
docs/AutoByTaste/specs/YYYY-MM-DD-<topic>-design.md
.planning/YYYY-MM-DD-<topic>-plan.md
```

Write constraints:

- file extension must be `.md`
- path must be inside an approved planning/spec directory
- path must remain inside the workspace
- source, test, app asset, generated, dependency, lockfile, and config paths are blocked
- hidden/config files are blocked except explicitly approved planning directories such as `.planning/`
- executable files are blocked
- shell commands must not be used to create the file
- commits are not allowed
- when a target file already exists, Plan Mode should append a new revision section or ask before replacement

This makes Plan Mode planning-safe rather than strictly no-write.

### Blocked actions

Plan Mode must block:

- source-code edits
- test edits
- app asset changes
- generated file edits
- config and lockfile changes
- dependency updates
- package installation
- formatters that write files
- build commands that modify outputs
- test commands that update snapshots or generated artifacts
- destructive shell commands
- git commit, merge, rebase, reset, checkout, branch deletion, and tag mutation
- plugin generation
- team/agent orchestration that may modify worktrees
- MCP tools not explicitly marked read-only or planning-artifact-safe

### Shell policy

The safest MVP is to avoid general shell access in Plan Mode and expose specific read-only repository tools instead.

If shell access is supported, use command classification and allow only known read-only commands such as:

- `git status`
- `git diff`
- `git log`
- `pwd`
- `ls`
- read-only `find`

Block commands containing mutation patterns such as redirects, `rm`, `mv`, `cp`, `sed -i`, package managers, write-capable scripts, build commands, and test commands by default.

## Safe Context Compaction

Plan Mode should include a safe context-window compaction mechanism so long planning sessions preserve useful evidence without carrying unrelated or stale context forever.

### Trigger conditions

Compaction should trigger when:

- estimated prompt size exceeds a configured threshold, such as 70-80% of the provider context window
- many large file reads or search results have accumulated
- the user explicitly asks to compact or summarize context
- the session moves from exploration-heavy planning into final plan generation

### Preserved context

The compacted planning context should keep:

- user goal and latest explicit requirements
- selected mode: `plan`
- planning-safe policy and Markdown artifact write exception
- inspected files and relevance
- important code symbols/components discovered
- relevant snippets or line references
- decisions approved by the user
- open questions
- assumptions
- risks
- proposed implementation steps
- rejected approaches and reasons

### Dropped or compressed context

The compactor should remove or heavily summarize:

- duplicate search results
- unrelated file contents
- repeated assistant explanations
- stale options already rejected
- raw logs no longer needed
- low-signal tool output
- historical messages that do not affect the current plan

### Compaction output

The compacted context should be structured, for example:

```yaml
plan_context_summary:
  mode: plan
  user_goal: ...
  approved_requirements:
    - ...
  inspected_files:
    - path: ...
      relevance: ...
  relevant_findings:
    - ...
  decisions:
    - ...
  open_questions:
    - ...
  proposed_steps:
    - ...
  safety_constraints:
    - planning-safe mode
    - implementation files are read-only
    - Markdown planning artifacts may be saved only in approved directories
```

Most compaction can happen silently. When useful, the assistant may say it compacted planning context to preserve the current goal, findings, decisions, and risks.

If safe compaction cannot preserve enough evidence, Plan Mode should stop and ask the user to narrow scope or confirm continuation with summarized context.

## Data Flow

1. User selects Plan in the composer mode selector.
2. Flutter stores `mode: "plan"` in active chat/session state.
3. User sends a message.
4. Chat request includes `mode: "plan"`.
5. Runtime builds a Plan Mode request with planning instructions, read/context tools, Markdown artifact write policy, and compacted context when needed.
6. Assistant uses allowed tools to gather context.
7. Runtime blocks disallowed tool calls before execution.
8. Assistant returns a structured plan, spec outline, saved Markdown artifact, or clarification question.
9. UI keeps Plan selected until the user changes modes.

## Error Handling

### Blocked edit/write attempt

Return a clear policy error:

```text
Plan Mode is planning-safe. It can save Markdown plans in approved planning directories, but it cannot edit implementation files. Switch to an implementation mode to modify code.
```

The assistant should revise the response into a plan or ask the user to switch modes.

### Invalid Markdown artifact path

If a requested plan path is outside approved directories or not a `.md` file, block it and suggest an approved path.

### Existing Markdown artifact

If the target plan file already exists, ask before replacing it or append a dated revision section.

### Unknown tool safety

Block the tool by default and explain that only explicitly read-only or planning-artifact-safe tools are available in Plan Mode.

### Context too large

Compact planning context. If compaction cannot safely preserve enough evidence, ask the user to narrow scope or confirm continuing with summarized context.

### Missing mode in old sessions

Default to normal/chat mode. Do not infer Plan Mode unless the user selected it.

### Backend unavailable

If the backend does not support Plan Mode, the UI should hide the mode or show a graceful unavailable message.

## Testing

### UI tests

- Plan appears in composer mode selector.
- Selecting Plan persists for the active session.
- Composer hint/description communicates planning-safe behavior.
- Plan remains selected until the user changes modes.

### Request serialization tests

- Chat request includes `mode: "plan"` when Plan is selected.
- Reopened sessions restore Plan Mode when stored.
- Old sessions without a mode default to normal/chat mode.

### Runtime policy tests

- Search/read/explore tools are allowed.
- Markdown files can be written only in approved planning directories.
- Non-Markdown writes are blocked.
- Markdown writes outside approved directories are blocked.
- Source, test, config, generated, lockfile, and asset edits are blocked.
- Destructive shell, package install, git mutation, plugin generation, and unknown MCP tools are blocked.
- Blocked tools return clear Plan Mode policy errors.

### Context compaction tests

- Compaction triggers near threshold.
- Summary preserves goal, requirements, inspected files, decisions, open questions, risks, proposed steps, and safety constraints.
- Duplicate and irrelevant tool output is dropped.
- If compaction cannot safely preserve enough context, runtime asks the user to narrow scope instead of continuing blindly.

## Implementation Phases

### Phase 1: Mode plumbing and UI

- Add Plan to composer selector.
- Persist selected mode in active chat/session state.
- Serialize `mode: "plan"` in chat requests.
- Add user-facing label, description, and composer hint.

### Phase 2: Runtime policy

- Add Plan Mode request instructions.
- Add planning-safe tool policy.
- Allow read/search/explore tools.
- Add scoped Markdown artifact write exception.
- Block disallowed tools by default.
- Add policy errors.

### Phase 3: Context compaction

- Add Plan Mode compaction trigger thresholds.
- Generate structured `plan_context_summary`.
- Preserve decisions, findings, risks, and safety constraints.
- Stop for user confirmation when compaction would lose essential evidence.

### Phase 4: Plan output polish

- Standardize plan/spec response structure.
- Add saved artifact path messaging.
- Add handoff guidance for switching to implementation mode.

## Open Decisions

All product-level decisions for this design are resolved:

- Plan Mode is selected from the composer mode selector.
- Plan Mode is planning-safe, not strictly no-write.
- Plan Mode may save `.md` planning artifacts in approved directories.
- Plan Mode may search/read/explore context.
- Plan Mode uses safe context compaction for long sessions.
- Plan Mode blocks implementation edits and destructive actions.
