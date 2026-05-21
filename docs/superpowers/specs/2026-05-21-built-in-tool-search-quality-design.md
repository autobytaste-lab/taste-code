# Built-in Tool Search Quality Design

## Summary

Improve the Go runtime's built-in `tool_search` quality for built-in tools. The first version focuses on deterministic, local search quality improvements for the built-in tool catalog only. It does not add plugin, runtime-registered, or MCP tools to `tool_search`.

The design expands the current name-and-description search model with curated metadata: aliases, intent phrases, categories, short usage guidance, and small ranking priorities. This lets natural-language queries such as "find code references", "make a short video", or "screen capture" return more relevant built-in tools in a stable order while preserving exact-name behavior.

## Goals

- Improve natural-language discovery for built-in tools.
- Rank high-level intent tools ahead of lower-level utilities when the query clearly asks for a workflow.
- Support aliases and synonyms such as `ripgrep`, `screenshot`, and `screen capture`.
- Reduce noisy rankings caused by broad terms such as `tool`, `search`, `use`, `find`, and `make`.
- Return enough guidance for the model to choose the right next tool after search.
- Keep `tool_search` deterministic, fast, local, and easy to test.
- Preserve backward compatibility for existing `tool_search` result consumers.

## Non-goals

- Do not add semantic embeddings, ML ranking, or network-backed search.
- Do not include plugin tools, runtime tools, or MCP tools in the first implementation.
- Do not redesign provider tool advertisement or lazy tool loading.
- Do not remove or rename existing `tool_search` output fields.

## Current Context

The current Go runtime path is:

```text
tool_executor.go
  -> handleToolSearchBuiltin
  -> NewGlobalToolRegistry().Search
  -> searchToolSpecs
  -> ToolSearchOutput JSON
```

Relevant files:

- `go/internal/runtime/tool_executor.go` dispatches `tool_search`.
- `go/internal/runtime/handler_builtins.go` parses `tool_search` input and calls the registry.
- `go/internal/runtime/tool_registry.go` builds searchable built-in specs and exposes `GlobalToolRegistry.Search`.
- `go/internal/runtime/mvp_tool_specs.go` defines built-in tool specs, search output types, token normalization, and scoring.
- `go/internal/runtime/tool_registry_test.go` covers existing matching, ranking, and edge cases.

Current search quality is limited because searchable documents only include `Name` and `Description`. The scorer can handle exact, canonical, token, description, multi-term, and `select:` matching, but it lacks curated aliases, intent phrases, categories, and usage guidance.

## Architecture

Keep `tool_search` as a deterministic built-in Go runtime feature. Expand the internal search document from a lightweight `Name` and `Description` record into an enriched built-in search document.

The public handler path stays stable:

```text
tool_executor.go
  -> handleToolSearchBuiltin
  -> GlobalToolRegistry.Search
  -> enriched built-in search scoring
  -> ToolSearchOutput JSON
```

The enriched metadata should live near the built-in tool catalog, either in `mvp_tool_specs.go` or a focused companion such as `tool_search_metadata.go`. A companion file is preferred if the metadata is large, because it keeps the generated-looking tool definitions and hand-curated search hints easier to review separately.

The enriched document should remain source-agnostic enough to support plugin/runtime/MCP tools later, but the first implementation uses it only for built-in tools.

## Components

### Built-in search metadata

Add a curated metadata map keyed by tool name:

```go
type ToolSearchMetadata struct {
    Aliases   []string
    Intents   []string
    Category  string
    WhenToUse string
    Priority  int
}
```

Metadata examples:

- `rg`
  - aliases: `ripgrep`, `code search`, `regex search`
  - intents: `find code references`, `search file contents`, `find text in workspace`
  - category: `code_search`
  - when to use: `Use when you need fast text or regex search across workspace files.`
- `codebase_explore`
  - intents: `understand repository structure`, `map codebase`, `inspect architecture`
  - category: `code_intelligence`
- `browser_screenshot`
  - aliases: `page screenshot`, `capture web page`, `browser capture`
  - category: `browser`
- `macos_screen_record`
  - aliases: `record screen`, `desktop capture`, `screen recording`
  - category: `macos`
- `video`
  - intents: `make a short video`, `smart reframe video`, `create app demo video`
  - category: `media`

### Enriched searchable document

Extend or internally replace `SearchableToolSpec` with fields used by the scorer:

```go
type SearchableToolSpec struct {
    Name        string
    Description string
    Aliases     []string
    Intents     []string
    Category    string
    WhenToUse   string
    Priority    int
}
```

If changing `SearchableToolSpec` creates too much churn, introduce an internal `enrichedToolSearchSpec` and convert to the existing output type at the boundary.

### Search output

Keep existing `ToolSearchMatch` fields:

- `name`
- `description`
- `score`

Add optional fields to make results more actionable:

- `category`
- `when_to_use`

A future implementation may add `match_reason` or `matched_terms`, but those are optional and should only be added if tests or model behavior show they help.

### Scoring engine

The scorer should combine multiple evidence sources:

- exact/canonical name match: strongest signal,
- alias match: nearly as strong as exact name,
- intent phrase/token match: strong for natural-language queries,
- category match: moderate signal,
- description match: useful but lower confidence,
- priority: small boost or tie-breaker, not a replacement for relevance.

Generic terms should be removed from required-term matching or heavily downweighted. Candidate stopwords include:

```text
a, an, and, for, how, i, in, make, need, of, should, the, to, tool, use, what, with
```

The word `search` should not be fully removed because it can be meaningful, but broad matches on `search` alone should not dominate exact aliases, intents, or categories.

## Data Flow

1. The model calls `tool_search` with JSON input:

   ```json
   {
     "query": "find code references",
     "max_results": 5
   }
   ```

2. `handleToolSearchBuiltin` parses input, applies the current default for `max_results`, and calls `GlobalToolRegistry.Search`.

3. `GlobalToolRegistry.Search` builds built-in searchable documents from `mvpToolSpecs()` plus the metadata map.

4. Query normalization produces meaningful tokens:

   - lowercase,
   - hyphen/underscore tolerant,
   - punctuation stripped,
   - stopwords removed or downweighted,
   - phrase matching retained for aliases and intents.

5. Each document receives a deterministic score from name, alias, intent, category, description, and priority evidence.

6. Results are sorted by score descending, then by stable tie-breakers such as tool name.

7. `ToolSearchOutput` returns compact actionable results:

   ```json
   {
     "matches": [
       {
         "name": "rg",
         "description": "Search file contents with ripgrep-style regex semantics...",
         "category": "code_search",
         "when_to_use": "Use when you need fast text or regex search across workspace files.",
         "score": 42
       },
       {
         "name": "knowledge_graph_search",
         "description": "Search the local code knowledge graph...",
         "category": "code_intelligence",
         "when_to_use": "Use when you need symbol, file, package, or test discovery from the indexed code graph.",
         "score": 35
       }
     ],
     "query": "find code references",
     "normalized_query": "find code references",
     "total_deferred_tools": 100
   }
   ```

## Error Handling and Edge Cases

### Empty query

Keep the current behavior: return an error for an empty query. This prevents noisy full-catalog dumps.

### Invalid JSON

Keep the current fallback: if JSON parsing fails, treat the raw input string as the query. This makes model calls more robust.

### Stopword-heavy queries

Queries such as `what tool should I use to search files` should retain meaningful terms such as `search` and `files` while ignoring generic words. If every token is generic, return a small deterministic set of broad discovery results instead of arbitrary low-quality matches.

### Exact tool names

Exact and canonical names must remain reliable. Queries such as `web_search`, `web-search`, and `websearch` should rank `web_search` first.

### Multi-term queries

Keep the current useful behavior where multi-term queries require all meaningful terms. Stopwords should not become required terms. For example, `make short video` should not require matching `make`; it should strongly match `video`.

### Ambiguous queries

Broad queries like `search` should produce stable, useful rankings and include `category` plus `when_to_use` so the model can choose among code search, web search, knowledge graph search, and tool search.

### Backward compatibility

Existing result fields stay unchanged. New result fields are additive. Existing tests for exact matching, prefix matching, description matching, no-match behavior, score ordering, and max-results behavior should continue to pass.

## Testing Plan

### Unit tests for search scoring

Add table-driven tests for the enriched scorer:

- Exact names win:
  - `web_search` returns `web_search` first.
  - `web-search` and `websearch` also resolve to `web_search` first.
- Aliases work:
  - `ripgrep` returns `rg`.
  - `screenshot` returns screenshot-related tools.
  - `screen capture` returns screenshot or screen-recording tools.
- Natural language works:
  - `find code references` returns `rg`, `grep_search`, `knowledge_graph_search`, or `lsp` near the top.
  - `understand repository` returns `codebase_explore` or knowledge graph tools near the top.
  - `make a short video` returns `video` first.
- Noisy terms are dampened:
  - `what tool should I use to search files` ranks file/code search tools above irrelevant tools.
- Broad queries are deterministic:
  - `search` returns a stable useful ordering.
- Multi-term behavior remains useful:
  - `issue board` avoids matching only `storyboard`.
  - Stopwords do not prevent relevant results.

### Handler-level tests

Add tests for `handleToolSearchBuiltin`:

- JSON query input works.
- Raw string fallback works.
- Empty query errors.
- Enhanced result fields are present when metadata exists.
- `max_results` is respected.

### Regression tests

Keep and update existing tests that assert:

- nonsense queries return no matches,
- prefix and description matching work,
- description matching avoids inside-word false positives,
- higher scores sort first,
- result limits are enforced.

### Acceptance fixture

Add a small product-level test table, for example `TestBuiltInToolSearchQualityExamples`, that documents the most important expected queries and top results. This becomes the living definition of good built-in tool search quality.

## Acceptance Criteria

- `tool_search` remains a built-in deterministic local search tool.
- Built-in search documents include curated aliases, intents, categories, usage guidance, and optional priorities.
- Exact/canonical tool-name queries keep ranking the named tool first.
- Natural-language queries for code search, codebase understanding, screenshots/screen capture, and video workflows return relevant tools near the top.
- Broad or stopword-heavy queries produce stable useful results instead of noisy arbitrary ordering.
- `ToolSearchMatch` includes additive `category` and `when_to_use` fields when metadata exists.
- Existing result fields and current handler behavior remain backward-compatible.
- Unit and handler tests cover aliases, intents, stopwords, exact matching, broad queries, and existing regressions.
