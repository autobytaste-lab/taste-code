# Interactive Chat Turn Economy Design

Date: 2026-05-22

## Summary

TasteCode will add a configurable Turn Economy policy for the interactive chat/tool loop. The policy reduces LLM API turns per tool-using user task, especially for small and local models, while preserving answer quality.

The first version focuses on normal interactive chat. It does not change autonomous teams, workers, slash/plugin workflows, or provider-native batch APIs. The default mode is `balanced`, which encourages one efficient evidence-gathering tool round followed by a final answer when enough evidence exists.

## Goals

- Complete common tool-using codebase tasks in fewer assistant/model turns.
- Default to a balanced quality/speed mode.
- Encourage efficient evidence gathering: one compact planning phase, one broad read-only tool round when possible, then a final answer.
- Keep correctness safeguards: answer only with enough evidence, explain uncertainty, and ask follow-up questions when truly blocked.
- Make behavior configurable through `off`, `conservative`, `balanced`, and `aggressive` modes.
- Add privacy-safe diagnostics that measure model turns, tool rounds, tool calls, and final-answer nudging.

## Non-goals

- Do not add provider-native LLM batch API support in this first version.
- Do not rewrite the entire runtime conversation loop.
- Do not force early answers when evidence is insufficient.
- Do not apply this first version to autonomous agents, teams, workers, or slash/plugin workflows.
- Do not require a UI-heavy redesign for the first implementation.

## Success criteria

For common interactive codebase questions, TasteCode should often complete in 1-2 assistant/model turns instead of 3-5, while still citing or summarizing relevant evidence.

Representative target tasks:

- Find where a feature is implemented and explain it.
- Explain why a UI or runtime behavior happens.
- Identify files likely to need changes for a small feature.
- Summarize a runtime flow from code evidence.

## Recommended approach

Use a runtime Turn Economy policy as the umbrella design. It combines three smaller ideas:

1. Mode-specific prompt guidance that asks the model to gather evidence efficiently and avoid vague continuation loops.
2. Lightweight per-turn state that counts model requests, tool rounds, tool calls, and safe evidence shape.
3. A safe final-answer nudge after a useful read-only evidence round in `balanced` and `aggressive` modes.

This approach targets the success metric directly: fewer model turns per tool-using interactive task. It avoids risky changes to provider APIs or the tool executor while leaving room for future batching and richer evidence scoring.

## Architecture

The design adds a small policy layer to the existing Go runtime.

```text
Interactive user prompt
  -> runtime builds model request
  -> TurnEconomyPolicy adds mode-specific guidance
  -> model may call tools
  -> runtime executes tools normally
  -> TurnEconomyPolicy evaluates tool round and evidence shape
  -> next model request gets either:
       - normal continuation guidance
       - final-answer nudge
       - blocker/follow-up guidance
```

The first implementation should touch the narrowest possible runtime path:

- conversation request building;
- tool-round metadata collection;
- diagnostics/telemetry;
- configuration parsing and validation.

It should avoid large edits to `go/internal/runtime/tool_executor.go` except where necessary to count tool calls, observe tool results, or classify tool categories.

## Configuration

Add a first-version settings block under performance:

```json
{
  "performance": {
    "turnEconomy": {
      "mode": "balanced"
    }
  }
}
```

Supported modes:

- `off`: preserve current behavior.
- `conservative`: light guidance, no final-answer nudge unless clearly safe.
- `balanced`: default; one broad evidence round, then answer if enough evidence exists.
- `aggressive`: stronger pressure to answer after the first useful safe evidence round.

Invalid or unknown mode values should produce clear validation diagnostics. Runtime behavior should fail open to the current behavior if policy state is unavailable during a turn.

## Components

### `TurnEconomyConfig`

A small configuration structure loaded from settings. The first version should include only:

```text
mode: off | conservative | balanced | aggressive
```

The default is `balanced`. Users who want exact old behavior can set `off`.

### `TurnEconomyPolicy`

A runtime policy object created from `TurnEconomyConfig`.

Responsibilities:

- Return mode-specific prompt guidance.
- Track lightweight per-turn metrics.
- Decide whether to add a final-answer nudge after tool results.
- Keep decisions deterministic and easy to test.
- Fail open to current behavior if policy state is missing or invalid.

The policy must not execute tools and must not make provider calls.

### `TurnEconomyTurnState`

A per-interactive-turn state object, reset for each user prompt.

Tracks:

- assistant/model request count for the user turn;
- tool round count;
- tool call count;
- read, write, external, and unknown tool call counts;
- whether useful evidence was observed;
- whether the runtime already sent a final-answer nudge;
- terminal outcome: answer, error, or cancel.

The state must not store prompt text, file contents, or tool result bodies.

### Tool classification helper

A small helper classifies tools into broad categories:

- `read`: file reads, search, grep, glob, knowledge graph query, diagnostics, and other local read-only inspection tools.
- `write`: file edits, notebook edits, config writes, or shell commands known to mutate state.
- `external`: web, browser, MCP, remote, network, and provider-adjacent calls.
- `unknown`: anything not classified safely.

The first version should classify conservatively. Unknown tools should not trigger balanced or aggressive final-answer nudges.

## Prompt guidance

Turn Economy should append compact mode-specific guidance to interactive model requests. It should not replace the existing system prompt.

Balanced guidance should communicate these rules in procedural language suitable for small models:

- Before using tools, decide what evidence is needed.
- Batch independent read-only lookups when possible.
- Prefer search/glob/knowledge-graph discovery over repetitive one-file-at-a-time exploration.
- After one useful evidence-gathering round, synthesize the answer unless a specific blocker remains.
- If blocked, ask one focused follow-up rather than continuing broad exploration.
- Do not call more tools unless you can name the specific missing fact.

The final-answer nudge should never say “answer no matter what.” It should say to synthesize now if enough evidence was gathered, mention uncertainty if evidence is incomplete, and ask one focused follow-up if blocked.

## Data flow

1. User sends an interactive prompt.
2. Runtime creates fresh `TurnEconomyTurnState`.
3. Before the first model request, `TurnEconomyPolicy` appends compact mode guidance unless mode is `off`.
4. Model responds.
   - If it answers directly, diagnostics record one model request and zero tool rounds.
   - If it calls tools, runtime records tool count and tool categories.
5. Runtime executes tools normally.
6. Before the follow-up model request with tool results, policy evaluates state:
   - `off`: no guidance or nudge.
   - `conservative`: light synthesis guidance only when all observed tools were read-only and useful.
   - `balanced`: if at least one useful read-only evidence round completed, add a final-answer nudge.
   - `aggressive`: add a stronger final-answer nudge after the first useful safe evidence round.
7. Model either answers or requests more tools.
8. Diagnostics record model request count, tool round count, tool call count, mode, tool categories, useful-evidence decision, and whether a nudge was applied.

## Useful evidence rule

The first version should use a deterministic rule rather than semantic analysis of tool outputs.

A tool round counts as useful evidence when:

- at least one read-oriented tool completed successfully;
- not all tool results were empty or errors;
- no write, external, or unknown tool participated in the round.

This keeps the policy predictable and reduces the chance of unsafe early synthesis.

## Error handling and safety

Turn Economy should never break the chat loop. If configuration parsing, state tracking, tool classification, or diagnostics fail during a turn, the runtime should fall back to existing behavior.

Final-answer nudges should be conservative around side effects:

- If a tool round includes writes, shell commands with mutation risk, permission prompts, remote triggers, browser actions, external calls, or unknown tools, do not apply a final-answer nudge.
- In `balanced`, nudges should mainly apply after successful read-only evidence collection.
- In `aggressive`, unknown or mutating tools should still block nudging unless later explicitly classified as safe.

## Diagnostics and privacy

Diagnostics should record only counts and policy decisions, never prompt or result content.

Fields should include:

- mode;
- model request count for the user turn;
- tool round count;
- total tool calls;
- read, write, external, and unknown counts;
- whether useful evidence was observed;
- whether a final-answer nudge was added;
- terminal outcome: answer, error, or cancel.

These diagnostics should support tests and future debug/UI output without exposing user content.

## Testing plan

Unit tests should cover:

- config parsing and validation;
- default mode is `balanced`;
- `off` mode preserves current prompt behavior;
- prompt guidance for each mode;
- tool classification examples;
- nudge decision matrix;
- diagnostics omit prompt text and tool result content.

Runtime-level tests should simulate:

- direct answer: one model request, zero tool rounds;
- read-only tool round then final-answer nudge in balanced mode;
- empty or error-only tool results do not count as useful evidence;
- mutating, external, or unknown tool rounds do not trigger balanced nudges;
- aggressive mode nudges after the first useful safe tool round;
- conservative mode only applies light synthesis guidance.

## Future extensions

Future work can adopt this policy in autonomous agents, teams, workers, and slash/plugin workflows. Other possible extensions include adaptive thresholds, richer evidence scoring, UI diagnostics, and deeper integration with synthetic prompt batching or provider-native batch APIs.
