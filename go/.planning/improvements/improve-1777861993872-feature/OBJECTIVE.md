# Objective

Implement a small, verifiable research-quality improvement: populate `web_search` result snippets when the search HTML contains DuckDuckGo-style result snippet elements.

## Success criteria

- `internal/tools.SearchWeb` returns `SearchResult.Snippet` for DuckDuckGo `result__snippet` blocks associated with `result__a` links.
- Existing title/URL extraction, domain filtering, dedupe, fallback generic links, and invalid-base behavior remain compatible.
- Unit tests cover snippet extraction and prevent regressions.
- Improvement artifacts record plan, execution, QA, review, and summary evidence.

## Non-goals

- No new external search provider.
- No network-dependent tests.
- No ranking or result-count schema changes in this session.
- No large GSD roadmap phase required because scope is contained.
