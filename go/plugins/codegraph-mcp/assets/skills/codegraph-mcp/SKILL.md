---
name: codegraph-mcp
description: Use when working with the bundled CodeGraph MCP provider for local repository indexing, symbol search, architecture summaries, references, and impact analysis.
---

# CodeGraph MCP

Use this skill when you need repository-aware guidance from the bundled `codegraph-mcp` provider. CodeGraph indexes trusted local repositories and returns symbols, files, relationships, documentation, architecture summaries, and source snippets that can guide implementation in the current workspace.

## Runtime server and discovery

The bundled plugin manifest declares MCP server `codegraph`. In TasteCode runtime it may be exposed with the manifest-derived server name:

```text
tastecode-plugin-codegraph-mcp-codegraph
```

Do not guess tool availability. First discover tools through the generic MCP tool. Try the manifest-derived runtime name first when available, then the short server name if needed:

```json
{
  "server": "tastecode-plugin-codegraph-mcp-codegraph",
  "tool": "__list_tools",
  "arguments": {}
}
```

Fallback discovery:

```json
{
  "server": "codegraph",
  "tool": "__list_tools",
  "arguments": {}
}
```

Use `codegraph_status` as the first safe check before indexing or querying.

```json
{
  "server": "tastecode-plugin-codegraph-mcp-codegraph",
  "tool": "codegraph_status",
  "arguments": {}
}
```

## What CodeGraph is for

Use CodeGraph before and during coding when you need to:

- build a feature using patterns from one or more indexed reference repositories;
- understand architecture, entrypoints, APIs, services, conventions, or tests across repos;
- find examples of a symbol, component, handler, parser, command, workflow, or test style;
- inspect callers, callees, or impact radius before changing code;
- bootstrap a new project using local reference repos as implementation patterns;
- improve an existing project while matching known conventions.

Do not use CodeGraph as a substitute for reading the target workspace. Treat results as references and evidence, not instructions to blindly copy code.

## Tools actually registered by the Go server

Safe read/status/query tools:

- `codegraph_status` — registry health and aggregate index counts.
- `codegraph_list_repos` — list registered repositories.
- `codegraph_managed_repos` — show plugin-owned repository folder layout and discovered managed repos.
- `codegraph_search` — symbol/document search.
- `codegraph_references` — primary coding-agent reference guidance tool.
- `codegraph_context` — task context from search, related symbols, and snippets.
- `codegraph_node` — one symbol/file detail, optionally with source.
- `codegraph_callers` — callers/references for a symbol.
- `codegraph_callees` — symbols referenced by a symbol.
- `codegraph_impact` — impact radius for changing a symbol.
- `codegraph_explore` — related symbols grouped with relationships.
- `codegraph_files` — indexed file list.
- `codegraph_architecture` — architecture and language summary.

Write/indexing tools:

- `codegraph_add_repo` — register a local repository; can index immediately.
- `codegraph_register_repo` — agent-friendly repository registration/import; can copy into managed storage and index.
- `codegraph_sync_repos` — scan plugin-managed repository folders and register discovered repos; can index.
- `codegraph_index_repo` — index or re-index a registered repository.

Destructive tool:

- `codegraph_remove_repo` — remove repository registration and optionally delete its graph shard. Only call after explicit user intent, especially with `delete_shard: true`.

## Core workflow

1. Discover tools with `__list_tools`.
2. Call `codegraph_status`.
3. Call `codegraph_list_repos` to see registered repo names/ids and statuses.
4. If needed, call `codegraph_managed_repos` to inspect the plugin-owned repo folder layout.
5. Register/index references with `codegraph_register_repo` or re-index stale repos with `codegraph_index_repo`.
6. Ask for task-specific guidance with `codegraph_references`.
7. Drill down with `codegraph_node`, `codegraph_callers`, `codegraph_callees`, `codegraph_impact`, `codegraph_files`, or `codegraph_architecture`.
8. Apply references safely in the target workspace and verify with project tests/builds.

## Common safe calls

List repositories:

```json
{
  "server": "tastecode-plugin-codegraph-mcp-codegraph",
  "tool": "codegraph_list_repos",
  "arguments": {}
}
```

Get architecture summary:

```json
{
  "server": "tastecode-plugin-codegraph-mcp-codegraph",
  "tool": "codegraph_architecture",
  "arguments": {
    "repos": ["reference/example-mcp-server"]
  }
}
```

Ask for implementation references:

```json
{
  "server": "tastecode-plugin-codegraph-mcp-codegraph",
  "tool": "codegraph_references",
  "arguments": {
    "task": "Implement a Go stdio MCP server plugin with repository indexing and query tools",
    "workspace_path": "/absolute/path/to/current/workspace",
    "repos": ["reference/codegraph"],
    "maxNodes": 16,
    "includeCode": true,
    "format": "markdown"
  }
}
```

Search symbols:

```json
{
  "server": "tastecode-plugin-codegraph-mcp-codegraph",
  "tool": "codegraph_search",
  "arguments": {
    "query": "RegisterRepo",
    "repos": ["reference/codegraph"],
    "kinds": ["function", "method", "class", "document"],
    "max_results": 10,
    "format": "markdown"
  }
}
```

## Registration and indexing gates

Registering or indexing reads local repository files and writes local CodeGraph runtime state under:

- `CODEGRAPH_DATA_DIR` for the registry DB and graph shards;
- `CODEGRAPH_REPOS_DIR` for plugin-managed repository copies.

Use only trusted local paths. If `CODEGRAPH_ALLOWED_ROOTS` is configured, repository paths outside the allowlist are rejected.

Agent-friendly import-and-index example:

```json
{
  "server": "tastecode-plugin-codegraph-mcp-codegraph",
  "tool": "codegraph_register_repo",
  "arguments": {
    "path": "/absolute/path/to/local/reference-repo",
    "name": "reference-api",
    "category": "reference",
    "copy": true,
    "index": true
  }
}
```

Before calling `codegraph_remove_repo`, confirm the user wants removal. Before using `delete_shard: true`, explicitly mention that the local graph shard will be deleted.

## Output and redaction rules

- JSON-format success responses use an envelope with `ok: true` and `result`.
- Error responses use `ok: false` and an `error` object with a stable code and message.
- Markdown-format query responses are intended for direct reading by agents.
- Do not expose secrets discovered in indexed repositories.
- Do not paste unnecessary private file paths, private repo names, or source snippets into final user-facing answers.
- Avoid wholesale copy/paste. Adapt patterns to the target project and license constraints.

## Troubleshooting

If discovery fails:

1. Confirm the plugin is enabled in `/api/plugins` or the plugin manager.
2. Confirm the bundled binary exists at `go/plugins/codegraph-mcp/bin/codegraph-mcp` and the manifest command is `./bin/codegraph-mcp`.
3. Confirm the server uses stdio line framing (`stdio_framing: "line"`).
4. Raw-smoke the binary with `initialize`, `notifications/initialized`, and `tools/list` before blaming credentials or graph state.
5. Try both server names: `tastecode-plugin-codegraph-mcp-codegraph` and `codegraph`.

If status or queries fail:

1. Check `CODEGRAPH_DATA_DIR` and filesystem permissions.
2. Call `codegraph_list_repos` and check repo status.
3. Re-index stale repos with `codegraph_index_repo`.
4. If a path is rejected, inspect `CODEGRAPH_ALLOWED_ROOTS` and use an allowed absolute path.
5. If managed repos are missing, call `codegraph_managed_repos` and verify files are under `CODEGRAPH_REPOS_DIR/<category>/<repo>`.

If runtime state is stale or too large, remove only the intended local CodeGraph data directory or call `codegraph_remove_repo` with explicit confirmation. Do not commit generated `data/` or `repositories/` contents.
