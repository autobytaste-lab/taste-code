# Applying `autobytaste-lab/codegraph` in TasteCode

Date: 2026-05-21  
Source reviewed: <https://github.com/autobytaste-lab/codegraph> at `c3f1e27`  
Local research checkout: `.tastecode/research/codegraph`  
Primary TasteCode areas reviewed: `go/internal/knowledgegraph`, `go/internal/runtime/knowledge_graph_tools.go`, `go/internal/mcp`, `.planning/codebase/*`

## Goal

Evaluate how TasteCode should apply [`autobytaste-lab/codegraph`](https://github.com/autobytaste-lab/codegraph) to improve repository understanding, reduce expensive broad file exploration, and strengthen agent/team workflows with always-fresh semantic code intelligence.

The short recommendation is: **do not immediately replace TasteCode's Go knowledge graph with CodeGraph. Instead, add CodeGraph as an optional external MCP/provider-backed graph engine, benchmark it against the current Go graph, then progressively adopt its stronger extraction, watch/sync, context-building, and affected-test features where it demonstrably improves TasteCode.**

## CodeGraph research summary

`codegraph` is a local-first Node/TypeScript package distributed as `@colbymchenry/codegraph`.

Important observed properties:

- **Runtime**: Node.js `>=20 <25`.
- **Storage**: per-project `.codegraph/codegraph.db` SQLite database with FTS5-style search.
- **Indexing model**: deterministic AST extraction using tree-sitter, not AI summaries.
- **Main CLI**:
  - `codegraph install`
  - `codegraph init [path]`
  - `codegraph index [path]`
  - `codegraph sync [path]`
  - `codegraph status [path]`
  - `codegraph query <search>`
  - `codegraph files [path]`
  - `codegraph context <task>`
  - `codegraph affected [files...]`
  - `codegraph serve --mcp`
- **MCP tools**:
  - `codegraph_search`
  - `codegraph_context`
  - `codegraph_callers`
  - `codegraph_callees`
  - `codegraph_impact`
  - `codegraph_node`
  - `codegraph_files`
  - `codegraph_status`
- **Supported languages** include TypeScript, JavaScript, Python, Go, Rust, Java, C#, PHP, Ruby, C/C++, Swift, Kotlin, Dart, Svelte, Liquid, Pascal/Delphi, and related framework route extraction.
- **Freshness**: CodeGraph's MCP server watches the project with native file events and debounced incremental sync.
- **Benchmarked value proposition** in its README: median reductions of roughly 35% cost, 59% tokens, 49% wall time, and 70% tool calls across several real codebases. The README cautions that wins are larger on bigger repos and smaller on small repos.
- **Context discipline**: CodeGraph has explicit guidance that large `codegraph_context`/`codegraph_explore`-style calls should not be dumped into the main session unnecessarily. Lightweight search/call graph tools are safer in the main session; heavy source context belongs in exploration lanes or bounded task workflows.

## Current TasteCode knowledge graph shape

TasteCode already has a first-party Go knowledge graph:

- `go/internal/knowledgegraph/doc.go` says the current implementation parses Go files with the standard library and stores the primary index in SQLite under `.tastecode/graph`, plus a JSON compatibility export.
- `go/internal/knowledgegraph/config.go` supports `knowledgeGraph` settings in `.tastecode/settings.json`, `.tastecode.json`, and user config:
  - `enabled`
  - `autoBuild`
  - `autoUpdate`
  - `storageDir`
  - `maxImpactDepth`
  - `maxContextFiles`
  - `maxContextTokens`
  - `languages`
  - embeddings settings.
- `go/internal/runtime/knowledge_graph_tools.go` exposes builtin tools:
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
- Autonomous and automation prompts already tell lanes to use TasteCode's graph before broad grep/read scans.
- The current `.planning/codebase/STACK.md` notes a recent graph with 983 files, 18,802 nodes, and 103,914 edges, but also warns that generated/local paths such as `.tastecode` and plugin-builder artifacts can pollute graph interpretation.

This means the opportunity is not "add a graph from scratch." It is to decide where CodeGraph should become:

1. an **external MCP graph provider** managed by TasteCode,
2. an **alternative backend** behind existing TasteCode `knowledge_graph_*` tools,
3. a **source of implementation ideas** for TasteCode's Go graph, or
4. eventually, a **replacement** for selected extraction/query paths.

## Strategic fit for TasteCode

### Strong fit areas

1. **Multi-language indexing**

   TasteCode is no longer only Go. It includes Go runtime code, Flutter/Dart clients, Python plugin drivers, JavaScript/landing assets, Markdown planning docs, generated plugin MCP repos, and local runtime artifacts. CodeGraph's tree-sitter language coverage maps better to this mixed repo than the current Go-first graph.

2. **MCP-native consumption**

   TasteCode already has MCP client/host infrastructure under `go/internal/mcp`, plugin MCP manifests, MCP marketplace/provider UI, and runtime MCP tool bridging. Running `codegraph serve --mcp` as a managed local MCP server is the lowest-risk integration path.

3. **Always-fresh graph**

   TasteCode graph freshness currently depends on explicit `knowledge_graph_update` calls and config. CodeGraph's watcher can reduce stale-index behavior during long coding sessions.

4. **Affected-test discovery**

   CodeGraph's `codegraph affected` command can complement TasteCode team/automation QA by selecting focused tests from changed files. This aligns with team lanes, review lanes, and pre-merge verification.

5. **Exploration-cost reduction**

   TasteCode heavily uses multi-agent exploration, GSD codebase maps, automation lanes, and reviewer lanes. CodeGraph's benchmarked value proposition directly targets the expensive broad-search phase these workflows perform.

### Weaker fit / caution areas

1. **Runtime dependency mismatch**

   TasteCode's core runtime is Go. CodeGraph is Node/TypeScript. Making it mandatory would add Node availability, npm package integrity, and Node version management to core local runtime startup.

2. **Tool surface overlap**

   TasteCode already exposes `knowledge_graph_*` tools. Exposing raw CodeGraph tools in parallel could confuse agents unless there is a clear routing/precedence policy.

3. **Path pollution risk**

   Both TasteCode's graph docs and this workspace status show local/generated paths can distort graph results. CodeGraph must be configured with strong default excludes for `.tastecode`, `.dart_tool`, build outputs, plugin-builder checkouts, browser profiles, and generated artifacts.

4. **Context bloat risk**

   CodeGraph can return large source-context payloads. TasteCode should preserve its own context-budget and turn-performance discipline by gating heavy context calls, especially in the main session.

5. **Security and sandboxing**

   Starting a Node MCP server from a managed local runtime needs the same lifecycle, permission, secret, process, and workspace-boundary controls as other MCP providers.

## Recommended application model

### Decision: introduce CodeGraph as an optional managed graph provider first

Add a provider abstraction behind TasteCode's graph tools rather than replacing the Go implementation immediately.

Proposed config shape:

```json
{
  "knowledgeGraph": {
    "enabled": true,
    "engine": "tastecode-go",
    "codegraph": {
      "enabled": false,
      "command": "codegraph",
      "args": ["serve", "--mcp"],
      "storageDir": ".codegraph",
      "autoInit": false,
      "autoIndex": false,
      "preferForLanguages": ["dart", "typescript", "javascript", "python"],
      "exclude": [
        ".git/**",
        ".tastecode/**",
        "go/.tastecode/**",
        "**/.dart_tool/**",
        "**/build/**",
        "**/dist/**",
        "**/node_modules/**",
        "**/.plugin-mcp-builder/**"
      ]
    }
  }
}
```

Suggested `engine` values:

- `tastecode-go`: current behavior and default.
- `codegraph-mcp`: use CodeGraph MCP directly for graph operations when initialized.
- `hybrid`: use TasteCode Go graph for core Go runtime lookups and CodeGraph for multi-language/file-context/affected-test operations.
- `off`: disable graph guidance.

Keep the default as `tastecode-go` until benchmarks prove the hybrid path is stable.

## Integration phases

### Phase 0 — Research and baseline docs

Status: this document.

Deliverables:

- Record CodeGraph capabilities, commands, MCP tools, and constraints.
- Record current TasteCode graph and MCP surfaces.
- Define target architecture and phased plan.

Acceptance:

- This plan exists under `docs/AutoByTaste/plans/`.
- It names concrete source files and risk areas.
- It does not change runtime behavior.

### Phase 1 — Managed MCP provider proof of concept

Goal: run CodeGraph as a managed local MCP provider without changing existing `knowledge_graph_*` tools.

Implementation outline:

1. Add a local MCP provider descriptor for CodeGraph, probably under the MCP provider/plugin marketplace rather than a bundled mandatory plugin.
2. Use command:

   ```bash
   codegraph serve --mcp
   ```

3. Add setup guidance similar to existing MCP setup helpers:

   ```bash
   npm install -g @colbymchenry/codegraph
   codegraph init /path/to/workspace
   codegraph index /path/to/workspace
   ```

4. Surface health in MCP provider UI:
   - executable found/not found,
   - Node version supported/not supported,
   - `.codegraph/codegraph.db` exists/missing,
   - current indexed file/symbol counts from `codegraph_status`.
5. Add user-facing instructions that CodeGraph is local-only and optional.

Files likely involved:

- `go/internal/mcpprovider/*`
- `go/internal/plugin/mcp_manifest.go`
- `go/internal/webui/plugin_mcp_handlers.go`
- Flutter MCP/provider widgets under `clients/flutter/tastecode_ui/lib/src/components/*mcp*`
- Optional docs under `docs/`

Acceptance:

- TasteCode can start/stop CodeGraph as a configured stdio MCP server.
- CodeGraph tools appear as remote MCP tools with clear names and descriptions.
- Missing Node/codegraph binary produces actionable setup guidance, not a crash.
- No existing `knowledge_graph_*` tool behavior changes.

### Phase 2 — Build a graph engine adapter interface

Goal: prepare existing TasteCode graph tools to support multiple backends.

Create an internal interface that captures TasteCode's graph operations independently of implementation:

```go
type GraphEngine interface {
    Status(ctx context.Context, root string) (GraphStatus, error)
    Build(ctx context.Context, root string, opts BuildOptions) (GraphBuildResult, error)
    Update(ctx context.Context, root string, opts UpdateOptions) (GraphUpdateResult, error)
    Search(ctx context.Context, root string, query string, limit int) (GraphSearchResult, error)
    RelatedContext(ctx context.Context, root string, query string, opts ContextOptions) (GraphContextResult, error)
    Impact(ctx context.Context, root string, files []string, symbols []string, depth int) (GraphImpactResult, error)
    Architecture(ctx context.Context, root string, opts ArchitectureOptions) (GraphArchitectureResult, error)
}
```

Initial implementations:

- `TasteCodeGoGraphEngine`: wraps current `go/internal/knowledgegraph` functions.
- `CodeGraphMCPEngine`: invokes CodeGraph MCP tools through TasteCode's managed MCP client layer.
- `HybridGraphEngine`: routes by operation and language.

Acceptance:

- Existing tests for `knowledge_graph_*` still pass with `tastecode-go` engine.
- Engine selection is config-driven and testable with mocks.
- Errors identify which engine failed and how to recover.

### Phase 3 — CodeGraph-backed status/search/context/impact

Goal: map CodeGraph MCP results into existing TasteCode graph tool outputs.

Suggested operation mapping:

| TasteCode tool | CodeGraph equivalent | Notes |
| --- | --- | --- |
| `knowledge_graph_status` | `codegraph_status` | Include engine metadata and freshness. |
| `knowledge_graph_search` | `codegraph_search` | Preserve TasteCode result shape or add `engine` field. |
| `knowledge_graph_related_context` | `codegraph_context` | Strict max-file/max-token limits; avoid huge main-session dumps. |
| `knowledge_graph_impact` | `codegraph_impact` | Map symbol/file inputs carefully. |
| `knowledge_graph_query` | `codegraph_callers`, `codegraph_callees`, `codegraph_node` | Use a small query parser/adapter. |
| `knowledge_graph_review_context` | `codegraph_context` + `codegraph_impact` | Useful for QA/review lanes. |
| `knowledge_graph_architecture` | `codegraph_files` + `codegraph_search`/context | May need TasteCode-side summarization. |

Guardrails:

- Apply TasteCode output budgets before returning CodeGraph context to the model.
- Prefer lightweight search/callers/callees in the main session.
- Route heavy `codegraph_context` only when:
  - called by an exploration/architecture/review lane, or
  - `max_files`/`max_results` is explicitly bounded, or
  - user explicitly requests broad context.

Acceptance:

- A test fixture can run with a mocked CodeGraph MCP server and verify mapping.
- Main-session context output is bounded.
- Stale/missing `.codegraph` produces "initialize/index first" guidance.

### Phase 4 — Index lifecycle and freshness integration

Goal: make CodeGraph initialization/update usable from TasteCode without forcing it.

Features:

- Add `knowledge_graph_build` support for `engine=codegraph-mcp`:
  - if CodeGraph CLI is available, run `codegraph init` and `codegraph index` via a workspace-bounded subprocess, or provide exact manual commands if permissions do not allow it.
- Add `knowledge_graph_update` support via `codegraph sync` or MCP watcher status.
- Add UI status display:
  - graph engine,
  - fresh/stale/missing,
  - last indexed time,
  - file/node/edge counts,
  - excluded path warnings.
- Add `doctor` checks for Node version and CodeGraph binary.

Acceptance:

- Users can enable CodeGraph and see clear init/index/update status.
- Automation lanes can detect CodeGraph availability without repeatedly trying failed commands.
- Workspace boundaries prevent indexing outside the configured root.

### Phase 5 — Apply `codegraph affected` to QA and team workflows

Goal: use CodeGraph to select affected tests for changes.

Integration points:

- Team orchestrator post-merge verification (`go/internal/runtime/team_orchestrator.go`).
- QA/reviewer lane prompts in `go/internal/runtime/autonomous.go` and `automation.go`.
- Potential new builtin helper:
  - `knowledge_graph_affected_tests`
  - or extend `knowledge_graph_impact` with `include_tests: true`.

Suggested flow:

```bash
git diff --name-only HEAD | codegraph affected --stdin --quiet
```

Then map results to verification commands:

- Go: `cd go && go test ./path-or-package`
- Flutter: `cd clients/flutter/tastecode_ui && flutter test test/foo_test.dart`
- JS/landing: package-specific test/check commands

Acceptance:

- Review lanes mention affected tests where available.
- Orchestrator can include affected tests in its verification plan.
- Fail-open behavior is safe: if CodeGraph is missing or affected-test output is empty/untrusted, fall back to existing broad verification commands.

### Phase 6 — Decide whether to port ideas into the Go graph

After benchmarking, decide whether to keep CodeGraph as an optional external engine or port selected ideas into `go/internal/knowledgegraph`.

High-value ideas to port if CodeGraph proves useful:

- Stronger excludes and generated-path filtering.
- Adaptive context budgets based on file count/project size.
- File watcher + debounced incremental sync.
- Framework route nodes/edges.
- More language extractors, especially Dart and Python.
- Affected-test traversal.
- Line-numbered context snippets to avoid follow-up file reads.

Do not port wholesale unless there is a clear reason to avoid the Node runtime; CodeGraph already provides these capabilities as a maintained package.

## Proposed user experience

### Settings

Add a Graph Intelligence section in settings or provider configuration:

- Engine: `TasteCode Go`, `CodeGraph`, `Hybrid`.
- Status: `Ready`, `Missing index`, `Stale`, `CodeGraph not installed`, `Unsupported Node version`.
- Buttons/actions:
  - Install guidance
  - Initialize index
  - Rebuild index
  - Sync now
  - Open graph config
- Excludes preview with warnings if generated folders are not excluded.

### Chat/runtime behavior

When `.codegraph/` exists and CodeGraph is enabled:

- For lightweight lookups, prefer graph search/call relationships before grep/read.
- For broad exploration, route to an exploration lane or bounded `knowledge_graph_related_context` call.
- For review/QA, call impact/review context before selecting tests.
- If graph is missing, ask before initializing unless the user explicitly requested graph setup.

### Documentation

Add or update:

- `docs/knowledge-graph.md` or similar user guide.
- MCP provider setup docs if CodeGraph is listed in marketplace/provider UI.
- Developer docs explaining graph engine selection and adapter tests.

## Benchmark plan

Before changing defaults, run a small internal benchmark against TasteCode:

Questions/tasks:

1. "How does TasteCode execute a tool call end to end?"
2. "How does the MCP provider marketplace connect and expose tools?"
3. "How do team agents launch lanes and orchestrate results?"
4. "How does Flutter chat state receive and render runtime turn events?"
5. "What tests are affected by changing `go/internal/runtime/tool_executor.go`?"

Compare:

- Existing TasteCode Go graph tools.
- CodeGraph MCP tools.
- No graph / grep+read baseline.

Metrics:

- tool calls,
- tokens/context size,
- wall time,
- correctness judged by file/line evidence,
- stale/missing result rate,
- generated-path pollution rate,
- setup/friction issues.

Acceptance to make CodeGraph default for any workflow:

- At least 20% fewer tool calls or materially better multi-language answers in TasteCode tasks.
- No increase in incorrect file recommendations from generated/local paths.
- Clear recovery path for missing Node/codegraph/index.
- Tests cover adapter mapping and failure modes.

## Risks and mitigations

| Risk | Mitigation |
| --- | --- |
| Node dependency makes core runtime brittle | Keep CodeGraph optional; default to current Go graph. |
| Raw CodeGraph tools confuse agents alongside TasteCode tools | Prefer adapter/hybrid engine; document precedence; optionally hide raw tools behind advanced MCP provider mode. |
| Large context output hurts chat performance | Enforce TasteCode context budgets and lane-only heavy exploration guidance. |
| Generated/local files pollute results | Ship aggressive excludes and status warnings. |
| MCP server lifecycle failures | Reuse existing MCP manager health/status and setup guidance. |
| Inconsistent result schemas | Normalize into TasteCode graph result structs and include `engine` metadata. |
| Security/workspace escape | Validate roots, use workspace-bounded process execution, and do not auto-index outside trusted roots. |
| Watcher/index conflicts with TasteCode graph updates | Treat CodeGraph's `.codegraph` as separate storage; do not write into `.tastecode/graph`. |

## Open questions

1. Should `codegraph` be bundled as a managed plugin, an MCP provider template, or only documented as an external optional provider?
2. Should TasteCode expose raw `codegraph_*` tools to users, or only route through normalized `knowledge_graph_*` tools?
3. How should hybrid routing choose between Go graph and CodeGraph for files that both understand?
4. Should CodeGraph index generated plugin checkouts under `.tastecode/plugin-mcp-builder` when the user is explicitly building plugins, or should those always be separate roots?
5. Do we want CodeGraph support in cloud/remote TasteCode deployments, or local-only by policy?
6. Should `codegraph affected` be trusted to select tests automatically, or only used as advisory evidence in review lanes?

## Near-term implementation checklist

- [ ] Add a CodeGraph MCP provider setup document or marketplace descriptor.
- [ ] Add doctor checks for `node`, supported Node major version, and `codegraph` binary.
- [ ] Add default CodeGraph exclude guidance for TasteCode workspaces.
- [ ] Add graph engine config fields while preserving current defaults.
- [ ] Add `GraphEngine` adapter interface and wrap the current Go graph first.
- [ ] Add mocked CodeGraph MCP adapter tests for status/search/context/impact.
- [ ] Add optional UI status surfacing for CodeGraph availability/index status.
- [ ] Run the benchmark plan and record results before changing defaults.

## Bottom line

CodeGraph is a strong fit for TasteCode's multi-agent, multi-language exploration problem, especially because TasteCode already manages MCP servers and already has graph-aware automation prompts. The safest path is incremental:

1. expose CodeGraph as an optional managed local MCP provider,
2. normalize it behind TasteCode's existing `knowledge_graph_*` tools,
3. benchmark it against the existing Go graph,
4. use it first for multi-language context and affected-test selection,
5. only then decide whether hybrid or CodeGraph-backed graph intelligence should become the default.
