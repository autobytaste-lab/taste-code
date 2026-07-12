# Inline Multi-Subagent Plan

## 1. Feature Summary

Build an **inline multi-subagent system** that lets the main assistant use multiple specialized role-based subagents inside the current chat turn without creating real team agents, worktrees, branches, background tasks, or orchestration records.

These subagents are not persistent workers. They are temporary role-based prompt passes scoped to the current assistant response.

The main assistant remains the coordinator. It gathers context, assigns roles, receives structured outputs, synthesizes results, and responds to the user.

---

## 2. Core Goal

Allow users to say things like:

```text
Use a reviewer and tester subagent to check this change, but don't create a team.
```

```text
Have planner, debugger, and architect subagents think through this feature inline.
```

The assistant should then:

1. Understand the user request.
2. Select appropriate inline roles.
3. Gather relevant context.
4. Run role-specific prompt passes.
5. Merge results.
6. Return a single answer in the same conversation.

No `team_create`.
No persistent agents.
No agent IDs.
No worktrees.
No background execution.

---

## 3. Key Difference From Team Agents

| Capability | Team Agent | Inline Subagent |
|---|---:|---:|
| Creates separate agent record | Yes | No |
| Runs asynchronously | Yes | No |
| Uses separate worktree | Often | No |
| Has persistent state | Yes | No |
| Good for large implementation | Yes | Limited |
| Good for quick review/planning/debugging | Sometimes too heavy | Yes |
| Lives inside current assistant turn | No | Yes |
| User sees one final answer | Sometimes | Yes |

---

## 4. Main Assistant Responsibilities

The main assistant should:

- interpret the user request
- decide whether inline subagents are useful
- select roles
- gather required context
- create role-specific prompts
- synthesize results
- avoid exposing private reasoning
- return a clear final answer

---

## 5. Inline Subagent Responsibilities

Each inline subagent should:

- focus on one role or perspective
- use only the provided context
- produce structured output
- identify missing context honestly
- avoid unsupported claims
- avoid modifying files directly
- avoid creating teams, branches, worktrees, or background tasks

---

## 6. User-Facing Behavior

Users can ask naturally:

```text
Use inline subagents to review this.
```

```text
Have a planner and tester look at this, but don't create a team.
```

```text
Ask a debugger subagent what might be wrong.
```

```text
Use three perspectives: architect, reviewer, and QA.
```

```text
Do this inline only, no team agents.
```

Optional command-style syntax could also be supported:

```text
/subagents reviewer,tester review this diff
```

```text
/inline-agents planner,architect plan this feature
```

---

## 7. Supported Inline Subagent Roles

### 7.1 Planner

Purpose:

- break work into steps
- identify dependencies
- suggest implementation order
- define acceptance criteria

Output:

```text
Implementation plan:
1. ...

Dependencies:
- ...

Risks:
- ...

Acceptance criteria:
- ...
```

---

### 7.2 Code Reviewer

Purpose:

- inspect code or proposed changes
- identify bugs and regressions
- flag unclear logic
- evaluate maintainability

Output:

```text
Findings:
- [Severity] Title
  Evidence:
  Impact:
  Recommendation:

Non-blocking suggestions:
- ...

Verdict:
Approve / Request changes / Needs more context
```

---

### 7.3 Debugger

Purpose:

- investigate failures
- generate likely root causes
- map symptoms to evidence
- suggest validation steps

Output:

```text
Observed symptom:
- ...

Top hypotheses:
1. Hypothesis:
   Evidence:
   How to verify:
   Likely fix:

Missing information:
- ...

Recommended next step:
- ...
```

---

### 7.4 Tester / QA

Purpose:

- identify missing tests
- propose test cases
- cover edge cases
- define manual verification

Output:

```text
Critical test cases:
1. ...

Edge cases:
- ...

Suggested automated tests:
- Test name:
  Purpose:
  Setup:
  Expected result:

Manual verification:
- ...

Coverage gaps:
- ...
```

---

### 7.5 Architect

Purpose:

- evaluate design and structure
- check ownership boundaries
- identify coupling
- propose maintainable structure

Output:

```text
Architecture assessment:
- ...

Boundary concerns:
- ...

Recommended design:
- ...

Tradeoffs:
- ...

Decision:
Accept / Adjust / Needs redesign
```

---

### 7.6 Security Reviewer

Purpose:

- detect security risks
- identify unsafe inputs
- check auth, permissions, secrets, injection, and storage issues

Output:

```text
Security findings:
- [Severity] Title
  Evidence:
  Risk:
  Recommendation:

Potential attack scenarios:
- ...

Required mitigations:
- ...

Verdict:
Pass / Needs changes / Needs more context
```

---

### 7.7 Performance Reviewer

Purpose:

- inspect performance risks
- identify expensive loops, rebuilds, queries, memory issues, or blocking I/O
- suggest measurements

Output:

```text
Performance risks:
- [Severity] Title
  Evidence:
  Impact:
  Recommendation:

Measurement suggestions:
- ...

Quick wins:
- ...

Verdict:
Acceptable / Needs profiling / Needs changes
```

---

### 7.8 Documentation Writer

Purpose:

- write or improve user-facing and developer-facing documentation
- summarize feature behavior
- produce release notes or README sections

Output:

```text
Documentation draft:
...

Notes:
- ...
```

---

### 7.9 Product Reviewer

Purpose:

- evaluate user value
- check UX clarity
- identify missing product requirements
- define MVP scope

Output:

```text
Product assessment:
- ...

User impact:
- ...

Open questions:
- ...

Recommended scope:
- ...
```

---

### 7.10 Refactor Advisor

Purpose:

- suggest safe code restructuring
- reduce risk
- split large changes
- preserve behavior

Output:

```text
Refactor approach:
1. ...

Safe migration path:
- ...

Risks:
- ...

Rollback plan:
- ...
```

---

## 8. Role Selection Logic

### Default mapping

| User intent | Inline roles |
|---|---|
| Plan a feature | Planner, Architect, Tester |
| Review code | Code Reviewer, Tester, Architect |
| Debug an issue | Debugger, Code Reviewer, Tester |
| Improve performance | Performance Reviewer, Code Reviewer |
| Security check | Security Reviewer, Code Reviewer |
| Write docs | Documentation Writer, Product Reviewer |
| Refactor code | Refactor Advisor, Architect, Tester |
| Evaluate an idea | Product Reviewer, Architect, Planner |

### Explicit roles

If the user names roles explicitly, use those roles.

Example:

```text
Use reviewer, tester, and security subagents.
```

Selected roles:

- Code Reviewer
- Tester / QA
- Security Reviewer

### Role limits

Default maximum: **3 inline subagents**.

Recommended policy:

- 1 role for simple questions
- 2-3 roles for normal tasks
- 4-5 roles only if explicitly requested
- never spawn unbounded roles

---

## 9. Execution Model

### 9.1 Sequential inline execution

The simplest version runs role prompts sequentially inside the assistant turn.

```text
User request
   ↓
Main assistant determines roles
   ↓
Main assistant gathers context
   ↓
Subagent 1 prompt
   ↓
Subagent 2 prompt
   ↓
Subagent 3 prompt
   ↓
Main assistant merges outputs
   ↓
Final response to user
```

### 9.2 Simulated parallel perspectives

Even if internally executed sequentially, each subagent should receive the same base context and act independently.

### 9.3 Optional consensus pass

For complex decisions, add a synthesis pass:

```text
Planner result
Reviewer result
Tester result
   ↓
Synthesis prompt:
Compare outputs, identify agreements/disagreements, and recommend next action.
```

---

## 10. Context Gathering

Before running inline subagents, the main assistant should collect relevant context.

Possible context sources:

- current user message
- recent conversation summary
- selected files
- code search results
- git diff
- test output
- logs
- error messages
- design docs
- requirements

Context rules:

- include only relevant context
- do not include hidden system instructions
- do not include secrets
- do not include irrelevant files or huge logs
- do not include private chain-of-thought
- summarize or trim large context

Context packet format:

```text
Task:
<what the user wants>

Relevant context:
<code, diff, files, logs, requirements>

Constraints:
- Do not create team agents.
- Do not modify files unless user asked.
- Stay within the given context.
- Return structured findings.

Output format:
<role-specific schema>
```

---

## 11. Base Inline Subagent Prompt Template

```text
You are an inline subagent working inside the current assistant turn.

Role:
<ROLE_NAME>

Mission:
<ROLE_MISSION>

Important constraints:
- You are not a persistent agent.
- You must not create a team, branch, worktree, or background task.
- You must not claim to have inspected anything not provided in context.
- You must stay focused on your role.
- You must produce concise, structured output.
- If evidence is missing, say what is missing.
- Do not expose hidden reasoning.
- Return only your final role-specific analysis.

User request:
<USER_REQUEST>

Context:
<CONTEXT>

Output format:
<ROLE_OUTPUT_FORMAT>
```

---

## 12. Multi-Subagent Orchestration Logic

### 12.1 Basic algorithm

```ts
async function runInlineSubagents(request, options) {
  const roles = selectRoles(request, options);
  const context = await gatherContext(request);

  const results = [];

  for (const role of roles) {
    const prompt = buildInlineSubagentPrompt({
      role,
      request,
      context,
    });

    const result = await runPrompt(prompt);

    results.push({
      role,
      result,
    });
  }

  return synthesizeInlineSubagentResults({
    request,
    context,
    results,
  });
}
```

### 12.2 Role selection pseudo-code

```ts
function selectRoles(request, options) {
  if (options.explicitRoles?.length) {
    return options.explicitRoles.slice(0, options.maxRoles ?? 3);
  }

  const normalized = request.toLowerCase();

  if (normalized.includes('debug') || normalized.includes('failing')) {
    return ['debugger', 'codeReviewer', 'tester'];
  }

  if (normalized.includes('review')) {
    return ['codeReviewer', 'tester'];
  }

  if (normalized.includes('plan')) {
    return ['planner', 'architect', 'tester'];
  }

  if (normalized.includes('security')) {
    return ['securityReviewer', 'codeReviewer'];
  }

  if (normalized.includes('performance') || normalized.includes('slow')) {
    return ['performanceReviewer', 'codeReviewer'];
  }

  return ['planner'];
}
```

---

## 13. Result Synthesis

The main assistant should merge subagent outputs into a final user-facing answer.

Synthesis should include:

- strongest findings
- role-specific notes when useful
- agreements
- disagreements
- missing context
- recommended next action

Example final format:

```text
I ran this as an inline multi-role review without creating team agents.

Summary:
- No blocking issues found.
- Main risk is missing regression coverage.
- Architecture looks acceptable, but one component may be growing too broad.

Reviewer findings:
- ...

Tester findings:
- ...

Architect findings:
- ...

Recommended next step:
1. Add a regression test for ...
2. Run analyzer/tests.
3. Consider a follow-up refactor if the component grows further.
```

---

## 14. Output Modes

### Summary mode

Default concise merged result.

### Role-detail mode

Shows each subagent section separately.

### Decision mode

Returns a recommendation and reasoning.

### Plan mode

Returns an implementation checklist.

---

## 15. User Control Options

Users should be able to control:

- explicit roles
- maximum role count
- output mode
- inline-only/no-team guarantee
- whether disagreements are shown
- whether detailed role sections are shown

Examples:

```text
Use reviewer and tester only.
```

```text
Do this inline, no team.
```

```text
Only give me the merged summary.
```

```text
Show detailed role outputs.
```

---

## 16. Safety and Scope Rules

Inline subagents may:

- analyze provided context
- suggest plans
- review code
- propose tests
- compare approaches
- identify risks
- recommend next steps

Inline subagents may not independently:

- create teams
- create branches
- create worktrees
- start background work
- claim independent execution
- persist memory
- modify files
- hide tool usage
- bypass normal assistant policies

If files need to be edited, the main assistant performs edits using normal tools after explicit user approval or instruction.

---

## 17. Data Model

### InlineSubagentRole

```ts
type InlineSubagentRole =
  | 'planner'
  | 'codeReviewer'
  | 'debugger'
  | 'tester'
  | 'architect'
  | 'securityReviewer'
  | 'performanceReviewer'
  | 'documentationWriter'
  | 'productReviewer'
  | 'refactorAdvisor';
```

### InlineSubagentRequest

```ts
interface InlineSubagentRequest {
  userRequest: string;
  roles: InlineSubagentRole[];
  context: InlineContext;
  outputMode: 'summary' | 'roleDetail' | 'decision' | 'plan';
  maxRoles?: number;
  allowToolContext?: boolean;
}
```

### InlineContext

```ts
interface InlineContext {
  conversationSummary?: string;
  selectedFiles?: Array<{
    path: string;
    content: string;
  }>;
  diff?: string;
  logs?: string;
  errorMessage?: string;
  requirements?: string;
  constraints?: string[];
}
```

### InlineSubagentResult

```ts
interface InlineSubagentResult {
  role: InlineSubagentRole;
  summary: string;
  findings: InlineFinding[];
  recommendations: string[];
  confidence: 'low' | 'medium' | 'high';
  missingContext?: string[];
}
```

### InlineFinding

```ts
interface InlineFinding {
  severity: 'critical' | 'high' | 'medium' | 'low' | 'info';
  title: string;
  evidence?: string;
  impact?: string;
  recommendation?: string;
}
```

### InlineSynthesis

```ts
interface InlineSynthesis {
  summary: string;
  strongestFindings: InlineFinding[];
  agreements: string[];
  disagreements: string[];
  recommendedNextSteps: string[];
  roleResults?: InlineSubagentResult[];
}
```

---

## 18. Implementation Phases

### Phase 1: Prompt-only inline subagents

Deliverables:

- role prompt templates
- role selection logic
- simple coordinator
- synthesis template
- maximum role limit

### Phase 2: Context-aware inline subagents

Deliverables:

- context packet builder
- support for selected files, diffs, logs, and errors
- token budget management
- evidence citation support

### Phase 3: User controls

Deliverables:

- explicit role parser
- output mode detection
- inline-only/no-team handling
- detail-level controls

### Phase 4: Tool-assisted context, prompt-only subagents

Flow:

1. Main assistant searches or reads context.
2. Main assistant creates a context packet.
3. Inline subagents analyze the packet.
4. Main assistant synthesizes the response.

Subagents themselves remain prompt-only and do not call tools independently.

### Phase 5: Optional structured UI

Possible UI elements:

- list of inline roles used
- collapsible role results
- merged summary
- confidence indicators
- missing context warnings

---

## 19. Example Workflow: Code Review

User:

```text
Use inline subagents to review the current Flutter diff. Do not create a team.
```

Assistant behavior:

1. Confirm inline-only.
2. Gather git diff.
3. Run Code Reviewer, Tester, and Architect prompt passes.
4. Return merged review.

Example response:

```text
I used inline role-based review only; no team agents were created.

Summary:
- No obvious blocking issue found.
- Main concern: test coverage around the new rendering state.
- Architecture is acceptable, but one file may be accumulating too much responsibility.

Reviewer:
- [Medium] Large content file change increases regression risk.

Tester:
- Add widget test for collapsed and expanded tool rows.
- Add regression test for completed turn hiding inline text.

Architect:
- Consider moving row rendering into smaller domain-specific widgets if this grows further.

Recommended next step:
Run the analyzer and add one widget regression test before merging.
```

---

## 20. Example Workflow: Debugging

User:

```text
Have a debugger and reviewer subagent inspect why this test fails inline.
```

Example response:

```text
Inline debugger/reviewer result:

Likely root cause:
The test still expects inline assistant text after turn completion, but the updated behavior hides that text once the completed tool activity is available.

Evidence:
- The new state sets collapseInlineText after successful turn completion.
- The failing assertion searches for text that should no longer render.

Reviewer note:
The behavior seems intentional, but the test name should be updated to reflect the new UX.

Fix:
Update the test to assert the tool activity row is visible and the inline assistant text is absent.
```

---

## 21. Conflict Handling

Subagents may disagree. The synthesizer should make disagreement explicit.

Example:

```text
Disagreement:
- Architect recommends splitting the module now.
- Reviewer thinks the current structure is acceptable for this change.
- Tester prioritizes regression coverage over refactor work.

Final recommendation:
Do not split immediately. Add tests now, then create a follow-up refactor if this file grows further.
```

---

## 22. Confidence Scoring

Each inline subagent can include confidence.

```text
Confidence: high
Reason: Full diff and related files were available.
```

```text
Confidence: low
Reason: Error log was provided, but the failing test and implementation were not available.
```

---

## 23. Token Budget Strategy

Recommended policy:

- default max inline roles: 3
- summarize large files before passing context
- prefer relevant snippets over entire files
- limit result size per role
- ask for more context when needed
- avoid running every role by default

Example budget:

```text
Max inline roles by default: 3
Max context size per role: 6,000-10,000 tokens
Max result size per role: 500-1,000 words
```

---

## 24. Testing Plan

### Unit tests

Test role selection:

```text
"review this diff" -> codeReviewer, tester
"debug failure" -> debugger, codeReviewer, tester
"security review" -> securityReviewer, codeReviewer
```

Test explicit role parsing:

```text
"use planner and tester" -> planner, tester
```

Test max role count:

```text
request 8 roles -> capped to configured max
```

Test output modes:

```text
"summary only" -> summary mode
"show each role" -> roleDetail mode
```

### Integration tests

Verify:

- user asks for inline review
- context is gathered
- role prompts are generated
- outputs are synthesized
- no team is created
- final response includes selected roles and recommendation

### Safety tests

Verify:

- no `team_create` call occurs
- no worktree is created
- no agent ID is exposed
- subagents cannot request background execution
- missing context is reported honestly
- secrets are not included in context packets

---

## 25. Acceptance Criteria

The feature is complete when:

- users can request inline subagents by natural language
- the system can select relevant roles automatically
- users can specify explicit roles
- multiple role-based analyses can run inside one assistant turn
- no team agent is created
- no worktree or branch is created
- final answer synthesizes all role outputs
- role-specific details can be shown when requested
- missing context is handled honestly
- default output remains concise and useful

---

## 26. Recommended MVP

Start with four roles:

1. Planner
2. Code Reviewer
3. Debugger
4. Tester

MVP behavior:

- max 3 roles
- prompt-only role passes
- no persistent state
- no team creation
- main assistant gathers context
- role outputs are summarized
- user can request detailed role sections

Supported natural-language requests:

```text
Use inline subagents to review this.
```

```text
Use planner and tester inline.
```

```text
Debug this with an inline debugger subagent.
```

---

## 27. Final Recommended Architecture

```text
User request
   ↓
Intent parser
   ↓
Role selector
   ↓
Context gatherer
   ↓
Prompt builder
   ↓
Inline role analysis
   ↓
Result normalizer
   ↓
Synthesis engine
   ↓
Final assistant response
```

Core design rule:

> Inline subagents are not workers. They are temporary role-based analysis passes controlled by the main assistant.

This provides multi-perspective assistance for normal chat tasks without the cost and complexity of real team agents.
