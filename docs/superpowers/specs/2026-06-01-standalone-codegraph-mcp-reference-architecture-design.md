# Standalone Code Graph MCP Reference Architecture Design

## Summary

Design a standalone, reusable MCP server that TasteCode can consume like `tiktok-mcp`. The server, tentatively named `codegraph-mcp`, provides a persistent cross-repo knowledge graph focused on local repositories, code plus documentation, and multi-language indexing for Go, TypeScript/JavaScript, Python, and Markdown/docs.

The design uses a shard registry architecture: a small global registry tracks repositories and status, while each repository owns an isolated SQLite graph shard. Cross-repo search fans out across shards and merges results. Repositories remain mostly independent in the MVP; cross-repo search is the primary bridge rather than materialized cross-repo dependency edges.

## Goals

- Provide a standalone Go stdio MCP server consumable by TasteCode as an external plugin-owned MCP server.
- Persist code and documentation knowledge graphs across multiple local repositories.
- Support local path indexing in the MVP while preserving registry/API fields for future remote Git clone/sync.
- Treat documentation and planning files as first-class graph nodes from the start.
- Support Go, TypeScript/JavaScript, Python, and Markdown/docs in the MVP.
- Keep repo graph data isolated with one shard database per repo plus a lightweight registry.
- Expose stable MCP tools for repository management, indexing, search, architecture summaries, and export.

## Non-goals

- Implement remote Git clone/sync in the MVP.
- Build a global merged graph database for all repositories.
- Make cross-repo dependency or concept edges central in the MVP.
- Execute repository code during indexing.
- Depend on TasteCode internal packages at runtime.
- Make embeddings-first semantic retrieval the core MVP behavior.

## Architecture

`codegraph-mcp` is a Go binary packaged like `tiktok-mcp`: a plugin-owned stdio server with a `plugin.json` manifest, grouped toolsets, and no dependency on TasteCode internals. TasteCode launches it over stdio as an external MCP server.

The server has five main components.

### MCP transport layer

The transport layer uses `github.com/mark3labs/mcp-go`, matching the existing `tiktok-mcp` pattern. It registers tools under clear toolsets:

- `repos`
- `index`
- `query`
- `architecture`
- `export`

Tool handlers return structured JSON text results with stable response schemas. Handler code should stay thin: validate input, call service interfaces, and format responses.

### Repo registry

The registry is a small SQLite database under a configurable data directory, for example:

```text
~/.local/share/codegraph-mcp/registry.db
```

It tracks repository-level metadata only:

- repo ID
- display name
- local root path
- optional remote URL
- optional default branch
- shard DB path
- index status
- last error
- last indexed commit/hash
- timestamps
- aggregate counts

The registry never stores full graph nodes, documentation sections, or edges.

### Per-repo graph shards

Each repository gets its own SQLite graph database, for example:

```text
~/.local/share/codegraph-mcp/repos/<repo-id>/graph.db
```

A shard contains nodes, edges, document nodes, full-text search tables, parser metadata, file hashes, index run records, and parser diagnostics. Rebuilding a repo replaces only that repo's shard.

### Indexer pipeline

The indexer walks local repository roots, applies ignore rules, parses supported languages, normalizes parser output, and writes a new shard atomically. It supports code and documentation from the first version.

MVP parser coverage:

- Go
- TypeScript/JavaScript
- Python
- Markdown/docs

### Query coordinator

Single-repo tools open one shard. Cross-repo search opens selected shards, runs bounded searches, merges ranked results, and includes repo metadata on every hit. The coordinator treats repositories as mostly independent graphs in the MVP.

Remote Git is represented in registry fields and MCP APIs, but local path indexing is the only MVP behavior.

## Data model

The graph model uses stable language-neutral primitives.

### Repo

Stored in the registry.

Fields:

- `id`
- `name`
- `root_path`
- `remote_url`
- `default_branch`
- `shard_path`
- `status`
- `last_indexed_at`
- `last_commit`
- `last_error`
- aggregate counts

### File node

Represents every indexed source or documentation file.

Fields:

- `qualified_name`
- `repo_id`
- `path`
- `language`
- `kind=file`
- `hash`
- `is_test`
- `size`
- `mtime`

### Symbol node

Represents functions, methods, classes/types, interfaces, modules/packages, constants, and variables where parser support exists.

Fields:

- `kind`
- `name`
- `qualified_name`
- `path`
- `line_start`
- `line_end`
- `signature`
- `parent_qualified_name`
- `language`
- `confidence`

### Document node

Represents Markdown and important text/planning files as first-class graph nodes.

Fields:

- `kind=document|section|heading`
- `title`
- `qualified_name`
- `path`
- `line_start`
- `line_end`
- `anchor`
- `text_excerpt`
- `doc_type`

### Edge

Represents relationships between nodes.

Fields:

- `kind`
- `source_qualified_name`
- `target_qualified_name`
- `path`
- `line`
- `confidence`
- `source_parser`
- `evidence`

## Edge semantics

### Code edges

- `CONTAINS`: file/package/type contains symbol.
- `IMPORTS`: file/module imports another module/package.
- `CALLS`: function/method references another callable when detectable.
- `IMPLEMENTS`: type relationship where parser support is reliable.
- `EXTENDS`: type inheritance/extension relationship where parser support is reliable.
- `TESTS`: test file/symbol relates to target file/symbol using naming and import heuristics.

### Documentation edges

- `HAS_SECTION`: document contains heading/section.
- `MENTIONS_PATH`: doc section mentions a repo path.
- `MENTIONS_SYMBOL`: doc section mentions a symbol-like identifier.
- `REFERENCES_DOC`: doc links to another doc path/anchor.

Cross-repo edges are not central in the MVP. If a doc mentions a path or symbol from another repo, cross-repo search returns the mention as a repo-scoped result rather than materializing a hard cross-shard edge. All references carry confidence and evidence so future versions can safely promote them into cross-repo edges.

## Shard storage

Each graph shard contains:

- `metadata`
- `files`
- `nodes`
- `edges`
- `documents`
- `sections`
- `file_hashes`
- `nodes_fts`
- `docs_fts`
- `index_runs`
- `parser_diagnostics`

The registry database contains only repository-level metadata and status.

## MCP tool surface

### `repos` toolset

#### `codegraph_repo_add`

Inputs:

- `name`
- `path`
- optional `remote_url`
- optional `default_branch`
- optional `index`

Behavior:

- Validates the local path.
- Assigns a repo ID.
- Creates a registry entry.
- Does not index automatically unless `index: true` is passed.

#### `codegraph_repo_list`

Lists registered repositories with status and last indexed metadata.

#### `codegraph_repo_show`

Shows one repository's registry record, shard path, index status, and diagnostics summary.

#### `codegraph_repo_remove`

Removes a repository from the registry. Optional `delete_shard: true` deletes that repository's graph database.

### `index` toolset

#### `codegraph_index_repo`

Indexes or re-indexes one repository.

Inputs:

- `repo_id` or `name`
- optional `force`
- optional `include`
- optional `exclude`

Returns file, node, edge, document, section, duration, and warning counts.

#### `codegraph_index_all`

Indexes all registered repositories, with optional concurrency limit. Returns per-repo results.

#### `codegraph_status`

Summarizes registry status, repo count, stale repo count, failed repo count, and total indexed file count.

### `query` toolset

#### `codegraph_search`

Performs cross-repo or repo-filtered lexical search over symbols, files, and docs.

Inputs:

- `query`
- optional `repos`
- optional `kinds`
- optional `languages`
- optional `max_results`

#### `codegraph_query_node`

Resolves a symbol, file, or doc query inside one repo and returns neighboring nodes and edges, including callers, callees, imports, sections, references, and tests where available.

#### `codegraph_related`

Given a symbol, file, or doc query, returns a compact context bundle: matching nodes, surrounding edges, and suggested files/docs to read. This is useful to agents, but it is built from graph/search rather than embeddings-first retrieval.

### `architecture` toolset

#### `codegraph_architecture`

For one repo, returns communities/modules, entry points, hubs, language breakdown, and doc/spec hotspots. For multiple repos, returns a repo-level summary rather than a merged global graph.

#### `codegraph_repo_map`

Returns a compact tree/module map with file counts, symbol counts, doc counts, and sample important nodes.

### `export` toolset

#### `codegraph_export`

Exports one repo shard or selected search result context as JSON. Supports caps such as `max_nodes` and `max_edges`.

#### `codegraph_backup_registry`

Exports registry metadata without graph shard contents.

Remote Git tool names, such as `codegraph_repo_sync`, are reserved but not implemented in the MVP.

## Indexing pipeline

Indexing runs per repo and writes only that repo's shard.

### 1. Resolve repo

- Load the repo from registry by ID or name.
- Verify the root path exists and is readable.
- Detect Git metadata when available: current commit, branch, and dirty status.

### 2. Discover files

- Walk the repo root.
- Exclude `.git`, build outputs, vendored dependencies, caches, generated directories, binary files, and oversized files.
- Apply user include/exclude patterns.
- Classify candidate files by language/content type.

### 3. Parse

- Go: packages, imports, types, functions, methods, and calls where reliable.
- TypeScript/JavaScript: modules, imports/exports, classes, functions, methods, and lightweight call references.
- Python: modules, imports, classes, functions, methods, and lightweight call references.
- Markdown/docs: heading tree, links, code spans, path mentions, symbol-like mentions, and frontmatter when present.

### 4. Normalize

- Convert parser output into language-neutral nodes and edges.
- Generate stable qualified names.
- Attach confidence and evidence to heuristic edges.
- Record diagnostics instead of failing the entire repo when one file cannot parse.

### 5. Write shard

- Build into a temporary database or transaction.
- Populate graph tables and FTS tables.
- Replace the repo shard atomically on success.
- Update registry status and counts.

### 6. Query

- Single-repo tools open one shard.
- Cross-repo search opens selected shards, runs bounded queries, merges ranked results, and includes repo metadata with each hit.

## Parser design

Parsers use a shared interface:

```go
type Parser interface {
    Language() string
    CanParse(file FileCandidate) bool
    Parse(ctx context.Context, repo Repo, file FileCandidate) (ParsedFile, error)
}
```

Each parser is isolated from storage and MCP concerns. A parser emits normalized nodes, edges, documents, sections, and diagnostics.

MVP parser implementation choices:

- Go standard library AST for Go.
- A lightweight parser adapter or tree-sitter-compatible abstraction for TypeScript/JavaScript.
- A lightweight parser adapter or tree-sitter-compatible abstraction for Python.
- A Go Markdown parser plus custom reference extraction for Markdown/docs.

TypeScript/JavaScript and Python are required MVP languages. Their minimum MVP fidelity is structural indexing: modules, imports, classes, functions, methods, file nodes, and searchable signatures. Richer call/type edges may be incomplete in the MVP, but each parser must emit diagnostics that distinguish unsupported constructs from parse failures.

## Error handling

The server must not let one bad repo or malformed file break the whole service.

MCP tool errors return structured JSON:

```json
{
  "error": {
    "code": "path_not_readable",
    "message": "repository path is not readable",
    "details": {}
  }
}
```

Indexing errors are categorized:

- `repo_not_found`
- `path_not_readable`
- `parse_error`
- `db_error`
- `timeout`
- `unsupported_file`

Per-file parser failures become diagnostics in the shard and warnings in the index result. Fatal repo-level failures update registry status to `failed` with `last_error`. Cross-repo search returns partial results if some shards fail, with a `warnings` list naming skipped repositories.

## Safety

- Local path indexing only in MVP; remote URL fields are inert metadata.
- Refuse to index paths outside configured allow roots when allow roots are set.
- Never execute repository code.
- Ignore secrets-looking files by default, including `.env`, private keys, token files, and large binary blobs.
- Bound output sizes for MCP responses with `max_results`, `max_nodes`, `max_edges`, and `max_bytes`.
- Use read-only filesystem access to repositories except for writes under the graph data directory.
- Keep per-repo DB isolation so remove/rebuild operations cannot corrupt unrelated repos.

## Configuration

Environment variables:

- `CODEGRAPH_DATA_DIR`: registry and shard location.
- `CODEGRAPH_ALLOWED_ROOTS`: optional path allowlist.
- `CODEGRAPH_MAX_FILE_BYTES`: file size cap.
- `CODEGRAPH_INDEX_CONCURRENCY`: indexing concurrency.
- `CODEGRAPH_QUERY_TIMEOUT`: query timeout.
- `CODEGRAPH_LOG_LEVEL`: diagnostics verbosity.

TasteCode plugin manifest can expose these as plugin environment settings. `CODEGRAPH_DATA_DIR` should default to a user-scoped config/data directory.

## Testing

### Parser unit tests

Fixture tests for Go, TypeScript/JavaScript, Python, and Markdown validate emitted nodes, edges, docs, sections, and diagnostics.

### Shard storage tests

Validate write/read behavior for graph nodes and edges, atomic rebuild behavior, and FTS search over symbols and docs.

### Registry tests

Validate add/list/show/remove repository operations, status transitions, and failure recording.

### MCP handler tests

Each tool validates inputs and returns stable JSON. Tests cover partial failure behavior for cross-repo search.

### Integration smoke tests

Start the stdio MCP server, add fixture repos, index all, search across repos, and query architecture summaries.

### TasteCode consumption smoke test

A plugin manifest launches `./bin/codegraph-mcp`, tool listing includes expected toolsets, and `codegraph_status` succeeds with an empty registry.

## Acceptance criteria

- `codegraph-mcp` can run as a standalone stdio MCP server.
- TasteCode can consume it through a plugin manifest like `tiktok-mcp`.
- A local repo can be added, indexed, listed, queried, and removed.
- Multiple local repos can be indexed into separate shard databases.
- Cross-repo search returns merged results with repo metadata and partial failure warnings.
- Markdown/docs are represented as first-class document and section nodes.
- Go, TypeScript/JavaScript, Python, and Markdown/docs files produce useful searchable nodes in MVP.
- Registry and shard storage are isolated.
- Indexing does not execute repository code and skips secrets-looking or oversized files by default.
- Tool outputs are bounded and stable enough for agent use.

## Future extensions

- Remote Git clone/sync via reserved registry fields and future `codegraph_repo_sync` tool.
- Cross-repo dependency and concept edges with explicit confidence and evidence.
- Embeddings-backed semantic search as an optional layer, not the MVP core.
- Parser plugin interface for additional languages and content types.
- Incremental indexing based on file hash and Git diff.
- Richer architecture analysis across selected repos.
