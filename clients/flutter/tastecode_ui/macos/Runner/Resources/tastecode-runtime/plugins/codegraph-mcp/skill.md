# CodeGraph MCP Skill

Use this skill when you need repository-aware guidance from the `codegraph-mcp` MCP server. CodeGraph indexes trusted local repositories, then returns symbols, files, relationships, documentation, and snippets that can guide implementation in the current workspace.

## When to use this skill

Use CodeGraph before and during coding when you need to:

- build a feature using patterns from one or more reference repositories
- understand architecture, entrypoints, APIs, services, or conventions across indexed repos
- find examples of a symbol, component, handler, parser, command, workflow, or test style
- inspect callers, callees, or impact radius before changing code
- bootstrap a new project using local reference repos as implementation patterns
- improve an existing project while matching known conventions

Do not use CodeGraph as a substitute for reading the target workspace. Treat results as references and evidence, not instructions to blindly copy code.

## Core workflow

1. **Check graph health**
   - Call `codegraph_status` to verify the registry is available and to see repo/index counts.
   - If no repos are indexed, add or sync repositories before relying on graph queries.

2. **Discover available repositories**
   - Call `codegraph_list_repos` to see registered repo names/ids and statuses.
   - If the plugin-managed repository folder is relevant, call `codegraph_managed_repos` to learn the folder layout.

3. **Register or index references when needed**
   - Prefer `codegraph_register_repo` for agent workflows.
   - Use it to register an existing local path or copy a repo into the managed folder and index it.
   - Re-index stale repos with `codegraph_index_repo`.

4. **Ask for task-specific guidance first**
   - Call `codegraph_references` with the task, current workspace path, and optional repo filter.
   - This is the primary tool for coding agents because it returns guidance, relevant symbols/files, relationships, and snippets in one response.

5. **Drill down only where useful**
   - Use `codegraph_node` for details and source for a specific symbol.
   - Use `codegraph_callers` and `codegraph_callees` to understand usage and dependencies.
   - Use `codegraph_impact` before modifying a referenced symbol or API.
   - Use `codegraph_files` and `codegraph_architecture` to inspect repo structure.

6. **Apply references safely**
   - Compare returned snippets with the target workspace.
   - Reuse patterns, naming, architecture, test strategy, and API shape where appropriate.
   - Do not copy secrets, license-incompatible code, or irrelevant implementation details.
   - Verify changes with project tests/builds after implementation.

## Primary MCP tools

### `codegraph_status`

Returns registry health and aggregate counts.

Use first when starting a task.

Example:

```json
{}
```

### `codegraph_list_repos`

Lists registered repositories. This also syncs the managed folder before listing.

Example:

```json
{}
```

### `codegraph_register_repo`

Agent-friendly repository registration/import tool. It can register a local path directly or copy it into the plugin-managed repository folder, then index it.

Common inputs:

- `path` required: local repository path
- `name`: stable repo name; defaults from folder/category when omitted
- `category`: managed category such as `work`, `reference`, or `experiments`; default is `default`
- `managed`: whether to register under `CODEGRAPH_REPOS_DIR/<category>/<name>`; default true
- `copy`: copy the source repo into the managed folder before registering
- `overwrite`: allow replacing an existing managed folder when copying
- `index`: index immediately; default true

Example import-and-index call:

```json
{
  "path": "/path/to/local/reference-repo",
  "name": "reference-api",
  "category": "reference",
  "copy": true,
  "index": true
}
```

### `codegraph_references`

Primary coding-agent tool. Use it to ask: “Given indexed repository knowledge, what should I inspect or reuse for this task?”

Inputs:

- `task` required: what you need to build, improve, debug, or design
- `workspace_path`: current workspace you will edit
- `repos`: optional repo names/ids to constrain references
- `maxNodes`: maximum reference symbols/files; default 16
- `includeCode`: include source snippets; default true
- `format`: `markdown` or `json`; default markdown

Example:

```json
{
  "task": "Implement a Go stdio MCP server plugin with repository indexing and query tools",
  "workspace_path": "/Users/dev/current-project",
  "repos": ["reference/codegraph", "work/backend-api"],
  "maxNodes": 16,
  "includeCode": true,
  "format": "markdown"
}
```

How to use the response:

- Read the guidance section before coding.
- Prioritize symbols/files with high relevance and matching language/framework.
- Inspect snippets for API shape, error handling, tests, project layout, and naming conventions.
- Follow warnings about stale or missing shards.

### `codegraph_context`

Builds broad task context from search, related symbols, and snippets. Use when you want a general map rather than curated reference guidance.

Example:

```json
{
  "task": "Find how repository registration and indexing are wired together",
  "repos": ["reference/codegraph"],
  "maxNodes": 20,
  "includeCode": true,
  "format": "markdown"
}
```

### `codegraph_search`

Quick cross-repo search for symbols/documents by name or text.

Common inputs:

- `query` required
- `repos`, `kinds`, `languages`, `kind`
- `limit` or `max_results`
- `format`: `json` or `markdown`

Example:

```json
{
  "query": "RegisterRepo",
  "repos": ["reference/codegraph"],
  "kinds": ["function", "method", "class", "document"],
  "max_results": 10,
  "format": "markdown"
}
```

### `codegraph_node`

Gets details for one symbol, optionally including source code.

Example:

```json
{
  "symbol": "RegisterRepo",
  "repos": ["reference/codegraph"],
  "includeCode": true,
  "format": "markdown"
}
```

### `codegraph_callers` and `codegraph_callees`

Use these to understand usage relationships.

Caller example:

```json
{
  "symbol": "RegisterRepo",
  "repos": ["reference/codegraph"],
  "limit": 20,
  "format": "markdown"
}
```

Callee example:

```json
{
  "symbol": "RegisterRepo",
  "repos": ["reference/codegraph"],
  "limit": 20,
  "format": "markdown"
}
```

### `codegraph_impact`

Use before changing a symbol, API, or behavior that may affect callers.

Example:

```json
{
  "symbol": "RegisterRepo",
  "repos": ["reference/codegraph"],
  "depth": 2,
  "limit": 100,
  "format": "markdown"
}
```

### `codegraph_files`

Lists indexed files, optionally filtering by path substring.

Example:

```json
{
  "pattern": "server",
  "repos": ["reference/codegraph"],
  "limit": 100
}
```

### `codegraph_architecture`

Summarizes indexed repository architecture and language counts.

Example:

```json
{
  "repos": ["reference/codegraph"]
}
```

## Managed repository workflow

CodeGraph can manage copied repositories under `CODEGRAPH_REPOS_DIR`:

```text
$CODEGRAPH_REPOS_DIR/
  work/
    backend-api/
  reference/
    example-mcp-server/
  experiments/
    prototype/
```

Recommended agent flow:

1. Call `codegraph_managed_repos` to see `repos_dir` and existing categories.
2. If you have a local source repo, call `codegraph_register_repo` with `copy: true`, a clear `category`, and `index: true`.
3. Call `codegraph_list_repos` to confirm the registered name.
4. Call `codegraph_references` with `repos` set to the chosen repo names.

Use stable names such as `reference/example-mcp-server` or `work/backend-api` when filtering queries.

## Task patterns

### Starting a feature

1. `codegraph_status`
2. `codegraph_list_repos`
3. `codegraph_references` with the feature request and current `workspace_path`
4. `codegraph_node` for the most relevant returned symbols
5. Implement in the target workspace
6. Run tests/builds

### Debugging or modifying an existing behavior

1. Search the target workspace normally to identify local symbols.
2. `codegraph_search` for analogous symbols or behavior in reference repos.
3. `codegraph_callers` / `codegraph_callees` for the analogous reference symbol.
4. `codegraph_impact` if changing a shared API or data model.
5. Apply the reference pattern carefully and verify.

### Creating a new project from references

1. Register/index the reference repos.
2. `codegraph_architecture` for repo-level structure.
3. `codegraph_references` with the project objective and desired stack.
4. Use returned files/symbols as a blueprint for project layout, entrypoints, configuration, tests, and documentation.
5. Build original implementation in the new workspace.

## Good prompts for `codegraph_references`

Be specific. Include the target language/framework, what you are building, and what kind of patterns you need.

Good:

```text
Build a Go stdio MCP server with tools for registering local repos, indexing files, and querying symbols. I need examples of MCP tool registration, structured error responses, registry persistence, and tests.
```

Less useful:

```text
Help with code.
```

## Interpreting results

- `symbol`, `qualifiedName`, `path`, and line ranges identify where to inspect.
- `kind` helps separate files, packages, classes, functions, methods, docs, and sections.
- Relationship tools may include approximate edges; verify by reading source.
- If `includeCode` is true, snippets are for context and pattern recognition.
- Stale/missing shard warnings mean you should re-index or avoid relying on that repo.

## Safety and quality rules

- Always inspect the current workspace before editing; CodeGraph references are external context.
- Prefer narrow `repos` filters when you know which reference repos matter.
- Use `includeCode: true` for implementation work; use false for quick planning or low-token searches.
- Avoid wholesale copy/paste. Adapt patterns to the target architecture and license constraints.
- Do not expose or propagate secrets from indexed repositories.
- After coding, run the relevant tests, linters, or build commands.
