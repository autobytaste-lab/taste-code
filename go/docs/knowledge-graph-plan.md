# Plan: TasteCode Knowledge Graph

This plan adapts ideas from [`tirth8205/code-review-graph`](https://github.com/tirth8205/code-review-graph) for TasteCode. The reference project uses Tree-sitter to parse code into a persistent SQLite graph, updates only changed files, and exposes graph queries through MCP so assistants can read only relevant context instead of scanning full repositories.

## Current Implementation Status

TasteCode now ships a local knowledge graph implementation in `go/internal/knowledgegraph` with runtime tool access from the REPL, automation, autonomous teams, and GSD live execution prompts.

Implemented capabilities:

- Project-local graph storage in `.tastecode/graph/graph.db`, with `.tastecode/graph/graph.json` compatibility export.
- SQLite tables for nodes, edges, metadata, FTS search, and optional node embeddings.
- Source parsing for Go, TypeScript, JavaScript, and Python.
- Graph APIs for build, update, status, search, query, impact analysis, review context, related context, architecture overview, embeddings, semantic search, export, multi-repo search, and MCP manifest discovery.
- Runtime tools exposed through the normal REPL tool executor:
  - `knowledge_graph_build`
  - `knowledge_graph_update`
  - `knowledge_graph_status`
  - `knowledge_graph_search`
  - `knowledge_graph_query`
  - `knowledge_graph_impact`
  - `knowledge_graph_review_context`
  - `knowledge_graph_related_context`
  - `knowledge_graph_architecture`
  - `knowledge_graph_embed`
  - `knowledge_graph_semantic_search`
  - `knowledge_graph_export`
  - `knowledge_graph_multi_search`
  - `knowledge_graph_mcp_manifest`
- Prompt integration through `ExplorerContextProvider.GetTaskContext`, which can append graph-ranked task context to normal assistant turns.
- Graph-aware relevance compaction that can preserve related older context when graph task terms overlap.
- Automation/autonomous/GSD guidance that instructs agents to use graph tools before broad scans and to use review context during QA/review.
- Optional embeddings:
  - `local-hash` / `lexical-v1` deterministic local embeddings.
  - `openai-compatible` `/v1/embeddings` provider with `base_url` / `baseURL`.
  - Project settings fallback from `.tastecode/settings.json` under `knowledgeGraph.embeddings`.

Current limitations:

- Incremental update is currently a safe full rebuild when stale, not row-level changed-file reparsing.
- TypeScript, JavaScript, and Python parsing is intentionally lightweight and confidence-labeled; it is not a full type checker.
- GSD uses the graph through runtime tools and assistant execution prompts. The bundled GSD plugin records state and guidance; it does not directly execute graph tools by itself.
- Multi-repo search is explicit and opt-in through provided roots.

## REPL Architecture

```text
User input in REPL
  |
  +--> Slash command handler
  |      |
  |      +--> GSD plugin and workflows
  |      |      |
  |      |      +--> Conversation runtime
  |      |
  |      +--> Conversation runtime
  |
  +--> Conversation runtime
         |
         +--> Prompt context provider
         |      |
         |      +--> internal/knowledgegraph APIs
         |
         +--> Runtime tool executor
         |      |
         |      +--> knowledge_graph_* built-in tools
         |             |
         |             +--> internal/knowledgegraph APIs
         |
         +--> LLM provider

Automation / autonomous teams
  |
  +--> Conversation runtime

internal/knowledgegraph APIs
  |
  +--> Workspace source files
  +--> .tastecode/graph/graph.db
  +--> .tastecode/graph/graph.json
```

The REPL has two graph entry points. First, normal assistant turns can receive task context from the prompt provider when the graph exists. Second, the assistant can call graph tools through the runtime executor during the turn. Slash commands such as `/gsd start` and `/gsd next` produce GSD state and then hand execution back to the assistant; the live GSD prompt tells the assistant to call graph tools before broad exploration.

## REPL Data Flow

```text
1. User asks a coding, review, automation, or GSD question in the REPL.
2. REPL asks the prompt provider for workspace and task context.
3. Prompt provider calls KnowledgeGraph status and related-context APIs.
4. KnowledgeGraph reads nodes, edges, FTS rows, and embeddings from graph.db.
5. Prompt provider returns compact graph context:
   - matched symbols
   - graph suggested reads
   - freshness/stale state
6. REPL sends prompt/messages to the LLM provider.
7. LLM requests a tool call, often a knowledge_graph_* tool for graph-aware work.
8. Runtime tool executor dispatches the built-in graph tool.
9. KnowledgeGraph reads or writes graph state and returns structured JSON.
10. REPL sends the tool result back to the LLM.
11. LLM continues with an answer or another tool call.
```

## Build And Update Data Flow

```text
Workspace files
  |
  v
Source collector
  |
  +--> Go parser
  |
  +--> TypeScript / JavaScript / Python lightweight parsers
          |
          v
      Graph builder
          |
          +--> SQLite graph.db
          |
          +--> JSON compatibility export

Status / stale checks
  |
  +--> Compare stored file hashes in graph.db
  |
  +--> Compare current workspace files
```

`knowledge_graph_build` always rebuilds the current graph. `knowledge_graph_update` first checks hashes and no-ops when fresh; when missing, stale, or forced, it performs a rebuild and returns before/after status.

## GSD And Automation Flow

```text
/gsd start or /gsd next
  |
  v
GSD plugin state driver
  |
  v
Rendered phase state
  |
  v
Live autonomous execution prompt
  |
  v
Assistant execution loop
  |
  +--> knowledge_graph_status / knowledge_graph_update
  |
  +--> Discovery/design:
  |      knowledge_graph_architecture
  |      knowledge_graph_related_context
  |
  +--> Implementation:
  |      read/edit/test/verify project files
  |
  +--> QA/review:
  |      knowledge_graph_impact
  |      knowledge_graph_review_context
  |
  v
gsd complete_phase / autonomous_next
  |
  v
GSD plugin state driver
```

In discovery or design work, GSD guidance prefers graph status, update, architecture overview, and related context. During implementation, it prefers related context before broad file scans. During QA/review, it prefers impact and review context for changed files, then direct reads and tests to verify graph hints.

## Embedding Flow

```text
Graph nodes
  |
  v
Node embedding text
  |
  +--> local-hash provider
  |
  +--> OpenAI-compatible /v1/embeddings
          |
          v
      node_embeddings table

Semantic query
  |
  v
Query embedding
  |
  v
Cosine ranking + lexical boost
  |
  v
knowledge_graph_semantic_search results
```

Example project settings:

```json
{
  "knowledgeGraph": {
    "enabled": true,
    "autoUpdate": true,
    "embeddings": {
      "enabled": true,
      "provider": "openai-compatible",
      "baseUrl": "http://127.0.0.1:1234/v1",
      "model": "text-embedding-embeddinggemma-300m"
    }
  }
}
```

When `knowledge_graph_embed` is called without explicit provider settings, the runtime checks `.tastecode/settings.json` and uses `knowledgeGraph.embeddings` when enabled. The provider can also be passed directly in tool input with `provider`, `model`, and `base_url` / `baseURL`.

## Reference Findings

`code-review-graph` is useful because it treats code context as a graph, not a file tree. Its README describes the core loop as AST parsing with Tree-sitter, incremental change tracking, and MCP tools that provide precise context to AI assistants. It stores functions, classes, imports, calls, inheritance, test coverage, flows, communities, and search indexes in SQLite under a local project directory. Its review path computes blast radius from changed files and returns a minimal review set.

The reference implementation has several ideas worth copying:

- Local-first storage: SQLite in a project-local directory.
- Tree-sitter-based parsing across many languages.
- Incremental updates keyed by file hashes and git diffs.
- Graph nodes for files, classes, functions, tests, and types.
- Graph edges for calls, imports, inheritance, containment, tests, and general dependencies.
- Blast-radius analysis by BFS over forward and reverse edges.
- Token-oriented context assembly instead of raw file dumping.
- MCP/tool surfaces for build, query, impact radius, review context, graph stats, flows, communities, architecture overview, and search.
- Conservative impact analysis: prefer recall over precision for review safety.

Important limitations to carry forward:

- Graph context can be larger than naive context for tiny single-file changes.
- Search quality depends on ranking and naming conventions.
- Flow detection is language/framework-sensitive.
- Conservative blast radius can over-predict impact.

## TasteCode Starting Point

TasteCode already has pieces that can host this feature:

- `go/internal/prompt/explorer_provider.go` gathers workspace context for prompts through `ExplorerContextProvider`.
- `go/internal/explorer` produces a parallel codebase snapshot.
- `go/internal/runtime/codebase_scanner.go` estimates project size and complexity.
- `go/internal/runtime/tool_registry.go` and `mvp_tool_specs.go` expose built-in tools.
- `go/internal/runtime/mcp_tool_bridge.go` can make external MCP tools first-class runtime tools.
- `go/internal/runtime/conversation.go` already supports prompt-context invalidation when mutating tools run.
- `go/internal/runtime/conversation.go` now has relevance-aware compaction; a graph can provide stronger relevance signals than lexical overlap.

The missing layer is a durable symbol and dependency index that the prompt builder, tools, review mode, automation mode, and GSD can query.

## Goals

1. Reduce provider prompt-processing cost by replacing broad file-tree context with graph-selected context.
2. Improve reviews by showing changed symbols, impacted callers/callees, affected tests, and risk signals.
3. Improve coding turns by retrieving relevant files/functions before reading whole files.
4. Keep all data local and deterministic by default.
5. Make graph usage optional and degrade cleanly to the existing explorer snapshot.

## Non-Goals

- Do not require a cloud vector database.
- Do not require embeddings for v1.
- Do not replace `grep_search`, `glob_search`, or LSP.
- Do not build a full semantic type checker in v1.
- Do not block normal turns if graph indexing fails.

## Proposed Architecture

```text
Workspace files
  |
  v
Graph indexer
  |
  v
Go parser + lightweight TypeScript/JavaScript/Python parsers
  |
  v
SQLite graph store
  |
  v
Graph query service
  |
  +--> Runtime tools
  +--> Prompt context provider
  +--> Review / automation / GSD

Write/edit/bash/git activity
  |
  v
Stale detection through file hashes
  |
  v
knowledge_graph_update full rebuild when needed
```

## Storage

Use project-local storage:

```text
.tastecode/graph/
  graph.db
  graph.db-wal
  graph.db-shm
  index-state.json
```

SQLite should use WAL mode so read queries can run while incremental updates are pending.

Initial schema:

```sql
CREATE TABLE nodes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL,
  name TEXT NOT NULL,
  qualified_name TEXT NOT NULL UNIQUE,
  file_path TEXT NOT NULL,
  line_start INTEGER,
  line_end INTEGER,
  language TEXT,
  parent_name TEXT,
  signature TEXT,
  is_test INTEGER DEFAULT 0,
  file_hash TEXT,
  extra TEXT DEFAULT '{}',
  updated_at INTEGER NOT NULL
);

CREATE TABLE edges (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL,
  source_qualified TEXT NOT NULL,
  target_qualified TEXT NOT NULL,
  file_path TEXT NOT NULL,
  line INTEGER DEFAULT 0,
  confidence REAL DEFAULT 1.0,
  confidence_tier TEXT DEFAULT 'extracted',
  extra TEXT DEFAULT '{}',
  updated_at INTEGER NOT NULL
);

CREATE TABLE metadata (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE VIRTUAL TABLE nodes_fts USING fts5(
  name,
  qualified_name,
  file_path,
  signature,
  content='nodes',
  content_rowid='id',
  tokenize='porter unicode61'
);
```

Indexes:

- `nodes(file_path)`
- `nodes(kind)`
- `nodes(qualified_name)`
- `edges(source_qualified)`
- `edges(target_qualified)`
- `edges(kind)`
- `edges(source_qualified, kind)`
- `edges(target_qualified, kind)`

## Node and Edge Model

Node kinds:

- `File`
- `Package`
- `Class`
- `Struct`
- `Interface`
- `Function`
- `Method`
- `Type`
- `Test`
- `Config`
- `Document`

Edge kinds:

- `CONTAINS`
- `CALLS`
- `IMPORTS_FROM`
- `IMPLEMENTS`
- `INHERITS`
- `TESTED_BY`
- `REFERENCES`
- `DEPENDS_ON`
- `GENERATES`

Each edge should include confidence:

- `extracted`: directly parsed from AST or Go parser.
- `inferred`: derived from naming, file layout, or test conventions.
- `ambiguous`: unresolved call/import target.

## Parser Strategy

Use native Go parsers first where they are reliable:

- Go: `go/parser`, `go/ast`, `go/token`.
- JSON/TOML/YAML/package manifests: standard parsers or lightweight structured readers.

Add Tree-sitter support behind an optional parser package for TypeScript, JavaScript, Python, Rust, and other languages. This avoids blocking v1 on CGO or grammar packaging decisions.

Recommended parser interface:

```go
type Parser interface {
    Supports(path string) bool
    ParseFile(ctx context.Context, root string, path string, content []byte) (ParseResult, error)
}

type ParseResult struct {
    Nodes []GraphNode
    Edges []GraphEdge
}
```

## Incremental Indexing

The indexer should support three modes:

- Full build: parse all included files.
- Incremental update: hash changed files and only reparse changed files.
- Git diff update: parse changed files plus known dependents.

Triggers:

- Explicit tool call: `knowledge_graph_build`.
- On mutating runtime tools: queue files touched by `write_file`, `edit_file`, notebook edits, and safe bash operations when file changes are detectable.
- Git commands: after successful commit, merge, checkout, or branch switch, mark graph stale.
- Startup: if graph exists but metadata root hash differs, mark stale but do not block turns.

Do not update synchronously inside every edit. Queue and debounce updates so the TUI remains responsive.

## Runtime Tools

Add built-in tools in `go/internal/runtime`:

- `knowledge_graph_build`: build or update graph.
- `knowledge_graph_status`: graph stats, stale state, parser coverage.
- `knowledge_graph_query`: callers/callees/importers/imports/tests/file summary.
- `knowledge_graph_search`: FTS search over symbols/files.
- `knowledge_graph_impact`: blast radius for changed files or symbols.
- `knowledge_graph_review_context`: compact review context for changed files.
- `knowledge_graph_related_context`: find relevant files/symbols for a natural language task.

Tool permissions:

- Build/update: `workspaceWrite` only if it writes `.tastecode/graph`; otherwise still effectively workspace write because it creates local state.
- Query/search/impact/review context/status: `readOnly`.

The first tool set should be built-in rather than MCP-only. TasteCode can still expose the graph over MCP later.

## Prompt Integration

Extend `ExplorerContextProvider` with optional graph awareness:

```go
type GraphContextProvider interface {
    RelatedContext(ctx context.Context, query string, budget GraphContextBudget) (GraphContext, error)
    ReviewContext(ctx context.Context, changedFiles []string, budget GraphContextBudget) (GraphContext, error)
}
```

Prompt builder usage:

- Normal coding turn: include a compact graph summary only when the current input maps to known symbols/files.
- Review turn: call impact/review context first.
- Automation/GSD: seed phase agents with graph communities, impacted files, and tests.
- Compaction: use graph relevance to decide whether older context is related to the current task.

The graph context should be bounded and structured:

```text
Graph context:
- Query: improve provider streaming response handling
- Matched symbols:
  - go/internal/api/openai_compat.go::streamChatCompletions
  - go/internal/runtime/conversation.go::RunTurn
- Impact radius:
  - callers...
  - tests...
- Suggested reads:
  - go/internal/api/openai_compat.go
  - go/internal/runtime/conversation.go
```

## Review and GSD Integration

Review mode should use:

- `knowledge_graph_impact` to identify changed symbols, dependent callers, and tests.
- `knowledge_graph_review_context` to assemble source snippets and risk guidance.
- Existing `grep_search` and `read_file` only after graph suggests target files.

GSD and automation should use:

- Architecture/discovery phases: graph status, communities, hub nodes, large functions.
- Implementation phases: related context and impact radius.
- Verification phases: affected tests and untested hotspots.
- Reviewer/QA lanes: graph review context instead of broad file scanning.

## Algorithms

### Impact Radius

1. Seed from changed files or explicit symbols.
2. Expand contained symbols inside changed files.
3. Traverse forward and reverse edges up to depth 2 by default.
4. Include direct tests via `TESTED_BY`.
5. Rank files by:
   - Changed file: +100
   - Direct caller/callee: +50
   - Test file: +40
   - Edge confidence: multiply by confidence
   - Distance penalty: divide by hop count + 1

### Related Context

1. FTS search over names, qualified names, file paths, and signatures.
2. Optional lexical fallback over file paths and recent files.
3. Expand one hop through imports/calls/tests.
4. Return ranked symbols and files under a token budget.

### Graph-Aware Compaction

Replace the current lexical-only relevance signal with:

- Current user task -> graph query terms.
- Old session mentioned files/symbols -> graph nodes.
- If old context nodes do not intersect current related graph neighborhood and old context dominates token budget, compact old context.

## Phased Implementation

### Phase 0: Buildable Go Graph Pilot

Purpose: ship a working local graph quickly without introducing SQLite or Tree-sitter dependency risk.

Scope:

- Add `go/internal/knowledgegraph`.
- Parse Go files with `go/parser`, `go/ast`, and `go/token`.
- Store a project-local JSON index at `.tastecode/graph/graph.json`.
- Track file hashes, nodes, edges, build time, stale metadata, and language counts.
- Add runtime tools for build, status, and symbol search.

Implementation tasks:

1. Define graph types: `Graph`, `Node`, `Edge`, `Stats`, `SearchResult`.
2. Add a file collector that respects existing TasteCode noise directories: `.git`, `node_modules`, `vendor`, `dist`, `build`, `.tastecode/graph`, etc.
3. Parse Go files:
   - File node for every `.go` file.
   - Package node per package/file combination.
   - Function and method nodes from `ast.FuncDecl`.
   - Type nodes for structs, interfaces, aliases, and other type specs.
   - Test nodes for `_test.go` functions beginning with `Test`, `Benchmark`, `Fuzz`, or `Example`.
   - Import edges from file to import path.
   - Contains edges from file/package/type to contained symbols.
   - Call edges from functions/methods to selector or identifier call targets with `ambiguous` confidence.
4. Persist index to `.tastecode/graph/graph.json` atomically.
5. Add runtime tools:
   - `knowledge_graph_build`
   - `knowledge_graph_status`
   - `knowledge_graph_search`
6. Add tests for parser, index build, status, search, and runtime handlers.

Acceptance:

- `knowledge_graph_build` creates `.tastecode/graph/graph.json`.
- `knowledge_graph_status` reports file/node/edge/language counts.
- `knowledge_graph_search` returns matching Go symbols and files.
- Existing runtime tests continue to pass.

Exit criteria:

- The first graph-backed tool path works inside TasteCode.
- The JSON index schema is close enough to the planned SQLite schema to migrate without changing tool contracts.

### Phase 1: SQLite Graph Store

Purpose: make the graph durable and queryable without changing the Phase 0 runtime tool contracts.

Scope:

- Add a pure-Go SQLite driver so TasteCode can ship without CGO requirements.
- Store the primary index at `.tastecode/graph/graph.db`.
- Keep `.tastecode/graph/graph.json` as a compatibility export while SQLite becomes the source of truth.
- Keep the Go parser from Phase 0.
- Add nodes, edges, metadata, and FTS5 tables.
- Enable WAL mode, busy timeout, and indexes for source/target/kind lookups.
- Read SQLite first, then fall back to the Phase 0 JSON index when no database exists.

Implementation tasks:

1. Add `modernc.org/sqlite` pinned to a Go 1.24-compatible version.
2. Add `DefaultDBPath`, SQLite schema setup, and graph DB open helpers.
3. Persist graph builds inside one transaction:
   - Clear old node, edge, metadata, and FTS rows.
   - Insert parsed nodes and edges with stable IDs.
   - Store schema version, root, build time, language counts, and file hashes in metadata.
4. Add FTS5 rows for node name, qualified name, file path, and signature.
5. Make `knowledge_graph_build` return the SQLite path.
6. Make status/search read `.tastecode/graph/graph.db` when present.
7. Keep JSON rebuild/export compatibility so old pilot indexes do not require a migration command.
8. Add tests that verify DB creation, load, status, and search.

Acceptance:

- `knowledge_graph_build` creates `.tastecode/graph/graph.db`.
- `knowledge_graph_status` reports nodes, edges, languages, stale status.
- Go test fixtures produce stable nodes and edges.
- JSON pilot indexes can be rebuilt into SQLite without user intervention.

Exit criteria:

- The graph package can build, load, status-check, and search from SQLite.
- Runtime tool JSON contracts remain stable from Phase 0.
- Existing full test suite passes with SQLite enabled.

### Phase 2: Runtime Query Tools

Purpose: make the graph useful during coding, review, automation, and GSD without requiring broad file scans first.

Scope:

- Keep Phase 0 build/status/search tool contracts stable.
- Add graph APIs that load from SQLite when available and fall back to JSON.
- Implement relationship queries on top of existing node/edge data.
- Implement conservative impact traversal using forward and reverse graph edges.
- Implement compact review and related-context assemblers.

Implementation tasks:

1. Add query result types for resolved nodes, callers, callees, imports, importers, tests, contained nodes, and files.
2. Add an in-memory graph index after load:
   - qualified name -> node
   - file path -> nodes
   - source -> outgoing edges
   - target -> incoming edges
   - container -> contained nodes
   - directory -> tests
3. Implement `knowledge_graph_query`:
   - Resolve by name, qualified name, file path, or signature.
   - Return callers/callees from `CALLS` edges.
   - Return imports/importers from `IMPORTS_FROM` edges.
   - Return contained nodes from `CONTAINS` edges.
   - Return related tests from the same directory for the first slice.
4. Implement `knowledge_graph_impact`:
   - Seed from changed files and/or symbols.
   - Expand both incoming and outgoing edges up to bounded depth.
   - Rank impacted files by seed status, distance, and test nodes.
   - Return missing seeds explicitly.
5. Implement `knowledge_graph_review_context`:
   - Wrap impact analysis.
   - Return suggested reads under `max_files`.
   - Emit risk signals when tests or seeds are missing.
6. Implement `knowledge_graph_related_context`:
   - Start from FTS/search results.
   - Expand one graph hop.
   - Return matched symbols plus suggested reads.
7. Register all Phase 2 tools as read-only and parallel-safe:
   - `knowledge_graph_query`
   - `knowledge_graph_impact`
   - `knowledge_graph_review_context`
   - `knowledge_graph_related_context`
8. Add runtime aliases and tests for the new built-ins.

Acceptance:

- Queries are read-only and parallel-safe.
- Tests cover alias lookup, file path lookup, and missing graph fallback.
- Impact results include symbols, files, tests, distance, and confidence.

Exit criteria:

- A built graph can answer relationship, impact, review-context, and related-context requests through runtime tools.
- Review and GSD can use these tools before broad grep/read in later phases.
- Existing full test suite passes.

### Phase 3: Prompt Context Integration

Purpose: let normal assistant turns benefit from the graph automatically, without requiring the model to call graph tools before every useful answer.

Scope:

- Extend `ExplorerContextProvider` to use graph context when available.
- Keep existing explorer/file-tree fallback when graph is missing or query matching fails.
- Add compact graph status to workspace context.
- Add task-specific graph context rendering for the current user turn.
- Add runtime invalidation after mutating tools and graph rebuilds.
- Add graph-aware relevance protection for compaction.

Implementation tasks:

1. Add graph status to workspace info:
   - fresh/stale state
   - node count
   - edge count
   - build time
2. Add `GetTaskContext(query string)` to the explorer provider:
   - Check graph status.
   - Use `RelatedContextFor` for the current user input.
   - Render matched symbols and graph suggested reads.
   - Mark stale graph context clearly so the assistant verifies with reads.
3. Extend runtime system prompt enrichment:
   - Extract the latest user message from the session.
   - If the prompt provider supports task context, append a bounded `## Task Context` section.
   - Keep host environment context unchanged.
4. Invalidate prompt context after `knowledge_graph_build` as well as existing mutating tools.
5. Improve relevance compaction:
   - Build graph task terms from task context when available.
   - Preserve older compactable context when graph terms overlap older context more than recent unrelated context.
   - Keep lexical relevance behavior as fallback.
6. Add tests for:
   - Graph status in explorer workspace info.
   - Task graph context rendering.
   - Runtime system prompt task context injection.
   - Graph-aware relevance compaction preserving related older context.

Acceptance:

- For a task mentioning a known function/file, prompt context includes graph-ranked files.
- For no graph or stale graph, existing behavior remains unchanged.
- Prompt context stays within configured token budget.

Exit criteria:

- Normal turns can receive graph-ranked context automatically.
- Missing graph does not break prompt building.
- Relevance compaction can use graph signals before dropping old context.
- Existing full test suite passes.

### Phase 4: Review and Automation Integration

Purpose: make graph context part of the default quality workflow, especially review, QA, automation, and GSD execution.

Scope:

- Make review flows prefer `knowledge_graph_review_context` when graph tools are available.
- Make autonomous/automation/GSD lanes ask graph tools before broad grep/read.
- Add graph-informed QA/reviewer prompts.
- Add graph stats to automation phase profiles when graph exists.
- Add GSD verification guide lines that prefer graph impact/search before broad scanning.

Implementation tasks:

1. Add graph metadata to automation phase profiles:
   - graph exists
   - stale state
   - node count
   - edge count
   - build time
2. Add graph-first instructions to automation lane prompts:
   - `knowledge_graph_status` for graph freshness.
   - `knowledge_graph_related_context` for research/implementation lanes.
   - `knowledge_graph_impact` and `knowledge_graph_review_context` for QA/reviewer lanes.
3. Add graph-first instructions to autonomous coworker lane prompts so custom/default teams share the same review behavior.
4. Update live GSD autonomous execution prompt to use graph tools before broad exploration and for QA/review.
5. Update GSD code-review workflow:
   - Call `knowledge_graph_status` after file scope is computed.
   - Call `knowledge_graph_review_context` when graph exists.
   - Map review depth to graph depth and max files.
   - Treat stale graph output as hints requiring direct file verification.
6. Update GSD verify-work workflow to seed QA checkpoints from graph impact/review context.
7. Add tests for automation graph profile, automation lane graph guidance, autonomous prompt guidance, and GSD live prompt guidance.

Acceptance:

- Review output includes changed symbols, impact radius, affected tests, and suggested reads.
- Automation phase profiles include graph stats when graph exists.
- Reviewer/QA lanes use graph review context for changed files.

Exit criteria:

- Automation and autonomous agents are instructed to use graph tools before broad scans.
- GSD code review and verification workflows include graph-first review context.
- Existing full test suite passes.

### Phase 5: Incremental Updates and Watch Hooks

Purpose: keep graph context usable as files change, while avoiding synchronous rebuilds inside every edit.

Scope:

- Use file hashes from the SQLite/JSON index to detect stale, missing, changed, and untracked Go files.
- Add an explicit refresh tool that no-ops when the graph is fresh.
- Treat graph rebuild/update tools as prompt-context mutators.
- Guide automation/GSD to refresh stale graphs before graph-backed review when workspace-write tools are available.
- Keep full rebuild as the first implementation of update; row-level changed-file updates remain a later optimization.

Implementation tasks:

1. Add `UpdateResult` with before/after status, update reason, and optional build result.
2. Implement `knowledgegraph.Update(root, force)`:
   - Resolve root.
   - Call `Status`.
   - No-op with reason `fresh` when the graph exists and is not stale.
   - Build when graph is missing.
   - Build when status is stale.
   - Build when `force=true`.
3. Add runtime tool `knowledge_graph_update`:
   - Inputs: `cwd`, `root`, `force`.
   - Permission: `workspace-write`.
   - Output: `UpdateResult`.
4. Add Rust-compatible/canonical alias support for `KnowledgeGraphUpdate`.
5. Mark `knowledge_graph_update` as a prompt-context mutator.
6. Update automation/autonomous/GSD guidance to call `knowledge_graph_update` when status is stale and writes are allowed.
7. Add tests for stale update, fresh no-op, runtime handler output, alias dispatch, and graph guidance text.

Acceptance:

- Editing one Go file makes `knowledge_graph_status` report stale through hash comparison.
- `knowledge_graph_update` refreshes stale/missing graph indexes and no-ops when fresh.
- Status reports `stale: true` after known mutating operations until update completes.
- Failed updates do not break normal assistant turns.

Exit criteria:

- Agents have a safe, explicit graph refresh path.
- Graph-backed review flows can refresh before computing context.
- Existing full test suite passes.

### Phase 6: Multi-Language and Communities

Purpose: expand graph value beyond Go-only projects and provide architecture-level context for discovery and planning.

Scope:

- Add dependency-light parsers for TypeScript, JavaScript, and Python.
- Keep the parser conservative and confidence-labeled until Tree-sitter is introduced.
- Add lightweight package/module clustering by top-level directory.
- Add hub detection from graph degree.
- Add architecture overview generation and runtime access.

Implementation tasks:

1. Replace the Go-only collector with a supported source collector:
   - Go: `.go`
   - TypeScript: `.ts`, `.tsx` excluding `.d.ts`
   - JavaScript: `.js`, `.jsx`, `.mjs`, `.cjs`
   - Python: `.py`
2. Keep `collectGoFiles` as a compatibility helper over the broader source collector.
3. Add lightweight parser for TypeScript/JavaScript:
   - File node.
   - Module/package node.
   - Class nodes.
   - Function nodes from `function` declarations and arrow-function assignments.
   - Import edges from `import ... from`, side-effect imports, and `require(...)`.
   - Ambiguous call edges from simple call expressions.
4. Add lightweight parser for Python:
   - File node.
   - Module/package node.
   - Class nodes.
   - Function nodes.
   - Test nodes for `test_*`.
   - Import edges from `import` and `from ... import`.
   - Ambiguous call edges from simple call expressions.
5. Add `ArchitectureOverviewFor`:
   - Language counts.
   - Node/edge/file stats.
   - Top-level directory communities.
   - Hub nodes by in/out degree.
   - Likely entry points.
6. Add runtime tool `knowledge_graph_architecture`.
7. Add architecture/discovery guidance to automation, autonomous, and GSD live prompts.
8. Add tests for TypeScript, JavaScript, Python, architecture overview, runtime handler output, and aliases.

Acceptance:

- TypeScript and JavaScript projects produce functions/classes/import edges.
- Architecture overview identifies top packages/modules and high-coupling areas.

Exit criteria:

- Mixed Go/TS/JS/Python workspaces produce a single graph.
- Architecture/discovery lanes can call `knowledge_graph_architecture`.
- Existing full test suite passes.

### Phase 7: Optional Embeddings

Purpose: add semantic search as an opt-in extension without making graph search depend on network calls or embedding providers.

Scope:

- Keep FTS and lexical graph search as the default.
- Add a separate SQLite embedding table.
- Add a local deterministic hashed-vector provider that requires no network.
- Add OpenAI-compatible provider integration for explicitly configured local or remote embedding endpoints.
- Make embedding build/search explicit tools so users control time and storage cost.

Implementation tasks:

1. Add `node_embeddings` table:
   - `node_id`
   - `provider`
   - `model`
   - `dimensions`
   - JSON vector
   - `updated_at`
2. Clear stale embeddings on graph rebuild so vectors never refer to removed nodes.
3. Add local provider defaults:
   - provider: `local-hash`
   - model: `lexical-v1`
   - dimensions: 128
4. Implement `BuildEmbeddings`:
   - Load the graph.
   - Build deterministic hashed vectors from node kind/name/qualified name/path/language/signature.
   - Store vectors in `node_embeddings`.
5. Implement OpenAI-compatible embeddings:
   - POST batches to `{base_url}/embeddings`.
   - Accept `provider=openai-compatible`, `model`, and `base_url` / `baseURL`.
   - Read project defaults from `.tastecode/settings.json` under `knowledgeGraph.embeddings` when runtime tool inputs omit provider options.
   - Store the actual returned vector dimension.
6. Implement `SearchEmbeddings`:
   - Build a local query vector.
   - For OpenAI-compatible embeddings, request a query embedding from the configured endpoint.
   - Rank nodes by cosine similarity.
   - Blend lexical match score as a small boost.
7. Add runtime tools:
   - `knowledge_graph_embed`
   - `knowledge_graph_semantic_search`
8. Mark embedding build as workspace-write and semantic search as read-only.
9. Add tests for local embedding build, OpenAI-compatible embedding build, semantic search, runtime settings fallback, runtime handlers, aliases, and optional live endpoint verification.

Acceptance:

- Feature is disabled by default.
- Search works without network or embedding dependencies.
- OpenAI-compatible embeddings work when configured.

Exit criteria:

- Normal graph search still works without embeddings.
- Users can explicitly build local embeddings and semantic-search them.
- Users can explicitly build provider embeddings from a configured OpenAI-compatible endpoint.
- Existing full test suite passes.

### Phase 8: MCP and Multi-Repo

Purpose: make the graph usable by external MCP/resource adapters and by users who intentionally work across related repositories.

Scope:

- Keep built-in runtime graph tools as the source of truth.
- Add a bounded graph export API for MCP/resource adapters.
- Add an MCP manifest API that describes the graph tool surface without duplicating implementations.
- Add opt-in multi-root search over already-built graph indexes.
- Report per-root failures without failing the whole multi-repo search.

Implementation tasks:

1. Add graph export result types with format, schema version, root, language coverage, stats, and optional bounded nodes/edges.
2. Implement `ExportGraph` on top of `LoadGraphDefault` with conservative default caps.
3. Add `MCPManifest` with graph tool descriptors and resource URIs for thin MCP adapters.
4. Add `SearchMulti`:
   - Require explicit roots.
   - Resolve and deduplicate roots.
   - Call existing `Search` for each root.
   - Return per-root errors and aggregate count.
5. Add runtime tools:
   - `knowledge_graph_export`
   - `knowledge_graph_multi_search`
   - `knowledge_graph_mcp_manifest`
6. Mark all Phase 8 runtime tools as read-only and parallel-safe.
7. Add tests for bounded export, manifest, multi-repo search, runtime handlers, and aliases.

Acceptance:

- Existing runtime tools remain the source of truth.
- MCP surfaces are thin adapters over internal graph APIs.
- Multi-repo search is opt-in.
- Export output is bounded by caller-provided limits.
- Multi-root search works across separate built graph indexes.

Exit criteria:

- External MCP adapters can discover graph tools/resources without owning graph logic.
- Users can search related repositories only by explicitly passing roots.
- Existing full test suite passes.

## Package Layout

```text
go/internal/knowledgegraph/
  doc.go
  embeddings.go
  export.go
  parser_lightweight.go
  parser_go.go
  query.go
  sqlite_store.go
  store.go
  time.go
  types.go
```

Runtime integration:

```text
go/internal/runtime/knowledge_graph_tools.go
go/internal/runtime/mvp_tool_specs.go
go/internal/runtime/tool_registry.go
go/internal/runtime/tool_executor.go
go/internal/runtime/automation.go
go/internal/runtime/autonomous.go
go/internal/prompt/explorer_provider.go
cmd/tastecode/main.go
```

## Configuration

Suggested settings:

```json
{
  "knowledgeGraph": {
    "enabled": true,
    "autoBuild": false,
    "autoUpdate": true,
    "storageDir": ".tastecode/graph",
    "maxImpactDepth": 2,
    "maxContextFiles": 20,
    "maxContextTokens": 4000,
    "languages": ["go", "typescript", "javascript", "python"],
    "embeddings": {
      "enabled": false,
      "provider": "openai-compatible",
      "baseUrl": "http://127.0.0.1:1234/v1",
      "model": "text-embedding-model"
    }
  }
}
```

Defaults should be conservative:

- Graph disabled until build is requested or config enables it.
- No cloud embedding calls by default.
- Query tools work only after graph exists.

## Risks and Mitigations

| Risk | Mitigation |
| --- | --- |
| Graph stale after edits | Mark stale on mutating tools, debounce updates, show stale status in query output. |
| Parser misses dynamic calls | Use confidence tiers and do not hide uncertainty. |
| Tiny tasks get more graph overhead than direct reads | Use graph only when repo size or task scope warrants it. |
| SQLite contention | WAL mode, short write transactions, background update queue. |
| Multi-language parser complexity | Ship Go parser first; add Tree-sitter adapter later. |
| Prompt bloat from graph metadata | Strict budgets and ranked context rendering. |

## Initial Milestone Recommendation

Start with a Go-only built-in graph. TasteCode itself is Go-heavy, so this proves value immediately without taking on Tree-sitter packaging risk. The first usable slice should be:

1. `knowledge_graph_build`
2. `knowledge_graph_status`
3. `knowledge_graph_search`
4. `knowledge_graph_impact`
5. `knowledge_graph_review_context`

Then wire review and automation/GSD to call those tools before broad codebase exploration.
