# CodeGraph MCP

CodeGraph MCP is a local repository-knowledge server for coding agents. It indexes repositories that you trust as examples or dependencies, then provides references a coding agent can use to create a new project or improve the current workspace.

The intended workflow is:

1. Add/index reference repositories with `codegraph_register_repo`.
2. Ask `codegraph_references` for guidance for the current task and workspace.
3. Use the returned files, symbols, relationships, and snippets before writing code.
4. Drill deeper with `codegraph_node`, `codegraph_callers`, `codegraph_callees`, or `codegraph_impact` when a referenced symbol matters.
5. Implement changes in the target workspace using the repository knowledge as patterns, not blind copy/paste.

## MVP scope

- local repository paths only
- registry SQLite database
- one SQLite graph shard per repo
- Go, TypeScript/JavaScript, Python, and Markdown/docs structural indexing
- cross-repo lexical search by fan-out across shards
- plugin-managed repository folder organized by category
- coding-agent reference retrieval for project creation and project improvement

## Build

```sh
go build -o plugins/codegraph-mcp/bin/codegraph-mcp ./plugins/codegraph-mcp
```

## Environment

- `CODEGRAPH_DATA_DIR`: registry and shard location. Defaults to `${PLUGIN_DIR}/data` so CodeGraph state stays inside the `codegraph-mcp` plugin folder.
- `CODEGRAPH_REPOS_DIR`: central folder where users/agents can copy repositories. Defaults to `${PLUGIN_DIR}/repositories`.
- `CODEGRAPH_PLUGIN_DIR`: plugin folder used to resolve standalone defaults. The bundled plugin manifest sets this to `${PLUGIN_DIR}`.
- `CODEGRAPH_ALLOWED_ROOTS`: optional path-list allowlist. `CODEGRAPH_REPOS_DIR` is always appended so managed repos are accepted.
- `CODEGRAPH_MAX_FILE_BYTES`: default `1000000`
- `CODEGRAPH_INDEX_CONCURRENCY`: default `2`
- `CODEGRAPH_QUERY_TIMEOUT`: default `10s`
- `CODEGRAPH_LOG_LEVEL`: default `info`

## Managed repositories

CodeGraph MCP owns a central repository folder at `${PLUGIN_DIR}/repositories` by default. Users or agents can add repositories by copying/importing them into category folders:

```text
$CODEGRAPH_REPOS_DIR/
  work/
    backend-api/
    mobile-app/
  reference/
    codegraph/
  experiments/
    prototype-a/
```

Each repository is registered as `<category>/<repo-folder>`, for example `work/backend-api`, and stores:

- `category`: the first-level folder name, for example `work`
- `managed`: `true`
- `root_path`: the copied repository path

Discovery accepts folders with common repository markers such as `.git`, `go.mod`, `package.json`, `pyproject.toml`, `Cargo.toml`, `README.md`, or at least one supported source/document file.

## Primary tools for coding agents

### `codegraph_register_repo`

Agent-friendly add-to-graph tool. Given a local `path`, it can register the repo directly or copy it into `$CODEGRAPH_REPOS_DIR/<category>/<name>`, then index it.

Defaults:

- `managed: true`
- `index: true`

Example agent call to import and index a repository:

```json
{
  "path": "/path/to/local/repo",
  "name": "backend-api",
  "category": "work",
  "copy": true,
  "index": true
}
```

### `codegraph_references`

Primary coding-agent reference tool. It answers: “Given the repository knowledge CodeGraph has, what should I inspect or reuse to build/improve this current workspace task?”

Example:

```json
{
  "task": "Build an MCP server plugin that exposes Gmail inbox triage tools",
  "workspace_path": "/Users/dev/current-project",
  "repos": ["reference/tiktok-mcp", "reference/knowledge-graph"],
  "maxNodes": 16,
  "includeCode": true,
  "format": "markdown"
}
```

It returns:

- guidance for how the agent should use the references
- an automatic production project-creation plan when the task asks for a new project based on a reference repo
- relevant symbols/patterns
- API/service-like references
- files to inspect
- related calls/usages
- source snippets when requested
- warnings for stale/missing shards

#### Automatic new-project creation

When the task indicates “create/scaffold/bootstrap a new project” from a reference repo, `codegraph_references` switches into project-creation mode. The response explicitly instructs the coding agent to:

- create the project automatically without asking clarifying questions
- infer conservative defaults from the indexed reference repositories
- inspect architecture, entrypoints, config, tests, scripts, docs, and deployment patterns before writing files
- produce a complete, production-leaning project rather than a thin skeleton
- include README, configuration templates, runnable entrypoints, tests, verification commands, error handling, logging/observability hooks, `.gitignore`, and deployment/CI-ready scripts where appropriate
- document assumptions instead of blocking on missing product details

This mirrors the AutoByTaste workflow quality bar — evidence-based planning, implementation, verification, debugging, and release readiness — but is optimized for autonomous project generation from trusted repository references.

## Supporting tools

- `codegraph_add_repo`: lower-level manual registration of an existing allowed local path.
- `codegraph_managed_repos`: show/sync the managed folder layout without indexing.
- `codegraph_sync_repos`: scan `$CODEGRAPH_REPOS_DIR/<category>/<repo>` and register copied repos. Pass `index: true` to index immediately.
- `codegraph_list_repos`: lists registry repos and auto-syncs the managed folder.
- `codegraph_status`: also auto-syncs the managed folder before computing counts.
- `codegraph_search`: quick cross-repo symbol/document search.
- `codegraph_context`: build broad task context from search + related symbols + snippets.
- `codegraph_node`: inspect one symbol and optionally include source code.
- `codegraph_callers`: find callers/references for a symbol.
- `codegraph_callees`: find symbols called/referenced by a symbol.
- `codegraph_impact`: inspect change impact radius.
- `codegraph_files`: list indexed files.
- `codegraph_architecture`: summarize indexed repository architecture and language counts.

Manual `codegraph_add_repo` still works for repositories outside the managed folder, subject to `CODEGRAPH_ALLOWED_ROOTS`.
