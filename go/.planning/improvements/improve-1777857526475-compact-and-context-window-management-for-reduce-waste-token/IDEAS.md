# Improvement Ideas

Seed: compact and context window management for reduce waste token usage

## Role perspectives

### Researcher: project/codebase facts
- Go CLI/TUI assistant with API provider abstraction, runtime tool loop, session compaction, and knowledge graph/GSD plugins.
- Existing context-related hotspots from graph preflight: `internal/runtime/context_budget.go`, `internal/runtime/conversation.go`, `internal/api/client.go`, `internal/compact/threshold.go`, `internal/session/compaction.go`.
- Recent changes already added tool result compaction and TUI/model-routing behavior, so a low-risk improvement should tighten request-time context without changing persistence semantics.

### Business analyst: user value
- Users pay/latency-scale with provider input tokens. Re-sending full tool outputs and long text history reduces productivity and can trip provider context limits.
- Best value is preventing avoidable repeated tokens while retaining full local/TUI evidence.

### System engineer: runtime/operational constraints
- Must not discard session history irreversibly unless explicit compaction is triggered.
- Request building should be deterministic, cheap, provider-agnostic, and safe under streaming retries.
- Existing preflight uses `EstimateTokens(messages)` and `PreflightMessageRequest`, so request-local projection can reduce both estimated and serialized context.

### Software architect: fit/design
- `compactToolResultMessageForContext` already creates a compacted tool-result copy for persisted session after tool execution.
- There is no analogous request-local projection for pre-existing large tool results or oversized user/assistant text blocks before provider send.
- Best fit: create a `messagesForProviderContext` projection that copies messages and compacts large blocks only for provider requests. It preserves session state, reduces provider request size, and is easy to test.

## Candidate improvements

1. **Request-local context projection for provider sends**
   - Value: high; reduces repeated provider context without losing local transcript.
   - Evidence: `sendStreamMessage` currently passes `r.session.Messages` directly; `context_budget.go` only compacts tool results when pushing new results.
   - Risk: low if projection is copy-only and tests verify session remains unchanged.
   - Effort: small.

2. **Add user/assistant text block compaction for oversized historical messages**
   - Value: high for pasted files/logs and long assistant outputs.
   - Evidence: oversized first input is handled only at first-input/preflight; historical text blocks remain fully resent.
   - Risk: medium; careless compaction could hide important context.
   - Effort: small-medium.

3. **Expose context budget telemetry in turn summary/TUI**
   - Value: medium; users understand token savings.
   - Evidence: runtime logs context compaction but TUI visibility is limited.
   - Risk: low; display-only.
   - Effort: medium due UI tests.

4. **Dynamic per-model context budgets**
   - Value: medium; smaller models need stricter budgets.
   - Evidence: API has model capability/context metadata and preflight.
   - Risk: medium; provider/model metadata accuracy varies.
   - Effort: medium.

5. **Roadmap phase: semantic compaction with relevance scoring**
   - Value: very high long-term.
   - Evidence: relevance compaction exists; could become richer with KG/task context.
   - Risk: high; broad behavior changes.
   - Effort: large; should be a roadmap phase, not this session.

## Selection

Chosen: **Request-local context projection with bounded historical text compaction**.

Rationale: highest confidence for this session. It addresses the seed directly, uses existing context-budget machinery, has clear evidence in `sendStreamMessage`, preserves local session/TUI data, and can be verified with focused unit tests.
