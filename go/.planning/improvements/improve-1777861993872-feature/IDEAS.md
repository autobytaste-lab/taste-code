# Improvement Ideas

Run: improve-1777861993872
Seed objective: `feature`
Generated: 2026-05-04

## Context reviewed

- Researcher: README shows TasteCode is a Go terminal coding assistant with REPL, runtime tools, web tools, MCP, plugins, GSD workflows, and TUI rendering.
- Knowledge graph: refreshed from stale to current; key hubs are `cmd/tastecode/main.go::runRepl`, `internal/runtime`, `internal/api`, `internal/tui`, and `plugins/gsd/tools/gsd.py`.
- Recent changes: active work is centered on live GSD command loops, context-window/token metrics, and TUI streaming (`cmd/tastecode/main.go`, `internal/tui/bubble_repl.go`, `internal/runtime/context_budget.go`, API streaming tests).
- User signal: requested "deep research for searching on web to collect data for handle task". This points at web-search tool reliability and research-result quality.
- Code evidence: `internal/tools/web_fetch.go` implements `web_search`; runtime handlers in `internal/runtime/handler_builtins.go` and `internal/runtime/tool_executor.go` dispatch it; tests cover extraction, domain filtering, fallback generic links, and invalid base URL.

## Candidate improvements

### 1. Add web-search result snippets from DuckDuckGo HTML

- Evidence: `SearchResult` has `Snippet`, but extraction paths currently populate title and URL only. Deep research workflows benefit from result context before fetching pages.
- User value: higher-quality research and less wasted tool usage because the model can triage search results using snippets.
- Business fit: improves a differentiating agent capability (research loops) without new external services.
- System constraints: local parser change only; no network behavior changes; testable with httptest fixtures.
- Architecture fit: contained in `internal/tools/web_fetch.go`; compatible with existing JSON schema and renderers.
- Risk: low. HTML parsing is heuristic, but optional snippets preserve old behavior when absent.
- Effort: small.
- Confidence: high.

### 2. Add `max_results` to `web_search`

- Evidence: code hard-caps search results to 8. Some deep-research tasks may want fewer or more bounded results.
- User value: better control over context budget and research breadth.
- Risk: medium because it changes tool schema and multiple handlers.
- Effort: medium.
- Confidence: medium.

### 3. Improve `web_fetch` prompt handling with answer synthesis metadata

- Evidence: `web_fetch` spec says "answer a prompt", but `FetchURL` returns extracted page content; synthesis likely happens upstream by the model.
- User value: clearer tool output for research tasks.
- Risk: medium; could alter expectations in runtime handlers.
- Effort: medium.
- Confidence: medium.

### 4. Add live GSD research evidence template

- Evidence: GSD improvement artifacts require IDEAS/OBJECTIVE/PLAN/QA/REVIEW/SUMMARY, but research evidence is embedded ad hoc.
- User value: repeatable autonomous research audit trail.
- Risk: low for docs/plugin, but implementation path in Python GSD plugin needs careful compatibility.
- Effort: medium.
- Confidence: medium.

### 5. Web-search source quality ranking

- Evidence: results are order-preserving and deduped only. Deep research may need authoritative docs prioritized.
- User value: better result ordering.
- Risk: medium-high due to subjective ranking and domain heuristics.
- Effort: medium.
- Confidence: low-medium.

## Selected improvement

Selected candidate: **Add web-search result snippets from DuckDuckGo HTML**.

Rationale: highest value/risk/effort fit for this live session. It directly supports the user's research-oriented feature seed, is isolated and verifiable, preserves existing output shape, and can be covered with unit tests using deterministic HTML fixtures.
