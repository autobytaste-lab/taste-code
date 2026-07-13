# Inline Subagent MVP Implementation Plan

## 1. Objective

Implement the MVP of an **inline subagent system** for normal chat tasks without creating team agents.

The MVP scope is intentionally small:

1. **Subagent Explorer** — inspects the current request and available context, then identifies relevant files, concepts, risks, and missing information.
2. **Subagent Planner** — turns the Explorer findings into a concrete implementation or action plan.

These inline subagents run inside the current assistant turn as role-based prompt passes. They are not persistent agents, do not create teams, do not create worktrees, and do not run in the background.

Core rule:

> The main assistant remains the only coordinator and tool user. Inline subagents are temporary role-based analysis passes over gathered context.

---

## 2. MVP Scope

### In scope

The MVP implements only two inline roles:

| Role | Purpose |
|---|---|
| Subagent Explorer | Understand the task, map relevant context, identify likely files/components, risks, constraints, and missing information. |
| Subagent Planner | Produce a step-by-step implementation plan based on the Explorer output and user request. |

The MVP supports:

- natural-language requests like “use inline subagents to explore and plan this”
- automatic use of Explorer then Planner for planning-style tasks
- explicit requests for only Explorer or only Planner
- per-subagent model and provider configuration
- shared context packet creation
- structured Explorer output
- structured Planner output
- final synthesized assistant response
- no team creation
- no background agents
- no worktrees or branches

### Out of scope for MVP

The MVP does **not** implement:

- Code Reviewer subagent
- Debugger subagent
- Tester / QA subagent
- Security subagent
- Performance subagent
- persistent subagent memory
- background orchestration
- real parallel execution
- subagents calling tools directly
- subagents editing files directly
- team-agent integration
- subagent-specific tool permissions or credentials

These can be added later after the Explorer + Planner flow is stable.

---

## 3. MVP User Experience

### Example 1: Explore and plan

User:

```text
Use inline subagents to explore and plan how to implement this feature. Do not create a team.
```

Assistant behavior:

1. Confirm inline-only behavior if useful.
2. Gather relevant context using normal assistant tools.
3. Run Subagent Explorer over the request and context.
4. Run Subagent Planner using the request, context, and Explorer findings.
5. Return one synthesized response.

Final response shape:

```text
Inline Explorer + Planner result:

Explorer summary:
- Relevant area: ...
- Likely files: ...
- Missing context: ...
- Main risks: ...

Implementation plan:
1. ...
2. ...
3. ...

Acceptance criteria:
- ...

Recommended next step:
- ...
```

### Example 2: Explorer only

User:

```text
Use an inline explorer subagent to inspect where this feature should go.
```

Assistant returns:

```text
Inline Explorer result:
- Relevant files/components
- Current architecture notes
- Gaps or unknowns
- Recommended planning focus
```

### Example 3: Planner only

User:

```text
Use an inline planner subagent to make an implementation checklist.
```

Assistant returns:

```text
Inline Planner result:
1. ...
2. ...
3. ...

Risks:
- ...

Definition of done:
- ...
```

---

## 4. High-Level Architecture

```text
User request
   ↓
Inline intent detector
   ↓
Role selector
   ↓
Context gatherer
   ↓
Subagent Explorer prompt pass
   ↓
Subagent Planner prompt pass
   ↓
Synthesis formatter
   ↓
Final assistant response
```

The default MVP chain is:

```text
Explorer → Planner → Final synthesis
```

The Planner may depend on Explorer output. The Explorer should not depend on Planner output.

---

## 5. Core Types

### InlineSubagentRole

```ts
type InlineSubagentRole = 'explorer' | 'planner';
```

### InlineSubagentModelConfig

Each inline subagent can use a different model/provider configuration. This is configuration only; it must not imply a persistent agent, team lane, separate workspace, or separate tool permission boundary.

```ts
type InlineSubagentProvider =
  | 'default'
  | 'openai'
  | 'anthropic'
  | 'google'
  | 'local'
  | string;

interface InlineSubagentModelConfig {
  provider?: InlineSubagentProvider;
  model?: string;
  temperature?: number;
  maxOutputTokens?: number;
  reasoningEffort?: 'low' | 'medium' | 'high';
  timeoutMs?: number;
}

type InlineSubagentModelConfigMap = Partial<Record<InlineSubagentRole, InlineSubagentModelConfig>>;
```

Configuration precedence:

1. request-level role override
2. workspace/user inline-subagent config
3. role registry default config
4. assistant runtime default model/provider

If a provider or model is unavailable, the runner should fall back to the assistant runtime default unless strict config mode is enabled.

### InlineSubagentRequest

```ts
interface InlineSubagentRequest {
  userRequest: string;
  roles: InlineSubagentRole[];
  context: InlineContext;
  outputMode: InlineOutputMode;
  maxRoles: number;
  inlineOnly: true;
  modelConfigs?: InlineSubagentModelConfigMap;
  strictModelConfig?: boolean;
}
```

### InlineOutputMode

```ts
type InlineOutputMode = 'summary' | 'roleDetail' | 'plan';
```

### InlineContext

```ts
interface InlineContext {
  conversationSummary?: string;
  selectedFiles?: Array<{
    path: string;
    content: string;
  }>;
  searchResults?: Array<{
    path: string;
    lines?: string;
    reason?: string;
  }>;
  diff?: string;
  logs?: string;
  errorMessage?: string;
  requirements?: string;
  constraints?: string[];
}
```

### ExplorerResult

```ts
interface ExplorerResult {
  role: 'explorer';
  modelConfigUsed?: InlineSubagentModelConfig;
  summary: string;
  relevantAreas: string[];
  likelyFiles: Array<{
    path: string;
    reason: string;
  }>;
  concepts: string[];
  risks: string[];
  missingContext: string[];
  recommendedPlanningFocus: string[];
  confidence: 'low' | 'medium' | 'high';
  rawOutput?: string;
}
```

### PlannerResult

```ts
interface PlannerResult {
  role: 'planner';
  modelConfigUsed?: InlineSubagentModelConfig;
  summary: string;
  implementationSteps: Array<{
    order: number;
    title: string;
    details: string;
    files?: string[];
  }>;
  acceptanceCriteria: string[];
  risks: string[];
  validationSteps: string[];
  recommendedNextStep: string;
  confidence: 'low' | 'medium' | 'high';
  rawOutput?: string;
}
```

### InlineSynthesis

```ts
interface InlineSynthesis {
  summary: string;
  explorer?: ExplorerResult;
  planner?: PlannerResult;
  recommendedNextSteps: string[];
  missingContext: string[];
}
```

---

## 6. Role Registry

Create a small role registry.

```ts
const INLINE_SUBAGENT_ROLES = {
  explorer: {
    id: 'explorer',
    label: 'Subagent Explorer',
    purpose: 'Map task context, likely files, concepts, risks, and missing information.',
    defaultOrder: 1,
    defaultModelConfig: {
      provider: 'default',
      model: undefined,
      temperature: 0.2,
      reasoningEffort: 'medium',
    },
  },
  planner: {
    id: 'planner',
    label: 'Subagent Planner',
    purpose: 'Create a concrete implementation or action plan from the request and Explorer findings.',
    defaultOrder: 2,
    defaultModelConfig: {
      provider: 'default',
      model: undefined,
      temperature: 0.1,
      reasoningEffort: 'high',
    },
  },
} as const;
```

Acceptance criteria:

- registry contains only `explorer` and `planner` for MVP
- each role has a stable id, label, purpose, default order, and default model config
- model/provider config does not include team-agent fields, workspace fields, branch fields, or tool permissions
- no team-agent fields are present

---

## 7. Per-Subagent Model / Provider Configuration

### Goal

Allow Explorer and Planner to use different model/provider settings while preserving inline-only behavior.

Example use cases:

- Explorer uses a fast/cheap model for broad context mapping.
- Planner uses a stronger reasoning model for implementation sequencing.
- Local/private provider is used for Explorer when scanning sensitive context.
- Default assistant model is used when no role-specific config exists.

### Example configuration

```json
{
  "inlineSubagents": {
    "enabled": true,
    "strictModelConfig": false,
    "roles": {
      "explorer": {
        "provider": "openai",
        "model": "gpt-4.1-mini",
        "temperature": 0.2,
        "maxOutputTokens": 1200
      },
      "planner": {
        "provider": "anthropic",
        "model": "claude-sonnet-4",
        "temperature": 0.1,
        "maxOutputTokens": 2000,
        "reasoningEffort": "high"
      }
    }
  }
}
```

### Resolution API

```ts
function resolveInlineSubagentModelConfig(input: {
  role: InlineSubagentRole;
  requestOverrides?: InlineSubagentModelConfigMap;
  workspaceConfig?: InlineSubagentModelConfigMap;
  runtimeDefault: InlineSubagentModelConfig;
  strict?: boolean;
}): InlineSubagentModelConfig;
```

### Validation rules

- Unknown providers are rejected in strict mode.
- Unknown providers fall back to runtime default in non-strict mode.
- Empty model means use the selected provider default.
- Missing provider means use runtime default provider.
- Temperature and token values are clamped to safe runtime limits.
- Provider/model errors are reported as inline-subagent config errors, not team-agent errors.

### Safety rule

Per-subagent provider/model configuration must affect only the prompt completion call for that inline role. It must not create:

- team agents
- background workers
- worktrees
- branches
- independent tool access
- independent credentials beyond normal provider credentials already available to the assistant runtime

## 8. Intent Detection

### Goal

Detect when the user wants inline subagent help and decide whether to run Explorer, Planner, or both.

### Detection examples

Run Explorer + Planner when the user says:

```text
use inline subagents to explore and plan
```

```text
explore and plan this feature
```

```text
use subagent explorer and planner, no team
```

```text
make a plan with inline subagents
```

Run Explorer only when the user says:

```text
use explorer only
```

```text
inspect where this should go
```

```text
map the relevant files first
```

Run Planner only when the user says:

```text
planner only
```

```text
make an implementation checklist
```

```text
turn this into a plan
```

### Suggested API

```ts
interface InlineIntent {
  shouldRunInlineSubagents: boolean;
  roles: InlineSubagentRole[];
  inlineOnly: boolean;
  reason: string;
}

function detectInlineSubagentIntent(userRequest: string): InlineIntent;
```

### Selection rules

```ts
function selectInlineSubagentRoles(userRequest: string): InlineSubagentRole[] {
  const text = userRequest.toLowerCase();

  const wantsExplorer =
    text.includes('explorer') ||
    text.includes('explore') ||
    text.includes('inspect') ||
    text.includes('map');

  const wantsPlanner =
    text.includes('planner') ||
    text.includes('plan') ||
    text.includes('checklist') ||
    text.includes('implementation steps');

  if (wantsExplorer && !wantsPlanner) return ['explorer'];
  if (wantsPlanner && !wantsExplorer) return ['planner'];
  if (wantsExplorer || wantsPlanner) return ['explorer', 'planner'];

  return [];
}
```

### Acceptance criteria

- explicit “explorer” selects Explorer
- explicit “planner” selects Planner
- “explore and plan” selects both
- “inline subagents” with planning intent selects both
- default max role count is 2
- unsupported role names are ignored or reported as future scope

---

## 9. Context Gathering

### Goal

The main assistant gathers useful context before running inline role prompts.

Subagents do **not** call tools directly.

### Context sources

The context packet may include:

- current user request
- relevant prior conversation summary
- selected files
- search results
- git diff
- error messages
- logs
- requirements
- constraints

### MVP context strategy

For MVP, keep context gathering simple:

1. Use the user request as the base context.
2. If code work is requested, search for relevant files.
3. If a specific file is mentioned, read that file.
4. If “current diff” is mentioned, collect git diff.
5. Trim or summarize large files.
6. Pass one shared context packet to Explorer and Planner.

### Context packet format

```text
Task:
<user request>

Known context:
<context summary>

Relevant files or snippets:
<file paths and snippets>

Diff:
<diff if available>

Constraints:
- Inline-only execution.
- Do not create a team.
- Do not create branches or worktrees.
- Subagents cannot call tools.
- Subagents cannot edit files.
```

### Acceptance criteria

- context packet is explicit and bounded
- hidden system/developer instructions are never included
- secrets are not included
- large files are truncated or summarized
- Explorer and Planner receive the same base context
- Planner also receives Explorer output when both roles run

---

## 10. Prompt Templates

### 10.1 Base Inline Subagent Prompt

```text
You are an inline subagent working inside the current assistant turn.

Role:
<ROLE_NAME>

Mission:
<ROLE_MISSION>

Important constraints:
- You are not a persistent agent.
- You must not create a team, branch, worktree, or background task.
- You must not call tools directly.
- You must not edit files directly.
- You must not claim to have inspected anything not provided in context.
- You must stay focused on your role.
- If information is missing, say what is missing.
- Return concise, structured output.

User request:
<USER_REQUEST>

Context:
<CONTEXT>

Output format:
<ROLE_OUTPUT_FORMAT>

Runtime model/provider config for this role:
<MODEL_CONFIG_SUMMARY>
```

---

### 10.2 Subagent Explorer Prompt

```text
You are the inline Subagent Explorer.

Your job is to explore the request and available context before implementation planning.

Focus on:
- what the user is trying to accomplish
- relevant product or technical areas
- likely files, modules, components, or commands involved
- existing patterns that should be respected
- risks, unknowns, and constraints
- missing context needed before implementation

Do not create a plan yet. Your job is exploration and context mapping.

Return:

Explorer summary:
- ...

Relevant areas:
- ...

Likely files/components:
- Path/component:
  Reason:

Important concepts/patterns:
- ...

Risks:
- ...

Missing context:
- ...

Recommended planning focus:
- ...

Confidence: low / medium / high
```

---

### 10.3 Subagent Planner Prompt

```text
You are the inline Subagent Planner.

Your job is to create a concrete implementation or action plan.

Use:
- the user request
- the shared context
- Explorer findings, if provided

Focus on:
- safe implementation order
- files/components likely affected
- dependencies
- risks and mitigations
- validation steps
- definition of done

Return:

Planner summary:
- ...

Implementation steps:
1. Step title
   Details:
   Likely files:

2. Step title
   Details:
   Likely files:

Acceptance criteria:
- ...

Validation steps:
- ...

Risks and mitigations:
- Risk:
  Mitigation:

Recommended next step:
- ...

Confidence: low / medium / high
```

---

## 11. Runner Flow

### Explorer + Planner flow

```ts
async function runInlineExplorerPlanner(input: {
  userRequest: string;
  context: InlineContext;
  outputMode?: InlineOutputMode;
}): Promise<InlineSynthesis> {
  assertInlineOnly();

  const explorerPrompt = buildExplorerPrompt({
    userRequest: input.userRequest,
    context: input.context,
  });

  const explorer = await runInlinePrompt<ExplorerResult>(explorerPrompt);

  const plannerPrompt = buildPlannerPrompt({
    userRequest: input.userRequest,
    context: input.context,
    explorerResult: explorer,
  });

  const planner = await runInlinePrompt<PlannerResult>(plannerPrompt);

  return synthesizeExplorerPlanner({
    userRequest: input.userRequest,
    explorer,
    planner,
    outputMode: input.outputMode ?? 'summary',
  });
}
```

### Role-specific flow

```ts
async function runInlineSubagents(input: InlineSubagentRequest): Promise<InlineSynthesis> {
  assertInlineOnly();

  if (input.roles.length === 1 && input.roles[0] === 'explorer') {
    return runExplorerOnly(input);
  }

  if (input.roles.length === 1 && input.roles[0] === 'planner') {
    return runPlannerOnly(input);
  }

  return runInlineExplorerPlanner(input);
}
```

### Important execution rule

The Explorer should run before the Planner whenever both are selected.

```text
Explorer output becomes part of Planner input.
```

---

## 12. Synthesis Formatter

### Goal

Return one user-facing assistant response that combines Explorer and Planner results.

### Default format

```text
Inline Explorer + Planner result:

Summary:
- ...

Explorer findings:
- Relevant area: ...
- Likely files: ...
- Risks: ...
- Missing context: ...

Plan:
1. ...
2. ...
3. ...

Acceptance criteria:
- ...

Validation:
- ...

Recommended next step:
- ...
```

### Summary mode

Use when the user asks for concise output.

```text
Summary:
- ...

Plan:
1. ...
2. ...
3. ...
```

### Role-detail mode

Use when the user asks to see subagent outputs.

```text
Subagent Explorer:
- ...

Subagent Planner:
- ...
```

### Plan mode

Use when the user mainly wants an implementation checklist.

```text
Implementation plan:
1. ...
2. ...
3. ...

Definition of done:
- ...
```

---

## 13. Safety Rules

### Hard restrictions

Inline subagents must never:

- call `team_create`
- create a team record
- create a worktree
- create a branch
- start background execution
- claim asynchronous execution
- claim persistent state
- call tools directly
- edit files directly

### Runtime guard

Add a guard at the start of the inline workflow.

```ts
function assertInlineOnly() {
  return {
    teamCreationAllowed: false,
    backgroundExecutionAllowed: false,
    worktreeCreationAllowed: false,
    directToolUseBySubagentsAllowed: false,
  };
}
```

### Testing expectations

Tests should verify:

- inline flow does not call team creation code
- inline flow does not create branches
- inline flow does not create worktrees
- subagent prompts include inline-only constraints
- final response does not expose fake agent IDs

---

## 14. File/Module Layout

Use names appropriate to the codebase, but keep the feature isolated.

Suggested structure:

```text
inline_subagents/
  inline_subagent_types.ts
  inline_subagent_roles.ts
  inline_subagent_intent.ts
  inline_context_builder.ts
  inline_prompt_builder.ts
  inline_explorer_prompt.ts
  inline_planner_prompt.ts
  inline_subagent_runner.ts
  inline_synthesis.ts
  inline_subagent_safety.ts
  inline_subagent_tests.ts
```

If the codebase uses Dart, Python, or another language, keep the same conceptual split.

---

## 15. Tests

### 15.1 Unit tests

### Intent detection tests

```text
"use inline explorer" -> roles: explorer
"use inline planner" -> roles: planner
"explore and plan" -> roles: explorer, planner
"subagent explorer and planner, no team" -> roles: explorer, planner
```

### Role registry tests

Verify:

- registry includes Explorer
- registry includes Planner
- registry does not include non-MVP roles
- role order is Explorer before Planner

### Prompt builder tests

Verify prompts include:

- role name
- role mission
- user request
- context packet
- inline-only constraints
- no team creation rule
- no direct tool use rule

### Context builder tests

Verify:

- selected files are included
- large context is truncated
- secrets are omitted
- constraints are included

### Synthesis tests

Verify:

- Explorer-only result formats correctly
- Planner-only result formats correctly
- Explorer + Planner result formats correctly
- missing context appears in final output
- recommended next step appears in final output

---

### 15.2 Integration tests

### Test: full Explorer + Planner flow

Input:

```text
Use inline subagents to explore and plan this feature. Do not create a team.
```

Expected:

- roles selected: Explorer, Planner
- Explorer prompt is generated first
- Planner prompt receives Explorer result
- final answer includes plan
- no team creation occurs
- no worktree creation occurs

### Test: Explorer-only flow

Input:

```text
Use explorer only to map the relevant files.
```

Expected:

- only Explorer runs
- final answer has context mapping
- no implementation checklist is required

### Test: Planner-only flow

Input:

```text
Use planner only to create implementation steps.
```

Expected:

- only Planner runs
- final answer has ordered steps
- no Explorer section is required

---

## 16. Definition of Done

The MVP is done when:

- user can request inline Explorer
- user can request inline Planner
- user can request Explorer + Planner together
- Explorer runs before Planner when both are selected
- Planner can use Explorer output
- final response is one synthesized assistant message
- no team agent is created
- no worktree or branch is created
- no background orchestration occurs
- subagents do not call tools directly
- subagents do not edit files directly
- prompts include safety constraints
- tests cover intent detection, prompt building, runner order, synthesis, and safety
- documentation explains the MVP and future extension path

---

## 17. Build Order

1. Add core inline subagent types.
2. Add Explorer and Planner role registry entries.
3. Add intent detector for Explorer/Planner requests.
4. Add shared context packet builder.
5. Add Explorer prompt template.
6. Add Planner prompt template.
7. Add prompt builder.
8. Add inline-only safety guard.
9. Add Explorer-only runner.
10. Add Planner-only runner.
11. Add Explorer → Planner runner.
12. Add synthesis formatter.
13. Add unit tests.
14. Add integration tests.
15. Add documentation and examples.

---

## 18. Future Expansion After MVP

After Explorer + Planner is stable, add optional roles in this order:

1. Code Reviewer
2. Tester / QA
3. Debugger
4. Architect
5. Security Reviewer
6. Performance Reviewer
7. Documentation Writer
8. Product Reviewer

Future roles should reuse:

- same role registry
- same context packet builder
- same prompt builder
- same inline-only safety rules
- same synthesis formatter

Do not add future roles until the MVP proves the inline pattern is useful and safe.

---

## 19. Final Recommendation

Build the MVP as a small sequential workflow:

```text
Explorer → Planner → Synthesis
```

This gives users a useful inline subagent experience immediately while avoiding the complexity of full multi-agent orchestration.

The MVP should prove three things:

1. Inline role-based subagents can help inside a normal chat turn.
2. Explorer output improves Planner quality.
3. The feature can operate safely without team-agent infrastructure.
